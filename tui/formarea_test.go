package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func areaForm(t *testing.T, edit func(*FormSpec)) *Form {
	t.Helper()
	return newSampleForm(t, i18n.English, func(s *FormSpec) {
		s.Sections = nil
		s.Fields = []FormField{
			{ID: "cmd", Kind: FieldTextArea, Label: "f.notes"},
			{ID: "tags", Kind: FieldTags, Label: "f.kind", Suggest: func(typed string) []string {
				return slices.DeleteFunc([]string{"basil", "bay", "mint"}, func(s string) bool { return !strings.HasPrefix(s, typed) })
			}},
			{ID: "name", Kind: FieldText, Label: "f.name"},
		}
		s.Buttons = []FormButton{{Action: "save", Label: "b.save"}}
		if edit != nil {
			edit(s)
		}
	})
}

func drawForm(t *testing.T, f *Form, width, height int) ([]string, []Target) {
	t.Helper()
	testLook := looks(t)["mono"]
	view, ts := f.View(testLook, width, height)
	return strings.Split(ansi.Strip(view), "\n"), ts
}

// boxRows counts the framed rows of the first field.
func boxRows(lines []string) int {
	from := slices.IndexFunc(lines, func(l string) bool { return strings.ContainsAny(l, "╭╔") })
	to := slices.IndexFunc(lines, func(l string) bool { return strings.ContainsAny(l, "╰╚") })
	if strings.Contains(lines[to-1], "was:") {
		to--
	}
	return to - from - 1
}

func TestTextAreaGrowsScrollsAndKeepsItsText(t *testing.T) {
	f := areaForm(t, nil)
	lines, _ := drawForm(t, f, 60, 30)
	if got := boxRows(lines); got != 1 {
		t.Fatalf("empty area has %d rows", got)
	}
	for range 11 {
		typeForm(f, "x")
		formKeys(f, "enter")
	}
	typeForm(f, "end")
	lines, ts := drawForm(t, f, 60, 30)
	if got := boxRows(lines); got != 8 {
		t.Fatalf("full area has %d rows:\n%s\n%q", got, strings.Join(lines, "\n"), f.Values()["cmd"].Text)
	}
	if !strings.Contains(strings.Join(lines, "\n"), "end") || !slices.ContainsFunc(ts, func(t Target) bool { return t.bar.part != nil }) {
		t.Fatalf("cursor row or scroll bar missing:\n%s", strings.Join(lines, "\n"))
	}
	want := strings.Repeat("x\n", 11) + "end"
	for _, size := range [][2]int{{14, 8}, {60, 7}, {200, 60}} {
		drawForm(t, f, size[0], size[1])
		if got := f.Values()["cmd"].Text; got != want {
			t.Fatalf("text changed to %q", got)
		}
	}
	if lines, _ := drawForm(t, f, 60, 7); !strings.Contains(strings.Join(lines, "\n"), "end") {
		t.Fatalf("low height hides the cursor row:\n%s", strings.Join(lines, "\n"))
	}
	for range 11 {
		formKeys(f, "up")
	}
	if f.Focused() != "cmd" {
		t.Fatalf("up left the area early")
	}
	formKeys(f, "down")
	formKeys(f, "tab")
	if f.Focused() != "tags" {
		t.Fatalf("tab went to %q", f.Focused())
	}
}

func TestTextAreaPasteAndProgramValue(t *testing.T) {
	f := areaForm(t, nil)
	f.Paste("a\r\nb\x1b[31m\tc\n")
	if got := f.Values()["cmd"].Text; got != "a\nb[31m c\n" {
		t.Fatalf("pasted %q", got)
	}
	if err := f.SetValue("cmd", FormValue{Text: "one\x1btwo\nthree"}); err != nil {
		t.Fatal(err)
	}
	lines, _ := drawForm(t, f, 60, 20)
	if !strings.Contains(strings.Join(lines, "\n"), `one\x1btwo`) {
		t.Fatalf("control character not masked:\n%s", strings.Join(lines, "\n"))
	}
	formKeys(f, "home")
	typeForm(f, "<")
	formKeys(f, "end")
	typeForm(f, ">")
	if got := f.Values()["cmd"].Text; got != "one\x1btwo\n<three>" {
		t.Fatalf("home and end gave %q", got)
	}
}

