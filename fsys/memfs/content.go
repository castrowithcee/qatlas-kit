package memfs

import (
	"context"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// drop takes one name of n away and frees the room with the last.
func (f *FS) drop(n *node) {
	if n.links--; n.links == 0 {
		f.used -= int64(len(n.data))
	}
}

func (f *FS) Create(ctx context.Context, name string, perm fs.FileMode, content io.Reader) error {
	err := f.call(ctx, fsys.OpCreate, name, func() error {
		if _, err := f.find(name, false); err == nil {
			return fsys.ErrExist
		}
		_, err := f.parent(name)
		return err
	})
	if err != nil {
		return err
	}
	var data []byte
	buf := make([]byte, blockSize)
	for {
		if err := f.step(ctx, fsys.OpCreate, name); err != nil {
			return err
		}
		n, err := content.Read(buf)
		data = append(data, buf[:n]...)
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if !f.fits(int64(len(data))) {
			return fail(fsys.OpCreate, name, fsys.ErrNoSpace)
		}
	}
	return f.call(ctx, fsys.OpCreate, name, func() error {
		if f.used+int64(len(data)) > f.total {
			return fsys.ErrNoSpace
		}
		err := f.insert(name, func() *node {
			n := f.node(perm.Perm() &^ umask)
			n.data = data
			return n
		})
		if err == nil {
			f.used += int64(len(data))
		}
		return err
	})
}

func (f *FS) fits(n int64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.used+n <= f.total
}

func (f *FS) Replace(ctx context.Context, name string, content fsys.Content, expected fsys.Version) (fsys.Info, error) {
	var n *node
	err := f.call(ctx, fsys.OpReplace, name, func() (err error) {
		if n, err = f.regular(name, mayRead|mayWrite); err != nil {
			return err
		}
		if !expected.Same(f.info(n, "").Version()) {
			return fsys.ErrChanged
		}
		if f.used-int64(len(n.data))+content.Size() > f.total {
			return fsys.ErrNoSpace
		}
		return nil
	})
	if err != nil {
		return fsys.Info{}, err
	}
	for off := int64(0); off < content.Size(); {
		p := make([]byte, min(blockSize, content.Size()-off))
		err := f.step(ctx, fsys.OpReplace, name)
		if err == nil {
			err = readBlock(content, p, off)
		}
		if err != nil {
			return fsys.Info{}, broken(name, err, off > 0)
		}
		f.put(n, p, off)
		off += int64(len(p))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if int64(len(n.data)) < content.Size() {
		return fsys.Info{}, broken(name, fail(fsys.OpReplace, name, fsys.ErrChanged), true)
	}
	f.used += content.Size() - int64(len(n.data))
	n.data = n.data[:content.Size()]
	n.mod = f.now()
	return f.info(n, path.Base(name)), nil
}

func readBlock(content fsys.Content, p []byte, off int64) error {
	n, err := content.ReadAt(p, off)
	if n == len(p) {
		return nil
	}
	if err == nil || err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	return err
}

// put writes into the file itself, so a failure later on leaves a mix as on a real host.
func (f *FS) put(n *node, p []byte, off int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if grow := off + int64(len(p)) - int64(len(n.data)); grow > 0 {
		n.data = append(n.data, make([]byte, grow)...)
		f.used += grow
	}
	copy(n.data[off:], p)
	n.mod = f.now()
}

func broken(name string, err error, touched bool) error {
	e, ok := err.(*fsys.Error)
	if !ok {
		e = &fsys.Error{Op: fsys.OpReplace, Path: name, Err: err}
	}
	e.Incomplete = touched
	return e
}

func (f *FS) Remove(ctx context.Context, name string) error {
	return f.call(ctx, fsys.OpRemove, name, func() error {
		n, err := f.find(name, false)
		if err != nil {
			return err
		}
		dir, err := f.parent(name)
		if err != nil {
			return err
		}
		if len(n.children) > 0 {
			return fsys.ErrNotEmpty
		}
		delete(dir.children, path.Base(name))
		dir.mod = f.now()
		f.drop(n)
		return nil
	})
}

func (f *FS) Rename(ctx context.Context, from, to string) error {
	return f.move(ctx, from, to, func(_, there *node) error {
		if there != nil {
			return fsys.ErrExist
		}
		return nil
	})
}

func (f *FS) RenameOver(ctx context.Context, from, to string) error {
	return f.move(ctx, from, to, func(n, there *node) error {
		switch {
		case there == nil || there == n:
			return nil
		case there.mode.IsDir():
			return fsys.ErrExist
		case n.mode.IsDir():
			return fsys.ErrNotExist
		}
		return nil
	})
}

func (f *FS) move(ctx context.Context, from, to string, check func(n, there *node) error) error {
	if err := fsys.CheckPath(fsys.OpRename, to); err != nil {
		return err
	}
	return f.call(ctx, fsys.OpRename, from, func() error {
		n, err := f.find(from, false)
		if err != nil {
			return err
		}
		source, err := f.parent(from)
		if err != nil {
			return err
		}
		dest, err := f.parent(to)
		if err != nil {
			return err
		}
		if n.holds(dest) || strings.Trim(to, "/") == "" {
			return fsys.ErrInvalid
		}
		there := dest.children[path.Base(to)]
		if err := check(n, there); err != nil || there == n {
			return err
		}
		if there != nil {
			f.drop(there)
		}
		delete(source.children, path.Base(from))
		dest.children[path.Base(to)] = n
		source.mod, dest.mod = f.now(), f.now()
		return nil
	})
}

// holds reports whether other is n or lies below it.
func (n *node) holds(other *node) bool {
	if n == other {
		return true
	}
	return slices.ContainsFunc(n.names(), func(name string) bool { return n.children[name].holds(other) })
}
