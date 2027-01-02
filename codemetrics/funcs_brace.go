package codemetrics

import (
	"errors"
	"slices"
)

// braceLang describes how functions look in one language with curly braces: function heads are found by their
// words and the end by the depth of the braces. It is an approximation: macros, preprocessor tricks and unusual
// syntax are not understood.
type braceLang struct {
	// funcKw are the words that introduce a function: "function", "fun", "fn", "func".
	funcKw []string
	// selfNamed are words that are the whole name of a function, such as Swift "init".
	selfNamed []string
	// typeKw are the words that open a type, transparent the ones whose name is not part of a method name.
	typeKw, transparent []string
	// typeFirst tries a type head before "name(...)" as a function head, as C and C++ need the reverse.
	typeFirst bool
	// named lets "name(...) {" be a function head; arrow lets "name = (...) => {" be one too.
	named, arrow bool
	// branches are the words and symbols that add one to the complexity, ternary counts "? :".
	branches []string
	ternary  bool
	// matchWord opens a block of arms, counted by arrow; csharp has no word, the block follows "switch".
	matchWord, arrowOp string
	// attrs strips leading annotations: "@", "[" or "#[".
	attrs string
	// exprBody refuses a head with "=" after the parameters, a Kotlin "fun f() = ...".
	exprBody bool
	// directives skips lines starting with "#", shell makes a newline end a command.
	directives, shell bool
}

type scopeKind uint8

const (
	scopeBlock scopeKind = iota
	scopeType
	scopeFunc
	scopeMatch
	// scopeInline is a "{" inside parentheses, an object literal or a closure body: it is part of the head.
	scopeInline
)

type scope struct {
	kind scopeKind
	// name is the name of a type scope; prefix joins the type names of this scope and all around it.
	name, prefix string
	// saved is the head of the call a callback body sits in; it comes back at the end of the body.
	saved *stmtHead
}

// stmtHead is the words since the last ";", "{" or "}", with the depth of "(" and "[" at their end.
type stmtHead struct {
	toks  []tok
	depth int
}

func (h *stmtHead) add(t tok) {
	switch t.text {
	case "(", "[":
		h.depth++
	case ")", "]":
		h.depth--
	}
	h.toks = append(h.toks, t)
}

func (h *stmtHead) reset() { h.toks, h.depth = h.toks[:0], 0 }

// funcWalk is the state while the tokens of one file are read.
type funcWalk struct {
	l       *braceLang
	path    string
	toks    []tok
	stack   []scope
	head    stmtHead
	funcs   []Func
	cur     int // index of the open function, -1 outside of one
	pending int // "?" waiting for its ":"
}

// maxNesting bounds the open braces, as each one keeps a scope; the parser for Go has the same bound.
const maxNesting = 100_000

var (
	errUnbalanced = errors.New("the braces do not balance")
	errNesting    = errors.New("the braces are nested too deeply")
)

func (l *braceLang) finder(syn *syntax, path string, src []byte) ([]Func, error) {
	w := &funcWalk{l: l, path: path, toks: codeTokens(syn, l, src), cur: -1}
	for i, t := range w.toks {
		var err error
		switch t.text {
		case "{":
			w.open(t)
		case "}":
			err = w.close(t)
		case ";", ";;":
			w.endStatement(t)
		case newline:
			w.endLine()
		default:
			w.head.add(t)
		}
		if err == nil && len(w.stack) > maxNesting {
			err = errNesting
		}
		if err != nil {
			return nil, err
		}
		w.count(i)
	}
	if len(w.stack) != 0 {
		return nil, errUnbalanced
	}
	return w.funcs, nil
}

func (w *funcWalk) endStatement(t tok) {
	w.head.reset()
	w.pending = 0
	if t.text == ";;" {
		w.count(-1)
	}
}

// endLine ends a shell command, except between "name()" and its "{" on the next line.
func (w *funcWalk) endLine() {
	if _, _, ok := w.l.shellFunc(w.head.toks); !ok {
		w.head.reset()
	}
}

func (w *funcWalk) open(t tok) {
	if w.head.depth > 0 {
		w.openInParens(t)
		return
	}
	sc, fn := scope{kind: scopeBlock}, (*Func)(nil)
	prefix := ""
	if len(w.stack) > 0 {
		prefix = w.stack[len(w.stack)-1].prefix
	}
	if w.cur >= 0 {
		if w.l.isMatch(w.head.toks) {
			sc.kind = scopeMatch
		}
	} else if f, s, ok := w.l.classify(w.head, prefix); ok {
		sc, fn = s, f
	}
	if fn != nil {
		fn.Path, fn.Complexity = w.path, 1
		w.funcs, w.cur = append(w.funcs, *fn), len(w.funcs)
	}
	sc.prefix = qualify(prefix, sc.name)
	w.stack = append(w.stack, sc)
	w.head.reset()
	w.pending = 0
}

