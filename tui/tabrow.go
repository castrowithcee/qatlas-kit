package tui

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

// ItemTabsMore is the Item of the click targets of the counters that stand for hidden tabs on the tab line,
// the sub-tab line and the section line. PathNav.OpenClick reads it with the zone of the target: ZoneTabs
// opens the choice of the areas, ZoneSubtabs the choice of the tabs of the active area, ZoneSections the
// choice of the sections of the active tab.
const ItemTabsMore = "tabs.more"

// tabCell is one tab, group separator or mode tab of a tab row.
type tabCell struct {
	label string // escaped and without padding; on the tab line it starts with the digit
	short string // the shorter label an inactive tab takes, empty for none
	icon  string // label with its icon, empty for none
	sep   bool   // a group separator: no tab, no target
	mode  bool   // the mode tab: active, whole, no target
	lit   bool   // in text colour while it is not active, beside dimmed ones
	area  AreaID
	tab   TabID
	sect  NavSectionID
}

// tabRow is a row of tabs that the tab line and the sub-tab line draw alike.
type tabRow struct {
	cells   []tabCell
	active  int // index into cells; -1 for none
	focused bool
	sub     bool // the lower level: accent text underlined instead of an accent fill
	section bool // the third level: dimmed, the active one in text colour behind a mark
	zone    FocusZone
	area    AreaID // set on the targets of the counters of the sub-tab line and the section line
	tab     TabID  // set on the targets of the counters of the section line
}

// rowSeg is a drawn part of a row: its cells and, where it is a click target, the target.
type rowSeg struct {
	out string
	w   int
	tgt *Target
}

// counterMode says how a window shows the tabs it hides: a counter on each side, one for all of them at the
// right, or none.
type counterMode uint8

const (
	countersSplit counterMode = iota
	countersMerged
	countersNone
)

// rowStage is one step of the shortening, each one including the cuts of the steps before it.
type rowStage struct{ icons, pad, short bool }

// tabRowStages run in this order; the cut after them is the window around the active tab.
var tabRowStages = []rowStage{{true, true, false}, {false, true, false}, {false, false, false}, {false, false, true}}

// drawTabRow returns the row and its click targets. The row never wraps: it shortens by the stages, then shows a
// window around the active tab with counters for the tabs it hides, and the line clips what is left.
func (f *frameRun) drawTabRow(r tabRow, width int) (string, []Target) {
	anyIcon := false
	for _, c := range r.cells {
		anyIcon = anyIcon || c.icon != ""
	}
	last := -1
	for i, c := range r.cells {
		if !c.mode {
			last = i
		}
	}
	segs := func(st rowStage, lo, hi int, counters counterMode) ([]rowSeg, int) {
		return f.rowSegs(r, st, lo, hi, last, counters)
	}
	var out []rowSeg
	done := false
	for _, st := range tabRowStages {
		if st.icons && !anyIcon {
			continue
		}
		if s, w := segs(st, 0, last, countersSplit); w <= width {
			out, done = s, true
			break
		}
	}
	if !done {
		st := tabRowStages[len(tabRowStages)-1]
		fits := func(lo, hi int) bool { _, w := segs(st, lo, hi, countersSplit); return w <= width }
		// The window starts at the active tab; with the mode tab as the active one it starts empty, so the
		// areas that fit stand from the left and the rest is a counter.
		lo, hi := r.active, r.active
		if r.active < 0 {
			lo, hi = 0, -1
		}
		for grew := true; grew; {
			grew = false
			if p := prevTab(r.cells, lo); p >= 0 && fits(p, hi) {
				lo, grew = p, true
			}
			if n := nextTab(r.cells, hi, last); n >= 0 && fits(lo, n) {
				hi, grew = n, true
			}
		}
		// Where the active tab does not fit with both counters, the hidden tabs share one, then none.
		mode := countersSplit
		for _, m := range []counterMode{countersSplit, countersMerged, countersNone} {
			if _, w := segs(st, lo, hi, m); w <= width {
				mode = m
				break
			}
			mode = countersNone
		}
		out, _ = segs(st, lo, hi, mode)
	}
	return joinSegs(out, width)
}

// joinSegs is the drawn row of segs with their targets, cut at width cells.
func joinSegs(segs []rowSeg, width int) (string, []Target) {
	var b strings.Builder
	var targets []Target
	x := 0
	for _, s := range segs {
		b.WriteString(s.out)
		if s.tgt != nil {
			t := *s.tgt
			if rc, ok := clipRect(Rect{X: x, Width: s.w, Height: 1}, width); ok {
				t.Rect = rc
				targets = append(targets, t)
			}
		}
		x += s.w
	}
	return b.String(), targets
}

// prevTab and nextTab are the index of the tab before lo and after hi, skipping a separator; -1 where none.
func prevTab(cells []tabCell, lo int) int {
	for i := lo - 1; i >= 0; i-- {
		if !cells[i].sep {
			return i
		}
	}
	return -1
}

func nextTab(cells []tabCell, hi, last int) int {
	for i := hi + 1; i <= last; i++ {
		if !cells[i].sep {
			return i
		}
	}
	return -1
}

