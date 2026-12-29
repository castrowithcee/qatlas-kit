package tui

import (
	"slices"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
)

const (
	sidebarStripWidth = 5
	// sidebarStripButton is the height of the button on the strip, which is too narrow to hit in one row.
	sidebarStripButton = 3
	// sidebarMinContent is what the strip leaves the content at least; a narrower screen has no strip.
	sidebarMinContent = 20
)

// sidebarRow is one row of the sidebar. Its name is escaped.
type sidebarRow struct {
	place PathChoice
	name  string
	area  Area
	depth int
	// parent says that the row has pages below it, open that they show.
	parent, open bool
	// current is the row of the current place, around one that place lies in.
	current, around bool
}

// sidebarPart is a list of rows with the marked and the first shown one; page of them are in sight.
type sidebarPart struct {
	at             sidebarAt
	rows           []sidebarRow
	row, top, page int
	// foot counts the rows at the end of rows that stand pinned at the bottom.
	foot int
}

// sidebarLayout is what the sidebar of one frame shows. rect has the rows between the header and the footer.
type sidebarLayout struct {
	rect Rect
	// strip draws main as the strip, over puts the names over the content.
	strip, over bool
	// button is the height of the button at the lower end, zero without one.
	button     int
	main, list sidebarPart
}

// top is the part that takes the keys and the wheel, with its marks in b.
func (l *sidebarLayout) top(b *Sidebar) (*sidebarPart, *sidebarMarks) {
	if len(l.list.rows) > 0 {
		return &l.list, &b.list
	}
	return &l.main, &b.main
}

func hasSidebar(spec FrameSpec) bool { return spec.Nav == NavSidebar && len(spec.Areas) > 0 }

// sidebarOf is the sidebar of spec, an expanded one without a button where the application sets none.
func sidebarOf(spec FrameSpec) *Sidebar {
	if spec.Sidebar != nil {
		return spec.Sidebar
	}
	return &Sidebar{}
}

// sidebar is the layout for the events, which depends on no styles.
func (f *Frame) sidebar(spec FrameSpec) sidebarLayout {
	return (&frameRun{text: f.text, keys: f.keys}).sidebar(spec)
}

// sidebarRect are the rows between the rule below the header and the footer.
func (f *frameRun) sidebarRect(spec FrameSpec) Rect {
	top, _, footer := f.rows(spec)
	if spec.DocTabs != nil {
		top--
	}
	if f.barStands(spec) {
		top--
	}
	return Rect{Y: top, Height: max(spec.Height-footer-top, 0)}
}

// sidebarColumn is the width the sidebar takes from the content, with the line beside it.
func (f *frameRun) sidebarColumn(spec FrameSpec) int {
	if !hasSidebar(spec) || f.sidebarRect(spec).Height == 0 {
		return 0
	}
	b := sidebarOf(spec)
	width := b.width() + 1
	if b.strips(spec.Width) {
		width = sidebarStripWidth + 1
	}
	if spec.Width < width+sidebarMinContent {
		return 0
	}
	return width
}

// sidebarRule is a rule of the frame, with tee where the line beside the sidebar meets it.
func (f *frameRun) sidebarRule(spec FrameSpec, width int, tee string) string {
	column := f.sidebarColumn(spec)
	if column == 0 || f.over == nil && sidebarOf(spec).covers(spec.Width) {
		return f.rule(width)
	}
	if f.styles.charset != CharsetUnicode {
		tee = "+"
	}
	h := f.ruleChar()
	return f.styles.Render(StyleBorder, strings.Repeat(h, column-1)+tee+strings.Repeat(h, width-column))
}

// placeInHeader reports whether the header names the current place, since no name of it stands in the sidebar.
func placeInHeader(spec FrameSpec) bool {
	return hasSidebar(spec) && sidebarOf(spec).strips(spec.Width)
}

// sidebarPlace is the current place of spec, the zero value with a mode tab.
func sidebarPlace(spec FrameSpec) PathChoice {
	if spec.ModeTab != "" {
		return PathChoice{}
	}
	place := PathChoice{Area: spec.ActiveArea, Tab: spec.ActiveTab}
	if _, t, ok := activeSectionTab(spec); ok && len(t.Sections) > 0 {
		place.Tab, place.Section = t.ID, t.Sections[sectionIndex(t, spec.ActiveSection)].ID
	}
	return place
}

