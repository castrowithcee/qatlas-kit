package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// HoldTime is how long the left button is held at least for a long press.
const HoldTime = 500 * time.Millisecond

// heldPress is a press of the left button on an element whose menu a long press opens, for as long as the pointer
// stays on its cell.
type heldPress struct {
	x, y int
	at   time.Time
	spot clickSpot
	on   bool
}

// heldReplay is the press a TextSelection held back until its release, which the next click of Handle is. long says
// that it was a long press on spot.
type heldReplay struct {
	spot clickSpot
	long bool
	on   bool
}

// asksMenu reports whether a press asks for the context menu of what lies under it.
func (m *MouseMap) asksMenu(press tea.Mouse) bool {
	noRight, mod := false, tea.ModAlt
	if c := m.clicks; c != nil {
		noRight = c.NoRightClick
		if c.MenuCtrl {
			mod = tea.ModCtrl
		}
	}
	switch press.Button {
	case tea.MouseRight:
		// Shift belongs to the terminal, which selects its own text with it.
		if noRight || press.Mod.Contains(tea.ModShift) {
			return false
		}
	case tea.MouseLeft:
		if press.Mod != mod {
			return false
		}
	default:
		return false
	}
	t, ok := m.under(press.X, press.Y)
	return ok && t.Menu
}

// menu is the result of a request for the menu of s. It counts as a click, so a second one that quick does not hit
// the menu the first one brought up.
func (m *MouseMap) menu(s clickSpot, x, y int) MouseResult {
	if c := m.clicks; c != nil {
		c.last = lastClick{frame: m, x: x, y: y, at: c.now(), spot: s, double: true}
	}
	r := s.hit
	r.Menu, r.X, r.Y, r.Handled = true, x, y, false
	return r
}

// hold starts a long press where the element under a press of the left button opens its menu by one.
func (m *MouseMap) hold(press tea.Mouse) {
	if m.clicks == nil {
		return
	}
	if t, ok := m.under(press.X, press.Y); ok && t.Menu && t.MenuHold && press.Mod == 0 {
		m.clicks.held = heldPress{x: press.X, y: press.Y, at: m.clicks.now(), spot: m.spot(press.X, press.Y), on: true}
	}
}

// moved ends a long press once the pointer leaves its cell.
func (m *MouseMap) moved(at tea.Mouse) {
	if m == nil || m.clicks == nil {
		return
	}
	if h := m.clicks.held; at.X != h.x || at.Y != h.y {
		m.clicks.held = heldPress{}
	}
}

// released ends the press of the left button and returns the element of a long press, as long as the frame still
// shows it.
func (m *MouseMap) released(at tea.Mouse) (clickSpot, bool) {
	if m == nil || m.clicks == nil {
		return clickSpot{}, false
	}
	m.moved(at)
	h := m.clicks.held
	m.clicks.held = heldPress{}
	long := m.enabled && h.on && m.clicks.now().Sub(h.at) >= HoldTime && (h.spot == m.spot(at.X, at.Y) || m.shows(h.spot))
	return h.spot, long
}

// replay notes how the press that a TextSelection held back ended, for the click it hands on.
func (m *MouseMap) replay(at tea.Mouse) {
	spot, long := m.released(at)
	if m != nil && m.clicks != nil {
		m.clicks.replay = heldReplay{spot: spot, long: long, on: true}
	}
}

// pressed ends whatever press came before a new one and takes what replay noted.
func (m *MouseMap) pressed() heldReplay {
	if m == nil || m.clicks == nil {
		return heldReplay{}
	}
	r := m.clicks.replay
	m.clicks.replay, m.clicks.held = heldReplay{}, heldPress{}
	return r
}
