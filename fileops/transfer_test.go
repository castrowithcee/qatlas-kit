package fileops

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/internal/testwait"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

var old = time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// tree makes files below dir. A name that ends in "/" is a folder, and a content that begins with "->" a link.
func tree(t *testing.T, f *memfs.FS, dir string, files map[string]string) {
	t.Helper()
	ctx := t.Context()
	mkdir := func(at string) {
		made := "/"
		for _, name := range strings.Split(at, "/") {
			made = path.Join(made, name)
			if err := f.Mkdir(ctx, made, 0o755); err != nil && !errors.Is(err, fsys.ErrExist) {
				t.Fatal(err)
			}
		}
	}
	mkdir(dir)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		at := path.Join(dir, name)
		if strings.HasSuffix(name, "/") {
			mkdir(at)
			continue
		}
		mkdir(path.Dir(at))
		if target, ok := strings.CutPrefix(files[name], "->"); ok {
			check(t, f.Symlink(ctx, target, at))
			continue
		}
		check(t, f.Create(ctx, at, 0o644, strings.NewReader(files[name])))
		check(t, f.SetModTime(ctx, at, old))
	}
}

// contents reads everything below dir as tree takes it.
func contents(t *testing.T, f *memfs.FS, dir string) map[string]string {
	t.Helper()
	before := f.Before
	f.Before = nil
	defer func() { f.Before = before }()
	ctx, out := context.Background(), map[string]string{}
	var walk func(at, name string)
	walk = func(at, name string) {
		infos, err := fsys.Entries(ctx, f, at)
		check(t, err)
		if len(infos) == 0 && name != "" {
			out[name+"/"] = ""
		}
		for _, info := range infos {
			at, name := path.Join(at, info.Name), path.Join(name, info.Name)
			switch {
			case info.Mode.IsDir():
				walk(at, name)
			case info.Link != "":
				out[name] = "->" + info.Link
			default:
				file, err := f.Open(ctx, at)
				check(t, err)
				text, err := io.ReadAll(io.NewSectionReader(fsys.ReaderAt(ctx, file), 0, info.Size))
				check(t, err)
				out[name] = string(text)
			}
		}
	}
	walk(dir, "")
	return out
}

func same(t *testing.T, f *memfs.FS, dir string, want map[string]string) {
	t.Helper()
	if got := contents(t, f, dir); !maps.Equal(got, want) {
		t.Errorf("%s holds\n%q\nwant\n%q", dir, got, want)
	}
}

type world struct {
	t       *testing.T
	a, b    *memfs.FS
	journal *Journal
	asked   []Conflict
	answer  func(Conflict) (Answer, error)
	spec    TransferSpec
}

// newWorld moves or copies /src/... of host a to /dst of host b, unless a test changes that.
func newWorld(t *testing.T) *world {
	w := &world{t: t, a: memfs.New(), b: memfs.New(), journal: &Journal{}}
	w.spec = TransferSpec{FromHost: "a", ToHost: "b", Dir: "/dst", Journal: w.journal,
		Connect: func(_ context.Context, host string) (fsys.FS, error) {
			if host == "b" {
				return w.b, nil
			}
			return w.a, nil
		},
		Ask: func(_ context.Context, c Conflict) (Answer, error) {
			w.asked = append(w.asked, c)
			if w.answer == nil {
				t.Errorf("asked about %+v", c)
				return Answer{}, jobs.ErrStopped
			}
			return w.answer(c)
		}}
	tree(t, w.b, "/dst", nil)
	return w
}

func (w *world) always(c Choice) {
	w.answer = func(Conflict) (Answer, error) { return Answer{Choice: c}, nil }
}

// local lets the transfer stay on host a.
func (w *world) local() {
	w.spec.ToHost = "a"
	tree(w.t, w.a, "/dst", nil)
}

