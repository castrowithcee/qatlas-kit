package codemetrics

import (
	"path"
	"slices"
	"strings"
)

var (
	slashes = []string{"//"}
	hashes  = []string{"#"}
	cBlock  = [2]string{"/*", "*/"}
	xBlock  = [2]string{"<!--", "-->"}

	dq = quote{open: `"`, close: `"`, escape: true}
	sq = quote{open: `'`, close: `'`, escape: true}
	// dqm, sqm and bq are the quotes of languages whose strings may span lines.
	dqm = quote{open: `"`, close: `"`, escape: true, multiline: true}
	sqm = quote{open: `'`, close: `'`, escape: true, multiline: true}
	bq  = quote{open: "`", close: "`", escape: true, multiline: true}
	// raw3 is a triple-quoted string without escapes (Kotlin); the escaping one is tripleDQ.
	raw3     = quote{open: `"""`, close: `"""`, multiline: true}
	tripleDQ = quote{open: `"""`, close: `"""`, escape: true, multiline: true}

	scriptQuotes = []quote{dq, sq, bq}
	jsTests      = testRule{infix: []string{".test.", ".spec."}, dir: []string{"__tests__"}}
	javaTests    = testRule{suffix: []string{"Test", "Tests"}}
	cTests       = testRule{prefix: []string{"test_"}, suffix: []string{"_test"}}
	luaTests     = testRule{suffix: []string{"_spec", "_test"}}
	pwshTests    = testRule{infix: []string{".Tests."}}
)

