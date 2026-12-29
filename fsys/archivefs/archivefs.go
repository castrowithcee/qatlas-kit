package archivefs

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	kit "github.com/castrowithcee/qatlas-kit/archive"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// What is wrong with an archive or an entry; test for them with errors.Is.
var (
	ErrDamaged = kit.ErrDamaged
	// ErrEncrypted comes with fsys.ErrUnsupported when an entry needs a password.
	ErrEncrypted = kit.ErrEncrypted
	// ErrTooLarge comes with fsys.ErrUnsupported when an archive or an entry goes beyond the limits of the options.
	ErrTooLarge = kit.ErrTooLarge
	// ErrUnsafe comes with fsys.ErrUnsupported for an entry whose place is not allowed.
	ErrUnsafe = kit.ErrUnsafe
	// ErrReadOnly comes with fsys.ErrUnsupported for a change or a command in an archive.
	ErrReadOnly = errors.New("an archive is open for reading only")

	errNone = errors.New("no archive")
)

type progressKey struct{}

// WithProgress makes calls that have to read through a tar archive report how far they are in the packed file.
func WithProgress(ctx context.Context, report func(done, total int64)) context.Context {
	return context.WithValue(ctx, progressKey{}, report)
}

// Options are what an application chooses for New.
type Options struct {
	// Compressions read tar archives packed otherwise than with gzip.
	Compressions []kit.Compression
	// MaxEntries is how many entries an archive may have, with the folders only the names of others tell of; 0 means
	// kit.DefaultMaxEntries.
	MaxEntries int
	// MaxBytes is how much a packed tar archive may unpack to, with its headers, and how large an entry may be to be
	// opened; 0 means kit.DefaultMaxBytes.
	MaxBytes int64
}

// FS is a way to the files of a host that also leads into archives.
type FS struct {
	fsys.FS
	opts  Options
	cache cache
}

var _ interface {
	fsys.FS
	fsys.Asker
	fsys.Archiver
	fsys.Rooted
	fsys.Summer
} = (*FS)(nil)

// New returns files with the content of archives below their paths. It refuses a negative limit and an incomplete
// compression.
func New(files fsys.FS, o Options) (*FS, error) {
	if o.MaxEntries < 0 || o.MaxBytes < 0 {
		return nil, fmt.Errorf("%w: a limit is negative", fsys.ErrInvalid)
	}
	for _, c := range o.Compressions {
		if c.Format == "" || c.Match == nil || c.NewReader == nil {
			return nil, fmt.Errorf("%w: the compression %q is incomplete", fsys.ErrInvalid, c.Format)
		}
	}
	o.Compressions = slices.Clone(o.Compressions)
	o.MaxEntries = cmp.Or(o.MaxEntries, kit.DefaultMaxEntries)
	o.MaxBytes = cmp.Or(o.MaxBytes, int64(kit.DefaultMaxBytes))
	return &FS{FS: files, opts: o, cache: cache{loading: map[string]chan struct{}{}, shared: &kit.Cache{}}}, nil
}

// kit are the options archives are read with.
func (f *FS) kit() kit.Options {
	return kit.Options{Compressions: f.opts.Compressions, MaxEntries: f.opts.MaxEntries, MaxBytes: f.opts.MaxBytes}
}

// view is an archive that is open for one call, and the path in it.
type view struct {
	ar   *kit.Archive
	file fsys.File
	// version is the state of the archive that ar was read from.
	version fsys.Version
	op      fsys.Op
	name    string
	rest    string
}

func (v *view) close() { _ = v.file.Close() }

func (v *view) fail(kind, err error) error {
	return &fsys.Error{Op: v.op, Path: v.name, Kind: kind, Err: err}
}

func (v *view) translate(err error) error { return Translate(v.op, v.name, err) }

// info describes the entry of the view, a link at its end itself unless follow is set.
func (v *view) info(ctx context.Context, follow bool) (fsys.Info, error) {
	describe := v.ar.Lstat
	if follow {
		describe = v.ar.Stat
	}
	info, err := describe(ctx, v.rest)
	if err != nil {
		return fsys.Info{}, v.translate(err)
	}
	return FromKit(info), nil
}