// otherFileSystem makes every rename between /src and /dst fail.
func (w *world) otherFileSystem() {
	w.a.Before = func(_ context.Context, op fsys.Op, name string) error {
		if op == fsys.OpRename && strings.HasPrefix(name, "/src") {
			return fsys.ErrUnsupported
		}
		return nil
	}
}

func (w *world) start(paths ...string) *Transfer {
	w.spec.Paths = paths
	return NewTransfer(w.spec)
}

// run runs tr as a job to its end.
func (w *world) run(tr *Transfer) jobs.Status {
	w.t.Helper()
	return w.job(tr.Run)
}

func (w *world) job(run func(context.Context, *jobs.Progress) error) jobs.Status {
	w.t.Helper()
	ended := make(chan jobs.Status, 1)
	var q jobs.Queue
	q.Add(jobs.Spec{Run: run, Ended: func(s jobs.Status) { ended <- s }})
	select {
	case s := <-ended:
		return s
	case <-time.After(testwait.Scaled(10 * time.Second)):
		w.t.Fatal("the job does not end")
		return jobs.Status{}
	}
}

func (w *world) done(tr *Transfer) jobs.Status {
	w.t.Helper()
	s := w.run(tr)
	if s.State != jobs.Done || s.Bytes != s.TotalBytes || s.Files != s.TotalFiles {
		w.t.Fatalf("got %+v", s)
	}
	return s
}

var sample = map[string]string{
	"a.txt": "alpha", "sub/b.txt": "beta", "sub/deep/c.txt": "", "sub/link": "->../a.txt", "broken": "->/nowhere", "empty/": "",
	"odd\nname ✓": "x", "big": strings.Repeat("0123456789abcdef", 200_000),
}

func TestTransferTree(t *testing.T) {
	for _, c := range []struct {
		name        string
		move, local bool
		prepare     func(*world)
	}{
		{name: "copy between hosts"},
		{name: "move between hosts", move: true},
		{name: "copy on a host", local: true},
		{name: "move on a host", move: true, local: true},
		{name: "move to another file system", move: true, local: true, prepare: (*world).otherFileSystem},
		{name: "copy by command", local: true, prepare: (*world).commands},
		{name: "move by command", local: true, move: true, prepare: func(w *world) { w.otherFileSystem(); w.commands() }},
		{name: "move by command without cmp", local: true, move: true, prepare: func(w *world) { w.otherFileSystem(); w.commands(); w.without("cmp") }},
		{name: "move by command without a way to compare", local: true, move: true,
			prepare: func(w *world) { w.otherFileSystem(); w.commands(); w.without("cmp", "sha256sum") }},
		{name: "move with a sum on the host", move: true, prepare: (*world).commands},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			dest := w.b
			if c.local {
				w.local()
				dest = w.a
			}
			tree(t, w.a, "/src/tree", sample)
			check(t, w.a.Chmod(t.Context(), "/src/tree/a.txt", 0o751|fs.ModeSetuid))
			deepMode := fs.FileMode(0o500)
			if c.move {
				deepMode = 0o750 // nobody can take the entries out of a folder without the right to write
			}
			check(t, w.a.Chmod(t.Context(), "/src/tree/sub/deep", deepMode))
			check(t, w.a.SetModTime(t.Context(), "/src/tree/sub", old))
			if c.prepare != nil {
				c.prepare(w)
			}
			w.spec.Move = c.move
			w.done(w.start("/src/tree"))
			same(t, dest, "/dst/tree", sample)
			want := sample
			if c.move {
				same(t, w.a, "/src", map[string]string{})
			} else {
				same(t, w.a, "/src/tree", want)
			}
			mode := fs.FileMode(0o751)
			if c.local {
				mode |= fs.ModeSetuid // another host keeps no owner, and then nobody gets this right
			}
			hasRights(t, dest, "/dst/tree/a.txt", mode)
			hasRights(t, dest, "/dst/tree/sub/deep", fs.ModeDir|deepMode)
			for _, name := range []string{"/dst/tree/a.txt", "/dst/tree/sub"} {
				if info, err := dest.Lstat(t.Context(), name); err != nil || !info.ModTime.Equal(old) {
					t.Errorf("%s is from %v, %v", name, info.ModTime, err)
				}
			}
		})
	}
}

