package filesearch

import (
	"context"
	"errors"
	"fmt"
	"path"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/local"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/internal/testwait"
)

func indexOf(paths ...string) *Index {
	x := &Index{}
	for _, p := range paths {
		name, dir := strings.CutSuffix(p, "/")
		x.add(name, dir)
	}
	return x
}

func find(t *testing.T, x *Index, query string) []string {
	t.Helper()
	hits, ok := NewFinder(x, 100).Find(t.Context(), query)
	if !ok || hits.Total != len(hits.Best) {
		t.Fatalf("%q: got %+v, %v", query, hits, ok)
	}
	var out []string
	for _, h := range hits.Best {
		out = append(out, h.Path)
	}
	return out
}

func TestOrderOfMatches(t *testing.T) {
	x := indexOf("src/main.go", "main/", "main/x.txt", "domain.txt", "old-main.c", "mainly.c", "Main", "m/a/i/n.txt", "my admin.txt", "größe/ÄNDERN.txt")
	for query, want := range map[string][]string{
		"main":     {"Main", "main", "mainly.c", "src/main.go", "old-main.c", "domain.txt", "main/x.txt", "my admin.txt", "m/a/i/n.txt"},
		"MAIN .go": {"src/main.go"},
		"main/":    {"main/x.txt"},
		"ändern":   {"größe/ÄNDERN.txt"},
		"gß":       {"größe/ÄNDERN.txt"},
		"x main":   {"main/x.txt", "domain.txt", "my admin.txt", "m/a/i/n.txt"},
		"nothing":  nil,
	} {
		if got := find(t, x, query); !slices.Equal(got, want) {
			t.Errorf("%q gives\n%q, want\n%q", query, got, want)
		}
	}
	if got := find(t, x, " "); len(got) != 10 {
		t.Errorf("an empty query gives %q", got)
	}
}

func TestMarks(t *testing.T) {
	for _, c := range []struct{ path, query, want string }{
		{"src/main.go", "main", "src/[main].go"}, {"src/main.go", "mgo", "src/[m]ain.[go]"}, {"main/x.c", "main", "[main]/x.c"},
		{"a/Größe.txt", "grö txt", "a/[Grö]ße.[txt]"}, {"a/b/c", "ac", "[a]/b/[c]"}, {"mm main", "main", "mm [main]"}, {"x", "y", "x"},
	} {
		var b strings.Builder
		at := 0
		for _, m := range Marks(c.path, c.query) {
			b.WriteString(c.path[at:m[0]] + "[" + c.path[m[0]:m[1]] + "]")
			at = m[1]
		}
		if got := b.String() + c.path[at:]; got != c.want {
			t.Errorf("%q in %q: got %s, want %s", c.query, c.path, got, c.want)
		}
	}
}

// TestFindWhileTheTreeGrows compares the matches found bit by bit with those found at once.
func TestFindWhileTheTreeGrows(t *testing.T) {
	x := &Index{}
	f := NewFinder(x, 50)
	for i := range 3 * blockSize {
		x.add(fmt.Sprintf("folder %d/file %d.txt", i%97, i*7919%10007), false)
		if i%1500 == 0 || i == 3*blockSize-1 {
			if i == 6000 {
				x.ignore([]string{"folder 5"})
			}
			got, _ := f.Find(t.Context(), "file 99")
			want, _ := NewFinder(x, 50).Find(t.Context(), "file 99")
			if got.Total != want.Total || !slices.Equal(got.Best, want.Best) {
				t.Fatalf("after %d: got %d matches %v, want %d %v", i, got.Total, got.Best, want.Total, want.Best)
			}
		}
	}
	if n := x.Status().Entries; n >= 3*blockSize {
		t.Errorf("%d entries with the ignored ones", n)
	}
	ended, stop := context.WithCancel(t.Context())
	stop()
	if _, ok := f.Find(ended, "other"); ok {
		t.Error("Find goes on after the end of its context")
	}
	if got, ok := f.Find(t.Context(), "file 99"); !ok || got.Total == 0 {
		t.Error("nothing is found after a stop")
	}
}

