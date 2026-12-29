package git_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/local"
	"github.com/castrowithcee/qatlas-kit/git"
)

const onWindows = runtime.GOOS == "windows"

// over reaches this device as if it were another one.
func over(t *testing.T) git.Host {
	t.Helper()
	files, err := local.New(local.Options{})
	must(t, err)
	return git.Over(files)
}

// eachHost runs check with both ways to start git.
func eachHost(t *testing.T, check func(t *testing.T, h git.Host)) {
	t.Helper()
	t.Run("local", func(t *testing.T) { check(t, git.Local(git.LocalOptions{})) })
	t.Run("over", func(t *testing.T) { check(t, over(t)) })
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// settings keep the tests from the configuration of whoever runs them, and git from work in the background.
const settings = `[user]
	name = Tester
	email = tester@example.invalid
[init]
	defaultBranch = main
[core]
	autocrlf = false
[commit]
	gpgSign = false
[gc]
	auto = 0
[maintenance]
	auto = false
`

// isolate gives git a home of its own and returns an empty folder.
func isolate(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(strings.ToUpper(name), "GIT_") {
			t.Setenv(name, "") // puts it back at the end
			must(t, os.Unsetenv(name))
		}
	}
	home := tempDir(t)
	put(t, home, "gitconfig", settings)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	return tempDir(t)
}

// tempDir is a new folder with the path git gives it, which has no links and no short names.
func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	return dir
}

// path is one of the system as the package takes it.
func path(name string) string { return fsys.ParsePath(name) }

// gitIn runs git in dir for the setup of a test and returns its output.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %q: %v\n%s", args, err, out)
	}
	return string(out)
}

// emptyRepo makes a repository on the branch main without a commit.
func emptyRepo(t *testing.T) string {
	t.Helper()
	dir := isolate(t)
	gitIn(t, dir, "init", "-q")
	return dir
}

// newRepo is emptyRepo with one commit.
func newRepo(t *testing.T) string {
	t.Helper()
	dir := emptyRepo(t)
	put(t, dir, "a.txt", "one\n")
	commit(t, dir, "first")
	return dir
}

func put(t *testing.T, dir, name, text string) {
	t.Helper()
	at := filepath.Join(dir, name)
	must(t, os.MkdirAll(filepath.Dir(at), 0o755))
	must(t, os.WriteFile(at, []byte(text), 0o644))
}

func putAll(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		put(t, dir, name, text)
	}
}

// commit stages everything and commits it.
func commit(t *testing.T, dir, message string) {
	t.Helper()
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", message)
}

// script writes an executable shell script and returns its path in the form git takes on every system.
func script(t *testing.T, dir, name, body string) string {
	t.Helper()
	at := filepath.Join(dir, name)
	must(t, os.MkdirAll(filepath.Dir(at), 0o755))
	must(t, os.WriteFile(at, []byte("#!/bin/sh\n"+body+"\n"), 0o755))
	return filepath.ToSlash(at)
}

func status(t *testing.T, h git.Host, root string) git.Work {
	t.Helper()
	w, err := git.Status(t.Context(), h, path(root))
	must(t, err)
	return w
}

func find(t *testing.T, w git.Work, name string) git.Change {
	t.Helper()
	for _, c := range w.Changes {
		if c.Path == name {
			return c
		}
	}
	t.Fatalf("%q is no change: %+v", name, w.Changes)
	return git.Change{}
}

// oddNames are names git would quote or take for something else, as far as the system allows them.
func oddNames() []string {
	names := []string{"-dash", "[glob].go", "sub dir/ü", "größe ä & b's.txt", "$HOME"}
	if !onWindows {
		names = append(names, "new one\n\"ü", "*.go", ":(top)x", "a\\b")
	}
	return names
}