func hasRights(t *testing.T, f *memfs.FS, name string, want fs.FileMode) {
	t.Helper()
	if info, err := f.Lstat(t.Context(), name); err != nil || info.Mode != want {
		t.Errorf("%s has %v, want %v: %v", name, info.Mode, want, err)
	}
}

// commands lets the hosts run cp, cmp and sha256sum, and fails the test where large contents pass through this process.
func (w *world) commands() {
	for _, f := range []*memfs.FS{w.a, w.b} {
		f.Command = func(ctx context.Context, cmd fsys.Command) (int, error) {
			content := func(name string) []byte {
				info, err := f.Lstat(ctx, name)
				check(w.t, err)
				file, err := f.Open(ctx, name)
				check(w.t, err)
				out := make([]byte, info.Size)
				_, err = file.ReadAt(ctx, out, 0)
				check(w.t, err)
				return out
			}
			args := cmd.Args
			switch {
			case slices.Contains(args, "cp"):
				from, to := args[len(args)-2], args[len(args)-1]
				info, err := f.Lstat(ctx, from)
				check(w.t, err)
				check(w.t, f.Create(ctx, to, 0o600, bytes.NewReader(content(from))))
				check(w.t, f.Chmod(ctx, to, info.Mode))
				check(w.t, f.SetModTime(ctx, to, info.ModTime))
			case args[0] == "cmp":
				if !bytes.Equal(content(args[3]), content(args[4])) {
					return 1, nil
				}
			case args[0] == "sha256sum":
				for _, name := range args[1:] {
					if at := path.Join(cmd.Dir, name); name != "--" {
						if path.IsAbs(name) {
							at = name
						}
						fmt.Fprintf(cmd.Stdout, "%x  %s\n", sha256.Sum256(content(at)), name)
					}
				}
			default:
				return 0, fsys.ErrNotExist
			}
			return 0, nil
		}
	}
}

// without takes programs off the hosts again.
func (w *world) without(programs ...string) {
	for _, f := range []*memfs.FS{w.a, w.b} {
		run := f.Command
		f.Command = func(ctx context.Context, cmd fsys.Command) (int, error) {
			if slices.Contains(programs, cmd.Args[0]) {
				return 0, fsys.ErrNotExist
			}
			return run(ctx, cmd)
		}
	}
}

func TestConflicts(t *testing.T) {
	src := map[string]string{"t/new": "n", "t/same": "from", "t/sub/x": "1", "t/kind": "file", "t/skip": "s"}
	dst := map[string]string{"t/same": "to", "t/sub/y": "2", "t/kind/in": "folder", "t/skip": "S", "t/own": "o"}
	answer := func(c Conflict) (Answer, error) {
		switch {
		case c.Kind == FolderOverFolder:
			return Answer{Choice: Replace, All: true}, nil
		case c.Kind == Mixed:
			return Answer{Choice: KeepBoth}, nil
		case path.Base(c.Path) == "skip":
			return Answer{Choice: Skip}, nil
		}
		return Answer{Choice: Replace}, nil
	}
	want := map[string]string{"t/new": "n", "t/same": "from", "t/sub/x": "1", "t/sub/y": "2", "t/kind (2)": "file", "t/kind/in": "folder",
		"t/skip": "S", "t/own": "o"}
	for _, c := range []struct {
		name    string
		move    bool
		prepare func(*world)
	}{
		{"copy", false, func(*world) {}},
		{"move", true, func(*world) {}},
		{"rename", true, (*world).local},
		{"move to another file system", true, func(w *world) { w.local(); w.otherFileSystem() }},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			c.prepare(w)
			dest := w.b
			if w.spec.ToHost == "a" {
				dest = w.a
			}
			tree(t, w.a, "/src", src)
			tree(t, dest, "/dst", dst)
			w.answer, w.spec.Move = answer, c.move
			w.done(w.start("/src/t"))
			same(t, dest, "/dst", want)
			if c.move {
				same(t, w.a, "/src", map[string]string{"t/skip": "s"})
			} else {
				same(t, w.a, "/src", src)
			}
			if len(w.asked) != 4 {
				t.Errorf("%d questions: %+v", len(w.asked), w.asked)
			}
			rec, _ := w.journal.Last()
			for _, e := range rec.Entries {
				if e.Replaced != (e.Path == "/dst/t/same") || e.From == "" || e.FromStays == c.move {
					t.Errorf("got %+v", e)
				}
			}
		})
	}
}

