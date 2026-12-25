package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// drawnButton matches a button drawn without colour.
var drawnButton = regexp.MustCompile(`(?:\[ |> )(.*?)(?: \]| <)`)

// buttonActions checks that no button on screen starts with a key of its action and returns their actions.
func buttonActions(t *testing.T, m *model, where string) []tui.ActionID {
	t.Helper()
	var actions []tui.ActionID
	for y, line := range strings.Split(ansi.Strip(m.view), "\n") {
		for _, at := range drawnButton.FindAllStringSubmatchIndex(line, -1) {
			act := m.mouse.Hit(ansi.StringWidth(line[:at[2]]), y).Action
			if act == "" {
				continue
			}
			actions = append(actions, act)
			label := line[at[2]:at[3]]
			for _, key := range strings.Split(m.pageKeys().Label(act), "/") {
				if key != "" && strings.HasPrefix(label, key+" ") {
					t.Errorf("%s: the button %q shows the key %q", where, label, key)
				}
			}
		}
	}
	return actions
}

// No button of any tab or state shows a key, and each action stands in the action overview, or for a window in
// the hints its overview is built from.
func TestNoButtonShowsAKeyAndEachActionKeepsIt(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.quick = true
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 120}) // every row of the overview on screen
	drawn := 0
	check := func(where string) {
		t.Helper()
		m.refresh()
		actions := buttonActions(t, m, where)
		drawn += len(actions)
		if top, ok := m.windows.Top().(interface{ Hints() []tui.Hint }); ok {
			for _, a := range actions {
				if !slices.ContainsFunc(top.Hints(), func(h tui.Hint) bool { return h.Action == a }) {
					t.Errorf("%s: the window names no key for %s", where, a)
				}
			}
			return
		}
		if len(actions) == 0 {
			return
		}
		m.Update(f4Key)
		for _, a := range actions {
			if !hasRow(m, a) {
				t.Errorf("%s: %s has no row in the action overview", where, a)
			}
		}
		closeAll(m)
	}
	open := func(area tui.AreaID, tab tui.TabID, zone tui.FocusZone) {
		closeAll(m)
		m.openArea(area)
		m.tabs[area], m.zone = tab, zone
		m.refresh()
	}
	for _, g := range m.groups {
		for _, tab := range g.area.Tabs {
			open(g.area.ID, tab.ID, m.top())
			// The focus on the work area, where the keys of its buttons act.
			zones := m.zones()
			m.zone = zones[len(zones)-1]
			check(string(g.area.ID) + "/" + string(tab.ID))
		}
	}
	for _, tab := range []tui.TabID{"log", "text"} {
		open("views", tab, tui.ZoneRows)
		keys(m, "/", "e", "enter")
		check("views/" + string(tab) + " with a search")
	}
	open("views", "editor", tui.ZoneRows)
	m.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModAlt})
	check("views/editor with the search")
	open("forms", "dates", tui.ZoneForm)
	keys(m, "enter")
	check("forms/dates with the calendar")
	closeAll(m)
	open("overview", "about", tui.ZoneTabs)
	m.openInbox()
	check("messages")
	if drawn < 30 {
		t.Errorf("only %d buttons were checked", drawn)
	}
}
