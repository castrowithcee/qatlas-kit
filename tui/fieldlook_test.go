package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// allKindsForm is a form with every field kind, one changed value, a problem and a warning.
func allKindsForm(t *testing.T, edit func(*FormSpec)) *Form {
	t.Helper()
	f := newSampleForm(t, i18n.English, func(s *FormSpec) {
		s.Sections = s.Sections[:1]
		s.Fields = []FormField{
			{ID: "name", Kind: FieldText, Label: "f.name", Value: FormValue{Text: "basil"}},
			{ID: "kind", Kind: FieldChoice, Label: "f.kind", Choices: []Choice{{ID: "herb", Label: "c.herb"}, {ID: "tree", Label: "c.tree"}}},
			{ID: "water", Kind: FieldMultiple, Label: "f.water", Choices: []Choice{{ID: "mon", Label: "c.mon"}, {ID: "wed", Label: "c.wed"}}},
			{ID: "token", Kind: FieldMasked, Label: "f.token", Stored: true},
			{ID: "block", Kind: FieldMaskedBlock, Label: "f.soil"},
			{ID: "key", Kind: FieldKey, Label: "f.key"},
			{ID: "notes", Kind: FieldList, Label: "f.notes", Value: FormValue{Text: "2 notes"}},
			{ID: "origin", Kind: FieldReadOnly, Label: "f.origin", Value: FormValue{Text: "greenhouse"}},
			{ID: "day", Kind: FieldDate, Label: "f.soil", Date: DateField{Now: func() time.Time { return time.Date(2031, 5, 6, 0, 0, 0, 0, time.UTC) }}},
			{ID: "path", Kind: FieldPath, Label: "f.origin"},
		}
		for i := range s.Fields {
			s.Fields[i].Section = "general"
		}
		if edit != nil {
			edit(s)
		}
	})
	if f.apply == nil {
		if err := f.SetValue("kind", FormValue{Choice: "tree"}); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

// ruleLine reports whether line holds the line of a field, heavy for a focused one.
func ruleLine(st Styles, line string, focused bool) bool {
	c := "─"
	switch {
	case focused && st.Charset() == CharsetUnicode:
		c = "━"
	case focused:
		c = "="
	case st.Charset() != CharsetUnicode:
		c = "-"
	}
	return strings.Contains(ansi.Strip(line), strings.Repeat(c, minFlatValue))
}

// Every field kind of a form stands on a line, the focused one on another character, without frame or
// marker, at every colour depth, wide and narrow, with problem and warning.
func TestFlatFormDrawsEveryFieldKindOnALine(t *testing.T) {
	for look, st := range looks(t) {
		for _, width := range []int{80, 32} {
			f := allKindsForm(t, nil)
			f.SetProblems([]FormProblem{{Field: "name", Cause: "taken"}})
			f.SetWarnings([]FormWarning{{Field: "name", Text: "careful"}})
			for n := range f.fields {
				if f.fields[n].Kind == FieldReadOnly {
					continue
				}
				f.focus = n
				view, targets := f.View(st, width, 60)
				lines := strings.Split(view, "\n")
				plain := ansi.Strip(view)
				for _, l := range lines {
					if ansi.StringWidth(l) != width {
						t.Fatalf("%s %d: line of %d cells %q", look, width, ansi.StringWidth(l), l)
					}
					if p := ansi.Strip(l); strings.HasPrefix(p, "> ") || strings.HasPrefix(p, " > ") || strings.ContainsAny(p, "╭╮╰╯│║") || strings.Contains(p, "+-") {
						t.Errorf("%s %d: frame or marker in %q", look, width, p)
					}
				}
				for _, want := range []string{"[!] taken", "careful"} {
					if !strings.Contains(plain, want) {
						t.Errorf("%s %d: %q is missing in\n%s", look, width, want, plain)
					}
				}
				heavy := 0
				for _, l := range lines {
					if ruleLine(st, l, true) {
						heavy++
					}
				}
				if heavy != 1 {
					t.Errorf("%s %d focus %s: %d focused lines\n%s", look, width, f.fields[n].ID, heavy, plain)
				}
				// The target of a field reaches from its value down to its line, and beyond to its problems.
				i := slices.IndexFunc(targets, func(t Target) bool { return t.Item == formFieldRef+string(f.fields[n].ID) })
				if i < 0 {
					t.Fatalf("%s %d: field %s has no target", look, width, f.fields[n].ID)
				}
				r := targets[i].Rect
				if !slices.ContainsFunc(lines[r.Y:r.Y+r.Height], func(l string) bool { return ruleLine(st, l, true) }) {
					t.Errorf("%s %d: the target of %s misses its line", look, width, f.fields[n].ID)
				}
			}
			view, _ := f.View(st, width, 60)
			if !strings.Contains(ansi.Strip(view), st.Glyph(GlyphStatus)) {
				t.Errorf("%s %d: the mark of the unsaved value is missing", look, width)
			}
		}
	}
}

func TestFlatFormTicksAndValueListFollowTheDrawing(t *testing.T) {
	st := looks(t)["mono"]
	f := allKindsForm(t, nil)
	view, targets := f.View(st, 60, 60)
	lines := strings.Split(ansi.Strip(view), "\n")
	for _, tg := range targets {
		if !strings.HasPrefix(tg.Item, formTickRef) {
			continue
		}
		if got := ansi.Cut(lines[tg.Rect.Y], tg.Rect.X, tg.Rect.X+tg.Rect.Width); !strings.Contains(got, "[ ]") {
			t.Errorf("tick target %q covers %q", tg.Item, got)
		}
	}
	f.focus = 1
	formKeys(f, "enter")
	view, targets = f.View(st, 60, 60)
	lines = strings.Split(ansi.Strip(view), "\n")
	row := slices.IndexFunc(lines, func(l string) bool { return ruleLine(st, l, true) })
	for _, tg := range targets {
		if strings.HasPrefix(tg.Item, formOptionRef) && tg.Rect.Y <= row {
			t.Errorf("the list of values covers the field: %d, line at %d", tg.Rect.Y, row)
		}
	}
}

func TestFlatSettingsFormSetsLabelLeftAndValueRight(t *testing.T) {
	for look, st := range looks(t) {
		for _, width := range []int{80, 34} {
			f := allKindsForm(t, func(s *FormSpec) {
				s.Fields = s.Fields[:2]
				s.Keys.Save = ""
				s.Apply = func(FieldID, FormValue) []FormProblem { return nil }
			})
			view, _ := f.View(st, width, 30)
			lines := strings.Split(ansi.Strip(view), "\n")
			at := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "name") })
			if at < 0 {
				t.Fatalf("%s %d: no label at the left\n%s", look, width, ansi.Strip(view))
			}
			// The value ends at the right edge, and a blank row parts it from the next field.
			if strings.Index(lines[at], "basil") < width/4 {
				t.Errorf("%s %d: value not at the right in %q", look, width, lines[at])
			}
			if strings.TrimSpace(lines[at+1]) != "" || !strings.HasPrefix(lines[at+2], "kind") {
				t.Errorf("%s %d: %q and %q follow", look, width, lines[at+1], lines[at+2])
			}
		}
	}
}

