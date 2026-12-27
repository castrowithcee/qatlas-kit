package snippets

import "strings"

// textParts splits a text into parts. A placeholder is only {{name}}, wherever it stands: {} is common in texts and
// stays. Backslashes directly before a placeholder are escapes: \{{name}} is the text {{name}}, and \\{{name}} a
// backslash with the value after it. Elsewhere a backslash is a backslash.
func textParts(text string) []part {
	var parts []part
	var plain strings.Builder
	for i := 0; i < len(text); {
		n := len(text[i:]) - len(strings.TrimLeft(text[i:], `\`))
		name, size := named(text[i+n:])
		if size == 0 {
			plain.WriteString(text[i : i+max(n, 1)])
			i += max(n, 1)
			continue
		}
		plain.WriteString(text[i : i+n/2])
		i += n + size
		if n%2 == 1 {
			plain.WriteString(text[i-size : i])
			continue
		}
		parts = append(parts, part{'t', plain.String()}, part{'n', name})
		plain.Reset()
	}
	return append(parts, part{'t', plain.String()})
}

// TextPlaceholders names the values a snippet of KindText asks for: each {{name}} once, in order of first use. {}
// is no placeholder in a text.
func TextPlaceholders(text string) []string {
	names, _ := asked(textParts(text))
	return names
}

// Text returns the text of a snippet of KindText with each {{name}} replaced by its value as it is. The result is
// for a person or a program that reads text, never for a shell. A missing value is an ErrMissing, a value with a
// NUL byte an ErrNUL.
func Text(text string, v Values) (string, error) {
	parts := textParts(text)
	names, _ := asked(parts)
	if err := (Values{Named: v.Named}).check(names); err != nil {
		return "", err
	}
	var b strings.Builder
	for _, p := range parts {
		if p.kind == 'n' {
			b.WriteString(v.Named[p.text])
		} else {
			b.WriteString(p.text)
		}
	}
	return b.String(), nil
}
