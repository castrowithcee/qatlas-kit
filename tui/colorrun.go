package tui

import (
	"context"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
)

// HighlightParts finds the sections of text and hands them over in parts, such as highlight.Parts with a file name:
// part takes those of the first lines, then those of the lines after them, each list as TextView.SetText takes it. It
// runs outside of the event loop, calls part from its own goroutine, never after it returned, and ends soon once ctx is
// done. The error says why the text or a part of it has no sections.
type HighlightParts func(ctx context.Context, text string, part func(spans [][]TextSpan)) error

// colorPartPause is the least time between two messages of a run, as each draws the screen anew.
const colorPartPause = 100 * time.Millisecond

// coloring is the state of a part that colours its text: at most one run, which goes on in commands one after another.
type coloring struct {
	run     *colorRun
	waiting bool  // a command waits for the next part of the run
	err     error // why the last run left text plain
}

// colorRun is the colouring of one text. The event loop owns cancelled and at; the run keeps what it finds until a
// command takes it, so it ends also where no command does.
type colorRun struct {
	ctx       context.Context
	cancel    context.CancelFunc
	cancelled bool
	at        int // lines taken

	news chan struct{}
	done chan struct{}

	mu    sync.Mutex
	lines [][]textRun
	err   error
	crash any
}

// colorPart is what a run found since its last message.
type colorPart struct {
	run   *colorRun
	lines [][]textRun
	done  bool
	err   error
}

// colorJob is what a run does. lines turns the sections of the next lines of text into runs, outside of the event loop.
type colorJob struct {
	text  func() string
	lines func(text string) func(spans [][]TextSpan) [][]textRun
	parts HighlightParts
	// whole gives the sections of the whole text, in one message. It stands in for parts.
	whole func(text string) [][]TextSpan
}

// start returns the command that runs job and waits for its first part.
func (c *coloring) start(job colorJob) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	r := &colorRun{ctx: ctx, cancel: cancel, news: make(chan struct{}, 1), done: make(chan struct{})}
	c.run, c.waiting = r, true
	return func() tea.Msg {
		if job.whole != nil {
			r.work(job)
		} else {
			go r.work(job)
		}
		return r.wait()
	}
}

// next returns the command that waits for the next part, nil while one does.
func (c *coloring) next() tea.Cmd {
	if c.waiting {
		return nil
	}
	c.waiting = true
	r := c.run
	return func() tea.Msg {
		select {
		case <-r.done:
		case <-time.After(colorPartPause):
		}
		return r.wait()
	}
}

// stop ends the run, as its text is not that of the part any more.
func (c *coloring) stop() {
	if c.run != nil {
		c.run.cancelled = true
		c.run.cancel()
	}
}

// take accepts the message of the run. It returns the lines found and the first of them, none of a stopped run, and
// whether the whole text is done.
func (c *coloring) take(m colorPart) (first int, lines [][]textRun, done bool) {
	r := c.run
	c.waiting = false
	if m.done {
		r.cancel()
		c.run = nil
	}
	if r.cancelled {
		return 0, nil, false
	}
	if m.done {
		c.err = m.err
	}
	first = r.at
	r.at += len(m.lines)
	return first, m.lines, m.done
}

func (r *colorRun) work(job colorJob) {
	defer close(r.done)
	defer func() {
		if p := recover(); p != nil {
			r.mu.Lock()
			r.crash = p
			r.mu.Unlock()
		}
	}()
	text := job.text()
	lines := job.lines(text)
	part := func(spans [][]TextSpan) {
		found := lines(spans)
		r.mu.Lock()
		r.lines = append(r.lines, found...)
		r.mu.Unlock()
		select {
		case r.news <- struct{}{}:
		default:
		}
	}
	var err error
	if job.whole != nil {
		part(job.whole(text))
	} else {
		err = job.parts(r.ctx, text, part)
	}
	r.mu.Lock()
	r.err = err
	r.mu.Unlock()
}

// wait returns what the run found since the last message, once there is something.
func (r *colorRun) wait() tea.Msg {
	select {
	case <-r.news:
	case <-r.done:
	}
	m := colorPart{run: r}
	select {
	case <-r.done:
		m.done = true
	default:
	}
	r.mu.Lock()
	m.lines, m.err = r.lines, r.err
	r.lines = nil
	crash := r.crash
	r.mu.Unlock()
	if crash != nil {
		panic(crash) // in a command, where the runtime restores the terminal
	}
	return m
}

// lineRuns checks the sections of the lines of text, those of the next lines at every call.
func lineRuns(text string) func(spans [][]TextSpan) [][]textRun {
	more := true
	return func(spans [][]TextSpan) [][]textRun {
		out := make([][]textRun, 0, len(spans))
		for i := 0; i < len(spans) && more; i++ {
			var line string
			if line, text, more = strings.Cut(text, "\n"); more {
				line = strings.TrimSuffix(line, "\r")
			}
			out = append(out, normalizeSpans(line, spans[i]))
		}
		return out
	}
}
