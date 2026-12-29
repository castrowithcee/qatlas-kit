package fileops

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/fsystest"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/fsys/winacl"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// secured is a world whose host a is files, and a tree below dir in it: top with a file, a folder sub with deep, shut,
// which takes nothing over, with in, and a link to out, which lies beside top.
type secured struct {
	*world
	files fsys.FS
	dir   string
}

func newSecured(t *testing.T, files fsys.FS, dir string) *secured {
	t.Helper()
	w := &secured{newWorld(t), files, dir}
	w.spec.Connect = func(context.Context, string) (fsys.FS, error) { return files, nil }
	for _, name := range []string{"/out", "/top", "/top/sub", "/top/shut"} {
		check(t, files.Mkdir(t.Context(), dir+name, 0o755))
	}
	for _, name := range []string{"/out/kept", "/top/file", "/top/sub/deep", "/top/shut/in"} {
		check(t, files.Create(t.Context(), dir+name, 0o644, strings.NewReader("x")))
	}
	check(t, files.Symlink(t.Context(), dir+"/out", dir+"/top/link"))
	was := w.security("/top/shut")
	now, err := winacl.Change{Inherit: winacl.OffCopy}.Of(was, nil)
	check(t, err)
	check(t, files.SetSecurity(t.Context(), dir+"/top/shut", was, now))
	return w
}

func (w *secured) security(name string) fsys.Security {
	w.t.Helper()
	s, err := w.files.Security(w.t.Context(), w.dir+name)
	check(w.t, err)
	return s
}

// all is the state of everything below dir.
func (w *secured) all() map[string]fsys.Security {
	w.t.Helper()
	out := map[string]fsys.Security{}
	for _, name := range []string{"/out", "/out/kept", "/top", "/top/file", "/top/sub", "/top/sub/deep", "/top/shut", "/top/shut/in", "/top/link"} {
		out[name] = w.security(name)
	}
	return out
}

// differ are the entries whose state is not as in before any more.
func (w *secured) differ(before map[string]fsys.Security) map[string]bool {
	w.t.Helper()
	out := map[string]bool{}
	for name, now := range w.all() {
		was := before[name]
		if !winacl.Same(now, was) || string(now.ACL) != string(was.ACL) {
			out[name] = true
		}
	}
	return out
}

func (w *secured) only(before map[string]fsys.Security, want ...string) {
	w.t.Helper()
	got := w.differ(before)
	for _, name := range want {
		if !got[name] {
			w.t.Errorf("%s is as before", name)
		}
		delete(got, name)
	}
	if len(got) > 0 {
		w.t.Errorf("also changed: %v", got)
	}
}

func (w *secured) change(below bool, c winacl.Change, names ...string) *SecurityChange {
	var paths []string
	for _, name := range names {
		paths = append(paths, w.dir+name)
	}
	return NewSecurityChange(SecuritySpec{Host: "a", Paths: paths, Connect: w.spec.Connect, Below: below, Change: c, Journal: w.journal})
}

// explain says what the host made of rights that it did not keep.
func (w *secured) explain(s jobs.Status) {
	w.t.Helper()
	for _, f := range s.Failures {
		var other interface {
			Rights() (want, got fsys.Security)
		}
		if errors.As(f.Err, &other) {
			want, got := other.Rights()
			w.t.Errorf("%s: wrote\n%s\nand read\n%s", f.Path, fsystest.Show(want), fsystest.Show(got))
		}
	}
}

