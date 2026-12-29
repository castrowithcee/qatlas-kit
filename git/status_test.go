package git_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/git"
)

// work makes a repository with every kind of change, and returns them.
func work(t *testing.T) (root string, changes []git.Change) {
	t.Helper()
	root = emptyRepo(t)
	putAll(t, root, map[string]string{"both": "1\n", "changed": "1\n", "gone": "1\n", "x.go": "1\n",
		"moved": "a long enough text\nto be found again\n", "bin": "\x00\x01", "unstaged gone": "1\n", "typed": "1\n"})
	commit(t, root, "first")
	putAll(t, root, map[string]string{"both": "2\n", "bin": "\x00\x02"})
	gitIn(t, root, "add", "both", "bin")
	gitIn(t, root, "mv", "moved", "to")
	gitIn(t, root, "rm", "-q", "gone")
	putAll(t, root, map[string]string{"both": "3\n", "changed": "2\n", "x.go": "2\n"})
	must(t, os.Remove(filepath.Join(root, "unstaged gone")))
	changes = []git.Change{{Path: "bin", Index: git.Modified}, {Path: "both", Index: git.Modified, Tree: git.Modified},
		{Path: "changed", Tree: git.Modified}, {Path: "gone", Index: git.Deleted}, {Path: "to", From: "moved", Index: git.Renamed},
		{Path: "unstaged gone", Tree: git.Deleted}, {Path: "x.go", Tree: git.Modified}}
	if !onWindows { // where not everyone may make a link
		must(t, os.Remove(filepath.Join(root, "typed")))
		must(t, os.Symlink("both", filepath.Join(root, "typed")))
		changes = append(changes, git.Change{Path: "typed", Tree: git.Retyped})
	}
	for _, name := range oddNames() {
		put(t, root, name, "1\n")
		changes = append(changes, git.Change{Path: name, Untracked: true})
	}
	slices.SortFunc(changes, func(a, b git.Change) int { return strings.Compare(a.Path, b.Path) })
	return root, changes
}

func TestStatus(t *testing.T) {
	root, want := work(t)
	eachHost(t, func(t *testing.T, h git.Host) {
		w := status(t, h, root)
		if w.Branch != "main" || w.Detached || len(w.Commit) < 40 || w.Upstream != "" || w.Merging {
			t.Errorf("got %+v", w)
		}
		if !slices.Equal(w.Changes, want) {
			t.Errorf("got  %+v\nwant %+v", w.Changes, want)
		}
		if c := find(t, w, "both"); !c.Staged() || !c.Open() {
			t.Error("both is staged and open")
		}
		if c := find(t, w, "changed"); c.Staged() || !c.Open() {
			t.Error("changed is open only")
		}
	})
}

