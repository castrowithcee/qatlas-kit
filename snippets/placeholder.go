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
	// ErrQuoted means that a placeholder stands in quotes where its value might not stay apart: {} in any quotes, any
	// placeholder in backticks, a here-string, $' ', $" " or an expansion such as $( ) in double quotes, or in quotes
	// that do not end or that PowerShell reads in another way as a part of a word.
	ErrQuoted = errors.New("placeholder stands in quotes where its value would not stay apart")
	// ErrPosition means that a placeholder stands in a comment, a here-document, an expansion, a word of PowerShell such
	// as :name or another place of a command where its value might not stay apart.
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
	// Scripts holds the file of each script the command refers to, by its path in the source, where the command runs.
	// Contents.ScriptFiles gives it.
	Scripts map[string]string
}

type part struct {
	kind byte // 't' text, 'l' list, 'n' named value, 's' script
	text string
	at   int // where the mark of a value or script begins
	// quote is the kind of quotes a value or script stands in, or 0. The reader has ended double quotes of sh before it.
	quote byte
	// double reports that the line needs double quotes around the value for PowerShell instead of single ones.
	double bool
	// call replaces text in the call of a PowerShell command, where it is set. For a value $ stands for its variable.
	call string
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
	r := readCommand(command, ps)
	if r.err != nil {
		return nil, r.err
	}
	return r.parts, nil
}

func readCommand(command string, ps bool) *reader {
	r := &reader{src: command, powerShell: ps, fresh: true}
	if ps {
		r.ps(false)
	} else {
		r.sh(false)
	}
	r.flush()
	return r
}

// Placeholders names the values a command asks for: each {{name}} once, in order of first use, and whether
// it holds {}. A {{name}} may stand in single or double quotes. A placeholder in a place that does not keep its value
// apart is an ErrQuoted or an ErrPosition. It cannot name a script the command refers to, which is an ErrNoScript:
// Snippet.Needs does.
func Placeholders(command string) (names []string, list bool, err error) {
	return placeholders(command, false)
}

func placeholders(command string, ps bool) (names []string, list bool, err error) {
	parts, err := parse(command, ps)
	if err != nil {
		return nil, false, err
	}
	need := needs(parts)
	if len(need.Scripts) > 0 {
		return nil, false, fmt.Errorf("%w: %q", ErrNoScript, need.Scripts[0])
	}
	return need.Names, need.List, nil
}

// asked returns each named value and script in parts once, in order of first use, and whether they hold the list.
func asked(parts []part) (items []part, list bool) {
	for _, p := range parts {
		switch p.kind {
		case 'l':
			list = true
		case 'n', 's':
			if indexOf(items, p) < 0 {
				items = append(items, p)
			}
		}
	}
	return items, list
}

// indexOf returns where items hold the value or script that p asks for, or -1.
func indexOf(items []part, p part) int {
	return slices.IndexFunc(items, func(o part) bool { return o.kind == p.kind && o.text == p.text })
}

// of returns what each of items stands for, and checks it and the list.
func (v Values) of(items []part) ([]string, error) {
	var out []string
	for _, p := range items {
		val, ok := v.Named[p.text]
		if p.kind == 's' {
			if val = v.Scripts[p.text]; val == "" {
				return nil, fmt.Errorf("%w: %q", ErrNoScript, p.text)
			}
		} else if !ok {
			return nil, fmt.Errorf("%w: %s", ErrMissing, p.text)
		}
		if strings.IndexByte(val, 0) >= 0 {
			return nil, fmt.Errorf("%w: %s", ErrNUL, p.text)
		}
		out = append(out, val)
	}
	for _, e := range v.List {
		if strings.IndexByte(e, 0) >= 0 {
			return nil, ErrNUL
		}
	}
	return out, nil
}

// arguments is of for a command: the path of a script is never read as an option there.
func (v Values) arguments(items []part) ([]string, error) {
	out, err := v.of(items)
	for i := range out {
		if items[i].kind == 's' {
			out[i] = asArgument(out[i])
		}
	}
	return out, err
}

// movesArgs finds what may change the arguments of the script before {} is reached: a function, which has its own,
// or set and shift.
var movesArgs = regexp.MustCompile(`\(\s*\)|\b(?:function|set|shift)\b`)

