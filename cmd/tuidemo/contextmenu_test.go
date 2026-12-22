package main

import (
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// menuClicks are the ways to a context menu, each at the cell x, y.
var menuClicks = map[string]func(m *model, x, y int){
	"right": func(m *model, x, y int) { m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseRight}) },
	"alt": func(m *model, x, y int) {
		m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft, Mod: tea.ModAlt})
	},
	"long": func(m *model, x, y int) {
		now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
		m.clicks.Now = func() time.Time { return now }
		m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		now = now.Add(tui.HoldTime)
		m.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
	},
}

// askMenu asks for the menu of item and returns it, nil where none opened.
func askMenu(t *testing.T, m *model, way, item string) *tui.ContextMenu {
	t.Helper()
	forgetClick(m)
	for y := range m.height {
		for x := range m.width {
			if m.mouse.Hit(x, y).Item == item {
				menuClicks[way](m, x, y)
				c, _ := m.windows.Top().(*tui.ContextMenu)
				return c
			}
		}
	}
	t.Fatalf("no element %q in\n%s", item, stripped(m))
	return nil
}

// overviewLists are the actions the action overview of the page lists.
func overviewLists(t *testing.T, m *model) []tui.ActionID {
	t.Helper()
	m.Update(kKey)
	o, ok := m.windows.Top().(*tui.ActionOverview)
	if !ok {
		t.Fatalf("k opened %q", topOf(m))
	}
	var listed []tui.ActionID
	for range 80 {
		a, _ := o.Selected()
		listed = append(listed, a)
		m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	closeAll(m)
	m.refresh()
	return listed
}

func TestContextMenusOfTheListAndTheCard(t *testing.T) {
	for _, right := range []bool{true, false} {
		for way := range menuClicks {
			want := right || way != "right"

			m := gardenModel(t, uiprefs.LanguageEnglish)
			m.prefs.RightClick = right
			m.refresh()
			g := m.garden()
			start, id := marked(t, m), g.entries[2].id
			if start == id {
				t.Fatal("the entry is marked from the start")
			}
			if c := askMenu(t, m, way, string(id)); (c != nil) != want {
				t.Errorf("list, %s, right click %v: menu %v", way, right, c != nil)
			}
			if want == (marked(t, m) == start) {
				t.Errorf("list, %s, right click %v: %q is marked", way, right, marked(t, m))
			}

			m = tabModel(t, "frame", "mouse")
			m.prefs.RightClick = right
			m.refresh()
			if c := askMenu(t, m, way, itemCount); (c != nil) != want {
				t.Errorf("card, %s, right click %v: menu %v", way, right, c != nil)
			}
		}
	}
}

// The menu is a shortcut: whatever it holds, the action overview of the page lists too.
func TestTheActionOverviewListsEveryActionOfAContextMenu(t *testing.T) {
	check := func(name string, m *model, item string) {
		c := askMenu(t, m, "right", item)
		if c == nil {
			t.Fatalf("%s: no menu", name)
		}
		menu := c.Actions()
		closeAll(m)
		m.refresh()
		listed := overviewLists(t, m)
		for _, id := range menu {
			if !slices.Contains(listed, id) {
				t.Errorf("%s: %s is missing in the action overview", name, id)
			}
		}
	}
	m := gardenModel(t, uiprefs.LanguageEnglish)
	for _, e := range m.garden().entries {
		check(e.name, m, string(e.id))
	}
	check("card", tabModel(t, "frame", "mouse"), itemCount)
}

func TestAContextMenuActsAsTheKey(t *testing.T) {
	m := gardenModel(t, uiprefs.LanguageEnglish)
	g := m.garden()
	id, before := g.entries[0].id, len(g.entries)
	g.entries[0].state = stIdle
	g.sync()
	m.refresh()
	askMenu(t, m, "right", string(id))
	m.Update(keyNamed(t, "d"))
	if topOf(m) != string(textGardenDeleteTitle) || len(g.entries) != before {
		t.Fatalf("delete opens %q with %d of %d entries left", topOf(m), len(g.entries), before)
	}
	m.Update(keyNamed(t, "y"))
	if g.find(id) != nil || len(g.entries) != before-1 {
		t.Errorf("%q is left among %d entries", id, len(g.entries))
	}

	// An entry that began to run while its menu was open can no longer be deleted.
	id = g.entries[0].id
	g.entries[0].state = stIdle
	g.sync()
	m.refresh()
	askMenu(t, m, "right", string(id))
	g.find(id).state = stRunning
	m.Update(keyNamed(t, "d"))
	if m.windows.Active() || g.find(id) == nil {
		t.Errorf("deleting a running entry opens %q", topOf(m))
	}

	m = tabModel(t, "frame", "mouse")
	for want := range 3 {
		if m.count != want {
			t.Errorf("the card counts %d, want %d", m.count, want)
		}
		askMenu(t, m, "right", itemCount)
		m.Update(keyNamed(t, "enter"))
	}
	askMenu(t, m, "right", itemCount)
	m.Update(keyNamed(t, "x"))
	if topOf(m) != string(textAskTitle) || m.count != 3 {
		t.Fatalf("reset opens %q at %d", topOf(m), m.count)
	}
	if m.Update(keyNamed(t, "y")); m.count != 0 {
		t.Errorf("the count is %d after the reset", m.count)
	}
}
