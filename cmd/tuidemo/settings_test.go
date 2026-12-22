package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

func TestSettingsFormSwitchesThemeByKeyAndByClick(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("settings"), pageBody)
	act(t, term, "\x1b[B\x1b[C", lookBody) // the sub-tab line, then the Look tab
	act(t, term, "\x1b[B", "> theme")      // the form
	act(t, term, "\r\x1b[B\r", "theme: demo-dark")
	act(t, term, " \x1b[B\r", "theme: demo-light")
	act(t, term, "\r\x1b[A\r", "theme: demo-dark")
	act(t, term, "\x1b[19~theme\r", "theme: demo-light") // the command shows in the form
	expect(t, term, "demo-light ")
	act(t, term, "\x1b[19~icons\r", "icons: unicode")
	act(t, term, "\t", "> icons")
	act(t, term, "\r\x1b[B\r", "icons: nerdfont")
	clickOn(t, term, "│ demo-light", "demo-dark") // a click on the field opens its values
	clickOn(t, term, "demo-dark", "theme: demo-dark")
}

func TestSettingsFormKeepsItsFocusOverALanguageSwitch(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("settings"), pageBody)
	clickOn(t, term, "Input", "Language, mouse and right click change at once")
	act(t, term, "\t", "> language")
	act(t, term, "\r\x1b[B\r", "Sprache: deutsch")
	expect(t, term, "> Sprache") // the focus stays on the field
	act(t, term, "\t", "> Maus")
	act(t, term, "\x1b[19~language\r", "language: english")
}

func TestSettingsFormSwitchesMouseOffAndOnByKeyboard(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.openArea("settings")
	m.tabs["settings"] = "input"
	m.zone = tui.ZoneForm
	key := func(code rune) { m.Update(tea.KeyPressMsg{Code: code}) }
	key(tea.KeyDown) // the mouse field
	key(tea.KeyEnter)
	key(tea.KeyDown)
	key(tea.KeyEnter)
	if m.prefs.MouseEnabled {
		t.Fatal("the mouse stays on after the form switched it off")
	}
	if clickWhere(m, func(r tui.MouseResult) bool { return r.Handled }) {
		t.Fatal("a click acts while the mouse is off")
	}
	key(tea.KeyEnter)
	key(tea.KeyUp)
	key(tea.KeyEnter)
	if !m.prefs.MouseEnabled || m.blocks[blockKey{"settings", "input"}].(*formBlock).form.Values()[uiprefs.FieldMouse].Choice != "on" {
		t.Fatal("the form did not switch the mouse on again")
	}
}

// pageModel is the model on the settings page with the focus on its field id, and the form now shown.
func pageModel(t *testing.T, id tui.FieldID) (*model, func() *tui.Form) {
	t.Helper()
	m := testModel(t, uiprefs.IconsNone)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 51})
	m.openArea("settings")
	m.tabs["settings"] = "page"
	m.zone = tui.ZoneForm
	form := func() *tui.Form { return m.blocks[blockKey{"settings", "page"}].(*formBlock).form }
	if !form().Focus(id) {
		t.Fatalf("no field %s", id)
	}
	m.refresh()
	return m, form
}

func pressKeys(m *model, keys ...rune) {
	for _, k := range keys {
		msg := tea.KeyPressMsg{Code: k}
		if k > ' ' && k < 0x7f {
			msg.Text = string(k)
		}
		m.Update(msg)
	}
}

func TestSettingsPageAppliesOnSave(t *testing.T) {
	m, form := pageModel(t, uiprefs.FieldLanguage)
	pressKeys(m, tea.KeyEnter, tea.KeyDown, tea.KeyEnter)
	form().Focus(fieldUsageAl)
	pressKeys(m, tea.KeyEnter, tea.KeyUp, tea.KeyEnter)
	if m.prefs.Language != uiprefs.LanguageEnglish || m.usageAlign == tui.UsageLeft {
		t.Fatal("a value took effect before the save")
	}
	pressKeys(m, tea.KeyF2)
	if m.prefs.Language != uiprefs.LanguageGerman || m.usageAlign != tui.UsageLeft {
		t.Fatalf("saved %+v, side %v", m.prefs, m.usageAlign)
	}
	if form().Changed() || form().Focused() != fieldUsageAl {
		t.Fatalf("after the save: changed %v, focus %s", form().Changed(), form().Focused())
	}
	if view := ansi.Strip(m.view); !strings.Contains(view, "Die Einstellungen gelten") || !strings.Contains(view, "Seite der") {
		t.Fatalf("no German page after the save:\n%s", view)
	}
}

