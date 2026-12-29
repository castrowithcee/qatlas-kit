package git_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-kit/git"
)

// TestChangesWithOnlyGitOnWindows leaves only the folder with git in the PATH, as the installer of Git for Windows does.
func TestChangesWithOnlyGitOnWindows(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root := newRepo(t)
		at := filepath.Join(os.Getenv("ProgramFiles"), "Git", "cmd")
		if _, err := os.Stat(filepath.Join(at, "git.exe")); err != nil {
			t.Skip("Git for Windows is somewhere else")
		}
		put(t, root, "it's $x [a] ü.txt", "1\n")
		t.Setenv("PATH", at)
		must(t, git.Stage(t.Context(), h, path(root), status(t, h, root).Changes))
		_, err := git.Commit(t.Context(), h, path(root), "zweiter ü\n", nil)
		must(t, err)
		if w := status(t, h, root); len(w.Changes) != 0 {
			t.Errorf("left are %+v", w.Changes)
		}
	})
}
