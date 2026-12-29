package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func wheelItems(n int) []ListItem {
	items := make([]ListItem, n)
	for i := range items {
		items[i] = ListItem{ID: ItemID(fmt.Sprintf("e%02d", i)), Cells: []string{fmt.Sprintf("e%02d", i)}}
	}
	return items
}

// The wheel moves the rows in sight and never the selection; a key that acts on a selection out of sight only
// brings it into sight, a key that moves it brings it back and goes on from there.
func TestListWheelScrollsAndLeavesTheSelection(t *testing.T) {
	a := newWindowApp(t, 80, 24)
	l, err := NewList(ListSpec{Columns: []Column{{Title: "w.name"}}, Keys: windowListKeys(), Search: SearchNone, Empty: "w.empty"}, a.keys, a.text)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetItems(wheelItems(30)); err != nil {
		t.Fatal(err)
	}
	var targets []Target
	draw := func(height int) string {
		var view string
		view, targets = l.View(looks(t)["noneascii"], 40, height)
		return ansi.Strip(view)
	}
	draw(8)
	marked := func() ItemID { id, _ := l.Selected(); return id }
	first := marked()
	if l.CanWheel(-1) || !l.CanWheel(1) {
		t.Fatal("at the top the wheel moves down only")
	}
	l.Wheel(1)
	if view := draw(8); marked() != first || l.offset != WheelTextLines || strings.Contains(view, "e00") {
		t.Fatalf("one notch: offset %d, mark %s\n%s", l.offset, marked(), view)
	}
	l.Wheel(100)
	if view := draw(8); l.CanWheel(1) || !strings.Contains(view, "e29") || marked() != first {
		t.Fatalf("at the end: mark %s\n%s", marked(), view)
	}
	for _, k := range []tea.KeyPressMsg{{Code: tea.KeyEnter}, {Code: tea.KeyDelete}} {
		l.Wheel(100)
		if open, handled := l.Update(k); open != "" || !handled {
			t.Fatalf("%s acted out of sight: %q, %v", k, open, handled)
		}
		if view := draw(8); !strings.Contains(view, "e00") {
			t.Fatalf("%s did not bring the selection into sight\n%s", k, view)
		}
	}
	if open, _ := l.Update(keyPress("enter")); open != first {
		t.Fatalf("enter in sight opened %q", open)
	}
	l.Wheel(100)
	l.Update(keyPress("down"))
	if view := draw(8); marked() != "e01" || !strings.Contains(view, "e01") {
		t.Fatalf("down from out of sight: %s\n%s", marked(), view)
	}
	l.Wheel(100)
	draw(8)
	for _, tg := range targets {
		if tg.Item != "" && tg.Item != scrollRef {
			l.Click(MouseResult{Handled: true, Zone: ZoneRows, Item: tg.Item})
			if string(marked()) != tg.Item || !strings.Contains(draw(8), tg.Item) {
				t.Fatalf("a click after scrolling marked %s, not %s", marked(), tg.Item)
			}
			break
		}
	}
	// The application marking the entry in force again keeps the rows in sight; another one comes into sight.
	l.Select("e00")
	draw(8)
	l.Wheel(100)
	if l.Select("e00"); strings.Contains(draw(8), "e00") {
		t.Fatal("marking the marked entry again scrolled")
	}
	if l.Select("e02"); !strings.Contains(draw(8), "e02") {
		t.Fatal("a newly marked entry is out of sight")
	}
	// Resizing and filtering leave a valid view, and a list that fits does not scroll.
	l.Wheel(100)
	draw(8)
	if view := draw(60); l.offset != 0 || l.CanWheel(1) || !strings.Contains(view, "e29") {
		t.Fatalf("all in sight: offset %d\n%s", l.offset, view)
	}
	l.Wheel(3)
	if draw(60); l.offset != 0 {
		t.Fatalf("a list that fits scrolled to %d", l.offset)
	}
}

