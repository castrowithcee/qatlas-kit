package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// readOnlyForm is a form of n read-only rows, with the buttons of withButtons or none.
func readOnlyForm(t *testing.T, n int, buttons bool) *Form {
	t.Helper()
	return newSampleForm(t, i18n.English, func(s *FormSpec) {
		s.Sections, s.Fields = nil, nil
		for i := 1; i <= n; i++ {
			s.Fields = append(s.Fields, FormField{ID: FieldID("r" + strconv.Itoa(i)), Kind: FieldReadOnly, Label: "f.name",
				Value: FormValue{Text: fmt.Sprintf("row %02d", i)}})
		}
		if buttons {
			withButtons(s)
		}
	})
}

func TestNewFormAcceptsFieldsThatTakeNoInput(t *testing.T) {
	for _, buttons := range []bool{false, true} {
		f := readOnlyForm(t, 3, buttons)
		if f.Focused() != "" || f.Input() != InputNavigation || f.Focus("r1") {
			t.Errorf("buttons %v: focus %q, input %v", buttons, f.Focused(), f.Input())
		}
		act, ok := f.FocusedButton()
		if ok != buttons || (buttons && act != "save") {
			t.Errorf("buttons %v: focused button %q, %v", buttons, act, ok)
		}
	}
	keys := sampleKeymap(t, CharsetUnicode)
	spec := sampleFormSpec()
	spec.Fields, spec.Sections = nil, nil
	if _, err := NewForm(spec, keys, newTranslator(t, i18n.English, formCatalogs(), keys)); err == nil {
		t.Error("a form without a field was accepted")
	}
}

func TestReadOnlyFormButtonsCycleAndAct(t *testing.T) {
	f := readOnlyForm(t, 3, true)
	var seen []string
	for range 4 {
		f.Update(press("tab"))
		seen = append(seen, focusPlace(f))
	}
	if got := strings.Join(seen, ","); got != "button:back,button:reload,button:save,button:back" {
		t.Errorf("tab walks %s", got)
	}
	f.Update(press("shift+tab"))
	if act, handled := f.Update(press("enter")); act != "save" || !handled {
		t.Errorf("enter on the first button gave %q, %v", act, handled)
	}
	if act, handled := f.Update(press("f2")); act != "save" || !handled {
		t.Errorf("the key of a button gave %q, %v", act, handled)
	}
	act, handled := f.Click(MouseResult{Handled: true, Action: "reload", Item: formButtonRef + "2"})
	if act != "reload" || !handled {
		t.Errorf("click on a button gave %q, %v", act, handled)
	}
	for _, h := range f.Hints() {
		if h.Action == "save" && h.Label == TextKeySave {
			t.Error("a form without input hints at saving")
		}
	}
}

// visibleRows is the set of rows a view of the form shows.
func visibleRows(st Styles, f *Form, h int) (rows []string, view string) {
	view, _ = f.View(st, 40, h)
	for _, l := range strings.Split(ansi.Strip(view), "\n") {
		if i := strings.Index(l, "row "); i >= 0 {
			rows = append(rows, l[i:i+6])
		}
	}
	return rows, view
}