// read runs outer, the call of the way below, unless name lies in an archive. Then it runs inner, which closes the view
// unless it returns nil and keeps it.
func (f *FS) read(ctx context.Context, op fsys.Op, name string, outer func() error, inner func(*view) error) error {
	if err := fsys.CheckPath(op, name); err != nil {
		return err
	}
	if at := f.cache.known(op, name); at != "" {
		v, err := f.enter(ctx, op, name, at)
		if err == nil {
			return inner(v)
		}
		gone := errors.Is(err, fsys.ErrNotExist) || errors.Is(err, fsys.ErrUnsupported) || errors.Is(err, errNone)
		if !gone {
			return err
		}
	}
	err := outer()
	if !errors.Is(err, fsys.ErrNotExist) {
		return err
	}
	at := f.file(ctx, name, op == fsys.OpList)
	if at == "" {
		return err
	}
	v, failed := f.enter(ctx, op, name, at)
	if errors.Is(failed, errNone) {
		return err
	}
	if failed != nil {
		return failed
	}
	return inner(v)
}

// file returns the regular file that name leads through, or with itself also name, or "".
func (f *FS) file(ctx context.Context, name string, itself bool) string {
	at := name
	if !itself {
		at = parent(name)
	}
	for ; at != ""; at = parent(at) {
		info, err := f.FS.Stat(ctx, at)
		if err == nil && info.Mode.IsRegular() {
			return at
		}
		if !errors.Is(err, fsys.ErrNotExist) {
			return ""
		}
	}
	return ""
}

// parent is name without its last element and "" at the top. It does not clean, as ".." is for the host to follow.
func parent(name string) string {
	return strings.TrimRight(name[:strings.LastIndexByte(name, '/')], "/")
}

func (f *FS) enter(ctx context.Context, op fsys.Op, name, at string) (*view, error) {
	file, err := f.FS.Open(ctx, at)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat(ctx)
	var ar *kit.Archive
	if err == nil {
		ar, err = f.cache.archive(ctx, at, file, info.Version(), f.kit())
	}
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	return &view{ar: ar, file: file, version: info.Version(), op: op, name: name, rest: name[len(at):]}, nil
}

func (f *FS) List(ctx context.Context, name string) (out fsys.Listing, err error) {
	err = f.read(ctx, fsys.OpList, name, func() (err error) {
		out, err = f.FS.List(ctx, name)
		return err
	}, func(v *view) error {
		info, err := v.info(ctx, true)
		if err == nil && !info.Mode.IsDir() {
			err = v.fail(fsys.ErrNotExist, nil)
		}
		if err != nil {
			v.close()
			return err
		}
		out = &listing{view: v}
		return nil
	})
	return out, err
}

const partSize = 512

type listing struct {
	view *view
	// rest are the entries still to give once read is set.
	rest []kit.Info
	read bool
}

func (l *listing) Next(ctx context.Context) ([]fsys.Info, error) {
	if err := ctx.Err(); err != nil {
		return nil, l.view.fail(nil, err)
	}
	if !l.read {
		all, err := l.view.ar.List(ctx, l.view.rest)
		if err != nil {
			return nil, l.view.translate(err)
		}
		l.rest, l.read = all, true
	}
	if len(l.rest) == 0 {
		return nil, io.EOF
	}
	part := make([]fsys.Info, min(partSize, len(l.rest)))
	for i := range part {
		part[i] = FromKit(l.rest[i])
	}
	l.rest = l.rest[len(part):]
	return part, nil
}

func (l *listing) Close() error { return l.view.file.Close() }

func (f *FS) Stat(ctx context.Context, name string) (fsys.Info, error) {
	return f.describe(ctx, fsys.OpStat, name, f.FS.Stat, true)
}

func (f *FS) Lstat(ctx context.Context, name string) (fsys.Info, error) {
	return f.describe(ctx, fsys.OpLstat, name, f.FS.Lstat, false)
}

