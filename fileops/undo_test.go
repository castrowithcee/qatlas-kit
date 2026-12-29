package fileops

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// refuse fails the test where something asks to delete for good.
func (w *world) refuse(_ context.Context, n NoTrash) (bool, error) {
	w.t.Errorf("asked to delete %+v", n)
	return false, nil
}

func (w *world) deletion(host string, ask AskNoTrash, paths ...string) *Deletion {
	return NewDeletion(DeleteSpec{Host: host, Paths: paths, Connect: w.spec.Connect, Ask: ask, Journal: w.journal})
}

// undo takes back the last operation.
func (w *world) undo() jobs.Status {
	w.t.Helper()
	rec, ok := w.journal.Last()
	if !ok {
		w.t.Fatal("nothing to undo")
	}
	return w.job(NewUndo(UndoSpec{Record: rec, Connect: w.spec.Connect, Ask: w.refuse, Journal: w.journal}).Run)
}

func (w *world) undone() {
	w.t.Helper()
	if s := w.undo(); s.State != jobs.Done || s.Files != s.TotalFiles {
		w.t.Fatalf("got %+v", s)
	}
}

// snapshot is content, rights, owner and, of files, time of everything below dir.
func snapshot(t *testing.T, f *memfs.FS, dir string) map[string]string {
	t.Helper()
	out := contents(t, f, dir)
	var walk func(at string)
	walk = func(at string) {
		found, err := fsys.Entries(t.Context(), f, at)
		check(t, err)
		for name, info := range found {
			key := strings.TrimPrefix(at+"/"+name, dir+"/")
			out[key] += " " + info.Mode.String() + " " + info.User
			switch {
			case info.Mode.IsDir():
				walk(at + "/" + name)
			case info.Mode.IsRegular(): // nothing sets the time of a link
				out[key] += info.ModTime.String()
			}
		}
	}
	walk(dir)
	return out
}

func wants(t *testing.T, f *memfs.FS, dir string, want map[string]string) {
	t.Helper()
	got := snapshot(t, f, dir)
	names := maps.Clone(want)
	maps.Copy(names, got)
	for name := range names {
		if g, w := got[name], want[name]; g != w {
			t.Errorf("%s/%s is %.100q, want %.100q", dir, name, g, w)
		}
	}
}

func TestDeleteAndUndo(t *testing.T) {
	w := newWorld(t)
	tree(t, w.a, "/src", sample)
	check(t, w.a.Chmod(t.Context(), "/src/a.txt", 0o751|fs.ModeSetuid))
	check(t, w.a.SetModTime(t.Context(), "/src/a.txt", old))
	check(t, w.a.Chmod(t.Context(), "/src/sub/deep", 0o500))
	before := snapshot(t, w.a, "/src")
	s := w.job(w.deletion("a", w.refuse, "/src/sub", "/src/a.txt", "/src/sub/b.txt", "/src/broken").Run)
	if s.State != jobs.Done || s.Files != 3 {
		t.Fatalf("got %+v", s)
	}
	same(t, w.a, "/src", map[string]string{"empty/": "", "odd\nname ✓": "x", "big": sample["big"]})
	items, err := Trashed(t.Context(), w.a, false)
	if err != nil || len(items) != 3 {
		t.Fatalf("got %+v, %v", items, err)
	}
	w.undone()
	wants(t, w.a, "/src", before)
	if _, ok := w.journal.Last(); ok {
		t.Error("the undone operation is still recorded")
	}
	if items, err := Trashed(t.Context(), w.a, false); err != nil || len(items) != 0 {
		t.Errorf("left in the trash: %+v, %v", items, err)
	}
}

