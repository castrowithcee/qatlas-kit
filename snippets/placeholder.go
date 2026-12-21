package snippets

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// ListMark stands in a command for a list of entries.
const ListMark = "{}"

var (
	// ErrQuoted means that a placeholder stands in quotes, where the shell would not keep the values apart.
	ErrQuoted = errors.New("placeholder stands in quotes")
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

// parse splits a command into text and placeholders. A backslash keeps the next byte as it is, so \{} stays.
func parse(command string) ([]part, error) {
	var parts []part
	var text strings.Builder
	flush := func(p part) {
		if text.Len() > 0 {
			parts = append(parts, part{'t', text.String()})
			text.Reset()
		}
		if p.kind != 0 {
			parts = append(parts, p)
		}
	}
	var quote byte
	for i := 0; i < len(command); i++ {
		c := command[i]
		switch {
		case c == '\\' && quote != '\'' && i+1 < len(command):
			text.WriteByte(c)
			i++
			text.WriteByte(command[i])
			continue
		case quote == 0 && (c == '\'' || c == '"' || c == '`'):
			quote = c
		case c == quote:
			quote = 0
		case c == '{':
			rest := command[i:]
			if name, n := named(rest); n > 0 {
				if quote != 0 {
					return nil, fmt.Errorf("%w: {{%s}}", ErrQuoted, name)
				}
				flush(part{'n', name})
				i += n - 1
				continue
			}
			if strings.HasPrefix(rest, ListMark) {
				if quote != 0 {
					return nil, fmt.Errorf("%w: %s", ErrQuoted, ListMark)
				}
				flush(part{'l', ""})
				i += len(ListMark) - 1
				continue
			}
		}
		text.WriteByte(c)
	}
	flush(part{})
	return parts, nil
}

// Placeholders names the values a command asks for: each {{name}} once, in order of first use, and whether
// it holds {}. A placeholder in quotes is an ErrQuoted.
func Placeholders(command string) (names []string, list bool, err error) {
	parts, err := parse(command)
	if err != nil {
		return nil, false, err
	}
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
	return names, list, nil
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

// Script turns a command into a script for `sh -c script sh args...`. The script holds no value: each {{name}}
// reads an argument and {} expands to the list, so nothing a value holds is ever read as a command. The
// arguments are the named values in the order Placeholders gives, then the list, if the command has {}.
func Script(command string, v Values) (script string, args []string, err error) {
	parts, err := parse(command)
	if err != nil {
		return "", nil, err
	}
	names, list, _ := Placeholders(command)
	if err := v.check(names); err != nil {
		return "", nil, err
	}
	var b strings.Builder
	for i, n := range names {
		fmt.Fprintf(&b, "snippet_v%d=$%d; ", i, i+1)
		args = append(args, v.Named[n])
	}
	if len(names) > 0 {
		fmt.Fprintf(&b, "shift %d; ", len(names))
	}
	for _, p := range parts {
		switch p.kind {
		case 't':
			b.WriteString(p.text)
		case 'l':
			b.WriteString(`"$@"`)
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

// Line returns the command as one line to read or edit, with each value in single quotes for the shell and
// the list as quoted entries split by spaces. listAt is the byte position where the first {} stands in the
// line, or -1 if there is none.
func Line(command string, v Values) (line string, listAt int, err error) {
	parts, err := parse(command)
	if err != nil {
		return "", -1, err
	}
	names, _, _ := Placeholders(command)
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
			b.WriteString(shellQuote(v.Named[p.text]))
		case 'l':
			if listAt < 0 {
				listAt = b.Len()
			}
			for i, e := range v.List {
				if i > 0 {
					b.WriteByte(' ')
				}
				b.WriteString(shellQuote(e))
			}
		}
	}
	return b.String(), listAt, nil
}