// TestHeadAndRemote goes from no commit to one that is not on a branch.
func TestHeadAndRemote(t *testing.T) {
	root := emptyRepo(t)
	each := func(name string, check func(t *testing.T, h git.Host)) {
		t.Helper()
		t.Run(name, func(t *testing.T) { eachHost(t, check) })
	}
	head := func(t *testing.T, h git.Host, want string) {
		t.Helper()
		if got, err := git.Head(t.Context(), h, path(root)); err != nil || got != want {
			t.Errorf("Head is %q, %v, want %q", got, err, want)
		}
	}
	last := func(t *testing.T, h git.Host, message string, remote bool) {
		t.Helper()
		got, err := git.LastCommit(t.Context(), h, path(root))
		if err != nil || got.Message != message || got.Remote != remote || len(got.ID) < 40 {
			t.Errorf("the last commit is %+v, %v", got, err)
		}
	}
	each("unborn", func(t *testing.T, h git.Host) {
		if w := status(t, h, root); w.Commit != "" || w.Branch != "main" {
			t.Errorf("got %+v", w)
		}
		head(t, h, "main")
		if _, err := git.LastCommit(t.Context(), h, path(root)); !errors.Is(err, git.ErrNoCommit) {
			t.Errorf("the last commit is %v", err)
		}
		if all, err := git.Log(t.Context(), h, path(root), "", "", 0, 10); err != nil || len(all) != 0 {
			t.Errorf("the history is %+v, %v", all, err)
		}
	})
	gitIn(t, root, "commit", "-q", "--allow-empty", "-m", "first")
	gitIn(t, root, "commit", "-q", "--allow-empty", "-m", "second")
	far := filepath.Join(tempDir(t), "far")
	gitIn(t, root, "clone", "-q", "--bare", root, far)
	gitIn(t, root, "remote", "add", "origin", far)
	gitIn(t, root, "fetch", "-q")
	gitIn(t, root, "branch", "-q", "--set-upstream-to", "origin/main")
	each("pushed", func(t *testing.T, h git.Host) { last(t, h, "second", true) })
	gitIn(t, root, "reset", "-q", "--hard", "HEAD~1")
	gitIn(t, root, "commit", "-q", "--allow-empty", "-m", "mine")
	gitIn(t, root, "commit", "-q", "--allow-empty", "-m", "more\n\nwith a body")
	each("two sides", func(t *testing.T, h git.Host) {
		if w := status(t, h, root); w.Upstream != "origin/main" || w.Ahead != 2 || w.Behind != 1 {
			t.Errorf("got %+v", w)
		}
		last(t, h, "more\n\nwith a body", false)
		if n, err := git.Count(t.Context(), h, path(root)); n != 3 || err != nil {
			t.Errorf("%d commits, %v", n, err)
		}
	})
	gitIn(t, root, "checkout", "-q", "--detach")
	short := gitIn(t, root, "rev-parse", "HEAD")[:8]
	each("detached", func(t *testing.T, h git.Host) {
		if w := status(t, h, root); !w.Detached || w.Branch != short {
			t.Errorf("got %+v", w)
		}
		head(t, h, short)
	})
}

// messy makes a repository with an entry in every state and a merge that waits.
func messy(t *testing.T) string {
	t.Helper()
	root := emptyRepo(t)
	putAll(t, root, map[string]string{"clean": "1", "changed": "1", "gone/file": "1", "gone/stays": "1", "both": "1", "sub/deep/file": "1",
		"sub/clean": "1", "moved": "a long enough text to be found again", ".gitignore": "*.log\nout/\nnested/\n"})
	commit(t, root, "first")
	gitIn(t, root, "checkout", "-qb", "other")
	put(t, root, "both", "2")
	gitIn(t, root, "commit", "-qam", "theirs")
	gitIn(t, root, "checkout", "-q", "main")
	put(t, root, "both", "3")
	gitIn(t, root, "commit", "-qam", "ours")
	if err := exec.Command("git", "-C", root, "merge", "-q", "other").Run(); err == nil {
		t.Fatal("the merge has no conflict")
	}
	putAll(t, root, map[string]string{"changed": "2", "sub/deep/file": "2", "staged": "1", "new one & ü": "1", "new/a/b": "1", "a.log": "1",
		"out/x": "1", "sub/a.log": "1"})
	gitIn(t, root, "add", "staged")
	gitIn(t, root, "mv", "moved", "sub/moved")
	must(t, os.Remove(filepath.Join(root, "gone", "file")))
	gitIn(t, root, "init", "-q", "nested")
	return root
}

