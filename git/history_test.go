package git_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/git"
)

// joined makes a repository with a root commit, a rename and a merge.
func joined(t *testing.T) string {
	t.Helper()
	root := emptyRepo(t)
	putAll(t, root, map[string]string{"old": "a text that is long enough\nto be found again\n", "gone": "1\n"})
	commit(t, root, "first\n\nBecause.\n\nReally.")
	gitIn(t, root, "checkout", "-qb", "topic")
	gitIn(t, root, "mv", "old", "new ü")
	gitIn(t, root, "rm", "-q", "gone")
	gitIn(t, root, "commit", "-qm", "rename", "--author=Jörg J <j@example.invalid>", "--date=2020-01-02T03:04:05Z")
	gitIn(t, root, "checkout", "-q", "main")
	put(t, root, "other", "1\n")
	commit(t, root, "main goes on")
	gitIn(t, root, "merge", "-q", "--no-edit", "topic")
	return root
}

func log(t *testing.T, h git.Host, root, from, name string, skip, n int) []git.LogEntry {
	t.Helper()
	all, err := git.Log(t.Context(), h, path(root), from, name, skip, n)
	must(t, err)
	return all
}

func subject(all []git.LogEntry, name string) git.LogEntry {
	return all[slices.IndexFunc(all, func(e git.LogEntry) bool { return e.Subject == name })]
}

func TestLog(t *testing.T) {
	root := joined(t)
	gitIn(t, root, "config", "log.decorate", "short")
	gitIn(t, root, "config", "log.follow", "true")
	gitIn(t, root, "branch", "feat/origin")
	gitIn(t, root, "tag", "v1")
	gitIn(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
	eachHost(t, func(t *testing.T, h git.Host) {
		all := log(t, h, root, "", "", 0, 10)
		if len(all) != 4 || !all[0].Merge || all[0].Subject != "Merge branch 'topic'" {
			t.Fatalf("got %+v", all)
		}
		if got, want := all[0].Refs, "HEAD -> main, tag: v1, origin/main, feat/origin"; got != want || !slices.Equal(all[0].Remotes, []string{"origin/main"}) {
			t.Errorf("the refs are %q with the remotes %q, want %q", got, all[0].Remotes, want)
		}
		first := all[3]
		if first.Author != "Tester" || first.Subject != "first" || first.Body != "Because.\n\nReally." || first.Parent != "" || first.Merge ||
			time.Since(first.When) > time.Hour {
			t.Errorf("the first one is %+v", first)
		}
		rename := subject(all, "rename")
		if rename.Author != "Jörg J" || rename.Parent != first.ID || rename.When.UTC().Format(time.DateTime) != "2020-01-02 03:04:05" {
			t.Errorf("the rename is %+v", rename)
		}
		if rest := log(t, h, root, all[0].ID, "", 2, 1); len(rest) != 1 || rest[0].ID != all[2].ID {
			t.Errorf("a later part is %+v", rest)
		}
		if one := log(t, h, root, "topic", "new ü", 0, 10); len(one) != 1 || one[0].ID != rename.ID {
			t.Errorf("the history of the renamed file is %+v", one)
		}
	})
}

func TestTouched(t *testing.T) {
	root := joined(t)
	eachHost(t, func(t *testing.T, h git.Host) {
		all := log(t, h, root, "", "", 0, 10)
		for _, c := range []struct {
			subject, want string
		}{{"first", "A gone, A old"}, {"rename", "D gone, R new ü from old"}, {"Merge branch 'topic'", "D gone, R new ü from old"}} {
			entry := subject(all, c.subject)
			touched, err := git.Touched(t.Context(), h, path(root), entry.ID, entry.Parent)
			var got []string
			for _, f := range touched {
				text := string(rune(f.Index)) + " " + f.Path
				if f.From != "" {
					text += " from " + f.From
				}
				got = append(got, text)
				d, err := git.CompareCommit(t.Context(), h, path(root), entry.ID, entry.Parent, f)
				if err != nil || (f.Index == git.Renamed) != (len(d.Hunks) == 0) {
					t.Errorf("%s, %s: got %+v, %v", c.subject, f.Path, d, err)
				}
			}
			if strings.Join(got, ", ") != c.want || err != nil {
				t.Errorf("%s touches %q, %v", c.subject, got, err)
			}
		}
	})
}

// TestRevisionsAreNoOptions gives the reading calls what would write a file if git read it as an option.
func TestRevisionsAreNoOptions(t *testing.T) {
	root := newRepo(t)
	out := filepath.Join(tempDir(t), "out")
	option := "--output=" + filepath.ToSlash(out)
	eachHost(t, func(t *testing.T, h git.Host) {
		_, err1 := git.Log(t.Context(), h, path(root), option, "", 0, 10)
		_, err2 := git.Touched(t.Context(), h, path(root), option, "")
		_, err3 := git.Touched(t.Context(), h, path(root), "HEAD", option)
		_, err4 := git.CompareCommit(t.Context(), h, path(root), option, "", git.Change{Path: "a.txt"})
		for i, err := range []error{err1, err2, err3, err4} {
			if err == nil {
				t.Errorf("call %d took an option for a revision", i+1)
			}
		}
		if _, err := os.Stat(out); err == nil {
			t.Error("an option wrote a file")
		}
	})
}

func TestBranches(t *testing.T) {
	root := newRepo(t)
	far, other := tempDir(t), filepath.Join(tempDir(t), "other")
	gitIn(t, far, "init", "-q", "--bare")
	gitIn(t, root, "remote", "add", "origin", far)
	for _, name := range []string{"topic", "lone"} {
		gitIn(t, root, "branch", name)
	}
	gitIn(t, root, "push", "-q", "-u", "origin", "main", "topic")
	gitIn(t, root, "commit", "-q", "--allow-empty", "-m", "mine")
	gitIn(t, root, "clone", "-q", far, other)
	gitIn(t, other, "commit", "-q", "--allow-empty", "-m", "theirs")
	gitIn(t, other, "push", "-q", "origin", "main", "main:far/away", ":topic")
	gitIn(t, root, "fetch", "-q", "--prune")
	gitIn(t, root, "remote", "set-head", "origin", "main")
	eachHost(t, func(t *testing.T, h git.Host) {
		all, err := git.Branches(t.Context(), h, path(root))
		must(t, err)
		by := map[string]git.Branch{}
		for _, b := range all {
			by[b.Name] = b
		}
		if len(all) != 5 {
			t.Errorf("got %+v", all) // origin/HEAD is none
		}
		if b := by["main"]; !b.Current || b.Remote || b.Ahead != 1 || b.Behind != 1 || b.Gone || b.Upstream != "origin/main" || b.Subject != "mine" ||
			time.Since(b.When) > time.Hour {
			t.Errorf("main = %+v", b)
		}
		if b := by["topic"]; !b.Gone || b.Current || b.Upstream != "origin/topic" {
			t.Errorf("topic = %+v, want gone", b)
		}
		if b := by["lone"]; b.Upstream != "" || b.Ahead != 0 || b.Gone {
			t.Errorf("lone = %+v", b)
		}
		if b := by["origin/far/away"]; !b.Remote || b.Local != "far/away" || b.Subject != "theirs" {
			t.Errorf("origin/far/away = %+v", b)
		}
	})
}