// TestNothingGoesForGood says no, then yes, and stops in the question as well.
func TestNothingGoesForGood(t *testing.T) {
	w := newWorld(t)
	tree(t, w.a, "/src", sample)
	before := snapshot(t, w.a, "/src")
	// The disk has no room for the information about an entry.
	w.a.Before = func(_ context.Context, op fsys.Op, name string) error {
		if op == fsys.OpCreate {
			return fsys.ErrNoSpace
		}
		return nil
	}
	var asked []NoTrash
	answer, fail := false, error(jobs.ErrStopped)
	d := w.deletion("a", func(_ context.Context, n NoTrash) (bool, error) {
		asked = append(asked, n)
		return answer, fail
	}, "/src/sub", "/src/a.txt")
	for range 2 {
		if s := w.job(d.Run); s.State != jobs.Stopped {
			t.Errorf("got %+v", s)
		}
		wants(t, w.a, "/src", before)
		fail = nil
	}
	if len(asked) != 2 || !slices.Equal(asked[0].Paths, []string{"/src/a.txt", "/src/sub"}) || !errors.Is(asked[0].Why, fsys.ErrNoSpace) || asked[0].Host != "a" {
		t.Fatalf("asked %+v", asked)
	}
	if _, ok := w.journal.Last(); ok {
		t.Error("recorded although nothing changed")
	}
	answer = true
	if s := w.job(d.Run); s.State != jobs.Done {
		t.Errorf("got %+v", s)
	}
	same(t, w.a, "/src", map[string]string{"broken": "->/nowhere", "empty/": "", "odd\nname ✓": "x", "big": sample["big"]})
	if rec, _ := w.journal.Last(); rec.Kind != Delete || rec.Lost != 2 || len(rec.Entries) != 0 {
		t.Errorf("got %+v", rec)
	}
	if s := w.undo(); !errors.Is(s.Err, ErrGone) {
		t.Errorf("got %+v", s)
	}
}

func TestUndoTransfers(t *testing.T) {
	into := map[string]string{"tree/": "", "tree/sub/b.txt": "there before", "tree/sub/mine": "kept"}
	for _, c := range []struct {
		name        string
		move, local bool
		prepare     func(*world)
		// into is at the destination before.
		into map[string]string
	}{
		{name: "copy between hosts"},
		{name: "copy on a host", local: true},
		{name: "copy into folders that are there", into: into},
		{name: "move between hosts", move: true},
		{name: "move on a host", move: true, local: true},
		{name: "move to another file system", move: true, local: true, prepare: (*world).otherFileSystem},
		{name: "move into folders that are there", move: true, local: true, into: into},
		{name: "move between hosts into folders that are there", move: true, into: into},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			dest := w.b
			if c.local {
				w.local()
				dest = w.a
			}
			tree(t, w.a, "/src/tree", sample)
			check(t, w.a.Chmod(t.Context(), "/src/tree/a.txt", 0o751))
			check(t, w.a.Chmod(t.Context(), "/src/tree/sub", 0o750))
			check(t, w.a.SetModTime(t.Context(), "/src/tree/sub/b.txt", old))
			tree(t, dest, "/dst", c.into)
			source, there := snapshot(t, w.a, "/src"), snapshot(t, dest, "/dst")
			if c.prepare != nil {
				c.prepare(w)
			}
			w.spec.Move = c.move
			w.answer = func(c Conflict) (Answer, error) {
				if c.Kind == FolderOverFolder {
					return Answer{Choice: Replace}, nil
				}
				return Answer{Choice: KeepBoth}, nil
			}
			w.done(w.start("/src/tree"))
			w.a.Before = nil
			if !c.move {
				wants(t, w.a, "/src", source)
			}
			w.undone()
			wants(t, w.a, "/src", source)
			wants(t, dest, "/dst", there)
		})
	}
}

// TestUndoHalfAMove takes back a move that left some files at the source, and keeps it from going on.
func TestUndoHalfAMove(t *testing.T) {
	w := newWorld(t)
	tree(t, w.a, "/src/tree", sample)
	before := snapshot(t, w.a, "/src")
	w.b.Before = func(_ context.Context, op fsys.Op, name string) error {
		if op == fsys.OpRename && strings.HasSuffix(name, "nothing") || op == fsys.OpSymlink {
			return fsys.ErrPermission
		}
		return nil
	}
	w.spec.Move = true
	tr := w.start("/src/tree")
	if s := w.run(tr); s.State != jobs.Failed {
		t.Fatalf("got %+v", s)
	}
	w.b.Before = nil
	w.undone()
	wants(t, w.a, "/src", before)
	same(t, w.b, "/dst", map[string]string{})
	if s := w.run(tr); !errors.Is(s.Err, ErrUndone) {
		t.Errorf("the move goes on: %+v", s)
	}
	wants(t, w.a, "/src", before)
}

