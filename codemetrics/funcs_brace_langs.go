package codemetrics

import "strings"

func fields(s string) []string { return strings.Fields(s) }

const baseBranches = "if for while case catch && ||"

// braceLangs holds the function finders of the languages with curly braces. The finders approximate: see
// braceLang.
var braceLangs = map[string]*braceLang{
	"javascript": {funcKw: fields("function"), typeKw: fields("class"), typeFirst: true, named: true, arrow: true,
		branches: fields(baseBranches), ternary: true, attrs: "@"},
	"typescript": {funcKw: fields("function"), typeKw: fields("class interface enum namespace module"),
		transparent: fields("namespace module"), typeFirst: true, named: true, arrow: true,
		branches: fields(baseBranches), ternary: true, attrs: "@"},
	"php": {funcKw: fields("function"), typeKw: fields("class interface trait enum namespace"),
		transparent: fields("namespace"), typeFirst: true, branches: fields(baseBranches + " elseif foreach and or"),
		ternary: true, matchWord: "match", arrowOp: "=>"},
	"java": {typeKw: fields("class interface enum record"), typeFirst: true, named: true,
		branches: fields(baseBranches), ternary: true, attrs: "@"},
	"kotlin": {funcKw: fields("fun"), typeKw: fields("class interface object"), branches: fields("if for while catch && ||"),
		matchWord: "when", arrowOp: "->", attrs: "@", exprBody: true},
	"c": {typeKw: fields("struct union enum"), named: true, branches: fields(baseBranches), ternary: true,
		directives: true},
	"cpp": {typeKw: fields("class struct union enum namespace"), transparent: fields("namespace"), named: true,
		branches: fields(baseBranches), ternary: true, directives: true},
	"csharp": {typeKw: fields("class struct interface enum record namespace"), transparent: fields("namespace"),
		typeFirst: true, named: true, branches: fields(baseBranches + " foreach"), ternary: true, arrowOp: "=>",
		attrs: "[", directives: true},
	"rust": {funcKw: fields("fn"), typeKw: fields("struct enum union trait impl mod"), transparent: fields("mod"),
		branches: fields("if for while loop && ||"), matchWord: "match", arrowOp: "=>", attrs: "#["},
	"swift": {funcKw: fields("func"), selfNamed: fields("init subscript"),
		typeKw: fields("class struct enum protocol extension actor"), branches: fields("if guard for while case catch && ||"),
		ternary: true, attrs: "@"},
	"shell": {shell: true, branches: fields("if elif for while until select && ||")},
}
