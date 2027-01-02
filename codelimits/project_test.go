package codelimits_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-kit/codelimits"
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/git"
)

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=a", "-c", "user.email=a@example.invalid"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

// folder is a temporary folder as ProjectRoot writes paths.
func folder(t *testing.T) (system, written string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	return dir, fsys.ParsePath(dir)
}

func TestWorktreesShareTheProjectOfTheMainFolder(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir, written := folder(t)
	main := filepath.Join(dir, "shop")
	must(t, os.MkdirAll(filepath.Join(main, "sub"), 0o755))
	gitIn(t, main, "init", "-q")
	gitIn(t, main, "commit", "-q", "--allow-empty", "-m", "start")
	gitIn(t, main, "worktree", "add", "-q", filepath.Join(dir, "other"), "-b", "other")
	host := git.Local(git.LocalOptions{})
	for _, in := range []string{"shop", "shop/sub", "other"} {
		got, err := codelimits.ProjectRoot(ctx, host, written+"/"+in)
		must(t, err)
		if got != written+"/shop" {
			t.Errorf("%s: %s", in, got)
		}
	}
}

func TestFolderOutsideARepositoryIsItsOwnProject(t *testing.T) {
	_, written := folder(t)
	got, err := codelimits.ProjectRoot(ctx, git.Local(git.LocalOptions{}), written)
	must(t, err)
	if got != written {
		t.Errorf("%s, want %s", got, written)
	}
	if _, err := codelimits.ProjectRoot(ctx, git.Local(git.LocalOptions{}), written+"/none"); err == nil {
		t.Error("missing folder")
	}
}

func TestRefusedRepositoryIsNoProjectOfItsOwn(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir, written := folder(t)
	must(t, os.MkdirAll(filepath.Join(dir, ".git"), 0o755))
	must(t, os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("damaged"), 0o600))
	if got, err := codelimits.ProjectRoot(ctx, git.Local(git.LocalOptions{}), written); err == nil {
		t.Errorf("got %s", got)
	}
}
