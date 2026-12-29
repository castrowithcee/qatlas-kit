package git_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/git"
	"github.com/castrowithcee/qatlas-kit/internal/testwait"
	"github.com/castrowithcee/qatlas-kit/ptytest"
)

// shared makes a repository whose branch main follows the one of a bare repository far, and a clone other of that in
// which someone else works.
func shared(t *testing.T) (root, far, other string) {
	t.Helper()
	root = newRepo(t)
	beside := tempDir(t)
	far, other = filepath.Join(beside, "far"), filepath.Join(beside, "other")
	gitIn(t, beside, "clone", "-q", "--bare", root, far)
	gitIn(t, root, "remote", "add", "origin", far)
	gitIn(t, root, "fetch", "-q")
	gitIn(t, root, "branch", "-q", "--set-upstream-to=origin/main")
	gitIn(t, beside, "clone", "-q", far, other)
	return root, far, other
}

func commitFile(t *testing.T, root, name, text string) {
	t.Helper()
	put(t, root, name, text)
	commit(t, root, name+" "+strings.TrimSpace(text))
}

// push commits in other and pushes that.
func push(t *testing.T, other, name, text string) {
	t.Helper()
	commitFile(t, other, name, text)
	gitIn(t, other, "push", "-q")
}

func top(t *testing.T, root, at string) string {
	t.Helper()
	return strings.TrimSpace(gitIn(t, root, "log", "-1", "--format=%s", at))
}

func TestFetchAndPull(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root, _, other := shared(t)
		at := path(root)
		push(t, other, "file", "2\n")
		var heard []string
		must(t, git.Fetch(t.Context(), h, at, git.Report{Say: func(line string) { heard = append(heard, line) }}))
		if !strings.Contains(strings.Join(heard, "\n"), "origin/main") || top(t, root, "main") != "first" || top(t, root, "origin/main") != "file 2" {
			t.Errorf("git said %q", heard)
		}
		if err := git.Pull(t.Context(), h, at, "main", git.Report{}); err != nil || top(t, root, "main") != "file 2" {
			t.Errorf("main has %q, %v", top(t, root, "main"), err)
		}
		if err := git.Pull(t.Context(), h, at, "topic", git.Report{}); !errors.Is(err, git.ErrMoved) {
			t.Errorf("a branch that is not checked out gives %v", err)
		}
		gitIn(t, root, "checkout", "-q", "--track", "-b", "topic/one", "origin/main")
		if err := git.Pull(t.Context(), h, at, "topic", git.Report{}); !errors.Is(err, git.ErrMoved) {
			t.Errorf("the folder of the checked out branch gives %v", err)
		}
		gitIn(t, root, "checkout", "-q", "--no-track", "-b", "alone")
		if err := git.Pull(t.Context(), h, at, "alone", git.Report{}); !errors.Is(err, git.ErrNoUpstream) {
			t.Errorf("a branch that follows none gives %v", err)
		}
		gitIn(t, root, "remote", "remove", "origin")
		if err := git.Fetch(t.Context(), h, at, git.Report{}); !errors.Is(err, git.ErrNoRemote) {
			t.Errorf("no remote gives %v", err)
		}
	})
}

// TestPullOfTwoSides joins nothing without a setting, and as the setting says with one.
func TestPullOfTwoSides(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root, far, other := shared(t)
		at := path(root)
		push(t, other, "theirs", "1\n")
		commitFile(t, root, "mine", "1\n")
		before := gitIn(t, root, "rev-parse", "HEAD")
		err := git.Pull(t.Context(), h, at, "main", git.Report{})
		if after := gitIn(t, root, "rev-parse", "HEAD"); !errors.Is(err, git.ErrDiverged) || after != before || gitIn(t, root, "status", "--porcelain") != "" {
			t.Errorf("without a setting: %v", err)
		}
		must(t, os.Rename(far, far+"2"))
		if err := git.Pull(t.Context(), h, at, "main", git.Report{}); err == nil || errors.Is(err, git.ErrDiverged) {
			t.Errorf("a remote that is gone gives %v", err)
		}
		must(t, os.Rename(far+"2", far))
		gitIn(t, root, "config", "branch.main.rebase", "interactive")
		must(t, git.Pull(t.Context(), h, at, "main", git.Report{}))
		if got := gitIn(t, root, "log", "--format=%s"); got != "mine 1\ntheirs 1\nfirst\n" {
			t.Errorf("rebased: %q", got)
		}
		gitIn(t, root, "config", "--unset", "branch.main.rebase")
		gitIn(t, root, "config", "pull.rebase", "false")
		push(t, other, "theirs", "2\n")
		if err := git.Pull(t.Context(), h, at, "main", git.Report{}); err != nil || !strings.HasPrefix(top(t, root, "HEAD"), "Merge branch") {
			t.Errorf("merged: %q, %v", top(t, root, "HEAD"), err)
		}
	})
}

