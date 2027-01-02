package tui

import (
	"slices"
	"strconv"
	"strings"
)

// The least width pieces keep for their text: what stands before it gives way below.
const (
	markdownMinText = 12
	markdownMinCell = 4
)

// markdownForm is what a layout depends on beside the text.
type markdownForm struct {
	width int
	marks markdownMarks
	ascii bool
}

func markdownFormOf(styles Styles, width int) markdownForm {
	f := markdownForm{width: max(width, 1), ascii: styles.charset != CharsetUnicode}
	switch {
	case !styles.hyperlinks(): // no attributes either
		f.marks = markdownMarksAll
	case styles.profile.Colorless():
		f.marks = markdownMarksCode
	}
	return f
}

// markdownSign names a character the drawing adds.
type markdownSign uint8

const (
	markdownThin markdownSign = iota
	markdownHeavy
	markdownThinCross
	markdownHeavyCross
	markdownUpright
	markdownQuote
	markdownDisc
	markdownRing
	markdownSquare
)

var markdownSigns = [...][2]string{
	markdownThin: {"─", "-"}, markdownHeavy: {"━", "="}, markdownThinCross: {"┼", "+"}, markdownHeavyCross: {"┿", "+"},
	markdownUpright: {"│", "|"}, markdownQuote: {"▌", ">"}, markdownDisc: {"•", "-"}, markdownRing: {"◦", "-"},
	markdownSquare: {"▪", "-"},
}

func (f markdownForm) sign(s markdownSign) string { return markdownSigns[s][b2i(f.ascii)] }

// markdownRow is one row of a piece. from is the place of its first character; a row without any has that of the next
// one, and none set. end says that no text of the piece stands below it.
type markdownRow struct {
	cells     []markdownCell
	from      int
	none, end bool
}

// markdownRows is a piece laid out: its rows, the number of its characters and where each ends in markdownFind.
type markdownRows struct {
	rows  []markdownRow
	count int
	ends  []int32
}

// layout lays out piece i in the width of f. Every cell of a row names its source byte; what the drawing adds has that
// of the text it belongs to, and the box of a task that of its "[".
func (d *markdownDoc) layout(i int, f markdownForm) *markdownRows {
	p := &d.pieces[i]
	out := &markdownRows{}
	fields := d.fields(i, f.marks)
	size := int32(0)
	for k, cells := range fields {
		size += int32(b2i(k > 0))
		for _, c := range cells {
			if c.at >= 0 {
				size += int32(len(strings.ToLower(c.text)))
				out.ends = append(out.ends, size)
			}
		}
	}
	out.count = len(out.ends)

	src := d.srcOf(i)
	first, rest := d.leads(i, f, true), d.leads(i, f, false)
	room := f.width - len(first)
	if p.gap {
		out.rows = append(out.rows, markdownRow{cells: d.gapLeads(i, f), none: true})
	}
	next := 0
	add := func(cells ...[]markdownCell) {
		row := markdownRow{cells: slices.Clone(first), from: next, none: true}
		first = rest
		for _, part := range cells {
			row.cells = append(row.cells, part...)
			for _, c := range part {
				if c.at >= 0 && row.none {
					row.from, row.none = c.at, false
				}
				next = max(next, c.at+1)
			}
		}
		out.rows = append(out.rows, row)
	}
	rule := func(sign markdownSign, cells int, role markdownRole) []markdownCell {
		return []markdownCell{addedCell(strings.Repeat(f.sign(sign), cells), cells, src, role)}
	}
	switch p.kind {
	case markdownRule:
		add(rule(markdownThin, room, markdownLine))
	case markdownHeading:
		level, role := p.block.Level, markdownTitle+markdownRole(p.block.Level)
		var lead []markdownCell
		// The lower levels have a line before them that gets shorter, the others one below.
		if n := 7 - level; level > 3 && room-n-1 >= markdownMinText {
			lead = append(rule(markdownHeavy, n, role), addedCell(" ", 1, src, markdownBody))
			room -= n + 1
		}
		widest := 1
		for _, cells := range wrapMarkdown(fields[0], room) {
			add(lead, cells)
			widest = max(widest, markdownWidth(cells))
			if lead != nil {
				lead = []markdownCell{addedCell(strings.Repeat(" ", 8-level), 8-level, src, markdownBody)}
			}
		}
		switch level {
		case 1:
			add(rule(markdownHeavy, room, role))
		case 2:
			add(rule(markdownThin, room, role))
		case 3:
			add(rule(markdownThin, widest, role))
		}
	case markdownInfo, markdownCode:
		var lead []markdownCell
		if room >= markdownMinText {
			lead = []markdownCell{addedCell(f.sign(markdownUpright), 1, src, markdownLine), addedCell(" ", 1, src, markdownBody)}
			if p.kind == markdownInfo {
				lead = []markdownCell{addedCell("  ", 2, src, markdownBody)}
			}
			room -= 2
		}
		for _, cells := range wrapMarkdown(fields[0], room) {
			add(lead, cells)
		}
	case markdownFront:
		d.layoutFront(p, fields, f, room, rule, add)
	case markdownTableRow:
		d.layoutRow(p, fields, f, room, rule, add)
	default:
		for _, cells := range wrapMarkdown(fields[0], room) {
			add(cells)
		}
	}
	for i := len(out.rows) - 1; i >= 0; i-- {
		out.rows[i].end = true
		if !out.rows[i].none {
			break
		}
	}
	return out
}

