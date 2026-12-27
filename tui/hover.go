package tui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Hover highlights what a click would hit under the pointer. An application keeps one for the screen, beside its
// Clicks. The zero value is ready and on.
type Hover struct {
	// Off switches the highlight off.
	Off bool

	x, y       int
	seen, held bool
	drawn      hovered
}

// hovered identifies the highlighted target; the zero value is none.
type hovered struct {
	on   bool
	rect Rect
	spot clickSpot
}

// MouseMode is the mouse mode the application sets on its view while the mouse is on: every motion of the pointer
// with the highlight on, else only motion with a button held.
func (h *Hover) MouseMode() tea.MouseMode {
	if h == nil || h.Off {
		return tea.MouseModeCellMotion
	}
	return tea.MouseModeAllMotion
}

// Move notes where the event leaves the pointer; m is the map of the frame on screen. bare is true for a motion
// without a button, which is for the highlight alone: the application hands it to nothing else. changed is true
// where another target than the drawn one is to be highlighted, so the application calls Draw again.
func (h *Hover) Move(m *MouseMap, msg tea.MouseMsg) (bare, changed bool) {
	event := msg.Mouse()
	switch msg.(type) {
	case tea.MouseMotionMsg:
		bare = event.Button == tea.MouseNone
		h.held = !bare
	case tea.MouseClickMsg, tea.MouseReleaseMsg:
		h.held = false
	}
	h.x, h.y, h.seen = event.X, event.Y, true
	return bare, h.target(m) != h.drawn
}

// target is what to highlight in the frame of m.
func (h *Hover) target(m *MouseMap) hovered {
	if h.Off || h.held || !h.seen || m == nil || !m.enabled {
		return hovered{}
	}
	t, ok := m.under(h.x, h.y)
	if !ok || !t.highlights() {
		return hovered{}
	}
	return hovered{true, t.Rect, m.spot(h.x, h.y)}
}

// highlights reports whether t names an element. The area of a zone does not, and neither does the ground of a
// panel or window, which only keeps a click or closes it.
func (t Target) highlights() bool {
	return t.element() && t.Item != explanationRef && t.Item != panelRef && t.Item != formPanelRef && t.Item != sidebarOutside
}

// Draw returns view, the finished screen of the frame m belongs to, with the target under the pointer
// highlighted. It changes the look of those cells only, never their text. view itself stays as it is, so the
// application keeps it and draws the next highlight from it.
func (h *Hover) Draw(styles Styles, view string, m *MouseMap) string {
	if m == nil || !m.enabled {
		h.seen = false // the pointer moves unreported while the mouse is off
	}
	h.drawn = h.target(m)
	if !h.drawn.on || styles.profile == ProfileNone || styles.profile > ProfileTrueColor {
		return view
	}
	r := h.drawn.rect
	lines := strings.Split(view, "\n")
	// A line one cell wide barely shows an underline, so where no fill marks it, it swaps its colours.
	reverse := h.drawn.spot.hit.Item == sidebarEdge
	for y := max(r.Y, 0); y < min(r.Y+r.Height, len(lines)); y++ {
		// Cells a target on top takes, such as a tick box in a row, are not those of this one.
		mine := func(x int) bool {
			if x < r.X || x >= r.X+r.Width {
				return false
			}
			t, ok := m.under(x, y)
			return ok && t.Rect == r && m.spot(x, y) == h.drawn.spot
		}
		lines[y] = styles.hoverLine(lines[y], mine, reverse)
	}
	return strings.Join(lines, "\n")
}

// hoverLine highlights the cells of line that mine names. Every sequence of the line passes through once and in
// place, so links and pictures stay whole.
func (s Styles) hoverLine(line string, mine func(x int) bool, reverse bool) string {
	width := ansi.StringWidth(line)
	cells := uv.NewScreenBuffer(width, 1)
	uv.NewStyledString(line).Draw(cells, cells.Bounds())

	var out strings.Builder
	var sgr, open string // the styling in force, and the highlight laid over it
	shut := func() {
		if open != "" {
			out.WriteString("\x1b[m" + sgr)
			open = ""
		}
	}
	var state byte
	for x := 0; line != ""; {
		seq, w, n, next := ansi.DecodeSequence(line, state, nil)
		state, line = next, line[n:]
		switch {
		case w > 0:
			want := ""
			if cell := cells.CellAt(x, 0); cell != nil && mine(x) {
				want = s.hoverOn(cell.Style, reverse)
			}
			if want != open {
				shut()
				out.WriteString(want)
				open = want
			}
			x += w
		case sgrSequence.MatchString(seq):
			shut()
			if seq == "\x1b[m" || seq == "\x1b[0m" || strings.HasPrefix(seq, "\x1b[0;") {
				sgr = ""
			}
			sgr += seq
		}
		out.WriteString(seq)
	}
	shut()
	return out.String()
}

// hoverOn is the sequence that highlights a cell drawn in style: the selection fill, a stronger one over that,
// a blend with the text colour over the accent. Where no fill would differ, the cell is underlined, and an
// underlined one swaps its reverse; with reverse it swaps its reverse at once.
func (s Styles) hoverOn(style uv.Style, reverse bool) string {
	p := s.palette
	if !s.profile.Colorless() && s.profile != ProfileANSI16 && style.Attrs&uv.AttrReverse == 0 {
		now := Color("")
		if style.Bg != nil {
			now = ColorOf(style.Bg)
		}
		same := func(c Color) bool { return c != "" && now == ColorOf(lipgloss.Color(string(c))) }
		blend := func(from, to Color, share float64) Color {
			a, okA := rgbOfColor(from)
			b, okB := rgbOfColor(to)
			if !okA || !okB {
				return ""
			}
			if s.profile == ProfileANSI256 {
				return Color(strconv.Itoa(nearest256(mix(a, b, share))))
			}
			return mix(a, b, share).hex()
		}
		fill := p.Selection
		switch {
		case same(p.Accent):
			fill = blend(p.Accent, p.Text, 0.2)
		case same(p.Selection):
			fill = blend(p.Base, p.Text, 0.28)
		}
		if fill != "" && !same(fill) {
			return ansi.NewStyle().BackgroundColor(lipgloss.Color(string(fill))).String()
		}
	}
	switch {
	case reverse && style.Attrs&uv.AttrReverse == 0:
		return "\x1b[7m"
	case style.Underline == uv.UnderlineNone && !reverse:
		return "\x1b[4m"
	case style.Attrs&uv.AttrReverse != 0:
		return "\x1b[27m"
	}
	return "\x1b[7m"
}
