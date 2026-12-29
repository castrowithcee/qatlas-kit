package trash_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/local"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/trash"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// machine is a host in memory with a second file system at /mnt/disk one and owners the test sets.
type machine struct {
	*memfs.FS
	owners map[string]int
}

const disk = "/mnt/disk one"

func newMachine(t *testing.T) *machine {
	m := &machine{memfs.New(), map[string]int{}}
	for _, dir := range []string{"/proc", "/proc/self", "/mnt", disk, "/data"} {
		must(t, m.Mkdir(t.Context(), dir, 0o755))
	}
	m.write(t, "/proc/self/mounts", "/dev/a / ext4 rw 0 0\nproc /proc proc rw 0 0\n/dev/b /mnt/disk\\040one ext4 rw 0 0\n")
	return m
}

func (m *machine) write(t *testing.T, name, text string) {
	t.Helper()
	must(t, m.FS.Create(t.Context(), name, 0o640, strings.NewReader(text)))
}

func (m *machine) Rename(ctx context.Context, from, to string) error {
	on := func(p string) bool { return strings.HasPrefix(p, disk+"/") }
	if on(from) != on(to) {
		return &fsys.Error{Op: fsys.OpRename, Path: from, Kind: fsys.ErrUnsupported}
	}
	return m.FS.Rename(ctx, from, to)
}

func (m *machine) Lstat(ctx context.Context, name string) (fsys.Info, error) {
	info, err := m.FS.Lstat(ctx, name)
	if uid, ok := m.owners[name]; ok {
		info.UID = uid
	}
	return info, err
}

func content(t *testing.T, f fsys.FS, name string) string {
	t.Helper()
	h, err := f.Open(t.Context(), name)
	must(t, err)
	defer h.Close()
	text, err := io.ReadAll(io.NewSectionReader(fsys.ReaderAt(t.Context(), h), 0, 1<<20))
	must(t, err)
	return string(text)
}

func open(t *testing.T, f fsys.FS) *trash.Trash {
	t.Helper()
	bin, err := trash.Open(t.Context(), f, true)
	must(t, err)
	return bin
}

// device is the way to this device.
func device(t *testing.T) fsys.FS {
	t.Helper()
	f, err := local.New(local.Options{})
	must(t, err)
	return f
}

// TestNames puts entries with awkward and with equal names into the trash and brings each back.
func TestNames(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "")
	for _, way := range []string{"memory", "local"} {
		t.Run(way, func(t *testing.T) {
			ctx := t.Context()
			var f fsys.FS = memfs.New()
			dir := memfs.HomeDir + "/work"
			if way == "local" {
				if runtime.GOOS == "windows" {
					t.Skip("it would use the Recycle Bin of this device")
				}
				home := t.TempDir()
				t.Setenv("HOME", home)
				t.Setenv("XDG_DATA_HOME", path.Join(home, "data"))
				f, dir = device(t), path.Join(home, "work")
			}
			must(t, f.Mkdir(ctx, dir, 0o755))
			// The trash keeps paths without links, and the temporary folder of macOS lies behind one.
			dir, err := fsys.RealPath(ctx, f, dir)
			must(t, err)
			names := []string{"with space", "Grüße.txt", ".hidden", "-rf", `back\slash`, "new\nline", "100%", "a=b;c#d?e", "日本", strings.Repeat("x", 250) + ".txt"}
			bin := open(t, f)
			if way == "local" {
				bin.KeepToHome()
			}
			checkNames(t, f, bin, dir, names)
		})
	}
}

func checkNames(t *testing.T, f fsys.FS, bin *trash.Trash, dir string, names []string) {
	t.Helper()
	ctx := t.Context()
	for _, name := range names {
		for range 3 {
			at := path.Join(dir, name)
			must(t, f.Create(ctx, at, 0o640, strings.NewReader(name)))
			item, err := bin.Put(ctx, at)
			must(t, err)
			if _, err := f.Lstat(ctx, at); !errors.Is(err, fsys.ErrNotExist) {
				t.Errorf("%q is still there: %v", name, err)
			}
			if content(t, f, item.Path) != name {
				t.Errorf("%q has another content", name)
			}
		}
	}
	items, err := bin.List(ctx)
	must(t, err)
	if len(items) != 3*len(names) {
		t.Fatalf("%d items", len(items))
	}
	back := map[string]int{}
	for _, item := range items {
		// Nothing but what this test put there is ever moved.
		if path.Dir(item.From) != dir {
			t.Fatalf("an entry of somebody else: %+v", item)
		}
		if time.Since(item.Deleted) > time.Minute || time.Since(item.Deleted) < -time.Minute {
			t.Errorf("deleted at %v", item.Deleted)
		}
		to := path.Join(dir, fmt.Sprintf("%d", back[item.From]))
		back[item.From]++
		must(t, trash.Restore(ctx, f, item, to, false))
		if content(t, f, to) != path.Base(item.From) {
			t.Errorf("%q does not belong to its origin", item.From)
		}
		must(t, f.Remove(ctx, to))
	}
	for _, name := range names {
		if back[path.Join(dir, name)] != 3 {
			t.Errorf("%q came back %d times", name, back[path.Join(dir, name)])
		}
	}
	if items, err = bin.List(ctx); err != nil || len(items) != 0 {
		t.Errorf("left: %+v, %v", items, err)
	}
}

