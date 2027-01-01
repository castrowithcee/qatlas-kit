package textsearch

import (
	"context"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/internal/lowpriority"
	"github.com/castrowithcee/qatlas-kit/internal/testwait"
)

// watched is an access of an application's own. It notes the priority of every thread that reads and what it is asked.
type watched struct {
	fsys.FS
	mu       sync.Mutex
	levels   []int
	asked    []string
	commands []bool
}

func (w *watched) note(name string) {
	level, err := lowpriority.Level()
	if err != nil {
		level = -1000
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.levels, w.asked = append(w.levels, level), append(w.asked, name)
}

func (w *watched) List(ctx context.Context, name string) (fsys.Listing, error) {
	w.note(name)
	return w.FS.List(ctx, name)
}

func (w *watched) Stat(ctx context.Context, name string) (fsys.Info, error) {
	w.note(name)
	return w.FS.Stat(ctx, name)
}

func (w *watched) Open(ctx context.Context, name string) (fsys.File, error) {
	w.note(name)
	f, err := w.FS.Open(ctx, name)
	return watchedFile{f, w, name}, err
}

func (w *watched) Run(ctx context.Context, c fsys.Command) (int, error) {
	w.mu.Lock()
	w.commands = append(w.commands, c.LowPriority)
	w.mu.Unlock()
	return w.FS.Run(ctx, c)
}

type watchedFile struct {
	fsys.File
	w    *watched
	name string
}

func (f watchedFile) ReadAt(ctx context.Context, p []byte, off int64) (int, error) {
	f.w.note(f.name)
	return f.File.ReadAt(ctx, p, off)
}

// TestSearchGivesWay asks the system for the priority of every thread that reads.
func TestSearchGivesWay(t *testing.T) {
	usual, err := lowpriority.Level()
	if err != nil {
		t.Fatal(err)
	}
	root := fsys.ParsePath(t.TempDir())
	files := map[string]string{}
	for _, name := range strings.Fields("a b c d e f g h i j k l m n o p") {
		files[name+"/"+name] = "needle\n"
	}
	write(t, root, files)
	for name, tree := range ways(t, root) {
		for _, low := range []bool{false, true} {
			w := &watched{FS: tree.Files}
			one := tree
			one.Files, one.LowPriority = w, low
			found, st := lookFor(t, one, Query{Text: "needle"})
			if len(found) != len(files) || st.Err != nil || !usedAs(st, name) {
				t.Errorf("%q, low %v: %d matches, %+v", name, low, len(found), st)
			}
			if least := slices.Min(w.levels); low && least <= usual || !low && (least != usual || slices.Max(w.levels) != usual) {
				t.Errorf("%q, low %v: the levels are %v, usual is %d", name, low, w.levels, usual)
			}
			if slices.Contains(w.commands, !low) || name != "" && len(w.commands) == 0 {
				t.Errorf("%q, low %v: the commands have %v", name, low, w.commands)
			}
		}
	}
}

func TestNetworkDrives(t *testing.T) {
	root := fsys.ParsePath(t.TempDir())
	write(t, root, map[string]string{"a": "needle", "nas/b": "needle", "sub/my nas/c": "needle", "sub/d": "needle"})
	network := func(_ context.Context, at string) []string {
		if at == root {
			return []string{"nas", "sub/my nas"}
		}
		return nil
	}
	for name, tree := range ways(t, root) {
		w := &watched{FS: tree.Files}
		tree.Files, tree.NetworkDrives = w, network
		s := Start(t.Context(), tree, Query{Text: "needle"})
		testwait.Until(t, 20*time.Second, "the end of the search", func() bool { _, st := s.Since(0); return st.Done })
		found, st := s.Since(0)
		names := []string{}
		for _, m := range found {
			names = append(names, m.Path)
		}
		if slices.Sort(names); !slices.Equal(names, []string{"a", "sub/d"}) || st.Files != 2 || st.Err != nil || !usedAs(st, name) {
			t.Errorf("%q: got %q, %+v", name, names, st)
		}
		if got := s.NetworkDrives(); !slices.Equal(got, []string{"nas", "sub/my nas"}) {
			t.Errorf("%q: left out %q", name, got)
		}
		for _, at := range w.asked {
			if strings.HasPrefix(at, path.Join(root, "nas")) || strings.HasPrefix(at, path.Join(root, "sub/my nas")) {
				t.Errorf("%q: asked for %s", name, at)
			}
		}
		// The drive as the root is searched, as is everything where the kind of a drive is unknown.
		tree.Root = path.Join(root, "nas")
		if found, st := lookFor(t, tree, Query{Text: "needle"}); len(found) != 1 || st.Err != nil {
			t.Errorf("%q: the drive itself gives %q, %+v", name, short(found), st)
		}
		tree.Root, tree.NetworkDrives = root, func(context.Context, string) []string { return nil }
		if found, st := lookFor(t, tree, Query{Text: "needle"}); len(found) != 4 || st.Err != nil {
			t.Errorf("%q: unknown drives give %q, %+v", name, short(found), st)
		}
	}
}

// TestNetworkDriveThatHangs never answers below the drive.
func TestNetworkDriveThatHangs(t *testing.T) {
	f := memfs.New()
	for _, dir := range []string{"/w", "/w/nas"} {
		if err := f.Mkdir(t.Context(), dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Create(t.Context(), "/w/a", 0o644, strings.NewReader("needle")); err != nil {
		t.Fatal(err)
	}
	f.Before = func(ctx context.Context, _ fsys.Op, name string) error {
		if strings.HasPrefix(name, "/w/nas") {
			<-ctx.Done()
		}
		return nil
	}
	tree := Tree{Files: f, Root: "/w", NetworkDrives: func(context.Context, string) []string { return []string{"nas"} }}
	if found, st := lookFor(t, tree, Query{Text: "needle"}); len(found) != 1 || st.Err != nil {
		t.Errorf("got %q, %+v", short(found), st)
	}
}
