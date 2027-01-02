package codemetrics

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"unicode/utf8"
)

func measured(t *testing.T, name, text string) File {
	t.Helper()
	f, err := Measure(name, []byte(text))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return f
}

// The numbers of the samples are fixed: a change of the counter that moves one of them is a change of what
// applications measure.
var sampleCases = []struct {
	file                        string
	lang                        string
	lines, code, comment, blank int
	blocks                      [][2]int
}{
	{"sample.go", "go", 17, 9, 6, 2, [][2]int{{5, 8}, {1, 2}}},
	{"sample.js", "javascript", 13, 6, 6, 1, [][2]int{{10, 12}, {4, 5}, {1, 1}}},
	{"sample.py", "python", 15, 6, 8, 1, [][2]int{{2, 5}, {13, 15}, {10, 10}}},
	{"sample.sh", "shell", 13, 9, 3, 1, [][2]int{{9, 10}, {2, 2}}},
	{"notes.txt", "text", 3, 0, 0, 1, nil},
	{"sample.php", "php", 9, 4, 4, 1, [][2]int{{2, 3}, {6, 7}}},
	{"sample.java", "java", 13, 9, 3, 1, [][2]int{{4, 5}, {1, 1}}},
	{"sample.kt", "kotlin", 7, 5, 2, 0, [][2]int{{1, 2}}},
	{"sample.c", "c", 5, 3, 2, 0, [][2]int{{1, 2}}},
	{"sample.cpp", "cpp", 6, 3, 3, 0, [][2]int{{4, 5}, {1, 1}}},
	{"sample.cs", "csharp", 5, 3, 2, 0, [][2]int{{1, 1}, {5, 5}}},
	{"sample.rs", "rust", 6, 4, 2, 0, [][2]int{{1, 2}}},
	{"sample.rb", "ruby", 7, 3, 4, 0, [][2]int{{2, 5}}},
	{"sample.swift", "swift", 6, 4, 2, 0, [][2]int{{1, 2}}},
	{"sample.sql", "sql", 5, 2, 3, 0, [][2]int{{1, 3}}},
	{"sample.html", "html", 5, 2, 3, 0, [][2]int{{3, 4}, {1, 1}}},
	{"sample.css", "css", 5, 2, 3, 0, [][2]int{{4, 5}, {1, 1}}},
	{"sample.scss", "scss", 4, 2, 2, 0, [][2]int{{1, 1}, {3, 3}}},
	{"sample.yaml", "yaml", 4, 3, 1, 0, [][2]int{{1, 1}}},
	{"sample.toml", "toml", 6, 5, 1, 0, [][2]int{{1, 1}}},
	{"Dockerfile", "dockerfile", 5, 2, 2, 1, [][2]int{{1, 1}, {5, 5}}},
	{"Makefile", "make", 3, 2, 1, 0, [][2]int{{1, 1}}},
	{"sample.md", "markdown", 5, 2, 3, 0, [][2]int{{4, 5}, {2, 2}}},
	{"sample.json", "json", 5, 0, 0, 1, nil},
}

func TestSamples(t *testing.T) {
	for _, c := range sampleCases {
		t.Run(c.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", "sample", c.file))
			if err != nil {
				t.Fatal(err)
			}
			f := measured(t, c.file, string(data))
			if f.Language != c.lang || f.Lines != c.lines || f.Code != c.code || f.Comment != c.comment || f.Blank != c.blank {
				t.Errorf("got %+v", f)
			}
			var got [][2]int
			for _, b := range f.Blocks {
				got = append(got, [2]int{b.Start, b.End})
			}
			if !slices.Equal(got, c.blocks) {
				t.Errorf("blocks %v, want %v", got, c.blocks)
			}
		})
	}
}

