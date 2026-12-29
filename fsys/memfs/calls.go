package memfs

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"path"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

func (f *FS) Can(c fsys.Capability) bool {
	switch c {
	case fsys.WindowsNames:
		return f.Windows
	case fsys.CanSecurity:
		return f.Windows && !f.Lacks[c]
	case fsys.CanRights:
		return !f.Windows && !f.Lacks[c]
	}
	return c != fsys.CanRoot && !f.Lacks[c]
}

func (f *FS) Home(ctx context.Context) (string, error) {
	return HomeDir, f.step(ctx, fsys.OpHome, HomeDir)
}

func (f *FS) List(ctx context.Context, name string) (fsys.Listing, error) {
	l := &listing{fs: f, path: name}
	err := f.call(ctx, fsys.OpList, name, func() error {
		n, err := f.find(name, true)
		if err != nil {
			return err
		}
		if !n.mode.IsDir() {
			return fsys.ErrNotExist
		}
		l.dir, l.names = n, n.names()
		return n.allows(mayRead)
	})
	if err != nil {
		return nil, err
	}
	return l, nil
}

type listing struct {
	fs    *FS
	path  string
	dir   *node
	names []string
}

func (l *listing) Next(ctx context.Context) ([]fsys.Info, error) {
	for len(l.names) > 0 {
		if err := l.fs.step(ctx, fsys.OpList, l.path); err != nil {
			return nil, err
		}
		if part := l.part(); len(part) > 0 {
			return part, nil
		}
	}
	if err := l.fs.step(ctx, fsys.OpList, l.path); err != nil {
		return nil, err
	}
	return nil, io.EOF
}

func (l *listing) part() []fsys.Info {
	l.fs.mu.Lock()
	defer l.fs.mu.Unlock()
	names := l.names[:min(partSize, len(l.names))]
	l.names = l.names[len(names):]
	var part []fsys.Info
	for _, name := range names {
		n := l.dir.children[name]
		switch {
		case n == nil:
		case l.dir.allows(mayEnter) != nil:
			part = append(part, fsys.Info{Name: name, Mode: n.mode.Type(), NameOnly: true})
		default:
			part = append(part, l.fs.info(n, name))
		}
	}
	return part
}

func (l *listing) Close() error { return nil }

func (f *FS) Stat(ctx context.Context, name string) (fsys.Info, error) {
	return f.describe(ctx, fsys.OpStat, name, true)
}

func (f *FS) Lstat(ctx context.Context, name string) (fsys.Info, error) {
	return f.describe(ctx, fsys.OpLstat, name, false)
}

func (f *FS) describe(ctx context.Context, op fsys.Op, name string, follow bool) (info fsys.Info, err error) {
	err = f.call(ctx, op, name, func() error {
		n, err := f.find(name, follow)
		if err == nil {
			info = f.info(n, path.Base(name))
		}
		return err
	})
	return info, err
}

func (f *FS) ReadLink(ctx context.Context, name string) (target string, err error) {
	err = f.call(ctx, fsys.OpReadLink, name, func() error {
		n, err := f.find(name, false)
		if err != nil {
			return err
		}
		if n.mode&fs.ModeSymlink == 0 {
			return fsys.ErrInvalid
		}
		target = n.target
		return nil
	})
	return target, err
}

func (f *FS) Open(ctx context.Context, name string) (fsys.File, error) {
	h := &file{fs: f, path: name}
	err := f.call(ctx, fsys.OpOpen, name, func() (err error) {
		h.node, err = f.regular(name, mayRead)
		return err
	})
	if err != nil {
		return nil, err
	}
	return h, nil
}

func (f *FS) regular(name string, bits fs.FileMode) (*node, error) {
	n, err := f.find(name, true)
	if err != nil {
		return nil, err
	}
	if !n.mode.IsRegular() {
		return nil, fsys.ErrUnsupported
	}
	return n, n.allows(bits)
}

type file struct {
	fs   *FS
	path string
	node *node
}

