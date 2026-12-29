package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

func TestNoticesTabFoldsAndTheButtonRemovesTheWarning(t *testing.T) {
	for _, byKey := range []bool{true, false} {
		m := testModel(t, uiprefs.IconsNone)
		m.openArea("lists")
		m.tabs["lists"] = "notices"
		m.zone = tui.ZoneRows
		m.Update(tea.WindowSizeMsg{Width: 60, Height: 40})
		b := m.live().(*noticesBlock)
		if !b.notices[b.cursor].Foldable() {
			t.Error("a notice that does not fold is marked")
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if b.notices[b.cursor].Open() {
			t.Error("enter did not fold the marked notice")
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if byKey {
			m.Update(tea.KeyPressMsg{Code: 't', Text: "t"})
		} else {
			for y, line := range strings.Split(ansi.Strip(m.view), "\n") {
				// The button in the card, below the action bar that names the action too.
				if at := strings.Index(line, "[ Refill the tank"); at >= 0 && y >= m.frame.Workspace(m.styles, m.frameSpec()).Y {
					m.Update(tea.MouseClickMsg{X: len([]rune(line[:at])) + 2, Y: y, Button: tea.MouseLeft})
					break
				}
			}
		}
		if len(b.notices) != 3 || b.tank != nil || strings.Contains(ansi.Strip(m.view), "tank is low") {
			t.Errorf("by key %v: the warning stays:\n%s", byKey, ansi.Strip(m.view))
		}
	}
}