// Between the lines of two fields of a form stands a label, without Apply above the surface.
func TestFlatFormSetsTheLabelAboveTheField(t *testing.T) {
	st := looks(t)["noneascii"]
	f := allKindsForm(t, nil)
	view, targets := f.View(st, 40, 60)
	lines := strings.Split(ansi.Strip(view), "\n")
	for _, tg := range targets {
		if !strings.HasPrefix(tg.Item, formFieldRef) {
			continue
		}
		i := slices.IndexFunc(f.fields, func(fd formField) bool { return formFieldRef+string(fd.ID) == tg.Item })
		label := f.label(i)
		// The label row, then the surface, then the line over the whole width of the form.
		below := lines[tg.Rect.Y : tg.Rect.Y+tg.Rect.Height]
		if !strings.Contains(below[0], label) || !slices.ContainsFunc(below[1:], func(l string) bool {
			return strings.HasPrefix(l, strings.Repeat("-", 39)) || strings.HasPrefix(l, strings.Repeat("=", 39))
		}) {
			t.Errorf("%s: the target starts at %q", tg.Item, lines[tg.Rect.Y])
		}
	}
}

// A compact form has neither lines nor surfaces under the labels: the marker shows the focus.
func TestACompactFormStaysWithoutLines(t *testing.T) {
	for look, st := range looks(t) {
		view, _ := allKindsForm(t, func(s *FormSpec) { s.Compact = true }).View(st, 60, 40)
		if anyRule(st, view) || !strings.Contains(ansi.Strip(view), "> name") {
			t.Errorf("%s:\n%s", look, ansi.Strip(view))
		}
	}
}

// checkFlat checks the size of a view and that it holds a heavy line where focused is set, else a faint one.
func checkFlat(t *testing.T, look string, st Styles, view string, width, height int, focused bool) []string {
	t.Helper()
	lines := strings.Split(view, "\n")
	if height > 0 && len(lines) != height {
		t.Errorf("%s: %d rows, want %d", look, len(lines), height)
	}
	for _, l := range lines {
		if ansi.StringWidth(l) != width {
			t.Errorf("%s: row of %d cells, want %d: %q", look, ansi.StringWidth(l), width, l)
		}
	}
	if !slices.ContainsFunc(lines, func(l string) bool { return ruleLine(st, l, focused) }) {
		t.Errorf("%s: no line, focused %v\n%s", look, focused, ansi.Strip(view))
	}
	return lines
}

// focusShows reports whether view draws the field with label as the focused one: label, value and a heavy line below
// them, before the line of any other field.
func focusShows(st Styles, view, label string) bool {
	lines := strings.Split(ansi.Strip(view), "\n")
	for i, l := range lines {
		if !strings.Contains(l, label) {
			continue
		}
		for _, below := range lines[i+1:] {
			if ruleLine(st, below, true) {
				return true
			}
			if ruleLine(st, below, false) {
				break
			}
		}
	}
	return false
}

// anyRule reports whether a line of view holds the line of a field.
func anyRule(st Styles, view string) bool {
	return slices.ContainsFunc(strings.Split(view, "\n"), func(l string) bool { return ruleLine(st, l, true) || ruleLine(st, l, false) })
}

func twoRows(t *testing.T, look string, targets []Target, match func(Target) bool) {
	t.Helper()
	if i := slices.IndexFunc(targets, match); i < 0 || targets[i].Rect.Height != 2 {
		t.Errorf("%s: no target of two rows", look)
	}
}
