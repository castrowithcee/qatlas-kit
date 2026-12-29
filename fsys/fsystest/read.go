package fsystest

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

func checkPaths(k *kit) {
	home, err := k.FS.Home(k.ctx)
	k.ok(err)
	if !strings.HasPrefix(home, "/") {
		k.Errorf("home %q is not absolute", home)
	}
	for _, path := range []string{"", "a", "./a", "~", "/a\x00b"} {
		_, err := k.FS.Stat(k.ctx, path)
		k.is(err, fsys.ErrInvalid)
		k.is(k.FS.Remove(k.ctx, path), fsys.ErrInvalid)
		k.is(k.FS.Rename(k.ctx, k.Dir, path), fsys.ErrInvalid)
	}
	file := k.write("file", "x")
	for _, path := range []string{k.path("none"), k.path("none/x"), file + "/x"} {
		_, err := k.FS.Stat(k.ctx, path)
		k.is(err, fsys.ErrNotExist)
		_, err = k.FS.Open(k.ctx, path)
		k.is(err, fsys.ErrNotExist)
		_, err = k.FS.List(k.ctx, path)
		k.is(err, fsys.ErrNotExist)
		k.is(k.FS.Remove(k.ctx, path), fsys.ErrNotExist)
	}
	_, err = k.FS.List(k.ctx, file)
	k.is(err, fsys.ErrNotExist)
	_, err = k.FS.Open(k.ctx, k.Dir)
	k.is(err, fsys.ErrUnsupported)
}

func checkList(k *kit) {
	k.only(k.Dir)
	k.write("a", "123")
	k.write(".hidden", "")
	k.ok(k.FS.Mkdir(k.ctx, k.path("dir"), 0o755))
	k.write("dir/below", "")
	k.only(k.Dir, "a", ".hidden", "dir")
	for _, got := range k.list(k.Dir) {
		want, err := k.FS.Lstat(k.ctx, k.path(got.Name))
		k.ok(err)
		if !got.ModTime.Equal(want.ModTime) {
			k.Errorf("%q changed at %v in the list and at %v alone", got.Name, got.ModTime, want.ModTime)
		}
		got.ModTime, want.ModTime = time.Time{}, time.Time{}
		// A file system may still settle where it puts what was just written.
		got.Disk.Used, want.Disk.Used = 0, 0
		if got != want {
			k.Errorf("the list says %+v, Lstat %+v", got, want)
		}
	}
}

// checkListMany expects the first part of a huge directory long before the last.
func checkListMany(k *kit) {
	const n = 100_000
	if k.Fill == nil {
		k.Skip("the target cannot fill a directory")
	}
	k.ok(k.Fill(k.Dir, n))
	start := time.Now()
	l, err := k.FS.List(k.ctx, k.Dir)
	k.ok(err)
	part, err := l.Next(k.ctx)
	k.ok(err)
	k.Logf("first %d of %d entries after %v", len(part), n, time.Since(start))
	if len(part) == 0 || len(part) > n/10 {
		k.Errorf("the first part has %d of %d entries", len(part), n)
	}
	ctx, cancel := context.WithCancel(k.ctx)
	cancel()
	_, err = l.Next(ctx)
	k.is(err, context.Canceled)
	k.ok(l.Close())

	seen := map[string]bool{}
	for _, info := range k.list(k.Dir) {
		if seen[info.Name] {
			k.Fatalf("%q is listed twice", info.Name)
		}
		seen[info.Name] = true
	}
	if len(seen) != n {
		k.Errorf("%d entries, want %d", len(seen), n)
	}
}

func checkNames(k *kit) {
	if k.FS.Can(fsys.WindowsNames) {
		checkWindowsNames(k)
		return
	}
	names := []string{"line\nbreak", " space ", "-rf", "quote'\"$(x)`", "*", "a:b", `back\slash`, "\x1b[2J", "äöü"}
	raw := "bad\xff\xfeutf8"
	if k.UTF8Only {
		k.is(k.FS.Create(k.ctx, k.path(raw), 0o644, strings.NewReader("")), fsys.ErrInvalid)
	} else {
		names = append(names, raw)
	}
	for _, name := range names {
		path := k.write(name, name)
		k.holds(path, name)
		if got := k.stat(path).Name; got != name {
			k.Errorf("name %q, want %q", got, name)
		}
	}
	k.only(k.Dir, names...)
	for _, name := range names {
		k.ok(k.FS.Rename(k.ctx, k.path(name), k.path(name+"2")))
		k.ok(k.FS.Remove(k.ctx, k.path(name+"2")))
	}
	k.only(k.Dir)
	k.is(k.FS.Mkdir(k.ctx, k.path(strings.Repeat("x", 5000)), 0o755), fsys.ErrInvalid)
}

