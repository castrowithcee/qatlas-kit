package fsystest

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

func (k *kit) replace(path, content string) fsys.Info {
	k.Helper()
	info, err := k.FS.Replace(k.ctx, path, strings.NewReader(content), k.stat(path).Version())
	k.ok(err)
	if now := k.stat(path); !now.Version().Same(info.Version()) || info.Size != int64(len(content)) {
		k.Errorf("Replace returned %+v, the file is %+v", info, now)
	}
	return info
}

func checkReplace(k *kit) {
	file := k.write("file", "first")
	for _, content := range []string{"longer than before", "short", "", big, big[:len(big)/2], "equal", "other"} {
		k.replace(file, content)
		k.holds(file, content)
	}
	k.only(k.Dir, "file")
	state := k.stat(file).Version()
	_, err := k.FS.Replace(k.ctx, k.path("none"), strings.NewReader(""), state)
	k.is(err, fsys.ErrNotExist)
	k.only(k.Dir, "file")
	_, err = k.FS.Replace(k.ctx, k.Dir, strings.NewReader(""), state)
	k.is(err, fsys.ErrUnsupported)
}

func checkReplaceKeeps(k *kit) {
	file := k.write("file", "old")
	if k.FS.Can(fsys.CanRights) {
		k.ok(k.FS.Chmod(k.ctx, file, 0o750|fs.ModeSetuid))
	}
	before := k.stat(file)
	var inode uint64
	var err error
	if k.Inode != nil {
		inode, err = k.Inode(file)
		k.ok(err)
	}
	if k.Link != nil {
		k.ok(k.Link(file, k.path("hardlink")))
	}
	path := file
	if k.FS.Can(fsys.CanSymlink) {
		path = k.path("symlink")
		k.ok(k.FS.Symlink(k.ctx, "file", path))
	}
	after := k.replace(path, "new content")
	if after.Mode != before.Mode || after.UID != before.UID || after.GID != before.GID {
		k.Errorf("%+v became %+v", before, after)
	}
	k.holds(file, "new content")
	if k.Link != nil {
		k.holds(k.path("hardlink"), "new content")
	}
	if k.Inode != nil {
		if now, err := k.Inode(file); err != nil || now != inode {
			k.Errorf("inode %d became %d, %v", inode, now, err)
		}
	}
	if k.FS.Can(fsys.CanSymlink) {
		info, err := k.FS.Lstat(k.ctx, path)
		k.ok(err)
		if info.Link != "file" {
			k.Errorf("the symlink became %+v", info)
		}
	}
}

func checkReplaceChanged(k *kit) {
	file := k.write("file", "old")
	state := k.stat(file).Version()
	k.replace(file, "from outside")
	_, err := k.FS.Replace(k.ctx, file, strings.NewReader("mine"), state)
	k.is(err, fsys.ErrChanged)
	if errors.Is(err, fsys.ErrIncomplete) {
		k.Errorf("%v although nothing was written", err)
	}
	k.holds(file, "from outside")

	// The same size at another time is a change as well.
	state = k.stat(file).Version()
	k.ok(k.FS.SetModTime(k.ctx, file, state.ModTime.Add(-time.Hour)))
	_, err = k.FS.Replace(k.ctx, file, strings.NewReader("mine"), state)
	k.is(err, fsys.ErrChanged)
	k.holds(file, "from outside")
}

// contentFunc is content with a hook before every read.
type contentFunc struct {
	*strings.Reader
	before func(off int64) error
}

func (c contentFunc) ReadAt(p []byte, off int64) (int, error) {
	if err := c.before(off); err != nil {
		return 0, err
	}
	return c.Reader.ReadAt(p, off)
}

// checkReplaceInterrupted stops at the second block. The file then holds the old content, or the error says
// that it does not.
func checkReplaceInterrupted(k *kit) {
	broken := errors.New("broken content")
	old := strings.Repeat("old content line\n", len(big)/17)
	for _, c := range []struct{ name, old string }{{"growing", "old"}, {"same size", old}} {
		for _, cancelled := range []bool{false, true} {
			file := k.write(c.name, c.old)
			ctx, cancel := context.WithCancel(k.ctx)
			reads, want := 0, broken
			if cancelled {
				want = context.Canceled
			}
			content := contentFunc{strings.NewReader(big), func(int64) error {
				if reads++; reads < 2 {
					return nil
				}
				if cancelled {
					cancel()
					return nil
				}
				return broken
			}}
			state := k.stat(file).Version()
			_, err := k.FS.Replace(ctx, file, content, state)
			cancel()
			k.is(err, want)
			if !errors.Is(err, fsys.ErrIncomplete) {
				k.holds(file, c.old)
				if !k.stat(file).Version().Same(state) {
					k.Error("the untouched file has another time")
				}
			}
			// A second attempt repairs the file.
			k.replace(file, big)
			k.holds(file, big)
			k.ok(k.FS.Remove(k.ctx, file))
		}
	}
}

func checkFullDisk(k *kit) {
	if k.SetFree == nil {
		k.Skip("the target cannot run out of space")
	}
	file := k.write("file", "old")
	state := k.stat(file).Version()
	k.SetFree(int64(len(big) / 2))
	k.is(k.FS.Create(k.ctx, k.path("new"), 0o644, strings.NewReader(big)), fsys.ErrNoSpace)
	k.only(k.Dir, "file")
	k.SetFree(int64(len(big) / 2))
	_, err := k.FS.Replace(k.ctx, file, strings.NewReader(big), state)
	k.is(err, fsys.ErrNoSpace)
	if errors.Is(err, fsys.ErrIncomplete) {
		k.Errorf("%v, want the old content", err)
	}
	k.holds(file, "old")
	k.SetFree(int64(2 * len(big)))
	_, err = k.FS.Replace(k.ctx, file, strings.NewReader(big), state)
	k.ok(err)
	k.holds(file, big)
}
