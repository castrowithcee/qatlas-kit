package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func TestUnknownFieldLookIsRefused(t *testing.T) {
	keys := sampleKeymap(t, CharsetUnicode)
	spec := sampleFormSpec()
	spec.FieldLook = FieldsFlat + 1
	if _, err := NewForm(spec, keys, newTranslator(t, i18n.English, formCatalogs(), keys)); err == nil {
		t.Error("the form takes an unknown look")
	}
	if _, err := NewFilterBar(FilterBarSpec{Fields: sampleFields(), Keys: sampleFilterKeys, FieldLook: FieldsFlat + 1}, keys,
		newTranslator(t, i18n.English, listCatalogs(), keys)); err == nil {
		t.Error("the filter bar takes an unknown look")
	}
	bad := FieldsFlat + 1
	hk, ek := f9Keymap(t), logKeymap(t)
	help := searchSpec(i18n.English)
	help.FieldLook = bad
	_, helpErr := NewHelp(help, hk, newTranslator(t, i18n.English, helpCatalogs(), hk))
	_, overviewErr := NewActionOverview(ActionOverviewSpec{Keys: actionOverviewKeys(), FieldLook: bad}, ek, newTranslator(t, i18n.English, nil, ek))
	_, logErr := NewLogView(LogViewSpec{Keys: logKeys(), FieldLook: bad}, ek, newTranslator(t, i18n.English, nil, ek))
	edKeys, edText := editorParts(t, i18n.English)
	_, editorErr := NewEditor(EditorSpec{Keys: editorKeySet(), FieldLook: bad}, edKeys, edText)
	dialog := unlockSpec()
	dialog.FieldLook = bad
	_, dialogErr := NewDialog(dialog, keys, newTranslator(t, i18n.English, formCatalogs(), keys))
	tk, dk := textKeymap(t), docKeymap(t)
	_, textErr := NewTextView(TextViewSpec{Keys: textKeys(), FieldLook: bad}, tk, newTranslator(t, i18n.English, nil, tk))
	docs := sampleDocTabsKeys()
	docs.FieldLook = bad
	_, docsErr := NewDocTabs(docs, dk, newTranslator(t, i18n.English, frameCatalogs(), dk))
	for part, err := range map[string]error{"text view": textErr, "document tabs": docsErr, "help": helpErr, "action overview": overviewErr, "log view": logErr,
		"editor": editorErr, "dialog": dialogErr} {
		if err == nil || !strings.Contains(err.Error(), "unknown field look") {
			t.Errorf("%s takes an unknown look: %v", part, err)
		}
	}
}

func TestFlatHelpSearchStandsOnALine(t *testing.T) {
	for look, st := range looks(t) {
		spec := searchSpec(i18n.English)
		spec.FieldLook = FieldsFlat
		keys := f9Keymap(t)
		h, err := NewHelp(spec, keys, newTranslator(t, i18n.English, helpCatalogs(), keys))
		if err != nil {
			t.Fatal(err)
		}
		searchFor(t, h, "water")
		view, _ := h.View(st, 60, 20)
		checkFlat(t, look, st, view, 60, 20, true)
		if view, _ = h.View(st, 60, 3); anyRule(st, view) || !strings.Contains(ansi.Strip(view), "water") {
			t.Errorf("%s: low %q", look, ansi.Strip(view))
		}
	}
}

func TestFlatActionOverviewFilterStandsOnALine(t *testing.T) {
	for look, st := range looks(t) {
		o := newActionOverview(t, i18n.English, "", func(s *ActionOverviewSpec) { s.FieldLook = FieldsFlat })
		search := func(tg Target) bool { return tg.Action == o.spec.Keys.Search }
		view, targets := o.View(st, 60, 20)
		checkFlat(t, look, st, view, 60, 20, false)
		twoRows(t, look, targets, search)
		o.searching = true
		view, _ = o.View(st, 60, 20)
		checkFlat(t, look, st, view, 60, 20, true)
		screen := strings.TrimSuffix(strings.Repeat(strings.Repeat(" ", 80)+"\n", 30), "\n")
		over, targets, ok := o.Overlay(st, screen, 80, 30, Rect{Width: 80, Height: 30})
		if !ok || !anyRule(st, over) {
			t.Fatalf("%s: overlay %v\n%s", look, ok, ansi.Strip(over))
		}
		twoRows(t, look, targets, search)
		if view, _ = o.View(st, 60, 5); anyRule(st, view) {
			t.Errorf("%s: low %q", look, ansi.Strip(view))
		}
		// The frame is drawn with the same character, so the height of the target tells whether the line stands.
		over, targets, ok = o.Overlay(st, screen, 80, 30, Rect{Width: 80, Height: 9})
		if i := slices.IndexFunc(targets, search); !ok || i < 0 || targets[i].Rect.Height != 1 {
			t.Errorf("%s: low overlay %v\n%s", look, ok, ansi.Strip(over))
		}
	}
}

