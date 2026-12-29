package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// withStatuses gives the text, masked and read-only fields a status and the text field a long value.
func withStatuses(s *FormSpec) {
	s.Fields[0].Status = FormStatus{Text: "ok", Style: StyleOK}
	s.Fields[2].Status = FormStatus{Text: "fixed", Style: StyleHint}
	s.Fields[4].Status = FormStatus{Text: "set", Style: StyleWarn}
}

func statusForm(t *testing.T, edit func(*FormSpec)) *Form {
	return newSampleForm(t, i18n.English, func(s *FormSpec) {
		withStatuses(s)
		if edit != nil {
			edit(s)
		}
	})
}

// valueRow is the plain line below the one that holds label.
func valueRow(t *testing.T, view, label string) string {
	t.Helper()
	lines := plainLines(view)
	for i, l := range lines[:len(lines)-1] {
		if strings.Contains(l, label) {
			return lines[i+1]
		}
	}
	t.Fatalf("no line with %q:\n%s", label, view)
	return ""
}

func TestFormStatusStandsAtTheRightEndWithAndWithoutFocus(t *testing.T) {
	for _, width := range []int{120, 50} { // with and without the list of sections
		for _, focus := range []FieldID{"name", "kind"} {
			f := statusForm(t, nil)
			f.Focus(focus)
			view, _ := f.View(looks(t)["noneascii"], width, 40)
			for label, status := range map[string]string{"name": "ok", "origin": "fixed"} {
				row := strings.TrimRight(valueRow(t, view, label), " |")
				if !strings.HasSuffix(row, " "+status) {
					t.Errorf("%d cells, focus %s: status %q is not at the end of %q", width, focus, status, row)
				}
			}
			if width == 50 && !strings.HasSuffix(strings.TrimRight(valueRow(t, view, "feeder"), " |"), " set") {
				t.Errorf("the status of a masked field is not at its end:\n%s", view)
			}
			if !strings.Contains(valueRow(t, view, "name"), "basil") {
				t.Errorf("the value is gone beside the status")
			}
		}
	}
}

func TestFormStatusDropsUnderTheValueWhenItIsNarrow(t *testing.T) {
	f := statusForm(t, func(s *FormSpec) {
		s.Fields[0].Status = FormStatus{Text: "unresolved", Style: StyleWarn}
	})
	for _, focus := range []FieldID{"name", "kind"} {
		f.Focus(focus)
		view, _ := f.View(looks(t)["noneascii"], 18, 40)
		lines := plainLines(view)
		for i, l := range lines {
			if strings.Contains(l, "basil") {
				if strings.Contains(l, "unresolved") {
					t.Fatalf("status stays beside a value with no room:\n%s", view)
				}
				next := strings.TrimRight(lines[i+1], " |")
				if !strings.HasSuffix(next, "unresolved") || !strings.Contains(next[:strings.Index(next, "unresolved")], " ") {
					t.Errorf("status is not right-aligned under the value: %q", next)
				}
				return
			}
		}
		t.Fatalf("no value:\n%s", view)
	}
}

func TestFormStatusIsCutOnlyWhereTheColumnIsTooNarrow(t *testing.T) {
	f := statusForm(t, func(s *FormSpec) {
		s.Fields[0].Status = FormStatus{Text: "a status much too long for the column", Style: StyleWarn}
	})
	view, _ := f.View(looks(t)["noneascii"], 14, 40)
	if !strings.Contains(view, looks(t)["noneascii"].Glyph(GlyphEllipsis)) {
		t.Errorf("a status wider than the column is not cut with an ellipsis:\n%s", view)
	}
	if !strings.Contains(view, "basil") {
		t.Errorf("the value was cut:\n%s", view)
	}
}

func TestFormStatusNeverCutsALongValue(t *testing.T) {
	const long = "alpha-bravo-charlie-delta-echo-foxtrot-golf-hotel-india"
	f := statusForm(t, func(s *FormSpec) { s.Fields[0].Value = FormValue{Text: long} })
	f.Focus("kind")
	view, _ := f.View(looks(t)["noneascii"], 50, 40)
	if plain := strings.NewReplacer("|", "", " ", "", "\n", "", "ok", "").Replace(ansi.Strip(view)); !strings.Contains(plain, long) {
		t.Errorf("an unfocused long value is cut:\n%s", view)
	}
	f.Focus("name")
	formKeys(f, "end")
	view, _ = f.View(looks(t)["noneascii"], 50, 40)
	row := valueRow(t, view, "name")
	if !strings.Contains(row, "india") || !strings.Contains(strings.TrimRight(row, " |"), " ok") {
		t.Errorf("the focused value does not scroll to its end beside the status: %q", row)
	}
}

