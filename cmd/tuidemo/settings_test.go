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

// onSettingsPage is the settings as a page on section, the first where empty, with the focus in them.
func onSettingsPage(section tui.SectionID) func(*model) {
	return func(m *model) {
		m.settingsPage = true
		m.openArea(settingsArea)
		if section != "" {
			m.settingsView.Show(section)
		}
		m.zone = tui.ZoneForm
	}
}

// focusSetting brings the focus to the field id, in the window or on the page.
func focusSetting(t *testing.T, m *model, id tui.FieldID) {
	t.Helper()
	sections, err := m.settingSections()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sections {
		if slices.ContainsFunc(s.Fields, func(f tui.FormField) bool { return f.ID == id }) {
			m.goSettings(s.ID)
			m.refresh()
			for i := 0; i < 60 && m.settingsView.Focused() != id; i++ {
				pressKeys(m, tea.KeyDown)
			}
		}
	}
	if m.settingsView.Focused() != id {
		t.Fatalf("no field %s: %s\n%s", id, m.settingsView.Focused(), m.view)
	}
}

// pageModel is the model on the page of the settings with the focus on the field id.
func pageModel(t *testing.T, id tui.FieldID) *model {
	t.Helper()
	m := testModel(t, uiprefs.IconsNone)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 51})
	m.settingsPage = true
	focusSetting(t, m, id)
	return m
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

// takeSetting takes a value from the list of a field of the settings.
func takeSetting(t *testing.T, m *model, id tui.FieldID, value tui.ChoiceID) {
	t.Helper()
	focusSetting(t, m, id)
	fields, err := m.settingFields()
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(fields, func(f tui.FormField) bool { return f.ID == id })
	place := func(id tui.ChoiceID) int {
		return slices.IndexFunc(fields[at].Choices, func(c tui.Choice) bool { return c.ID == id })
	}
	steps, move := place(value)-place(m.settingsView.Values()[id].Choice), rune(tea.KeyDown)
	if steps < 0 {
		steps, move = -steps, tea.KeyUp
	}
	pressKeys(m, tea.KeyEnter)
	for range steps {
		pressKeys(m, move)
	}
	pressKeys(m, tea.KeyEnter)
	if m.settingsView.Unfolded() {
		pressKeys(m, tea.KeyEscape)
	}
	if got := m.settingsView.Values()[id].Choice; got != value {
		t.Fatalf("%s holds %s, want %s", id, got, value)
	}
}

func TestSettingsPageAppliesAtOnce(t *testing.T) {
	m := pageModel(t, uiprefs.FieldFooter)
	pressKeys(m, tea.KeyEnter, tea.KeyUp, tea.KeyEscape)
	if m.prefs.FooterRows != 2 || m.settingsView.Unfolded() {
		t.Fatal("esc in the list of values took one")
	}
	pressKeys(m, tea.KeyEnter, tea.KeyUp, tea.KeyEnter)
	if view := ansi.Strip(m.view); m.prefs.FooterRows != 1 || !strings.Contains(view, "footer: one line") {
		t.Fatalf("footer rows %d:\n%s", m.prefs.FooterRows, view)
	}
	takeSetting(t, m, uiprefs.FieldStart, "frame")
	if m.prefs.Start != "frame" {
		t.Fatalf("start view %q", m.prefs.Start)
	}
	pressKeys(m, tea.KeyEscape)
	if topOf(m) != "" || m.zone == tui.ZoneForm {
		t.Fatal("esc asks although every value applies")
	}
}

func TestSettingsKeepTheirPlaceOverALanguageSwitch(t *testing.T) {
	for _, page := range []bool{false, true} {
		m := testModel(t, uiprefs.IconsNone)
		m.Update(tea.WindowSizeMsg{Width: 100, Height: 51})
		m.settingsPage = page
		takeSetting(t, m, uiprefs.FieldLanguage, "deutsch")
		if m.prefs.Language != uiprefs.LanguageGerman || m.settingsView.Focused() != uiprefs.FieldLanguage || m.windows.Active() == page {
			t.Fatalf("page %v: language %s, focus %s", page, m.prefs.Language, m.settingsView.Focused())
		}
		if view := ansi.Strip(m.view); !strings.Contains(view, "Sprache") {
			t.Fatalf("page %v: no German settings:\n%s", page, view)
		}
	}
}

