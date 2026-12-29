package sftp

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"time"

	"github.com/pkg/sftp"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// blockSize is what is read or written between two looks at the context. The library cuts it into many requests that
// are on their way at once, so a large block is what makes a slow connection fast.
const blockSize = 2 << 20

// cleanUpTime bounds what still has to happen on the host after a context has ended.
const cleanUpTime = 10 * time.Second

func (f *FS) Open(ctx context.Context, name string) (fsys.File, error) {
	c, err := f.begin(ctx, fsys.OpOpen, name)
	if err != nil {
		return nil, err
	}
	h, _, err := c.openRegular(ctx, name, os.O_RDONLY)
	if err != nil {
		return nil, c.fail(fsys.OpOpen, name, err)
	}
	return &file{fs: f, conn: c, path: name, h: h}, nil
}

func closeFile(h *sftp.File) { _ = h.Close() }

// openRegular looks before it opens, because opening a device can already have an effect, and again after it, because
// the name may have changed hands.
func (c *conn) openRegular(ctx context.Context, name string, flag int) (*sftp.File, fs.FileInfo, error) {
	st, err := await(ctx, c, func() (fs.FileInfo, error) { return c.client.Stat(name) }, nil)
	if err != nil {
		return nil, nil, err
	}
	other := &sftp.StatusError{Code: codeUnsupported}
	if !st.Mode().IsRegular() {
		return nil, nil, other
	}
	h, err := await(ctx, c, func() (*sftp.File, error) { return c.client.OpenFile(name, flag) }, closeFile)
	if err != nil {
		return nil, nil, err
	}
	st, err = await(ctx, c, h.Stat, nil)
	if err == nil && !st.Mode().IsRegular() {
		err = other
	}
	if err != nil {
		go closeFile(h)
		return nil, nil, err
	}
	return h, st, nil
}

type file struct {
	fs   *FS
	conn *conn
	path string
	h    *sftp.File
}

func (f *file) ReadAt(ctx context.Context, p []byte, off int64) (int, error) {
	if err := f.fs.allowed(ctx, fsys.OpRead, f.path); err != nil {
		return 0, err
	}
	for n := 0; ; {
		if err := ctx.Err(); err != nil {
			return n, f.conn.fail(fsys.OpRead, f.path, err)
		}
		m, err := f.conn.readBlock(ctx, f.h, p[n:min(len(p), n+blockSize)], off+int64(n))
		n += m
		if err == io.EOF && f.conn.alive() {
			return n, err
		}
		if err != nil || n == len(p) {
			return n, f.conn.fail(fsys.OpRead, f.path, err)
		}
	}
}

// readBlock reads into memory of its own, since a call that is given up may still write there.
func (c *conn) readBlock(ctx context.Context, h *sftp.File, p []byte, off int64) (int, error) {
	buf := make([]byte, len(p))
	n, err := await(ctx, c, func() (int, error) { return h.ReadAt(buf, off) }, nil)
	return copy(p, buf[:n]), err
}

func (f *file) Stat(ctx context.Context) (fsys.Info, error) {
	if err := f.fs.allowed(ctx, fsys.OpStat, f.path); err != nil {
		return fsys.Info{}, err
	}
	if err := ctx.Err(); err != nil {
		return fsys.Info{}, f.conn.fail(fsys.OpStat, f.path, err)
	}
	st, err := await(ctx, f.conn, f.h.Stat, nil)
	if err != nil {
		return fsys.Info{}, f.conn.fail(fsys.OpStat, f.path, err)
	}
	infos := []fsys.Info{infoOf(path.Base(f.path), st)}
	f.fs.addNames(ctx, f.conn, infos)
	return infos[0], nil
}

// Close waits for nothing: a reader has nothing to lose.
func (f *file) Close() error {
	go closeFile(f.h)
	return nil
}

func (f *FS) Create(ctx context.Context, name string, perm fs.FileMode, content io.Reader) error {
	c, err := f.begin(ctx, fsys.OpCreate, name)
	if err != nil {
		return err
	}
	taken := c.askExists(ctx, name)
	base, err := f.temp.Name(false)
	if err != nil {
		return c.fail(fsys.OpCreate, name, err)
	}
	temp := path.Join(path.Dir(name), base)
	c.modes.Store(temp, uint32(perm.Perm()))
	h, err := await(ctx, c, func() (*sftp.File, error) { return c.client.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL) },
		func(h *sftp.File) { closeFile(h); _ = c.client.Remove(temp) })
	if err != nil {
		return c.fail(fsys.OpCreate, name, err)
	}
	if <-taken {
		err = &fsys.Error{Kind: fsys.ErrExist}
	} else {
		err = c.fill(ctx, h, content)
	}
	taken = c.askExists(ctx, name)
	if cerr := do(ctx, c, h.Close); err == nil {
		err = cerr
	}
	if <-taken && err == nil {
		err = &fsys.Error{Kind: fsys.ErrExist}
	}
	if err == nil {
		err = f.renameFree(ctx, c, fsys.OpCreate, temp, name)
	}
	if err == nil {
		return nil
	}
	clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanUpTime)
	defer cancel()
	_ = do(clean, c, func() error { return c.client.Remove(temp) })
	var own callerError
	if errors.As(err, &own) {
		return own.error
	}
	var e *fsys.Error
	if errors.As(err, &e) {
		return &fsys.Error{Op: fsys.OpCreate, Path: name, Kind: e.Kind, Err: e.Err}
	}
	return c.fail(fsys.OpCreate, name, err)
}

// put writes one block. It stays until the host has taken it, so that nothing the caller does next overtakes a part.
func (c *conn) put(ctx context.Context, h *sftp.File, p []byte, off int64) error {
	_, err := h.WriteAt(p, off)
	if err != nil && !c.alive() {
		return c.err
	}
	if statusOf(err) != codeFailure {
		return err
	}
	st, serr := await(ctx, c, func() (*sftp.StatVFS, error) { return c.client.StatVFS(h.Name()) }, nil)
	if serr == nil && product(st.Bavail, st.Frsize) < int64(len(p)) {
		return &fsys.Error{Op: fsys.OpReplace, Path: h.Name(), Kind: fsys.ErrNoSpace}
	}
	return err
}

func (c *conn) fill(ctx context.Context, h *sftp.File, content io.Reader) error {
	buf := make([]byte, blockSize)
	for off := int64(0); ; {
		n, rerr := 0, error(nil)
		for n < len(buf) && rerr == nil {
			if err := ctx.Err(); err != nil {
				return err
			}
			var m int
			m, rerr = content.Read(buf[n:])
			n += m
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if n > 0 {
			if err := c.put(ctx, h, buf[:n], off); err != nil {
				return err
			}
			off += int64(n)
		}
		if rerr == io.EOF {
			return ctx.Err()
		}
		if rerr != nil {
			return callerError{rerr}
		}
	}
}