// does runs a change after a check and takes it back at the end.
func (w *secured) does(c *SecurityChange, losing int, want ...string) {
	w.t.Helper()
	before := w.all()
	effect, err := c.Check(w.t.Context())
	check(w.t, err)
	w.only(before)
	if effect.Losing != losing || effect.Reach.Closed != 0 || (losing > 0) != (effect.Lost == c.open[0]) {
		w.t.Errorf("the check says %+v, want %d to lose access", effect, losing)
	}
	s := w.job(c.Run)
	w.explain(s)
	if s.State != jobs.Done || s.Files != effect.Reach.Folders+effect.Reach.Files || s.Files != s.TotalFiles {
		w.t.Fatalf("got %+v after %+v", s, effect)
	}
	if losing == 0 { // Else nobody can look before the undo.
		w.only(before, want...)
	}
	if r, _ := w.journal.Last(); r.Kind != SetRights || len(r.Entries) != len(want) {
		w.t.Errorf("recorded %+v", r)
	}
	s = w.undo()
	if w.explain(s); s.State != jobs.Done {
		w.t.Fatalf("the undo gives %+v", s)
	}
	w.only(before)
}

const (
	everyone  = "S-1-1-0"
	anonymous = "S-1-5-7"
)

// checkSecured runs every kind of change and its undo.
func checkSecured(w *secured) {
	read := winacl.Entry{SID: everyone, Mask: winacl.Read.Mask(false), Scope: winacl.Everything}
	special := winacl.Entry{SID: anonymous, Deny: true, Mask: 0x2}
	// What takes rights over gets them without Below, and nothing else does.
	w.does(w.change(false, winacl.Change{Add: []winacl.Entry{read}}, "/top"), 0, "/top", "/top/file", "/top/sub", "/top/sub/deep")
	w.does(w.change(false, winacl.Change{Add: []winacl.Entry{special}, Set: fsys.HiddenEntry}, "/top", "/top/sub/deep"), 0, "/top", "/top/sub/deep")
	// What comes from above is what shut has itself, so in has all of it already.
	w.does(w.change(false, winacl.Change{Inherit: winacl.On}, "/top/shut"), 0, "/top/shut")
	w.does(w.change(true, winacl.Change{Add: []winacl.Entry{read, special}, Set: fsys.ReadOnly}, "/top", "/top/file"), 0,
		"/top", "/top/file", "/top/sub", "/top/sub/deep", "/top/shut", "/top/shut/in")
	// Every entry loses all its rights, and the way to them goes with the folder above.
	w.does(w.change(false, winacl.Change{Inherit: winacl.OffDrop}, "/top"), 4, "/top", "/top/file", "/top/sub", "/top/sub/deep")

	// Below adds nothing to what comes from the folder anyway.
	before := w.all()
	if s := w.job(w.change(true, winacl.Change{Add: []winacl.Entry{read}}, "/top").Run); s.State != jobs.Done {
		w.t.Fatalf("got %+v", s)
	}
	for name, want := range map[string]bool{"/top": false, "/top/sub": true, "/top/sub/deep": true, "/top/shut": false, "/top/shut/in": true} {
		entries, err := winacl.Entries(w.security(name))
		check(w.t, err)
		found := 0
		for _, e := range entries {
			if e.SID == everyone {
				if found++; e.Inherited != want {
					w.t.Errorf("%s has %+v", name, e)
				}
			}
		}
		if found != 1 {
			w.t.Errorf("%s has %d entries for everyone", name, found)
		}
	}
	// What has changed since stays, and so does all the rest.
	was := w.security("/top/sub")
	now := was
	now.Attributes |= fsys.SystemEntry
	check(w.t, w.files.SetSecurity(w.t.Context(), w.dir+"/top/sub", was, now))
	after := w.all()
	if s := w.undo(); s.State != jobs.Failed || len(s.Failures) != 1 || !errors.Is(s.Failures[0].Err, fsys.ErrChanged) || s.Failures[0].Path != w.dir+"/top/sub" {
		w.t.Errorf("got %+v", s)
	}
	w.only(after)
	check(w.t, w.files.SetSecurity(w.t.Context(), w.dir+"/top/sub", now, was))
	w.undone()
	w.only(before)
}

func newMemory(t *testing.T) (*memfs.FS, *secured) {
	f := memfs.New()
	f.Windows = true
	return f, newSecured(t, f, memfs.HomeDir)
}

func TestSecurityChange(t *testing.T) {
	_, w := newMemory(t)
	checkSecured(w)
}