func TestReadOnlyFormScrollsEveryRow(t *testing.T) {
	st := looks(t)["noneascii"]
	for _, tt := range []struct {
		name string
		move func(f *Form) bool
		back func(f *Form) bool
	}{
		{"keys", func(f *Form) bool { _, h := f.Update(keyOf("down")); return h }, func(f *Form) bool { _, h := f.Update(keyOf("up")); return h }},
		{"wheel", func(f *Form) bool { f.Wheel(1); return true }, func(f *Form) bool { f.Wheel(-1); return true }},
		{"pages", func(f *Form) bool { _, h := f.Update(keyOf("pgdown")); return h }, func(f *Form) bool { _, h := f.Update(keyOf("pgup")); return h }},
	} {
		for _, buttons := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/buttons=%v", tt.name, buttons), func(t *testing.T) {
				f := readOnlyForm(t, 12, buttons)
				h := 9
				if buttons {
					h = 12
				}
				seen := map[string]bool{}
				var last []string
				for range 40 {
					rows, view := visibleRows(st, f, h)
					for _, r := range rows {
						seen[r] = true
					}
					last = rows
					if strings.Contains(view, "> name") {
						t.Fatalf("a mark of the focus without a focus:\n%s", view)
					}
					tt.move(f)
				}
				if len(seen) != 12 {
					t.Errorf("scrolling showed %d of 12 rows", len(seen))
				}
				if last[len(last)-1] != "row 12" {
					t.Errorf("scrolling stops at %v, not at the end", last)
				}
				for range 40 {
					tt.back(f)
				}
				if rows, _ := visibleRows(st, f, h); rows[0] != "row 01" {
					t.Errorf("scrolling back stops at %v", rows)
				}
			})
		}
	}
	f := readOnlyForm(t, 12, false)
	f.View(st, 40, 9)
	if _, handled := f.Update(keyOf("up")); handled {
		t.Error("up at the top was taken")
	}
	if view, targets := f.View(st, 40, 9); !hasBar(targets) {
		t.Errorf("no scroll bar:\n%s", view)
	}
	if hints := f.Hints(); !slices.ContainsFunc(hints, func(h Hint) bool { return h.Action == "down" }) || len(hints) != 2 {
		t.Errorf("hints %v", hints)
	}
}

func TestReadOnlyFormProblemsAndSize(t *testing.T) {
	st := looks(t)["noneascii"]
	f := readOnlyForm(t, 3, true)
	f.SetProblems([]FormProblem{{Field: "r2", Cause: "bad row", NextStep: "fix"}, {Cause: "general"}})
	if _, view := visibleRows(st, f, 20); !strings.Contains(view, "bad row") || !strings.Contains(view, "general") || !strings.Contains(view, "[!]") {
		t.Errorf("problems are not shown:\n%s", view)
	}
	if f.Focused() != "" {
		t.Error("a problem moved the focus")
	}
	view, _ := f.View(st, 40, 3)
	if strings.Contains(view, "row 01") && !strings.Contains(view, "save") {
		t.Errorf("too small a view:\n%s", view)
	}
	g := readOnlyForm(t, 3, false)
	if view, _ := g.View(st, 40, 0); view != "" {
		t.Errorf("view at height 0: %q", view)
	}
	if view, _ := g.View(st, 6, 5); view == "" {
		t.Error("narrow view empty")
	}
}

func TestGoldenReadOnlyForms(t *testing.T) {
	st := looks(t)["noneascii"]
	for _, tt := range []struct {
		name    string
		buttons bool
		rows, h int
		down    int
	}{
		{"formreadonly.buttons.golden", true, 3, 12, 0},
		{"formreadonly.scroll.golden", false, 12, 9, 3},
		{"formreadonly.scrollend.golden", false, 12, 9, 20},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := readOnlyForm(t, tt.rows, tt.buttons)
			f.View(st, 40, tt.h)
			for range tt.down {
				f.Update(keyOf("down"))
			}
			out, _ := f.View(st, 40, tt.h)
			checkGolden(t, tt.name, out+"\n")
		})
	}
}

