package main

import (
	"maps"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

func TestEveryActionOfTheTableHasASentenceInBothLanguages(t *testing.T) {
	cat := tui.ModuleCatalog()
	for lang, texts := range catalog() {
		maps.Copy(cat[lang], texts)
	}
	for _, a := range keyTable(3) {
		if a.Explain == "" {
			t.Errorf("%s has no sentence", a.ID)
			continue
		}
		for lang, texts := range cat {
			if texts[a.Explain] == "" {
				t.Errorf("%s: no %s text %s", a.ID, lang, a.Explain)
			}
		}
	}
}

// kKey and f4Key are the key presses of the two ways to the action overview.
var (
	kKey  = tea.KeyPressMsg{Code: 'k', Text: "k"}
	f4Key = tea.KeyPressMsg{Code: tea.KeyF4}
)

// k opens the action overview outside a text field and F4 opens it everywhere; in a text field k is text. k, F4
// and esc close it. The fixed hint of the footer names the key that acts in the focus and opens the overview
// by a click, in one footer line and in two.
func TestActionOverviewOpensByKOutsideATextFieldAndByF4Everywhere(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	// Everywhere: the screen, a field of a form, the message field of the chat.
	for _, rows := range []int{1, 2} {
		m.setFooterRows(rows)
		for _, where := range []struct {
			area  tui.AreaID
			tab   tui.TabID
			zone  tui.FocusZone
			typed bool
		}{{"overview", "about", tui.ZoneTabs, false}, {"forms", "fields", tui.ZoneForm, true}, {"views", "chat", tui.ZoneForm, true}} {
			at := func() {
				m.openArea(where.area)
				m.tabs[where.area], m.zone = where.tab, where.zone
				m.refresh()
			}
			at()
			if where.typed != (m.input() == tui.InputText) {
				t.Fatalf("%s/%s: the focus is %v", where.area, where.tab, m.input())
			}
			hint, way, opens := "k actions", tui.ActionActions, []tea.KeyPressMsg{kKey, f4Key}
			if where.typed {
				hint, way, opens = "F4 actions", tui.ActionActionsF4, []tea.KeyPressMsg{f4Key}
				m.Update(kKey)
				if m.modal != nil {
					t.Errorf("%s/%s: k in a text field opened kind %d", where.area, where.tab, m.kind)
				}
			}
			lines := strings.Split(ansi.Strip(strings.TrimRight(m.view, "\n")), "\n")
			if footer := strings.Join(lines[len(lines)-footerRows(m):], "\n"); !strings.Contains(footer, hint) ||
				strings.Contains(footer, "k actions") == where.typed {
				t.Errorf("%s/%s, %d lines: the footer does not name %q alone:\n%s", where.area, where.tab, rows, hint, footer)
			}
			if !clickWhere(m, func(r tui.MouseResult) bool { return r.Action == way }) || m.kind != kindKeys {
				t.Errorf("%s/%s, %d lines: a click on the hint opens kind %d, want the overview", where.area, where.tab, rows, m.kind)
			}
			m.closeModal()
			at()
			for _, open := range opens {
				for _, close := range []tea.KeyPressMsg{kKey, f4Key, {Code: tea.KeyEscape}} {
					m.Update(open)
					if m.kind != kindKeys {
						t.Fatalf("%s/%s: %s opens kind %d, want the action overview", where.area, where.tab, open.String(), m.kind)
					}
					if plain := ansi.Strip(m.view); !strings.Contains(plain, "Actions") || !strings.Contains(plain, "Switches to the next theme.") {
						t.Errorf("the overview shows no title or sentence:\n%s", plain)
					}
					m.Update(close)
					if m.modal != nil {
						t.Errorf("%s/%s: %s does not close the overview", where.area, where.tab, close.String())
					}
				}
			}
		}
	}
}

func TestActionOverviewRunsTheActionByKeyEnterAndClick(t *testing.T) {
	open := func() *model {
		m := testModel(t, uiprefs.IconsNone)
		m.Update(kKey)
		return m
	}
	theme := testModel(t, uiprefs.IconsNone).prefs.Theme
	// By its key.
	m := open()
	m.Update(tea.KeyPressMsg{Code: 'l', Text: "l"})
	if m.modal != nil || m.prefs.Language != uiprefs.LanguageGerman {
		t.Errorf("the key did not close the overview and run the action: modal %v, language %s", m.modal, m.prefs.Language)
	}
	// By enter on the selected row, found by the filter.
	m = open()
	for _, k := range []string{"/", "t", "h", "e", "m", "e", "enter"} {
		keys(m, k)
	}
	if m.kind != kindKeys {
		t.Fatal("enter ended the filter without keeping the overview open")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.modal != nil || m.prefs.Theme == theme {
		t.Errorf("enter did not run the selected action: modal %v, theme %s", m.modal, m.prefs.Theme)
	}
	// By a click on its row.
	m = open()
	for _, k := range []string{"/", "m", "o", "u", "s", "e", "enter"} {
		keys(m, k)
	}
	for y, line := range strings.Split(ansi.Strip(m.view), "\n") {
		if x := strings.Index(line, "switch mouse"); x >= 0 {
			m.Update(tea.MouseClickMsg{X: len([]rune(line[:x])), Y: y, Button: tea.MouseLeft})
			break
		}
	}
	if m.modal != nil || m.prefs.MouseEnabled {
		t.Errorf("a click did not run the action: modal %v, mouse %v", m.modal, m.prefs.MouseEnabled)
	}
	// While the filter runs, letters are text and the footer shows the text input.
	m = open()
	keys(m, "/", "q")
	if m.kind != kindKeys || m.focus != tui.InputText {
		t.Errorf("a letter in the filter acted: kind %d, focus %v", m.kind, m.focus)
	}
}

// The footer is one line with the fixed hint of the overview; at 100 columns help, commands, info and quit
// stay in it as click targets and keys, a click on the hint opens the overview, and the switches stay
// clickable in the header.
func TestFooterIsOneLineWithTheKeysHintAndTheCommonActionsStayReachable(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	for _, area := range []tui.AreaID{"overview", "settings", "lists", "forms"} {
		m.openArea(area)
		m.refresh()
		if ws := m.frame.Workspace(m.frameSpec()); ws.Y+ws.Height != m.height-1 {
			t.Errorf("%s: the footer takes %d rows", area, m.height-ws.Y-ws.Height)
		}
		rows := strings.Split(ansi.Strip(strings.TrimRight(m.view, "\n")), "\n")
		if len(rows) != m.height || !strings.Contains(rows[len(rows)-1], "k actions") {
			t.Errorf("%s: no keys hint in the last row:\n%s", area, m.view)
		}
		for _, a := range []tui.ActionID{actHelp, actCommands, actInfo, actQuit, tui.ActionActions, actTheme, actLanguage, actIcons, actMouse} {
			if !clickable(m, a) {
				t.Errorf("%s: no click target runs %s", area, a)
			}
		}
	}
	m.openArea("overview")
	m.refresh()
	if !clickWhere(m, func(r tui.MouseResult) bool { return r.Action == tui.ActionActions }) || m.kind != kindKeys {
		t.Errorf("a click on the keys hint opens kind %d, want the overview", m.kind)
	}
}

// A digit in the overview opens its area as on the screen; enter and a click on the row of the area choice
// name no digit, so they leave the area and keep the overview open.
func TestActionOverviewOpensTheAreaOfADigitOnly(t *testing.T) {
	open := func() *model {
		m := testModel(t, uiprefs.IconsNone)
		m.Update(kKey)
		return m
	}
	m := open()
	m.Update(tea.KeyPressMsg{Code: '3', Text: "3"})
	if m.modal != nil || m.area != m.groups[2].area.ID {
		t.Errorf("the digit 3 left modal %v and area %s, want the overview closed and area %s", m.modal, m.area, m.groups[2].area.ID)
	}
	selectArea := func(m *model) {
		o := m.modal.(*tui.ActionOverview)
		for range 200 {
			if a, _ := o.Selected(); a == actArea {
				return
			}
			m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		}
		t.Fatal("no row of the area choice")
	}
	m = open()
	area := m.area
	selectArea(m)
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.kind != kindKeys || m.area != area {
		t.Errorf("enter on the area choice: kind %d, area %s, want the overview open on area %s", m.kind, m.area, area)
	}
	m = open()
	selectArea(m)
	clicked := false
	for y, line := range strings.Split(ansi.Strip(m.view), "\n") {
		if x := strings.Index(line, "open area"); x >= 0 {
			m.Update(tea.MouseClickMsg{X: len([]rune(line[:x])), Y: y, Button: tea.MouseLeft})
			clicked = true
			break
		}
	}
	if !clicked {
		t.Fatalf("the overview shows no area choice:\n%s", ansi.Strip(m.view))
	}
	if m.kind != kindKeys || m.area != area {
		t.Errorf("a click on the area choice: kind %d, area %s, want the overview open on area %s", m.kind, m.area, area)
	}
}
