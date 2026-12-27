package snippets

import "strings"

// textParts splits a text into parts. A placeholder is only {{name}} or {{script:path}}, wherever it stands: {} is
// common in texts and stays. Backslashes directly before a placeholder are escapes: \{{name}} is the text {{name}},
// and \\{{name}} a backslash with the value after it. Elsewhere a backslash is a backslash.
func textParts(text string) []part {
	var parts []part
	var plain strings.Builder
	for i := 0; i < len(text); {
		n := len(text[i:]) - len(strings.TrimLeft(text[i:], `\`))
		p := part{kind: 'n', at: i + n}
		size := 0
		if p.text, size = named(text[i+n:]); size == 0 {
			p.kind = 's'
			p.text, size = scriptAt(text[i+n:])
		}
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
		parts = append(parts, part{kind: 't', text: plain.String()}, p)
		plain.Reset()
	}
	return append(parts, part{kind: 't', text: plain.String()})
}

// TextPlaceholders names the values a snippet of KindText asks for: each {{name}} once, in order of first use. {}
// is no placeholder in a text. It does not name the scripts the text refers to: Snippet.Needs does.
func TextPlaceholders(text string) []string { return needs(textParts(text)).Names }

// Text returns the text of a snippet of KindText with each {{name}} replaced by its value as it is. The result is
// for a person or a program that reads text, never for a shell. A missing value is an ErrMissing, a value with a
// NUL byte an ErrNUL. The path of a script is taken as Values has it, and a missing one is an ErrNoScript.
func Text(text string, v Values) (string, error) {
	parts := textParts(text)
	items, _ := asked(parts)
	v.List = nil
	values, err := v.of(items)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, p := range parts {
		if p.kind == 't' {
			b.WriteString(p.text)
		} else {
			b.WriteString(values[indexOf(items, p)])
		}
	}
	return b.String(), nil
}
