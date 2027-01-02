package codemetrics

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"
)

// tok is one word or symbol of the code of a file; "\n" ends a line in languages where it ends a command.
type tok struct {
	text string
	line int
}

const newline = "\n"

var operators = []string{"===", "!==", "...", "&&=", "||=", "??=", "=>", "==", "!=", "<=", ">=", "&&", "||", "??", "?.",
	"->", "::", "++", "--"}

// codeTokens cuts the code of src into words and symbols. The scanner of the language blanks comments and
// strings first, so a brace in either never shows up here.
func codeTokens(syn *syntax, l *braceLang, src []byte) []tok {
	sc := &scanner{syn: syn}
	var toks []tok
	continued := false
	for n, raw := range bytes.Split(src, []byte("\n")) {
		text := strings.TrimSuffix(string(raw), "\r")
		directive := continued || sc.mode == inCode && l.directives && strings.HasPrefix(strings.TrimSpace(text), "#")
		continued = directive && strings.HasSuffix(text, "\\")
		view := sc.codeView(text)
		if directive {
			continue
		}
		toks = l.tokenize(toks, view, n+1)
	}
	return toks
}

// codeView is the line with everything but plain code replaced by blanks.
func (s *scanner) codeView(text string) string {
	s.mask = []byte(strings.Repeat(" ", len(text)))
	s.line(text)
	v := string(s.mask)
	s.mask = nil
	return v
}

func (l *braceLang) tokenize(toks []tok, view string, line int) []tok {
	start := len(toks)
	for i := 0; i < len(view); {
		c := view[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			i++
			continue
		case l.shell && strings.HasPrefix(view[i:], "${"):
			j := strings.IndexByte(view[i:], '}')
			if j < 0 {
				j = len(view) - i - 1
			}
			toks = append(toks, tok{"${}", line})
			i += j + 1
		case isWordStart(view[i:]):
			j := i
			for j < len(view) && l.isWordByte(view[j:]) {
				j++
			}
			toks = append(toks, tok{view[i:j], line})
			i = j
		default:
			op := l.operatorAt(view[i:])
			toks = append(toks, tok{op, line})
			i += len(op)
		}
	}
	if l.shell && len(toks) > start {
		toks = append(toks, tok{newline, line})
	}
	return toks
}

func (l *braceLang) operatorAt(s string) string {
	if l.shell && strings.HasPrefix(s, ";;") {
		return ";;"
	}
	for _, op := range operators {
		if strings.HasPrefix(s, op) {
			return op
		}
	}
	_, n := utf8.DecodeRuneInString(s)
	return s[:n]
}

func isWordStart(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return r == '_' || r == '$' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// isWordByte continues a word; shell words may hold "-" and ".", as in a function name "run-all".
func (l *braceLang) isWordByte(s string) bool {
	return isWordStart(s) || l.shell && (s[0] == '-' || s[0] == '.')
}
