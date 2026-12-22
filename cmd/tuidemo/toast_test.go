package main

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// The tick runs only while a toast stands, and the toast is gone after its duration.
func TestToastTickRunsWhileAToastStands(t *testing.T) {
	m := testModel(t, uiprefs.IconsUnicode)
	at := sampleToday()
	m.now = func() time.Time { return at }
	if m.toastCmd() != nil {
		t.Fatal("a tick without a toast")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m.say(tui.MessageResult, "Watered")
	if m.toastCmd() == nil || m.toastCmd() != nil {
		t.Fatal("a toast wants one tick at a time")
	}
	m.Update(toastTick{})
	if !m.toasting || !strings.Contains(m.view, "Watered") {
		t.Fatal("the tick ended while the toast stands")
	}
	at = at.Add(tui.ToastDuration)
	m.Update(toastTick{})
	if m.toasting || m.toast != (tui.Toast{}) || strings.Contains(m.view, "Watered") {
		t.Fatalf("after its duration: ticking %v, %+v", m.toasting, m.toast)
	}
}

// A click on the toast closes it and does nothing else.
func TestToastClickClosesOnly(t *testing.T) {
	m := testModel(t, uiprefs.IconsUnicode)
	m.say(tui.MessageResult, "Watered")
	m.refresh()
	for y := range m.height {
		for x := range m.width {
			if m.mouse.Handle(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}).Item != tui.ItemToast {
				continue
			}
			before := m.hit
			m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
			if m.toast != (tui.Toast{}) || m.hit != before || strings.Contains(m.view, "Watered") {
				t.Fatalf("after the click: %+v, hit %q", m.toast, m.hit)
			}
			return
		}
	}
	t.Fatal("the toast has no target")
}
