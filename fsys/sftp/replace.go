package sftp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"

	"github.com/pkg/sftp"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

func (f *FS) Replace(ctx context.Context, name string, content fsys.Content, expected fsys.Version) (fsys.Info, error) {
	c, err := f.begin(ctx, fsys.OpReplace, name)
	if err != nil {
		return fsys.Info{}, err
	}
	h, old, err := c.openRegular(ctx, name, os.O_RDWR)
	if err != nil {
		return fsys.Info{}, c.fail(fsys.OpReplace, name, err)
	}
	r := &replacement{conn: c, name: name, h: h, old: old, content: content}
	info, err := r.run(ctx, expected)
	if err == nil {
		err = do(ctx, c, h.Close)
	} else {
		go closeFile(h)
	}
	if err != nil {
		var kind *fsys.Error
		if !errors.As(c.fail(fsys.OpReplace, name, err), &kind) {
			kind = &fsys.Error{Err: err}
		}
		return fsys.Info{}, &fsys.Error{Op: fsys.OpReplace, Path: name, Kind: kind.Kind, Incomplete: r.touched, Err: kind.Err}
	}
	infos := []fsys.Info{info}
	f.addNames(ctx, c, infos)
	return infos[0], nil
}

// replacement writes new content into an open file, in the same order as package local.
type replacement struct {
	conn    *conn
	name    string
	h       *sftp.File
	old     fs.FileInfo
	content fsys.Content
	// touched is set while the file may hold a mix of old and new content.
	touched bool
}

const specialBits = fs.ModeSetuid | fs.ModeSetgid

func (r *replacement) run(ctx context.Context, expected fsys.Version) (fsys.Info, error) {
	if !expected.Same(infoOf("", r.old).Version()) {
		return fsys.Info{}, fsys.ErrChanged
	}
	// This fails before anything changes if a write would take the setuid or setgid bit off for good.
	if err := r.setBits(ctx); err != nil {
		return fsys.Info{}, err
	}
	size, old := r.content.Size(), r.old.Size()
	if err := r.grow(ctx); err != nil {
		return fsys.Info{}, err
	}
	r.touched = true
	if err := r.copy(ctx, 0, min(size, old)); err != nil {
		return fsys.Info{}, err
	}
	if size < old {
		if err := do(ctx, r.conn, func() error { return r.h.Truncate(size) }); err != nil {
			return fsys.Info{}, err
		}
	}
	if err := r.sync(ctx); err != nil {
		return fsys.Info{}, err
	}
	if err := r.confirm(ctx); err != nil {
		return fsys.Info{}, err
	}
	return r.finish(ctx)
}

func (r *replacement) setBits(ctx context.Context) error {
	if r.old.Mode()&specialBits == 0 {
		return nil
	}
	return do(ctx, r.conn, func() error { return r.h.Chmod(r.old.Mode()) })
}

// sync makes the host write the file to its disk, where host and file system can do that.
func (r *replacement) sync(ctx context.Context) error {
	err := do(ctx, r.conn, r.h.Sync)
	if code := statusOf(err); code == codeUnsupported || code == codeBadMessage {
		return nil
	}
	return err
}

// grow writes what goes beyond the old size first: it alone needs new room, and cutting it off again restores the
// old content.
func (r *replacement) grow(ctx context.Context) error {
	size, old := r.content.Size(), r.old.Size()
	if size <= old {
		return nil
	}
	err := r.copy(ctx, old, size)
	if err == nil {
		// Some file systems report a full disk only here.
		err = r.sync(ctx)
	}
	if err == nil {
		return nil
	}
	clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanUpTime)
	defer cancel()
	if do(clean, r.conn, func() error { return r.h.Truncate(old) }) != nil {
		r.touched = true
		return err
	}
	if now, serr := await(clean, r.conn, func() (fs.FileInfo, error) { return r.conn.client.Stat(r.name) }, nil); serr == nil && now.Size() == old {
		_ = r.conn.setModTime(clean, r.name, r.old.ModTime())
	}
	return err
}

// copy writes the content from one offset to another at the same place of the file.
func (r *replacement) copy(ctx context.Context, from, to int64) error {
	return r.blocks(ctx, from, to, func(p []byte, off int64) error { return r.conn.put(ctx, r.h, p, off) })
}

// confirm reads the file back and compares it with the content.
func (r *replacement) confirm(ctx context.Context) error {
	return r.blocks(ctx, 0, r.content.Size(), func(p []byte, off int64) error {
		got := make([]byte, len(p))
		n, err := r.conn.readBlock(ctx, r.h, got, off)
		if err != nil && err != io.EOF {
			return err
		}
		if !bytes.Equal(got[:n], p) {
			return fsys.ErrChanged
		}
		return nil
	})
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

// finish sets the bits a write took off and makes sure that the path still leads to the file. The protocol has no
// inode, so size, time, owner and mode have to tell.
func (r *replacement) finish(ctx context.Context) (fsys.Info, error) {
	if err := r.setBits(ctx); err != nil {
		return fsys.Info{}, err
	}
	st, err := await(ctx, r.conn, r.h.Stat, nil)
	if err != nil {
		return fsys.Info{}, err
	}
	info := infoOf(path.Base(r.name), st)
	if info.Size != r.content.Size() {
		return fsys.Info{}, fsys.ErrChanged
	}
	r.touched = false
	now, err := await(ctx, r.conn, func() (fs.FileInfo, error) { return r.conn.client.Stat(r.name) }, nil)
	if err != nil || infoOf(info.Name, now) != info {
		return fsys.Info{}, fsys.ErrChanged
	}
	return info, nil
}
