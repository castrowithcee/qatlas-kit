package git_test

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/git"
	"github.com/castrowithcee/qatlas-kit/internal/testwait"
)

func TestCounter(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		dir := newRepo(t)
		counter := git.NewCounter(h, path(dir))
		t.Cleanup(counter.Close)
		want := func(w git.Summary) {
			t.Helper()
			var got git.Summary
			var err error
			read := func() bool {
				got, err = counter.Read(t.Context())
				return err == nil && got == w
			}
			// Windows reports a change late, and until then the counter repeats what it knows. The wait is shorter than
			// the time after which it would read again without a report.
			for end := time.Now().Add(20 * time.Second); !read() && time.Now().Before(end); {
				time.Sleep(20 * time.Millisecond)
			}
			if !read() { // once more with the lines from memory
				t.Fatalf("got %+v %v, want %+v", got, err, w)
			}
		}
		want(git.Summary{Branch: "main"})
		put(t, dir, "a.txt", "two\nthree\n")
		want(git.Summary{Branch: "main", Files: 1, Added: 2, Removed: 1})
		gitIn(t, dir, "add", "a.txt")
		want(git.Summary{Branch: "main", Files: 1, Added: 2, Removed: 1})
		putAll(t, dir, map[string]string{"new.txt": "a\nb", "bin": "a\x00b\n"})
		want(git.Summary{Branch: "main", Files: 3, Added: 4, Removed: 1})
		put(t, dir, "new.txt", "a\nb\nc\n")
		want(git.Summary{Branch: "main", Files: 3, Added: 5, Removed: 1})
		commit(t, dir, "second")
		want(git.Summary{Branch: "main"})
		gitIn(t, dir, "mv", "new.txt", "moved.txt")
		want(git.Summary{Branch: "main", Files: 1})
	})
}

func TestCounterWithoutCommit(t *testing.T) {
	dir := emptyRepo(t)
	put(t, dir, "staged.txt", "one\ntwo\n")
	gitIn(t, dir, "add", "staged.txt")
	putAll(t, dir, map[string]string{"staged.txt": "one\ntwo\nthree\n", "new.txt": "x\n"})
	eachHost(t, func(t *testing.T, h git.Host) {
		counter := git.NewCounter(h, path(dir))
		defer counter.Close()
		got, err := counter.Read(t.Context())
		if want := (git.Summary{Branch: "main", Files: 2, Added: 4}); err != nil || got != want {
			t.Errorf("got %+v %v, want %+v", got, err, want)
		}
	})
}

func TestBrief(t *testing.T) {
	root := newRepo(t)
	linked := filepath.Join(tempDir(t), "linked")
	gitIn(t, root, "worktree", "add", "-q", "-b", "side", linked)
	want := func(name string, w git.Summary) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			eachHost(t, func(t *testing.T, h git.Host) {
				if got, err := git.Brief(t.Context(), h, path(linked)); err != nil || got != w {
					t.Errorf("got %+v %v, want %+v", got, err, w)
				}
			})
		})
	}
	want("alone", git.Summary{Branch: "side"})
	gitIn(t, linked, "branch", "base")
	gitIn(t, linked, "branch", "-q", "--set-upstream-to=base")
	gitIn(t, linked, "commit", "-q", "--allow-empty", "-m", "second")
	want("ahead", git.Summary{Branch: "side", Upstream: true, Ahead: 1})
	gitIn(t, linked, "branch", "-q", "-D", "base")
	want("upstream gone", git.Summary{Branch: "side"})
	gitIn(t, linked, "checkout", "-q", "--detach")
	want("detached", git.Summary{Branch: gitIn(t, linked, "rev-parse", "HEAD")[:8], Detached: true})
}

// TestCounterSeesNewFilter covers a filter that shows up after the configuration was read and kept.
func TestCounterSeesNewFilter(t *testing.T) {
	for _, file := range []string{"config", "included"} {
		t.Run(file, func(t *testing.T) {
			dir := newRepo(t)
			marks := tempDir(t)
			spy := script(t, tempDir(t), "clean", `touch "`+filepath.ToSlash(marks)+`/clean"; cat`)
			put(t, dir, ".gitattributes", "*.txt filter=spy\n")
			gitIn(t, dir, "config", "include.path", "included") // not there yet
			counter := git.NewCounter(git.Local(git.LocalOptions{}), path(dir))
			defer counter.Close()
			read := func() {
				t.Helper()
				_, err := counter.Read(t.Context())
				must(t, err)
			}
			read()
			read()
			gitIn(t, dir, "config", "--file", filepath.Join(".git", file), "filter.spy.clean", spy)
			put(t, dir, "a.txt", "two\n") // as long as before, so only the content tells
			read()
			if got := marked(t, marks); len(got) != 0 {
				t.Errorf("reading ran %q", got)
			}
			gitIn(t, dir, "status")
			if got := marked(t, marks); len(got) == 0 {
				t.Error("control: plain git did not run the filter")
			}
		})
	}
}

// processes counts the git processes that wrote into the trace.
func processes(t *testing.T, trace string) (n int) {
	t.Helper()
	f, err := os.Open(trace)
	if errors.Is(err, fs.ErrNotExist) {
		return 0
	}
	must(t, err)
	defer f.Close()
	for lines := bufio.NewScanner(f); lines.Scan(); {
		var e struct{ Event, Sid string }
		if json.Unmarshal(lines.Bytes(), &e) == nil && e.Event == "version" && !strings.Contains(e.Sid, "/") {
			n++
		}
	}
	return n
}

func TestCounterRunsAtMostOneGitWithoutAChange(t *testing.T) {
	dir := newRepo(t)
	put(t, dir, "new.txt", "a\n")
	gitIn(t, dir, "config", "include.path", "included")
	counter := git.NewCounter(git.Local(git.LocalOptions{}), path(dir))
	defer counter.Close()
	read := func(times int) {
		t.Helper()
		for range times {
			_, err := counter.Read(t.Context())
			must(t, err)
		}
	}
	began := time.Now()
	read(2) // the first one learns which files to watch
	trace := filepath.Join(tempDir(t), "trace")
	t.Setenv("GIT_TRACE2_EVENT", trace)
	read(3)
	if time.Since(began) > testwait.Scaled(25*time.Second) {
		t.Skip("the settings are kept for 30 seconds only")
	}
	if got := processes(t, trace); got > 3 || got == 0 && !onWindows {
		t.Errorf("%d git processes for 3 reads", got)
	}
}