// TestUndoOfASplitMove has some sources deleted and others not.
func TestUndoOfASplitMove(t *testing.T) {
	w := newWorld(t)
	tree(t, w.a, "/src/tree", map[string]string{"gone": "1", "stays": "2"})
	before := snapshot(t, w.a, "/src")
	w.a.Before = func(_ context.Context, op fsys.Op, name string) error {
		if op == fsys.OpRemove && name == "/src/tree/stays" {
			return fsys.ErrPermission
		}
		return nil
	}
	w.spec.Move = true
	if s := w.run(w.start("/src/tree")); s.State != jobs.Failed {
		t.Fatalf("got %+v", s)
	}
	same(t, w.a, "/src/tree", map[string]string{"stays": "2"})
	w.a.Before = nil
	w.undone()
	wants(t, w.a, "/src", before)
	same(t, w.b, "/dst", map[string]string{})
}

func TestUndoCreateAndRename(t *testing.T) {
	w := newWorld(t)
	ctx, home := t.Context(), memfs.HomeDir
	h := Host{Name: "a", Files: w.a, Journal: w.journal}
	check(t, h.CreateFolder(ctx, home, "kept"))
	check(t, h.CreateFile(ctx, home, "kept/new/file"))
	check(t, h.Rename(ctx, home+"/kept/new/file", "FILE"))
	w.undone()
	w.undone()
	found, err := fsys.Entries(ctx, w.a, home+"/kept")
	if err != nil || len(found) != 0 {
		t.Errorf("left %v, %v", found, err)
	}
	if rec, _ := w.journal.Last(); rec.Kind != Create || rec.Entries[0].Path != home+"/kept" {
		t.Errorf("got %+v", rec)
	}
}

// TestUndoAfterAChange refuses whole operations and changes nothing.
func TestUndoAfterAChange(t *testing.T) {
	const dst = "/dst/tree"
	for _, c := range []struct {
		name   string
		move   bool
		change func(w *world)
		path   string
	}{
		{"file changed", false, func(w *world) {
			check(w.t, w.b.Remove(w.t.Context(), dst+"/a.txt"))
			tree(w.t, w.b, dst, map[string]string{"a.txt": "longer than before"})
		}, dst + "/a.txt"},
		{"file gone", false, func(w *world) { check(w.t, w.b.Remove(w.t.Context(), dst+"/a.txt")) }, dst + "/a.txt"},
		{"new file", false, func(w *world) { tree(w.t, w.b, dst, map[string]string{"sub/extra": "x"}) }, dst + "/sub/extra"},
		{"new file after a move", true, func(w *world) { tree(w.t, w.b, dst, map[string]string{"sub/extra": "x"}) }, dst + "/sub/extra"},
		{"old place taken", true, func(w *world) { tree(w.t, w.a, "/src", map[string]string{"tree": "x"}) }, "/src/tree"},
		{"old folder gone", true, func(w *world) { check(w.t, w.a.Remove(w.t.Context(), "/src")) }, "/src"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			tree(t, w.a, "/src/tree", sample)
			w.spec.Move = c.move
			w.done(w.start("/src/tree"))
			c.change(w)
			before := snapshot(t, w.b, "/dst")
			s := w.undo()
			if s.State != jobs.Failed || len(s.Failures) != 1 || s.Failures[0].Path != c.path {
				t.Errorf("got %+v", s)
			}
			wants(t, w.b, "/dst", before)
			if _, ok := w.journal.Last(); !ok {
				t.Error("the record is gone")
			}
		})
	}
}

func TestRestoreConflicts(t *testing.T) {
	w := newWorld(t)
	tree(t, w.a, "/src", map[string]string{"a": "1", "b": "2", "c": "3", "dir/x": "4", "deep/er/y": "5"})
	w.job(w.deletion("a", w.refuse, "/src/a", "/src/b", "/src/c", "/src/dir", "/src/deep/er/y").Run)
	tree(t, w.a, "/src", map[string]string{"a": "new", "b": "new", "c": "new", "dir/": ""})
	check(t, w.a.Remove(t.Context(), "/src/deep/er"))
	check(t, w.a.Remove(t.Context(), "/src/deep"))
	items, err := Trashed(t.Context(), w.a, false)
	check(t, err)
	answers := map[string]Choice{"/src/a": Skip, "/src/b": KeepBoth, "/src/c": Replace, "/src/dir": KeepBoth}
	s := w.job(NewRestoration(RestoreSpec{Host: "a", Items: items, Connect: w.spec.Connect, Ask: func(_ context.Context, c Conflict) (Answer, error) {
		return Answer{Choice: answers[c.Path]}, nil
	}}).Run)
	if s.State != jobs.Done {
		t.Errorf("got %+v", s)
	}
	same(t, w.a, "/src", map[string]string{"a": "new", "b": "new", "b (2)": "2", "c": "3", "dir/": "", "dir (2)/x": "4", "deep/er/y": "5"})
	items, err = Trashed(t.Context(), w.a, false)
	if err != nil || len(items) != 1 || items[0].From != "/src/a" {
		t.Fatalf("got %+v, %v", items, err)
	}
	if s := w.job(NewErasure("a", items, w.spec.Connect).Run); s.State != jobs.Done {
		t.Errorf("got %+v", s)
	}
	if items, err = Trashed(t.Context(), w.a, false); err != nil || len(items) != 0 {
		t.Errorf("got %+v, %v", items, err)
	}
}