// Script turns a command into a script for `sh -c script sh args...`. The script holds no value: each {{name}}
// reads an argument and {} expands to the list, so nothing a value holds is ever read as a command. The file of a
// script the command refers to is a value too. The arguments are these values in order of first use, then the list, if
// the command has {}.
func Script(command string, v Values) (script string, args []string, err error) {
	parts, err := parse(command, false)
	if err != nil {
		return "", nil, err
	}
	items, list := asked(parts)
	args, err = v.arguments(items)
	if err != nil {
		return "", nil, err
	}
	var b strings.Builder
	for i := range items {
		fmt.Fprintf(&b, "snippet_v%d=${%d}; ", i, i+1)
	}
	if len(items) > 0 {
		fmt.Fprintf(&b, "shift %d; ", len(items))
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
		case 'n', 's':
			ref := `"$snippet_v` + strconv.Itoa(indexOf(items, p)) + `"`
			if p.quote == '\'' {
				ref = "'" + ref + "'"
			}
			b.WriteString(ref)
		}
	}
	if list {
		args = append(args, v.List...)
	}
	return b.String(), args, nil
}

func shellQuote(s string) string { return "'" + shellEscape(s) + "'" }

// shellEscape makes s a part of a text in single quotes.
func shellEscape(s string) string { return strings.ReplaceAll(s, "'", `'\''`) }

// openVariable is the end of a text in which zsh would read the $ of $' ' as the name of a variable, as in $#.
var openVariable = regexp.MustCompile(`\$[#=~^]+$`)

const lineBreaks = "\n\r"

func otherThanName(r rune) bool { return r >= utf8.RuneSelf || !nameByte(byte(r)) }

// shellOneLine returns put for a value after before in quotes of the kind quote, or 0. A value with a line break gets
// $' ' there, in which every byte but those of a name is an octal escape, and so does every value with such a byte in a
// command of several lines.
func shellOneLine(put func(string) string, before string, quote byte, several bool) func(string) string {
	return func(s string) string {
		if !strings.ContainsAny(s, lineBreaks) && !(several && strings.ContainsFunc(s, otherThanName)) {
			return put(s)
		}
		var b strings.Builder
		for i := range len(s) {
			if nameByte(s[i]) {
				b.WriteByte(s[i])
			} else {
				fmt.Fprintf(&b, `\%03o`, s[i])
			}
		}
		out := "$'" + b.String() + "'"
		switch {
		case quote == '\'':
			return "'" + out + "'"
		case openVariable.MatchString(before):
			return "''" + out
		}
		return out
	}
}

// Line returns the command to read or edit, with each value in single quotes for the shell and the list as quoted
// entries split by spaces. A value or an entry with a line break or a carriage return stands in $' ' with escapes
// instead, so the line has only the line breaks of the command. In a command of several lines so does every value and
// entry with anything but letters, digits, - and _. bash and zsh read these quotes, dash and fish do not.
// Around a value in double quotes, and around one in $' ' in single quotes, these end before it and begin again after
// it. listAt is the byte position where the first {} stands in it, or -1 if there is none.
func Line(command string, v Values) (line string, listAt int, err error) {
	return lineIn(command, v, false)
}

func lineIn(command string, v Values, ps bool) (line string, listAt int, err error) {
	parts, err := parse(command, ps)
	if err != nil {
		return "", -1, err
	}
	quote, inside := shellQuote, map[byte]func(string) string{'\'': shellEscape}
	if ps {
		quote, inside = psQuote, map[byte]func(string) string{'\'': psDouble.Replace, '"': psEscape.Replace}
	}
	items, _ := asked(parts)
	values, err := v.arguments(items)
	if err != nil {
		return "", -1, err
	}
	several := strings.ContainsAny(command, lineBreaks)
	var b strings.Builder
	listAt = -1
	for _, p := range parts {
		put := inside[p.quote]
		switch {
		case p.double:
			put = psDoubleQuote
		case put == nil:
			put = quote
		}
		if !ps {
			put = shellOneLine(put, b.String(), p.quote, several)
		}
		switch p.kind {
		case 't':
			b.WriteString(p.text)
		case 'n', 's':
			b.WriteString(put(values[indexOf(items, p)]))
		case 'l':
			if listAt < 0 {
				listAt = b.Len()
			}
			for i, e := range v.List {
				if i > 0 {
					b.WriteByte(' ')
				}
				b.WriteString(put(e))
			}
		}
	}
	return b.String(), listAt, nil
}
