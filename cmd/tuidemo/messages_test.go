package main

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// A failed run is still in the messages after its toast is gone, and leaves them once its cause does.
func TestFailureStaysInTheMessages(t *testing.T) {
	m := testModel(t, "unicode")
	now := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	m.now = func() time.Time { return now }
	if strings.Contains(ansi.Strip(m.view), "1 message") {
		t.Fatal("a mark without messages")
	}
	g := m.garden()
	e := g.find("fennel")
	e.state, e.ticks = stRunning, gardenTicks-1
	g.on = true
	g.tick(m, gardenTick{gen: g.gen})
	now = now.Add(tui.ToastDuration)
	m.tickToast()
	m.refresh()
	if view := ansi.Strip(m.view); !strings.Contains(view, "1 message") || strings.Contains(view, "Fennel failed") {
		t.Fatalf("after the toast:\n%s", view)
	}
	pressNamed(t, m, "N")
	if view := ansi.Strip(m.view); !strings.Contains(view, "Fennel failed") || !strings.Contains(view, "was not watered") {
		t.Fatalf("window:\n%s", view)
	}
	pressNamed(t, m, "enter")
	if m.windows.Active() || m.area != "overview" || m.tab() != "sample" {
		t.Errorf("enter did not lead to the sample list: %s/%s", m.area, m.tab())
	}
	m.inbox.Remove(runID("fennel"))
	m.refresh()
	if strings.Contains(ansi.Strip(m.view), "1 message") {
		t.Error("the mark stayed")
	}
}
