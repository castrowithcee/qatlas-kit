package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

func TestViewsEditorByKeyAndClick(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("views"), "Sample configuration")
	clickOn(t, term, "Editor", "line 1, column 1")
	// A click on the text gives the editor the focus, so letters are text and no switches.
	x, y := find(t, term, "server:")
	act(t, term, click(x+6, y), "line 2, column 7")
	act(t, term, "tq", "servertq:")
	expect(t, term, "modified")
	act(t, term, "\x1bz", "server:") // alt+z
	gone(t, term, "modified")
	act(t, term, "\t", "server  :")
	act(t, term, "\x1a", "server:") // ctrl+z
	// A drag selects, and the key of copying hands the text to the clipboard, not the release.
	x, y = find(t, term, "port: 8443")
	act(t, term, drag(x, y, x+4, y), "line 4, column 7")
	if got := clipboard(t, term.Output()); len(got) != 0 {
		t.Fatalf("the drag copied %q", got)
	}
	send(t, term, "\x1bc")
	waitClipboard(t, term, 0)
	if got := clipboard(t, term.Output()); len(got) != 1 || got[0] != "port" {
		t.Errorf("copied %q", got)
	}
	act(t, term, "\x18", "  : 8443") // ctrl+x
	waitClipboard(t, term, 1)
	act(t, term, keyCtrlS, "Saved in memory")
	gone(t, term, "modified")
	clickOnly(t, term, "Saved in memory") // the toast covers the buttons until it is closed
	gone(t, term, "Saved in memory")
	act(t, term, "\x1b[200~gate\x1b[201~", "gate: 8443")
	clickOn(t, term, "  ctrl+z", "  : 8443")
	clickOn(t, term, " ›", "wrap lines off") // the buttons that do not fit
	act(t, term, "\x1bw", "wrap lines on")
	clickOn(t, term, "wrap lines on", "wrap lines off")
	act(t, term, "\x1b", "q quit") // esc leads to the sub-tab line, where letters are keys again
}

func TestViewsEditorSearchesAndReplaces(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("views"), "Sample configuration")
	clickOn(t, term, "Editor", "line 1, column 1")
	clickOn(t, term, "server:", "line 2")
	act(t, term, "\x1bs", "replace") // alt+s
	act(t, term, "192.0", "3 matches")
	act(t, term, "\r", "match 1/3")
	clickOn(t, term, "alt+g next match", "match 2/3")
	clickOn(t, term, "alt+u previous match", "match 1/3")
	act(t, term, "\t198.51", "198.51")
	act(t, term, "\r", "address: 198.51.2.10")
	expect(t, term, "match 1/2")
	clickOn(t, term, "alt+y replace all", "2 replaced")
	expect(t, term, "address: 198.51.2.12")
	act(t, term, "\x1bz", "address: 192.0.2.12") // one undo takes both back; ctrl+z is the field's here
	expect(t, term, "match 1/2")
	send(t, term, "\x1b")
	gone(t, term, "match 1/2")
	act(t, term, "\x1b", "q quit") // the second esc leads out
}

func TestViewsEditorColoursSavesAndKeepsTheSavedText(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.openArea("views")
	m.tabs["views"], m.zone = "editor", tui.ZoneRows
	e := m.editor().editor
	cmd := e.Recolor()
	if cmd != nil {
		t.Fatal("the start of the program did not ask for the colours")
	}
	m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	m.setLanguage(uiprefs.LanguageGerman)
	if text, _ := m.editor().editor.Snapshot(); text != sampleConfig {
		t.Error("a switch of the language kept a text that was not saved")
	}
	m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	m.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if m.editor().editor.Modified() || m.toast.Text == "" || !strings.Contains(m.toast.Text, "gesichert") {
		t.Errorf("not saved: %+v", m.toast)
	}
	m.setLanguage(uiprefs.LanguageEnglish)
	if text, _ := m.editor().editor.Snapshot(); text != "x"+sampleConfig {
		t.Error("the saved text is lost")
	}
}
