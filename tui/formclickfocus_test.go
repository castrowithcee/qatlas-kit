package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func clickFormItem(f *Form, item string) (ActionID, bool) {
	return f.Click(MouseResult{Handled: true, Item: item})
}

// withFirstChoice puts a choice field first in the first section, so a section click lands on a field that
// already has the focus.
func withFirstChoice(s *FormSpec) {
	pick := FormField{ID: "pick", Section: "general", Kind: FieldChoice, Label: "f.kind", Choices: []Choice{{ID: "a", Label: "c.herb"}, {ID: "b", Label: "c.tree"}}}
	s.Fields = append([]FormField{pick}, s.Fields...)
}

func TestFormSectionClickClosesTheOpenList(t *testing.T) {
	f := newSampleForm(t, i18n.English, withFirstChoice)
	f.Focus("pick")
	formKeys(f, "enter")
	if !f.Open() {
		t.Fatal("the list did not open")
	}
	if _, ok := clickFormItem(f, formSectionRef+"general"); !ok || f.Open() || f.Focused() != "pick" {
		t.Fatalf("handled %v, open %v, focus %q: want the list closed on the same field", ok, f.Open(), f.Focused())
	}
}

// Without the option a click without the focus acts as with it.
func TestFormClickWithoutFocusActsByDefault(t *testing.T) {
	f := newSampleForm(t, i18n.English, withButtons)
	f.SetFocused(false)
	if _, ok := clickFormItem(f, formFieldRef+"kind"); !ok || !f.Open() || f.Focused() != "kind" {
		t.Fatalf("handled %v, open %v, focus %q: want the list of kind open", ok, f.Open(), f.Focused())
	}
	formKeys(f, "esc")
	if act, ok := clickFormItem(f, formButtonRef+"0"); act != "save" || !ok {
		t.Fatalf("button click gave %q %v, want save", act, ok)
	}
}

func TestFormClickFocusesOnlyWithoutFocus(t *testing.T) {
	opt := func(s *FormSpec) { withButtons(s); s.ClickFocuses = true }
	cases := []struct {
		name  string
		item  string
		setup func(*Form)
		focus string
		btn   ActionID
	}{
		{"choice field", formFieldRef + "kind", nil, "kind", ""},
		{"list field", formFieldRef + "notes", nil, "notes", ""},
		{"key field twice", formFieldRef + "key", func(f *Form) { f.Focus("key") }, "key", ""},
		{"tick box", formTickRef + "water\x00mon", nil, "water", ""},
		{"section", formSectionRef + "care", nil, "water", ""},
		{"section of an open list", formSectionRef + "care", func(f *Form) { f.Focus("kind"); formKeys(f, "enter") }, "water", ""},
		{"button", formButtonRef + "1", nil, "name", "back"},
		{"open list value", formOptionRef + "kind\x00tree", func(f *Form) { f.Focus("kind"); formKeys(f, "enter") }, "kind", ""},
		{"info sign", formInfoRef, nil, "name", ""},
	}
	for _, c := range cases {
		f := newSampleForm(t, i18n.English, opt)
		if c.setup != nil {
			c.setup(f)
		}
		before := f.Values()
		f.SetFocused(false)
		wasOpen := f.Open()
		act, ok := clickFormItem(f, c.item)
		btn, _ := f.FocusedButton()
		if act != "" || !ok || btn != c.btn || (c.btn == "" && f.Focused() != FieldID(c.focus)) {
			t.Errorf("%s: act %q handled %v focus %q button %q", c.name, act, ok, f.Focused(), btn)
		}
		if f.Open() && !(wasOpen && c.name == "open list value") || !valuesEqual(before, f.Values()) {
			t.Errorf("%s: open %v or values changed", c.name, f.Open())
		}
		if c.name == "key field twice" && f.Input() == InputKeyCapture {
			t.Errorf("%s: waits for a key", c.name)
		}
	}
}

func TestFormClickFocusesNothingElseWithFocusOrOutside(t *testing.T) {
	f := newSampleForm(t, i18n.English, func(s *FormSpec) { withButtons(s); s.ClickFocuses = true; s.CloseOutside = true })
	if _, ok := clickFormItem(f, formFieldRef+"kind"); !ok || !f.Open() {
		t.Fatal("with the focus a click does not open the list")
	}
	formKeys(f, "esc")
	f.SetFocused(false)
	if act, _ := f.Click(MouseResult{Handled: true, Zone: ZoneOutside}); act != f.keys.Back {
		t.Errorf("outside click gave %q, want back", act)
	}
	f.SetFocused(true)
	if act, ok := clickFormItem(f, formButtonRef+"0"); act != "save" || !ok {
		t.Errorf("button with focus gave %q %v", act, ok)
	}
}

func TestRebuildTakesClickFocuses(t *testing.T) {
	f := openForm(t, rebuildSpec())
	spec := rebuildSpec()
	spec.ClickFocuses = true
	if err := f.Rebuild(spec); err != nil {
		t.Fatal(err)
	}
	if !f.clickFocuses {
		t.Fatal("Rebuild kept the old ClickFocuses")
	}
}
