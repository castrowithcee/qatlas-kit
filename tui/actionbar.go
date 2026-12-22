package tui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
)

// BarAction is one action of the action bar of a page: the button shows the key of Action in force, then
// the text Label.
type BarAction struct {
	Action ActionID
	Label  TextID
}

// barGap stands between two buttons of the bar.
const barGap = " "

// barButton is a button of the bar with the key and label it shows.
type barButton struct {
	action     ActionID
	key, label string
}

// reachContrast is c moved towards the colour toward, in steps of a twentieth, until it reads against other
// at textContrast; a colour that already does, or that is no hex value, stays. At toward itself it reads,
// since the text does on every ground of the palette.
func reachContrast(c, other, toward Color) Color {
	a, okA := rgbOfColor(c)
	o, okO := rgbOfColor(other)
	t, okT := rgbOfColor(toward)
	if !c.isHex() || !okA || !okO || !okT {
		return c
	}
	for step := 0; step <= 20; step++ {
		if v := mix(a, t, float64(step)/20); contrast(v, o) >= textContrast {
			return v.hex()
		}
	}
	return t.hex()
}

// width is the cells of the button, the same in every look.
func (b barButton) width(s Styles) int { return lipgloss.Width(s.KeyButton(b.key, b.label)) }

// buttonColors are the colours of a filled button: the quiet fill every one of them stands on, the text on
// it and the accent of its key, moved towards the text as far as it has to be read on the fill. ok is false
// where no fill tells a button from the ground, as without colour or in a palette of 16 colours whose surface
// is its ground.
func (s Styles) buttonColors() (fill, text, key Color, ok bool) {
	p := s.palette
	fill, text = p.Surface, p.Text
	if s.profile.Colorless() || fill == "" || fill == p.Base || text == "" {
		return "", "", "", false
	}
	key = reachContrast(p.Accent, fill, text)
	// An indexed colour cannot be moved in steps, so one that does not read gives way to the text colour.
	if k, okK := rgbOfColor(key); okK {
		if f, okF := rgbOfColor(fill); okF && contrast(k, f) < textContrast {
			key = text
		}
	}
	return fill, text, key, true
}

// KeyButton draws a button as a filled block: the key, bold in the accent colour, and the label in the text
// colour, on one quiet fill that is the same for every button. Where no fill can be told from the ground, the
// block is reversed and the key bold, and ProfileNone draws "[ key label ]". All forms are equally wide.
func (s Styles) KeyButton(key, label string) string {
	key, label = Escape(key), Escape(label)
	if s.profile == ProfileNone || s.profile > ProfileTrueColor {
		return "[ " + key + " " + label + " ]"
	}
	fill, text, keyColor, ok := s.buttonColors()
	if !ok {
		body := lipgloss.NewStyle().Reverse(true)
		return body.Render("  ") + body.Bold(true).Render(key) + body.Render(" "+label+"  ")
	}
	body := lipgloss.NewStyle().Background(lipgloss.Color(string(fill))).Foreground(lipgloss.Color(string(text)))
	return body.Render("  ") + body.Bold(true).Foreground(lipgloss.Color(string(keyColor))).Render(key) +
		body.Render(" "+label+"  ")
}

// actionBar resolves the actions of the bar of spec: an action without a key that acts in the input focus
// of the screen, a repeated action and a label that is empty leave out; of the rest as many stand, in the
// order given, as fit the width, and the first that does not fit ends the list, so the actions that give way
// are the last ones, which draw leftmost.
func (f *frameRun) actionBar(spec FrameSpec) []barButton {
	var out []barButton
	width, seen := 0, map[ActionID]bool{}
	for _, a := range spec.Bar {
		key, ok := f.keys.barKey(a.Action, spec.Input)
		label := Escape(lookup(f.text, a.Label))
		if !ok || label == "" || seen[a.Action] {
			continue
		}
		b := barButton{a.Action, Escape(key), label}
		w := b.width(f.styles)
		if len(out) > 0 {
			w += len(barGap)
		}
		if width+w > spec.Width {
			break
		}
		width += w
		seen[a.Action] = true
		out = append(out, b)
	}
	return out
}

// barKey is the first key of id that acts under focus, spelled as the footer spells it; false where there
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

// barLine draws the buttons as one line of the given width and returns one click target for each. The
// first button, the most important, stands at the right end and the next ones left of it.
func (f *frameRun) barLine(buttons []barButton, width int) (string, []Target) {
	total := 0
	for i, btn := range buttons {
		if i > 0 {
			total += len(barGap)
		}
		total += btn.width(f.styles)
	}
	var b strings.Builder
	var targets []Target
	x := max(width-total, 0)
	b.WriteString(strings.Repeat(" ", x))
	for i := len(buttons) - 1; i >= 0; i-- {
		btn := buttons[i]
		b.WriteString(f.styles.KeyButton(btn.key, btn.label))
		w := btn.width(f.styles)
		targets = append(targets, Target{Rect: Rect{X: x, Width: w, Height: 1}, Action: btn.action})
		x += w
		if i > 0 {
			b.WriteString(barGap)
			x += len(barGap)
		}
	}
	return b.String(), targets
}

// footerItems are the groups of the footer of spec in its look, with the position.
func (f *frameRun) footerItems(spec FrameSpec) []footerItem {
	return footerItems(f.footerHints(spec), spec.Position, spec.FooterLook)
}

// footerHints are the hints of the footer without those whose action stands in the bar as a button. The
// fixed hint of the action overview is added for the way to it that acts in the input focus, unless the
// application gives that action itself in the footer or the bar.
func (f *frameRun) footerHints(spec FrameSpec) []HintGroup {
	hints := spec.Footer
	shown := map[ActionID]bool{}
	bar := f.actionBar(spec)
	for _, b := range bar {
		shown[b.action] = true
	}
	if len(bar) > 0 {
		hints = nil
		for _, h := range spec.Footer {
			if h.Action == "" || !shown[h.Action] {
				hints = append(hints, h)
			}
		}
	}
	if id, ok := f.keys.wayUnder(ActionActions, spec.Input); ok && !shown[id] && !slices.ContainsFunc(hints, func(h Hint) bool { return h.Action == id }) {
		hints = append(slices.Clone(hints), Hint{Action: id, Label: TextKeyActions, Kind: HintAlways})
	}
	return f.keys.Hints(hints, spec.Input, f.text)
}
