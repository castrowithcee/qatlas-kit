package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// scrollBar finds the scroll bar on the screen: its column, its first row and what it shows from there down.
func scrollBar(t *testing.T, m *model) (x, y int, bar string) {
	t.Helper()
	for i, line := range strings.Split(m.view, "\n") {
		at := strings.IndexAny(line, "▐▕")
		if at < 0 {
			continue
		}
		if bar == "" {
			x, y = len([]rune(line[:at])), i
		}
		bar += string([]rune(line[at:])[0])
	}
	if bar == "" {
		t.Fatalf("no scroll bar in\n%s", m.view)
	}
	return x, y, bar
}

// The bar of a part on the page and of a part in a window follow the pointer from the press to the release, beyond
// the bar too, and copy, open and answer nothing.
func TestAPartScrollsByItsBar(t *testing.T) {
	page := func(area tui.AreaID, tab tui.TabID) func(*testing.T) *model {
		return func(t *testing.T) *model {
			m := tabModel(t, area, tab)
			m.Update(tea.WindowSizeMsg{Width: 80, Height: 18})
			return m
		}
	}
	window := func(act tui.ActionID) func(*testing.T) *model {
		return func(t *testing.T) *model {
			m := testModel(t, "none")
			m.Update(tea.WindowSizeMsg{Width: 80, Height: 18})
			m.run(act, "")
			m.refresh()
			return m
		}
	}
	for name, open := range map[string]func(*testing.T) *model{
		"list": page("lists", "ticks"), "sections": page("lists", "folding"), "area": page("lists", "cards"), "form": page("forms", "long"), "settings": page("settings", "page"),
		"text": page("views", "text"), "editor": page("views", "editor"),
		"menu": window(actMenu), "help": window(actHelp), "action overview": window(tui.ActionActions), "command line": window(actCommands),
	} {
		m := open(t)
		x, y, bar := scrollBar(t, m)
		if !strings.HasPrefix(bar, "▐") || !strings.HasSuffix(bar, "▕") {
			t.Fatalf("%s: the bar starts as %q", name, bar)
		}
		windows := m.windows.Active()
		m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		m.Update(tea.MouseMotionMsg{X: 0, Y: 17, Button: tea.MouseLeft})
		if _, _, bar := scrollBar(t, m); !strings.HasPrefix(bar, "▕") || !strings.HasSuffix(bar, "▐") {
			t.Errorf("%s: at the end the bar is %q", name, bar)
		}
		_, cmd := m.Update(tea.MouseReleaseMsg{X: 0, Y: 17, Button: tea.MouseLeft})
		end := m.view
		m.Update(tea.MouseMotionMsg{X: 0, Y: 0, Button: tea.MouseLeft})
		if cmd != nil || m.view != end || m.windows.Active() != windows || m.toast.Text != "" && m.toast.Kind == tui.MessageResult {
			t.Errorf("%s: the drag did more than scroll:\n%s", name, m.view)
		}
	}
}
