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

func TestSettingsFormSwitchesThemeByKeyAndByClick(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("settings"), pageBody)
	act(t, term, "\x1b[B\x1b[C", lookBody) // the sub-tab line, then the Look tab
	act(t, term, "\x1b[B", "focus:theme")  // the form
	act(t, term, "\r\x1b[B\r", "theme: demo-dark")
	act(t, term, "\x1b[B\r", "theme: demo-light") // the list stays open
	act(t, term, "\x1b[A\r", "theme: demo-dark")
	act(t, term, "\x1b", "focus:theme")
	gone(t, term, "tomorrow night")
	act(t, term, "\x1b[19~theme\r", "theme: demo-light") // the command shows in the form
	expect(t, term, "demo-light ")
	act(t, term, "\x1b[19~icons\r", "icons: unicode")
	act(t, term, "\t\t", "focus:icons") // the appearance field comes first
	act(t, term, "\r\x1b[B\r", "icons: nerdfont")
	clickOn(t, term, "demo-light  ", "demo-dark") // a click on the field opens its values
	clickOn(t, term, "demo-dark", "theme: demo-dark")
}

func TestSettingsFormKeepsItsFocusOverALanguageSwitch(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("settings"), pageBody)
	clickOn(t, term, "Input", "Language, mouse and right click, as on")
	act(t, term, "\t", "focus:language")
	act(t, term, "\r\x1b[B\r", "Sprache: deutsch")
	expect(t, term, "focus:Sprache") // the focus stays on the field
	act(t, term, "\t", "focus:Maus")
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

// takeSetting takes a value from the list of a field of a settings tab, as enter there does.
func takeSetting(t *testing.T, m *model, tab tui.TabID, id tui.FieldID, value tui.ChoiceID) {
	t.Helper()
	form := m.blocks[blockKey{"settings", tab}].(*formBlock).form
	fields, err := m.settingFields()
	at := slices.IndexFunc(fields, func(f tui.FormField) bool { return f.ID == id })
	if err != nil || at < 0 || !form.Focus(id) {
		t.Fatalf("no field %s on %s: %v", id, tab, err)
	}
	place := func(id tui.ChoiceID) int {
		return slices.IndexFunc(fields[at].Choices, func(c tui.Choice) bool { return c.ID == id })
	}
	steps, move := place(value)-place(form.Values()[id].Choice), actDown
	if steps < 0 {
		steps, move = -steps, actUp
	}
	form.Act(actEnter)
	for range steps {
		form.Act(move)
	}
	form.Act(actEnter)
	if got := form.Values()[id].Choice; got != value {
		t.Fatalf("%s holds %s, want %s", id, got, value)
	}
}

func TestSettingsPageAppliesAtOnce(t *testing.T) {
	m, form := pageModel(t, uiprefs.FieldFooter)
	pressKeys(m, tea.KeyEnter, tea.KeyUp, tea.KeyEscape)
	if m.prefs.FooterRows != 2 || form().Open() {
		t.Fatal("esc in the list of values took one")
	}
	pressKeys(m, tea.KeyEnter, tea.KeyUp, tea.KeyEnter)
	view := ansi.Strip(m.view)
	if m.prefs.FooterRows != 1 || !strings.Contains(view, "footer: one line") || !strings.Contains(view, "Each change applies at once") {
		t.Fatalf("footer rows %d:\n%s", m.prefs.FooterRows, view)
	}
	form().Focus(uiprefs.FieldStart)
	pressKeys(m, tea.KeyEnter, tea.KeyDown, tea.KeyEnter)
	if m.prefs.Start != "frame" {
		t.Fatalf("start view %q", m.prefs.Start)
	}
	pressKeys(m, tea.KeyEscape)
	if topOf(m) != "" || m.zone == tui.ZoneForm {
		t.Fatal("esc asks although every value applies")
	}
}