func TestFormStatusOfAMaskedFieldNeverShowsItsText(t *testing.T) {
	const canary = "canary-feed-7f3a"
	for _, width := range []int{120, 50, 30} {
		f := statusForm(t, nil)
		f.Focus("token")
		typeForm(f, canary)
		for _, focus := range []FieldID{"token", "name"} {
			f.Focus(focus)
			view, targets := f.View(looks(t)["dark"], width, 40)
			if strings.Contains(ansi.Strip(view), "canary") {
				t.Fatalf("%d cells, focus %s shows the secret:\n%s", width, focus, view)
			}
			for _, tg := range targets {
				if strings.Contains(tg.Item, "canary") {
					t.Fatalf("a target names the secret: %+v", tg)
				}
			}
		}
	}
}

func TestFormStatusKeepsTargetsOffItself(t *testing.T) {
	f := statusForm(t, nil)
	_, plain := f.View(Styles{}, 120, 40)
	f = statusForm(t, func(s *FormSpec) { s.Fields[0].Status = FormStatus{} })
	_, without := f.View(Styles{}, 120, 40)
	if len(plain) != len(without) {
		t.Fatalf("a status adds or drops targets: %d against %d", len(plain), len(without))
	}
}

func TestSetStatusChangesTheStatusOnly(t *testing.T) {
	f := newSampleForm(t, i18n.English, nil)
	f.SetProblems([]FormProblem{{Field: "name", Cause: "too short"}})
	f.Focus("kind")
	before := f.Values()
	changed := f.Changed()
	if err := f.SetStatus("name", FormStatus{Text: "ok", Style: StyleOK}); err != nil {
		t.Fatal(err)
	}
	if f.Focused() != "kind" || f.Changed() != changed || len(f.problems["name"]) != 1 {
		t.Errorf("focus %q, changed %v, problems %v", f.Focused(), f.Changed(), f.problems)
	}
	for id, v := range f.Values() {
		if !v.equal(before[id]) {
			t.Errorf("value of %s changed to %+v", id, v)
		}
	}
	view, _ := f.View(looks(t)["noneascii"], 120, 40)
	if !strings.HasSuffix(strings.TrimRight(valueRow(t, view, "name"), " |"), " ok") {
		t.Errorf("status not drawn:\n%s", view)
	}
	if err := f.SetStatus("name", FormStatus{}); err != nil {
		t.Fatal(err)
	}
	again, _ := f.View(looks(t)["noneascii"], 120, 40)
	plain, _ := newSampleFormWithProblem(t).View(looks(t)["noneascii"], 120, 40)
	if again != plain {
		t.Errorf("an emptied status leaves a trace:\n%s\n%s", again, plain)
	}
}

func newSampleFormWithProblem(t *testing.T) *Form {
	f := newSampleForm(t, i18n.English, nil)
	f.SetProblems([]FormProblem{{Field: "name", Cause: "too short"}})
	f.Focus("kind")
	return f
}

func TestStatusRulesOfNewFormAndSetStatus(t *testing.T) {
	bad := map[string]struct {
		field  int
		status FormStatus
	}{
		"choice":  {1, FormStatus{Text: "ok"}},
		"list":    {5, FormStatus{Text: "ok"}},
		"style":   {0, FormStatus{Text: "ok", Style: StyleTitle}},
		"control": {0, FormStatus{Text: "ok\x1b[31m"}},
		"newline": {0, FormStatus{Text: "a\nb"}},
	}
	for name, c := range bad {
		keys := sampleKeymap(t, CharsetUnicode)
		spec := sampleFormSpec()
		spec.Fields[c.field].Status = c.status
		if _, err := NewForm(spec, keys, newTranslator(t, i18n.English, formCatalogs(), keys)); err == nil {
			t.Errorf("NewForm takes a %s status", name)
		}
		f := newSampleForm(t, i18n.English, nil)
		if err := f.SetStatus(spec.Fields[c.field].ID, c.status); err == nil {
			t.Errorf("SetStatus takes a %s status", name)
		}
	}
	f := newSampleForm(t, i18n.English, nil)
	if err := f.SetStatus("nothing", FormStatus{}); err == nil {
		t.Error("SetStatus takes an unknown field")
	}
}

func TestGoldenFormStatus(t *testing.T) {
	for _, tt := range []struct {
		name, look string
		w, h       int
	}{
		{"formstatus.narrow.golden", "noneascii", 28, 24},
		{"formstatus.wide.golden", "noneascii", 120, 20},
		{"formstatus.wide.dark.golden", "dark", 120, 20},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := statusForm(t, func(s *FormSpec) {
				s.Fields[0].Status = FormStatus{Text: "unresolved", Style: StyleWarn}
			})
			f.Focus("name")
			out, _ := f.View(looks(t)[tt.look], tt.w, tt.h)
			checkGolden(t, tt.name, out+"\n")
		})
	}
}
