package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// closeSignTargets are the targets that cover the close sign of a drawn frame.
func closeSignTargets(view string, targets []Target) []Target {
	rows := strings.Split(ansi.Strip(view), "\n")
	var out []Target
	for _, t := range targets {
		if t.Rect.Y < len(rows) && t.Rect.Width == closeSignWidth && cellsAt(rows[t.Rect.Y], t.Rect.X, t.Rect.Width) == " x " {
			out = append(out, t)
		}
	}
	return out
}

// In every kind of window the close sign does what the back key does.
func TestTheCloseSignActsAsTheBackKey(t *testing.T) {
	for _, k := range windowKinds() {
		t.Run(k.name, func(t *testing.T) {
			byKey, byClick := newWindowApp(t, 100, 30), newWindowApp(t, 100, 30)
			k.open(byKey)
			k.open(byClick)
			byKey.draw()
			byClick.draw()
			signs := closeSignTargets(byClick.view, byClick.mouse.targets)
			// The question has no answer on esc and so no sign, the context of a menu has no head.
			if k.name == "question" {
				if len(signs) != 0 {
					t.Fatalf("a sign without a back key:\n%s", byClick.view)
				}
				return
			}
			if len(signs) != 1 {
				t.Fatalf("%d close signs in\n%s", len(signs), byClick.view)
			}
			byKey.press("esc")
			byClick.send(click(signs[0].Rect.X+1, signs[0].Rect.Y))
			if !slices.Equal(byKey.log, byClick.log) || byKey.stack.Active() != byClick.stack.Active() {
				t.Errorf("sign: log %v open %v, esc: log %v open %v", byClick.log, byClick.stack.Active(), byKey.log, byKey.stack.Active())
			}
		})
	}
}

func TestTheCloseSignNeverConfirmsADestructiveQuestion(t *testing.T) {
	d := newSampleDialog(t, deleteSpec(), i18n.English)
	view, targets, ok := d.Overlay(looks(t)["noneascii"], sampleScreen(100, 30), 100, 30, Rect{Width: 100, Height: 30})
	signs := closeSignTargets(view, targets)
	if !ok || len(signs) != 1 {
		t.Fatalf("ok %v, %d signs:\n%s", ok, len(signs), view)
	}
	if got, _ := d.Click(MouseResult{Handled: true, Action: signs[0].Action}); got != "back" {
		t.Errorf("the sign gave %q", got)
	}
}

// The main answer stands last, at the bottom right, also where the buttons wrap; a button names no key.
func TestTheAnswersStandBottomRightWithTheMainOneLast(t *testing.T) {
	spec := DialogSpec{Title: "d.delete", Question: "Leave?", Consequence: "Changes are lost.",
		Answers: []Answer{{Action: "yes", Label: "a.reset"}, {Action: "back", Label: "a.cancel"}, {Action: "no", Label: "a.no"}},
		Danger:  "yes"}
	d := newSampleDialog(t, spec, i18n.English)
	st := looks(t)["noneascii"]
	for _, width := range []int{60, 24, 12} {
		rows, targets := d.buttons(width, st)
		var order []ActionID
		for _, tg := range targets {
			order = append(order, tg.Action)
		}
		if !slices.Equal(order, []ActionID{"no", "back", "yes"}) {
			t.Errorf("width %d: order %v", width, order)
		}
		last := rows[len(rows)-1]
		if !strings.HasSuffix(last, "[!Reset ]") && width >= 12 || ansi.StringWidth(last) > width {
			t.Errorf("width %d: last row %q", width, last)
		}
	}
}

func TestTheCloseSignClosesHelpOverviewAndInbox(t *testing.T) {
	for name, open := range map[string]func(a *windowApp){
		"help":     func(a *windowApp) { a.press("f9") },
		"overview": func(a *windowApp) { a.press("f4") },
		"inbox":    func(a *windowApp) { openInbox(t, a, sampleInbox(t)) },
	} {
		a := newWindowApp(t, 100, 30)
		a.stack.Open(a.newDialog(nil), a.answer("question"))
		a.draw()
		under := a.part()
		open(a)
		signs := closeSignTargets(a.view, a.mouse.targets)
		if a.part() == under || len(signs) != 1 {
			t.Fatalf("%s: %d close signs in\n%s", name, len(signs), a.view)
		}
		a.send(click(signs[0].Rect.X+1, signs[0].Rect.Y))
		if a.part() != under {
			t.Errorf("%s: the sign left %T open", name, a.part())
		}
	}
}
