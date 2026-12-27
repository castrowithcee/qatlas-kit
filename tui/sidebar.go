package tui

import (
	"errors"
	"slices"

	tea "charm.land/bubbletea/v2"
)

// SidebarMinWidth is the width of the screen from which the sidebar stands beside the content with its names. Below
// it the strip stands, and the names open over the content.
const SidebarMinWidth = 100

// The width of the expanded sidebar with its names, without the line beside it, and the limits the drag of that line
// keeps.
const (
	SidebarNarrowest    = 18
	SidebarWidest       = 36
	SidebarDefaultWidth = 26
)

// The items of the targets of the sidebar; Sidebar.Click reads them.
const (
	sidebarOutside = "\x00so" // beside a sidebar that lies over the content
	sidebarFold    = "\x00sf" // the arrow before an area
	sidebarList    = "\x00sl" // an icon of the strip that opens the pages of its area
	sidebarEdge    = "\x00se" // the line beside the expanded sidebar, which the left button drags
)

// SidebarKeys are the actions of the key table a Sidebar reads. The application usually shares them with its lists.
type SidebarKeys struct {
	Up, Down ActionID
	// PageUp, PageDown, First and Last, where the table has them, move the mark by a page and to the ends.
	PageUp, PageDown, First, Last ActionID
	// Left and Right fold and unfold the marked area; on the strip Right opens the list of its pages.
	Left, Right ActionID
	// Enter chooses the marked place, and Back closes what lies over the content.
	Enter, Back ActionID
	// Toggle collapses the sidebar to the strip and expands it, usually ActionSidebar. Its button stands at the
	// lower end of the sidebar.
	Toggle ActionID
}

// SidebarSpec describes a Sidebar.
type SidebarSpec struct {
	Keys SidebarKeys
	// Width and Collapsed are the choice the user made before, as Remember reported it. A Width of zero takes
	// SidebarDefaultWidth, another one is held within SidebarNarrowest and SidebarWidest. Collapsed is the choice for
	// a screen of SidebarMinWidth cells or more. Default: 0 and false.
	Width     int
	Collapsed bool
	// Remember is called with both values after the user changed one of them: at the end of a drag of the line beside
	// the sidebar, and when it is collapsed or expanded on a wide screen. What happens on a narrower screen changes
	// neither. Default: nil, the choice holds as long as the Sidebar does.
	Remember func(width int, collapsed bool)
}

// Sidebar is the state of the navigation form NavSidebar: whether the sidebar is collapsed, which areas are unfolded,
// what is marked and scrolled, and what lies over the content. The application keeps one for the screen, sets it as
// FrameSpec.Sidebar and hands it keys and clicks; the frame draws it and changes nothing in it.
//
// Its methods take the Frame and the FrameSpec the screen is drawn with. A PathChoice they return is a place to go
// to, as the click on that tab; the zero value is none.
type Sidebar struct {
	spec SidebarSpec
	keys *Keymap

	// wide is the width the user chose, zero for the default.
	wide int
	// collapsed is the choice for a wide screen; over says that the names lie over the content of a narrow one.
	collapsed, over bool
	// beside is the area whose pages stand in a list beside the strip.
	beside AreaID
	// open holds the areas folded or unfolded by hand; of the others only the current one is unfolded.
	open       map[AreaID]bool
	main, list sidebarMarks
}

// sidebarAt tells which rows marks belong to.
type sidebarAt struct {
	place  PathChoice
	strip  bool
	beside AreaID
}

// sidebarMarks are the marked row and the first shown one. scrolled lets the marked row be out of sight.
type sidebarMarks struct {
	at       sidebarAt
	row      PathChoice
	top      int
	scrolled bool
}

// in returns the marked row and the first shown one among rows, of which page are in sight. After a change of the
// current place that place is marked.
func (m sidebarMarks) in(at sidebarAt, rows []sidebarRow, page, foot int) (row, top int) {
	if m.at.strip != at.strip || m.at.beside != at.beside {
		m = sidebarMarks{}
	}
	if m.at.place != at.place {
		m.row, m.scrolled = at.place, false
	}
	row = max(placeRow(rows, m.row), 0)
	top = m.top
	if !m.scrolled && row < len(rows)-foot {
		top = max(min(top, row), row-page+1)
	}
	return row, max(min(top, len(rows)-foot-page), 0)
}

