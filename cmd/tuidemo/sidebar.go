package main

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// sidebarPage is the twin of a page in the sidebar form, the only one where the key of the sidebar acts.
func sidebarPage(page string) string { return page + "/sidebar" }

// sidebarTwins gives every page of the table its twin and adds the toggle of the sidebar to the twins of the
// tabs, so the key is neither bound nor listed in the other forms of the navigation.
func sidebarTwins(table []tui.Action) []tui.Action {
	for i := range table {
		for _, p := range slices.Clone(table[i].Pages) {
			table[i].Pages = append(table[i].Pages, sidebarPage(p))
		}
	}
	var pages []string
	for _, g := range groups() {
		for _, t := range g.area.Tabs {
			pages = append(pages, sidebarPage(pageOf(g.area.ID, t.ID)))
		}
	}
	for _, st := range gstates {
		pages = append(pages, sidebarPage(gardenPage(st, false)), sidebarPage(gardenPage(st, true)))
	}
	toggle := tui.SuggestedActions(map[tui.ActionID][]string{tui.ActionSidebar: pages})
	toggle[0].Group = tui.TextHelpKeysAll
	return append(table, toggle...)
}

// newSidebar starts with the sidebar values of the preferences and keeps them there. The demo writes no file, so they
// hold until the program ends; an application saves them in Remember.
func (m *model) newSidebar(keys *tui.Keymap) (*tui.Sidebar, error) {
	remember := func(width int, collapsed bool) { m.prefs.SidebarWidth, m.prefs.SidebarCollapsed = width, collapsed }
	return tui.NewSidebar(tui.SidebarSpec{Width: m.prefs.SidebarWidth, Collapsed: m.prefs.SidebarCollapsed,
		Remember: remember, Keys: tui.SidebarKeys{Up: actUp, Down: actDown, PageUp: actPageUp,
			PageDown: actPageDown, First: actFirst, Last: actLast, Left: actLeft, Right: actRight, Enter: actEnter,
			Back: actBack, Toggle: tui.ActionSidebar}}, keys.Page(sidebarPage(pageOf("overview", "about"))))
}

// sidebarOpen reports whether the sidebar lies over the content, which then takes no input.
func (m *model) sidebarOpen() bool { return m.sidebarForm() && m.sidebar.Open(m.width) }

// sidebarGo opens the place the sidebar chose; the zero value is none.
func (m *model) sidebarGo(c tui.PathChoice) {
	if c.Area != "" {
		m.choose(c)
	}
}

// sidebarKey hands a key to the sidebar while it has the focus or lies over the content.
func (m *model) sidebarKey(msg tea.KeyPressMsg) bool {
	if !m.sidebarForm() {
		return false
	}
	choice, handled := m.sidebar.Update(m.frame, m.frameSpec(), msg)
	m.sidebarGo(choice)
	return handled
}

// sidebarAct runs an action of the sidebar that a click on a button or the action overview names.
func (m *model) sidebarAct(action tui.ActionID) bool {
	if !m.sidebarForm() {
		return false
	}
	choice, handled := m.sidebar.Act(m.frame, m.frameSpec(), action)
	m.sidebarGo(choice)
	return handled
}

// sidebarMouse handles the clicks and the wheel of the sidebar. While it lies over the content, nothing else
// gets the mouse.
func (m *model) sidebarMouse(msg tea.MouseMsg, res tui.MouseResult) bool {
	if !m.sidebarForm() {
		return false
	}
	open := m.sidebarOpen()
	if _, wheel := msg.(tea.MouseWheelMsg); wheel {
		if res.Handled && res.Zone == tui.ZoneSidebar {
			m.sidebar.Wheel(m.frame, m.frameSpec(), res.WheelSteps)
			return true
		}
		return open
	}
	choice, handled := m.sidebar.Click(m.frame, m.frameSpec(), res)
	m.sidebarGo(choice)
	return handled || open
}
