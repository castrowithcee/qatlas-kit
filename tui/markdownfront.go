package tui

import (
	"strings"

	"github.com/castrowithcee/qatlas-kit/markdown"
)

// The width between the column of the names and that of the values, and the least width of the latter.
const (
	markdownFrontGap   = 2
	markdownFrontValue = 10
)

// markdownFrontBlock is frontmatter as it is drawn, one entry for each line of the source.
type markdownFrontBlock struct {
	lines []markdownFrontLine
	name  int // the cells of the widest name
}

type markdownFrontLine struct {
	name, value   markdown.Line
	fence         bool
	whole, remark bool // takes the whole width; is a comment
}

// srcOf is the source byte of the text from byte from of the value on; the line starts at its name.
func (l markdownFrontLine) srcOf(from int) int {
	switch {
	case l.fence:
		return l.value.Start
	case from == 0 && l.name.Text != "":
		return l.name.Start
	}
	return l.value.Offset(from)
}

func (d *markdownDoc) addFront(b *markdown.Block, lead *markdownLead) {
	front := &markdownFrontBlock{}
	add := func(l markdownFrontLine) {
		p := markdownPiece{block: b, lead: lead, kind: markdownFront, idx: len(front.lines)}
		front.lines = append(front.lines, l)
		d.addLong(p, l.value.Text)
	}
	if d.fronts == nil {
		d.fronts = map[*markdown.Block]*markdownFrontBlock{}
	}
	d.fronts[b] = front
	fence := func(l markdown.Line) { add(markdownFrontLine{value: markdown.Line{Range: l.Range}, fence: true}) }
	fence(b.Lines[0])
	if b.Entries == nil {
		for _, l := range b.Lines[1 : len(b.Lines)-1] {
			add(markdownFrontLine{value: l, whole: true})
		}
	}
	for _, e := range b.Entries {
		values := e.Value
		if e.Name.Text != "" {
			first := markdown.Line{Range: markdown.Range{Start: e.Name.End, End: e.Name.End}}
			// The first line of the value stands beside the name, also from the line below it.
			if len(values) > 0 {
				first, values = values[0], values[1:]
			}
			front.name = max(front.name, markdownTextWidth(e.Name.Text, d.tab))
			add(markdownFrontLine{name: e.Name, value: first})
		}
		for _, v := range values {
			add(markdownFrontLine{value: v, whole: e.Comment, remark: e.Comment})
		}
	}
	fence(b.Lines[len(b.Lines)-1])
}

func markdownTextWidth(s, tab string) int {
	width := 0
	for i := 0; i < len(s); {
		n, _, cells := drawnCluster(markdownWindow(s[i:]), tab)
		i, width = i+n, width+cells
	}
	return width
}

// frontFields are the name and the value of a line of frontmatter.
func (d *markdownDoc) frontFields(w *markdownWriter, p *markdownPiece) [][]markdownCell {
	l := &d.fronts[p.block].lines[p.idx]
	if p.from == 0 && l.name.Text != "" {
		w.write(l.name.Text, markdownLook{role: markdownHead}, nil, l.name.Offset)
	}
	name := w.cells
	w.cells = nil
	look := markdownLook{}
	if l.remark {
		look.role = markdownDim
	}
	w.write(l.value.Text[p.from:p.from+p.n], look, nil, func(k int) int { return l.value.Offset(p.from + k) })
	return [][]markdownCell{name, w.cells}
}

// layoutFront draws a line of frontmatter in two columns, or the value below its name where they do not fit.
func (d *markdownDoc) layoutFront(p *markdownPiece, fields [][]markdownCell, f markdownForm, room int,
	rule func(markdownSign, int, markdownRole) []markdownCell, add func(...[]markdownCell)) {
	front := d.fronts[p.block]
	l := &front.lines[p.idx]
	src := l.srcOf(p.from)
	space := func(n int) []markdownCell {
		if n <= 0 {
			return nil
		}
		return []markdownCell{addedCell(strings.Repeat(" ", n), n, src, markdownBody)}
	}
	column := min(front.name, max(room/2, 1))
	stacked := room-column-markdownFrontGap < markdownFrontValue
	switch {
	case l.fence:
		add(rule(markdownThin, room, markdownLine))
	case l.whole:
		for _, cells := range wrapMarkdown(fields[1], room) {
			add(cells)
		}
	case stacked:
		indent := 0
		if room >= markdownMinCell+markdownFrontGap {
			indent = markdownFrontGap
		}
		if len(fields[0]) > 0 {
			for _, cells := range wrapMarkdown(fields[0], room) {
				add(cells)
			}
		}
		if len(fields[1]) > 0 || len(fields[0]) == 0 {
			for _, cells := range wrapMarkdown(fields[1], room-indent) {
				add(space(indent), cells)
			}
		}
	default:
		var names [][]markdownCell
		if len(fields[0]) > 0 {
			names = wrapMarkdown(fields[0], column)
		}
		values := wrapMarkdown(fields[1], room-column-markdownFrontGap)
		for y := range max(len(names), len(values)) {
			var name, value []markdownCell
			if y < len(names) {
				name = names[y]
			}
			if y < len(values) {
				value = values[y]
			}
			pad := column - markdownWidth(name)
			if len(value) > 0 {
				pad += markdownFrontGap
			}
			add(name, space(pad), value)
		}
	}
}
