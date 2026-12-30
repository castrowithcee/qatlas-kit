package tui

import (
	"cmp"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
)

// statusBarStands reports whether the status bar of spec has its row. It takes none with nothing to show.
func (f *frameRun) statusBarStands(spec FrameSpec) bool {
	return !spec.StatusTop && f.footerRows(spec) > 0
}

// StatusBar draws the status bar of spec without a frame, for a screen the application composes itself: at most rows
// lines, 1 or any other value for two, of spec.Width cells, with the targets counted from the first line. It reads
// Usage, UsageAction, Position, Footer, Input, Status, Version and StatusBar of spec alone; the key table of the frame
// may be nil. With nothing to show there is no line. The bar starts at the left edge of the screen and is as wide as
// it, which the card of the usage values counts on: an application moves the targets down only, with OffsetTargets.
func (f *Frame) StatusBar(styles Styles, spec FrameSpec, rows int) ([]string, []Target) {
	run := &frameRun{styles: styles, text: f.text, keys: f.keys}
	if rows != 1 {
		rows = 2
	}
	width := max(spec.Width, 0)
	if width == 0 {
		return nil, nil
	}
	l := run.statusCells(spec)
	if len(l.cells) == 0 {
		return nil, nil
	}
	return run.statusBar(spec, l, width, run.statusRows(l.cells, width, rows))
}

// updateMark is the note on a newer release as a mark; false where none is known. The header beside the bar holds the
// running version, so the note names the newer one alone.
func (f *frameRun) updateMark(v HeaderVersion) (StatusMark, bool) {
	if v.Running == "" || v.Newer == "" {
		return StatusMark{}, false
	}
	arrow := "→ "
	if f.styles.charset != CharsetUnicode {
		arrow = "-> "
	}
	return StatusMark{Kind: StatusOK, NoGlyph: true, Rank: MarkAlways, Action: v.Action,
		Text: lookup(f.text, TextHeaderUpdate) + " " + v.Newer, Short: []string{arrow + v.Newer}}, true
}

// header is the header line. With the status bar it leaves the states and the note to the bar; where the bar gave way it
// holds them again, the entries of the application among them, and there the name and then the version and the path leave
// before one of them would.
func (f *frameRun) header(spec FrameSpec, width int) (string, []Target) {
	if f.statusBarStands(spec) {
		spec.Status, spec.Version.Newer = nil, ""
	} else {
		var marks []StatusMark
		for _, it := range spec.StatusBar.items() {
			marks = append(marks, it.marks(spec)...)
		}
		if spec.Status = marks; !spec.StatusBar.holds(StatusPartUpdate) {
			spec.Version.Newer = ""
		}
	}
	line, targets, whole := f.fitHeader(spec, width)
	if whole || spec.StatusTop {
		return line, targets
	}
	short := spec
	short.Product, short.ProductShort, short.Icon, short.IconName = "", "", "", ""
	if line, targets, whole = f.fitHeader(short, width); whole {
		return line, targets
	}
	bar := FrameSpec{Status: spec.Status, Version: spec.Version}
	lines, targets := f.statusBar(bar, f.statusCells(bar), width, 1)
	return lines[0], targets
}

// statusCell is one part of the status bar: a mark, or a usage value, the position or a hint as text.
type statusCell struct {
	part  StatusPart
	right bool
	gone  bool
	text  string
	value string     // the ID of a usage value
	hint  footerItem // of the position and a hint
	mark  StatusMark
	forms []string // of the mark; pick is the one drawn
	pick  int
	spare int // cells kept for the number of the mark
}

func (c statusCell) isMark() bool { return len(c.forms) > 0 }

// rank is the rank of the mark; an unknown one counts as MarkNormal.
func (c statusCell) rank() MarkRank {
	if c.mark.Rank > MarkAlways {
		return MarkNormal
	}
	return c.mark.Rank
}

// statusCells is what a status bar holds, from left to right.
type statusCells struct {
	cells []statusCell
	usage []UsageValue
	// own says that entries of the application are among them.
	own bool
}