// No key, paste, click or wheel panics in a form without input, with or without buttons, in any size.
func TestReadOnlyFormSurvivesEveryInput(t *testing.T) {
	st := looks(t)["noneascii"]
	keys := []string{"up", "down", "tab", "shift+tab", "pgup", "pgdown", "left", "right", "home", "end", "enter", "space",
		"f2", "esc", "ctrl+r", "f3", "f8", "f14", "x", "backspace"}
	for _, buttons := range []bool{false, true} {
		for _, h := range []int{1, 3, 6, 9, 30} {
			f := readOnlyForm(t, 12, buttons)
			targets := map[string]bool{}
			for round := range 3 {
				_, ts := f.View(st, 40, h)
				for _, tg := range ts {
					targets[tg.Item] = true
					f.Click(MouseResult{Handled: true, Zone: tg.Zone, Action: tg.Action, Item: tg.Item})
				}
				for _, k := range keys {
					f.Update(keyOf(k))
					f.Act(ActionID(k))
					f.View(st, 40, h)
				}
				f.Paste("pasted\ntext")
				f.Wheel(3 - round*3)
				f.Wheel(-5)
				f.Hints()
				f.Values()
				f.Changed()
				f.Focused()
				f.Input()
				f.SetFocused(round%2 == 0)
				f.SetProblems([]FormProblem{{Field: "r1", Cause: "c"}})
				f.Overlay(st, strings.Repeat(strings.Repeat(" ", 80)+"\n", 30), 80, 30, Rect{Width: 80, Height: 30})
			}
			for _, item := range []string{formFieldRef + "r1", formTickRef + "r1\x00a", formOptionRef + "r1\x00a", formCalendarRef + "r1",
				formSectionRef + "x", formPathRef + "r1", formButtonRef + "7", formButtonRef + "x", ""} {
				f.Click(MouseResult{Handled: true, Item: item})
				f.Click(MouseResult{Handled: true, Zone: ZoneOutside, Item: item})
			}
			f.Click(MouseResult{})
		}
	}
}

func TestRebuildIntoAndOutOfAFormWithoutInput(t *testing.T) {
	ro := FormField{ID: "ro", Kind: FieldReadOnly, Label: "f.origin", Value: FormValue{Text: "greenhouse"}}
	f := openForm(t, rebuildSpec(ro))
	readOnly := FormSpec{Keys: sampleFormKeys, Fields: []FormField{ro}}
	if err := f.Rebuild(readOnly); err != nil {
		t.Fatal(err)
	}
	if f.Focused() != "" || f.Input() != InputNavigation {
		t.Fatalf("focus %q, input %v: want no field focused", f.Focused(), f.Input())
	}
	f.Act(sampleFormKeys.Down)
	f.Paste("x")
	f.View(looks(t)["noneascii"], 60, 10)
	if err := f.Rebuild(rebuildSpec(ro)); err != nil {
		t.Fatal(err)
	}
	if f.Focused() != "name" {
		t.Fatalf("focus %q after the input field came back, want name", f.Focused())
	}
}

// mixedForm has a read-only row before, between and after two fields that take input; long is the value of the
// middle row, "row 02" without one. It returns the form with the least height it stands in.
func mixedForm(t *testing.T, st Styles, long string) (*Form, int) {
	t.Helper()
	f := newSampleForm(t, i18n.English, func(s *FormSpec) {
		ro := func(id FieldID, text string) FormField {
			return FormField{ID: id, Kind: FieldReadOnly, Label: "f.origin", Value: FormValue{Text: text}}
		}
		text := func(id FieldID) FormField {
			return FormField{ID: id, Kind: FieldText, Label: "f.name", Value: FormValue{Text: "basil"}}
		}
		s.Sections = nil
		s.Fields = []FormField{ro("r1", "row 01"), text("a"), ro("r2", cmp.Or(long, "row 02")), text("b"), ro("r3", "row 03")}
	})
	for h := 1; h < 40; h++ {
		if _, _, ok := f.viewFields(st, 40, h); ok {
			return f, h
		}
	}
	t.Fatal("the form never stands")
	return nil, 0
}