func (f *frameRun) sidebar(spec FrameSpec) sidebarLayout {
	b := sidebarOf(spec)
	l := sidebarLayout{rect: f.sidebarRect(spec), over: b.covers(spec.Width), strip: b.strips(spec.Width)}
	beside := b.beside
	if f.over != nil { // below a window nothing lies over the content
		l.over, beside = false, ""
	}
	l.strip = l.strip && !l.over
	place := sidebarPlace(spec)
	l.main = sidebarPart{at: sidebarAt{place: place, strip: l.strip}}
	var windows []sidebarRow
	for _, a := range spec.Areas {
		if a.Window {
			windows = append(windows, sidebarRow{place: PathChoice{Area: a.ID}, name: Escape(lookup(f.text, a.Title)), area: a})
			continue
		}
		pages := f.pageRows(a)
		row := sidebarRow{place: PathChoice{Area: a.ID}, name: Escape(lookup(f.text, a.Title)), area: a, parent: len(pages) > 0}
		if l.strip {
			if row.parent && a.ID == beside {
				l.list = sidebarPart{at: sidebarAt{place: place, beside: beside}, rows: pages, page: max(min(len(pages), l.rect.Height-2), 0)}
			}
			l.main.rows = append(l.main.rows, row)
			continue
		}
		row.open = row.parent && b.unfolded(spec, a.ID)
		l.main.rows = append(l.main.rows, row)
		if row.open {
			for _, p := range pages {
				p.depth++
				l.main.rows = append(l.main.rows, p)
			}
		}
	}
	if spec.ModeTab != "" && !l.strip {
		l.main.rows = append(l.main.rows, sidebarRow{name: Escape(lookup(f.text, spec.ModeTab))})
	}
	l.main.rows = append(l.main.rows, windows...)
	if b.spec.Keys.Toggle != "" {
		l.button = 1
		if l.strip {
			need := len(l.main.rows)
			if len(windows) > 0 {
				need++
			}
			l.button = min(max(l.rect.Height-need, 1), sidebarStripButton)
		}
	}
	l.main.page = max(l.rect.Height-l.button, 0)
	// A rule parts the entries from the areas; a height without room for one area above them keeps them in the list.
	if n := len(windows); n > 0 && l.main.page-n-1 >= 1 {
		l.main.foot, l.main.page = n, l.main.page-n-1
	}
	for p, m := range map[*sidebarPart]sidebarMarks{&l.main: b.main, &l.list: b.list} {
		for i := range p.rows {
			p.rows[i].around = p.rows[i].place.around(place)
		}
		if i := placeRow(p.rows, place); i >= 0 {
			p.rows[i].current, p.rows[i].around = true, false
		}
		p.row, p.top = m.in(p.at, p.rows, p.page, p.foot)
	}
	return l
}

// pageRows are the pages of a: its tabs where it has more than one, and below each its sections.
func (f *frameRun) pageRows(a Area) []sidebarRow {
	var rows []sidebarRow
	for _, t := range a.Tabs {
		depth := 0
		if len(a.Tabs) > 1 {
			rows = append(rows, sidebarRow{place: PathChoice{Area: a.ID, Tab: t.ID}, name: Escape(lookup(f.text, t.Title))})
			depth = 1
		}
		for _, s := range t.Sections {
			rows = append(rows, sidebarRow{place: PathChoice{a.ID, t.ID, s.ID}, name: Escape(lookup(f.text, s.Title)), depth: depth})
		}
	}
	return rows
}

// drawSidebar puts the sidebar over lines, the drawn frame of spec, and its targets behind targets. Where it lies
// over the content, only its own targets are left, before them one over the whole screen.
func (f *frameRun) drawSidebar(spec FrameSpec, lines []string, targets []Target) ([]string, []Target) {
	l, b := f.sidebar(spec), sidebarOf(spec)
	column := f.sidebarColumn(spec)
	if l.rect.Height == 0 || column == 0 && !l.over {
		return lines, targets
	}
	open := l.over || len(l.list.rows) > 0
	_, line, _ := f.styles.frameChars(false)
	focused := l.over || spec.Focus == ZoneSidebar && !open
	width, border := column-1, StyleBorder
	if l.over {
		width, border = min(b.width(), spec.Width-1), StyleBorderFocus
	}
	free := Target{Rect: Rect{Y: l.rect.Y, Width: width, Height: l.rect.Height}, Zone: ZoneSidebar}
	if open {
		free.Item = panelRef
		targets = []Target{{Rect: Rect{Width: spec.Width, Height: spec.Height}, Zone: ZoneOutside, Item: sidebarOutside}}
	}
	rows, own := f.sidebarLines(b, l, width, focused)
	for i := range rows {
		rows[i] += f.styles.Render(border, line)
	}
	targets = append(targets, free)
	if spec.Sidebar != nil && !l.over && !l.strip {
		targets = append(targets, Target{Rect: Rect{X: width, Y: l.rect.Y, Width: 1, Height: l.rect.Height},
			Zone: ZoneSidebar, Item: sidebarEdge, edge: b})
	}
	for _, t := range OffsetTargets(own, 0, l.rect.Y) {
		if r, ok := clipRect(t.Rect, width); ok {
			t.Rect = r
			targets = append(targets, t)
		}
	}
	body := lines[l.rect.Y : l.rect.Y+l.rect.Height]
	if l.over {
		copy(body, strings.Split(overlay(strings.Join(body, "\n"), rows, spec.Width, len(body), 0, 0, f.styles), "\n"))
	} else {
		for i, row := range rows {
			body[i] = pasteCells(body[i], row, 0, column, spec.Width)
		}
	}
	if len(l.list.rows) > 0 {
		box, at, own := f.sidebarBox(b, l, Rect{X: column, Y: l.rect.Y, Width: spec.Width - column, Height: l.rect.Height})
		for i, row := range box {
			lines[at.Y+i] = pasteCells(lines[at.Y+i], row, at.X, at.Width, spec.Width)
		}
		targets = append(append(targets, Target{Rect: at, Zone: ZoneSidebar, Item: panelRef}), own...)
	}
	for i := range targets {
		targets[i].cover = open
	}
	return lines, targets
}