func (f *frameRun) statusCells(spec FrameSpec) *statusCells {
	l := &statusCells{usage: spec.Usage}
	foot := f.footerItems(spec)
	for _, it := range spec.StatusBar.items() {
		var cells []statusCell
		switch it.Part {
		case StatusPartUsage:
			for _, v := range spec.Usage {
				cells = append(cells, statusCell{text: f.usageText(v, true), value: v.ID})
			}
		case StatusPartPosition, StatusPartHints:
			for _, h := range foot {
				if h.position == (it.Part == StatusPartPosition) {
					cells = append(cells, statusCell{text: f.styles.Render(StyleHint, h.group.Label), hint: h})
				}
			}
		default:
			marks := it.marks(spec)
			if it.Part == StatusPartUpdate {
				if note, ok := f.updateMark(spec.Version); ok {
					marks = []StatusMark{note}
				}
			}
			for _, m := range marks {
				cells = append(cells, statusCell{mark: m, forms: f.markForms(m)})
			}
		}
		for _, c := range cells {
			c.part, c.right = it.Part, it.right
			l.cells = append(l.cells, c)
			l.own = l.own || c.part == StatusPartOwn
		}
	}
	return l
}

// steps are what gives way where the bar runs short, one after the other: the longer forms of the marks, the usage
// values, the texts, the position, and the marks that need not stand. Without an entry of the application the usage
// values but the last one leave first, and the note on a newer release keeps its word until the position is gone.
func (l *statusCells) steps() []func() {
	drop := func(cells ...int) (steps []func()) {
		for _, i := range cells {
			steps = append(steps, func() { l.cells[i].gone = true })
		}
		return steps
	}
	of := func(match func(statusCell) bool) (cells []int) {
		for i, c := range l.cells {
			if match(c) {
				cells = append(cells, i)
			}
		}
		return cells
	}
	part := func(p StatusPart) []int { return of(func(c statusCell) bool { return c.part == p }) }

	var forms, marks, word []func()
	for rank := MarkNormal; rank <= MarkAlways; rank++ {
		ranked := of(func(c statusCell) bool {
			return c.isMark() && c.rank() == rank && (l.own || c.part != StatusPartUpdate)
		})
		depth := 0
		for _, i := range ranked {
			depth = max(depth, len(l.cells[i].forms))
		}
		for d := 1; d < depth; d++ {
			forms = append(forms, func() {
				for _, i := range ranked {
					l.cells[i].pick = min(d, len(l.cells[i].forms)-1)
				}
			})
		}
		if rank < MarkAlways {
			slices.Reverse(ranked)
			marks = append(marks, drop(ranked...)...)
		}
	}
	if !l.own {
		for _, i := range part(StatusPartUpdate) {
			word = append(word, func() { l.cells[i].pick = 1 })
		}
	}
	var values []int
	if usage := part(StatusPartUsage); len(usage) > 0 {
		for _, i := range usageDropOrder(l.usage) {
			values = append(values, usage[i])
		}
	}
	first := max(len(values)-1, 0)
	if l.own {
		first = 0
	}
	// Even a text a footer never drops gives way to a state.
	texts := part(StatusPartHints)
	slices.Reverse(texts)
	slices.SortStableFunc(texts, func(a, b int) int {
		_, rankA, dropA := l.cells[a].hint.dropOrder()
		_, rankB, dropB := l.cells[b].hint.dropOrder()
		return cmp.Or(btoi(dropB)-btoi(dropA), cmp.Compare(rankB, rankA))
	})
	return slices.Concat(drop(values[:first]...), forms, drop(values[first:]...), drop(texts...),
		drop(part(StatusPartPosition)...), word, marks)
}

func (f *frameRun) statusText(c statusCell) string {
	if c.isMark() {
		return f.markText(c.mark, c.forms[c.pick])
	}
	return c.text
}

// statusGap stands between two neighbours: a line where values or texts meet another part on their side, else blanks.
func (f *frameRun) statusGap(a, b statusCell) string {
	if a.right != b.right || a.isMark() && b.isMark() || a.part == b.part {
		return headerGap
	}
	_, line, _ := f.styles.frameChars(false)
	return " " + f.styles.Render(StyleBorder, line) + " "
}

