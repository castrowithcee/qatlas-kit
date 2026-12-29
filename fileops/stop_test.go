package fileops

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/fsys/winacl"
	"github.com/castrowithcee/qatlas-kit/internal/testwait"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// stopAt runs as a job and stops it in the first call on f that fits, once ready holds.
func (w *world) stopAt(f *memfs.FS, fits func(fsys.Op, string) bool, ready func() bool,
	run func(context.Context, *jobs.Progress) error) {
	w.t.Helper()
	var q jobs.Queue
	ended, id := make(chan jobs.Status, 1), make(chan jobs.ID, 1)
	f.Before = once(fits, func(ctx context.Context, _ string) error {
		if ready != nil {
			testwait.Until(w.t, 10*time.Second, "the other entry", ready)
		}
		q.Stop(<-id)
		<-ctx.Done()
		return nil
	})
	id <- q.Add(jobs.Spec{Run: run, Ended: func(s jobs.Status) { ended <- s }})
	if s := <-ended; s.State != jobs.Stopped {
		w.t.Fatalf("got %+v", s)
	}
	f.Before = nil
}

func (w *world) gone(name string) func() bool {
	return func() bool {
		_, err := w.a.Lstat(context.Background(), name)
		return errors.Is(err, fsys.ErrNotExist)
	}
}

func TestStoppedCopy(t *testing.T) {
	w := newWorld(t)
	tree(t, w.a, "/src/tree", sample)
	w.stopAt(w.b, is(fsys.OpCreate, "/dst/tree/sub/"), nil, w.start("/src/tree").Run)
	for name, text := range contents(t, w.b, "/dst") {
		if strings.Contains(name, ".tmp") || !strings.HasSuffix(name, "/") && text != sample[strings.TrimPrefix(name, "tree/")] {
			t.Errorf("%s is incomplete", name)
		}
	}
	same(t, w.a, "/src/tree", sample)
	w.undone()
	same(t, w.b, "/dst", map[string]string{})
}

func TestStoppedDeletionAndItsUndo(t *testing.T) {
	w := newWorld(t)
	letters(t, w, "a", "b")
	d := w.deletion("a", w.refuse, "/src/a", "/src/b")
	w.stopAt(w.a, is(fsys.OpRename, "/src/b"), w.gone("/src/a"), d.Run)
	same(t, w.a, "/src", map[string]string{"b": "b"})
	w.undone()
	same(t, w.a, "/src", map[string]string{"a": "a", "b": "b"})
}

func TestStoppedUndo(t *testing.T) {
	w := newWorld(t)
	letters(t, w, "a", "b")
	w.local()
	w.done(w.start("/src/a", "/src/b"))
	rec, _ := w.journal.Last()
	u := NewUndo(UndoSpec{Record: rec, Connect: w.spec.Connect, Ask: w.refuse, Journal: w.journal})
	w.stopAt(w.a, is(fsys.OpRename, "/dst/b"), w.gone("/dst/a"), u.Run)
	same(t, w.a, "/dst", map[string]string{"b": "b"})
	if s := w.job(u.Run); s.State != jobs.Done {
		t.Fatalf("got %+v", s)
	}
	same(t, w.a, "/dst", map[string]string{})
	same(t, w.a, "/src", map[string]string{"a": "a", "b": "b"})
}

func TestStoppedRestoration(t *testing.T) {
	w := newWorld(t)
	letters(t, w, "a", "b")
	w.job(w.deletion("a", w.refuse, "/src/a", "/src/b").Run)
	items, err := Trashed(t.Context(), w.a, false)
	check(t, err)
	r := NewRestoration(RestoreSpec{Host: "a", Items: items, Connect: w.spec.Connect})
	w.stopAt(w.a, is(fsys.OpRename, "/files/b"), nil, r.Run)
	same(t, w.a, "/src", map[string]string{"a": "a"})
	if s := w.job(r.Run); s.State != jobs.Done {
		t.Fatalf("got %+v", s)
	}
	same(t, w.a, "/src", map[string]string{"a": "a", "b": "b"})
}

