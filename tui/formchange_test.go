package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// flatForm is a form of fields without sections and buttons, in the sample key table.
func flatForm(t *testing.T, edit func(*FormSpec), fields ...FormField) *Form {
	t.Helper()
	return newSampleForm(t, i18n.English, func(s *FormSpec) {
		s.Sections, s.Fields = nil, fields
		if edit != nil {
			edit(s)
		}
	})
}

// changeRow is the first line of view that holds label.
func changeRow(t *testing.T, view, label string) string {
	t.Helper()
	for _, l := range strings.Split(ansi.Strip(view), "\n") {
		if strings.Contains(l, label) {
			return l
		}
	}
	t.Fatalf("no line with %q:\n%s", label, ansi.Strip(view))
	return ""
}

func lastRow(view string) string {
	lines := strings.Split(ansi.Strip(view), "\n")
	return lines[len(lines)-1]
}

// Every kind marks a change with the dot and the value before it, and both go once the old value is back.
func TestAChangedFieldShowsTheMarkAndTheValueBefore(t *testing.T) {
	choices := []Choice{{ID: "herb", Label: "c.herb"}, {ID: "tree", Label: "c.tree"}, {ID: "raw", Text: "a\x1b[31mb"}}
	day := time.Date(2026, 3, 14, 0, 0, 0, 0, time.Local)
	for _, tt := range []struct {
		name     string
		field    FormField
		next     FormValue
		was, now string
	}{
		{"text", FormField{Kind: FieldText, Value: FormValue{Text: "basil"}}, FormValue{Text: "mint"}, "was: basil", "mint"},
		{"text that was empty", FormField{Kind: FieldText}, FormValue{Text: "mint"}, "was: empty", "mint"},
		{"text now empty", FormField{Kind: FieldText, Value: FormValue{Text: "basil"}}, FormValue{}, "was: basil", ""},
		{"path", FormField{Kind: FieldPath, Value: FormValue{Text: "/srv/a"}}, FormValue{Text: "/srv/b"}, "was: /srv/a", "/srv/b"},
		{"choice", FormField{Kind: FieldChoice, Choices: choices, Value: FormValue{Choice: "tree"}}, FormValue{Choice: "herb"}, "was: tree", "herb"},
		{"choice of foreign text", FormField{Kind: FieldChoice, Choices: choices, Value: FormValue{Choice: "raw"}}, FormValue{Choice: "herb"}, `was: a\x1b[31mb`, "herb"},
		{"multiple", FormField{Kind: FieldMultiple, Choices: choices[:2], Value: FormValue{Selected: []ChoiceID{"herb", "tree"}}}, FormValue{}, "was: herb, tree", "[ ] herb"},
		{"multiple that was empty", FormField{Kind: FieldMultiple, Choices: choices[:2]}, FormValue{Selected: []ChoiceID{"tree"}}, "was: none", "[x] tree"},
		{"key", FormField{Kind: FieldKey, Value: FormValue{Text: "f5"}}, FormValue{Text: "f6"}, "was: f5", "f6"},
		{"list", FormField{Kind: FieldList, Value: FormValue{Text: "2 notes"}}, FormValue{Text: "3 notes"}, "was: 2 notes", "3 notes"},
		{"date", FormField{Kind: FieldDate, Value: FormValue{Time: day}}, FormValue{Time: day.AddDate(0, 0, 1)}, "was: 2026-03-14", "2026-03-15"},
	} {
		for _, look := range []string{"dark", "mono", "noneascii"} {
			for _, width := range []int{80, 40} {
				name := fmt.Sprintf("%s/%s/%d", tt.name, look, width)
				st := looks(t)[look]
				field := tt.field
				field.ID, field.Label = "x", "f.soil"
				f := flatForm(t, nil, field, FormField{ID: "name", Kind: FieldText, Label: "f.name"})
				clean, _ := f.View(st, width, 20)
				if err := f.SetValue("x", tt.next); err != nil {
					t.Fatal(err)
				}
				for _, focus := range []FieldID{"x", "name"} {
					f.Focus(focus)
					view, _ := f.View(st, width, 20)
					plain := ansi.Strip(view)
					if !strings.HasPrefix(changeRow(t, view, "soil"), st.Glyph(GlyphStatus)) || strings.HasPrefix(changeRow(t, view, "name"), st.Glyph(GlyphStatus)) {
						t.Errorf("%s: the mark does not stand at the changed field alone:\n%s", name, plain)
					}
					if !strings.Contains(plain, tt.was) || !strings.Contains(plain, tt.now) {
						t.Errorf("%s: no %q beside %q:\n%s", name, tt.was, tt.now, plain)
					}
				}
				f.Focus("x")
				if err := f.SetValue("x", tt.field.Value); err != nil {
					t.Fatal(err)
				}
				if back, _ := f.View(st, width, 20); back != clean {
					t.Errorf("%s: the old value back does not give the first view:\n%s", name, ansi.Strip(back))
				}
			}
		}
	}
}