func TestAnswerForAll(t *testing.T) {
	w := newWorld(t)
	files := map[string]string{"1": "a", "2": "a", "3": "a"}
	tree(t, w.a, "/src", files)
	tree(t, w.b, "/dst", map[string]string{"1": "b", "2": "b", "3": "b"})
	w.answer = func(Conflict) (Answer, error) { return Answer{Choice: Replace, All: true}, nil }
	w.done(w.start("/src/1", "/src/2", "/src/3"))
	same(t, w.b, "/dst", files)
	if len(w.asked) != 1 {
		t.Errorf("%d questions", len(w.asked))
	}
}

func TestStoppedByAQuestion(t *testing.T) {
	w := newWorld(t)
	tree(t, w.a, "/src", map[string]string{"1": "a", "2": "a"})
	tree(t, w.b, "/dst", map[string]string{"1": "b"})
	w.answer = func(Conflict) (Answer, error) { return Answer{}, jobs.ErrStopped }
	w.spec.Move = true
	tr := w.start("/src/1", "/src/2")
	if s := w.run(tr); s.State != jobs.Stopped {
		t.Errorf("got %+v", s)
	}
	same(t, w.a, "/src", map[string]string{"1": "a", "2": "a"})
	w.always(Skip)
	w.done(tr)
	same(t, w.b, "/dst", map[string]string{"1": "b", "2": "a"})
	same(t, w.a, "/src", map[string]string{"1": "a"})
}

func TestReplaceAsksAgainAfterAChange(t *testing.T) {
	w := newWorld(t)
	tree(t, w.a, "/src", map[string]string{"f": "new"})
	tree(t, w.b, "/dst", map[string]string{"f": "old"})
	w.answer = func(c Conflict) (Answer, error) {
		if len(w.asked) == 1 {
			check(t, w.b.Remove(t.Context(), "/dst/f"))
			check(t, w.b.Create(t.Context(), "/dst/f", 0o644, strings.NewReader("somebody's work")))
			return Answer{Choice: Replace}, nil
		}
		if c.Old.Size != int64(len("somebody's work")) {
			t.Errorf("asked about %+v", c.Old)
		}
		return Answer{Choice: KeepBoth}, nil
	}
	w.done(w.start("/src/f"))
	same(t, w.b, "/dst", map[string]string{"f": "somebody's work", "f (2)": "new"})
}

func TestCopyBesideItself(t *testing.T) {
	w := newWorld(t)
	w.local()
	tree(t, w.a, "/src", map[string]string{"a.tar.gz": "1", "d/x": "2"})
	w.spec.Dir = "/src"
	tr := w.start("/src/a.tar.gz", "/src/d")
	w.done(tr)
	w.done(w.start("/src/a.tar.gz"))
	want := map[string]string{"a.tar.gz": "1", "a (2).tar.gz": "1", "a (3).tar.gz": "1", "d/x": "2", "d (2)/x": "2"}
	same(t, w.a, "/src", want)
	w.spec.Move = true
	w.done(w.start("/src/a.tar.gz", "/src/d"))
	same(t, w.a, "/src", want)
}