// newUnmarked is newMemory in a folder that does not tell its entries what they have from it, as on many drives.
func newUnmarked(t *testing.T) (*memfs.FS, *secured) {
	f := memfs.New()
	f.Windows = true
	was, err := f.Security(t.Context(), memfs.HomeDir)
	check(t, err)
	now := was
	now.AutoInherited = false
	check(t, f.SetSecurity(t.Context(), memfs.HomeDir, was, now))
	w := newSecured(t, f, memfs.HomeDir)
	if s := w.security("/top/sub/deep"); !winacl.Unmarked(s) {
		t.Fatalf("got %+v", s)
	}
	return f, w
}

func TestSecurityChangeUnmarked(t *testing.T) {
	_, w := newUnmarked(t)
	checkSecured(w)
}

// entries are those an entry has for an account as a person sees them.
func (w *secured) entries(name, sid string) []winacl.Entry {
	w.t.Helper()
	got, _, err := Describe(w.t.Context(), w.files, []string{w.dir + name})
	check(w.t, err)
	check(w.t, got[0].Err)
	return slices.DeleteFunc(got[0].Entries, func(e winacl.Entry) bool { return e.SID != sid })
}

// TestSecurityTakesUnmarkedAway removes an entry from a folder whose files have an unmarked copy of it, also after a run
// that changed only the folder.
func TestSecurityTakesUnmarkedAway(t *testing.T) {
	f, w := newUnmarked(t)
	below := []string{"/top/file", "/top/sub", "/top/sub/deep"}
	for _, name := range below {
		if got := w.entries(name, memfs.Administrator); len(got) != 1 || !got[0].Inherited {
			t.Errorf("%s has %+v", name, got)
		}
	}
	// deep also has an entry of its own, which stays to the end.
	was := w.security("/top/sub/deep")
	now, err := winacl.Change{Add: []winacl.Entry{{SID: everyone, Mask: 0x81}}}.Of(was, nil)
	check(t, err)
	now.AutoInherited = false
	check(t, f.SetSecurity(t.Context(), w.dir+"/top/sub/deep", was, now))
	before := w.all()
	// top has it from above, so it gets entries of its own first.
	if s := w.job(w.change(false, winacl.Change{Inherit: winacl.OffCopy}, "/top").Run); s.State != jobs.Done {
		t.Fatalf("got %+v", s)
	}
	w.only(before, "/top")
	before = w.all()

	var fixed atomic.Bool
	f.Before = func(_ context.Context, op fsys.Op, name string) error {
		if !fixed.Load() && op == fsys.OpSetSecurity && name != w.dir+"/top" {
			return fsys.ErrPermission
		}
		return nil
	}
	c := w.change(false, winacl.Change{Remove: w.entries("/top", memfs.Administrator)}, "/top")
	if s := w.job(c.Run); s.State != jobs.Failed || len(s.Failures) != 2 {
		t.Fatalf("got %+v", s)
	}
	w.only(before, "/top")
	fixed.Store(true)
	if s := w.job(c.Run); s.State != jobs.Done {
		t.Fatalf("got %+v", s)
	}
	w.only(before, append(below, "/top")...)
	for _, name := range append(below, "/top") {
		if got := w.entries(name, memfs.Administrator); len(got) != 0 {
			t.Errorf("%s still has %+v", name, got)
		}
	}
	if got := w.entries("/top/sub/deep", everyone); len(got) != 1 || got[0].Inherited {
		t.Errorf("the entry of its own became %+v", got)
	}
	w.undone()
	w.only(before)
}

func TestSecurityOwner(t *testing.T) {
	_, w := newMemory(t)
	w.does(w.change(true, winacl.Change{Owner: memfs.Other}, "/top"), 0, "/top", "/top/file", "/top/sub", "/top/sub/deep", "/top/shut", "/top/shut/in")
	if _, err := w.change(true, winacl.Change{Owner: "other"}, "/top").Check(t.Context()); !errors.Is(err, winacl.ErrSID) {
		t.Errorf("got %v", err)
	}
}

