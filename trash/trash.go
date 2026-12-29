package trash

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// ErrNone means that no trash takes the entry. The error then holds the reason, one of those below or of fsys.
var ErrNone = errors.New("no trash for this")

// The reasons beside those of fsys.
var (
	// ErrForeign means that the trash is a link or no folder, or belongs to somebody else.
	ErrForeign = errors.New("the trash is a link or belongs to somebody else")
	// ErrFileSystem means that the file system of the entry has no trash.
	ErrFileSystem = errors.New("the file system has no trash")
	// ErrInTrash means that the entry is the trash, lies in it or holds it.
	ErrInTrash = errors.New("it belongs to the trash itself")
	// ErrOff means that the Recycle Bin of Windows is turned off.
	ErrOff = errors.New("the trash is turned off")
	// ErrTooLarge means that Windows would not keep an entry of this size.
	ErrTooLarge = errors.New("it is larger than the trash may be")
)

// ErrAdmin means that only administrator rights move the entry on Windows. They never reach the Recycle Bin, which
// belongs to the user.
var ErrAdmin = errors.New("only administrator rights can move it")

// noTrash is ErrNone with its reason.
type noTrash struct{ why error }

func (e *noTrash) Error() string   { return ErrNone.Error() + ": " + e.why.Error() }
func (e *noTrash) Unwrap() []error { return []error{ErrNone, e.why} }

// Item is an entry in a trash.
type Item struct {
	// Path is where it lies now, and Dir the trash.
	Path, Dir string
	// From is where it was, empty where the trash does not say.
	From    string
	Deleted time.Time
	State   fsys.Info
	// Root says that it lies in the trash of root, which only the rights of root reach.
	Root bool

	info string
}

// Trash is everything one user has in the trash of a host. Its methods are safe for concurrent use.
type Trash struct {
	files fsys.FS
	// none is why the host has no trash this package knows, nil where it has.
	none error
	// recycler holds the Recycle Bins of Windows, nil on any other system.
	recycler recycler
	root     bool
	uid      int
	mac      bool
	zone     *time.Location
	home     *folder
	// tops returns the roots of the other file systems.
	tops func() ([]string, error)

	mu sync.Mutex
	// ready are the folders that were checked.
	ready map[string]error
}

// folder is one trash.
type folder struct {
	dir, files, infos string
	// top is the root of its file system, empty for the trash in the home directory.
	top string
}

// Open finds the trash of the user. local says that files is the way to this device.
func Open(ctx context.Context, files fsys.FS, local bool) (*Trash, error) {
	if files.Can(fsys.WindowsNames) {
		if !local {
			return &Trash{files: files, none: fsys.ErrNotOnWindows}, nil
		}
		return &Trash{files: files, recycler: device{}}, nil
	}
	ctx = fsys.OwnRights(ctx)
	home, err := files.Home(ctx)
	if err != nil {
		return nil, err
	}
	who := ask(ctx, files)
	if !who.known {
		// The home directory belongs to the user.
		info, err := files.Stat(ctx, home)
		if err != nil {
			return nil, err
		}
		who.uid = info.UID
	}
	t := newTrash(ctx, files, who, local)
	t.place(home, who.data)
	return t, nil
}

// OpenRoot finds the trash of root over a way that offers fsys.CanRoot or that is fsys.Rooted with the rights of root.
// Any other way is fsys.ErrUnsupported. local is as for Open. Windows has no trash of root, which Put says with ErrAdmin.
func OpenRoot(ctx context.Context, files fsys.FS, local bool) (*Trash, error) {
	if files.Can(fsys.WindowsNames) {
		return &Trash{files: files, none: ErrAdmin}, nil
	}
	rooted, ok := files.(fsys.Rooted)
	switch {
	case ok && rooted.Root():
		ctx = fsys.AsRoot(ctx) // it has no rights of the user
	case files.Can(fsys.CanRoot):
		// Every user may read what this takes. The first question for more rights then names the entry.
		ctx = fsys.OwnRights(ctx)
	default:
		return nil, fmt.Errorf("the trash of root: %w: this way has no rights of root", fsys.ErrUnsupported)
	}
	who := ask(ctx, files)
	who.uid = 0
	home, err := homeOfRoot(ctx, files)
	if err != nil {
		return nil, err
	}
	t := newTrash(ctx, files, who, local)
	t.root = true
	t.place(home, "")
	return t, nil
}

