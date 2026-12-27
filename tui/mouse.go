package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// WheelTextLines is how many lines one notch of the wheel moves in a text area; in lists and forms a notch
// is one step.
const WheelTextLines = 3

// MouseResult is what one mouse event asks for. A click names the target it hit: an action to run as its key
// runs it, an area, tab or section to open as a tab click opens it, an item for the Click of the part that drew it, or
// a bare zone to focus as tab focuses it. A notch of the wheel names the zone under the pointer, empty where
// none is, and WheelSteps is -1 up or 1 down. Double says that the click is the second of a double click on the same
// target; the first one was reported as any click. Handled is false where the event does nothing. Missed then says
// that it was a press of the left button that hit no target, which an open list of values or calendar closes
// on; see Form.Unfolded and FilterBar.Unfolded.
//
// Menu asks for the context menu of the element the result names, at the cell X, Y of the pointer. Handled is false
// with it, so what reads clicks alone does nothing.
type MouseResult struct {
	Action     ActionID
	Zone       FocusZone
	Area       AreaID
	Tab        TabID
	Section    NavSectionID
	Item       string
	WheelSteps int
	Double     bool
	Handled    bool
	Missed     bool
	Menu       bool
	X, Y       int
}

// MouseMap holds the click targets of one drawn frame. A frame drawn later replaces it, so a target that is
// no longer on screen cannot act.
type MouseMap struct {
	targets []Target
	enabled bool
	clicks  *Clicks
}

// NewMouseMap returns the map of targets, the targets of one drawing run in the order they were drawn.
// enabled is false where the mouse is switched off, while a key is captured and while the terminal is too
// small for the screen; such a map handles no event. The target of a toast, ItemToast, lies on top of all
// others. While a Sidebar lies over the content, its targets and that one are the only ones the map keeps. clicks is
// the one the application keeps for the screen; with nil no click is a double click, so no row of a list opens by the
// mouse, a second click meets whatever the first one brought up, and neither a scroll bar nor a sidebar can be dragged.
func NewMouseMap(targets []Target, enabled bool, clicks *Clicks) *MouseMap {
	m := &MouseMap{targets: append([]Target(nil), targets...), enabled: enabled, clicks: clicks}
	if slices.ContainsFunc(m.targets, func(t Target) bool { return t.cover }) {
		m.targets = slices.DeleteFunc(m.targets, func(t Target) bool { return !t.cover && t.Item != ItemToast })
	}
	slices.SortStableFunc(m.targets, func(a, b Target) int { return onTop(a) - onTop(b) })
	// A bar that went away meanwhile must not follow the button again once it is back.
	if clicks != nil {
		if _, ok := m.barOf(clicks.grip.part); !ok || !enabled {
			clicks.hold(barGrip{})
		}
		if !enabled || !m.holdsEdge() {
			clicks.letGo()
		}
		if _, ok := m.targetOf(clicks.field.line); !ok || !enabled {
			clicks.field = fieldGrip{}
		}
	}
	return m
}

func onTop(t Target) int {
	if t.Item == ItemToast {
		return 1
	}
	return 0
}

// Hit is what a click of the left button on the cell x, y would report, without counting as one, for a test that
// looks for the targets of a screen.
func (m *MouseMap) Hit(x, y int) MouseResult {
	if m == nil || !m.enabled {
		return MouseResult{}
	}
	return m.spot(x, y).hit
}

