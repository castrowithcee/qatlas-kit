package git_test

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/git"
)

func blame(t *testing.T, h git.Host, root, rev, name string, lines int) git.Blamed {
	t.Helper()
	b, err := git.Blame(t.Context(), h, path(root), rev, name, lines)
	must(t, err)
	return b
}

// TestBlame reads a file that was renamed and changed and has a line that is not committed.
func TestBlame(t *testing.T) {
	root := emptyRepo(t)
	name := "new ü.txt"
	if !onWindows {
		name = "new\tü.txt" // git quotes such a name
	}
	put(t, root, "old name.txt", "one\ntwo\nthree\n")
	commit(t, root, "first")
	gitIn(t, root, "mv", "old name.txt", name)
	put(t, root, name, "one\nTWO\nthree\nfour\n")
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "-c", "user.name=Es\x1b[31mc", "commit", "-qm", "second: rename and edit")
	put(t, root, name, "one\nTWO\nthree\nfour\nfive")
	put(t, root, "untracked", "1\n")
	ids := strings.Fields(gitIn(t, root, "rev-parse", "HEAD~1", "HEAD"))
	first, second := ids[0], ids[1]
	eachHost(t, func(t *testing.T, h git.Host) {
		ctx, at := t.Context(), path(root)
		b := blame(t, h, root, "", name, 99)
		var got, texts []string
		for _, l := range b.Lines {
			got, texts = append(got, l.Commit.ID), append(texts, l.Text)
		}
		if want := []string{first, second, first, second, strings.Repeat("0", 40)}; !slices.Equal(got, want) ||
			strings.Join(texts, "|") != "one|TWO|three|four|five" || b.Shallow {
			t.Fatalf("got %v %q %v", got, texts, b.Shallow)
		}
		c := b.Lines[1].Commit
		if c.Author != "Es\x1b[31mc" || c.Summary != "second: rename and edit" || c.File != name || c.Previous != first ||
			c.PreviousFile != "old name.txt" || c.When.IsZero() || c.Uncommitted() || !b.Lines[4].Commit.Uncommitted() {
			t.Errorf("the commit of a changed line: %+v", c)
		}
		if f := b.Lines[0].Commit; !f.Boundary || f.Previous != "" || f.File != "old name.txt" {
			t.Errorf("the first version: %+v", f)
		}
		// A step back reads the file as it was before the commit, under its old name.
		before := blame(t, h, root, c.Previous, c.PreviousFile, 2)
		if len(before.Lines) != 2 || before.Lines[1].Text != "two" || before.Lines[1].Commit.ID != first {
			t.Errorf("before the commit: %+v", before.Lines)
		}
		data, cut, err := git.Content(ctx, h, at, first, "old name.txt", 1<<20)
		if err != nil || cut || string(data) != "one\ntwo\nthree\n" {
			t.Errorf("content: %q, %v, %v", data, cut, err)
		}
		data, cut, err = git.Content(ctx, h, at, first, "old name.txt", 5)
		if err != nil || !cut || string(data) != "one\nt" {
			t.Errorf("a limit: %q, %v, %v", data, cut, err)
		}
		if _, _, err := git.Content(ctx, h, at, first, name, 10); !errors.Is(err, git.ErrNotTracked) {
			t.Errorf("a file that did not exist: %v", err)
		}
		if _, err := git.Blame(ctx, h, at, "", "untracked", 1); !errors.Is(err, git.ErrNotTracked) {
			t.Errorf("an untracked file: %v", err)
		}
		for _, rev := range []string{"HEAD", "-x", "main", strings.Repeat("a", 40)} {
			if _, err := git.Blame(ctx, h, at, rev, name, 1); err == nil {
				t.Errorf("the revision %q was taken", rev)
			}
		}
	})
}

func TestBlameNamesAndBytes(t *testing.T) {
	root := emptyRepo(t)
	eachHost(t, func(t *testing.T, h git.Host) {
		if _, err := git.Blame(t.Context(), h, path(root), "", "a", 1); !errors.Is(err, git.ErrNoCommit) {
			t.Errorf("without a commit: %v", err)
		}
	})
	putAll(t, root, map[string]string{"-n": "x\n", "[a]": "y\n", "raw": "a\r\n\xff\xfe\n"})
	commit(t, root, "odd names")
	eachHost(t, func(t *testing.T, h git.Host) {
		for name, want := range map[string]string{"-n": "x", "[a]": "y"} {
			if b := blame(t, h, root, "", name, 1); len(b.Lines) != 1 || b.Lines[0].Text != want {
				t.Errorf("%q: %+v", name, b.Lines)
			}
		}
		if b := blame(t, h, root, "", "raw", 9); len(b.Lines) != 2 || b.Lines[0].Text != "a\r" || b.Lines[1].Text != "\xff\xfe" {
			t.Errorf("raw: %+v", b.Lines)
		}
	})
}

// TestBlameIgnoresTheSettings has settings that would give a line to another commit and rename its author.
func TestBlameIgnoresTheSettings(t *testing.T) {
	root := newRepo(t)
	put(t, root, "a.txt", "two\n")
	commit(t, root, "second")
	second := strings.TrimSpace(gitIn(t, root, "rev-parse", "HEAD"))
	outer := tempDir(t)
	putAll(t, outer, map[string]string{"ignore": second + "\n", "map": "Mapped <mapped@example.invalid> <tester@example.invalid>\n"})
	gitIn(t, root, "config", "blame.ignoreRevsFile", filepath.ToSlash(filepath.Join(outer, "ignore")))
	gitIn(t, root, "config", "mailmap.file", filepath.ToSlash(filepath.Join(outer, "map")))
	if out := gitIn(t, root, "blame", "--porcelain", "a.txt"); !strings.Contains(out, "author Mapped") {
		t.Fatalf("control: the settings do nothing:\n%s", out)
	}
	eachHost(t, func(t *testing.T, h git.Host) {
		if c := blame(t, h, root, "", "a.txt", 1).Lines[0].Commit; c.ID != second || c.Author != "Tester" {
			t.Errorf("a setting changed the blame: %+v", c)
		}
	})
}
