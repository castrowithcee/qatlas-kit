package sftp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/pkg/sftp"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// Host starts the service and runs commands.
type Host interface {
	// Serve starts the service and returns its input and output. Closing them ends it. It may need a login first.
	Serve(ctx context.Context) (io.ReadWriteCloser, error)
	fsys.Runner
}

// Options is what an application chooses for New. Exactly one of Host and Stream is set.
type Options struct {
	// Host starts the service with the first call and again after it has ended.
	Host Host
	// Stream is the input and output of a service that already runs, such as the one sudosftp.Open returns. Close
	// makes a pending Read and Write return.
	Stream io.ReadWriteCloser
	// Runner runs the commands of a way over Stream.
	Runner fsys.Runner
	// Root says that the service behind Stream has the rights of root.
	Root bool
	// TempPrefix begins the name of the file Create fills before it appears under its own name.
	TempPrefix fsys.TempPrefix
}

// FS is the way to the files of one host. It is safe for concurrent use.
type FS struct {
	fsys.NoSecurity
	host Host
	// given is the stream of a service that already runs, nil with a host.
	given io.ReadWriteCloser
	run   fsys.Runner
	root  bool
	temp  fsys.TempPrefix
	// turn holds the running service. Who takes it out starts the next one while the others wait.
	turn chan *conn
	// lost is why the given stream never became a service. It is written before the first send on turn.
	lost error
}

// New returns a way. It refuses Options that are contradictory or hold an invalid TempPrefix, and then leaves Stream
// open. Otherwise Close closes Stream.
func New(o Options) (*FS, error) {
	switch {
	case (o.Host == nil) == (o.Stream == nil):
		return nil, fmt.Errorf("%w: exactly one of Host and Stream", fsys.ErrInvalid)
	case o.Stream == nil && (o.Runner != nil || o.Root):
		return nil, fmt.Errorf("%w: Runner and Root belong to a Stream", fsys.ErrInvalid)
	}
	// The host behind SFTP is taken for one without the rules of Windows, see Can.
	if err := o.TempPrefix.Check(false); err != nil {
		return nil, err
	}
	f := &FS{host: o.Host, run: o.Runner, root: o.Root, temp: o.TempPrefix, turn: make(chan *conn, 1)}
	if o.Host != nil {
		f.run = o.Host
		f.turn <- nil
		return f, nil
	}
	f.given = &closedOnce{ReadWriteCloser: o.Stream, close: sync.OnceValue(o.Stream.Close)}
	// No context of a call bounds this, so that giving up one call does not end a service that cannot start again.
	go func() {
		c, err := newConn(context.Background(), f.given)
		f.lost = err
		f.turn <- c
	}()
	return f, nil
}

type closedOnce struct {
	io.ReadWriteCloser
	close func() error
}

func (c *closedOnce) Close() error { return c.close() }

var (
	_ fsys.FS     = (*FS)(nil)
	_ fsys.Rooted = (*FS)(nil)
)

// Root reports Options.Root.
func (f *FS) Root() bool { return f.root }

// Can is true for everything but more rights and what only Windows has, because any OpenSSH of the last ten years offers
// it. Commands need a Runner.
func (f *FS) Can(c fsys.Capability) bool {
	if c == fsys.CanRun {
		return f.run != nil
	}
	return c != fsys.CanRoot && c != fsys.WindowsNames && c != fsys.CanSecurity
}

// Close ends the service.
func (f *FS) Close() {
	if f.given != nil {
		// First, because it also ends a start that still waits for the service.
		_ = f.given.Close()
	}
	c := <-f.turn
	if c != nil {
		c.end(nil)
	}
	f.turn <- c
}

// Run uses the Runner or the Host. Its rights are those of the runner, not those of a Stream.
func (f *FS) Run(ctx context.Context, c fsys.Command) (int, error) {
	if f.run == nil {
		program := ""
		if len(c.Args) > 0 {
			program = c.Args[0]
		}
		if err := ctx.Err(); err != nil {
			return 0, (*conn)(nil).fail(fsys.OpRun, program, err)
		}
		return 0, unsupported(fsys.OpRun, program)
	}
	return f.run.Run(ctx, c)
}

// allowed refuses a call that asks for the rights of the user where the service only has those of root.
func (f *FS) allowed(ctx context.Context, op fsys.Op, name string) error {
	if f.root && fsys.WithOwnRights(ctx) {
		return &fsys.Error{Op: op, Path: name, Kind: fsys.ErrUnsupported, Err: errors.New("this way has only the rights of root")}
	}
	return nil
}