func TestFlatLogViewSearchAndFilterStandOnLines(t *testing.T) {
	for look, st := range looks(t) {
		l := newLog(t, LogViewSpec{FieldLook: FieldsFlat}, i18n.English)
		l.Append(numbered(20)...)
		l.searching = true
		view, targets := l.View(st, 60, 8)
		checkFlat(t, look, st, view, 60, 8, true)
		twoRows(t, look, targets, func(tg Target) bool { return tg.Action == l.spec.Keys.Search })
		if view, _ = l.View(st, 60, 2); anyRule(st, view) || strings.Count(view, "\n") != 1 {
			t.Errorf("%s: low %q", look, ansi.Strip(view))
		}
		l.searching = false
		l.openFilter()
		view, _ = l.ModalView(st, 60, 12)
		checkFlat(t, look, st, view, 60, 12, true)
	}
}

func TestFlatEditorSearchFieldsStandOnLines(t *testing.T) {
	for look, st := range looks(t) {
		e := newEditor(t, EditorSpec{FieldLook: FieldsFlat}, "one\ntwo")
		e.openSearch()
		view, targets := e.View(st, 60, 10)
		lines := checkFlat(t, look, st, view, 60, 10, true)
		if !slices.ContainsFunc(lines, func(l string) bool { return ruleLine(st, l, false) }) {
			t.Errorf("%s: the field without focus has no line\n%s", look, ansi.Strip(view))
		}
		twoRows(t, look, targets, func(tg Target) bool { return tg.Item == editorFindItem })
		twoRows(t, look, targets, func(tg Target) bool { return tg.Item == editorReplaceItem })
		// Without room for both lines the fields and the status row stay.
		view, targets = e.View(st, 60, 5)
		if strings.Count(view, "\n") != 4 || anyRule(st, view) ||
			!slices.ContainsFunc(targets, func(tg Target) bool { return tg.Item == editorReplaceItem }) {
			t.Errorf("%s: low %q", look, ansi.Strip(view))
		}
	}
}

func TestFlatDialogInputStandsOnALine(t *testing.T) {
	for look, st := range looks(t) {
		spec := unlockSpec()
		spec.FieldLook = FieldsFlat
		d := newSampleDialog(t, spec, i18n.English)
		input := func(tg Target) bool { return tg.Item == dialogInputRef }
		view, targets := d.View(st, 50, 12)
		checkFlat(t, look, st, view, 50, 12, true)
		twoRows(t, look, targets, input)
		screen := strings.TrimSuffix(strings.Repeat(strings.Repeat(" ", 80)+"\n", 24), "\n")
		over, targets, ok := d.Overlay(st, screen, 80, 24, Rect{Width: 80, Height: 24})
		if !ok || !anyRule(st, over) {
			t.Fatalf("%s: overlay %v", look, ok)
		}
		twoRows(t, look, targets, input)
		// The lowest room the dialog still draws over the screen holds the input without its line.
		low := 24
		for low > 1 {
			if _, _, ok := d.Overlay(st, screen, 80, 24, Rect{Width: 80, Height: low - 1}); !ok {
				break
			}
			low--
		}
		over, targets, _ = d.Overlay(st, screen, 80, 24, Rect{Width: 80, Height: low})
		if i := slices.IndexFunc(targets, input); i < 0 || targets[i].Rect.Height != 1 {
			t.Errorf("%s: low overlay\n%s", look, ansi.Strip(over))
		}
		view, targets = d.View(st, 50, 3)
		if i := slices.IndexFunc(targets, input); i < 0 || targets[i].Rect.Height != 1 || anyRule(st, view) {
			t.Errorf("%s: low view %q", look, ansi.Strip(view))
		}
	}
}

func TestFlatTextViewSearchStandsOnALine(t *testing.T) {
	for look, st := range looks(t) {
		v := newText(t, TextViewSpec{FieldLook: FieldsFlat}, i18n.English)
		v.searching = true
		view, targets := v.View(st, 60, 8)
		checkFlat(t, look, st, view, 60, 8, true)
		twoRows(t, look, targets, func(tg Target) bool { return tg.Action == v.spec.Keys.Search })
		if view, _ = v.View(st, 60, 2); anyRule(st, view) || strings.Count(view, "\n") != 1 {
			t.Errorf("%s: low %q", look, ansi.Strip(view))
		}
	}
}
