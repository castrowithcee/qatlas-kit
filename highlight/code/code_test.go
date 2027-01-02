package code

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/castrowithcee/qatlas-kit/highlight"
	"github.com/castrowithcee/qatlas-kit/tui"
)

var roleTag = map[tui.TextRole]string{
	tui.TextRoleKey: "K", tui.TextRoleString: "S", tui.TextRoleNumber: "N", tui.TextRoleComment: "C",
	tui.TextRoleKeyword: "W", tui.TextRoleType: "T", tui.TextRoleFunction: "F", tui.TextRolePlain: "P",
}

// describe writes the sections of every line as TAG(text), the lines joined by a newline.
func describe(text string, spans [][]tui.TextSpan) string {
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n")
	out := make([]string, len(spans))
	for i, ss := range spans {
		var parts []string
		for _, s := range ss {
			parts = append(parts, roleTag[s.Role]+"("+lines[i][s.Start:s.End]+")")
		}
		out[i] = strings.Join(parts, " ")
	}
	return strings.Join(out, "\n")
}

var cases = []struct{ name, language, in, want string }{
	{"main.go", "Go", "package main\n//go:build x\n/* a\n b */\nfunc add(n int) string { return fmt.Sprint(\"é\", 42) }\n",
		"W(package)\nC(//go:build x)\nC(/* a)\nC(b */)\nW(func) F(add) T(int) T(string) W(return) F(Sprint) S(\"é\") N(42)"},
	{"app.py", "Python", "import os\n@cached\nclass A(Base):\n    def f(self, n: int):\n        return len(\"x\") + 1  # note\n",
		"W(import) T(os)\nF(@cached)\nW(class) T(A)\nW(def) F(f) W(self) F(int)\nW(return) F(len) S(\"x\") N(1) C(# note)"},
	{"index.php", "PHP", "<h1>Hi</h1>\n<?php\n// note\nfunction f($a) { return strlen('x') + 1; }\n",
		"\n\nC(// note)\nW(function) F(f) K($a) W(return) S('x') N(1)"},
	{"app.js", "JavaScript", "// note\nconst a = async (b) => `x${b}` + 1;\nclass A { run() { return null; } }\n",
		"C(// note)\nW(const) W(async) S(`x${) S(}`) N(1)\nW(class) W(return) W(null)"},
	{"app.ts", "TypeScript", "interface A { n: number }\nexport const a: string = 'x'; // note\n",
		"W(interface) T(number)\nW(export) W(const) T(string) S('x') C(// note)"},
	{"README.md", "markdown", "# Title\n\nText `code` [a](b)\n\n```go\nvar x = 1\n```\n",
		"W(# Title)\n\nS(`code`) W(a) K(b)\n\nS(```go)\nW(var) N(1)\nS(```)"},
	{"q.sql", "MySQL", "-- note\nSELECT id, COUNT(*) FROM users WHERE name = 'x' LIMIT 10;\n",
		"C(-- note)\nW(SELECT) F(COUNT) W(FROM) W(WHERE) S('x') W(LIMIT) N(10)"},
	{"page.html", "HTML", "<!-- note -->\n<a href=\"x\">T &amp; U</a>\n<script>let a = 1;</script>\n",
		"C(<!--) C(note) C(-->)\nW(a) K(href) S(\"x\") S(&amp;) W(a)\nW(script) W(let) N(1) W(script)"},
	{"style.css", "CSS", "/* note */\n.a { color: #fff; width: 10px; }\n",
		"C(/* note */)\nT(a) W(color) N(#fff) W(width) N(10) T(px)"},
}

// patient is a Highlighter that does not run out of time on a busy machine.
func patient() *Highlighter {
	h := New()
	h.maxTime = time.Minute
	return h
}

// spansOf is Highlight with the lexer l, and why text stays plain.
func (h *Highlighter) spansOf(l chroma.Lexer, text string) (out [][]tui.TextSpan, err error) {
	err = h.parts(context.Background(), l, text, func(spans [][]tui.TextSpan) { out = append(out, spans...) })
	return out, err
}

func TestLanguages(t *testing.T) {
	for _, c := range cases {
		t.Run(c.language, func(t *testing.T) {
			h := patient()
			if got := h.Language("dir/"+c.name, c.in); got != c.language {
				t.Errorf("Language() = %q, want %q", got, c.language)
			}
			if got := describe(c.in, h.Highlight(c.name, c.in)); got != c.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, c.want)
			}
		})
	}
}

