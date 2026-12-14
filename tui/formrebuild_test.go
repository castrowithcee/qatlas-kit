package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// rebuildSpec is a form of a text field and the given fields, in the sample key table.
func rebuildSpec(fields ...FormField) FormSpec {
	return FormSpec{Keys: sampleFormKeys, Fields: append([]FormField{
		{ID: "name", Kind: FieldText, Label: "f.name", Value: FormValue{Text: "basil"}}}, fields...)}
}

func maskedField(id FieldID) FormField { return FormField{ID: id, Kind: FieldMasked, Label: "f.token"} }
func blockField(id FieldID) FormField {
	return FormField{ID: id, Kind: FieldMaskedBlock, Label: "f.notes"}
}
func openForm(t *testing.T, spec FormSpec) *Form {
	t.Helper()
	return newSampleForm(t, i18n.English, func(s *FormSpec) { *s = spec })
}

func TestRebuildKeepsTypedSecretsWithAnAddedAndARemovedField(t *testing.T) {
	f := openForm(t, rebuildSpec(maskedField("a"), maskedField("b"), blockField("c")))
	f.Focus("a")
	typeForm(f, "s3cret-example")
	formKeys(f, "left", "left")
	f.Focus("c")
	f.Paste("line one\nline two")
	if err := f.Rebuild(rebuildSpec(maskedField("a"), maskedField("new"), blockField("c"))); err != nil {
		t.Fatal(err)
	}
	v := f.Values()
	if v["a"].Text != "s3cret-example" || v["c"].Text != "line one\nline two" || v["new"].Text != "" || len(v) != 4 {
		t.Fatalf("values %+v after adding new and removing b", v)
	}
	if f.fields[f.index("a")].line.cursor != len("s3cret-example")-2 {
		t.Fatal("the cursor of the masked field did not stay")
	}
	if !f.Changed() {
		t.Fatal("a typed secret must keep the form changed")
	}
	if err := f.Rebuild(rebuildSpec(maskedField("a"))); err != nil || f.Values()["a"].Text != "s3cret-example" || f.index("c") >= 0 {
		t.Fatalf("removing the block field: %v %+v", err, f.Values())
	}
}

func TestRebuildTakesStoredFromTheSpecAndLetsAChangedKindForget(t *testing.T) {
	f := openForm(t, rebuildSpec(maskedField("a"), maskedField("b")))
	f.Focus("a")
	typeForm(f, "s3cret-example")
	f.Focus("b")
	typeForm(f, "other-example")
	stored := maskedField("a")
	stored.Stored = true
	asText := FormField{ID: "b", Kind: FieldText, Label: "f.token"}
	if err := f.Rebuild(rebuildSpec(stored, asText)); err != nil {
		t.Fatal(err)
	}
	if !f.fields[f.index("a")].Stored || f.Values()["a"].Text != "s3cret-example" {
		t.Fatal("Stored must come from the spec and the text stay")
	}
	if got := f.Values()["b"].Text; got != "" {
		t.Fatalf("a field of another kind kept %q", got)
	}
	if err := f.Rebuild(rebuildSpec(stored, maskedField("b"))); err != nil || f.Values()["b"].Text != "" {
		t.Fatalf("a field back to masked kept text of the one in between: %v", err)
	}
}

func TestRebuildWithABrokenSpecLeavesTheFormAndReportsTheErrorOfNewForm(t *testing.T) {
	f := openForm(t, rebuildSpec(maskedField("a")))
	f.Focus("a")
	typeForm(f, "s3cret-example")
	before := f.Values()
	handed := maskedField("a")
	handed.Value.Text = "s3cret-example"
	for _, spec := range []FormSpec{rebuildSpec(handed), rebuildSpec(maskedField("a"), maskedField("a")), {Keys: sampleFormKeys}} {
		_, want := NewForm(spec, f.table, f.text)
		err := f.Rebuild(spec)
		if err == nil || want == nil || err.Error() != want.Error() {
			t.Fatalf("Rebuild error %v, NewForm error %v", err, want)
		}
		if strings.Contains(err.Error(), "s3cret-example") {
			t.Fatal("the error holds a secret")
		}
		if got := f.Values(); len(got) != len(before) || got["a"].Text != "s3cret-example" || f.Focused() != "a" {
			t.Fatalf("the form changed: %+v", got)
		}
	}
}

func TestRebuildKeepsChangedAgainstTheFirstOpening(t *testing.T) {
	f := openForm(t, rebuildSpec(maskedField("a")))
	if f.Changed() {
		t.Fatal("a fresh form is changed")
	}
	text := rebuildSpec(maskedField("a"))
	text.Fields[0].Value.Text = "mint"
	if err := f.Rebuild(text); err != nil || f.Values()["name"].Text != "mint" {
		t.Fatalf("a plain field takes the value of the spec: %v", err)
	}
	if !f.Changed() {
		t.Fatal("a value other than the first opening is not changed")
	}
	text.Fields[0].Value.Text = "basil"
	f.Rebuild(text)
	if f.Changed() {
		t.Fatal("the first value again must not be changed")
	}
	added := rebuildSpec(maskedField("a"), FormField{ID: "late", Kind: FieldText, Label: "f.name", Value: FormValue{Text: "x"}})
	f.Rebuild(added)
	if f.Changed() {
		t.Fatal("a new field starts from the value of the spec")
	}
}

