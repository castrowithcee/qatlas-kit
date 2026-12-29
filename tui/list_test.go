package tui

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func sampleListKeys() ListKeys {
	return ListKeys{Up: "up", Down: "down", PageUp: "pageup", PageDown: "pagedown", First: "first", Last: "last",
		Left: "left", Right: "right", Enter: "enter", Search: "search", Back: "back", Toggle: "toggle"}
}

func listCatalogs() i18n.Catalogs[TextID] {
	return i18n.Catalogs[TextID]{
		i18n.English: {
			"col.name": "Name", "col.kind": "Kind", "col.state": "State", "col.size": "Size", "col.note": "Note",
			"list.empty": "No plants yet; {new} adds one.", "list.nogroup": "unsorted",
			"bar.date": "Date", "bar.group": "Group", "bar.group.kind": "Kind", "bar.group.none": "None",
			"bar.state": "State", "bar.state.all": "All", "bar.state.on": "Active", "bar.state.off": "Inactive",
		},
		i18n.German: {
			"col.name": "Name", "col.kind": "Art", "col.state": "Zustand", "col.size": "Größe", "col.note": "Notiz",
			"list.empty": "Noch keine Pflanzen; {new} legt eine an.", "list.nogroup": "unsortiert",
			"bar.date": "Datum", "bar.group": "Gruppe", "bar.group.kind": "Art", "bar.group.none": "Keine",
			"bar.state": "Zustand", "bar.state.all": "Alle", "bar.state.on": "Aktiv", "bar.state.off": "Inaktiv",
		},
	}
}

func sampleColumns() []Column {
	return []Column{
		{Title: "col.name"},
		{Title: "col.state", Short: map[string]string{"blooming": "bl", "resting": "re"}},
		{Title: "col.size", Optional: true, Right: true, Dimmed: true},
		{Title: "col.note", Flex: true, Dimmed: true},
	}
}

// samplePlants are invented entries in three groups: herbs, trees and none.
func samplePlants() []ListItem {
	item := func(id, group, state, size, note string) ListItem {
		return ListItem{ID: ItemID(id), Cells: []string{id, state, size, note}, Group: group}
	}
	return []ListItem{
		item("basil", "herbs", "blooming", "12", "on the sill by the kitchen window"),
		item("mint", "herbs", "resting", "30", "spreads fast"),
		item("oak", "trees", "resting", "1200", "planted long ago"),
		item("thyme", "herbs", "blooming", "8", ""),
		item("fern", "", "resting", "40", "shade"),
	}
}

func newSampleList(t *testing.T, st Styles, lang i18n.Lang, edit func(*ListSpec)) (*List, *Keymap) {
	t.Helper()
	keys := sampleKeymap(t, st.Charset())
	spec := ListSpec{Columns: sampleColumns(), Keys: sampleListKeys(), Empty: "list.empty", NoGroup: "list.nogroup"}
	if edit != nil {
		edit(&spec)
	}
	l, err := NewList(spec, keys, newTranslator(t, lang, listCatalogs(), keys))
	if err != nil {
		t.Fatal(err)
	}
	return l, keys
}

func filledList(t *testing.T, edit func(*ListSpec)) *List {
	t.Helper()
	l, _ := newSampleList(t, Styles{}, i18n.English, edit)
	if err := l.SetItems(samplePlants()); err != nil {
		t.Fatal(err)
	}
	return l
}

func keyOf(name string) tea.KeyPressMsg {
	named := map[string]rune{"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "home": tea.KeyHome, "end": tea.KeyEnd,
		"left": tea.KeyLeft, "right": tea.KeyRight, "down": tea.KeyDown, "backspace": tea.KeyBackspace}
	if code, ok := named[name]; ok {
		return tea.KeyPressMsg{Code: code}
	}
	return press(name)
}

func keysTo(l *List, names ...string) (open ItemID, handled bool) {
	for _, n := range names {
		open, handled = l.Update(keyOf(n))
	}
	return open, handled
}

