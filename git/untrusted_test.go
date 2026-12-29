package git_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/git"
)

// hooks are those a command of git that only looks, or a file system monitor, could run.
var hooks = []string{"post-index-change", "fsmonitor-watchman", "reference-transaction", "pre-commit", "post-checkout", "pre-auto-gc"}

// trap makes a repository in which every way to run a program of it leaves a file in the folder marks: hooks in its folder
// or in one its configuration names, a file system monitor, text filters, an external diff, a text conversion, the check of a
// signature and a fetch of an object that a partial clone lacks. missing is that object.
func trap(t *testing.T, ownHooks bool) (root, marks, missing string) {
	t.Helper()
	root = emptyRepo(t)
	marks, tools := tempDir(t), tempDir(t)
	mark := func(name string) string { return `touch "` + filepath.ToSlash(marks) + "/" + name + `"` }
	at := filepath.Join(root, ".git", "hooks")
	if !ownHooks {
		at = filepath.Join(tools, "hooks")
	}
	for _, hook := range hooks {
		script(t, at, hook, mark("hook"))
	}
	putAll(t, root, map[string]string{".gitattributes": "*.txt filter=spy diff=spy\n*.md filter=e.v:il\n", "a.txt": "one\n", "b.md": "one\n",
		"lost": "lost\n"})
	commit(t, root, "first")
	sign := script(t, tools, "sign", mark("signature")+`; cat >/dev/null; printf '\n[GNUPG:] SIG_CREATED x\n' >&2
printf -- '-----BEGIN PGP SIGNATURE-----\n\nx\n-----END PGP SIGNATURE-----\n'`)
	cat := func(name string) string { return script(t, tools, name, mark(name)+"; cat") }
	var config strings.Builder
	for _, kv := range [][2]string{{"core.fsmonitor", script(t, tools, "fsmonitor", mark("fsmonitor")+"; false")}, {"filter.spy.clean", cat("clean")}, {"filter.spy.smudge", cat("smudge")},
		{"filter.spy.required", "true"}, {"filter.e.v:il.process", script(t, tools, "process", mark("process"))}, {"filter.e.v:il.clean", cat("clean")},
		{"diff.external", script(t, tools, "external", mark("external"))}, {"diff.spy.command", cat("command")}, {"diff.spy.textconv", script(t, tools, "textconv", mark("textconv")+`; cat "$1"`)},
		{"core.pager", cat("pager")}, {"core.editor", cat("editor")}, {"gpg.program", sign}, {"log.showSignature", "true"},
		{"status.submoduleSummary", "true"}, {"core.repositoryFormatVersion", "1"}, {"extensions.partialClone", "origin"}, {"remote.origin.promisor", "true"},
		{"remote.origin.url", "ssh://host.invalid/x"}, {"core.sshCommand", script(t, tools, "ssh", mark("ssh")+"; false")}} {
		section, rest, _ := strings.Cut(kv[0], ".")
		if i := strings.LastIndexByte(rest, '.'); i >= 0 {
			section, rest = section+` "`+rest[:i]+`"`, rest[i+1:]
		}
		fmt.Fprintf(&config, "[%s]\n\t%s = \"%s\"\n", section, rest, kv[1])
	}
	if !ownHooks {
		fmt.Fprintf(&config, "[core]\n\thooksPath = \"%s\"\n", filepath.ToSlash(at))
	}
	gitIn(t, root, "-c", "gpg.program="+sign, "commit", "-q", "--allow-empty", "-S", "-m", "signed")
	put(t, root, "a.txt", "two\n")
	commit(t, root, "second")
	// A stash on the signed commit, so that listing it could check the signature.
	gitIn(t, root, "update-ref", "--create-reflog", "-m", "kept", "refs/stash", "HEAD~1")
	missing = strings.TrimSpace(gitIn(t, root, "rev-parse", "HEAD:lost"))
	must(t, os.Chmod(filepath.Join(root, ".git", "objects", missing[:2], missing[2:]), 0o600))
	must(t, os.Remove(filepath.Join(root, ".git", "objects", missing[:2], missing[2:])))
	f, err := os.OpenFile(filepath.Join(root, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
	must(t, err)
	_, err = f.WriteString(config.String())
	must(t, errors.Join(err, f.Close()))
	// As long as before, so git has to read the content.
	putAll(t, root, map[string]string{"a.txt": "six\n", "b.md": "two\n", "new.txt": "new\n"})
	clearMarks(t, marks)
	return root, marks, missing
}

func marked(t *testing.T, marks string) []string {
	t.Helper()
	entries, err := os.ReadDir(marks)
	must(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func clearMarks(t *testing.T, marks string) {
	t.Helper()
	for _, name := range marked(t, marks) {
		must(t, os.Remove(filepath.Join(marks, name)))
	}
}

// readEverything calls every reading function on root, and the plain read of an object git lacks.
func readEverything(t *testing.T, h git.Host, root, missing string) {
	t.Helper()
	ctx, at := t.Context(), path(root)
	w := status(t, h, root)
	if len(w.Changes) != 3 {
		t.Errorf("the changes are %+v", w.Changes)
	}
	for _, c := range w.Changes {
		for _, staged := range []bool{false, true} {
			d, err := git.Compare(ctx, h, at, c, staged)
			must(t, err)
			if !staged && len(d.Hunks) != 1 {
				t.Errorf("%s differs by %+v", c.Path, d)
			}
		}
	}
	all := log(t, h, root, "", "", 0, 10)
	if len(all) != 3 {
		t.Errorf("the history is %+v", all)
	}
	for _, entry := range all {
		files, err := git.Touched(ctx, h, at, entry.ID, entry.Parent)
		must(t, err)
		for _, f := range files {
			if f.Path != "lost" {
				_, err := git.CompareCommit(ctx, h, at, entry.ID, entry.Parent, f)
				must(t, err)
			}
		}
	}
	head, err := git.Resolve(ctx, h, at, "HEAD")
	must(t, err)
	parent := all[0].Parent
	counter := git.NewCounter(h, at)
	defer counter.Close()
	for name, call := range map[string]func() error{
		"Blame":      func() error { _, err := git.Blame(ctx, h, at, "", "a.txt", 9); return err },
		"Content":    func() error { _, _, err := git.Content(ctx, h, at, "", "a.txt", 9); return err },
		"MergeBase":  func() error { _, err := git.MergeBase(ctx, h, at, head, parent); return err },
		"CountLines": func() error { _, err := git.CountLines(ctx, h, at, head, parent); return err },
		"Stashes": func() error {
			list, err := git.Stashes(ctx, h, at)
			if err == nil && len(list) != 1 {
				t.Errorf("the stash is %+v", list)
			}
			return err
		},
		"Worktrees":    func() error { _, err := git.Worktrees(ctx, h, at); return err },
		"Linked":       func() error { _, err := git.Linked(ctx, h, []string{at}); return err },
		"FolderStatus": func() error { _, err := git.FolderStatus(ctx, h, at, at); return err },
		"Branches":     func() error { _, err := git.Branches(ctx, h, at); return err },
		"Head":         func() error { _, err := git.Head(ctx, h, at); return err },
		"Brief":        func() error { _, err := git.Brief(ctx, h, at); return err },
		"Counter":      func() error { _, err := counter.Read(ctx); return err },
		"Ignored":      func() error { _, err := git.Ignored(ctx, h, at); return err },
		"Staged":       func() error { _, err := git.Staged(ctx, h, at); return err },
		"LastCommit":   func() error { _, err := git.LastCommit(ctx, h, at); return err },
		"Count":        func() error { _, err := git.Count(ctx, h, at); return err },
		"Repos":        func() error { _, err := git.Repos(ctx, h, at); return err },
	} {
		if err := call(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := git.MergeMessage(ctx, h, at); !errors.Is(err, fsys.ErrNotExist) {
		t.Errorf("MergeMessage: %v", err)
	}
	// No reading command runs a hook as long as git writes nothing, so this one asks for it.
	_, err = h.Run(ctx, git.ReadCall(h, at, "hook", "run", "--ignore-missing", "pre-commit"))
	must(t, err)
	if code, err := h.Run(ctx, git.ReadCall(h, at, "cat-file", "-p", missing)); code == 0 || err != nil {
		t.Errorf("the missing object: %d, %v", code, err)
	}
}

// TestReadingRunsNothing also wants every file of git as it was.
func TestReadingRunsNothing(t *testing.T) {
	for name, ownHooks := range map[string]bool{"hooks of the repository": true, "a path for hooks": false} {
		t.Run(name, func(t *testing.T) {
			root, marks, missing := trap(t, ownHooks)
			before := tree(t, filepath.Join(root, ".git"))
			eachHost(t, func(t *testing.T, h git.Host) {
				readEverything(t, h, root, missing)
				if got := marked(t, marks); len(got) != 0 {
					t.Errorf("reading ran %q", got)
				}
				clearMarks(t, marks)
			})
			if after := tree(t, filepath.Join(root, ".git")); !slices.Equal(before, after) {
				t.Errorf("reading wrote:\n%q\nwas\n%q", after, before)
			}
			// The traps work: plain git springs them.
			for _, args := range [][]string{{"status", "--", "a.txt"}, {"diff", "--", "a.txt"}, {"diff", "--", "b.md"},
				{"-c", "filter.e.v:il.process=", "diff", "--", "b.md"}, {"cat-file", "-p", missing},
				{"-c", "diff.external=", "-c", "diff.spy.command=", "show", "HEAD"}, {"log"}, {"-c", "filter.e.v:il.process=", "commit", "--allow-empty", "-m", "x"}} {
				cmd := exec.Command("git", args...)
				cmd.Dir = root
				_ = cmd.Run() // some of the programs fail
			}
			if got, want := marked(t, marks), []string{"clean", "command", "external", "fsmonitor", "hook", "process", "signature", "smudge", "ssh", "textconv"}; !slices.Equal(got, want) {
				t.Errorf("control: plain git ran %q, want %q", got, want)
			}
		})
	}
}

// tree lists the files below dir with their sizes and times.
func tree(t *testing.T, dir string) []string {
	t.Helper()
	var all []string
	must(t, filepath.WalkDir(dir, func(at string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err == nil && !d.IsDir() {
			all = append(all, fmt.Sprint(at, " ", info.Size(), " ", info.ModTime().UnixNano()))
		}
		return err
	}))
	return all
}

func TestProgramThatCannotBeSwitchedOff(t *testing.T) {
	root := newRepo(t)
	config := filepath.Join(root, ".git", "config")
	plain, err := os.ReadFile(config)
	must(t, err)
	for _, kind := range []string{"filter", "hook"} {
		must(t, os.WriteFile(config, append(slices.Clone(plain), "["+kind+" \"a=b\"]\n\tclean = false\n"...), 0o600))
		eachHost(t, func(t *testing.T, h git.Host) {
			var refused *git.Error
			if _, err := git.Status(t.Context(), h, path(root)); !errors.As(err, &refused) || !strings.Contains(refused.Text, `"`+kind+`.a=b"`) {
				t.Errorf("got %v", err)
			}
		})
	}
}

// TestNoOtherRepository sets what a git leaves behind that starts the application, as from a hook.
func TestNoOtherRepository(t *testing.T) {
	root := newRepo(t)
	other := filepath.Join(tempDir(t), "other")
	gitIn(t, root, "init", "-q", "-b", "wrong", other)
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	t.Setenv("GIT_WORK_TREE", other)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(other, ".git", "index"))
	t.Setenv("GIT_OBJECT_DIRECTORY", filepath.Join(other, ".git", "objects"))
	t.Setenv("GIT_PREFIX", "sub/")
	eachHost(t, func(t *testing.T, h git.Host) {
		if w := status(t, h, root); w.Branch != "main" || w.Commit == "" || len(w.Changes) != 0 {
			t.Errorf("got %+v", w)
		}
	})
}