func TestCopyBesideEach(t *testing.T) {
	w := newWorld(t)
	w.local()
	tree(t, w.a, "/src", map[string]string{"a.txt": "1", "d/x": "2", "d/link": "->x"})
	w.spec.Dir = ""
	tr := w.start("/src/d/x", "/src/a.txt", "/src/d/link")
	w.done(tr)
	same(t, w.a, "/src", map[string]string{"a.txt": "1", "a (2).txt": "1", "d/x": "2", "d/x (2)": "2", "d/link": "->x", "d/link (2)": "->x"})
	if got, want := tr.Placed(), []string{"/src/a (2).txt", "/src/d/link (2)", "/src/d/x (2)"}; !slices.Equal(got, want) {
		t.Errorf("placed %q, want %q", got, want)
	}
}

func TestIntoItself(t *testing.T) {
	for _, dir := range []string{"/src/t", "/src/t/sub", "/way/sub", "/src/t/../t/sub"} {
		for _, move := range []bool{false, true} {
			w := newWorld(t)
			w.local()
			tree(t, w.a, "/src", map[string]string{"t/sub/": "", "t/f": "1"})
			check(t, w.a.Symlink(t.Context(), "/src/t", "/way"))
			w.spec.Dir, w.spec.Move = dir, move
			s := w.run(w.start("/src/t"))
			if s.State != jobs.Failed || len(s.Failures) != 1 || !errors.Is(s.Failures[0].Err, ErrIntoItself) {
				t.Errorf("%s: got %+v", dir, s)
			}
			same(t, w.a, "/src", map[string]string{"t/sub/": "", "t/f": "1"})
		}
	}
	// A link to a folder is copied as a link, so it may go there.
	w := newWorld(t)
	w.local()
	tree(t, w.a, "/src", map[string]string{"t/f": "1", "l": "->t"})
	w.spec.Dir = "/src/t"
	w.done(w.start("/src/l"))
	same(t, w.a, "/src/t", map[string]string{"f": "1", "l": "->t"})
}

// TestMoveOntoItselfUnderAnotherHostName would lose the file if the end of the move deleted its source.
func TestMoveOntoItselfUnderAnotherHostName(t *testing.T) {
	w := newWorld(t)
	w.b = w.a
	tree(t, w.a, "/src", map[string]string{"f": "precious", "d/g": "too"})
	w.spec.Dir, w.spec.Move = "/src", true
	w.always(Replace)
	s := w.run(w.start("/src/f", "/src/d"))
	if s.State != jobs.Failed || len(s.Failures) == 0 || !errors.Is(s.Failures[0].Err, ErrSameFile) {
		t.Errorf("got %+v", s)
	}
	same(t, w.a, "/src", map[string]string{"f": "precious", "d/g": "too"})
}

// once runs do for the first call that fits.
func once(fits func(op fsys.Op, name string) bool, do func(ctx context.Context, name string) error) func(context.Context, fsys.Op, string) error {
	var done atomic.Bool
	return func(ctx context.Context, op fsys.Op, name string) error {
		if fits(op, name) && done.CompareAndSwap(false, true) {
			return do(ctx, name)
		}
		return nil
	}
}

func is(op fsys.Op, part string) func(fsys.Op, string) bool {
	return func(o fsys.Op, name string) bool { return o == op && strings.Contains(name, part) }
}

// always fails every call that fits.
func always(fits func(op fsys.Op, name string) bool, err error) func(context.Context, fsys.Op, string) error {
	return func(_ context.Context, op fsys.Op, name string) error {
		if fits(op, name) {
			return err
		}
		return nil
	}
}

