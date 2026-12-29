package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// settingsForm is a form of settings in two sections with a field of every shape, each with a hint of its own.
func settingsForm(t *testing.T, edit func(*FormSpec)) *Form {
	t.Helper()
	f := newSampleForm(t, i18n.English, func(s *FormSpec) {
		s.FieldLook, s.Keys.Save, s.Apply = FieldsFlat, "", (&applied{}).apply
		s.Sections = []FormSection{{ID: "general", Title: "sec.general"}, {ID: "care", Title: "sec.care", Lead: "lead.care"}}
		s.Fields = []FormField{
			{ID: "name", Section: "general", Kind: FieldText, Label: "f.name", Value: FormValue{Text: "basil"}, Hint: "h.name"},
			{ID: "kind", Section: "general", Kind: FieldChoice, Label: "f.kind", Choices: []Choice{{ID: "herb", Label: "c.herb"}, {ID: "tree", Label: "c.tree"}}, Hint: "lead.long"},
			{ID: "origin", Section: "general", Kind: FieldReadOnly, Label: "f.origin", Value: FormValue{Text: "greenhouse"}, Hint: "h.origin"},
			{ID: "water", Section: "general", Kind: FieldMultiple, Label: "f.water", Choices: []Choice{{ID: "mon", Label: "c.mon"}, {ID: "wed", Label: "c.wed"}, {ID: "fri", Label: "c.fri"}}, Hint: "h.name"},
			{ID: "token", Section: "general", Kind: FieldMasked, Label: "f.token", Stored: true, Hint: "h.name"},
			{ID: "key", Section: "care", Kind: FieldKey, Label: "f.key", Value: FormValue{Text: "f6"}, Hint: "h.name"},
			{ID: "soil", Section: "care", Kind: FieldText, Label: "f.soil", Value: FormValue{Text: "loam"}, Hint: "lead.long"},
		}
		if edit != nil {
			edit(s)
		}
	})
	return f
}

func flatLines(view string) []string { return strings.Split(ansi.Strip(view), "\n") }

// inOneLine is view as one line of words, so a wrapped text is found whole.
func inOneLine(lines []string) string {
	return strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
}

// Every field of settings shows its hint whole without the focus, a blank row and no line parts two of them, all values
// start in one column in every section, and nothing but the vertical line beside the sections stands around them.
func TestSettingsShowEveryHintWithoutLines(t *testing.T) {
	for look, st := range looks(t) {
		for _, width := range []int{45, 80, 100, 200} {
			column := map[int]bool{}
			f := settingsForm(t, nil)
			for _, focus := range []FieldID{"kind", "soil"} {
				f.Focus(focus)
				view, _ := f.View(st, width, 60)
				lines := flatLines(view)
				for _, l := range lines {
					if ansi.StringWidth(l) != width {
						t.Fatalf("%s %d: line of %d cells %q", look, width, ansi.StringWidth(l), l)
					}
					if strings.TrimSpace(ansi.Cut(l, 100, width)) != "" {
						t.Errorf("%s %d: drawn beyond column 100: %q", look, width, l)
					}
					if strings.ContainsAny(l, "╭╮╰╯═─━") || strings.Contains(l, "--") || strings.Contains(l, "==") || strings.Contains(l, "1 General") {
						t.Errorf("%s %d: frame, line or number in %q", look, width, l)
					}
				}
				body := lines
				if width >= 100 {
					body = nil
					for _, l := range lines {
						body = append(body, ansi.Cut(l, flatListWidth+3, 100))
					}
				}
				for i := range f.fields {
					field := &f.fields[i]
					if width >= 100 && field.Section != f.shownSection() {
						continue
					}
					at := slices.IndexFunc(body, func(l string) bool { return strings.HasPrefix(l, f.label(i)+" ") })
					if at < 0 {
						t.Fatalf("%s %d: no %s\n%s", look, width, field.ID, strings.Join(lines, "\n"))
					}
					end := at
					for end < len(body) && strings.TrimSpace(body[end]) != "" {
						end++
					}
					if hint := f.text.Lookup(field.Hint); !strings.HasSuffix(inOneLine(body[at:end]), hint) {
						t.Errorf("%s %d: %s ends without its hint: %q", look, width, field.ID, inOneLine(body[at:end]))
					}
					if at > 0 && strings.TrimSpace(body[at-1]) != "" {
						t.Errorf("%s %d: no blank row above %s", look, width, field.ID)
					}
					if field.Kind != FieldMultiple { // its first box starts behind a cell for the cursor
						column[ansi.StringWidth(body[at])-ansi.StringWidth(strings.TrimLeft(strings.TrimPrefix(body[at], f.label(i)), " >▌"))] = true
					}
				}
				mark := st.SelectionMark()
				if at := slices.IndexFunc(body, func(l string) bool { return strings.HasPrefix(l, f.label(f.focus)+" ") }); !strings.Contains(body[at], mark+" ") {
					t.Errorf("%s %d: %q does not show the focus", look, width, body[at])
				}
				if width >= 100 {
					for i, s := range f.sections {
						want := "  " + s.name(f.text) + " "
						if s.ID == f.shownSection() {
							want = mark + want[1:]
						}
						if !strings.HasPrefix(lines[i+2], want) {
							t.Errorf("%s %d: section row %q", look, width, lines[i+2])
						}
					}
				}
			}
			if len(column) != 1 {
				t.Errorf("%s %d: values start in the columns %v", look, width, column)
			}
		}
	}
}