func TestLanguage(t *testing.T) {
	for _, c := range []struct{ name, text, want string }{
		{`C:\src\MAIN.GO`, "", "Go"},
		{"tool", "#!/usr/bin/env python3.12\n", "Python"},
		{"tool", "#!/usr/bin/node\n", "JavaScript"},
		{"tool", "#!/usr/bin/php8.3\n", "PHP"},
		{"tool", "#!/opt/unknown\n", ""},
		{"compose.yaml", "", "yaml"},
		{"tool", "#!/bin/sh\n", "shell"},
		{"notes.txt", "", ""},
		{"go.mod", "", ""},
		{"", "", ""},
		{"dir/", "", ""},
	} {
		if got := New().Language(c.name, c.text); got != c.want {
			t.Errorf("Language(%q, %q) = %q, want %q", c.name, c.text, got, c.want)
		}
	}
}

// The formats of package highlight stay exactly its own.
func TestFormatsOfHighlight(t *testing.T) {
	const text = "#!/bin/sh\nname: \"x\" # c\n[a]\nB=1\n{\"k\": true}\nFROM x\n"
	for _, name := range []string{"a.yaml", "a.env", "a.json", "a.ini", "a.toml", "a.sh", "Dockerfile", "tool"} {
		got, want := New().Highlight(name, text), highlight.Highlight(name, text)
		if want == nil || !slices.EqualFunc(got, want, slices.Equal) {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}

// checkSpans verifies the contract of highlight.Spans on the result for text.
func checkSpans(t *testing.T, language, text string, spans [][]tui.TextSpan) {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n")
	if spans != nil && len(spans) != len(lines) {
		t.Fatalf("%s: %d entries for %d lines", language, len(spans), len(lines))
	}
	boundary := func(s string, i int) bool { return i == len(s) || utf8.RuneStart(s[i]) }
	for i, ss := range spans {
		line, last := lines[i], 0
		for _, s := range ss {
			if s.Start < last || s.End <= s.Start || s.End > len(line) || !boundary(line, s.Start) || !boundary(line, s.End) ||
				s.Role == tui.TextRolePlain || s.Role > tui.TextRoleFunction || s.Masked {
				t.Fatalf("%s: line %d %q: bad span %+v after %d", language, i, line, s, last)
			}
			last = s.End
		}
	}
}

var hostile = []string{
	"---\ra: 1\r\r\n---\n# \xff\xc3 é\r\n<?php \"\x80\" // ü\n?><b a='\r'>\n```go\r\nx\r\n```\n{% x %}{{ y }}\n",
	"\"\n'\n`\n/*\n<!--\n\"\"\"\n<<EOF\n", "\r", "\n\n", "\xff", "é", "\uFFFD \"\uFFFD\"",
}

// Every lexer of chroma keeps the contract and ends, also where it wraps another one.
func TestEveryLexerKeepsTheContract(t *testing.T) {
	texts := slices.Clone(hostile)
	for _, c := range cases {
		texts = append(texts, c.in)
	}
	for _, l := range lexers.GlobalLexerRegistry.Lexers {
		for _, text := range texts {
			h := patient()
			spans, err := h.spansOf(l, text)
			if errors.Is(err, ErrStalled) {
				t.Fatalf("%s does not end for %q", l.Config().Name, text)
			}
			if err == nil {
				checkSpans(t, l.Config().Name, text, spans)
			}
		}
	}
}

// A lexer named by the text must not keep the Highlighter busy.
func TestSvelteWithForeignScript(t *testing.T) {
	h := patient()
	text := "<script lang=\"jungle\">\nlet a = 1;\n</script>\n"
	if got := describe(text, h.Highlight("a.svelte", text)); !strings.Contains(got, "W(script)") {
		t.Errorf("sections %q", got)
	}
	if got := h.Language("a.svelte", text); got != "Svelte" {
		t.Errorf("Language() = %q", got)
	}
}

func FuzzHighlight(f *testing.F) {
	for i, c := range cases {
		f.Add(uint8(i), c.in)
		for _, text := range hostile {
			f.Add(uint8(i), text)
		}
	}
	f.Fuzz(func(t *testing.T, language uint8, text string) {
		name := cases[int(language)%len(cases)].name
		checkSpans(t, name, text, New().Highlight(name, text))
		New().Language(text, text)
	})
}

func TestPlainTexts(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		err  error
	}{
		"empty": {"", nil}, "line break": {"\n", nil}, "NUL": {"package a\x00", highlight.ErrBinary},
		"damaged":   {strings.Repeat("\xff", 100), highlight.ErrBinary},
		"too large": {strings.Repeat("// a\n", MaxTextBytes/5+1), highlight.ErrTooLarge},
	} {
		h := patient()
		if got := h.Highlight("a.go", c.text); got != nil {
			t.Errorf("%s: %d lines have sections", name, len(got))
		}
		err := h.Parts(context.Background(), "a.go", c.text, func([][]tui.TextSpan) { t.Errorf("%s: a part", name) })
		if !errors.Is(err, c.err) {
			t.Errorf("%s: %v, want %v", name, err, c.err)
		}
	}
	if err := New().Parts(context.Background(), "notes.txt", "a", func([][]tui.TextSpan) { t.Error("a part") }); err != nil {
		t.Errorf("an unknown language: %v", err)
	}
}

// A line that is too long is plain, but what it opens holds for the lines after it.
func TestLinesAfterALongOne(t *testing.T) {
	long := strings.Repeat("a", highlight.MaxLineBytes)
	for _, c := range []struct{ name, text, want string }{
		{"a.go", "/* " + long + "\nreturn */\nreturn\n", "\nC(return */)\nW(return)"},
		{"a.html", "<p title=\"" + long + "\">x</p><script>let a = 1;\nlet b = 2;\n</script>\n<b>y</b>\n",
			"\nW(let) N(2)\nW(script)\nW(b) W(b)"},
		{"a.yaml", "a: 1\nb: |  # " + long + "\n  true\nc: true\n", "K(a) N(1)\n\nS(true)\nK(c) W(true)"},
	} {
		var out [][]tui.TextSpan
		err := patient().Parts(context.Background(), c.name, c.text, func(s [][]tui.TextSpan) { out = append(out, s...) })
		if got := describe(c.text, out); got != c.want || !errors.Is(err, highlight.ErrLongLine) {
			t.Errorf("%s: %q and %v, want %q", c.name, got, err, c.want)
		}
	}
}

// fakeLexer returns the tokens of next for any text.
type fakeLexer struct {
	chroma.Lexer
	next func() chroma.Token
	err  error
}

func (l fakeLexer) Tokenise(*chroma.TokeniseOptions, string) (chroma.Iterator, error) {
	return l.next, l.err
}

func TestUntrustedLexer(t *testing.T) {
	tokens := func(values ...string) func() chroma.Token {
		return func() chroma.Token {
			if len(values) == 0 {
				return chroma.EOF
			}
			v := values[0]
			values = values[1:]
			return chroma.Token{Type: chroma.Keyword, Value: v}
		}
	}
	for name, c := range map[string]struct {
		lexer fakeLexer
		want  string
	}{
		"whole":     {fakeLexer{next: tokens("ab", " c\nd", "\n", "more")}, "W(ab) W(c)\nW(d)"},
		"deviating": {fakeLexer{next: tokens("ab", "x", " c\nd\n")}, "W(ab)"},
		"circle":    {fakeLexer{next: func() chroma.Token { return chroma.Token{Type: chroma.Name} }}, ""},
		"early end": {fakeLexer{next: tokens("ab")}, "W(ab)"},
		"panic":     {fakeLexer{next: func() chroma.Token { panic("example") }}, ""},
		"error":     {fakeLexer{err: errors.New("example")}, ""},
	} {
		spans, err := patient().spansOf(c.lexer, "ab c\nd")
		if got := describe("ab c\nd", spans); got != c.want || (err == nil) != (name == "whole") || err != nil && err != ErrLexer {
			t.Errorf("%s: %q and %v, want %q", name, got, err, c.want)
		}
	}
}

func dependencies(t *testing.T, pkg string) string {
	t.Helper()
	out, err := exec.Command("go", "list", "-deps", pkg).CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	return string(out)
}

// Only an application that imports this package carries chroma.
func TestHighlightDoesNotDependOnChroma(t *testing.T) {
	const library = "github.com/alecthomas/chroma"
	if !strings.Contains(dependencies(t, "."), library) {
		t.Fatal("the check does not find chroma where it is used")
	}
	for _, pkg := range []string{"..", "../../cmd/tuidemo"} {
		if strings.Contains(dependencies(t, pkg), library) {
			t.Errorf("%s depends on chroma", pkg)
		}
	}
}
