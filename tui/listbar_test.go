package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// barredList is a list that filters as typed, with its filter bar inside.
func barredList(t *testing.T, edit func(*ListSpec)) (*List, *FilterBar) {
	t.Helper()
	l := filledList(t, func(s *ListSpec) {
		s.Search = SearchAsTyped
		if edit != nil {
			edit(s)
		}
	})
	b := sampleBar(t, l.keys, i18n.English, nil)
	if err := l.SetBar(b); err != nil {
		t.Fatal(err)
	}
	return l, b
}

func TestSetMatchDecidesWhatShows(t *testing.T) {
	l := filledList(t, func(s *ListSpec) { s.Search = SearchAsTyped })
	l.SetGrouped(true)
	all := l.Shown()
	only := all[len(all)-1]
	l.SetMatch(func(id ItemID) bool { return id == only })
	if got := l.Shown(); !slices.Equal(got, []ItemID{only}) || len(l.rows) != 2 || selected(t, l) != only {
		t.Fatalf("shown %v in %d rows", got, len(l.rows))
	}
	// What is typed is the query of the application and finds nothing by itself.
	keysTo(l, "z")
	if got := l.Shown(); l.Query() != "z" || !slices.Equal(got, []ItemID{only}) {
		t.Errorf("query %q shows %v", l.Query(), got)
	}
	l.SetFilter("")
	l.SetMatch(func(ItemID) bool { return false })
	l.SetEmpty("Nothing left.")
	if out, _ := l.View(looks(t)["noneascii"], 60, 10); !strings.Contains(out, "Nothing left.") {
		t.Errorf("the sentence is missing:\n%s", out)
	}
	l.SetMatch(nil)
	if got := l.Shown(); !slices.Equal(got, all) {
		t.Errorf("shown %v, want %v", got, all)
	}
}

func TestListLeadsToItsBarAndBack(t *testing.T) {
	l, b := barredList(t, nil)
	st := looks(t)["noneascii"]
	draw := func() string { out, _ := l.View(st, 70, 14); return ansi.Strip(out) }
	if out := draw(); !strings.Contains(strings.Split(out, "\n")[1], "[") && !strings.Contains(strings.Split(out, "\n")[1], ":") {
		t.Fatalf("the bar does not stand below the search:\n%s", out)
	}
	keysTo(l, "tab", "tab", "right")
	if !b.Focused() || b.Value("state") != "on" {
		t.Fatalf("focused %v, state %q", b.Focused(), b.Value("state"))
	}
	if out := draw(); strings.Contains(strings.Join(strings.Split(out, "\n")[2:], "\n"), "\n> ") {
		t.Errorf("a row is marked beside the field:\n%s", out)
	}
	// Past the last field the focus is back at the rows, as after back.
	if _, handled := keysTo(l, "tab"); !handled || b.Focused() {
		t.Error("next does not leave the bar")
	}
	if _, handled := keysTo(l, "shift+tab", "esc"); !handled || b.Focused() {
		t.Error("back does not leave the bar")
	}
	// A typed character goes into the search, also from a field.
	if keysTo(l, "tab", "a"); b.Focused() || l.Query() != "a" {
		t.Errorf("focused %v, query %q", b.Focused(), l.Query())
	}
	l.SetFilter("")
	// The open list of values has its own search, stands over the rows, and gives the focus back with a value.
	keysTo(l, "tab", "tab", "enter")
	if out := draw(); !l.Unfolded() || l.Input() != InputText || !strings.Contains(out, "Inactive") {
		t.Fatalf("no list of values:\n%s", out)
	}
	keysTo(l, "i", "n", "a", "enter")
	if b.Focused() || l.Unfolded() || b.Value("state") != "off" || l.Query() != "" {
		t.Errorf("focused %v, state %q, query %q", b.Focused(), b.Value("state"), l.Query())
	}
	// The same by clicks on the keys of the key line.
	l.Act("next")
	l.Act("enter")
	l.Act("down")
	l.Act("enter")
	if b.Focused() || b.Value("group") != "none" {
		t.Errorf("focused %v, group %q", b.Focused(), b.Value("group"))
	}
}

func TestListWithBarInEverySize(t *testing.T) {
	for _, flat := range []FieldLook{FieldsFramed, FieldsFlat} {
		for width := 1; width < 90; width += 8 {
			for height := 1; height < 20; height += 2 {
				for _, open := range []bool{false, true} {
					l, b := barredList(t, func(s *ListSpec) { s.FieldLook = flat })
					b.look = flat
					st := looks(t)["noneascii"]
					l.View(st, width, height)
					if open {
						keysTo(l, "tab", "enter")
					}
					out, targets := l.View(st, width, height)
					lines := strings.Split(out, "\n")
					if len(lines) != height {
						t.Fatalf("%dx%d open %v: %d lines", width, height, open, len(lines))
					}
					for _, line := range lines {
						if w := ansi.StringWidth(line); w != width {
							t.Fatalf("%dx%d open %v: %d cells in %q", width, height, open, w, line)
						}
					}
					for _, tg := range targets {
						if tg.Rect.Y+tg.Rect.Height > height {
							t.Fatalf("%dx%d open %v: target %+v", width, height, open, tg.Rect)
						}
					}
				}
			}
		}
	}
	// Where the bar has no room it takes no keys and has no hint.
	l, b := barredList(t, nil)
	l.View(looks(t)["noneascii"], 60, 2)
	if _, handled := keysTo(l, "tab"); handled || b.Focused() {
		t.Error("a bar out of sight has the focus")
	}
	if slices.ContainsFunc(l.Hints(), func(h Hint) bool { return h.Action == "next" }) {
		t.Error("a bar out of sight has a hint")
	}
}

func TestSetBarRejects(t *testing.T) {
	l := filledList(t, nil)
	if err := l.SetBar(sampleBar(t, l.keys, i18n.English, l)); err == nil {
		t.Error("a bar above its own list is taken")
	}
	b := sampleBar(t, l.keys, i18n.English, nil)
	b.nav.Next = l.spec.Keys.Down
	if err := l.SetBar(b); err == nil {
		t.Error("a key of the list is taken")
	}
	if err := l.SetBar(nil); err != nil {
		t.Error(err)
	}
}

// The windows of the list keep their size while an application narrows the entries, and have room for the values.
func TestListModalWithBarKeepsItsSize(t *testing.T) {
	l, _ := barredList(t, nil)
	st := looks(t)["noneascii"]
	frame := func() int {
		out, _, ok := l.Overlay(st, "", 90, 30, Rect{Width: 90, Height: 30})
		if !ok {
			t.Fatal("no room")
		}
		return strings.Count(ansi.Strip(out), "|")
	}
	before := frame()
	l.SetMatch(func(ItemID) bool { return false })
	if after := frame(); after != before {
		t.Errorf("the frame changes: %d, %d", before, after)
	}
}