// A secret shows that it changed and nothing else: its old and its new text and their lengths stay hidden.
func TestAChangedSecretShowsTheMarkAlone(t *testing.T) {
	for _, kind := range []FieldKind{FieldMasked, FieldMaskedBlock} {
		for name, st := range looks(t) {
			f := flatForm(t, nil, FormField{ID: "x", Kind: kind, Label: "f.token", Stored: true}, FormField{ID: "name", Kind: FieldText, Label: "f.name"})
			f.Focus("x")
			var views []string
			for _, text := range []string{"canary-7f3a", "-and-much-longer"} {
				f.Paste(text)
				f.Focus("name")
				view, _ := f.View(st, 80, 20)
				if plain := ansi.Strip(view); !strings.HasPrefix(changeRow(t, view, "token"), st.Glyph(GlyphStatus)) || strings.Contains(plain, "was:") || strings.Contains(plain, "canary") {
					t.Errorf("%s/%s:\n%s", kind, name, plain)
				}
				views = append(views, view)
				f.Focus("x")
			}
			if views[0] != views[1] {
				t.Errorf("%s/%s: the view follows the length of the secret", kind, name)
			}
		}
	}
}

func TestALongValueBeforeIsCutAndStandsBelowWhereTheWidthIsShort(t *testing.T) {
	st := looks(t)["noneascii"]
	f := flatForm(t, nil, FormField{ID: "x", Kind: FieldText, Label: "f.soil", Value: FormValue{Text: strings.Repeat("loam and sand ", 20)}})
	f.SetValue("x", FormValue{Text: "peat"})
	view, _ := f.View(st, 100, 10)
	if row := changeRow(t, view, "peat"); !strings.HasPrefix(changeRow(t, view, "soil"), "*") || !strings.Contains(row, "was: loam and sand") || !strings.Contains(row, "~") {
		t.Errorf("wide: %q", row)
	}
	f.SetValue("x", FormValue{Text: strings.Repeat("peat ", 14)})
	if view, _ = f.View(st, 100, 10); strings.Contains(changeRow(t, view, "peat"), "was:") || !strings.Contains(changeRow(t, view, "was:"), "~") {
		t.Errorf("a long value shares its line:\n%s", view)
	}
	// The line gives way to the height before the form asks for a larger terminal, the mark never does.
	f.SetValue("x", FormValue{Text: "peat"})
	view, _ = f.View(st, 34, 5)
	if strings.Contains(view, "was:") || !strings.HasPrefix(changeRow(t, view, "soil"), "*") {
		t.Errorf("narrow and low:\n%s", view)
	}
}

