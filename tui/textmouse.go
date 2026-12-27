package tui

import (
	"time"
	"unicode"

	"charm.land/lipgloss/v2"
)

// fieldGrip is the text field the left button selects in.
type fieldGrip struct {
	line   *textLine
	anchor int
}

// fieldPress is a press in a text field.
type fieldPress struct {
	line *textLine
	x, y int
	at   time.Time
}

// lineTarget marks the cells the text of a field is drawn in, from its first column. It takes no part in what a
// click hits, so it goes behind the target that does.
func lineTarget(line *textLine, x, y, width int) Target {
	return Target{Rect: Rect{X: x, Y: y, Width: width, Height: 1}, line: line}
}

// rowTarget marks one row of a text of several lines, which holds the runes from up to to.
func rowTarget(line *textLine, x, y, width, from, to int) Target {
	t := lineTarget(line, x, y, width)
	t.row, t.from, t.to = true, from, to
	return t
}

// posIn is the cursor position under column x of the target.
func (t Target) posIn(x int) int {
	if !t.row {
		return t.line.posAt(x)
	}
	used := 0
	for i := t.from; i < min(t.to, len(t.line.runes)); i++ {
		if used += lipgloss.Width(fieldCell(t.line.runes[i])); x < used {
			return i
		}
	}
	return min(t.to, len(t.line.runes))
}

// posAt is the cursor position under column x of the last drawing; left of the field it is one character before
// the first shown, so that a drag scrolls.
func (t *textLine) posAt(x int) int {
	if x < 0 {
		return max(t.offset-1, 0)
	}
	used := 0
	for i := t.offset; i < len(t.runes); i++ {
		cell := t.mask
		if cell == "" {
			cell = fieldCell(t.runes[i])
		}
		if used += lipgloss.Width(cell); x < used {
			return i
		}
	}
	return len(t.runes)
}

// selectWord selects the word, or the run of spaces, at pos; all of a masked line, which shows no boundaries.
func (t *textLine) selectWord(pos int) {
	if t.secret || t.mask != "" || len(t.runes) == 0 {
		t.selectAll()
		return
	}
	pos = max(min(pos, len(t.runes)-1), 0)
	space := unicode.IsSpace(t.runes[pos])
	from, to := pos, pos+1
	for from > 0 && unicode.IsSpace(t.runes[from-1]) == space {
		from--
	}
	for to < len(t.runes) && unicode.IsSpace(t.runes[to]) == space {
		to++
	}
	t.move(to)
	t.anchor, t.marked = from, true
}

// fieldAt is the text field on top at the cell x, y.
func (m *MouseMap) fieldAt(x, y int) (Target, bool) {
	for i := len(m.targets) - 1; i >= 0; i-- {
		t := m.targets[i]
		r := t.Rect
		if (t.line != nil || t.element() || t.bar.part != nil) && x >= r.X && x < r.X+r.Width && y >= r.Y && y < r.Y+r.Height {
			return t, t.line != nil
		}
	}
	return Target{}, false
}

// targetOf is the target of the field line in this frame.
func (m *MouseMap) targetOf(line *textLine) (Target, bool) {
	for _, t := range m.targets {
		if line != nil && t.line == line {
			return t, true
		}
	}
	return Target{}, false
}

// rowOf is the target of the field line in this frame whose row lies nearest to row y.
func (m *MouseMap) rowOf(line *textLine, y int) (best Target, found bool) {
	for _, t := range m.targets {
		if line != nil && t.line == line && (!found || max(t.Rect.Y-y, y-t.Rect.Y) < max(best.Rect.Y-y, y-best.Rect.Y)) {
			best, found = t, true
		}
	}
	return best, found
}

func (m *MouseMap) pressField(x, y int, double bool) {
	t, ok := m.fieldAt(x, y)
	if m.clicks != nil {
		m.clicks.field = fieldGrip{}
	}
	if !ok {
		return
	}
	// A field has no click target of its own everywhere, so it tells its double click itself; double is set
	// where the first click met the row before the field drew its text.
	if c := m.clicks; c != nil {
		last, within := c.fieldPressed, c.Within
		if within <= 0 {
			within = DoubleClickTime
		}
		now := c.now()
		again := last.line == t.line && last.y == y && x-last.x >= -1 && x-last.x <= 1 && now.Sub(last.at) <= within
		c.fieldPressed = fieldPress{t.line, x, y, now}
		if again {
			double, c.fieldPressed = true, fieldPress{}
		}
	}
	pos := t.posIn(x - t.Rect.X)
	if double {
		t.line.selectWord(pos)
		return
	}
	t.line.move(pos)
	if m.clicks != nil {
		m.clicks.field = fieldGrip{t.line, t.line.cursor}
	}
}

// dragField selects from where the button went down to the cell x, y; up ends the drag.
func (m *MouseMap) dragField(x, y int, up bool) {
	if m.clicks == nil {
		return
	}
	grip := m.clicks.field
	if t, ok := m.rowOf(grip.line, y); ok {
		// Motion within the cell of the press selects nothing.
		if pos := t.posIn(x - t.Rect.X); pos != grip.line.cursor {
			grip.line.move(pos)
			grip.line.anchor, grip.line.marked = grip.anchor, true
		}
	}
	if up {
		m.clicks.field = fieldGrip{}
	}
}
