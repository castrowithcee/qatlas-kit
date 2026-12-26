package main

import (
	"os"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

func TestHoverHighlightsEveryTargetAndNothingElse(t *testing.T) {
	prefs := uiprefs.Default(schema())
	root, err := newSampleRoot()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	m, err := newModel(prefs, tui.ProfileTrueColor, tui.CharsetUnicode, []string{}, root, sampleToday)
	if err != nil {
		t.Fatal(err)
	}
	m.tip.Off = true // a tooltip draws beside the target
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if m.View().MouseMode != tea.MouseModeAllMotion {
		t.Fatal("the terminal reports no motion without a button")
	}
	cells := func(view string) uv.ScreenBuffer {
		screen := uv.NewScreenBuffer(m.width, m.height)
		uv.NewStyledString(view).Draw(screen, screen.Bounds())
		return screen
	}
	seen := 0
	for _, g := range m.groups {
		for _, tab := range g.area.Tabs {
			m.openArea(g.area.ID)
			m.tabs[g.area.ID], m.zone = tab.ID, tui.ZoneTabs
			m.refresh()
			page := string(g.area.ID) + "/" + string(tab.ID)
			var results []tui.MouseResult
			where := map[tui.MouseResult][2]int{}
			for y := range m.height {
				for x := range m.width {
					res := m.mouse.Hit(x, y)
					if _, ok := where[res]; !ok && res.Handled {
						where[res] = [2]int{x, y}
						results = append(results, res)
					}
				}
			}
			before := cells(m.base)
			for _, res := range results {
				at := where[res]
				m.Update(tea.MouseMotionMsg{X: at[0], Y: at[1]})
				after := cells(m.view)
				changed := 0
				for y := range m.height {
					for x := range m.width {
						a, b := before.CellAt(x, y), after.CellAt(x, y)
						if a == nil || b == nil || a.Equal(b) {
							continue
						}
						changed++
						if a.Content != b.Content || m.mouse.Hit(x, y) != res {
							t.Fatalf("%s: the pointer at %v changes cell %d,%d of another target or its text", page, at, x, y)
						}
					}
				}
				element := res.Action != "" || res.Area != "" || res.Tab != "" || res.Section != "" || res.Item != ""
				if element != (changed > 0) {
					t.Errorf("%s: target %+v changes %d cells", page, res, changed)
				}
				if element {
					seen++
				}
				view := m.view
				m.Update(tea.MouseMotionMsg{X: at[0], Y: at[1]})
				if m.view != view {
					t.Errorf("%s: a motion in place draws another screen", page)
				}
			}
			m.Update(tea.MouseMotionMsg{X: -1, Y: -1})
			if m.view != m.base {
				t.Errorf("%s: the highlight stays without a target", page)
			}
		}
	}
	if seen < 50 {
		t.Fatalf("only %d targets", seen)
	}
}

// A motion within one target must not even draw the screen again.
func TestHoverMotionInsideATargetKeepsTheFrame(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.tip.Off = true
	y := slices.IndexFunc(strings.Split(m.view, "\n"), func(line string) bool { return line != "" })
	mouse, cmd := m.mouse, tea.Cmd(nil)
	for x := range m.width {
		_, cmd = m.Update(tea.MouseMotionMsg{X: x, Y: y})
		if cmd != nil || m.mouse != mouse {
			t.Fatalf("a motion to %d,%d drew a new frame", x, y)
		}
	}
}
