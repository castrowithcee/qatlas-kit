package git_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/git"
)

func linesOf(d git.Diff) string {
	var out strings.Builder
	for _, h := range d.Hunks {
		for _, l := range h.Lines {
			out.WriteString(string(l.Sign) + l.Text + "|")
		}
	}
	return out.String()
}

func TestCompare(t *testing.T) {
	root, _ := work(t)
	put(t, root, "u.bin", "a\x00b")
	eachHost(t, func(t *testing.T, h git.Host) {
		put(t, root, "changed", "2\n")
		w := status(t, h, root)
		diff := func(name string, staged bool) git.Diff {
			t.Helper()
			d, err := git.Compare(t.Context(), h, path(root), find(t, w, name), staged)
			if err != nil {
				t.Fatalf("%q: %v", name, err)
			}
			return d
		}
		for _, c := range []struct {
			name   string
			staged bool
			want   string
		}{{"both", true, "-1|+2|"}, {"both", false, "-2|+3|"}, {"gone", true, "-1|"}, {"unstaged gone", false, "-1|"},
			{"changed", false, "-1|+2|"}, {"x.go", false, "-1|+2|"}, {"to", true, ""}} {
			if got := linesOf(diff(c.name, c.staged)); got != c.want {
				t.Errorf("%q, staged %v: got %q", c.name, c.staged, got)
			}
		}
		for _, name := range oddNames() {
			if got := linesOf(diff(name, false)); got != "+1|" {
				t.Errorf("%q: got %q", name, got)
			}
		}
		if d := diff("bin", true); !d.Binary || len(d.Hunks) > 0 {
			t.Errorf("got %+v", d)
		}
		if d := diff("u.bin", false); !d.Binary {
			t.Errorf("got %+v", d)
		}
		if !onWindows {
			if d := diff("typed", false); d.OldMode != "100644" || d.NewMode != "120000" {
				t.Errorf("got %+v", d)
			}
		}
		// Lines of a file that look like those of a diff.
		put(t, root, "changed", "@@ -1 +1 @@\n-- a\n++ b\n\ndiff --git a b")
		d := diff("changed", false)
		if got := linesOf(d); got != "-1|+@@ -1 +1 @@|+-- a|+++ b|+|+diff --git a b|" || !d.Hunks[0].Lines[5].NoBreak {
			t.Errorf("got %q", got)
		}
	})
}

// TestOddNamesInACommit finds, lists and compares files whose names git would quote or take for something else.
func TestOddNamesInACommit(t *testing.T) {
	root := newRepo(t)
	for _, name := range oddNames() {
		put(t, root, name, "1\n")
	}
	commit(t, root, "odd")
	eachHost(t, func(t *testing.T, h git.Host) {
		files, err := git.Touched(t.Context(), h, path(root), "HEAD", "HEAD~1")
		var got []string
		for _, f := range files {
			got = append(got, f.Path)
			if d, err := git.CompareCommit(t.Context(), h, path(root), "HEAD", "HEAD~1", f); err != nil || linesOf(d) != "+1|" {
				t.Errorf("%q: got %+v, %v", f.Path, d, err)
			}
			if all := log(t, h, root, "", f.Path, 0, 10); len(all) != 1 {
				t.Errorf("%q: the history is %+v", f.Path, all)
			}
		}
		want := oddNames()
		slices.Sort(want)
		slices.Sort(got)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("got %q, %v, want %q", got, err, want)
		}
	})
}

func TestCompareCutsLongDiffs(t *testing.T) {
	root := newRepo(t)
	put(t, root, "long", strings.Repeat("a line of some length to fill the diff\n", 150_000))
	eachHost(t, func(t *testing.T, h git.Host) {
		d, err := git.Compare(t.Context(), h, path(root), git.Change{Path: "long", Untracked: true}, false)
		if err != nil || !d.Cut || len(d.Hunks) != 1 || len(d.Hunks[0].Lines) < 1000 {
			t.Errorf("cut %v, %v", d.Cut, err)
		}
	})
}
