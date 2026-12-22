package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

func TestFoldingTabFoldsByKeyClickAndButton(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.openArea("lists")
	m.tabs["lists"] = "folding"
	m.zone = tui.ZoneRows
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 30})
	page := m.live().(*foldingBlock).page
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if page.IsOpen("v1.5.0") {
		t.Error("enter did not close the first release")
	}
	m.Update(tea.KeyPressMsg{Code: '+', Text: "+"})
	if !page.IsOpen("v1.3.0") {
		t.Error("+ did not expand all")
	}
	m.Update(tea.KeyPressMsg{Code: '-', Text: "-"})
	if page.IsOpen("v1.5.0") || page.IsOpen("packages") || !page.IsOpen("about") {
		t.Error("- did not collapse all but the fixed one")
	}
	for y, line := range strings.Split(ansi.Strip(m.view), "\n") {
		if at := strings.Index(line, "v1.4.0"); at >= 0 {
			m.Update(tea.MouseClickMsg{X: len([]rune(line[:at])), Y: y, Button: tea.MouseLeft})
		}
	}
	if !page.IsOpen("v1.4.0") {
		t.Error("a click on a title did not open it")
	}
}
