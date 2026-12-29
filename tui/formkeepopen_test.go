package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// keepOpenForm holds a choice field of n values that keeps its list open, above a text field.
func keepOpenForm(t *testing.T, n int, edit func(*FormSpec)) (*Form, *applied) {
	t.Helper()
	a := &applied{}
	field := FormField{ID: "look", Kind: FieldChoice, Label: "f.kind", KeepOpen: true}
	for i := range n {
		field.Choices = append(field.Choices, Choice{ID: ChoiceID(fmt.Sprintf("v%d", i)), Text: fmt.Sprintf("Look %d", i)})
	}
	f := flatForm(t, func(s *FormSpec) {
		s.Keys.Save, s.Apply = "", a.apply
		if edit != nil {
			edit(s)
		}
	}, field, FormField{ID: "name", Kind: FieldText, Label: "f.name"})
	f.Focus("look")
	return f, a
}

func TestKeepOpenTakesOneValueAfterTheOther(t *testing.T) {
	f, a := keepOpenForm(t, 4, nil)
	formKeys(f, "enter", "down")
	if got := a.take(); got != "" {
		t.Fatalf("moving the mark reported %q", got)
	}
	formKeys(f, "enter")
	if got := a.take(); got != "look=v1" || !f.Open() {
		t.Fatalf("enter reported %q, open %v", got, f.Open())
	}
	formKeys(f, "down", "enter")
	if got := a.take(); got != "look=v2" || !f.Open() {
		t.Fatalf("the second enter reported %q, open %v", got, f.Open())
	}
	clickFormItem(f, formOptionRef+"look\x00v0")
	if got := a.take(); got != "look=v0" || !f.Open() || f.pick != 0 {
		t.Fatalf("a click reported %q, open %v, mark %d", got, f.Open(), f.pick)
	}
	formKeys(f, "enter")
	if got := a.take(); got != "" || !f.Open() {
		t.Fatalf("the value in force reported %q, open %v", got, f.Open())
	}
}

func TestKeepOpenCloses(t *testing.T) {
	for name, closing := range map[string]func(f *Form){
		"back":              func(f *Form) { formKeys(f, "esc") },
		"click beside":      func(f *Form) { f.Click(MouseResult{Missed: true}) },
		"click on field":    func(f *Form) { clickFormItem(f, formFieldRef+"look") },
		"click on another":  func(f *Form) { clickFormItem(f, formFieldRef+"name") },
		"click in the form": func(f *Form) { f.Click(MouseResult{Handled: true, Zone: ZoneForm}) },
	} {
		f, a := keepOpenForm(t, 4, nil)
		formKeys(f, "enter", "down", "enter", "down")
		a.take()
		closing(f)
		if got := a.take(); got != "" || f.Open() || f.Values()["look"].Choice != "v1" || f.fields[f.focus].ID != "look" {
			t.Errorf("%s: reported %q, open %v, value %q", name, got, f.Open(), f.Values()["look"].Choice)
		}
	}
}

func TestKeepOpenShowsTheProblemOfARefusedValue(t *testing.T) {
	f, a := keepOpenForm(t, 4, nil)
	formKeys(f, "enter", "down", "enter", "down")
	a.refuse = true
	formKeys(f, "enter")
	view, _ := f.View(looks(t)["mono"], 80, 20)
	if f.Open() || !strings.Contains(ansi.Strip(view), "The bed is taken.") {
		t.Fatalf("open %v after a refused value:\n%s", f.Open(), ansi.Strip(view))
	}
}

func TestKeepOpenLeavesALongListWhereItWasScrolled(t *testing.T) {
	st := looks(t)["mono"]
	f, _ := keepOpenForm(t, 40, nil)
	formKeys(f, "enter")
	f.View(st, 80, 14)
	formValues{f}.scrollTo(20)
	f.View(st, 80, 14)
	top := f.values.offset
	clickFormItem(f, fmt.Sprintf("%slook\x00v%d", formOptionRef, top+2))
	view, _ := f.View(st, 80, 14)
	if !f.Open() || top == 0 || f.values.offset != top || f.pick != top+2 {
		t.Fatalf("open %v, first value %d, want %d, mark %d:\n%s", f.Open(), f.values.offset, top, f.pick, ansi.Strip(view))
	}
}

func TestKeepOpenOutlivesARebuildAndYieldsToAMoveOfTheFocus(t *testing.T) {
	var f *Form
	var spec FormSpec
	leave := false
	f, _ = keepOpenForm(t, 4, func(s *FormSpec) {
		s.Apply = func(_ FieldID, v FormValue) []FormProblem {
			if leave {
				f.Focus("name")
				return nil
			}
			spec.Fields[0].Value = v
			if err := f.Rebuild(spec); err != nil {
				t.Error(err)
			}
			return nil
		}
		spec = *s
	})
	formKeys(f, "enter", "down", "enter")
	if !f.Open() || f.pick != 1 || f.Values()["look"].Choice != "v1" {
		t.Fatalf("open %v, mark %d, value %q after a rebuild", f.Open(), f.pick, f.Values()["look"].Choice)
	}
	leave = true
	formKeys(f, "down", "enter")
	if f.Open() || f.fields[f.focus].ID != "name" {
		t.Fatalf("open %v at %q after Apply moved the focus", f.Open(), f.fields[f.focus].ID)
	}
}

func TestKeepOpenNeedsAChoiceAndApply(t *testing.T) {
	f, _ := keepOpenForm(t, 4, func(s *FormSpec) { s.Keys.Save, s.Apply = "save", nil })
	formKeys(f, "enter", "down", "enter")
	if f.Open() {
		t.Error("the list stayed open in a form that waits for the save")
	}
	f, _ = keepOpenForm(t, 4, func(s *FormSpec) { s.Fields[0].KeepOpen = false })
	formKeys(f, "enter", "down", "enter")
	if f.Open() {
		t.Error("the list stayed open without the option")
	}
	if errs := fieldErrors(FormField{ID: "name", Kind: FieldText, KeepOpen: true}, FormValue{}); len(errs) != 1 {
		t.Errorf("a text field with KeepOpen: %v", errs)
	}
}
