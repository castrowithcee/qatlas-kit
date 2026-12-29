package fileops

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// renaming gives entries new names, told as pairs of a path and a name.
func (w *world) renaming(pairs ...string) *Renaming {
	w.t.Helper()
	spec := RenameSpec{Host: "a", Connect: w.spec.Connect, Journal: w.journal}
	for i := 0; i < len(pairs); i += 2 {
		info, err := w.a.Lstat(w.t.Context(), pairs[i])
		check(w.t, err)
		spec.Names = append(spec.Names, NewName{Path: pairs[i], Name: pairs[i+1], Was: info})
	}
	return NewRenaming(spec)
}

// letters is a folder with files that hold their own names.
func letters(t *testing.T, w *world, names ...string) {
	t.Helper()
	files := map[string]string{}
	for _, name := range names {
		files[name] = name
	}
	tree(t, w.a, "/src", files)
}

func TestRenameMany(t *testing.T) {
	for _, c := range []struct {
		name string
		have []string
		give []string
		want map[string]string
	}{
		{"swap", []string{"a", "b"}, []string{"a", "b", "b", "a"}, map[string]string{"a": "b", "b": "a"}},
		{"ring", []string{"a", "b", "c"}, []string{"a", "b", "b", "c", "c", "a"}, map[string]string{"a": "c", "b": "a", "c": "b"}},
		{"row", []string{"1", "2", "3"}, []string{"1", "2", "2", "3", "3", "4"}, map[string]string{"2": "1", "3": "2", "4": "3"}},
		{"row and ring", []string{"a", "b", "c", "d"}, []string{"c", "d", "a", "b", "d", "e", "b", "a"}, map[string]string{"a": "b", "b": "a", "d": "c", "e": "d"}},
		{"letter case", []string{"a", "b"}, []string{"a", "A", "b", "B"}, map[string]string{"A": "a", "B": "b"}},
		{"unchanged", []string{"a", "b"}, []string{"a", "a", "b", "c"}, map[string]string{"a": "a", "c": "b"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			letters(t, w, c.have...)
			before := snapshot(t, w.a, "/src")
			for i := 0; i < len(c.give); i += 2 {
				c.give[i] = "/src/" + c.give[i]
			}
			r := w.renaming(c.give...)
			if wrong, err := r.Check(t.Context()); err != nil || len(wrong) > 0 {
				t.Fatalf("got %+v, %v", wrong, err)
			}
			if s := w.job(r.Run); s.State != jobs.Done || s.Files != s.TotalFiles {
				t.Fatalf("got %+v", s)
			}
			same(t, w.a, "/src", c.want)
			w.undone()
			wants(t, w.a, "/src", before)
			if _, ok := w.journal.Last(); ok {
				t.Error("one operation left more than one record")
			}
		})
	}
}

// TestRenameBelowEachOther renames a folder and what is in it, and an entry of a third folder.
func TestRenameBelowEachOther(t *testing.T) {
	w := newWorld(t)
	tree(t, w.a, "/src", map[string]string{"x/": "", "x/y/": "", "x/y/f": "1", "z/": "", "z/f": "2"})
	before := snapshot(t, w.a, "/src")
	if s := w.job(w.renaming("/src/x", "z", "/src/z", "x", "/src/x/y", "why", "/src/x/y/f", "g", "/src/z/f", "h").Run); s.State != jobs.Done {
		t.Fatalf("got %+v", s)
	}
	same(t, w.a, "/src", map[string]string{"z/why/g": "1", "x/h": "2"})
	w.undone()
	wants(t, w.a, "/src", before)
}

