package filesearch

import (
	"context"
	"fmt"
	"path"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/local"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/internal/lowpriority"
)

// drives stands for a host with network drives at these places below the root.
func drives(names ...string) func(context.Context, string) []string {
	return func(context.Context, string) []string { return names }
}

// touched notes every path the host is asked about.
func touched(f *memfs.FS) func() []string {
	var mu sync.Mutex
	var all []string
	f.Before = func(_ context.Context, _ fsys.Op, name string) error {
		mu.Lock()
		defer mu.Unlock()
		all = append(all, name)
		return nil
	}
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(all)
	}
}

// netTree has a drive below the root, one in another folder and a file beside each.
func netTree(t *testing.T) *memfs.FS {
	t.Helper()
	f := memfs.New()
	for _, dir := range []string{"/w", "/w/nas", "/w/nas/deep", "/w/nas2", "/w/mnt", "/w/mnt/my nas"} {
		check(t, f.Mkdir(t.Context(), dir, 0o755))
	}
	for _, name := range []string{"/w/a", "/w/nas/b", "/w/nas/deep/c", "/w/nas2/d", "/w/mnt/e", "/w/mnt/my nas/f"} {
		check(t, f.Create(t.Context(), name, 0o644, strings.NewReader("")))
	}
	return f
}

func TestNetworkDrivesAreNotEntered(t *testing.T) {
	f := netTree(t)
	asked := touched(f)
	tree := Tree{Files: f, Root: "/w", NetworkDrives: func(_ context.Context, root string) []string {
		if root != "/w" {
			t.Errorf("asked for the drives below %s", root)
		}
		return []string{"nas", "mnt/my nas/", "gone"}
	}}
	x := Read(t.Context(), tree)
	if s := x.Wait(); s.Err != nil || s.Unreadable != 0 {
		t.Errorf("got %+v", s)
	}
	if got := x.Files(); !slices.Equal(got, []string{"a", "mnt/e", "nas2/d"}) {
		t.Errorf("got %q", got)
	}
	if got := x.NetworkDrives(); !slices.Equal(got, []string{"mnt/my nas", "nas"}) {
		t.Errorf("left out: %q", got)
	}
	for _, name := range asked() {
		if name == "/w/nas" || strings.HasPrefix(name, "/w/nas/") || strings.HasPrefix(name, "/w/mnt/my nas") {
			t.Errorf("asked for %s", name)
		}
	}
}

// TestNetworkDriveAsRoot has the root on such a drive, which the host names or not.
func TestNetworkDriveAsRoot(t *testing.T) {
	for _, names := range [][]string{nil, {"."}, {""}, {"/w/nas"}, {"../nas"}, {"..", "/"}} {
		x := Read(t.Context(), Tree{Files: netTree(t), Root: "/w/nas", NetworkDrives: drives(names...)})
		if s := x.Wait(); s.Err != nil || !slices.Equal(x.Files(), []string{"b", "deep/c"}) || len(x.NetworkDrives()) != 0 {
			t.Errorf("%q: got %q without %q, %+v", names, x.Files(), x.NetworkDrives(), s)
		}
	}
}

// TestUnknownDrivesAreRead has a host that cannot tell the kind of its drives.
func TestUnknownDrivesAreRead(t *testing.T) {
	want, _ := paths(t, Tree{Files: netTree(t), Root: "/w"})
	got, s := paths(t, Tree{Files: netTree(t), Root: "/w", NetworkDrives: drives()})
	if !slices.Equal(got, want) || len(got) != 11 || s.Err != nil {
		t.Errorf("got %q, want %q, %+v", got, want, s)
	}
}

// TestGitDoesNotEnterNetworkDrives has Git only where no drive is in its way, since it would look into it.
func TestGitDoesNotEnterNetworkDrives(t *testing.T) {
	f := host(t)
	var mu sync.Mutex
	var dirs []string
	f.Command = func(_ context.Context, cmd fsys.Command) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		dirs = append(dirs, cmd.Dir)
		return 128, nil
	}
	for _, c := range []struct{ drive, want string }{{"repo/build", "[]"}, {"sub", "[/w/repo]"}, {"repo", "[]"}, {"repository", "[/w/repo]"}} {
		dirs = nil
		Read(t.Context(), Tree{Files: f, Root: "/w", UseGit: true, NetworkDrives: drives(c.drive)}).Wait()
		if got := fmt.Sprint(dirs); got != c.want {
			t.Errorf("with a drive at %s Git runs in %s, want %s", c.drive, got, c.want)
		}
	}
}

// TestFindDoesNotEnterNetworkDrives runs the find of this device.
func TestFindDoesNotEnterNetworkDrives(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs the find of Unix")
	}
	f, err := local.New(local.Options{})
	check(t, err)
	root := path.Join(t.TempDir(), "w")
	check(t, f.Mkdir(t.Context(), root, 0o755))
	for _, dir := range []string{"na*s", "na*s/deep", "naas", ".nas", "sub"} {
		check(t, f.Mkdir(t.Context(), path.Join(root, dir), 0o755))
		check(t, f.Create(t.Context(), path.Join(root, dir, "file"), 0o644, strings.NewReader("")))
	}
	for _, find := range []bool{false, true} {
		x := Read(t.Context(), Tree{Files: f, Root: root, UseFind: find, LowPriority: true, NetworkDrives: drives("na*s", ".nas", "sub/file")})
		if s := x.Wait(); s.Err != nil || s.Unreadable != 0 || !slices.Equal(x.Files(), []string{"naas/file"}) {
			t.Errorf("find %v: got %q, %+v", find, x.Files(), s)
		}
		// A hidden one is left out anyway.
		if got := x.NetworkDrives(); !slices.Equal(got, []string{"na*s", "sub/file"}) {
			t.Errorf("find %v: left out %q", find, got)
		}
	}
}

// TestReadingGivesWay asks the system for the priority of every thread that reads.
func TestReadingGivesWay(t *testing.T) {
	usual, err := lowpriority.Level()
	check(t, err)
	f := memfs.New()
	for i := range 40 {
		check(t, f.Mkdir(t.Context(), fmt.Sprintf("/home/user/%d", i), 0o755))
		check(t, f.Mkdir(t.Context(), fmt.Sprintf("/home/user/%d/.git", i), 0o755))
	}
	var mu sync.Mutex
	var levels []int
	note := func() {
		level, err := lowpriority.Level()
		mu.Lock()
		defer mu.Unlock()
		if levels = append(levels, level); err != nil {
			t.Error(err)
		}
	}
	f.Before = func(context.Context, fsys.Op, string) error { note(); return nil }
	for _, low := range []bool{false, true} {
		for _, find := range []bool{false, true} {
			levels = nil
			f.Command = func(_ context.Context, cmd fsys.Command) (int, error) {
				if note(); cmd.LowPriority != low {
					t.Errorf("%q with the priority low: %v", cmd.Args, cmd.LowPriority)
				}
				return 0, nil
			}
			if s := Read(t.Context(), Tree{Files: f, Root: memfs.HomeDir, UseGit: true, UseFind: find, LowPriority: low}).Wait(); s.Err != nil {
				t.Fatal(s.Err)
			}
			if len(levels) == 0 || low && slices.Min(levels) <= usual || !low && (slices.Min(levels) != usual || slices.Max(levels) != usual) {
				t.Errorf("low %v, find %v: the levels are %v, usual is %d", low, find, levels, usual)
			}
		}
	}
	if level, err := lowpriority.Level(); err != nil || level != usual {
		t.Errorf("the level of the caller went from %d to %d, %v", usual, level, err)
	}
}
