package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// A click on the entry and the command both switch the reminders, and the word tells the state.
func TestStatusBarEntrySwitchesTheReminders(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.Update(tea.WindowSizeMsg{Width: 130, Height: 30})
	bar := func() string {
		lines := strings.Split(ansi.Strip(m.view), "\n")
		return lines[len(lines)-1]
	}
	for _, want := range []string{"Reminders on", "Greenhouse 21°"} {
		if !strings.Contains(bar(), want) {
			t.Fatalf("the bar misses %q: %q", want, bar())
		}
	}
	if !clickable(m, actReminders) {
		t.Fatalf("no click target: %q", bar())
	}
	m.run(actReminders, "")
	m.refresh()
	if !m.quiet || !strings.Contains(bar(), "Reminders off") {
		t.Fatalf("quiet %v: %q", m.quiet, bar())
	}
}
