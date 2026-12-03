package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

func panelsModel(t *testing.T, width, height int) *model {
	m := testModel(t, uiprefs.IconsNone)
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	m.openArea("frame")
	m.tabs["frame"] = "panels"
	m.refresh()
	return m
}

func TestPanelsTabShowsBothLooksWithTheKeyMarks(t *testing.T) {
	for _, size := range [][2]int{{100, 40}, {50, 60}} {
		m := panelsModel(t, size[0], size[1])
		for _, want := range []string{"Quiet frame", "Tinted frame", "[D] Beds", "[E] Watering", "[G] Notes"} {
			if !strings.Contains(m.view, want) {
				t.Errorf("%v: no %q on the screen:\n%s", size, want, m.view)
			}
		}
	}
}

func TestPanelFocusMovesByKeyAndClickInBothColumns(t *testing.T) {
	m := panelsModel(t, 100, 40)
	if m.panel != 0 {
		t.Fatalf("starts at panel %d", m.panel)
	}
	m.Update(tea.KeyPressMsg{Code: 'E', Text: "E"})
	if m.panel != 1 {
		t.Errorf("key E: panel %d", m.panel)
	}
	// Without colour the focused panel has the double frame, once per column.
	if n := strings.Count(m.view, "╔"); n != 2 {
		t.Errorf("%d focused frames, want one per look", n)
	}
	if !clickWhere(m, func(r tui.MouseResult) bool { return r.Action == actPanelC }) || m.panel != 2 {
		t.Errorf("a click on the third panel leaves panel %d", m.panel)
	}
	m.Update(tea.KeyPressMsg{Code: 'D', Text: "D"})
	if m.panel != 0 {
		t.Errorf("key D: panel %d", m.panel)
	}
}
