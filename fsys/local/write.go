package local

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// callerError carries an error of the reader the caller passed, which is returned as it is.
type callerError struct{ error }

func (f *FS) Create(ctx context.Context, name string, perm fs.FileMode, content io.Reader) error {
	if err := begin(ctx, fsys.OpCreate, name); err != nil {
		return err
	}
	at, err := nativeNew(name)
	if err != nil {
		return fail(fsys.OpCreate, name, err)
	}
	if _, err := os.Lstat(at); err == nil {
		return fail(fsys.OpCreate, name, syscall.EEXIST)
	}
	tempName, err := f.temp.Name(runtime.GOOS == "windows")
	if err != nil {
		return fail(fsys.OpCreate, name, err)
	}
	temp := filepath.Join(filepath.Dir(at), tempName)
	h, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm.Perm())
	if err != nil {
		return fail(fsys.OpCreate, name, err)
	}
	err = f.fill(ctx, h, content)
	if cerr := h.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = publish(temp, at)
	}
	if err == nil {
		return nil
	}
	_ = os.Remove(temp)
	var own callerError
	if errors.As(err, &own) {
		return own.error
	}
	return fail(fsys.OpCreate, name, err)
}

func (f *FS) fill(ctx context.Context, h *os.File, content io.Reader) error {
	buf := make([]byte, blockSize)
	for off := int64(0); ; {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, rerr := content.Read(buf)
		if n > 0 {
			if _, err := f.write(h, buf[:n], off); err != nil {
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

func (f *FS) Replace(ctx context.Context, name string, content fsys.Content, expected fsys.Version) (fsys.Info, error) {
	if err := begin(ctx, fsys.OpReplace, name); err != nil {
		return fsys.Info{}, err
	}
	at, err := native(name)
	if err != nil {
		return fsys.Info{}, fail(fsys.OpReplace, name, err)
	}
	h, old, err := openRegular(at, os.O_RDWR)
	if err != nil {
		return fsys.Info{}, fail(fsys.OpReplace, name, err)
	}
	r := &replacement{fs: f, name: name, at: at, h: h, old: old, content: content}
	info, err := r.run(ctx, expected)
	if cerr := h.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fsys.Info{}, &fsys.Error{
			Op: fsys.OpReplace, Path: name, Kind: r.kind(err), Incomplete: r.touched, Err: cause(err),
		}
	}
	return info, nil
}

// replacement writes new content into an open file.
type replacement struct {
	fs   *FS
	name string
	// at is name as the system writes it.
	at      string
	h       *os.File
	old     fs.FileInfo
	content fsys.Content
	// touched is set while the file may hold a mix of old and new content.
	touched bool
}

func (r *replacement) kind(err error) error {
	if errors.Is(err, fsys.ErrChanged) {
		return fsys.ErrChanged
	}
	return kindOf(err)
}

func (r *replacement) run(ctx context.Context, expected fsys.Version) (fsys.Info, error) {
	if !expected.Same(r.fs.info("", r.old).Version()) {
		return fsys.Info{}, fsys.ErrChanged
	}
	if err := r.keepBits(); err != nil {
		return fsys.Info{}, err
	}
	if err := r.grow(ctx); err != nil {
		return fsys.Info{}, err
	}
	r.touched = true
	size := r.content.Size()
	if err := r.copy(ctx, 0, min(size, r.old.Size())); err != nil {
		return fsys.Info{}, err
	}
	if size < r.old.Size() {
		if err := r.h.Truncate(size); err != nil {
			return fsys.Info{}, err
		}
	}
	if err := r.h.Sync(); err != nil && kindOf(err) != fsys.ErrInvalid && kindOf(err) != fsys.ErrUnsupported {
		return fsys.Info{}, err
	}
	if err := r.confirm(ctx); err != nil {
		return fsys.Info{}, err
	}
	return r.finish()
}

const specialBits = fs.ModeSetuid | fs.ModeSetgid

// keepBits fails before anything changes if the system would take the setuid or setgid bit off with the first
// write and the user could not set it again.
func (r *replacement) keepBits() error {
	if r.old.Mode()&specialBits == 0 {
		return nil
	}
	return r.h.Chmod(r.old.Mode())
}

// grow writes what goes beyond the old size first: it alone needs new room, and cutting it off again restores
// the old content.
func (r *replacement) grow(ctx context.Context) error {
	size, old := r.content.Size(), r.old.Size()
	if size <= old {
		return nil
	}
	err := r.copy(ctx, old, size)
	if err == nil {
		// Some file systems report a full disk only here.
		if err = r.h.Sync(); kindOf(err) == fsys.ErrInvalid || kindOf(err) == fsys.ErrUnsupported {
			err = nil
		}
	}
	if err == nil {
		return nil
	}
	if terr := r.h.Truncate(old); terr != nil {
		r.touched = true
		return err
	}
	if now, serr := os.Stat(r.at); serr == nil && os.SameFile(now, r.old) {
		_ = os.Chtimes(r.at, time.Time{}, r.old.ModTime())
	}
	return err
}

// copy writes the content from one offset to another at the same place of the file.
func (r *replacement) copy(ctx context.Context, from, to int64) error {
	return r.blocks(ctx, from, to, func(p []byte, off int64) error {
		_, err := r.fs.write(r.h, p, off)
		return err
	})
}

// confirm reads the file back and compares it with the content.
func (r *replacement) confirm(ctx context.Context) error {
	size := r.content.Size()
	got := make([]byte, blockSize)
	err := r.blocks(ctx, 0, size, func(p []byte, off int64) error {
		if _, err := r.h.ReadAt(got[:len(p)], off); err != nil && err != io.EOF {
			return err
		}
		if !bytes.Equal(got[:len(p)], p) {
			return fsys.ErrChanged
		}
		return nil
	})
	if err != nil {
		return err
	}
	st, err := r.h.Stat()
	if err == nil && st.Size() != size {
		err = fsys.ErrChanged
	}
	return err
}

func (r *replacement) blocks(ctx context.Context, from, to int64, use func(p []byte, off int64) error) error {
	buf := make([]byte, min(blockSize, max(to-from, 0)))
	for off := from; off < to; {
		if err := ctx.Err(); err != nil {
			return err
		}
		p := buf[:min(int64(len(buf)), to-off)]
		if n, err := r.content.ReadAt(p, off); n < len(p) {
			if err == nil || err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return err
		}
		if err := use(p, off); err != nil {
			return err
		}
		off += int64(len(p))
	}
	return nil
}

// finish sets the bits a write took off and makes sure that the path still leads to the file.
func (r *replacement) finish() (fsys.Info, error) {
	if r.old.Mode()&specialBits != 0 {
		if err := r.h.Chmod(r.old.Mode()); err != nil {
			return fsys.Info{}, err
		}
	}
	if err := settle(r.h); err != nil {
		return fsys.Info{}, err
	}
	st, err := r.h.Stat()
	if err != nil {
		return fsys.Info{}, err
	}
	r.touched = false
	now, err := os.Stat(r.at)
	if err != nil || !os.SameFile(now, st) {
		return fsys.Info{}, fsys.ErrChanged
	}
	return r.fs.info(path.Base(r.name), st), nil
}
