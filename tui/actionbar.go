package tui

import (
	"cmp"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
)

// BarAction is one action FrameSpec.Bar puts first in the action bar, as a button with the text Label.
type BarAction struct {
	Action ActionID
	Label  TextID
}

// barClass orders the buttons at the left of the bar.
type barClass uint8

const (
	barGiven  barClass = iota // an action of FrameSpec.Bar
	barAnswer                 // an answer of an open question
	barHint                   // a hint of the page
	barAlways                 // a hint that stays
)

// barButton is a button of the bar.
type barButton struct {
	action ActionID
	label  string
	class  barClass
	icon   string // before the label, see Styles.actionIcon
}

// cells is the width of the button as drawn.
func (b barButton) cells() int { return lipgloss.Width(b.text()) }

// text is the button: its label with a blank on both sides, and its icon with a blank before the label.
func (b barButton) text() string {
	if b.icon == "" {
		return " " + b.label + " "
	}
	return " " + b.icon + " " + b.label + " "
}

// barEnds are the two actions at the right end of every bar, each with the label the frame gives it.
func barEnds() [2]BarAction {
	return [2]BarAction{{ActionActions, TextKeyActions}, {ActionHelp, TextKeyHelp}}
}

// buttonColors are the colours of a filled button: the quiet fill every one of them stands on and the text on it. ok is
// false where no fill tells a button from the ground, as without colour or in a palette of 16 colours whose surface is
// its ground.
func (s Styles) buttonColors() (fill, text Color, ok bool) {
	p := s.palette
	if s.profile.Colorless() || p.Surface == "" || p.Surface == p.Base || p.Text == "" {
		return "", "", false
	}
	return p.Surface, p.Text, true
}

// onBar reports whether h is a button of the action bar; a move is none, and text without an action stays in the
// footer.
func (h Hint) onBar() bool { return h.Action != "" && h.Kind != HintNavigation }

// barStands reports whether the bar takes its row. The input focus does not count, so the workspace keeps its
// height where a text field or an embedded terminal leaves no key to act.
func (f *frameRun) barStands(spec FrameSpec) bool {
	ends := barEnds()
	return len(spec.Bar) > 0 || slices.ContainsFunc(spec.Footer, Hint.onBar) ||
		slices.ContainsFunc(ends[:], func(a BarAction) bool { return f.keys.known(a.Action) })
}

// barRow is the row of the bar in the drawn frame; false where there is none. A terminal lower than the frame keeps
// the bar as the last row above its footer.
func (f *frameRun) barRow(spec FrameSpec) (int, bool) {
	if !f.barStands(spec) || spec.Height <= 0 {
		return 0, false
	}
	top, _, footer := f.rows(spec)
	return min(top, max(spec.Height-footer, 1)) - 1, true
}

// barButtons are the buttons of the bar. At the left stand the actions of FrameSpec.Bar, the answers, the other hints
// by priority and those that stay; at the right the action overview and the help, which the frame adds where spec
// does not name them. An action without a key that acts in the input focus leaves out.
func (f *frameRun) barButtons(spec FrameSpec) (left, right []barButton) {
	ends := barEnds()
	var found [len(ends)]barButton
	place := func(b barButton, ids ...ActionID) {
		for i, end := range ends {
			if found[i].action == "" && slices.ContainsFunc(ids, func(id ActionID) bool { return f.keys.firstWay(id) == end.Action }) {
				found[i] = b
				return
			}
		}
		left = append(left, b)
	}
	given := map[ActionID]bool{}
	for _, a := range spec.Bar {
		label := Escape(lookup(f.text, a.Label))
		if _, ok := f.keys.barKey(a.Action, spec.Input); ok && label != "" && !given[a.Action] {
			given[a.Action] = true
			place(barButton{action: a.Action, label: label, class: barGiven}, a.Action)
		}
	}
	hints := slices.DeleteFunc(slices.Clone(spec.Footer), func(h Hint) bool { return !h.onBar() || given[h.Action] })
	groups := f.keys.Hints(hints, spec.Input, f.text)
	slices.SortStableFunc(groups, func(a, b HintGroup) int {
		return cmp.Or(cmp.Compare(barClassOf(a.Kind), barClassOf(b.Kind)), cmp.Compare(a.Priority, b.Priority))
	})
	for _, g := range groups {
		var ids []ActionID
		for _, k := range g.Keys {
			ids = append(ids, k.Action)
		}
		place(barButton{action: ids[0], label: f.barLabel(g), class: barClassOf(g.Kind)}, ids...)
	}
	for i, end := range ends {
		if found[i].action == "" && (f.over == nil || f.over.opens(end.Action)) {
			if id, ok := f.keys.wayUnder(end.Action, spec.Input); ok {
				found[i] = barButton{action: id, label: Escape(lookup(f.text, end.Label)), class: barAlways}
			}
		}
		if found[i].action != "" {
			right = append(right, found[i])
		}
	}
	return left, right
}