// TestSpecification looks at the files another program reads.
func TestSpecification(t *testing.T) {
	m, ctx := newMachine(t), t.Context()
	m.write(t, "/data/50% off ü.txt", "x")
	item, err := open(t, m).Put(ctx, "/data/50% off ü.txt")
	must(t, err)
	base := memfs.HomeDir + "/.local/share/Trash"
	want := "[Trash Info]\nPath=/data/50%25%20off%20%C3%BC.txt\nDeletionDate=" + item.Deleted.Local().Format("2006-01-02T15:04:05") + "\n"
	if got := content(t, m, base+"/info/50% off ü.txt.trashinfo"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	for _, dir := range []string{base, base + "/files", base + "/info"} {
		if info, err := m.Lstat(ctx, dir); err != nil || info.Mode != fs.ModeDir|0o700 {
			t.Errorf("%s: %v, %v", dir, info.Mode, err)
		}
	}
	// Another program wrote these.
	m.write(t, base+"/files/other", "y")
	m.write(t, base+"/info/other.trashinfo", "[Trash Info]\nDeletionDate=2026-02-03T04:05:06\nFuture=1\nPath=/data/a%20b\nPath=/wrong\n")
	m.write(t, base+"/files/stray", "z")
	m.write(t, base+"/info/gone.trashinfo", "[Trash Info]\nPath=/data/gone\n")
	items, err := open(t, m).List(ctx)
	must(t, err)
	got := ""
	for _, i := range items {
		got += path.Base(i.Path) + ">" + i.From + " "
	}
	if got != "50% off ü.txt>/data/50% off ü.txt other>/data/a b stray> " || !items[1].Deleted.Equal(time.Date(2026, 2, 3, 4, 5, 6, 0, time.Local)) {
		t.Errorf("got %q, %v", got, items[1].Deleted)
	}
}

func TestOtherFileSystem(t *testing.T) {
	m, ctx := newMachine(t), t.Context()
	must(t, m.Mkdir(ctx, disk+"/sub", 0o755))
	m.write(t, disk+"/sub/a", "1")
	item, err := open(t, m).Put(ctx, disk+"/sub/a")
	must(t, err)
	if item.Path != disk+"/.Trash-1000/files/a" || !strings.Contains(content(t, m, disk+"/.Trash-1000/info/a.trashinfo"), "\nPath=sub/a\n") {
		t.Errorf("got %+v", item)
	}
	// An administrator made one for everybody.
	must(t, m.Mkdir(ctx, disk+"/.Trash", 0o777))
	m.write(t, disk+"/sub/b", "2")
	item, err = open(t, m).Put(ctx, disk+"/sub/b")
	must(t, err)
	if item.Dir != disk+"/.Trash-1000" {
		t.Errorf("a shared trash without the sticky bit is used: %+v", item)
	}
	must(t, m.Chmod(ctx, disk+"/.Trash", 0o777|fs.ModeSticky))
	m.write(t, disk+"/sub/c", "3")
	item, err = open(t, m).Put(ctx, disk+"/sub/c")
	must(t, err)
	if item.Dir != disk+"/.Trash/1000" {
		t.Errorf("got %+v", item)
	}
	// What leads out of the file system is no origin.
	for i, bad := range []string{"../../etc/x", "/etc/x", "sub/../../x"} {
		m.write(t, fmt.Sprintf("%s/.Trash-1000/files/bad%d", disk, i), "x")
		m.write(t, fmt.Sprintf("%s/.Trash-1000/info/bad%d.trashinfo", disk, i), "[Trash Info]\nPath="+bad+"\n")
	}
	items, err := open(t, m).List(ctx)
	must(t, err)
	origins := map[string]int{}
	for _, i := range items {
		origins[i.From]++
	}
	if len(items) != 6 || origins[""] != 3 || origins[disk+"/sub/a"] != 1 || origins[disk+"/sub/c"] != 1 {
		t.Errorf("got %+v", items)
	}
}

// TestRefused keeps every entry at its place and names the reason.
func TestRefused(t *testing.T) {
	base := memfs.HomeDir + "/.local/share/Trash"
	full := func(_ context.Context, op fsys.Op, _ string) error {
		if op == fsys.OpCreate {
			return fsys.ErrNoSpace
		}
		return nil
	}
	for _, c := range []struct {
		name, path string
		prepare    func(t *testing.T, m *machine)
		why        error
	}{
		{"link", "/data/a", func(t *testing.T, m *machine) {
			must(t, m.Mkdir(t.Context(), "/data/elsewhere", 0o700))
			must(t, m.Symlink(t.Context(), "/data/elsewhere", base))
		}, trash.ErrForeign},
		{"link inside", "/data/a", func(t *testing.T, m *machine) {
			must(t, m.Mkdir(t.Context(), base, 0o700))
			must(t, m.Symlink(t.Context(), "/data", base+"/files"))
		}, trash.ErrForeign},
		{"file", "/data/a", func(t *testing.T, m *machine) { m.write(t, base, "") }, trash.ErrForeign},
		{"of somebody else", "/data/a", func(t *testing.T, m *machine) {
			must(t, m.Mkdir(t.Context(), base, 0o777))
			m.owners[base] = 1001
		}, trash.ErrForeign},
		{"of somebody else on a disk", disk + "/a", func(t *testing.T, m *machine) {
			must(t, m.Mkdir(t.Context(), disk+"/.Trash-1000", 0o777))
			m.owners[disk+"/.Trash-1000"] = 1001
		}, trash.ErrForeign},
		{"link on a disk", disk + "/a", func(t *testing.T, m *machine) { must(t, m.Symlink(t.Context(), base, disk+"/.Trash-1000")) }, trash.ErrForeign},
		{"disk without rights", disk + "/sub/a", func(t *testing.T, m *machine) { must(t, m.Chmod(t.Context(), disk, 0o500)) }, fsys.ErrPermission},
		{"full disk", "/data/a", func(_ *testing.T, m *machine) { m.Before = full }, fsys.ErrNoSpace},
		{"the trash itself", base + "/files", func(*testing.T, *machine) {}, trash.ErrInTrash},
		{"a folder above the trash", memfs.HomeDir, func(*testing.T, *machine) {}, trash.ErrInTrash},
		{"unknown file systems", disk + "/a", func(t *testing.T, m *machine) { must(t, m.Remove(t.Context(), "/proc/self/mounts")) }, trash.ErrFileSystem},
	} {
		t.Run(c.name, func(t *testing.T) {
			m, ctx := newMachine(t), t.Context()
			for _, dir := range []string{path.Dir(path.Dir(base)), path.Dir(base), disk + "/sub"} {
				must(t, m.Mkdir(ctx, dir, 0o755))
			}
			for _, name := range []string{"/data/a", disk + "/a", disk + "/sub/a"} {
				m.write(t, name, "kept")
			}
			if c.name == "the trash itself" {
				_, err := open(t, m).Put(ctx, "/data/a")
				must(t, err)
			}
			c.prepare(t, m)
			_, err := open(t, m).Put(ctx, c.path)
			if !errors.Is(err, trash.ErrNone) || !errors.Is(err, c.why) {
				t.Errorf("got %v, want %v", err, c.why)
			}
			if _, err := m.Lstat(ctx, c.path); err != nil {
				t.Error(err)
			}
		})
	}
}

// TestEraseFollowsNoLink deletes a tree with links that lead out of it and a folder nobody may change.
func TestEraseFollowsNoLink(t *testing.T) {
	m, ctx := newMachine(t), t.Context()
	must(t, m.Mkdir(ctx, "/data/kept", 0o755))
	m.write(t, "/data/kept/file", "x")
	for _, dir := range []string{"/data/tree", "/data/tree/sub"} {
		must(t, m.Mkdir(ctx, dir, 0o755))
	}
	must(t, m.Symlink(ctx, "/data/kept", "/data/tree/sub/out"))
	must(t, m.Symlink(ctx, "/data/kept", "/data/link"))
	m.write(t, "/data/tree/sub/file", "x")
	must(t, m.Chmod(ctx, "/data/tree/sub", 0o555))
	must(t, trash.Erase(ctx, m, "/data/tree"))
	must(t, trash.Erase(ctx, m, "/data/link"))
	if got, err := fsys.Entries(ctx, m, "/data"); err != nil || len(got) != 1 {
		t.Errorf("left: %v, %v", got, err)
	}
	if content(t, m, "/data/kept/file") != "x" {
		t.Error("the target is gone")
	}

	// A folder that turns into a link between two looks keeps the target as well.
	must(t, m.Mkdir(ctx, "/data/swap", 0o755))
	looks := 0
	m.Before = func(_ context.Context, op fsys.Op, name string) error {
		if op == fsys.OpLstat && name == "/data/swap" {
			if looks++; looks == 2 {
				m.Before = nil
				must(t, m.Remove(ctx, "/data/swap"))
				must(t, m.Symlink(ctx, "/data/kept", "/data/swap"))
			}
		}
		return nil
	}
	if err := trash.Erase(ctx, m, "/data/swap"); !errors.Is(err, fsys.ErrChanged) {
		t.Errorf("got %v", err)
	}
	if content(t, m, "/data/kept/file") != "x" {
		t.Error("the target is gone")
	}
}

func TestMac(t *testing.T) {
	m, ctx := newMachine(t), t.Context()
	for _, dir := range []string{"/System", "/System/Library", "/System/Library/CoreServices"} {
		must(t, m.Mkdir(ctx, dir, 0o755))
	}
	m.Command = func(_ context.Context, cmd fsys.Command) (int, error) {
		if cmd.Args[0] == "df" {
			fmt.Fprint(cmd.Stdout, "Filesystem 512-blocks Used Available Capacity  Mounted on\n/dev/disk1 100 1 99     1%    /\n"+
				"map auto_home 0 0 0   100%    /home/x\n/dev/disk2 100 1 99     1%    /mnt/disk one\n")
			return 0, nil
		}
		fmt.Fprint(cmd.Stdout, "1000\n+0200\n\n")
		return 0, nil
	}
	m.write(t, "/data/a", "1")
	m.write(t, "/data/b", "2")
	m.write(t, disk+"/c", "3")
	bin := open(t, m)
	for _, name := range []string{"/data/a", "/data/b", disk + "/c"} {
		_, err := bin.Put(ctx, name)
		must(t, err)
	}
	dir := memfs.HomeDir + "/.Trash"
	if content(t, m, dir+"/a") != "1" {
		t.Error("the Finder does not see the file")
	}
	// The Finder emptied the trash of b and put another b there.
	must(t, m.Remove(ctx, dir+"/b"))
	m.write(t, dir+"/b", "another")
	must(t, m.SetModTime(ctx, dir+"/b", time.Unix(1, 0)))
	m.write(t, dir+"/.DS_Store", "")
	items, err := bin.List(ctx)
	must(t, err)
	from := map[string]string{}
	for _, i := range items {
		from[i.Path] = i.From
	}
	if len(items) != 3 || from[dir+"/a"] != "/data/a" || from[dir+"/b"] != "" || from[disk+"/.Trash-1000/files/c"] != disk+"/c" {
		t.Errorf("got %v", from)
	}
}

// rootHost is a machine whose new entries belong to root, reached by a way with the rights of root.
type rootHost struct {
	*machine
	rooted, asks bool
}

func (r rootHost) Root() bool { return r.rooted }

func (r rootHost) Can(c fsys.Capability) bool {
	if c == fsys.CanRoot {
		return r.asks
	}
	return r.machine.Can(c)
}

func (r rootHost) Lstat(ctx context.Context, name string) (fsys.Info, error) {
	info, err := r.FS.Lstat(ctx, name)
	info.UID = r.owners[name]
	return info, err
}

func newRootHost(t *testing.T, rooted, asks bool) rootHost {
	t.Helper()
	m := newMachine(t)
	for _, dir := range []string{"/etc", "/root", disk + "/sub"} {
		must(t, m.Mkdir(t.Context(), dir, 0o755))
	}
	m.write(t, "/etc/passwd", "root:x:0:0:root:/root:/bin/sh\n")
	// As fsys.Rooted says: with only the rights of root, a call on files that asks for those of the user fails.
	m.Before = func(ctx context.Context, op fsys.Op, _ string) error {
		if rooted && op != fsys.OpRun && fsys.WithOwnRights(ctx) {
			return fsys.ErrUnsupported
		}
		if asks && (op == fsys.OpCreate || op == fsys.OpRename || op == fsys.OpRemove) && !fsys.WithRoot(ctx) {
			return fsys.ErrPermission
		}
		return nil
	}
	return rootHost{m, rooted, asks}
}

// TestRoot reaches the trash of root over both kinds of way, with every check in place.
func TestRoot(t *testing.T) {
	for name, way := range map[string][2]bool{"rooted": {true, false}, "may ask": {false, true}} {
		t.Run(name, func(t *testing.T) {
			r, ctx := newRootHost(t, way[0], way[1]), t.Context()
			// The test arranges its files with the rights the way takes.
			write := func(at string) {
				must(t, r.Create(fsys.AsRoot(ctx), at, 0o600, strings.NewReader("x")))
			}
			write("/data/a")
			write(disk + "/sub/b")
			bin, err := trash.OpenRoot(ctx, r, false)
			must(t, err)
			for at, dir := range map[string]string{"/data/a": "/root/.local/share/Trash", disk + "/sub/b": disk + "/.Trash-0"} {
				item, err := bin.Put(ctx, at)
				must(t, err)
				if item.Dir != dir || !item.Root {
					t.Errorf("got %+v", item)
				}
			}
			items, err := bin.List(ctx)
			must(t, err)
			if len(items) != 2 {
				t.Fatalf("got %+v", items)
			}
			must(t, trash.Restore(ctx, r, items[0], items[0].From, false))
			must(t, trash.Delete(ctx, r, items[1]))
			if left, err := bin.List(ctx); err != nil || len(left) != 0 {
				t.Errorf("left %+v, %v", left, err)
			}
		})
	}
}

// TestRootRefused keeps the checks of the trash also with the rights of root.
func TestRootRefused(t *testing.T) {
	base := "/root/.local/share/Trash"
	for name, c := range map[string]struct {
		at      string
		prepare func(t *testing.T, r rootHost, ctx context.Context)
		why     error
	}{
		"link": {"/data/a", func(t *testing.T, r rootHost, ctx context.Context) {
			must(t, r.Mkdir(ctx, "/root/.local", 0o700))
			must(t, r.Mkdir(ctx, "/root/.local/share", 0o700))
			must(t, r.Symlink(ctx, "/data", base))
		}, trash.ErrForeign},
		"of somebody else": {disk + "/a", func(t *testing.T, r rootHost, ctx context.Context) {
			must(t, r.Mkdir(ctx, disk+"/.Trash-0", 0o777))
			r.owners[disk+"/.Trash-0"] = 1000
		}, trash.ErrForeign},
		"no file system": {disk + "/a", func(t *testing.T, r rootHost, ctx context.Context) {
			must(t, r.Remove(ctx, "/proc/self/mounts"))
		}, trash.ErrFileSystem},
	} {
		t.Run(name, func(t *testing.T) {
			r, ctx := newRootHost(t, true, false), fsys.AsRoot(t.Context())
			for _, at := range []string{"/data/a", disk + "/a"} {
				must(t, r.Create(ctx, at, 0o600, strings.NewReader("kept")))
			}
			c.prepare(t, r, ctx)
			bin, err := trash.OpenRoot(t.Context(), r, false)
			must(t, err)
			if _, err := bin.Put(t.Context(), c.at); !errors.Is(err, trash.ErrNone) || !errors.Is(err, c.why) {
				t.Errorf("got %v, want %v", err, c.why)
			}
			if _, err := r.Lstat(ctx, c.at); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestRootNeedsItsRights(t *testing.T) {
	ctx := t.Context()
	if _, err := trash.OpenRoot(ctx, newRootHost(t, false, false), false); !errors.Is(err, fsys.ErrUnsupported) {
		t.Errorf("a way without them gives %v", err)
	}
	// The trash of the user is not to be had with those of root alone.
	if _, err := trash.Open(ctx, newRootHost(t, true, false), false); !errors.Is(err, fsys.ErrUnsupported) {
		t.Errorf("Open over a rooted way gives %v", err)
	}
	f := memfs.New()
	f.Windows = true
	bin, err := trash.OpenRoot(ctx, f, true)
	must(t, err)
	if _, err := bin.Put(ctx, "/C:/a"); !errors.Is(err, trash.ErrAdmin) || !errors.Is(err, trash.ErrNone) {
		t.Errorf("Windows gives %v", err)
	}
}
