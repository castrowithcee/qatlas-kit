package fsystest

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"strings"
	"testing/iotest"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// big is larger than any block a way writes at once.
var big = strings.Repeat("new content line\n", 100_000)

func checkCreate(k *kit) {
	k.holds(k.write("empty", ""), "")
	k.holds(k.write("big", big), big)
	k.ok(k.FS.Create(k.ctx, k.path("slow"), 0o600, iotest.DataErrReader(iotest.OneByteReader(strings.NewReader("abc")))))
	k.holds(k.path("slow"), "abc")
	k.mode(k.path("slow"), 0o600)
	k.mode(k.path("big"), 0o644)
	k.ok(k.FS.Create(k.ctx, k.path("readonly"), 0o444, strings.NewReader("x")))
	k.mode(k.path("readonly"), 0o444)
	k.ok(k.FS.Mkdir(k.ctx, k.path("dir"), 0o755))
	for _, name := range []string{"slow", "dir"} {
		k.is(k.FS.Create(k.ctx, k.path(name), 0o644, strings.NewReader("other")), fsys.ErrExist)
	}
	k.holds(k.path("slow"), "abc")
	k.is(k.FS.Create(k.ctx, k.path("none/x"), 0o644, strings.NewReader("")), fsys.ErrNotExist)
	k.only(k.Dir, "empty", "big", "slow", "readonly", "dir")
}

// checkCreateFailing expects nothing at all in the directory after a failure in the middle.
func checkCreateFailing(k *kit) {
	broken := errors.New("broken input")
	in := io.MultiReader(strings.NewReader(big), iotest.ErrReader(broken))
	if err := k.FS.Create(k.ctx, k.path("new"), 0o644, in); err != broken {
		k.Errorf("error %v, want the one of the reader", err)
	}
	k.only(k.Dir)

	ctx, cancel := context.WithCancel(k.ctx)
	defer cancel()
	in = io.MultiReader(strings.NewReader(big), readFunc(func([]byte) (int, error) {
		cancel()
		return 0, io.EOF
	}))
	k.is(k.FS.Create(ctx, k.path("new"), 0o644, in), context.Canceled)
	k.only(k.Dir)

	// Another file takes the name while the content is on its way.
	in = io.MultiReader(strings.NewReader("mine"), readFunc(func([]byte) (int, error) {
		k.write("new", "theirs")
		return 0, io.EOF
	}))
	k.is(k.FS.Create(k.ctx, k.path("new"), 0o644, in), fsys.ErrExist)
	k.holds(k.path("new"), "theirs")
	k.only(k.Dir, "new")
}

type readFunc func(p []byte) (int, error)

func (f readFunc) Read(p []byte) (int, error) { return f(p) }

func checkDirectories(k *kit) {
	dir := k.path("dir")
	k.ok(k.FS.Mkdir(k.ctx, dir, 0o700))
	k.mode(dir, fs.ModeDir|0o700)
	k.is(k.FS.Mkdir(k.ctx, dir, 0o755), fsys.ErrExist)
	k.is(k.FS.Mkdir(k.ctx, k.path("none/x"), 0o755), fsys.ErrNotExist)
	k.write("dir/file", "")
	k.is(k.FS.Remove(k.ctx, dir), fsys.ErrNotEmpty)
	k.only(dir, "file")
	k.ok(k.FS.Remove(k.ctx, dir+"/file"))
	k.ok(k.FS.Remove(k.ctx, dir))
	k.only(k.Dir)
}

func checkRename(k *kit) {
	a, b := k.write("a", "a"), k.write("b", "b")
	k.is(k.FS.Rename(k.ctx, a, b), fsys.ErrExist)
	k.is(k.FS.Rename(k.ctx, a, a), fsys.ErrExist)
	k.is(k.FS.Rename(k.ctx, k.path("none"), k.path("c")), fsys.ErrNotExist)
	k.is(k.FS.Rename(k.ctx, a, k.path("none/a")), fsys.ErrNotExist)
	k.holds(a, "a")
	k.holds(b, "b")
	k.ok(k.FS.Mkdir(k.ctx, k.path("dir"), 0o755))
	k.ok(k.FS.Mkdir(k.ctx, k.path("empty"), 0o755))
	k.is(k.FS.Rename(k.ctx, k.path("dir"), k.path("empty")), fsys.ErrExist)
	k.is(k.FS.Rename(k.ctx, k.path("dir"), k.path("dir/below")), fsys.ErrInvalid)
	k.ok(k.FS.Rename(k.ctx, a, k.path("dir/a")))
	k.ok(k.FS.Rename(k.ctx, k.path("dir"), k.path("moved")))
	k.holds(k.path("moved/a"), "a")
	k.ok(k.FS.Rename(k.ctx, b, k.path("B")))
	k.only(k.Dir, "B", "moved", "empty")
	if k.Link == nil {
		return
	}
	// Two names of one file are still two entries, in other letters as well.
	k.ok(k.Link(k.path("B"), k.path("second")))
	k.is(k.FS.Rename(k.ctx, k.path("B"), k.path("second")), fsys.ErrExist)
	k.only(k.Dir, "B", "second", "moved", "empty")
}

