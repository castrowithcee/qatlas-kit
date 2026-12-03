package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

func heatShown(m *model, width int, section string) string {
	m.Update(tea.WindowSizeMsg{Width: width, Height: 40})
	m.area, m.tabs["frame"] = "frame", "heat"
	m.sections[blockKey{"frame", "heat"}] = tui.NavSectionID(section)
	m.refresh()
	return ansi.Strip(m.view)
}

func TestHeatTabShowsBothLayoutsInBothFormsInBothLanguages(t *testing.T) {
	for _, tt := range []struct{ language, heading, braille, square, less string }{
		{uiprefs.LanguageEnglish, "Heatmap over days", "Braille block", "Square (default)", "less"},
		{uiprefs.LanguageGerman, "Heatmap über Tage", "Braille-Block", "Quadrat (Standard)", "weniger"},
	} {
		m := testModel(t, uiprefs.IconsNone)
		m.setLanguage(tt.language)
		for _, section := range []string{"heatcols", "heatrows"} {
			for _, width := range []int{70, 130} {
				view := heatShown(m, width, section)
				for _, want := range []string{tt.heading, tt.braille, tt.square, tt.less, "Mo", "██"} {
					if !strings.Contains(view, want) {
						t.Errorf("%s %s %d: view lacks %q:\n%s", tt.language, section, width, want, view)
					}
				}
			}
		}
		// The two layouts differ: weeks as rows lead each row with the date of its Monday.
		if cols, rows := heatShown(m, 130, "heatcols"), heatShown(m, 130, "heatrows"); cols == rows || !strings.Contains(rows, "Mo   ") {
			t.Errorf("%s: the layouts look alike or the rows lack their weekday header:\n%s", tt.language, rows)
		}
	}
}

func TestHeatTabSaysWhenTheRoomIsTooNarrow(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.area, m.tabs["frame"] = "frame", "heat"
	m.sections[blockKey{"frame", "heat"}] = "heatrows"
	if view := strings.Join(m.drawHeat(tui.Rect{Width: 20, Height: 30}), "\n"); !strings.Contains(view, "Too narrow.") {
		t.Errorf("no word for a heatmap that does not fit:\n%s", view)
	}
}
