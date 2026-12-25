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

// applied notes what a form hands to FormSpec.Apply and refuses it while refuse is set.
type applied struct {
	calls  []string
	refuse bool
}

func (a *applied) apply(id FieldID, v FormValue) []FormProblem {
	text := v.Text + string(v.Choice)
	for _, s := range v.Selected {
		text += "+" + string(s)
	}
	if !v.Time.IsZero() {
		text += v.Time.Format(dateLayout)
	}
	a.calls = append(a.calls, string(id)+"="+text)
	if a.refuse {
		return []FormProblem{{Field: "elsewhere", Cause: "The bed is taken.", NextStep: "Choose another."}}
	}
	return nil
}

func (a *applied) take() string {
	got := strings.Join(a.calls, " ")
	a.calls = nil
	return got
}

// instantForm holds a field of every kind that takes input between two text fields, under Apply.
func instantForm(t *testing.T, edit func(*FormSpec)) (*Form, *applied) {
	t.Helper()
	a := &applied{}
	return flatForm(t, func(s *FormSpec) {
		s.Keys.Save, s.Apply = "", a.apply
		if edit != nil {
			edit(s)
		}
	},
		FormField{ID: "name", Kind: FieldText, Label: "f.name", Value: FormValue{Text: "basil"}},
		FormField{ID: "kind", Kind: FieldChoice, Label: "f.kind", Choices: []Choice{{ID: "herb", Label: "c.herb"}, {ID: "tree", Label: "c.tree"}}},
		FormField{ID: "water", Kind: FieldMultiple, Label: "f.water", Choices: []Choice{{ID: "mon", Label: "c.mon"}, {ID: "wed", Label: "c.wed"}}},
		FormField{ID: "key", Kind: FieldKey, Label: "f.key", Value: FormValue{Text: "f6"}},
		FormField{ID: "token", Kind: FieldMasked, Label: "f.token"},
		FormField{ID: "block", Kind: FieldMaskedBlock, Label: "f.notes"},
		FormField{ID: "day", Kind: FieldDate, Label: "f.origin", Value: FormValue{Time: time.Date(2031, 5, 6, 0, 0, 0, 0, time.Local)}},
		FormField{ID: "dir", Kind: FieldPath, Label: "f.soil", Value: FormValue{Text: "/srv"}},
		FormField{ID: "list", Kind: FieldList, Label: "f.notes", Value: FormValue{Text: "2 notes"}},
		FormField{ID: "last", Kind: FieldText, Label: "f.name"},
	), a
}

// changeAs are the keys that confirm one change in a field, typed is what stands before the last of them.
type changeAs struct {
	field FieldID
	typed string
	keys  []string
	want  string
}

func instantChanges() []changeAs {
	return []changeAs{
		{"name", " mint", []string{"enter"}, "name=basil mint"},
		{"name", " mint", []string{"tab"}, "name=basil mint"},
		{"name", " mint", []string{"shift+tab"}, "name=basil mint"},
		{"name", " mint", []string{"down"}, "name=basil mint"},
		{"name", " mint", []string{"up"}, "name=basil mint"},
		{"name", " mint", []string{"esc"}, "name=basil mint"},
		{"kind", "", []string{"enter", "down", "enter"}, "kind=tree"},
		{"water", "", []string{"right", "space"}, "water=+wed"},
		{"key", "", []string{"enter", "f7"}, "key=f7"},
		{"token", "s3cret-example", []string{"enter"}, "token="},
		{"token", "s3cret-example", []string{"tab"}, "token="},
		{"block", "s3cret-example", []string{"enter", "tab"}, "block="},
		{"day", "", []string{"backspace", "7", "tab"}, "day=2031-05-07"},
		{"day", "", []string{"enter", "right", "enter"}, "day=2031-05-07"},
		{"dir", "/a", []string{"enter"}, "dir=/srv/a"},
		{"dir", "/a", []string{"tab"}, "dir=/srv/a"},
		{"last", "x", []string{"enter"}, "last=x"},
	}
}

func (c changeAs) name() string { return string(c.field) + " by " + strings.Join(c.keys, " ") }

