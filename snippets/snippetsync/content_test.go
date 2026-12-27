package snippetsync

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/snippets"
)

func TestNamesThatStayOut(t *testing.T) {
	for _, at := range []string{
		"README.md", "AGENTS.md", ".github/x", "snippets", "scripts", "Snippets/a.yaml", snippets.SourceFile + "/x", "other/a.yaml",
		"snippets/.git/config", "snippets/.GIT./hooks/x", "scripts/GIT~1/x", "scripts/.g\u200cit/x", "scripts/.git::$INDEX/x",
		"snippets/../../x", "snippets/./x", "snippets//x", "snippets/a\\b", "snippets/C:x", "snippets/aux.yaml", "snippets/a.", "snippets/a ", "snippets/a\nb",
		"snippets/\u202ea.yaml", "snippets/u\u0308.yaml", "snippets/\xff", "snippets/.hidden", "scripts/.gitattributes", "scripts/README.md", "snippets/agents.MD",
		"snippets/" + strings.Repeat("a", 201), "scripts/" + strings.Repeat("a/", 10) + "a", "snippets/a.yaml~", "scripts/.DS_Store",
	} {
		if nameProblem(at, true, "linux") == "" {
			t.Errorf("%q comes to the folder", at)
		}
	}
	for _, at := range []string{snippets.SourceFile, "snippets/a.yaml", "scripts/a b/ü.sh", "scripts/x"} {
		if why := nameProblem(at, true, "linux"); why != "" {
			t.Errorf("%q: %s", at, why)
		}
	}
	// In the own source everything counts that the system can hold.
	for at, want := range map[string]string{
		"README.md": "", ".gitattributes": "", ".github/a": "", "aux": "windows", "a:b": "windows", "a\xff": "windows darwin",
		".git/config": "linux windows darwin", "a/.Git/x": "linux windows darwin", ".git /x": "linux windows darwin", "a\nb": "linux windows darwin",
		strings.ToUpper(snippets.WorkFolder) + "/new": "linux windows darwin", ".DS_Store": "linux windows darwin",
	} {
		for _, system := range []string{"linux", "windows", "darwin"} {
			if out := nameProblem(at, false, system) != ""; out != strings.Contains(want, system) {
				t.Errorf("%q on %s stays out: %v", at, system, out)
			}
		}
	}
}

func TestFilesThatStayOut(t *testing.T) {
	files := []file{
		{mode: modeFile, path: "snippets/A.yaml"}, {mode: modeFile, path: "snippets/a.yaml"},
		{mode: modeFile, path: "scripts/B/x"}, {mode: modeFile, path: "scripts/b"}, {mode: modeFile, path: "scripts/b/y"},
		{mode: modeProgram, path: "scripts/run"}, {mode: modeFile, path: "scripts/large", size: maxForeignFile + 1},
		{mode: modeLink, path: "scripts/link", target: "run"}, {mode: "160000", path: "scripts/module"},
	}
	for _, test := range []struct {
		limited bool
		system  string
		have    string
		want    []string
	}{
		{true, "linux", "", []string{"scripts/b", "scripts/b/y", "scripts/large", "scripts/link", "scripts/module", "snippets/a.yaml"}},
		{true, "linux", "snippets/a.yaml", []string{"scripts/b", "scripts/b/y", "scripts/large", "scripts/link", "scripts/module", "snippets/A.yaml"}},
		{false, "linux", "", []string{"scripts/module"}},
		{false, "darwin", "", []string{"scripts/b", "scripts/b/y", "scripts/module", "snippets/a.yaml"}},
		{false, "windows", "", []string{"scripts/b", "scripts/b/y", "scripts/link", "scripts/module", "snippets/a.yaml"}},
	} {
		got := slices.Sorted(maps.Keys(leftOut(files, map[string]bool{test.have: true}, test.limited, test.system)))
		if !slices.Equal(got, test.want) {
			t.Errorf("%v %s: %q", test.limited, test.system, got)
		}
	}
	many := make([]file, maxForeignFiles+2)
	for i := range many {
		many[i] = file{mode: modeFile, path: "scripts/" + strings.Repeat("a", i%100+1) + "/" + strings.Repeat("b", i/100+1)}
	}
	if got := len(leftOut(many, nil, true, "linux")); got != 2 {
		t.Errorf("%d of too many files stay out", got)
	}
}

func TestLinksInTheOwnSource(t *testing.T) {
	for _, target := range []string{"", "/etc/passwd", "../../x", "a/../../../x", "d/..", "../.git/config", "../" + snippets.WorkFolder + "/x", "x/.GIT/hooks", "a\nb"} {
		if staysInside("scripts/link", target) {
			t.Errorf("a link to %q is written", target)
		}
	}
	for _, target := range []string{"x", "a/b", "../snippets/a.yaml", ".", "a/"} {
		if !staysInside("scripts/link", target) {
			t.Errorf("a link to %q is not written", target)
		}
	}
}
