package tui

import (
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// TimelineForm is the character of the bars of a timeline. The choice between them is provisional: it is
// open to compare and will be fixed to one form later.
type TimelineForm uint8

const (
	// TimelineFull draws full blocks with half blocks at the ends, so start and end sit on half a cell.
	TimelineFull TimelineForm = iota
	// TimelineSegmented draws whole segments like Bar, see BarSegments.
	TimelineSegmented
)

// TimelineEntry is one row of a timeline.
type TimelineEntry struct {
	// Label stands left of the bar; it may hold foreign text, which is escaped, and is shortened with the
	// ellipsis glyph.
	Label string
	// Start is where the bar begins. The zero time means the start is unknown: the row has no bar.
	Start time.Time
	// End is where the bar ends. The zero time means the entry is running: it ends at the Now of the
	// TimelineSpec, is marked before its label and ends open. An End before Start counts as Start.
	End time.Time
	// Level colours the bar as the gradient of that state, see LevelGradient. Default: BarNormal.
	Level BarLevel
	// Category colours the bar in the gradient of that category, see CategoryGradient. Empty: Level decides.
	Category string
	// Text stands right of the bar, flush right, for the application to say the duration or the state in
	// words; it is escaped and shortened. Default: empty.
	Text string
}

// TimelineSpec chooses how Timeline draws. The zero value derives the scale from the entries and draws full
// bars.
type TimelineSpec struct {
	// Now is the end of the running entries, given by the application: the kit reads no clock. The zero
	// time: the latest start or end of the entries.
	Now time.Time
	// From and To fix the window of the scale. The zero time: the earliest start or the latest end (or Now
	// for a running entry) of the shown entries.
	From, To time.Time
	// Form is the bar character (provisional). Default: TimelineFull.
	Form TimelineForm
	// Segments is the segment character of TimelineSegmented (provisional). Default: SegmentsBraille.
	Segments BarSegments
}

// timelineGlyphs are the characters of the marks and the bars; index 0 is Unicode, 1 is ASCII. The fine form
// draws full, left half and right half blocks, whole cells in ASCII.
var (
	timelineRunning  = [2]string{"●", "*"}
	timelineOpen     = [2]string{"▸", ">"}
	timelineFine     = [3]string{"█", "▌", "▐"}
	timelineBarASCII = "="
)

const timelineMinBar = 4

// Timeline draws entries as rows of exactly width cells, at most height of them: the last ones where there
// are more. A row is a mark (the running glyph before a running entry, a blank before any other), the label,
// the bar on a scale shared by all shown entries and the text, so labels and texts stand in columns. The
// label column is as wide as the widest label and at most a third of the row, the text column as wide as the
// widest text and at most a quarter; the bar keeps what is left.
//
// The scale runs from the earliest start to the latest end, a running entry counting to spec.Now, or over the
// window of spec.From and spec.To; a bar is clipped at the window, an entry wholly outside it draws no bar.
// Start and end sit on half a cell in TimelineFull and on a whole segment in TimelineSegmented and in ASCII;
// an entry shorter than that still draws one cell. The bar is the colour of its Level or Category at the
// position of each cell on the whole scale, as BarWith does, over a track in the dimmed colour that fills
// the rest of the row. A running entry ends in an open end glyph. Without colour the running entry reads from
// its mark and open end, and bar and track from their characters; in ASCII the bar is "=" (or "#" when
// segmented), the track "-", the mark "*" and the open end ">". The scale has no axis; the application draws
// times itself. An empty list, or a width or height of zero, gives no lines.
func (s Styles) Timeline(entries []TimelineEntry, width, height int, spec TimelineSpec) []string {
	if width <= 0 || height <= 0 || len(entries) == 0 {
		return nil
	}
	entries = entries[max(len(entries)-height, 0):]
	lo, hi, now := timelineScale(entries, spec)

	form := btoi(s.charset != CharsetUnicode)
	mark := ansi.StringWidth(timelineRunning[form]) + 1
	labelMax, textMax := 0, 0
	labels, texts := make([]string, len(entries)), make([]string, len(entries))
	for i, e := range entries {
		labels[i], texts[i] = Escape(e.Label), Escape(e.Text)
		labelMax, textMax = max(labelMax, ansi.StringWidth(labels[i])), max(textMax, ansi.StringWidth(texts[i]))
	}
	avail := max(width-mark, 0)
	labelWidth, textWidth := min(labelMax, avail/3), min(textMax, avail/4)
	gaps := btoi(labelWidth > 0) + btoi(textWidth > 0)
	bar := max(avail-labelWidth-textWidth-gaps, 0)
	if bar < timelineMinBar { // keep the bar at the cost of the text, then of the label
		textWidth = max(textWidth-(timelineMinBar-bar), 0)
		gaps = btoi(labelWidth > 0) + btoi(textWidth > 0)
		bar = max(avail-labelWidth-textWidth-gaps, 0)
	}

	lines := make([]string, len(entries))
	for i, e := range entries {
		open := e.End.IsZero()
		lead := strings.Repeat(" ", mark)
		if open {
			lead = s.Render(StyleActive, timelineRunning[form]) + " "
		}
		line := lead + Pad(s.Truncate(labels[i], labelWidth), labelWidth)
		if labelWidth > 0 {
			line += " "
		}
		line += s.timelineBar(e, spec, lo, hi, now, bar)
		if textWidth > 0 {
			text := s.Truncate(texts[i], textWidth)
			line += " " + strings.Repeat(" ", textWidth-ansi.StringWidth(text)) + s.Render(StyleHint, text)
		}
		lines[i] = Pad(Clip(line, width), width)
	}
	return lines
}

// timelineScale gives the window of the scale, the span the bars map onto, and the end of running entries.
func timelineScale(entries []TimelineEntry, spec TimelineSpec) (lo, hi, now time.Time) {
	var latest time.Time
	for _, e := range entries {
		for _, t := range []time.Time{e.Start, e.End} {
			if t.After(latest) {
				latest = t
			}
		}
	}
	now = spec.Now
	if now.IsZero() {
		now = latest
	}
	for _, e := range entries {
		if e.Start.IsZero() {
			continue
		}
		end := timelineEnd(e, now)
		if lo.IsZero() || e.Start.Before(lo) {
			lo = e.Start
		}
		if end.After(hi) {
			hi = end
		}
	}
	if !spec.From.IsZero() {
		lo = spec.From
	}
	if !spec.To.IsZero() {
		hi = spec.To
	}
	return lo, hi, now
}

// timelineEnd is where the bar of e ends: its End, now for a running entry, never before its Start.
func timelineEnd(e TimelineEntry, now time.Time) time.Time {
	end := e.End
	if end.IsZero() {
		end = now
	}
	if end.Before(e.Start) {
		end = e.Start
	}
	return end
}

// timelineBar draws the n cells of e between lo and hi.
func (s Styles) timelineBar(e TimelineEntry, spec TimelineSpec, lo, hi, now time.Time, n int) string {
	if n <= 0 {
		return ""
	}
	uni := s.charset == CharsetUnicode
	form := btoi(!uni)
	full, left, right, track := timelineBarASCII, "", "", s.Glyph(GlyphRule)
	switch {
	case spec.Form == TimelineSegmented:
		f := barASCII
		if uni && int(spec.Segments) < len(barForms) {
			f = barForms[spec.Segments]
		}
		full, track = f.full, f.empty
	case uni:
		full, left, right = timelineFine[0], timelineFine[1], timelineFine[2]
	}

	// a and b are the bar in half cells, b above a; without a start there is no bar
	a, b := 0, 0
	if !e.Start.IsZero() && hi.After(lo) {
		span := float64(hi.Sub(lo))
		units := float64(2 * n)
		at := func(t time.Time) int {
			return int(math.Round(min(max(float64(t.Sub(lo))/span, 0), 1) * units))
		}
		end := timelineEnd(e, now)
		if !(e.Start.After(hi) || end.Before(lo)) {
			a, b = at(e.Start), at(end)
			a = min(a, 2*n-1)
			b = max(b, a+1)
		}
	} else if !e.Start.IsZero() && !e.Start.After(hi) && !e.Start.Before(lo) {
		a, b = 0, 1 // all entries share one instant
	}

	g := (BarSpec{Level: e.Level, Category: e.Category}).gradient()
	var out strings.Builder
	run := 0
	flush := func() {
		if run > 0 {
			out.WriteString(s.Render(StyleBorder, strings.Repeat(track, run)))
			run = 0
		}
	}
	lastCell := (b - 1) / 2
	for i := 0; i < n; i++ {
		l, r := a < b && a <= 2*i && b > 2*i, a < b && a <= 2*i+1 && b > 2*i+1
		cell := ""
		switch {
		case !l && !r:
			run++
			continue
		case e.End.IsZero() && i == lastCell:
			cell = timelineOpen[form]
		case l && r, left == "":
			cell = full
		case l:
			cell = left
		default:
			cell = right
		}
		flush()
		out.WriteString(g.Style(s, (float64(i)+0.5)/float64(n)).Render(cell))
	}
	flush()
	return out.String()
}
