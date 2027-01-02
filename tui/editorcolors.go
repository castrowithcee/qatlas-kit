package tui

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// editorSplices is how many changes of the number of lines one step may make before the colours behind them
// are dropped until the next result, as each moves the colours of every later line.
const editorSplices = 16

// A run over a text of more than editorColorsAtOnce starts only once no key was pressed for editorColorPause, so typing
// does not begin it again and again. Each run that a key ends doubles the pause, up to editorColorPauseMax, until one
// reaches its end.
const (
	editorColorsAtOnce  = 64 << 10
	editorColorPause    = 300 * time.Millisecond
	editorColorPauseMax = 4 * editorColorPause
)

// editorColors are the coloured sections of every line as the last results gave them, kept at their text
// through the edits since.
type editorColors struct {
	coloring
	lines    [][]textRun // a missing line is plain
	revision uint64      // the text whose run is done
	running  uint64      // the text of the run
	edited   bool        // since the last run or pause began
	pausing  bool
	pause    time.Duration // the next one, at least editorColorPause
	splices  int
}

// editorPaused is the end of a pause before the next run.
type editorPaused struct{ editor *Editor }

// Recolor returns the command for the work that takes the whole text: it runs EditorSpec.Highlight or HighlightParts,
// splits the text for the formatted display and, in a large text, searches. It is nil while that work runs or nothing is
// due. The application calls it after every message, hands the command to the runtime and its message to Handle. Until
// then the text keeps the colours it had.
func (e *Editor) Recolor() tea.Cmd {
	return tea.Batch(e.recolor(), e.searchAll(), e.reformat())
}

// HighlightError is why the last run of EditorSpec.HighlightParts left the text or a part of it without colours. It is
// nil while the first run over a loaded text goes on and where that function gives no error.
func (e *Editor) HighlightError() error { return e.colors.err }

func (e *Editor) recolor() tea.Cmd {
	c := &e.colors
	if c.run != nil {
		return c.next()
	}
	revision := e.m.revision()
	if e.spec.Highlight == nil && e.spec.HighlightParts == nil || c.pausing || c.revision == revision {
		return nil
	}
	wait := c.edited && e.m.text.size > editorColorsAtOnce
	c.edited = false
	if wait {
		c.pausing = true
		return tea.Tick(max(c.pause, editorColorPause), func(time.Time) tea.Msg { return editorPaused{e} })
	}
	c.running = revision
	return c.start(colorJob{text: e.m.text.frozen().String, lines: lineRuns, parts: e.spec.HighlightParts, whole: e.spec.Highlight})
}

// Handle takes the message of a command of Recolor and reports whether msg was one of this editor. The result
// for a text that was edited meanwhile is dropped; the next Recolor asks again.
func (e *Editor) Handle(msg tea.Msg) bool {
	switch m := msg.(type) {
	case editorFound:
		if m.editor == e {
			e.found(m)
			return true
		}
	case editorFormatted:
		if m.editor == e {
			e.formatted(m)
			return true
		}
	case editorPaused:
		if m.editor == e {
			e.colors.pausing = false
			return true
		}
	case colorPart:
		if m.run == e.colors.run {
			e.colors.put(m)
			return true
		}
	}
	return false
}

// put takes the colours of the next lines over those before. Behind the lines of a run that did not reach the end the
// colours stay as they were.
func (c *editorColors) put(m colorPart) {
	first, lines, done := c.take(m)
	n := copy(c.lines[min(first, len(c.lines)):], lines)
	c.lines = append(c.lines, lines[n:]...)
	switch {
	case done:
		c.revision, c.pause = c.running, 0
		if c.err == nil {
			c.lines = c.lines[:first+len(lines)]
		}
	case m.done:
		c.pause = min(max(2*c.pause, 2*editorColorPause), editorColorPauseMax)
	}
}

// swapping moves the colours, the matches and the formatted blocks along before the text takes a replacement.
func (e *Editor) swapping(at int, removed, inserted string) {
	e.search.swap(at, len(removed), len(inserted), e.m.text.size)
	e.format.swap(formatEdit{at, len(removed), len(inserted), e.m.text.size})
	// Undo may lead back to the coloured text, but what was deleted on the way came back plain.
	e.colors.revision, e.colors.edited = 0, true
	e.colors.stop()
	if len(e.colors.lines) > 0 {
		line := e.m.text.lineAt(at)
		e.colors.swap(line, at-e.m.text.lineStart(line), removed, inserted)
	}
}

// swap keeps the colours before byte col of line and those behind removed at their text. What is inserted into
// a line takes the colour of the character before it.
func (c *editorColors) swap(line, col int, removed, inserted string) {
	if line >= len(c.lines) {
		return
	}
	gone, added := strings.Count(removed, "\n"), strings.Count(inserted, "\n")
	if gone == 0 && added == 0 {
		runs := c.lines[line]
		for i := runAt(runs, col); i < len(runs); i++ {
			runs[i].end = max(runs[i].end-len(removed), col) + len(inserted)
		}
		return
	}
	var tail []textRun
	from, to := col+len(removed), col+len(inserted)
	if gone > 0 {
		from = len(removed) - strings.LastIndexByte(removed, '\n') - 1
	}
	if added > 0 {
		to = len(inserted) - strings.LastIndexByte(inserted, '\n') - 1
	}
	if line+gone < len(c.lines) {
		tail = tailRuns(c.lines[line+gone], from, to)
	}
	head := headRuns(c.lines[line], col)
	if added == 0 && len(tail) > 0 {
		if len(head) > 0 && tail[0].end == to {
			if end := head[len(head)-1].end; end < col {
				head = append(head, textRun{end: col})
			}
			head[len(head)-1].end = to
			tail = tail[1:]
		}
		head = append(head, tail...)
	}
	if gone != added {
		if c.splices++; c.splices > editorSplices {
			c.lines = c.lines[:line+1]
			c.lines[line] = head
			return
		}
		c.lines = slices.Replace(c.lines, line+1, min(line+gone+1, len(c.lines)), make([][]textRun, added)...)
	}
	c.lines[line] = head
	if added > 0 && line+added < len(c.lines) {
		c.lines[line+added] = tail
	}
}

// runAt is the index of the run that holds the byte before n, the first one for byte 0.
func runAt(runs []textRun, n int) int {
	i, _ := slices.BinarySearchFunc(runs, n, func(r textRun, n int) int { return r.end - n })
	return i
}

// headRuns are the runs of the first n bytes. They share the memory of runs.
func headRuns(runs []textRun, n int) []textRun {
	if n == 0 {
		return nil
	}
	i := runAt(runs, n)
	if i == len(runs) {
		return runs[:i:i]
	}
	runs[i].end = n
	return runs[: i+1 : i+1]
}

// tailRuns is a copy of the runs from byte from on, which moves to byte to, plain before it.
func tailRuns(runs []textRun, from, to int) []textRun {
	runs = runs[runAt(runs, from+1):]
	if len(runs) == 0 {
		return nil
	}
	out := make([]textRun, 0, len(runs)+1)
	if to > 0 {
		out = append(out, textRun{end: to})
	}
	for _, r := range runs {
		r.end += to - from
		out = append(out, r)
	}
	return out
}
