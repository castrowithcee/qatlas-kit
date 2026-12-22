package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// forgetClick parts the next click from the last one, as the clock of the model stands still.
func forgetClick(m *model) {
	*m.clicks = tui.Clicks{Now: m.clicks.Now, NoRightClick: m.clicks.NoRightClick}
}

// clickForCmd clicks the first cell that carries action and returns the command the click leaves.
func clickForCmd(m *model, action tui.ActionID) (tea.Cmd, bool) {
	forgetClick(m)
	for y := range m.height {
		for x := range m.width {
			if m.mouse.Hit(x, y).Action == action {
				_, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
				return cmd, true
			}
		}
	}
	return nil, false
}

func TestWorkStartsByKeyCommandAndButtonAndTicksRaiseTheStep(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	if m.working || strings.Contains(m.view, "working") {
		t.Fatal("work runs at the start")
	}
	if cmd := m.run(actWork, "s"); cmd == nil || !m.working {
		t.Fatal("the key did not start the work with a tick")
	}
	m.toasting = true // a tick of the toast is on its way, so every command here is one of the work
	m.refresh()
	if !strings.Contains(m.view, "working") {
		t.Fatalf("no busy mark after the start:\n%s", m.view)
	}
	for want := 1; want <= 3; want++ {
		if _, cmd := m.Update(workTick{m.gen}); cmd == nil || m.spinStep != want {
			t.Fatalf("tick %d: step %d, next tick %v", want, m.spinStep, cmd != nil)
		}
	}
	if m.run(actWork, "s") != nil {
		t.Error("a start of running work started a second tick")
	}

	m = testModel(t, uiprefs.IconsNone)
	m.openArea("frame")
	m.tabs["frame"] = "work"
	m.refresh()
	if cmd, ok := clickForCmd(m, actWork); !ok || cmd == nil || !m.working {
		t.Fatal("the button did not start the work")
	}

	m = testModel(t, uiprefs.IconsNone)
	m.run(actCommands, "")
	for _, c := range "work" {
		m.Update(tea.KeyPressMsg{Code: c, Text: string(c)})
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !m.working {
		t.Fatal("the command did not start the work")
	}
}

func TestClickOnTheBusyMarkStopsTheWorkAndItsTick(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.run(actWork, "s")
	m.toasting = true
	m.refresh()
	cmd, ok := clickForCmd(m, actWorkStop)
	if !ok {
		t.Fatal("the busy mark is no click target")
	}
	if m.working || cmd != nil {
		t.Fatalf("the click left work %v and a tick %v", m.working, cmd != nil)
	}
	m.refresh()
	if strings.Contains(m.view, "working") {
		t.Error("the mark stays after the stop")
	}
	if _, cmd := m.Update(workTick{m.gen}); cmd != nil || m.spinStep != 0 {
		t.Error("a late tick moved a stopped run")
	}
}

func TestTickOfAnEarlierRunIsIgnored(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.run(actWork, "s")
	old := m.gen
	m.toasting = true
	m.run(actWorkStop, "S")
	m.run(actWork, "s")
	if _, cmd := m.Update(workTick{old}); cmd != nil || m.spinStep != 0 {
		t.Error("a tick of the earlier run went on")
	}
}

func TestIdleWorkbenchHasNoTick(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	if m.Init() != nil {
		t.Error("the program starts a tick before any work")
	}
	if _, cmd := m.Update(workTick{m.gen}); cmd != nil {
		t.Error("an idle tick asks for the next")
	}
}
