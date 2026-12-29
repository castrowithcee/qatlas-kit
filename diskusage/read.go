package diskusage

import (
	"context"
	"errors"
	"io"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// Tree says what to count.
type Tree struct {
	Files fsys.FS
	// Root is an absolute folder.
	Root string
	// Remote says that the host is another device, where its own du counts if it has one.
	Remote bool
	// All also reads what only root may, which the way may ask about, and never through du. A fsys.Rooted way with the
	// rights of root needs it, since it has no others.
	All bool
}

// system are folders of Linux without files, for ways that do not tell one file system from another.
var system = []string{"/proc", "/sys", "/dev"}

const (
	// folders is how many are read at once.
	folders = 8
	// maxSeen bounds how many files with several names are remembered.
	maxSeen = 4_000_000
)

// Read counts t until ctx ends. It stays on the file system of the root and follows no links. A file with several names
// counts once, as far as the way knows.
func (u *Usage) Read(ctx context.Context, t Tree) error {
	if !t.All {
		ctx = fsys.OwnRights(ctx)
	}
	ctx, end := fsys.AsOne(ctx)
	defer end()
	if space, err := t.Files.Space(ctx, t.Root); err == nil {
		u.mu.Lock()
		u.status.Space = space
		u.mu.Unlock()
	}
	if t.Remote && !t.All && t.Files.Can(fsys.CanRun) {
		err := u.du(ctx, t)
		if !errors.Is(err, fsys.ErrNotExist) && !errors.Is(err, fsys.ErrUnsupported) && !errors.Is(err, fsys.ErrPermission) {
			return err
		}
	}
	return u.walk(ctx, t)
}

type id struct{ device, inode uint64 }

// walk reads folder by folder. Those found last come first, which keeps todo short.
type walk struct {
	Tree
	u *Usage
	// top is the file system of the root.
	top  fsys.Disk
	mu   sync.Mutex
	free sync.Cond
	todo []*node
	busy int
	err  error
	// seen are the files with several names. The lock of u covers it.
	seen map[id]bool
}

func (u *Usage) walk(ctx context.Context, t Tree) error {
	info, err := t.Files.Stat(ctx, t.Root)
	if err != nil {
		return err
	}
	u.mu.Lock()
	// A du that could not do it may have left something.
	u.root, u.nodes, u.limit, u.status.Entries = &node{dir: true, waiting: 1}, 1, 0, 0
	w := &walk{Tree: t, u: u, top: info.Disk, todo: []*node{u.root}, seen: map[id]bool{}}
	w.free.L = &w.mu
	u.root.add(info.Disk.Used, 0)
	u.mu.Unlock()
	var all sync.WaitGroup
	for range folders {
		all.Go(func() { w.work(ctx) })
	}
	all.Wait()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return w.err
}

func (w *walk) work(ctx context.Context) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for {
		for len(w.todo) == 0 && w.busy > 0 && w.err == nil {
			w.free.Wait()
		}
		if len(w.todo) == 0 || w.err != nil {
			return
		}
		n := w.todo[len(w.todo)-1]
		w.todo = w.todo[:len(w.todo)-1]
		w.busy++
		w.mu.Unlock()
		below, err := w.folder(ctx, n)
		w.mu.Lock()
		w.busy--
		w.todo = append(w.todo, below...)
		if w.err == nil {
			w.err = err
		}
		w.free.Broadcast()
	}
}

// folder counts the entries of n and returns the folders among them.
func (w *walk) folder(ctx context.Context, n *node) (below []*node, err error) {
	at := path.Join(w.Root, n.path())
	err = w.list(ctx, at, func(part []fsys.Info) {
		w.u.mu.Lock()
		defer w.u.mu.Unlock()
		for _, info := range part {
			if k := w.take(n, at, info); k != nil {
				below = append(below, k)
			}
		}
		w.u.prune()
	})
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case err != nil && (n == w.u.root || errors.Is(err, fsys.ErrDisconnected)):
		return nil, err
	}
	w.u.mu.Lock()
	defer w.u.mu.Unlock()
	if err != nil {
		n.miss()
	}
	n.done()
	return below, nil
}

func (w *walk) list(ctx context.Context, at string, take func([]fsys.Info)) error {
	listing, err := w.Files.List(ctx, at)
	if err != nil {
		return err
	}
	defer func() { _ = listing.Close() }()
	for {
		part, err := listing.Next(ctx)
		for i, info := range part {
			if info.NameOnly && w.All {
				if known, err := w.Files.Lstat(ctx, path.Join(at, info.Name)); err == nil {
					part[i] = known
				}
			}
		}
		take(part)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// take counts one entry and returns its node where it is a folder to read. The caller holds the lock.
func (w *walk) take(n *node, at string, info fsys.Info) *node {
	// A name from a host must not lead out of the tree.
	if info.Name == "" || info.Name == "." || info.Name == ".." || strings.ContainsAny(info.Name, "/\x00") {
		return nil
	}
	if w.foreign(path.Join(at, info.Name), info) || w.again(info) {
		return nil
	}
	used := info.Disk.Used
	if !info.Disk.Known && !info.NameOnly {
		w.u.status.Sizes = true
		if info.Mode.IsRegular() {
			used = info.Size
		}
	}
	w.u.status.Entries++
	k := w.u.put(n, info.Name, used, info.Mode.IsDir())
	switch {
	case info.Mode.IsDir():
		return k
	case info.NameOnly && k == nil:
		n.small.unread++
		n.add(0, 1)
	case info.NameOnly:
		k.miss()
	}
	return nil
}

// foreign reports whether the entry lies on another file system, as far as the way knows.
func (w *walk) foreign(name string, info fsys.Info) bool {
	if info.Disk.Known && w.top.Known {
		return info.Disk.Device != w.top.Device
	}
	return info.Mode.IsDir() && slices.Contains(system, name)
}

// again reports whether another name of the file was counted already.
func (w *walk) again(info fsys.Info) bool {
	if info.Mode.IsDir() || info.Disk.Links < 2 {
		return false
	}
	file := id{info.Disk.Device, info.Disk.Inode}
	seen := w.seen[file]
	if len(w.seen) < maxSeen {
		w.seen[file] = true
	}
	return seen
}
