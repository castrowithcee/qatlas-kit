package codemetrics

import (
	"slices"
	"strings"
)

// controlWords are never the name of a function, so "if (x) {" is no function head.
var controlWords = []string{"if", "else", "elseif", "elif", "for", "foreach", "while", "do", "switch", "catch", "try",
	"finally", "synchronized", "when", "using", "lock", "fixed", "unsafe", "return", "new", "match", "loop", "guard",
	"defer", "sizeof", "typeof", "throw", "await", "in", "is", "as"}

// stripAttrs drops annotations at the start of the head: "@Name(...)", "[Name(...)]" or "#[name(...)]".
func (l *braceLang) stripAttrs(head []tok) []tok {
	for l.attrs != "" && len(head) > 0 && head[0].text == l.attrs[:1] {
		n := l.attrLen(head)
		if n == 0 {
			break
		}
		head = head[n:]
	}
	return head
}

// attrLen is the number of tokens of the annotation at the start of the head, 0 if it is none.
func (l *braceLang) attrLen(head []tok) int {
	i := 1
	switch l.attrs {
	case "@":
		if i < len(head) && isWordStart(head[i].text) {
			i++
			for i+1 < len(head) && head[i].text == "." && isWordStart(head[i+1].text) {
				i += 2
			}
		}
		if i < len(head) && head[i].text == "(" {
			i = groupEnd(head, i)
		}
		return i
	case "[":
		return groupEnd(head, 0)
	}
	if i < len(head) && head[i].text == "!" {
		i++
	}
	if i < len(head) && head[i].text == "[" {
		return groupEnd(head, i)
	}
	return 0
}

// groupEnd is the index after the bracket group that opens at i.
func groupEnd(head []tok, i int) int {
	d := 0
	for ; i < len(head); i++ {
		switch head[i].text {
		case "(", "[":
			d++
		case ")", "]":
			if d--; d == 0 {
				return i + 1
			}
		}
	}
	return len(head)
}

// keywordFunc finds "function name(", "fun name(", "fn name(" and "func name(". An anonymous function is
// named by the variable it is assigned to, if any.
func (l *braceLang) keywordFunc(head []tok) (string, int, bool) {
	d := depths(head)
	// Both tables keep a head full of function words from being read once per word.
	eqs, angles := equalsBefore(head, d), angleEnds(head)
	// The last word wins: without ";" the head may still hold an expression body before it.
	for j := len(head) - 1; j >= 0; j-- {
		t := head[j]
		if d[j] != 0 || j > 0 && head[j-1].text == "." {
			continue
		}
		switch {
		case slices.Contains(l.funcKw, t.text):
			if name, ok := l.nameAfter(head, j+1, angles); ok {
				return name, j, !l.exprBody || !hasExprBody(head, d, j)
			}
			if name, at := assignedName(head, eqs[j]); l.arrow && name != "" {
				return name, at, true
			}
		case slices.Contains(l.selfNamed, t.text) && hasCall(head[j+1:]):
			return t.text, j, true
		}
	}
	return "", 0, false
}

// hasCall reports whether the tokens start with "(", maybe after "?" or "!" of a failable initializer.
func hasCall(toks []tok) bool {
	for len(toks) > 0 && (toks[0].text == "?" || toks[0].text == "!") {
		toks = toks[1:]
	}
	return len(toks) > 0 && toks[0].text == "("
}

// nameAfter reads the name behind a function word: generics, a dotted receiver, then the "(" of the parameters.
func (l *braceLang) nameAfter(head []tok, k int, angles []int) (string, bool) {
	if k < len(head) && head[k].text == "*" {
		k++
	}
	k = past(angles, k)
	name := ""
	for k < len(head) && isWordStart(head[k].text) {
		name = head[k].text
		if k+1 < len(head) && head[k+1].text == "." {
			k += 2
			continue
		}
		k++
		break
	}
	k = past(angles, k)
	return name, name != "" && k < len(head) && head[k].text == "("
}

// angleEnds gives for each "<" of the head the index after its ">", the length of the head without one, and
// for every other token its own index.
func angleEnds(head []tok) []int {
	ends := make([]int, len(head))
	var open []int
	for i, t := range head {
		ends[i] = i
		switch t.text {
		case "<":
			open = append(open, i)
		case ">":
			if n := len(open); n > 0 {
				ends[open[n-1]], open = i+1, open[:n-1]
			}
		}
	}
	for _, i := range open {
		ends[i] = len(head)
	}
	return ends
}

// past is skipAngles with the table of angleEnds.
func past(angles []int, k int) int {
	if k < len(angles) {
		return angles[k]
	}
	return k
}

// skipAngles moves k past a generic list "<...>" at k.
func skipAngles(head []tok, k int) int {
	if k >= len(head) || head[k].text != "<" {
		return k
	}
	for d := 0; k < len(head); k++ {
		switch head[k].text {
		case "<":
			d++
		case ">":
			if d--; d == 0 {
				return k + 1
			}
		}
	}
	return k
}

// hasExprBody reports whether "=" follows the parameter list of the function word at j, as in "fun f() = x".
func hasExprBody(head []tok, d []int, j int) bool {
	for k := j + 1; k < len(head); k++ {
		if d[k] == 0 && head[k].text == "=" {
			return true
		}
	}
	return false
}

// equalsBefore gives for each index of the head the last "=" outside of brackets before it, -1 without one.
func equalsBefore(head []tok, d []int) []int {
	eqs, eq := make([]int, len(head)), -1
	for i, t := range head {
		eqs[i] = eq
		if d[i] == 0 && t.text == "=" {
			eq = i
		}
	}
	return eqs
}