func TestTheSaveBarStandsExactlyWhileSomethingIsUnsaved(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		st := looks(t)["noneascii"]
		f := newSampleForm(t, lang, nil)
		one, many := "* 1 unsaved change ", "* 2 unsaved changes"
		if lang == i18n.German {
			one, many = "* 1 ungespeicherte Änderung ", "* 2 ungespeicherte Änderungen"
		}
		clean, _ := f.View(st, 90, 14)
		if strings.TrimSpace(lastRow(clean)) != "" {
			t.Fatalf("a bar without a change: %q", lastRow(clean))
		}
		f.Focus("name")
		typeForm(f, "x")
		view, _ := f.View(st, 90, 14)
		if row := lastRow(view); !strings.HasPrefix(row, one) || !strings.HasSuffix(row, "]") || !strings.HasSuffix(row, map[i18n.Lang]string{i18n.English: "[ Discard ]  [ Save ]", i18n.German: "[ Verwerfen ]  [ Speichern ]"}[lang]) {
			t.Errorf("one change: %q", row)
		}
		// Nothing above the bar moves: every line but those of the field and the bar is as before.
		was, is := strings.Split(clean, "\n"), strings.Split(view, "\n")
		for i := range len(was) - 1 {
			if was[i] != is[i] && !strings.Contains(is[i], "basilx") && strings.TrimLeft(is[i], "* ") != strings.TrimLeft(was[i], " ") {
				t.Errorf("line %d moved: %q, was %q", i, is[i], was[i])
			}
		}
		// It stays in the last row wherever the fields scroll to.
		for _, id := range []FieldID{"kind", "water", "token", "notes"} {
			f.Focus(id)
			if view, _ = f.View(st, 90, 9); !strings.HasPrefix(lastRow(view), one) {
				t.Errorf("focus %s: %q", id, lastRow(view))
			}
		}
		f.SetValue("notes", FormValue{Text: "3 notes"})
		if view, _ = f.View(st, 90, 14); !strings.HasPrefix(lastRow(view), many) {
			t.Errorf("two changes: %q", lastRow(view))
		}
		f.Focus("name")
		f.Update(keyOf("backspace"))
		f.SetValue("notes", FormValue{Text: "2 notes"})
		if view, _ = f.View(st, 90, 14); view != clean {
			t.Errorf("the old values leave a trace:\n%s", view)
		}
	}
}

func TestTheSaveBarGivesTheActionsOfItsKeys(t *testing.T) {
	for _, tt := range []struct {
		name string
		edit func(*FormSpec)
		save string
	}{
		{"without buttons", nil, "[ Save ]"},
		{"with own labels", func(s *FormSpec) { withButtons(s); s.ButtonsBelow = false; s.Buttons[0].Label = "b.reload" }, "[ Reload ]"},
	} {
		f := newSampleForm(t, i18n.English, tt.edit)
		f.Focus("notes")
		typeForm(f, "q") // a list takes no text
		if f.Update(keyOf("tab")); focusPlace(f) != "name" {
			t.Fatalf("%s: tab went to %s without a change", tt.name, focusPlace(f))
		}
		typeForm(f, "x")
		view, targets := f.View(looks(t)["noneascii"], 90, 20)
		if !strings.Contains(lastRow(view), tt.save) {
			t.Errorf("%s: %q", tt.name, lastRow(view))
		}
		buttons := 0
		for _, tg := range targets {
			if strings.HasPrefix(tg.Item, formButtonRef) {
				buttons++
				act, handled := clickTarget(t, f, targets, tg)
				if act != tg.Action || handled != (act == "save") || tg.Rect.Y != 19 {
					t.Errorf("%s: the button of %q gave %q, %v at row %d", tt.name, tg.Action, act, handled, tg.Rect.Y)
				}
			}
		}
		if buttons != 2 {
			t.Errorf("%s: %d buttons", tt.name, buttons)
		}
		f.Focus("notes")
		var walk []string
		for range 3 {
			f.Update(keyOf("tab"))
			walk = append(walk, focusPlace(f))
		}
		if got := strings.Join(walk, ","); got != "button:back,button:save,name" {
			t.Errorf("%s: tab walks %s", tt.name, got)
		}
		f.Focus("notes")
		f.Update(keyOf("tab"))
		f.Update(keyOf("tab"))
		if view, _ := f.View(looks(t)["noneascii"], 90, 20); !strings.Contains(lastRow(view), "> "+strings.Trim(tt.save, "[ ]")+" <") {
			t.Errorf("%s: the focused button is not marked: %q", tt.name, lastRow(view))
		}
		if act, handled := f.Update(keyOf("enter")); act != "save" || !handled {
			t.Errorf("%s: enter on save gave %q, %v", tt.name, act, handled)
		}
		f.Update(keyOf("shift+tab"))
		if act, handled := f.Update(keyOf("enter")); act != "back" || handled {
			t.Errorf("%s: enter on discard gave %q, %v", tt.name, act, handled)
		}
	}
}