func TestRebuildFocus(t *testing.T) {
	spec := func(ids ...FieldID) FormSpec {
		var fields []FormField
		for _, id := range ids {
			fields = append(fields, FormField{ID: id, Kind: FieldText, Label: "f.name"})
		}
		s := FormSpec{Keys: sampleFormKeys, Fields: fields}
		withButtons(&s)
		return s
	}
	tests := []struct {
		name     string
		focus    FieldID
		button   ActionID
		to       FormSpec
		want     FieldID
		wantBtn  ActionID
		readOnly FieldID
	}{
		{name: "kept", focus: "b", to: spec("x", "a", "b", "c"), want: "b"},
		{name: "removed goes to the next", focus: "b", to: spec("a", "c", "d"), want: "c"},
		{name: "removed last goes to the first", focus: "c", to: spec("a", "b"), want: "a"},
		{name: "read-only now goes on", focus: "a", to: FormSpec{Keys: sampleFormKeys, Buttons: spec().Buttons, Fields: []FormField{
			{ID: "a", Kind: FieldReadOnly, Label: "f.name"}, {ID: "z", Kind: FieldText, Label: "f.name"}}}, want: "z"},
		{name: "button with its action stays", focus: "a", button: "back", to: spec("a", "n"), want: "a", wantBtn: "back"},
		{name: "button without its action", focus: "a", button: "reload", to: func() FormSpec { s := spec("a"); s.Buttons = s.Buttons[:2]; return s }(), want: "a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := openForm(t, spec("a", "b", "c"))
			f.Focus(tt.focus)
			if tt.button != "" {
				for i, b := range f.buttons {
					if b.Action == tt.button {
						f.btn = i
					}
				}
			}
			if err := f.Rebuild(tt.to); err != nil {
				t.Fatal(err)
			}
			btn, onButton := f.FocusedButton()
			if f.Focused() != tt.want && !onButton || btn != tt.wantBtn || onButton != (tt.wantBtn != "") {
				t.Fatalf("focus %q button %q (%v), want %q button %q", f.Focused(), btn, onButton, tt.want, tt.wantBtn)
			}
			if !onButton && f.Focused() != tt.want {
				t.Fatalf("focus %q, want %q", f.Focused(), tt.want)
			}
		})
	}
}

func TestRebuildClosesListsAndKeepsOpenedSections(t *testing.T) {
	f := newSampleForm(t, i18n.English, nil)
	f.Focus("kind")
	f.Update(keyOf("enter"))
	if !f.Open() {
		t.Fatal("the list did not open")
	}
	f.Focus("key")
	f.Update(keyOf("enter"))
	if !f.Capturing() {
		t.Fatal("the key field did not wait")
	}
	f.Focus("soil") // opens the advanced section
	spec := sampleFormSpec()
	if err := f.Rebuild(spec); err != nil {
		t.Fatal(err)
	}
	if f.Open() || f.Capturing() || f.cal {
		t.Fatal("a list or a wait stayed open")
	}
	if f.Focused() != "soil" || f.closed("extra") {
		t.Fatal("the opened section or its focus did not stay")
	}
	spec.Sections, spec.Fields = spec.Sections[:2], spec.Fields[:6]
	if err := f.Rebuild(spec); err != nil || f.pinned["extra"] {
		t.Fatalf("a removed section stayed pinned: %v", err)
	}
}

func TestRebuildKeepsProblemsOfKeptFieldsOnly(t *testing.T) {
	f := openForm(t, rebuildSpec(maskedField("a"), maskedField("b")))
	f.SetProblems([]FormProblem{{Field: "a", Cause: "c1"}, {Field: "b", Cause: "c2"}, {Cause: "above"}})
	if err := f.Rebuild(rebuildSpec(maskedField("a"), FormField{ID: "b", Kind: FieldText, Label: "f.name"})); err != nil {
		t.Fatal(err)
	}
	if len(f.problems["a"]) != 1 || len(f.problems["b"]) != 0 || len(f.other) != 1 {
		t.Fatalf("problems %+v other %+v", f.problems, f.other)
	}
}

func TestRebuildDropsPathRequestsAndStaleAnswers(t *testing.T) {
	f := newPathForm(t, i18n.English, nil)
	first, ok := f.TakePathLoad()
	if !ok || first.Field != "dir" {
		t.Fatalf("no request for the focused path field: %+v", first)
	}
	// "dir" goes, "file" stays and "more" is new; the request of the removed field is dropped.
	spec := FormSpec{Keys: sampleFormKeys, Fields: []FormField{
		{ID: "name", Kind: FieldText, Label: "f.name"},
		{ID: "file", Kind: FieldPath, Label: "f.file", Path: PathSpec{Kind: PathFiles}}}}
	f.Focus("dir")
	if err := f.Rebuild(spec); err != nil {
		t.Fatal(err)
	}
	if f.Focused() != "name" {
		t.Fatalf("focus %q, want the field after the removed one", f.Focused())
	}
	if l, ok := f.TakePathLoad(); ok {
		t.Fatalf("a request of a removed field survived: %+v", l)
	}
	if f.SetPath(PathResult{Token: first.Token, Entries: dirEntries("/old/")}) {
		t.Fatal("an answer with an old token took effect")
	}
	f.Focus("file")
	load, ok := f.TakePathLoad()
	if !ok || load.Field != "file" || load.Token <= first.Token {
		t.Fatalf("kept path field not rewired or numbering restarted: %+v %v", load, ok)
	}
	if !f.SetPath(PathResult{Token: load.Token, Entries: dirEntries("/home/")}) {
		t.Fatal("the answer to the new request did not take")
	}
}
