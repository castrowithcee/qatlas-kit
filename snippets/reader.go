package snippets

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// inQuotes is a place in quotes that allows no placeholder, which is an ErrQuoted; every other place gives an
// ErrPosition.
const inQuotes = "quotes"

var (
	// closedIndex is an index whose end is sure, and openIndex a name or a variable with an index that is open or whose
	// end is not sure. Builtins such as unset read the first as arithmetic, which runs commands, and zsh the second one
	// also where it goes on in other quotes.
	closedIndex = regexp.MustCompile(`\[[^\[\]"'\\]*\]`)
	openIndex   = regexp.MustCompile(`(?:^[\w{}-]+|\$[\w@*#?!$^=~+{}-]+)\[`)
	unquote     = strings.NewReplacer(`"`, "", "'", "", "\\\n", "", `\`, "")
)

// reader splits a command into text and placeholders. It follows the quotes, comments and here-documents of the
// shell only as far as it needs to know where a placeholder stands. Where it does not follow the shell for sure, or
// where shells differ, it is lost: it reads on, but refuses every later placeholder.
type reader struct {
	src        string
	powerShell bool
	at         int
	text       []byte
	parts      []part
	// quote is the kind of quotes around this place that allow a placeholder, or 0, and word where the word begins that
	// holds them.
	quote byte
	word  int
	// inside names the place that allows no placeholder here, and lost what makes every later one unsafe.
	inside, lost string
	// doubt reports that zsh or PowerShell may take the quotes from here on in another way. It refuses only placeholders
	// in quotes.
	doubt bool
	err   error
	// comment is the first comment a shell that reads none may take for quotes or an expansion, and typed the error
	// that a placeholder stands after it.
	comment string
	// history reports that an interactive shell may take a ! before this place for an entry of its history.
	history bool
	typed   error
}

func (r *reader) rest() string { return r.src[r.at:] }

func (r *reader) done() bool { return r.at >= len(r.src) }

func (r *reader) has(prefix string) bool { return strings.HasPrefix(r.rest(), prefix) }

// take copies the next n bytes into the text.
func (r *reader) take(n int) {
	end := min(r.at+n, len(r.src))
	if i := r.at; i < end && r.src[i] != '\\' && r.quote != '\'' {
		for ; i < end; i++ {
			// A blank or = after it keeps it text. Where the text ends no placeholder follows.
			if r.src[i] == '!' && i+1 < len(r.src) && !isBlank(r.src[i+1]) && r.src[i+1] != '=' {
				r.history = true
			}
		}
	}
	r.text = append(r.text, r.src[r.at:end]...)
	r.at = end
}

// takeEscaped copies an escape character and the character it stands before.
func (r *reader) takeEscaped() {
	r.take(1)
	_, n := utf8.DecodeRuneInString(r.rest())
	r.take(n)
}

func (r *reader) flush() {
	if len(r.text) > 0 {
		r.parts = append(r.parts, part{kind: 't', text: string(r.text)})
		r.text = r.text[:0]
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
		case r.inside == inQuotes, r.quote != 0 && (r.doubt || mark == ListMark):
			r.err = fmt.Errorf("%w: %s", ErrQuoted, mark)
		case r.inside != "":
			r.err = fmt.Errorf("%w: %s stands in %s", ErrPosition, mark, r.inside)
		case r.lost != "":
			r.err = fmt.Errorf("%w: %s stands after %s", ErrPosition, mark, r.lost)
		case r.quote != 0 && !r.powerShell && openIndex.MatchString(unquote.Replace(closedIndex.ReplaceAllString(r.src[r.word:r.at], ""))):
			r.err = fmt.Errorf("%w: %s stands in an index in [ ]", ErrPosition, mark)
		}
	}
	if r.comment != "" && r.typed == nil {
		r.typed = fmt.Errorf("%w: %s stands after %q", ErrComment, mark, r.comment)
	}
	if r.quote != 0 && !r.powerShell && r.history && r.typed == nil {
		r.typed = fmt.Errorf("%w: %s", ErrHistory, mark)
	}
	r.flush()
	p := part{kind: 'n', text: strings.Trim(mark, "{}"), at: r.at, quote: r.quote}
	if at, n := scriptAt(mark); n > 0 {
		p.kind, p.text = 's', at
	} else if mark == ListMark {
		p.kind = 'l'
	}
	r.parts = append(r.parts, p)
	r.at += len(mark)
	return true
}

// quoted marks quotes that allow a placeholder and returns what leaves them.
func (r *reader) quoted(kind byte) (leave func()) {
	outer := r.quote
	r.quote = kind
	return func() { r.quote = outer }
}

// refuse takes a placeholder that starts here, if there is one, as in a place that allows none.
func (r *reader) refuse(place string) {
	defer r.enter(place)()
	r.placeholder()
}

// refuseFrom refuses the placeholders the reader took since the position from, before it saw that their quotes are not
// surely what they seem.
func (r *reader) refuseFrom(from int) {
	for _, p := range r.parts {
		if r.err == nil && p.kind != 't' && p.at >= from {
			r.err = fmt.Errorf("%w: %s", ErrQuoted, markAt(r.src[p.at:]))
		}
	}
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
