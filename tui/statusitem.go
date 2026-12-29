package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
)

// StatusPart names what an entry of the status bar shows.
type StatusPart uint8

const (
	// StatusPartOwn, the zero value, is an entry of the application, StatusItem.Mark.
	StatusPartOwn StatusPart = iota
	// StatusPartUsage are the values of FrameSpec.Usage.
	StatusPartUsage
	// StatusPartPosition is FrameSpec.Position.
	StatusPartPosition
	// StatusPartHints are the hints of FrameSpec.Footer without an action.
	StatusPartHints
	// StatusPartStates are the marks of FrameSpec.Status, among them the messages unless StatusPartMessages has a place.
	StatusPartStates
	// StatusPartMessages is the mark of FrameSpec.Status for the messages, the one that runs ActionInbox, see Inbox.Mark.
	StatusPartMessages
	// StatusPartUpdate is the note on a newer release of FrameSpec.Version.
	StatusPartUpdate
	statusPartCount
)

// StatusItem is one entry of the status bar: a ready part of the frame, or with StatusPartOwn the entry Mark of the
// application.
type StatusItem struct {
	Part StatusPart
	Mark StatusMark
}

// StatusBar is what the status bar holds, from left to right: Left from its left end and Right up to its right end. A
// ready part without a place is left out, also from the header and the footer of FrameSpec.StatusTop. The zero value is
// DefaultStatusBar.
type StatusBar struct {
	Left, Right []StatusItem
}

// DefaultStatusBar is the bar a FrameSpec without one of its own has, for an application that adds to it: the usage
// values, the position and the hints at the left, the states and the note on a newer release at the right.
func DefaultStatusBar() StatusBar {
	return StatusBar{
		Left:  []StatusItem{{Part: StatusPartUsage}, {Part: StatusPartPosition}, {Part: StatusPartHints}},
		Right: []StatusItem{{Part: StatusPartStates}, {Part: StatusPartUpdate}},
	}
}

// placedItem is an entry with its side.
type placedItem struct {
	StatusItem
	right bool
}

// items are the entries from left to right; a ready part named again has its first place alone.
func (b StatusBar) items() []placedItem {
	if len(b.Left)+len(b.Right) == 0 {
		b = DefaultStatusBar()
	}
	var items []placedItem
	for i, it := range slices.Concat(b.Left, b.Right) {
		if it.Part == StatusPartOwn || !slices.ContainsFunc(items, func(p placedItem) bool { return p.Part == it.Part }) {
			items = append(items, placedItem{it, i >= len(b.Left)})
		}
	}
	return items
}

func (b StatusBar) holds(part StatusPart) bool {
	return slices.ContainsFunc(b.items(), func(it placedItem) bool { return it.Part == part })
}

// marks are the marks it stands for in spec; none for a part that is no mark and for an entry without a text.
func (it StatusItem) marks(spec FrameSpec) []StatusMark {
	inbox := func(m StatusMark) bool { return m.Action == ActionInbox }
	switch it.Part {
	case StatusPartOwn:
		if it.Mark.Text != "" {
			return []StatusMark{it.Mark}
		}
	case StatusPartStates:
		if spec.StatusBar.holds(StatusPartMessages) {
			return slices.DeleteFunc(slices.Clone(spec.Status), inbox)
		}
		return spec.Status
	case StatusPartMessages:
		return slices.DeleteFunc(slices.Clone(spec.Status), func(m StatusMark) bool { return !inbox(m) })
	}
	return nil
}

// checkStatusBar reports entries the bar cannot show as they are asked.
func checkStatusBar(b StatusBar) []error {
	var errs []error
	seen := map[StatusPart]bool{}
	for i, it := range slices.Concat(b.Left, b.Right) {
		switch {
		case it.Part >= statusPartCount:
			errs = append(errs, fmt.Errorf("frame: status bar entry %d has unknown part %d", i, it.Part))
		case it.Part == StatusPartOwn && it.Mark.Text == "":
			errs = append(errs, fmt.Errorf("frame: status bar entry %d has no text, which names it where its icon stands alone", i))
		case it.Part != StatusPartOwn && it.Mark.Text != "":
			errs = append(errs, fmt.Errorf("frame: status bar entry %q names part %d as well", it.Mark.Text, it.Part))
		case it.Part != StatusPartOwn && seen[it.Part]:
			errs = append(errs, fmt.Errorf("frame: status bar part %d has two places", it.Part))
		}
		seen[it.Part] = true
		if it.Part == StatusPartOwn {
			errs = append(errs, checkMark(it.Mark)...)
		}
	}
	return errs
}

func checkMark(m StatusMark) []error {
	var errs []error
	fail := func(what string) { errs = append(errs, fmt.Errorf("frame: status mark %q %s", m.Text, what)) }
	if m.Rank > MarkAlways {
		fail("has an unknown rank")
	}
	if m.Color >= elementCount {
		fail("has an unknown colour")
	}
	if m.Color != ElementPlain && m.Kind != "" {
		fail("has a colour beside the one of its kind")
	}
	if m.Width < 0 {
		fail("has a negative width")
	}
	return errs
}

// markIcon is the icon of m in the colour of its text, empty where none shows.
func (f *frameRun) markIcon(m StatusMark) string { return quietIcon(f.styles.Icon(m.IconName)) }

// markForms are the forms of m, longest first. The last one is empty for the icon alone. A state keeps its word, which
// says more than the colour of the icon does.
func (f *frameRun) markForms(m StatusMark) []string {
	forms := []string{m.Text}
	for _, s := range m.Short {
		if s != "" {
			forms = append(forms, s)
		}
	}
	if m.Kind == "" && m.Rank != MarkAlways && m.Text != "" && f.markIcon(m) != "" {
		forms = append(forms, "")
	}
	return forms
}

// bareMark reports whether form of m is its icon alone.
func bareMark(m StatusMark, form string) bool { return form == "" && m.Text != "" }

func (f *frameRun) markText(m StatusMark, form string) string {
	icon := f.markIcon(m)
	style := f.styles.Style(statusStyle(m.Kind))
	if _, ok := f.styles.elementShades(m.Color); ok && m.Kind == "" {
		style = f.styles.Element(m.Color)
	}
	if bareMark(m, form) {
		return style.Render(icon)
	}
	text := form
	if m.Value != "" || m.Width > 0 {
		value := Escape(m.Value)
		if m.Width > 0 {
			value = f.styles.Truncate(value, m.Width)
			value = strings.Repeat(" ", m.Width-lipgloss.Width(value)) + value
		}
		text += " " + value
	}
	glyph := f.styles.Glyph(m.Glyph)
	switch {
	case m.Kind == "" || m.NoGlyph:
		text = Escape(text)
		if icon != "" {
			text = icon + " " + text
		}
		return style.Render(text)
	case m.Spin && f.styles.runsWord():
		return f.styles.RunningText(text, m.Step)
	case m.Spin:
		glyph = f.styles.Spinner(m.Step)
	case icon != "":
		glyph = icon
	}
	return f.styles.statusGlyph(m.Kind, glyph, text)
}

// markTarget is the target over the cells r of m in form; false where neither a click nor a tooltip has a use for it.
func markTarget(m StatusMark, form string, r Rect) (Target, bool) {
	t := Target{Rect: r, Action: m.Action, Tip: m.Tip}
	if bareMark(m, form) {
		t.tipName = strings.TrimSpace(m.Text + " " + m.Value)
	}
	return t, r.Width > 0 && (t.Action != "" || t.Tip != "" || t.tipName != "")
}