// wrapStatus puts the cells that are left into at most most rows of width cells, in their order; ok is false where they
// do not fit.
func (f *frameRun) wrapStatus(cells []statusCell, width, most int) (rows [][]statusCell, ok bool) {
	x, ok := 0, true
	for _, c := range cells {
		if c.gone {
			continue
		}
		w := lipgloss.Width(f.statusText(c)) + c.spare
		if n := len(rows); n > 0 {
			gap := lipgloss.Width(f.statusGap(rows[n-1][len(rows[n-1])-1], c))
			if x+gap+w <= width || n == most {
				rows[n-1] = append(rows[n-1], c)
				x += gap + w
				ok = ok && x <= width
				continue
			}
		}
		rows, x = append(rows, []statusCell{c}), w
		ok = ok && x <= width
	}
	return rows, ok
}

// statusRows is the number of rows, at most most, the status bar with cells takes at width: a second one only where the
// marks that must not leave do not fit one in their shortest forms. Nothing else counts, so no number of a usage value
// or of the position changes it.
func (f *frameRun) statusRows(cells []statusCell, width, most int) int {
	if width <= 0 {
		return 1
	}
	var need []statusCell
	for _, c := range cells {
		if c.isMark() && c.rank() != MarkNormal {
			c.pick, c.spare = len(c.forms)-1, c.mark.spare
			need = append(need, c)
		}
	}
	rows, _ := f.wrapStatus(need, width, most)
	return max(len(rows), 1)
}

// statusBar draws l, the cells of spec, as height lines of width cells, with the targets counted from the first of them.
// It takes from l what does not fit.
func (f *frameRun) statusBar(spec FrameSpec, l *statusCells, width, height int) ([]string, []Target) {
	for _, giveWay := range l.steps() {
		if _, ok := f.wrapStatus(l.cells, width, height); ok {
			break
		}
		giveWay()
	}
	rows, _ := f.wrapStatus(l.cells, width, height)
	lines := make([]string, height)
	var targets, values []Target
	valuesRight := false
	for y := range lines {
		var side [2]strings.Builder // left and right
		var at [2]int
		var placed [2][]Target
		if y < len(rows) {
			for i, c := range rows[y] {
				n := btoi(c.right)
				if i > 0 && rows[y][i-1].right == c.right {
					gap := f.statusGap(rows[y][i-1], c)
					side[n].WriteString(gap)
					at[n] += lipgloss.Width(gap)
				}
				text := f.statusText(c)
				side[n].WriteString(text)
				r := Rect{X: at[n], Y: y, Width: lipgloss.Width(text), Height: 1}
				at[n] += r.Width
				if c.isMark() {
					if t, ok := markTarget(c.mark, c.forms[c.pick], r); ok {
						placed[n] = append(placed[n], t)
					}
				} else if c.part == StatusPartUsage {
					t := Target{Rect: r, card: &usageCard{id: c.value}}
					if spec.UsageAction != "" {
						t.Action, t.Item = spec.UsageAction, c.value
					}
					placed[n] = append(placed[n], t)
					valuesRight = c.right
				}
			}
		}
		start := max(width-at[1], 0)
		if at[0] > 0 && at[1] > 0 {
			start = max(start, at[0]+len(headerGap))
		}
		lines[y] = Pad(f.styles.Truncate(side[0].String()+strings.Repeat(" ", max(start-at[0], 0))+side[1].String(), width), width)
		for _, t := range append(placed[0], OffsetTargets(placed[1], start, 0)...) {
			// A mark the end of the line cuts takes clicks as far as it shows.
			var ok bool
			if t.Rect, ok = clipRect(t.Rect, width); !ok {
				continue
			}
			targets = append(targets, t)
			if t.card != nil {
				values = append(values, t)
			}
		}
	}
	addUsageCards(values, spec.Usage, false, valuesRight)
	return lines, targets
}
