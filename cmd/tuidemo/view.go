package main

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// group is the group of the open area.
func (m *model) group() group {
	for _, g := range m.groups {
		if g.area.ID == m.area {
			return g
		}
	}
	return m.groups[0]
}

// tab is the open sub-tab of the open area; an area opens on its first.
func (m *model) tab() tui.TabID {
	g := m.group()
	if t, ok := m.tabs[g.area.ID]; ok {
		return t
	}
	return g.area.Tabs[0].ID
}

// pathForm reports whether the navigation is a path, in the line or in the header.
func (m *model) pathForm() bool {
	return m.prefs.Navigation == uiprefs.NavigationPathLine || m.prefs.Navigation == uiprefs.NavigationPathHeader
}

// choiceForm reports whether the areas are a choice field in the header, above the sub-tab line.
func (m *model) choiceForm() bool { return m.prefs.Navigation == uiprefs.NavigationHeaderChoice }

// onChoice reports whether the focus lies on the choice field of the header.
func (m *model) onChoice() bool { return m.choiceForm() && m.zone == tui.ZoneTabs }

// sidebarForm reports whether the navigation is the sidebar.
func (m *model) sidebarForm() bool { return m.prefs.Navigation == uiprefs.NavigationSidebar }

// navForm is the frame's form of the navigation in force.
func (m *model) navForm() tui.NavForm {
	switch m.prefs.Navigation {
	case uiprefs.NavigationPathLine:
		return tui.NavPathLine
	case uiprefs.NavigationPathHeader:
		return tui.NavPathHeader
	case uiprefs.NavigationHeaderChoice:
		return tui.NavHeaderChoice
	case uiprefs.NavigationSidebar:
		return tui.NavSidebar
	}
	return tui.NavTabs
}

// section is the active section of the open tab; it opens on its first, which is also what no tab with
// sections and an unknown ID mean to the frame.
func (m *model) section() tui.NavSectionID {
	if s := m.tabSections(); len(s) > 0 {
		if id, ok := m.sections[blockKey{m.area, m.tab()}]; ok && slices.ContainsFunc(s, func(x tui.NavSection) bool { return x.ID == id }) {
			return id
		}
		return s[0].ID
	}
	return ""
}

// tabSections are the sections of the open tab, none for most.
func (m *model) tabSections() []tui.NavSection {
	for _, t := range m.group().area.Tabs {
		if t.ID == m.tab() {
			return t.Sections
		}
	}
	return nil
}

// zones are the focus zones the open tab has: the sidebar, or the path where the navigation is one, else the tab
// line, the sub-tab line only where it shows and the section line only where the tab has sections, then the work
// area: the zones of its block, or rows where the tab has buttons.
func (m *model) zones() []tui.FocusZone {
	zones := []tui.FocusZone{tui.ZonePath}
	switch {
	case m.sidebarForm():
		zones[0] = tui.ZoneSidebar
	case !m.pathForm():
		zones[0] = tui.ZoneTabs
		if len(m.group().area.Tabs) > 1 {
			zones = append(zones, tui.ZoneSubtabs)
		}
		if len(m.tabSections()) > 0 {
			zones = append(zones, tui.ZoneSections)
		}
	}
	if b := m.live(); b != nil {
		zones = append(zones, b.zones()...)
	} else if len(m.actions()) > 0 {
		zones = append(zones, tui.ZoneRows)
	}
	return zones
}

// top is the zone of the topmost line, the tab line or the path.
func (m *model) top() tui.FocusZone { return m.zones()[0] }

// onNavLine reports whether the focus lies on a line of the navigation, not in the work area.
func (m *model) onNavLine() bool {
	return m.zone == tui.ZoneSidebar || m.zone == tui.ZoneTabs || m.zone == tui.ZoneSubtabs || m.zone == tui.ZoneSections ||
		m.zone == tui.ZonePath
}

// openArea goes to the area id. The entry of the settings in a window opens that and leaves the area; leaving the
// page of the settings asks first where values wait for a save.
func (m *model) openArea(id tui.AreaID) {
	if m.windowEntry(id) {
		m.openSettings()
		return
	}
	if _, page := m.live().(*settingsBlock); page && id != settingsArea {
		m.windows.LeaveSettings(m.settingsView, func() tea.Cmd {
			m.showArea(id)
			return nil
		})
		return
	}
	m.showArea(id)
}