func TestTagsAddRemoveAndKeepTheTypedRest(t *testing.T) {
	f := areaForm(t, nil)
	f.Focus("tags")
	typeForm(f, "a,")
	typeForm(f, "b")
	formKeys(f, "enter")
	typeForm(f, "a")
	formKeys(f, "enter")
	f.Paste("c\nd, e")
	if got := f.Values()["tags"].Tags; !slices.Equal(got, []string{"a", "b", "c", "d", "e"}) {
		t.Fatalf("tags %q", got)
	}
	formKeys(f, "backspace")
	typeForm(f, "rest")
	if got := f.Values()["tags"].Tags; !slices.Equal(got, []string{"a", "b", "c", "d", "rest"}) || !f.Changed() {
		t.Fatalf("tags %q", got)
	}
	if act, _ := formKeys(f, "ctrl+s"); act != "save" {
		t.Fatalf("save gave %q", act)
	}
	f.MarkSaved()
	if f.Changed() {
		t.Fatal("changed after save")
	}
	typeForm(f, "left")
	formKeys(f, "tab")
	if got := f.fields[1].tags; got[len(got)-1] != "left" || f.fields[1].line.String() != "" {
		t.Fatalf("leaving kept %q", got)
	}
}

func TestTagSuggestionsAndClicks(t *testing.T) {
	for _, width := range []int{80, 20} {
		for _, look := range []FieldLook{FieldsFramed, FieldsFlat} {
			f := areaForm(t, func(s *FormSpec) { s.FieldLook = look })
			if err := f.SetValue("tags", FormValue{Tags: []string{"漢字漢字漢字漢字漢字漢字漢字漢字漢字", "🌱 seedling", "x\ty"}}); err != nil {
				t.Fatal(err)
			}
			f.Focus("tags")
			typeForm(f, "ba")
			lines, ts := drawForm(t, f, width, 40)
			formKeys(f, "down")
			formKeys(f, "tab")
			if got := f.Values()["tags"].Tags; len(got) != 4 || got[3] != "basil" || f.Focused() != "tags" {
				t.Fatalf("suggestion gave %q", got)
			}
			lines, ts = drawForm(t, f, width, 40)
			var signs []Target
			for _, target := range ts {
				if strings.HasPrefix(target.Item, formChipRef) {
					signs = append(signs, target)
				}
			}
			if len(signs) != 4 {
				t.Fatalf("width %d look %d: %d signs:\n%s", width, look, len(signs), strings.Join(lines, "\n"))
			}
			for _, sign := range signs {
				if got := ansi.Cut(lines[sign.Rect.Y], sign.Rect.X, sign.Rect.X+2); got != "×]" {
					t.Fatalf("width %d look %d: sign at %+v is %q:\n%s", width, look, sign.Rect, got, strings.Join(lines, "\n"))
				}
			}
			f.Focus("name")
			f.Click(MouseResult{Handled: true, Item: signs[1].Item, Zone: ZoneForm})
			if got := f.Values()["tags"].Tags; len(got) != 3 || slices.Contains(got, "🌱 seedling") {
				t.Fatalf("click left %q", got)
			}
		}
	}
}

func TestTextAreaClickAndDragPlaceTheCursor(t *testing.T) {
	f := areaForm(t, nil)
	f.Paste("ab漢\nsecond row")
	clicks := &Clicks{}
	var m *MouseMap
	click := func(x, y int) {
		_, ts := drawForm(t, f, 60, 20)
		m = NewMouseMap(ts, true, clicks)
		m.Handle(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	}
	_, ts := drawForm(t, f, 60, 20)
	rows := slices.DeleteFunc(slices.Clone(ts), func(t Target) bool { return !t.row })
	click(rows[1].Rect.X+3, rows[1].Rect.Y)
	if got := f.fields[0].line.cursor; got != 7 {
		t.Fatalf("cursor at %d", got)
	}
	m.Handle(tea.MouseMotionMsg{X: rows[0].Rect.X + 2, Y: rows[0].Rect.Y, Button: tea.MouseLeft})
	if from, to, ok := f.fields[0].line.selection(); !ok || from != 2 || to != 7 {
		t.Fatalf("selection %d %d %v", from, to, ok)
	}
}

func TestGoldenFormArea(t *testing.T) {
	for _, tt := range []struct {
		name, look string
		w, h       int
		flat       bool
	}{
		{"formarea.wide.golden", "noneascii", 72, 20, false},
		{"formarea.wide.dark.golden", "dark", 72, 20, false},
		{"formarea.narrow.golden", "noneascii", 26, 30, false},
		{"formarea.flat.golden", "noneascii", 40, 26, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := areaForm(t, func(s *FormSpec) {
				if tt.flat {
					s.FieldLook = FieldsFlat
				}
				s.Fields[0].Rows = 4
				s.Fields[0].Value = FormValue{Text: "cd /tmp\nfor f in *; do\n  echo 漢字 \"$f\"\ndone\nexit 0"}
				s.Fields[1].Value = FormValue{Tags: []string{"shell", "a very long entry that wraps inside its chip", "x\ty"}}
			})
			f.Focus("tags")
			typeForm(f, "ba")
			out, _ := f.View(looks(t)[tt.look], tt.w, tt.h)
			checkGolden(t, tt.name, out+"\n")
		})
	}
}