// rowSegs lays out the cells lo to hi of r in stage st, then the mode tab; counters stand for the tabs outside
// lo..hi as counters says. It returns the parts and their width.
func (f *frameRun) rowSegs(r tabRow, st rowStage, lo, hi, last int, counters counterMode) ([]rowSeg, int) {
	plain := f.styles.profile.Colorless()
	hint := f.styles.Style(StyleHint)
	open, closer := "[", "]"
	activeStyle := f.activeTab(plain)
	if r.sub {
		open, closer = "(", ")"
		activeStyle = f.subActive(plain, r.focused)
	}
	if r.section {
		activeStyle = f.styles.Style(StyleText)
	}
	// The section line marks its active section by ▸, so no brackets stand on it.
	brackets := plain && !r.section
	type elem struct {
		cell   *tabCell
		text   string
		active bool
		tgt    *Target
		hint   bool
	}
	var elems []elem
	counter := func(text string) elem {
		return elem{text: text, hint: true, tgt: &Target{Zone: r.zone, Area: r.area, Tab: r.tab, Item: ItemTabsMore}}
	}
	hidden := func(from, to int) int {
		n := 0
		for i := from; i <= to; i++ {
			if i >= 0 && i < len(r.cells) && !r.cells[i].sep && !r.cells[i].mode {
				n++
			}
		}
		return n
	}
	if n := hidden(0, lo-1); n > 0 && counters == countersSplit {
		elems = append(elems, counter(f.moreLeft(n)))
	}
	for i := lo; i <= hi && i < len(r.cells); i++ {
		c := &r.cells[i]
		if i < 0 || c.mode {
			continue
		}
		e := elem{cell: c, active: i == r.active}
		switch {
		case c.sep:
			e.text, e.hint = f.styles.Glyph(GlyphTabSeparator), true
		case st.icons && c.icon != "":
			e.text = c.icon
		case st.short && !e.active && c.short != "":
			e.text = c.short
		default:
			e.text = c.label
		}
		if r.section && e.active && !c.sep {
			e.text = f.styles.Glyph(GlyphCollapsed) + e.text
		}
		if !c.sep {
			e.tgt = &Target{Zone: r.zone, Area: c.area, Tab: c.tab, Section: c.sect}
			if e.text == c.short && c.short != "" && c.short != c.label {
				e.tgt.Tip = c.label
			}
		}
		elems = append(elems, e)
	}
	if last >= 0 && counters != countersNone {
		n := hidden(hi+1, last)
		if counters == countersMerged {
			n += hidden(0, lo-1)
		}
		if n > 0 {
			elems = append(elems, counter(f.moreRight(n)))
		}
	}
	for i := range r.cells {
		if r.cells[i].mode {
			elems = append(elems, elem{cell: &r.cells[i], text: r.cells[i].label, active: true})
		}
	}
	var segs []rowSeg
	total := 0
	push := func(s rowSeg) { segs, total = append(segs, s), total+s.w }
	text := func(s string, style lipgloss.Style) rowSeg {
		return rowSeg{out: style.Render(s), w: lipgloss.Width(s)}
	}
	// The mark holds one cell without padding, so a bracket can take the cell after it.
	first1 := f.styles.Render(StyleActive, ">")
	if !r.focused {
		first1 = " "
	}
	if st.pad {
		push(rowSeg{out: f.focusMark(r.focused), w: 2})
	} else {
		push(rowSeg{out: first1, w: 1})
	}
	for q, e := range elems {
		isTab := e.cell != nil && !e.cell.sep
		br := e.active && brackets && isTab
		if !st.pad {
			// Between two parts stands one cell; a bracket of the active tab takes the cell beside it.
			prevActive := q > 0 && elems[q-1].active && brackets && elems[q-1].cell != nil && !elems[q-1].cell.sep
			switch {
			case br:
				push(text(open, activeStyle))
			case prevActive:
				push(text(closer, activeStyle))
			default:
				push(text(" ", lipgloss.NewStyle()))
			}
		} else if q > 0 {
			push(text(" ", lipgloss.NewStyle()))
		}
		style := hint
		switch {
		case e.active:
			style = activeStyle
		case isTab && e.cell.lit:
			style = f.styles.Style(StyleText)
		}
		var s rowSeg
		switch {
		case e.hint || !isTab:
			s = text(e.text, hint)
		case st.pad && br:
			s = text(open+e.text+closer, activeStyle)
		case st.pad && r.sub && e.active:
			s = rowSeg{out: " " + activeStyle.Render(e.text) + " ", w: lipgloss.Width(e.text) + 2}
		case st.pad:
			s = text(" "+e.text+" ", style)
		default:
			s = text(e.text, style)
		}
		s.tgt = e.tgt
		push(s)
	}
	if !st.pad && len(elems) > 0 {
		if e := elems[len(elems)-1]; e.active && brackets && e.cell != nil && !e.cell.sep {
			push(text(closer, activeStyle))
		}
	}
	return segs, total
}

// moreLeft and moreRight are the counters of the hidden tabs before and after the window.
func (f *frameRun) moreLeft(n int) string {
	if f.styles.charset == CharsetUnicode {
		return "‹+" + strconv.Itoa(n)
	}
	return "<+" + strconv.Itoa(n)
}

func (f *frameRun) moreRight(n int) string {
	if f.styles.charset == CharsetUnicode {
		return "+" + strconv.Itoa(n) + "›"
	}
	return "+" + strconv.Itoa(n) + ">"
}

// subActive is the style of the active sub-tab: accent text, underlined, no fill, and bold while the line has
// the focus. Without colour the parentheses mark it, as the brackets mark the active tab of the tab line.
func (f *frameRun) subActive(plain, focused bool) lipgloss.Style {
	st := f.styles.Style(StyleActive)
	if plain {
		return st
	}
	if !focused {
		st = st.Bold(false)
	}
	return st.Underline(true)
}
