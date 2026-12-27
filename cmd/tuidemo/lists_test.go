package main

import (
	"reflect"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

func TestListsFilterByKeyAndOpenByClick(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("lists"), "types a filter")
	act(t, term, "\t\t", "> Basil") // tab twice: the sub-tab line, then the rows
	act(t, term, "/sa", "      sa")
	expect(t, term, "Sage")
	gone(t, term, "Basil")
	act(t, term, "\x1b", "Basil") // the first back clears the filter
	expect(t, term, "Fennel")
	clickOn(t, term, "Mint", "> Mint")
	clickOn(t, term, "Mint", "> Mint") // a click on the marked row opens nothing
	clickOn(t, term, "Thyme", "> Thyme")
	gone(t, term, "Opened")
	doubleClickOn(t, term, "Mint", "Opened Mint")
	clickOn(t, term, "Thyme", "> Thyme")
	clickOn(t, term, "open  ", "Opened Thyme")
	act(t, term, "\x1b", "(Filter)") // the next back leaves the rows
}

func TestListsLettersTypeIntoTheFilterNotIntoTheFixedKeys(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("lists"), "types a filter")
	send(t, term, "\t\t/")
	act(t, term, "qm", "      qm") // neither quits nor opens the menu
	expect(t, term, "No entry matches")
	expect(t, term, "[Lists]")
	gone(t, term, "All areas")
}

func TestListsFilterBarByKeyAndByClick(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("lists"), "Group: none")
	act(t, term, "f", "━  ─") // the line below the first field of the bar is heavy
	act(t, term, "\x1b[C", "Group: by place")
	expect(t, term, "East bed (2)")
	clickOn(t, term, "Watered: any time", "recently")
	clickOn(t, term, "recently", "Watered: recently")
	gone(t, term, "Fennel")
}

func TestListsPasteGoesToTheOpenValuesOfTheBar(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.openArea("lists")
	m.zone = tui.ZoneFilters
	m.refresh()
	b := m.live().(*listBlock)
	m.Update(tea.PasteMsg{Content: "by place"})
	pressNamed(t, m, "enter")
	m.Update(tea.PasteMsg{Content: "by place"})
	pressNamed(t, m, "enter")
	if b.bar.Value("group") != "place" || b.list.Query() != "" {
		t.Errorf("group %q, filter %q", b.bar.Value("group"), b.list.Query())
	}
}

func TestListsGroupsFoldByKeyAndByClick(t *testing.T) {
	term := startDemo(t, "-icons none")
	clickOn(t, term, "Lists", "types a filter")
	clickOn(t, term, "Groups", "East bed (2)")
	expect(t, term, "Basil")
	clickOn(t, term, "East bed (2)", "▸")
	gone(t, term, "Basil")
	clickOn(t, term, "East bed (2)", "Basil")
	act(t, term, "\x1b[B", ">     Basil")
	act(t, term, "\x1b[D", "▸ ■ East bed") // left folds the group of the marked entry
	gone(t, term, "Basil")
}

func TestListsTicksByKeyAndByClick(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("lists"), "types a filter")
	clickOn(t, term, "Ticks", "Ticked: 0")
	clickOn(t, term, "[ ] Chive", "Ticked: 1")
	act(t, term, " ", "Ticked: 0") // the toggle key ticks while the filter takes the typing
	act(t, term, "ba", "Basil")
	act(t, term, "\x1b[B\x1b[B", "> ")
	act(t, term, " ", "Ticked: 1")
}

func TestListsTakeTheFocusByTabAndKeepLettersAsKeysOutsideTyping(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.openArea("lists")
	if got, want := m.zones(), []tui.FocusZone{tui.ZoneTabs, tui.ZoneSubtabs, tui.ZoneRows, tui.ZoneFilters}; !equalZones(got, want) {
		t.Fatalf("zones %v, want %v", got, want)
	}
	press := func(msg tea.KeyPressMsg) { m.Update(msg) }
	press(tea.KeyPressMsg{Code: tea.KeyTab})
	press(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.zone != tui.ZoneRows {
		t.Fatalf("zone %q after two tabs, want rows", m.zone)
	}
	// Outside the filter a letter is still a key of the workbench.
	press(tea.KeyPressMsg{Code: 'm', Text: "m"})
	if !m.pathnav.Open() {
		t.Fatal("m did not open the menu while the rows only navigate")
	}
	press(tea.KeyPressMsg{Code: tea.KeyEscape})
	prefs := m.prefs
	// While the filter types, letters go to it.
	press(tea.KeyPressMsg{Code: '/', Text: "/"})
	if m.input() != tui.InputText {
		t.Fatal("the search key did not start the filter")
	}
	for _, r := range "mkiq" {
		if _, cmd := m.Update(tea.KeyPressMsg{Code: r, Text: string(r)}); cmd != nil && r == 'q' {
			t.Fatal("q typed into the filter quit the program")
		}
	}
	if m.pathnav.Open() || topOf(m) != "" || !reflect.DeepEqual(m.prefs, prefs) {
		t.Fatalf("a letter typed into the filter acted: %+v", m.prefs)
	}
	// Back clears the filter, the next back leaves the rows, and ctrl+c quits outside the filter.
	press(tea.KeyPressMsg{Code: tea.KeyEscape})
	press(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.zone != tui.ZoneSubtabs {
		t.Fatalf("zone %q after back, want the sub-tab line", m.zone)
	}
	press(tea.KeyPressMsg{Code: tea.KeyTab})
	press(tea.KeyPressMsg{Code: '/', Text: "/"})
	ctrlC := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	if _, cmd := m.Update(ctrlC); isQuit(cmd) {
		t.Fatal("ctrl+c quit while the filter types")
	}
	press(tea.KeyPressMsg{Code: tea.KeyEscape})
	if _, cmd := m.Update(ctrlC); !isQuit(cmd) {
		t.Fatal("ctrl+c did not quit once the filter was left")
	}
}

func equalZones(a, b []tui.FocusZone) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestListsGroupedOpensEntryAtOneClick(t *testing.T) {
	term := startDemo(t, "-icons none")
	clickOn(t, term, "Lists", "types a filter")
	clickOn(t, term, "Groups", "East bed (2)")
	clickOn(t, term, "Fennel", ">     Fennel") // the first click takes the focus and marks, it never opens
	gone(t, term, "Opened")
	clickOn(t, term, "Mint", "Opened Mint") // a focused row opens at once
}

func TestListsTickRowsTickATraitAcrossGroupsAndSkipTheExemptPlant(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("lists"), "types a filter")
	clickOn(t, term, "Ticks", "Ticked: 0")
	expect(t, term, "Recently watered (4)")
	expect(t, term, "In a pot (3)")
	clickOn(t, term, "[ ] Thyme", "Ticked: 1")    // Thyme is exempt from the pot row, but a box of its own ticks it
	clickOn(t, term, "[-] In a pot", "Ticked: 3") // Mint and Chive join; Thyme was ticked before
	clickOn(t, term, "[x] In a pot", "Ticked: 0") // unticking clears the exempt plant too
	clickOn(t, term, "[ ] In a pot", "Ticked: 2")
	gone(t, term, "[x] Thyme")
}
