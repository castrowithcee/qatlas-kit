package code

import (
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/castrowithcee/qatlas-kit/highlight"
	"github.com/castrowithcee/qatlas-kit/highlight/internal/probe"
	"github.com/castrowithcee/qatlas-kit/tui"
)

const (
	// MaxTextBytes is the longest text of a chroma language that gets sections.
	MaxTextBytes = 1 << 20
	// MaxTime is how long Highlight waits for the sections of a text.
	MaxTime = 2 * time.Second
)

// maxEmptyTokens is how many tokens without text in a row show that a lexer goes round in a circle.
const maxEmptyTokens = 1000

// Highlighter finds the sections of texts. It is safe for concurrent use.
type Highlighter struct {
	maxTime time.Duration
	// abandoned counts lexers that still run although nobody waits for them.
	abandoned atomic.Int32
}

// New returns a Highlighter.
func New() *Highlighter { return &Highlighter{maxTime: MaxTime} }

// Language names the language of a file from its name, which may carry a directory, and failing that from the
// interpreter in a shebang line of text: the name of the highlight.Format, or else the one chroma uses, such
// as "Go". It is empty for an unknown language.
func (h *Highlighter) Language(name, text string) string {
	if f := highlight.Detect(name, text); f != highlight.FormatNone {
		return f.String()
	}
	if l := lexerOf(name, text); l != nil {
		return l.Config().Name
	}
	return ""
}

// Highlight returns the sections of text in the language of the file name, one entry per line, to hand to
// tui.TextView.SetText together with text. It returns nil where the text stays plain.
func (h *Highlighter) Highlight(name, text string) [][]tui.TextSpan {
	if f := highlight.Detect(name, text); f != highlight.FormatNone {
		return highlight.Spans(f, text)
	}
	l := lexerOf(name, text)
	if l == nil {
		return nil
	}
	if l == lexers.Svelte {
		// It reads the whole text in one step, with any lexer the text names, so a text could keep it running for
		// good. HTML covers the markup, the styles and the scripts.
		l = lexers.HTML
	}
	return h.spans(l, text)
}

// notLanguages are file names that a pattern of chroma assigns to a language they have nothing to do with.
var notLanguages = map[string]bool{"go.mod": true}

func lexerOf(name, text string) chroma.Lexer {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	var l chroma.Lexer
	if lower := strings.ToLower(name); name != "" && !notLanguages[lower] {
		if l = lexers.Match(name); l == nil {
			l = lexers.Match(lower)
		}
	}
	if l == nil {
		l = interpreterLexer(probe.Interpreter(text))
	}
	if l == nil || l.Config().Name == "plaintext" {
		return nil
	}
	return l
}

// interpreterLexer finds the lexer of a program such as python3.12.
func interpreterLexer(program string) chroma.Lexer {
	program = strings.ToLower(strings.TrimRight(program, "0123456789."))
	switch program {
	case "":
		return nil
	case "node", "nodejs", "bun":
		program = "javascript"
	case "deno":
		program = "typescript"
	}
	// Registry.Get would also try the name as a file name.
	for _, l := range lexers.GlobalLexerRegistry.Lexers {
		for _, alias := range l.Config().Aliases {
			if alias == program {
				return l
			}
		}
	}
	return nil
}

func (h *Highlighter) spans(l chroma.Lexer, text string) [][]tui.TextSpan {
	if text == "" || len(text) > MaxTextBytes || h.abandoned.Load() > 0 || probe.Binary(text) {
		return nil
	}
	text = strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if text == "" {
		return nil
	}
	const running, abandoned, finished = 0, 1, 2
	var state atomic.Int32
	result := make(chan [][]tui.TextSpan, 1)
	go func() {
		out := lex(l, text, func() bool { return state.Load() == abandoned })
		result <- out
		if !state.CompareAndSwap(running, finished) {
			h.abandoned.Add(-1)
		}
	}()
	timer := time.NewTimer(h.maxTime)
	defer timer.Stop()
	select {
	case out := <-result:
		return out
	case <-timer.C:
	}
	// Counted before the lexer can see it, so that its end never precedes the count.
	h.abandoned.Add(1)
	if !state.CompareAndSwap(running, abandoned) {
		h.abandoned.Add(-1)
	}
	return nil
}

