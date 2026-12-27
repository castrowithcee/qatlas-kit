package snippetsync

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/snippets"
)

// started returns a folder with the source own, whose repository has no commit yet.
func started(t *testing.T) (*Folder, *snippets.Source) {
	t.Helper()
	f := newFolder(t)
	s, err := f.Source("own")
	if err := errors.Join(err, f.Add(Entry{Name: "own", Own: true}), f.Init(t.Context(), "own")); err != nil {
		t.Fatal(err)
	}
	return f, s
}

func add(t *testing.T, s *snippets.Source, name string) snippets.Stored {
	t.Helper()
	out, err := s.Add(snippets.Snippet{Name: name, Command: "echo " + name})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func commit(t *testing.T, f *Folder, want bool) {
	t.Helper()
	if made, err := f.Commit(t.Context(), "own"); err != nil || made != want {
		t.Helper()
		t.Fatalf("made a commit: %v, %v", made, err)
	}
}

func subjects(t *testing.T, s *snippets.Source) []string {
	t.Helper()
	return strings.Split(git(t, s.Dir(), "log", "--reverse", "--format=%s"), "\n")
}

func tracked(t *testing.T, s *snippets.Source) []string {
	t.Helper()
	return strings.Split(git(t, s.Dir(), "ls-tree", "-r", "--name-only", "HEAD"), "\n")
}

func TestACommitForEachChange(t *testing.T) {
	isolate(t, person)
	f, s := started(t)
	commit(t, f, false)
	one := add(t, s, "one")
	commit(t, f, true)
	commit(t, f, false)
	one.Command = "echo 1"
	one, err := s.Change(one.ID, one.Revision, one.Snippet)
	if err != nil {
		t.Fatal(err)
	}
	commit(t, f, true)
	add(t, s, "two")
	commit(t, f, true)
	if err := s.Remove(one.ID, one.Revision); err != nil {
		t.Fatal(err)
	}
	commit(t, f, true)
	if got := subjects(t, s); !slices.Equal(got, []string{
		"Change 2 files", "Change snippets/one.yaml", "Add snippets/two.yaml", "Remove snippets/one.yaml",
	}) {
		t.Errorf("%q", got)
	}
	if got := git(t, s.Dir(), "log", "-1", "--format=%an <%ae> %cn <%ce>"); got != "Ada Example <ada@example.com> Ada Example <ada@example.com>" {
		t.Error(got)
	}
	if got := git(t, s.Dir(), "status", "--porcelain", "--branch"); got != "## main" {
		t.Errorf("a person sees %q", got)
	}
	if err := f.Init(t.Context(), "own"); err != nil {
		t.Error(err)
	}
	commit(t, f, false)
}

func TestQuickChangesOfTheSameSize(t *testing.T) {
	isolate(t, person)
	f, s := started(t)
	for i := range 15 {
		write(t, filepath.Join(s.Dir(), "note"), fmt.Sprintf("%02d", i))
		commit(t, f, true)
	}
}

func TestWhatACommitTakesUp(t *testing.T) {
	isolate(t, person)
	f, s := started(t)
	add(t, s, "one")
	files := map[string]bool{
		"README.md": true, "AGENTS.md": true, "scripts/a b.sh": true, "scripts/ü.tmp": true, ".github/x": true, "snippets/hand.yaml": true,
		".DS_Store": false, "snippets/.DS_Store": false, "snippets/one.yaml~": false, "snippets/.one.yaml.swp": false, "Thumbs.db": false,
		"ignored/x": false, ".gitignore": true, snippets.WorkFolder + "/new": false, "nested/x": false,
	}
	for name := range files {
		write(t, filepath.Join(s.Dir(), name), "ignored\r\n")
	}
	git(t, filepath.Join(s.Dir(), "nested"), "init", "--quiet")
	commit(t, f, true)
	files["snippets/one.yaml"], files[snippets.WorkFolder[len("."):]+".yaml"] = true, true
	var want []string
	for name, in := range files {
		if in {
			want = append(want, name)
		}
	}
	slices.Sort(want)
	got := strings.Split(strings.TrimRight(git(t, s.Dir(), "ls-tree", "-r", "-z", "--name-only", "HEAD"), "\x00"), "\x00")
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if got := git(t, s.Dir(), "cat-file", "-s", "HEAD:README.md"); got != "9" {
		t.Errorf("the content changed: %s bytes", got)
	}
	// A person took up the lock file by force.
	git(t, s.Dir(), "add", "--force", snippets.WorkFolder)
	git(t, s.Dir(), "commit", "--quiet", "-m", "by hand")
	commit(t, f, true)
	if slices.ContainsFunc(tracked(t, s), func(name string) bool { return strings.HasPrefix(name, snippets.WorkFolder) }) {
		t.Error("the folder for the work is in the commit")
	}
	if _, err := os.Lstat(filepath.Join(s.Dir(), snippets.WorkFolder, "new")); err != nil {
		t.Error(err)
	}
}

func TestNothingOfTheConfigurationRuns(t *testing.T) {
	ran := t.TempDir()
	program := func(name string) string { return "echo >" + filepath.ToSlash(filepath.Join(ran, name)) + "; cat" }
	hooks := t.TempDir()
	isolate(t, person+fmt.Sprintf(`[core]
	hooksPath = "%s"
	fsmonitor = "%s"
	attributesFile = "%s"
	autocrlf = true
[filter "evil"]
	clean = "%s"
	process = "%s"
	required = true
[commit]
	gpgSign = true
[gpg]
	program = "%s"
[hook "mine"]
	event = reference-transaction
	command = "%s"
`, filepath.ToSlash(hooks), program("fsmonitor"), filepath.ToSlash(filepath.Join(hooks, "attributes")), program("clean"),
		program("process"), program("gpg"), program("configured")))
	write(t, filepath.Join(hooks, "attributes"), "*.sh filter=evil\n")
	f, s := started(t)
	for _, dir := range []string{hooks, filepath.Join(s.Dir(), ".git", "hooks")} {
		for _, name := range []string{"pre-commit", "commit-msg", "post-commit", "reference-transaction", "post-index-change"} {
			path := filepath.Join(dir, name)
			write(t, path, "#!/bin/sh\n"+program(name)+"\n")
			if err := os.Chmod(path, 0o700); err != nil {
				t.Fatal(err)
			}
		}
	}
	write(t, filepath.Join(s.Dir(), ".gitattributes"), "* filter=evil\n")
	write(t, filepath.Join(s.Dir(), "scripts", "a.sh"), "echo\r\n")
	add(t, s, "one")
	commit(t, f, true)
	if left, err := os.ReadDir(ran); err != nil || len(left) > 0 {
		t.Errorf("programs ran: %v, %v", left, err)
	}
	if got := git(t, s.Dir(), "cat-file", "-s", "HEAD:scripts/a.sh"); got != "6" {
		t.Errorf("the content changed: %s bytes", got)
	}
	// The same configuration does run them for a person, so the test looks at the right thing.
	_, _ = tryGit(s.Dir(), "-c", "filter.evil.process=", "add", "--renormalize", ".")
	if left, _ := os.ReadDir(ran); len(left) == 0 {
		t.Error("the configuration of the test has no effect")
	}
}

func TestARepositoryAroundIsNotTouched(t *testing.T) {
	isolate(t, person)
	f, s := started(t)
	add(t, s, "one")
	outer := f.dir
	git(t, outer, "init", "--quiet", "-b", "outer")
	git(t, outer, "commit", "--quiet", "--allow-empty", "-m", "outer")
	before := git(t, outer, "rev-parse", "HEAD")
	other, err := f.Source("other")
	if err := errors.Join(err, f.Add(Entry{Name: "other", Own: true})); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Commit(t.Context(), "other"); !errors.Is(err, ErrNoRepository) {
		t.Error(err)
	}
	if _, err := os.Lstat(other.Dir()); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the source was made")
	}
	add(t, other, "x")
	if _, err := f.Commit(t.Context(), "other"); !errors.Is(err, ErrNoRepository) {
		t.Error(err)
	}
	for name, value := range map[string]string{
		"GIT_DIR": filepath.Join(outer, ".git"), "GIT_WORK_TREE": outer, "GIT_INDEX_FILE": filepath.Join(outer, "index"), "GIT_CONFIG_COUNT": "1",
		"GIT_CONFIG_KEY_0": "user.name", "GIT_CONFIG_VALUE_0": "Other",
	} {
		t.Setenv(name, value)
	}
	commit(t, f, true)
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_CONFIG_COUNT"} {
		_ = os.Unsetenv(name)
	}
	if after := git(t, outer, "rev-parse", "HEAD"); after != before {
		t.Error("the commit went into the repository around")
	}
	if got := git(t, s.Dir(), "log", "--format=%an"); got != "Ada Example" {
		t.Errorf("%q", got)
	}
}

