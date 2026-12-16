package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// footerRows is the number of lines the footer takes now: one, plus what the workspace loses against FooterRows 1.
func footerRows(m *model) int {
	spec := m.frameSpec()
	one := spec
	one.FooterRows = 1
	return 1 + m.frame.Workspace(one).Height - m.frame.Workspace(spec).Height
}

// The footer is one line by default; the command and the settings field switch it to up to two lines,
// which it takes at a narrow width only, and every hint of it stays a click target.
func TestFooterLinesByCommandAndSettings(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.Update(tea.WindowSizeMsg{Width: 70, Height: 30})
	m.refresh()
	if m.prefs.FooterRows != 1 || footerRows(m) != 1 {
		t.Fatalf("default: %d footer lines", footerRows(m))
	}
	m.run(actFooter, "")
	m.refresh()
	if m.prefs.FooterRows != 2 || footerRows(m) != 2 {
		t.Fatalf("the command: footer rows %d, %d lines", m.prefs.FooterRows, footerRows(m))
	}
	rows := strings.Split(ansi.Strip(strings.TrimRight(m.view, "\n")), "\n")
	if len(rows) != m.height || !strings.Contains(strings.Join(rows[len(rows)-2:], "\n"), "k actions") {
		t.Errorf("the keys hint is not in the footer:\n%s", m.view)
	}
	for _, a := range []tui.ActionID{actHelp, actCommands, actInfo, actQuit, tui.ActionActions} {
		if !clickable(m, a) {
			t.Errorf("no click target runs %s", a)
		}
	}
	m.Update(tea.WindowSizeMsg{Width: 300, Height: 30})
	m.refresh()
	if footerRows(m) != 1 {
		t.Errorf("a wide screen takes %d footer lines", footerRows(m))
	}
	m.Update(tea.WindowSizeMsg{Width: 70, Height: 30})
	m.run(actFooter, "")
	if m.prefs.FooterRows != 1 {
		t.Errorf("the command left %d", m.prefs.FooterRows)
	}
	m.openArea("settings")
	m.refresh()
	b := m.blocks[blockKey{"settings", "look"}].(*formBlock)
	if err := b.form.SetValue(uiprefs.FieldFooter, tui.FormValue{Choice: "2"}); err != nil {
		t.Fatal(err)
	}
	b.after(m, b)
	m.refresh()
	if m.prefs.FooterRows != 2 || footerRows(m) != 2 {
		t.Errorf("the settings field: %d, %d lines", m.prefs.FooterRows, footerRows(m))
	}
	if !strings.Contains(ansi.Strip(m.view), "footer") {
		t.Errorf("no footer field in the settings:\n%s", m.view)
	}
}

func TestFooterTwoLinesGolden(t *testing.T) {
	for _, tt := range []struct{ name, language string }{{"en", uiprefs.LanguageEnglish}, {"de", uiprefs.LanguageGerman}} {
		t.Run(tt.name, func(t *testing.T) {
			m := testModel(t, uiprefs.IconsNone)
			m.setLanguage(tt.language)
			m.setFooterRows(2)
			m.Update(tea.WindowSizeMsg{Width: 70, Height: 24})
			m.refresh()
			checkGolden(t, "footer.two."+tt.name+".golden", m)
		})
	}
}
