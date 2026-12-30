package archive

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/fileretry"
)

// DefaultTempPrefix is what LocalOptions.TempPrefix is where nothing else is set.
const DefaultTempPrefix = ".archive-"

// LocalOptions tune OpenLocal. The zero value is safe.
type LocalOptions struct {
	// TempPrefix begins the name of a temporary folder, which goes on with random characters and ".tmp". Empty means
	// DefaultTempPrefix.
	TempPrefix string
}

// Local is a folder of this device as a Source and a Target. No call leads out of the folder, also not through a link
// that is put into it at the same time. It is safe for concurrent use.
type Local struct {
	root   *os.Root
	prefix string
	owners owners
}

var (
	_ Source = (*Local)(nil)
	_ Target = (*Local)(nil)
)

// OpenLocal opens the folder dir. It follows links in the path to it. Close it after the last use.
func OpenLocal(dir string, opts LocalOptions) (*Local, error) {
	prefix := opts.TempPrefix
	if prefix == "" {
		prefix = DefaultTempPrefix
	}
	if strings.ContainsAny(prefix, "/\x00") || windowsName(prefix+"x.tmp") != nil {
		return nil, fmt.Errorf("archive: the prefix %q is no part of a name", prefix)
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, failed("open", dir, err)
	}
	return &Local{root: root, prefix: prefix}, nil
}

// Close ends the use of the folder.
func (l *Local) Close() error { return l.root.Close() }

// WindowsNames implements Target.
func (l *Local) WindowsNames() bool { return runtime.GOOS == "windows" }

// Lstat implements Source and Target.
func (l *Local) Lstat(ctx context.Context, name string) (Info, error) {
	at, err := native(ctx, name)
	if err != nil {
		return Info{}, failed("look up", name, err)
	}
	st, err := l.root.Lstat(at)
	if err != nil {
		return Info{}, failed("look up", name, err)
	}
	info := infoOf(st)
	info.Name = path.Base(name)
	info.User, info.Group = l.owners.names(info)
	if info.Mode.Type() == fs.ModeSymlink {
		link, err := l.root.Readlink(at)
		if err != nil {
			return Info{}, failed("read link", name, err)
		}
		info.Link = filepath.ToSlash(link)
	}
	return info, nil
}

// List implements Source.
func (l *Local) List(ctx context.Context, name string) ([]Info, error) {
	at, err := native(ctx, name)
	if err != nil {
		return nil, failed("list", name, err)
	}
	dir, err := l.root.OpenFile(at, os.O_RDONLY|noBlock, 0)
	if err != nil {
		return nil, failed("list", name, err)
	}
	defer func() { _ = dir.Close() }()
	kids, err := dir.Readdirnames(-1)
	if err != nil {
		return nil, failed("list", name, err)
	}
	out := make([]Info, 0, len(kids))
	for _, kid := range kids {
		info, err := l.Lstat(ctx, path.Join(name, kid))
		if errors.Is(err, fs.ErrNotExist) {
			continue // it is gone meanwhile
		}
		if err != nil {
			return nil, err
		}
		out = append(out, info)
	}
	return out, nil
}

// Open implements Source. It follows no link at the end of name; use OSFile where one may be there.
func (l *Local) Open(ctx context.Context, name string) (File, error) {
	at, err := native(ctx, name)
	if err != nil {
		return nil, failed("open", name, err)
	}
	return openRegular(l.root, at, name)
}

// openRegular looks before it opens, because opening a device can already have an effect, and again after it, because
// the name may have changed hands.
func openRegular(root *os.Root, at, name string) (File, error) {
	was, err := root.Lstat(at)
	if err == nil && !was.Mode().IsRegular() {
		err = errors.ErrUnsupported
	}
	if err != nil {
		return nil, failed("open", name, err)
	}
	f, err := root.OpenFile(at, os.O_RDONLY|noBlock, 0)
	if err != nil {
		return nil, failed("open", name, err)
	}
	now, err := f.Stat()
	if err == nil && !os.SameFile(was, now) {
		err = ErrChanged
	}
	if err != nil {
		_ = f.Close()
		return nil, failed("open", name, err)
	}
	return OSFile(f), nil
}

// OSFile is an open file of this device, such as an archive that lies anywhere. Its Close closes f.
func OSFile(f *os.File) File { return osFile{f} }

type osFile struct{ f *os.File }

func (f osFile) ReadAt(ctx context.Context, p []byte, off int64) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	n, err := f.f.ReadAt(p, off)
	if err != nil && err != io.EOF {
		err = failed("read", f.f.Name(), err)
	}
	return n, err
}

func (f osFile) Stat(ctx context.Context) (Info, error) {
	if err := ctx.Err(); err != nil {
		return Info{}, err
	}
	st, err := f.f.Stat()
	if err != nil {
		return Info{}, failed("look up", f.f.Name(), err)
	}
	return infoOf(st), nil
}

func (f osFile) Close() error { return f.f.Close() }

func infoOf(st fs.FileInfo) Info {
	info := Info{Name: st.Name(), Size: st.Size(), Mode: st.Mode(), ModTime: st.ModTime()}
	info.UID, info.GID = ownerOf(st)
	return info
}

// owners keeps the names of owners and groups, which are slow to look up.
type owners struct{ users, groups sync.Map }

func (o *owners) names(info Info) (user, group string) {
	keep := func(known *sync.Map, id int, find func(int) string) string {
		if id < 0 {
			return ""
		}
		name, ok := known.Load(id)
		if !ok {
			name, _ = known.LoadOrStore(id, find(id))
		}
		return name.(string)
	}
	return keep(&o.users, info.UID, userName), keep(&o.groups, info.GID, groupName)
}

