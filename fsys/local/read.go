package local

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"syscall"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

const (
	// blockSize is what is read or written between two looks at the context.
	blockSize = 256 << 10
	// partSize is the number of entries of a directory read at once.
	partSize = 512
)

func (f *FS) List(ctx context.Context, name string) (fsys.Listing, error) {
	if err := begin(ctx, fsys.OpList, name); err != nil {
		return nil, err
	}
	if isTop(name) {
		return &drives{path: name}, nil
	}
	at, err := native(name)
	if err != nil {
		return nil, fail(fsys.OpList, name, err)
	}
	dir, err := openDir(at)
	if err != nil {
		return nil, fail(fsys.OpList, name, err)
	}
	return &listing{fs: f, path: name, dir: dir}, nil
}

type listing struct {
	fs   *FS
	path string
	dir  *os.File
}

func (l *listing) Next(ctx context.Context) ([]fsys.Info, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, fail(fsys.OpList, l.path, err)
		}
		entries, err := l.dir.ReadDir(partSize)
		part := make([]fsys.Info, 0, len(entries))
		for _, e := range entries {
			if err := ctx.Err(); err != nil {
				return nil, fail(fsys.OpList, l.path, err)
			}
			at := path.Join(l.path, e.Name())
			if fsys.WithNameOnly(ctx, at) {
				part = append(part, fsys.Info{Name: e.Name(), Mode: e.Type(), NameOnly: true})
				continue
			}
			info, err := l.fs.lstat(at)
			switch {
			case err == nil:
				part = append(part, info)
			case !errors.Is(err, fs.ErrNotExist):
				part = append(part, fsys.Info{Name: e.Name(), Mode: e.Type(), NameOnly: true})
			}
		}
		switch {
		case len(part) > 0:
			return part, nil
		case err == io.EOF:
			return nil, io.EOF
		case err != nil:
			return nil, fail(fsys.OpList, l.path, err)
		}
	}
}

func (l *listing) Close() error { return fail(fsys.OpList, l.path, l.dir.Close()) }

func (f *FS) Open(ctx context.Context, name string) (fsys.File, error) {
	if err := begin(ctx, fsys.OpOpen, name); err != nil {
		return nil, err
	}
	at, err := native(name)
	if err != nil {
		return nil, fail(fsys.OpOpen, name, err)
	}
	h, _, err := openRegular(at, os.O_RDONLY)
	if err != nil {
		return nil, fail(fsys.OpOpen, name, err)
	}
	return &file{fs: f, path: name, f: h}, nil
}

// openRegular looks before it opens, because opening a device can already have an effect, and again after it,
// because the name may have changed hands.
func openRegular(name string, flag int) (*os.File, fs.FileInfo, error) {
	st, err := os.Stat(name)
	if err != nil {
		return nil, nil, err
	}
	if !isRegular(st) {
		return nil, nil, syscall.ENOTSUP
	}
	f, err := openFile(name, flag)
	if err != nil {
		return nil, nil, err
	}
	st, err = f.Stat()
	if err == nil && !isRegular(st) {
		err = syscall.ENOTSUP
	}
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	return f, st, nil
}

type file struct {
	fs   *FS
	path string
	f    *os.File
}

func (f *file) ReadAt(ctx context.Context, p []byte, off int64) (int, error) {
	n, err := readAt(ctx, f.f, p, off)
	if err == io.EOF {
		return n, err
	}
	return n, fail(fsys.OpRead, f.path, err)
}

func (f *file) Stat(ctx context.Context) (fsys.Info, error) {
	if err := ctx.Err(); err != nil {
		return fsys.Info{}, fail(fsys.OpStat, f.path, err)
	}
	st, err := f.f.Stat()
	if err != nil {
		return fsys.Info{}, fail(fsys.OpStat, f.path, err)
	}
	return f.fs.info(path.Base(f.path), st), nil
}

func (f *file) Close() error { return fail(fsys.OpRead, f.path, f.f.Close()) }

// readAt is r.ReadAt with a look at ctx before every block.
func readAt(ctx context.Context, r io.ReaderAt, p []byte, off int64) (int, error) {
	n := 0
	for {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		m, err := r.ReadAt(p[n:min(len(p), n+blockSize)], off+int64(n))
		n += m
		if err != nil || n == len(p) {
			return n, err
		}
	}
}