// The name and the row of the value answer, not the hint and nothing beyond the width of the settings.
func TestSettingsTargetsLieOnWhatIsDrawn(t *testing.T) {
	st := looks(t)["mono"]
	for _, width := range []int{45, 80, 100, 200} {
		f := settingsForm(t, nil)
		view, targets := f.View(st, width, 60)
		lines := flatLines(view)
		fields, sections := 0, 0
		for _, tg := range targets {
			if tg.Rect.X+tg.Rect.Width > min(width, 100) {
				t.Errorf("%d: target %q reaches column %d", width, tg.Item, tg.Rect.X+tg.Rect.Width)
			}
			got := ansi.Cut(lines[tg.Rect.Y], tg.Rect.X, tg.Rect.X+tg.Rect.Width)
			if id, ok := strings.CutPrefix(tg.Item, formFieldRef); ok {
				fields++
				i := f.index(FieldID(id))
				rows := inOneLine(lines[tg.Rect.Y : tg.Rect.Y+tg.Rect.Height])
				if !strings.HasPrefix(got, f.label(i)) || strings.Contains(rows, f.text.Lookup(f.fields[i].Hint)[:12]) {
					t.Errorf("%d: the target of %s covers %q", width, id, rows)
				}
			}
			if id, ok := strings.CutPrefix(tg.Item, formSectionRef); ok {
				sections++
				s, _ := f.section(SectionID(id))
				if !strings.Contains(got, s.name(f.text)) || tg.Rect.Height != 1 {
					t.Errorf("%d: the target of section %s covers %q", width, id, got)
				}
			}
			if strings.HasPrefix(tg.Item, formTickRef) && !strings.Contains(got, "[ ]") {
				t.Errorf("%d: tick target covers %q", width, got)
			}
		}
		if want := 6; width < 100 && fields != want || width >= 100 && fields != 4 || sections != 2 {
			t.Errorf("%d: %d fields and %d sections answer", width, fields, sections)
		}
		clickFormItem(f, formSectionRef+"care")
		if view, _ = f.View(st, width, 60); f.Focused() != "key" || !strings.Contains(ansi.Strip(view), "How the plant is kept.") && width >= 100 {
			t.Errorf("%d: a click on the section leads to %s\n%s", width, f.Focused(), ansi.Strip(view))
		}
	}
}