func typeList(l *List, text string) {
	for _, r := range text {
		l.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// shownRows names the shown rows: entries by ID, group rows as "[key]".
func shownRows(l *List) string {
	var out []string
	for _, r := range l.rows {
		if r.all {
			out = append(out, "*")
		} else if r.item < 0 {
			out = append(out, "["+r.group+"]")
		} else {
			out = append(out, string(l.items[r.item].ID))
		}
	}
	return strings.Join(out, ",")
}

func selected(t *testing.T, l *List) ItemID {
	t.Helper()
	id, ok := l.Selected()
	if !ok {
		t.Fatalf("no entry is selected; rows %s", shownRows(l))
	}
	return id
}

func TestNewListRejectsBrokenSpecs(t *testing.T) {
	cases := []struct {
		name string
		edit func(*ListSpec)
	}{
		{"no column", func(s *ListSpec) { s.Columns = nil }},
		{"no title", func(s *ListSpec) { s.Columns[1].Title = "" }},
		{"flex first", func(s *ListSpec) { s.Columns[0].Flex = true }},
		{"optional first", func(s *ListSpec) { s.Columns[0].Optional = true }},
		{"two flex", func(s *ListSpec) { s.Columns[1].Flex = true }},
		{"no empty text", func(s *ListSpec) { s.Empty = "" }},
		{"unknown key", func(s *ListSpec) { s.Keys.PageDown = "gone" }},
		{"missing key", func(s *ListSpec) { s.Keys.Back = "" }},
		{"shared key", func(s *ListSpec) { s.Keys.Search = s.Keys.Enter }},
		{"search by key without key", func(s *ListSpec) { s.Keys.Search = "" }},
		{"unknown search mode", func(s *ListSpec) { s.Search = 9 }},
	}
	keys := sampleKeymap(t, CharsetUnicode)
	text := newTranslator(t, i18n.English, listCatalogs(), keys)
	for _, c := range cases {
		spec := ListSpec{Columns: sampleColumns(), Keys: sampleListKeys(), Empty: "list.empty"}
		c.edit(&spec)
		if _, err := NewList(spec, keys, text); err == nil {
			t.Errorf("%s: accepted", c.name)
		}
	}
	spec := ListSpec{Columns: sampleColumns(), Keys: sampleListKeys(), Empty: "list.empty", Search: SearchAsTyped}
	spec.Keys.Search = ""
	if _, err := NewList(spec, keys, text); err != nil {
		t.Errorf("a list that filters as typed needs no search key: %v", err)
	}
	if _, err := NewList(spec, nil, text); err == nil {
		t.Error("a list without key table was accepted")
	}
}

func TestSetItemsRejectsBrokenEntriesAndChangesNothing(t *testing.T) {
	l := filledList(t, nil)
	keysTo(l, "down")
	before := shownRows(l)
	for name, items := range map[string][]ListItem{
		"no ID":         {{Cells: []string{"a", "b", "c", "d"}}},
		"control in ID": {{ID: "a\x1b[2J", Cells: []string{"a", "b", "c", "d"}}},
		"NUL in ID":     {{ID: "\x00gherbs", Cells: []string{"a", "b", "c", "d"}}},
		"twice":         {{ID: "a", Cells: []string{"a", "b", "c", "d"}}, {ID: "a", Cells: []string{"a", "b", "c", "d"}}},
		"cells":         {{ID: "a", Cells: []string{"a"}}},
	} {
		if err := l.SetItems(items); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if got := shownRows(l); got != before || selected(t, l) != "mint" {
		t.Errorf("a refused fill changed the list: %s, selected %s", got, selected(t, l))
	}
}

// The selection follows the ID when the entries, their order, the filter or the grouping change; an entry
// that is gone leaves the selection where it stood.
func TestSelectionFollowsTheID(t *testing.T) {
	l := filledList(t, nil)
	if got := shownRows(l); got != "basil,mint,oak,thyme,fern" {
		t.Fatalf("flat rows = %s", got)
	}
	keysTo(l, "down", "down")
	if selected(t, l) != "oak" {
		t.Fatalf("selected %s", selected(t, l))
	}
	reversed := samplePlants()
	slices.Reverse(reversed)
	if err := l.SetItems(reversed); err != nil {
		t.Fatal(err)
	}
	if selected(t, l) != "oak" {
		t.Errorf("after a new order: %s", selected(t, l))
	}
	l.SetGrouped(true)
	if selected(t, l) != "oak" {
		t.Errorf("after grouping: %s", selected(t, l))
	}
	l.SetFilter("O")
	if selected(t, l) != "oak" {
		t.Errorf("after filtering: %s", selected(t, l))
	}
	l.SetFilter("")
	l.SetGrouped(false)
	if err := l.SetItems(samplePlants()[:2]); err != nil {
		t.Fatal(err)
	}
	if got := selected(t, l); got != "mint" {
		t.Errorf("a removed entry leaves the selection on %s, want the last one", got)
	}
	if !l.Select("basil") || selected(t, l) != "basil" || l.Select("gone") {
		t.Error("Select does not follow the ID")
	}
}

// The filter ignores case, reads the cells and the search text, keeps the order and removes nothing.
func TestFilterIgnoresCaseKeepsOrderAndRemovesNothing(t *testing.T) {
	l := filledList(t, nil)
	l.SetFilter("BLOOM")
	if got := shownRows(l); got != "basil,thyme" {
		t.Errorf("BLOOM shows %s", got)
	}
	items := samplePlants()
	items[2].SearchText = "quercus"
	if err := l.SetItems(items); err != nil {
		t.Fatal(err)
	}
	l.SetFilter("Quercus")
	if got := shownRows(l); got != "oak" {
		t.Errorf("the search text is not read: %s", got)
	}
	l.SetFilter("")
	if got := shownRows(l); got != "basil,mint,oak,thyme,fern" || len(l.items) != 5 {
		t.Errorf("clearing the filter: %s", got)
	}
}

// After the search key letters are text, enter keeps the filter, the first back clears it and only the next
// one is left to the application.
func TestSearchByKey(t *testing.T) {
	l := filledList(t, nil)
	if l.Input() != InputNavigation {
		t.Fatal("a list with letter actions reads no text before the search key")
	}
	if _, handled := keysTo(l, "d"); handled {
		t.Error("a letter acted on the list before the search")
	}
	keysTo(l, "/")
	if !l.Searching() || l.Input() != InputText {
		t.Fatal("the search key did not start the search")
	}
	typeList(l, "dn")
	keysTo(l, "backspace")
	if l.Query() != "d" {
		t.Fatalf("query %q, want d", l.Query())
	}
	typeList(l, "q")
	if l.Query() != "dq" || shownRows(l) != "" {
		t.Fatalf("letters of actions are text while searching: %q shows %s", l.Query(), shownRows(l))
	}
	keysTo(l, "backspace", "backspace")
	typeList(l, "mint")
	if open, handled := keysTo(l, "enter"); open != "" || !handled || l.Searching() || l.Query() != "mint" {
		t.Fatalf("enter: open %q, searching %v, query %q", open, l.Searching(), l.Query())
	}
	if open, _ := keysTo(l, "enter"); open != "mint" {
		t.Errorf("enter after the search opens %q", open)
	}
	if _, handled := keysTo(l, "esc"); !handled || l.Query() != "" || shownRows(l) != "basil,mint,oak,thyme,fern" {
		t.Errorf("the first back: query %q, rows %s", l.Query(), shownRows(l))
	}
	if selected(t, l) != "mint" {
		t.Errorf("clearing the filter lost the selection: %s", selected(t, l))
	}
	if _, handled := keysTo(l, "esc"); handled {
		t.Error("back without a filter was not left to the application")
	}
	keysTo(l, "/")
	typeList(l, "x")
	keysTo(l, "esc")
	if l.Searching() || l.Query() != "" {
		t.Error("back while typing does not clear and stop the search")
	}
}

// A pure choice list filters with every typed character and still opens with enter.
func TestSearchAsTyped(t *testing.T) {
	l := filledList(t, func(s *ListSpec) { s.Search, s.Keys.Search = SearchAsTyped, "" })
	if l.Input() != InputText {
		t.Fatal("a list that filters as typed reads text")
	}
	typeList(l, "thy")
	if got := shownRows(l); got != "thyme" {
		t.Errorf("typing thy shows %s", got)
	}
	if open, _ := keysTo(l, "enter"); open != "thyme" {
		t.Errorf("enter opens %q", open)
	}
	view, _ := l.View(Styles{}, 40, 6)
	if first := strings.Split(view, "\n")[0]; !strings.HasPrefix(first, " thy_") {
		t.Errorf("the search line comes first: %q", first)
	}
}

// Groups stand in alphabetical order with the group without key last; left, right and enter fold them, a
// filter opens the groups with hits without changing their fold state, and the fold state outlives a refill.
func TestGroupsFoldAndFilter(t *testing.T) {
	l := filledList(t, nil)
	l.SetGrouped(true)
	if got := shownRows(l); got != "[herbs],basil,mint,thyme,[trees],oak,[],fern" {
		t.Fatalf("grouped rows = %s", got)
	}
	l.Reset()
	if selected(t, l) != "basil" {
		t.Errorf("a reset list opens on %s, want the first entry below its group row", selected(t, l))
	}
	keysTo(l, "left")
	if got := shownRows(l); got != "[herbs],[trees],oak,[],fern" || l.mark().group != "herbs" {
		t.Fatalf("left on an entry folds its group and moves to its row: %s", got)
	}
	if _, ok := l.Selected(); ok {
		t.Error("a group row is selected as an entry")
	}
	keysTo(l, "right")
	if got := shownRows(l); got != "[herbs],basil,mint,thyme,[trees],oak,[],fern" {
		t.Fatalf("right on a group row unfolds it: %s", got)
	}
	if open, handled := keysTo(l, "enter"); open != "" || !handled || shownRows(l) != "[herbs],[trees],oak,[],fern" {
		t.Fatalf("enter on a group row folds it and opens nothing: %q %s", open, shownRows(l))
	}
	l.SetFilter("SPREADS")
	if got := shownRows(l); got != "[herbs],mint" {
		t.Errorf("the filter opens the folded group with hits: %s", got)
	}
	if _, handled := keysTo(l, "left"); handled {
		t.Error("left folds while a filter is set")
	}
	l.SetFilter("")
	if got := shownRows(l); got != "[herbs],[trees],oak,[],fern" {
		t.Errorf("clearing the filter brings the fold back: %s", got)
	}
	if err := l.SetItems(samplePlants()); err != nil {
		t.Fatal(err)
	}
	if got := shownRows(l); got != "[herbs],[trees],oak,[],fern" {
		t.Errorf("the fold is lost on a refill: %s", got)
	}
	if !l.Select("mint") || shownRows(l) != "[herbs],basil,mint,thyme,[trees],oak,[],fern" {
		t.Errorf("Select of an entry in a folded group unfolds it: %s", shownRows(l))
	}
	view, _ := l.View(Styles{}, 60, 10)
	for _, want := range []string{"v # herbs (3)", "v # unsorted (1)"} {
		if !strings.Contains(view, want) {
			t.Errorf("the group rows lack %q:\n%s", want, view)
		}
	}
	l.SetGrouped(false)
	if _, handled := keysTo(l, "left"); handled {
		t.Error("left on a flat list is not left to the application")
	}
}

// The position counts entries only; a group row counts as the entry above it.
func TestPositionCountsEntriesOnly(t *testing.T) {
	l := filledList(t, nil)
	l.SetGrouped(true)
	l.Reset()
	if got := l.Position(); got != "1/5" {
		t.Errorf("first entry: %q", got)
	}
	keysTo(l, "up")
	if got := l.Position(); got != "1/5" {
		t.Errorf("on the first group row: %q", got)
	}
	keysTo(l, "down", "down", "down", "down")
	if got := l.Position(); got != "3/5" {
		t.Errorf("on the group row after thyme: %q", got)
	}
	l.SetFilter("1200")
	if got := l.Position(); got != "1/1 (5 total)" {
		t.Errorf("filtered: %q", got)
	}
	l.SetFilter("zz")
	if got := l.Position(); got != "0/0 (5 total)" {
		t.Errorf("without match: %q", got)
	}
	de, _ := newSampleList(t, Styles{}, i18n.German, nil)
	if err := de.SetItems(samplePlants()); err != nil {
		t.Fatal(err)
	}
	de.SetFilter("o")
	if got := de.Position(); got != "1/3 (5 gesamt)" {
		t.Errorf("German: %q", got)
	}
	empty, _ := newSampleList(t, Styles{}, i18n.English, nil)
	if got := empty.Position(); got != "" {
		t.Errorf("an empty list: %q", got)
	}
}

// A list of records stops at its ends and leaves up from the first row to the application; a list to choose
// from wraps. Page keys always stop, and the wheel leaves the selection.
func TestRecordsStopAndChoicesWrap(t *testing.T) {
	l := filledList(t, nil)
	if _, handled := keysTo(l, "up"); handled || selected(t, l) != "basil" {
		t.Error("up from the first row of a list that stops is not left to the application")
	}
	keysTo(l, "end", "down")
	if selected(t, l) != "fern" {
		t.Errorf("down past the end selected %s", selected(t, l))
	}
	keysTo(l, "home")
	if selected(t, l) != "basil" {
		t.Errorf("home selected %s", selected(t, l))
	}
	l.Wheel(-1)
	if selected(t, l) != "basil" {
		t.Error("the wheel wrapped")
	}
	l.Wheel(3)
	if selected(t, l) != "basil" {
		t.Errorf("three notches down selected %s", selected(t, l))
	}
	c := filledList(t, func(s *ListSpec) { s.Wrap = true })
	if _, handled := keysTo(c, "up"); !handled || selected(t, c) != "fern" {
		t.Errorf("up on the first choice selected %s", selected(t, c))
	}
	keysTo(c, "down")
	if selected(t, c) != "basil" {
		t.Errorf("down on the last choice selected %s", selected(t, c))
	}
	keysTo(c, "pgup")
	if selected(t, c) != "basil" {
		t.Error("a page key wrapped")
	}
}

// The selection is always on screen, the scroll position stays while the selection is on the page, and the
// page keys move by a page.
func TestWindowKeepsTheSelectionInView(t *testing.T) {
	l, _ := newSampleList(t, Styles{}, i18n.English, nil)
	var items []ListItem
	for i := range 120 {
		id := fmt.Sprintf("item-%03d", i)
		items = append(items, ListItem{ID: ItemID(id), Cells: []string{id, "resting", "1", ""}})
	}
	if err := l.SetItems(items); err != nil {
		t.Fatal(err)
	}
	const height = 9 // the header, its rule and seven rows
	check := func(want string) {
		t.Helper()
		view, _ := l.View(Styles{}, 50, height)
		if !strings.Contains(view, "> "+want) {
			t.Fatalf("the selection %s is not on screen:\n%s", want, view)
		}
		if n := len(strings.Split(view, "\n")); n != height {
			t.Fatalf("%d lines, want %d", n, height)
		}
	}
	for i := range 120 {
		check(fmt.Sprintf("item-%03d", i))
		keysTo(l, "down")
	}
	keysTo(l, "home")
	check("item-000")
	keysTo(l, "down", "down", "down")
	check("item-003")
	if l.offset != 0 {
		t.Errorf("moving within the page scrolled to %d", l.offset)
	}
	keysTo(l, "pgdown")
	if got := selected(t, l); got != "item-009" {
		t.Errorf("pgdown selected %s, want a page of six further", got)
	}
	check("item-009")
	keysTo(l, "pgup")
	check("item-003")
	if l.offset != 3 {
		t.Errorf("the scroll position moved to %d while the selection stayed on the page", l.offset)
	}
}

// When a row does not fit, the free text gives way first, then short labels, then optional columns from the
// right, then the widest values; the first column and the titles are never cut, and the widths stay while a
// filter is typed.
func TestColumnsGiveWayInTheirOrder(t *testing.T) {
	l := filledList(t, nil)
	// width is the room of the table; the last column of the view belongs to the scroll bar.
	header := func(width int) string {
		view, _ := l.View(Styles{}, width+1, 7)
		return strings.TrimRight(strings.Split(view, "\n")[0], " ")
	}
	row := func(width int) string {
		view, _ := l.View(Styles{}, width+1, 7)
		return strings.TrimRight(strings.Split(view, "\n")[2], " ")
	}
	if got := header(80); got != "  NAME   STATE     SIZE  NOTE" {
		t.Errorf("titles are upper case: %q", got)
	}
	if got := row(80); got != "> basil  blooming    12  on the sill by the kitchen window" {
		t.Errorf("wide row = %q", got)
	}
	if got := row(43); got != "> basil  blooming    12  on the sill by th~" {
		t.Errorf("the free text gives way first: %q", got)
	}
	if got := row(37); got != "> basil  blooming    12  on the sill~" {
		t.Errorf("down to its floor: %q", got)
	}
	if got := row(34); got != "> basil  bl       12  on the sill~" {
		t.Errorf("then short labels: %q", got)
	}
	if got := row(31); got != "> basil  bl     on the sill by~" {
		t.Errorf("then the widest values: %q", got)
	}
	if got := row(25); got != "> basil  bl     on the s~" {
		t.Errorf("then the optional column: %q", got)
	}
	if got := header(21); got != "  NAME   STATE  NOTE" {
		t.Errorf("never below the titles: %q", got)
	}
	if got := row(12); !strings.HasPrefix(got, "> basil") {
		t.Errorf("the first column is cut: %q", got)
	}
	before := header(50)
	l.SetFilter("thyme")
	view, _ := l.View(Styles{}, 51, 4)
	if got := strings.TrimRight(strings.Split(view, "\n")[2], " "); got != before {
		t.Errorf("the widths change while filtering: %q, was %q", got, before)
	}
}

// An empty list says its sentence with the next step; a filter without match names the text and the key
// that clears it, in the key in force.
func TestEmptyListAndFilterWithoutMatch(t *testing.T) {
	l, _ := newSampleList(t, Styles{}, i18n.English, nil)
	view, targets := l.View(Styles{}, 60, 4)
	if !strings.Contains(view, "No plants yet; n adds one.") {
		t.Errorf("the empty list:\n%s", view)
	}
	if len(targets) != 1 || targets[0].Zone != ZoneRows || targets[0].Action != "" {
		t.Errorf("an empty list has only its free area: %+v", targets)
	}
	if err := l.SetItems(samplePlants()); err != nil {
		t.Fatal(err)
	}
	l.SetFilter("zzz")
	view, _ = l.View(Styles{}, 80, 5)
	if !strings.Contains(view, `No entry matches "zzz". esc clears the filter.`) || strings.Contains(view, "No plants") {
		t.Errorf("a filter without match:\n%s", view)
	}
	if open, handled := keysTo(l, "enter"); open != "" || !handled {
		t.Error("enter without a selection opened something")
	}
}

// SetEmpty sets the sentence of the empty list for its state; an empty text restores ListSpec.Empty, and the
// sentence of a filter without match stays the list's own.
func TestSetEmptyReplacesTheSentenceOfTheEmptyList(t *testing.T) {
	l, _ := newSampleList(t, Styles{}, i18n.English, nil)
	before, _ := l.View(Styles{}, 60, 4)
	l.SetEmpty("")
	if view, _ := l.View(Styles{}, 60, 4); view != before {
		t.Errorf("an empty text changed the view:\n%s\nwas\n%s", view, before)
	}
	l.SetEmpty("The vault is locked; u unlocks it.")
	view, _ := l.View(Styles{}, 60, 4)
	if !strings.Contains(view, "The vault is locked; u unlocks it.") || strings.Contains(view, "No plants") {
		t.Errorf("the set sentence:\n%s", view)
	}
	screen, _, ok := l.Overlay(Styles{}, sampleScreen(100, 30), 100, 30, Rect{Width: 100, Height: 30})
	if !ok || !strings.Contains(screen, "The vault is locked; u unlocks it.") {
		t.Errorf("the set sentence in the modal (ok %v):\n%s", ok, screen)
	}
	l.SetEmpty("Nothing\x1b[2J here\a")
	view, _ = l.View(Styles{}, 60, 4)
	if plain := ansi.Strip(view); strings.ContainsAny(plain, "\x1b\a") || !strings.Contains(plain, `Nothing\x1b[2J here\a`) {
		t.Errorf("control characters reached the screen: %q", plain)
	}
	long := strings.Repeat("The filter bar hides every entry; clear the period or the level. ", 3)
	l.SetEmpty(long)
	view, _ = l.View(Styles{}, 30, 12)
	if n := strings.Count(ansi.Strip(view), "filter bar"); n != 3 {
		t.Errorf("the long sentence was not wrapped:\n%s", view)
	}
	for _, line := range strings.Split(view, "\n") {
		if w := lipgloss.Width(line); w > 30 {
			t.Errorf("line of width %d > 30: %q", w, line)
		}
	}
	if err := l.SetItems(samplePlants()); err != nil {
		t.Fatal(err)
	}
	l.SetFilter("zzz")
	view, _ = l.View(Styles{}, 80, 5)
	if !strings.Contains(view, `No entry matches "zzz". esc clears the filter.`) || strings.Contains(view, "filter bar hides") {
		t.Errorf("a filter without match:\n%s", view)
	}
	if err := l.SetItems(nil); err != nil {
		t.Fatal(err)
	}
	l.SetFilter("")
	l.SetEmpty("")
	if view, _ = l.View(Styles{}, 60, 4); view != before {
		t.Errorf("SetEmpty(\"\") did not restore ListSpec.Empty:\n%s", view)
	}
}

// Control characters in cells, group keys and the typed filter never reach the terminal.
func TestListEscapesControlCharacters(t *testing.T) {
	for look, st := range looks(t) {
		l, _ := newSampleList(t, st, i18n.English, func(s *ListSpec) { s.SearchInBar = false })
		items := []ListItem{{ID: "a", Group: "g\x1b]0;title\x07", Cells: []string{"x\x1b[2J", "\x07bell", "1", "\x1b[31mred"}}}
		if err := l.SetItems(items); err != nil {
			t.Fatal(err)
		}
		l.SetGrouped(true)
		keysTo(l, "/")
		typeList(l, "x")
		l.query.runes = append(l.query.runes, '\x1b')
		view, _ := l.View(st, 80, 6)
		plain := ansi.Strip(view)
		if strings.ContainsAny(plain, "\x1b\x07") {
			t.Errorf("%s: a control character reached the screen: %q", look, plain)
		}
		for _, want := range []string{`x\x1b[2J`, `\abell`, `g\x1b]0;title\a`} {
			if !strings.Contains(plain, want) {
				t.Errorf("%s: %q is not shown escaped:\n%s", look, want, plain)
			}
		}
		for _, line := range strings.Split(view, "\n") {
			if w := ansi.StringWidth(line); w != 80 {
				t.Errorf("%s: a line is %d cells wide", look, w)
			}
		}
	}
}

// A click marks a row; only a double click opens it, whatever the focus. A group row
// folds at the first click, and a click while a filter is typed keeps the filter and stops typing.
func TestRowClickMarksThenOpens(t *testing.T) {
	l := filledList(t, nil)
	l.SetGrouped(true)
	l.Reset()
	double := false
	clickOn := func(item string, focused bool) (ItemID, bool) {
		_, targets := l.View(Styles{}, 60, 10)
		m := NewMouseMap(targets, true, nil)
		for _, tg := range targets {
			if tg.Item == item {
				r := m.Handle(click(tg.Rect.X+1, tg.Rect.Y))
				r.Double = double
				return clickFocused(l, r, focused)
			}
		}
		t.Fatalf("no target for %q", item)
		return "", false
	}
	if open, handled := clickOn("mint", true); open != "" || !handled || selected(t, l) != "mint" {
		t.Fatalf("the first click opened %q or did not mark: %s", open, selected(t, l))
	}
	for _, focused := range []bool{false, true} {
		if open, _ := clickOn("mint", focused); open != "" {
			t.Errorf("focused %v: a click on the marked row opened it", focused)
		}
		double = true
		if open, _ := clickOn("mint", focused); open != "mint" {
			t.Errorf("focused %v: the double click opened %q", focused, open)
		}
		double = false
	}
	clickOn(groupRef+"trees", true)
	if got := shownRows(l); got != "[herbs],basil,mint,thyme,[trees],[],fern" {
		t.Errorf("a click on a group row folds it: %s", got)
	}
	clickOn(groupRef+"trees", true)
	keysTo(l, "/")
	typeList(l, "a")
	if open, _ := clickOn("oak", true); open != "" || l.Searching() || l.Query() != "a" || selected(t, l) != "oak" {
		t.Errorf("a click while typing: open %q, searching %v, query %q", open, l.Searching(), l.Query())
	}
	if open, handled := clickFocused(l, MouseResult{Zone: ZoneRows, Handled: true}, true); open != "" || handled {
		t.Error("the free area is the application's, to focus the rows")
	}
	if _, handled := clickFocused(l, MouseResult{Item: "gone", Zone: ZoneRows, Action: "enter", Handled: true}, true); handled {
		t.Error("a target of an entry no longer shown acted")
	}
}

// Only a list with the focus draws the selection mark; the marked row stays and returns with the focus, the
// rows stay clickable, and the modal always draws the mark.
func TestSelectionMarkOnlyWithFocus(t *testing.T) {
	for name, st := range map[string]Styles{"dark": looks(t)["dark"], "noneascii": looks(t)["noneascii"], "asciidark": looks(t)["asciidark"]} {
		l, _ := newSampleList(t, st, i18n.English, nil)
		if err := l.SetItems(samplePlants()); err != nil {
			t.Fatal(err)
		}
		mark := st.SelectionMark()
		markedLine := func(width, height int) int {
			view, _ := l.View(st, width, height)
			at := -1
			for i, line := range strings.Split(ansi.Strip(view), "\n") {
				if strings.HasPrefix(line, ansi.Strip(mark)) {
					if at >= 0 {
						t.Fatalf("%s: two marks", name)
					}
					at = i
				}
			}
			return at
		}
		keysTo(l, "down")
		on := markedLine(70, 12)
		if on < 0 {
			t.Fatalf("%s: no mark with focus", name)
		}
		sel := selected(t, l)
		l.SetFocused(false)
		if markedLine(70, 12) != -1 {
			t.Errorf("%s: mark without focus", name)
		}
		if selected(t, l) != sel {
			t.Errorf("%s: selection lost without focus", name)
		}
		l.SetFocused(true)
		if got := markedLine(70, 12); got != on {
			t.Errorf("%s: mark at %d after focus, was %d", name, got, on)
		}
	}
}

// Rows without focus are clickable and markable; the first click marks and takes no action beyond that.
func TestRowClickWithoutFocusMarks(t *testing.T) {
	l := filledList(t, nil)
	l.SetFocused(false)
	_, targets := l.View(Styles{}, 60, 10)
	for _, tg := range targets {
		if tg.Item == "mint" {
			m := NewMouseMap(targets, true, nil)
			if open, handled := l.Click(m.Handle(click(tg.Rect.X+1, tg.Rect.Y))); open != "" || !handled || selected(t, l) != "mint" {
				t.Fatalf("click without focus: open %q handled %v marked %q", open, handled, selected(t, l))
			}
			return
		}
	}
	t.Fatal("no target for mint")
}

// The selection stays inside the window without focus, and a new list has the focus.
func TestUnfocusedKeepsSelectionInView(t *testing.T) {
	l := filledList(t, nil)
	if !l.focused {
		t.Fatal("a new list has no focus")
	}
	l.SetFocused(false)
	keysTo(l, "down", "down", "down")
	view, _ := l.View(Styles{}, 60, 3)
	if strings.Count(view, "\n") != 2 || !strings.Contains(view, string(selected(t, l))) {
		t.Fatalf("the marked row %q is not in the unfocused view: %q", selected(t, l), view)
	}
	l.SetFocused(true)
	view, _ = l.View(Styles{}, 60, 3)
	if !strings.Contains(view, string(selected(t, l))) {
		t.Errorf("the marked row %q is not in view: %q", selected(t, l), view)
	}
}

// Every control the list and its filter bar draw has a target, and a click on it does what its key does: a
// row and a group row the enter key, the search line and the search field the search key, a field and a value
// of the open list the enter key of the bar.
func TestEveryControlHasATarget(t *testing.T) {
	st := looks(t)["noneascii"]
	l, keys := newSampleList(t, st, i18n.English, nil)
	if err := l.SetItems(samplePlants()); err != nil {
		t.Fatal(err)
	}
	l.SetGrouped(true)
	keysTo(l, "/")
	typeList(l, "e")
	view, targets := l.View(st, 70, 12)
	rows := strings.Split(ansi.Strip(view), "\n")
	byRow := map[int]Target{}
	for _, tg := range targets {
		if tg.Action != "" {
			byRow[tg.Rect.Y] = tg
		}
	}
	if tg, ok := byRow[0]; !ok || tg.Action != "search" || !strings.HasPrefix(rows[1], "| e") {
		t.Errorf("the search field has no search target: %+v, %q", tg, rows[1])
	}
	for y, line := range rows[5:] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		tg, ok := byRow[y+5]
		if !ok || tg.Action != "enter" || tg.Item == "" {
			t.Errorf("row %q has no target", line)
		}
	}
	m := NewMouseMap(targets, true, nil)
	for _, tg := range targets[1:] {
		if tg.selection != nil || tg.line != nil {
			continue
		}
		if got := m.Handle(click(tg.Rect.X, tg.Rect.Y)); got.Action != tg.Action || got.Item != tg.Item {
			t.Errorf("a click at %d,%d reports %+v, want %+v", tg.Rect.X, tg.Rect.Y, got, tg)
		}
		if tg.Action != "" && !keys.Is(press(keys.Actions()[keys.index[tg.Action]].DefaultKeys[0]), tg.Action, InputNavigation) {
			t.Errorf("target action %q is no key of the table", tg.Action)
		}
	}

	bl, _ := newSampleList(t, st, i18n.English, func(s *ListSpec) { s.SearchInBar = true })
	bar := sampleBar(t, keys, i18n.English, bl)
	view, barTargets := bar.View(st, 80)
	line := strings.Split(view, "\n")[1] // the row of the fields and of the search text
	fields := 0
	for _, tg := range barTargets {
		cells := ansi.Cut(ansi.Strip(line), tg.Rect.X, tg.Rect.X+tg.Rect.Width)
		switch {
		case strings.HasPrefix(tg.Item, fieldRef):
			fields++
			if tg.Action != "enter" || !strings.Contains(cells, ":") {
				t.Errorf("field target %+v covers %q", tg, cells)
			}
		case tg.Action == "search":
			if !strings.Contains(cells, "Search…") {
				t.Errorf("search target covers %q", cells)
			}
		case tg.Action != "" || tg.Item != "":
			t.Errorf("unexpected bar target %+v", tg)
		}
	}
	if fields != 2 {
		t.Errorf("%d field targets for two fields:\n%s", fields, line)
	}
	if open, handled := clickFocused(bl, NewMouseMap(barTargets, true, nil).Handle(click(75, 0)), false); open != "" || !handled || !bl.Searching() {
		t.Error("a click on the search field does not start the search")
	}
	bar.Focus(false)
	keysTo2(bar, "enter")
	list, listTargets := bar.ValueList(st, 80, 24)
	if len(listTargets) != 1+2 || !strings.Contains(list, "Kind") || !strings.Contains(list, "None") {
		t.Errorf("the value list has %d targets:\n%s", len(listTargets), list)
	}
	for _, tg := range listTargets[1:] { // the first is the panel
		if tg.Action != "enter" || !strings.HasPrefix(tg.Item, optionRef) {
			t.Errorf("value target %+v", tg)
		}
	}
}

// clickFocused hands the list a click after it says whether the rows had the focus before it.
func clickFocused(l *List, r MouseResult, focused bool) (ItemID, bool) {
	l.SetFocused(focused)
	return l.Click(r)
}

func tickList(t *testing.T, edit func(*ListSpec)) *List {
	t.Helper()
	l := filledList(t, func(s *ListSpec) {
		s.Ticks = true
		if edit != nil {
			edit(s)
		}
	})
	l.SetGrouped(true)
	l.Reset()
	return l
}

func ticks(l *List) string {
	ids := l.Ticked()
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = string(id)
	}
	return strings.Join(out, ",")
}

func TestNewListTicksNeedAToggleAction(t *testing.T) {
	keys := sampleKeymap(t, CharsetUnicode)
	text := newTranslator(t, i18n.English, listCatalogs(), keys)
	cases := map[string]func(*ListSpec){
		"no toggle key":      func(s *ListSpec) { s.Keys.Toggle = "" },
		"unknown toggle key": func(s *ListSpec) { s.Keys.Toggle = "gone" },
		"shared toggle key":  func(s *ListSpec) { s.Keys.Toggle = s.Keys.Enter },
	}
	for name, edit := range cases {
		spec := ListSpec{Columns: sampleColumns(), Keys: sampleListKeys(), Empty: "list.empty", Ticks: true}
		edit(&spec)
		if _, err := NewList(spec, keys, text); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	spec := ListSpec{Columns: sampleColumns(), Keys: sampleListKeys(), Empty: "list.empty", AllRow: true}
	if _, err := NewList(spec, keys, text); err == nil {
		t.Error("the row of all without tick boxes was accepted")
	}
	spec = ListSpec{Columns: sampleColumns(), Keys: sampleListKeys(), Empty: "list.empty"}
	spec.Keys.Toggle = ""
	if _, err := NewList(spec, keys, text); err != nil {
		t.Errorf("a list without tick boxes needs no toggle key: %v", err)
	}
}

func TestTicksOfEntries(t *testing.T) {
	l := tickList(t, nil)
	keysTo(l, "space", "down", "down", "down", "down", "space")
	if got := ticks(l); got != "basil,oak" {
		t.Fatalf("ticked = %q, want basil,oak", got)
	}
	if err := l.SetTicked([]ItemID{"mint", "nope"}); err == nil || ticks(l) != "basil,oak" {
		t.Errorf("an unknown ID was accepted or changed the ticks: %v, %q", err, ticks(l))
	}
	if err := l.SetTicked([]ItemID{"fern", "basil"}); err != nil || ticks(l) != "basil,fern" {
		t.Errorf("SetTicked: %v, %q (the order is the one of the entries)", err, ticks(l))
	}
	items := samplePlants()[:4]
	items[0].Cells[3] = "changed"
	if err := l.SetItems(items); err != nil || ticks(l) != "basil" {
		t.Errorf("SetItems keeps known ticks and drops vanished ones: %v, %q", err, ticks(l))
	}
	l.Select("basil")
	if got, ok := l.Current(); !ok || got.ID != "basil" || got.Cells[3] != "changed" {
		t.Errorf("Current = %+v, %v", got, ok)
	}
	keysTo(l, "up")
	if _, ok := l.Current(); ok {
		t.Error("a group row is the current entry")
	}
	plain := filledList(t, nil)
	if _, handled := keysTo(plain, "space"); handled || ticks(plain) != "" {
		t.Error("the toggle key acted in a list without tick boxes")
	}
}

func TestGroupToggleSequenceReturnsToThePartialSelection(t *testing.T) {
	l := tickList(t, nil)
	l.SetTicked([]ItemID{"basil"})
	keysTo(l, "up")
	if l.mark().group != "herbs" {
		t.Fatalf("not on the group row: %+v", l.mark())
	}
	want := []string{"basil,mint,thyme", "", "basil", "basil,mint,thyme", "", "basil"}
	for i, w := range want {
		keysTo(l, "space")
		if got := ticks(l); got != w {
			t.Fatalf("toggle %d: ticked %q, want %q", i+1, got, w)
		}
	}
	// Without a partial selection the group alternates between all and none.
	l = tickList(t, nil)
	keysTo(l, "up")
	for i, w := range []string{"basil,mint,thyme", "", "basil,mint,thyme", ""} {
		keysTo(l, "space")
		if got := ticks(l); got != w {
			t.Fatalf("plain toggle %d: ticked %q, want %q", i+1, got, w)
		}
	}
	// A single toggle in the group forgets the partial selection: the basil that is back in the memory
	// would otherwise return after none.
	l = tickList(t, nil)
	l.SetTicked([]ItemID{"basil"})
	keysTo(l, "up", "space", "space", "down", "space", "space", "up", "space")
	if got := ticks(l); got != "basil,mint,thyme" {
		t.Errorf("after a single toggle the next step from none is all: %q", got)
	}
	// SetTicked and SetItems forget it too.
	for _, forget := range []func(){func() { l.SetTicked([]ItemID{}) }, func() { l.SetItems(samplePlants()) }} {
		l = tickList(t, nil)
		l.SetTicked([]ItemID{"basil"})
		keysTo(l, "up", "space", "space")
		forget()
		keysTo(l, "space")
		if got := ticks(l); got != "basil,mint,thyme" {
			t.Errorf("the memory outlived a change of the ticks: %q", got)
		}
	}
}

func TestGroupToggleActsOnShownEntriesOnly(t *testing.T) {
	l := tickList(t, nil)
	l.SetTicked([]ItemID{"mint"})
	l.SetFilter("blooming") // basil and thyme of herbs
	if got := shownRows(l); got != "[herbs],basil,thyme" {
		t.Fatalf("rows = %s", got)
	}
	st := looks(t)["noneascii"]
	if view, _ := l.View(st, 60, 8); strings.Contains(ansi.Strip(view), "[-]") {
		t.Errorf("the box counts the shown entries, none of which is ticked:\n%s", ansi.Strip(view))
	}
	keysTo(l, "up", "space")
	if got := ticks(l); got != "basil,mint,thyme" {
		t.Errorf("filtered toggle ticked %q", got)
	}
	keysTo(l, "space")
	if got := ticks(l); got != "mint" {
		t.Errorf("filtered toggle back left %q; the hidden mint stays", got)
	}
}

func TestTickBoxesShowThreeStatesWithoutColour(t *testing.T) {
	for _, name := range []string{"noneascii", "mono"} {
		st := looks(t)[name]
		l := tickList(t, nil)
		row := func() string {
			view, _ := l.View(st, 60, 12)
			return strings.Split(ansi.Strip(view), "\n")[2]
		}
		if got := row(); !strings.Contains(got, "[ ] ") {
			t.Errorf("%s: none: %q", name, got)
		}
		l.SetTicked([]ItemID{"basil"})
		if got := row(); !strings.Contains(got, "[-] ") {
			t.Errorf("%s: some: %q", name, got)
		}
		l.SetTicked([]ItemID{"basil", "mint", "thyme"})
		if got := row(); !strings.Contains(got, "[x] ") {
			t.Errorf("%s: all: %q", name, got)
		}
		view := ansi.Strip(func() string { v, _ := l.View(st, 60, 12); return v }())
		if !strings.Contains(view, "[x] basil") || !strings.Contains(view, "[ ] oak") {
			t.Errorf("%s: entries:\n%s", name, view)
		}
	}
}

func TestClickOnTitleFoldsAndClickOnBoxTicks(t *testing.T) {
	// ClickOpens changes neither the fold of a group nor the toggle of a tick box.
	for _, opens := range []bool{false, true} {
		l := tickList(t, func(s *ListSpec) { s.ClickOpens = opens })
		l.SetTicked([]ItemID{"basil"})
		at := func(item string) (Target, *MouseMap) {
			_, targets := l.View(Styles{}, 60, 12)
			for i := len(targets) - 1; i >= 0; i-- {
				if targets[i].Item == item {
					return targets[i], NewMouseMap(targets, true, nil)
				}
			}
			t.Fatalf("no target for %q", item)
			return Target{}, nil
		}
		tg, m := at(groupRef + "herbs")
		if _, handled := l.Click(m.Handle(click(tg.Rect.X+30, tg.Rect.Y))); !handled || shownRows(l) != "[herbs],[trees],oak,[],fern" || ticks(l) != "basil" {
			t.Fatalf("a click on the title: rows %s, ticks %q", shownRows(l), ticks(l))
		}
		tg, m = at(tickRef + groupRef + "herbs")
		if _, handled := l.Click(m.Handle(click(tg.Rect.X+1, tg.Rect.Y))); !handled {
			t.Fatal("the click on the group box was not handled")
		}
		if ticks(l) != "basil,mint,thyme" || shownRows(l) != "[herbs],[trees],oak,[],fern" {
			t.Errorf("a click on the group box: ticks %q, rows %s (it ticks the folded entries too and folds nothing)", ticks(l), shownRows(l))
		}
		if _, handled := l.Click(m.Handle(click(tg.Rect.X+2, tg.Rect.Y))); !handled || ticks(l) != "" {
			t.Errorf("the second click on the box: ticks %q", ticks(l))
		}
		l.SetFocused(true)
		tg, m = at(tickRef + "oak")
		if open, _ := l.Click(m.Handle(click(tg.Rect.X, tg.Rect.Y))); open != "" || ticks(l) != "oak" {
			t.Errorf("a click on the box of an entry: open %q, ticks %q", open, ticks(l))
		}
		if open, _ := l.Click(m.Handle(click(tg.Rect.X+2, tg.Rect.Y))); open != "" || ticks(l) != "" {
			t.Errorf("a click on the box of the marked entry opened it or did not toggle: open %q, ticks %q", open, ticks(l))
		}
	}
}

func TestRowOfAllActsAcrossGroups(t *testing.T) {
	for _, lang := range []struct {
		lang i18n.Lang
		word string
	}{{i18n.English, "all (5)"}, {i18n.German, "alle (5)"}} {
		l, _ := newSampleList(t, Styles{}, lang.lang, func(s *ListSpec) { s.Ticks, s.AllRow = true, true })
		l.SetItems(samplePlants())
		l.SetGrouped(true)
		l.Reset()
		view, _ := l.View(Styles{}, 60, 12)
		if !strings.Contains(view, "[ ] "+lang.word) {
			t.Errorf("%s: no row of all:\n%s", lang.lang, view)
		}
		if got := shownRows(l); got != "*,[herbs],basil,mint,thyme,[trees],oak,[],fern" {
			t.Fatalf("rows = %s", got)
		}
	}
	l := tickList(t, func(s *ListSpec) { s.AllRow = true })
	l.SetTicked([]ItemID{"oak"})
	keysTo(l, "up", "up")
	if !l.mark().all {
		t.Fatalf("not on the row of all: %+v", l.mark())
	}
	for i, w := range []string{"basil,mint,oak,thyme,fern", "", "oak", "basil,mint,oak,thyme,fern"} {
		keysTo(l, "space")
		if got := ticks(l); got != w {
			t.Fatalf("toggle %d: %q, want %q", i+1, got, w)
		}
	}
	keysTo(l, "left", "enter")
	if shownRows(l) != "*,[herbs],basil,mint,thyme,[trees],oak,[],fern" {
		t.Errorf("left or enter folded something on the row of all: %s", shownRows(l))
	}
	if _, ok := l.Selected(); ok {
		t.Error("the row of all is an entry")
	}
	l.SetFilter("zzz")
	if shownRows(l) != "" {
		t.Errorf("rows %s with no match", shownRows(l))
	}
}

func TestNarrowTerminalKeepsOnlyTheID(t *testing.T) {
	keys := sampleKeymap(t, CharsetUnicode)
	spec := ListSpec{Keys: sampleListKeys(), Empty: "list.empty", Ticks: true, Columns: []Column{
		{Title: "col.name"}, {Title: "col.note", Flex: true, Optional: true},
	}}
	l, err := NewList(spec, keys, newTranslator(t, i18n.English, listCatalogs(), keys))
	if err != nil {
		t.Fatal(err)
	}
	l.SetItems([]ListItem{{ID: "installation-checker", Cells: []string{"installation-checker", "checks the installation"}}})
	row := func(width int) string {
		view, _ := l.View(Styles{}, width, 4)
		return strings.TrimRight(strings.Split(view, "\n")[2], " ")
	}
	if got := row(60); got != "> [ ] installation-checker  checks the installation" {
		t.Errorf("wide: %q", got)
	}
	if got := row(27); got != "> [ ] installation-checker" {
		t.Errorf("narrow keeps the ID whole and drops the description: %q", got)
	}
	view, _ := l.View(Styles{}, 27, 3)
	if strings.Contains(view, "NOTE") {
		t.Errorf("the title of the dropped column stays:\n%s", view)
	}
}

// sampleGroups describes the herbs and the trees; the entries without a group stay undescribed.
func sampleGroups() []ListGroup {
	return []ListGroup{
		{Key: "herbs", Title: "Kitchen herbs", Cells: []string{"", "2/3 blooming", "50", "mostly sunny"}},
		{Key: "trees", Title: "Big trees", Cells: []string{"", "resting", "1200"}},
	}
}

func groupedList(t *testing.T, edit func(*ListSpec)) *List {
	t.Helper()
	l := filledList(t, edit)
	if err := l.SetGroups(sampleGroups()); err != nil {
		t.Fatal(err)
	}
	l.SetGrouped(true)
	return l
}

func TestGroupRowShowsItsCellsFlushWithTheEntries(t *testing.T) {
	l := groupedList(t, nil)
	view, _ := l.View(Styles{}, 90, 12)
	lines := strings.Split(ansi.Strip(view), "\n")
	var group, entry string
	for _, ln := range lines {
		switch {
		case strings.Contains(ln, "Kitchen herbs"):
			group = ln
		case strings.Contains(ln, "basil"):
			entry = ln
		}
	}
	if group == "" || entry == "" {
		t.Fatalf("rows are missing:\n%s", view)
	}
	if !strings.Contains(group, "(3)") || !strings.Contains(group, "2/3 blooming") || !strings.Contains(group, "mostly sunny") {
		t.Errorf("the group row lacks its title, count or cells: %q", group)
	}
	for _, pair := range [][2]string{{"2/3 blooming", "blooming"}, {"mostly sunny", "on the sill"}} {
		if strings.Index(group, pair[0]) != strings.Index(entry, pair[1]) {
			t.Errorf("%q is not flush with %q:\n%q\n%q", pair[0], pair[1], group, entry)
		}
	}
	if strings.Index(group, "50") < strings.Index(group, "2/3") || !strings.Contains(group, " 50  ") {
		t.Errorf("the right aligned size is out of place: %q", group)
	}
	// The first cell is the group head's column and not shown.
	l2 := groupedList(t, nil)
	if err := l2.SetGroups([]ListGroup{{Key: "herbs", Cells: []string{"HIDDEN", "x"}}}); err != nil {
		t.Fatal(err)
	}
	if v, _ := l2.View(Styles{}, 90, 12); strings.Contains(v, "HIDDEN") {
		t.Error("the first cell of a group is shown")
	}
	// An undescribed group looks as before.
	if !strings.Contains(strings.Join(lines, "\n"), "v # unsorted (1)") {
		t.Errorf("the group without description changed:\n%s", view)
	}
}

func TestSetGroupsKeepsFoldTicksAndMarkByKey(t *testing.T) {
	l := tickList(t, nil)
	l.SetGrouped(true)
	if err := l.SetGroups(sampleGroups()); err != nil {
		t.Fatal(err)
	}
	// Tick basil alone, then step the herbs group to all and none so it remembers the partial selection.
	l.Select("basil")
	l.Act("toggle")
	keysTo(l, "up")
	if k, ok := l.SelectedGroup(); !ok || k != "herbs" {
		t.Fatalf("the herbs row is not marked: %q %v", k, ok)
	}
	l.Act("toggle")
	l.Act("toggle")
	memory := l.memory[tickScope{group: "herbs"}].ids
	if len(memory) != 1 {
		t.Fatalf("the partial selection is %v", memory)
	}
	keysTo(l, "enter")
	if !l.folded["herbs"] {
		t.Fatal("herbs are not folded")
	}
	if err := l.SetGroups([]ListGroup{{Key: "herbs", Title: "Zzz last by title", Cells: []string{"", "new"}},
		{Key: "trees", Title: "Aaa first"}}); err != nil {
		t.Fatal(err)
	}
	if !l.folded["herbs"] || len(l.memory[tickScope{group: "herbs"}].ids) != 1 {
		t.Error("a new title lost the fold state or the partial selection")
	}
	if k, ok := l.SelectedGroup(); !ok || k != "herbs" {
		t.Errorf("a new title lost the mark: %q %v", k, ok)
	}
	if got := shownRows(l); got != "[trees],oak,[herbs],[],fern" {
		t.Errorf("rows by title = %s", got)
	}
	if err := l.SetGroups(nil); err != nil {
		t.Fatal(err)
	}
	if got := shownRows(l); got != "[herbs],[trees],oak,[],fern" {
		t.Errorf("without descriptions the order follows the keys: %s", got)
	}
	if k, ok := l.SelectedGroup(); !ok || k != "herbs" {
		t.Errorf("dropping the descriptions lost the mark: %q %v", k, ok)
	}
}

func TestGroupsStandInTitleOrderWithTheKeylessLast(t *testing.T) {
	l := groupedList(t, nil)
	if err := l.SetGroups([]ListGroup{{Key: "herbs", Title: "Zeta"}, {Key: "trees", Title: "Alpha"}, {Key: "unused", Title: "Aaa"}}); err != nil {
		t.Fatal(err)
	}
	if got := shownRows(l); got != "[trees],oak,[herbs],basil,mint,thyme,[],fern" {
		t.Errorf("rows = %s", got)
	}
}

func TestSelectedGroup(t *testing.T) {
	l := groupedList(t, func(s *ListSpec) { s.Ticks, s.AllRow = true, true })
	l.Reset()
	l.Act("first")
	if k, ok := l.SelectedGroup(); ok || k != "" {
		t.Errorf("the row of all is a group: %q %v", k, ok)
	}
	if _, ok := l.Selected(); ok {
		t.Error("the row of all is an entry")
	}
	l.Act("down")
	if k, ok := l.SelectedGroup(); !ok || k != "trees" {
		t.Errorf("group row: %q %v", k, ok)
	}
	if _, ok := l.Selected(); ok {
		t.Error("Selected is not empty on a group row")
	}
	if _, ok := l.Current(); ok {
		t.Error("Current is not empty on a group row")
	}
	l.Act("down")
	if k, ok := l.SelectedGroup(); ok {
		t.Errorf("an entry is a group: %q", k)
	}
	l.Act("last")
	l.Act("up")
	if k, ok := l.SelectedGroup(); !ok || k != "" {
		t.Errorf("the group without key: %q %v", k, ok)
	}
	empty := filledList(t, nil)
	empty.SetItems(nil)
	if _, ok := empty.SelectedGroup(); ok {
		t.Error("an empty list marks a group")
	}
}

func TestFilterIgnoresGroupTitlesAndCells(t *testing.T) {
	l := groupedList(t, nil)
	for _, q := range []string{"Kitchen herbs", "2/3", "mostly sunny", "big trees"} {
		l.SetFilter(q)
		if got := shownRows(l); got != "" {
			t.Errorf("filter %q hit a group: %s", q, got)
		}
	}
}

func TestSetGroupsRejectsBrokenGroupsAndChangesNothing(t *testing.T) {
	for name, groups := range map[string][]ListGroup{
		"empty key":      {{Key: ""}},
		"control key":    {{Key: "a\x1b"}},
		"duplicate key":  {{Key: "a"}, {Key: "a"}},
		"too many cells": {{Key: "a", Cells: []string{"", "", "", "", ""}}},
	} {
		l := groupedList(t, nil)
		before, _ := l.View(Styles{}, 90, 12)
		if err := l.SetGroups(groups); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if after, _ := l.View(Styles{}, 90, 12); after != before {
			t.Errorf("%s: the rejected call changed the list", name)
		}
	}
	l := groupedList(t, nil)
	if err := l.SetGroups([]ListGroup{{Key: "nothing here", Title: "Ghost", Cells: []string{"", "x"}}}); err != nil {
		t.Errorf("a description without entries is rejected: %v", err)
	}
	if v, _ := l.View(Styles{}, 90, 12); strings.Contains(v, "Ghost") {
		t.Error("a group without entries is drawn")
	}
}

func TestGroupTitleAndCellsAreEscaped(t *testing.T) {
	for look, st := range looks(t) {
		l := groupedList(t, nil)
		if err := l.SetGroups([]ListGroup{{Key: "herbs", Title: "t\x1b]0;x\x07", Cells: []string{"", "\x07bell", "1", "\x1b[31mred"}}}); err != nil {
			t.Fatal(err)
		}
		view, _ := l.View(st, 90, 12)
		plain := ansi.Strip(view)
		if strings.ContainsAny(plain, "\x1b\x07") {
			t.Errorf("%s: a control character reached the screen: %q", look, plain)
		}
		for _, want := range []string{`t\x1b]0;x\a`, `\abell`, `\x1b[31mred`} {
			if !strings.Contains(plain, want) {
				t.Errorf("%s: %q is not shown escaped:\n%s", look, want, plain)
			}
		}
		for _, line := range strings.Split(view, "\n") {
			if w := ansi.StringWidth(line); w != 90 {
				t.Errorf("%s: a line is %d cells wide", look, w)
			}
		}
	}
}

func TestGroupCellsStepDownLikeTheEntries(t *testing.T) {
	l := groupedList(t, nil)
	view, _ := l.View(Styles{}, 40, 12)
	plain := ansi.Strip(view)
	for _, ln := range strings.Split(plain, "\n") {
		if strings.Contains(ln, "Big trees") && !strings.Contains(ln, "re") {
			t.Errorf("short label missing: %q", ln)
		}
	}
	if !strings.Contains(plain, "Kitchen herbs (3)") {
		t.Errorf("the group head was cut:\n%s", plain)
	}
}

func goldenGroupedList(t *testing.T, st Styles) *List {
	t.Helper()
	l, _ := newSampleList(t, st, i18n.English, func(s *ListSpec) { s.Ticks, s.AllRow = true, true })
	if err := l.SetItems(samplePlants()); err != nil {
		t.Fatal(err)
	}
	if err := l.SetGroups(sampleGroups()); err != nil {
		t.Fatal(err)
	}
	l.SetGrouped(true)
	l.Select("mint")
	return l
}

func TestGoldenListGroups(t *testing.T) {
	for _, tt := range []struct {
		name, look string
		w, h       int
	}{
		{"listgroups.narrow.golden", "noneascii", 44, 12},
		{"listgroups.wide.golden", "noneascii", 100, 12},
		{"listgroups.wide.dark.golden", "dark", 100, 12},
	} {
		t.Run(tt.name, func(t *testing.T) {
			st := looks(t)[tt.look]
			l := goldenGroupedList(t, st)
			out, _ := l.View(st, tt.w, tt.h)
			checkGolden(t, tt.name, out+"\n")
		})
	}
}

// modalSpec is a pick list with search, ticks, a title and two buttons: enter takes, back drops, and reload
// is an action of the application.
func modalSpec(s *ListSpec) {
	s.Search, s.Keys.Search = SearchAsTyped, ""
	s.Ticks = true
	s.Title = "m.title"
	s.Buttons = []FormButton{{Action: "enter", Label: "m.take", Primary: true}, {Action: "reload", Label: "m.reload"},
		{Action: "back", Label: "m.drop"}}
}

func modalCatalogs() i18n.Catalogs[TextID] {
	c := listCatalogs()
	c[i18n.English]["m.title"] = "Pick plants"
	c[i18n.English]["m.take"] = "take"
	c[i18n.English]["m.reload"] = "reload"
	c[i18n.English]["m.drop"] = "drop"
	return c
}

func newModalList(t *testing.T, st Styles, n int, edit func(*ListSpec)) *List {
	t.Helper()
	keys := sampleKeymap(t, st.Charset())
	spec := ListSpec{Columns: sampleColumns(), Keys: sampleListKeys(), Empty: "list.empty"}
	modalSpec(&spec)
	if edit != nil {
		edit(&spec)
	}
	l, err := NewList(spec, keys, newTranslator(t, i18n.English, modalCatalogs(), keys))
	if err != nil {
		t.Fatal(err)
	}
	items := samplePlants()
	for i := len(items); i < n; i++ {
		id := fmt.Sprintf("plant%02d", i)
		items = append(items, ListItem{ID: ItemID(id), Cells: []string{id, "resting", "1", "extra"}})
	}
	if err := l.SetItems(items); err != nil {
		t.Fatal(err)
	}
	return l
}

func clickTargets(targets []Target, x, y int) MouseResult {
	return NewMouseMap(targets, true, nil).Handle(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

// frameRows are the plain rows of view and the rows of the frame in it.
func frameRows(view string) (rows []string, top, bottom int) {
	rows = strings.Split(ansi.Strip(view), "\n")
	top, bottom = -1, -1
	for i, r := range rows {
		if strings.Contains(r, "╭") && top < 0 {
			top = i
		}
		if strings.Contains(r, "╰") {
			bottom = i
		}
	}
	return rows, top, bottom
}

// The modal draws the selection mark whether or not SetFocused was called with false.
func TestListModalAlwaysDrawsMark(t *testing.T) {
	st := looks(t)["noneascii"]
	l := newModalList(t, st, 5, nil)
	l.SetFocused(false)
	view, _, ok := l.Overlay(st, sampleScreen(100, 30), 100, 30, Rect{Y: 3, Width: 100, Height: 26})
	if !ok || !strings.Contains(ansi.Strip(view), ansi.Strip(st.SelectionMark())) {
		t.Fatalf("the modal draws no mark (ok %v)", ok)
	}
}

func TestListModalIsCentredWithTitleAndSearchFirst(t *testing.T) {
	st := looks(t)["dark"]
	l := newModalList(t, st, 5, nil)
	room := Rect{Y: 3, Width: 100, Height: 26}
	view, _, ok := l.Overlay(st, sampleScreen(100, 30), 100, 30, room)
	if !ok {
		t.Fatal("the modal does not fit 100x30")
	}
	rows, top, bottom := frameRows(view)
	if len(rows) != 30 || top < 0 || bottom < 0 {
		t.Fatalf("%d rows, frame %d-%d", len(rows), top, bottom)
	}
	if abs((top-room.Y)-(room.Y+room.Height-1-bottom)) > 1 {
		t.Errorf("frame rows %d-%d are not centred in %+v", top, bottom, room)
	}
	left := strings.Index(rows[top], "╭")
	if abs(left-(100-left-lipgloss.Width(rows[top][left:strings.Index(rows[top], "╮")+len("╮")]))) > 1 {
		t.Errorf("not centred in width:\n%s", rows[top])
	}
	if !strings.Contains(rows[top], "Pick plants") {
		t.Errorf("no title in the frame: %q", rows[top])
	}
	if !strings.Contains(rows[top+2], "Search") {
		t.Errorf("the search field is not the first row: %q", rows[top+2])
	}
	if !strings.Contains(rows[top+4], "NAME") {
		t.Errorf("the titles do not follow the search and its frame: %q", rows[top+4])
	}
	if !strings.HasPrefix(rows[0], "Garden") || strings.Contains(view[:strings.Index(view, "\n")], "\x1b[31m") {
		t.Errorf("the screen is not kept dimmed and without colours")
	}
}

func TestListModalTypingFiltersAndTicksWork(t *testing.T) {
	st := looks(t)["dark"]
	l := newModalList(t, st, 5, nil)
	room := Rect{Width: 100, Height: 30}
	for _, r := range "ba" {
		l.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	view, targets, _ := l.Overlay(st, sampleScreen(100, 30), 100, 30, room)
	if !strings.Contains(view, "basil") || strings.Contains(view, "thyme") {
		t.Errorf("typing does not filter:\n%s", view)
	}
	// Toggle ticks the marked entry.
	if _, handled := l.Act("toggle"); !handled || len(l.Ticked()) != 1 || l.Ticked()[0] != "basil" {
		t.Fatalf("toggle ticked %v", l.Ticked())
	}
	// A click on the box of a row ticks it, found through the targets of the modal.
	var box Target
	for _, tg := range targets {
		if tg.Item == tickRef+"basil" {
			box = tg
		}
	}
	if box.Item == "" {
		t.Fatal("no tick box target")
	}
	res := clickTargets(targets, box.Rect.X+1, box.Rect.Y)
	if res.Item != tickRef+"basil" || res.Action != "toggle" {
		t.Fatalf("click on the box reports %+v", res)
	}
	l.Click(res)
	if len(l.Ticked()) != 0 {
		t.Errorf("the click on the box left %v ticked", l.Ticked())
	}
}

func TestListModalButtonClickActsLikeItsKey(t *testing.T) {
	st := looks(t)["dark"]
	l := newModalList(t, st, 5, nil)
	_, targets, ok := l.Overlay(st, sampleScreen(100, 30), 100, 30, Rect{Width: 100, Height: 30})
	if !ok {
		t.Fatal("no modal")
	}
	byAction := map[ActionID]Target{}
	for _, tg := range targets {
		if strings.HasPrefix(tg.Item, listButtonRef) {
			byAction[tg.Action] = tg
		}
	}
	if len(byAction) != 3 {
		t.Fatalf("%d button targets", len(byAction))
	}
	press := func(a ActionID) MouseResult {
		tg := byAction[a]
		return clickTargets(targets, tg.Rect.X, tg.Rect.Y)
	}
	// Enter is a list key: the click opens the marked entry as the key does.
	res := press("enter")
	if res.Action != "enter" {
		t.Fatalf("the click reports %+v", res)
	}
	if open, handled := l.Click(res); open != "basil" || !handled {
		t.Errorf("enter button gave %q, %v", open, handled)
	}
	// An action of the application comes back unhandled and the result names it.
	res = press("reload")
	if open, handled := l.Click(res); open != "" || handled || res.Action != "reload" {
		t.Errorf("reload button gave %q, %v, action %q", open, handled, res.Action)
	}
	// Back clears a filter first, then is left to the application.
	l.SetFilter("oak")
	res = press("back")
	if _, handled := l.Click(res); !handled || l.Query() != "" {
		t.Errorf("back button did not clear the filter: %q", l.Query())
	}
	if _, handled := l.Click(res); handled {
		t.Error("back without a filter is left to the application")
	}
	if _, handled := l.Click(MouseResult{Handled: true, Item: listButtonRef + "9"}); handled {
		t.Error("a button that is not there acts")
	}
}

func TestListModalTargetsAreTheModalsAndOffset(t *testing.T) {
	st := looks(t)["dark"]
	l := newModalList(t, st, 5, nil)
	room := Rect{X: 10, Y: 3, Width: 80, Height: 26}
	view, targets, _ := l.Overlay(st, sampleScreen(100, 30), 100, 30, room)
	rows, top, bottom := frameRows(view)
	frame := overlayFrame(t, view)
	for _, tg := range targets {
		r := tg.Rect
		if r.X <= frame.X || r.X+r.Width > frame.X+frame.Width-1 || r.Y < top || r.Y+r.Height > bottom {
			t.Errorf("target %+v lies outside the frame (%+v, rows %d-%d)", tg, frame, top, bottom)
		}
	}
	// Nothing outside the frame is a target, and the drawn buttons lie under their targets.
	if res := clickTargets(targets, 0, 0); res.Handled {
		t.Errorf("the screen behind takes a click: %+v", res)
	}
	for _, tg := range targets {
		if strings.HasPrefix(tg.Item, listButtonRef) {
			text := ansi.Strip(rows[tg.Rect.Y])
			if !strings.Contains(text[tg.Rect.X:], "take") && !strings.Contains(text[tg.Rect.X:], "drop") && !strings.Contains(text[tg.Rect.X:], "reload") {
				t.Errorf("target %+v is not on a button: %q", tg, text)
			}
		}
	}
}

func TestListModalNamesNoActionTwice(t *testing.T) {
	st := looks(t)["dark"]
	l := newModalList(t, st, 5, nil)
	view, _, _ := l.Overlay(st, sampleScreen(100, 30), 100, 30, Rect{Width: 100, Height: 30})
	rows, top, bottom := frameRows(view)
	frame := strings.Join(rows[top:bottom+1], "\n")
	// The keys of the buttons stand once, in front of their labels; the key line holds the others.
	for _, label := range []string{"take", "reload", "drop"} {
		if n := strings.Count(frame, label); n != 1 {
			t.Errorf("%q stands %d times:\n%s", label, n, frame)
		}
	}
	seen := map[ActionID]bool{}
	for _, h := range l.Hints() {
		if seen[h.Action] {
			t.Errorf("hint %q twice: %+v", h.Action, l.Hints())
		}
		seen[h.Action] = true
	}
	for _, a := range []ActionID{"enter", "reload", "back"} {
		if !seen[a] {
			t.Errorf("hints miss the button action %q", a)
		}
	}
	// Without another key than the buttons and the moves there is no key line under the buttons.
	if !strings.Contains(rows[bottom-1], "drop") {
		t.Errorf("the buttons do not end the frame: %q", rows[bottom-1])
	}
}

func TestListModalScrollsAndKeepsTheMarkedRowInView(t *testing.T) {
	st := looks(t)["dark"]
	l := newModalList(t, st, 60, nil)
	room := Rect{Y: 2, Width: 100, Height: 20}
	for range 40 {
		l.Act("down")
		view, targets, ok := l.Overlay(st, sampleScreen(100, 24), 100, 24, room)
		if !ok {
			t.Fatal("no modal")
		}
		rows, top, bottom := frameRows(view)
		if top < room.Y || bottom >= room.Y+room.Height {
			t.Fatalf("frame %d-%d leaves the room", top, bottom)
		}
		id, _ := l.Selected()
		if !strings.Contains(strings.Join(rows, "\n"), string(id)) {
			t.Fatalf("the marked row %q is not in view:\n%s", id, view)
		}
		_ = targets
	}
}

func TestListModalHeightFollowsTheEntriesAndStaysWhileFiltering(t *testing.T) {
	st := looks(t)["dark"]
	l := newModalList(t, st, 5, nil)
	room := Rect{Width: 100, Height: 40}
	view, _, _ := l.Overlay(st, sampleScreen(100, 40), 100, 40, room)
	_, top, bottom := frameRows(view)
	l.Update(tea.KeyPressMsg{Code: 'o', Text: "o"})
	view, _, _ = l.Overlay(st, sampleScreen(100, 40), 100, 40, room)
	_, top2, bottom2 := frameRows(view)
	if top != top2 || bottom != bottom2 {
		t.Errorf("the frame moves from %d-%d to %d-%d while a filter is typed", top, bottom, top2, bottom2)
	}
	if bottom-top+1 >= 40 {
		t.Errorf("five entries fill the room: %d rows", bottom-top+1)
	}
}

func TestListModalNeedsRoomOrFallsBack(t *testing.T) {
	st := looks(t)["dark"]
	l := newModalList(t, st, 5, nil)
	screen := sampleScreen(100, 30)
	// Search, its line, titles, their rule, one row, a gap, the button row, a gap, the key line and the frame: 11 rows.
	if _, _, ok := l.Overlay(st, screen, 100, 30, Rect{Width: 100, Height: 10}); ok {
		t.Error("10 rows are enough")
	}
	if _, _, ok := l.Overlay(st, screen, 100, 30, Rect{Width: 100, Height: 11}); !ok {
		t.Error("11 rows are not enough")
	}
	if _, _, ok := l.Overlay(st, screen, 100, 30, Rect{Width: 43, Height: 30}); ok {
		t.Error("a room 43 wide is enough")
	}
	if _, _, ok := l.Overlay(st, screen, 100, 30, Rect{Width: 44, Height: 30}); !ok {
		t.Error("a room 44 wide is not enough")
	}
	// The fallback is View in the workspace and Hints in the footer.
	view, _ := l.View(st, 40, 8)
	if len(strings.Split(view, "\n")) != 8 || len(l.Hints()) == 0 {
		t.Error("View and Hints do not serve as the fallback")
	}
}

func TestNewListRejectsBrokenButtons(t *testing.T) {
	for _, tt := range []struct {
		name    string
		buttons []FormButton
		want    string
	}{
		{"unknown action", []FormButton{{Action: "nowhere", Label: "m.take"}}, "no action of the key table"},
		{"no label", []FormButton{{Action: "reload"}}, "no label"},
		{"twice", []FormButton{{Action: "reload", Label: "m.take"}, {Action: "reload", Label: "m.drop"}}, "another button"},
	} {
		keys := sampleKeymap(t, CharsetUnicode)
		spec := ListSpec{Columns: sampleColumns(), Keys: sampleListKeys(), Empty: "list.empty", Buttons: tt.buttons}
		_, err := NewList(spec, keys, newTranslator(t, i18n.English, modalCatalogs(), keys))
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
}

func TestListModalEscapesTitleAndCells(t *testing.T) {
	st := looks(t)["dark"]
	keys := sampleKeymap(t, st.Charset())
	c := modalCatalogs()
	c[i18n.English]["m.title"] = "Pick \x1b[31mred\x1b[0m"
	spec := ListSpec{Columns: sampleColumns(), Keys: sampleListKeys(), Empty: "list.empty"}
	modalSpec(&spec)
	l, err := NewList(spec, keys, newTranslator(t, i18n.English, c, keys))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetItems([]ListItem{{ID: "x", Cells: []string{"a\x1b[31mb", "resting", "1", ""}}}); err != nil {
		t.Fatal(err)
	}
	l.SetFilter("\x1b[32mq")
	view, _, ok := l.Overlay(st, sampleScreen(100, 30), 100, 30, Rect{Width: 100, Height: 30})
	if !ok || strings.Contains(view, "\x1b[31mred") || strings.Contains(view, "\x1b[32m") || strings.Contains(view, "a\x1b[31mb") {
		t.Errorf("a control sequence reached the screen: %q", view)
	}
}

func TestListWithoutModalSpecsBehavesAsBefore(t *testing.T) {
	l := filledList(t, nil)
	if len(l.Hints()) == 0 {
		t.Error("no hints")
	}
	view, targets := l.View(Styles{}, 60, 8)
	for _, tg := range targets {
		if strings.HasPrefix(tg.Item, listButtonRef) {
			t.Errorf("a list without buttons draws one: %+v", tg)
		}
	}
	_ = view
}

func TestGoldenListModal(t *testing.T) {
	for _, tt := range []struct {
		name, look string
		w, h       int
	}{
		{"listmodal.wide.golden", "noneascii", 100, 24},
		{"listmodal.narrow.golden", "noneascii", 52, 22},
		{"listmodal.wide.dark.golden", "dark", 100, 24},
	} {
		t.Run(tt.name, func(t *testing.T) {
			st := looks(t)[tt.look]
			l := newModalList(t, st, 12, nil)
			l.Select("mint")
			l.Act("toggle")
			l.Select("thyme")
			l.Act("toggle")
			out, _, ok := l.Overlay(st, sampleScreen(tt.w, tt.h), tt.w, tt.h, Rect{Y: 2, Width: tt.w, Height: tt.h - 2})
			if !ok {
				t.Fatal("no modal")
			}
			checkGolden(t, tt.name, out+"\n")
		})
	}
}

// extraModal is a modal list that takes no text, so the keys of the extra hints are free, with the command
// line and the help behind its own hints.
func extraModal(t *testing.T, st Styles, edit func(*ListSpec)) *List {
	t.Helper()
	return newModalList(t, st, 5, func(s *ListSpec) {
		s.Search, s.Keys.Search = SearchNone, ""
		s.Extra = []Hint{{Action: "help", Label: TextKeyHelp}, {Action: "command", Label: TextKeyCommands}}
		if edit != nil {
			edit(s)
		}
	})
}

// modalKeyLine is the plain key line of the modal over a screen of width cells.
func modalKeyLine(t *testing.T, l *List, st Styles, width int) (string, bool) {
	t.Helper()
	view, _, ok := l.Overlay(st, sampleScreen(width, 30), width, 30, Rect{Width: width, Height: 30})
	if !ok {
		return "", false
	}
	rows, _, bottom := frameRows(view)
	return rows[bottom-1], true
}

func TestNewListRejectsBadExtraHints(t *testing.T) {
	cases := []struct {
		name  string
		extra Hint
		want  string
	}{
		{"unknown", Hint{Action: "fly", Label: TextKeyHelp}, `extra hint "fly" is no action`},
		{"no action", Hint{Label: TextKeyHelp}, "has no action"},
		{"list key", Hint{Action: "up", Label: TextKeyHelp}, "is also the list key up"},
		{"enter", Hint{Action: "enter", Label: TextKeyHelp}, "is also the list key"},
		{"back", Hint{Action: "back", Label: TextKeyHelp}, "is also the list key back"},
		{"scroll", Hint{Action: "pagedown", Label: TextKeyHelp}, "is also the list key page down"},
		{"button", Hint{Action: "reload", Label: TextKeyHelp}, "is also a button"},
		{"kind", Hint{Action: "help", Label: TextKeyHelp, Kind: HintAnswer}, "normal hint"},
		{"typing", Hint{Action: "help", Label: TextKeyHelp, WhileTyping: true}, "normal hint"},
	}
	keys := sampleKeymap(t, CharsetUnicode)
	text := newTranslator(t, i18n.English, modalCatalogs(), keys)
	base := func(extra ...Hint) ListSpec {
		s := ListSpec{Columns: sampleColumns(), Keys: sampleListKeys(), Empty: "list.empty", Extra: extra}
		modalSpec(&s)
		return s
	}
	for _, c := range cases {
		if _, err := NewList(base(c.extra), keys, text); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
	// The search key is a list key of a list that searches by key.
	s := base(Hint{Action: "search", Label: TextKeyHelp})
	s.Search, s.Keys.Search = SearchByKey, "search"
	if _, err := NewList(s, keys, text); err == nil || !strings.Contains(err.Error(), "is also the list key search") {
		t.Errorf("the search key was accepted: %v", err)
	}
	if _, err := NewList(base(Hint{Action: "help", Label: TextKeyHelp}, Hint{Action: "help", Label: TextKeyHelp}), keys, text); err == nil || !strings.Contains(err.Error(), "listed twice") {
		t.Errorf("a doubled extra hint: err = %v", err)
	}
	if _, err := NewList(base(Hint{Action: "help", Label: TextKeyHelp}, Hint{Action: "command", Label: TextKeyCommands}), keys, text); err != nil {
		t.Errorf("valid extra hints refused: %v", err)
	}
}

func TestListExtraHintsStandBehindTheOwnInOrder(t *testing.T) {
	st := looks(t)["dark"]
	l := extraModal(t, st, nil)
	var actions []ActionID
	for _, h := range l.Hints() {
		actions = append(actions, h.Action)
	}
	want := []ActionID{"enter", "reload", "back", "toggle", "up", "down", "help", "command"}
	if !slices.Equal(actions, want) {
		t.Fatalf("hints %v, want %v", actions, want)
	}
	line, ok := modalKeyLine(t, l, st, 100)
	if !ok {
		t.Fatal("no modal")
	}
	it, ih, ic := strings.Index(line, "space"), strings.Index(line, "? help"), strings.Index(line, ": commands")
	if it < 0 || ih < it || ic < ih {
		t.Errorf("key line %q", line)
	}
}

// Where the line is short, the extra hints go before the list's own normal hints.
func TestListExtraHintsGiveWayBeforeTheOwn(t *testing.T) {
	st := looks(t)["dark"]
	l := extraModal(t, st, func(s *ListSpec) {
		s.Buttons = nil
	})
	var shownAt, goneAt int
	for w := 100; w >= 44; w-- {
		line, ok := modalKeyLine(t, l, st, w)
		if !ok {
			t.Fatalf("no modal at %d", w)
		}
		help, command, own := strings.Contains(line, "help"), strings.Contains(line, "commands"), strings.Contains(line, "open")
		if command && !help {
			t.Errorf("width %d dropped the first extra hint before the second: %q", w, line)
		}
		if help && !own {
			t.Errorf("width %d kept an extra hint but dropped the own one: %q", w, line)
		}
		if help && shownAt == 0 {
			shownAt = w
		}
		if !help && own && goneAt == 0 {
			goneAt = w
		}
	}
	if shownAt != 100 || goneAt == 0 {
		t.Errorf("the extra hints did not give way: shown from %d, gone from %d", shownAt, goneAt)
	}
}

func TestListClickOnExtraHintGivesTheActionToTheApplication(t *testing.T) {
	st := looks(t)["noneascii"]
	l := extraModal(t, st, nil)
	_, targets, ok := l.Overlay(st, sampleScreen(100, 30), 100, 30, Rect{Width: 100, Height: 30})
	if !ok {
		t.Fatal("no modal")
	}
	m := NewMouseMap(targets, true, nil)
	found := map[ActionID]bool{}
	for _, tg := range targets {
		if tg.Action != "help" && tg.Action != "command" {
			continue
		}
		found[tg.Action] = true
		got := m.Handle(click(tg.Rect.X, tg.Rect.Y))
		if got.Action != tg.Action {
			t.Errorf("click on %q reports %q", tg.Action, got.Action)
		}
		if open, handled := l.Click(got); handled || open != "" {
			t.Errorf("click on %q: open %q, handled %v", tg.Action, open, handled)
		}
	}
	if len(found) != 2 {
		t.Errorf("targets of the extra hints: %v", found)
	}
	// The key is left to the application and the list keeps its state.
	before, _ := l.Selected()
	for _, key := range []string{"?", ":"} {
		if open, handled := l.Update(press(key)); handled || open != "" {
			t.Errorf("update of %q: open %q, handled %v", key, open, handled)
		}
	}
	if after, _ := l.Selected(); after != before || l.Query() != "" {
		t.Error("an extra key changed the list")
	}
}

// Text goes first: an extra hint whose keys would be typed is not shown while a filter is typed or in a list
// that filters as typed, and one with a key that acts while typing is.
func TestListHidesExtraHintsOnTextKeys(t *testing.T) {
	st := looks(t)["dark"]
	extra := func(s *ListSpec) {
		s.Extra = []Hint{{Action: "help", Label: TextKeyHelp}, {Action: "save", Label: TextKeySave}, {Action: "command", Label: TextKeyCommands}}
	}
	l := newModalList(t, st, 5, extra)
	line, _ := modalKeyLine(t, l, st, 100)
	if strings.Contains(line, "help") || strings.Contains(line, "commands") || !strings.Contains(line, "ctrl+s") {
		t.Errorf("a list that filters as typed: %q", line)
	}
	l.Update(press("?"))
	if l.Query() != "?" {
		t.Errorf("the key did not type: %q", l.Query())
	}
	l = newModalList(t, st, 5, func(s *ListSpec) {
		extra(s)
		s.Search, s.Keys.Search = SearchByKey, "search"
	})
	line, _ = modalKeyLine(t, l, st, 100)
	if !strings.Contains(line, "help") || !strings.Contains(line, "commands") {
		t.Errorf("before the search: %q", line)
	}
	l.Act("search")
	line, _ = modalKeyLine(t, l, st, 100)
	if strings.Contains(line, "help") || strings.Contains(line, "commands") || !strings.Contains(line, "ctrl+s") {
		t.Errorf("while the filter is typed: %q", line)
	}
}

func TestListWithoutExtraHintsIsUnchanged(t *testing.T) {
	st := looks(t)["noneascii"]
	plain := newModalList(t, st, 5, nil)
	other := newModalList(t, st, 5, func(s *ListSpec) { s.Extra = []Hint{} })
	if !slices.Equal(plain.Hints(), other.Hints()) {
		t.Errorf("hints %+v", plain.Hints())
	}
	a, ta, _ := plain.Overlay(st, sampleScreen(90, 30), 90, 30, Rect{Y: 2, Width: 90, Height: 27})
	b, tb, _ := other.Overlay(st, sampleScreen(90, 30), 90, 30, Rect{Y: 2, Width: 90, Height: 27})
	if a != b || !slices.EqualFunc(ta, tb, func(x, y Target) bool { return reflect.DeepEqual(withoutPart(x), withoutPart(y)) }) {
		t.Error("an empty Extra changes the drawing")
	}
}

func TestListEscapesControlCharactersInExtraHints(t *testing.T) {
	catalogs := modalCatalogs()
	catalogs[i18n.English]["x.bad"] = "bad\x1b[31m\x07"
	keys := sampleKeymap(t, CharsetUnicode)
	spec := ListSpec{Columns: sampleColumns(), Keys: sampleListKeys(), Empty: "list.empty"}
	modalSpec(&spec)
	spec.Search, spec.Keys.Search = SearchNone, ""
	spec.Extra = []Hint{{Action: "help", Label: "x.bad"}}
	l, err := NewList(spec, keys, newTranslator(t, i18n.English, catalogs, keys))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetItems(samplePlants()); err != nil {
		t.Fatal(err)
	}
	view, _, ok := l.Overlay(looks(t)["noneascii"], sampleScreen(100, 30), 100, 30, Rect{Width: 100, Height: 30})
	if !ok {
		t.Fatal("no modal")
	}
	if strings.ContainsAny(ansi.Strip(view), "\x1b\x07") || !strings.Contains(view, "bad") {
		t.Errorf("control characters in the key line:\n%q", view)
	}
}

func TestGoldenListModalWithExtraHints(t *testing.T) {
	for _, tt := range []struct {
		name, look string
		w, h       int
	}{
		{"listmodal.extra.golden", "noneascii", 100, 24},
		{"listmodal.extra.narrow.golden", "noneascii", 52, 22},
	} {
		t.Run(tt.name, func(t *testing.T) {
			st := looks(t)[tt.look]
			l := extraModal(t, st, nil)
			out, _, ok := l.Overlay(st, sampleScreen(tt.w, tt.h), tt.w, tt.h, Rect{Y: 2, Width: tt.w, Height: tt.h - 2})
			if !ok {
				t.Fatal("no modal")
			}
			checkGolden(t, tt.name, out+"\n")
		})
	}
}

func tickTypingList(t *testing.T, on bool) (*List, *Keymap) {
	t.Helper()
	l, keys := newSampleList(t, Styles{}, i18n.English, func(s *ListSpec) {
		s.Ticks, s.AllRow, s.Search, s.Keys.Search = true, true, SearchAsTyped, ""
		s.TickWhileTyping = on
	})
	if err := l.SetItems(samplePlants()); err != nil {
		t.Fatal(err)
	}
	return l, keys
}

func TestTickWhileTypingTicksBeforeTheFilter(t *testing.T) {
	l, _ := tickTypingList(t, true)
	l.SetGrouped(true)
	l.Reset()
	// The marked entry, a group row and the row of all tick by space; the filter stays empty.
	keysTo(l, "space")
	if ticks(l) != "basil" || l.Query() != "" {
		t.Fatalf("space on an entry: ticked %q, query %q", ticks(l), l.Query())
	}
	l.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if l.mark().group != "herbs" || l.mark().isGroup != true {
		t.Fatalf("up did not reach the group row: %+v", l.mark())
	}
	keysTo(l, "space")
	if got := ticks(l); got == "basil" || l.Query() != "" {
		t.Errorf("space on a group row: ticked %q, query %q", got, l.Query())
	}
	for i := 0; i < 5 && !l.mark().all; i++ {
		l.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	}
	if !l.mark().all {
		t.Fatal("the row of all was not reached")
	}
	keysTo(l, "space")
	if len(l.Ticked()) != len(samplePlants()) || l.Query() != "" {
		t.Errorf("space on all: ticked %v, query %q", l.Ticked(), l.Query())
	}
	// Other text keys still filter and backspace still deletes.
	typeList(l, "th")
	if l.Query() != "th" {
		t.Fatalf("query %q after typing th", l.Query())
	}
	keysTo(l, "backspace")
	if l.Query() != "t" {
		t.Errorf("query %q after backspace", l.Query())
	}
}

func TestTickWhileTypingNamesTheKey(t *testing.T) {
	l, keys := tickTypingList(t, true)
	text := newTranslator(t, i18n.English, listCatalogs(), keys)
	has := func(groups []HintGroup) bool {
		for _, g := range groups {
			for _, k := range g.Keys {
				if k.Action == "toggle" && k.Keys == "space" {
					return true
				}
			}
		}
		return false
	}
	if !has(keys.Hints(l.Hints(), l.Input(), text)) {
		t.Error("the footer does not name the toggle key")
	}
	// A hint without the field keeps the old behaviour.
	if has(keys.Hints([]Hint{{Action: "toggle"}}, InputText, text)) {
		t.Error("a plain hint names a text key in the text focus")
	}
	st := looks(t)["dark"]
	m := newModalList(t, st, 5, func(s *ListSpec) { s.TickWhileTyping = true })
	view, _, ok := m.Overlay(st, sampleScreen(100, 30), 100, 30, Rect{Width: 100, Height: 30})
	if !ok || !strings.Contains(ansi.Strip(view), "space") {
		t.Errorf("the key line of the modal does not name the toggle key:\n%s", view)
	}
}

func TestWithoutTickWhileTypingSpaceFilters(t *testing.T) {
	l, keys := tickTypingList(t, false)
	text := newTranslator(t, i18n.English, listCatalogs(), keys)
	keysTo(l, "space")
	if l.Query() != " " || len(l.Ticked()) != 0 {
		t.Errorf("space: query %q, ticked %v", l.Query(), l.Ticked())
	}
	for _, g := range keys.Hints(l.Hints(), l.Input(), text) {
		for _, k := range g.Keys {
			if k.Action == "toggle" {
				t.Errorf("a toggle hint %q stands in the text focus", k.Keys)
			}
		}
	}
}

func TestTickWhileTypingNeedsTicksAndTypedSearch(t *testing.T) {
	keys := sampleKeymap(t, CharsetUnicode)
	text := newTranslator(t, i18n.English, listCatalogs(), keys)
	for name, edit := range map[string]func(*ListSpec){
		"no ticks":      func(s *ListSpec) { s.Ticks = false },
		"search by key": func(s *ListSpec) { s.Search, s.Keys.Search = SearchByKey, "search" },
	} {
		spec := ListSpec{Columns: sampleColumns(), Keys: sampleListKeys(), Empty: "list.empty", Ticks: true,
			Search: SearchAsTyped, TickWhileTyping: true}
		spec.Keys.Search = ""
		edit(&spec)
		if _, err := NewList(spec, keys, text); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// keptGroups adds a described group without entries that the list keeps.
func keptGroups(keep bool) []ListGroup {
	return append(sampleGroups(), ListGroup{Key: "beds", Title: "Empty bed", Cells: []string{"", "none"}, Keep: keep})
}

func keptList(t *testing.T, keep bool) *List {
	t.Helper()
	l, _ := newSampleList(t, looks(t)["noneascii"], i18n.English, func(s *ListSpec) { s.Ticks, s.AllRow = true, true })
	if err := l.SetItems(samplePlants()); err != nil {
		t.Fatal(err)
	}
	if err := l.SetGroups(keptGroups(keep)); err != nil {
		t.Fatal(err)
	}
	l.SetGrouped(true)
	return l
}

func TestKeptGroupShowsWithoutEntriesInTitleOrder(t *testing.T) {
	l := keptList(t, true)
	if got, want := shownRows(l), "*,[trees],oak,[beds],[herbs],basil,mint,thyme,[],fern"; got != want {
		t.Errorf("rows %s, want %s", got, want)
	}
	view, _ := l.View(looks(t)["noneascii"], 90, 14)
	if !strings.Contains(ansi.Strip(view), "Empty bed (0)") {
		t.Errorf("the empty group is not drawn with count 0:\n%s", ansi.Strip(view))
	}
	if got, want := shownRows(keptList(t, false)), "*,[trees],oak,[herbs],basil,mint,thyme,[],fern"; got != want {
		t.Errorf("without Keep rows %s, want %s", got, want)
	}
}

func TestKeptGroupIsMarkedAndIgnoresFoldTickAndClick(t *testing.T) {
	st := looks(t)["noneascii"]
	l := keptList(t, true)
	l.Select("oak")
	keysTo(l, "down")
	if key, ok := l.SelectedGroup(); !ok || key != "beds" {
		t.Fatalf("marked group %q %v, rows %s", key, ok, shownRows(l))
	}
	before, _ := l.View(st, 90, 14)
	for _, keys := range [][]string{{"enter"}, {"left"}, {"right"}, {"toggle"}} {
		if open, _ := keysTo(l, keys...); open != "" {
			t.Errorf("%v opened %q", keys, open)
		}
		if got, want := shownRows(l), "*,[trees],oak,[beds],[herbs],basil,mint,thyme,[],fern"; got != want {
			t.Errorf("%v changed the rows to %s", keys, got)
		}
		if key, ok := l.SelectedGroup(); !ok || key != "beds" {
			t.Errorf("%v moved the mark to %q", keys, key)
		}
	}
	if len(l.Ticked()) != 0 {
		t.Errorf("a toggle ticked %v", l.Ticked())
	}
	if after, _ := l.View(st, 90, 14); after != before {
		t.Errorf("the view changed:\n%s\nwant:\n%s", ansi.Strip(after), ansi.Strip(before))
	}

	// The row has a click target, and a click marks it without folding.
	l = keptList(t, true)
	view, targets := l.View(st, 90, 14)
	y := -1
	for i, ln := range strings.Split(ansi.Strip(view), "\n") {
		if strings.Contains(ln, "Empty bed") {
			y = i
		}
	}
	m := NewMouseMap(targets, true, nil)
	res := m.Handle(click(30, y))
	if res.Action != "enter" || res.Item != groupRef+"beds" {
		t.Fatalf("the row has target %+v", res)
	}
	if open, handled := clickFocused(l, res, true); open != "" || !handled {
		t.Errorf("click returned %q %v", open, handled)
	}
	if key, ok := l.SelectedGroup(); !ok || key != "beds" {
		t.Errorf("the click marked %q", key)
	}
	if after, _ := l.View(st, 90, 14); strings.Contains(ansi.Strip(after), "▸") || strings.Count(ansi.Strip(after), "Empty bed") != 1 {
		t.Errorf("the click folded the group:\n%s", ansi.Strip(after))
	}
}

func TestKeptGroupGoesWithAFilter(t *testing.T) {
	l := keptList(t, true)
	keysTo(l, "/")
	typeList(l, "mint")
	if got, want := shownRows(l), "*,[herbs],mint"; got != want {
		t.Errorf("rows %s, want %s", got, want)
	}
	keysTo(l, "backspace", "backspace", "backspace", "backspace")
	if got := shownRows(l); !strings.Contains(got, "[beds]") {
		t.Errorf("the group is back after the filter: %s", got)
	}
}

func TestGoldenListKeptGroup(t *testing.T) {
	st := looks(t)["noneascii"]
	l := keptList(t, true)
	l.Select("mint")
	out, _ := l.View(st, 100, 14)
	checkGolden(t, "listgroups.kept.golden", out+"\n")
}

func fruitList(t *testing.T, edit func(*ListSpec)) *List {
	t.Helper()
	l, _ := newSampleList(t, Styles{}, i18n.English, edit)
	var items []ListItem
	for _, id := range []string{"apple", "apricot", "grape", "maple", "pear"} {
		items = append(items, ListItem{ID: ItemID(id), Cells: []string{id, "", "", ""}})
	}
	if err := l.SetItems(items); err != nil {
		t.Fatal(err)
	}
	return l
}

func typedList(t *testing.T) *List {
	return fruitList(t, func(s *ListSpec) { s.Search, s.Keys.Search = SearchAsTyped, "" })
}

var (
	altKey      = func(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Mod: tea.ModAlt} }
	ctrlKey     = func(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl} }
	ctrlLeftKey = tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModCtrl}
)

// Typing and deleting in the middle of the filter text filter at once, and the selection stays on its entry
// while the entry shows.
func TestFilterEditsInTheMiddleAndKeepsTheSelection(t *testing.T) {
	l := typedList(t)
	l.Select("maple")
	typeList(l, "ap")
	if got := shownRows(l); got != "apple,apricot,grape,maple" || selected(t, l) != "maple" {
		t.Fatalf("ap shows %s, marks %q", got, selected(t, l))
	}
	l.Update(keyOf("left"))
	l.Update(keyOf("backspace"))
	if l.Query() != "p" || shownRows(l) != "apple,apricot,grape,maple,pear" || selected(t, l) != "maple" {
		t.Fatalf("backspace in the middle: %q shows %s", l.Query(), shownRows(l))
	}
	typeList(l, "a")
	if l.Query() != "ap" || shownRows(l) != "apple,apricot,grape,maple" || selected(t, l) != "maple" {
		t.Fatalf("typing at the start: %q shows %s", l.Query(), shownRows(l))
	}
	filterStart(l)
	l.Update(tea.KeyPressMsg{Code: tea.KeyDelete})
	if l.Query() != "p" || len(l.rows) != 5 {
		t.Fatalf("delete at the start: %q", l.Query())
	}
	l.Update(ctrlKey('e'))
	l.Update(ctrlKey('u'))
	typeList(l, "apple pie")
	if len(l.rows) != 0 {
		t.Fatalf("apple pie shows %s", shownRows(l))
	}
	// A word jump to the start of the word, then the deletion of the word to its right.
	l.Update(ctrlLeftKey)
	l.Update(altKey('d'))
	if l.Query() != "apple " || shownRows(l) != "apple" {
		t.Fatalf("alt+d: %q shows %s", l.Query(), shownRows(l))
	}
	typeList(l, "tree")
	l.Update(ctrlKey('w'))
	if l.Query() != "apple " {
		t.Fatalf("ctrl+w: %q", l.Query())
	}
	filterStart(l)
	l.Update(ctrlKey('k'))
	if l.Query() != "" || len(l.rows) != 5 {
		t.Fatalf("ctrl+k from the start: %q", l.Query())
	}
}

// Up, down, page up and page down move the rows while the filter takes text, and the cursor in the text stays
// where it is. Home and end move the rows only while the filter is empty.
func TestRowKeysMoveTheRowsNotTheCursor(t *testing.T) {
	l := typedList(t)
	typeList(l, "p")
	l.View(Styles{}, 40, 9)
	l.Update(keyOf("left"))
	if l.query.cursor != 0 {
		t.Fatalf("left leaves the cursor at %d", l.query.cursor)
	}
	for _, step := range []struct {
		key  string
		want ItemID
	}{{"down", "apricot"}, {"pgdown", "pear"}, {"pgup", "apple"}} {
		l.Update(keyOf(step.key))
		if got := selected(t, l); got != step.want {
			t.Errorf("%s marks %q, want %q", step.key, got, step.want)
		}
		if l.query.cursor != 0 || l.Query() != "p" {
			t.Errorf("%s moved the cursor to %d or changed the text to %q", step.key, l.query.cursor, l.Query())
		}
	}
	l.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if l.query.cursor != 1 {
		t.Errorf("right leaves the cursor at %d", l.query.cursor)
	}
	row := selected(t, l)
	for key, want := range map[string]int{"home": 0, "end": 1} {
		l.Update(keyOf(key))
		if l.query.cursor != want || selected(t, l) != row {
			t.Errorf("%s: cursor %d, row %q, want cursor %d, row %q", key, l.query.cursor, selected(t, l), want, row)
		}
	}
	l.SetFilter("")
	l.Update(keyOf("end"))
	last := selected(t, l)
	l.Update(keyOf("home"))
	if first := selected(t, l); first == last || first != "apple" {
		t.Errorf("in an empty filter end marks %q and home %q", last, first)
	}
}

// Left and right move the cursor in the filter text; where a group is left to fold, they fold as before.
func TestLeftAndRightFoldGroupsOnlyWithoutFilterText(t *testing.T) {
	l := filledList(t, func(s *ListSpec) { s.Search, s.Keys.Search = SearchAsTyped, "" })
	l.SetGrouped(true)
	l.Update(keyOf("down"))
	l.Update(keyOf("left"))
	if got := shownRows(l); !strings.HasPrefix(got, "[herbs],[trees]") {
		t.Fatalf("left on an empty filter does not fold herbs: %s", got)
	}
	if l.query.cursor != 0 {
		t.Errorf("folding moved the cursor to %d", l.query.cursor)
	}
	typeList(l, "ar")
	before := shownRows(l)
	l.Update(keyOf("left"))
	if l.query.cursor != 1 || shownRows(l) != before {
		t.Errorf("left with filter text: cursor %d, rows %s then %s", l.query.cursor, before, shownRows(l))
	}
}

// A long filter scrolls sideways, the line is never wider than the width and the cursor stays in view.
func TestLongFilterScrollsAndKeepsTheCursorInView(t *testing.T) {
	const text = "abcdefghijklmnopqrstuvwxyz"
	l := typedList(t)
	typeList(l, text)
	first := func(st Styles, width int) string {
		view, _ := l.View(st, width, 4)
		return strings.Split(view, "\n")[0]
	}
	if got := first(Styles{}, 12); got != " "+text[len(text)-9:]+"_ " {
		t.Errorf("end of the text: %q", got)
	}
	filterStart(l)
	if got := first(Styles{}, 12); got != " "+text[:10]+" " {
		t.Errorf("start of the text: %q", got)
	}
	for range 13 {
		l.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	}
	if got := first(Styles{}, 12); !strings.Contains(got, string(text[13])) {
		t.Errorf("the cell of the cursor left the view: %q", got)
	}
	for look, st := range looks(t) {
		for width := 0; width <= 30; width++ {
			if w := ansi.StringWidth(first(st, width)); w != width {
				t.Errorf("%s: the filter line is %d cells at width %d", look, w, width)
			}
		}
	}
}

// Pasted text goes in at the cursor by the rule of the text line, and only where the filter takes text.
func TestPasteIntoTheFilter(t *testing.T) {
	l := fruitList(t, nil)
	if l.Paste("ap") || l.Query() != "" {
		t.Fatal("a paste without an open filter changed the list")
	}
	keysTo(l, "/")
	typeList(l, "ar")
	l.Update(keyOf("left"))
	if !l.Paste("p") || l.Query() != "apr" || shownRows(l) != "apricot" {
		t.Fatalf("paste in the middle: %q shows %s", l.Query(), shownRows(l))
	}
	if l.Paste("\x1b\x07‮") || l.Query() != "apr" {
		t.Errorf("control characters were taken: %q", l.Query())
	}
	l.Update(ctrlKey('e'))
	l.Update(ctrlKey('u'))
	if !l.Paste("ap\r\nple\tx\n\n") || l.Query() != "ap ple x" {
		t.Errorf("breaks and tabs: %q", l.Query())
	}
	keysTo(l, "enter")
	if l.Paste("y") || l.Query() != "ap ple x" {
		t.Error("a paste after the filter was kept changed it")
	}
	typed := typedList(t)
	if !typed.Paste("gr") || shownRows(typed) != "grape" {
		t.Errorf("paste into a filter that filters as typed: shows %s", shownRows(typed))
	}
}

// SetFilter puts the cursor at the end, and the search key does so for a kept filter, so typing goes on at the end.
func TestFilterTypingContinuesAtTheEnd(t *testing.T) {
	l := fruitList(t, nil)
	l.SetFilter("ap")
	keysTo(l, "/")
	typeList(l, "r")
	if l.Query() != "apr" {
		t.Errorf("after SetFilter: %q", l.Query())
	}
	keysTo(l, "enter")
	l.Update(keyOf("left"))
	keysTo(l, "/", "enter")
	filterStart(l)
	keysTo(l, "enter", "/")
	typeList(l, "i")
	if l.Query() != "apri" {
		t.Errorf("after a kept filter: %q", l.Query())
	}
}

// SearchNone has no filter and needs no search key; Outline keeps the order of SetGroups and draws plain
// group rows.
func TestListSearchNoneAndOutline(t *testing.T) {
	l, _ := newSampleList(t, looks(t)["noneascii"], i18n.English, func(s *ListSpec) {
		s.Search, s.Keys.Search, s.Outline = SearchNone, "", true
	})
	l.SetGrouped(true)
	if err := l.SetGroups([]ListGroup{{Key: "trees", Title: "Zeta"}, {Key: "herbs", Title: "Alpha"}}); err != nil {
		t.Fatal(err)
	}
	if err := l.SetItems(samplePlants()); err != nil {
		t.Fatal(err)
	}
	if got := shownRows(l); !strings.HasPrefix(got, "[trees]") {
		t.Errorf("rows %s: groups not in the order of SetGroups", got)
	}
	typeList(l, "b")
	if l.Searching() || l.Query() != "" || l.Input() != InputNavigation {
		t.Error("a typed character started a filter")
	}
	view, _ := l.View(looks(t)["noneascii"], 40, 8)
	if strings.Contains(view, "(") || strings.Contains(strings.ToLower(view), "search") {
		t.Errorf("count or search line drawn:\n%s", view)
	}
}

// searchedGroupList is the grouped sample table under its always-present search field.
func searchedGroupList(t *testing.T, st Styles) *List {
	t.Helper()
	l, _ := newSampleList(t, st, i18n.English, func(s *ListSpec) { s.Search, s.Keys.Search = SearchAsTyped, "" })
	if err := l.SetItems(samplePlants()); err != nil {
		t.Fatal(err)
	}
	if err := l.SetGroups(sampleGroups()); err != nil {
		t.Fatal(err)
	}
	l.SetGrouped(true)
	return l
}

func TestGoldenListSearchField(t *testing.T) {
	for _, tt := range []struct{ name, look string }{
		{"listsearch.wide.golden", "noneascii"},
		{"listsearch.wide.mono.golden", "mono"},
		{"listsearch.wide.dark.golden", "dark"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			st := looks(t)[tt.look]
			out, _ := searchedGroupList(t, st).View(st, 100, 12)
			checkGolden(t, tt.name, out+"\n")
		})
	}
}

// The rule under the titles and the deeper indent move no click: every drawn row, a group row or an entry,
// answers with its own reference, and the search line and the two lines above the rows hold no row.
func TestListClicksHitTheirRowBelowTheRule(t *testing.T) {
	st := looks(t)["noneascii"]
	l := searchedGroupList(t, st)
	view, targets := l.View(st, 100, 12)
	lines := strings.Split(ansi.Strip(view), "\n")
	if !strings.Contains(lines[1], "Search…") || !strings.Contains(lines[2], "+=") || !strings.Contains(lines[3], "NAME") || strings.Trim(lines[4], "- #") != "" {
		t.Fatalf("unexpected head of the list:\n%s", view)
	}
	for _, tc := range []struct{ word, item string }{
		{"Kitchen herbs", groupRef + "herbs"}, {"basil", "basil"}, {"mint", "mint"}, {"thyme", "thyme"},
		{"Big trees", groupRef + "trees"}, {"oak", "oak"},
	} {
		y := slices.IndexFunc(lines, func(s string) bool { return strings.Contains(s, tc.word) })
		if y < 5 {
			t.Fatalf("%q is not drawn below the rule:\n%s", tc.word, view)
		}
		if res := NewMouseMap(targets, true, nil).Handle(click(40, y)); res.Item != tc.item {
			t.Errorf("click on the row of %q = %q, want %q", tc.word, res.Item, tc.item)
		}
	}
	for y := 3; y <= 4; y++ {
		if res := NewMouseMap(targets, true, nil).Handle(click(40, y)); res.Item != "" {
			t.Errorf("click on line %d hit %q", y, res.Item)
		}
	}
	// A page is the rows that fit below the five lines.
	l.View(st, 100, 10)
	if l.page != 5 {
		t.Errorf("page = %d, want 5", l.page)
	}
}

// ClickOpens opens a focused entry row at the first click; the default needs a double click; without the
// focus the first click opens in neither form.
func TestRowClickOpensAtOnceWithOption(t *testing.T) {
	for _, opens := range []bool{false, true} {
		for _, focused := range []bool{false, true} {
			l := filledList(t, func(s *ListSpec) { s.ClickOpens = opens })
			l.SetFocused(focused)
			_, targets := l.View(Styles{}, 60, 10)
			m := NewMouseMap(targets, true, nil)
			for _, tg := range targets {
				if tg.Item != "mint" {
					continue
				}
				open, handled := l.Click(m.Handle(click(tg.Rect.X+1, tg.Rect.Y)))
				if want := opens && focused; (open == "mint") != want || !handled || selected(t, l) != "mint" {
					t.Errorf("ClickOpens %v focused %v: open %q handled %v marked %q", opens, focused, open, handled, selected(t, l))
				}
			}
		}
	}
}

const noteText = "Bound to this host only."

// noteAbove reports whether the note stands in the plain rows of view above the column titles, or above the
// empty sentence when there are none.
func noteAbove(t *testing.T, view, note, below string) {
	t.Helper()
	rows := strings.Split(ansi.Strip(view), "\n")
	at, under := -1, -1
	for i, r := range rows {
		if at < 0 && strings.Contains(r, note) {
			at = i
		}
		if under < 0 && strings.Contains(r, below) {
			under = i
		}
	}
	if at < 0 || under < 0 || at >= under {
		t.Errorf("note at %d, %q at %d:\n%s", at, below, under, view)
	}
}

func TestListNoteStandsAboveTitlesInViewAndOverlay(t *testing.T) {
	st := looks(t)["noneascii"]
	l := newModalList(t, st, 40, nil)
	l.SetNote(noteText, true)
	room := Rect{Y: 3, Width: 100, Height: 26}
	check := func(label string) {
		t.Helper()
		view, _ := l.View(st, 60, 12)
		noteAbove(t, view, noteText, "NAME")
		ov, _, ok := l.Overlay(st, sampleScreen(100, 30), 100, 30, room)
		if !ok {
			t.Fatalf("%s: no overlay", label)
		}
		noteAbove(t, ov, noteText, "NAME")
	}
	check("top")
	keysTo(l, "end")
	check("last entry")
	typeList(l, "plant1")
	check("filter")
	typeList(l, "zzz")
	view, _ := l.View(st, 60, 12)
	noteAbove(t, view, noteText, "NAME")
	ov, _, ok := l.Overlay(st, sampleScreen(100, 30), 100, 30, room)
	if !ok {
		t.Fatal("no overlay without match")
	}
	noteAbove(t, ov, noteText, "NAME")
	if !strings.Contains(ansi.Strip(ov), "zzz") {
		t.Errorf("no sentence of the filter without match:\n%s", ov)
	}
}

func TestListNoteStandsAboveEmptySentence(t *testing.T) {
	st := looks(t)["noneascii"]
	l := newModalList(t, st, 0, nil)
	if err := l.SetItems(nil); err != nil {
		t.Fatal(err)
	}
	l.SetNote(noteText, false)
	view, _ := l.View(st, 60, 8)
	noteAbove(t, view, noteText, "No plants yet")
	ov, _, ok := l.Overlay(st, sampleScreen(100, 30), 100, 30, Rect{Y: 3, Width: 100, Height: 26})
	if !ok {
		t.Fatal("no overlay")
	}
	noteAbove(t, ov, noteText, "No plants yet")
}

func TestListNoteSmallestOverlayShowsItWhole(t *testing.T) {
	st := looks(t)["noneascii"]
	l := newModalList(t, st, 10, nil)
	long := strings.Repeat("Bound to this host only. ", 4)
	l.SetNote(long, true)
	screen := sampleScreen(100, 40)
	smallest := 0
	for h := 1; h <= 30; h++ {
		if _, _, ok := l.Overlay(st, screen, 100, 40, Rect{Width: 100, Height: h}); ok {
			smallest = h
			break
		}
	}
	if smallest == 0 {
		t.Fatal("the overlay never fits")
	}
	view, _, _ := l.Overlay(st, screen, 100, 40, Rect{Width: 100, Height: smallest})
	var inFrame []string
	for _, r := range strings.Split(ansi.Strip(view), "\n") {
		if end := strings.LastIndex(r, "|"); end > 0 {
			if from := strings.LastIndex(r[:end], "|"); from >= 0 && strings.Contains(r[from:end], "host") {
				inFrame = append(inFrame, strings.TrimPrefix(strings.TrimSpace(r[from+1:end]), "!"))
			}
		}
	}
	if flat := strings.Join(strings.Fields(strings.Join(inFrame, " ")), " "); flat != strings.TrimSpace(long) {
		t.Errorf("note not whole at height %d:\n%s", smallest, view)
	}
	if _, _, ok := l.Overlay(st, screen, 100, 40, Rect{Width: 100, Height: smallest - 1}); ok {
		t.Errorf("height %d still fits", smallest-1)
	}
	// without the note the same room needs fewer rows
	l.SetNote("", false)
	if _, _, ok := l.Overlay(st, screen, 100, 40, Rect{Width: 100, Height: smallest - 1}); !ok {
		t.Errorf("height %d does not fit without the note", smallest-1)
	}
}

func TestListNoteKeepsFrameHeightWhileFiltering(t *testing.T) {
	st := looks(t)["noneascii"]
	l := newModalList(t, st, 10, nil)
	l.SetNote(strings.Repeat("Bound to this host only. ", 3), false)
	room := Rect{Y: 0, Width: 100, Height: 30}
	height := func() int {
		v, _, ok := l.Overlay(st, sampleScreen(100, 30), 100, 30, room)
		if !ok {
			t.Fatal("no overlay")
		}
		_, top, bottom := frameRows(v)
		return bottom - top
	}
	before := height()
	typeList(l, "plant0")
	if h := height(); h != before {
		t.Errorf("frame height %d, was %d", h, before)
	}
}

func TestListNoteWarnAndHintStyles(t *testing.T) {
	st := looks(t)["dark"]
	l := filledList(t, nil)
	l.SetNote(noteText, true)
	view, _ := l.View(st, 60, 10)
	sign := st.Render(StyleWarn, st.Glyph(GlyphWarning))
	if !strings.Contains(view, sign) || !strings.Contains(view, st.Render(StyleWarn, noteText)) {
		t.Errorf("warn note lacks sign or style:\n%s", view)
	}
	l.SetNote(noteText, false)
	view, _ = l.View(st, 60, 10)
	if strings.Contains(view, sign) || !strings.Contains(view, st.Render(StyleHint, noteText)) {
		t.Errorf("plain note is not the hint style:\n%s", view)
	}
	ascii := looks(t)["noneascii"]
	l.SetNote(noteText, true)
	view, _ = l.View(ascii, 60, 10)
	if !strings.Contains(ansi.Strip(view), "  ! "+noteText) {
		t.Errorf("no ASCII warning sign:\n%s", view)
	}
}

func TestListNoteEscapesControlCharacters(t *testing.T) {
	st := looks(t)["noneascii"]
	l := filledList(t, nil)
	l.SetNote("bad \x1b[31mred\x07 text", true)
	view, _ := l.View(st, 60, 10)
	if strings.ContainsAny(view, "\x1b\x07") || !strings.Contains(view, Escape("bad \x1b[31mred\x07 text")) {
		t.Errorf("control characters not escaped:\n%q", view)
	}
}

func TestListNoteEmptyRemovesIt(t *testing.T) {
	st := looks(t)["noneascii"]
	l := newModalList(t, st, 10, nil)
	room := Rect{Width: 100, Height: 26}
	plain, _ := l.View(st, 60, 12)
	ov, _, _ := l.Overlay(st, sampleScreen(100, 30), 100, 30, room)
	l.SetNote(noteText, true)
	l.SetNote("", true)
	again, _ := l.View(st, 60, 12)
	ov2, _, _ := l.Overlay(st, sampleScreen(100, 30), 100, 30, room)
	if again != plain || ov2 != ov {
		t.Error("an emptied note changes the output")
	}
}

// entryRows are the IDs of the shown entry rows in their order.
func entryRows(l *List) []ItemID {
	ids := []ItemID{}
	for _, r := range l.rows {
		if r.item >= 0 {
			ids = append(ids, l.items[r.item].ID)
		}
	}
	return ids
}

// Without a folded group Shown is exactly the entry rows in their order, flat and grouped, with and without
// a filter and with an outline; the row of all and group rows stay out.
func TestShownFollowsTheEntryRows(t *testing.T) {
	outline := func(t *testing.T) *List {
		l, _ := newSampleList(t, Styles{}, i18n.English, func(s *ListSpec) { s.Outline = true })
		l.SetGrouped(true)
		if err := l.SetGroups([]ListGroup{{Key: "trees", Title: "Zeta"}, {Key: "herbs", Title: "Alpha"}}); err != nil {
			t.Fatal(err)
		}
		if err := l.SetItems(samplePlants()); err != nil {
			t.Fatal(err)
		}
		return l
	}
	for _, tt := range []struct {
		name string
		list func(*testing.T) *List
		want string
	}{
		{"flat", func(t *testing.T) *List { return filledList(t, nil) }, "basil,mint,oak,thyme,fern"},
		{"grouped", func(t *testing.T) *List { return groupedList(t, nil) }, "oak,basil,mint,thyme,fern"},
		{"ticks", func(t *testing.T) *List { return tickList(t, func(s *ListSpec) { s.AllRow = true }) }, "basil,mint,thyme,oak,fern"},
		{"outline", outline, "oak,basil,mint,thyme,fern"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := tt.list(t)
			for _, query := range []string{"", "resting", "s"} {
				l.SetFilter(query)
				got, want := l.Shown(), entryRows(l)
				if !slices.Equal(got, want) {
					t.Errorf("filter %q: Shown = %v, rows %s", query, got, shownRows(l))
				}
				if query == "" && tt.want != "" && fmt.Sprint(got) != "["+strings.ReplaceAll(tt.want, ",", " ")+"]" {
					t.Errorf("Shown = %v, want %s", got, tt.want)
				}
			}
		})
	}
}

// Without a filter the entries of a folded group count at the place of their group.
func TestShownCountsFoldedGroups(t *testing.T) {
	l := groupedList(t, nil)
	l.setFolded("herbs", true)
	if got := shownRows(l); got != "[trees],oak,[herbs],[],fern" {
		t.Fatalf("rows = %s", got)
	}
	if got := fmt.Sprint(l.Shown()); got != "[oak basil mint thyme fern]" {
		t.Errorf("Shown = %s", got)
	}
	l.SetFilter("resting")
	if got := fmt.Sprint(l.Shown()); got != "[oak mint fern]" {
		t.Errorf("Shown with a filter = %s", got)
	}
}

// A filter without match gives an empty slice, and a change to the result leaves the list alone.
func TestShownIsACopy(t *testing.T) {
	l := groupedList(t, nil)
	l.SetFilter("no such plant")
	if got := l.Shown(); got == nil || len(got) != 0 {
		t.Errorf("Shown without match = %#v, want an empty slice", got)
	}
	l.SetFilter("")
	got := l.Shown()
	got[0] = "changed"
	if again := l.Shown(); again[0] != "oak" || shownRows(l) != "[trees],oak,[herbs],basil,mint,thyme,[],fern" {
		t.Errorf("a change to the result reached the list: %v, rows %s", again, shownRows(l))
	}
}

// refOf is the target item the marked row answers to.
func refOf(l *List) string {
	r := l.rows[l.cursor]
	switch {
	case r.all:
		return allRef
	case r.isTick:
		return tickRowRef + r.tick
	case r.item < 0:
		return groupRef + r.group
	}
	return string(l.items[r.item].ID)
}

// In a short list the marked row is always drawn with its target, and the head gives way in the order rule,
// titles, note, the line below the search, the search, down to one line for the rows.
func TestShortListKeepsTheSelection(t *testing.T) {
	const note = "Mind the frost."
	typing := func(l *List) { l.Update(press("/")) }
	cases := []struct {
		name   string
		list   func() *List
		search bool
		note   bool
	}{
		{"plain", func() *List { return filledList(t, nil) }, false, false},
		{"held filter", func() *List {
			l := filledList(t, nil)
			typing(l)
			typeList(l, "a")
			l.Update(press("enter"))
			return l
		}, true, false},
		{"typing", func() *List { l := filledList(t, nil); typing(l); return l }, true, false},
		{"as typed", func() *List { return searchedGroupList(t, Styles{}) }, true, false},
		{"note", func() *List { l := filledList(t, nil); l.SetNote(note, false); return l }, false, true},
		{"note and search", func() *List { l := searchedGroupList(t, Styles{}); l.SetNote(note, false); return l }, true, true},
		{"groups", func() *List { return groupedList(t, func(s *ListSpec) {}) }, false, false},
		{"ticks and all", func() *List {
			l := tickList(t, func(s *ListSpec) { s.AllRow = true })
			if err := l.SetTickRows(restingRows(nil)); err != nil {
				t.Fatal(err)
			}
			return l
		}, false, false},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			l := tt.list()
			for h := 1; h <= 5; h++ {
				for c := 0; c < len(l.rows); c++ {
					l.cursor = c
					view, targets := l.View(Styles{}, 60, h)
					if got := strings.Count(view, "\n") + 1; got != h {
						t.Fatalf("height %d: %d lines", h, got)
					}
					found := false
					for _, tg := range targets {
						if tg.Item == refOf(l) && tg.Rect.Y < h {
							found = true
						}
					}
					if !found {
						t.Fatalf("height %d, row %d: no target for %q in\n%s", h, c, refOf(l), view)
					}
					if !strings.Contains(view, "\n>") && !strings.HasPrefix(view, ">") {
						t.Errorf("height %d, row %d: the marked row is not drawn:\n%s", h, c, view)
					}
				}
				// Every head part is one line, so the room beyond the first row goes to search, its line, note, titles, rule in turn.
				l.cursor = 0
				view, _ := l.View(Styles{}, 60, h)
				present := []bool{tt.search, tt.search, tt.note, true, true}
				tall, _ := l.view(Styles{}, 60, 30, searchFrameFrom-1, false) // the search without its frame
				rule := strings.Repeat("-", 40)                               // the rule of the titles, not the line below the search across all cells
				marks := []string{"", "", note, "NAME", "  " + rule}
				if tt.search {
					rows := strings.SplitN(tall, "\n", 3)
					marks[0], marks[1] = rows[0], rows[1]
				}
				left := h - 1
				for i, mark := range marks {
					want := present[i] && left > 0
					if want {
						left--
					}
					if got := strings.Contains(view, mark); present[i] && got != want {
						t.Errorf("height %d: %q drawn %v, want %v:\n%s", h, mark, got, want, view)
					}
				}
			}
		})
	}
}

// A filter without match keeps its sentence in place of the selection at height 1 and 2, and an empty list its own.
func TestShortListKeepsTheSentenceWithoutMatch(t *testing.T) {
	l := filledList(t, nil)
	l.SetFilter("zzz")
	for h := 1; h <= 2; h++ {
		if view, _ := l.View(Styles{}, 80, h); !strings.Contains(view, `No entry matches "zzz". esc clears the filter.`) {
			t.Errorf("height %d, filter without match:\n%s", h, view)
		}
	}
	empty, _ := newSampleList(t, Styles{}, i18n.English, nil)
	if view, _ := empty.View(Styles{}, 60, 1); !strings.Contains(view, "No plants yet; n adds one.") {
		t.Errorf("height 1, empty list:\n%s", view)
	}
}

// wideModalList is a grouped list with ticks and a row of all whose first column holds 79 cells and whose
// free text holds 52 cells plus a mark, more than a dialog is wide.
// modalListOf is a modal list of exactly the given columns and entries.
func modalListOf(t *testing.T, st Styles, cols []Column, items []ListItem, edit func(*ListSpec)) *List {
	t.Helper()
	keys := sampleKeymap(t, st.Charset())
	spec := ListSpec{Columns: cols, Keys: sampleListKeys(), Empty: "list.empty"}
	modalSpec(&spec)
	if edit != nil {
		edit(&spec)
	}
	l, err := NewList(spec, keys, newTranslator(t, i18n.English, modalCatalogs(), keys))
	if err == nil {
		err = l.SetItems(items)
	}
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func wideModalList(t *testing.T, st Styles) (*List, []ListItem) {
	t.Helper()
	var items []ListItem
	for i, g := range []string{"alpha", "alpha", "beta"} {
		name := fmt.Sprintf("n%d", i) + strings.Repeat("n", 77)
		items = append(items, ListItem{ID: ItemID(name), Group: g,
			Cells: []string{name, strings.Repeat("d", 52) + "  (listed only)"}})
	}
	l := modalListOf(t, st, []Column{{Title: "col.name"}, {Title: "col.state", Flex: true}}, items, func(s *ListSpec) { s.AllRow = true })
	l.SetGrouped(true)
	return l, items
}

func modalFrame(t *testing.T, l *List, st Styles, w, h int) (Rect, string, []Target) {
	t.Helper()
	view, targets, ok := l.Overlay(st, sampleScreen(w, h), w, h, Rect{Width: w, Height: h})
	if !ok {
		t.Fatalf("no modal in %dx%d", w, h)
	}
	return overlayFrame(t, view), ansi.Strip(view), targets
}

func TestListModalWidthFollowsTheEntries(t *testing.T) {
	st := looks(t)["dark"]
	l, items := wideModalList(t, st)
	// The need is 2 + 8 before the first column + 79 + 2 + 67 = 158 > 142, so the room less its margin rules.
	frame, text, targets := modalFrame(t, l, st, 150, 42)
	if frame.Width != 142+4 || frame.X != 2 {
		t.Errorf("frame at 150x42 = %+v, want 146 wide, centred", frame)
	}
	rows := strings.Split(text, "\n")
	if !strings.Contains(rows[frame.Y+4], "STATE") {
		t.Errorf("the head misses the second column: %q", rows[frame.Y+4])
	}
	// The free text gets all the room right of the first column: 142 - 2 - 8 - 79 - 2 = 51 cells.
	if want := items[0].Cells[0] + "  " + strings.Repeat("d", 50) + "…"; !strings.Contains(text, want) {
		t.Errorf("the second column is not 51 cells wide:\n%s", text)
	}
	// A click on the right of the wider modal hits its row, a click beside the frame none.
	rowY := slices.IndexFunc(rows, func(r string) bool { return strings.Contains(r, items[0].Cells[0]) })
	if res := clickTargets(targets, frame.X+frame.Width-4, rowY); res.Item != string(items[0].ID) || !res.Handled {
		t.Errorf("click on the right of a row = %+v", res)
	}
	if res := clickTargets(targets, frame.X-1, rowY); res.Handled {
		t.Errorf("click beside the frame = %+v", res)
	}

	// Room 300: as wide as the entries need, centred: 158 + 4.
	frame, _, _ = modalFrame(t, l, st, 300, 42)
	if frame.Width != 158+4 || frame.X != (300-frame.Width)/2 {
		t.Errorf("frame at 300x42 = %+v, want 162 wide, centred", frame)
	}

	// Room 100: the room less its margin, the columns give way by the old rules: the first one stays whole,
	// the free text is left with what remains.
	frame, text, _ = modalFrame(t, l, st, 100, 42)
	if frame.Width != 92+4 || !strings.Contains(text, items[0].Cells[0]+"  …") {
		t.Errorf("frame at 100x42 = %+v:\n%s", frame, text)
	}

	// A room under 44 cells draws no modal.
	if _, _, ok := l.Overlay(st, sampleScreen(43, 42), 43, 42, Rect{Width: 43, Height: 42}); ok {
		t.Error("a modal in a room of 43 cells")
	}
}

func TestListModalWidthStaysWhileTheListChanges(t *testing.T) {
	st := looks(t)["dark"]
	l, _ := wideModalList(t, st)
	want, _, _ := modalFrame(t, l, st, 300, 42)
	same := func(what string) {
		t.Helper()
		if got, _, _ := modalFrame(t, l, st, 300, 42); got.Width != want.Width || got.X != want.X {
			t.Errorf("%s: frame %+v, want width %d", what, got, want.Width)
		}
	}
	typeList(l, "zzz")
	same("a filter without match")
	l.Update(keyOf("backspace"))
	l.Update(keyOf("backspace"))
	l.Update(keyOf("backspace"))
	typeList(l, "n2")
	same("a filter with one entry")
	l.Update(keyOf("backspace"))
	l.Update(keyOf("backspace"))
	keysTo(l, "last")
	same("scrolled")
	l.Reset()
	keysTo(l, "left")
	if len(l.folded) == 0 {
		t.Fatal("no group folded")
	}
	same("a folded group")
}

func TestListModalOfShortEntriesKeepsTheWidthOfDialogs(t *testing.T) {
	st := looks(t)["dark"]
	l := modalListOf(t, st, []Column{{Title: "col.name"}}, []ListItem{{ID: "a", Cells: []string{"basil"}}, {ID: "b", Cells: []string{"mint"}}}, nil)
	if frame, _, _ := modalFrame(t, l, st, 150, 42); frame.Width != dialogMaxInner+4 {
		t.Errorf("frame = %+v, want %d wide", frame, dialogMaxInner+4)
	}
}

func TestListFilterTakesADeletionBack(t *testing.T) {
	l := filledList(t, nil)
	l.Act(l.spec.Keys.Search)
	typeList(l, "mint")
	keysTo(l, "ctrl+u")
	if all := shownRows(l); !strings.Contains(all, "oak") {
		t.Fatalf("without a filter: %s", all)
	}
	if _, handled := keysTo(l, "ctrl+z"); !handled || l.query.String() != "mint" || strings.Contains(shownRows(l), "oak") {
		t.Errorf("handled %v, filter %q, rows %s", handled, l.query.String(), shownRows(l))
	}
}

// filterStart puts the cursor at the start of the filter text, where home and end are keys of the rows.
func filterStart(l *List) {
	l.Update(tea.KeyPressMsg{Code: tea.KeyHome, Mod: tea.ModShift})
	l.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
}