// A click on the number walks through the changed fields and opens a closed section on the way.
func TestAClickOnTheNumberGoesFromChangeToChange(t *testing.T) {
	f := newSampleForm(t, i18n.English, func(s *FormSpec) { s.Fields[7].Value.Text = "loam" })
	f.Focus("name")
	typeForm(f, "x")
	f.SetValue("notes", FormValue{Text: "3 notes"})
	f.SetValue("soil", FormValue{}) // empty, so its section closes over the change
	if !f.closed("extra") {
		t.Fatal("the section of the change is open")
	}
	st := looks(t)["noneascii"]
	if view, _ := f.View(st, 80, 60); !strings.Contains(view, "Extra (closed) *") {
		t.Errorf("the closed section does not show the change:\n%s", view)
	}
	f.Focus("kind")
	var walk []string
	for range 4 {
		_, targets := f.View(st, 80, 12)
		if act, handled := clickTarget(t, f, targets, targetOf(t, targets, formChangesRef)); act != "" || !handled {
			t.Fatalf("the click gave %q, %v", act, handled)
		}
		walk = append(walk, string(f.Focused()))
	}
	if got := strings.Join(walk, ","); got != "name,notes,soil,name" || f.closed("extra") {
		t.Errorf("the clicks went to %s, section closed %v", got, f.closed("extra"))
	}
	// Once the focus moved on by hand, the next click starts at the first change again.
	f.Focus("kind")
	f.nextChange()
	f.nextChange()
	f.Focus("water")
	if f.nextChange(); f.Focused() != "name" {
		t.Errorf("a new walk starts at %s", f.Focused())
	}
}

func TestTheSectionListShowsWhereAChangeIsWithoutMoving(t *testing.T) {
	st := looks(t)["noneascii"]
	f := newSampleForm(t, i18n.English, nil)
	clean, _ := f.View(st, 120, 24)
	f.SetValue("notes", FormValue{Text: "3 notes"})
	view, _ := f.View(st, 120, 24)
	if row := changeRow(t, view, "  Care"); !strings.Contains(row[:strings.Index(row, "|")], "*") {
		t.Errorf("the list hides the change: %q", row)
	}
	if strings.Index(changeRow(t, view, " name"), "name") != strings.Index(changeRow(t, clean, " name"), "name") {
		t.Errorf("the fields moved:\n%s", view)
	}
}

// Save and discard stand once: in the bar, never in the footer. Other buttons stand in the footer.
func TestTheHintsOfAPageRepeatNoButton(t *testing.T) {
	names := func(f *Form) []ActionID {
		var out []ActionID
		for _, h := range f.Hints() {
			if h.Kind != HintNavigation {
				out = append(out, h.Action)
			}
		}
		return out
	}
	f := newSampleForm(t, i18n.English, func(s *FormSpec) { withButtons(s); s.ButtonsBelow = false })
	f.Focus("notes")
	want := []ActionID{"enter", "reload"}
	if got := names(f); !slices.Equal(got, want) {
		t.Errorf("without a change: %v", got)
	}
	f.SetValue("notes", FormValue{Text: "3 notes"})
	if got := names(f); !slices.Equal(got, want) {
		t.Errorf("with a change: %v", got)
	}
	f.Update(keyOf("tab"))
	if got := names(f); focusPlace(f) != "button:back" || !slices.Equal(got, []ActionID{"reload"}) {
		t.Errorf("on %s: %v", focusPlace(f), got)
	}
	if act, handled := f.Act("reload"); act != "reload" || !handled {
		t.Errorf("the hint gives %q, %v", act, handled)
	}
	// With the buttons below the fields the footer names none of them.
	below := newSampleForm(t, i18n.English, withButtons)
	below.Focus("notes")
	if got := names(below); !slices.Equal(got, []ActionID{"enter"}) {
		t.Errorf("with the buttons below: %v", got)
	}
}

