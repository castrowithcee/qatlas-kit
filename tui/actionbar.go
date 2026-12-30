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
	name   string // the label in full where the button shows none or a part of it
	cells  int    // the width as drawn, which fitBar measures
}

// relabel gives the button another label and measures it.
func (b *barButton) relabel(label string) {
	b.label = label
	b.cells = lipgloss.Width(b.text())
}

// text is the button: its label with a blank on both sides, and its icon with a blank before the label.
func (b barButton) text() string {
	switch {
	case b.icon == "":
		return " " + b.label + " "
	case b.label == "":
		return " " + b.icon + " "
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

// barRow is the first row of the bar in the drawn frame; false where there is none. A terminal lower than the frame
// keeps the bar as the last row above its footer.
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
		label := capitalize(Escape(lookup(f.text, a.Label)))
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
		place(barButton{action: ids[0], label: capitalize(f.barLabel(g)), class: barClassOf(g.Kind)}, ids...)
	}
	for i, end := range ends {
		if found[i].action == "" && (f.over == nil || f.over.opens(end.Action)) {
			if id, ok := f.keys.wayUnder(end.Action, spec.Input); ok {
				found[i] = barButton{action: id, label: capitalize(Escape(lookup(f.text, end.Label))), class: barAlways}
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

// wrapBar puts left into at most most rows of width cells, parted between buttons alone; the first row gives up the
// cells of right, which stands at its end. ok is false where they do not fit.
func wrapBar(left, right []barButton, width, most int) (rows [][]barButton, ok bool) {
	room := width
	for _, b := range right {
		room -= b.cells
	}
	rows = [][]barButton{nil}
	if room < 0 {
		return rows, false
	}
	for _, b := range left {
		if b.cells > room {
			if len(rows) == most || b.cells > width {
				return rows, false
			}
			rows, room = append(rows, nil), width
		}
		rows[len(rows)-1] = append(rows[len(rows)-1], b)
		room -= b.cells
	}
	return rows, true
}

// fitBar fits the buttons into at most most rows of width cells. From the back, buttons with an icon show that alone:
// the hints, the actions of FrameSpec.Bar, the hints that stay, the answers and last the two at the right end. Then
// buttons leave, the hints first, the actions of FrameSpec.Bar, the hints that stay; then the answers are shortened,
// the longest first, and the help leaves. The action overview, which lists what is gone, stays to the end.
func (s Styles) fitBar(left, right []barButton, width, most int) ([][]barButton, []barButton) {
	for _, buttons := range [][]barButton{left, right} {
		for i := range buttons {
			buttons[i].relabel(buttons[i].label)
		}
	}
	fits := func() bool {
		_, ok := wrapBar(left, right, width, most)
		return ok
	}
	bare := func(b *barButton) {
		if b.icon != "" && b.label != "" && !fits() {
			b.name = b.label
			b.relabel("")
		}
	}
	for _, class := range []barClass{barHint, barGiven, barAlways, barAnswer} {
		for i := len(left) - 1; i >= 0; i-- {
			if left[i].class == class {
				bare(&left[i])
			}
		}
	}
	for i := len(right) - 1; i >= 0; i-- {
		bare(&right[i])
	}
	for _, class := range []barClass{barHint, barGiven, barAlways} {
		for i := len(left) - 1; i >= 0 && !fits(); i-- {
			if left[i].class == class {
				left = slices.Delete(left, i, i+1)
			}
		}
	}
	for !fits() && len(left) > 0 {
		longest := slices.MaxFunc(left, func(a, b barButton) int { return cmp.Compare(a.cells, b.cells) })
		w := longest.cells - 2
		if longest.label == "" || w <= minAnswerLabel {
			break
		}
		i := slices.Index(left, longest)
		left[i].name = longest.label
		left[i].relabel(s.Truncate(longest.label, w-1))
	}
	if len(right) > 1 && !fits() {
		right = right[:1]
	}
	rows, ok := wrapBar(left, right, width, most)
	if !ok {
		rows = [][]barButton{left} // cut at the end of the line
	}
	return rows, right
}

// barLayout are the buttons of spec with their icons, fitted into at most most rows of width cells.
func (f *frameRun) barLayout(spec FrameSpec, width, most int) ([][]barButton, []barButton) {
	left, right := f.barButtons(spec)
	for _, buttons := range [][]barButton{left, right} {
		for i := range buttons {
			buttons[i].icon = f.styles.actionIcon(f.keys, buttons[i].action)
		}
	}
	return f.styles.fitBar(left, right, width, most)
}

// barRows are the buttons of the bar in their rows, as the workspace counts them.
type barRows struct {
	left  [][]barButton
	right []barButton
}

// barHeight are the rows the bar of spec takes, 0 without one. A further row stands only while the workspace keeps
// FooterMinWorkspace rows. It counts the buttons that act where nothing is typed, so the workspace does not move while
// the person types.
func (f *frameRun) barHeight(spec FrameSpec) int {
	if !f.barStands(spec) {
		return 0
	}
	if f.bar == nil {
		_, rows, _ := f.rows(spec)
		column := f.sidebarColumn(spec)
		spec.Input = InputNavigation
		left, right := f.barLayout(spec, max(spec.Width, 0)-column, 1+max(rows-FooterMinWorkspace, 0))
		f.bar = &barRows{left, right}
	}
	return len(f.bar.left)
}

// barLines draws the bar as barHeight lines of width cells, the room beside the sidebar, on one fill, the buttons parted
// by the blanks inside them, and returns the click targets over the buttons of each line.
func (f *frameRun) barLines(spec FrameSpec, width int) (lines []string, targets [][]Target) {
	height := f.barHeight(spec)
	rows, right := f.bar.left, f.bar.right
	if spec.Input != InputNavigation {
		rows, right = f.barLayout(spec, width, height)
	}
	ground := f.styles.barStyle()
	for n := range height {
		var b strings.Builder
		var row []Target
		x := 0
		draw := func(buttons []barButton) {
			for _, btn := range buttons {
				b.WriteString(ground.Render(btn.text()))
				if r, ok := clipRect(Rect{X: x, Width: btn.cells, Height: 1}, width); ok {
					row = append(row, Target{Rect: r, Action: btn.action, tipName: btn.name})
				}
				x += btn.cells
			}
		}
		if n < len(rows) {
			draw(rows[n])
		}
		var end []barButton
		if n == 0 {
			end = right
		}
		cells := 0
		for _, btn := range end {
			cells += btn.cells
		}
		if gap := width - x - cells; gap > 0 {
			b.WriteString(ground.Render(strings.Repeat(" ", gap)))
			x += gap
		}
		draw(end)
		line := b.String()
		if x > width {
			line = f.styles.Truncate(line, width)
		}
		lines, targets = append(lines, line), append(targets, row)
	}
	return lines, targets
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