// syntaxes is the language table: every language with comment detection, then the formats without.
var syntaxes = []*syntax{
	{name: "go", exts: []string{".go"}, lineComments: slashes, block: cBlock,
		quotes: []quote{dq, {open: "`", close: "`", multiline: true}, sq}, tests: testRule{suffix: []string{"_test"}}},
	{name: "javascript", exts: []string{".js", ".jsx", ".mjs", ".cjs"}, lineComments: slashes, block: cBlock,
		quotes: scriptQuotes, tests: jsTests},
	{name: "typescript", exts: []string{".ts", ".tsx", ".mts", ".cts"}, lineComments: slashes, block: cBlock,
		quotes: scriptQuotes, tests: jsTests},
	{name: "python", exts: []string{".py", ".pyi"}, lineComments: hashes, shebang: true,
		quotes: []quote{
			{open: `"""`, close: `"""`, escape: true, multiline: true, doc: true},
			{open: `'''`, close: `'''`, escape: true, multiline: true, doc: true}, dq, sq},
		tests: testRule{prefix: []string{"test_"}, suffix: []string{"_test"}}},
	{name: "php", exts: []string{".php"}, lineComments: []string{"//", "#"}, block: cBlock,
		quotes: []quote{dqm, sqm, bq}, tests: testRule{suffix: []string{"Test"}}},
	{name: "java", exts: []string{".java"}, lineComments: slashes, block: cBlock,
		quotes: []quote{tripleDQ, dq, sq}, tests: javaTests},
	{name: "kotlin", exts: []string{".kt", ".kts"}, lineComments: slashes, block: cBlock, nested: true,
		quotes: []quote{raw3, dq, sq}, tests: javaTests},
	{name: "c", exts: []string{".c", ".h"}, lineComments: slashes, block: cBlock, quotes: []quote{dq, sq}, tests: cTests},
	{name: "cpp", exts: []string{".cc", ".cpp", ".cxx", ".hpp", ".hh", ".hxx"}, lineComments: slashes, block: cBlock,
		quotes: []quote{dq, sq}, tests: cTests},
	{name: "csharp", exts: []string{".cs"}, lineComments: slashes, block: cBlock, tests: testRule{suffix: []string{"Test", "Tests"}},
		quotes: []quote{{open: `@"`, close: `"`, multiline: true, double: true}, raw3, dq, sq}},
	{name: "rust", exts: []string{".rs"}, lineComments: slashes, block: cBlock, nested: true,
		literals: []string{`'"'`, `'\"'`, `'\''`, `'\\'`, `'{'`, `'}'`, `'('`, `')'`}, tests: testRule{dir: []string{"tests"}},
		quotes: []quote{
			{open: `r###"`, close: `"###`, multiline: true}, {open: `r##"`, close: `"##`, multiline: true},
			{open: `r#"`, close: `"#`, multiline: true}, {open: `r"`, close: `"`, multiline: true}, dqm}},
	{name: "zig", exts: []string{".zig"}, lineComments: slashes, quotes: []quote{dq, sq}},
	{name: "ruby", exts: []string{".rb", ".rake"}, lineComments: hashes, block: [2]string{"=begin", "=end"},
		blockAtLineStart: true, shebang: true, quotes: []quote{dqm, sqm, bq},
		tests: testRule{suffix: []string{"_spec", "_test"}}},
	{name: "swift", exts: []string{".swift"}, lineComments: slashes, block: cBlock, nested: true,
		quotes: []quote{tripleDQ, dq}, tests: testRule{suffix: []string{"Tests"}}},
	{name: "lua", exts: []string{".lua"}, lineComments: []string{"--"}, block: [2]string{"--[[", "]]"},
		quotes: []quote{dq, sq}, tests: luaTests},
	{name: "shell", exts: []string{".sh", ".bash", ".zsh", ".bats"}, lineComments: hashes, wordStart: true,
		codeEscape: true, shebang: true, tests: testRule{suffix: []string{"_test"}, infix: []string{".bats"}},
		quotes: []quote{{open: `"`, close: `"`, escape: true, multiline: true}, {open: `'`, close: `'`, multiline: true}}},
	{name: "powershell", exts: []string{".ps1", ".psm1"}, lineComments: hashes, block: [2]string{"<#", "#>"},
		quotes: []quote{dq, {open: `'`, close: `'`}}, tests: pwshTests},
	{name: "sql", exts: []string{".sql"}, lineComments: []string{"--"}, block: cBlock,
		quotes: []quote{{open: `'`, close: `'`, multiline: true, double: true},
			{open: `"`, close: `"`, multiline: true, double: true}, {open: "`", close: "`", multiline: true}}},
	{name: "html", exts: []string{".html", ".htm"}, block: xBlock},
	{name: "vue", exts: []string{".vue"}, lineComments: slashes, block: xBlock, tests: jsTests},
	{name: "svelte", exts: []string{".svelte"}, lineComments: slashes, block: xBlock, tests: jsTests},
	{name: "css", exts: []string{".css"}, block: cBlock, quotes: []quote{dq, sq}},
	{name: "scss", exts: []string{".scss"}, lineComments: slashes, block: cBlock, quotes: []quote{dq, sq}},
	{name: "yaml", exts: []string{".yaml", ".yml"}, lineComments: hashes, wordStart: true,
		quotes: []quote{dq, {open: `'`, close: `'`, double: true}}},
	{name: "toml", exts: []string{".toml"}, lineComments: hashes, quotes: []quote{
		tripleDQ, {open: `'''`, close: `'''`, multiline: true}, dq, {open: `'`, close: `'`}}},
	{name: "dockerfile", exts: []string{".dockerfile"}, names: []string{"Dockerfile"}, lineComments: hashes,
		quotes: []quote{dq, sq}},
	{name: "make", exts: []string{".mk"}, names: []string{"Makefile", "GNUmakefile", "makefile"}, lineComments: hashes,
		codeEscape: true, quotes: []quote{dq, {open: `'`, close: `'`}}},
	{name: "markdown", exts: []string{".md", ".markdown"}, block: xBlock, documentation: true},
	{name: "text", exts: []string{".txt", ".text"}, plain: true},
	{name: "json", exts: []string{".json"}, plain: true},
}

var byExt, byName = func() (ext, name map[string]*syntax) {
	ext, name = map[string]*syntax{}, map[string]*syntax{}
	for _, s := range syntaxes {
		for _, e := range s.exts {
			ext[e] = s
		}
		for _, n := range s.names {
			name[n] = s
		}
	}
	return ext, name
}()

// Other is the language of files without a known name or extension: lines and blank lines only.
const Other = "other"

// Languages returns the names of the known languages, sorted; Other is not among them.
func Languages() []string {
	l := make([]string, 0, len(syntaxes))
	for _, s := range syntaxes {
		l = append(l, s.name)
	}
	slices.Sort(l)
	return l
}

// syntaxFor finds the syntax by the file name, then by the lower-case extension; nil for an unknown file.
func syntaxFor(name string) *syntax {
	base := path.Base(name)
	if s := byName[base]; s != nil {
		return s
	}
	return byExt[strings.ToLower(path.Ext(base))]
}

// Programming reports whether lang is a programming language: every language with comment detection except
// markdown. Text, JSON and Other are none; YAML, TOML, HTML, CSS, SCSS, SQL, Dockerfile and Makefile are.
func Programming(lang string) bool {
	for _, s := range syntaxes {
		if s.name == lang {
			return !s.plain && !s.documentation
		}
	}
	return false
}
