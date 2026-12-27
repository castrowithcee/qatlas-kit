package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// The demo has no footer text, so its pages have no footer; the command and the settings field still set how many
// lines a footer may take, and every common action stays a button at a narrow width.
func TestFooterSettingByCommandAndSettings(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.Update(tea.WindowSizeMsg{Width: 70, Height: 30})
	m.refresh()
	for _, a := range []tui.ActionID{actHelp, actCommands, actInfo, actQuit, tui.ActionActions} {
		if !clickable(m, a) {
			t.Errorf("no click target runs %s", a)
		}
	}
	if m.prefs.FooterRows != 2 || m.frameSpec().FooterRows != 2 {
		t.Fatalf("default: footer rows %d, frame %d", m.prefs.FooterRows, m.frameSpec().FooterRows)
	}
	m.run(actFooter, "")
	if m.prefs.FooterRows != 1 || m.frameSpec().FooterRows != 1 {
		t.Errorf("the command: footer rows %d, frame %d", m.prefs.FooterRows, m.frameSpec().FooterRows)
	}
	m.run(actFooter, "")
	m.openArea("settings")
	m.refresh()
	takeSetting(t, m, "look", uiprefs.FieldFooter, "1")
	m.refresh()
	if m.prefs.FooterRows != 1 || m.frameSpec().FooterRows != 1 {
		t.Errorf("the settings field: %d, frame %d", m.prefs.FooterRows, m.frameSpec().FooterRows)
	}
	if !strings.Contains(ansi.Strip(m.view), "footer") {
		t.Errorf("no footer field in the settings:\n%s", m.view)
	}
}

func TestNarrowScreenGolden(t *testing.T) {
	for _, tt := range []struct{ name, language string }{{"en", uiprefs.LanguageEnglish}, {"de", uiprefs.LanguageGerman}} {
		t.Run(tt.name, func(t *testing.T) {
			m := testModel(t, uiprefs.IconsNone)
			_ = m.keys.SetLook(tui.FieldsFramed) // the goldens keep the framed look
			m.setLanguage(tt.language)
			m.Update(tea.WindowSizeMsg{Width: 70, Height: 24})
			m.refresh()
			checkGolden(t, "bar.narrow."+tt.name+".golden", m)
		})
	}
}