func TestSettingsPageFollowsASwitchButKeepsWhatIsChanged(t *testing.T) {
	m, form := pageModel(t, uiprefs.FieldTheme)
	m.run(actTheme, "")
	m.refresh()
	if got := form().Values()[uiprefs.FieldTheme].Choice; got != "demo-dark" || form().Changed() {
		t.Fatalf("the page shows %q after the switch", got)
	}
	form().Focus(uiprefs.FieldFooter)
	pressKeys(m, tea.KeyEnter, tea.KeyUp, tea.KeyEnter)
	m.run(actTheme, "")
	m.refresh()
	if got := form().Values()[uiprefs.FieldFooter].Choice; got != "1" || m.prefs.FooterRows == 1 {
		t.Fatalf("the changed footer is %q", got)
	}
}

func TestSettingsPageRefusesATakenKeyAndBindsAFreeOne(t *testing.T) {
	m, form := pageModel(t, uiprefs.KeyField(tui.ActionSave))
	pressKeys(m, tea.KeyEnter, tea.KeyF9, tea.KeyF2)
	if len(m.prefs.Keys) != 0 || !strings.Contains(ansi.Strip(m.view), "f9 belongs to “help”") {
		t.Fatalf("keys %v:\n%s", m.prefs.Keys, ansi.Strip(m.view))
	}
	pressKeys(m, tea.KeyEnter, tea.KeyF6+10, tea.KeyF2) // f16 is free
	if m.prefs.Keys[tui.ActionSave] != "f16" || m.keys.Label(tui.ActionSave) != "F16" || form().Changed() {
		t.Fatalf("keys %v, label %s:\n%s", m.prefs.Keys, m.keys.Label(tui.ActionSave), ansi.Strip(m.view))
	}
}

func TestSettingsPageAsksBeforeItDropsChanges(t *testing.T) {
	m, form := pageModel(t, uiprefs.FieldFooter)
	pressKeys(m, tea.KeyEnter, tea.KeyUp, tea.KeyEnter, tea.KeyEscape)
	if topOf(m) != string(tui.TextLeaveTitle) {
		t.Fatal("esc did not ask")
	}
	pressKeys(m, 'n')
	if m.zone != tui.ZoneForm || !form().Changed() {
		t.Fatal("no did not keep the changed form")
	}
	pressKeys(m, tea.KeyEscape, 'y')
	if m.zone == tui.ZoneForm || form().Changed() || m.prefs.FooterRows == 1 {
		t.Fatalf("yes left zone %s, changed %v", m.zone, form().Changed())
	}
	m.zone = tui.ZoneForm
	pressKeys(m, tea.KeyEscape)
	if topOf(m) != "" || m.zone == tui.ZoneForm {
		t.Fatal("esc on an unchanged form asks or stays")
	}
}

func TestSettingsPageByClick(t *testing.T) {
	m, form := pageModel(t, uiprefs.FieldTheme)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 60}) // high enough to show the last field
	open := func(id tui.FieldID) func(tui.MouseResult) bool {
		return func(r tui.MouseResult) bool { return r.Zone == tui.ZoneForm && strings.HasSuffix(r.Item, string(id)) }
	}
	if !clickWhere(m, open(uiprefs.FieldFooter)) || !form().Open() {
		t.Fatal("a click does not open the values")
	}
	m.refresh()
	if !clickWhere(m, func(r tui.MouseResult) bool {
		return strings.Contains(r.Item, string(uiprefs.FieldFooter)+"\x00") && strings.HasSuffix(r.Item, "1")
	}) {
		t.Fatal("no value to click")
	}
	m.refresh()
	if !clickWhere(m, func(r tui.MouseResult) bool { return r.Zone == tui.ZoneForm && r.Action == tui.ActionSave }) || m.prefs.FooterRows != 1 {
		t.Fatalf("a click on save left %d footer lines", m.prefs.FooterRows)
	}
}

func TestSettingsPageGolden(t *testing.T) {
	for _, language := range []string{uiprefs.LanguageEnglish, uiprefs.LanguageGerman} {
		m, _ := pageModel(t, uiprefs.FieldTheme)
		m.setLanguage(language)
		m.toast = tui.Toast{}
		m.refresh()
		checkGolden(t, "settings.page."+language+".golden", m)
	}
}
