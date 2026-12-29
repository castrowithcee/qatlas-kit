package fileops

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// rootedHost is a way with only the rights of root, as fsys.Rooted says: calls on files that ask for those of the user
// fail.
type rootedHost struct{ *memfs.FS }

func (rootedHost) Root() bool { return true }

func (r rootedHost) Lstat(ctx context.Context, name string) (fsys.Info, error) {
	info, err := r.FS.Lstat(ctx, name)
	info.UID = 0
	return info, err
}

func rootedWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	tree(t, w.a, "/etc", nil)
	check(t, w.a.Create(t.Context(), "/etc/passwd", 0o644, strings.NewReader("root:x:0:0:root:/root:/bin/sh\n")))
	tree(t, w.a, "/root", nil)
	tree(t, w.a, "/src", map[string]string{"a": "a", "d/f": "f"})
	w.a.Before = func(ctx context.Context, op fsys.Op, _ string) error {
		if op != fsys.OpRun && fsys.WithOwnRights(ctx) {
			return fsys.ErrUnsupported
		}
		return nil
	}
	w.spec.Connect = func(context.Context, string) (fsys.FS, error) { return rootedHost{w.a}, nil }
	return w
}

func TestRootedDeleteRestoreAndErase(t *testing.T) {
	w := rootedWorld(t)
	files := rootedHost{w.a}
	if s := w.job(w.deletion("a", w.refuse, "/src/a", "/src/d").Run); s.State != jobs.Done {
		t.Fatalf("got %+v", s)
	}
	same(t, w.a, "/root/.local/share/Trash/files", map[string]string{"a": "a", "d/f": "f"})
	items, err := Trashed(t.Context(), files, false)
	if err != nil || len(items) != 2 || !items[0].Root || !items[1].Root {
		t.Fatalf("got %+v, %v", items, err)
	}
	if s := w.job(NewRestoration(RestoreSpec{Host: "a", Items: items, Connect: w.spec.Connect}).Run); s.State != jobs.Done {
		t.Fatalf("got %+v", s)
	}
	same(t, w.a, "/src", map[string]string{"a": "a", "d/f": "f"})

	w.job(w.deletion("a", w.refuse, "/src/a").Run)
	items, err = Trashed(t.Context(), files, false)
	check(t, err)
	if s := w.job(NewErasure("a", items, w.spec.Connect).Run); s.State != jobs.Done {
		t.Errorf("got %+v", s)
	}
	same(t, w.a, "/root/.local/share/Trash/files", map[string]string{})
}

func TestRootedUndo(t *testing.T) {
	w := rootedWorld(t)
	tree(t, w.a, "/dst", nil)
	w.spec.ToHost = "a"
	source := map[string]string{"a": "a", "d/f": "f"}

	w.job(w.deletion("a", w.refuse, "/src/a", "/src/d").Run)
	w.undone()
	same(t, w.a, "/src", source)

	w.done(w.start("/src/a"))
	w.undone()
	same(t, w.a, "/dst", map[string]string{})

	w.spec.Move = true
	w.done(w.start("/src/d"))
	w.undone()
	same(t, w.a, "/src", source)

	h := Host{Name: "a", Files: rootedHost{w.a}, Journal: w.journal}
	check(t, h.CreateFile(t.Context(), "/src", "new"))
	w.undone()
	if s := w.job(w.renaming("/src/a", "b").Run); s.State != jobs.Done {
		t.Fatalf("got %+v", s)
	}
	w.undone()
	same(t, w.a, "/src", source)

	if got := ReadAccounts(t.Context(), rootedHost{w.a}); len(got.Users) != 1 || got.Users[0].Name != "root" {
		t.Errorf("accounts %+v", got)
	}
}