// sidebarLines are the rows of the sidebar in width cells, the button that collapses or expands it at the lower end.
func (f *frameRun) sidebarLines(b *Sidebar, l sidebarLayout, width int, focused bool) ([]string, []Target) {
	icons := 0
	for _, r := range l.main.rows {
		icons = max(icons, lipgloss.Width(f.styles.iconOr(r.area.IconName, r.area.Icon)))
	}
	lines, targets := f.sidebarPart(b, l.main, width, func(r sidebarRow, marked bool) (string, []Target) {
		marked = marked && focused
		if l.strip {
			return f.stripRow(r, marked)
		}
		return f.nameRow(r, icons, width, marked)
	})
	lines = padLines(lines, l.rect.Height)
	if p := l.main; p.foot > 0 {
		y := l.rect.Height - l.button - p.foot - 1
		lines[y] = f.styles.Render(StyleBorder, strings.Repeat(f.ruleChar(), width))
		for i, r := range p.rows[len(p.rows)-p.foot:] {
			marked := len(p.rows)-p.foot+i == p.row && focused
			line, ts := "", []Target(nil)
			if l.strip {
				line, ts = f.stripRow(r, marked)
			} else {
				line, ts = f.nameRow(r, icons, width, marked)
			}
			lines[y+1+i] = line
			targets = append(targets, OffsetTargets(ts, 0, y+1+i)...)
		}
	}
	if l.button > 0 {
		text := "  " + f.styles.Glyph(GlyphSidebarClose) + " " + Escape(lookup(f.text, TextSidebarCollapse))
		if l.strip {
			text = strings.Repeat(" ", 3-lipgloss.Width(f.styles.Glyph(GlyphSidebarOpen))) + f.styles.Glyph(GlyphSidebarOpen)
		}
		ground := f.styles.barStyle()
		y := l.rect.Height - l.button
		for i := range l.button {
			row := ""
			if i == (l.button-1)/2 {
				row = f.styles.Truncate(text, width)
			}
			lines[y+i] = ground.Render(Pad(row, width))
		}
		targets = append(targets, Target{Rect: Rect{Y: y, Width: width, Height: l.button}, Zone: ZoneSidebar, Action: b.spec.Keys.Toggle})
	}
	for i := range lines {
		lines[i] = Pad(Clip(lines[i], width), width)
	}
	return lines, targets
}

// sidebarPart draws the rows of p in sight with draw, and the scroll bar in the last of width cells.
func (f *frameRun) sidebarPart(b *Sidebar, p sidebarPart, width int, draw func(r sidebarRow, marked bool) (string, []Target)) (lines []string, targets []Target) {
	for i := p.top; i < min(p.top+p.page, len(p.rows)-p.foot); i++ {
		line, ts := draw(p.rows[i], i == p.row)
		targets = append(targets, OffsetTargets(ts, 0, len(lines))...)
		lines = append(lines, line)
	}
	bar := scrollbar{part: sidebarBar{b, p.at}, at: p.top, shown: p.page, total: len(p.rows) - p.foot}
	return f.styles.scrollBar(lines, targets, bar, width-1, 0, p.page, ZoneSidebar)
}

// rowStyle is the look of a row: the accent fill for the current place, the selection fill for the marked row where
// there is colour, the accent for what lies around the current place.
func (f *frameRun) rowStyle(r sidebarRow, marked bool) lipgloss.Style {
	plain := f.styles.profile.Colorless()
	switch {
	case r.current:
		return f.activeTab(plain)
	case marked && !plain:
		return f.styles.Style(StyleActiveRow)
	case r.around:
		return f.styles.Style(StyleActive)
	case r.area.ID != "":
		return f.styles.Style(StyleText)
	}
	return f.styles.Style(StyleHint)
}

