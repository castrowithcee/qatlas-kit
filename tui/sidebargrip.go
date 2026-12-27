package tui

import tea "charm.land/bubbletea/v2"

// edgeGrip is the line beside a sidebar the left button holds, with the width it had at the press.
type edgeGrip struct {
	b    *Sidebar
	from int
}

// resize gives the sidebar whose line the event presses or drags the width up to the pointer.
func (m *MouseMap) resize(msg tea.MouseMsg) {
	if m.clicks == nil {
		return
	}
	event := msg.Mouse()
	switch msg.(type) {
	case tea.MouseClickMsg:
		m.clicks.letGo() // the release of an earlier drag may never have arrived
		if t, ok := m.top(event.X, event.Y); ok && t.edge != nil && m.presses(event) {
			m.clicks.edge = edgeGrip{b: t.edge, from: t.edge.width()}
		}
	case tea.MouseMotionMsg, tea.MouseReleaseMsg:
		if b := m.clicks.edge.b; b != nil {
			b.setWidth(event.X) // the sidebar starts at the first cell, so the line stands in the column of its width
		}
		if _, up := msg.(tea.MouseReleaseMsg); up {
			m.clicks.letGo()
		}
	}
}

// letGo ends a drag of the line beside a sidebar and reports a changed width.
func (c *Clicks) letGo() {
	grip := c.edge
	c.edge = edgeGrip{}
	if grip.b != nil && grip.b.width() != grip.from {
		grip.b.remember()
	}
}

// holdsEdge reports whether the frame still shows the line the left button holds.
func (m *MouseMap) holdsEdge() bool {
	for _, t := range m.targets {
		if t.edge != nil && t.edge == m.clicks.edge.b {
			return true
		}
	}
	return false
}
