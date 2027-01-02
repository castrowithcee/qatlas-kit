package codemetrics

import (
	"slices"
	"testing"
)

func TestSyntaxForNamesAndExtensions(t *testing.T) {
	for name, want := range map[string]string{
		"Dockerfile": "dockerfile", "sub/Dockerfile": "dockerfile", "Makefile": "make", "sub/Makefile": "make",
		"GNUmakefile": "make", "makefile": "make", "rules.mk": "make", "A.GO": "go", "x.TXT": "text",
		"data.json": "json", "a.vue": "vue", "a.svelte": "svelte", "a.zig": "zig", "a.lua": "lua",
		"a.ps1": "powershell", "a.psm1": "powershell",
		"Dockerfile.dev": Other, "MAKEFILE": Other, "README": Other, "image.png": Other,
	} {
		if got := measured(t, name, "x\n").Language; got != want {
			t.Errorf("%s: language %q, want %q", name, got, want)
		}
	}
}

func TestLanguages(t *testing.T) {
	l := Languages()
	if !slices.IsSorted(l) || len(l) != len(syntaxes) || slices.Contains(l, Other) {
		t.Fatalf("languages %v", l)
	}
	for name, want := range map[string]bool{
		"go": true, "vue": true, "yaml": true, "markdown": false, "text": false, "json": false, Other: false,
	} {
		if Programming(name) != want {
			t.Errorf("Programming(%s) is %v", name, !want)
		}
	}
}

func TestTestFiles(t *testing.T) {
	yes := []string{
		"a_test.go", "pkg/a_test.go", "a.test.js", "a.spec.tsx", "src/__tests__/a.js", "src/__tests__/deep/a.ts",
		"test_a.py", "a_test.py", "pkg/test_a.py", "ATest.php", "ATest.java", "ATests.java", "ATest.kt", "ATests.kt",
		"ATest.cs", "ATests.cs", "tests/a.rs", "crate/tests/a.rs", "a_spec.rb", "a_test.rb", "ATests.swift",
		"a_test.c", "test_a.c", "a_test.cpp", "test_a.cc", "a.bats", "a_test.sh",
		"a.spec.vue", "a.test.svelte", "a_spec.lua", "a_test.lua", "A.Tests.ps1",
	}
	no := []string{
		"a.go", "a.js", "a.py", "latest.py", "A.php", "a.java", "ATest.java.txt", "a.rs", "src/a.rs", "mytests/a.rs",
		"a.rb", "ATest.swift", "a_test.txt", "a_test.rb.txt", "tests/a.go", "src/a.test.md", "Makefile",
		"a.vue", "a.lua", "a.ps1", "a_test.zig",
	}
	for _, n := range yes {
		if !measured(t, n, "x\n").Test {
			t.Errorf("%s is a test file", n)
		}
	}
	for _, n := range no {
		if measured(t, n, "x\n").Test {
			t.Errorf("%s is no test file", n)
		}
	}
}

func TestPlainFormatsHaveNoComments(t *testing.T) {
	for _, name := range []string{"a.txt", "a.json", "a.bin"} {
		f := measured(t, name, "// x\n/* y */\n# z\n\n")
		if f.Lines != 4 || f.Blank != 1 || f.Code != 0 || f.Comment != 0 || len(f.Blocks) != 0 {
			t.Errorf("%s: %+v", name, f)
		}
		if _, ok := f.Ratio(); ok {
			t.Errorf("%s has a comment share", name)
		}
	}
}

func TestNestedCommentsAndRawStrings(t *testing.T) {
	for _, c := range []struct {
		name, text    string
		code, comment int
	}{
		{"a.rs", "/* a /* b */ still\ncomment */\ncode\n", 1, 2},
		{"a.rs", "let s = r##\"a \"# /* x\n*/\"##;\n", 2, 0},
		{"a.kt", "/* a /* b */ c */ x\n", 1, 0},
		{"a.cs", "var s = @\"a \"\" /* b\n\";\n", 2, 0},
		{"a.rb", " =begin\n=begin\nx\n=end\n", 1, 3},
		{"a.sql", "select 'it''s -- x'; -- c\n", 1, 0},
	} {
		if f := measured(t, c.name, c.text); f.Code != c.code || f.Comment != c.comment {
			t.Errorf("%s %q: code %d comment %d", c.name, c.text, f.Code, f.Comment)
		}
	}
}