func TestSettingsFollowASwitchButKeepARefusedInput(t *testing.T) {
	m := pageModel(t, uiprefs.KeyField(tui.ActionSave))
	pressKeys(m, tea.KeyEnter, tea.KeyF9)
	m.run(actTheme, "")
	m.refresh()
	values := m.settingsView.Values()
	if values[uiprefs.FieldTheme].Choice != "demo-dark" || values[uiprefs.KeyField(tui.ActionSave)].Text != "f9" {
		t.Fatalf("the page shows %+v after the switch", values)
	}
}

func TestSettingsRefuseATakenKeyAndBindAFreeOne(t *testing.T) {
	m := pageModel(t, uiprefs.KeyField(tui.ActionSave))
	pressKeys(m, tea.KeyEnter, tea.KeyF9)
	view := ansi.Strip(m.view)
	if len(m.prefs.Keys) != 0 || m.keys.Label(tui.ActionSave) != "ctrl+s" || !strings.Contains(view, "f9 belongs to “help”") || !strings.Contains(view, "still in force: ctrl+s") {
		t.Fatalf("keys %v:\n%s", m.prefs.Keys, view)
	}
	pressKeys(m, tea.KeyEnter, tea.KeyF6+10) // f16 is free
	view = ansi.Strip(m.view)
	if m.prefs.Keys[tui.ActionSave] != "f16" || m.keys.Label(tui.ActionSave) != "F16" || m.settingsView.Focused() != uiprefs.KeyField(tui.ActionSave) ||
		strings.Contains(view, "belongs to") || strings.Contains(view, "in force") {
		t.Fatalf("keys %v, label %s:\n%s", m.prefs.Keys, m.keys.Label(tui.ActionSave), view)
	}
}

func TestSettingsSwitchBetweenWindowAndPage(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	m.openArea("frame")
	m.tabs["frame"] = "mouse"
	m.refresh()
	takeSetting(t, m, fieldForm, "page")
	if !m.settingsPage || m.windows.Active() || m.area != settingsArea || m.settingsView.Section() != uiprefs.SectionLook {
		t.Fatalf("page: area %s, section %s, window %v\n%s", m.area, m.settingsView.Section(), m.windows.Active(), m.view)
	}
	takeSetting(t, m, fieldForm, "window")
	if m.settingsPage || !m.windows.Active() || m.area != "frame" || m.tab() != "mouse" {
		t.Fatalf("window: area %s/%s, window %v", m.area, m.tab(), m.windows.Active())
	}
}

func TestClosingTheSettingsWindowLeavesThePage(t *testing.T) {
	for _, width := range []int{45, 80, 100, 200} {
		for _, height := range []int{minHeight, 40} {
			m := testModel(t, uiprefs.IconsNone)
			m.Update(tea.WindowSizeMsg{Width: width, Height: height})
			m.openArea("frame")
			m.tabs["frame"], m.zone = "mouse", tui.ZoneRows
			m.refresh()
			was, zone := m.view, m.zone
			m.run(actGoKeys, "")
			m.refresh()
			if !m.windows.Active() || m.settingsView.Section() != uiprefs.SectionKeys || m.area != "frame" {
				t.Fatalf("%dx%d: not open on the keys:\n%s", width, height, m.view)
			}
			pressKeys(m, tea.KeyEscape)
			m.toast = tui.Toast{}
			m.refresh()
			if m.windows.Active() || m.view != was || m.zone != zone {
				t.Errorf("%dx%d: the page is not as before:\n%s", width, height, m.view)
			}
		}
	}
}

