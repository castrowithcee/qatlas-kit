package git_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/git"
	"github.com/castrowithcee/qatlas-kit/internal/testwait"
	"github.com/castrowithcee/qatlas-kit/ptytest"
)

// This test program plays git where fakeDir names a folder, and there a process that git left behind where fakeHold is set
// too.
const (
	fakeDir  = "FAKE_GIT_DIR"
	fakeHold = "FAKE_GIT_HOLD"
)

func TestMain(m *testing.M) {
	switch dir := os.Getenv(fakeDir); {
	case dir == "":
		os.Exit(m.Run())
	case os.Getenv(fakeHold) != "":
		hold(dir)
	default:
		code, err := playGit(dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			code = 99
		}
		os.Exit(code)
	}
}

// hold keeps its standard output and error open until the test is over.
func hold(dir string) {
	_ = os.WriteFile(filepath.Join(dir, "held-"+strconv.Itoa(os.Getpid())), nil, 0o600)
	for range 1200 {
		if _, err := os.Stat(filepath.Join(dir, "release")); err == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// playGit does what its last argument asks for, or else writes what the file for this run holds. In the runs the file
// "holds" names, it leaves a process behind that holds the output open.
func playGit(dir string) (int, error) {
	runs, err := os.OpenFile(filepath.Join(dir, "runs"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	in, _ := io.ReadAll(os.Stdin)
	_, err = fmt.Fprintf(runs, "%q\n", strings.Join(os.Args[1:], " ")+"\n"+string(in))
	_ = runs.Close()
	if err != nil {
		return 0, err
	}
	n := strconv.Itoa(len(readRuns(dir)))
	holds, _ := os.ReadFile(filepath.Join(dir, "holds"))
	what := os.Args[len(os.Args)-1]
	if what == "wait" || slices.Contains(strings.Fields(string(holds)), n) {
		cmd := exec.Command(os.Args[0])
		cmd.Env = append(os.Environ(), fakeHold+"=1")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Start(); err != nil {
			return 0, err
		}
	}
	switch what {
	case "wait":
		fmt.Print("up")
		time.Sleep(time.Minute)
	case "setting":
		for _, name := range []string{"KEPT", "REPLACED", "Gone"} {
			value, set := os.LookupEnv("FAKE_GIT_" + name)
			fmt.Printf("%s %t|", value, set)
		}
		at, _ := os.Getwd()
		fmt.Print(at)
		fmt.Fprint(os.Stderr, "\x00error output\x00")
		return 3, nil
	case "priority":
		fmt.Print(priority())
	case "window":
		fmt.Print(hasWindow())
	default:
		out, err := os.ReadFile(filepath.Join(dir, "out-"+n))
		if err != nil {
			return 0, err
		}
		_, _ = os.Stdout.Write(out)
	}
	return 0, nil
}

// readRuns returns the arguments and the input of each run of the fake git.
func readRuns(dir string) []string {
	data, _ := os.ReadFile(filepath.Join(dir, "runs"))
	var runs []string
	for line := range strings.Lines(string(data)) {
		run, _ := strconv.Unquote(strings.TrimSpace(line))
		runs = append(runs, run)
	}
	return runs
}

// fakeGit puts a git first in the path that writes outs, one in each run, and whose output another process holds open
// in the runs holds names, such as "1 2".
func fakeGit(t *testing.T, holds string, outs ...string) (dir string) {
	t.Helper()
	dir = isolate(t)
	name := "git"
	if onWindows {
		name = "git.exe"
	}
	self, err := os.Executable()
	must(t, err)
	program, err := os.ReadFile(self)
	must(t, err)
	must(t, os.WriteFile(filepath.Join(dir, name), program, 0o755))
	put(t, dir, "holds", holds)
	for i, out := range outs {
		put(t, dir, "out-"+strconv.Itoa(i+1), out)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(fakeDir, dir)
	t.Cleanup(func() {
		put(t, dir, "release", "")
		gone(t, dir)
	})
	return dir
}

// gone waits until none of the processes is left that the fake git started.
func gone(t *testing.T, dir string) {
	t.Helper()
	held, err := filepath.Glob(filepath.Join(dir, "held-*"))
	must(t, err)
	for _, name := range held {
		pid, err := strconv.Atoi(strings.TrimPrefix(filepath.Base(name), "held-"))
		must(t, err)
		testwait.Until(t, 30*time.Second, "the end of what git left behind", func() bool {
			alive, err := ptytest.ProcessAlive(pid)
			return err == nil && !alive
		})
	}
}

const diffText = "diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1 +1 @@\n-one\n+two\n"

// tellsHeld skips where nothing tells that git has ended while its output is open.
func tellsHeld(t *testing.T) {
	t.Helper()
	if onWindows && strings.HasSuffix(t.Name(), "/over") {
		t.Skip("a held output ends only with the context here")
	}
}

func TestHeldOutputIsReadAgain(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		tellsHeld(t)
		git.ShortDelay(h, 300*time.Millisecond)
		dir := fakeGit(t, "1", "mai", "main\n")
		if got, err := git.Head(t.Context(), h, path(dir)); err != nil || got != "main" {
			t.Errorf("got %q, %v", got, err)
		}
		if runs := readRuns(dir); len(runs) != 2 || runs[0] != runs[1] {
			t.Errorf("git ran as %q, want the same twice", runs)
		}
		// The first run of these asks for the filters in the configuration.
		dir = fakeGit(t, "2", "", diffText[:len(diffText)-5], diffText)
		d, err := git.Compare(t.Context(), h, path(dir), git.Change{Path: "a.txt", Tree: git.Modified}, false)
		if err != nil || len(d.Hunks) != 1 || len(d.Hunks[0].Lines) != 2 {
			t.Errorf("got %+v, %v, want one hunk of two lines", d, err)
		}
	})
}

func TestOutputHeldTwiceIsAnError(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		tellsHeld(t)
		git.ShortDelay(h, 300*time.Millisecond)
		dir := fakeGit(t, "1 2 3", "main\n", "main\n", "main\n")
		if got, err := git.Head(t.Context(), h, path(dir)); !errors.Is(err, git.ErrHeld) {
			t.Errorf("got %q, %v", got, err)
		}
		if runs := readRuns(dir); len(runs) != 2 {
			t.Errorf("git ran %d times, want 2", len(runs))
		}
	})
}

type writer func([]byte) error

func (w writer) Write(p []byte) (int, error) { return len(p), w(p) }

// TestRun checks the contract of a Host.
func TestRun(t *testing.T) {
	t.Setenv("FAKE_GIT_KEPT", "outside")
	t.Setenv("FAKE_GIT_REPLACED", "outside")
	t.Setenv("FAKE_GIT_Gone", "outside")
	eachHost(t, func(t *testing.T, h git.Host) {
		dir := fakeGit(t, "")
		var out, said strings.Builder
		code, err := h.Run(t.Context(), git.Call{Dir: path(dir), Args: []string{"two words", `"a" $b`, "setting"}, Unset: []string{"FAKE_GIT_Gone"},
			Env: []string{"FAKE_GIT_REPLACED=a=b c"}, Stdin: strings.NewReader("in\n"), Stdout: &out, Stderr: &said})
		if want := "outside true|a=b c true| false|" + dir; code != 3 || err != nil || out.String() != want || said.String() != "\x00error output\x00" {
			t.Errorf("got %d, %v, %q, %q, want %q", code, err, out.String(), said.String(), want)
		}
		if runs := readRuns(dir); len(runs) != 1 || runs[0] != "two words \"a\" $b setting\nin\n" {
			t.Errorf("git ran as %q", runs)
		}
		for _, bad := range []string{"", "relative"} {
			if _, err := h.Run(t.Context(), git.Call{Dir: bad, Args: []string{"setting"}}); err == nil {
				t.Errorf("git ran in %q", bad)
			}
		}
	})
}

// TestRunStops ends a git with the process it started, once with the context and once with an output nobody takes.
func TestRunStops(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		dir := fakeGit(t, "")
		wait := func(ctx context.Context, take func([]byte) error) error {
			began := time.Now()
			_, err := h.Run(ctx, git.Call{Dir: path(dir), Args: []string{"wait"}, Stdout: writer(func(p []byte) error {
				testwait.Until(t, 30*time.Second, "the child of git", func() bool {
					held, _ := filepath.Glob(filepath.Join(dir, "held-*"))
					return len(held) > 0
				})
				return take(p)
			})})
			if took := time.Since(began); took > testwait.Scaled(50*time.Second) {
				t.Errorf("git ended after %v", took)
			}
			gone(t, dir) // without its release
			held, _ := filepath.Glob(filepath.Join(dir, "held-*"))
			for _, name := range held {
				must(t, os.Remove(name))
			}
			return err
		}
		enough := errors.New("enough")
		ctx, stop := context.WithCancelCause(t.Context())
		if err := wait(ctx, func([]byte) error { stop(enough); return nil }); !errors.Is(err, enough) {
			t.Errorf("got %v, want the cause of the context", err)
		}
		if _, err := git.Status(ctx, h, path(dir)); !errors.Is(err, enough) {
			t.Errorf("got %v after the end of the context", err)
		}
		if err := wait(t.Context(), func([]byte) error { return enough }); err != enough {
			t.Errorf("got %v, want the error of the output", err)
		}
	})
}

func TestLowPriority(t *testing.T) {
	dir := fakeGit(t, "")
	var out strings.Builder
	h := git.Local(git.LocalOptions{LowPriority: true})
	if _, err := h.Run(t.Context(), git.Call{Dir: path(dir), Args: []string{"priority"}, Stdout: &out}); err != nil || out.String() != "low" {
		t.Errorf("got the priority %q, %v", out.String(), err)
	}
}
