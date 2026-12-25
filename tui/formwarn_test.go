package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// warnView draws f in ASCII without colour, where a warning leads with "!" and a problem with "[!]".
func warnView(t *testing.T, f *Form, width int) string {
	t.Helper()
	view, _ := f.View(looks(t)["noneascii"], width, 40)
	return view
}

func TestWarningsStandUnderTheirFieldAtAnyFocus(t *testing.T) {
	f := newSampleForm(t, i18n.English, nil)
	f.SetWarnings([]FormWarning{
		{Field: "name", Text: "the name has a placeholder"},
		{Field: "name", Text: "second warning"},
		{Field: "origin", Text: "read-only warning"},
		{Text: "stale targets"},
		{Field: "nowhere", Text: "unknown field"},
	})
	for _, focus := range []FieldID{"name", "kind"} {
		f.Focus(focus)
		view := warnView(t, f, 70)
		lines := strings.Split(view, "\n")
		if !strings.HasPrefix(lines[0], "! stale targets") || !strings.HasPrefix(lines[1], "! unknown field") {
			t.Errorf("focus %s: warnings without a field do not stand above the form:\n%s", focus, view)
		}
		for i, l := range lines {
			if strings.Contains(l, "! the name has a placeholder") && !strings.Contains(lines[i+1], "! second warning") {
				t.Errorf("warnings of one field do not stand one under the other:\n%s", view)
			}
		}
		if !strings.Contains(view, "! read-only warning") || strings.Contains(view, "[!]") {
			t.Errorf("focus %s: a warning is missing or reads as a problem:\n%s", focus, view)
		}
	}
	f.Focus("name")
	f.SetProblems([]FormProblem{{Field: "name", Cause: "taken", NextStep: "choose another"}})
	view := warnView(t, f, 70)
	hint, prob, warn := strings.Index(view, "A short name"), strings.Index(view, "[!] taken"), strings.Index(view, "! the name has")
	if hint < 0 || hint > prob || prob > warn {
		t.Errorf("hint, problem and warning do not follow one another:\n%s", view)
	}
}

func TestWarningsUseTheGlyphAndWrap(t *testing.T) {
	f := newSampleForm(t, i18n.English, nil)
	f.SetWarnings([]FormWarning{{Field: "name", Text: "a very long warning that has to wrap onto several lines"}})
	view, _ := f.View(looks(t)["mono"], 30, 30)
	if view = ansi.Strip(view); !strings.Contains(view, "⚠ a very") || !strings.Contains(view, "lines") {
		t.Errorf("glyph or wrapping missing:\n%s", view)
	}
}

func TestWarningsStayAndTouchNothing(t *testing.T) {
	f := newSampleForm(t, i18n.English, nil)
	f.Focus("kind")
	f.SetWarnings([]FormWarning{{Field: "name", Text: "keep me"}})
	if f.Focused() != "kind" || f.Changed() {
		t.Fatalf("a warning moved the focus to %s or changed the form", f.Focused())
	}
	f.Focus("name")
	typeForm(f, "x")
	f.SetProblems([]FormProblem{{Field: "kind", Cause: "bad"}})
	f.Focus("name")
	if view := warnView(t, f, 70); !strings.Contains(view, "! keep me") {
		t.Errorf("the warning went after a change or SetProblems:\n%s", view)
	}
	if act, _ := f.Update(press("ctrl+s")); act != sampleFormKeys.Save {
		t.Errorf("a warning changed the save action: %q", act)
	}
	f.SetWarnings(nil)
	if view := warnView(t, f, 70); strings.Contains(view, "keep me") {
		t.Errorf("SetWarnings(nil) leaves a warning:\n%s", view)
	}
}

func TestWarningKeepsASectionOpenAndMarksIt(t *testing.T) {
	f := newSampleForm(t, i18n.English, nil)
	f.SetWarnings([]FormWarning{{Field: "soil", Text: "check the soil"}})
	if f.Focused() == "soil" {
		t.Error("a warning took the focus")
	}
	view := warnView(t, f, 70)
	if strings.Contains(view, "(closed)") || !strings.Contains(view, "Extra !") || !strings.Contains(view, "! check the soil") {
		t.Errorf("the section with a warning is closed or unmarked:\n%s", view)
	}
	f.SetProblems([]FormProblem{{Field: "soil", Cause: "bad"}})
	if view := warnView(t, f, 70); !strings.Contains(view, "Extra [!]") || strings.Contains(view, "Extra !") {
		t.Errorf("the problem mark does not go before the warning mark:\n%s", view)
	}
}

func TestWarningNeverShowsATypedSecret(t *testing.T) {
	f := newSampleForm(t, i18n.English, nil)
	f.Focus("token")
	typeForm(f, "sk-invented-123")
	f.SetWarnings([]FormWarning{{Field: "name", Text: "token sk-invented-123 is unbound"}, {Text: "also sk-invented-123"}})
	if view := warnView(t, f, 70); strings.Contains(view, "sk-invented-123") || !strings.Contains(view, "unbound") {
		t.Errorf("a secret shows in a warning:\n%s", view)
	}
}

func TestWarningLinesCountForTheHeight(t *testing.T) {
	st := looks(t)["noneascii"]
	f := newSampleForm(t, i18n.English, nil)
	plain := f.fieldRows(st, 70)
	f.Focus("name")
	before := f.sizeHint(10, 10, st)
	f.SetWarnings([]FormWarning{{Field: "name", Text: "one"}, {Field: "name", Text: "two"}})
	if got := f.fieldRows(st, 70); got != plain+2 {
		t.Errorf("rows %d, want %d", got, plain+2)
	}
	if hint := f.sizeHint(10, 10, st); hint == before {
		t.Errorf("the size hint does not count the warnings:\n%s", hint)
	}
}

func TestGoldenFormWarnings(t *testing.T) {
	for _, name := range []string{"noneascii", "dark"} {
		t.Run(name, func(t *testing.T) {
			f := newSampleForm(t, i18n.English, nil)
			f.SetWarnings([]FormWarning{
				{Text: "the plant file is older than the garden"},
				{Field: "name", Text: "the name still holds a placeholder"},
				{Field: "origin", Text: "the nursery is unknown"},
				{Field: "soil", Text: "no soil is set"},
			})
			out, _ := f.View(looks(t)[name], 100, 30)
			checkGolden(t, "formwarn."+name+".golden", out+"\n")
		})
	}
}
