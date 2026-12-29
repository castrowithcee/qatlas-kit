package git_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/git"
)

// changes fills a repository with every kind of change.
func changes(t *testing.T) string {
	t.Helper()
	root := newRepo(t)
	putAll(t, root, map[string]string{"both": "1\n", "changed": "1\n", "gone": "1\n", "typed": "1\n", "x.go": "1\n",
		"moved": "a long enough text\nto be found again\n", "bin": "\x00\x01", "unstaged gone": "1\n"})
	commit(t, root, "second")
	putAll(t, root, map[string]string{"both": "2\n", "bin": "\x00\x02"})
	gitIn(t, root, "add", "both", "bin")
	gitIn(t, root, "mv", "moved", "to")
	gitIn(t, root, "rm", "-q", "gone")
	putAll(t, root, map[string]string{"both": "3\n", "changed": "2\n", "x.go": "2\n"})
	for _, name := range []string{"unstaged gone", "typed"} {
		must(t, os.Remove(filepath.Join(root, name)))
	}
	if !onWindows { // where not everyone may make a link
		must(t, os.Symlink("both", filepath.Join(root, "typed")))
	}
	for _, name := range oddNames() {
		put(t, root, name, "1\n")
	}
	return root
}

// TestStagingAgreesWithGit stages and unstages each change alone in one repository and with git in a copy of it.
func TestStagingAgreesWithGit(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root := changes(t)
		twin := filepath.Join(tempDir(t), "twin")
		must(t, os.CopyFS(twin, os.DirFS(root)))
		if !onWindows {
			// A link is not copied as one by every version.
			_ = os.Remove(filepath.Join(twin, "typed"))
			must(t, os.Symlink("both", filepath.Join(twin, "typed")))
		}
		same := func(about string) {
			t.Helper()
			if a, b := gitIn(t, root, "ls-files", "--stage", "-z"), gitIn(t, twin, "ls-files", "--stage", "-z"); a != b {
				t.Errorf("%s: the index is %q, with git %q", about, a, b)
			}
		}
		var open []git.Change
		for _, c := range status(t, h, root).Changes {
			if c.Open() {
				open = append(open, c)
			}
		}
		// One change at a time only where starting git is cheap.
		steps := len(open)
		if onWindows {
			steps = 3
		}
		for _, c := range open[:steps] {
			must(t, git.Stage(t.Context(), h, path(root), []git.Change{c}))
			gitIn(t, twin, "--literal-pathspecs", "add", "-A", "--", c.Path)
			same("after staging " + c.Path)
		}
		for _, c := range open[steps:] {
			gitIn(t, twin, "--literal-pathspecs", "add", "-A", "--", c.Path)
		}
		must(t, git.Stage(t.Context(), h, path(root), open[steps:]))
		same("after staging the rest")
		w := status(t, h, root)
		if slices.ContainsFunc(w.Changes, git.Change.Open) {
			t.Errorf("something is left: %+v", w.Changes)
		}
		for i, c := range w.Changes {
			if i >= steps {
				break
			}
			must(t, git.Unstage(t.Context(), h, path(root), []git.Change{c}))
			paths := []string{c.Path}
			if c.From != "" {
				paths = append(paths, c.From)
			}
			gitIn(t, twin, append([]string{"--literal-pathspecs", "reset", "-q", "--"}, paths...)...)
			same("after unstaging " + c.Path)
		}
		must(t, git.Unstage(t.Context(), h, path(root), w.Changes[steps:]))
		if w := status(t, h, root); slices.ContainsFunc(w.Changes, git.Change.Staged) {
			t.Errorf("something is staged: %+v", w.Changes)
		}
	})
}

// TestStageManyPaths takes more paths than one command does, also before the first commit.
func TestStageManyPaths(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root := emptyRepo(t)
		for i := range 200 {
			put(t, root, strings.Repeat("n", 100)+"/"+strings.Repeat("x", i%10)+string(rune('a'+i%26))+strings.Repeat("y", i/26), "1")
		}
		changes := status(t, h, root).Changes
		if len(changes) != 200 {
			t.Fatalf("%d changes", len(changes))
		}
		must(t, git.Stage(t.Context(), h, path(root), changes))
		must(t, git.Unstage(t.Context(), h, path(root), changes))
		if now := status(t, h, root).Changes; !slices.Equal(now, changes) {
			t.Errorf("%d changes are left", len(now))
		}
	})
}

