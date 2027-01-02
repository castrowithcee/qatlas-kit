package code

import (
	"unicode"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// newHTML is the HTML lexer of chroma with another way to the end of a script or a style sheet. The expression of
// chroma gives up on one of several MiB, sooner on a slow machine, and on one that is never closed; the lexer then goes
// on character by character.
func newHTML() chroma.Lexer {
	config := *lexers.HTML.Config()
	return chroma.MustNewLexer(&config, func() chroma.Rules {
		rules := lexers.HTML.MustRules().Clone()
		for state, embedded := range map[string]struct{ tag, language string }{
			"script-content": {"script", "javascript"}, "style-content": {"style", "css"},
		} {
			// The first rule is the closing tag.
			rules[state] = append(rules[state][:1:1], chroma.Rule{Pattern: `(?=.)`, Type: embed(embedded.tag, lexers.Get(embedded.language))})
		}
		return rules
	})
}

// embed emits the text up to the closing tag with the lexer l.
func embed(tag string, l chroma.Lexer) chroma.Emitter {
	return chroma.EmitterFunc(func(_ []string, s *chroma.LexerState) chroma.Iterator {
		rest := s.Text[s.Pos:]
		n := max(closingTag(rest, tag), 1)
		s.Pos += n
		return chroma.UsingLexer(l).Emit([]string{string(rest[:n])}, s)
	})
}

// closingTag is where the closing tag starts in text, or its length. Tags may hold blanks, as chroma reads them.
func closingTag(text []rune, tag string) int {
	for i, r := range text {
		if r != '<' {
			continue
		}
		at := i + 1
		for _, want := range "/" + tag + ">" {
			for at < len(text) && unicode.IsSpace(text[at]) && (want == '/' || want == '>' || want == rune(tag[0])) {
				at++
			}
			if at == len(text) || unicode.ToLower(text[at]) != want {
				at = -1
				break
			}
			at++
		}
		if at > 0 {
			return i
		}
	}
	return len(text)
}
