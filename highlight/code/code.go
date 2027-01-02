package code

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/castrowithcee/qatlas-kit/highlight"
	"github.com/castrowithcee/qatlas-kit/highlight/internal/probe"
	"github.com/castrowithcee/qatlas-kit/tui"
)

const (
	// MaxTextBytes is the longest text of a chroma language that gets sections.
	MaxTextBytes = 20 << 20
	// MaxTime is how long a lexer may take without getting ahead in the text before it is given up. A text of which a
	// lexer reads more in that time may take longer.
	MaxTime = 2 * time.Second
)

// maxStepBytes is MaxTextBytes for a lexer that reads the whole text in one step, since it cannot be stopped within it.
const maxStepBytes = 1 << 20

// Why a text of a known language stays plain, or a part of it, beside the errors of package highlight.
var (
	// ErrStalled says that the lexer did not get ahead for MaxTime.
	ErrStalled = errors.New("highlight: the lexer stands still")
	// ErrBusy says that a lexer given up on an earlier text still runs.
	ErrBusy = errors.New("highlight: the lexer of an earlier text has not ended")
	// ErrLexer says that the lexer failed.
	ErrLexer = errors.New("highlight: the lexer failed")
)

// Highlighter finds the sections of texts. It is safe for concurrent use.
type Highlighter struct {
	maxTime time.Duration
	html    chroma.Lexer

	mu sync.Mutex
	// abandoned are the ends of the lexers that were given up and may still run.
	abandoned []<-chan struct{}
}

// New returns a Highlighter.
func New() *Highlighter { return &Highlighter{maxTime: MaxTime, html: newHTML()} }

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
// tui.TextView.SetText together with text. It returns once the whole text is read, and nil where all of it stays plain.
func (h *Highlighter) Highlight(name, text string) [][]tui.TextSpan {
	var out [][]tui.TextSpan
	_ = h.Parts(context.Background(), name, text, func(spans [][]tui.TextSpan) { out = append(out, spans...) })
	if out == nil {
		return nil
	}
	// The lines behind the place where a lexer stopped.
	lines := min(strings.Count(strings.TrimSuffix(text, "\n"), "\n")+1, tui.TextViewMaxLines)
	return append(out, make([][]tui.TextSpan, lines-len(out))...)
}

// Parts is Highlight in parts, for tui.EditorSpec.HighlightParts and tui.TextViewSpec.HighlightParts: it calls part
// with the sections of the first lines as soon as they are known, then with those of the lines after them, until the
// text ends or ctx is done. What part was given stays right, whatever comes after it.
//
// The error says why the text or a part of it stays plain: ErrStalled, ErrBusy, ErrLexer, highlight.ErrBinary,
// highlight.ErrTooLarge, highlight.ErrLongLine or that of ctx. It is nil for an unknown language and an empty text, for
// which part is not called.
func (h *Highlighter) Parts(ctx context.Context, name, text string, part func(spans [][]tui.TextSpan)) error {
	if highlight.Detect(name, text) != highlight.FormatNone {
		return highlight.Parts(ctx, name, text, part)
	}
	l := lexerOf(name, text)
	if l == nil {
		return nil
	}
	switch l.Config().Name {
	case "HTML", "Svelte":
		// That of Svelte reads the whole text in one step, with any lexer the text names, so a text could keep it
		// running for good. HTML covers the markup, the styles and the scripts.
		l = h.html
	case "ERB", "PHTML", "YAML+Jinja":
		if len(text) > maxStepBytes {
			return highlight.ErrTooLarge
		}
	}
	return h.parts(ctx, l, text, part)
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