func TestAFormThatCreatesAlwaysHasTheBarAndNoMark(t *testing.T) {
	st := looks(t)["noneascii"]
	f := newSampleForm(t, i18n.English, func(s *FormSpec) { s.Creates = true })
	for _, text := range []string{"", "x"} {
		typeForm(f, text)
		view, targets := f.View(st, 90, 20)
		if row := lastRow(view); !strings.HasPrefix(row, "* not saved yet") || !strings.Contains(row, "[ Save ]") || targetsHold(targets, formChangesRef) {
			t.Errorf("after %q: %q", text, row)
		}
		if strings.Contains(view, "was:") || !strings.HasPrefix(changeRow(t, view, "name"), "name") {
			t.Errorf("after %q a field is marked:\n%s", text, view)
		}
	}
	f.Focus("notes")
	if f.Update(keyOf("tab")); focusPlace(f) != "button:back" {
		t.Errorf("tab went to %s", focusPlace(f))
	}
}

// In a window the buttons always stand, changed or not, there is no bar, and changed fields carry the mark.
func TestAFormInAWindowKeepsItsButtonsAndMarksChanges(t *testing.T) {
	st := looks(t)["noneascii"]
	f := newSampleForm(t, i18n.English, func(s *FormSpec) { withModal(s); s.ButtonsBelow = false })
	draw := func() string {
		view, targets, ok := f.Overlay(st, sampleScreen(100, 40), 100, 40, Rect{Width: 100, Height: 40})
		if !ok || !targetsHold(targets, formButtonRef+"0") || !targetsHold(targets, formButtonRef+"2") || targetsHold(targets, formChangesRef) {
			t.Fatalf("ok %v, the buttons do not stand:\n%s", ok, view)
		}
		return view
	}
	if view := draw(); strings.Contains(view, "*name") || strings.Contains(view, "unsaved") {
		t.Errorf("a new form:\n%s", view)
	}
	typeForm(f, "x")
	if view := draw(); !strings.Contains(view, "*name") || !strings.Contains(view, "was: basil") || strings.Contains(view, "unsaved") {
		t.Errorf("a changed form:\n%s", view)
	}
	f.Focus("notes")
	if f.Update(keyOf("tab")); focusPlace(f) != "button:reload" {
		t.Errorf("tab went to %s", focusPlace(f))
	}
}

func TestButtonsBelowStandWithoutAChange(t *testing.T) {
	st := looks(t)["noneascii"]
	f := newSampleForm(t, i18n.English, withButtons)
	for _, text := range []string{"", "x"} {
		typeForm(f, text)
		view, targets := f.View(st, 80, 14)
		if row := lastRow(view); row != Pad(strings.Repeat(" ", 79-32)+"[ Reload ]  [ Cancel ]  [ Save ]", 80) || targetsHold(targets, formChangesRef) {
			t.Errorf("after %q: %q", text, row)
		}
	}
	if view, _ := f.View(st, 80, 14); !strings.Contains(view, "*name") {
		t.Errorf("the change has no mark:\n%s", view)
	}
}

