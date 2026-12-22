package tui

import (
	"errors"
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
)

// NoticeKind says what a Notice reports. Its glyph tells the kind without colour, its frame colour supports
// it.
type NoticeKind uint8

const (
	// NoticeInfo is an information, the zero value: Palette.Info, or the accent colour where that is empty.
	NoticeInfo NoticeKind = iota
	// NoticeSuccess is a success: Palette.OK.
	NoticeSuccess
	// NoticeWarning is a warning: Palette.Warn.
	NoticeWarning
	// NoticeError is a failure: Palette.Fail.
	NoticeError
	noticeKinds
)

// NoticeSpec describes a Notice. ID is stable and names what the person folded. Title, Text and Button are
// plain text and are escaped.
type NoticeSpec struct {
	ID    string
	Kind  NoticeKind
	Title string
	// Text explains the notice; a line break starts a new line. It wraps and is never shortened.
	Text string
	// Button labels a button below the text that leads to the solution; empty is none. A label wider than the
	// card is shortened.
	Button string
	// Closed folds a long notice until the person opens it; the zero value shows it open.
	Closed bool
}

// noticeRef is the target item of the button of a notice, followed by its ID.
const noticeRef = "\x00n"

// noticeFramed is the least width of a card with a frame.
const noticeFramed = 6

// Notice is a card that belongs to the content of a page and stays until the application removes it. A
// notice whose text takes more than one line in the width last drawn folds under its title line.
type Notice struct {
	spec NoticeSpec
	c    Collapsible
}

// NewNotice checks spec and returns the notice. It rejects a spec without ID or title, with a control
// character in its ID or with an unknown kind.
func NewNotice(spec NoticeSpec) (*Notice, error) {
	n := &Notice{c: Collapsible{folds: sectionFolds{}}}
	if err := n.Set(spec); err != nil {
		return nil, err
	}
	return n, nil
}

// Set replaces the content; what the person folded stays with the ID. It keeps the old one and reports why
// for a spec NewNotice would reject.
func (n *Notice) Set(spec NoticeSpec) error {
	switch {
	case spec.Kind >= noticeKinds:
		return fmt.Errorf("notice kind %d is unknown", spec.Kind)
	case spec.Title == "":
		return errors.New("a notice needs a title")
	}
	section := Section{ID: spec.ID, Title: spec.Title, Closed: spec.Closed}
	if spec.Text != "" {
		for _, line := range strings.Split(spec.Text, "\n") {
			section.Lines = append(section.Lines, Escape(line))
		}
	}
	if err := n.c.SetSection(section); err != nil {
		return err
	}
	n.spec = spec
	return nil
}

// Foldable reports whether the text took more than one line in the width last drawn; true before the first
// drawing.
func (n *Notice) Foldable() bool { return !n.c.section.Fixed }

// Open reports whether the text and the button show.
func (n *Notice) Open() bool { return n.c.Open() }

// Toggle folds or unfolds a foldable notice, as its key does.
func (n *Notice) Toggle() { n.c.Toggle() }

// Click handles a click on a target the notice drew. button reports a click on its button, which the
// application acts on; a click on the title line of a foldable notice folds it. handled is false for every
// other click.
func (n *Notice) Click(r MouseResult) (button, handled bool) {
	if r.Handled && n.spec.Button != "" && r.Item == noticeRef+n.spec.ID {
		return true, true
	}
	return false, n.c.Click(r)
}

// Rows draws the card in width cells with the targets of its title line, its button and its text for the
// selection with the mouse, counted from the first line. focused marks the title line of a foldable notice as
// the one the keys act on. The application places them with OffsetTargets.
func (n *Notice) Rows(styles Styles, width int, focused bool) (lines []string, targets []Target) {
	if width <= 0 {
		return nil, nil
	}
	framed := width >= noticeFramed
	inner := width
	if framed {
		inner = width - 4
	}
	section := &n.c.section
	indent, body := sectionInner(inner)
	section.Fixed = false
	section.Fixed = countPieces(*section, body) <= 1
	glyph := [noticeKinds]Glyph{GlyphNotice, GlyphOK, GlyphWarning, GlyphFail}[n.spec.Kind]
	drawn := *section
	drawn.lead = styles.Render(StyleTitle, styles.Glyph(glyph)) + " "

	n.c.doc.reset("")
	open := n.c.Open()
	rows := sectionRows(drawn, open, inner, styles, focused, &n.c.doc)
	if open && n.spec.Button != "" {
		label := Escape(n.spec.Button)
		button := styles.Button(ButtonNormal, label, false)
		if over := lipgloss.Width(button) - body; over > 0 {
			button = styles.Button(ButtonNormal, styles.Truncate(label, max(lipgloss.Width(label)-over, 1)), false)
		}
		row := textRow{text: strings.Repeat(" ", indent) + button}
		if r, ok := clipRect(Rect{X: indent, Width: lipgloss.Width(button), Height: 1}, inner); ok {
			row.targets = []Target{{Rect: r, Zone: ZoneRows, Item: noticeRef + n.spec.ID}}
		}
		rows = append(rows, row)
	}
	lines, targets = placeText(nil, nil, rows, &n.c.doc, inner)
	if !framed {
		return lines, targets
	}
	return n.frame(styles, lines, inner), OffsetTargets(targets, 2, 1)
}

// frame puts the lines, each of at most inner cells, into the card: a frame in the colour of the kind around
// the panel fill. All text stays in the text colour, which the themes keep readable on that fill.
func (n *Notice) frame(styles Styles, lines []string, inner int) []string {
	p := styles.palette
	edge, fill, opening := styles.Style(StyleBorder), lipgloss.NewStyle(), ""
	if !styles.profile.Colorless() {
		color := [noticeKinds]Color{p.Info, p.OK, p.Warn, p.Fail}[n.spec.Kind]
		if color == "" && n.spec.Kind == NoticeInfo {
			color = p.Accent
		}
		if color != "" {
			edge = lipgloss.NewStyle().Foreground(lipgloss.Color(string(color)))
		}
		if p.Panel != "" {
			fill = fill.Background(lipgloss.Color(string(p.Panel)))
			if p.Text != "" {
				fill = fill.Foreground(lipgloss.Color(string(p.Text)))
			}
			opening = openingOf(fill)
		}
	}
	h, v, c := styles.frameChars(false)
	out := []string{edge.Render(c[0] + strings.Repeat(h, inner+2) + c[1])}
	for _, line := range lines {
		text := keepOpen(Pad(Clip(line, inner), inner), opening)
		out = append(out, edge.Render(v)+fill.Render(" "+text+" ")+edge.Render(v))
	}
	return append(out, edge.Render(c[2]+strings.Repeat(h, inner+2)+c[3]))
}