func content(t *testing.T, root, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(root, name))
	must(t, err)
	return string(text)
}

func TestDiscard(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root := changes(t)
		bin := tempDir(t)
		var trashed []string
		trash := func(_ context.Context, name string) error {
			at := fsys.Native("", name)
			trashed = append(trashed, filepath.Base(at))
			return os.Rename(at, filepath.Join(bin, filepath.Base(at)))
		}
		names, want := []string{"both", "typed", "unstaged gone", "[glob].go"}, []string{"both", "typed", "[glob].go"}
		if onWindows {
			want = []string{"both", "[glob].go"} // no link was made there, so "typed" is a deletion
		} else {
			names, want = append(names, "*.go"), append(want, "*.go")
		}
		w := status(t, h, root)
		for _, name := range names {
			if err := git.Discard(t.Context(), h, path(root), find(t, w, name), trash); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		if !slices.Equal(trashed, want) || content(t, bin, "both") != "3\n" {
			t.Errorf("the trash holds %q, want %q", trashed, want)
		}
		// What is staged stays, and only that file is put back.
		if content(t, root, "both") != "2\n" || content(t, root, "unstaged gone") != "1\n" || content(t, root, "x.go") != "2\n" {
			t.Error("the working tree is wrong")
		}
		if c := find(t, status(t, h, root), "both"); c.Index != git.Modified || c.Open() {
			t.Errorf("got %+v", c)
		}
		full := errors.New("full")
		err := git.Discard(t.Context(), h, path(root), find(t, w, "changed"), func(context.Context, string) error { return full })
		if !errors.Is(err, full) || content(t, root, "changed") != "2\n" {
			t.Errorf("a change is gone that the trash did not take: %v", err)
		}
	})
}

// TestDiscardDeletesNothingInTheWay discards where git would make way for the file.
func TestDiscardDeletesNothingInTheWay(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root := newRepo(t)
		putAll(t, root, map[string]string{"dir/file": "1", "file": "1"})
		commit(t, root, "second")
		for _, name := range []string{"dir", "file"} {
			must(t, os.RemoveAll(filepath.Join(root, name)))
		}
		putAll(t, root, map[string]string{"dir": "mine", "file/mine": "mine"})
		w := status(t, h, root)
		for _, name := range []string{"dir/file", "file"} {
			if err := git.Discard(t.Context(), h, path(root), find(t, w, name), nil); !errors.Is(err, git.ErrBlocked) {
				t.Errorf("%s: got %v", name, err)
			}
		}
		for _, name := range []string{"dir", "file/mine"} {
			if got := content(t, root, name); got != "mine" {
				t.Errorf("%s: %q", name, got)
			}
		}
		if err := git.Discard(t.Context(), h, path(root), git.Change{Path: "x", Unmerged: true}, nil); !errors.Is(err, git.ErrKeeps) {
			t.Errorf("a conflict gives %v", err)
		}
	})
}

// hook writes a hook of the repository.
func hook(t *testing.T, root, name, body string) {
	t.Helper()
	script(t, filepath.Join(root, ".git", "hooks"), name, body)
}

