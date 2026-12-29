package fileops_test

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fileops"
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/local"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// names are what people give files and what programs tend to get wrong.
var names = []string{"with space", "Grüße.txt", ".hidden", "-rf", "日本"}

// hard are those Windows does not take.
var hard = []string{`back\slash`, "new\nline", "end.", "a:b"}

func TestEveryWay(t *testing.T) {
	for way, host := range map[string]fileops.Host{
		"memory": {Name: "web1", Files: memfs.New(), Journal: &fileops.Journal{}},
		"local":  {Files: newLocal(t), Journal: &fileops.Journal{}},
	} {
		dir := memfs.HomeDir
		if way == "local" {
			dir = fsys.ParsePath(t.TempDir())
		}
		t.Run(way, func(t *testing.T) {
			ctx := t.Context()
			checkNames(t, host, dir)
			must(t, host.CreateFile(ctx, dir, "readme"))
			must(t, host.Rename(ctx, path.Join(dir, "readme"), "README"))
			if info, err := host.Files.Lstat(ctx, path.Join(dir, "README")); err != nil || info.Name != "README" {
				t.Errorf("got %+v, %v", info, err)
			}
			must(t, host.CreateLink(ctx, dir, "links/up", "../README"))
			if info, err := host.Files.Stat(ctx, path.Join(dir, "links/up")); err != nil || !info.Mode.IsRegular() {
				t.Errorf("the link leads to %+v, %v", info, err)
			}
			r, _ := host.Journal.Last()
			if len(r.Entries) != 2 || r.Entries[1].State.Link != "../README" {
				t.Errorf("got %+v", r)
			}
		})
	}
}

func checkNames(t *testing.T, host fileops.Host, dir string) {
	t.Helper()
	ctx := t.Context()
	all := names
	if !host.Files.Can(fsys.WindowsNames) {
		all = append(slices.Clone(names), hard...)
	}
	for _, name := range all {
		must(t, host.CreateFile(ctx, dir, name))
		must(t, host.Rename(ctx, path.Join(dir, name), name+"2"))
		r, _ := host.Journal.Last()
		to := path.Join(dir, name+"2")
		if r.Kind != fileops.Rename || r.Host != host.Name || len(r.Entries) != 1 || r.Entries[0].From != path.Join(dir, name) || r.Entries[0].Path != to || r.Entries[0].State.Name != name+"2" {
			t.Errorf("got %+v", r)
		}
		if err := host.CreateFolder(ctx, dir, name+"2"); !errors.Is(err, fsys.ErrExist) {
			t.Errorf("%q: an existing entry gives %v", name, err)
		}
	}
}

func TestFoldersInBetween(t *testing.T) {
	files, journal := memfs.New(), &fileops.Journal{}
	host := fileops.Host{Files: files, Journal: journal}
	ctx, home := t.Context(), memfs.HomeDir
	must(t, host.CreateFolder(ctx, home, "a"))
	must(t, host.CreateFile(ctx, home, "a/b/c/d.txt"))
	r, _ := journal.Last()
	var made []string
	for _, e := range r.Entries {
		made = append(made, strings.TrimPrefix(e.Path, home+"/"))
	}
	if got := strings.Join(made, " "); r.Kind != fileops.Create || got != "a/b a/b/c a/b/c/d.txt" {
		t.Errorf("the record holds %q", got)
	}
	if err := host.CreateFile(ctx, home, "a/b/c/d.txt/e"); !errors.Is(err, fsys.ErrExist) {
		t.Errorf("a file in between gives %v", err)
	}
	if now, _ := journal.Last(); now.When != r.When {
		t.Errorf("a failed operation is recorded: %+v", now)
	}
}

