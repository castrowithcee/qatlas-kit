package snippets

import (
	"regexp"
	"strings"
)

// hereDoc is a here-document whose text begins at the next line.
type hereDoc struct {
	end string
	// plain is a mark without quotes: the shell replaces $ and ` in the text. tabs drops the tabs that start a line.
	plain, tabs bool
}

var hereMark = regexp.MustCompile("^(<<(-?)[ \t]*(?:'([^'\n]+)'|\"([^\"$\\\\`\n]+)\"|(\\\\?)([\\w.-]+)))(?:[ \t\n;&|<>()]|$)")

// readAsCode finds what a shell that takes a comment for words would read as a quote, an escape, an expansion, a group,
// a pattern, a here-document or an entry of its history, so that the next lines may stand somewhere else than they do.
var readAsCode = regexp.MustCompile("['\"`\\\\$(){}\\[\\]<]|![^ \t]")

// numberTest finds the comparisons of [[ ]] that take their operands as arithmetic.
var numberTest = regexp.MustCompile(`[ \t\n]-(?:eq|ne|lt|le|gt|ge)[ \t\n]`)

// sh reads commands up to the end or, where nested, up to the ) that ends the substitution.
func (r *reader) sh(nested bool) {
	depth := 0
	start := true // a word starts here, so # begins a comment
	var docs []hereDoc
	leaveIndex := func() {}
	defer func(word int) { leaveIndex(); r.word = word }(r.word)
	for !r.done() {
		rest, from, atStart := r.rest(), r.at, start
		start = false
		if atStart {
			r.word = r.at
		}
		c := rest[0]
		switch {
		case isControl(c):
			r.lose("a control character")
			r.take(1)
		case r.has("\\\n"):
			start = atStart
			r.joinLines()
		case c == '\\':
			r.take(2)
		case c == '\n':
			start = true
			r.take(1)
			r.hereDocs(docs, nested)
			docs = nil
		case isBlank(c), c == ';', c == '&', c == '|', c == '>':
			start = true
			r.take(1)
		case c == '#' && atStart:
			end := r.lineEnd()
			if text := r.src[r.at:end]; r.comment == "" && readAsCode.MatchString(text) {
				r.comment = text
			}
			if nested && oldBash(r.src[r.at:end]) {
				r.lose("quotes in a comment in $( )")
			}
			r.skip(end, "a comment", true)
		case c == '\'':
			r.singleQuoted()
		case c == '"':
			r.doubleQuoted()
		case c == '`':
			r.backticks()
		case c == '$':
			if len(docs) > 0 && r.has("$(") {
				r.lose("a substitution between a here-document and its text")
			}
			r.dollar(false)
		case r.has("<<<"):
			start = true
			r.take(3)
		case r.has("<<"):
			m := hereMark.FindStringSubmatch(rest)
			if m == nil || hasMark(rest, len(m[0])) {
				r.lose("a here-document with an unusual mark")
				r.take(2)
				break
			}
			docs = append(docs, hereDoc{end: m[3] + m[4] + m[6], plain: m[5] == "" && m[6] != "", tabs: m[2] != ""})
			r.take(len(m[1]))
		case c == '<':
			start = true
			r.take(1)
		case c == '(':
			if r.has("((") {
				r.lose("((")
			}
			if r.at > 0 && r.src[r.at-1] == '=' {
				// Not every sh has arrays, and after a mistake in one bash 3 goes on with the next line of a value.
				r.lose("an array")
			}
			start = true
			depth++
			r.take(1)
		case c == ')' && nested && depth == 0:
			if len(docs) > 0 {
				r.lose("a here-document without its text")
			}
			r.take(1)
			return
		case c == ')':
			start = true
			depth--
			r.take(1)
		case nested && atStart && r.has("case"):
			// The ) of its patterns would end the substitution here.
			r.lose("case in $( )")
			r.take(4)
		case atStart && r.has("[["):
			// An earlier ]] may stand in quotes.
			test := withoutScripts(rest)
			if end := strings.LastIndex(test, "]]"); end >= 0 {
				test = test[:end]
			}
			if numberTest.MatchString(test) {
				r.lose("a number comparison in [[ ]]")
			}
			r.take(2)
		case c == '[' && r.at > 0 && nameByte(r.src[r.at-1]):
			// bash takes name[...]= as an arithmetic index, in which it runs commands.
			leaveIndex()
			leaveIndex = r.enter("an index in [ ]")
			r.take(1)
		case c == ']':
			leaveIndex()
			leaveIndex = func() {}
			r.take(1)
		case !r.placeholder():
			r.take(1)
		}
		if len(docs) > 0 && c != '\\' && strings.Contains(r.src[from:r.at], "\n") {
			r.lose("a line break between a here-document and its text")
			r.refuseFrom(from)
		}
	}
	if nested {
		r.lose("an open $(")
	}
}

