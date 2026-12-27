package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// windowAreas are the sidebar areas with the second one as an entry that opens a window.
func windowAreas() []Area {
	a := sidebarAreas(true)
	a[1].Window = true
	return a
}

func onEntry(id AreaID) func(Target) bool {
	return func(t Target) bool { return t.Area == id && t.Tab == "" }
}

// The entry stands at the right end of the tab line at every width, is not the active tab and is no step of
// left and right.
func TestWindowEntryEndsTheTabLine(t *testing.T) {
	entry := windowAreas()[1].ID
	for _, look := range []string{"plain", "colour"} {
		for _, width := range []int{45, 80, 100, 200} {
			s := newSidebarScreen(t, look, width, 30)
			s.spec.Nav, s.spec.Areas, s.spec.Focus = NavTabs, windowAreas(), ZoneTabs
			s.spec.ActiveArea, s.spec.ActiveTab, s.spec.ActiveSection = s.spec.Areas[0].ID, "", ""
			s.draw()
			tg := findTarget(t, s.targets, onEntry(entry))
			for _, o := range s.targets {
				if o.Zone == ZoneTabs && o.Area != entry && o.Rect.X+o.Rect.Width > tg.Rect.X && o.Rect.Y == tg.Rect.Y {
					t.Errorf("%s %d: %+v stands on or behind the entry at %+v", look, width, o, tg.Rect)
				}
			}
			row := s.rows()[tg.Rect.Y]
			if strings.TrimRight(ansi.Cut(row, tg.Rect.X+tg.Rect.Width, width), " ") != "" || tg.Rect.X+tg.Rect.Width != width {
				t.Errorf("%s %d: the entry does not end the line: %q", look, width, row)
			}
		}
	}
	areas := windowAreas()
	if got := StepArea(areas, areas[0].ID, 1); got != areas[2].ID {
		t.Errorf("right leads to %s", got)
	}
	if got := StepArea(areas, areas[0].ID, -1); got != areas[3].ID {
		t.Errorf("left leads to %s", got)
	}
}

// The entry stands at the bottom of the sidebar and the strip, below a rule, and its click and enter choose it.
func TestWindowEntryEndsTheSidebar(t *testing.T) {
	entry := windowAreas()[1].ID
	for _, width := range []int{45, 100} {
		for _, height := range []int{12, 30} {
			s := newSidebarScreen(t, "plain", width, height)
			s.spec.Areas = windowAreas()
			s.spec.ActiveArea, s.spec.ActiveTab, s.spec.ActiveSection = s.spec.Areas[0].ID, "", ""
			s.draw()
			tg := findTarget(t, s.targets, onEntry(entry))
			below := findTarget(t, s.targets, onToggle)
			if tg.Rect.Y != below.Rect.Y-1 {
				t.Errorf("%dx%d: the entry stands in row %d, the button in %d", width, height, tg.Rect.Y, below.Rect.Y)
			}
			if rule := ansi.Cut(s.rows()[tg.Rect.Y-1], 0, 3); rule != "───" && rule != "---" {
				t.Errorf("%dx%d: no rule above the entry: %q", width, height, rule)
			}
			if to, _ := s.press("end", "enter"); to.Area != entry {
				t.Errorf("%dx%d: last and enter choose %+v", width, height, to)
			}
		}
	}
}

// PathNav lists the entry without pages, and an overview target hands its action over without a key.
func TestWindowEntryInPathNavAndOverviewTargets(t *testing.T) {
	keys, err := NewKeymap(actionOverviewTable(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	text := newTranslator(t, i18n.English, actionOverviewCatalogs(), keys)
	o, err := NewActionOverview(ActionOverviewSpec{Keys: ActionOverviewKeys{Up: "up", Down: "down", Enter: "enter", Search: ActionSearch,
		Back: ActionBack, Overview: ActionActions}, Targets: []ActionOverviewRow{{Action: "go.look", Name: "k.report"}}}, keys, text)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(o.Actions(), "go.look") {
		t.Fatalf("the target is not listed: %v", o.Actions())
	}
	if act, ok := o.Click(MouseResult{Handled: true, Item: keyRowRef + "go.look"}); !ok || act != "go.look" || !o.Chosen() {
		t.Errorf("a click on the target hands over %q", act)
	}
	if _, err := NewActionOverview(ActionOverviewSpec{Keys: o.spec.Keys, Targets: []ActionOverviewRow{{Action: "x"}}}, keys, text); err == nil {
		t.Error("a target without a name is accepted")
	}
}
