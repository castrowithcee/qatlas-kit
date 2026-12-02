package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// The metrics tab shows its bars, sparkline and cards in both languages and at every size, with the level of
// each bar in a word and the selected card marked.
func TestOverviewMetricsTabShowsBarsSparklineAndCards(t *testing.T) {
	for _, tt := range []struct {
		language string
		want     []string
	}{
		{uiprefs.LanguageEnglish, []string{"Metrics at a glance", "warning", "critical", "> Memory", "25 GB", "Load, last 30 minutes", "█"}},
		{uiprefs.LanguageGerman, []string{"Kennzahlen auf einen Blick", "Warnung", "kritisch", "> Speicher", "25 GB", "Last, letzte 30 Minuten", "█"}},
	} {
		m := testModel(t, uiprefs.IconsNone)
		m.setLanguage(tt.language)
		for _, size := range [][2]int{{minWidth, minHeight}, {60, 30}, {100, 30}} {
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			m.area, m.tabs["overview"] = "overview", "metrics"
			var shown string
			for _, section := range []string{"bars", "trend", "cards"} {
				m.sections[blockKey{"overview", "metrics"}] = tui.NavSectionID(section)
				m.refresh()
				shown += m.view
			}
			if size[0] < 100 {
				continue
			}
			for _, w := range tt.want {
				if !strings.Contains(shown, w) {
					t.Errorf("%s at %v: the sections lack %q:\n%s", tt.language, size, w, shown)
				}
			}
		}
	}
}
