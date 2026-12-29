package local

import (
	"context"
	"io/fs"
	"os"
	"os/user"
	"path"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// Options is what an application chooses for New.
type Options struct {
	// TempPrefix begins the name of the file Create fills before it appears under its own name.
	TempPrefix fsys.TempPrefix
}

// FS is the way to this device. It is safe for concurrent use.
type FS struct {
	securer
	users, groups names
	temp          fsys.TempPrefix
	// write stands in for a full disk in tests.
	write func(f *os.File, p []byte, off int64) (int, error)
}

// New returns the way to this device with the rights of the current user. It refuses an invalid Options.TempPrefix.
func New(o Options) (*FS, error) {
	if err := o.TempPrefix.Check(runtime.GOOS == "windows"); err != nil {
		return nil, err
	}
	return &FS{
		temp: o.TempPrefix,
		users: names{find: func(id string) (string, error) {
			u, err := user.LookupId(id)
			if err != nil {
				return "", err
			}
			return u.Username, nil
		}},
		groups: names{find: func(id string) (string, error) {
			g, err := user.LookupGroupId(id)
			if err != nil {
				return "", err
			}
			return g.Name, nil
		}},
		write: (*os.File).WriteAt,
	}, nil
}

var _ fsys.FS = (*FS)(nil)

func (f *FS) Home(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fail(fsys.OpHome, "", err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fail(fsys.OpHome, "", err)
	}
	home = fsys.ParsePath(home)
	return home, fsys.CheckPath(fsys.OpHome, home)
}

func (f *FS) Stat(ctx context.Context, name string) (fsys.Info, error) {
	if err := begin(ctx, fsys.OpStat, name); err != nil {
		return fsys.Info{}, err
	}
	if isTop(name) {
		return top(), nil
	}
	at, err := native(name)
	if err != nil {
		return fsys.Info{}, fail(fsys.OpStat, name, err)
	}
	st, err := os.Stat(at)
	if err != nil {
		return fsys.Info{}, fail(fsys.OpStat, name, err)
	}
	return f.info(path.Base(name), st), nil
}

func (f *FS) Lstat(ctx context.Context, name string) (fsys.Info, error) {
	if err := begin(ctx, fsys.OpLstat, name); err != nil {
		return fsys.Info{}, err
	}
	info, err := f.lstat(name)
	return info, fail(fsys.OpLstat, name, err)
}

func (f *FS) lstat(name string) (fsys.Info, error) {
	if isTop(name) {
		return top(), nil
	}
	at, err := native(name)
	if err != nil {
		return fsys.Info{}, err
	}
	st, err := os.Lstat(at)
	if err != nil {
		return fsys.Info{}, err
	}
	info := f.info(path.Base(name), st)
	if isLink(at, st) {
		info.Mode = info.Mode&^fs.ModeType | fs.ModeSymlink
		info.Link, err = readLink(name, at)
	}
	return info, err
}

func (f *FS) ReadLink(ctx context.Context, name string) (string, error) {
	if err := begin(ctx, fsys.OpReadLink, name); err != nil {
		return "", err
	}
	at, err := native(name)
	if err != nil {
		return "", fail(fsys.OpReadLink, name, err)
	}
	target, err := readLink(name, at)
	return target, fail(fsys.OpReadLink, name, err)
}

func (f *FS) Space(ctx context.Context, name string) (fsys.Space, error) {
	if err := begin(ctx, fsys.OpSpace, name); err != nil {
		return fsys.Space{}, err
	}
	at, err := native(name)
	if err != nil {
		return fsys.Space{}, fail(fsys.OpSpace, name, err)
	}
	space, err := space(at)
	return space, fail(fsys.OpSpace, name, err)
}

func (f *FS) Remove(ctx context.Context, name string) error {
	return do(ctx, fsys.OpRemove, name, nativeEntry, os.Remove)
}

func (f *FS) Mkdir(ctx context.Context, name string, perm fs.FileMode) error {
	return do(ctx, fsys.OpMkdir, name, nativeNew, func(at string) error { return os.Mkdir(at, perm.Perm()) })
}

func (f *FS) Symlink(ctx context.Context, target, name string) error {
	return do(ctx, fsys.OpSymlink, name, nativeNew, func(at string) error { return symlink(target, at) })
}

func (f *FS) Chmod(ctx context.Context, name string, mode fs.FileMode) error {
	return do(ctx, fsys.OpChmod, name, native, func(at string) error { return chmod(at, mode) })
}

func (f *FS) Chown(ctx context.Context, name string, uid, gid int) error {
	return do(ctx, fsys.OpChown, name, native, func(at string) error { return chown(at, uid, gid) })
}

func (f *FS) SetModTime(ctx context.Context, name string, t time.Time) error {
	return do(ctx, fsys.OpSetModTime, name, native, func(at string) error { return os.Chtimes(at, time.Time{}, t) })
}

func (f *FS) Rename(ctx context.Context, from, to string) error {
	return rename(ctx, from, to, renameNew)
}

func (f *FS) RenameOver(ctx context.Context, from, to string) error {
	return rename(ctx, from, to, renameOver)
}

func rename(ctx context.Context, from, to string, call func(from, to string) error) error {
	if err := fsys.CheckPath(fsys.OpRename, to); err != nil {
		return err
	}
	return do(ctx, fsys.OpRename, from, nativeEntry, func(at string) error {
		target, err := nativeNew(to)
		if err != nil {
			return fail(fsys.OpRename, to, err)
		}
		return call(at, target)
	})
}

// names remembers the name of each number, because a lookup reads the user database of the system every time.
type names struct {
	find  func(id string) (string, error)
	known sync.Map
}

func (n *names) name(id int) string {
	if v, ok := n.known.Load(id); ok {
		return v.(string)
	}
	name, err := n.find(strconv.Itoa(id))
	if err != nil {
		name = ""
	}
	n.known.Store(id, name)
	return name
}
