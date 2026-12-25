package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func TestFlatFilterBarAndSearchFieldStandOnLines(t *testing.T) {
	for look, st := range looks(t) {
		keys := sampleKeymap(t, CharsetUnicode)
		b, err := NewFilterBar(FilterBarSpec{Fields: sampleFields(), Keys: sampleFilterKeys, FieldLook: FieldsFlat}, keys,
			newTranslator(t, i18n.English, listCatalogs(), keys))
		if err != nil {
			t.Fatal(err)
		}
		b.Focus(false)
		view, targets := b.View(st, 100)
		lines := strings.Split(view, "\n")
		if len(lines) != 2 || b.Height() != 2 || ansi.StringWidth(lines[0]) != 100 || ansi.StringWidth(lines[1]) != 100 {
			t.Fatalf("%s: %q", look, view)
		}
		if strings.Contains(ansi.Strip(lines[0]), "> ") || !ruleLine(st, lines[1], true) || !ruleLine(st, lines[1], false) {
			t.Errorf("%s: %q", look, ansi.Strip(view))
		}
		for _, tg := range targets {
			if tg.Rect.Height != 2 {
				t.Errorf("%s: target %+v", look, tg)
			}
		}
		// Too narrow for the fields, the button takes one row and the bar keeps its two.
		if view, targets = b.View(st, 20); strings.Count(view, "\n") != 1 {
			t.Errorf("%s narrow: %q", look, view)
		}
		b.View(st, 100)
		b.Update(keyOf("enter"))
		panel, pt := b.ValueList(st, 60, 20)
		rows := strings.Split(ansi.Strip(panel), "\n")
		if !ruleLine(st, rows[2], true) {
			t.Errorf("%s: no line below the search line\n%s", look, ansi.Strip(panel))
		}
		for _, tg := range pt {
			if strings.HasPrefix(tg.Item, optionRef) && tg.Rect.Y < 3 {
				t.Errorf("%s: a value target lies on the search line: %+v", look, tg)
			}
		}
		b.open = false
		b.openModal()
		modal, mt := b.ModalView(st, 40, 20)
		if !ruleLine(st, strings.Split(modal, "\n")[1], true) {
			t.Errorf("%s: modal\n%s", look, ansi.Strip(modal))
		}
		for _, tg := range mt {
			if strings.HasPrefix(tg.Item, modalValueRef) && tg.Rect.Height != 2 {
				t.Errorf("%s: modal target %+v", look, tg)
			}
		}
	}
}

func TestFlatListSearchFieldStandsOnALine(t *testing.T) {
	for look, st := range looks(t) {
		list, _ := newSampleList(t, st, i18n.English, func(s *ListSpec) { s.FieldLook, s.Search = FieldsFlat, SearchAsTyped })
		view, targets := list.View(st, 40, 12)
		lines := strings.Split(view, "\n")
		if len(lines) != 12 || !ruleLine(st, lines[1], true) || ansi.StringWidth(lines[0]) != 40 {
			t.Errorf("%s: %q", look, ansi.Strip(view))
		}
		if i := slices.IndexFunc(targets, func(t Target) bool { return t.Action == list.spec.Keys.Search }); i >= 0 && targets[i].Rect.Height != 2 {
			t.Errorf("%s: search target %+v", look, targets[i])
		}
		list.SetFocused(false)
		view, _ = list.View(st, 40, 12)
		if l := strings.Split(view, "\n")[1]; ruleLine(st, l, true) || !ruleLine(st, l, false) {
			t.Errorf("%s: without focus %q", look, ansi.Strip(l))
		}
		// The line gives way before the search field itself does.
		view, _ = list.View(st, 40, 2)
		if strings.Count(view, "\n") != 1 {
			t.Errorf("%s: %q", look, view)
		}
	}
}

func TestFlatChatDraftStandsOnALine(t *testing.T) {
	for look, st := range looks(t) {
		c := newChat(t, i18n.English)
		c.spec.FieldLook = FieldsFlat
		c.active, c.at = true, chatAtField
		view, _ := c.View(st, 60, 10)
		lines := strings.Split(view, "\n")
		if len(lines) != 10 || !ruleLine(st, lines[9], true) {
			t.Errorf("%s: %q", look, ansi.Strip(view))
		}
	}
}

func TestFlatFileBrowserSearchFieldStandsOnALine(t *testing.T) {
	for look, st := range looks(t) {
		b := optionLoaded(t, func(s *FileBrowserSpec) { s.FieldLook = FieldsFlat })
		b.Update(press("/"))
		view, _ := b.View(st, 60, 14)
		checkFlat(t, look, st, view, 60, 14, true)
	}
}

func TestFlatListWithoutSearchKeepsItsModalHeight(t *testing.T) {
	st := looks(t)["mono"]
	height := func(look FieldLook, search ListSearch) int {
		l, _ := newSampleList(t, st, i18n.English, func(s *ListSpec) { s.FieldLook, s.Search = look, search })
		return l.wanted(40, st)
	}
	if framed, flat := height(FieldsFramed, SearchNone), height(FieldsFlat, SearchNone); flat != framed {
		t.Errorf("without a search the flat list wants %d rows, the framed one %d", flat, framed)
	}
	if framed, flat := height(FieldsFramed, SearchAsTyped), height(FieldsFlat, SearchAsTyped); flat != framed+1 {
		t.Errorf("with a search the flat list wants %d rows, the framed one %d", flat, framed)
	}
}
