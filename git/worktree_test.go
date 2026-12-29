package git_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/git"
)

// linked adds a working tree for the new branch topic and returns its path.
func linked(t *testing.T, h git.Host, root string) string {
	t.Helper()
	side := filepath.Join(tempDir(t), "side tree")
	must(t, git.AddWorktree(t.Context(), h, path(root), path(side), "topic", "", true))
	return side
}

func worktrees(t *testing.T, h git.Host, root string) []git.Worktree {
	t.Helper()
	list, err := git.Worktrees(t.Context(), h, path(root))
	must(t, err)
	return list
}

func TestWorktrees(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root := newRepo(t)
		ctx, at := t.Context(), path(root)
		// Adding runs the hooks of the repository, the rest does not.
		ran := filepath.Join(tempDir(t), "ran")
		script(t, filepath.Join(root, ".git", "hooks"), "post-checkout", `echo x >>"`+filepath.ToSlash(ran)+`"`)
		side := linked(t, h, root)
		if _, err := os.Stat(ran); err != nil {
			t.Errorf("no hook ran: %v", err)
		}
		must(t, os.Remove(ran))
		list := worktrees(t, h, side)
		if len(list) != 2 || !list[0].Main || list[0].Branch != "main" || list[1].Main || list[1].Branch != "topic" ||
			list[1].Head == "" || !git.SamePath(ctx, h, list[1].Path, path(side)) {
			t.Fatalf("got %+v", list)
		}
		// A branch another working tree has is refused, and so are names that pass for an option and a relative path.
		other := path(filepath.Join(tempDir(t), "other"))
		for name, err := range map[string]error{
			"a branch in use":  git.AddWorktree(ctx, h, at, other, "topic", "", false),
			"an option branch": git.AddWorktree(ctx, h, at, other, "--detach", "", true),
			"an option base":   git.AddWorktree(ctx, h, at, other, "from", "--detach", true),
		} {
			if err == nil {
				t.Errorf("%s was taken", name)
			}
		}
		if err := git.AddWorktree(ctx, h, at, "rel", "from", "", true); !errors.Is(err, fsys.ErrInvalid) {
			t.Errorf("a relative path: %v", err)
		}

		// Open changes stop the removal, also an untracked file that the configuration hides.
		gitIn(t, root, "config", "status.showUntrackedFiles", "no")
		for _, name := range []string{"new.txt", "a.txt"} {
			put(t, side, name, "changed\n")
			if err := git.RemoveWorktree(ctx, h, at, path(side), false); err == nil {
				t.Fatalf("removed a working tree with a changed %s", name)
			}
			if !exists(side, ".git") || !exists(side, name) {
				t.Fatal("the working tree was touched")
			}
			if name == "new.txt" {
				must(t, os.Remove(filepath.Join(side, name)))
			}
		}
		// The main working tree stays, asked from either side.
		for _, force := range []bool{false, true} {
			for _, from := range []string{root, side} {
				if err := git.RemoveWorktree(ctx, h, path(from), at, force); !errors.Is(err, git.ErrMainWorktree) {
					t.Errorf("from %s, force %v: %v", from, force, err)
				}
			}
		}
		if err := git.RemoveWorktree(ctx, h, at, path(tempDir(t)), true); err == nil {
			t.Error("removed a folder that is no working tree")
		}
		must(t, git.RemoveWorktree(ctx, h, at, path(side), true))
		if _, err := os.Stat(side); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("still there: %v", err)
		}
		if _, err := os.Stat(ran); err == nil {
			t.Error("removing ran a hook")
		}
		// The branch stayed, and a clean tree goes without force.
		again := filepath.Join(tempDir(t), "again")
		must(t, git.AddWorktree(ctx, h, at, path(again), "topic", "", false))
		must(t, git.RemoveWorktree(ctx, h, at, path(again), false))
		if list := worktrees(t, h, root); len(list) != 1 {
			t.Errorf("got %+v", list)
		}
	})
}

// TestLinked sorts working trees to their repository, whether the root is the main one or a linked one, and keeps a
// submodule apart.
func TestLinked(t *testing.T) {
	root := newRepo(t)
	side := linked(t, git.Local(git.LocalOptions{}), root)
	lib := filepath.Join(tempDir(t), "lib")
	gitIn(t, root, "clone", "-q", root, lib)
	gitIn(t, root, "-c", "protocol.file.allow=always", "submodule", "add", "-q", lib, "lib")
	eachHost(t, func(t *testing.T, h git.Host) {
		at, module := path(root), path(filepath.Join(root, "lib"))
		got, err := git.Linked(t.Context(), h, []string{at, module, path(side)})
		must(t, err)
		if len(got) != 2 || len(got[at]) != 1 || !git.SamePath(t.Context(), h, got[at][0].Path, path(side)) || len(got[module]) != 0 {
			t.Fatalf("got %+v", got)
		}
		// Without the main root among the roots, the linked one still belongs to its repository.
		got, err = git.Linked(t.Context(), h, []string{path(side)})
		must(t, err)
		if len(got) != 1 {
			t.Fatalf("got %+v", got)
		}
		for key, list := range got {
			if !git.SamePath(t.Context(), h, key, at) || len(list) != 1 {
				t.Errorf("got %s: %+v", key, list)
			}
		}
	})
}
