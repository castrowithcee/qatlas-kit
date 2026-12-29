package git_test

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/git"
)

func TestChangeWithHeldOutputRunsOnce(t *testing.T) {
	for name, c := range map[string]struct {
		// before are the reading runs that come first.
		before int
		verb   string
		call   func(ctx context.Context, h git.Host, dir string) error
	}{
		"stage": {1, " add ", func(ctx context.Context, h git.Host, dir string) error {
			return git.Stage(ctx, h, dir, []git.Change{{Path: "a.txt", Tree: git.Modified}})
		}},
		"commit": {0, " commit ", func(ctx context.Context, h git.Host, dir string) error {
			said, err := git.Commit(ctx, h, dir, "message", nil)
			if err == nil && said != "origin\n" {
				t.Errorf("git said %q", said)
			}
			return err
		}},
		"fetch": {1, " fetch ", func(ctx context.Context, h git.Host, dir string) error {
			return git.Fetch(ctx, h, dir, git.Report{})
		}},
	} {
		t.Run(name, func(t *testing.T) {
			eachHost(t, func(t *testing.T, h git.Host) {
				tellsHeld(t)
				git.ShortDelay(h, 300*time.Millisecond)
				dir := fakeGit(t, []string{"1", "2"}[c.before], "origin\n", "origin\n", "origin\n")
				t.Setenv("GIT_SSH_COMMAND", "ssh") // spares a reading call of its own
				must(t, c.call(t.Context(), h, path(dir)))
				if runs := readRuns(dir); len(runs) != c.before+1 || !strings.Contains(runs[c.before], c.verb) {
					t.Errorf("git ran as %q, want one%s", runs, c.verb)
				}
			})
		})
	}
}

// TestReadingAfterAChangeRunsNothing changes a repository with hooks, of which only the commit runs them, and reads it.
func TestReadingAfterAChangeRunsNothing(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root := newRepo(t)
		marks := tempDir(t)
		for _, name := range hooks {
			hook(t, root, name, `touch "`+filepath.ToSlash(marks)+`/`+name+`"`)
		}
		gitIn(t, root, "config", "core.fsmonitor", script(t, tempDir(t), "monitor", `touch "`+filepath.ToSlash(marks)+`/monitor"; false`))
		at, ctx := path(root), t.Context()
		put(t, root, "a.txt", "two\n")
		changed := status(t, h, root).Changes
		must(t, git.Stage(ctx, h, at, changed))
		must(t, git.Unstage(ctx, h, at, status(t, h, root).Changes))
		must(t, git.Discard(ctx, h, at, changed[0], func(context.Context, string) error { return nil }))
		if got := marked(t, marks); len(got) != 0 {
			t.Errorf("changing the index and the tree ran %q", got)
		}
		put(t, root, "a.txt", "three\n")
		must(t, git.Stage(ctx, h, at, status(t, h, root).Changes))
		_, err := git.Commit(ctx, h, at, "second", nil)
		must(t, err)
		if got := marked(t, marks); !slices.Contains(got, "pre-commit") || slices.Contains(got, "monitor") {
			t.Errorf("the commit ran %q", got)
		}
		clearMarks(t, marks)
		put(t, root, "a.txt", "four\n")
		c := find(t, status(t, h, root), "a.txt")
		diffOf(t, h, root, c, false)
		log(t, h, root, "", "", 0, 10)
		branches(t, h, root)
		if got := marked(t, marks); len(got) != 0 {
			t.Errorf("reading ran %q", got)
		}
	})
}
