package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
)

// UsageLevel is the state of a usage value. The line colours only the two upper levels and, without colour,
// marks them with a character, so the state never rests on colour alone.
type UsageLevel uint8

const (
	UsageNormal UsageLevel = iota // the value in the text colour, no mark
	UsageWarn                     // the value in the colour of a warning, marked with the warning glyph
	UsageFail                     // the value in the colour of a failure, marked with the failure glyph
)

// UsageAlign is the side of the line the usage values stand at.
type UsageAlign uint8

const (
	// UsageRight, the zero value, puts the values at the right end of the line.
	UsageRight UsageAlign = iota
	// UsageLeft puts them at the left end.
	UsageLeft
)

// ActionUsage is the ID of the action UsageAction defines.
const ActionUsage ActionID = "usage"

// UsageAction is the action that shows or hides the usage line, with its help, explanation and command texts
// (TextCommandUsage is the Description for a Command that runs it). It has no standard key, because a standard
// key would be reserved in every tool: the application chooses level and key, runs the switch itself and
// saves the choice. A tool that does not offer the line leaves the action out.
func UsageAction(level KeyLevel, key string) Action {
	return Action{ID: ActionUsage, Level: level, DefaultKeys: []string{key}, Help: TextKeyUsage, Explain: TextExplainUsage, IconName: "gauge"}
}

// UsageMinWorkspace is the least number of rows the workspace keeps with the usage line or the status bar: where the
// terminal is so low that it would leave fewer, it falls away as a whole and the workspace takes its row.
// The rows of a message under the workspace are not counted.
const UsageMinWorkspace = 5

// usageDefaultWidth is the room of the text of a value that sets none: "100%".
const usageDefaultWidth = 4

// usageGap stands between two values of the usage line.
const usageGap = "  "

// UsageValue is one value of the usage line, drawn as "Label text" followed by a cell for the level mark.
type UsageValue struct {
	// ID is stable and untranslated; a click on the value reports it in Target.Item.
	ID string
	// Label is the long and Short the short name, dimmed before the value. The line takes the short names
	// together before any value goes; an empty Short keeps Label.
	Label, Short string
	// Text is the value, plain and escaped by the frame, such as "42%".
	Text string
	// Card is what the card of all values says after the name, plain and escaped by the frame, such as
	// "52% · 8.3 of 16 GB". Empty says Text. A Tooltip shows the card.
	Card string
	// Width is the number of cells the text always occupies, so nothing moves when numbers change: shorter
	// text is padded at its left, between label and text, so no blank stands between two values; longer text
	// is cut with the ellipsis. Zero means 4.
	Width int
	Level UsageLevel
	// Rank says what the value gives way to when the short names do not fit; the value with the lowest rank
	// goes first, and of equal rank the later one.
	Rank int
}

// usageCell is one value as drawn: its styled text, its cells and its position in spec.Usage.
type usageCell struct {
	text  string
	cells int
	index int
}

// usageText draws v with its long or short label. Without colour the mark cell is always there, so a mark
// that comes or goes moves nothing; with colour the colour carries the level and there is no mark cell.
func (f *frameRun) usageText(v UsageValue, short bool) string {
	width := v.Width
	if width <= 0 {
		width = usageDefaultWidth
	}
	text := f.styles.Truncate(Escape(v.Text), width)
	pad := strings.Repeat(" ", width-lipgloss.Width(text))
	style, mark := StyleText, ""
	switch v.Level {
	case UsageWarn:
		style = StyleWarn
	case UsageFail:
		style = StyleFail
	}
	if f.styles.profile.Colorless() {
		switch v.Level {
		case UsageWarn:
			mark = f.styles.Glyph(GlyphWarning)
		case UsageFail:
			mark = f.styles.Glyph(GlyphFail)
		default:
			mark = " "
		}
	}
	label := Escape(v.Label)
	if short && v.Short != "" {
		label = Escape(v.Short)
	}
	if label != "" {
		label = f.styles.Render(StyleHint, label) + " "
	}
	return label + pad + f.styles.Render(style, text+mark)
}

// usageDropOrder are the indexes of values in the order they give way.
func usageDropOrder(values []UsageValue) []int {
	drop := make([]int, len(values))
	for i := range drop {
		drop[i] = i
	}
	slices.SortFunc(drop, func(a, b int) int {
		if ra, rb := values[a].Rank, values[b].Rank; ra != rb {
			return ra - rb
		}
		return b - a
	})
	return drop
}

// usage is the usage line with its targets; false where the spec has none or a status bar, the workspace would keep fewer
// than UsageMinWorkspace rows with it, or no value fits the width.
func (f *frameRun) usage(spec FrameSpec, width int) (string, []Target, bool) {
	footer := f.footerRows(spec)
	if !spec.StatusTop || len(spec.Usage) == 0 || !spec.StatusBar.holds(StatusPartUsage) || spec.Height-f.baseRows(spec)-1-footer < UsageMinWorkspace {
		return "", nil, false
	}
	drop := usageDropOrder(spec.Usage)
	keep := slices.Sorted(slices.Values(drop))
	var cells []usageCell
	build := func(short bool) int {
		cells = cells[:0]
		total := 0
		for _, i := range keep {
			t := f.usageText(spec.Usage[i], short)
			c := lipgloss.Width(t)
			if len(cells) > 0 {
				total += len(usageGap)
			}
			cells, total = append(cells, usageCell{t, c, i}), total+c
		}
		return total
	}
	total := build(false)
	if total > width {
		for total = build(true); total > width && len(drop) > 0; total = build(true) {
			keep = slices.DeleteFunc(keep, func(i int) bool { return i == drop[0] })
			drop = drop[1:]
		}
	}
	if len(cells) == 0 || total > width {
		return "", nil, false
	}
	x := 0
	if spec.UsageAlign == UsageRight {
		x = width - total
	}
	var b strings.Builder
	b.WriteString(strings.Repeat(" ", x))
	var targets []Target
	for n, c := range cells {
		if n > 0 {
			b.WriteString(usageGap)
			x += len(usageGap)
		}
		b.WriteString(c.text)
		t := Target{Rect: Rect{X: x, Width: c.cells, Height: 1}, card: &usageCard{id: spec.Usage[c.index].ID}}
		if spec.UsageAction != "" {
			t.Action, t.Item = spec.UsageAction, spec.Usage[c.index].ID
		}
		targets = append(targets, t)
		x += c.cells
	}
	addUsageCards(targets, spec.Usage, true, spec.UsageAlign == UsageRight)
	return b.String(), targets, true
}

// checkUsage reports a usage value without ID, a repeated ID and a level the line does not know.
func checkUsage(values []UsageValue) []error {
	var errs []error
	seen := map[string]bool{}
	for i, v := range values {
		switch {
		case v.ID == "":
			errs = append(errs, fmt.Errorf("frame: usage value %d has no ID", i))
		case seen[v.ID]:
			errs = append(errs, fmt.Errorf("frame: usage value ID %q is used twice", v.ID))
		}
		seen[v.ID] = true
		if v.Level > UsageFail {
			errs = append(errs, fmt.Errorf("frame: usage value %q has unknown level %d", v.ID, v.Level))
		}
	}
	return errs
}
