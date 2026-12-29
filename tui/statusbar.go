package tui

import (
	"cmp"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
)

// statusBarStands reports whether the status bar of spec has its row. It takes none with nothing to show.
func (f *frameRun) statusBarStands(spec FrameSpec) bool {
	if spec.StatusTop || spec.Height-f.baseRows(spec)-1 < UsageMinWorkspace {
		return false
	}
	return len(spec.Usage) > 0 || len(spec.Status) > 0 || spec.Version.Running != "" && spec.Version.Newer != "" ||
		len(f.footerItems(spec)) > 0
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
// holds them again, and there the name and then the version and the path leave before one of them would.
func (f *frameRun) header(spec FrameSpec, width int) (string, []Target) {
	if f.statusBarStands(spec) {
		spec.Status, spec.Version.Newer = nil, ""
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
	return f.statusBar(FrameSpec{Status: spec.Status, Version: spec.Version}, width)
}

// statusGroup is a group of parts at the left of the status bar, in their order; a line stands between two of them.
type statusGroup uint8

const (
	statusUsage statusGroup = iota
	statusPosition
	statusText
)

// statusPart is one part at the left of the status bar.
type statusPart struct {
	group statusGroup
	text  string
	gone  bool
	// value and tip are the ID of a usage value and what its tooltip says.
	value, tip string
	// hint is the text of a hint without an action.
	hint footerItem
}

// statusCells is what a status bar holds: the parts at the left, first those of usage, and the marks at the right, each
// in the form of forms that pick names, -1 for none. With note the last mark is the one on a newer release.
type statusCells struct {
	usage []UsageValue
	parts []statusPart
	marks []StatusMark
	forms [][]string
	pick  []int
	note  bool
}

func (f *frameRun) statusCells(spec FrameSpec) *statusCells {
	l := &statusCells{usage: spec.Usage, marks: slices.Clone(spec.Status)}
	for _, v := range spec.Usage {
		name := v.Label
		if name == "" {
			name = v.Short
		}
		l.parts = append(l.parts, statusPart{group: statusUsage, text: f.usageText(v, true), value: v.ID, tip: strings.TrimSpace(name + " " + v.Text)})
	}
	for _, it := range f.footerItems(spec) {
		p := statusPart{group: statusText, text: f.styles.Render(StyleHint, it.group.Label), hint: it}
		if it.position {
			p.group = statusPosition
		}
		l.parts = append(l.parts, p)
	}
	slices.SortStableFunc(l.parts, func(a, b statusPart) int { return cmp.Compare(a.group, b.group) })
	var mark StatusMark
	if mark, l.note = f.updateMark(spec.Version); l.note {
		l.marks = append(l.marks, mark)
	}
	l.pick = make([]int, len(l.marks))
	for _, m := range l.marks {
		l.forms = append(l.forms, markForms(m))
	}
	return l
}

// steps are what gives way where the bar runs short, one after the other: the usage values but the last one, the longer
// forms of the marks, that value, the texts, the position, the word of the note, and the marks that need not stand.
func (l *statusCells) steps() []func() {
	var steps []func()
	step := func(s func()) { steps = append(steps, s) }
	drop := func(part int) { step(func() { l.parts[part].gone = true }) }
	usage := usageDropOrder(l.usage)
	last := max(len(usage)-1, 0)
	for _, i := range usage[:last] {
		drop(i)
	}
	var ranks [MarkAlways + 1][]int
	for i := range len(l.marks) - btoi(l.note) {
		rank := l.marks[i].Rank
		if rank > MarkAlways {
			rank = MarkNormal
		}
		ranks[rank] = append(ranks[rank], i)
	}
	for _, marks := range ranks {
		for depth := 1; depth < formDepth(l.forms, marks); depth++ {
			step(func() {
				for _, i := range marks {
					l.pick[i] = min(depth, len(l.forms[i])-1)
				}
			})
		}
	}
	for _, i := range usage[last:] {
		drop(i)
	}
	// Even a text a footer never drops gives way to a state.
	var texts []int
	for i := len(l.parts) - 1; i >= len(l.usage) && l.parts[i].group == statusText; i-- {
		texts = append(texts, i)
	}
	slices.SortStableFunc(texts, func(a, b int) int {
		_, rankA, dropA := l.parts[a].hint.dropOrder()
		_, rankB, dropB := l.parts[b].hint.dropOrder()
		return cmp.Or(btoi(dropB)-btoi(dropA), cmp.Compare(rankB, rankA))
	})
	for _, i := range texts {
		drop(i)
	}
	if at := slices.IndexFunc(l.parts, func(p statusPart) bool { return p.group == statusPosition }); at >= 0 {
		drop(at)
	}
	if l.note {
		step(func() { l.pick[len(l.pick)-1] = 1 })
	}
	for _, marks := range ranks[:MarkAlways] {
		for _, i := range slices.Backward(marks) {
			step(func() { l.pick[i] = -1 })
		}
	}
	return steps
}

// statusBar draws the status bar as one line of width cells: the usage values, the position and the texts at the left,
// the marks at the right end.
func (f *frameRun) statusBar(spec FrameSpec, width int) (string, []Target) {
	l := f.statusCells(spec)
	left, targets := f.statusParts(l.parts, spec.UsageAction)
	right := f.headerMarks(l.marks, l.forms, l.pick)
	for _, giveWay := range l.steps() {
		lead := right // without a part at the left no gap stands before the marks
		if left != "" {
			lead = f.headerLead(left, right)
		}
		if lipgloss.Width(lead) <= width {
			break
		}
		giveWay()
		left, targets = f.statusParts(l.parts, spec.UsageAction)
		right = f.headerMarks(l.marks, l.forms, l.pick)
	}
	start := max(width-lipgloss.Width(right), 0)
	// A mark the end of the line cuts takes clicks as far as it shows.
	for _, t := range f.markTargets(l.marks, l.forms, l.pick, start, noCut) {
		if r, ok := clipRect(t.Rect, width); ok {
			t.Rect = r
			targets = append(targets, t)
		}
	}
	return f.styles.Truncate(left+strings.Repeat(" ", max(start-lipgloss.Width(left), 0))+right, width), targets
}

// statusParts draws the parts that are left, with the targets of the usage values.
func (f *frameRun) statusParts(parts []statusPart, action ActionID) (string, []Target) {
	_, line, _ := f.styles.frameChars(false)
	var b strings.Builder
	var targets []Target
	x := 0
	var before *statusPart
	for i, p := range parts {
		if p.gone {
			continue
		}
		if before != nil {
			gap := usageGap
			if before.group != p.group {
				gap = " " + f.styles.Render(StyleBorder, line) + " "
			}
			b.WriteString(gap)
			x += lipgloss.Width(gap)
		}
		before = &parts[i]
		b.WriteString(p.text)
		width := lipgloss.Width(p.text)
		if p.group == statusUsage {
			t := Target{Rect: Rect{X: x, Width: width, Height: 1}, Tip: p.tip}
			if action != "" {
				t.Action, t.Item = action, p.value
			}
			targets = append(targets, t)
		}
		x += width
	}
	return b.String(), targets
}