func TestWorkOfAPersonIsNotTouched(t *testing.T) {
	try := func(dir string, args ...string) { _, _ = tryGit(dir, args...) } // it stops at a conflict
	for name, test := range map[string]struct {
		want  error
		begin func(t *testing.T, dir string)
	}{
		"merge":                 {ErrUnfinished, func(t *testing.T, dir string) { git(t, dir, "merge", "--no-ff", "--no-commit", "-s", "ours", "side") }},
		"merge with a conflict": {ErrUnfinished, func(_ *testing.T, dir string) { try(dir, "merge", "side") }},
		"rebase":                {ErrUnfinished, func(_ *testing.T, dir string) { try(dir, "rebase", "side") }},
		"cherry-pick":           {ErrUnfinished, func(_ *testing.T, dir string) { try(dir, "cherry-pick", "side") }},
		"revert":                {ErrUnfinished, func(t *testing.T, dir string) { git(t, dir, "revert", "--no-commit", "HEAD") }},
		"bisect":                {ErrUnfinished, func(t *testing.T, dir string) { git(t, dir, "bisect", "start") }},
		"stash with a conflict": {ErrUnfinished, func(t *testing.T, dir string) {
			write(t, filepath.Join(dir, "note"), "stashed")
			git(t, dir, "stash")
			write(t, filepath.Join(dir, "note"), "other")
			git(t, dir, "commit", "--quiet", "-am", "other")
			try(dir, "stash", "pop")
		}},
		"other branch": {ErrOtherBranch, func(t *testing.T, dir string) { git(t, dir, "checkout", "--quiet", "side") }},
		"no branch":    {ErrDetached, func(t *testing.T, dir string) { git(t, dir, "checkout", "--quiet", "--detach") }},
	} {
		t.Run(name, func(t *testing.T) {
			isolate(t, person)
			f, s := started(t)
			note := filepath.Join(s.Dir(), "note")
			write(t, note, "base")
			commit(t, f, true)
			git(t, s.Dir(), "checkout", "--quiet", "-b", "side")
			write(t, note, "side")
			git(t, s.Dir(), "commit", "--quiet", "-am", "side")
			git(t, s.Dir(), "checkout", "--quiet", "main")
			write(t, note, "main")
			commit(t, f, true)
			test.begin(t, s.Dir())
			write(t, filepath.Join(s.Dir(), "more"), "x")
			state := func() string {
				return read(t, note) + git(t, s.Dir(), "status", "--porcelain") + git(t, s.Dir(), "for-each-ref") + git(t, s.Dir(), "log", "-1")
			}
			before := state()
			if made, err := f.Commit(t.Context(), "own"); made || !errors.Is(err, test.want) {
				t.Errorf("%v, %v", made, err)
			}
			if after := state(); after != before {
				t.Errorf("before\n%s\nafter\n%s", before, after)
			}
			if _, err := os.Lstat(filepath.Join(s.Dir(), indexLock)); err == nil {
				t.Error("the lock stays")
			}
		})
	}
}

