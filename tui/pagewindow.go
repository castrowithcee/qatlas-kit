package tui

// PageWindow is the window of a page that a part outside this package draws itself, such as a Modal of another
// package: the frame, place and key line of the windows of this package.
type PageWindow struct {
	Title string
	// Hints are the key line, as Keymap.Hints returns them.
	Hints []HintGroup
	// Back is the action of the close sign; empty draws none.
	Back ActionID
	// Body draws the content in at most rows lines of width cells, whose last column is for a scroll bar. Each line
	// is styled text in which the data are escaped. The targets count from the first cell of the first line.
	Body func(width, rows int) (lines []string, targets []Target)
}

// pageMinRows is the fewest content rows a PageWindow over the screen keeps before it gives way to View.
const pageMinRows = 6

// OverlayPage draws page over screen as a window centred in room, with the rest of the screen dimmed. The window is as
// high as its content. ok is false where room is too small for a window; the application then draws the content in the
// workspace.
func (s Styles) OverlayPage(screen string, page PageWindow, width, height int, room Rect) (view string, targets []Target, ok bool) {
	inner := min(dialogMaxInner, room.Width-8)
	if inner < dialogMinInner || page.Body == nil {
		return "", nil, false
	}
	keyLine, keyTargets := s.keyLines(page.Hints, inner, false)
	rows := room.Height - 2 - 1 - len(keyLine)
	if rows < pageMinRows {
		return "", nil, false
	}
	lines, ts := page.Body(inner+1, rows)
	lines = append(append([]string(nil), lines[:min(len(lines), rows)]...), "")
	ts = append(ts, OffsetTargets(keyTargets, 0, len(lines))...)
	lines = append(lines, keyLine...)
	box, closing := s.windowPanel(PanelSpec{Title: page.Title, Lines: lines, Width: inner + 4, Height: len(lines) + 2, Focused: true, flush: true}, page.Back)
	top := room.Y + (room.Height-len(box))/2
	left := room.X + (room.Width-inner-4)/2
	ts = append(ts, OffsetTargets(closing, -2, -1)...)
	return overlay(screen, box, width, height, top, left, s), OffsetTargets(ts, left+2, top+1), true
}