// NewSidebar checks spec and returns an expanded sidebar. It rejects a missing key other than PageUp, PageDown, First
// and Last, a key that names no action of keys, and a key that two of them share.
func NewSidebar(spec SidebarSpec, keys *Keymap) (*Sidebar, error) {
	if keys == nil {
		return nil, errors.New("the sidebar needs a key table")
	}
	k := spec.Keys
	if err := errors.Join(checkKeys("sidebar", keys, []namedKey{
		{"up", k.Up, true}, {"down", k.Down, true}, {"page up", k.PageUp, false}, {"page down", k.PageDown, false},
		{"first", k.First, false}, {"last", k.Last, false}, {"left", k.Left, true}, {"right", k.Right, true},
		{"enter", k.Enter, true}, {"back", k.Back, true}, {"toggle", k.Toggle, true},
	})...); err != nil {
		return nil, err
	}
	b := &Sidebar{spec: spec, keys: keys, collapsed: spec.Collapsed}
	if spec.Width != 0 {
		b.setWidth(spec.Width)
	}
	return b, nil
}

// width is the width of the sidebar with its names.
func (b *Sidebar) width() int {
	if b.wide == 0 {
		return SidebarDefaultWidth
	}
	return b.wide
}

func (b *Sidebar) setWidth(width int) { b.wide = max(min(width, SidebarWidest), SidebarNarrowest) }

func (b *Sidebar) remember() {
	if b.spec.Remember != nil {
		b.spec.Remember(b.width(), b.collapsed)
	}
}

// strips reports whether the strip stands on a screen of width cells.
func (b *Sidebar) strips(width int) bool { return b.collapsed || width < SidebarMinWidth }

// covers reports whether the names lie over the content of a screen of width cells.
func (b *Sidebar) covers(width int) bool { return b.over && width < SidebarMinWidth }

// Open reports whether the sidebar lies over the content of a screen of width cells, with its names or with the list
// beside the strip. Then it takes every key, and the screen behind it takes no click, as MouseMap sees to.
func (b *Sidebar) Open(width int) bool { return b.covers(width) || b.beside != "" && b.strips(width) }

// unfolded reports whether the pages of area show.
func (b *Sidebar) unfolded(spec FrameSpec, area AreaID) bool {
	if open, ok := b.open[area]; ok {
		return open
	}
	return area == spec.ActiveArea && spec.ModeTab == ""
}

func (b *Sidebar) fold(area AreaID, open bool) {
	if b.open == nil {
		b.open = map[AreaID]bool{}
	}
	b.open[area] = open
}

func (b *Sidebar) close() { b.over, b.beside = false, "" }

func (b *Sidebar) toggle(width int) {
	over := b.covers(width)
	b.close()
	if width < SidebarMinWidth {
		b.over = !over
		b.main = sidebarMarks{}
		return
	}
	b.collapsed = !b.collapsed
	b.remember()
}

// openList opens the pages of area beside the strip.
func (b *Sidebar) openList(area AreaID) { b.beside, b.list = area, sidebarMarks{} }

// choose closes what lies over the content and forgets that the area was folded by hand.
func (b *Sidebar) choose(to PathChoice) PathChoice {
	b.close()
	delete(b.open, to.Area)
	return to
}

// Update handles a key while the sidebar has the focus (FrameSpec.Focus is ZoneSidebar) or lies over the content.
// Over the content it takes every key but that of ActionForceQuit; else handled is false for a key it leaves to the
// application.
func (b *Sidebar) Update(frame *Frame, spec FrameSpec, msg tea.KeyPressMsg) (choice PathChoice, handled bool) {
	open := b.Open(spec.Width)
	if !open && spec.Focus != ZoneSidebar || b.keys.Is(msg, ActionForceQuit, InputNavigation) {
		return PathChoice{}, false
	}
	k := b.spec.Keys
	for _, id := range []ActionID{k.Up, k.Down, k.PageUp, k.PageDown, k.First, k.Last, k.Left, k.Right, k.Enter, k.Back, k.Toggle} {
		if id != "" && b.keys.Is(msg, id, InputNavigation) {
			choice, handled = b.Act(frame, spec, id)
			break
		}
	}
	return choice, handled || open
}