func TestRenameOnThisDevice(t *testing.T) {
	files, dir := newLocal(t), fsys.ParsePath(t.TempDir())
	var names []NewName
	for _, name := range []string{"one", "two", "three"} {
		check(t, files.Create(t.Context(), path.Join(dir, name), 0o600, strings.NewReader(name)))
		info, err := files.Lstat(t.Context(), path.Join(dir, name))
		check(t, err)
		names = append(names, NewName{Path: path.Join(dir, name), Was: info})
	}
	names[0].Name, names[1].Name, names[2].Name = "TWO", "one", "Three"
	w := newWorld(t)
	r := NewRenaming(RenameSpec{Names: names, Journal: w.journal, Connect: func(context.Context, string) (fsys.FS, error) { return files, nil }})
	if wrong, err := r.Check(t.Context()); err != nil || len(wrong) > 0 {
		t.Fatalf("got %+v, %v", wrong, err)
	}
	if s := w.job(r.Run); s.State != jobs.Done {
		t.Fatalf("got %+v", s)
	}
	found, err := fsys.Entries(t.Context(), files, dir)
	check(t, err)
	if found["TWO"].Size != 3 || found["one"].Size != 3 || found["Three"].Size != 5 || len(found) != 3 {
		t.Errorf("got %+v", found)
	}
}