// sidebarLead leads a row: the focus mark where the row is marked.
func sidebarLead(marked bool) string {
	if marked {
		return ">"
	}
	return " "
}

// placeTarget opens the place of r; the row of the mode tab has none.
func placeTarget(r sidebarRow, width int) []Target {
	if r.place.Area == "" {
		return nil
	}
	return []Target{{Rect: Rect{Width: width, Height: 1}, Zone: ZoneSidebar, Area: r.place.Area, Tab: r.place.Tab, Section: r.place.Section}}
}

// nameRow is a row with its name: the focus mark, the arrow of an area with pages, the icon in icons cells, the name.
func (f *frameRun) nameRow(r sidebarRow, icons, width int, marked bool) (string, []Target) {
	arrow := " "
	if r.parent {
		arrow = f.styles.Glyph(GlyphCollapsed)
		if r.open {
			arrow = f.styles.Glyph(GlyphExpanded)
		}
	}
	lead := sidebarLead(marked) + " " + arrow + " "
	if icons > 0 {
		lead += Pad(quietIcon(f.styles.iconOr(r.area.IconName, r.area.Icon)), icons) + " "
	}
	line, targets := f.namedRow(r, lead, width, width-1, marked)
	if r.parent {
		targets = append(targets, Target{Rect: Rect{X: 1, Width: 3, Height: 1}, Zone: ZoneSidebar, Area: r.place.Area, Item: sidebarFold, tipText: TextTooltipFold})
	}
	return line, targets
}

// namedRow is the name of r behind lead, which ends in a blank, in width cells, the name within limit. Without colour
// brackets mark the current place.
func (f *frameRun) namedRow(r sidebarRow, lead string, width, limit int, marked bool) (string, []Target) {
	lead += strings.Repeat("  ", r.depth)
	tail := ""
	if r.current && f.styles.profile.Colorless() {
		lead, tail = strings.TrimSuffix(lead, " ")+"[", "]"
	}
	name := f.styles.Truncate(r.name, max(limit-lipgloss.Width(lead)-len(tail), 0))
	targets := placeTarget(r, width)
	if name != r.name && len(targets) > 0 {
		targets[0].Tip = r.name
	}
	return f.rowStyle(r, marked).Render(Pad(Clip(lead+name+tail, width), width)), targets
}

// stripRow is an area on the strip: its icon, else the first letter of its name.
func (f *frameRun) stripRow(r sidebarRow, marked bool) (string, []Target) {
	sign := quietIcon(f.styles.iconOr(r.area.IconName, r.area.Icon))
	if sign == "" {
		for _, letter := range r.name {
			sign = string(unicode.ToUpper(letter))
			break
		}
	}
	open, closer := " ", " "
	if r.current && f.styles.profile.Colorless() {
		open, closer = "[", "]"
	}
	lead := sidebarLead(marked)
	if marked {
		lead = f.styles.Render(StyleActive, lead)
	}
	targets := placeTarget(r, sidebarStripWidth)
	targets[0].Tip = r.name
	if r.parent {
		targets[0].Item = sidebarList
	}
	return lead + f.rowStyle(r, marked).Render(open+sign+closer), targets
}

// sidebarBox is the list beside the strip, framed with the name of its area, within room and as far as it can beside
// the icon of the area.
func (f *frameRun) sidebarBox(b *Sidebar, l sidebarLayout, room Rect) (box []string, at Rect, targets []Target) {
	area := slices.IndexFunc(l.main.rows, func(r sidebarRow) bool { return r.place.Area == b.beside })
	title := l.main.rows[area].name
	inner := lipgloss.Width(title)
	for _, r := range l.list.rows {
		inner = max(inner, 3+2*r.depth+lipgloss.Width(r.name))
	}
	at = Rect{X: room.X, Width: min(inner+4, room.Width), Height: min(l.list.page+2, room.Height)}
	at.Y = room.Y + max(min(area-l.main.top, room.Height-at.Height), 0)
	inner = max(at.Width-4, 0)
	lines, targets := f.sidebarPart(b, l.list, inner+1, func(r sidebarRow, marked bool) (string, []Target) {
		return f.namedRow(r, sidebarLead(marked)+" ", inner, inner, marked)
	})
	box = f.styles.PanelWith(PanelSpec{Title: lookup(f.text, l.main.rows[area].area.Title), Lines: lines, Width: at.Width, Height: at.Height, Focused: true, flush: true})
	return box, at, OffsetTargets(targets, at.X+2, at.Y+1)
}