func TestCodeLines(t *testing.T) {
	for _, c := range []struct {
		name, file, text string
		want             int
	}{
		{"comments and blanks", "a.go", "// a\n\npackage a\n/* b\n\nc */\nvar x = 1 // d\n", 2},
		{"no final line end", "a.go", "package a\nvar x int", 2},
		{"CRLF", "a.go", "package a\r\n\r\n// c\r\nvar x int\r\n", 2},
		{"comment mark in a string", "a.go", "var x = \"/*\"\nvar y = `\n// in a string\n`\nvar z = 1\n", 5},
		{"mark in a shell word", "a.sh", "#!/bin/sh\necho $# '#' \"#\"\n# c\n", 2},
		{"docstring", "a.py", "def f():\n    \"\"\"Doc\n    more\n    \"\"\"\n    return '#'\n", 2},
		{"nested comment", "a.rs", "/* a /* b */ c */\nlet q = '\"';\n// d\n", 1},
		{"HTML", "a.html", "<!-- a\n-->\n<p>x</p>\n", 1},
		{"long line", "a.go", "// " + strings.Repeat("x", 3*maxLineBytes) + "\ncode\n", 1},
		{"Zig", "a.zig", "// a\nconst s = \"//\";\n", 1},
		{"Lua", "a.lua", "-- a\n--[[ b\nc ]]\nlocal s = \"--\"\n", 1},
		{"PowerShell", "a.ps1", "<# a\nb #>\n# c\n$s = '#'\n", 1},
		{"Vue", "a.vue", "<!-- a\n-->\n<p>x</p>\n// b\n", 1},
		{"Svelte", "a.svelte", "<!-- a -->\nlet x\n", 1},
	} {
		if f := measured(t, c.file, c.text); f.Code != c.want {
			t.Errorf("%s: %d code lines, want %d", c.name, f.Code, c.want)
		}
	}
}

func TestLineEndsCountAlike(t *testing.T) {
	text := "// a\n\ncode\n// b"
	lf := measured(t, "a.go", text)
	crlf := measured(t, "a.go", strings.ReplaceAll(text, "\n", "\r\n"))
	if lf.Lines != 4 || lf.Comment != 2 || lf.Code != 1 || lf.Blank != 1 || lf.Chars != 15 {
		t.Fatalf("got %+v", lf)
	}
	if lf.Lines != crlf.Lines || lf.Code != crlf.Code || lf.Comment != crlf.Comment || lf.Blank != crlf.Blank ||
		lf.Chars != crlf.Chars || len(lf.Blocks) != len(crlf.Blocks) {
		t.Fatalf("LF %+v, CRLF %+v", lf, crlf)
	}
}

func TestCharsAndTokens(t *testing.T) {
	for text, want := range map[string][2]int{
		"":                    {0, 0},
		"a":                   {1, 1},
		"abcd":                {4, 1},
		"Grüße 🚀\n":           {8, 2},
		"a\rb":                {3, 1},
		"\xff\xfe\x80":        {3, 1},
		"x\xe2\x82":           {3, 1},
		"y\xf0\x9f\x9a\x80\n": {3, 1},
	} {
		f := measured(t, "a.txt", text)
		if f.Chars != want[0] || f.EstimatedTokens() != want[1] {
			t.Errorf("%q: %d characters, %d tokens, want %v", text, f.Chars, f.EstimatedTokens(), want)
		}
	}
}

func TestCharsSplitBetweenReads(t *testing.T) {
	text := strings.Repeat("ä€🚀\r\n", 20000)
	f, err := measure("a.txt", iotest.OneByteReader(strings.NewReader(text)))
	if err != nil || f.Chars != 80000 || f.Lines != 20000 {
		t.Fatalf("got %d characters, %d lines, err %v", f.Chars, f.Lines, err)
	}
	if f = measured(t, "a.txt", text); f.Chars != 80000 {
		t.Fatalf("got %d characters", f.Chars)
	}
}

func TestReadErrorIsReturned(t *testing.T) {
	boom := errors.New("boom")
	if _, err := measure("a.go", iotest.ErrReader(boom)); !errors.Is(err, boom) {
		t.Fatalf("err %v", err)
	}
}