// TestStoppedAttributes stops a change of rights and owner halfway, which a retry finishes.
func TestStoppedAttributes(t *testing.T) {
	w := newWorld(t)
	tree(t, w.a, "/src", map[string]string{"d/a": "1"})
	g := &giver{FS: w.a, owners: map[string][2]int{}}
	w.spec.Connect = func(context.Context, string) (fsys.FS, error) { return g, nil }
	a := w.attributes(AttributesSpec{Paths: []string{"/src/d"}, Below: true, UID: 7, GID: 7, Files: ModeChange{Set: 0o111},
		Folders: ModeChange{Clear: 0o007}})
	// The folder comes after what it holds.
	w.stopAt(w.a, is(fsys.OpChmod, "/src/d"), nil, a.Run)
	hasRights(t, w.a, "/src/d", fs.ModeDir|0o755)
	if s := w.job(a.Run); s.State != jobs.Done {
		t.Fatalf("got %+v", s)
	}
	hasRights(t, w.a, "/src/d", fs.ModeDir|0o750)
	hasRights(t, w.a, "/src/d/a", 0o755)
	if g.owners["/src/d"] != [2]int{7, 7} || g.owners["/src/d/a"] != [2]int{7, 7} {
		t.Errorf("owners %v", g.owners)
	}
}

// TestAttributesNeverFollowALinkPutInPlace swaps a file for a link after the folder was read.
func TestAttributesNeverFollowALinkPutInPlace(t *testing.T) {
	w := newWorld(t)
	tree(t, w.a, "/src", map[string]string{"d/a": "1"})
	tree(t, w.a, "/outside", map[string]string{"f": "x"})
	w.a.Before = once(is(fsys.OpLstat, "/src/d/a"), func(ctx context.Context, name string) error {
		check(t, w.a.Remove(ctx, name))
		return w.a.Symlink(ctx, "/outside/f", name)
	})
	s := w.job(w.attributes(AttributesSpec{Paths: []string{"/src/d"}, Below: true, UID: -1, GID: -1, Files: ModeChange{Set: 0o111}}).Run)
	if s.State != jobs.Failed || len(s.Failures) != 1 || !errors.Is(s.Failures[0].Err, fsys.ErrChanged) {
		t.Errorf("got %+v", s)
	}
	hasRights(t, w.a, "/outside/f", 0o644)
}

func TestStoppedSecurityChange(t *testing.T) {
	f, w := newMemory(t)
	before := w.all()
	c := w.change(true, winacl.Change{Set: fsys.HiddenEntry}, "/top")
	w.stopAt(f, is(fsys.OpSetSecurity, "/top/sub/deep"), nil, c.Run)
	w.undone()
	w.only(before)
}

func TestStoppedHostRename(t *testing.T) {
	w := newWorld(t)
	letters(t, w, "a")
	ctx, stop := context.WithCancel(t.Context())
	stop()
	h := Host{Name: "a", Files: w.a, Journal: w.journal}
	if err := h.Rename(ctx, "/src/a", "b"); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
	same(t, w.a, "/src", map[string]string{"a": "a"})
	if r, ok := w.journal.Last(); ok {
		t.Errorf("recorded %+v", r)
	}
}

// TestUndoLeavesWhatCameAfter refuses to undo a creation that has changed and a deletion whose place is taken.
func TestUndoLeavesWhatCameAfter(t *testing.T) {
	for name, prepare := range map[string]func(w *world){
		"creation": func(w *world) {
			check(w.t, Host{Name: "a", Files: w.a, Journal: w.journal}.CreateFile(w.t.Context(), "/src", "new"))
			info, err := w.a.Lstat(w.t.Context(), "/src/new")
			check(w.t, err)
			_, err = w.a.Replace(w.t.Context(), "/src/new", strings.NewReader("written since"), info.Version())
			check(w.t, err)
		},
		"deletion": func(w *world) {
			w.job(w.deletion("a", w.refuse, "/src/a").Run)
			letters(w.t, w, "a")
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			letters(t, w, "a")
			prepare(w)
			before := snapshot(t, w.a, "/src")
			if s := w.undo(); s.State != jobs.Failed || len(s.Failures) != 1 {
				t.Errorf("got %+v", s)
			}
			wants(t, w.a, "/src", before)
		})
	}
}