func TestFileBrowserWheelKeepsTheMark(t *testing.T) {
	var entries []FileEntry
	for i := range 30 {
		entries = append(entries, FileEntry{Name: fmt.Sprintf("f%02d", i)})
	}
	b := loaded(t, i18n.English, nil, entries)
	plainView(t, b, 80, 10)
	b.Wheel(100)
	plainView(t, b, 80, 10)
	if e, _ := b.Selected(); e.Name != "f00" || b.CanWheel(1) {
		t.Fatalf("mark %q", e.Name)
	}
	res, handled := b.Update(keyPress("enter"))
	if !handled || res.Action != nil {
		t.Fatalf("enter acted out of sight: %+v", res)
	}
	plainView(t, b, 80, 10)
	if res, _ = b.Update(keyPress("enter")); res.Action == nil || res.Action.Entry.Name != "f00" {
		t.Fatalf("enter in sight: %+v", res)
	}
	b.Wheel(100)
	b.Update(keyPress("down"))
	if e, _ := b.Selected(); e.Name != "f01" || !strings.Contains(strings.Join(plainView(t, b, 80, 10), "\n"), "f01") {
		t.Fatalf("down from out of sight: %q", e.Name)
	}
}

func TestSuggestionWheelKeepsTheMark(t *testing.T) {
	var all []Suggestion
	for i := range 20 {
		all = append(all, Suggestion{Text: fmt.Sprintf("s%02d", i)})
	}
	s := newSuggestLine("", func(string) []Suggestion { return all })
	s.step(1)
	s.wheel(1)
	if start, _ := s.window(); start != WheelTextLines || s.mark != 0 {
		t.Fatalf("one notch: start %d, mark %d", start, s.mark)
	}
	s.wheel(100)
	if start, end := s.window(); start != 15 || end != 20 || s.canWheel(1) {
		t.Fatalf("at the end: %d to %d", start, end)
	}
	if !s.reveal() || s.reveal() {
		t.Fatal("the first key only brings the mark into sight")
	}
	s.wheel(100)
	s.step(1)
	if start, _ := s.window(); s.mark != 1 || start != 1 {
		t.Fatalf("down from out of sight: mark %d, start %d", s.mark, start)
	}
}

func TestDialogWheelScrollsTheSuggestions(t *testing.T) {
	var all []Suggestion
	for i := range 20 {
		all = append(all, Suggestion{Text: fmt.Sprintf("s%02d", i)})
	}
	d := newSuggestDialog(t, suggestSpec(func(string) []Suggestion { return all }))
	overlayText(t, d, 30)
	d.Wheel(1)
	if d.input.sight.offset != WheelTextLines || d.input.marked {
		t.Fatalf("first suggestion %d", d.input.sight.offset)
	}
}

func TestFilterBarWheelKeepsTheCursorAndFocus(t *testing.T) {
	keys := sampleKeymap(t, CharsetUnicode)
	var opts []Choice
	for i := range 20 {
		opts = append(opts, Choice{ID: ChoiceID(fmt.Sprint("o", i)), Text: fmt.Sprint("o", i)})
	}
	fields := sampleFields()
	fields[0].Options, fields[0].Selected = opts, "o0"
	b, err := NewFilterBar(FilterBarSpec{Fields: fields, Keys: sampleFilterKeys}, keys, newTranslator(t, i18n.English, listCatalogs(), keys))
	if err != nil {
		t.Fatal(err)
	}
	st := looks(t)["noneascii"]
	b.focus = 0
	b.openList(0)
	b.ValueList(st, 40, 12)
	b.wheelValues(100)
	b.ValueList(st, 40, 12)
	if b.choice != 0 || b.values.offset != 20-b.page || b.canWheelValues(1) {
		t.Fatalf("choice %d, first %d", b.choice, b.values.offset)
	}
	if changed, _ := keysTo2(b, "enter"); len(changed) != 0 || !b.open {
		t.Fatalf("enter took a value out of sight: %v", changed)
	}
	b.wheelValues(100)
	keysTo2(b, "down")
	if b.ValueList(st, 40, 12); b.choice != 1 || b.values.offset != 1 {
		t.Fatalf("down from out of sight: choice %d, first %d", b.choice, b.values.offset)
	}

	b.openModal()
	b.ModalView(st, 40, 1)
	b.wheelFields(100)
	b.ModalView(st, 40, 1)
	if b.mfocus != 0 || b.mview.offset == 0 || b.canWheelFields(1) {
		t.Fatalf("focus %d, first field %d", b.mfocus, b.mview.offset)
	}
	keysTo2(b, "enter")
	if b.ModalView(st, 40, 1); !b.modal || b.mview.offset != 0 {
		t.Fatalf("enter applied out of sight, first field %d", b.mview.offset)
	}
}