func TestFormScrollsToReadOnlyFields(t *testing.T) {
	st := looks(t)["noneascii"]
	want := []string{"row 01", "row 02", "row 03"}
	for name, move := range map[string]func(f *Form, by int){
		"keys":  func(f *Form, by int) { f.Update(keyOf(map[int]string{-1: "up", 1: "down"}[by])) },
		"wheel": func(f *Form, by int) { f.Wheel(by) },
	} {
		t.Run(name, func(t *testing.T) {
			f, h := mixedForm(t, st, "")
			var seen, focus []string
			walk := func(by int) {
				for range 12 {
					rows, view := visibleRows(st, f, h)
					seen = append(seen, rows...)
					before := f.Focused()
					move(f, by)
					if _, next := visibleRows(st, f, h); f.Focused() != before {
						focus = append(focus, string(f.Focused()))
					} else if next != view {
						focus = append(focus, "-")
					}
				}
			}
			walk(1)
			slices.Sort(seen)
			if got := slices.Compact(seen); !slices.Equal(got, want[1:]) {
				t.Errorf("down shows %v at height %d", got, h)
			}
			if got := strings.Join(focus, " "); got != "- b -" {
				t.Errorf("down goes %q", got)
			}
			seen, focus = nil, nil
			walk(-1)
			slices.Sort(seen)
			if got := slices.Compact(seen); !slices.Equal(got, want) {
				t.Errorf("up shows %v", got)
			}
			if got := strings.Join(focus, " "); got != "- - a -" {
				t.Errorf("up goes %q", got)
			}
			if f.Changed() {
				t.Error("scrolling changed a value")
			}
		})
	}
}

func TestFormScrollBarShowsReadOnlyFields(t *testing.T) {
	st := looks(t)["noneascii"]
	for _, focus := range []FieldID{"a", "b"} {
		f, h := mixedForm(t, st, "")
		f.Focus(focus)
		var seen []string
		for y := range h {
			_, targets := f.View(st, 40, h)
			i := slices.IndexFunc(targets, func(tg Target) bool { return tg.bar.part != nil })
			f.scrollTo(targets[i].bar.place(y, h))
			rows, _ := visibleRows(st, f, h)
			seen = append(seen, rows...)
		}
		slices.Sort(seen)
		if got := slices.Compact(seen); !slices.Equal(got, []string{"row 01", "row 02", "row 03"}) {
			t.Errorf("focus %s: the bar shows %v at height %d", focus, got, h)
		}
	}
}

func TestFormInputBringsTheFocusedFieldBack(t *testing.T) {
	st := looks(t)["noneascii"]
	for name, input := range map[string]func(f *Form){
		"typing": func(f *Form) { f.Update(press("x")) },
		"paste":  func(f *Form) { f.Paste("x") },
		"cursor": func(f *Form) { f.Update(keyOf("left")) },
	} {
		f, h := mixedForm(t, st, "")
		f.View(st, 40, h)
		f.Update(keyOf("down"))
		if rows, view := visibleRows(st, f, h); !slices.Equal(rows, []string{"row 02"}) || f.Focused() != "a" {
			t.Fatalf("down shows %v, focus %s:\n%s", rows, f.Focused(), view)
		}
		input(f)
		if _, view := visibleRows(st, f, h); !strings.Contains(view, "> name") {
			t.Errorf("%s leaves the focused field out of view:\n%s", name, view)
		}
	}
}

func TestFormScrollsAReadOnlyFieldTallerThanTheView(t *testing.T) {
	st := looks(t)["noneascii"]
	var words []string
	for i := range 40 {
		words = append(words, fmt.Sprintf("tok%02d", i))
	}
	f, h := mixedForm(t, st, strings.Join(words, " "))
	seen := map[string]bool{}
	for range 20 {
		_, view := visibleRows(st, f, h)
		for _, w := range words {
			seen[w] = seen[w] || strings.Contains(view, w)
		}
		f.Update(keyOf("down"))
	}
	for _, r := range words {
		if !seen[r] {
			t.Errorf("%s never shows at height %d", r, h)
		}
	}
	if f.Focused() != "b" {
		t.Errorf("focus %s", f.Focused())
	}
}