func TestEachKindReportsAConfirmedChangeOnce(t *testing.T) {
	for _, c := range instantChanges() {
		f, a := instantForm(t, nil)
		f.Focus(c.field)
		typeForm(f, c.typed)
		formKeys(f, c.keys[:len(c.keys)-1]...)
		if got := a.take(); got != "" {
			t.Errorf("%s: reported %q before it was confirmed", c.name(), got)
		}
		formKeys(f, c.keys[len(c.keys)-1])
		if got := a.take(); got != c.want {
			t.Errorf("%s: reported %q, want %q", c.name(), got, c.want)
		}
		// What is in force is no change any more, however the fields are walked and confirmed again.
		f.Focus(c.field)
		if f.fields[f.focus].Kind != FieldMaskedBlock {
			formKeys(f, "enter", "esc")
		}
		for range f.fields {
			formKeys(f, "tab")
		}
		f.SetFocused(false)
		if got := a.take(); got != "" || f.Changed() {
			t.Errorf("%s: later reported %q, changed %v", c.name(), got, f.Changed())
		}
	}
}

func TestARefusedChangeStaysAtItsFieldAlone(t *testing.T) {
	st := looks(t)["mono"]
	for _, c := range instantChanges() {
		f, a := instantForm(t, nil)
		i := f.index(c.field)
		before := f.fields[i].initial
		a.refuse = true
		f.Focus(c.field)
		typeForm(f, c.typed)
		formKeys(f, c.keys...)
		if got := a.take(); got != c.want {
			t.Fatalf("%s: reported %q, want %q", c.name(), got, c.want)
		}
		input := f.fields[i].value()
		if c.keys[0] == "enter" && c.field != "block" && f.Focused() != c.field {
			t.Errorf("%s: enter went on to %s", c.name(), f.Focused())
		}
		for range f.fields {
			formKeys(f, "tab")
		}
		f.SetFocused(false)
		f.SetFocused(true)
		field := &f.fields[i]
		if got := a.take(); got != "" || !field.value().equal(input) || !field.unsaved() || !field.initial.equal(before) || field.Stored {
			t.Errorf("%s: later reported %q, input %+v, in force %+v", c.name(), got, field.value(), field.initial)
		}
		if len(f.problems) != 1 || len(f.other) != 0 || f.Changed() {
			t.Errorf("%s: problems %v and %v, changed %v", c.name(), f.problems, f.other, f.Changed())
		}
		f.Focus(c.field)
		view, _ := f.View(st, 80, 60)
		plain := ansi.Strip(view)
		if !strings.Contains(plain, "The bed is taken. Choose another.") || strings.Contains(plain, "s3cret") ||
			strings.Contains(plain, "still in force") == field.Kind.secret() {
			t.Errorf("%s: the refused field shows\n%s", c.name(), plain)
		}

		// The same input confirmed again is tried again, as after a failed write.
		a.refuse = false
		switch field.Kind {
		case FieldChoice:
			formKeys(f, "enter", "enter")
		case FieldKey:
			formKeys(f, "enter", "f7")
		case FieldMultiple:
			formKeys(f, "space", "space")
		case FieldMaskedBlock:
			formKeys(f, "x", "tab")
		case FieldDate:
			formKeys(f, "enter", "enter")
		default:
			formKeys(f, "enter")
		}
		if got := a.take(); got != c.want || len(f.problems) != 0 || f.fields[i].unsaved() {
			t.Errorf("%s: a second try reported %q, problems %v", c.name(), got, f.problems)
		}
	}
}

func TestNothingIsReportedWithoutAConfirmedChange(t *testing.T) {
	for _, tt := range []struct {
		field FieldID
		typed string
		keys  []string
	}{
		{"kind", "", []string{"enter", "down", "esc", "tab"}},
		{"kind", "", []string{"left", "right", "enter", "enter", "tab"}},
		{"key", "", []string{"enter", "esc", "tab"}},
		{"key", "", []string{"enter", "f6", "tab"}},
		{"day", "", []string{"enter", "right", "esc", "tab"}},
		{"day", "", []string{"enter", "enter", "tab"}},
		{"day", "", []string{"backspace", "tab"}}, // no date
		{"name", "x", []string{"backspace", "enter"}},
		{"name", "x", []string{"left", "right", "home", "end"}}, // still typed
		{"token", "", []string{"enter", "tab"}},
		{"list", "", []string{"enter", "tab"}}, // its editor belongs to the application
	} {
		f, a := instantForm(t, nil)
		f.Focus(tt.field)
		typeForm(f, tt.typed)
		formKeys(f, tt.keys...)
		if got := a.take(); got != "" {
			t.Errorf("%s by %v: reported %q", tt.field, tt.keys, got)
		}
	}
	f, a := instantForm(t, nil)
	if err := f.SetValue("list", FormValue{Text: "3 notes"}); err != nil {
		t.Fatal(err)
	}
	formKeys(f, "tab", "tab")
	if got := a.take(); got != "" || f.fields[f.index("list")].unsaved() {
		t.Errorf("a value of the application was reported as %q", got)
	}
}