// oldBash reports whether bash 3, which is sh on macOS, may read s as code though it is a comment or a
// here-document, as it does in a substitution.
func oldBash(s string) bool { return strings.ContainsAny(s, "'\"`()\\") }

// hereDocs reads the texts of docs, which begin here.
func (r *reader) hereDocs(docs []hereDoc, nested bool) {
	for _, d := range docs {
		for !r.done() {
			end := r.lineEnd()
			line := r.src[r.at:end]
			if line == d.end || d.tabs && strings.TrimLeft(line, "\t") == d.end {
				r.take(len(line) + 1)
				break
			}
			if d.plain && !closedLine(line) || nested && oldBash(line) {
				r.lose("a here-document whose end depends on the shell")
			}
			r.skip(end, "a here-document", true)
			r.take(1)
		}
	}
}

// hasMark reports whether a placeholder begins in the first n bytes of s.
func hasMark(s string, n int) bool {
	for i := range n {
		if markAt(s[i:]) != "" {
			return true
		}
	}
	return false
}

// closedLine reports whether nothing in line of a here-document goes on in the next one, so that the next one can
// hold the mark.
func closedLine(line string) bool {
	sub := reader{src: line}
	sub.expanded(false)
	return sub.lost == "" && !strings.HasSuffix(line, `\`)
}

func (r *reader) singleQuoted() {
	defer r.quoted('\'')()
	from := r.at
	r.take(1)
	for !r.done() {
		if r.src[r.at] == '\'' {
			r.take(1)
			return
		}
		if !r.placeholder() {
			r.take(1)
		}
	}
	r.lose("an open quote")
	r.refuseFrom(from)
}

func (r *reader) doubleQuoted() {
	defer r.quoted('"')()
	from := r.at
	r.take(1)
	r.expanded(true)
	if r.lost != "" {
		r.refuseFrom(from)
	}
}

// outside takes a placeholder in double quotes so that its value stands outside of them: they end before it and begin
// again after it. A pair with nothing in it is left out. opened is the length of the text after the last opening quote.
func (r *reader) outside(opened int) bool {
	if markAt(r.rest()) == "" {
		return false
	}
	if len(r.text) == opened {
		r.text = r.text[:opened-1]
	} else {
		r.text = append(r.text, '"')
	}
	r.placeholder()
	r.text, r.fresh = append(r.text, '"'), false
	return true
}

// expanded reads text in which the shell replaces only $ and `, up to the closing " where quoted, else to the end.
func (r *reader) expanded(quoted bool) {
	opened, again := len(r.text), false // again: outside has opened the quotes
	for !r.done() {
		switch c := r.src[r.at]; {
		case c == '\\':
			if r.has("\\\n") && r.at > 0 && r.src[r.at-1] == '$' {
				r.lose("an escaped line break after $")
			}
			r.take(2)
		case c == '"' && quoted:
			if again && len(r.text) == opened {
				r.text = r.text[:opened-1]
				r.at++
				r.fresh = true
			} else {
				r.take(1)
			}
			return
		case c == '$':
			leave := r.enter(inQuotes)
			r.dollar(true)
			leave()
		case c == '`':
			r.backticks()
		case quoted && r.outside(opened):
			opened, again = 1, true
		case !r.placeholder():
			r.take(1)
		}
	}
	if quoted {
		r.lose("an open quote")
	}
}

// backticks reads up to the next backtick without a backslash, which ends them whatever quotes stand between.
func (r *reader) backticks() {
	r.take(1)
	end := r.at
	for end < len(r.src) && r.src[end] != '`' {
		if r.src[end] == '\\' {
			end++
		}
		end++
	}
	if end >= len(r.src) {
		r.lose("an open backtick")
		end = len(r.src)
	}
	r.skip(end, inQuotes, true)
	r.take(1)
}

func (r *reader) dollar(quoted bool) {
	rest := r.rest()
	switch {
	case markAt(rest[1:]) != "":
		// $'...' would read escapes in the value, and ${ would begin an expansion.
		defer r.enter("an expansion that $ begins")()
		r.take(1)
		r.placeholder()
	case r.has("$$") && !quoted && markAt(rest[2:]) != "":
		// zsh reads the second $ and the quotes of the value as $' '.
		defer r.enter("an expansion that $ begins")()
		r.take(2)
		r.placeholder()
	case r.has("$(("):
		r.arithmetic()
	case r.has("$("):
		r.take(2)
		r.sh(true)
	case r.has("${"):
		r.parameter(quoted)
	case (r.has("$$'") || r.has(`$$"`)) && !quoted:
		// zsh reads $ and $' ', so \' does not end the quotes there.
		if text, _, _ := strings.Cut(rest[3:], "'"); rest[2] == '\'' && strings.HasSuffix(text, `\`) {
			r.doubt = true
		}
		defer r.enter(inQuotes)()
		r.take(2)
		if r.src[r.at] == '"' {
			r.doubleQuoted()
		} else {
			r.singleQuoted()
		}
	case r.has("$["):
		r.lose("$[")
		r.take(2)
	case r.has("$'") && !quoted:
		// Only some shells read \' in it as a quote that does not end it.
		if text, _, _ := strings.Cut(rest[2:], "'"); strings.HasSuffix(text, `\`) {
			r.lose(`\' in $' '`)
		}
		defer r.enter(inQuotes)()
		r.take(1)
		r.singleQuoted()
	case r.has(`$"`) && !quoted:
		// bash looks up a translation of the whole string.
		defer r.enter(inQuotes)()
		r.take(1)
		r.doubleQuoted()
	case len(rest) > 1 && strings.IndexByte("$#?!@*-0123456789", rest[1]) >= 0:
		r.take(2)
	default:
		r.take(1)
	}
}

// arithmetic reads $(( )). A value in it is an expression, in which some shells run commands.
func (r *reader) arithmetic() {
	defer r.enter("an arithmetic expression")()
	r.take(3)
	for depth := 0; !r.done(); {
		switch c := r.src[r.at]; {
		case c == ')' && depth == 0:
			if !r.has("))") {
				r.lose("$((")
			}
			r.take(2)
			return
		case c == '(':
			depth++
			r.take(1)
		case c == ')':
			depth--
			r.take(1)
		case c == '\'' || c == '"' || c == '\\':
			r.lose("quotes in an arithmetic expression")
			r.take(1)
		case c == '$':
			r.dollar(true)
		case c == '`':
			r.backticks()
		case !r.placeholder():
			r.take(1)
		}
	}
	r.lose("an open $((")
}

// parameter reads ${ }.
func (r *reader) parameter(quoted bool) {
	defer r.enter("a parameter expansion")()
	r.take(2)
	if r.done() || isBlank(r.src[r.at]) || r.src[r.at] == '|' {
		r.lose("a command in ${ }")
	}
	for !r.done() {
		switch c := r.src[r.at]; {
		case c == '}':
			r.take(1)
			return
		case c == '\\':
			if r.has("\\\n") {
				r.lose("an escaped line break in ${ }")
			}
			r.take(2)
		case quoted && (c == '\'' || c == '"'):
			r.lose("quotes in a quoted ${ }")
			r.take(1)
		case c == '\'':
			r.singleQuoted()
		case c == '"':
			r.doubleQuoted()
		case c == '$':
			r.dollar(quoted)
		case c == '`':
			r.backticks()
		case !r.placeholder():
			r.take(1)
		}
	}
	r.lose("an open ${")
}