func TestFolderStatus(t *testing.T) {
	root := messy(t)
	// The names of the top folder with what git status says to a person.
	agreed := map[string]git.State{}
	for _, record := range strings.Split(gitIn(t, root, "status", "--porcelain=v1", "-z", "--no-renames", "--ignored"), "\x00") {
		if len(record) < 4 {
			continue
		}
		state := git.StateChanged
		switch code := record[:2]; {
		case code == "UU":
			state = git.StateConflict
		case code == "??" || code[0] == 'A':
			state = git.StateNew
		case code == "!!":
			state = git.StateIgnored
		}
		name, rest, _ := strings.Cut(record[3:], "/")
		if state != git.StateIgnored || rest == "" {
			agreed[name] = max(agreed[name], state)
		}
	}
	if len(agreed) < 10 {
		t.Fatalf("git status names only %v", agreed)
	}
	eachHost(t, func(t *testing.T, h git.Host) {
		check := func(dir string, want map[string]git.State) {
			t.Helper()
			f, err := git.FolderStatus(t.Context(), h, path(root), path(filepath.Join(root, dir)))
			if err != nil || f.Branch != "main" || f.Detached {
				t.Fatalf("%q: %+v, %v", dir, f, err)
			}
			for name, state := range want {
				if got := f.State(name); got != state {
					t.Errorf("%q in %q has the state %d, want %d", name, dir, got, state)
				}
			}
		}
		check("", agreed)
		check("", map[string]git.State{"clean": git.StateClean, "changed": git.StateChanged, "gone": git.StateChanged, "both": git.StateConflict,
			"sub": git.StateChanged, "staged": git.StateNew, "new one & ü": git.StateNew, "new": git.StateNew, "a.log": git.StateIgnored,
			"out": git.StateIgnored, "nested": git.StateIgnored, "nothing": git.StateClean})
		check("sub", map[string]git.State{"deep": git.StateChanged, "clean": git.StateClean, "moved": git.StateNew,
			"a.log": git.StateIgnored, "changed": git.StateClean})
		check("new/a", map[string]git.State{"b": git.StateNew})
		check("out", map[string]git.State{"x": git.StateIgnored})
	})
}

func TestMergeInProgress(t *testing.T) {
	root := messy(t)
	// Of a second working tree git names the file with the message in full.
	second := filepath.Join(tempDir(t), "second")
	gitIn(t, root, "worktree", "add", "-q", "-b", "second", second, "main")
	if err := exec.Command("git", "-C", second, "merge", "-q", "other").Run(); err == nil {
		t.Fatal("the merge has no conflict")
	}
	eachHost(t, func(t *testing.T, h git.Host) {
		w := status(t, h, root)
		c := find(t, w, "both")
		if !w.Merging || !c.Unmerged || !c.Open() || c.Staged() {
			t.Errorf("got %+v", w)
		}
		if d, err := git.Compare(t.Context(), h, path(root), c, false); err != nil || len(d.Hunks) != 1 {
			t.Errorf("got %+v, %v", d, err)
		}
		for at, want := range map[string]string{root: "Merge branch 'other'", second: "Merge branch 'other' into second"} {
			if text, err := git.MergeMessage(t.Context(), h, path(at)); err != nil || text != want {
				t.Errorf("the message is %q, %v, want %q", text, err, want)
			}
		}
		ignored, err := git.Ignored(t.Context(), h, path(root))
		slices.Sort(ignored)
		if want := []string{"a.log", "nested/", "out/", "sub/a.log"}; err != nil || !slices.Equal(ignored, want) {
			t.Errorf("ignored are %q, %v, want %q", ignored, err, want)
		}
		staged, err := git.Staged(t.Context(), h, path(root))
		if err != nil || !strings.HasSuffix(staged["staged"], " A") || !strings.HasSuffix(staged["moved"], " D") || staged["changed"] != "" {
			t.Errorf("staged are %q, %v", staged, err)
		}
	})
}