// checkWindowsNames expects a refusal of what Windows does not allow, for every way to a new name.
func checkWindowsNames(k *kit) {
	file := k.write("äöü ☺", "x")
	k.ok(k.FS.Mkdir(k.ctx, k.path(" a.b.c"), 0o755))
	for name, why := range map[string]error{
		"CON": fsys.ErrNameDevice, "nul.txt": fsys.ErrNameDevice, "Com1": fsys.ErrNameDevice, "end.": fsys.ErrNameEnd, "end ": fsys.ErrNameEnd,
		"a:b": fsys.ErrNameCharacter, `a\b`: fsys.ErrNameCharacter, "line\nbreak": fsys.ErrNameCharacter, "what?": fsys.ErrNameCharacter, "*": fsys.ErrNameCharacter,
		"bad\xff": fsys.ErrNameCharacter, strings.Repeat("x", 256): fsys.ErrNameLength,
	} {
		for _, err := range []error{
			k.FS.Create(k.ctx, k.path(name), 0o644, strings.NewReader("")), k.FS.Mkdir(k.ctx, k.path(name), 0o755),
			k.FS.Rename(k.ctx, file, k.path(name)), k.FS.RenameOver(k.ctx, file, k.path(name)), k.FS.Symlink(k.ctx, "x", k.path(name)),
		} {
			k.is(err, fsys.ErrInvalid)
			if !errors.Is(err, why) {
				k.Errorf("%q: error %v, want %v", name, err, why)
			}
		}
	}
	k.only(k.Dir, "äöü ☺", " a.b.c")
}

func checkSymlinks(k *kit) {
	if !k.FS.Can(fsys.CanSymlink) {
		k.is(k.FS.Symlink(k.ctx, "a", k.path("link")), fsys.ErrUnsupported)
		return
	}
	file := k.write("file", "content")
	k.ok(k.FS.Mkdir(k.ctx, k.path("dir"), 0o755))
	k.write("dir/below", "")
	links := map[string]string{
		"rel": "file", "abs": file, "todir": "dir", "broken": "none/x", "loop": "loop", "ring1": "ring2",
		"ring2": "ring1", "up": "dir/../file",
	}
	for name, target := range links {
		k.ok(k.FS.Symlink(k.ctx, target, k.path(name)))
	}
	for _, info := range k.list(k.Dir) {
		if target, ok := links[info.Name]; ok && (info.Link != target || info.Mode.Type() != fs.ModeSymlink) {
			k.Errorf("%q is listed as %v to %q, want a link to %q", info.Name, info.Mode, info.Link, target)
		}
	}
	for name, target := range links {
		got, err := k.FS.ReadLink(k.ctx, k.path(name))
		k.ok(err)
		if got != target {
			k.Errorf("%q leads to %q, want %q", name, got, target)
		}
	}
	for _, name := range []string{"rel", "abs", "up"} {
		k.holds(k.path(name), "content")
	}
	k.only(k.path("todir"), "below")
	for _, name := range []string{"broken", "loop", "ring1"} {
		_, err := k.FS.Stat(k.ctx, k.path(name))
		k.is(err, fsys.ErrNotExist)
		_, err = k.FS.Open(k.ctx, k.path(name))
		k.is(err, fsys.ErrNotExist)
		k.is(k.FS.Create(k.ctx, k.path(name), 0o644, strings.NewReader("")), fsys.ErrExist)
	}
	_, err := k.FS.ReadLink(k.ctx, file)
	k.is(err, fsys.ErrInvalid)
	k.is(k.FS.Symlink(k.ctx, "x", file), fsys.ErrExist)
	k.ok(k.FS.Remove(k.ctx, k.path("todir")))
	k.only(k.path("dir"), "below")
}

func checkInfo(k *kit) {
	before := time.Now().Add(-time.Hour)
	info := k.stat(k.write("file", "12345"))
	if info.Name != "file" || info.Size != 5 || !info.Mode.IsRegular() || info.Link != "" || info.NameOnly {
		k.Errorf("wrong info %+v", info)
	}
	if info.ModTime.Before(before) || info.ModTime.After(time.Now().Add(time.Hour)) {
		k.Errorf("changed at %v", info.ModTime)
	}
	dir := k.stat(k.Dir)
	if !dir.Mode.IsDir() || dir.UID != info.UID {
		k.Errorf("directory %+v does not belong to the owner of %+v", dir, info)
	}
	f, err := k.FS.Open(k.ctx, k.path("file"))
	k.ok(err)
	defer f.Close()
	open, err := f.Stat(k.ctx)
	k.ok(err)
	if !open.Version().Same(info.Version()) || open.Name != "file" {
		k.Errorf("the open file is %+v, the path %+v", open, info)
	}
}