// TestSecurityRetry goes on after a failure and still takes everything back at once.
func TestSecurityRetry(t *testing.T) {
	f, w := newMemory(t)
	before := w.all()
	broken := true
	f.Before = func(_ context.Context, op fsys.Op, name string) error {
		if broken && op == fsys.OpSetSecurity && name == w.dir+"/top/sub" {
			return fsys.ErrPermission
		}
		return nil
	}
	c := w.change(false, winacl.Change{Add: []winacl.Entry{{SID: everyone, Mask: 1, Scope: winacl.Everything}}}, "/top")
	if s := w.job(c.Run); s.State != jobs.Failed || len(s.Failures) != 1 {
		t.Fatalf("got %+v", s)
	}
	w.only(before, "/top", "/top/file")
	broken = false
	if s := w.job(c.Run); s.State != jobs.Done {
		t.Fatalf("got %+v", s)
	}
	w.only(before, "/top", "/top/file", "/top/sub", "/top/sub/deep")
	broken = true
	if s := w.undo(); s.State != jobs.Failed || len(s.Failures) != 1 {
		t.Fatalf("got %+v", s)
	}
	broken = false
	w.only(before, "/top/sub")
	w.undone()
	w.only(before)
}

// TestSecurityOpensTheWay looks into a folder again once the change lets the user in.
func TestSecurityOpensTheWay(t *testing.T) {
	f, w := newMemory(t)
	var granted atomic.Bool
	f.Before = func(_ context.Context, op fsys.Op, name string) error {
		if op == fsys.OpList && name == w.dir+"/top/sub" && !granted.Load() {
			return fsys.ErrPermission
		}
		if op == fsys.OpSetSecurity && name == w.dir+"/top/sub" {
			granted.Store(true)
		}
		return nil
	}
	c := w.change(true, winacl.Change{Set: fsys.HiddenEntry}, "/top")
	if effect, err := c.Check(t.Context()); err != nil || effect.Reach != (Reach{3, 2, 1}) {
		t.Errorf("got %+v, %v", effect, err)
	}
	if s := w.job(c.Run); s.State != jobs.Done || s.Files != 6 || s.TotalFiles != 6 {
		t.Errorf("got %+v", s)
	}
}

func TestSecurityAsksFirst(t *testing.T) {
	f := memfs.New()
	f.Windows = true
	dir := "/C:/Windows"
	check(t, f.Mkdir(t.Context(), "/C:", 0o755))
	check(t, f.Mkdir(t.Context(), dir, 0o755))
	asked := 0
	w := newSecured(t, f, dir)
	g := &asker{f, "/C:/Windows", func() bool { asked++; return false }}
	w.spec.Connect = func(context.Context, string) (fsys.FS, error) { return g, nil }
	before := w.all()
	c := w.change(true, winacl.Change{Set: fsys.HiddenEntry}, "/top")
	if _, err := c.Check(t.Context()); err != nil || asked != 0 {
		t.Errorf("the check asked %d times, %v", asked, err)
	}
	if s := w.job(c.Run); s.State != jobs.Stopped || asked != 1 {
		t.Errorf("got %+v after %d questions", s, asked)
	}
	w.only(before)
}

func TestDescribe(t *testing.T) {
	_, w := newMemory(t)
	paths := []string{w.dir + "/top", w.dir + "/none", w.dir + "/top/file"}
	got, names, err := Describe(t.Context(), w.files, paths)
	check(t, err)
	if len(got) != 3 || !got[0].Security.Folder || !errors.Is(got[1].Err, fsys.ErrNotExist) || len(got[2].Entries) != 3 || winacl.LevelOf(got[2].Access) != winacl.Full {
		t.Errorf("got %+v", got)
	}
	if len(names) != 3 || names[memfs.User] != `HOST\user` || names[memfs.System] != `NT AUTHORITY\SYSTEM` {
		t.Errorf("names %v", names)
	}
	if _, _, err := Describe(t.Context(), memfs.New(), paths); !errors.Is(err, fsys.ErrUnsupported) {
		t.Errorf("a host without: %v", err)
	}
}
