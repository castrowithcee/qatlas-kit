package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// wheelForm is a choice field and a tick field above more text fields than twelve rows hold.
func wheelForm(t *testing.T) (*Form, func() (string, []Target)) {
	t.Helper()
	fields := []FormField{
		{ID: "kind", Kind: FieldChoice, Label: "f.kind", Choices: []Choice{{ID: "herb", Label: "c.herb"}, {ID: "tree", Label: "c.tree"}}},
		{ID: "water", Kind: FieldMultiple, Label: "f.water", Choices: []Choice{{ID: "mon", Label: "c.mon"}}},
	}
	for i := range 8 {
		fields = append(fields, FormField{ID: FieldID(fmt.Sprintf("t%d", i)), Kind: FieldText, Label: "f.name", Value: FormValue{Text: fmt.Sprintf("value%d", i)}})
	}
	f := flatForm(t, nil, fields...)
	st := looks(t)["noneascii"]
	draw := func() (string, []Target) {
		view, targets := f.View(st, 60, 12)
		return ansi.Strip(view), targets
	}
	draw()
	return f, draw
}

func TestFormWheelScrollsAndLeavesTheFocus(t *testing.T) {
	f, draw := wheelForm(t)
	first, _ := draw()
	if f.CanWheel(-1) || !f.CanWheel(1) {
		t.Fatal("CanWheel at the start")
	}
	f.Wheel(1)
	if view, _ := draw(); f.seen.top != WheelTextLines || f.Focused() != "kind" || view == first {
		t.Errorf("a notch shows from line %d, focus %s:\n%s", f.seen.top, f.Focused(), view)
	}
	f.Wheel(100)
	if view, _ := draw(); f.CanWheel(1) || !f.CanWheel(-1) || !strings.Contains(view, "value7") || f.Focused() != "kind" {
		t.Errorf("the end, focus %s:\n%s", f.Focused(), view)
	}
	f.Wheel(-100)
	if view, _ := draw(); f.CanWheel(-1) || f.seen.top != 0 || !strings.Contains(view, "herb") {
		t.Errorf("back at the start:\n%s", view)
	}

	fits := flatForm(t, nil, FormField{ID: "a", Kind: FieldText, Label: "f.name"}, FormField{ID: "b", Kind: FieldText, Label: "f.name"})
	before, _ := fits.View(looks(t)["noneascii"], 60, 12)
	fits.Wheel(1)
	if after, _ := fits.View(looks(t)["noneascii"], 60, 12); fits.CanWheel(1) || fits.CanWheel(-1) || after != before || fits.Focused() != "a" {
		t.Error("the wheel moved a form that fits")
	}
}

func TestFormKeysAfterTheWheel(t *testing.T) {
	for name, tt := range map[string]struct {
		focus FieldID
		keys  []string
	}{
		"enter on a choice":   {"kind", []string{"enter"}},
		"space on a tick box": {"water", []string{"space"}},
		"backspace":           {"t0", []string{"backspace"}},
		"delete":              {"t0", []string{"delete"}},
	} {
		f, draw := wheelForm(t)
		f.Focus(tt.focus)
		draw()
		values := fmt.Sprint(f.Values())
		f.Wheel(100)
		draw()
		formKeys(f, tt.keys...)
		if view, _ := draw(); f.Open() || fmt.Sprint(f.Values()) != values || f.Focused() != tt.focus || f.away {
			t.Errorf("%s acted on a field out of sight, open %v:\n%s", name, f.Open(), view)
		}
	}

	for name, key := range map[string]string{"tab": "tab", "down": "down"} {
		f, draw := wheelForm(t)
		f.Wheel(100)
		draw()
		formKeys(f, key)
		if view, _ := draw(); f.Focused() != "water" || f.away || !strings.Contains(view, ">[") {
			t.Errorf("%s leads to %s:\n%s", name, f.Focused(), view)
		}
	}

	f, draw := wheelForm(t)
	f.Focus("t0")
	draw()
	f.Wheel(100)
	draw()
	typeForm(f, "x")
	if view, _ := draw(); f.Values()["t0"].Text != "value0x" || !strings.Contains(view, "value0x") {
		t.Errorf("typed text:\n%s", view)
	}
	f.Wheel(100)
	draw()
	if !f.Paste("y") || f.Values()["t0"].Text != "value0xy" {
		t.Errorf("pasted text gives %q", f.Values()["t0"].Text)
	}
	draw()
	f.Wheel(100)
	draw()
	if act, _ := formKeys(f, "ctrl+s"); act != f.keys.Save {
		t.Errorf("the save key gives %q", act)
	}
}

func TestFormWheeledClickAndBar(t *testing.T) {
	f, draw := wheelForm(t)
	f.scrollTo(f.lastLine)
	if view, _ := draw(); f.Focused() != "kind" || f.CanWheel(1) || !strings.Contains(view, "value7") {
		t.Errorf("the bar, focus %s:\n%s", f.Focused(), view)
	}
	f.scrollTo(0)
	f.Wheel(1)
	_, targets := draw()
	shown := 0
	for _, tg := range targets {
		if id, ok := strings.CutPrefix(tg.Item, formFieldRef); ok {
			shown++
			f.Click(MouseResult{Handled: true, Item: tg.Item})
			if f.Focused() != FieldID(id) {
				t.Errorf("a click on %s leaves the focus on %s", id, f.Focused())
			}
			break
		}
	}
	if shown == 0 {
		t.Error("no field answers a click")
	}
}
