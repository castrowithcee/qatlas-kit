package codemetrics

import "strings"

// quote is one form of string literal. A string that does not span lines ends at the end of its line unless
// an escape continues it.
type quote struct {
	open, close string
	escape      bool
	multiline   bool
	// double lets a doubled close stand for the close character inside the string, as in SQL and C# "@".
	double bool
	// doc marks a literal that counts as a comment when it starts its line (a Python docstring).
	doc bool
}

// syntax is what the scanner needs to tell comments from code in one language.
type syntax struct {
	name string
	// exts are lower-case file extensions with the dot, names are exact file names without an extension.
	exts, names  []string
	lineComments []string
	block        [2]string
	// nested lets block comments contain block comments.
	nested bool
	// blockAtLineStart lets the block start and end only in the first column, as Ruby "=begin" and "=end".
	blockAtLineStart bool
	quotes           []quote
	// literals are character literals that hold a quote character, taken as code (Rust '"').
	literals []string
	// wordStart limits the line comment to the start of a word, as in shell, where "$#" is no comment.
	wordStart bool
	// codeEscape lets a backslash outside of strings protect the next character, as in shell.
	codeEscape bool
	// shebang counts a first line "#!" as code.
	shebang bool
	// plain marks a format without comments: only lines and blank lines are counted.
	plain bool
	// documentation marks prose that has comment detection but is no programming language.
	documentation bool
	tests         testRule
}

type mode uint8

const (
	inCode mode = iota
	inBlock
	inString
)

// scanner classifies the lines of one file; it carries the state that spans lines.
type scanner struct {
	syn     *syntax
	mode    mode
	str     *quote
	docOpen bool // the open string is a docstring, so its lines are comments
	depth   int  // open block comments
	lineNo  int
	// mask, when set, receives the plain code bytes of the next line at their columns: no strings, literals or
	// comments.
	mask []byte
}

// line reports whether the line holds code and whether it holds comment text. A blank line holds neither and
// keeps the state.
func (s *scanner) line(text string) (code, comment bool) {
	s.lineNo++
	if strings.TrimSpace(text) == "" {
		return false, false
	}
	if s.lineNo == 1 && s.syn.shebang && strings.HasPrefix(text, "#!") {
		return true, false
	}
	for i := 0; i < len(text); {
		switch s.mode {
		case inBlock:
			comment = true
			i = s.inBlock(text, i)
		case inString:
			code, comment = code || !s.docOpen, comment || s.docOpen
			i = s.inString(text, i)
		default:
			var c, cm, stop bool
			i, c, cm, stop = s.inCode(text, i, !code && !comment)
			code, comment = code || c, comment || cm
			if stop {
				return code, comment
			}
		}
	}
	s.endLine(text)
	return code, comment
}

// inBlock moves i past one token of an open block comment.
func (s *scanner) inBlock(text string, i int) int {
	syn, rest := s.syn, text[i:]
	switch {
	case strings.HasPrefix(rest, syn.block[1]) && (!syn.blockAtLineStart || i == 0):
		if s.depth--; s.depth == 0 {
			s.mode = inCode
		}
		return i + len(syn.block[1])
	case syn.nested && strings.HasPrefix(rest, syn.block[0]):
		s.depth++
		return i + len(syn.block[0])
	}
	return i + 1
}

// endLine ends a string that does not span lines, unless a backslash continues it.
func (s *scanner) endLine(text string) {
	if s.mode == inString && !s.str.multiline && !s.escapedEnd(text) {
		s.mode = inCode
	}
}

// escapedEnd reports whether the line ends in an unpaired backslash, which continues a string.
func (s *scanner) escapedEnd(text string) bool {
	n := 0
	for i := len(text) - 1; i >= 0 && text[i] == '\\'; i-- {
		n++
	}
	return s.str.escape && n%2 == 1
}

// inString moves i past the end of the open string, or to the end of the line.
func (s *scanner) inString(text string, i int) int {
	for i < len(text) {
		switch {
		case s.str.escape && text[i] == '\\':
			i += 2
		case s.str.double && strings.HasPrefix(text[i:], s.str.close+s.str.close):
			i += 2 * len(s.str.close)
		case strings.HasPrefix(text[i:], s.str.close):
			s.mode = inCode
			return i + len(s.str.close)
		default:
			i++
		}
	}
	return len(text)
}

// inCode reads one token of code at i. first is true while nothing but blanks stood before it on the line.
func (s *scanner) inCode(text string, i int, first bool) (next int, code, comment, stop bool) {
	syn := s.syn
	rest := text[i:]
	switch {
	case syn.block[0] != "" && strings.HasPrefix(rest, syn.block[0]) && (!syn.blockAtLineStart || i == 0):
		s.mode, s.depth = inBlock, 1
		return i + len(syn.block[0]), false, true, false
	case syn.lineCommentAt(text, i):
		return len(text), false, true, true
	case syn.codeEscape && rest[0] == '\\':
		return i + 2, true, false, false
	}
	for _, l := range syn.literals {
		if strings.HasPrefix(rest, l) {
			return i + len(l), true, false, false
		}
	}
	for k := range syn.quotes {
		if q := &syn.quotes[k]; strings.HasPrefix(rest, q.open) {
			s.mode, s.str = inString, q
			s.docOpen = q.doc && first
			return i + len(q.open), !s.docOpen, s.docOpen, false
		}
	}
	if s.mask != nil {
		s.mask[i] = rest[0]
	}
	return i + 1, rest[0] != ' ' && rest[0] != '\t', false, false
}

// lineCommentAt reports whether a line comment starts at i.
func (syn *syntax) lineCommentAt(text string, i int) bool {
	if syn.wordStart && i > 0 && !strings.ContainsRune(" \t;&|(", rune(text[i-1])) {
		return false
	}
	for _, c := range syn.lineComments {
		if strings.HasPrefix(text[i:], c) {
			return true
		}
	}
	return false
}
