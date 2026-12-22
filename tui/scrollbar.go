package tui

import tea "charm.land/bubbletea/v2"

// scrollRef is the target item of a scroll bar. No part reads it: the MouseMap scrolls the part itself.
const scrollRef = "\x00scroll"

// scroller is a part that shows a scroll bar. scrollTo makes at the first place in sight; the part stops at its ends.
type scroller interface{ scrollTo(at int) }

// scrollbar is the scroll bar of one drawing of part: of total places, such as rows, shown are in sight from at on.
type scrollbar struct {
	part             scroller
	at, shown, total int
}

// last is the greatest first place in sight, 0 where everything is, and then there is no bar.
func (b scrollbar) last() int { return max(b.total-b.shown, 0) }

// target is the bar over r, one cell wide. It stands behind the targets of the rows beside it, so it lies on top.
func (b scrollbar) target(r Rect, zone FocusZone) Target {
	return Target{Rect: r, Zone: zone, Item: scrollRef, bar: b}
}

// thumb is where the part in sight stands on a track of height rows. It touches an end of the track only where the
// content is at that end, as far as the track has the rows to tell.
func (b scrollbar) thumb(height int) (top, size int) {
	last := b.last()
	if height < 2 || last == 0 {
		return 0, max(height, 0)
	}
	size = min(max(divRound(height*b.shown, b.total), 1), height-1)
	free := height - size
	switch {
	case b.at <= 0:
		return 0, size
	case b.at >= last:
		return free, size
	}
	return min(max(divRound(b.at*free, last), 1), free-1), size
}

// place is the first place in sight with the thumb at row top of the track.
func (b scrollbar) place(top, height int) int {
	_, size := b.thumb(height)
	free := height - size
	if free <= 0 {
		return b.at
	}
	return divRound(min(max(top, 0), free)*b.last(), free)
}

func divRound(a, b int) int { return (2*a + b) / (2 * b) }

// drawBars draws the bars among targets, which count from the first cell of lines, as the last cell of their lines.
func (s Styles) drawBars(lines []string, targets []Target) {
	thumb := StyleHint
	if s.Render(thumb, "x") == s.Render(StyleBorder, "x") {
		thumb = StyleText
	}
	for _, t := range targets {
		if t.bar.part == nil {
			continue
		}
		top, size := t.bar.thumb(t.Rect.Height)
		for i := range t.Rect.Height {
			cell := s.Render(StyleBorder, s.Glyph(GlyphScrollTrack))
			if i >= top && i < top+size {
				cell = s.Render(thumb, s.Glyph(GlyphScrollThumb))
			}
			line := &lines[t.Rect.Y+i]
			*line = Pad(Clip(*line, t.Rect.X), t.Rect.X) + cell
		}
	}
}

// scrollBar puts bar beside lines, height rows of column x from row y on, where not everything is in sight. Where the
// width leaves nothing beside it, x is 0 and there is none.
func (s Styles) scrollBar(lines []string, targets []Target, bar scrollbar, x, y, height int, zone FocusZone) ([]string, []Target) {
	if bar.last() == 0 || x < 1 || height < 1 {
		return lines, targets
	}
	t := bar.target(Rect{X: x, Y: y, Width: 1, Height: height}, zone)
	lines = padLines(lines, y+height)
	s.drawBars(lines, []Target{t})
	return lines, append(targets, t)
}

// barGrip is the scroll bar the left button holds: the row of its thumb under the pointer and the row of the screen
// the pointer was on last.
type barGrip struct {
	part   scroller
	row, y int
}

// barOf is the target of the scroll bar of part in this frame.
func (m *MouseMap) barOf(part scroller) (Target, bool) {
	for _, t := range m.targets {
		if part != nil && t.bar.part == part {
			return t, true
		}
	}
	return Target{}, false
}

// scroll moves the part whose scroll bar the event presses or drags. A press beside the thumb brings the thumb there.
func (m *MouseMap) scroll(msg tea.MouseMsg) {
	event := msg.Mouse()
	switch msg.(type) {
	case tea.MouseClickMsg:
		m.clicks.hold(barGrip{})
		t, ok := m.top(event.X, event.Y)
		if !ok || t.bar.part == nil || !m.presses(event) {
			return
		}
		height, y := t.Rect.Height, event.Y-t.Rect.Y
		top, size := t.bar.thumb(height)
		if y < top || y >= top+size {
			top = min(max(y-size/2, 0), height-size)
			t.bar.part.scrollTo(t.bar.place(top, height))
		}
		m.clicks.hold(barGrip{part: t.bar.part, row: y - top, y: event.Y})
	case tea.MouseMotionMsg, tea.MouseReleaseMsg:
		if m.clicks == nil {
			return
		}
		grip := m.clicks.grip
		// Many places may share a row of the track, so a pointer that keeps its row moves nothing.
		if t, ok := m.barOf(grip.part); ok && event.Y != grip.y {
			grip.part.scrollTo(t.bar.place(event.Y-t.Rect.Y-grip.row, t.Rect.Height))
			grip.y = event.Y
		}
		if _, up := msg.(tea.MouseReleaseMsg); up {
			grip = barGrip{}
		}
		m.clicks.hold(grip)
	}
}

func (c *Clicks) hold(grip barGrip) {
	if c != nil {
		c.grip = grip
	}
}
