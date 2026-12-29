package fileops

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// TestCopyToWindows leaves out what Windows does not take, before it reads the content.
func TestCopyToWindows(t *testing.T) {
	w := newWorld(t)
	w.b.Windows = true
	tree(t, w.a, "/src/tree", map[string]string{"good": "1", "aux.c": "2", "sub/a:b": "3", "sub/c": "4", "end./x": "5"})
	w.a.Before = func(_ context.Context, op fsys.Op, name string) error {
		if op == fsys.OpOpen && (name == "/src/tree/aux.c" || name == "/src/tree/sub/a:b") {
			t.Errorf("%s was read", name)
		}
		return nil
	}
	s := w.run(w.start("/src/tree"))
	why := map[string]error{}
	for _, f := range s.Failures {
		why[f.Path] = f.Err
	}
	for name, want := range map[string]error{"/src/tree/aux.c": fsys.ErrNameDevice, "/src/tree/sub/a:b": fsys.ErrNameCharacter, "/src/tree/end.": fsys.ErrNameEnd} {
		if !errors.Is(why[name], want) {
			t.Errorf("%s: %v, want %v", name, why[name], want)
		}
	}
	if s.State != jobs.Failed || len(s.Failures) != 3 {
		t.Errorf("got %+v", s)
	}
	if got := contents(t, w.b, "/dst/tree"); !maps.Equal(got, map[string]string{"good": "1", "sub/c": "4"}) {
		t.Errorf("the copy holds %q", got)
	}
}

// TestCopyFromWindows gives the copy rights that let nobody else write.
func TestCopyFromWindows(t *testing.T) {
	w := newWorld(t)
	w.a.Windows = true
	tree(t, w.a, "/src/tree", map[string]string{"a": "1"})
	w.done(w.start("/src/tree"))
	hasRights(t, w.b, "/dst/tree/a", 0o644)
	hasRights(t, w.b, "/dst/tree", fs.ModeDir|0o755)
}

// TestRenamingForWindows tells before anything changes which names Windows does not take.
func TestRenamingForWindows(t *testing.T) {
	w := newWorld(t)
	w.a.Windows = true
	tree(t, w.a, "/src", map[string]string{"a": "1", "b": "2", "c": "3"})
	names := []NewName{{Path: "/src/a", Name: "con"}, {Path: "/src/b", Name: "fine"}, {Path: "/src/c", Name: "end."}}
	wrong, err := NewRenaming(RenameSpec{Host: "a", Names: names, Connect: w.spec.Connect, Journal: w.journal}).Check(t.Context())
	check(t, err)
	if len(wrong) != 2 || !errors.Is(wrong[0].Err, fsys.ErrNameDevice) || wrong[1].Index != 2 || !errors.Is(wrong[1].Err, fsys.ErrNameEnd) {
		t.Errorf("got %+v", wrong)
	}
}