// Act runs one of the actions of the sidebar as its key does. Toggle acts wherever the focus is.
func (b *Sidebar) Act(frame *Frame, spec FrameSpec, id ActionID) (choice PathChoice, handled bool) {
	k := b.spec.Keys
	open := b.Open(spec.Width)
	switch {
	case id == "" || id != k.Toggle && !open && spec.Focus != ZoneSidebar:
		return PathChoice{}, false
	case id == k.Toggle:
		b.toggle(spec.Width)
		return PathChoice{}, true
	case id == k.Back:
		b.close()
		return PathChoice{}, open
	}
	l := frame.sidebar(spec)
	p, marks := l.top(b)
	if len(p.rows) == 0 {
		return PathChoice{}, open
	}
	r, to := p.rows[p.row], p.row
	onStrip := l.strip && p == &l.main
	switch id {
	case k.Up:
		to--
	case k.Down:
		to++
	case k.PageUp:
		to -= max(p.page, 1)
	case k.PageDown:
		to += max(p.page, 1)
	case k.First:
		to = 0
	case k.Last:
		to = len(p.rows) - 1
	case k.Left:
		switch {
		case p == &l.list:
			b.beside = ""
		case r.parent && r.open:
			b.fold(r.place.Area, false)
		case !onStrip:
			to = max(placeRow(p.rows, r.place.up()), 0)
		}
	case k.Right:
		switch {
		case onStrip && r.parent:
			b.openList(r.place.Area)
		case r.parent && !r.open:
			b.fold(r.place.Area, true)
		case r.parent:
			to++
		}
	case k.Enter:
		if onStrip && r.parent {
			b.openList(r.place.Area)
			break
		}
		return b.choose(r.place), true
	default:
		return PathChoice{}, false
	}
	to = max(min(to, len(p.rows)-1), 0)
	*marks = sidebarMarks{at: p.at, row: p.rows[to].place, top: p.top}
	return PathChoice{}, true
}

// Click handles a click on a target of the sidebar, and one beside it while it lies over the content, which closes
// it. handled is false for a click on anything else and on the free area of its zone.
func (b *Sidebar) Click(frame *Frame, spec FrameSpec, r MouseResult) (choice PathChoice, handled bool) {
	switch {
	case !r.Handled || r.WheelSteps != 0:
		return PathChoice{}, false
	case r.Item == sidebarOutside:
		b.close()
		return PathChoice{}, true
	case r.Zone != ZoneSidebar:
		return PathChoice{}, false
	case r.Item == sidebarEdge: // the MouseMap drags it; a click on it does not move the focus
		return PathChoice{}, true
	case r.Action != "" && r.Action == b.spec.Keys.Toggle:
		b.toggle(spec.Width)
		return PathChoice{}, true
	case r.Item == sidebarFold:
		p := frame.sidebar(spec).main
		b.fold(r.Area, !b.unfolded(spec, r.Area))
		b.main = sidebarMarks{at: p.at, row: PathChoice{Area: r.Area}, top: p.top}
		return PathChoice{}, true
	case r.Item == sidebarList && b.beside == r.Area:
		if !r.Double { // the second click of a hasty hand does not close what the first one opened
			b.close()
		}
		return PathChoice{}, true
	case r.Item == sidebarList:
		p := frame.sidebar(spec).main
		b.openList(r.Area)
		b.main = sidebarMarks{at: p.at, row: PathChoice{Area: r.Area}, top: p.top}
		return PathChoice{}, true
	case r.Area != "":
		return b.choose(PathChoice{r.Area, r.Tab, r.Section}), true
	}
	return PathChoice{}, r.Item == panelRef
}

// Wheel scrolls by the notches of the wheel, WheelTextLines a notch, and leaves the mark where it is.
func (b *Sidebar) Wheel(frame *Frame, spec FrameSpec, steps int) {
	l := frame.sidebar(spec)
	p, marks := l.top(b)
	if len(p.rows) > 0 {
		top := max(min(p.top+steps*WheelTextLines, len(p.rows)-p.foot-p.page), 0)
		*marks = sidebarMarks{at: p.at, row: p.rows[p.row].place, top: top, scrolled: true}
	}
}

// sidebarBar is the scroll bar of the rows at of a sidebar.
type sidebarBar struct {
	b  *Sidebar
	at sidebarAt
}

func (s sidebarBar) scrollTo(top int) {
	marks := &s.b.main
	if s.at.beside != "" {
		marks = &s.b.list
	}
	if marks.at != s.at {
		marks.row = s.at.place
	}
	marks.at, marks.top, marks.scrolled = s.at, top, true
}

// up is the place around c.
func (c PathChoice) up() PathChoice {
	if c.Section != "" {
		return PathChoice{Area: c.Area, Tab: c.Tab}
	}
	return PathChoice{Area: c.Area}
}

// around reports whether c is a place around to.
func (c PathChoice) around(to PathChoice) bool {
	return c != to && c.Area == to.Area && c.Section == "" && (c.Tab == "" || c.Tab == to.Tab)
}

// placeRow is the row of place, else of the nearest place around it; -1 for none.
func placeRow(rows []sidebarRow, place PathChoice) int {
	for {
		i := slices.IndexFunc(rows, func(r sidebarRow) bool { return r.place == place })
		if i >= 0 || place == place.up() {
			return i
		}
		place = place.up()
	}
}