func (h *file) ReadAt(ctx context.Context, p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, fail(fsys.OpRead, h.path, fsys.ErrInvalid)
	}
	for n := 0; ; {
		if err := h.fs.step(ctx, fsys.OpRead, h.path); err != nil {
			return n, err
		}
		h.fs.mu.Lock()
		m, err := bytes.NewReader(h.node.data).ReadAt(p[n:min(len(p), n+blockSize)], off+int64(n))
		h.fs.mu.Unlock()
		n += m
		if err != nil || n == len(p) {
			return n, err
		}
	}
}

func (h *file) Stat(ctx context.Context) (fsys.Info, error) {
	if err := h.fs.step(ctx, fsys.OpStat, h.path); err != nil {
		return fsys.Info{}, err
	}
	h.fs.mu.Lock()
	defer h.fs.mu.Unlock()
	return h.fs.info(h.node, path.Base(h.path)), nil
}

func (h *file) Close() error { return nil }

func (f *FS) Space(ctx context.Context, name string) (space fsys.Space, err error) {
	err = f.call(ctx, fsys.OpSpace, name, func() error {
		if !f.Can(fsys.CanSpace) {
			return fsys.ErrUnsupported
		}
		_, err := f.find(name, true)
		space = fsys.Space{Total: f.total, Free: max(0, f.total-f.used)}
		return err
	})
	return space, err
}

func (f *FS) Run(ctx context.Context, cmd fsys.Command) (int, error) {
	name := ""
	if len(cmd.Args) > 0 {
		name = cmd.Args[0]
	}
	if err := f.step(ctx, fsys.OpRun, name); err != nil {
		return 0, err
	}
	switch {
	case !f.Can(fsys.CanRun):
		return 0, fail(fsys.OpRun, name, fsys.ErrUnsupported)
	case name == "":
		return 0, fail(fsys.OpRun, name, fsys.ErrInvalid)
	case f.Command == nil:
		return 0, fail(fsys.OpRun, name, fsys.ErrNotExist)
	}
	code, err := f.Command(ctx, cmd)
	return code, fail(fsys.OpRun, name, err)
}

func (f *FS) Mkdir(ctx context.Context, name string, perm fs.FileMode) error {
	return f.add(ctx, fsys.OpMkdir, name, func() *node { return f.node(fs.ModeDir | perm.Perm()&^umask) })
}

func (f *FS) Symlink(ctx context.Context, target, name string) error {
	if !f.Can(fsys.CanSymlink) {
		return fail(fsys.OpSymlink, name, fsys.ErrUnsupported)
	}
	if target == "" {
		return fail(fsys.OpSymlink, name, fsys.ErrNotExist)
	}
	return f.add(ctx, fsys.OpSymlink, name, func() *node {
		n := f.node(fs.ModeSymlink | 0o777)
		n.target = target
		return n
	})
}

func (f *FS) add(ctx context.Context, op fsys.Op, name string, entry func() *node) error {
	return f.call(ctx, op, name, func() error { return f.insert(name, entry) })
}

func (f *FS) insert(name string, entry func() *node) error {
	if _, err := f.find(name, false); err == nil {
		return fsys.ErrExist
	}
	dir, err := f.parent(name)
	if err != nil {
		return err
	}
	n := entry()
	if f.Windows {
		n.secure(dir)
	}
	dir.children[path.Base(name)] = n
	dir.mod = f.now()
	return nil
}

func (f *FS) Chmod(ctx context.Context, name string, mode fs.FileMode) error {
	const bits = fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky
	return f.change(ctx, fsys.OpChmod, name, func(n *node) error {
		n.mode = n.mode&^bits | mode&bits
		return nil
	})
}

// Chown lets the user keep the entry but not give it away, as a host does.
func (f *FS) Chown(ctx context.Context, name string, uid, gid int) error {
	return f.change(ctx, fsys.OpChown, name, func(n *node) error {
		if uid != -1 && uid != n.uid || gid != -1 && gid != n.gid {
			return fsys.ErrPermission
		}
		return nil
	})
}

func (f *FS) SetModTime(ctx context.Context, name string, t time.Time) error {
	return f.change(ctx, fsys.OpSetModTime, name, func(n *node) error {
		n.mod = t
		return nil
	})
}

func (f *FS) change(ctx context.Context, op fsys.Op, name string, set func(*node) error) error {
	return f.call(ctx, op, name, func() error {
		n, err := f.find(name, true)
		if err != nil {
			return err
		}
		return set(n)
	})
}
