package main

import (
	"io"
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/hostmetrics"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/hostusage"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// tipAt opens a tab in a terminal of width cells and rests the pointer on the first target that meets match. It
// returns the text of the rows the tooltip changed, empty for none.
func tipAt(t *testing.T, m *model, match func(tui.MouseResult) bool) string {
	t.Helper()
	m.tip = tui.Tooltip{Delay: time.Millisecond}
	m.refresh()
	for y := range m.height {
		for x := range m.width {
			if !match(m.mouse.Hit(x, y)) {
				continue
			}
			before := strings.Split(ansi.Strip(m.view), "\n")
			_, cmd := m.Update(tea.MouseMotionMsg{X: x, Y: y})
			if cmd == nil {
				return ""
			}
			m.Update(cmd())
			var changed []string
			for i, row := range strings.Split(ansi.Strip(m.view), "\n") {
				if row != before[i] {
					changed = append(changed, row)
				}
			}
			return strings.Join(changed, "\n")
		}
	}
	t.Fatalf("no such target on\n%s", ansi.Strip(m.view))
	return ""
}

func TestTooltipsOfTheDemo(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	if got := tipAt(t, m, func(r tui.MouseResult) bool { return r.Action == actCommands }); !strings.Contains(got, "by its name.  :") {
		t.Errorf("button of the bar: %q", got)
	}
	m.openArea("frame")
	m.tabs["frame"] = "mouse"
	if got := tipAt(t, m, func(r tui.MouseResult) bool { return r.Item == itemCount }); !strings.Contains(got, "was used. │") || !strings.Contains(got, "│ +  ") {
		t.Errorf("counter with its own text and key: %q", got)
	}
	m.openArea("views")
	m.tabs["views"] = "docs"
	m.refresh()
	id := string(m.live().(*docsBlock).tabs[1].ID)
	if got := tipAt(t, m, func(r tui.MouseResult) bool { return strings.HasSuffix(r.Item, id) }); !strings.Contains(got, "shed: beds/south/plan.txt") {
		t.Errorf("tab of a document: %q", got)
	}
	m.openArea("pickers")
	m.tabs["pickers"] = "files"
	b := m.live().(*filesBlock)
	b.run(m, b.browser.Load([]string{"seeds"}))
	if got := tipAt(t, m, func(r tui.MouseResult) bool { return strings.HasPrefix(r.Item, `"tomatoes-and`) }); !strings.Contains(got, "tomatoes-and-all-other-seeds-for-the-east-bed-the-south-") {
		t.Errorf("long name of a file: %q", got)
	}
	if got := tipAt(t, m, func(r tui.MouseResult) bool { return r.Item == `"basil.txt"` }); got != "" {
		t.Errorf("a name in full gets %q", got)
	}
}

func TestTooltipFlag(t *testing.T) {
	if err := run([]string{"-tooltip=-1s"}, io.Discard, os.Environ(), time.Now); err == nil {
		t.Error("a negative delay passes")
	}
}

func TestUsageValuesOfTheDemoOpenOneCard(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.usage, _ = hostusage.Values(hostmetrics.Snapshot{
		CPU:    hostmetrics.Load{Percent: 12, Available: true},
		Memory: hostmetrics.Usage{Used: 1 << 30, Total: 2 << 30, Percent: 50, Available: true},
	}, hostusage.Options{Text: m.text})
	for _, id := range []string{hostusage.CPU, hostusage.Memory} {
		got := tipAt(t, m, func(r tui.MouseResult) bool { return r.Action == actUsageOpen && r.Item == id })
		if !strings.Contains(got, "CPU") || !strings.Contains(got, "1.0 of 2 GB") {
			t.Errorf("card over %s: %q", id, got)
		}
	}
}
