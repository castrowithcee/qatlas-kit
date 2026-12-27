package snippets

import (
	"regexp"
	"strings"
)

var (
	hereHead = regexp.MustCompile(`^[ \t]*\n`)
	// verbatim is the mark after which PowerShell hands the rest of the line on as it is.
	verbatim = regexp.MustCompile("^[-\u2013\u2014\u2015]{2}%")
)

// ps reads commands up to the end or, where nested, up to the ) that ends the subexpression.
func (r *reader) ps(nested bool) {
	depth := 0
	start := true // a token starts here for sure, so # begins a comment
	for !r.done() {
		rest, atStart := r.rest(), start
		start = false
		c := rest[0]
		kind, size := quoteAt(rest)
		switch {
		case isControl(c):
			r.lose("a control character")
			r.take(1)
		case kind == '\'':
			r.psSingleQuoted(size)
		case kind == '"':
			r.psDoubleQuoted(size)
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

// psSingleQuoted reads a string in single quotes of size bytes. A doubled quote reads as an end and a new start,
// which comes to the same.
func (r *reader) psSingleQuoted(size int) {
	r.take(size)
	end := r.at
	for end < len(r.src) {
		if kind, n := quoteAt(r.src[end:]); kind == '\'' {
			r.skip(end, inQuotes, false)
			r.take(n)
			return
		}
		end++
	}
	r.lose("an open quote")
	r.skip(end, inQuotes, false)
}

func (r *reader) psDoubleQuoted(size int) {
	defer r.enter(inQuotes)()
	r.take(size)
	r.psExpanded(true)
}

// psExpanded reads text in which PowerShell replaces only $ and `, up to the closing quote where quoted, else to
// the end.
func (r *reader) psExpanded(quoted bool) {
	for !r.done() {
		kind, size := quoteAt(r.rest())
		switch c := r.src[r.at]; {
		case c == '`':
			r.takeEscaped()
		case kind == '"' && quoted:
			r.take(size)
			return
		case c == '$':
			r.psDollar(true)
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
