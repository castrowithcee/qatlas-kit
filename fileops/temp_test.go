package fileops

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// calls notes the calls of op on a name that holds part.
type calls struct {
	mu   sync.Mutex
	seen []string
}

func (c *calls) watch(f *memfs.FS, op fsys.Op, part string) {
	f.Before = func(_ context.Context, o fsys.Op, name string) error {
		if o == op && strings.Contains(name, part) {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.seen = append(c.seen, name)
		}
		return nil
	}
}

func TestTempPrefix(t *testing.T) {
	for prefix, begin := range map[fsys.TempPrefix]string{"": "/.tmp-", ".kept-": "/.kept-"} {
		w := newWorld(t)
		letters(t, w, "a", "b")
		var transferred calls
		transferred.watch(w.b, fsys.OpCreate, begin)
		w.spec.TempPrefix = prefix
		w.done(w.start("/src/a"))
		if len(transferred.seen) == 0 {
			t.Errorf("%q: the copy used %q", prefix, transferred.seen)
		}

		var swapped calls
		swapped.watch(w.a, fsys.OpRename, begin)
		r := w.renaming("/src/a", "b", "/src/b", "a")
		r.spec.TempPrefix = prefix
		if s := w.job(r.Run); s.State != jobs.Done {
			t.Fatalf("got %+v", s)
		}
		if len(swapped.seen) == 0 {
			t.Errorf("%q: the swap used %q", prefix, swapped.seen)
		}
		// The undo of the swap takes the prefix as well.
		swapped.seen = nil
		rec, _ := w.journal.Last()
		u := NewUndo(UndoSpec{Record: rec, Connect: w.spec.Connect, Journal: w.journal, TempPrefix: prefix})
		if s := w.job(u.Run); s.State != jobs.Done || len(swapped.seen) == 0 {
			t.Errorf("%q: got %+v with %q", prefix, s, swapped.seen)
		}
		same(t, w.a, "/src", map[string]string{"a": "a", "b": "b"})
	}
}

// TestBadTempPrefix is refused before anything changes.
func TestBadTempPrefix(t *testing.T) {
	for _, c := range []struct {
		prefix  fsys.TempPrefix
		windows bool
	}{{prefix: "seen-"}, {prefix: ".a/b"}, {prefix: ".a:", windows: true}} {
		w := newWorld(t)
		w.local()
		letters(t, w, "a", "b")
		w.a.Windows = c.windows
		w.spec.Move = true
		w.done(w.start("/src/a"))
		w.spec.TempPrefix = c.prefix
		rec, _ := w.journal.Last()
		var changed []fsys.Op
		w.a.Before = func(_ context.Context, op fsys.Op, _ string) error {
			if slices.Contains([]fsys.Op{fsys.OpCreate, fsys.OpMkdir, fsys.OpRename, fsys.OpRemove}, op) {
				changed = append(changed, op)
			}
			return nil
		}
		renaming := w.renaming("/src/b", "c")
		renaming.spec.TempPrefix = c.prefix
		for what, run := range map[string]func(context.Context, *jobs.Progress) error{
			"transfer": w.start("/src/b").Run,
			"renaming": renaming.Run,
			"undo":     NewUndo(UndoSpec{Record: rec, Connect: w.spec.Connect, Journal: w.journal, TempPrefix: c.prefix}).Run,
		} {
			if s := w.job(run); !errors.Is(s.Err, fsys.ErrInvalid) || len(changed) > 0 {
				t.Errorf("%q %s: got %+v after %v", c.prefix, what, s, changed)
			}
		}
	}
}