// assignedName is the variable of "const name = function (...)" or "name = (...) =>" with the token index of
// its start: the last "=" before the function, at eq, names it, so statements without ";" do not mix.
func assignedName(head []tok, eq int) (string, int) {
	if eq < 1 || !isWordStart(head[eq-1].text) {
		return "", 0
	}
	i := eq - 1
	for i >= 2 && head[i-1].text == "." && isWordStart(head[i-2].text) {
		i -= 2
	}
	if i >= 2 && head[i-1].text == ":" && isWordStart(head[i-2].text) {
		return head[i-2].text, i - 2 // "name: Type = ..."
	}
	var name strings.Builder
	for _, t := range head[i:eq] {
		name.WriteString(t.text)
	}
	return name.String(), i
}

// arrowFunc finds "name = (...) => {", which has no word of its own.
func (l *braceLang) arrowFunc(head []tok) (string, int, bool) {
	at := slices.IndexFunc(head, func(t tok) bool { return t.text == "=>" })
	if !l.arrow || at < 0 {
		return "", 0, false
	}
	name, i := assignedName(head, equalsBefore(head, depths(head))[at])
	return name, i, name != ""
}

// namedFunc finds "name(...) {": a method, or a function with a return type in front of its name.
func (l *braceLang) namedFunc(head []tok) (string, int, bool) {
	p := nameIndex(head)
	if !l.named || p < 1 || !isWordStart(head[p-1].text) || slices.Contains(controlWords, head[p-1].text) ||
		slices.Contains(l.funcKw, head[p-1].text) {
		return "", 0, false
	}
	d := depths(head)
	for k := range p {
		if d[k] == 0 && head[k].text == "=" {
			return "", 0, false
		}
	}
	return qualifiedName(head, p)
}

// qualifiedName reads "A::b" or "A::~A" in front of the "(" after index p, and refuses a call "new A(" or "x.a(".
func qualifiedName(head []tok, p int) (string, int, bool) {
	q := p - 1
	for q >= 2 && head[q-1].text == "::" && isWordStart(head[q-2].text) {
		q -= 2
	}
	if q > 0 && (head[q-1].text == "new" || head[q-1].text == ".") {
		return "", 0, false
	}
	var parts []string
	for _, t := range head[q:p] {
		if t.text != "::" {
			parts = append(parts, t.text)
		}
	}
	name := strings.Join(parts, ".")
	if q > 0 && head[q-1].text == "~" {
		name, q = "~"+name, q-1
	}
	return name, q, true
}

// nameIndex is the index after the name in front of the first "(", where a generic list "<T>" is skipped;
// -1 if there is no "(".
func nameIndex(head []tok) int {
	open := slices.IndexFunc(head, func(t tok) bool { return t.text == "(" })
	p := open
	if open > 0 && head[open-1].text == ">" {
		for p = open - 1; p > 0 && head[p].text != "<"; p-- {
		}
	}
	return p
}

// typeHead finds "class Name", "impl Trait for Name" and the like; the name is "" where it adds nothing.
func (l *braceLang) typeHead(head []tok) (string, bool) {
	d := depths(head)
	angle := 0
	for j, t := range head {
		switch t.text {
		case "<":
			angle++
		case ">":
			angle--
		}
		if d[j] != 0 || angle != 0 || !slices.Contains(l.typeKw, t.text) || !l.typeAt(head, j) {
			continue
		}
		if slices.Contains(l.transparent, t.text) {
			return "", true
		}
		return typeName(t.text, head[j+1:]), true
	}
	return "", false
}

// typeAt keeps "where T : class", "Foo.class" and "Foo::class" from being taken for a type head.
func (l *braceLang) typeAt(head []tok, j int) bool {
	if j > 0 && slices.Contains([]string{":", ",", "<", ".", "::"}, head[j-1].text) {
		return false
	}
	return j+1 >= len(head) || head[j+1].text != "."
}

func typeName(kw string, rest []tok) string {
	rest = rest[skipAngles(rest, 0):]
	if len(rest) > 0 && (rest[0].text == "class" || rest[0].text == "struct") {
		rest = rest[1:]
	}
	name := lastOfPath(rest)
	if kw == "impl" {
		if i := slices.IndexFunc(rest, func(t tok) bool { return t.text == "for" }); i >= 0 {
			name = lastOfPath(rest[i+1:])
		}
	}
	return name
}

// lastOfPath reads "a::b::C<T>" or "a.b.C" and gives the last name, "" if the tokens do not start with a name.
func lastOfPath(toks []tok) string {
	name := ""
	for i := 0; i < len(toks) && isWordStart(toks[i].text); {
		name = toks[i].text
		if i = skipAngles(toks, i+1); i < len(toks) && (toks[i].text == "::" || toks[i].text == ".") {
			i++
			continue
		}
		break
	}
	return name
}

// shellFunc finds "name() {" and "function name {", also across the line break before the brace.
func (l *braceLang) shellFunc(head []tok) (string, int, bool) {
	toks := head
	if len(toks) > 0 && toks[0].text == "function" {
		toks = toks[1:]
		if len(toks) == 3 && toks[1].text == "(" && toks[2].text == ")" {
			toks = toks[:1]
		}
		return nameOnly(toks, 1)
	}
	return nameOnly(toks, 3)
}

// nameOnly accepts a lone name, or "name ( )" for n of 3.
func nameOnly(toks []tok, n int) (string, int, bool) {
	if len(toks) != n || !isWordStart(toks[0].text) || n == 3 && (toks[1].text != "(" || toks[2].text != ")") {
		return "", 0, false
	}
	return toks[0].text, 0, true
}
