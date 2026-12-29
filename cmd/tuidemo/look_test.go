package main

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tuitest"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// framed reports whether the picture draws the corner of a box, as framed fields and boxed sections do. Windows
// have a double line.
func framed(view string) bool { return strings.ContainsAny(view, "╭┌") }

func TestEveryScreenIsFlat(t *testing.T) {
	// These draw tiles, a detail panel or a toast, which keep their line. None of them holds a form.
	lined := []string{"frame/panels", "lists/cards", "lists/notices", "pickers/files/selected", "window/repair",
		// The tiles of the About tab, also behind the windows that open over it.
		"overview/about", "window/explanation", "window/command-line", "window/menu", "window/help", "window/actions", "window/settings"}
	for _, width := range []int{45, 80, 100, 200} {
		for _, s := range demoScreens() {
			if slices.Contains(lined, s.ID) {
				continue
			}
			env := tuitest.Env{Screen: s.ID, Language: i18n.English, Width: width, Height: 100, Environ: []string{"TERM=xterm-256color"}}
			view := ansi.Strip(s.Open(t, env).View())
			if framed(view) {
				t.Errorf("%s at %d columns draws a box:\n%s", s.ID, width, view)
			}
			if width != 200 {
				continue
			}
			first := map[string]string{"settings/page": "theme"}[s.ID]
			if first == "" {
				continue
			}
			lines := strings.Split(view, "\n")
			at := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, first) && strings.Contains(l, "▾") })
			if at < 0 {
				t.Fatalf("%s: no field %q:\n%s", s.ID, first, view)
			}
			for _, l := range lines[at:] {
				if n := utf8.RuneCountInString(strings.TrimRight(l, " ")); n > 100 {
					t.Errorf("%s: a line of the settings takes %d columns: %q", s.ID, n, l)
				}
			}
		}
	}
}

func TestLookSwitchesEveryPageBothWays(t *testing.T) {
	m := pageModel(t, fieldLook)
	if m.keys.Look() != tui.FieldsFlat {
		t.Fatal("the demo does not start flat")
	}
	page := func(area tui.AreaID, tab tui.TabID) string {
		m.openArea(area)
		m.tabs[area] = tab
		m.toast = tui.Toast{} // it has a frame of its own
		m.refresh()
		return ansi.Strip(m.view)
	}
	// The settings themselves are flat in either look.
	for _, look := range []tui.ChoiceID{"framed", "flat"} {
		m.openArea(settingsArea)
		takeSetting(t, m, fieldLook, look)
		want := look == "framed"
		if view := page("forms", "fields"); framed(view) != want {
			t.Errorf("%s: forms/fields draws boxes %v:\n%s", look, !want, view)
		}
	}
}

func TestEverySettingHasAHint(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	for _, language := range []string{uiprefs.LanguageEnglish, uiprefs.LanguageGerman} {
		m.setLanguage(language)
		fields, err := m.settingFields()
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range fields {
			if f.Hint == "" || m.text.Lookup(f.Hint) == string(f.Hint) {
				t.Errorf("%s has no hint in %s", f.ID, language)
			}
		}
	}
}
