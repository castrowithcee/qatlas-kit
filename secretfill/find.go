package secretfill

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// MaxBytes is the largest text Find reads.
const MaxBytes = 1 << 20

// ErrTooLarge says that a text is larger than MaxBytes.
var ErrTooLarge = errors.New("secretfill: the text is larger than the limit")

// Field is a place that needs a value.
type Field struct {
	Name string
	// Line counts from 1.
	Line int
	// From and To are the bytes of the text that Replacement takes the place of. Where the value is empty,
	// they may be equal or cover only blanks.
	From, To int
	// Secret says that the name looks like that of a password, secret, token, key or salt. An entry below
	// volumes, networks or configs is none.
	Secret bool
	// Suggest is a format and length for Generate that suits the name.
	Suggest Options

	before string
}

// Replacement is the text to put in place of From to To so that the field takes value.
func (f Field) Replacement(value string) string { return f.before + value }

var (
	// indent, list marker, name, separator, rest
	fieldLine   = regexp.MustCompile(`^([ \t]*)(-[ \t]+)?(?:export[ \t]+)?([A-Za-z_][A-Za-z0-9_.-]*)([=:])(.*)$`)
	placeholder = regexp.MustCompile(`(?i)^(change[-_]?me|replace[-_]?me|fixme|todo|x{3,}|<[^<>$]*>)$`)
)

// Find returns the places of text that need a value, in their order. It changes nothing.
func Find(text string) ([]Field, error) {
	if len(text) > MaxBytes {
		return nil, fmt.Errorf("%w: %d bytes, the limit is %d", ErrTooLarge, len(text), MaxBytes)
	}
	var (
		found   []Field
		pending *Field // a "KEY:" without a value, until the next line says whether it is nested
		column  int    // of the name of pending
		section = -1   // the indent of the open volumes, networks or configs block
		offset  int
	)
	flush := func() {
		if pending != nil {
			found = append(found, *pending)
			pending = nil
		}
	}
	for i, line := range strings.SplitAfter(text, "\n") {
		start := offset
		offset += len(line)
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if i == 0 {
			if rest, ok := strings.CutPrefix(line, "\ufeff"); ok {
				start += len(line) - len(rest)
				line = rest
			}
		}
		body := strings.TrimLeft(line, " \t")
		if body == "" || body[0] == '#' {
			continue
		}
		indent := len(line) - len(body)
		if pending != nil {
			item := body == "-" || strings.HasPrefix(body, "- ")
			if indent > column || item && indent >= column {
				pending = nil
			}
			flush()
		}
		if section >= 0 && indent <= section {
			section = -1
		}
		m := fieldLine.FindStringSubmatchIndex(line)
		if m == nil {
			continue
		}
		name, sep, rest := line[m[6]:m[7]], line[m[8]], line[m[10]:]
		if sep == ':' && rest != "" && rest[0] != ' ' && rest[0] != '\t' {
			continue // no mapping, such as an image with its tag
		}
		from, to, empty, quoted, ok := valueRange(rest)
		if sep == ':' && section < 0 && (name == "volumes" || name == "networks" || name == "configs") && empty && !quoted {
			section = indent
		}
		if !ok {
			continue
		}
		f := Field{Name: name, Line: i + 1, From: start + m[10] + from, To: start + m[10] + to,
			Secret: section < 0 && isSecret(name), Suggest: suggest(name)}
		if sep == ':' && from == 0 {
			f.before = " "
		}
		if sep == ':' && empty && !quoted {
			pending, column = &f, m[6]
			continue
		}
		found = append(found, f)
	}
	flush()
	return found, nil
}

// valueRange looks at what follows the separator. ok says that it needs a value, which goes into from to to.
func valueRange(rest string) (from, to int, empty, quoted, ok bool) {
	body := strings.TrimLeft(rest, " \t")
	lead := len(rest) - len(body)
	switch {
	case body == "":
		return 0, len(rest), true, false, true
	case body[0] == '#' && lead > 0:
		// The value goes right behind the separator and leaves the comment its blank.
		return 0, 0, true, false, true
	case body[0] == '"' || body[0] == '\'':
		end := strings.IndexByte(body[1:], body[0])
		if end < 0 {
			return
		}
		inner, after := body[1:1+end], body[2+end:]
		if after != "" && (after[0] != ' ' && after[0] != '\t' || !strings.HasPrefix(strings.TrimLeft(after, " \t")+"#", "#")) {
			return
		}
		ok = inner == "" || placeholder.MatchString(inner)
		return lead + 1, lead + 1 + end, inner == "", true, ok
	}
	for i := 1; i < len(body); i++ {
		if body[i] == '#' && (body[i-1] == ' ' || body[i-1] == '\t') {
			body = body[:i]
			break
		}
	}
	body = strings.TrimRight(body, " \t")
	return lead, lead + len(body), false, false, placeholder.MatchString(body)
}

// words splits a name at "_", "-", "." and where a capital follows a small letter.
func words(name string) []string {
	var b strings.Builder
	var last rune
	for _, r := range name {
		if unicode.IsUpper(r) && unicode.IsLower(last) {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(r))
		last = r
	}
	return strings.FieldsFunc(b.String(), func(r rune) bool { return r == '_' || r == '-' || r == '.' })
}

func isSecret(name string) bool {
	w := words(name)
	if len(w) == 0 {
		return false
	}
	switch w[len(w)-1] {
	case "file", "path", "dir", "url", "uri", "id", "name", "length", "ttl", "expiry", "expiration":
		return false // says something about a secret and is none
	}
	if slices.Contains(w, "public") {
		return false
	}
	return slices.ContainsFunc(w, func(word string) bool {
		for _, part := range []string{"password", "passwd", "passphrase", "secret", "apikey"} {
			if strings.Contains(word, part) {
				return true
			}
		}
		return strings.HasSuffix(word, "token") || strings.HasSuffix(word, "pwd") || strings.HasSuffix(word, "salt") ||
			word == "tokens" || word == "key" || word == "keys" || word == "pass"
	})
}

func suggest(name string) Options {
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "uuid"):
		return Options{Format: UUID}
	case strings.Contains(lower, "pass"), strings.Contains(lower, "pwd"):
	case strings.Contains(lower, "salt"), strings.Contains(lower, "token"):
		return Options{Format: Hex, Length: DefaultLength}
	case strings.Contains(lower, "secret"), strings.Contains(lower, "key"):
		return Options{Format: Base64, Length: DefaultLength}
	}
	return Options{Format: Password, Length: DefaultLength}
}
