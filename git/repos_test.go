package git_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/git"
)

func TestRepos(t *testing.T) {
	root := tempDir(t)
	// A folder .git needs a HEAD, and a file .git, as a linked worktree has, counts as it is.
	for _, dir := range []string{"", "one", "group/two", ".hidden/three", "node_modules/four", "a/b/c", "a/b/c/d"} {
		put(t, root, filepath.Join(dir, ".git", "HEAD"), "")
	}
	putAll(t, root, map[string]string{"linked/.git": "gitdir: elsewhere\n", "plain/file": "", "broken/.git/config": ""})
	want := []string{"", "a/b/c", "group/two", "linked", "one"}
	if !onWindows {
		must(t, os.Symlink(filepath.Join(root, "one"), filepath.Join(root, "link")))
		must(t, os.MkdirAll(filepath.Join(root, "borrowed"), 0o700))
		must(t, os.Symlink(filepath.Join(root, "one", ".git"), filepath.Join(root, "borrowed", ".git")))
	}
	eachHost(t, func(t *testing.T, h git.Host) {
		got, err := git.Repos(t.Context(), h, path(root))
		must(t, err)
		for i := range got {
			got[i] = strings.TrimPrefix(strings.TrimPrefix(got[i], path(root)), "/")
		}
		if got = slices.DeleteFunc(got, func(rel string) bool { return rel == "borrowed" }); !slices.Equal(got, want) {
			t.Errorf("repos = %q, want %q", got, want)
		}
		for _, rel := range want {
			if at, ok := git.Repo(t.Context(), h, path(root), rel); !ok || strings.TrimPrefix(at, path(root)) != strings.TrimSuffix("/"+rel, "/") {
				t.Errorf("%q is at %q, %t", rel, at, ok)
			}
		}
		for _, rel := range []string{"plain", "broken", "none", "link", "borrowed", ".hidden/three", "node_modules/four", "a/b/c/d", "..", "one/..", "one/",
			"/one", "./one", "group//two", `group\two`, "one\x00"} {
			if at, ok := git.Repo(t.Context(), h, path(root), rel); ok {
				t.Errorf("%q is at %q", rel, at)
			}
		}
		ctx, stop := context.WithCancel(t.Context())
		stop()
		if _, err := git.Repos(ctx, h, path(root)); !errors.Is(err, context.Canceled) {
			t.Errorf("got %v after the end of the context", err)
		}
	})
}
