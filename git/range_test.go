package git_test

import (
	"errors"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/git"
)

// diverged makes main and topic that split after "first", orphan that shares nothing with them, a tag and a branch
// whose name begins with "-".
func diverged(t *testing.T) string {
	t.Helper()
	root := emptyRepo(t)
	putAll(t, root, map[string]string{"old": "a text that is long enough\nto be found again\n", "same": "1\n"})
	commit(t, root, "first")
	gitIn(t, root, "tag", "-a", "-m", "v1", "v1")
	gitIn(t, root, "checkout", "-qb", "topic")
	gitIn(t, root, "mv", "old", "new")
	put(t, root, "blob", "a\x00b")
	commit(t, root, "topic work")
	gitIn(t, root, "checkout", "-q", "main")
	put(t, root, "main only", "2\n")
	commit(t, root, "main work")
	gitIn(t, root, "update-ref", "refs/heads/-odd", "refs/heads/topic")
	gitIn(t, root, "checkout", "-q", "--orphan", "orphan")
	gitIn(t, root, "commit", "-qm", "alone", "--allow-empty")
	gitIn(t, root, "checkout", "-q", "main")
	return root
}

func resolve(t *testing.T, h git.Host, root, name string) string {
	t.Helper()
	id, err := git.Resolve(t.Context(), h, path(root), name)
	must(t, err)
	return id
}

func touched(t *testing.T, h git.Host, root, id, parent string) string {
	t.Helper()
	all, err := git.Touched(t.Context(), h, path(root), id, parent)
	must(t, err)
	var got []string
	for _, c := range all {
		text := string(rune(c.Index)) + " " + c.Path
		if c.From != "" {
			text += " from " + c.From
		}
		got = append(got, text)
	}
	return strings.Join(got, ", ")
}

func TestCompareTwoCommits(t *testing.T) {
	root := diverged(t)
	eachHost(t, func(t *testing.T, h git.Host) {
		ctx, at := t.Context(), path(root)
		main := resolve(t, h, root, git.Branch{Name: "main"}.Ref())
		topic := resolve(t, h, root, git.Branch{Name: "topic"}.Ref())
		first := resolve(t, h, root, "refs/tags/v1")
		if odd := resolve(t, h, root, git.Branch{Name: "-odd"}.Ref()); odd != topic {
			t.Errorf("the branch with a dash is %q", odd)
		}
		for _, name := range []string{"-odd", "--output=x", "refs/heads/gone", "no such name",
			git.Branch{Name: "origin/gone", Remote: true}.Ref()} {
			if _, err := git.Resolve(ctx, h, at, name); err == nil {
				t.Errorf("%q resolved", name)
			}
		}
		// The whole difference, and only what topic did since the two split.
		if got, want := touched(t, h, root, topic, main), "A blob, D main only, R new from old"; got != want {
			t.Errorf("all: got %q, want %q", got, want)
		}
		base, err := git.MergeBase(ctx, h, at, main, topic)
		if base != first || err != nil {
			t.Errorf("the base is %q, %v, want %q", base, err, first)
		}
		if got, want := touched(t, h, root, topic, base), "A blob, R new from old"; got != want {
			t.Errorf("since the base: got %q, want %q", got, want)
		}
		lines, err := git.CountLines(ctx, h, at, topic, main)
		if want := map[string]git.Lines{"main only": {Removed: 1}, "new": {}}; err != nil || !maps.Equal(lines, want) {
			t.Errorf("lines: %v, %v, want %v", lines, err, want)
		}
		if _, err := git.MergeBase(ctx, h, at, main, resolve(t, h, root, "orphan")); !errors.Is(err, git.ErrNoBase) {
			t.Errorf("without a common ancestor: %v", err)
		}
		if _, err := git.MergeBase(ctx, h, at, "--all", main); err == nil {
			t.Error("an option passed for a commit")
		}
	})
}

func TestShallowClone(t *testing.T) {
	root := diverged(t)
	gitIn(t, root, "checkout", "-q", "topic")
	put(t, root, "more", "3\n")
	commit(t, root, "more")
	outer := tempDir(t)
	gitIn(t, outer, "clone", "-q", "--depth=1", "--no-local", "--branch", "topic", "file://"+path(root), "shallow")
	copyOf := filepath.Join(outer, "shallow")
	gitIn(t, copyOf, "fetch", "-q", "--depth=1", "origin", "main")
	eachHost(t, func(t *testing.T, h git.Host) {
		main, topic := resolve(t, h, copyOf, "FETCH_HEAD"), resolve(t, h, copyOf, "HEAD")
		if _, err := git.MergeBase(t.Context(), h, path(copyOf), main, topic); !errors.Is(err, git.ErrShallow) {
			t.Errorf("got %v", err)
		}
		if b := blame(t, h, copyOf, "", "new", 9); !b.Shallow || len(b.Lines) == 0 || !b.Lines[0].Commit.Boundary {
			t.Errorf("blame: %+v", b)
		}
	})
}
