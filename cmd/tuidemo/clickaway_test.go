package main

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// A press anywhere beside an open list or calendar, on a tab, the action bar or nothing at all, only closes it.
func TestAClickBesideAnOpenListOrCalendarOnlyClosesIt(t *testing.T) {
	place := func(m *model) *tui.Form { return m.live().(*formBlock).form }
	for _, c := range []struct {
		name string
		area tui.AreaID
		tab  tui.TabID
		zone tui.FocusZone
		open func(m *model)
	}{
		{"list of a form", "forms", "fields", tui.ZoneForm, func(m *model) { place(m).Focus(fieldPlace); place(m).Act(actEnter) }},
		{"calendar", "forms", "dates", tui.ZoneForm, func(m *model) { place(m).Focus(fieldPlanted); place(m).Act(actEnter) }},
		{"filter", "lists", "filter", tui.ZoneFilters, func(m *model) { press(m, tea.KeyEnter) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := testModel(t, uiprefs.IconsNone)
			m.Update(tea.WindowSizeMsg{Width: 110, Height: 40})
			m.area, m.tabs[c.area], m.zone = c.area, c.tab, c.zone
			m.refresh()
			unfolded := func() bool { return m.live().(interface{ unfolded() bool }).unfolded() }
			hits := map[string]func(tui.MouseResult) bool{
				"nothing": func(r tui.MouseResult) bool { return r.Missed },
				"a tab":   func(r tui.MouseResult) bool { return r.Area != "" && r.Area != c.area },
				"bar":     func(r tui.MouseResult) bool { return r.Zone == "" && r.Item == "" && r.Action != "" },
			}
			for name, hit := range hits {
				c.open(m)
				m.refresh()
				if !unfolded() {
					t.Fatal("nothing opened")
				}
				if !clickWhere(m, hit) {
					t.Fatalf("%s: no such place on screen", name)
				}
				if unfolded() || m.area != c.area || m.tab() != c.tab || m.zone != c.zone || topOf(m) != "" {
					t.Errorf("%s: unfolded %v, area %s/%s, zone %s, on top %v", name, unfolded(), m.area, m.tab(), m.zone, topOf(m))
				}
				m.refresh()
			}
			if clickWhere(m, hits["a tab"]); m.area == c.area {
				t.Error("the second click on a tab did not act")
			}
		})
	}
}