// lex returns the sections of text, or nil once stopped reports true or if the lexer fails.
func lex(l chroma.Lexer, text string, stopped func() bool) (out [][]tui.TextSpan) {
	defer func() {
		// The lexers report a damaged state by a panic; a text must never end the application.
		if recover() != nil {
			out = nil
		}
	}()
	input := lexerInput(text)
	next, err := l.Tokenise(&chroma.TokeniseOptions{State: "root"}, input)
	if err != nil {
		return nil
	}
	p := newPlacer(text)
	rest, empty := input, 0
	for t := next(); t != chroma.EOF && rest != ""; t = next() {
		if stopped() {
			return nil
		}
		// From a token that is not the next piece of the text on, no position is known.
		if !strings.HasPrefix(rest, t.Value) {
			break
		}
		if empty++; t.Value != "" {
			empty = 0
		}
		if empty > maxEmptyTokens {
			break
		}
		p.place(len(t.Value), roleOf(t))
		rest = rest[len(t.Value):]
	}
	return p.out
}

// lexerInput is text in a form that no lexer changes the length of, with a line break at its end: chroma
// turns an invalid byte into a longer character and drops or replaces carriage returns. Lines that are too
// long are blanked, with their length kept only by the placer.
func lexerInput(text string) string {
	var b strings.Builder
	b.Grow(len(text) + 1)
	for line := range strings.SplitSeq(text, "\n") {
		if len(line) <= highlight.MaxLineBytes {
			for i := 0; i < len(line); {
				r, w := utf8.DecodeRuneInString(line[i:])
				switch {
				case r == utf8.RuneError && w == 1:
					b.WriteByte('?')
				case r == '\r':
					b.WriteByte(' ')
				default:
					b.WriteString(line[i : i+w])
				}
				i += w
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// placer turns consecutive pieces of the lexer's input into sections of the lines of the text.
type placer struct {
	lines []string
	out   [][]tui.TextSpan
	line  int
	at    int // byte in the line
}

func newPlacer(text string) *placer {
	lines := strings.Split(text, "\n")
	return &placer{lines: lines, out: make([][]tui.TextSpan, min(len(lines), tui.TextViewMaxLines))}
}

func (p *placer) place(n int, role tui.TextRole) {
	for n > 0 && p.line < len(p.out) {
		line := p.lines[p.line]
		if len(line) > highlight.MaxLineBytes {
			line = ""
		}
		end := min(p.at+n, len(line))
		n -= end - p.at
		p.add(line, end, role)
		p.at = end
		if n > 0 { // the line break
			n--
			p.line, p.at = p.line+1, 0
		}
	}
}

// add adds line[p.at:end] without the blanks around it, or extends the section before it.
func (p *placer) add(line string, end int, role tui.TextRole) {
	if role == tui.TextRolePlain {
		return
	}
	piece := line[p.at:end]
	start := p.at + len(piece) - len(strings.TrimLeft(piece, " \t"))
	end = p.at + len(strings.TrimRight(piece, " \t"))
	for start < end && !utf8.RuneStart(line[start]) {
		start++
	}
	for end > start && end < len(line) && !utf8.RuneStart(line[end]) {
		end--
	}
	if start >= end {
		return
	}
	spans := p.out[p.line]
	if k := len(spans) - 1; k >= 0 && spans[k].End == start && spans[k].Role == role {
		spans[k].End = end
		return
	}
	p.out[p.line] = append(spans, tui.TextSpan{Start: start, End: end, Role: role})
}

func roleOf(t chroma.Token) tui.TextRole {
	switch t.Type {
	case chroma.KeywordType, chroma.NameClass, chroma.NameException, chroma.NameNamespace:
		return tui.TextRoleType
	case chroma.NameBuiltin, chroma.NameDecorator:
		return tui.TextRoleFunction
	case chroma.NameAttribute, chroma.NameProperty, chroma.NameLabel:
		return tui.TextRoleKey
	case chroma.NameTag, chroma.NameBuiltinPseudo, chroma.NameKeyword, chroma.OperatorWord, chroma.OperatorReserved,
		chroma.GenericHeading, chroma.GenericSubheading, chroma.GenericPrompt, chroma.GenericDeleted:
		return tui.TextRoleKeyword
	case chroma.NameConstant, chroma.LiteralDate:
		return tui.TextRoleNumber
	case chroma.NameEntity, chroma.CommentPreprocFile, chroma.GenericInserted:
		return tui.TextRoleString
	case chroma.CommentPreproc:
		// Some lexers give compiler directives in comments this type.
		if strings.HasPrefix(t.Value, "//") || strings.HasPrefix(t.Value, "/*") {
			return tui.TextRoleComment
		}
		return tui.TextRoleKeyword
	}
	switch t.Type.SubCategory() {
	case chroma.NameVariable:
		return tui.TextRoleKey
	case chroma.NameFunction:
		return tui.TextRoleFunction
	case chroma.LiteralNumber:
		return tui.TextRoleNumber
	}
	switch t.Type.Category() {
	case chroma.Keyword:
		return tui.TextRoleKeyword
	case chroma.Literal:
		return tui.TextRoleString
	case chroma.Comment:
		return tui.TextRoleComment
	}
	return tui.TextRolePlain
}