// barKey is the first key of id that acts under focus, spelled as a key line spells it; false where there
// is none or the action is unknown or belongs to another page.
func (k *Keymap) barKey(id ActionID, focus InputFocus) (string, bool) {
	if k == nil {
		return "", false
	}
	i, ok := k.index[id]
	if !ok || !k.visible(i) {
		return "", false
	}
	keys := k.keysUnder(i, focus)
	if len(keys) == 0 {
		return "", false
	}
	return k.KeyNameLabel(keys[0]), true
}

func barClassOf(kind HintKind) barClass {
	switch kind {
	case HintAnswer:
		return barAnswer
	case HintAlways:
		return barAlways
	}
	return barHint
}

// barLabel is the text of the button of g: its label, else the name of its action in the key table. An action the
// table does not know keeps its placeholder, so the mistake is visible.
func (f *frameRun) barLabel(g HintGroup) string {
	id := g.Keys[0].Action
	switch {
	case !f.keys.known(id):
		return g.Text()
	case g.Label == "":
		return Escape(lookup(f.text, f.keys.actions[f.keys.index[id]].Help))
	}
	return g.Label
}

// fitBar drops buttons until the bar fits width: the hints from the last one, the actions of FrameSpec.Bar, the hints
// that stay; then it takes the icons off what is left, so that no name gives way to one, shortens the answers, the
// longest first, and drops the help. The action overview, which lists what is gone, stays to the end.
func (s Styles) fitBar(left, right []barButton, width int) ([]barButton, []barButton) {
	fits := func() bool {
		total := 0
		for _, b := range left {
			total += b.cells()
		}
		for _, b := range right {
			total += b.cells()
		}
		return total <= width
	}
	for _, class := range []barClass{barHint, barGiven, barAlways} {
		for i := len(left) - 1; i >= 0 && !fits(); i-- {
			if left[i].class == class {
				left = slices.Delete(left, i, i+1)
			}
		}
	}
	if !fits() {
		for _, buttons := range [][]barButton{left, right} {
			for i := range buttons {
				buttons[i].icon = ""
			}
		}
	}
	for !fits() && len(left) > 0 {
		longest := slices.MaxFunc(left, func(a, b barButton) int { return cmp.Compare(a.cells(), b.cells()) })
		w := longest.cells() - 2
		if w <= minAnswerLabel {
			break
		}
		i := slices.Index(left, longest)
		left[i].label = s.Truncate(longest.label, w-1)
	}
	if len(right) > 1 && !fits() {
		right = right[:1]
	}
	return left, right
}

// barLine draws the bar as one line of width cells on one fill, the buttons parted by the blanks inside them, and
// returns a click target over each button.
func (f *frameRun) barLine(spec FrameSpec, width int) (string, []Target) {
	left, right := f.barButtons(spec)
	ground := f.styles.barStyle()
	for _, buttons := range [][]barButton{left, right} {
		for i := range buttons {
			buttons[i].icon = f.styles.actionIcon(f.keys, buttons[i].action)
		}
	}
	left, right = f.styles.fitBar(left, right, width)
	var b strings.Builder
	var targets []Target
	x := 0
	draw := func(buttons []barButton) {
		for _, btn := range buttons {
			b.WriteString(ground.Render(btn.text()))
			if r, ok := clipRect(Rect{X: x, Width: btn.cells(), Height: 1}, width); ok {
				targets = append(targets, Target{Rect: r, Action: btn.action})
			}
			x += btn.cells()
		}
	}
	draw(left)
	end := 0
	for _, btn := range right {
		end += btn.cells()
	}
	if gap := width - x - end; gap > 0 {
		b.WriteString(ground.Render(strings.Repeat(" ", gap)))
		x += gap
	}
	draw(right)
	if x <= width {
		return b.String(), targets
	}
	return f.styles.Truncate(b.String(), width), targets
}

// barStyle is the fill of the bar with the text on it: the quiet fill of a button. Where no fill can be told from the
// ground the bar is reversed, and without any style it is text.
func (s Styles) barStyle() lipgloss.Style {
	fill, text, ok := s.buttonColors()
	switch {
	case ok:
		return lipgloss.NewStyle().Background(lipgloss.Color(string(fill))).Foreground(lipgloss.Color(string(text)))
	case s.profile == ProfileNone || s.profile > ProfileTrueColor:
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Reverse(true)
}