// TestPullNamesTheFiles keeps a change the remote has another one for.
func TestPullNamesTheFiles(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root, _, other := shared(t)
		push(t, other, "a.txt", "2\n")
		put(t, root, "a.txt", "mine\n")
		for _, rebase := range []string{"", "false", "true"} {
			if rebase != "" {
				gitIn(t, root, "config", "pull.rebase", rebase)
			}
			err := git.Pull(t.Context(), h, path(root), "main", git.Report{})
			if err == nil || !strings.Contains(err.Error(), "\n\ta.txt") {
				t.Errorf("pull.rebase %q: got %v", rebase, err)
			}
			if text := content(t, root, "a.txt"); text != "mine\n" {
				t.Errorf("the file holds %q", text)
			}
		}
	})
}

// TestPush is rejected where someone else was faster, and never forces, whatever the configuration says.
func TestPush(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root, far, other := shared(t)
		at := path(root)
		commitFile(t, root, "file", "2\n")
		if err := git.Push(t.Context(), h, at, "main", git.Report{}); err != nil || top(t, far, "main") != "file 2" {
			t.Fatalf("the remote has %q, %v", top(t, far, "main"), err)
		}
		gitIn(t, other, "pull", "-q")
		push(t, other, "file", "3\n")
		commitFile(t, root, "file", "4\n")
		gitIn(t, root, "config", "remote.origin.push", "+refs/heads/*:refs/heads/*")
		if err := git.Push(t.Context(), h, at, "main", git.Report{}); !errors.Is(err, git.ErrRejected) || top(t, far, "main") != "file 3" {
			t.Errorf("got %v", err)
		}
		gitIn(t, root, "config", "remote.origin.mirror", "true")
		if err := git.Push(t.Context(), h, at, "main", git.Report{}); err == nil {
			t.Error("a mirror was pushed")
		}
		if got := top(t, far, "main"); got != "file 3" {
			t.Errorf("the remote has %q", got)
		}
	})
}

func TestPushOfANewBranch(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root, _, other := shared(t)
		at := path(root)
		must(t, git.NewBranch(t.Context(), h, at, "topic/one"))
		must(t, git.Push(t.Context(), h, at, "topic/one", git.Report{}))
		if got := gitIn(t, root, "rev-parse", "--abbrev-ref", "@{upstream}"); got != "origin/topic/one\n" {
			t.Errorf("the branch follows %q", got)
		}
		gitIn(t, root, "checkout", "-qb", "two", "origin/main")
		if err := git.Push(t.Context(), h, at, "two", git.Report{}); !errors.Is(err, git.ErrOtherName) {
			t.Errorf("a branch that follows main gives %v", err)
		}
		gitIn(t, root, "remote", "add", "fork", other)
		gitIn(t, root, "config", "remote.pushDefault", "fork")
		must(t, git.Push(t.Context(), h, at, "two", git.Report{}))
		if got := gitIn(t, other, "branch", "--list", "two"); got != "  two\n" {
			t.Errorf("the fork has %q", got)
		}
		gitIn(t, root, "config", "--unset", "remote.pushDefault")
		gitIn(t, root, "remote", "rename", "origin", "up")
		gitIn(t, root, "checkout", "-q", "--no-track", "-b", "three")
		if err := git.Push(t.Context(), h, at, "three", git.Report{}); !errors.Is(err, git.ErrWhichRemote) {
			t.Errorf("two remotes give %v", err)
		}
	})
}

// TestHooksOfAPush lets a hook refuse a push, as in a shell. What it says of an address is masked.
func TestHooksOfAPush(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root, _, _ := shared(t)
		commitFile(t, root, "file", "2\n")
		hook(t, root, "pre-push", "echo 'not today https://me:hidden@example.invalid/x'; echo 'Sending https://me:hidden@example.invalid: 50% (1/2)' >&2; exit 1")
		var heard []string
		hear := func(line string) { heard = append(heard, line) }
		err := git.Push(t.Context(), h, path(root), "main", git.Report{Say: hear, Progress: func(line string, percent int) { hear(line + " " + strconv.Itoa(percent)) }})
		if err == nil || !strings.Contains(err.Error(), "not today") || errors.Is(err, git.ErrRejected) {
			t.Fatalf("got %v", err)
		}
		if all := strings.Join(heard, "\n") + err.Error(); strings.Contains(all, "hidden") || !strings.Contains(all, "(1/2) 50") {
			t.Errorf("git said %q", all)
		}
	})
}