// host has a tree with difficult names, hidden ones, a circle of links and a repository.
func host(t *testing.T) *memfs.FS {
	t.Helper()
	f, ctx := memfs.New(), t.Context()
	for _, at := range []string{"/w/", "/w/a.txt", "/w/sub/", "/w/sub/line\nbreak.txt", "/w/sub/-rf *.txt", "/w/.hidden/", "/w/.hidden/x", "/w/node_modules/",
		"/w/node_modules/dep.js", "/w/repo/", "/w/repo/.git/", "/w/repo/.git/config", "/w/repo/build/", "/w/repo/build/out.o", "/w/repo/main.go", "/w/repo/note.tmp"} {
		var err error
		if name, dir := strings.CutSuffix(at, "/"); dir {
			err = f.Mkdir(ctx, name, 0o755)
		} else {
			err = f.Create(ctx, at, 0o644, strings.NewReader(""))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Symlink(ctx, "..", "/w/sub/up"); err != nil {
		t.Fatal(err)
	}
	return f
}

// paths reads the tree to its end and lists what is in the index, folders with a slash.
func paths(t *testing.T, tree Tree) ([]string, Status) {
	t.Helper()
	x := Read(t.Context(), tree)
	testwait.Until(t, 10*time.Second, "the end of the tree", func() bool { return x.Status().Done })
	hits, _ := NewFinder(x, 1000).Find(t.Context(), "")
	var out []string
	for _, h := range hits.Best {
		if h.Dir {
			h.Path += "/"
		}
		out = append(out, h.Path)
	}
	slices.Sort(out)
	return out, x.Status()
}

var (
	visible = []string{"a.txt", "repo/", "repo/main.go", "sub/", "sub/-rf *.txt", "sub/line\nbreak.txt", "sub/up"}
	ignored = []string{"repo/build/", "repo/build/out.o", "repo/note.tmp"}
)

func with(lists ...[]string) []string { return slices.Sorted(slices.Values(slices.Concat(lists...))) }

func TestReadByListing(t *testing.T) {
	f := host(t)
	got, s := paths(t, Tree{Files: f, Root: "/w"})
	if want := with(visible, ignored); !slices.Equal(got, want) || s.Err != nil || s.Unreadable != 0 {
		t.Errorf("without Git: got %q, %+v", got, s)
	}

	f.Command = func(_ context.Context, cmd fsys.Command) (int, error) {
		if cmd.Args[0] != "git" {
			return 0, fsys.ErrNotExist
		}
		if cmd.Dir != "/w/repo" {
			return 128, nil
		}
		fmt.Fprint(cmd.Stdout, "build/\x00note.tmp\x00")
		return 0, nil
	}
	for _, remote := range []bool{false, true} { // the remote host has no find
		if got, _ := paths(t, Tree{Files: f, Root: "/w", UseGit: true, UseFind: remote}); !slices.Equal(got, visible) {
			t.Errorf("got %q", got)
		}
	}
	got, _ = paths(t, Tree{Files: f, Root: "/w", UseGit: true, Hidden: true})
	if want := with(visible, []string{".hidden/", ".hidden/x"}); !slices.Equal(got, want) {
		t.Errorf("with hidden ones: got %q", got)
	}
	got, _ = paths(t, Tree{Files: f, Root: "/w", UseGit: true, All: true})
	if want := with(visible, ignored, []string{"node_modules/", "node_modules/dep.js"}); !slices.Equal(got, want) {
		t.Errorf("with excluded ones: got %q", got)
	}
}

func TestReadFailures(t *testing.T) {
	f := host(t)
	if err := f.Chmod(t.Context(), "/w/sub", 0); err != nil {
		t.Fatal(err)
	}
	if got, s := paths(t, Tree{Files: f, Root: "/w"}); s.Unreadable != 1 || s.Err != nil || !slices.Contains(got, "a.txt") {
		t.Errorf("got %q, %+v", got, s)
	}
	if _, s := paths(t, Tree{Files: f, Root: "/gone"}); s.Err == nil {
		t.Error("a missing root is no error")
	}
	f.Before = func(_ context.Context, op fsys.Op, name string) error {
		if op == fsys.OpList && name == "/w/repo" {
			return fsys.ErrDisconnected
		}
		return nil
	}
	if _, s := paths(t, Tree{Files: f, Root: "/w"}); s.Err == nil {
		t.Error("a lost connection is no error")
	}
}

// copyTree copies names, kinds and links, but no repository.
func copyTree(t *testing.T, source, files fsys.FS, from, to string) {
	t.Helper()
	ctx := t.Context()
	check(t, files.Mkdir(ctx, to, 0o755))
	l, err := source.List(ctx, from)
	check(t, err)
	for {
		part, err := l.Next(ctx)
		if err != nil {
			return
		}
		for _, info := range part {
			at := path.Join(to, info.Name)
			switch {
			case info.Name == ".git":
			case info.Mode.IsDir():
				copyTree(t, source, files, path.Join(from, info.Name), at)
			case info.Link != "":
				check(t, files.Symlink(ctx, info.Link, at))
			default:
				check(t, files.Create(ctx, at, 0o644, strings.NewReader("")))
			}
		}
	}
}

// TestReadByCommand runs the find and git of this device in a folder of the test.
func TestReadByCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs the find of Unix")
	}
	f, err := local.New(local.Options{})
	check(t, err)
	root := path.Join(t.TempDir(), "[odd] *")
	copyTree(t, host(t), f, "/w", root)
	run := func(dir string, args ...string) {
		if code, err := f.Run(t.Context(), fsys.Command{Dir: dir, Args: args}); err != nil || code != 0 {
			t.Fatalf("%q: %d, %v", args, code, err)
		}
	}
	run(path.Join(root, "repo"), "git", "init", "-q")
	check(t, f.Create(t.Context(), path.Join(root, "repo/.gitignore"), 0o644, strings.NewReader("build/\n*.tmp\n")))
	for _, c := range []struct {
		name string
		tree Tree
		want []string
	}{
		{"plain", Tree{}, visible},
		{"hidden", Tree{Hidden: true}, with(visible, []string{".hidden/", ".hidden/x", "repo/.gitignore"})},
		{"all", Tree{All: true}, with(visible, ignored, []string{"node_modules/", "node_modules/dep.js"})},
	} {
		for _, remote := range []bool{false, true} {
			c.tree.Files, c.tree.Root, c.tree.UseGit, c.tree.UseFind = f, root, true, remote
			if got, s := paths(t, c.tree); !slices.Equal(got, c.want) || s.Err != nil || s.Unreadable != 0 {
				t.Errorf("%s, remote %v: got %q, want %q, %+v", c.name, remote, got, c.want, s)
			}
		}
	}
	// Inside of the repository Git answers for the root.
	if got, _ := paths(t, Tree{Files: f, Root: path.Join(root, "repo"), UseGit: true, UseFind: true}); !slices.Equal(got, []string{"main.go"}) {
		t.Errorf("in the repository: got %q", got)
	}
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestStreamTakesNoBadNames(t *testing.T) {
	var got []string
	s := &stream{take: func(name string, dir bool) bool { got = append(got, fmt.Sprint(name, dir)); return true }}
	for _, part := range []string{"./a\x00./a\x00./a/b", "\x00../up\x00./../up\x00/etc/passwd\x00.//x\x00./\x00", "./c\x00./d\x00./d\x00./e\x00"} {
		if _, err := s.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	s.end()
	if want := []string{"atrue", "a/bfalse", "cfalse", "dtrue", "efalse"}; !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
	if _, err := s.Write(make([]byte, 0)); err != nil {
		t.Error(err)
	}
	if _, err := s.Write([]byte(strings.Repeat("x", maxPath+1))); err == nil {
		t.Error("a name without an end is taken")
	}
}

func TestLimitAndStop(t *testing.T) {
	x := indexOf("a")
	x.bytes = maxBytes
	if x.add("b", false) || !x.Status().Cut {
		t.Error("the index has no limit")
	}
	f := memfs.New()
	ctx, stop := context.WithCancel(t.Context())
	f.Before = func(ctx context.Context, op fsys.Op, _ string) error {
		if op == fsys.OpList {
			<-ctx.Done()
		}
		return nil
	}
	x = Read(ctx, Tree{Files: f, Root: "/"})
	stop()
	testwait.Until(t, 5*time.Second, "the end", func() bool { return x.Status().Done })
}

func largeIndex() *Index {
	x := &Index{}
	words := []string{"internal", "Component", "vendor", "github.com", "handler", "static", "assets", "test_data", "migrations", "README"}
	for i := range 500_000 {
		x.add(fmt.Sprintf("%s/%s-%d/%s/%s_%d.go", words[i%10], words[i/10%10], i%1000, words[i/100%10], words[i/1000%10], i), false)
	}
	return x
}

func BenchmarkFind(b *testing.B) {
	x := largeIndex()
	for _, query := range []string{"e", "han", "handler 99", "intcomp"} {
		b.Run(query, func(b *testing.B) {
			for b.Loop() {
				NewFinder(x, 1000).Find(b.Context(), query)
			}
		})
	}
}

// TestFindIsFast keeps the time of a key far from what a person notices.
func TestFindIsFast(t *testing.T) {
	x := largeIndex()
	best := time.Hour
	for range 5 {
		began := time.Now()
		NewFinder(x, 1000).Find(t.Context(), "e")
		best = min(best, time.Since(began))
	}
	if limit := testwait.Scaled(250 * time.Millisecond); best > limit {
		t.Errorf("one key takes %v, limit %v", best, limit)
	}
}

// plainTree has a file and a folder beside each system folder.
func plainTree(t *testing.T) *memfs.FS {
	t.Helper()
	f := memfs.New()
	for _, dir := range []string{"/data", "/proc", "/proc/1", "/sys", "/dev"} {
		check(t, f.Mkdir(t.Context(), dir, 0o755))
	}
	for _, name := range []string{"/data/a.txt", "/proc/1/maps", "/sys/kernel", "/dev/null"} {
		check(t, f.Create(t.Context(), name, 0o644, strings.NewReader("")))
	}
	return f
}

func TestSystemFoldersAreNotEntered(t *testing.T) {
	f := plainTree(t)
	var mu sync.Mutex
	var listed []string
	f.Before = func(_ context.Context, op fsys.Op, name string) error {
		mu.Lock()
		defer mu.Unlock()
		if op == fsys.OpList {
			listed = append(listed, name)
		}
		return nil
	}
	got, s := paths(t, Tree{Files: f, Root: "/", All: true, Hidden: true})
	if !slices.Contains(got, "data/a.txt") || s.Err != nil {
		t.Errorf("got %q, %+v", got, s)
	}
	for _, name := range slices.Concat(got, listed) {
		for _, dir := range System() {
			if at := path.Join("/", name); at == dir || strings.HasPrefix(at, dir+"/") {
				t.Errorf("entered %s", at)
			}
		}
	}
	// Who asks for one gets it.
	if got, _ := paths(t, Tree{Files: f, Root: "/proc"}); !slices.Equal(got, []string{"1/", "1/maps"}) {
		t.Errorf("below /proc: got %q", got)
	}
}

func TestFindPrunesSystemFolders(t *testing.T) {
	f := plainTree(t)
	var args string
	f.Command = func(_ context.Context, cmd fsys.Command) (int, error) {
		args = strings.Join(cmd.Args, " ")
		return 0, nil
	}
	paths(t, Tree{Files: f, Root: "/", UseFind: true, All: true})
	for _, dir := range System() {
		if !strings.Contains(args, "-path ."+dir+" -prune") {
			t.Errorf("%s is not pruned: %s", dir, args)
		}
	}
}

func TestNoProgramUnlessAsked(t *testing.T) {
	f := host(t)
	f.Command = func(_ context.Context, cmd fsys.Command) (int, error) {
		t.Errorf("started %q", cmd.Args)
		return 0, nil
	}
	paths(t, Tree{Files: f, Root: "/w"})
	// The find of Windows is another program.
	f.Windows = true
	if got, _ := paths(t, Tree{Files: f, Root: "/w", UseFind: true}); !slices.Contains(got, "a.txt") {
		t.Errorf("got %q", got)
	}
}

func TestMaxEntriesAndBytes(t *testing.T) {
	for _, tree := range []Tree{{MaxEntries: 2}, {MaxBytes: 8}} {
		tree.Files, tree.Root = host(t), "/w"
		s := Read(t.Context(), tree).Wait()
		if !s.Cut || !s.Done || s.Err != nil || s.Entries > 2 {
			t.Errorf("%+v: got %+v", tree, s)
		}
	}
	x := indexOf("a", "b")
	if hits, ok := NewFinder(x, 0).Find(t.Context(), ""); !ok || hits.Total != 2 || len(hits.Best) != 0 {
		t.Errorf("without a limit: got %+v", hits)
	}
}

func TestMatchesBeforeTheEndAndCancel(t *testing.T) {
	f := memfs.New()
	check(t, f.Mkdir(t.Context(), "/w", 0o755))
	check(t, f.Mkdir(t.Context(), "/w/slow", 0o755))
	check(t, f.Create(t.Context(), "/w/a.txt", 0o644, strings.NewReader("")))
	f.Before = func(ctx context.Context, op fsys.Op, name string) error {
		if op == fsys.OpList && name == "/w/slow" {
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	x := Read(ctx, Tree{Files: f, Root: "/w"})
	finder := NewFinder(x, 10)
	testwait.Until(t, 10*time.Second, "a match", func() bool {
		hits, _ := finder.Find(t.Context(), "a.txt")
		return hits.Total == 1
	})
	if x.Status().Done {
		t.Fatal("the reading has ended")
	}
	stop()
	if s := x.Wait(); !s.Done || !errors.Is(s.Err, context.Canceled) {
		t.Errorf("got %+v", s)
	}
}