func (m *model) showArea(id tui.AreaID) {
	m.area = id
	if !slices.Contains(m.zones(), m.zone) {
		m.zone = m.top()
	}
}

// step moves the open tab or section of the focused line by one, with wrap-around; on the path it moves the
// focus between the area and the tab section.
func (m *model) step(by int) {
	if m.zone == tui.ZonePath {
		m.pathArea = by < 0
		return
	}
	if !m.onNavLine() || m.zone == tui.ZoneSidebar { // the sidebar folds with these keys itself
		return
	}
	if m.zone == tui.ZoneSections {
		for _, t := range m.group().area.Tabs {
			if t.ID == m.tab() {
				m.sections[blockKey{m.area, t.ID}] = tui.StepSection(t, m.section(), by)
			}
		}
		return
	}
	if m.zone == tui.ZoneSubtabs {
		m.tabs[m.area] = tui.StepTab(m.group().area, m.tab(), by)
		return
	}
	m.openArea(tui.StepArea(m.areas(), m.area, by))
}

func (m *model) areas() []tui.Area {
	areas := make([]tui.Area, len(m.groups))
	for i, g := range m.groups {
		areas[i] = g.area
		areas[i].Window = m.windowEntry(g.area.ID)
	}
	return areas
}

// footerHints are the key hints of the screen: the open tab's own behind the common ones, help and quit
// always. The action bar shows those with an action; where it does not hold them all, the higher priorities
// leave first and the overview lists every action of the page.
// Left and right step only on a line of the navigation, on a path form only on a path of two sections, and tab acts
// there only where there is a work area. While the sidebar lies over the content, only its own keys act.
func (m *model) footerHints() []tui.Hint {
	var hints []tui.Hint
	if m.sidebarOpen() {
		return append(m.navHints(), tui.Hint{Action: actLeft, Label: textHintStep, Kind: tui.HintNavigation},
			tui.Hint{Action: actRight, Label: textHintStep, Kind: tui.HintNavigation},
			tui.Hint{Action: actBack, Label: tui.TextKeyBack, Kind: tui.HintNavigation})
	}
	if !m.pathForm() && m.onNavLine() || m.zone == tui.ZonePath && len(m.group().area.Tabs) > 1 {
		hints = append(hints, tui.Hint{Action: actLeft, Label: textHintStep, Kind: tui.HintNavigation},
			tui.Hint{Action: actRight, Label: textHintStep, Kind: tui.HintNavigation})
	}
	if !m.pathForm() && !m.sidebarForm() || len(m.zones()) > 1 {
		hints = append(hints, tui.Hint{Action: actZoneNext, Label: textHintZone, Kind: tui.HintNavigation})
	}
	hints = append(hints, tui.Hint{Action: actMenu, Label: tui.TextKeyMenu, Priority: 1})
	hints = append(hints, m.navHints()...)
	hints = append(hints, m.group().hints[m.tab()]...)
	if b := m.inBlock(m.zone); b != nil {
		hints = append(hints, b.hints(m.zone)...)
	}
	if len(m.inbox.Entries()) > 0 {
		hints = append(hints, tui.Hint{Action: tui.ActionInbox, Label: tui.TextKeyInbox, Priority: 2})
	}
	return append(hints,
		tui.Hint{Action: actCommands, Label: tui.TextKeyCommands, Priority: 1},
		tui.Hint{Action: actInfo, Label: tui.TextKeyInfo, Priority: 2},
		tui.Hint{Action: actHelp, Label: tui.TextKeyHelp, Kind: tui.HintAlways},
		tui.Hint{Action: actQuit, Label: tui.TextKeyQuit, Kind: tui.HintAlways})
}