func TestContextMenuWheelKeepsTheMark(t *testing.T) {
	c := sampleMenu(t, 1, 1, 6)
	st := looks(t)["noneascii"]
	c.body(st, 20, 3)
	at := c.cursor
	c.Wheel(1)
	c.body(st, 20, 3)
	if c.cursor != at || c.offset != WheelTextLines || c.CanWheel(1) {
		t.Fatalf("mark %d, offset %d", c.cursor, c.offset)
	}
	if act, _ := c.act(c.spec.Keys.Enter); act != "" {
		t.Fatalf("enter ran %q out of sight", act)
	}
	c.body(st, 20, 3)
	if act, _ := c.act(c.spec.Keys.Enter); act == "" {
		t.Fatal("enter in sight ran nothing")
	}
}

func TestActionOverviewWheelKeepsTheSelection(t *testing.T) {
	o := newActionOverview(t, i18n.English, "")
	st := looks(t)["noneascii"]
	o.body(st, 60, 4)
	first, _ := o.Selected()
	o.Wheel(100)
	o.body(st, 60, 4)
	if id, _ := o.Selected(); id != first || o.CanWheel(1) || o.offset == 0 {
		t.Fatalf("selection %q, offset %d", id, o.offset)
	}
	if act, _ := o.Update(keyPress("enter")); act != "" {
		t.Fatalf("enter ran %q out of sight", act)
	}
	o.body(st, 60, 4)
	if act, _ := o.Update(keyPress("enter")); act != first {
		t.Fatalf("enter in sight ran %q", act)
	}
}

func TestHelpSearchWheelKeepsTheHit(t *testing.T) {
	h := newSearchHelp(t, i18n.English)
	searchFor(t, h, "e")
	helpPlain(t, h, 60, 8)
	if !(len(h.search.hits) > h.search.shown) {
		t.Fatalf("%d hits, %d shown", len(h.search.hits), h.search.shown)
	}
	h.Wheel(100)
	helpPlain(t, h, 60, 8)
	if h.search.cursor != 0 || h.search.view.offset == 0 {
		t.Fatalf("hit %d, first %d", h.search.cursor, h.search.view.offset)
	}
}

func TestPathNavWheelKeepsTheMark(t *testing.T) {
	a := newWindowApp(t, 80, 24)
	nav, err := NewPathNav(PathNavKeys{Up: "up", Down: "down", PageUp: "pageup", PageDown: "pagedown", First: "first", Last: "last",
		Left: "left", Right: "right", Enter: "enter", Back: ActionBack}, a.keys, a.text)
	if err != nil {
		t.Fatal(err)
	}
	var spec FrameSpec
	for i := range 20 {
		id := AreaID(fmt.Sprintf("a%02d", i))
		spec.Areas = append(spec.Areas, Area{ID: id, Title: TextID(id)})
	}
	spec.ActiveArea = "a00"
	if !nav.OpenAreas(spec) {
		t.Fatal("nothing opened")
	}
	st := looks(t)["noneascii"]
	nav.View(st, 40, 8)
	nav.Wheel(100)
	nav.View(st, 40, 8)
	if nav.CanWheel(1) || !nav.CanWheel(-1) {
		t.Fatal("the rows are not at their end")
	}
	if choice, _ := nav.Update(keyPress("enter")); choice != (PathChoice{}) || !nav.Open() {
		t.Fatalf("enter chose %+v out of sight", choice)
	}
	nav.View(st, 40, 8)
	if choice, _ := nav.Update(keyPress("enter")); choice.Area != "a00" {
		t.Fatalf("enter in sight chose %+v", choice)
	}
}