// checkDisk is for the ways that know it. The others leave it empty.
func checkDisk(k *kit) {
	one, other := k.stat(k.write("one", "12345")), k.stat(k.write("other", "12345"))
	if !one.Disk.Known {
		if one.Disk != (fsys.Disk{}) || other.Disk != one.Disk {
			k.Errorf("%+v and %+v tell something without knowing it", one.Disk, other.Disk)
		}
		return
	}
	if one.Disk.Links != 1 || one.Disk.Device != other.Disk.Device || one.Disk.Inode == other.Disk.Inode || one.Disk.Used < 0 {
		k.Errorf("two files are %+v and %+v", one.Disk, other.Disk)
	}
	if k.Link == nil {
		return
	}
	k.ok(k.Link(k.path("one"), k.path("again")))
	one, again := k.stat(k.path("one")), k.stat(k.path("again"))
	if again.Disk.Links != 2 || again.Disk.Device != one.Disk.Device || again.Disk.Inode != one.Disk.Inode {
		k.Errorf("a file and its hard link are %+v and %+v", one.Disk, again.Disk)
	}
}

func checkRead(k *kit) {
	content := strings.Repeat("0123456789", 100_000)
	f, err := k.FS.Open(k.ctx, k.write("file", content))
	k.ok(err)
	defer f.Close()
	for _, c := range []struct{ off, n, want int }{
		{0, 10, 10}, {5, 10, 10}, {999_995, 5, 5}, {999_995, 10, 5}, {1_000_000, 1, 0}, {2_000_000, 1, 0},
		{0, 1_000_000, 1_000_000}, {3, 700_000, 700_000},
	} {
		p := make([]byte, c.n)
		n, err := f.ReadAt(k.ctx, p, int64(c.off))
		if n != c.want || n < c.n && err != io.EOF || n == c.n && err != nil && err != io.EOF {
			k.Errorf("ReadAt %d bytes at %d = %d, %v, want %d", c.n, c.off, n, err, c.want)
			continue
		}
		if n > 0 && string(p[:n]) != content[c.off:c.off+n] {
			k.Errorf("ReadAt %d bytes at %d returned other bytes", c.n, c.off)
		}
	}
	// The open file stays readable after its name is gone.
	k.ok(k.FS.Remove(k.ctx, k.path("file")))
	p := make([]byte, 10)
	if n, err := f.ReadAt(k.ctx, p, 0); n != 10 {
		k.Errorf("after the removal ReadAt = %d, %v", n, err)
	}
}

func checkSpace(k *kit) {
	space, err := k.FS.Space(k.ctx, k.Dir)
	if !k.FS.Can(fsys.CanSpace) {
		k.is(err, fsys.ErrUnsupported)
		return
	}
	k.ok(err)
	if space.Total <= 0 || space.Free < 0 || space.Free > space.Total {
		k.Errorf("space %+v", space)
	}
	_, err = k.FS.Space(k.ctx, k.path("none"))
	k.is(err, fsys.ErrNotExist)
}

func checkCancelled(k *kit) {
	file := k.write("file", "old")
	state := k.stat(file).Version()
	f, err := k.FS.Open(k.ctx, file)
	k.ok(err)
	defer f.Close()
	ctx, cancel := context.WithCancel(k.ctx)
	cancel()
	calls := map[string]func() error{
		"Home":       func() error { _, err := k.FS.Home(ctx); return err },
		"List":       func() error { _, err := k.FS.List(ctx, k.Dir); return err },
		"Stat":       func() error { _, err := k.FS.Stat(ctx, file); return err },
		"Lstat":      func() error { _, err := k.FS.Lstat(ctx, file); return err },
		"Open":       func() error { _, err := k.FS.Open(ctx, file); return err },
		"ReadAt":     func() error { _, err := f.ReadAt(ctx, make([]byte, 1), 0); return err },
		"Create":     func() error { return k.FS.Create(ctx, k.path("new"), 0o644, strings.NewReader("")) },
		"Replace":    func() error { _, err := k.FS.Replace(ctx, file, strings.NewReader("new"), state); return err },
		"Rename":     func() error { return k.FS.Rename(ctx, file, k.path("new")) },
		"RenameOver": func() error { return k.FS.RenameOver(ctx, file, k.path("new")) },
		"Remove":     func() error { return k.FS.Remove(ctx, file) },
		"Mkdir":      func() error { return k.FS.Mkdir(ctx, k.path("new"), 0o755) },
		"Chmod":      func() error { return k.FS.Chmod(ctx, file, 0o600) },
		"Chown":      func() error { return k.FS.Chown(ctx, file, -1, -1) },
		"Run":        func() error { _, err := k.FS.Run(ctx, fsys.Command{Args: []string{"true"}}); return err },
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, context.Canceled) {
			k.Errorf("%s: error %v, want %v", name, err, context.Canceled)
		}
	}
	k.holds(file, "old")
	k.mode(file, 0o644)
	k.only(k.Dir, "file")
}