func (m *model) frameSpec() tui.FrameSpec {
	// The header shows the version beside the name and at its right the states to react to.
	var marks []tui.StatusMark
	if m.working {
		word := m.text.Lookup(textStatusWork)
		marks = append(marks, tui.StatusMark{Kind: tui.StatusBusy, Text: word, Short: []string{word}, Spin: true, Step: m.spinStep, Action: actWorkStop, Rank: tui.MarkAlways})
	}
	marks = append(marks, m.gardenMarks()...)
	if mark, ok := m.inbox.Mark(m.text); ok {
		marks = append(marks, mark)
	}
	var usage []tui.UsageValue
	if m.prefs.UsageLine {
		usage = m.usage
	}
	return tui.FrameSpec{
		Width: m.width, Height: m.height,
		Usage: usage, UsageAlign: m.usageAlign, UsageAction: actUsageOpen, FooterRows: m.prefs.FooterRows, StatusTop: m.prefs.StatusTop,
		Product: m.text.Lookup(textProduct), IconName: icons.Diamond,
		Version: m.headerVersion(), Status: marks, StatusBar: m.statusBar(),
		Areas: m.areas(), ActiveArea: m.area, ActiveTab: m.tab(), ActiveSection: m.section(),
		Nav: m.navForm(), Sidebar: m.sidebar, PathFocusArea: m.pathArea,
		Focus: m.zone, Input: m.input(),
		Toast: m.toast, Now: m.now(), Footer: m.footerHints(),
	}
}

// workspace draws the open tab into the room spec leaves and puts it into spec.
func (m *model) workspace(spec *tui.FrameSpec) []tui.Target {
	room := m.frame.Workspace(m.styles, *spec)
	lines, targets := m.group().draw(m, m.tab(), room)
	spec.Workspace = strings.Join(lines, "\n")
	if b, ok := m.live().(*formBlock); ok {
		spec.ToastClearance = b.form.SaveBarRows(room.Width)
	}
	return tui.OffsetTargets(targets, room.X, room.Y)
}

// refresh draws the screen once and keeps its click targets. The mouse map is off where the mouse is
// switched off and where the terminal is too small. Under a part that stands over the screen it holds that
// part's targets alone, so the background takes no click.
func (m *model) refresh() {
	if m.width < minWidth || m.height < minHeight {
		m.base = m.text.Lookup(textTooSmall)
		m.view = m.base
		m.shown = nil
		m.mouse = tui.NewMouseMap(nil, false, m.clicks)
		return
	}
	if !slices.Contains(m.zones(), m.zone) {
		m.zone = m.top()
	}
	if b := m.live(); b != nil {
		b.focus(m.zone)
	}
	m.chooseIcons()
	if _, page := m.live().(*settingsBlock); page || m.settingsOpen {
		m.syncSettings()
	}
	m.frame = tui.NewFrame(m.pageKeys(), m.text) // the action bar and overview read the keys of the open page
	spec := m.frameSpec()
	body := m.workspace(&spec)
	view, targets := m.windows.Draw(m.styles, m.frame, spec)
	covered := m.windows.Active()
	if !covered {
		targets = append(targets, body...)
	}
	var logos []tea.Image
	m.view, m.shown = m.icons.Place(m.styles, m.styles.Paint(view, m.width, m.height), m.width, m.height)
	m.view, logos = m.placeLogos(m.view, covered)
	m.shown = append(m.shown, logos...)
	m.clicks.NoRightClick = !m.prefs.RightClick
	// A key field that waits for a key takes no click, see tui.Form.Input.
	m.mouse = tui.NewMouseMap(targets, m.prefs.MouseEnabled && m.input() != tui.InputKeyCapture && (!m.settingsOpen || m.settingsView.Input() != tui.InputKeyCapture), m.clicks)
	m.base = m.view
	m.drawPointer()
}

// drawPointer puts what follows the pointer over the drawn screen: the highlight and the tooltip.
func (m *model) drawPointer() {
	m.view = m.tip.Draw(m.styles, m.hover.Draw(m.styles, m.base, m.mouse), m.mouse,
		tui.TooltipSpec{Keys: m.pageKeys(), Input: m.input(), Text: m.text, Width: m.width, Height: m.height})
}

func (m *model) View() tea.View {
	v := tea.NewView(m.view)
	v.AltScreen = true
	v.Images = m.tip.Pictures(m.shown)
	if m.prefs.MouseEnabled {
		v.MouseMode = m.hover.MouseMode()
	}
	return v
}