// breakages are the ways a move breaks in the middle. stop stops the job.
var breakages = []struct {
	name  string
	spoil func(w *world, stop func())
	state jobs.State
	kind  error
}{
	{"stop", func(w *world, stop func()) {
		w.b.Before = once(is(fsys.OpCreate, "/dst/tree/sub/"), func(ctx context.Context, _ string) error { stop(); <-ctx.Done(); return nil })
	}, jobs.Stopped, nil},
	{"full disk", func(w *world, _ func()) { w.b.SetFree(1 << 20) }, jobs.Failed, fsys.ErrNoSpace},
	{"no right to write", func(w *world, _ func()) { w.b.Before = always(is(fsys.OpCreate, "/dst/tree/sub/"), fsys.ErrPermission) },
		jobs.Failed, fsys.ErrPermission},
	{"no right to read a folder", func(w *world, _ func()) { w.a.Before = always(is(fsys.OpList, "/src/tree/sub"), fsys.ErrPermission) },
		jobs.Failed, fsys.ErrPermission},
	{"lost connection of the source", func(w *world, _ func()) {
		var reads atomic.Int32
		w.a.Before = always(func(op fsys.Op, _ string) bool { return op == fsys.OpRead && reads.Add(1) > 3 }, fsys.ErrDisconnected)
	}, jobs.Failed, fsys.ErrDisconnected},
	{"lost connection of the destination", func(w *world, _ func()) {
		var calls atomic.Int32
		w.b.Before = always(func(fsys.Op, string) bool { return calls.Add(1) > 40 }, fsys.ErrDisconnected)
	}, jobs.Failed, fsys.ErrDisconnected},
	{"changed source", func(w *world, _ func()) {
		w.a.Before = once(is(fsys.OpRead, "/src/tree/big"), func(ctx context.Context, name string) error { return w.a.SetModTime(ctx, name, time.Now()) })
	}, jobs.Failed, fsys.ErrChanged},
	{"broken content", func(w *world, _ func()) {
		// The check opens what was written.
		w.b.Before = once(is(fsys.OpOpen, "/dst/tree/.tmp-"), func(ctx context.Context, name string) error {
			info, err := w.b.Lstat(ctx, name)
			if err == nil {
				_, err = w.b.Replace(ctx, name, strings.NewReader(strings.Repeat("?", int(info.Size))), info.Version())
			}
			return err
		})
	}, jobs.Failed, fsys.ErrChanged},
}

// TestFailuresKeepTheSource breaks a move in the middle in every way and then lets it go on.
func TestFailuresKeepTheSource(t *testing.T) {
	for _, c := range breakages {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			tree(t, w.a, "/src/tree", sample)
			w.spec.Move = true
			tr := w.start("/src/tree")
			var q jobs.Queue
			ended, id := make(chan jobs.Status, 1), make(chan jobs.ID, 1)
			c.spoil(w, func() { q.Stop(<-id) })
			id <- q.Add(jobs.Spec{Run: tr.Run, Ended: func(s jobs.Status) { ended <- s }})
			s := <-ended
			if s.State != c.state || c.kind != nil && (len(s.Failures) == 0 || !errors.Is(s.Failures[0].Err, c.kind)) {
				t.Fatalf("got %+v", s)
			}
			same(t, w.a, "/src/tree", sample)
			w.a.Before, w.b.Before = nil, nil
			for name, text := range contents(t, w.b, "/dst") {
				name = strings.TrimPrefix(name, "tree/")
				// Only a host that is out of reach keeps a temporary file, until the next try.
				left := c.kind == fsys.ErrDisconnected && strings.Contains(name, ".tmp-")
				if !left && !strings.HasSuffix(name, "/") && text != sample[name] {
					t.Errorf("%s is incomplete", name)
				}
			}

			w.b.SetFree(1 << 30)
			w.done(tr)
			same(t, w.b, "/dst/tree", sample)
			same(t, w.a, "/src", map[string]string{})
			w.hasRecord()
		})
	}
}