func TestNamesThatCannotBeGiven(t *testing.T) {
	w := newWorld(t)
	letters(t, w, "a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "there", "Other")
	got, err := w.renaming("/src/a", "", "/src/b", "x/y", "/src/c", "same", "/src/d", "same", "/src/e", "there", "/src/f", "..", "/src/g", "h", "/src/h", "h", "/src/i", "j", "/src/j", "j").Check(t.Context())
	check(t, err)
	want := []Wrong{{Problem: Empty}, {Index: 1, Problem: Character}, {Index: 3, Problem: Twice, Other: 2}, {Index: 4, Problem: Taken}, {Index: 5, Problem: Reserved},
		{Index: 7, Problem: Twice, Other: 6}, {Index: 9, Problem: Twice, Other: 8}}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	// On a file system that tells the case apart, another entry may have the name in other letters.
	letters(t, w, "other")
	got, err = w.renaming("/src/other", "Other").Check(t.Context())
	if check(t, err); !slices.Equal(got, []Wrong{{Problem: Taken}}) {
		t.Errorf("got %+v", got)
	}
	w.a.Before = func(_ context.Context, op fsys.Op, _ string) error { return fsys.ErrDisconnected }
	if _, err := (&Renaming{spec: RenameSpec{Connect: w.spec.Connect}, entries: []*named{{NewName: NewName{Path: "/a", Name: "b"}, at: "a"}}}).Check(t.Context()); !errors.Is(err, fsys.ErrDisconnected) {
		t.Errorf("got %v", err)
	}
}

// failing breaks the renames for which broken returns an error.
func (w *world) failing(broken func(n int, from string) error) {
	n := 0
	w.a.Before = func(_ context.Context, op fsys.Op, name string) error {
		if op != fsys.OpRename {
			return nil
		}
		n++
		return broken(n, path.Base(name))
	}
}

func reasons(s jobs.Status) string {
	var out []string
	for _, f := range s.Failures {
		out = append(out, path.Base(f.Path))
	}
	return strings.Join(out, " ")
}

// TestRenameFailsHalfway breaks every single step of a ring once: all of it stays then, and the rest goes on.
func TestRenameFailsHalfway(t *testing.T) {
	for at := 1; at <= 4; at++ {
		w := newWorld(t)
		letters(t, w, "a", "b", "c", "z")
		r := w.renaming("/src/a", "b", "/src/b", "c", "/src/c", "a", "/src/z", "y")
		w.failing(func(n int, _ string) error {
			if n == at {
				return fsys.ErrPermission
			}
			return nil
		})
		s := w.job(r.Run)
		if s.State != jobs.Failed || s.Files != 1 || len(s.Failures) != 3 {
			t.Errorf("step %d: got %+v", at, s)
		}
		same(t, w.a, "/src", map[string]string{"a": "a", "b": "b", "c": "c", "y": "z"})
		if done := r.Done(); len(done) != 1 || done[0].Name != "y" {
			t.Errorf("done: %+v", done)
		}
		w.a.Before = nil
		if s := w.job(r.Run); s.State != jobs.Done || s.Files != 3 {
			t.Errorf("once more after step %d: got %+v", at, s)
		}
		same(t, w.a, "/src", map[string]string{"a": "c", "b": "a", "c": "b", "y": "z"})
		w.undone()
		same(t, w.a, "/src", map[string]string{"a": "a", "b": "b", "c": "c", "z": "z"})
	}
}

// TestStoppedInARing stops at every step: no interim name stays.
func TestStoppedInARing(t *testing.T) {
	for at := 1; at <= 4; at++ {
		w := newWorld(t)
		letters(t, w, "a", "b", "c")
		r := w.renaming("/src/a", "b", "/src/b", "c", "/src/c", "a")
		var queue jobs.Queue
		ended := make(chan jobs.Status, 1)
		ctx, stop := context.WithCancel(t.Context())
		w.failing(func(n int, _ string) error {
			if n == at {
				stop()
			}
			return nil
		})
		queue.Add(jobs.Spec{Run: func(_ context.Context, p *jobs.Progress) error { return r.Run(ctx, p) }, Ended: func(s jobs.Status) { ended <- s }})
		s := <-ended
		if len(s.Failures) > 0 || at < 4 && !errors.Is(s.Err, context.Canceled) {
			t.Errorf("step %d: got %+v", at, s)
		}
		got := contents(t, w.a, "/src")
		for name := range got {
			if len(name) != 1 {
				t.Errorf("step %d left %q", at, name)
			}
		}
		if got["a"] != "a" && got["a"] != "c" || len(got) != 3 {
			t.Errorf("step %d: got %v", at, got)
		}
	}
}

// TestInterimNameIsTold loses the host in the middle of a swap. Undoing and going on both work afterwards.
func TestInterimNameIsTold(t *testing.T) {
	for _, again := range []bool{true, false} {
		w := newWorld(t)
		letters(t, w, "a", "b")
		r := w.renaming("/src/a", "b", "/src/b", "a")
		gone := false
		w.a.Before = func(_ context.Context, op fsys.Op, name string) error {
			if gone = gone || op == fsys.OpRename && path.Base(name) == "b"; gone {
				return fsys.ErrDisconnected
			}
			return nil
		}
		s := w.job(r.Run)
		w.a.Before = nil
		var told *InterimError
		if s.State != jobs.Failed || len(s.Failures) == 0 || !errors.As(s.Failures[0].Err, &told) || told.Name != "a" {
			t.Fatalf("got %+v", s)
		}
		if got := contents(t, w.a, "/src"); got[path.Base(s.Failures[0].Path)] != "a" || len(got) != 2 {
			t.Errorf("%s is not among %v", s.Failures[0].Path, got)
		}
		if again {
			if s := w.job(r.Run); s.State != jobs.Done {
				t.Errorf("got %+v", s)
			}
			same(t, w.a, "/src", map[string]string{"a": "b", "b": "a"})
			continue
		}
		w.undone()
		same(t, w.a, "/src", map[string]string{"a": "a", "b": "b"})
	}
}

// TestRenameAnswerIsLost lets the host do a step without an answer.
func TestRenameAnswerIsLost(t *testing.T) {
	for at := 1; at <= 3; at++ {
		w := newWorld(t)
		letters(t, w, "a", "b")
		r := w.renaming("/src/a", "b", "/src/b", "a")
		files := &silent{FS: w.a, at: at}
		r.spec.Connect = func(context.Context, string) (fsys.FS, error) { return files, nil }
		if s := w.job(r.Run); s.State != jobs.Done || s.Files != 2 {
			t.Errorf("step %d: got %+v", at, s)
		}
		same(t, w.a, "/src", map[string]string{"a": "b", "b": "a"})

		// The host is gone for good right after the step, and later it is back.
		w = newWorld(t)
		letters(t, w, "a", "b")
		r = w.renaming("/src/a", "b", "/src/b", "a")
		files = &silent{FS: w.a, at: at, gone: true}
		r.spec.Connect = func(context.Context, string) (fsys.FS, error) { return files, nil }
		s := w.job(r.Run)
		names := contents(t, w.a, "/src")
		if s.State != jobs.Failed || at < 3 && names[path.Base(s.Failures[0].Path)] != "a" {
			t.Errorf("step %d: got %+v with %v", at, s, names)
		}
		files.gone, files.lost = false, false
		if s := w.job(r.Run); s.State != jobs.Done {
			t.Errorf("once more after step %d: got %+v", at, s)
		}
		same(t, w.a, "/src", map[string]string{"a": "b", "b": "a"})
		w.undone()
		same(t, w.a, "/src", map[string]string{"a": "a", "b": "b"})
	}
}

// silent does the rename number at and says that the connection is lost. With gone nothing works from then on.
type silent struct {
	fsys.FS
	at         int
	gone, lost bool
}

func (s *silent) Rename(ctx context.Context, from, to string) error {
	if s.lost {
		return fsys.ErrDisconnected
	}
	err := s.FS.Rename(ctx, from, to)
	if s.at--; s.at == 0 {
		s.lost = s.gone
		return fsys.ErrDisconnected
	}
	return err
}

func (s *silent) Lstat(ctx context.Context, name string) (fsys.Info, error) {
	if s.lost {
		return fsys.Info{}, fsys.ErrDisconnected
	}
	return s.FS.Lstat(ctx, name)
}

func TestRenameWhatChangedMeanwhile(t *testing.T) {
	w := newWorld(t)
	letters(t, w, "a", "b", "c", "d", "e")
	r := w.renaming("/src/a", "a2", "/src/b", "b2", "/src/c", "c2", "/src/d", "e", "/src/e", "d")
	check(t, w.a.Remove(t.Context(), "/src/a"))
	check(t, w.a.Remove(t.Context(), "/src/b"))
	letters(t, w, "b2")
	check(t, w.a.Create(t.Context(), "/src/b", 0o644, strings.NewReader("other content")))
	check(t, w.a.Create(t.Context(), "/src/c2", 0o644, strings.NewReader("theirs")))
	s := w.job(r.Run)
	if s.State != jobs.Failed || reasons(s) != "a b c" || !errors.Is(s.Failures[1].Err, fsys.ErrChanged) || !errors.Is(s.Failures[2].Err, fsys.ErrExist) {
		t.Errorf("got %+v", s)
	}
	same(t, w.a, "/src", map[string]string{"b": "other content", "b2": "b2", "c": "c", "c2": "theirs", "d": "e", "e": "d"})

	// Undo changes nothing once an old name is taken or an entry is another one.
	r = w.renaming("/src/d", "d2", "/src/e", "e2", "/src/b", "b3")
	if s := w.job(r.Run); s.State != jobs.Done {
		t.Fatalf("got %+v", s)
	}
	letters(t, w, "d")
	check(t, w.a.Remove(t.Context(), "/src/e2"))
	before := snapshot(t, w.a, "/src")
	if s := w.undo(); s.State != jobs.Failed || reasons(s) != "e2 d" {
		t.Errorf("got %+v", s)
	}
	wants(t, w.a, "/src", before)
}

// TestRenameLongRow keeps a row of many names in order.
func TestRenameLongRow(t *testing.T) {
	w := newWorld(t)
	var names, pairs []string
	want := map[string]string{}
	for i := range 300 {
		names = append(names, fmt.Sprint(i))
		pairs = append(pairs, "/src/"+fmt.Sprint(i), fmt.Sprint((i+1)%300))
		want[fmt.Sprint((i+1)%300)] = fmt.Sprint(i)
	}
	letters(t, w, names...)
	if s := w.job(w.renaming(pairs...).Run); s.State != jobs.Done {
		t.Fatalf("got %+v", s)
	}
	same(t, w.a, "/src", want)
}
