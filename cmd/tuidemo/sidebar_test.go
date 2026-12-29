package main

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

func sidebarDemo(t *testing.T, width int) *model {
	t.Helper()
	m := testModel(t, uiprefs.IconsUnicode)
	m.prefs.Navigation = uiprefs.NavigationSidebar
	m.zone = m.top()
	m.Update(tea.WindowSizeMsg{Width: width, Height: 30})
	return m
}

// Without a choice of its own the demo starts with the sidebar, on a narrow terminal with its strip, and the settings
// lead to the tabs.
func TestDemoStartsWithTheSidebar(t *testing.T) {
	prefs := uiprefs.Default(schema())
	if prefs.Navigation != uiprefs.NavigationSidebar {
		t.Fatalf("the demo starts with %q", prefs.Navigation)
	}
	for width, names := range map[int]bool{130: true, 80: false} {
		m, err := newModel(prefs, tui.ProfileNone, tui.CharsetUnicode, []string{}, t.TempDir(), sampleToday)
		if err != nil {
			t.Fatal(err)
		}
		m.Update(tea.WindowSizeMsg{Width: width, Height: 30})
		if view := ansi.Strip(m.view); m.zone != tui.ZoneSidebar || strings.Contains(view, "« Collapse") != names || strings.Contains(view, "»") == names {
			t.Errorf("%d columns, focus on %s:\n%s", width, m.zone, view)
		}
		m.applySetting(uiprefs.FieldNavigation, tui.FormValue{Choice: uiprefs.NavigationTabs})
		m.Update(nil) // draws
		if view := ansi.Strip(m.view); m.zone != tui.ZoneTabs || strings.ContainsAny(view, "«»") {
			t.Errorf("%d columns with tabs, focus on %s:\n%s", width, m.zone, view)
		}
	}
}

func sidebarKeys(m *model, keys ...string) {
	codes := map[string]tea.KeyPressMsg{"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown},
		"left": {Code: tea.KeyLeft}, "right": {Code: tea.KeyRight}, "enter": {Code: tea.KeyEnter},
		"esc": {Code: tea.KeyEsc}, "tab": {Code: tea.KeyTab}}
	for _, k := range keys {
		msg, ok := codes[k]
		if !ok {
			msg = tea.KeyPressMsg{Code: rune(k[0]), Text: k}
		}
		m.Update(msg)
	}
}

// sidebarClick clicks the first cell whose target matches.
func sidebarClick(t *testing.T, m *model, match func(tui.MouseResult) bool) {
	t.Helper()
	for y := range m.height {
		for x := range m.width {
			if match(m.mouse.Hit(x, y)) {
				m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
				return
			}
		}
	}
	t.Fatalf("no such target:\n%s", ansi.Strip(m.view))
}

func toggleButton(r tui.MouseResult) bool { return r.Action == tui.ActionSidebar }

func TestSidebarClickAndKeyOpenTheSamePlace(t *testing.T) {
	for _, width := range []int{45, 160} {
		byKey, byClick := sidebarDemo(t, width), sidebarDemo(t, width)
		if width < tui.SidebarMinWidth {
			sidebarKeys(byKey, "b")
			sidebarClick(t, byClick, toggleButton)
		}
		sidebarKeys(byKey, "down", "enter")
		sidebarClick(t, byClick, func(r tui.MouseResult) bool { return r.Zone == tui.ZoneSidebar && r.Tab == "sample" })
		for _, m := range []*model{byKey, byClick} {
			if m.area != "overview" || m.tab() != "sample" || m.zone != tui.ZoneSidebar || m.sidebarOpen() {
				t.Errorf("width %d: %s/%s in %s, open %v\n%s", width, m.area, m.tab(), m.zone, m.sidebarOpen(), ansi.Strip(m.view))
			}
		}
	}
}

func TestSidebarOverTheContentClosesAndMutesTheBackground(t *testing.T) {
	m := sidebarDemo(t, 45)
	for name, closeIt := range map[string]func(){
		"esc":    func() { sidebarKeys(m, "esc") },
		"choice": func() { sidebarKeys(m, "enter") },
		"beside": func() {
			m.Update(tea.MouseClickMsg{X: 40, Y: 10, Button: tea.MouseLeft})
		},
		"button": func() { sidebarClick(t, m, toggleButton) },
	} {
		sidebarKeys(m, "b")
		if !m.sidebarOpen() {
			t.Fatalf("%s: not open", name)
		}
		area, tab := m.area, m.tab()
		sidebarKeys(m, "m", "q", "?", "tab")
		m.Update(tea.PasteMsg{Content: "text"})
		m.Update(tea.MouseWheelMsg{X: 40, Y: 10, Button: tea.MouseWheelDown})
		if m.windows.Active() || !m.sidebarOpen() || m.area != area || m.tab() != tab || m.wheel != 0 {
			t.Fatalf("%s: the background took input\n%s", name, ansi.Strip(m.view))
		}
		closeIt()
		if m.sidebarOpen() {
			t.Fatalf("%s: still open\n%s", name, ansi.Strip(m.view))
		}
	}
}

func TestSidebarKeyActsFromEveryZone(t *testing.T) {
	m := sidebarDemo(t, 160)
	m.openArea("lists")
	m.tabs["lists"] = "folding"
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 30})
	for _, zone := range m.zones() {
		m.zone = zone
		before := ansi.Strip(m.view)
		sidebarKeys(m, "b")
		if ansi.Strip(m.view) == before {
			t.Errorf("zone %s: b changed nothing", zone)
		}
		sidebarKeys(m, "b")
	}
}

// In the other forms the key is neither bound nor listed; in the sidebar form the overview runs it.
func TestSidebarKeyBelongsToItsFormAlone(t *testing.T) {
	m := testModel(t, uiprefs.IconsUnicode)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	listed := func() bool {
		o, err := tui.NewActionOverview(tui.ActionOverviewSpec{Keys: overviewKeys()}, m.pageKeys(), m.text)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Contains(o.Actions(), tui.ActionSidebar)
	}
	before := ansi.Strip(m.view)
	sidebarKeys(m, "b")
	if listed() || ansi.Strip(m.view) != before {
		t.Fatal("b acts or is listed with the tab lines")
	}
	m.setNavigation(uiprefs.NavigationSidebar)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	if !listed() {
		t.Fatal("the overview does not list the sidebar")
	}
	m.run(tui.ActionSidebar, "")
	m.refresh()
	if !strings.Contains(ansi.Strip(m.view), "»") {
		t.Fatalf("not collapsed:\n%s", ansi.Strip(m.view))
	}
}

func TestSidebarDragIsKeptInThePreferences(t *testing.T) {
	m := sidebarDemo(t, 160)
	m.Update(tea.MouseClickMsg{X: tui.SidebarDefaultWidth, Y: 10, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: 31, Y: 12, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: 31, Y: 12, Button: tea.MouseLeft})
	sidebarKeys(m, "b")
	if m.prefs.SidebarWidth != 31 || !m.prefs.SidebarCollapsed {
		t.Errorf("kept %d, collapsed %v\n%s", m.prefs.SidebarWidth, m.prefs.SidebarCollapsed, ansi.Strip(m.view))
	}
}
