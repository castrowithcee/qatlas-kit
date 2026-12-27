package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// DoubleClickTime is how far apart the two clicks of a double click are at most, unless Clicks.Within says
// otherwise. It is the default of Windows: a program in a terminal cannot read the setting of the system.
const DoubleClickTime = 500 * time.Millisecond

// Clicks remembers the last click and the button held down from one drawn frame to the next, so that a MouseMap can
// tell a double click from two single ones and a long press from a click, and drag a scroll bar or a sidebar. The application keeps
// one for the screen and hands it to every NewMouseMap. The zero value is ready for use.
type Clicks struct {
	// Within is how far apart the two clicks may be; zero or less takes DoubleClickTime.
	Within time.Duration
	// Now is the clock; nil takes time.Now.
	Now func() time.Time
	// NoRightClick makes the right button do nothing, for a user whose terminal or multiplexer takes it. The default
	// opens the context menu of an element that has one, as Target.Menu says.
	NoRightClick bool
	// MenuCtrl takes ctrl in place of alt as the key that makes a click open the context menu.
	MenuCtrl bool

	last   lastClick
	held   heldPress
	replay heldReplay
	grip   barGrip
	edge   edgeGrip
	// field is the drag in a text field, fieldPressed the press before in one, for its double click.
	field        fieldGrip
	fieldPressed fieldPress
}

// lastClick is a click that acted, with the frame it met. double says that it ended a double click, so a third
// click starts anew.
type lastClick struct {
	frame  *MouseMap
	x, y   int
	at     time.Time
	spot   clickSpot
	double bool
}

// clickSpot is what a click hits, and the part or window that drew it where one says so. Two windows may show the
// same action at the same place.
type clickSpot struct {
	hit   MouseResult
	owner any
}

func (c *Clicks) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// follows reports whether a click at the cell x, y comes close enough to the last one for a double click.
func (c *Clicks) follows(x, y int) bool {
	if c == nil || c.last.frame == nil {
		return false
	}
	within := c.Within
	if within <= 0 {
		within = DoubleClickTime
	}
	gap := c.now().Sub(c.last.at)
	return gap >= 0 && gap <= within && max(x-c.last.x, c.last.x-x) <= 1 && max(y-c.last.y, c.last.y-y) <= 1
}

// forget makes the next click a first one.
func (c *Clicks) forget() {
	if c != nil {
		c.last = lastClick{}
	}
}

// under is the target a click on the cell x, y meets: an element before the zone around it.
func (m *MouseMap) under(x, y int) (Target, bool) {
	if t, ok := m.at(x, y, Target.element); ok {
		return t, true
	}
	return m.at(x, y, func(t Target) bool { return t.Zone != "" })
}

// spot is what a left click on the cell x, y would hit.
func (m *MouseMap) spot(x, y int) clickSpot {
	t, ok := m.under(x, y)
	if !ok {
		return clickSpot{hit: MouseResult{Missed: true}}
	}
	return clickSpot{MouseResult{Action: t.Action, Zone: t.Zone, Area: t.Area, Tab: t.Tab, Section: t.Section, Item: t.Item, Handled: true}, t.owner}
}

// appeared reports whether a left click on the cell x, y is the second of a quick pair and would hit what the
// first one did not find there.
func (m *MouseMap) appeared(x, y int) bool {
	if !m.clicks.follows(x, y) {
		return false
	}
	s := m.spot(x, y)
	return s != m.clicks.last.spot && s != m.clicks.last.frame.spot(x, y)
}

// presses reports whether the click is a press of the left button that a part may take for itself.
func (m *MouseMap) presses(click tea.Mouse) bool {
	return m != nil && m.enabled && click.Button == tea.MouseLeft && !m.asksMenu(click) && !m.appeared(click.X, click.Y)
}

// click is the result of a click of the left button, which it remembers.
func (m *MouseMap) click(x, y int) MouseResult {
	s := m.spot(x, y)
	c := m.clicks
	if c == nil {
		return s.hit
	}
	if m.appeared(x, y) {
		// The element of the first click counts, not its place: it may have moved under a hand at rest.
		if c.last.spot != c.last.frame.spot(x, y) || !m.shows(c.last.spot) {
			return MouseResult{}
		}
		s = c.last.spot
	}
	double := s.hit.Handled && s == c.last.spot && !c.last.double && c.follows(x, y)
	c.last = lastClick{frame: m, x: x, y: y, at: c.now(), spot: s, double: double}
	s.hit.Double = double
	return s.hit
}

// shows reports whether the frame shows the element s of a part. An action alone names no element: another
// screen may show it too.
func (m *MouseMap) shows(s clickSpot) bool {
	if s.owner == nil || s.hit.Item == "" {
		return false
	}
	for _, t := range m.targets {
		if t.Item == s.hit.Item && t.owner == s.owner && t.Action == s.hit.Action {
			return true
		}
	}
	return false
}

// ownedBy names owner in the targets that have none yet.
func ownedBy(targets []Target, owner any) []Target {
	for i := range targets {
		if targets[i].owner == nil {
			targets[i].owner = owner
		}
	}
	return targets
}
