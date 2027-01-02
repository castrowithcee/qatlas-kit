package code

import (
	"context"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"

	"github.com/castrowithcee/qatlas-kit/highlight"
	"github.com/castrowithcee/qatlas-kit/highlight/internal/probe"
	"github.com/castrowithcee/qatlas-kit/tui"
)

const (
	// partTime is the time between two parts.
	partTime = 50 * time.Millisecond
	// minAdvance is how many bytes of the text a lexer has to read within MaxTime. It is far below the speed of any
	// lexer on a slow machine, and bounds the time for a text made to be expensive.
	minAdvance = 16 << 10
	// maxEmptyTokens is how many tokens without text in a row show that a lexer goes round in a circle.
	maxEmptyTokens = 1000
)

// run is one text in the hands of a lexer, which works in a goroutine of its own, since it cannot be stopped within a
// token.
type run struct {
	done chan struct{} // closed when the lexer has ended

	mu      sync.Mutex
	placer  placer
	read    int // bytes of the text
	stopped bool
	err     error
}

// parts runs l over text and hands over its sections as Parts describes.
func (h *Highlighter) parts(ctx context.Context, l chroma.Lexer, text string, part func(spans [][]tui.TextSpan)) error {
	if probe.Binary(text) {
		return highlight.ErrBinary
	}
	if len(text) > MaxTextBytes {
		return highlight.ErrTooLarge
	}
	text = strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if text == "" {
		return nil
	}
	if err := h.awaitAbandoned(ctx); err != nil {
		return err
	}
	input := lexerInput(text)
	r := &run{done: make(chan struct{}), placer: newPlacer(text)}
	go r.lex(l, input)
	tick := time.NewTicker(partTime)
	defer tick.Stop()
	cancelled := ctx.Done()
	// The ticks without progress are counted, not the time: a machine at its limit or back from sleep drops ticks.
	waited, read := 0, 0
	for {
		select {
		case <-r.done:
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if out := r.take(true); len(out) > 0 {
				part(out)
			}
			return r.reason()
		case <-cancelled:
			// Mostly the lexer ends with its next token.
			r.stop()
			cancelled, waited = nil, 0
		case <-tick.C:
			if waited++; time.Duration(waited)*partTime >= h.maxTime {
				now := r.progress()
				if now-read < minAdvance || ctx.Err() != nil {
					r.stop()
					h.abandon(r.done)
					if ctx.Err() != nil {
						return ctx.Err()
					}
					if out := r.take(true); len(out) > 0 {
						part(out)
					}
					return ErrStalled
				}
				waited, read = 0, now
			}
			if ctx.Err() != nil {
				continue
			}
			if out := r.take(false); len(out) > 0 {
				part(out)
			}
		}
	}
}

// abandon keeps the end of a lexer that did not stop.
func (h *Highlighter) abandon(done <-chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.abandoned = append(h.running(), done)
}

// running are the abandoned lexers that have not ended. The caller holds the lock.
func (h *Highlighter) running() []<-chan struct{} {
	var out []<-chan struct{}
	for _, done := range h.abandoned {
		select {
		case <-done:
		default:
			out = append(out, done)
		}
	}
	return out
}

// awaitAbandoned waits until no abandoned lexer runs, for as long as one may stand still, so they never pile up.
func (h *Highlighter) awaitAbandoned(ctx context.Context) error {
	h.mu.Lock()
	h.abandoned = h.running()
	abandoned := h.abandoned
	h.mu.Unlock()
	late := time.NewTimer(h.maxTime)
	defer late.Stop()
	for _, done := range abandoned {
		select {
		case <-done:
		case <-late.C:
			return ErrBusy
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return ctx.Err()
}

// lex places the tokens of l until the text ends, the run is stopped or l fails.
func (r *run) lex(l chroma.Lexer, input string) {
	defer close(r.done)
	defer func() {
		// The lexers report a damaged state by a panic; a text must never end the application.
		if recover() != nil {
			r.fail(ErrLexer)
		}
	}()
	next, err := l.Tokenise(&chroma.TokeniseOptions{State: "root"}, input)
	if err != nil {
		r.fail(ErrLexer)
		return
	}
	rest, empty := input, 0
	for t := next(); t != chroma.EOF && rest != ""; t = next() {
		if empty++; t.Value != "" {
			empty = 0
		}
		// From a token that is not the next piece of the text on, no position is known.
		if empty > maxEmptyTokens || !strings.HasPrefix(rest, t.Value) {
			r.fail(ErrLexer)
			return
		}
		rest = rest[len(t.Value):]
		if !r.place(len(t.Value), roleOf(t)) {
			return
		}
	}
	if strings.TrimSpace(rest) != "" {
		r.fail(ErrLexer)
		return
	}
	r.place(len(rest), tui.TextRolePlain)
}

// place takes the next n bytes of the text and reports whether the lexer is to go on.
func (r *run) place(n int, role tui.TextRole) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return false
	}
	r.placer.place(n, role)
	r.read += n
	return r.placer.left > 0
}