func TestMarkSavedTakesTheValuesOfTheSave(t *testing.T) {
	f := newSampleForm(t, i18n.English, nil)
	f.Focus("token")
	typeForm(f, "hunter2")
	f.Focus("name")
	typeForm(f, "x")
	f.Update(keyOf("tab")) // kind
	f.Focus("notes")
	f.Update(keyOf("tab"))
	f.Update(keyOf("tab"))
	if act, _ := f.Update(keyOf("enter")); act != "save" {
		t.Fatalf("enter on save gave %q", act)
	}
	// A refused save keeps every value and mark.
	f.SetProblems([]FormProblem{{Field: "name", Cause: "The name is taken."}})
	if len(f.changes()) != 2 || f.Values()["name"].Text != "basilx" {
		t.Fatalf("after the refused save: %v", f.changes())
	}
	f.SetProblems(nil)
	f.Focus("notes")
	f.Update(keyOf("tab"))
	f.Act("save")
	f.MarkSaved()
	if f.Changed() || f.Values()["token"].Text != "" || !f.fields[f.index("token")].Stored {
		t.Errorf("after the save: changes %v, token %q", f.changes(), f.Values()["token"].Text)
	}
	// The bar is gone, so the focus is back on the field, also once the bar stands again.
	if focusPlace(f) != "notes" {
		t.Errorf("the focus is on %s", focusPlace(f))
	}
	f.Update(keyOf("up"))
	f.SetValue("notes", FormValue{Text: "3 notes"})
	if focusPlace(f) != "token" {
		t.Errorf("the bar took the focus: %s", focusPlace(f))
	}
	f.SetValue("name", FormValue{Text: "basil"})
	if view, _ := f.View(looks(t)["noneascii"], 90, 60); !strings.Contains(view, "was: basilx") {
		t.Errorf("the saved value is not the one before:\n%s", view)
	}
}

// What a person types while a save still runs is not part of it and stays unsaved.
func TestMarkSavedKeepsWhatCameAfterTheSave(t *testing.T) {
	f := newSampleForm(t, i18n.English, nil)
	f.Focus("name")
	typeForm(f, "x")
	f.Focus("token")
	typeForm(f, "hunter2")
	f.Act("save")
	typeForm(f, "3")
	f.Focus("name")
	typeForm(f, "y")
	if err := f.Rebuild(rebuiltWith(f)); err != nil {
		t.Fatal(err)
	}
	f.MarkSaved()
	if got := f.changes(); len(got) != 2 || f.Values()["token"].Text != "hunter23" || f.fields[0].initial.Text != "basilx" {
		t.Errorf("changes %v, token kept %v, before %q", got, f.Values()["token"].Text == "hunter23", f.fields[0].initial.Text)
	}
	// A secret the application wiped after reading it counts as stored as well.
	g := flatForm(t, nil, maskedField("a"))
	typeForm(g, "hunter2")
	g.Act("save")
	g.WipeSecrets()
	g.MarkSaved()
	if !g.fields[0].Stored || g.Changed() {
		t.Error("the wiped secret does not count as stored")
	}
}

// rebuiltWith is the sample spec with the name f holds.
func rebuiltWith(f *Form) FormSpec {
	spec := sampleFormSpec()
	spec.Fields[0].Value = f.Values()["name"]
	return spec
}

func TestAReadOnlyValueIsNoChange(t *testing.T) {
	f := newSampleForm(t, i18n.English, nil)
	f.SetValue("origin", FormValue{Text: "field"})
	if f.Changed() {
		t.Error("a read-only value the application set counts as unsaved")
	}
}

// In every size the bar is in the last rows while a change is unsaved, and so is the way out of a form that
// asks for a larger terminal; the size it asks for draws. Every line keeps the width.
func TestTheSaveBarInEverySize(t *testing.T) {
	st := looks(t)["noneascii"]
	for h := 1; h <= 24; h++ {
		for w := 12; w <= 120; w += 6 {
			for _, id := range []FieldID{"name", "water", "soil"} {
				f := newSampleForm(t, i18n.English, nil)
				f.Focus(id)
				f.SetValue("notes", FormValue{Text: "3 notes"})
				if id != "water" {
					typeForm(f, "x")
				}
				view, targets := f.View(st, w, h)
				if again, _ := f.View(st, w, h); again != view {
					t.Fatalf("%s at %dx%d: the second drawing differs", id, w, h)
				}
				lines := strings.Split(view, "\n")
				if len(lines) != h || slices.ContainsFunc(lines, func(l string) bool { return ansi.StringWidth(l) != w }) {
					t.Fatalf("%s at %dx%d:\n%s", id, w, h, view)
				}
				for _, tg := range targets {
					if tg.Rect.X < 0 || tg.Rect.X+tg.Rect.Width > w || tg.Rect.Y < 0 || tg.Rect.Y+tg.Rect.Height > h {
						t.Fatalf("%s at %dx%d: target %+v outside", id, w, h, tg)
					}
				}
				rows := f.SaveBarRows(w)
				if h > rows && (!targetsHold(targets, formChangesRef) || !strings.Contains(strings.Join(lines[h-rows:], "\n"), "save")) {
					t.Errorf("%s at %dx%d: no save bar:\n%s", id, w, h, view)
				}
				if needW, needH, asks := formNeed(f, w, h); asks {
					if _, _, again := formNeed(f, max(w, needW), needH); again {
						t.Errorf("%s at %dx%d asks for %dx%d and asks again there", id, w, h, needW, needH)
					}
				}
			}
		}
	}
}