func newTrash(ctx context.Context, files fsys.FS, who user, local bool) *Trash {
	t := &Trash{files: files, uid: who.uid, zone: who.zone, ready: map[string]error{}}
	if local || t.zone == nil {
		t.zone = time.Local
	}
	_, err := files.Lstat(ctx, "/System/Library/CoreServices")
	t.mac = err == nil
	t.tops = sync.OnceValues(func() ([]string, error) { return mounts(context.WithoutCancel(ctx), files, t.mac) })
	return t
}

// place sets the trash in the home directory. data is XDG_DATA_HOME, which may be empty.
func (t *Trash) place(home, data string) {
	if t.mac {
		dir := path.Join(home, ".Trash")
		t.home = &folder{dir: dir, files: dir, infos: path.Join(dir, macInfos)}
		return
	}
	if !path.IsAbs(data) {
		data = path.Join(home, ".local/share")
	}
	t.home = inside(path.Join(data, "Trash"), "")
}

// macInfos is the folder in ~/.Trash for the origins. It goes when somebody else empties the trash.
const macInfos = ".trash-origins"

func inside(dir, top string) *folder {
	return &folder{dir: dir, files: path.Join(dir, "files"), infos: path.Join(dir, "info"), top: top}
}

func (t *Trash) rights(ctx context.Context) context.Context {
	if t.root {
		return fsys.AsRoot(ctx)
	}
	return fsys.OwnRights(ctx)
}

// Put moves the entry at name into the trash. An error that is ErrNone means that no trash takes it; any other one is
// about the entry itself, such as fsys.ErrPermission.
func (t *Trash) Put(ctx context.Context, name string) (Item, error) {
	ctx = t.rights(ctx) // for every kind of trash
	if t.none != nil {
		return Item{}, &noTrash{t.none}
	}
	if t.recycler != nil {
		return t.recycle(ctx, name)
	}
	return t.put(ctx, name)
}

func (t *Trash) put(ctx context.Context, name string) (Item, error) {
	state, err := t.files.Lstat(ctx, name)
	if err != nil {
		return Item{}, err
	}
	parent, err := fsys.RealPath(ctx, t.files, path.Dir(name))
	if err != nil {
		return Item{}, err
	}
	src := path.Join(parent, path.Base(name))
	item, err := t.putInto(ctx, t.home, src, state)
	other := errors.Is(err, fsys.ErrUnsupported)
	if !other && (!errors.Is(err, ErrNone) || errors.Is(err, ErrInTrash)) {
		return item, err
	}
	tops, _ := t.tops()
	top := topOf(tops, src)
	switch {
	case other && (top == "" || src == top):
		return Item{}, &noTrash{ErrFileSystem}
	case !other && (top == "" || top == topOf(tops, t.home.dir)):
		return Item{}, err
	}
	last := err
	for _, at := range t.foldersOf(ctx, top) {
		item, err := t.putInto(ctx, at, src, state)
		if errors.Is(err, fsys.ErrUnsupported) {
			err = &noTrash{ErrFileSystem}
		}
		if !errors.Is(err, ErrNone) {
			return item, err
		}
		last = err
	}
	return Item{}, last
}

// foldersOf are the trashes a file system may have, the one an administrator made first.
func (t *Trash) foldersOf(ctx context.Context, top string) []*folder {
	var out []*folder
	shared := path.Join(top, ".Trash")
	if info, err := t.files.Lstat(ctx, shared); err == nil && info.Mode.IsDir() && info.Mode&fs.ModeSticky != 0 {
		out = append(out, inside(path.Join(shared, fmt.Sprint(t.uid)), top))
	}
	return append(out, inside(path.Join(top, fmt.Sprintf(".Trash-%d", t.uid)), top))
}

// maxTries is how often a name in the trash may be taken.
const maxTries = 200

