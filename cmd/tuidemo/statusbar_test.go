package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

func TestSettingsSwitchTheStatusBarAndBack(t *testing.T) {
	m := pageModel(t, uiprefs.FieldStatusBar)
	for _, c := range []struct {
		choice tui.ChoiceID
		want   bool
	}{{uiprefs.ChoiceOn, true}, {uiprefs.ChoiceOff, false}} {
		if problems := m.applySetting(uiprefs.FieldStatusBar, tui.FormValue{Choice: c.choice}); len(problems) > 0 {
			t.Fatal(problems)
		}
		m.refresh()
		if m.prefs.StatusBar != c.want || m.frameSpec().StatusBar != c.want || m.settingsView.Values()[uiprefs.FieldStatusBar].Choice != c.choice {
			t.Fatalf("choice %s: status bar %v", c.choice, m.prefs.StatusBar)
		}
	}
}

// At 45 columns every state, the messages and the note on a release show in the bar and take clicks, also beside the
// sidebar.
func TestStatusBarShowsStatesAtNarrowWidth(t *testing.T) {
	for _, nav := range []string{uiprefs.NavigationTabs, uiprefs.NavigationSidebar} {
		m := testModel(t, uiprefs.IconsNone)
		m.Update(tea.WindowSizeMsg{Width: 45, Height: minHeight})
		m.prefs.StatusBar, m.prefs.Navigation = true, nav
		m.newer, m.working = true, true
		if err := m.inbox.Put(tui.InboxEntry{ID: "lock", Kind: tui.MessageError, Title: "locked"}); err != nil {
			t.Fatal(err)
		}
		g := m.garden()
		g.find("fennel").state, g.find("mint").state = stFailed, stRunning
		m.refresh()
		lines := strings.Split(ansi.Strip(m.view), "\n")
		bar := lines[len(lines)-1]
		if !strings.Contains(bar, "→ v1.3.0") {
			t.Errorf("%s: the note is cut: %q", nav, bar)
		}
		if header := lines[0]; strings.Contains(header, "v1.") && strings.Contains(header, "→") {
			t.Errorf("%s: the note stays in the header: %q", nav, header)
		}
		for _, action := range []tui.ActionID{actWorkStop, actGardenRunning, actGardenFailed, tui.ActionInbox, tui.ActionUpdate} {
			found := false
			for x := range m.width {
				found = found || m.mouse.Hit(x, m.height-1).Action == action
			}
			if !found {
				t.Errorf("%s: %s is no click target in the bar %q", nav, action, bar)
			}
		}
	}
}