func TestSaveBarRows(t *testing.T) {
	f := newSampleForm(t, i18n.English, nil)
	for _, tt := range []struct{ width, rows int }{{120, 1}, {54, 1}, {40, 2}, {20, 3}} {
		if got := f.SaveBarRows(tt.width); got != tt.rows {
			t.Errorf("width %d: %d rows, want %d", tt.width, got, tt.rows)
		}
	}
	if got := newSampleForm(t, i18n.English, withButtons).SaveBarRows(120); got != 0 {
		t.Errorf("%d rows with the buttons below", got)
	}
	if got := readOnlyForm(t, 3, false).SaveBarRows(120); got != 0 {
		t.Errorf("%d rows where no field takes input", got)
	}
}

func TestAReadOnlyPageNamesItsButtonsInTheHints(t *testing.T) {
	f := readOnlyForm(t, 3, true)
	f.buttonsBelow = false
	if _, on := f.FocusedButton(); on {
		t.Error("a button that is not on screen has the focus")
	}
	if act, handled := f.Update(keyOf("enter")); act != "" || handled {
		t.Errorf("enter gave %q, %v", act, handled)
	}
	view, _ := f.View(looks(t)["noneascii"], 80, 12)
	if h := f.Hints(); len(h) != 3 || h[0].Action != "reload" || strings.Contains(strings.ToLower(view), "reload") {
		t.Errorf("hints %+v:\n%s", h, view)
	}
}

func TestClickFocusesOnTheBarOnlyMovesTheFocus(t *testing.T) {
	f := newSampleForm(t, i18n.English, func(s *FormSpec) { s.ClickFocuses = true })
	f.SetValue("notes", FormValue{Text: "3 notes"})
	f.SetFocused(false)
	_, targets := f.View(looks(t)["noneascii"], 90, 20)
	for _, tg := range targets {
		if tg.Action == "save" {
			if act, handled := clickTarget(t, f, targets, tg); act != "" || !handled || focusPlace(f) != "button:save" {
				t.Errorf("a click on save gave %q, %v on %s", act, handled, focusPlace(f))
			}
		}
	}
	if act, handled := clickTarget(t, f, targets, targetOf(t, targets, formChangesRef)); act != "" || !handled || f.Focused() != "notes" || f.onButton() {
		t.Errorf("a click on the number gave %q, %v on %s", act, handled, focusPlace(f))
	}
}

func TestGoldenSaveBar(t *testing.T) {
	for _, tt := range []struct {
		name, look string
		lang       i18n.Lang
		w, h       int
	}{
		{"formchange.wide.golden", "noneascii", i18n.English, 120, 20},
		{"formchange.wide.dark.golden", "dark", i18n.English, 120, 20},
		{"formchange.medium.de.golden", "noneascii", i18n.German, 80, 24},
		{"formchange.narrow.golden", "noneascii", i18n.English, 40, 16},
		{"formchange.low.golden", "noneascii", i18n.English, 80, 7},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newSampleForm(t, tt.lang, nil)
			f.Focus("name")
			typeForm(f, " x")
			f.SetValue("kind", FormValue{Choice: "fern"})
			f.SetValue("notes", FormValue{Text: "3 notes"})
			out, _ := f.View(looks(t)[tt.look], tt.w, tt.h)
			checkGolden(t, tt.name, out+"\n")
		})
	}
}