func addedCell(text string, cells, src int, role markdownRole) markdownCell {
	return markdownCell{text: text, cells: cells, at: markdownAdded, src: src, look: markdownLook{role: role}}
}

func markdownWidth(cells []markdownCell) int {
	w := 0
	for _, c := range cells {
		w += c.cells
	}
	return w
}

// leads are the columns of the quotes and list items before a row of piece i, one cell each. Where they leave too
// little room for the text, the outer ones go.
func (d *markdownDoc) leads(i int, f markdownForm, first bool) []markdownCell {
	return f.fitLeads(d.pieces[i].lead, func(l *markdownLead) []markdownCell {
		if first && l.start == i && !l.quote {
			return l.marker(f)
		}
		return l.column(f)
	})
}

// gapLeads are the columns before the blank row above piece i: what starts with the piece stands below it.
func (d *markdownDoc) gapLeads(i int, f markdownForm) []markdownCell {
	lead := d.pieces[i].lead
	for lead != nil && lead.start == i {
		lead = lead.parent
	}
	return f.fitLeads(lead, func(l *markdownLead) []markdownCell { return l.column(f) })
}

func (f markdownForm) fitLeads(lead *markdownLead, cellsOf func(*markdownLead) []markdownCell) []markdownCell {
	var parts [][]markdownCell
	n := 0
	most := max(f.width-markdownMinText, f.width/3)
	for l := lead; l != nil && (n == 0 || n+l.width <= most); l = l.parent {
		parts = append(parts, cellsOf(l))
		n += l.width
	}
	slices.Reverse(parts)
	cells := slices.Concat(parts...)
	return cells[max(len(cells)-most, 0):]
}

func (l *markdownLead) column(f markdownForm) []markdownCell {
	cells := make([]markdownCell, l.width)
	for k := range cells {
		cells[k] = addedCell(" ", 1, l.src, markdownBody)
	}
	if l.quote {
		cells[0] = addedCell(f.sign(markdownQuote), 1, l.src, markdownQuoteBar)
	}
	return cells
}

// marker is the column of the first row of a list item: its number or bullet, and its box.
func (l *markdownLead) marker(f markdownForm) []markdownCell {
	cells := l.column(f)
	text := l.markerText(f)
	at := l.width - 1 - len([]rune(text)) // to the right, as the numbers of a list line up
	for _, r := range text {
		cells[at] = markdownCell{text: string(r), cells: 1, at: markdownMarker, src: l.src, look: markdownLook{role: markdownBullet}, box: l.task != nil && at >= l.width-4}
		if l.task != nil && l.task.Checked && at >= l.width-4 {
			cells[at].look.role = markdownTicked
		}
		at++
	}
	return cells
}

func (l *markdownLead) markerText(f markdownForm) string {
	var parts []string
	if l.number >= 0 {
		parts = append(parts, strconv.Itoa(l.number)+".")
	}
	switch {
	case l.task != nil && l.task.Checked:
		parts = append(parts, "[x]")
	case l.task != nil:
		parts = append(parts, "[ ]")
	case l.number < 0:
		parts = append(parts, f.sign(markdownDisc+markdownSign(l.level%3)))
	}
	return strings.Join(parts, " ")
}

// markerOf is the marker of the list items piece i starts, behind the indent of those around them.
func (d *markdownDoc) markerOf(i int, f markdownForm) string {
	text := ""
	for l := d.pieces[i].lead; l != nil; l = l.parent {
		switch {
		case l.quote:
		case l.start == i:
			text = l.markerText(f) + " " + text
		case text != "":
			text = strings.Repeat(" ", l.width) + text
		}
	}
	return text
}

// wrapMarkdown breaks cells into rows of at most room cells; there is always one. A character wider than that is cut to
// question marks.
func wrapMarkdown(cells []markdownCell, room int) [][]markdownCell {
	room = max(room, 1)
	var out [][]markdownCell
	from := 0
	row := func(to int) {
		part, used := cells[from:to], markdownWidth(cells[from:to])
		for used > room && wrapClassOf(part[len(part)-1].text) == wrapBlank {
			used -= part[len(part)-1].cells
			part = part[:len(part)-1]
		}
		out = append(out, part)
		from = to
	}
	w := wordWrap{room: room}
	for i := range cells {
		c := &cells[i]
		if c.text == "\n" {
			row(i)
			from = i + 1
			w = wordWrap{room: room, from: i + 1, brk: i + 1}
			continue
		}
		if c.cells > room {
			c.text, c.cells = strings.Repeat("?", room), room
		}
		w.add(i, c.text, c.cells, row)
	}
	row(len(cells))
	return out
}