func (r *run) fail(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.err = err
}

func (r *run) stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopped = true
}

func (r *run) progress() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.read
}

func (r *run) take(all bool) [][]tui.TextSpan {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.placer.take(all)
}

// reason is why the text, or a part of it, stays plain after the lexer has ended.
func (r *run) reason() error {
	switch {
	case r.err != nil:
		return r.err
	case r.placer.more:
		return highlight.ErrTooLarge
	case r.placer.long:
		return highlight.ErrLongLine
	}
	return nil
}

// lexerInput is text in a form that no lexer changes the length of, with a line break at its end: chroma
// turns an invalid byte into a longer character and drops or replaces carriage returns.
func lexerInput(text string) string {
	if !strings.Contains(text, "\r") && utf8.ValidString(text) {
		return text + "\n"
	}
	var b strings.Builder
	b.Grow(len(text) + 1)
	for i := 0; i < len(text); {
		r, w := utf8.DecodeRuneInString(text[i:])
		switch {
		case r == utf8.RuneError && w == 1:
			b.WriteByte('?')
		case r == '\r':
			b.WriteByte(' ')
		default:
			b.WriteString(text[i : i+w])
		}
		i += w
	}
	b.WriteByte('\n')
	return b.String()
}

// placer turns consecutive pieces of the lexer's input into sections of the lines of the text.
type placer struct {
	line string // the current line
	at   int    // byte in it
	rest string // the lines after it
	last bool   // there are none
	left int    // lines that still get an entry

	spans []tui.TextSpan // of the lines finished since the last take and, from first on, of the current one
	ends  []int          // where the spans of each finished line end
	first int

	long, more bool // a line was too long, and lines were left over
}

func newPlacer(text string) placer {
	p := placer{left: tui.TextViewMaxLines}
	p.cut(text)
	return p
}

func (p *placer) cut(text string) {
	line, rest, found := strings.Cut(text, "\n")
	p.line, p.rest, p.last, p.at = line, rest, !found, 0
	p.long = p.long || len(line) > highlight.MaxLineBytes
}

func (p *placer) place(n int, role tui.TextRole) {
	for n > 0 && p.left > 0 {
		end := min(p.at+n, len(p.line))
		n -= end - p.at
		if len(p.line) <= highlight.MaxLineBytes {
			p.add(end, role)
		}
		p.at = end
		if n > 0 { // the line break
			n--
			p.finish()
			p.more = p.left == 0 && !p.last
			p.cut(p.rest)
		}
	}
}

// finish ends the sections of the current line.
func (p *placer) finish() {
	p.ends = append(p.ends, len(p.spans))
	p.first = len(p.spans)
	p.left--
}

// take returns the sections of the lines finished since the last call, with all also those of a line that is not.
func (p *placer) take(all bool) [][]tui.TextSpan {
	if all && p.first < len(p.spans) {
		p.finish()
	}
	out := make([][]tui.TextSpan, len(p.ends))
	from := 0
	for i, end := range p.ends {
		if end > from {
			out[i] = p.spans[from:end:end]
		}
		from = end
	}
	p.spans, p.ends, p.first = append([]tui.TextSpan(nil), p.spans[p.first:]...), p.ends[:0], 0
	return out
}

// add adds the current line from p.at to end without the blanks around it, or extends the section before it.
func (p *placer) add(end int, role tui.TextRole) {
	if role == tui.TextRolePlain {
		return
	}
	line := p.line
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
	if k := len(p.spans) - 1; k >= p.first && p.spans[k].End == start && p.spans[k].Role == role {
		p.spans[k].End = end
		return
	}
	p.spans = append(p.spans, tui.TextSpan{Start: start, End: end, Role: role})
}