func TestIdentityWithoutConfiguration(t *testing.T) {
	for _, config := range []string{"", "[user]\n\tname = Ada Example\n", "[user]\n\temail = ada@example.com\n"} {
		isolate(t, config)
		t.Setenv("EMAIL", "from@example.com")
		f, s := started(t)
		add(t, s, "one")
		commit(t, f, true)
		if got := git(t, s.Dir(), "log", "--format=%an <%ae> %cn <%ce>"); got != "Snippets <snippets@invalid> Snippets <snippets@invalid>" {
			t.Errorf("%q", got)
		}
		all := git(t, s.Dir(), "log", "--walk-reflogs", "--format=%gn %ge") + read(t, filepath.Join(s.Dir(), ".git", "config"))
		host, _ := os.Hostname()
		if me, err := user.Current(); err == nil && strings.Contains(all, me.Username) || host != "" && strings.Contains(all, host) {
			t.Errorf("the account or the computer is named in %q", all)
		}
	}
}

func TestLockOfAnotherGit(t *testing.T) {
	isolate(t, person)
	f, s := started(t)
	add(t, s, "one")
	lock := filepath.Join(s.Dir(), indexLock)
	write(t, lock, "")
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := f.Commit(ctx, "own"); !errors.Is(err, context.DeadlineExceeded) {
		t.Error(err)
	}
	if _, err := f.Commit(t.Context(), "own"); !errors.Is(err, ErrBusy) || !strings.Contains(err.Error(), indexLock) {
		t.Error(err)
	}
	go func() {
		time.Sleep(200 * time.Millisecond)
		_ = os.Remove(lock)
	}()
	commit(t, f, true)
	// What this package left itself is in nobody's way.
	add(t, s, "two")
	write(t, lock, lockMark)
	write(t, filepath.Join(s.Dir(), workIndex), "damaged")
	write(t, filepath.Join(s.Dir(), workIndex+".lock"), "")
	commit(t, f, true)
	if _, err := os.Lstat(lock); err == nil {
		t.Error("the lock stays")
	}
}