// guarded is a host where /etc and the home of root need the rights of root.
type guarded struct {
	*memfs.FS
	// asked counts the calls with those rights, and no says that the person refuses them.
	asked int
	no    bool
}

func (g *guarded) Can(c fsys.Capability) bool { return c == fsys.CanRoot || g.FS.Can(c) }

func (g *guarded) allow(ctx context.Context, names ...string) error {
	root := fsys.WithRoot(ctx) && !g.no
	if root {
		g.asked++
	}
	for _, name := range names {
		if !root && (strings.HasPrefix(name, "/etc/d") || strings.HasPrefix(name, "/root")) {
			return &fsys.Error{Op: fsys.OpRename, Path: name, Kind: fsys.ErrPermission}
		}
	}
	return nil
}

func (g *guarded) Lstat(ctx context.Context, name string) (fsys.Info, error) {
	info, err := g.FS.Lstat(ctx, name)
	if strings.HasPrefix(name, "/root") {
		info.UID = 0
	}
	return info, err
}

func (g *guarded) Rename(ctx context.Context, from, to string) error {
	if err := g.allow(ctx, from, to); err != nil {
		return err
	}
	return g.FS.Rename(ctx, from, to)
}

func (g *guarded) List(ctx context.Context, dir string) (fsys.Listing, error) {
	if err := g.allow(ctx, dir); err != nil {
		return nil, err
	}
	return g.FS.List(ctx, dir)
}

// TestTrashOfRoot deletes what the user may not move.
func TestTrashOfRoot(t *testing.T) {
	w := newWorld(t)
	g := &guarded{FS: w.a}
	w.spec.Connect = func(context.Context, string) (fsys.FS, error) { return g, nil }
	const accounts = "other:x:1:1::/wrong:\nroot:x:0:0:root:/root:/bin/sh\n"
	tree(t, w.a, "/etc", map[string]string{"passwd": accounts, "d/conf": "secret", "d/more": "kept"})
	tree(t, w.a, "/root", nil)
	tree(t, w.a, "/data", map[string]string{"mine": "1"})

	g.no = true
	s := w.job(w.deletion("a", w.refuse, "/etc/d/conf").Run)
	if s.State != jobs.Failed || !errors.Is(s.Failures[0].Err, fsys.ErrPermission) {
		t.Errorf("without the rights: %+v", s)
	}
	g.no, g.asked = false, 0
	if s := w.job(w.deletion("a", w.refuse, "/data/mine").Run); s.State != jobs.Done || g.asked != 0 {
		t.Errorf("the user alone: %+v after %d calls of root", s, g.asked)
	}
	if s := w.job(w.deletion("a", w.refuse, "/etc/d/conf").Run); s.State != jobs.Done {
		t.Fatalf("got %+v", s)
	}
	same(t, w.a, "/root/.local/share/Trash/files", map[string]string{"conf": "secret"})
	items, err := Trashed(t.Context(), g, false)
	if err != nil || len(items) != 2 || items[0].Root == items[1].Root {
		t.Errorf("got %+v, %v", items, err)
	}
	g.no = true
	if items, err := Trashed(t.Context(), g, false); err != nil || len(items) != 1 || items[0].Root {
		t.Errorf("without the rights: %+v, %v", items, err)
	}
	g.no = false
	w.undone()
	same(t, w.a, "/etc/d", map[string]string{"conf": "secret", "more": "kept"})
}