func TestSubmodule(t *testing.T) {
	root := newRepo(t)
	inner := filepath.Join(root, "inner")
	gitIn(t, root, "init", "-q", inner)
	gitIn(t, inner, "commit", "-q", "--allow-empty", "-m", "one")
	eachHost(t, func(t *testing.T, h git.Host) {
		if c := find(t, status(t, h, root), "inner/"); !c.Untracked {
			t.Errorf("got %+v", c)
		}
	})
	gitIn(t, root, "-c", "advice.addEmbeddedRepo=false", "add", "inner")
	gitIn(t, root, "commit", "-qm", "with inner")
	gitIn(t, inner, "commit", "-q", "--allow-empty", "-m", "two")
	eachHost(t, func(t *testing.T, h git.Host) {
		c := find(t, status(t, h, root), "inner")
		if !c.Submodule || c.Tree != git.Modified {
			t.Errorf("got %+v", c)
		}
		d, err := git.Compare(t.Context(), h, path(root), c, false)
		if err != nil || len(d.Hunks) != 1 || !strings.HasPrefix(d.Hunks[0].Lines[0].Text, "Subproject commit ") {
			t.Errorf("got %+v, %v", d, err)
		}
	})
}

func TestNotARepository(t *testing.T) {
	root := newRepo(t)
	outside := tempDir(t)
	put(t, root, "broken/.git/HEAD", "nonsense")
	eachHost(t, func(t *testing.T, h git.Host) {
		var refused *git.Error
		if _, err := git.Status(t.Context(), h, path(outside)); !errors.As(err, &refused) || !strings.Contains(refused.Text, "not a git repository") {
			t.Errorf("a plain folder gives %v", err)
		}
		if _, err := git.LastCommit(t.Context(), h, path(outside)); !errors.As(err, &refused) || errors.Is(err, git.ErrNoCommit) {
			t.Errorf("a plain folder has the last commit %v", err)
		}
		if _, err := git.FolderStatus(t.Context(), h, path(outside), path(outside)); !errors.As(err, &refused) {
			t.Errorf("the state of a plain folder is %v", err)
		}
		if _, err := git.FolderStatus(t.Context(), h, path(root), path(filepath.Join(root, ".git"))); !errors.Is(err, git.ErrOutside) {
			t.Errorf("the state of .git is %v", err)
		}
		if onWindows {
			return
		}
		link := filepath.Join(root, "link")
		_ = os.Remove(link)
		must(t, os.Symlink(outside, link))
		if _, err := git.FolderStatus(t.Context(), h, path(root), path(link)); !errors.Is(err, git.ErrOutside) {
			t.Errorf("the state behind a link that leads out is %v", err)
		}
	})
}

// TestMissing tells a folder that is gone from a git that is.
func TestMissing(t *testing.T) {
	dir := isolate(t)
	put(t, dir, "file", "")
	eachHost(t, func(t *testing.T, h git.Host) {
		for _, name := range []string{"gone", "file"} {
			if _, err := git.Status(t.Context(), h, path(filepath.Join(dir, name))); !errors.Is(err, fsys.ErrNotExist) || errors.Is(err, git.ErrMissing) {
				t.Errorf("%s: got %v, want a missing folder", name, err)
			}
		}
		bin := tempDir(t)
		if !onWindows {
			for _, name := range []string{"env", "sh"} {
				at, err := exec.LookPath(name)
				must(t, err)
				must(t, os.Symlink(at, filepath.Join(bin, name)))
			}
		}
		t.Setenv("PATH", bin)
		if _, err := git.Status(t.Context(), h, path(dir)); !errors.Is(err, git.ErrMissing) {
			t.Errorf("got %v, want a missing git", err)
		}
	})
	files := memfs.New()
	if _, err := git.Status(t.Context(), git.Over(files), memfs.HomeDir); !errors.Is(err, git.ErrMissing) {
		t.Errorf("a host without programs gives %v", err)
	}
	files.Lacks = map[fsys.Capability]bool{fsys.CanRun: true}
	if _, err := git.Status(t.Context(), git.Over(files), memfs.HomeDir); !errors.Is(err, fsys.ErrUnsupported) || errors.Is(err, git.ErrMissing) {
		t.Errorf("a way without commands gives %v", err)
	}
}
