package main

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tuitest"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// framed reports whether the picture draws the corner of a box, as framed fields and boxed sections do. Windows
// have a double line, and a search is the one field with a frame.
func framed(view string) bool {
	lines := strings.Split(view, "\n")
	for y, l := range lines {
		row := []rune(l)
		for x, r := range row {
			if r == '┌' || r == '╭' && (y+1 == len(lines) || !searchText([]rune(lines[y+1]), x+1)) {
				return true
			}
		}
	}
	return false
}

// searchText reports whether the row in a frame, from column x on, is that of a search or of the field that replaces
// what it finds.
func searchText(row []rune, x int) bool {
	if x >= len(row) {
		return false
	}
	text := strings.TrimLeft(string(row[x:]), " ")
	return strings.HasPrefix(text, "⌕") || strings.HasPrefix(text, "Replace")
}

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
			for _, l := range lines[at : len(lines)-2] { // the status bar and its rule run over the full width
				if n := utf8.RuneCountInString(strings.TrimRight(l, " ")); n > 100 {
					t.Errorf("%s: a line of the settings takes %d columns: %q", s.ID, n, l)
				}
			}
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
