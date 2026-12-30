package local

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// TestMoveInUse keeps files open as most programs on Windows do.
func TestMoveInUse(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	put(t, a, "file=x", "used=y")
	put(t, b, "used=z")
	for _, at := range []string{filepath.Join(a, "used"), filepath.Join(b, "used")} {
		name, err := windows.UTF16PtrFromString(at)
		must(t, err)
		h, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
		must(t, err)
		defer windows.CloseHandle(h)
	}
	from, to := opened(t, a), opened(t, b)
	wantKind(t, Move(from, "used", to, "new", MoveOptions{}), fsys.ErrInUse)
	wantKind(t, Move(from, "file", to, "used", MoveOptions{}), fsys.ErrExist)
	if err := Move(from, "file", to, "used", MoveOptions{Replace: true}); err == nil {
		t.Error("a file in use was replaced")
	}
	for _, at := range []string{filepath.Join(a, "file"), filepath.Join(a, "used"), filepath.Join(b, "used")} {
		if _, err := os.Lstat(at); err != nil {
			t.Error(err)
		}
	}
}

func TestMoveJunction(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	put(t, a, "real/", "real/kept=x")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(a, "junction"), filepath.Join(a, "real")).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v\n%s", err, out)
	}
	must(t, Move(opened(t, a), "junction", opened(t, b), "junction", MoveOptions{}))
	holds(t, a, "real/")
	holds(t, filepath.Join(a, "real"), "kept=x")
	if target, err := os.Readlink(filepath.Join(b, "junction")); err != nil || filepath.Base(target) != "real" {
		t.Errorf("the junction leads to %s, %v", target, err)
	}
}
