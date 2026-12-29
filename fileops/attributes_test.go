package fileops

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

func (w *world) attributes(s AttributesSpec) *Attributes {
	s.Host, s.Connect = "a", w.spec.Connect
	return NewAttributes(s)
}

func TestAttributesBelow(t *testing.T) {
	w := newWorld(t)
	tree(t, w.a, "/src", map[string]string{"dir/file": "1", "dir/run": "2", "dir/shut/deep": "3", "dir/out": "->/outside", "dir/away": "->/outside/file"})
	tree(t, w.a, "/outside", map[string]string{"file": "x"})
	check(t, w.a.Chmod(t.Context(), "/src/dir/run", 0o755|fs.ModeSetuid))
	check(t, w.a.Chmod(t.Context(), "/src/dir/shut", 0))
	a := w.attributes(AttributesSpec{Paths: []string{"/src/dir", "/src/dir/file"}, Below: true, UID: -1, GID: -1,
		Folders: ModeChange{Set: 0o750 | fs.ModeSetgid, Clear: 0o007}, Files: ModeChange{Set: 0o640, Clear: 0o006}})
	if n, err := a.Count(t.Context()); err != nil || n != (Reach{2, 2, 1}) {
		t.Errorf("counted %+v, %v", n, err)
	}
	check(t, w.a.Chmod(t.Context(), "/src/dir/shut", 0o700))
	if n, err := a.Count(t.Context()); err != nil || n != (Reach{2, 3, 0}) {
		t.Errorf("counted %+v, %v", n, err)
	}
	check(t, w.a.Chmod(t.Context(), "/src/dir/shut", 0))
	if s := w.job(a.Run); s.State != jobs.Done || s.Files != 5 || s.TotalFiles != 5 {
		t.Fatalf("got %+v", s)
	}
	for name, want := range map[string]fs.FileMode{
		"/src/dir": fs.ModeDir | fs.ModeSetgid | 0o750, "/src/dir/shut": fs.ModeDir | fs.ModeSetgid | 0o750, "/src/dir/file": 0o640,
		"/src/dir/run": fs.ModeSetuid | 0o751, "/src/dir/shut/deep": 0o640, "/outside": fs.ModeDir | 0o755, "/outside/file": 0o644,
	} {
		hasRights(t, w.a, name, want)
	}
	// Taking away the way in comes after what lies there.
	if s := w.job(w.attributes(AttributesSpec{Paths: []string{"/src/dir"}, Below: true, UID: -1, GID: -1, Folders: ModeChange{Clear: 0o777}, Files: ModeChange{Clear: 0o777}}).Run); s.State != jobs.Done {
		t.Errorf("got %+v", s)
	}
	hasRights(t, w.a, "/src/dir", fs.ModeDir|fs.ModeSetgid)
}

// giver lets the user give entries away and takes the special bits off then, as a system does for root.
type giver struct {
	*memfs.FS
	owners map[string][2]int
}

func (g *giver) Chown(ctx context.Context, name string, uid, gid int) error {
	info, err := g.Lstat(ctx, name)
	if err != nil {
		return err
	}
	if uid == -1 {
		uid = info.UID
	}
	if gid == -1 {
		gid = info.GID
	}
	g.owners[name] = [2]int{uid, gid}
	return g.Chmod(ctx, name, info.Mode&^specialBits)
}

func (g *giver) Lstat(ctx context.Context, name string) (fsys.Info, error) {
	info, err := g.FS.Lstat(ctx, name)
	if o, ok := g.owners[name]; ok {
		info.UID, info.GID = o[0], o[1]
	}
	return info, err
}

func TestAttributesOwner(t *testing.T) {
	w := newWorld(t)
	g := &giver{w.a, map[string][2]int{}}
	w.spec.Connect = func(context.Context, string) (fsys.FS, error) { return g, nil }
	tree(t, w.a, "/src", map[string]string{"run": "1", "link": "->run"})
	check(t, w.a.Chmod(t.Context(), "/src/run", 0o755|fs.ModeSetuid))
	if s := w.job(w.attributes(AttributesSpec{Paths: []string{"/src/run", "/src/link"}, UID: 5, GID: -1}).Run); s.State != jobs.Done || s.Files != 1 {
		t.Errorf("got %+v", s)
	}
	if len(g.owners) != 1 || g.owners["/src/run"] != [2]int{5, memfs.GID} {
		t.Errorf("owners %v", g.owners)
	}
	hasRights(t, w.a, "/src/run", 0o755|fs.ModeSetuid)
}