// Keys and wheel bring every field into view with its value, read-only ones included. The keys keep the focus in
// sight, the wheel leaves it where it is and scrolls only the sections that stand on screen.
func TestSettingsScrollToEveryField(t *testing.T) {
	st := looks(t)["noneascii"]
	for _, width := range []int{45, 80, 100, 200} {
		for _, height := range []int{6, 9, 14, 20} {
			for _, wheel := range []bool{false, true} {
				f := settingsForm(t, nil)
				seen := map[FieldID]bool{}
				look := func() {
					view, _ := f.View(st, width, height)
					lines := flatLines(view)
					if len(lines) != height || strings.Contains(inOneLine(lines), "Resize terminal") {
						t.Fatalf("%dx%d: %d rows\n%s", width, height, len(lines), ansi.Strip(view))
					}
					for i := range f.fields {
						if slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, f.label(i)+"  ") }) {
							seen[f.fields[i].ID] = true
						}
					}
					if !f.away && !strings.Contains(inOneLine(lines), f.label(f.focus)) {
						t.Errorf("%dx%d: %s is out of sight\n%s", width, height, f.Focused(), ansi.Strip(view))
					}
				}
				look()
				for range 30 {
					if wheel {
						f.Wheel(1)
					} else {
						formKeys(f, "down")
					}
					look()
				}
				want, focus := len(f.fields), FieldID("soil")
				if wheel {
					focus = "name"
					if f.single {
						want = 0
						for _, field := range f.fields {
							if field.Section == f.fields[f.focus].Section {
								want++
							}
						}
					}
				}
				if len(seen) != want || f.Focused() != focus {
					t.Errorf("%dx%d, wheel %v: seen %v, focus %s", width, height, wheel, seen, f.Focused())
				}
			}
		}
	}
}

// The scroll bar leads from one end to the other, and the blank row below the last field costs no row.
func TestSettingsScrollBarReachesBothEnds(t *testing.T) {
	st := looks(t)["mono"]
	f := settingsForm(t, nil)
	whole := 0
	for h := 60; h > 5; h-- {
		if _, targets := f.View(st, 80, h); slices.ContainsFunc(targets, func(t Target) bool { return t.Item == scrollRef }) {
			whole = h + 1
			break
		}
	}
	view, _ := f.View(st, 80, whole)
	if lines := flatLines(view); strings.TrimSpace(lines[whole-1]) == "" {
		t.Errorf("%d rows end in a blank one\n%s", whole, ansi.Strip(view))
	}
	f.View(st, 80, 12)
	f.scrollTo(f.lastLine)
	if view, _ = f.View(st, 80, 12); !strings.Contains(ansi.Strip(view), "loam") {
		t.Errorf("the end does not show the last field\n%s", ansi.Strip(view))
	}
	f.scrollTo(0)
	if view, _ = f.View(st, 80, 12); !strings.Contains(ansi.Strip(view), "basil") {
		t.Errorf("the start does not show the first field\n%s", ansi.Strip(view))
	}
}

// A read-only text taller than the view is shown part by part without losing a row.
func TestSettingsShowEveryRowOfATallField(t *testing.T) {
	var words []string
	for i := range 40 {
		words = append(words, fmt.Sprintf("word%02d", i))
	}
	f := settingsForm(t, func(s *FormSpec) { s.Fields[2].Value.Text = strings.Join(words, " ") })
	seen := ""
	for range 40 {
		view, _ := f.View(looks(t)["mono"], 80, 8)
		seen += ansi.Strip(view)
		formKeys(f, "down")
	}
	for _, w := range words {
		if !strings.Contains(seen, w) {
			t.Errorf("%s never shows", w)
		}
	}
}

// Notes, problems and warnings stand under their setting once, whatever has the focus, and a note that repeats the
// hint does not double it.
func TestSettingsShowNotesAndProblemsOnce(t *testing.T) {
	f := settingsForm(t, func(s *FormSpec) {
		s.Fields, s.Sections = s.Fields[:2], s.Sections[:1]
		s.Fields[0].Note = "A short name of the plant."
		s.Fields[1].Note = "Chosen by the nursery."
	})
	f.SetWarnings([]FormWarning{{Field: "kind", Text: "careful"}})
	f.SetProblems([]FormProblem{{Field: "name", Cause: "taken"}})
	for _, focus := range []FieldID{"name", "kind"} {
		f.Focus(focus)
		view, _ := f.View(looks(t)["mono"], 80, 60)
		got := inOneLine(flatLines(view))
		for _, want := range []string{"A short name of the plant.", "Chosen by the nursery.", "This sentence is", "[!] taken", "careful"} {
			if n := strings.Count(got, want); n != 1 {
				t.Errorf("focus %s: %q stands %d times\n%s", focus, want, n, ansi.Strip(view))
			}
		}
	}
}

// The list of values has room for the longest value.
func TestSettingsListShowsTheLongestValueWhole(t *testing.T) {
	const long = "a value that needs more than the usual column"
	f := settingsForm(t, func(s *FormSpec) { s.Fields[1].Choices[1] = Choice{ID: "tree", Text: long} })
	f.Focus("kind")
	formKeys(f, "enter")
	view, _ := f.View(looks(t)["mono"], 80, 40)
	if !strings.Contains(ansi.Strip(view), long) {
		t.Errorf("the value is cut\n%s", ansi.Strip(view))
	}
}