func TestCancelledCommitChangesNothing(t *testing.T) {
	isolate(t, person)
	f, s := started(t)
	add(t, s, "one")
	made := 0
	for after := time.Duration(0); made == 0; after += 5 * time.Millisecond {
		ctx, cancel := context.WithTimeout(t.Context(), after)
		ok, err := f.Commit(ctx, "own")
		cancel()
		if ok {
			made++
		} else if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		} else if _, err := tryGit(s.Dir(), "rev-parse", "--verify", "HEAD"); err == nil {
			t.Fatal("there is a commit")
		}
		if _, err := os.Lstat(filepath.Join(s.Dir(), indexLock)); err == nil {
			t.Fatal("the lock stays")
		}
	}
	if got := len(subjects(t, s)); got != 1 {
		t.Errorf("%d commits", got)
	}
}

func TestWithoutGit(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	f := newFolder(t)
	s, err := f.Source("own")
	if err := errors.Join(err, f.Add(Entry{Name: "own", Own: true})); err != nil {
		t.Fatal(err)
	}
	if err := f.Init(t.Context(), "own"); !errors.Is(err, ErrNoGit) {
		t.Error(err)
	}
	if _, err := os.Lstat(s.Dir()); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the source was made")
	}
	add(t, s, "one")
	if _, err := f.Commit(t.Context(), "own"); !errors.Is(err, ErrNoGit) {
		t.Error(err)
	}
	if c, err := s.Load(); err != nil || len(c.Snippets) != 1 {
		t.Error(c, err)
	}
}