func (f *FS) describe(ctx context.Context, op fsys.Op, name string, below func(context.Context, string) (fsys.Info, error),
	follow bool) (info fsys.Info, err error) {
	err = f.read(ctx, op, name, func() (err error) {
		info, err = below(ctx, name)
		return err
	}, func(v *view) (err error) {
		defer v.close()
		if info, err = v.info(ctx, follow); err == nil {
			info.Name = path.Base(name)
		}
		return err
	})
	return info, err
}

func (f *FS) ReadLink(ctx context.Context, name string) (target string, err error) {
	err = f.read(ctx, fsys.OpReadLink, name, func() (err error) {
		target, err = f.FS.ReadLink(ctx, name)
		return err
	}, func(v *view) error {
		defer v.close()
		info, err := v.info(ctx, false)
		if err == nil && info.Mode.Type() != fs.ModeSymlink {
			err = v.fail(fsys.ErrInvalid, nil)
		}
		if err == nil && info.Link == "" {
			err = v.fail(nil, ErrDamaged)
		}
		target = info.Link
		return err
	})
	return target, err
}

func (f *FS) Open(ctx context.Context, name string) (out fsys.File, err error) {
	err = f.read(ctx, fsys.OpOpen, name, func() (err error) {
		out, err = f.FS.Open(ctx, name)
		return err
	}, func(v *view) error {
		in, err := v.ar.Open(ctx, v.rest)
		if err != nil {
			v.close()
			return v.translate(err)
		}
		info, err := in.Stat(ctx)
		if err == nil && info.Size > f.opts.MaxBytes {
			err = ErrTooLarge
		}
		if err != nil {
			_ = in.Close()
			v.close()
			return v.translate(err)
		}
		out = &file{view: v, in: in, size: info.Size}
		return nil
	})
	return out, err
}

// file is an entry open for reading.
type file struct {
	view *view
	in   kit.File
	size int64
}

func (f *file) ReadAt(ctx context.Context, p []byte, off int64) (int, error) {
	n, err := f.in.ReadAt(ctx, p, off)
	// A look at the archive for every block would cost a distant host a round trip each, so it is taken where the reader
	// learns that something is wrong or that it has all.
	if err != nil || off+int64(n) >= f.size {
		if now, failed := f.view.file.Stat(ctx); failed == nil && !now.Version().Same(f.view.version) {
			return 0, &fsys.Error{Op: fsys.OpRead, Path: f.view.name, Kind: fsys.ErrChanged}
		}
	}
	if err != nil && err != io.EOF {
		err = Translate(fsys.OpRead, f.view.name, err)
	}
	return n, err
}

func (f *file) Stat(ctx context.Context) (fsys.Info, error) {
	info, err := f.in.Stat(ctx)
	if err != nil {
		return fsys.Info{}, Translate(fsys.OpStat, f.view.name, err)
	}
	return FromKit(info), nil
}

func (f *file) Close() error {
	err := f.in.Close()
	f.view.close()
	return err
}

func (f *FS) Space(ctx context.Context, name string) (space fsys.Space, err error) {
	space, err = f.FS.Space(ctx, name)
	return space, f.refuse(ctx, fsys.OpSpace, err, name)
}

// Security refuses an entry of an archive, which has no rights of Windows.
func (f *FS) Security(ctx context.Context, name string) (fsys.Security, error) {
	s, err := f.FS.Security(ctx, name)
	return s, f.refuse(ctx, fsys.OpSecurity, err, name)
}

// SetSecurity is refused for an entry of an archive.
func (f *FS) SetSecurity(ctx context.Context, name string, was, now fsys.Security) error {
	return f.refuse(ctx, fsys.OpSetSecurity, f.FS.SetSecurity(ctx, name, was, now), name)
}

// Root implements fsys.Rooted, false where the way below is none.
func (f *FS) Root() bool {
	r, ok := f.FS.(fsys.Rooted)
	return ok && r.Root()
}

