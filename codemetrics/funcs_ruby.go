package codemetrics

import (
	"regexp"
	"slices"
	"strings"
)

var (
	rbBranch = []string{"if", "elsif", "unless", "while", "until", "when", "rescue", "and", "or"}
	// rbDef reads the name after "def"; the last group is set for the endless form "def x = ...".
	rbDef   = regexp.MustCompile(`^\s*([^\s(;]+)(?:\s*\([^)]*\))?\s*(=[^=~>])?`)
	rbClass = regexp.MustCompile(`^\s*([A-Za-z_][\w:]*)`)
	// rbStart are the words after which an "if" is no modifier but opens a block that needs an "end".
	rbStart = []string{"", ";", "=", "(", "|", "&", "{", "return", "then", "else", "and", "or", "not", "do"}
)

type rbScope struct {
	def   bool
	name  string
	start int
	// inDef and class describe this scope and all around it, so that a def does not search a deep stack.
	inDef bool
	class string
}

type rbScan struct {
	path  string
	lines []srcLine
	sums  []int
	stack []rbScope
	funcs []Func
}

// rubyFuncs finds methods by counting the keywords that need an "end". Blocks and nested methods count to the
// method around them.
// shortcut: no heredocs, regex or %-literals with keywords, and an unclosed method is dropped; upgrade with a parser.
func rubyFuncs(syn *syntax, path string, src []byte) ([]Func, error) {
	r := &rbScan{path: path, lines: maskLines(syn, src)}
	r.sums = branchSums(r.lines, rbBranch, "&&", "||", " ? ")
	for n, l := range r.lines {
		r.line(n+1, l.code)
	}
	return r.funcs, nil
}

func (r *rbScan) line(n int, code string) {
	loop := false // a "do" after while, until or for belongs to it
	ws := words(code)
	for i, w := range ws {
		switch w.s {
		case "end":
			r.pop(n)
		case "def":
			// A header ends before the next "def", so that many on one line do not each read the rest of it.
			end := len(code)
			if k := slices.IndexFunc(ws[i+1:], func(x word) bool { return x.s == "def" }); k >= 0 {
				end = ws[i+1+k].at
			}
			r.def(n, code[w.at+len(w.s):end])
		case "class", "module":
			name := ""
			if m := rbClass.FindStringSubmatch(code[w.at+len(w.s):]); m != nil {
				name = m[1][strings.LastIndex(m[1], ":")+1:]
			}
			r.push(rbScope{}, name)
		case "begin", "case":
			r.push(rbScope{}, "")
		case "if", "unless", "while", "until":
			if slices.Contains(rbStart, prevToken(code[:w.at])) {
				r.push(rbScope{}, "")
				loop = loop || w.s == "while" || w.s == "until"
			}
		case "for":
			r.push(rbScope{}, "")
			loop = true
		case "do":
			if !loop {
				r.push(rbScope{}, "")
			}
			loop = false
		}
	}
}

// prevToken is the word or the character before the end of s, "" at the start of a line.
func prevToken(s string) string {
	s = strings.TrimRight(s, " \t")
	i := len(s)
	for i > 0 && isIdent(s[i-1]) {
		i--
	}
	if i == len(s) && i > 0 {
		i--
	}
	return s[i:]
}

// push opens a scope; class is the name of the class or module it opens, if any.
func (r *rbScan) push(s rbScope, class string) {
	if len(r.stack) > 0 {
		top := r.stack[len(r.stack)-1]
		s.inDef, s.class = top.inDef, top.class
	}
	s.inDef = s.inDef || s.def
	if class != "" {
		s.class = qualify("", class)
	}
	r.stack = append(r.stack, s)
}

func (r *rbScan) def(n int, rest string) {
	m := rbDef.FindStringSubmatch(rest)
	if m == nil {
		return
	}
	var top rbScope
	if len(r.stack) > 0 {
		top = r.stack[len(r.stack)-1]
	}
	if top.inDef {
		if m[2] == "" {
			r.push(rbScope{}, "")
		}
		return
	}
	name := qualify(top.class, m[1][strings.LastIndex(m[1], ".")+1:])
	if m[2] != "" {
		r.emit(name, n, n)
		return
	}
	r.push(rbScope{def: true, name: name, start: n}, "")
}

func (r *rbScan) pop(n int) {
	if len(r.stack) == 0 {
		return
	}
	top := r.stack[len(r.stack)-1]
	r.stack = r.stack[:len(r.stack)-1]
	if top.def {
		r.emit(top.name, top.start, n)
	}
}

func (r *rbScan) emit(name string, start, end int) {
	r.funcs = append(r.funcs, Func{Path: r.path, Name: name, Start: start, End: end,
		Complexity: 1 + r.sums[end] - r.sums[start-1]})
}
