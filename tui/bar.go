package tui

import (
	"math"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// BarSegments is the character of the segments of a bar. Every form stays selectable by name. The zero
// value, SegmentsDefault, leaves the choice to the display: SegmentsBlock in a bar, SegmentsBraille in a
// timeline.
type BarSegments uint8

const (
	SegmentsDefault BarSegments = iota // the form the display prefers
	SegmentsBraille                    // full braille cells with dots, the gap is the margin of the dots
	SegmentsBlock                      // three quarter blocks, the gap is the quarter left open
)

// segmentForm holds the cell of a filled segment, of a half filled one (empty where the form has none) and
// of an unfilled one.
type segmentForm struct{ full, half, empty string }

// barForms are indexed by BarSegments; barASCII has whole cells only.
var (
	barForms = [...]segmentForm{SegmentsBraille: {"⣿", "⡇", "⣀"}, SegmentsBlock: {"▊", "▌", "▖"}}
	barASCII = segmentForm{"#", "", "-"}
)

// segmentForm is the cell set of segments, or of def where segments is SegmentsDefault; whole cells in ASCII.
func (s Styles) segmentForm(segments, def BarSegments) segmentForm {
	if segments == SegmentsDefault {
		segments = def
	}
	if s.charset == CharsetUnicode && int(segments) < len(barForms) {
		return barForms[segments]
	}
	return barASCII
}

// BarSpec chooses how BarWith draws. The zero value is a bar in the gradient of BarNormal with block
// segments, whole segments only and no value.
type BarSpec struct {
	// Level is the state: it colours the value, and the fill unless Gradient or Category is set.
	Level BarLevel
	// Category colours the fill in the gradient of that category, see CategoryGradient. Empty: not used.
	Category string
	// Gradient colours the fill along the whole scale. Its zero value: not used, Category or Level decide.
	Gradient Gradient
	// Segments is the segment character. Default: SegmentsBlock.
	Segments BarSegments
	// Partial draws the last segment half filled when the fraction ends in its middle (Unicode only).
	// Default: whole segments.
	Partial bool
	// Value is the text drawn right of the bar in the style of Level, after a warning glyph for BarCritical
	// (a blank of its width otherwise, so a column of bars keeps one length). It is part of the width and
	// is shortened first. Default: empty, the bar fills the width.
	Value string
}

func (b BarSpec) gradient() Gradient {
	switch {
	case b.Gradient.n > 0:
		return b.Gradient
	case b.Category != "":
		return CategoryGradient(b.Category)
	}
	return LevelGradient(b.Level)
}

// Bar draws fraction in the gradient of level as a bar of exactly width cells, see BarWith.
func (s Styles) Bar(fraction float64, level BarLevel, width int) string {
	return s.BarWith(fraction, width, BarSpec{Level: level})
}

// BarWith draws fraction, 0 to 1, as a line of exactly width cells: one segment per cell, the filled ones
// from the left and the unfilled ones in the dimmed segment colour (StyleBorder) in a character of their
// own, so filled and unfilled differ without colour. A filled segment has the colour of its position on the
// whole scale, (i+0.5)/n for segment i of n, not of the part that is filled. In an ASCII terminal the
// segments are "#" and "-" and whole. fraction is held to 0 to 1, NaN counts as 0; a value that is NaN,
// width of zero or an empty bar never panics. The fill rounds to the nearest segment.
func (s Styles) BarWith(fraction float64, width int, spec BarSpec) string {
	if width <= 0 {
		return ""
	}
	tail, tailWidth := "", 0
	if spec.Value != "" {
		mark := strings.Repeat(" ", ansi.StringWidth(s.Glyph(GlyphWarning)))
		if spec.Level == BarCritical {
			mark = s.Glyph(GlyphWarning)
		}
		tail = " " + mark + " " + Escape(spec.Value)
		tailWidth = min(ansi.StringWidth(tail), max(width-4, 0)) // keep room for a bar of four cells
		tail = Pad(s.Truncate(tail, tailWidth), tailWidth)
		tail = s.Render(levelStyle(spec.Level), tail)
	}
	return s.segments(fraction, width-tailWidth, spec) + tail
}

func levelStyle(level BarLevel) TextStyle {
	switch level {
	case BarWarn:
		return StyleWarn
	case BarCritical:
		return StyleFail
	}
	return StyleOK
}

func (s Styles) segments(fraction float64, n int, spec BarSpec) string {
	if math.IsNaN(fraction) {
		fraction = 0
	}
	fraction = min(max(fraction, 0), 1)
	form := s.segmentForm(spec.Segments, SegmentsBlock)
	full, half := int(math.Round(fraction*float64(n))), false
	if spec.Partial && form.half != "" {
		halves := int(math.Round(fraction * float64(n) * 2))
		full, half = halves/2, halves%2 == 1
	}
	g := spec.gradient()
	var b strings.Builder
	for i := 0; i < full+btoi(half); i++ {
		cell := form.full
		if i == full {
			cell = form.half
		}
		b.WriteString(g.Style(s, (float64(i)+0.5)/float64(n)).Render(cell))
	}
	used := full + btoi(half)
	if used < n {
		b.WriteString(s.Render(StyleBorder, strings.Repeat(form.empty, n-used)))
	}
	return b.String()
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