func TestCommit(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root := newRepo(t)
		marks := tempDir(t)
		var said bytes.Buffer
		commitWith := func(do func(context.Context, git.Host, string, string, *bytes.Buffer) error, message string) error {
			said.Reset()
			return do(t.Context(), h, path(root), message, &said)
		}
		plain := func(ctx context.Context, h git.Host, root, message string, said *bytes.Buffer) error {
			_, err := git.Commit(ctx, h, root, message, said)
			return err
		}
		amend := func(ctx context.Context, h git.Host, root, message string, said *bytes.Buffer) error {
			_, err := git.Amend(ctx, h, root, message, said)
			return err
		}
		hook(t, root, "post-index-change", `touch "`+filepath.ToSlash(marks)+`/index"`)
		put(t, root, "a", "1")
		must(t, git.Stage(t.Context(), h, path(root), status(t, h, root).Changes))
		if got := marked(t, marks); len(got) != 0 {
			t.Errorf("staging ran %q", got)
		}
		// The paths of a hook are patterns as in a shell.
		hook(t, root, "pre-commit", "echo checked; git diff --cached --name-only -- '*'")
		if err := commitWith(plain, "one\n\n# not a comment\nbody"); err != nil || !strings.Contains(said.String(), "checked\na\n") {
			t.Errorf("got %q, %v", said.String(), err)
		}
		if text := gitIn(t, root, "log", "-1", "--format=%B"); text != "one\n\n# not a comment\nbody\n\n" {
			t.Errorf("the message is %q", text)
		}
		hook(t, root, "pre-commit", "echo 'no such luck at https://me:hidden@example.invalid/x?token=sesame'; exit 1")
		put(t, root, "a", "2")
		gitIn(t, root, "add", "a")
		err := commitWith(plain, "two")
		if err == nil || !strings.Contains(err.Error(), "no such luck") || !strings.Contains(said.String(), "no such luck") {
			t.Errorf("got %q, %v", said.String(), err)
		}
		for _, text := range []string{said.String(), err.Error()} {
			if strings.Contains(text, "hidden") || strings.Contains(text, "sesame") {
				t.Errorf("a secret shows in %q", text)
			}
		}
		if !find(t, status(t, h, root), "a").Staged() {
			t.Error("the refused commit took the change")
		}
		hook(t, root, "pre-commit", "exit 0")
		must(t, commitWith(amend, "better"))
		if text := gitIn(t, root, "log", "--format=%s"); text != "better\nfirst\n" {
			t.Errorf("the commits are %q", text)
		}
		put(t, root, "a", "3")
		gitIn(t, root, "add", "a")
		empty := filepath.Join(tempDir(t), "none")
		must(t, os.WriteFile(empty, nil, 0o600))
		t.Setenv("GIT_CONFIG_GLOBAL", empty)
		gitIn(t, root, "config", "user.useConfigOnly", "true")
		if err := commitWith(plain, "three"); err == nil || !strings.Contains(err.Error(), "user.email") {
			t.Errorf("without an identity: %v", err)
		}
	})
}

// TestNamesOfChanges stages, commits and discards the files with the odd names.
func TestNamesOfChanges(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root := newRepo(t)
		for _, name := range oddNames() {
			put(t, root, name, "1\n")
		}
		must(t, git.Stage(t.Context(), h, path(root), status(t, h, root).Changes))
		_, err := git.Commit(t.Context(), h, path(root), "odd ü\n", nil)
		must(t, err)
		if w := status(t, h, root); len(w.Changes) != 0 {
			t.Errorf("left: %+v", w.Changes)
		}
		if last, err := git.LastCommit(t.Context(), h, path(root)); err != nil || last.Message != "odd ü" {
			t.Errorf("the last commit is %+v, %v", last, err)
		}
		for _, name := range oddNames() {
			put(t, root, name, "2\n")
		}
		for _, c := range status(t, h, root).Changes {
			must(t, git.Discard(t.Context(), h, path(root), c, func(context.Context, string) error { return nil }))
		}
		if w := status(t, h, root); len(w.Changes) != 0 {
			t.Errorf("not discarded: %+v", w.Changes)
		}
	})
}

// TestCommitEndsAMerge also keeps a conflict and a submodule from Discard.
func TestCommitEndsAMerge(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root := messy(t)
		c := find(t, status(t, h, root), "both")
		if err := git.Discard(t.Context(), h, path(root), c, nil); !c.Unmerged || !errors.Is(err, git.ErrKeeps) {
			t.Errorf("got %+v, %v", c, err)
		}
		put(t, root, "both", "4\n")
		must(t, git.Stage(t.Context(), h, path(root), []git.Change{c}))
		_, err := git.Commit(t.Context(), h, path(root), "merged", nil)
		must(t, err)
		if parents := strings.Fields(gitIn(t, root, "log", "-1", "--format=%P")); len(parents) != 2 {
			t.Errorf("the merge has the parents %q", parents)
		}
	})
}
