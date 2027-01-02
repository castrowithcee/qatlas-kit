package local

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

func folder(t *testing.T, path string) *Folder {
	t.Helper()
	f, err := OpenFolder(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// unreadable takes the right to read dir away until the returned function runs, at the latest at the end of the test.
func unreadable(t *testing.T, dir string) (again func()) {
	t.Helper()
	set := func(mode os.FileMode, rule ...string) {
		t.Helper()
		if runtime.GOOS != "windows" {
			if err := os.Chmod(dir, mode); err != nil {
				t.Fatal(err)
			}
		} else if out, err := exec.Command("icacls", append([]string{dir}, rule...)...).CombinedOutput(); err != nil {
			t.Fatalf("icacls: %v\n%s", err, out)
		}
	}
	const everyone = "*S-1-1-0"
	again = func() { t.Helper(); set(0o700, "/remove:d", everyone) }
	t.Cleanup(again)
	set(0o300, "/deny", everyone+":(RD)")
	if _, err := os.ReadDir(dir); err == nil {
		t.Skip("this user may read every folder")
	}
	if _, err := os.OpenRoot(dir); err == nil {
		t.Fatal("os.OpenRoot does without the right to read")
	}
	return again
}

func TestFolderMove(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	put(t, a, "file=x", "second=z", "folder/", "link -> gone")
	put(t, b, "taken=y", "other/")
	from, to := folder(t, a), folder(t, b)
	wantKind(t, from.Move("file", to, "taken", MoveOptions{}), fsys.ErrExist)
	wantKind(t, from.Move("folder", to, "other", MoveOptions{Replace: true}), fsys.ErrExist)
	wantKind(t, from.Move("gone", to, "new", MoveOptions{}), fsys.ErrNotExist)
	wantKind(t, from.Move("../file", to, "new", MoveOptions{}), fsys.ErrInvalid)
	wantKind(t, from.Move("file", to, "../new", MoveOptions{}), fsys.ErrInvalid)
	for _, name := range []string{"file", "folder", "link"} {
		if err := from.Move(name, to, name, MoveOptions{}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := from.Move("second", to, "taken", MoveOptions{Replace: true}); err != nil {
		t.Error(err)
	}
	// Both of them can be one folder, and a readable one changes the case of a name everywhere.
	if err := to.Move("file", to, "FILE", MoveOptions{}); err != nil {
		t.Error(err)
	}
	holds(t, a)
	holds(t, b, "FILE=x", "folder/", "link -> gone", "taken=z", "other/")

	if err := from.Close(); err != nil {
		t.Fatal(err)
	}
	if err := to.Move("FILE", from, "file", MoveOptions{}); !errors.Is(err, os.ErrClosed) {
		t.Errorf("into a closed folder: %v", err)
	}
	if err := from.Move("file", to, "file", MoveOptions{}); !errors.Is(err, os.ErrClosed) {
		t.Errorf("out of a closed folder: %v", err)
	}
}

// TestFolderOfRoot moves from a Root to a Folder and back, and closes the Root first.
func TestFolderOfRoot(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	put(t, a, "file=x")
	root, to := opened(t, a), folder(t, b)
	from, err := FolderOf(root)
	if err != nil {
		t.Fatal(err)
	}
	defer from.Close()
	if err := root.Close(); err != nil {
		t.Fatal(err)
	}
	if err := from.Move("file", to, "moved", MoveOptions{}); err != nil {
		t.Fatal(err)
	}
	holds(t, b, "moved=x")
	if err := to.Move("moved", from, "back", MoveOptions{}); err != nil {
		t.Fatal(err)
	}
	holds(t, a, "back=x")
	if _, err := FolderOf(root); !errors.Is(err, os.ErrClosed) {
		t.Errorf("of a closed root: %v", err)
	}
}

func TestFolderWithoutTheRightToRead(t *testing.T) {
	for name, closed := range map[string][2]bool{"from": {true, false}, "to": {false, true}, "both": {true, true}} {
		t.Run(name, func(t *testing.T) {
			a, b := t.TempDir(), t.TempDir()
			put(t, a, "file=x", "second=z", "folder/", "folder/inner/", "link -> gone", "stays=x")
			put(t, b, "taken=y", "other/")
			readable := func() {}
			for i, dir := range []string{a, b} {
				if closed[i] {
					before, again := readable, unreadable(t, dir)
					readable = func() { before(); again() }
				}
			}
			from, to := folder(t, a), folder(t, b)
			for _, name := range []string{"taken", "other"} {
				wantKind(t, from.Move("stays", to, name, MoveOptions{}), fsys.ErrExist)
				wantKind(t, from.Move("folder", to, name, MoveOptions{Replace: true}), fsys.ErrExist)
			}
			wantKind(t, from.Move("stays", from, "stays", MoveOptions{}), fsys.ErrExist)
			wantKind(t, from.Move("gone", to, "new", MoveOptions{}), fsys.ErrNotExist)
			for _, name := range []string{"file", "folder", "link"} {
				if err := from.Move(name, to, name, MoveOptions{}); err != nil {
					t.Errorf("%s: %v", name, err)
				}
			}
			if err := from.Move("second", to, "taken", MoveOptions{Replace: true}); err != nil {
				t.Error(err)
			}
			readable()
			holds(t, a, "stays=x")
			holds(t, b, "file=x", "folder/", "link -> gone", "taken=z", "other/")
			holds(t, filepath.Join(b, "folder"), "inner/")
		})
	}
}

// TestFolderCaseWithoutTheRightToRead has the new spelling taken by the entry itself on a file system that ignores case.
// Without the list nobody can tell it from a second name of the file.
func TestFolderCaseWithoutTheRightToRead(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "file=x")
	_, err := os.Lstat(filepath.Join(dir, "FILE"))
	ignoresCase := err == nil
	again := unreadable(t, dir)
	f := folder(t, dir)
	err = f.Move("file", f, "FILE", MoveOptions{})
	again()
	if ignoresCase {
		wantKind(t, err, fsys.ErrExist)
		holds(t, dir, "file=x")
		return
	}
	if err != nil {
		t.Error(err)
	}
	holds(t, dir, "FILE=x")
}

func TestOpenFolderRefuses(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "real/", "real/sub/", "file=x", "link -> real", "nowhere -> gone")
	slash := string(filepath.Separator)
	for _, path := range []string{"link", "link" + slash, "link" + slash + ".", "nowhere", "file", "file" + slash, "gone"} {
		f, err := OpenFolder(dir + slash + path)
		if err == nil {
			_ = f.Close()
		}
		wantKind(t, err, fsys.ErrNotExist)
	}
	_, err := OpenFolder("")
	wantKind(t, err, fsys.ErrNotExist)
	_, err = OpenFolder(dir + "\x00")
	wantKind(t, err, fsys.ErrInvalid)

	// A link on the way is none in the place of the folder.
	folder(t, filepath.Join(dir, "link", "sub"))
}

// TestFolderStaysTheOpenedOne puts links to other folders in the place of both folders once they are open.
func TestFolderStaysTheOpenedOne(t *testing.T) {
	for _, replace := range []bool{false, true} {
		base := t.TempDir()
		put(t, base, "from/", "from/file=right", "to/", "trap from/", "trap from/file=wrong", "trap to/")
		left := []string{}
		if replace {
			put(t, base, "to/file=old", "trap to/file=kept")
			left = append(left, "file=kept")
		}
		from, to := folder(t, filepath.Join(base, "from")), folder(t, filepath.Join(base, "to"))
		fromAt, toAt := swap(t, base, "from", true), swap(t, base, "to", true)
		if err := from.Move("file", to, "file", MoveOptions{Replace: replace}); err != nil {
			t.Fatal(err)
		}
		holds(t, fromAt)
		holds(t, toAt, "file=right")
		holds(t, filepath.Join(base, "trap from"), "file=wrong")
		holds(t, filepath.Join(base, "trap to"), left...)
	}
}
