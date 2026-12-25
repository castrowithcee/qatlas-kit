package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// The open list of values above its field ends before the first line of the field, whatever the form of the
// field, and its targets lie on the values drawn.
func TestFormListAboveLeavesItsFieldWhole(t *testing.T) {
	st := looks(t)["mono"]
	settings := func(s *FormSpec) { s.FieldLook, s.Keys.Save, s.Apply = FieldsFlat, "", (&applied{}).apply }
	for _, c := range []struct {
		name          string
		edit          func(*FormSpec)
		values        int
		width, height int
		rows          int // the values shown
	}{
		{"framed", nil, 4, 60, 14, 4},
		{"framed, long", nil, 40, 60, 14, 7},
		{"flat", func(s *FormSpec) { s.FieldLook = FieldsFlat }, 4, 60, 14, 4},
		{"flat, long", func(s *FormSpec) { s.FieldLook = FieldsFlat }, 40, 60, 14, 7},
		{"flat settings", settings, 4, 60, 11, 4},
		{"flat settings, long", settings, 40, 60, 11, 4},
		{"narrow", nil, 4, 20, 10, 4},
		{"narrow, long", nil, 40, 20, 10, 4},
	} {
		t.Run(c.name, func(t *testing.T) {
			var fields []FormField
			for i := range 6 {
				fields = append(fields, FormField{ID: FieldID(fmt.Sprint("p", i)), Kind: FieldText, Label: "f.name"})
			}
			pick := FormField{ID: "pick", Kind: FieldChoice, Label: "f.kind"}
			for i := range c.values {
				pick.Choices = append(pick.Choices, Choice{ID: ChoiceID(fmt.Sprint("v", i)), Text: fmt.Sprint("V", i)})
			}
			f := flatForm(t, c.edit, append(fields, pick)...)
			f.Focus("pick")
			closed, targets := f.View(st, c.width, c.height)
			field := targets[slices.IndexFunc(targets, func(t Target) bool { return t.Item == formFieldRef+"pick" })].Rect
			formKeys(f, "enter")
			open, targets := f.View(st, c.width, c.height)
			was, is := strings.Split(ansi.Strip(closed), "\n"), strings.Split(ansi.Strip(open), "\n")
			if !slices.Equal(was[field.Y:], is[field.Y:]) {
				t.Fatalf("the list covers its field:\n%s\nclosed:\n%s", ansi.Strip(open), ansi.Strip(closed))
			}
			panel := targets[slices.IndexFunc(targets, func(t Target) bool { return t.Item == formPanelRef })].Rect
			if panel.Y+panel.Height != field.Y {
				t.Errorf("the list ends at line %d, the field starts at %d:\n%s", panel.Y+panel.Height, field.Y, ansi.Strip(open))
			}
			shown := 0
			for _, target := range targets {
				id, ok := strings.CutPrefix(target.Item, formOptionRef+"pick\x00v")
				if !ok {
					continue
				}
				shown++
				r := target.Rect
				if got := ansi.Cut(is[r.Y], r.X, r.X+r.Width); !strings.Contains(got+" ", "V"+id+" ") {
					t.Errorf("the target of value %s lies on %q", id, got)
				}
			}
			if shown != c.rows {
				t.Errorf("%d values shown, want %d:\n%s", shown, c.rows, ansi.Strip(open))
			}
		})
	}
}

// Where neither side of the field holds a framed value, the list covers the fields from their top, here below the
// two lines of the lead.
func TestFormListWithoutRoomCoversTheForm(t *testing.T) {
	f, _ := keepOpenForm(t, 9, nil)
	formKeys(f, "enter")
	view, targets := f.View(looks(t)["mono"], 60, 7)
	at := slices.IndexFunc(targets, func(t Target) bool { return t.Item == formPanelRef })
	if at < 0 || targets[at].Rect.Y != 2 || targets[at].Rect.Height != 5 || f.listRows != 3 {
		t.Errorf("%d values shown:\n%s", f.listRows, ansi.Strip(view))
	}
}
