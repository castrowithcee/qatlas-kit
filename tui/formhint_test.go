package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// longHintForm is the sample form whose name field has a hint of several lines.
func longHintForm(t *testing.T) *Form {
	t.Helper()
	f := newSampleForm(t, i18n.English, func(s *FormSpec) { s.Fields[0].Hint = "lead.long" })
	f.Focus("name")
	return f
}

func TestTheHintGivesWayBeforeTheFormAsksForRoom(t *testing.T) {
	const width = 40
	full := longHintForm(t)
	view, _ := full.View(Styles{}, width, 40)
	if !strings.Contains(ansi.Strip(view), "word of it.") {
		t.Fatalf("with room the whole hint stands:\n%s", ansi.Strip(view))
	}
	smallest := 0
	for height := 30; height >= 1; height-- {
		f := longHintForm(t)
		view, targets := f.View(Styles{}, width, height)
		plain := ansi.Strip(view)
		if strings.Contains(plain, "Resize terminal") {
			continue
		}
		smallest = height
		if !strings.Contains(plain, "name") || !strings.Contains(plain, "basil") {
			t.Fatalf("height %d: label or value of the focused field is missing:\n%s", height, plain)
		}
		focused := false
		for _, tg := range targets {
			focused = focused || tg.Item == formFieldRef+"name"
		}
		if !focused {
			t.Fatalf("height %d: the focused field has no target", height)
		}
	}
	if smallest == 0 || smallest > 8 {
		t.Fatalf("a field with a long hint needs %d lines at width %d, want at most 8", smallest, width)
	}

	// Still usable at 40 by 8: typing reaches the field.
	f := longHintForm(t)
	typeForm(f, "x")
	view, _ = f.View(Styles{}, width, 8)
	if plain := ansi.Strip(view); !strings.Contains(plain, "basilx") {
		t.Errorf("at 40x8 the typed text is not shown:\n%s", plain)
	}
}

func TestACutHintEndsInAnEllipsisAndTheProblemStays(t *testing.T) {
	f := longHintForm(t)
	f.SetProblems([]FormProblem{{Field: "name", Cause: "Name taken", NextStep: "Pick another"}})
	full, _ := f.View(Styles{}, 40, 40)
	need := len(strings.Split(strings.TrimRight(ansi.Strip(full), " \n"), "\n"))
	mark := Styles{}.Glyph(GlyphEllipsis)
	cut := false
	for height := need; height >= 1; height-- {
		view, _ := f.View(Styles{}, 40, height)
		plain := ansi.Strip(view)
		if strings.Contains(plain, "Resize terminal") {
			break
		}
		if !strings.Contains(plain, "Name taken") {
			t.Fatalf("height %d: the problem of the field is gone:\n%s", height, plain)
		}
		if !strings.Contains(plain, "word of it.") && strings.Contains(plain, "This sentence") {
			cut = true
			if !strings.Contains(plain, mark) {
				t.Fatalf("height %d: a cut hint has no %q:\n%s", height, mark, plain)
			}
		}
	}
	if !cut {
		t.Fatal("no height shows the hint cut")
	}
}
