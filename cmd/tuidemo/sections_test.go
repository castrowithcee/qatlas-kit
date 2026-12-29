package main

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	tea "charm.land/bubbletea/v2"
)

// openMetrics opens the Metrics tab, the one with sections, on its first section.
func openMetrics(m *model) {
	m.openArea("overview")
	m.tabs["overview"] = "metrics"
	delete(m.sections, blockKey{"overview", "metrics"})
	m.snap, m.measured = exampleSnapshot(), true
	m.cpuHist = []float64{10, 50}
	m.zone = m.top()
	m.refresh()
}

// seen holds the marks of the three views of the Metrics tab: each section shows its own and none of the others.
func seen(m *model) map[string]bool {
	return map[string]bool{
		"bars":  strings.Contains(m.view, "critical"),
		"trend": strings.Contains(m.view, "CPU load, recent measurements"),
		"cards": strings.Contains(m.view, "In 2.0 KiB/s"),
	}
}

func wantView(t *testing.T, m *model, form, section string) {
	t.Helper()
	m.refresh()
	for name, shown := range seen(m) {
		if shown != (name == section) {
			t.Errorf("%s: section %s shows view %s: %v\n%s", form, section, name, shown, m.view)
		}
	}
	if m.section() != tui.NavSectionID(section) {
		t.Errorf("%s: active section %s, want %s", form, m.section(), section)
	}
}

func TestSectionKeysDoNotCollideInTheOverview(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	if err := m.pathnav.CheckAreas(m.areas()); err != nil {
		t.Fatal(err)
	}
}

func TestSectionsAreReachedByKeyAndClickOnTheTabLinesAndTheChoiceField(t *testing.T) {
	for _, form := range []string{uiprefs.NavigationTabs, uiprefs.NavigationHeaderChoice} {
		m := testModel(t, uiprefs.IconsNone)
		m.setNavigation(form)
		openMetrics(m)
		wantView(t, m, form, "bars")
		// The line is a zone below the sub-tabs; down walks to it and right and left step with wrap-around.
		press(m, tea.KeyDown)
		press(m, tea.KeyDown)
		if m.zone != tui.ZoneSections {
			t.Fatalf("%s: two downs lead to %s", form, m.zone)
		}
		press(m, tea.KeyRight)
		wantView(t, m, form, "trend")
		press(m, tea.KeyRight)
		press(m, tea.KeyRight)
		wantView(t, m, form, "bars")
		press(m, tea.KeyLeft)
		wantView(t, m, form, "cards")
		// The up key walks back to the sub-tabs and the tab key cycles through the zones.
		press(m, tea.KeyUp)
		if m.zone != tui.ZoneSubtabs {
			t.Errorf("%s: up leads to %s", form, m.zone)
		}
		m.run(actZoneNext, "")
		if m.zone != tui.ZoneSections {
			t.Errorf("%s: tab leads to %s", form, m.zone)
		}
		// A click on a section opens it with the focus on the line, as the key would.
		m.zone = m.top()
		for _, section := range []tui.NavSectionID{"trend", "bars", "cards"} {
			if !clickWhere(m, func(r tui.MouseResult) bool { return r.Zone == tui.ZoneSections && r.Section == section }) {
				t.Fatalf("%s: no click target for section %s", form, section)
			}
			wantView(t, m, form, string(section))
			if m.zone != tui.ZoneSections {
				t.Errorf("%s: a click on %s leaves the focus at %s", form, section, m.zone)
			}
		}
	}
}

func TestPathFormsCarrySectionsInThePathAndTheOverlays(t *testing.T) {
	for _, form := range []string{uiprefs.NavigationPathLine, uiprefs.NavigationPathHeader} {
		m := testModel(t, uiprefs.IconsNone)
		m.setNavigation(form)
		openMetrics(m)
		if !strings.Contains(m.view, "Metrics") || !strings.Contains(m.view, "Level bars") {
			t.Fatalf("%s: the path names no tab and section:\n%s", form, m.view)
		}
		// Enter on the tab piece opens the choice of the sections; down and enter choose the second.
		press(m, tea.KeyRight)
		press(m, tea.KeyEnter)
		if !m.pathnav.Open() {
			t.Fatalf("%s: enter opens no overlay", form)
		}
		press(m, tea.KeyDown)
		press(m, tea.KeyEnter)
		wantView(t, m, form, "trend")
		// A click on the section piece opens the same choice, and a click on a place of it chooses it.
		if !clickWhere(m, func(r tui.MouseResult) bool { return r.Zone == tui.ZonePath && r.Section != "" }) || !m.pathnav.Open() {
			t.Fatalf("%s: a click on the section piece opens no overlay", form)
		}
		m.refresh()
		if !clickText(m, "Cards") || m.pathnav.Open() {
			t.Fatalf("%s: a click on Cards in the overlay chooses nothing:\n%s", form, m.view)
		}
		wantView(t, m, form, "cards")
		// The overview lists each section and its key chooses it.
		m.openPath(m.pathnav.OpenOverview(m.frameSpec()))
		if !m.pathnav.Open() {
			t.Fatalf("%s: m opens no overview", form)
		}
		m.Update(tea.KeyPressMsg{Code: 'b', Text: "b"})
		wantView(t, m, form, "bars")
		if m.pathnav.Open() || m.zone != tui.ZonePath {
			t.Errorf("%s: after the key: open %v, zone %s", form, m.pathnav.Open(), m.zone)
		}
	}
}

func TestOverviewAndCounterChooseSectionsOnTheTabForms(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	openMetrics(m)
	m.openPath(m.pathnav.OpenOverview(m.frameSpec()))
	if !m.pathnav.Open() {
		t.Fatal("m opens no overview on the tab lines")
	}
	m.pathnav.Close()
	m.setNavigation(uiprefs.NavigationHeaderChoice)
	openMetrics(m)
	m.openPath(m.pathnav.OpenOverview(m.frameSpec()))
	m.Update(tea.KeyPressMsg{Code: 't', Text: "t"})
	wantView(t, m, "choice", "trend")
	if m.zone != tui.ZoneSections {
		t.Errorf("a section chosen in the overview leaves the focus at %s", m.zone)
	}
}

// The section line is fixed, so the workspace keeps its height whether the tab has sections or not.
func TestWorkspaceKeepsItsHeightBetweenTabsWithAndWithoutSections(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	var heights []int
	for _, at := range [][2]string{{"overview", "about"}, {"overview", "metrics"}, {"frame", "tabs"}} {
		m.openArea(tui.AreaID(at[0]))
		m.tabs[tui.AreaID(at[0])] = tui.TabID(at[1])
		heights = append(heights, m.frame.Workspace(m.styles, m.frameSpec()).Height)
	}
	if heights[0] != heights[1] || heights[0] != heights[2] {
		t.Errorf("workspace heights of a tab without sections, with sections and in another area: %v", heights)
	}
}

// clickText clicks the first cell of the first line that shows text, as a click on the drawn word.
func clickText(m *model, text string) bool {
	for y, line := range strings.Split(m.view, "\n") {
		if before, _, ok := strings.Cut(line, text); ok {
			m.handle(tea.MouseClickMsg{X: len([]rune(before)), Y: y, Button: tea.MouseLeft})
			m.handle(tea.MouseReleaseMsg{X: len([]rune(before)), Y: y, Button: tea.MouseLeft})
			return true
		}
	}
	return false
}
