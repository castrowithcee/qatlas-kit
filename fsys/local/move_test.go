package local

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// opened is dir as a caller of Move holds it.
func opened(t *testing.T, dir string) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root
}

// put makes files, folders whose names end with a slash, and links as "name -> target". A file holds what follows "=".
func put(t *testing.T, dir string, entries ...string) {
	t.Helper()
	for _, entry := range entries {
		var err error
		if name, target, ok := strings.Cut(entry, " -> "); ok {
			err = os.Symlink(target, filepath.Join(dir, name))
		} else if name, ok := strings.CutSuffix(entry, "/"); ok {
			err = os.MkdirAll(filepath.Join(dir, name), 0o755)
		} else {
			name, content, _ := strings.Cut(entry, "=")
			err = os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// holds checks that dir holds exactly entries, written as for put.
func holds(t *testing.T, dir string, entries ...string) {
	t.Helper()
	found, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range found {
		at := filepath.Join(dir, e.Name())
		switch {
		case e.Type()&os.ModeSymlink != 0:
			target, err := os.Readlink(at)
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, e.Name()+" -> "+target)
		case e.IsDir():
			got = append(got, e.Name()+"/")
		default:
			content, err := os.ReadFile(at)
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, e.Name()+"="+string(content))
		}
	}
	slices.Sort(got)
	slices.Sort(entries)
	if !slices.Equal(got, entries) {
		t.Errorf("%s holds %q, want %q", filepath.Base(dir), got, entries)
	}
}

func wantKind(t *testing.T, err, kind error) {
	t.Helper()
	var e *fsys.Error
	if !errors.As(err, &e) || !errors.Is(e.Kind, kind) {
		t.Errorf("error %v, want %v", err, kind)
	}
}

// noExclusive stands in for a file system without an exclusive rename.
func noExclusive(_, _ spot) error { return syscall.EINVAL }

// moveWithout is Move on such a file system.
func moveWithout(t *testing.T, from *os.Root, name string, to *os.Root, newName string, exclusive func(from, to spot) error) error {
	t.Helper()
	source, err := openSpot(from, name)
	if err != nil {
		t.Fatal(err)
	}
	defer source.dir.Close()
	target, err := openSpot(to, newName)
	if err != nil {
		t.Fatal(err)
	}
	defer target.dir.Close()
	return fail(fsys.OpRename, name, moveNew(source, target, exclusive))
}

// ways are the ways to move, which agree where nothing is in the way.
func ways(t *testing.T, run func(t *testing.T, move func(from *os.Root, name string, to *os.Root, newName string) error)) {
	t.Run("new", func(t *testing.T) {
		run(t, func(from *os.Root, name string, to *os.Root, newName string) error {
			return Move(from, name, to, newName, MoveOptions{})
		})
	})
	t.Run("replace", func(t *testing.T) {
		run(t, func(from *os.Root, name string, to *os.Root, newName string) error {
			return Move(from, name, to, newName, MoveOptions{Replace: true})
		})
	})
	t.Run("not exclusive", func(t *testing.T) {
		run(t, func(from *os.Root, name string, to *os.Root, newName string) error {
			return moveWithout(t, from, name, to, newName, noExclusive)
		})
	})
}

func TestMove(t *testing.T) {
	ways(t, func(t *testing.T, move func(*os.Root, string, *os.Root, string) error) {
		a, b := t.TempDir(), t.TempDir()
		put(t, a, "file=x", "folder/", "folder/inner/", "target=kept", "link -> target", "nowhere -> gone", "away -> folder")
		from, to := opened(t, a), opened(t, b)
		for name, newName := range map[string]string{"file": "other", "folder": "folder", "link": "link", "nowhere": "renamed", "away": "away"} {
			if err := move(from, name, to, newName); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
		holds(t, a, "target=kept")
		holds(t, b, "other=x", "folder/", "link -> target", "renamed -> gone", "away -> folder")
		holds(t, filepath.Join(b, "folder"), "inner/")
		wantKind(t, move(from, "file", to, "file"), fsys.ErrNotExist)
		wantKind(t, move(from, "file", to, "other"), fsys.ErrNotExist)

		// The folders are still open, and one of them can be both.
		if err := move(to, "other", to, "file"); err != nil {
			t.Error(err)
		}
		if _, err := from.Lstat("target"); err != nil {
			t.Error(err)
		}
		if err := from.Close(); err != nil {
			t.Fatal(err)
		}
		if err := Move(to, "file", from, "file", MoveOptions{}); !errors.Is(err, os.ErrClosed) {
			t.Errorf("into a closed folder: %v", err)
		}
		holds(t, b, "file=x", "folder/", "link -> target", "renamed -> gone", "away -> folder")
	})
}

func TestMoveNeverReplaces(t *testing.T) {
	for name, exclusive := range map[string]func(from, to spot) error{"exclusive": moveExclusive, "not exclusive": noExclusive} {
		t.Run(name, func(t *testing.T) {
			a, b := t.TempDir(), t.TempDir()
			put(t, a, "file=x", "folder/", "link -> file")
			put(t, b, "file=y", "folder/", "link -> gone")
			if err := os.Link(filepath.Join(a, "file"), filepath.Join(b, "second")); err != nil {
				t.Fatal(err)
			}
			if err := os.Link(filepath.Join(a, "file"), filepath.Join(a, "third")); err != nil {
				t.Fatal(err)
			}
			from, to := opened(t, a), opened(t, b)
			for _, name := range []string{"file", "folder", "link"} {
				for _, newName := range []string{"file", "folder", "link", "second"} {
					wantKind(t, moveWithout(t, from, name, to, newName, exclusive), fsys.ErrExist)
				}
				wantKind(t, moveWithout(t, from, name, from, name, exclusive), fsys.ErrExist)
			}
			wantKind(t, moveWithout(t, from, "file", from, "third", exclusive), fsys.ErrExist)
			holds(t, a, "file=x", "folder/", "link -> file", "third=x")
			holds(t, b, "file=y", "folder/", "link -> gone", "second=x")
		})
	}
}

// TestMoveNameAppears takes the name after the first look.
func TestMoveNameAppears(t *testing.T) {
	for name, last := range map[string]func(from, to spot) error{"exclusive": moveExclusive, "not exclusive": noExclusive} {
		t.Run(name, func(t *testing.T) {
			a, b := t.TempDir(), t.TempDir()
			put(t, a, "file=x")
			err := moveWithout(t, opened(t, a), "file", opened(t, b), "file", func(from, to spot) error {
				put(t, b, "file=y")
				return last(from, to)
			})
			wantKind(t, err, fsys.ErrExist)
			holds(t, a, "file=x")
			holds(t, b, "file=y")
		})
	}
}

func TestMoveReplace(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	put(t, a, "file=x", "second=z", "folder/", "link -> gone")
	put(t, b, "file=y", "folder/", "target=kept", "link -> target", "below -> folder")
	from, to := opened(t, a), opened(t, b)
	replace := MoveOptions{Replace: true}
	wantKind(t, Move(from, "file", to, "folder", replace), fsys.ErrExist)
	wantKind(t, Move(from, "folder", to, "folder", replace), fsys.ErrExist)
	wantKind(t, Move(from, "folder", to, "file", replace), fsys.ErrExist)
	holds(t, a, "file=x", "second=z", "folder/", "link -> gone")
	holds(t, b, "file=y", "folder/", "target=kept", "link -> target", "below -> folder")
	for _, move := range [][2]string{{"file", "file"}, {"second", "link"}, {"link", "target"}} {
		if err := Move(from, move[0], to, move[1], replace); err != nil {
			t.Errorf("%s in place of %s: %v", move[0], move[1], err)
		}
	}
	holds(t, a, "folder/")
	holds(t, b, "file=x", "folder/", "target -> gone", "link=z", "below -> folder")
}

// TestMoveCase changes only the case of a name; on a file system that ignores case both names are one entry.
func TestMoveCase(t *testing.T) {
	ways(t, func(t *testing.T, move func(*os.Root, string, *os.Root, string) error) {
		dir := t.TempDir()
		put(t, dir, "file=x", "folder/", "link -> gone")
		from, to := opened(t, dir), opened(t, dir)
		for _, name := range []string{"file", "folder", "link"} {
			if err := move(from, name, to, strings.ToUpper(name)); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
		holds(t, dir, "FILE=x", "FOLDER/", "LINK -> gone")
	})
}

func TestMoveRefusesNames(t *testing.T) {
	base := t.TempDir()
	put(t, base, "from/", "from/file=x", "from/sub/", "from/sub/file=y", "to/", "to/sub/", "outside=z")
	from, to := opened(t, filepath.Join(base, "from")), opened(t, filepath.Join(base, "to"))
	names := []string{"", ".", "..", "/", "sub/", "sub/file", "./file", "../outside", filepath.Join(base, "outside"), "file\x00"}
	news := slices.Clone(names)
	if runtime.GOOS == "windows" {
		names = append(names, `sub\file`, `..\outside`, "file:stream", "file::$DATA", "C:")
		news = append(names, "NUL", "com1.txt", "end.", "end ", "a?", strings.Repeat("n", 256))
	}
	for _, o := range []MoveOptions{{}, {Replace: true}} {
		for _, name := range names {
			wantKind(t, Move(from, name, to, "new", o), fsys.ErrInvalid)
		}
		for _, name := range news {
			wantKind(t, Move(from, "file", to, name, o), fsys.ErrInvalid)
		}
	}
	holds(t, base, "from/", "to/", "outside=z")
	holds(t, filepath.Join(base, "from"), "file=x", "sub/")
	holds(t, filepath.Join(base, "from", "sub"), "file=y")
	holds(t, filepath.Join(base, "to"), "sub/")
	holds(t, filepath.Join(base, "to", "sub"))
}

func TestMoveIntoItself(t *testing.T) {
	ways(t, func(t *testing.T, move func(*os.Root, string, *os.Root, string) error) {
		dir := t.TempDir()
		put(t, dir, "folder/", "folder/inner/")
		from := opened(t, dir)
		for _, into := range []string{"folder", "folder/inner"} {
			to, err := from.OpenRoot(into)
			if err != nil {
				t.Fatal(err)
			}
			wantKind(t, move(from, "folder", to, "new"), fsys.ErrInvalid)
			if err := to.Close(); err != nil {
				t.Fatal(err)
			}
		}
		holds(t, dir, "folder/")
		holds(t, filepath.Join(dir, "folder"), "inner/")
		holds(t, filepath.Join(dir, "folder", "inner"))
	})
}

func TestMoveToOtherFileSystem(t *testing.T) {
	a := t.TempDir()
	other := map[string]string{"linux": "/dev/shm", "windows": `D:\`}[runtime.GOOS]
	if other == "" || strings.EqualFold(filepath.VolumeName(a), "D:") {
		t.Skip("no other file system is known here")
	}
	b, err := os.MkdirTemp(other, "move-")
	if err != nil {
		t.Skipf("no other file system here: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(b) })
	if x, y := deviceOf(t, a), deviceOf(t, b); x == y && runtime.GOOS != "windows" {
		t.Skipf("%s is on the same file system", other)
	}
	put(t, a, "file=x", "folder/")
	put(t, b, "file=y")
	ways(t, func(t *testing.T, move func(*os.Root, string, *os.Root, string) error) {
		from, to := opened(t, a), opened(t, b)
		wantKind(t, move(from, "file", to, "new"), fsys.ErrUnsupported)
		wantKind(t, move(from, "folder", to, "new"), fsys.ErrUnsupported)
	})
	wantKind(t, Move(opened(t, a), "file", opened(t, b), "file", MoveOptions{Replace: true}), fsys.ErrUnsupported)
	holds(t, a, "file=x", "folder/")
	holds(t, b, "file=y")
}

func deviceOf(t *testing.T, dir string) uint64 {
	t.Helper()
	info, err := newFS(t).Stat(t.Context(), fsys.ParsePath(dir))
	if err != nil {
		t.Fatal(err)
	}
	return info.Disk.Device
}

// TestMoveKeepsToTheOpenedFolders puts links to other folders in the place of both folders once they are open.
func TestMoveKeepsToTheOpenedFolders(t *testing.T) {
	for _, below := range []bool{false, true} {
		t.Run(map[bool]string{false: "by path", true: "below a root"}[below], func(t *testing.T) {
			for _, replace := range []bool{false, true} {
				base := t.TempDir()
				put(t, base, "from/", "from/file=right", "to/", "trap from/", "trap from/file=wrong", "trap to/")
				if replace {
					put(t, base, "to/file=old", "trap to/file=kept")
				}
				open := func(name string) *os.Root {
					if !below {
						return opened(t, filepath.Join(base, name))
					}
					root, err := opened(t, base).OpenRoot(name)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { _ = root.Close() })
					return root
				}
				from, to := open("from"), open("to")
				fromAt, toAt := swap(t, base, "from", below), swap(t, base, "to", below)
				if err := Move(from, "file", to, "file", MoveOptions{Replace: replace}); err != nil {
					t.Fatal(err)
				}
				holds(t, fromAt)
				holds(t, toAt, "file=right")
				holds(t, filepath.Join(base, "trap from"), "file=wrong")
				if replace {
					holds(t, filepath.Join(base, "trap to"), "file=kept")
				} else {
					holds(t, filepath.Join(base, "trap to"))
				}
			}
		})
	}
}

// swap puts a link to the trap of an opened folder in its place and returns where the folder is now. Windows does not
// let go of a folder that os.OpenRoot holds; one that Root.OpenRoot holds it may move.
func swap(t *testing.T, base, name string, below bool) string {
	t.Helper()
	at := filepath.Join(base, name)
	away := at + " away"
	err := os.Rename(at, away)
	if runtime.GOOS == "windows" && (err != nil || !below) {
		if kind := kindOf(err); kind != fsys.ErrInUse && (kind != fsys.ErrPermission || !below) {
			t.Fatalf("%s while it is open: %v", name, err)
		}
		return at
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(base, "trap "+name), at); err != nil {
		t.Fatal(err)
	}
	return away
}
