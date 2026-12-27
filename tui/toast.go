package tui

import (
	"math"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// ToastDuration is how long a toast stands where Toast.Duration is zero.
const ToastDuration = 4 * time.Second

// ItemToast is the Item of the target of a drawn toast; Toast.Click reads it. No other target may use it: a
// MouseMap puts the target with it above every other one, also above those added after the frame was drawn.
const ItemToast = "tui.toast"

// The text of a toast, the glyph of its kind included, takes this many cells before it wraps.
const (
	toastMinInner = 20
	toastMaxInner = 40
)

// Toast is a short sentence about what just happened. The application holds it, hands it to FrameSpec.Toast
// and replaces it with the next one, which starts with its full duration; the zero value is no toast.
type Toast struct {
	// Kind is MessageResult for a success, MessageWarning, MessageError, or MessageStatus for an information,
	// which every other value counts as.
	Kind MessageKind
	// Text is plain text and carries its own word, such as TextError or TextWarning, since the glyph and the
	// colour of the kind are no words.
	Text string
	// Shown is when the toast appeared, by the clock of FrameSpec.Now.
	Shown time.Time
	// Duration is how long it stands; zero or less is ToastDuration.
	Duration time.Duration
}

// Active reports whether the toast stands at now. The kit starts no timer: while it does, the application
// draws again on a tick of its own, which moves the bar and removes the toast at its end.
func (t Toast) Active(now time.Time) bool { return t.left(now) > 0 }

// Click closes the toast where r is a click on it, and reports whether it was one. The application asks before
// it hands the click to anything else, so it does nothing more. Take r from MouseMap.Hit where MouseMap.Handle
// reads the same click afterwards: Handle twice for one click makes it a double click.
func (t *Toast) Click(r MouseResult) bool {
	if r.Item != ItemToast {
		return false
	}
	*t = Toast{}
	return true
}

// left is the share of the duration that remains at now, 0 where the toast does not stand.
func (t Toast) left(now time.Time) float64 {
	d := t.Duration
	if d <= 0 {
		d = ToastDuration
	}
	age := now.Sub(t.Shown)
	if t.Text == "" || age < 0 || age >= d {
		return 0
	}
	return float64(d-age) / float64(d)
}

// toast draws the toast of spec over view, the drawn frame of spec, at the lower right of its workspace.
func (f *frameRun) toast(spec FrameSpec, view string, targets []Target) (string, []Target) {
	left := spec.Toast.left(spec.Now)
	if left <= 0 {
		return view, targets
	}
	room := f.workspace(spec)
	room.Height -= max(spec.ToastClearance, 0)
	card := f.toastCard(spec.Toast, left, room.Width, room.Height)
	if len(card) == 0 {
		return view, targets
	}
	w := lipgloss.Width(card[0])
	at := Rect{X: room.X + max(room.Width-w-1, 0), Y: room.Y + room.Height - len(card), Width: w, Height: len(card)}
	rows := strings.Split(view, "\n")
	for i, line := range card {
		rows[at.Y+i] = pasteCells(rows[at.Y+i], line, at.X, w, spec.Width)
	}
	return strings.Join(rows, "\n"), append(targets, Target{Rect: at, Item: ItemToast})
}

// toastCard are the lines of the card of t within width by height cells, all of one width. Where the room is
// too small, the bar goes first, then the frame, and only then is the sentence cut.
func (f *frameRun) toastCard(t Toast, left float64, width, height int) []string {
	if width < 4 || height <= 0 {
		return nil
	}
	glyph, style := f.toastMark(t.Kind)
	lead := lipgloss.Width(glyph) + 1
	wrap := func(room int) (lines []string, widest int) {
		for _, l := range strings.Split(t.Text, "\n") {
			lines = append(lines, Wrap(Escape(l), max(room-lead, 1))...)
		}
		for i, l := range lines {
			head := strings.Repeat(" ", lead)
			if i == 0 {
				head = f.styles.Render(style, glyph) + " "
			}
			lines[i] = head + l
			widest = max(widest, lipgloss.Width(lines[i]))
		}
		return lines, widest
	}
	if inner := min(toastMaxInner, width-4); inner >= lead+6 {
		lines, widest := wrap(inner)
		inner = min(max(widest, toastMinInner), inner)
		bar := f.toastBar(left, inner, style)
		switch {
		case len(lines)+3 <= height:
			return f.styles.Panel("", "", append(lines, bar), inner+4, len(lines)+3, false)
		case len(lines)+2 <= height:
			return f.styles.Panel("", "", lines, inner+4, len(lines)+2, false)
		}
	}
	lines, widest := wrap(width - 2)
	if len(lines) > height {
		lines = lines[:height]
		lines[height-1] = f.styles.Truncate(lines[height-1]+f.styles.Glyph(GlyphEllipsis), width-2)
	}
	for i, l := range lines {
		lines[i] = " " + Pad(Clip(l, width-2), min(widest, width-2)) + " "
	}
	return lines
}

func (f *frameRun) toastMark(kind MessageKind) (string, TextStyle) {
	switch kind {
	case MessageResult:
		return f.styles.Glyph(GlyphOK), StyleOK
	case MessageWarning:
		return f.styles.Glyph(GlyphWarning), StyleWarn
	case MessageError:
		return f.styles.Glyph(GlyphFail), StyleFail
	}
	return f.styles.Glyph(GlyphStatus), StyleActive
}

// toastBar is the bar of width cells with the share left of it filled; its two characters differ, so it reads
// without colour.
func (f *frameRun) toastBar(left float64, width int, style TextStyle) string {
	full, empty := "━", "─"
	if f.styles.charset != CharsetUnicode {
		full, empty = "=", "-"
	}
	n := min(int(math.Ceil(left*float64(width))), width)
	return f.styles.Render(style, strings.Repeat(full, n)) + f.styles.Render(StyleBorder, strings.Repeat(empty, width-n))
}

// pasteCells replaces the w cells from column x of row, a line of width cells, with line.
func pasteCells(row, line string, x, w, width int) string {
	row = Pad(row, width)
	before := ansi.Cut(row, 0, x)
	right := max(width-x-w, 0)
	rest := ansi.Cut(row, x+w, width)
	if ansi.StringWidth(rest) > right {
		rest = ansi.Cut(row, x+w+1, width)
	}
	if strings.Contains(before, "\x1b") {
		before += ansi.ResetStyle
	}
	// A character two cells wide that an edge of line cuts in half leaves a space, so the row keeps its width.
	return Pad(before, x) + line + strings.Repeat(" ", max(right-ansi.StringWidth(rest), 0)) + rest
}