// begin checks the path and returns the running service.
func (f *FS) begin(ctx context.Context, op fsys.Op, name string) (*conn, error) {
	if err := fsys.CheckPath(op, name); err != nil {
		return nil, err
	}
	return f.conn(ctx, op, name)
}

func (f *FS) conn(ctx context.Context, op fsys.Op, name string) (*conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, (*conn)(nil).fail(op, name, err)
	}
	if err := f.allowed(ctx, op, name); err != nil {
		return nil, err
	}
	var c *conn
	select {
	case c = <-f.turn:
	case <-ctx.Done():
		return nil, (*conn)(nil).fail(op, name, ctx.Err())
	}
	defer func() { f.turn <- c }()
	if c != nil && c.alive() {
		return c, nil
	}
	if f.host == nil {
		return nil, &fsys.Error{Op: op, Path: name, Kind: fsys.ErrDisconnected, Err: f.lost}
	}
	c = nil
	stream, err := f.host.Serve(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil, (*conn)(nil).fail(op, name, ctx.Err())
		}
		return nil, &fsys.Error{Op: op, Path: name, Kind: fsys.ErrDisconnected, Err: err}
	}
	started, err := newConn(ctx, stream)
	if err != nil {
		if ctx.Err() != nil {
			return nil, (*conn)(nil).fail(op, name, ctx.Err())
		}
		return nil, &fsys.Error{Op: op, Path: name, Err: fmt.Errorf("the host offers no files over SFTP: %w", err)}
	}
	c = started
	return c, nil
}

func (f *FS) Home(ctx context.Context) (string, error) {
	c, err := f.conn(ctx, fsys.OpHome, "")
	if err != nil {
		return "", err
	}
	// The service starts in the home directory.
	home, err := await(ctx, c, func() (string, error) { return c.client.RealPath(".") }, nil)
	if err != nil {
		return "", c.fail(fsys.OpHome, "", err)
	}
	return home, fsys.CheckPath(fsys.OpHome, home)
}

func (f *FS) Stat(ctx context.Context, name string) (fsys.Info, error) {
	c, err := f.begin(ctx, fsys.OpStat, name)
	if err != nil {
		return fsys.Info{}, err
	}
	info, err := f.stat(ctx, c, name)
	return info, c.fail(fsys.OpStat, name, err)
}

func (f *FS) stat(ctx context.Context, c *conn, name string) (fsys.Info, error) {
	st, err := await(ctx, c, func() (fs.FileInfo, error) { return c.client.Stat(name) }, nil)
	if err != nil {
		return fsys.Info{}, err
	}
	infos := []fsys.Info{infoOf(path.Base(name), st)}
	f.addNames(ctx, c, infos)
	return infos[0], nil
}

func (f *FS) Lstat(ctx context.Context, name string) (fsys.Info, error) {
	c, err := f.begin(ctx, fsys.OpLstat, name)
	if err != nil {
		return fsys.Info{}, err
	}
	st, err := await(ctx, c, func() (fs.FileInfo, error) { return c.client.Lstat(name) }, nil)
	if err != nil {
		return fsys.Info{}, c.fail(fsys.OpLstat, name, err)
	}
	infos := []fsys.Info{infoOf(path.Base(name), st)}
	if infos[0].Mode&fs.ModeSymlink != 0 {
		infos[0].Link, err = await(ctx, c, func() (string, error) { return c.client.ReadLink(name) }, nil)
	}
	f.addNames(ctx, c, infos)
	return infos[0], c.fail(fsys.OpLstat, name, err)
}

// exists reports whether something has the name, be it a link that leads nowhere.
func (c *conn) exists(ctx context.Context, name string) bool {
	_, err := await(ctx, c, func() (fs.FileInfo, error) { return c.client.Lstat(name) }, nil)
	return err == nil
}

// askExists is exists beside another request, which saves the time of one question and answer.
func (c *conn) askExists(ctx context.Context, name string) <-chan bool {
	got := make(chan bool, 1)
	go func() { got <- c.exists(ctx, name) }()
	return got
}

func infoOf(name string, st fs.FileInfo) fsys.Info {
	info := fsys.Info{Name: name, Size: max(st.Size(), 0), Mode: st.Mode(), ModTime: st.ModTime()}
	if sys, ok := st.Sys().(*sftp.FileStat); ok {
		info.UID, info.GID = int(sys.UID), int(sys.GID)
	}
	return info
}