// Handle reads one mouse event. Only a press of the left button and the wheel act, a press of the middle button on a
// target that sets Target.Middle, and on a target that sets Target.Menu the right button, a click with alt and a long
// press. A target drawn later lies on top of one drawn earlier, and a bare zone lies below
// every target that names an action, area or tab, so a click on an element inside a zone reaches the element.
//
// Two clicks on the same target, at most Clicks.Within and one cell apart, are a double click, and the second sets
// MouseResult.Double. A second click that quick on a cell where the first one brought up something else is no click on
// it: it goes to the row or field of the first click where that only moved, and else does nothing.
//
// In a text field the left button places the cursor, motion with the button held selects, and a double click
// selects a word, or the whole text of a masked field. Handle does that itself; the part gets the click as before.
//
// Handle also scrolls the part whose scroll bar the left button presses or drags, for which it takes motion and release
// too. The press reports the zone of the bar, motion and release report nothing. The line beside an expanded Sidebar is
// dragged the same way; SidebarSpec.Remember is called at the end of the drag.
func (m *MouseMap) Handle(msg tea.MouseMsg) MouseResult {
	if m == nil || !m.enabled {
		return MouseResult{}
	}
	m.scroll(msg)
	m.resize(msg)
	event := msg.Mouse()
	switch msg.(type) {
	case tea.MouseClickMsg:
		replay := m.pressed()
		if m.asksMenu(event) {
			if m.appeared(event.X, event.Y) {
				return MouseResult{}
			}
			return m.menu(m.spot(event.X, event.Y), event.X, event.Y)
		}
		if event.Button != tea.MouseLeft {
			m.clicks.forget()
		}
		if event.Button == tea.MouseMiddle {
			if t, ok := m.at(event.X, event.Y, Target.element); ok && t.Middle != "" {
				return MouseResult{Zone: t.Zone, Item: t.Middle, Handled: true}
			}
			return MouseResult{}
		}
		if event.Button != tea.MouseLeft {
			return MouseResult{}
		}
		if replay.long {
			return m.menu(replay.spot, event.X, event.Y)
		}
		r := m.click(event.X, event.Y)
		m.pressField(event.X, event.Y, r.Double)
		if !replay.on && r == m.spot(event.X, event.Y).hit {
			m.hold(event) // the second click of two opened the element, so it holds nothing
		}
		return r
	case tea.MouseMotionMsg:
		m.moved(event)
		m.dragField(event.X, event.Y, false)
	case tea.MouseReleaseMsg:
		m.dragField(event.X, event.Y, true)
		if spot, long := m.released(event); long {
			return m.menu(spot, event.X, event.Y)
		}
	case tea.MouseWheelMsg:
		steps := 0
		switch event.Button {
		case tea.MouseWheelUp:
			steps = -1
		case tea.MouseWheelDown:
			steps = 1
		default:
			return MouseResult{}
		}
		t, _ := m.at(event.X, event.Y, func(t Target) bool { return t.Zone != "" })
		return MouseResult{Zone: t.Zone, WheelSteps: steps, Handled: true}
	}
	return MouseResult{}
}

// at is the target drawn last that covers the cell and meets match.
func (m *MouseMap) at(x, y int, match func(Target) bool) (Target, bool) {
	for i := len(m.targets) - 1; i >= 0; i-- {
		t := m.targets[i]
		r := t.Rect
		if t.line == nil && match(t) && x >= r.X && x < r.X+r.Width && y >= r.Y && y < r.Y+r.Height {
			return t, true
		}
	}
	return Target{}, false
}

// top is the target drawn last that covers the cell.
func (m *MouseMap) top(x, y int) (Target, bool) { return m.at(x, y, func(Target) bool { return true }) }

// element reports whether a click on t does more than focus its zone.
func (t Target) element() bool {
	return t.Action != "" || t.Area != "" || t.Tab != "" || t.Section != "" || t.Item != ""
}

// OffsetTargets returns targets moved by x columns and y rows, for a part drawn at that place of the screen.
func OffsetTargets(targets []Target, x, y int) []Target {
	out := make([]Target, len(targets))
	for i, t := range targets {
		t.Rect.X += x
		t.Rect.Y += y
		out[i] = t
	}
	return out
}

// WheelStep is the place steps notches of the wheel lead to from at among n places. The wheel stops at both
// ends, where keys may wrap round; without places it is 0.
func WheelStep(at, n, steps int) int {
	if n <= 0 {
		return 0
	}
	return max(min(at+steps, n-1), 0)
}
