package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// longChoiceForm is a form whose choice field has n values, after a text field so the choice does not stand on
// the first line.
func longChoiceForm(t *testing.T, n int) *Form {
	t.Helper()
	return newSampleForm(t, i18n.English, func(s *FormSpec) {
		choices := make([]Choice, n)
		for j := range choices {
			choices[j] = Choice{ID: ChoiceID(fmt.Sprintf("v%02d", j)), Text: fmt.Sprintf("value %02d", j)}
		}
		s.Sections = s.Sections[:1]
		s.Fields = []FormField{s.Fields[0], {ID: "kind", Section: "general", Kind: FieldChoice, Label: "f.kind", Choices: choices}}
	})
}

// checkOpenList says what is wrong with the open list of f drawn in width by height: the marked value must
// stand on the screen, and every value target must lie on the line that shows its value.
func checkOpenList(f *Form, width, height int) string {
	view, targets := f.View(Styles{}, width, height)
	lines := strings.Split(ansi.Strip(view), "\n")
	field := f.fields[f.focus]
	drawn, marked := false, false
	for _, tg := range targets {
		if tg.Item == formFieldRef+"kind" {
			drawn = true
		}
		id, ok := strings.CutPrefix(tg.Item, formOptionRef+"kind\x00")
		if !ok {
			continue
		}
		if tg.Rect.Y < 0 || tg.Rect.Y >= len(lines) {
			return fmt.Sprintf("target of %s at line %d off the screen", id, tg.Rect.Y)
		}
		want := "value " + strings.TrimPrefix(id, "v")
		if got := ansi.Cut(lines[tg.Rect.Y], tg.Rect.X, tg.Rect.X+tg.Rect.Width); !strings.Contains(got, want) {
			return fmt.Sprintf("target of %s shows %q", id, got)
		}
		if id == string(field.Choices[f.pick].ID) {
			marked = true
		}
	}
	if drawn && !marked {
		return fmt.Sprintf("the marked value %d has no target on the screen", f.pick)
	}
	return ""
}

func TestOpenValueListKeepsTheMarkInView(t *testing.T) {
	for _, width := range []int{40, 100} {
		for height := 1; height <= 30; height++ {
			f := longChoiceForm(t, 60)
			f.Focus("kind")
			formKeys(f, "enter")
			for step := range 60 {
				if msg := checkOpenList(f, width, height); msg != "" {
					t.Fatalf("%dx%d, down %d: %s", width, height, step, msg)
				}
				formKeys(f, "down")
			}
			for step := range 60 {
				if msg := checkOpenList(f, width, height); msg != "" {
					t.Fatalf("%dx%d, up %d: %s", width, height, step, msg)
				}
				formKeys(f, "up")
			}
			for _, notches := range []int{7, 30, -3, -60, 60} {
				f.Wheel(notches)
				if msg := checkOpenList(f, width, height); msg != "" && !strings.HasPrefix(msg, "the marked value") { // the wheel leaves the mark
					t.Fatalf("%dx%d, wheel %d: %s", width, height, notches, msg)
				}
			}
		}
	}
}

func TestOpenValueListClickChoosesTheShownValue(t *testing.T) {
	for _, height := range []int{6, 10, 24} {
		for start := range 60 {
			f := longChoiceForm(t, 60)
			f.Focus("kind")
			formKeys(f, "enter")
			for range start {
				formKeys(f, "down")
			}
			view, targets := f.View(Styles{}, 80, height)
			lines := strings.Split(ansi.Strip(view), "\n")
			clicked := 0
			for _, tg := range targets {
				if !strings.HasPrefix(tg.Item, formOptionRef) {
					continue
				}
				_, shown, _ := strings.Cut(lines[tg.Rect.Y], "value ")
				shown = "v" + shown[:2]
				g := longChoiceForm(t, 60)
				g.Focus("kind")
				formKeys(g, "enter")
				for range start {
					formKeys(g, "down")
				}
				_, gt := g.View(Styles{}, 80, height)
				g.Click(clickTargets(gt, tg.Rect.X+1, tg.Rect.Y))
				if got := g.Values()["kind"].Choice; string(got) != shown {
					t.Fatalf("height %d, mark %d: a click on %s chose %s", height, start, shown, got)
				}
				clicked++
			}
			if clicked == 0 || clicked == 60 {
				t.Fatalf("height %d, mark %d: %d values have a target", height, start, clicked)
			}
		}
	}
}

func TestOpenValueListHasAScrollBarForLeftOutValues(t *testing.T) {
	f := longChoiceForm(t, 60)
	f.Focus("kind")
	formKeys(f, "enter")
	for range 30 {
		formKeys(f, "down")
	}
	view, targets := f.View(Styles{}, 80, 24)
	plain := ansi.Strip(view)
	if b := barIn(t, targets); b.at == 0 || b.at == b.last() {
		t.Errorf("a list cut at both ends, and the bar says %+v:\n%s", b, plain)
	}
	if strings.Contains(plain, "value 01") || strings.Contains(plain, "value 59") {
		t.Errorf("values far from the mark stand on the screen:\n%s", plain)
	}
	short := longChoiceForm(t, 3)
	short.Focus("kind")
	formKeys(short, "enter")
	if view, targets = short.View(Styles{}, 80, 24); hasBar(targets) {
		t.Errorf("a list that fits has a scroll bar:\n%s", ansi.Strip(view))
	}
}