func (f *FS) ReadLink(ctx context.Context, name string) (string, error) {
	c, err := f.begin(ctx, fsys.OpReadLink, name)
	if err != nil {
		return "", err
	}
	target, err := await(ctx, c, func() (string, error) { return c.client.ReadLink(name) }, nil)
	return target, c.fail(fsys.OpReadLink, name, err)
}

func (f *FS) Space(ctx context.Context, name string) (fsys.Space, error) {
	c, err := f.begin(ctx, fsys.OpSpace, name)
	if err != nil {
		return fsys.Space{}, err
	}
	st, err := await(ctx, c, func() (*sftp.StatVFS, error) { return c.client.StatVFS(name) }, nil)
	if err != nil {
		return fsys.Space{}, c.fail(fsys.OpSpace, name, err)
	}
	total := product(st.Blocks, st.Frsize)
	return fsys.Space{Total: total, Free: min(product(st.Bavail, st.Frsize), total)}, nil
}

// product multiplies numbers of the host, which may be anything.
func product(a, b uint64) int64 {
	if b != 0 && a > math.MaxInt64/b {
		return math.MaxInt64
	}
	return int64(a * b)
}

func (f *FS) Remove(ctx context.Context, name string) error {
	c, err := f.begin(ctx, fsys.OpRemove, name)
	if err != nil {
		return err
	}
	err = do(ctx, c, func() error { return c.client.Remove(name) })
	if statusOf(err) == codeFailure {
		if l, lerr := f.list(ctx, c, name); lerr == nil {
			infos, _ := l.Next(ctx)
			_ = l.Close()
			if len(infos) > 0 {
				return &fsys.Error{Op: fsys.OpRemove, Path: name, Kind: fsys.ErrNotEmpty}
			}
		}
	}
	return c.fail(fsys.OpRemove, name, err)
}

func (f *FS) Mkdir(ctx context.Context, name string, perm fs.FileMode) error {
	c, err := f.begin(ctx, fsys.OpMkdir, name)
	if err != nil {
		return err
	}
	c.modes.Store(name, uint32(perm.Perm()))
	err = do(ctx, c, func() error { return c.client.Mkdir(name) })
	return f.taken(ctx, c, fsys.OpMkdir, name, name, err)
}

func (f *FS) Symlink(ctx context.Context, target, name string) error {
	c, err := f.begin(ctx, fsys.OpSymlink, name)
	if err != nil {
		return err
	}
	err = do(ctx, c, func() error { return c.client.Symlink(target, name) })
	return f.taken(ctx, c, fsys.OpSymlink, name, name, err)
}

// taken finds out whether a call for name failed because something has the name it makes.
func (f *FS) taken(ctx context.Context, c *conn, op fsys.Op, name, makes string, err error) error {
	if statusOf(err) == codeFailure {
		if c.exists(ctx, makes) {
			return &fsys.Error{Op: op, Path: name, Kind: fsys.ErrExist}
		}
		if !utf8.ValidString(makes) {
			// macOS takes no such name, and the service has no code for that.
			return &fsys.Error{Op: op, Path: name, Kind: fsys.ErrInvalid}
		}
	}
	return c.fail(op, name, err)
}

func (f *FS) Chmod(ctx context.Context, name string, mode fs.FileMode) error {
	c, err := f.begin(ctx, fsys.OpChmod, name)
	if err != nil {
		return err
	}
	return c.fail(fsys.OpChmod, name, do(ctx, c, func() error { return c.client.Chmod(name, mode) }))
}

func (f *FS) Chown(ctx context.Context, name string, uid, gid int) error {
	c, err := f.begin(ctx, fsys.OpChown, name)
	if err != nil {
		return err
	}
	// OpenSSH passes -1 on to the system, which then keeps the present one.
	return c.fail(fsys.OpChown, name, do(ctx, c, func() error { return c.client.Chown(name, uid, gid) }))
}

func (f *FS) SetModTime(ctx context.Context, name string, t time.Time) error {
	c, err := f.begin(ctx, fsys.OpSetModTime, name)
	if err != nil {
		return err
	}
	return c.fail(fsys.OpSetModTime, name, c.setModTime(ctx, name, t))
}

// setModTime also sends the time of the last access, because the protocol has both or none.
func (c *conn) setModTime(ctx context.Context, name string, t time.Time) error {
	return do(ctx, c, func() error {
		st, err := c.client.Stat(name)
		if err != nil {
			return err
		}
		access := t
		if sys, ok := st.Sys().(*sftp.FileStat); ok {
			access = sys.AccessTime()
		}
		return c.client.Chtimes(name, access, t)
	})
}

