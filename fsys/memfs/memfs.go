package memfs

import (
	"context"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

const (
	// UID and GID are the numbers of the user of the host.
	UID = 1000
	GID = 1000
	// HomeDir is the home directory, which exists from the start.
	HomeDir = "/home/user"

	umask     = 0o022
	maxLinks  = 40
	maxName   = 255
	partSize  = 512
	blockSize = 64 << 10
	diskBlock = 4096
)

// FS is a host in memory. Set the fields before the first call; the methods are safe for concurrent use.
type FS struct {
	// Before runs before every call and every part or block of one. It may wait, and its error becomes the
	// failure of the call: a kind of fsys such as fsys.ErrDisconnected, or any other error.
	Before func(ctx context.Context, op fsys.Op, path string) error
	// Command answers Run; nil means that the host has no program.
	Command func(ctx context.Context, cmd fsys.Command) (int, error)
	// Lacks holds what this way does not offer.
	Lacks map[fsys.Capability]bool
	// Windows makes it like one of Windows: fsys.WindowsNames, though it refuses no name by itself, and no
	// fsys.CanRights and owners. It keeps the rights of Windows, but they stop nobody.
	Windows bool
	// SizesOnly leaves fsys.Info.Disk empty, as a remote way does.
	SizesOnly bool

	mu   sync.Mutex
	root *node
	last time.Time
	// total and used count bytes of content.
	total, used int64
	nextID      uint64
}

var _ fsys.FS = (*FS)(nil)

type node struct {
	id       uint64
	mode     fs.FileMode
	uid, gid int
	mod      time.Time
	data     []byte
	target   string
	children map[string]*node
	links    int
	// security is nil until somebody asks, and always on a host without Windows.
	security *fsys.Security
}

// New returns a host with an empty home directory and 1 GiB of room.
func New() *FS {
	f := &FS{total: 1 << 30}
	f.root = f.node(fs.ModeDir | 0o755)
	dir := f.root
	for _, name := range strings.Split(HomeDir[1:], "/") {
		child := f.node(fs.ModeDir | 0o755)
		dir.children[name] = child
		dir = child
	}
	return f
}

// SetFree leaves room for n more bytes of content.
func (f *FS) SetFree(n int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.total = f.used + n
}

// Link makes to a hard link of the file from.
func (f *FS) Link(from, to string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, err := f.find(from, false)
	if err != nil {
		return err
	}
	dir, err := f.parent(to)
	if err != nil {
		return err
	}
	if dir.children[path.Base(to)] != nil {
		return fsys.ErrExist
	}
	dir.children[path.Base(to)] = n
	n.links++
	return nil
}

// Inode tells files apart whatever their names are.
func (f *FS) Inode(name string) (uint64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, err := f.find(name, true)
	if err != nil {
		return 0, err
	}
	return n.id, nil
}

// Fill puts an empty file under every name into the directory dir at once.
func (f *FS) Fill(dir string, names []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, err := f.find(dir, true)
	if err != nil {
		return err
	}
	if !d.mode.IsDir() {
		return fsys.ErrNotExist
	}
	for _, name := range names {
		d.children[name] = f.node(0o644)
	}
	return nil
}

// now moves on with every call, so that two changes never carry the same time.
func (f *FS) now() time.Time {
	t := time.Now()
	if !t.After(f.last) {
		t = f.last.Add(time.Microsecond)
	}
	f.last = t
	return t
}

func (f *FS) node(mode fs.FileMode) *node {
	f.nextID++
	n := &node{id: f.nextID, mode: mode, uid: UID, gid: GID, mod: f.now(), links: 1}
	if mode.IsDir() {
		n.children = map[string]*node{}
	}
	return n
}

// call checks path and context, runs Before and then do, which holds the lock.
func (f *FS) call(ctx context.Context, op fsys.Op, name string, do func() error) error {
	if err := fsys.CheckPath(op, name); err != nil {
		return err
	}
	if err := f.step(ctx, op, name); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return fail(op, name, do())
}

func (f *FS) step(ctx context.Context, op fsys.Op, name string) error {
	err := ctx.Err()
	if err == nil && f.Before != nil {
		err = f.Before(ctx, op, name)
	}
	if err == nil {
		err = ctx.Err()
	}
	return fail(op, name, err)
}

var kinds = []error{
	fsys.ErrPermission, fsys.ErrNotExist, fsys.ErrExist, fsys.ErrNotEmpty, fsys.ErrInvalid,
	fsys.ErrDisconnected, fsys.ErrNoSpace, fsys.ErrUnsupported, fsys.ErrChanged,
}

func fail(op fsys.Op, name string, err error) error {
	if err == nil {
		return nil
	}
	if _, ok := err.(*fsys.Error); ok {
		return err
	}
	if slices.Contains(kinds, err) {
		return &fsys.Error{Op: op, Path: name, Kind: err}
	}
	return &fsys.Error{Op: op, Path: name, Err: err}
}

const (
	mayRead  fs.FileMode = 0o400
	mayWrite fs.FileMode = 0o200
	mayEnter fs.FileMode = 0o100
)

func (n *node) allows(bits fs.FileMode) error {
	if n.mode&bits != bits {
		return fsys.ErrPermission
	}
	return nil
}

// find returns the node at name, following a symlink at its end only if follow is set.
func (f *FS) find(name string, follow bool) (*node, error) {
	trail := []*node{f.root}
	todo := strings.Split(name, "/")
	for links := 0; len(todo) > 0; {
		elem := todo[0]
		todo = todo[1:]
		here := trail[len(trail)-1]
		if !here.mode.IsDir() {
			return nil, fsys.ErrNotExist
		}
		switch elem {
		case "", ".":
			continue
		case "..":
			trail = trail[:max(1, len(trail)-1)]
			continue
		}
		if err := here.allows(mayEnter); err != nil {
			return nil, err
		}
		next := here.children[elem]
		if next == nil {
			return nil, fsys.ErrNotExist
		}
		if next.mode&fs.ModeSymlink == 0 || len(todo) == 0 && !follow {
			trail = append(trail, next)
			continue
		}
		if links++; links > maxLinks {
			return nil, fsys.ErrNotExist
		}
		if strings.HasPrefix(next.target, "/") {
			trail = trail[:1]
		}
		todo = append(strings.Split(next.target, "/"), todo...)
	}
	return trail[len(trail)-1], nil
}

// parent returns the directory that holds name and that the user may change.
func (f *FS) parent(name string) (*node, error) {
	if len(path.Base(name)) > maxName {
		return nil, fsys.ErrInvalid
	}
	dir, err := f.find(path.Dir(name), true)
	if err != nil {
		return nil, err
	}
	if !dir.mode.IsDir() {
		return nil, fsys.ErrNotExist
	}
	return dir, dir.allows(mayWrite | mayEnter)
}

func (f *FS) info(n *node, name string) fsys.Info {
	info := fsys.Info{
		Name: name, Size: int64(len(n.data)), Mode: n.mode, ModTime: n.mod, UID: n.uid, GID: n.gid, Link: n.target,
	}
	if !f.SizesOnly {
		info.Disk = fsys.Disk{Known: true, Used: (int64(len(n.data)) + diskBlock - 1) / diskBlock * diskBlock, Device: 1, Inode: n.id, Links: uint64(n.links)}
	}
	if n.uid == UID {
		info.User = "user"
	}
	if n.gid == GID {
		info.Group = "user"
	}
	if f.Windows {
		info.UID, info.GID, info.User, info.Group = -1, -1, "", ""
		info.Attributes = n.rights().Attributes
		info.Hidden = info.Attributes&fsys.HiddenEntry != 0
	}
	return info
}

func (n *node) names() []string { return slices.Sorted(maps.Keys(n.children)) }
