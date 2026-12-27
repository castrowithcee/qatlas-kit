package snippets

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// inQuotes is the place whose placeholders are an ErrQuoted; every other place gives an ErrPosition.
const inQuotes = "quotes"

// reader splits a command into text and placeholders. It follows the quotes, comments and here-documents of the
// shell only as far as it needs to know where a placeholder stands. Where it does not follow the shell for sure, or
// where shells differ, it is lost: it reads on, but refuses every later placeholder.
type reader struct {
	src   string
	at    int
	text  strings.Builder
	parts []part
	// inside names the place that allows no placeholder here, and lost what makes every later one unsafe.
	inside, lost string
	err          error
	// comment is the first comment a shell that reads none may take for quotes or an expansion, and typed the error
	// that a placeholder stands after it.
	comment string
	typed   error
}

func (r *reader) rest() string { return r.src[r.at:] }

func (r *reader) done() bool { return r.at >= len(r.src) }

func (r *reader) has(prefix string) bool { return strings.HasPrefix(r.rest(), prefix) }

// take copies the next n bytes into the text.
func (r *reader) take(n int) {
	end := min(r.at+n, len(r.src))
	r.text.WriteString(r.src[r.at:end])
	r.at = end
}

// takeEscaped copies an escape character and the character it stands before.
func (r *reader) takeEscaped() {
	r.take(1)
	_, n := utf8.DecodeRuneInString(r.rest())
	r.take(n)
}

func (r *reader) flush() {
	if r.text.Len() > 0 {
		r.parts = append(r.parts, part{kind: 't', text: r.text.String()})
		r.text.Reset()
	}
}

// enter marks a place that allows no placeholder and returns what leaves it. The outermost place counts.
func (r *reader) enter(place string) (leave func()) {
	if r.inside != "" {
		return func() {}
	}
	r.inside = place
	return func() { r.inside = "" }
}

func (r *reader) lose(what string) {
	if r.lost == "" {
		r.lost = what
	}
}

// markAt returns the placeholder that starts s, or an empty text.
func markAt(s string) string {
	if _, n := named(s); n > 0 {
		return s[:n]
	}
	if _, n := scriptAt(s); n > 0 {
		return s[:n]
	}
	if strings.HasPrefix(s, ListMark) {
		return ListMark
	}
	return ""
}

// placeholder takes the placeholder that starts here and reports whether there is one.
func (r *reader) placeholder() bool {
	mark := markAt(r.rest())
	if mark == "" {
		return false
	}
	if r.err == nil {
		switch {
		case r.inside == inQuotes:
			r.err = fmt.Errorf("%w: %s", ErrQuoted, mark)
		case r.inside != "":
			r.err = fmt.Errorf("%w: %s stands in %s", ErrPosition, mark, r.inside)
		case r.lost != "":
			r.err = fmt.Errorf("%w: %s stands after %s", ErrPosition, mark, r.lost)
		}
	}
	if r.comment != "" && r.typed == nil {
		r.typed = fmt.Errorf("%w: %s stands after %q", ErrComment, mark, r.comment)
	}
	r.flush()
	if at, n := scriptAt(mark); n > 0 {
		r.parts = append(r.parts, part{'s', at, r.at})
	} else if mark == ListMark {
		r.parts = append(r.parts, part{'l', "", r.at})
	} else {
		r.parts = append(r.parts, part{'n', mark[2 : len(mark)-2], r.at})
	}
	r.at += len(mark)
	return true
}

// skip copies what lies before end, a place that allows no placeholder. With escapes a backslash keeps the next
// byte, so \{} is text.
func (r *reader) skip(end int, place string, escapes bool) {
	defer r.enter(place)()
	for r.at < end {
		if escapes && r.src[r.at] == '\\' {
			r.take(min(2, end-r.at))
		} else if !r.placeholder() {
			r.take(1)
		}
	}
}

// lineEnd is the position of the next line break, or of the end.
func (r *reader) lineEnd() int {
	line, _, _ := strings.Cut(r.rest(), "\n")
	return r.at + len(line)
}

func isBlank(c byte) bool { return c == ' ' || c == '\t' || c == '\n' }

func isControl(c byte) bool { return c < ' ' && !isBlank(c) }

// joinLines takes an escaped line break. Between two characters it would join them to something the reader takes
// apart, such as < and < to a here-document.
func (r *reader) joinLines() {
	if r.at > 0 && !isBlank(r.src[r.at-1]) && r.at+2 < len(r.src) && !isBlank(r.src[r.at+2]) {
		r.lose("an escaped line break inside a word")
	}
	r.take(2)
}