func (f *FS) Rename(ctx context.Context, from, to string) error {
	if err := fsys.CheckPath(fsys.OpRename, to); err != nil {
		return err
	}
	c, err := f.begin(ctx, fsys.OpRename, from)
	if err != nil {
		return err
	}
	switch {
	case !c.exists(ctx, to):
		return f.renameFree(ctx, c, fsys.OpRename, from, to)
	case !f.otherCase(ctx, c, from, to):
		return &fsys.Error{Op: fsys.OpRename, Path: from, Kind: fsys.ErrExist}
	}
	return f.renameOver(ctx, c, fsys.OpRename, from, to)
}

// renameFree moves from to a name that was free a moment ago. The plain rename of OpenSSH links a file to its new
// name and so never replaces one. For a directory the host looks first, as the caller has, so something made in that
// moment could only be replaced if it is an empty directory.
func (f *FS) renameFree(ctx context.Context, c *conn, op fsys.Op, from, to string) error {
	err := do(ctx, c, func() error { return c.client.Rename(from, to) })
	switch statusOf(err) {
	case codePermission, codeFailure:
	default:
		return c.fail(op, from, err)
	}
	if c.exists(ctx, to) {
		return &fsys.Error{Op: op, Path: from, Kind: fsys.ErrExist}
	}
	return f.renameReserved(ctx, c, op, from, to)
}

// renameReserved is for files the host cannot link: Linux refuses that for files of others, and some file systems know
// no links. It takes the new name with an empty file, which fails if something has it, and then replaces only that.
func (f *FS) renameReserved(ctx context.Context, c *conn, op fsys.Op, from, to string) error {
	st, err := await(ctx, c, func() (fs.FileInfo, error) { return c.client.Lstat(from) }, nil)
	if err != nil {
		return c.fail(op, from, err)
	}
	if !st.IsDir() {
		h, err := await(ctx, c, func() (*sftp.File, error) { return c.client.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL) },
			func(h *sftp.File) { closeFile(h); _ = c.client.Remove(to) })
		if err != nil {
			return f.taken(ctx, c, op, from, to, err)
		}
		closeFile(h)
	}
	err = f.renameOver(ctx, c, op, from, to)
	if err != nil && !st.IsDir() {
		clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanUpTime)
		defer cancel()
		_ = do(clean, c, func() error { return c.client.Remove(to) })
	}
	return err
}

// otherCase reports whether from and to name one entry of a file system that ignores case.
func (f *FS) otherCase(ctx context.Context, c *conn, from, to string) bool {
	a, b := path.Base(from), path.Base(to)
	if a == b || !strings.EqualFold(a, b) || path.Dir(from) != path.Dir(to) {
		return false
	}
	l, err := f.list(ctx, c, path.Dir(from))
	if err != nil {
		return false
	}
	defer l.Close()
	for {
		infos, err := l.Next(ctx)
		for _, info := range infos {
			if info.Name == b {
				return false
			}
		}
		if err != nil {
			return err == io.EOF
		}
	}
}

func (f *FS) RenameOver(ctx context.Context, from, to string) error {
	if err := fsys.CheckPath(fsys.OpRename, to); err != nil {
		return err
	}
	c, err := f.begin(ctx, fsys.OpRename, from)
	if err != nil {
		return err
	}
	return f.renameOver(ctx, c, fsys.OpRename, from, to)
}

func (f *FS) renameOver(ctx context.Context, c *conn, op fsys.Op, from, to string) error {
	err := do(ctx, c, func() error { return c.client.PosixRename(from, to) })
	if statusOf(err) != codeFailure {
		return c.fail(op, from, err)
	}
	st, serr := await(ctx, c, func() (fs.FileInfo, error) { return c.client.Lstat(to) }, nil)
	if serr == nil && st.IsDir() {
		return &fsys.Error{Op: op, Path: from, Kind: fsys.ErrExist}
	}
	if !c.sameDevice(ctx, path.Dir(from), path.Dir(to)) {
		return unsupported(op, from)
	}
	return c.fail(op, from, err)
}

func (c *conn) sameDevice(ctx context.Context, a, b string) bool {
	one, err := await(ctx, c, func() (*sftp.StatVFS, error) { return c.client.StatVFS(a) }, nil)
	two, err2 := await(ctx, c, func() (*sftp.StatVFS, error) { return c.client.StatVFS(b) }, nil)
	return errors.Join(err, err2) != nil || one.Fsid == two.Fsid
}
