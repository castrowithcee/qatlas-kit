package git_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/git"
)

func exists(root, name string) bool {
	_, err := os.Stat(filepath.Join(root, name))
	return err == nil
}

func TestStash(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root := newRepo(t)
		ctx, at := t.Context(), path(root)
		stashes := func(want int) []git.Stash {
			t.Helper()
			list, err := git.Stashes(ctx, h, at)
			must(t, err)
			if len(list) != want {
				t.Fatalf("the stash is %+v, want %d entries", list, want)
			}
			return list
		}
		putAll(t, root, map[string]string{"a.txt": "changed\n", "new.txt": "new\n"})
		must(t, git.StashPush(ctx, h, at, "-my work", false))
		// Tracked changes go, an untracked file stays unless asked for.
		if !exists(root, "new.txt") || gitIn(t, root, "status", "--porcelain", "--untracked-files=no") != "" {
			t.Error("the stash took the wrong things")
		}
		must(t, git.StashPush(ctx, h, at, "", true))
		if exists(root, "new.txt") {
			t.Error("the untracked file stayed")
		}
		list := stashes(2)
		if list[0].Ref != "stash@{0}" || list[1].Message != "On main: -my work" || list[1].When.IsZero() {
			t.Fatalf("got %+v", list)
		}
		must(t, git.StashApply(ctx, h, at, "stash@{0}"))
		if !exists(root, "new.txt") {
			t.Error("apply left the file out")
		}
		stashes(2)
		must(t, os.Remove(filepath.Join(root, "new.txt")))
		// A change in the way is kept, and so is the entry.
		put(t, root, "a.txt", "in the way\n")
		if err := git.StashPop(ctx, h, at, "stash@{1}"); err == nil {
			t.Error("pop overwrote a change")
		}
		stashes(2)
		gitIn(t, root, "checkout", "--", "a.txt")
		must(t, git.StashPop(ctx, h, at, "stash@{1}"))
		if data, err := os.ReadFile(filepath.Join(root, "a.txt")); err != nil || string(data) != "changed\n" {
			t.Errorf("got %q, %v", data, err)
		}
		must(t, git.StashDrop(ctx, h, at, "stash@{0}"))
		stashes(0)
	})
}

// TestStashRefs takes nothing but the name of an entry, so that no option or revision gets through.
func TestStashRefs(t *testing.T) {
	root := path(newRepo(t))
	h := git.Local(git.LocalOptions{})
	for _, ref := range []string{"", "--all", "-q", "HEAD", "main", "stash@{0}x", "stash@{-1}", "stash@{now}", "stash@{0}\n"} {
		for _, use := range []func() error{
			func() error { return git.StashApply(t.Context(), h, root, ref) },
			func() error { return git.StashPop(t.Context(), h, root, ref) },
			func() error { return git.StashDrop(t.Context(), h, root, ref) },
		} {
			if err := use(); err == nil || !strings.Contains(err.Error(), "not supported") {
				t.Errorf("%q: got %v", ref, err)
			}
		}
	}
}