func TestLeavingATextByClickWheelSectionAndActionReportsIt(t *testing.T) {
	withSections := func(s *FormSpec) {
		s.Sections = []FormSection{{ID: "general", Title: "sec.general"}, {ID: "care", Title: "sec.care"}}
		for i := range s.Fields {
			s.Fields[i].Section = "care"
		}
		s.Fields[0].Section = "general"
	}
	withReload := func(s *FormSpec) { s.Buttons = []FormButton{{Action: "reload", Label: "b.reload"}} }
	for _, tt := range []struct {
		name  string
		edit  func(*FormSpec)
		leave func(f *Form)
		want  string
	}{
		{"a click on a tick box", nil, func(f *Form) { clickFormItem(f, formTickRef+"water\x00mon") }, "name=basilx water=+mon"},
		{"a click on a field", nil, func(f *Form) { clickFormItem(f, formFieldRef+"kind") }, "name=basilx"},
		{"the wheel", nil, func(f *Form) { f.Wheel(1) }, "name=basilx"},
		{"a click on a section", withSections, func(f *Form) { clickFormItem(f, formSectionRef+"care") }, "name=basilx"},
		{"the key of the next section", withSections, func(f *Form) { formKeys(f, "pgdown") }, "name=basilx"},
		{"an action", withReload, func(f *Form) { f.Act("reload") }, "name=basilx"},
		{"the focus of the screen", nil, func(f *Form) { f.SetFocused(false) }, "name=basilx"},
		{"Focus", nil, func(f *Form) { f.Focus("last") }, "name=basilx"},
	} {
		f, a := instantForm(t, tt.edit)
		typeForm(f, "x")
		if got := a.take(); got != "" {
			t.Fatalf("%s: reported %q while it was typed", tt.name, got)
		}
		tt.leave(f)
		if got := a.take(); got != tt.want {
			t.Errorf("%s: reported %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestInstantFormShowsNoChangeAndNoSave(t *testing.T) {
	for lang, says := range map[i18n.Lang]string{i18n.English: "Each change applies at once", i18n.German: "Jede Änderung gilt sofort"} {
		f, _ := instantForm(t, func(s *FormSpec) {
			s.Lead = "lead.care"
			s.Buttons = []FormButton{{Action: "reload", Label: "b.reload"}}
		})
		keys := sampleKeymap(t, CharsetUnicode)
		f.SetTranslator(newTranslator(t, lang, formCatalogs(), keys))
		clean, _ := f.View(looks(t)["mono"], 80, 60)
		typeForm(f, "x")
		view, targets := f.View(looks(t)["mono"], 80, 60)
		plain := ansi.Strip(view)
		if !strings.Contains(plain, says) || !strings.Contains(plain, f.text.Lookup("lead.care")) {
			t.Errorf("%s: the lead does not say it:\n%s", lang, plain)
		}
		if strings.Contains(plain, looks(t)["mono"].Glyph(GlyphStatus)) || strings.Contains(plain, f.text.Lookup(TextFormBefore, "basil")) ||
			strings.Count(view, "\n") != strings.Count(clean, "\n") || f.SaveBarRows(80) != 0 || f.Changed() {
			t.Errorf("%s: the form marks a change:\n%s", lang, plain)
		}
		if slices.ContainsFunc(targets, func(tg Target) bool { return strings.HasPrefix(tg.Item, formButtonRef) || tg.Item == formChangesRef }) {
			t.Errorf("%s: the form has a save bar", lang)
		}
		named := func() (out []ActionID) {
			for _, h := range f.Hints() {
				out = append(out, h.Action)
			}
			return out
		}
		if got := named(); slices.Contains(got, "save") || slices.Contains(got, "") || !slices.Contains(got, "reload") {
			t.Errorf("%s: the hints name %v", lang, got)
		}
		f.window = true
		if got := named(); slices.Contains(got, "save") || slices.Contains(got, "") {
			t.Errorf("%s: the hints of the window name %v", lang, got)
		}
	}
}

// With a save key, that key confirms the text and reports no save.
func TestTheSaveKeyConfirmsInAnInstantForm(t *testing.T) {
	f, a := instantForm(t, func(s *FormSpec) { s.Keys.Save = "save" })
	typeForm(f, "x")
	if act, handled := f.Update(press("ctrl+s")); act != "" || !handled || a.take() != "name=basilx" {
		t.Fatalf("ctrl+s gave %q, %v", act, handled)
	}
}

func TestNewFormRefusesAnInstantFormThatSaves(t *testing.T) {
	keys := sampleKeymap(t, CharsetUnicode)
	text := newTranslator(t, i18n.English, formCatalogs(), keys)
	for want, edit := range map[string]func(*FormSpec){
		"takes no Apply":          func(s *FormSpec) { s.Apply, s.Creates = (&applied{}).apply, true },
		"nothing to save":         func(s *FormSpec) { s.Apply = (&applied{}).apply; withButtons(s) },
		`"" is no action`:         func(s *FormSpec) { s.Keys.Save = "" },
		`"store" is no action of`: func(s *FormSpec) { s.Apply, s.Keys.Save = (&applied{}).apply, "store" },
	} {
		spec := sampleFormSpec()
		edit(&spec)
		if _, err := NewForm(spec, keys, text); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
}

// Apply may rebuild the form, change its fields and its language: focus, the other inputs and a refused one stay.
func TestApplyMayChangeTheForm(t *testing.T) {
	keys := sampleKeymap(t, CharsetUnicode)
	var f *Form
	refuse := true
	spec := func(kind ChoiceID) FormSpec {
		s := FormSpec{Keys: sampleFormKeys, Fields: []FormField{
			{ID: "name", Kind: FieldText, Label: "f.name", Value: FormValue{Text: "basil"}},
			{ID: "kind", Kind: FieldChoice, Label: "f.kind", Value: FormValue{Choice: kind}, Choices: []Choice{{ID: "herb", Label: "c.herb"}, {ID: "tree", Label: "c.tree"}}},
			{ID: "soil", Kind: FieldText, Label: "f.soil"},
		}}
		if kind == "tree" { // the new value brings a field above the others
			s.Fields = slices.Insert(s.Fields, 0, FormField{ID: "origin", Kind: FieldText, Label: "f.origin"})
		}
		return s
	}
	var apply func(id FieldID, v FormValue) []FormProblem
	apply = func(id FieldID, v FormValue) []FormProblem {
		if id != "kind" {
			if refuse {
				return []FormProblem{{Cause: "The bed is taken."}}
			}
			return nil
		}
		next := spec(v.Choice)
		next.Apply = apply
		if err := f.Rebuild(next); err != nil {
			t.Fatal(err)
		}
		f.SetTranslator(newTranslator(t, i18n.German, formCatalogs(), keys))
		return nil
	}
	start := spec("herb")
	start.Apply = apply
	f = openForm(t, start)
	typeForm(f, " mint")
	formKeys(f, "down", "enter", "down", "enter")
	if f.Focused() != "kind" || f.index("origin") != 0 {
		t.Fatalf("after the rebuild: focus %s, fields %v", f.Focused(), f.Values())
	}
	name := f.fields[f.index("name")]
	if name.value().Text != "basil mint" || name.initial.Text != "basil" || len(f.problems["name"]) != 1 || f.fields[f.focus].unsaved() {
		t.Fatalf("the refused text is %q over %q, problems %v", name.value().Text, name.initial.Text, f.problems)
	}
	view, _ := f.View(looks(t)["mono"], 80, 40)
	if plain := ansi.Strip(view); !strings.Contains(plain, "Baum") || !strings.Contains(plain, "gilt weiter: basil") {
		t.Fatalf("not German:\n%s", plain)
	}
	refuse = false
	f.Focus("name")
	formKeys(f, "enter")
	if f.fields[f.index("name")].unsaved() {
		t.Fatal("the second try did not hold")
	}
}

func TestAnAcceptedSecretIsStoredAndEmptied(t *testing.T) {
	var f *Form
	var got string
	f = flatForm(t, func(s *FormSpec) {
		s.Apply = func(id FieldID, v FormValue) []FormProblem {
			got = fmt.Sprintf("%s %q %s", id, v.Text, f.SecretBytes(id))
			return nil
		}
	}, maskedField("a"), FormField{ID: "b", Kind: FieldText, Label: "f.name"})
	typeForm(f, "s3cret-example")
	formKeys(f, "enter")
	if got != `a "" s3cret-example` || !f.fields[0].Stored || len(f.fields[0].line.runes) != 0 {
		t.Fatalf("Apply got %s, stored %v", got, f.fields[0].Stored)
	}
}

func TestLeavingATextByTheScrollBarReportsIt(t *testing.T) {
	f, a := instantForm(t, nil)
	f.View(looks(t)["noneascii"], 40, 12)
	typeForm(f, "x")
	f.scrollTo(f.lastLine)
	if got := a.take(); f.Focused() == "name" || got != "name=basilx" {
		t.Errorf("focus %q, reported %q", f.Focused(), got)
	}
}