func TestInit(t *testing.T) {
	isolate(t, person)
	f := newFolder(t)
	if err := f.Init(t.Context(), "own"); !errors.Is(err, ErrUnknown) {
		t.Error(err)
	}
	if err := errors.Join(f.Add(Entry{Name: "own", Own: true}), f.Add(Entry{Name: "team", Address: "https://example.com/a"})); err != nil {
		t.Fatal(err)
	}
	if err := f.Init(t.Context(), "team"); !errors.Is(err, ErrNoRepository) {
		t.Error(err)
	}
	s, _ := f.Source("own")
	// A repository of the user stays on its branch.
	add(t, s, "one")
	git(t, s.Dir(), "init", "--quiet", "-b", "mine")
	if _, err := f.Commit(t.Context(), "own"); !errors.Is(err, ErrNoRepository) {
		t.Error(err)
	}
	if err := f.Init(t.Context(), "own"); err != nil {
		t.Fatal(err)
	}
	commit(t, f, true)
	if got := git(t, s.Dir(), "branch", "--show-current"); got != "mine" {
		t.Error(got)
	}
	// One that lies elsewhere is refused.
	if err := os.Rename(filepath.Join(s.Dir(), ".git"), filepath.Join(f.dir, "elsewhere")); err != nil {
		t.Fatal(err)
	}
	refused := func() {
		t.Helper()
		_, err := f.Commit(t.Context(), "own")
		if again := f.Init(t.Context(), "own"); err == nil || again == nil || !strings.Contains(err.Error()+again.Error(), "elsewhere") {
			t.Errorf("%v, %v", err, again)
		}
	}
	write(t, filepath.Join(s.Dir(), ".git"), "gitdir: ../elsewhere\n")
	refused()
	if runtime.GOOS != "windows" {
		if err := errors.Join(os.Remove(filepath.Join(s.Dir(), ".git")), os.Symlink("../elsewhere", filepath.Join(s.Dir(), ".git"))); err != nil {
			t.Fatal(err)
		}
		refused()
	}
}

func TestACommitWaitsForAChangeAndLoadDoesNot(t *testing.T) {
	isolate(t, person)
	f, s := started(t)
	add(t, s, "one")
	done := make(chan error, 1)
	if err := s.Locked(func(*os.Root) error {
		go func() {
			_, err := f.Commit(t.Context(), "own")
			done <- err
		}()
		time.Sleep(200 * time.Millisecond)
		if c, err := s.Load(); err != nil || len(c.Snippets) != 1 {
			t.Error(c, err)
		}
		if _, err := os.Lstat(filepath.Join(s.Dir(), indexLock)); err == nil {
			t.Error("the commit did not wait")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Error(err)
	}
}

const (
	helperFolder  = "SNIPPETSYNC_TEST_FOLDER"
	helperName    = "SNIPPETSYNC_TEST_NAME"
	helperChanges = 5
)

func TestMain(m *testing.M) {
	if program := os.Getenv(helperGit); program != "" && strings.HasPrefix(filepath.Base(os.Args[0]), "git") {
		os.Exit(watchedGit(program))
	}
	dir := os.Getenv(helperFolder)
	if dir == "" {
		os.Exit(m.Run())
	}
	if err := changeAndCommit(dir, os.Getenv(helperName)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func changeAndCommit(dir, name string) error {
	f, err := New(dir)
	if err != nil {
		return err
	}
	s, err := f.Source("own")
	if err != nil {
		return err
	}
	for i := range helperChanges {
		if _, err := s.Add(snippets.Snippet{Name: fmt.Sprint(name, i), Command: "echo"}); err != nil {
			return err
		}
		if _, err := f.Commit(context.Background(), "own"); err != nil {
			return err
		}
	}
	return nil
}

func TestSeveralProcesses(t *testing.T) {
	isolate(t, person)
	f, s := started(t)
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	const processes = 3
	var running []*exec.Cmd
	var said [processes]strings.Builder
	for i := range processes {
		cmd := exec.Command(program)
		cmd.Env = append(os.Environ(), helperFolder+"="+f.dir, fmt.Sprint(helperName, "=", string(rune('a'+i))))
		cmd.Stderr = &said[i]
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		running = append(running, cmd)
	}
	for i, cmd := range running {
		if err := cmd.Wait(); err != nil {
			t.Errorf("%v: %s", err, said[i].String())
		}
	}
	commit(t, f, false)
	if got := len(tracked(t, s)); got != processes*helperChanges+1 {
		t.Errorf("%d files", got)
	}
	if got := git(t, s.Dir(), "fsck", "--no-dangling"); got != "" {
		t.Error(got)
	}
	if got := git(t, s.Dir(), "status", "--porcelain"); got != "" {
		t.Error(got)
	}
}
