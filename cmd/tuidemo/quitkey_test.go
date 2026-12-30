package main

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

func TestCtrlCDoesNothingWhileTypingAndEscLeadsOut(t *testing.T) {
	ctrlC := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	page := func(area, tab string, zone tui.FocusZone, keys ...string) func(*model) {
		return func(m *model) {
			m.openArea(tui.AreaID(area))
			m.tabs[tui.AreaID(area)] = tui.TabID(tab)
			m.zone = zone
			m.refresh()
			for _, k := range keys {
				m.Update(tea.KeyPressMsg{Code: rune(k[0]), Text: k})
			}
		}
	}
	for name, open := range map[string]func(*model){
		"editor":          page("views", "editor", tui.ZoneRows),
		"formatted":       page("views", "formatted", tui.ZoneRows),
		"markdown search": page("views", "markdown", tui.ZoneRows, "/"),
		"chat":            page("views", "chat", tui.ZoneForm),
		"log search":      page("views", "log", tui.ZoneRows, "/"),
		"text search":     page("views", "text", tui.ZoneRows, "/"),
		"list filter":     page("lists", "filter", tui.ZoneRows, "/"),
		"form":            page("forms", "fields", tui.ZoneForm),
		"help search":     func(m *model) { m.openHelp(); m.Update(tea.KeyPressMsg{Code: '/', Text: "/"}) },
		"overview":        func(m *model) { m.openActionOverview(false) },
	} {
		m := testModel(t, uiprefs.IconsNone)
		m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
		open(m)
		m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
		if isQuit(m.handle(ctrlC)) {
			t.Errorf("%s: ctrl+c quit while typing", name)
			continue
		}
		quit := false
		for range 3 {
			m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
			if topOf(m) == string(tui.TextLeaveTitle) {
				m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
			}
			if quit = isQuit(m.handle(ctrlC)); quit {
				break
			}
		}
		if !quit {
			t.Errorf("%s: ctrl+c does not quit after esc", name)
		}
	}
}

func TestCtrlCCopiesAMouseSelection(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("views"), "Sample configuration")
	clickOn(t, term, "Editor", "line 1, column 1")
	x, y := find(t, term, "port: 8443")
	act(t, term, drag(x, y, x+4, y), "line 4, column 7")
	for i := range 2 {
		send(t, term, "\x03")
		waitClipboard(t, term, i)
	}
	// The editor kept its own selection, and ctrl+v puts what ctrl+x took back.
	act(t, term, "\x18", "  : 8443")
	act(t, term, "\x16", "port: 8443")
}