// The request for a larger terminal names the size of the terminal, not the width settings keep to.
func TestSettingsAskForRoomWithTheWholeWidth(t *testing.T) {
	view, _ := settingsForm(t, nil).View(looks(t)["mono"], 200, 0)
	if view != "" {
		t.Errorf("no height draws %q", view)
	}
	f := settingsForm(t, nil)
	f.SetProblems([]FormProblem{{Field: "name", Cause: strings.Repeat("taken ", 100)}})
	view, _ = f.View(looks(t)["mono"], 200, 4)
	if got := inOneLine(flatLines(view)); !strings.Contains(got, "200") {
		t.Errorf("the request is %q", got)
	}
}

// A flat form that is saved shows its sections at the left over the whole width, without frame and number, with the
// marks of a change, a problem, a warning and a closed section.
func TestFlatFormListsItsSectionsWithoutBoxes(t *testing.T) {
	for look, st := range looks(t) {
		for _, width := range []int{45, 80, 100, 200} {
			f := newSampleForm(t, i18n.English, func(s *FormSpec) { s.FieldLook = FieldsFlat })
			typeForm(f, "x")
			f.SetWarnings([]FormWarning{{Field: "notes", Text: "careful"}})
			view, targets := f.View(st, width, 60)
			lines := flatLines(view)
			for _, l := range lines {
				if ansi.StringWidth(l) != width || strings.ContainsAny(l, "╭╮╰╯║") || strings.Contains(l, "+-") || strings.Contains(l, "1 General") {
					t.Fatalf("%s %d: %q", look, width, l)
				}
			}
			if width < 100 {
				continue
			}
			if !strings.HasPrefix(lines[0], st.SelectionMark()+" General") || !strings.Contains(ansi.Cut(lines[0], 0, flatListWidth+3), st.Glyph(GlyphStatus)) {
				t.Errorf("%s %d: current section %q", look, width, lines[0])
			}
			if !strings.HasPrefix(lines[1], "  Care "+st.Glyph(GlyphWarning)) || !strings.HasPrefix(lines[2], "  Extra (") {
				t.Errorf("%s %d: sections %q and %q", look, width, lines[1], lines[2])
			}
			rule := "│"
			if st.Charset() != CharsetUnicode {
				rule = "|"
			}
			at := slices.IndexFunc(targets, func(t Target) bool { return strings.HasPrefix(t.Item, formSectionRef) })
			if c := ansi.Cut(lines[4], targets[at].Rect.Width+1, targets[at].Rect.Width+2); c != rule {
				t.Errorf("%s %d: %q parts sections and fields", look, width, c)
			}
			f.SetFocused(false)
			view, _ = f.View(st, width, 60)
			if lines = flatLines(view); !strings.HasPrefix(lines[0], st.SelectionMark()+" General") {
				t.Errorf("%s %d: without the focus the section shown is %q", look, width, lines[0])
			}
			f.SetProblems([]FormProblem{{Field: "token", Cause: "taken"}})
			view, _ = f.View(st, width, 60)
			if lines = flatLines(view); !strings.HasPrefix(lines[1], st.SelectionMark()+" Care [!]") || !strings.Contains(inOneLine(lines), "How the plant is kept.") {
				t.Errorf("%s %d: %q", look, width, lines[1])
			}
		}
	}
}

// The focused value keeps its cursor over the line in its row.
func TestSettingsFocusKeepsTheCursor(t *testing.T) {
	st := looks(t)["dark"]
	f := settingsForm(t, nil)
	view, _ := f.View(st, 80, 40)
	row := strings.Split(view, "\n")[slices.IndexFunc(flatLines(view), func(l string) bool { return strings.HasPrefix(l, "name") })]
	field := f.fields[0].line
	cursor := openingOf(st.Style(StyleActiveRow))
	if plain := field.view(20, st, true, ""); !strings.Contains(plain, cursor) || !strings.Contains(row, cursor) || !strings.Contains(row, "\x1b[4m") {
		t.Errorf("cursor %q or line missing in %q", cursor, row)
	}
}
