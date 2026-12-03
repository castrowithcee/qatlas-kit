package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// The timeline tab shows the steps in both bar forms, with the running step marked, in both languages and at a
// narrow and a wide size.
func TestTimelineTabShowsBothFormsInBothLanguages(t *testing.T) {
	for _, tt := range []struct {
		language     string
		always, wide []string
	}{
		{uiprefs.LanguageEnglish, []string{"Timeline", "full bars", "segments", "● Report", "running", "▸", "▐", "⣿"},
			[]string{"Prepare", "Fetch packages", "12 min", "19 min failed"}},
		{uiprefs.LanguageGerman, []string{"Zeitleiste", "volle Balken", "Segmente", "● Bericht", "läuft", "▸", "▐", "⣿"},
			[]string{"Vorbereiten", "Pakete laden", "12 Min.", "19 Min. fehlgeschlagen"}},
	} {
		for _, size := range [][2]int{{minWidth, 40}, {120, 40}} {
			m := testModel(t, uiprefs.IconsNone)
			m.setLanguage(tt.language)
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			m.openArea("frame")
			m.tabs["frame"] = "timeline"
			m.refresh()
			want := tt.always
			if size[0] > minWidth {
				want = append(want, tt.wide...)
			}
			for _, w := range want {
				if !strings.Contains(ansi.Strip(m.view), w) {
					t.Errorf("%s %v: no %q on the screen:\n%s", tt.language, size, w, m.view)
				}
			}
		}
	}
}