func TestBinaryIsNotMeasured(t *testing.T) {
	if _, err := Measure("a.go", []byte("a\x00b\n")); !errors.Is(err, ErrBinary) {
		t.Fatalf("err %v", err)
	}
}

func TestGeneratedIsNotMeasured(t *testing.T) {
	mark := "// Code generated by tool. DO NOT EDIT."
	for name, text := range map[string]string{
		"a.go":                 mark + "\npackage a\n",
		"crlf.go":              mark + "\r\npackage a\r\n",
		"fifth.ts":             "\n\n\n\n" + mark + "\n",
		"a.proto":              mark + "\n",
		"go.sum":               "x\n",
		"web/yarn.lock":        "x\n",
		"Pnpm-Lock.yaml":       "a: 1\n",
		"app.min.js":           "x\n",
		"assets/style.MIN.CSS": "x\n",
	} {
		if _, err := Measure(name, []byte(text)); !errors.Is(err, ErrGenerated) {
			t.Errorf("%s: err %v", name, err)
		}
	}
	for name, text := range map[string]string{
		"sixth.go": "\n\n\n\n\n" + mark + "\n",
		"quote.go": "var s = \"" + mark + "\"\n",
		"a.md":     mark + "\n",
		"a.txt":    mark + "\n",
		"min.js":   "x\n",
	} {
		measured(t, name, text)
	}
}

func TestLongLinesAndBlocks(t *testing.T) {
	f := measured(t, "a.go", "// "+strings.Repeat("x", 3*maxLineBytes)+"\ncode\n")
	if f.Lines != 2 || f.Comment != 1 || f.Chars != 3*maxLineBytes+9 || utf8.RuneCountInString(f.Blocks[0].Preview) != previewRunes+1 {
		t.Fatalf("got %d lines, %d comment, %d characters", f.Lines, f.Comment, f.Chars)
	}
	f = measured(t, "a.go", strings.Repeat("// a\nx\n", 20)+"// b\n// c\n")
	if len(f.Blocks) != maxFileBlocks || f.Blocks[0].Start != 41 || f.Blocks[0].Lines() != 2 || f.Blocks[1].Start != 1 {
		t.Fatalf("blocks %+v", f.Blocks)
	}
}

func TestPreviewIsValidText(t *testing.T) {
	f := measured(t, "a.go", "// bad \xff\xfe byte\n")
	if p := f.Blocks[0].Preview; !strings.Contains(p, "\uFFFD") || !utf8.ValidString(p) {
		t.Fatalf("preview %q", p)
	}
}

func FuzzMeasure(f *testing.F) {
	f.Add(uint8(0), []byte("x = \"\\\n/* \r\n'''"))
	names := []string{"a.go", "a.py", "a.sh", "a.rb", "a.rs", "a.cs", "a.sql", "a.lua", "a.ps1", "a.vue", "a.md", "a", "a.ts", "a.sh",
		"a.kt", "a.c", "a.php", "a.java", "a.swift"}
	f.Add(uint8(0), []byte("package a\n//line x:99\nfunc (T) f() {\n}\n"))
	f.Add(uint8(1), []byte("class C:\n def f(self):\n  if a: pass\n"))
	f.Add(uint8(3), []byte("class A\r\n def b; end\r\n def c = 1\r\nend"))
	f.Add(uint8(12), []byte("class A<T> { f(x = {a}) { g(() => { x ? 1 : 2 }) } }\n"))
	f.Add(uint8(13), []byte("f() {\n case $1 in a) ;; esac\n}\n"))
	f.Fuzz(func(t *testing.T, n uint8, data []byte) {
		m, err := Measure(names[int(n)%len(names)], data)
		if err == nil && (m.Code+m.Comment > m.Lines || m.Chars > len(data)) {
			t.Fatalf("%+v", m)
		}
		for _, fn := range m.Funcs {
			if fn.Start < 1 || fn.End < fn.Start || fn.End > m.Lines || fn.Complexity < 1 || fn.Name == "" {
				t.Fatalf("%+v of %d lines", fn, m.Lines)
			}
		}
	})
}
