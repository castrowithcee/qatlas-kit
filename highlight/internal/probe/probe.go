// Package probe looks at the parts of a text that decide whether and how it is highlighted.
package probe

import (
	"strings"
	"unicode/utf8"
)

// Size is how much of a text is inspected for invalid UTF-8; a NUL byte is looked for in all of it.
const Size = 65536

// Binary reports whether text holds a NUL byte or more than a tenth of its start is invalid UTF-8.
func Binary(text string) bool {
	if strings.IndexByte(text, 0) >= 0 {
		return true
	}
	probe := text[:min(len(text), Size)]
	bad := 0
	for i := 0; i < len(probe); {
		r, w := utf8.DecodeRuneInString(probe[i:])
		// Only a character cut by the end of the probe, while the text goes on, is not damage.
		if r == utf8.RuneError && w == 1 && (len(probe) == len(text) || utf8.FullRuneInString(probe[i:])) {
			bad++
		}
		i += w
	}
	return bad*10 > len(probe)
}

// Interpreter is the base name of the program in the shebang line of text, also behind env, or "".
func Interpreter(text string) string {
	if !strings.HasPrefix(text, "#!") {
		return ""
	}
	line, _, _ := strings.Cut(text[2:], "\n")
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return ""
	}
	prog := fields[0]
	if i := strings.LastIndexByte(prog, '/'); i >= 0 {
		prog = prog[i+1:]
	}
	if prog == "env" {
		prog = ""
		for _, f := range fields[1:] {
			if !strings.HasPrefix(f, "-") && !strings.Contains(f, "=") {
				prog = f
				break
			}
		}
	}
	return prog
}
