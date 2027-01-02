package local

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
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

// TestMoveHasNoOtherWay has the exclusive rename refused in every way a file system may. Windows gives no error that
// stands for a file system without one, so nothing else is tried.
func TestMoveHasNoOtherWay(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	put(t, a, "file=x")
	from, to := opened(t, a), opened(t, b)
	for _, no := range []error{windows.ERROR_NOT_SUPPORTED, windows.ERROR_INVALID_FUNCTION, windows.ERROR_INVALID_PARAMETER, windows.ERROR_CALL_NOT_IMPLEMENTED,
		windows.STATUS_NOT_SUPPORTED, windows.STATUS_NOT_IMPLEMENTED, windows.STATUS_INVALID_DEVICE_REQUEST, windows.STATUS_INVALID_PARAMETER} {
		err := moveWithout(t, from, "file", to, "new", func(_, _ spot) error { return ntError(no) })
		if err == nil {
			t.Errorf("%v: moved in another way", no)
		}
	}
	holds(t, a, "file=x")
	holds(t, b)

	// Without any look at the target, the exclusive rename itself refuses a taken name.
	put(t, a, "folder/")
	put(t, b, "taken=y", "empty/")
	for _, name := range []string{"file", "folder"} {
		for _, newName := range []string{"taken", "empty"} {
			source, err := openSpot(from, name)
			must(t, err)
			target, err := openSpot(to, newName)
			must(t, err)
			if err := moveExclusive(source, target); !errors.Is(err, syscall.EEXIST) {
				t.Errorf("%s to %s: %v", name, newName, err)
			}
			must(t, source.dir.Close())
			must(t, target.dir.Close())
		}
	}
	holds(t, a, "file=x", "folder/")
	holds(t, b, "taken=y", "empty/")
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

func TestOpenFolderRefusesJunction(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "real/")
	junction := filepath.Join(dir, "junction")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", junction, filepath.Join(dir, "real")).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v\n%s", err, out)
	}
	for _, path := range []string{junction, junction + `\`} {
		f, err := OpenFolder(path)
		if err == nil {
			_ = f.Close()
		}
		wantKind(t, err, fsys.ErrNotExist)
	}
}