// TestFailureLeavesNothing breaks the last step and, the second time, the cleaning up as well.
func TestFailureLeavesNothing(t *testing.T) {
	files, journal := memfs.New(), &fileops.Journal{}
	host := fileops.Host{Files: files, Journal: journal}
	broken := map[fsys.Op]bool{fsys.OpCreate: true}
	ctx, stop := context.WithCancel(t.Context())
	files.Before = func(_ context.Context, op fsys.Op, _ string) error {
		if broken[op] {
			stop()
			return fsys.ErrNoSpace
		}
		return nil
	}
	if err := host.CreateFile(ctx, memfs.HomeDir, "a/b/c"); !errors.Is(err, fsys.ErrNoSpace) {
		t.Errorf("got %v", err)
	}
	if _, err := files.Lstat(t.Context(), memfs.HomeDir+"/a"); !errors.Is(err, fsys.ErrNotExist) {
		t.Errorf("a folder stays: %v", err)
	}
	if r, ok := journal.Last(); ok {
		t.Errorf("recorded %+v", r)
	}
	broken[fsys.OpRemove] = true
	if err := host.CreateFile(t.Context(), memfs.HomeDir, "a/b/c"); !errors.Is(err, fsys.ErrNoSpace) {
		t.Errorf("got %v", err)
	}
	if r, _ := journal.Last(); len(r.Entries) != 2 {
		t.Errorf("what stays is not recorded: %+v", r)
	}
}

func TestNothingIsReplaced(t *testing.T) {
	files := memfs.New()
	host := fileops.Host{Files: files, Journal: &fileops.Journal{}}
	ctx, home := t.Context(), memfs.HomeDir
	must(t, files.Create(ctx, home+"/kept", 0o644, strings.NewReader("content")))
	must(t, host.CreateFile(ctx, home, "other"))
	for what, err := range map[string]error{
		"file": host.CreateFile(ctx, home, "kept"), "folder": host.CreateFolder(ctx, home, "kept"),
		"link": host.CreateLink(ctx, home, "kept", "x"), "rename": host.Rename(ctx, home+"/other", "kept"),
	} {
		if !errors.Is(err, fsys.ErrExist) {
			t.Errorf("%s: got %v", what, err)
		}
	}
	if info, err := files.Stat(ctx, home+"/kept"); err != nil || info.Size != 7 || info.Mode != fs.FileMode(0o644) {
		t.Errorf("got %+v, %v", info, err)
	}
	for _, bad := range []string{"", "..", "a/b", "/x"} {
		if err := host.Rename(ctx, home+"/other", bad); !errors.Is(err, fsys.ErrInvalid) {
			t.Errorf("rename to %q gives %v", bad, err)
		}
	}
	if err := host.CreateFile(ctx, home, "../x"); !errors.Is(err, fsys.ErrInvalid) {
		t.Errorf("got %v", err)
	}
}

func TestNames(t *testing.T) {
	for name, want := range map[string]fileops.Problem{
		"a b": fileops.OK, "-x": fileops.OK, ".x": fileops.OK, "": fileops.Empty, ".": fileops.Reserved, "..": fileops.Reserved,
		"a/b": fileops.Character, "a\x00": fileops.Character, strings.Repeat("ä", 127): fileops.OK, strings.Repeat("ä", 128): fileops.TooLong,
	} {
		if got := fileops.CheckName(name); got != want {
			t.Errorf("%q: got %d, want %d", name, got, want)
		}
	}
	for name, want := range map[string]fileops.Problem{
		"a/b c/d": fileops.OK, "": fileops.Empty, "/a": fileops.Character, "a//b": fileops.Character, "a/": fileops.Character, "a/../b": fileops.Reserved,
	} {
		if got := fileops.CheckPath(name); got != want {
			t.Errorf("%q: got %d, want %d", name, got, want)
		}
	}
	for name, want := range map[string]string{"a.txt": "a", ".profile": ".profile", "a.tar.gz": "a", ".tar.gz": ".tar", "Makefile": "Makefile", "a.b.c": "a.b"} {
		if got := name[:fileops.Stem(name)]; got != want {
			t.Errorf("%q: got %q, want %q", name, got, want)
		}
	}
}

func newLocal(t *testing.T) fsys.FS {
	t.Helper()
	files, err := local.New(local.Options{})
	must(t, err)
	return files
}
