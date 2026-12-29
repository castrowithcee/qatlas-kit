package snippets

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	hereHead = regexp.MustCompile(`^[ \t]*\n`)
	// verbatim is the mark after which PowerShell hands the rest of the line on as it is.
	verbatim = regexp.MustCompile("^[-\u2013\u2014\u2015]{2}%")
	// variable is a variable in a string, whose name a value after it would go on.
	variable = regexp.MustCompile(`^\$(?:\$|[\p{L}\p{N}_?:^])[\p{L}\p{N}_?:^]*`)
	// openRune is what may follow `u before a value, which would go on the number of the character.
	openRune = regexp.MustCompile(`^\{[0-9A-Fa-f]*`)
	// label ends a word such as :a, also after a member as in $x::b:a, where PowerShell takes a quote or a
	// backtick for text.
	label = regexp.MustCompile(`:[\p{L}\p{N}_]+$`)
	// beforeString is what may stand before a string that is no part of a word, though a word began before it.
	beforeString = regexp.MustCompile(`^$|,$|^\$[\p{L}\p{N}_:.]*(?:\[[^$"\[\]]*\][\p{L}\p{N}_.]*)*(?:\[|\+?=)$`)
	afterString  = regexp.MustCompile("^[^ \t\n;,)|&]*")
)

// ps reads commands up to the end or, where nested, up to the ) that ends the subexpression.
func (r *reader) ps(nested bool) {
	defer func(word, token int) { r.word, r.token = word, token }(r.word, r.token)
	depth := 0
	start := true // a token starts here for sure, so # begins a comment
	for !r.done() {
		rest, atStart := r.rest(), start
		start = false
		if atStart {
			r.word, r.token = r.at, r.at
		}
		c, from := rest[0], r.at
		kind, size := quoteAt(rest)
		if (kind != 0 || c == '`') && label.MatchString(r.src[r.word:r.at]) {
			r.doubt = true
			if r.psLabelAt() {
				r.lose("quotes or a backtick in a word such as :name")
			}
		}
		if c == '`' && r.psParameterAt() {
			r.lose("a backtick in a word such as -name")
		}
		switch {
		case isControl(c):
			r.lose("a control character")
			r.take(1)
		case kind == '\'':
			r.psSingleQuoted(size)
			r.endToken(from)
		case kind == '"':
			r.psDoubleQuoted(size)
			r.endToken(from)
		case r.has("`\n"):
			start = atStart
			r.joinLines()
		case c == '`':
			r.takeEscaped()
		case r.has(`\{`):
			start = true
			r.at++
			r.take(1)
		case c == '#' && atStart:
			r.skip(r.lineEnd(), "a comment", true)
		case c == '#':
			// After a word it is part of the word, after a string or a variable a comment.
			r.lose("# inside a word")
			r.take(1)
		case r.has("<#"):
			if !atStart {
				r.lose("<# inside a word")
			}
			n := strings.Index(rest[2:], "#>")
			if n < 0 {
				r.lose("an open <#")
				n = len(rest)
			}
			r.skip(min(r.at+2+n, len(r.src)), "a comment", true)
			r.take(2)
		case c == '@':
			r.psAt(atStart)
		case c == '$':
			r.psDollar(!atStart)
			if r.src[r.at-1] == ')' {
				r.endToken(from)
			}
		case verbatim.MatchString(rest):
			end := r.lineEnd()
			if nested || !atStart || strings.ContainsAny(rest[:end-r.at], "'\"`|&@#<>(){}\u2018\u2019\u201a\u201b\u201c\u201d\u201e") {
				r.lose("--%")
			}
			r.skip(end, "the text after --%", false)
		case c == ')' && nested && depth == 0:
			r.take(1)
			return
		case c == ')':
			depth--
			r.take(1)
		case r.placeholder():
		default:
			start = isBlank(c) || c == ';' || c == '(' || c == '{' || c == '|' || c == '&'
			if c == '(' {
				depth++
			}
			r.take(1)
		}
	}
	if nested {
		r.lose("an open $(")
	}
}

// psSingleQuoted reads a string that a single quote of size bytes begins. A doubled quote does not end it.
func (r *reader) psSingleQuoted(size int) {
	defer r.quoted('\'')()
	r.flush()
	from, first := r.at, len(r.parts)
	before := r.src[r.word:from]
	last, _ := utf8.DecodeLastRuneInString(before)
	r.take(size)
	for !r.done() {
		kind, n := quoteAt(r.rest())
		if kind != '\'' {
			if !r.placeholder() {
				r.take(1)
			}
			continue
		}
		r.take(n)
		if kind, n = quoteAt(r.rest()); kind == '\'' {
			r.take(n)
			continue
		}
		r.flush()
		r.close(false)
		if len(r.parts) > first+1 {
			asExpandable(r.parts[first:])
		}
		left, _ := quoteAt(string(last))
		after := afterString.FindString(r.rest())
		switch {
		case left == '"' || kind == '"':
			// The double quotes of the call would make a doubled one of it, which is text.
			r.refuseFrom(from)
		case !beforeString.MatchString(before) && strings.ContainsAny(before+after, "$\"\u201c\u201d\u201e"):
			// In a word with a variable PowerShell takes {0} in a string in single quotes for that variable.
			r.refuseFrom(from)
		}
		return
	}
	r.lose("an open quote")
	r.refuseFrom(from)
}