func TestAccounts(t *testing.T) {
	const accounts = "root:x:0:0::/root:\n"
	f := memfs.New()
	tree(t, f, "/etc", map[string]string{"passwd": accounts, "group": "wheel:*:0:\n"})
	f.Command = func(_ context.Context, cmd fsys.Command) (int, error) {
		if cmd.Args[0] != "dscl" {
			return 0, fsys.ErrNotExist
		}
		if strings.Contains(cmd.Args[3], "Users") {
			fmt.Fprint(cmd.Stdout, "ada    501\n_www   70\n")
		}
		return 0, nil
	}
	got := ReadAccounts(t.Context(), f)
	if fmt.Sprint(got) != "{[{_www 70} {ada 501} {root 0}] [{wheel 0}]}" {
		t.Errorf("got %v", got)
	}
	for typed, want := range map[string]int{"ada": 501, "77": 77, "nobody": 0, "-1": 0} {
		if id, ok := FindAccount(got.Users, typed); id != want && ok || ok != (want != 0) {
			t.Errorf("%q: got %d, %v", typed, id, ok)
		}
	}
}

// TestSystemFoldersAskFirst says no to each operation and wants nothing changed, not even by a command.
func TestSystemFoldersAskFirst(t *testing.T) {
	for _, c := range []struct {
		name string
		run  func(w *world) func(context.Context, *jobs.Progress) error
	}{
		{"delete", func(w *world) func(context.Context, *jobs.Progress) error {
			return w.deletion("a", w.refuse, "/etc/conf").Run
		}},
		{"move out", func(w *world) func(context.Context, *jobs.Progress) error {
			w.spec.Move = true
			return w.start("/etc/conf").Run
		}},
		{"copy in by command", func(w *world) func(context.Context, *jobs.Progress) error {
			w.commands()
			w.spec.ToHost, w.spec.Dir = "a", "/etc"
			return w.start("/src/big").Run
		}},
		{"rights", func(w *world) func(context.Context, *jobs.Progress) error {
			return w.attributes(AttributesSpec{Paths: []string{"/etc/conf"}, UID: -1, GID: -1, Files: ModeChange{Set: 0o777}}).Run
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			tree(t, w.a, "/etc", map[string]string{"conf": "1"})
			tree(t, w.a, "/src", map[string]string{"big": sample["big"]})
			asked := 0
			g := &asker{w.a, "/etc", func() bool { asked++; return false }}
			w.spec.Connect = func(_ context.Context, host string) (fsys.FS, error) {
				if host == "b" {
					return w.b, nil
				}
				return g, nil
			}
			before := snapshot(t, w.a, "/etc")
			run := c.run(w)
			w.a.Before = func(_ context.Context, op fsys.Op, name string) error {
				if op == fsys.OpRun && name == "env" {
					t.Error("a command ran before the answer")
				}
				return nil
			}
			if s := w.job(run); s.State != jobs.Stopped || asked != 1 {
				t.Errorf("got %+v after %d questions", s, asked)
			}
			wants(t, w.a, "/etc", before)
			same(t, w.b, "/dst", map[string]string{})
		})
	}
	if !errors.Is(stopped(&fsys.Error{Err: fsys.ErrDeclined}), jobs.ErrStopped) {
		t.Error("a no does not stop the job")
	}
}

// TestUndoAsksFirst says no to an undo that leads into a system folder and wants all of it left out.
func TestUndoAsksFirst(t *testing.T) {
	w := newWorld(t)
	tree(t, w.a, "/etc", map[string]string{"conf": "1"})
	tree(t, w.a, "/data", map[string]string{"mine": "2"})
	allow := true
	g := &asker{w.a, "/etc", func() bool { return allow }}
	w.spec.Connect = func(context.Context, string) (fsys.FS, error) { return g, nil }
	if s := w.job(w.deletion("a", w.refuse, "/data/mine", "/etc/conf").Run); s.State != jobs.Done {
		t.Fatalf("got %+v", s)
	}
	allow = false
	if s := w.undo(); s.State != jobs.Stopped {
		t.Errorf("got %+v", s)
	}
	same(t, w.a, "/data", map[string]string{})
	same(t, w.a, "/etc", map[string]string{})
	allow = true
	w.undone()
	same(t, w.a, "/data", map[string]string{"mine": "2"})
	same(t, w.a, "/etc", map[string]string{"conf": "1"})
}