func TestDirectTargetsLeadToTheirSection(t *testing.T) {
	for _, page := range []bool{false, true} {
		m := testModel(t, uiprefs.IconsNone)
		m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
		m.settingsPage = page
		m.refresh()
		for _, g := range goSettings {
			i := slices.IndexFunc(commands(m.groups, m.text), func(c tui.Command) bool { return c.Name == g.command })
			if i < 0 {
				t.Fatalf("no command %q", g.command)
			}
			m.command(commands(m.groups, m.text)[i])
			m.refresh()
			if m.settingsView.Section() != g.section || m.windows.Active() == page {
				t.Errorf("page %v: %s leads to %s, window %v", page, g.command, m.settingsView.Section(), m.windows.Active())
			}
		}
		if !page {
			pressKeys(m, tea.KeyEscape)
		}
		// The overview finds them by their names.
		m.run(tui.ActionActions, "")
		for _, r := range "keys" {
			pressKeys(m, r)
		}
		if view := ansi.Strip(m.view); !strings.Contains(view, "Settings › Keys") {
			t.Fatalf("page %v: the overview does not name the target:\n%s", page, view)
		}
		pressKeys(m, tea.KeyEnter)
		m.refresh()
		if m.settingsView.Section() != uiprefs.SectionKeys || m.windows.Active() == page {
			t.Errorf("page %v: the overview leads to %s:\n%s", page, m.settingsView.Section(), m.view)
		}
	}
}

// The entry stands in reach at every width, apart from the areas, and both forms show the same sections; the narrow
// screen reaches every one of them.
func TestSettingsInEveryWidthAndForm(t *testing.T) {
	for _, profile := range []tui.ColorProfile{tui.ProfileNone, tui.ProfileTrueColor} {
		for _, width := range []int{45, 80, 100, 200} {
			for _, page := range []bool{false, true} {
				m := testModel(t, uiprefs.IconsNone)
				m.profile = profile
				m.restyle()
				m.Update(tea.WindowSizeMsg{Width: width, Height: 30})
				m.settingsPage = page
				m.refresh()
				if !page && !clickWhere(m, func(r tui.MouseResult) bool { return r.Area == settingsArea }) {
					t.Fatalf("%d: no entry in the tab line:\n%s", width, m.view)
				}
				if page {
					m.openArea(settingsArea)
					m.zone = tui.ZoneForm
					m.refresh()
				}
				seen := map[tui.SectionID]bool{m.settingsView.Section(): true}
				for range goSettings {
					pressKeys(m, tea.KeyPgDown)
					seen[m.settingsView.Section()] = true
				}
				if len(seen) != len(goSettings) {
					t.Errorf("%d, page %v: reached %v:\n%s", width, page, seen, m.view)
				}
			}
		}
	}
}

func TestSharedSettingsWaitForSaveAndAskBeforeLeaving(t *testing.T) {
	for _, page := range []bool{false, true} {
		m := testModel(t, uiprefs.IconsNone)
		m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
		m.settingsPage = page
		change := func() {
			m.goSettings(sectionShared)
			m.refresh()
			pressKeys(m, tea.KeyDown, tea.KeyEnter, tea.KeyDown, tea.KeyEnter)
		}
		change()
		if !m.settingsView.Changed() {
			t.Fatalf("page %v: nothing waits:\n%s", page, m.view)
		}
		m.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
		if m.settingsView.Changed() {
			t.Fatalf("page %v: ctrl+s saved nothing:\n%s", page, m.view)
		}
		change()
		if page {
			m.openArea("overview")
		} else {
			pressKeys(m, tea.KeyEscape)
		}
		m.refresh()
		if !m.settingsView.Changed() || topOf(m) == "" {
			t.Fatalf("page %v: leaving does not ask:\n%s", page, m.view)
		}
	}
}

func TestSettingsPageByClick(t *testing.T) {
	m := pageModel(t, uiprefs.FieldTheme)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 60}) // every field on screen
	m.refresh()
	open := func(id tui.FieldID) func(tui.MouseResult) bool {
		return func(r tui.MouseResult) bool { return r.Zone == tui.ZoneForm && strings.HasSuffix(r.Item, string(id)) }
	}
	if !clickWhere(m, open(uiprefs.FieldFooter)) || !m.settingsView.Unfolded() {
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
		m := pageModel(t, uiprefs.FieldTheme)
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
