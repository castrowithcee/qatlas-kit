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
	if got := strings.Join(seen, ","); got != "button:reload,button:back,button:save,button:reload" {
		t.Errorf("tab walks %s", got)
	}
	f.Update(press("shift+tab"))
	if act, handled := f.Update(press("enter")); act != "save" || !handled {
		t.Errorf("enter on the first button gave %q, %v", act, handled)
	}
	if act, handled := f.Update(press("ctrl+s")); act != "save" || !handled {
		t.Errorf("the key of a button gave %q, %v", act, handled)
	}
	act, handled := f.Click(MouseResult{Handled: true, Action: "reload", Item: formButtonRef + "0"})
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
					if strings.Contains(view, "===") {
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
		"ctrl+s", "esc", "ctrl+r", "f3", "f8", "f14", "x", "backspace"}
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
			if got := strings.Join(focus, " "); got != "- b -" && (name != "wheel" || got != "- - -") {
				t.Errorf("down goes %q", got)
			}
			seen, focus = nil, nil
			walk(-1)
			slices.Sort(seen)
			if got := slices.Compact(seen); !slices.Equal(got, want) {
				t.Errorf("up shows %v", got)
			}
			if got := strings.Join(focus, " "); got != "- - a -" && (name != "wheel" || got != "- - - -") {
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
		if _, view := visibleRows(st, f, h); !focusShows(st, view, "name") {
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

// passiveForm has the sections "a", "b" and "c", of which those in passive hold one read-only field "ro-<section>"
// and the others one text field named like the section.
func passiveForm(t *testing.T, passive string) *Form {
	t.Helper()
	return newSampleForm(t, i18n.English, func(s *FormSpec) {
		s.Sections, s.Fields = nil, nil
		for _, id := range []string{"a", "b", "c"} {
			s.Sections = append(s.Sections, FormSection{ID: SectionID(id), Title: "sec.general"})
			field := FormField{ID: FieldID(id), Section: SectionID(id), Kind: FieldText, Label: "f.name"}
			if strings.Contains(passive, id) {
				field.ID, field.Kind, field.Value = FieldID("ro-"+id), FieldReadOnly, FormValue{Text: "row-" + id}
			}
			s.Fields = append(s.Fields, field)
		}
	})
}

// shows draws the form and returns the passive sections whose value is on screen, and the targets.
func shows(st Styles, f *Form, w int) (string, []Target) {
	view, targets := f.View(st, w, 16)
	out := ""
	for _, id := range []string{"a", "b", "c"} {
		if strings.Contains(ansi.Strip(view), "row-"+id) {
			out += id
		}
	}
	return out, targets
}

func clickSection(f *Form, id string) {
	f.Click(MouseResult{Handled: true, Zone: ZoneForm, Item: formSectionRef + id})
}

// Widths 100 and 160 put the sections in a list, so only one of them shows at a time.
func TestFormShowsSectionsWithoutInput(t *testing.T) {
	st := looks(t)["noneascii"]
	moves := map[string]func(f *Form, by int){
		"keys":  func(f *Form, by int) { f.Update(keyOf(map[int]string{-1: "up", 1: "down"}[by])) },
		"pages": func(f *Form, by int) { f.Update(keyOf(map[int]string{-1: "pgup", 1: "pgdown"}[by])) },
	}
	for _, w := range []int{100, 160} {
		for _, passive := range []string{"a", "b", "c", "ab", "bc"} {
			for name, move := range moves {
				t.Run(fmt.Sprintf("%d/%s/%s", w, passive, name), func(t *testing.T) {
					f := passiveForm(t, passive)
					values := f.Values()
					// Walk to one end and then to the other; what shows and where the focus is, step by step.
					var seen []string
					walk := func(by int) {
						for range 5 {
							move(f, by)
							now, _ := shows(st, f, w)
							seen = append(seen, now)
						}
					}
					shows(st, f, w)
					walk(-1)
					walk(1)
					walk(-1)
					got := strings.Join(seen, "")
					for _, id := range passive {
						if !strings.ContainsRune(got, id) {
							t.Errorf("%c never shows: %q", id, seen)
						}
					}
					if first := seen[len(seen)-1]; strings.Contains(passive, "a") && first != "a" {
						t.Errorf("walking back ends at %q", seen)
					}
					if fmt.Sprint(f.Values()) != fmt.Sprint(values) || f.Changed() {
						t.Error("showing a section changed a value")
					}
				})
			}
		}
		t.Run(fmt.Sprintf("%d/click", w), func(t *testing.T) {
			f := passiveForm(t, "bc")
			for _, id := range []string{"b", "c", "b"} {
				clickSection(f, id)
				got, _ := shows(st, f, w)
				view, _ := f.View(st, w, 16)
				if got != id || f.Focused() != "a" || !strings.HasPrefix(strings.Split(ansi.Strip(view), "\n")[id[0]-'a'], "> ") {
					t.Errorf("click on %s shows %q, focus %s:\n%s", id, got, f.Focused(), ansi.Strip(view))
				}
			}
			clickSection(f, "a")
			if view, _ := f.View(st, w, 16); !focusShows(st, view, "name") {
				t.Errorf("click on a does not return:\n%s", ansi.Strip(view))
			}
		})
	}
}

func TestFormMovesThroughSectionsWithoutInput(t *testing.T) {
	st := looks(t)["noneascii"]
	f := passiveForm(t, "b")
	step := func(key, want string, focus FieldID) {
		t.Helper()
		f.Update(keyOf(key))
		if got, _ := shows(st, f, 120); got != want || f.Focused() != focus {
			t.Errorf("%s shows %q, focus %s; want %q, %s", key, got, f.Focused(), want, focus)
		}
	}
	shows(st, f, 120)
	// The wheel scrolls what stands and leaves the section and the focus.
	f.Wheel(1)
	if got, _ := shows(st, f, 120); got != "" || f.Focused() != "a" {
		t.Errorf("the wheel shows %q, focus %s", got, f.Focused())
	}
	step("down", "b", "a")
	step("down", "", "c")
	step("up", "b", "c")
	step("up", "", "a")
	step("pgdown", "b", "a")
	step("pgdown", "", "c")
	step("pgup", "b", "c")
	step("pgup", "", "a")
}

func TestFormInputLeavesASectionWithoutInput(t *testing.T) {
	st := looks(t)["noneascii"]
	for name, input := range map[string]func(f *Form){
		"typing": func(f *Form) { f.Update(press("x")) },
		"paste":  func(f *Form) { f.Paste("x") },
		"cursor": func(f *Form) { f.Update(keyOf("left")) },
		"enter":  func(f *Form) { f.Update(keyOf("enter")) },
		"tab":    func(f *Form) { f.Update(keyOf("tab")) },
	} {
		f := passiveForm(t, "b")
		shows(st, f, 120)
		clickSection(f, "b")
		if got, _ := shows(st, f, 120); got != "b" {
			t.Fatalf("click shows %q", got)
		}
		input(f)
		if got, _ := shows(st, f, 120); got != "" {
			t.Errorf("%s still shows %q", name, got)
		}
	}
}

// In a compact form at a narrow width with a long label elsewhere, only the section of the focus stands under its heading.
func TestFormShowsASectionWithoutInputUnderItsHeading(t *testing.T) {
	st := looks(t)["noneascii"]
	const w = 20
	for name, move := range map[string]func(f *Form){
		"keys":  func(f *Form) { f.Update(keyOf("down")) },
		"pages": func(f *Form) { f.Update(keyOf("pgdown")) },
		"click": func(f *Form) { clickSection(f, "b") },
	} {
		f := passiveForm(t, "b")
		f.compact = true
		f.fields[2].Label = "f.token" // too long to stand beside its value
		view, _ := f.View(st, w, 16)
		if strings.Count(ansi.Strip(view), "General") != 1 {
			t.Fatalf("not the view of one section:\n%s", ansi.Strip(view))
		}
		move(f)
		if got, _ := shows(st, f, w); got != "b" || f.Focused() != "a" {
			t.Errorf("%s shows %q, focus %s", name, got, f.Focused())
		}
	}
}

// Where all sections stand under their headings, the keys between them still stop at one without input.
func TestFormJumpsPastASectionWithoutInputBetweenHeadings(t *testing.T) {
	st := looks(t)["noneascii"]
	f := passiveForm(t, "b")
	f.View(st, 40, 7)
	f.Update(keyOf("pgdown"))
	if view, _ := f.View(st, 40, 7); !strings.Contains(view, "row-b") || f.Focused() != "a" {
		t.Errorf("pgdown, focus %s:\n%s", f.Focused(), ansi.Strip(view))
	}
	f.Update(keyOf("pgdown"))
	if f.View(st, 40, 7); f.Focused() != "c" {
		t.Errorf("focus %s", f.Focused())
	}
}

func TestFormScrollsATallSectionWithoutInput(t *testing.T) {
	st := looks(t)["noneascii"]
	var words []string
	for i := range 120 {
		words = append(words, fmt.Sprintf("tok%03d", i))
	}
	f := passiveForm(t, "b")
	f.fields[1].line.reset(strings.Join(words, " "))
	seen := map[string]bool{}
	look := func() {
		view, _ := f.View(st, 100, 8)
		for _, w := range words {
			seen[w] = seen[w] || strings.Contains(view, w)
		}
	}
	look()
	for range 20 {
		f.Update(keyOf("down"))
		look()
	}
	for _, w := range words {
		if !seen[w] {
			t.Errorf("%s never shows", w)
		}
	}
	if f.Focused() != "c" {
		t.Errorf("focus %s", f.Focused())
	}
}
