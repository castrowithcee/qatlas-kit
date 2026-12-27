package snippets

import (
	"slices"
	"strings"
	"testing"
)

func TestIDProblem(t *testing.T) {
	deep := strings.Repeat("a/", maxDepth)
	for _, id := range []string{"a", "release/install", "Größe", "a b", "console", deep + "a", strings.Repeat("a", maxPart)} {
		if why := idProblem(id); why != "" {
			t.Errorf("%q: %s", id, why)
		}
	}
	for _, id := range []string{"", "a//b", "/a", "a/", "..", "../a", "a/../b", ".git/a", "con", "NUL.old/a", "a.", "a /b", `a\b`, "a:b", "a?",
		"a\nb", "a\u0085b", "a\xff", deep + "a/a", strings.Repeat("a", maxPart+1)} {
		if idProblem(id) == "" {
			t.Errorf("%q is allowed", id)
		}
	}
}

func TestNewID(t *testing.T) {
	taken := map[string]bool{"copy": true, "copy-2": true, "snippet": true}
	for name, want := range map[string]string{
		"Release install":         "release-install",
		"  A/B: c_d (v1.2)!  ":    "a-b-c-d-v1-2",
		"Größe ändern":            "groesse-aendern",
		"Copy":                    "copy-3",
		"CON":                     "con-2",
		"日本語":                     "snippet-2",
		"../../etc":               "etc",
		strings.Repeat("ab ", 40): strings.TrimSuffix(strings.Repeat("ab-", 20), "-"),
	} {
		got := newID(name, func(id string) bool { return taken[id] })
		if got != want || idProblem(got) != "" || len(got) > maxNewID+3 {
			t.Errorf("%q: got %q, want %q", name, got, want)
		}
	}
}

func TestFoldID(t *testing.T) {
	ids := []string{"Größe/K", "GRÖSSE/k", "gröSSe/k", "größe/\u212a"}
	folded := make([]string, len(ids))
	for i, id := range ids {
		folded[i] = foldID(id)
	}
	if folded[0] != folded[3] || folded[1] == folded[0] || folded[1] != folded[2] || slices.Contains(folded, "") {
		t.Errorf("got %q", folded)
	}
}