// hasRecord compares the one record of the journal with the moved sample.
func (w *world) hasRecord() {
	w.t.Helper()
	rec, _ := w.journal.Last()
	if rec.Kind != Move || rec.FromHost != "a" || rec.Host != "b" || len(rec.Entries) != 11 || rec.Entries[0].Path != "/dst/tree" {
		w.t.Errorf("the journal has %+v", rec)
	}
	for _, e := range rec.Entries {
		now, err := w.b.Lstat(w.t.Context(), e.Path)
		if err != nil || e.FromStays || e.State.Mode != now.Mode || e.State.Name != now.Name || !e.State.ModTime.Equal(now.ModTime) {
			w.t.Errorf("%s is %+v, the journal has %+v: %v", e.Path, now, e, err)
		}
	}
	if len(w.journal.records) != 1 {
		w.t.Errorf("%d records for one transfer", len(w.journal.records))
	}
}

func TestCopyOfAGrowingFile(t *testing.T) {
	w := newWorld(t)
	tree(t, w.a, "/src", map[string]string{"log": "one\n"})
	w.a.Before = once(is(fsys.OpRead, "/src/log"), func(ctx context.Context, name string) error {
		info, err := w.a.Lstat(ctx, name)
		check(t, err)
		_, err = w.a.Replace(ctx, name, strings.NewReader("one\ntwo\n"), info.Version())
		return err
	})
	w.done(w.start("/src/log"))
	same(t, w.b, "/dst", map[string]string{"log": "one\n"})
}

// accounts lets the host know the name "user" under the number id.
func accounts(t *testing.T, f *memfs.FS, id int) {
	t.Helper()
	files := map[string]string{}
	for _, name := range []string{"passwd", "group"} {
		files[name] = fmt.Sprintf("root:x:0:0::/:/bin/sh\nuser:x:%d:%d::/:/bin/sh\n", id, id)
	}
	tree(t, f, "/etc", files)
}

func TestOwnerBetweenHosts(t *testing.T) {
	w := newWorld(t)
	tree(t, w.a, "/src", map[string]string{"f": "x"})
	check(t, w.a.Chmod(t.Context(), "/src/f", 0o755|fs.ModeSetgid))
	accounts(t, w.b, memfs.UID)
	w.done(w.start("/src/f"))
	hasRights(t, w.b, "/dst/f", 0o755|fs.ModeSetgid)
	// The same name has another number, which the user may not give the file to.
	w = newWorld(t)
	tree(t, w.a, "/src", map[string]string{"f": "x"})
	check(t, w.a.Chmod(t.Context(), "/src/f", 0o755|fs.ModeSetgid))
	accounts(t, w.b, 7)
	w.done(w.start("/src/f"))
	hasRights(t, w.b, "/dst/f", 0o755)
}

func TestSelectionInsideSelection(t *testing.T) {
	w := newWorld(t)
	tree(t, w.a, "/src", map[string]string{"d/f": "1", "d.txt": "2"})
	w.done(w.start("/src/d/f", "/src/d", "/src/d.txt", "/src/d"))
	same(t, w.b, "/dst", map[string]string{"d/f": "1", "d.txt": "2"})
}

func TestNumbered(t *testing.T) {
	long := strings.Repeat("ä", 127)
	for _, c := range []struct {
		name   string
		folder bool
		want   string
	}{
		{"a.txt", false, "a (2).txt"}, {"a.txt", true, "a.txt (2)"}, {".profile", false, ".profile (2)"}, {"größe", false, "größe (2)"},
		{long, false, strings.Repeat("ä", 125) + " (2)"}, {long + ".x"[:1], false, strings.Repeat("ä", 125) + " (2)."},
	} {
		got := numbered(c.name, 2, c.folder)
		if got != c.want || CheckName(got) != OK {
			t.Errorf("%q gives %q, want %q", c.name, got, c.want)
		}
	}
}