// openInParens opens a "{" inside parentheses: the body of a callback is a block of its own, anything else
// (an object in the parameters) stays in the head.
func (w *funcWalk) openInParens(t tok) {
	sc := scope{kind: scopeInline}
	if len(w.stack) > 0 {
		sc.prefix = w.stack[len(w.stack)-1].prefix
	}
	if prev := w.head.toks[len(w.head.toks)-1].text; prev == "=>" || prev == ")" || prev == "->" {
		// The head moves into the scope without a copy, as a copy per callback would be quadratic.
		w.head.add(t)
		saved := w.head
		sc.kind, sc.saved = scopeBlock, &saved
		w.head, w.pending = stmtHead{}, 0
	} else {
		w.head.add(t)
	}
	w.stack = append(w.stack, sc)
}

func (w *funcWalk) close(t tok) error {
	if len(w.stack) == 0 {
		return errUnbalanced
	}
	top := w.stack[len(w.stack)-1]
	w.stack = w.stack[:len(w.stack)-1]
	if top.kind == scopeInline {
		w.head.add(t)
		return nil
	}
	if top.saved != nil {
		w.head, w.pending = *top.saved, 0
		w.head.add(t)
		return nil
	}
	if top.kind == scopeFunc {
		w.funcs[w.cur].End, w.cur = t.line, -1
	}
	w.head.reset()
	w.pending = 0
	return nil
}

// count adds the branch of token i to the open function, if it is one. i is -1 for a ";;" of shell.
func (w *funcWalk) count(i int) {
	if w.cur < 0 {
		return
	}
	l, f := w.l, &w.funcs[w.cur]
	if i < 0 {
		f.Complexity++
		return
	}
	text, prev := w.toks[i].text, ""
	if i > 0 {
		prev = w.toks[i-1].text
	}
	switch {
	case prev == ".":
		return
	case slices.Contains(l.branches, text):
		f.Complexity++
	case l.ternary && text == "?" && w.ternaryAt(i):
		w.pending++
	case text == ":" && w.pending > 0:
		w.pending--
		f.Complexity++
	case l.arrowOp != "" && text == l.arrowOp && w.inMatch() && !slices.Contains([]string{"_", "default", "else"}, prev):
		f.Complexity++
	}
}

// ternaryAt tells a "?" that starts a conditional from one of an optional type, "x?: T" or "T?)".
func (w *funcWalk) ternaryAt(i int) bool {
	return i+1 < len(w.toks) && !slices.Contains([]string{":", ")", ",", ";", "=", ">", "?", "->"}, w.toks[i+1].text)
}

func (w *funcWalk) inMatch() bool {
	return len(w.stack) > 0 && w.stack[len(w.stack)-1].kind == scopeMatch
}

// isMatch reports whether the head opens a block of arms.
func (l *braceLang) isMatch(head []tok) bool {
	if l.matchWord == "" {
		return len(head) > 1 && head[len(head)-1].text == "switch" && l.arrowOp != ""
	}
	return slices.ContainsFunc(head, func(t tok) bool { return t.text == l.matchWord })
}

// classify reads the head before a "{" outside of a function: a function (with its Func), a type, or a block.
// prefix is the type names around it.
func (l *braceLang) classify(h stmtHead, prefix string) (*Func, scope, bool) {
	// A head with open parentheses is no declaration; annotations in front are balanced.
	head := l.stripAttrs(h.toks)
	if len(head) == 0 || h.depth != 0 {
		return nil, scope{}, false
	}
	if l.shell {
		if name, anchor, ok := l.shellFunc(head); ok {
			return newFunc(head, prefix, name, anchor), scope{kind: scopeFunc}, true
		}
		return nil, scope{}, false
	}
	order := []func([]tok) (string, int, bool){l.keywordFunc, l.arrowFunc, l.namedFunc}
	if l.typeFirst {
		if name, ok := l.typeHead(head); ok {
			return nil, scope{kind: scopeType, name: name}, true
		}
	}
	for _, find := range order {
		if name, anchor, ok := find(head); ok {
			return newFunc(head, prefix, name, anchor), scope{kind: scopeFunc}, true
		}
	}
	if name, ok := l.typeHead(head); ok {
		return nil, scope{kind: scopeType, name: name}, true
	}
	return nil, scope{}, false
}

func newFunc(head []tok, prefix, name string, anchor int) *Func {
	for anchor > 0 && head[anchor-1].line == head[anchor].line {
		anchor--
	}
	return &Func{Name: qualify(prefix, name), Start: head[anchor].line}
}

// depths gives the depth of "(" and "[" before each token of the head.
func depths(head []tok) []int {
	d, out := 0, make([]int, len(head))
	for i, t := range head {
		out[i] = d
		switch t.text {
		case "(", "[":
			d++
		case ")", "]":
			d--
		}
	}
	return out
}