// TestPushStops ends a push while the remote decides about it. The remote stays as it was, and nothing keeps running.
func TestPushStops(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root, far, _ := shared(t)
		commitFile(t, root, "file", "2\n")
		marks := tempDir(t)
		self, err := os.Executable()
		must(t, err)
		// This program writes its process into marks and waits there, see hold.
		script(t, filepath.Join(far, "hooks"), "pre-receive", fakeDir+"='"+filepath.ToSlash(marks)+"' "+fakeHold+"=1 exec '"+filepath.ToSlash(self)+"'")
		t.Cleanup(func() { put(t, marks, "release", "") })
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		ended := make(chan error, 1)
		go func() { ended <- git.Push(ctx, h, path(root), "main", git.Report{}) }()
		testwait.Until(t, 30*time.Second, "the hook of the remote", func() bool {
			held, _ := filepath.Glob(filepath.Join(marks, "held-*"))
			return len(held) > 0
		})
		stop()
		if err := <-ended; !errors.Is(err, context.Canceled) {
			t.Errorf("got %v", err)
		}
		gone(t, marks) // without its release
		if got := top(t, far, "main"); got != "first" {
			t.Errorf("the remote has %q", got)
		}
	})
}

// fakeSSH puts a program named ssh in the path that runs script. Windows has no sh for it there.
func fakeSSH(t *testing.T, body string) {
	t.Helper()
	if onWindows {
		t.Skip("a script as ssh needs a Unix shell")
	}
	bin := tempDir(t)
	script(t, bin, "ssh", body)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// TestNothingAsks wants a password nobody gave. Neither git nor a program for passwords may wait for one.
func TestNothingAsks(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root, _, _ := shared(t)
		at, home := path(root), tempDir(t)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
			w.WriteHeader(http.StatusUnauthorized)
		}))
		defer server.Close()
		proof := filepath.Join(home, "asked")
		ask := script(t, home, "ask", ": >'"+filepath.ToSlash(proof)+"'\nexec sleep 60")
		t.Setenv("GIT_ASKPASS", ask)
		t.Setenv("SSH_ASKPASS", ask)
		gitIn(t, root, "config", "core.askPass", ask)
		ctx, stop := context.WithTimeout(t.Context(), testwait.Scaled(40*time.Second))
		defer stop()
		gitIn(t, root, "remote", "set-url", "origin", server.URL+"/tool")
		for name, do := range map[string]func() error{
			"fetch": func() error { return git.Fetch(ctx, h, at, git.Report{}) },
			"pull":  func() error { return git.Pull(ctx, h, at, "main", git.Report{}) },
			"push":  func() error { return git.Push(ctx, h, at, "main", git.Report{}) },
		} {
			var refused *git.Error
			if err := do(); !errors.As(err, &refused) || refused.Kind != nil {
				t.Errorf("%s gives %v", name, err)
			}
		}
		// An ssh that could ask would do so with the terminal or with the program for passwords.
		fakeSSH(t, `(exec </dev/tty) 2>/dev/null && exec sleep 60; test -z "$SSH_ASKPASS" || exec "$SSH_ASKPASS"; echo "Permission denied" >&2; exit 255`)
		gitIn(t, root, "remote", "set-url", "origin", "git@example.com:tool")
		if err := git.Fetch(ctx, h, at, git.Report{}); err == nil || !strings.Contains(err.Error(), "Permission denied") {
			t.Errorf("ssh gives %v", err)
		}
		if _, err := os.Stat(proof); err == nil {
			t.Error("a program asked for a password")
		}
	})
}

// TestSSHKeepsTheCommandOfThePerson refuses questions of the default ssh on this device, and leaves every ssh command
// that a person set.
func TestSSHKeepsTheCommandOfThePerson(t *testing.T) {
	root, _, _ := shared(t)
	home := tempDir(t)
	seen := filepath.ToSlash(filepath.Join(home, "seen"))
	fakeSSH(t, `echo "$@" >'`+seen+`'; echo "Permission denied" >&2; exit 255`)
	gitIn(t, root, "remote", "set-url", "origin", "git@example.com:tool")
	args := func(h git.Host) string {
		t.Helper()
		_ = git.Fetch(t.Context(), h, path(root), git.Report{})
		text := content(t, home, "seen")
		must(t, os.Remove(seen))
		return text
	}
	local := git.Local(git.LocalOptions{})
	if got := args(local); !strings.Contains(got, "BatchMode=yes") {
		t.Errorf("without a command of the person: %q", got)
	}
	if got := args(over(t)); strings.Contains(got, "BatchMode") {
		t.Errorf("another host: %q", got)
	}
	mine := script(t, home, "mine", `echo "mine $@" >'`+seen+`'; exit 255`)
	gitIn(t, root, "config", "core.sshCommand", mine)
	if got := args(local); !strings.HasPrefix(got, "mine ") || strings.Contains(got, "BatchMode") {
		t.Errorf("core.sshCommand: %q", got)
	}
	gitIn(t, root, "config", "--unset", "core.sshCommand")
	t.Setenv("GIT_SSH_COMMAND", mine)
	if got := args(local); !strings.HasPrefix(got, "mine ") || strings.Contains(got, "BatchMode") {
		t.Errorf("GIT_SSH_COMMAND: %q", got)
	}
}