func checkRenameOver(k *kit) {
	a, b := k.write("a", "a"), k.write("b", "b")
	k.ok(k.FS.RenameOver(k.ctx, a, b))
	k.holds(b, "a")
	k.ok(k.FS.RenameOver(k.ctx, b, k.path("c")))
	k.only(k.Dir, "c")
	k.ok(k.FS.Mkdir(k.ctx, k.path("dir"), 0o755))
	k.is(k.FS.RenameOver(k.ctx, k.path("c"), k.path("dir")), fsys.ErrExist)
	k.is(k.FS.RenameOver(k.ctx, k.path("none"), k.path("c")), fsys.ErrNotExist)
	k.holds(k.path("c"), "a")
}

func checkAttributes(k *kit) {
	file := k.write("file", "x")
	when := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
	k.ok(k.FS.SetModTime(k.ctx, file, when))
	info := k.stat(file)
	if !info.ModTime.Equal(when) {
		k.Errorf("changed at %v, want %v", info.ModTime, when)
	}
	for _, err := range []error{
		k.FS.Chmod(k.ctx, k.path("none"), 0o600), k.FS.Chown(k.ctx, k.path("none"), -1, -1),
		k.FS.SetModTime(k.ctx, k.path("none"), when),
	} {
		k.is(err, fsys.ErrNotExist)
	}
	if !k.FS.Can(fsys.CanRights) {
		k.is(k.FS.Chmod(k.ctx, file, 0o600), fsys.ErrUnsupported)
		k.is(k.FS.Chown(k.ctx, file, 1, 1), fsys.ErrUnsupported)
		return
	}
	for _, mode := range []fs.FileMode{0o600, 0o755, 0o755 | fs.ModeSetuid, 0o640} {
		k.ok(k.FS.Chmod(k.ctx, file, mode))
		k.mode(file, mode)
	}
	k.ok(k.FS.Mkdir(k.ctx, k.path("dir"), 0o755))
	k.ok(k.FS.Chmod(k.ctx, k.path("dir"), 0o755|fs.ModeSticky))
	k.mode(k.path("dir"), fs.ModeDir|fs.ModeSticky|0o755)

	k.ok(k.FS.Chown(k.ctx, file, info.UID, -1))
	k.ok(k.FS.Chown(k.ctx, file, -1, info.GID))
	if !k.Root {
		k.is(k.FS.Chown(k.ctx, file, 0, -1), fsys.ErrPermission)
	}
}

func checkPermissions(k *kit) {
	if k.Root {
		k.Skip("permissions do not stop this user")
	}
	if !k.FS.Can(fsys.CanRights) {
		k.Skip("the way changes no permissions")
	}
	file := k.write("file", "x")
	state := k.stat(file).Version()
	k.ok(k.FS.Chmod(k.ctx, file, 0o400))
	_, err := k.FS.Replace(k.ctx, file, strings.NewReader("y"), state)
	k.is(err, fsys.ErrPermission)
	k.holds(file, "x")
	k.ok(k.FS.Chmod(k.ctx, file, 0))
	_, err = k.FS.Open(k.ctx, file)
	k.is(err, fsys.ErrPermission)

	dir := k.path("dir")
	k.ok(k.FS.Mkdir(k.ctx, dir, 0o755))
	k.write("dir/file", "x")
	k.ok(k.FS.Chmod(k.ctx, dir, 0o500))
	k.is(k.FS.Create(k.ctx, dir+"/new", 0o644, strings.NewReader("")), fsys.ErrPermission)
	k.is(k.FS.Remove(k.ctx, dir+"/file"), fsys.ErrPermission)
	k.is(k.FS.Mkdir(k.ctx, dir+"/new", 0o755), fsys.ErrPermission)
	k.only(dir, "file")

	// The names are visible, but nothing about them.
	k.ok(k.FS.Chmod(k.ctx, dir, 0o400))
	for _, info := range k.list(dir) {
		if info.Name != "file" || !info.NameOnly {
			k.Errorf("entry %+v, want only the name", info)
		}
	}
	k.ok(k.FS.Chmod(k.ctx, dir, 0o100))
	_, err = k.FS.List(k.ctx, dir)
	k.is(err, fsys.ErrPermission)
	k.ok(k.FS.Chmod(k.ctx, dir, 0o700))
}
