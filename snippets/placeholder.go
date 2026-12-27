package snippets

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ListMark stands in a command for a list of entries.
const ListMark = "{}"

var (
	// ErrQuoted means that a placeholder stands in quotes, where the shell would not keep the values apart.
	ErrQuoted = errors.New("placeholder stands in quotes")
	// ErrPosition means that a placeholder stands in a comment, a here-document, an expansion or another place of a
	// command where its value might not stay apart.
	ErrPosition = errors.New("placeholder stands where its value would not stay apart")
	// ErrMissing means that a value for a named placeholder was not given.
	ErrMissing = errors.New("no value for placeholder")
	// ErrNUL means that a value holds a NUL byte, which no argument can carry.
	ErrNUL = errors.New("value contains a NUL byte")
)

// Values are what the placeholders of a command stand for: List for {} and Named for each {{name}}.
type Values struct {
	List  []string
	Named map[string]string
}

type part struct {
	kind byte // 't' text, 'l' list, 'n' named value
	text string
}

func nameByte(c byte) bool {
	return c == '-' || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// named returns the name of a {{name}} that starts s and its length, or 0.
func named(s string) (string, int) {
	if !strings.HasPrefix(s, "{{") {
		return "", 0
	}
	n := 2
	for n < len(s) && nameByte(s[n]) {
		n++
	}
	if n == 2 || !strings.HasPrefix(s[n:], "}}") {
		return "", 0
	}
	return s[2:n], n + 2
}

// quoteAt returns the kind of quote that starts s for PowerShell, which also takes the typographic quotes as quotes,
// and its size in bytes, or 0.
func quoteAt(s string) (kind byte, size int) {
	r, n := utf8.DecodeRuneInString(s)
	switch r {
	case '\'', '\u2018', '\u2019', '\u201a', '\u201b':
		return '\'', n
	case '"', '\u201c', '\u201d', '\u201e':
		return '"', n
	}
	return 0, 0
}

// parse splits a command into text and placeholders. In sh a backslash keeps the next byte as it is, so \{}
// stays. In PowerShell the backtick does that, and a backslash only before { outside quotes: it is dropped, so
// \{} is the text {}.
func parse(command string, ps bool) ([]part, error) {
	r := reader{src: command}
	if ps {
		r.ps(false)
	} else {
		r.sh(false)
	}
	r.flush()
	if r.err != nil {
		return nil, r.err
	}
	return r.parts, nil
}

// Placeholders names the values a command asks for: each {{name}} once, in order of first use, and whether
// it holds {}. A placeholder in quotes is an ErrQuoted, one in another place that does not keep its value apart an
// ErrPosition.
func Placeholders(command string) (names []string, list bool, err error) {
	return placeholders(command, false)
}

func placeholders(command string, ps bool) (names []string, list bool, err error) {
	parts, err := parse(command, ps)
	if err != nil {
		return nil, false, err
	}
	names, list = asked(parts)
	return names, list, nil
}

// asked returns each name in parts once, in order of first use, and whether they hold the list.
func asked(parts []part) (names []string, list bool) {
	for _, p := range parts {
		switch p.kind {
		case 'l':
			list = true
		case 'n':
			if !slices.Contains(names, p.text) {
				names = append(names, p.text)
			}
		}
	}
	return names, list
}

func (v Values) check(names []string) error {
	for _, n := range names {
		val, ok := v.Named[n]
		if !ok {
			return fmt.Errorf("%w: %s", ErrMissing, n)
		}
		if strings.IndexByte(val, 0) >= 0 {
			return fmt.Errorf("%w: %s", ErrNUL, n)
		}
	}
	for _, e := range v.List {
		if strings.IndexByte(e, 0) >= 0 {
			return ErrNUL
		}
	}
	return nil
}

// movesArgs finds what may change the arguments of the script before {} is reached: a function, which has its own,
// or set and shift.
var movesArgs = regexp.MustCompile(`\(\s*\)|\b(?:function|set|shift)\b`)

// Script turns a command into a script for `sh -c script sh args...`. The script holds no value: each {{name}}
// reads an argument and {} expands to the list, so nothing a value holds is ever read as a command. The
// arguments are the named values in the order Placeholders gives, then the list, if the command has {}.
func Script(command string, v Values) (script string, args []string, err error) {
	parts, err := parse(command, false)
	if err != nil {
		return "", nil, err
	}
	names, list := asked(parts)
	if err := v.check(names); err != nil {
		return "", nil, err
	}
	var b strings.Builder
	for i, n := range names {
		fmt.Fprintf(&b, "snippet_v%d=${%d}; ", i, i+1)
		args = append(args, v.Named[n])
	}
	if len(names) > 0 {
		fmt.Fprintf(&b, "shift %d; ", len(names))
	}
	all := `"$@"`
	if list && movesArgs.MatchString(command) {
		entries := make([]string, len(v.List))
		for i := range v.List {
			fmt.Fprintf(&b, "snippet_l%d=${%d}; ", i, i+1)
			entries[i] = fmt.Sprintf(`"$snippet_l%d"`, i)
		}
		all = strings.Join(entries, " ")
	}
	for _, p := range parts {
		switch p.kind {
		case 't':
			b.WriteString(p.text)
		case 'l':
			b.WriteString(all)
		case 'n':
			b.WriteString(`"$snippet_v` + strconv.Itoa(slices.Index(names, p.text)) + `"`)
		}
	}
	if list {
		args = append(args, v.List...)
	}
	return b.String(), args, nil
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// Line returns the command to read or edit, with each value in single quotes for the shell and the list as quoted
// entries split by spaces. It has as many lines as the command and the values. listAt is the byte position where the
// first {} stands in it, or -1 if there is none.
func Line(command string, v Values) (line string, listAt int, err error) {
	return lineIn(command, v, false)
}

func lineIn(command string, v Values, ps bool) (line string, listAt int, err error) {
	parts, err := parse(command, ps)
	if err != nil {
		return "", -1, err
	}
	quote := shellQuote
	if ps {
		quote = psQuote
	}
	names, _ := asked(parts)
	if err := v.check(names); err != nil {
		return "", -1, err
	}
	var b strings.Builder
	listAt = -1
	for _, p := range parts {
		switch p.kind {
		case 't':
			b.WriteString(p.text)
		case 'n':
			b.WriteString(quote(v.Named[p.text]))
		case 'l':
			if listAt < 0 {
				listAt = b.Len()
			}
			for i, e := range v.List {
				if i > 0 {
					b.WriteByte(' ')
				}
				b.WriteString(quote(e))
			}
		}
	}
	return b.String(), listAt, nil
}