// TestFetchStops stops a fetch whose remote never answers, with the ssh that git started.
func TestFetchStops(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root, _, _ := shared(t)
		started := filepath.Join(tempDir(t), "started")
		fakeSSH(t, "echo $$ >'"+started+"'; exec sleep 60")
		gitIn(t, root, "remote", "set-url", "origin", "git@example.com:tool")
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		ended := make(chan error, 1)
		go func() { ended <- git.Fetch(ctx, h, path(root), git.Report{}) }()
		var pid int
		testwait.Until(t, 30*time.Second, "the start of ssh", func() bool {
			text, _ := os.ReadFile(started)
			// Only a line with its break is whole.
			if strings.HasSuffix(string(text), "\n") {
				pid, _ = strconv.Atoi(strings.TrimSpace(string(text)))
			}
			return pid != 0
		})
		stop()
		if err := <-ended; !errors.Is(err, context.Canceled) {
			t.Errorf("got %v", err)
		}
		testwait.Until(t, 30*time.Second, "the end of ssh", func() bool {
			alive, err := ptytest.ProcessAlive(pid)
			return err == nil && !alive
		})
	})
}

// branched is shared with another branch topic/one on the remote.
func branched(t *testing.T) string {
	t.Helper()
	root, _, other := shared(t)
	gitIn(t, other, "checkout", "-qb", "topic/one")
	commitFile(t, other, "a.txt", "2\n")
	gitIn(t, other, "push", "-q", "--set-upstream", "origin", "topic/one")
	gitIn(t, root, "fetch", "-q")
	return root
}

func branches(t *testing.T, h git.Host, root string) map[string]git.Branch {
	t.Helper()
	list, err := git.Branches(t.Context(), h, path(root))
	must(t, err)
	out := map[string]git.Branch{}
	for _, b := range list {
		out[b.Name] = b
	}
	return out
}

func TestSwitch(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root := branched(t)
		at := path(root)
		far := branches(t, h, root)["origin/topic/one"]
		put(t, root, "a.txt", "mine\n")
		if err := git.Switch(t.Context(), h, at, far); err == nil || !strings.Contains(err.Error(), "\n\ta.txt\n") {
			t.Errorf("a switch over a change gives %v", err)
		}
		gitIn(t, root, "checkout", "-q", "a.txt")
		must(t, git.Switch(t.Context(), h, at, far))
		if b := branches(t, h, root)["topic/one"]; !b.Current || b.Upstream != "origin/topic/one" {
			t.Errorf("got %+v", b)
		}
		// A file of the same name is no reason to restore that.
		put(t, root, "main", "1\n")
		if err := git.Switch(t.Context(), h, at, git.Branch{Name: "main"}); err != nil || !branches(t, h, root)["main"].Current {
			t.Errorf("back on main: %v", err)
		}
	})
}

func TestNoBranchIsAnOption(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root := branched(t)
		at, ctx := path(root), t.Context()
		put(t, root, "a.txt", "mine\n")
		for _, name := range []string{"main", "-f", "two words", "@{-1}", "HEAD", "a*b", "-"} {
			if git.NewBranch(ctx, h, at, name) == nil {
				t.Errorf("%q became a branch", name)
			}
		}
		for name, do := range map[string]func() error{
			"switch": func() error { return git.Switch(ctx, h, at, git.Branch{Name: "-f"}) },
			"switch local": func() error {
				return git.Switch(ctx, h, at, git.Branch{Name: "origin/x", Local: "--orphan", Remote: true})
			},
			"pull": func() error { return git.Pull(ctx, h, at, "-f", git.Report{}) },
			"push": func() error { return git.Push(ctx, h, at, "--mirror", git.Report{}) },
		} {
			if do() == nil {
				t.Errorf("%s took an option for a branch", name)
			}
		}
		if text := content(t, root, "a.txt"); text != "mine\n" {
			t.Errorf("the file holds %q", text)
		}
	})
}

// TestBranchNameIsNotBlamed for a folder that is gone or the end of the context.
func TestBranchNameIsNotBlamed(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		root := isolate(t)
		if err := git.NewBranch(t.Context(), h, path(filepath.Join(root, "none")), "topic"); !errors.Is(err, fsys.ErrNotExist) {
			t.Errorf("a missing folder gives %v", err)
		}
		ctx, stop := context.WithCancel(t.Context())
		stop()
		if err := git.NewBranch(ctx, h, path(root), "topic"); !errors.Is(err, context.Canceled) {
			t.Errorf("the end of the context gives %v", err)
		}
	})
}
