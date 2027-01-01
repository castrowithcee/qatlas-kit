package filesearch

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/internal/testwait"
)

func findName(t *testing.T, x *Index, p NamePattern) []string {
	t.Helper()
	hits, ok := NewFinder(x, 100).FindName(t.Context(), p)
	if !ok || hits.Total != len(hits.Best) {
		t.Fatalf("got %+v, %v", hits, ok)
	}
	var out []string
	for _, h := range hits.Best {
		out = append(out, h.Path)
	}
	slices.Sort(out)
	return out
}

func TestWildcard(t *testing.T) {
	x := indexOf("2025/", "2025/Abrechnung-Januar-25.pdf", "Abrechnung-24.pdf", "Abrechnung.pdf.bak", "abrechnung/",
		"abrechnung/notes.txt", "Über/", "Über/ÄNDERUNG.txt", "a+b (1)[x]?.txt", "aab.txt", "ab")
	for text, want := range map[string][]string{
		"*Abrechnung*.pdf":    {"2025/Abrechnung-Januar-25.pdf", "Abrechnung-24.pdf"},
		"*Abrechnung*25*.pdf": {"2025/Abrechnung-Januar-25.pdf"},
		"*ABRECHNUNG*25*.PDF": {"2025/Abrechnung-Januar-25.pdf"},
		"abrechnung":          {"2025/Abrechnung-Januar-25.pdf", "Abrechnung-24.pdf", "Abrechnung.pdf.bak", "abrechnung"},
		"änderung":            {"Über/ÄNDERUNG.txt"},
		"über":                {"Über"},
		"*+b (1)[x]?.*":       {"a+b (1)[x]?.txt"},
		"a*ab.txt":            {"aab.txt"},
		"ab*ab":               nil,
		"2025/*":              nil,
		"a.b":                 nil,
	} {
		if got := findName(t, x, Wildcard(text)); !slices.Equal(got, want) {
			t.Errorf("%q gives\n%q, want\n%q", text, got, want)
		}
	}
	for _, p := range []NamePattern{{}, Wildcard(""), Wildcard("*"), Wildcard("**")} {
		if got := findName(t, x, p); len(got) != 11 {
			t.Errorf("%q gives %q", p.text, got)
		}
	}
}

func TestExpression(t *testing.T) {
	x := indexOf("2025/", "2025/Abrechnung-25.pdf", "Abrechnung-24.pdf", "ÄNDERUNG.txt")
	for expr, want := range map[string][]string{
		`^abrechnung-2[5-9]\.pdf$`: {"2025/Abrechnung-25.pdf"},
		`änderung`:                 {"ÄNDERUNG.txt"},
		`^20\d+$`:                  {"2025"},
		`2025/`:                    nil,
	} {
		p, err := Expression(expr)
		check(t, err)
		if got := findName(t, x, p); !slices.Equal(got, want) {
			t.Errorf("%q gives %q, want %q", expr, got, want)
		}
	}
	for _, expr := range []string{"(", "a)|(b", `\`, "*.pdf"} {
		if _, err := Expression(expr); !errors.Is(err, ErrExpression) || strings.Contains(err.Error(), "(?i)") {
			t.Errorf("%q: got %v", expr, err)
		}
	}
}

// TestFinderSwitchesSearches checks that a Finder does not keep the matches of another kind of search.
func TestFinderSwitchesSearches(t *testing.T) {
	x := indexOf("a.b", "axb")
	f := NewFinder(x, 10)
	expr, err := Expression("a.b")
	check(t, err)
	for _, c := range []struct {
		find func() (Hits, bool)
		want int
	}{
		{func() (Hits, bool) { return f.FindName(t.Context(), Wildcard("a.b")) }, 1},
		{func() (Hits, bool) { return f.FindName(t.Context(), expr) }, 2},
		{func() (Hits, bool) { return f.Find(t.Context(), "a.b") }, 1},
		{func() (Hits, bool) { return f.FindName(t.Context(), expr) }, 2},
	} {
		if hits, ok := c.find(); !ok || hits.Total != c.want {
			t.Errorf("got %+v, %v, want %d", hits, ok, c.want)
		}
	}
}

func TestNameMatchesBeforeTheEnd(t *testing.T) {
	f := memfs.New()
	check(t, f.Mkdir(t.Context(), "/w", 0o755))
	check(t, f.Mkdir(t.Context(), "/w/slow", 0o755))
	check(t, f.Create(t.Context(), "/w/a.txt", 0o644, strings.NewReader("")))
	f.Before = func(ctx context.Context, op fsys.Op, name string) error {
		if op == fsys.OpList && name == "/w/slow" {
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	x := Read(ctx, Tree{Files: f, Root: "/w"})
	finder := NewFinder(x, 10)
	testwait.Until(t, 10*time.Second, "a match", func() bool {
		hits, _ := finder.FindName(t.Context(), Wildcard("*.txt"))
		return hits.Total == 1
	})
	if x.Status().Done {
		t.Fatal("the reading has ended")
	}
	stop()
	x.Wait()
}