// psDoubled is a quote in a string in single quotes, which stands for the second character.
var psDoubled = regexp.MustCompile("['\u2018\u2019\u201a\u201b](['\u2018\u2019\u201a\u201b])")

// asExpandable gives the text of a string in single quotes, which parts are, the form it has in double quotes: a call
// puts variables into it.
func asExpandable(parts []part) {
	last := len(parts) - 1
	_, open := quoteAt(parts[0].text)
	_, end := utf8.DecodeLastRuneInString(parts[last].text)
	for i := range parts {
		p := &parts[i]
		if p.kind != 't' {
			continue
		}
		text, before, after := p.text, "", ""
		if i == last {
			text, after = text[:len(text)-end], `"`
		}
		if i == 0 {
			text, before = text[open:], `"`
		}
		p.call = before + psEscape.Replace(psDoubled.ReplaceAllString(text, "$1")) + after
	}
}

func (r *reader) psDoubleQuoted(size int) {
	defer r.quoted('"')()
	from := r.at
	r.take(size)
	r.psExpanded(true)
	r.close(true)
	if r.lost != "" {
		r.refuseFrom(from)
	}
}

// psExpanded reads text in which PowerShell replaces only $ and `, up to the closing quote where quoted, else to
// the end.
func (r *reader) psExpanded(quoted bool) {
	for !r.done() {
		kind, size := quoteAt(r.rest())
		switch c := r.src[r.at]; {
		case r.has("`u"):
			r.take(2)
			r.refuse("the number of a character")
			r.take(len(openRune.FindString(r.rest())))
			r.refuse("the number of a character")
		case c == '`':
			r.takeEscaped()
		case kind == '"' && quoted:
			r.take(size)
			return
		case variable.MatchString(r.rest()):
			r.take(len(variable.FindString(r.rest())))
			r.refuse("the name of a variable")
		case c == '$':
			leave := r.enter(inQuotes)
			r.psDollar(true)
			leave()
		case !r.placeholder():
			r.take(1)
		}
	}
	if quoted {
		r.lose("an open quote")
	}
}

// psDollar reads $ and what belongs to it. inWord is a place in a string or a word, where PowerShell looks for the
// end of $( ) by counting parentheses, also those in quotes and comments.
func (r *reader) psDollar(inWord bool) {
	rest := r.rest()
	switch {
	case markAt(rest[1:]) != "":
		defer r.enter("a variable that $ begins")()
		r.take(1)
		r.placeholder()
	case r.has("$("):
		from := r.at
		if inWord {
			defer r.enter("$( ) inside a word")()
		}
		r.take(2)
		r.ps(true)
		if text := r.src[from:r.at]; inWord && (countedEnd(text) != len(text) || strings.Contains(text, "`(") || strings.Contains(text, "`)")) {
			r.lose("$( ) with single parentheses in quotes or a comment")
		}
	case r.has("${"):
		name, _, ok := strings.Cut(rest[2:], "}")
		if !ok || strings.ContainsAny(name, "\n`{'\"\u2018\u2019\u201a\u201b\u201c\u201d\u201e") {
			r.lose("an unusual name in ${ }")
			r.take(2)
			return
		}
		r.take(len(name) + 3)
	case r.has("$$"):
		r.take(2)
	default:
		r.take(1)
	}
}

// countedEnd is the position after the parenthesis that closes the first one of s, or 0.
func countedEnd(s string) int {
	depth := 0
	for i := range len(s) {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i + 1
			}
		}
	}
	return 0
}

// psAt reads @, which may begin a here-string.
func (r *reader) psAt(atStart bool) {
	rest := r.rest()
	if markAt(rest[1:]) != "" {
		// @'...' would begin a here-string, and @{ a hash table.
		defer r.enter(`an expression that @ begins (\{} keeps {})`)()
		r.take(1)
		r.placeholder()
		return
	}
	if len(rest) == 1 {
		r.take(1)
		return
	}
	kind, size := quoteAt(rest[1:])
	if kind == 0 {
		r.take(1)
		return
	}
	head := hereHead.FindString(rest[1+size:])
	if !atStart || head == "" {
		r.lose("@ before a quote")
		r.take(1)
		return
	}
	// The line break of the head can already be the one before the end.
	body := r.at + 1 + size + len(head) - 1
	for end := body; end < len(r.src); end++ {
		if r.src[end] != '\n' {
			continue
		}
		k, n := quoteAt(r.src[end+1:])
		if k != kind || !strings.HasPrefix(r.src[end+1+n:], "@") {
			continue
		}
		if kind == '"' && !psClosedLines(r.src[body:end]) {
			r.lose("a here-string with $( ) over several lines")
		}
		r.skip(end, inQuotes, false)
		r.take(1 + n + 1)
		return
	}
	r.lose("an open here-string")
	r.skip(len(r.src), inQuotes, false)
}

// psClosedLines reports whether no line of a here-string goes on in the next one, so that each can end it.
func psClosedLines(text string) bool {
	for line := range strings.SplitSeq(text, "\n") {
		sub := reader{src: line}
		sub.psExpanded(false)
		if sub.lost != "" || strings.HasSuffix(line, "`") {
			return false
		}
	}
	return true
}