func TestSettingsPageKeepsItsPlaceOverALanguageSwitch(t *testing.T) {
	m, form := pageModel(t, uiprefs.KeyField(tui.ActionSave))
	pressKeys(m, tea.KeyEnter, tea.KeyF9) // refused
	was := form()
	form().Focus(uiprefs.FieldLanguage)
	pressKeys(m, tea.KeyEnter, tea.KeyDown, tea.KeyEnter)
	if m.prefs.Language != uiprefs.LanguageGerman || form() != was || form().Focused() != uiprefs.FieldLanguage {
		t.Fatalf("language %s, focus %s", m.prefs.Language, form().Focused())
	}
	if view := ansi.Strip(m.view); !strings.Contains(view, "Sprache") || !strings.Contains(view, "Jede Änderung gilt sofort") {
		t.Fatalf("no German page:\n%s", view)
	}
	if got := form().Values()[uiprefs.KeyField(tui.ActionSave)].Text; got != "f9" || len(m.prefs.Keys) != 0 {
		t.Fatalf("the refused key is %q, bound %v", got, m.prefs.Keys)
	}
}

func TestSettingsPageFollowsASwitchButKeepsARefusedInput(t *testing.T) {
	m, form := pageModel(t, uiprefs.KeyField(tui.ActionSave))
	pressKeys(m, tea.KeyEnter, tea.KeyF9)
	m.run(actTheme, "")
	m.refresh()
	values := form().Values()
	if values[uiprefs.FieldTheme].Choice != "demo-dark" || values[uiprefs.KeyField(tui.ActionSave)].Text != "f9" {
		t.Fatalf("the page shows %+v after the switch", values)
	}
}

func TestSettingsPageRefusesATakenKeyAndBindsAFreeOne(t *testing.T) {
	m, form := pageModel(t, uiprefs.KeyField(tui.ActionSave))
	pressKeys(m, tea.KeyEnter, tea.KeyF9)
	view := ansi.Strip(m.view)
	if len(m.prefs.Keys) != 0 || m.keys.Label(tui.ActionSave) != "ctrl+s" || !strings.Contains(view, "f9 belongs to “help”") || !strings.Contains(view, "still in force: ctrl+s") {
		t.Fatalf("keys %v:\n%s", m.prefs.Keys, view)
	}
	pressKeys(m, tea.KeyEnter, tea.KeyF6+10) // f16 is free
	view = ansi.Strip(m.view)
	if m.prefs.Keys[tui.ActionSave] != "f16" || m.keys.Label(tui.ActionSave) != "F16" || form().Focused() != uiprefs.KeyField(tui.ActionSave) ||
		strings.Contains(view, "belongs to") || strings.Contains(view, "in force") {
		t.Fatalf("keys %v, label %s:\n%s", m.prefs.Keys, m.keys.Label(tui.ActionSave), view)
	}
}

func TestSettingsPageByClick(t *testing.T) {
	m, form := pageModel(t, uiprefs.FieldTheme)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 60}) // every field on screen
	m.refresh()
	open := func(id tui.FieldID) func(tui.MouseResult) bool {
		return func(r tui.MouseResult) bool { return r.Zone == tui.ZoneForm && strings.HasSuffix(r.Item, string(id)) }
	}
	if !clickWhere(m, open(uiprefs.FieldFooter)) || !form().Open() {
		t.Fatal("a click does not open the values")
	}
	m.refresh()
	if !clickWhere(m, func(r tui.MouseResult) bool {
		return strings.Contains(r.Item, string(uiprefs.FieldFooter)+"\x00") && strings.HasSuffix(r.Item, "1")
	}) || m.prefs.FooterRows != 1 {
		t.Fatalf("a click on the value left %d footer lines", m.prefs.FooterRows)
	}
	if clickWhere(m, func(r tui.MouseResult) bool { return r.Action == tui.ActionSave }) {
		t.Fatal("something saves on the page")
	}
}

func TestSettingsPageGolden(t *testing.T) {
	for _, language := range []string{uiprefs.LanguageEnglish, uiprefs.LanguageGerman} {
		m, _ := pageModel(t, uiprefs.FieldTheme)
		m.setLanguage(language)
		for _, look := range []struct {
			look tui.FieldLook
			name string
		}{{tui.FieldsFlat, "flat."}, {tui.FieldsFramed, ""}} {
			m.setLook(look.look)
			m.toast = tui.Toast{}
			m.refresh()
			checkGolden(t, "settings.page."+look.name+language+".golden", m)
		}
	}
}