// putInto moves src into one trash. It is fsys.ErrUnsupported where that is on another file system.
func (t *Trash) putInto(ctx context.Context, at *folder, src string, state fsys.Info) (Item, error) {
	if within(src, at.dir) || within(at.dir, src) {
		return Item{}, &noTrash{ErrInTrash}
	}
	if err := t.prepare(ctx, at); err != nil {
		return Item{}, err
	}
	item := Item{Dir: at.dir, From: src, Deleted: time.Now().Truncate(time.Second), State: state, Root: t.root}
	text := t.write(at, item)
	for n := 1; n <= maxTries; n++ {
		name := nameIn(path.Base(src), n, state.Mode.IsDir())
		item.Path, item.info = path.Join(at.files, name), path.Join(at.infos, name+infoEnding)
		// The information comes first, as the specification wants it: it reserves the name.
		err := t.files.Create(ctx, item.info, 0o600, strings.NewReader(text))
		if errors.Is(err, fsys.ErrExist) {
			continue
		}
		if err != nil {
			var about *fsys.Error
			if errors.As(err, &about) {
				// The reason is the same for every entry.
				about.Path = at.infos
			}
			return Item{}, unusable(ctx, err)
		}
		err = t.files.Rename(ctx, src, item.Path)
		if err == nil {
			item.State.Name = name
			return item, nil
		}
		t.drop(ctx, item.info)
		if !errors.Is(err, fsys.ErrExist) {
			return Item{}, err
		}
	}
	return Item{}, &noTrash{&fsys.Error{Op: fsys.OpCreate, Path: at.infos, Kind: fsys.ErrExist}}
}

// cleanupTime bounds what has to follow a call that failed or was stopped.
const cleanupTime = 10 * time.Second

func (t *Trash) drop(ctx context.Context, info string) {
	ctx, stop := context.WithTimeout(context.WithoutCancel(ctx), cleanupTime)
	defer stop()
	_ = t.files.Remove(ctx, info)
}

// unusable says that err keeps the trash from working, unless it ends everything.
func unusable(ctx context.Context, err error) error {
	if ctx.Err() != nil || errors.Is(err, fsys.ErrDisconnected) || errors.Is(err, fsys.ErrDeclined) {
		return err
	}
	return &noTrash{err}
}

// prepare makes sure that a trash is there and belongs to the user alone.
func (t *Trash) prepare(ctx context.Context, at *folder) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	err, known := t.ready[at.dir]
	if known {
		return err
	}
	if at.top == "" {
		err = t.makeAll(ctx, path.Dir(at.dir))
	}
	for _, dir := range []string{at.dir, at.files, at.infos} {
		if err == nil {
			err = t.own(ctx, dir, true)
		}
	}
	if err != nil {
		err = unusable(ctx, err)
	}
	if err == nil || errors.Is(err, ErrNone) {
		t.ready[at.dir] = err
	}
	return err
}

// makeAll makes dir with the folders above it. These may be links.
func (t *Trash) makeAll(ctx context.Context, dir string) error {
	info, err := t.files.Stat(ctx, dir)
	switch {
	case err == nil && info.Mode.IsDir():
		return nil
	case err == nil:
		return &fsys.Error{Op: fsys.OpMkdir, Path: dir, Kind: fsys.ErrExist}
	case !errors.Is(err, fsys.ErrNotExist) || dir == "/":
		return err
	}
	if err := t.makeAll(ctx, path.Dir(dir)); err != nil {
		return err
	}
	if err := t.files.Mkdir(ctx, dir, 0o700); !errors.Is(err, fsys.ErrExist) {
		return err
	}
	return nil
}

// own checks that dir is a folder of the user and no link. With make it makes a missing one.
func (t *Trash) own(ctx context.Context, dir string, make bool) error {
	info, err := t.files.Lstat(ctx, dir)
	if make && errors.Is(err, fsys.ErrNotExist) {
		if err := t.files.Mkdir(ctx, dir, 0o700); err != nil && !errors.Is(err, fsys.ErrExist) {
			return err
		}
		// Another user may have been faster.
		info, err = t.files.Lstat(ctx, dir)
	}
	if err != nil {
		return err
	}
	if !info.Mode.IsDir() || info.UID != t.uid {
		return &fsys.Error{Op: fsys.OpLstat, Path: dir, Err: ErrForeign}
	}
	return nil
}

// nameIn is the nth name to try for an entry. It leaves room for the ending of the information.
func nameIn(name string, n int, folder bool) string {
	const room = 255 - len(infoEnding)
	ending, mark := "", ""
	if !folder {
		ending = path.Ext(strings.TrimLeft(name, "."))
	}
	switch {
	case n > 20:
		mark = "." + rand.Text()[:10] // a folder full of the same name
	case n > 1:
		mark = fmt.Sprintf(".%d", n)
	}
	if len(ending) > 32 {
		ending = ""
	}
	stem := strings.TrimSuffix(name, ending)
	if over := len(stem) + len(mark) + len(ending) - room; over > 0 {
		stem = strings.ToValidUTF8(stem[:len(stem)-over], "")
	}
	return stem + mark + ending
}

func within(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+"/")
}