// native is name as the system writes it, where that stays in a folder.
func native(ctx context.Context, name string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	at := filepath.FromSlash(name)
	if !filepath.IsLocal(at) || strings.ContainsRune(at, 0) {
		return "", fs.ErrInvalid
	}
	return at, nil
}

// failed quotes name, which the errors of os do not.
func failed(op, name string, err error) error {
	if err == nil {
		return nil
	}
	var p *fs.PathError
	var l *os.LinkError
	var s *os.SyscallError
	for {
		switch {
		case errors.As(err, &p):
			err = p.Err
		case errors.As(err, &l):
			err = l.Err
		case errors.As(err, &s):
			err = s.Err
		default:
			return fmt.Errorf("%s %q: %w", op, name, err)
		}
	}
}

// move gives the entry from in the folder in, a folder or a file, the name to in l, without replacing anything. dir is
// the name of in below l.
func (l *Local) move(in *os.Root, dir, from, to string, folder bool) error {
	if _, err := l.root.Lstat(to); err == nil {
		return fs.ErrExist
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return fileretry.Do(func() error { return l.moveNew(in, dir, from, to, folder) }, fileretry.Options{Transient: fileretry.Transient})
}

// Stage implements Target.
func (l *Local) Stage(ctx context.Context) (Stage, error) {
	outer := l.prefix + rand.Text() + ".tmp"
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := l.root.Mkdir(outer, 0o700); err != nil {
		return nil, failed("make folder", outer, err)
	}
	s := &localStage{l: l, outer: outer}
	var err error
	if s.holder, err = l.root.OpenRoot(outer); err == nil {
		if err = s.holder.Mkdir(stageFolder, 0o777); err == nil {
			s.root, err = s.holder.OpenRoot(stageFolder)
		}
		if err != nil {
			_ = s.holder.Close()
		}
	}
	if err != nil {
		_ = l.root.RemoveAll(outer)
		return nil, failed("make folder", outer, err)
	}
	return s, nil
}

// stageFolder is the folder that gets its name, in the one that keeps others out.
const stageFolder = "out"

type localStage struct {
	l     *Local
	outer string
	// holder is the folder outer, kept open so that nothing that takes its name gets to the target.
	holder *os.Root
	// root is the new folder, so that no link in it leads out of it.
	root *os.Root

	mu sync.Mutex
	// restricted are the names whose rights may keep Discard from its work, the deepest first.
	restricted []string
}

// do runs change with name as the system writes it.
func (s *localStage) do(ctx context.Context, op, name string, change func(at string) error) error {
	at, err := native(ctx, name)
	if err == nil {
		err = change(at)
	}
	return failed(op, name, err)
}

func (s *localStage) Mkdir(ctx context.Context, name string, perm fs.FileMode) error {
	return s.do(ctx, "make folder", name, func(at string) error { return s.root.Mkdir(at, perm.Perm()) })
}

func (s *localStage) Create(ctx context.Context, name string, perm fs.FileMode, content io.Reader) error {
	return s.do(ctx, "create", name, func(at string) error {
		f, err := s.root.OpenFile(at, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm.Perm())
		if err != nil {
			return err
		}
		_, err = io.Copy(f, content)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		return err
	})
}

func (s *localStage) Open(ctx context.Context, name string) (File, error) {
	at, err := native(ctx, name)
	if err != nil {
		return nil, failed("open", name, err)
	}
	return openRegular(s.root, at, name)
}

func (s *localStage) Symlink(ctx context.Context, target, name string) error {
	return s.do(ctx, "link", name, func(at string) error {
		err := s.root.Symlink(filepath.FromSlash(target), at)
		if noLinks(err) {
			err = fmt.Errorf("%w: the system lets this user make no links", errors.ErrUnsupported)
		}
		return err
	})
}

func (s *localStage) SetModTime(ctx context.Context, name string, t time.Time) error {
	return s.do(ctx, "set time", name, func(at string) error { return s.root.Chtimes(at, time.Time{}, t) })
}

func (s *localStage) Restrict(ctx context.Context, name string, perm fs.FileMode) error {
	if runtime.GOOS == "windows" {
		return nil // its rights are others
	}
	return s.do(ctx, "restrict", name, func(at string) error {
		st, err := s.root.Lstat(at)
		if err != nil {
			return err
		}
		s.mu.Lock()
		s.restricted = append(s.restricted, at)
		s.mu.Unlock()
		return s.root.Chmod(at, st.Mode().Perm()&perm)
	})
}

func (s *localStage) Publish(ctx context.Context, name string) error {
	return s.do(ctx, "create", name, func(at string) error {
		if !oneName(name) {
			return fs.ErrInvalid
		}
		// Windows moves no folder that is open.
		_ = s.root.Close()
		err := s.l.move(s.holder, s.outer, stageFolder, at, true)
		if err == nil {
			s.restricted = nil
		}
		return err
	})
}

func (s *localStage) PublishFile(ctx context.Context, from, name string) error {
	return s.do(ctx, "create", name, func(at string) error {
		if !oneName(from) || !oneName(name) {
			return fs.ErrInvalid
		}
		return s.l.move(s.root, filepath.Join(s.outer, stageFolder), from, at, false)
	})
}

// Discard does not look at ctx, as the system calls of this device do not wait for anybody.
func (s *localStage) Discard(context.Context) error {
	_ = s.root.Close()
	_ = s.holder.Close()
	for i := len(s.restricted) - 1; i >= 0; i-- {
		_ = s.l.root.Chmod(filepath.Join(s.outer, stageFolder, s.restricted[i]), 0o700)
	}
	err := fileretry.Do(func() error { return s.l.root.RemoveAll(s.outer) }, fileretry.Options{Transient: fileretry.Transient})
	return failed("remove", s.outer, err)
}
