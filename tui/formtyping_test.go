package tui

import (
	"strings"
	"testing"
)

// An application may add a field while a person types: the field that is typed in keeps its cursor, selection and undo
// history, and typed text of a tag field stays typed text.
func TestRebuildKeepsHowAFieldIsEdited(t *testing.T) {
	area := FormField{ID: "area", Kind: FieldTextArea, Label: "f.notes"}
	tags := FormField{ID: "tags", Kind: FieldTags, Label: "f.name"}
	f := openForm(t, rebuildSpec(area, tags))
	f.Focus("tags")
	typeForm(f, "her")
	f.Focus("area")
	f.Focus("tags")
	typeForm(f, "bs")
	f.Focus("area")
	typeForm(f, "water {{bed}")
	formKeys(f, "left", "left", "left")
	again := func(late ...FormField) {
		t.Helper()
		area.Value, tags.Value = f.Values()["area"], f.Values()["tags"]
		if err := f.Rebuild(rebuildSpec(append([]FormField{area, tags}, late...)...)); err != nil {
			t.Fatal(err)
		}
	}
	again(FormField{ID: "late", Kind: FieldText, LabelText: "bed"})
	typeForm(f, "X")
	if got := f.Values()["area"].Text; got != "water {{bXed}" {
		t.Fatalf("typed at the wrong place: %q", got)
	}
	formKeys(f, "ctrl+z")
	if got := f.Values()["area"].Text; strings.Contains(got, "X") || got == "" {
		t.Fatalf("undo after Rebuild gives %q", got)
	}
	again()
	if f.Focused() != "area" {
		t.Fatalf("focus on %q", f.Focused())
	}
	area.Value.Text = "other"
	if err := f.Rebuild(rebuildSpec(area)); err != nil || f.Values()["area"].Text != "other" {
		t.Fatalf("another value of the spec counts: %v %q", err, f.Values()["area"].Text)
	}
}

// The title of a section may be a finished text, which is drawn masked and never looked up.
func TestSectionTitleText(t *testing.T) {
	spec := rebuildSpec()
	spec.Fields[0].Section = "s"
	spec.Sections = []FormSection{{ID: "s", TitleText: "Asks for \x1b[31mbed %s"}}
	f := openForm(t, spec)
	if view, _ := f.View(Styles{}, 60, 12); !strings.Contains(view, `Asks for \x1b[31mbed %s`) {
		t.Errorf("title missing in\n%s", view)
	}
	spec.Sections[0].Title = "f.name"
	if err := f.Rebuild(spec); err == nil || !strings.Contains(err.Error(), "both a title and a title text") {
		t.Errorf("error %v", err)
	}
}