// Allow implements fsys.Asker.
func (f *FS) Allow(ctx context.Context, name string) error { return fsys.Allow(ctx, f.FS, name) }

// Sums implements fsys.Summer where the way below does. An entry of an archive is fsys.ErrUnsupported, so it is read.
func (f *FS) Sums(ctx context.Context, paths []string) ([]fsys.Sum, error) {
	way, ok := f.FS.(fsys.Summer)
	if !ok {
		return nil, &fsys.Error{Op: fsys.OpRead, Kind: fsys.ErrUnsupported}
	}
	sums, err := way.Sums(ctx, paths)
	for i, s := range sums {
		if errors.Is(s.Err, fsys.ErrNotExist) && slices.Contains(paths, s.Path) && f.ArchiveOf(ctx, s.Path) != "" {
			sums[i].Err = &fsys.Error{Op: fsys.OpRead, Path: s.Path, Kind: fsys.ErrUnsupported}
		}
	}
	return sums, err
}

// refuse turns the error of a call that failed because one of names lies in an archive into fsys.ErrUnsupported.
func (f *FS) refuse(ctx context.Context, op fsys.Op, err error, names ...string) error {
	if !errors.Is(err, fsys.ErrNotExist) {
		return err
	}
	for _, name := range names {
		if !strings.HasPrefix(name, "/") {
			continue
		}
		at := f.file(ctx, name, false)
		if at == "" {
			continue
		}
		if v, failed := f.enter(ctx, op, name, at); failed == nil {
			v.close()
			return v.fail(fsys.ErrUnsupported, ErrReadOnly)
		}
	}
	return err
}

func (f *FS) Create(ctx context.Context, name string, perm fs.FileMode, content io.Reader) error {
	return f.refuse(ctx, fsys.OpCreate, f.FS.Create(ctx, name, perm, content), name)
}

func (f *FS) Replace(ctx context.Context, name string, content fsys.Content, expected fsys.Version) (fsys.Info, error) {
	info, err := f.FS.Replace(ctx, name, content, expected)
	return info, f.refuse(ctx, fsys.OpReplace, err, name)
}

func (f *FS) Rename(ctx context.Context, from, to string) error {
	return f.refuse(ctx, fsys.OpRename, f.FS.Rename(ctx, from, to), from, to)
}

func (f *FS) RenameOver(ctx context.Context, from, to string) error {
	return f.refuse(ctx, fsys.OpRename, f.FS.RenameOver(ctx, from, to), from, to)
}

func (f *FS) Remove(ctx context.Context, name string) error {
	return f.refuse(ctx, fsys.OpRemove, f.FS.Remove(ctx, name), name)
}

func (f *FS) Mkdir(ctx context.Context, name string, perm fs.FileMode) error {
	return f.refuse(ctx, fsys.OpMkdir, f.FS.Mkdir(ctx, name, perm), name)
}

func (f *FS) Symlink(ctx context.Context, target, name string) error {
	return f.refuse(ctx, fsys.OpSymlink, f.FS.Symlink(ctx, target, name), name)
}

func (f *FS) Chmod(ctx context.Context, name string, mode fs.FileMode) error {
	return f.refuse(ctx, fsys.OpChmod, f.FS.Chmod(ctx, name, mode), name)
}

func (f *FS) Chown(ctx context.Context, name string, uid, gid int) error {
	return f.refuse(ctx, fsys.OpChown, f.FS.Chown(ctx, name, uid, gid), name)
}

func (f *FS) SetModTime(ctx context.Context, name string, t time.Time) error {
	return f.refuse(ctx, fsys.OpSetModTime, f.FS.SetModTime(ctx, name, t), name)
}

// Run refuses a working directory in an archive, the archive itself included.
func (f *FS) Run(ctx context.Context, cmd fsys.Command) (int, error) {
	code, err := f.FS.Run(ctx, cmd)
	if cmd.Dir == "" {
		return code, err
	}
	return code, f.refuse(ctx, fsys.OpRun, err, cmd.Dir+"/.")
}
