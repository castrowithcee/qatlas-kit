package tui

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/markdown"
)

// markdownGap is the width of the line between two columns.
const markdownGap = 3

// markdownColumns is what the columns of a table need, measured once over all rows: their widest cell for each kind of
// marks, and their longest word.
type markdownColumns struct {
	widest [markdownMarksAll + 1][]int
	word   []int
}

func newMarkdownColumns(n int) *markdownColumns {
	c := &markdownColumns{word: make([]int, n)}
	for i := range c.widest {
		c.widest[i] = make([]int, n)
	}
	return c
}

// measure takes a row with all its marks.
func (c *markdownColumns) measure(row [][]markdownCell) {
	for i, cells := range row {
		var widths [markdownMarksAll + 1]int
		word := 0
		for _, cell := range cells {
			least := markdownMarksNone
			switch {
			case cell.at >= 0:
			case cell.text == "`":
				least = markdownMarksCode
			default:
				least = markdownMarksAll
			}
			for m := least; m <= markdownMarksAll; m++ {
				widths[m] += cell.cells
			}
			if word += cell.cells; wrapClassOf(cell.text) == wrapBlank {
				word = 0
			}
			c.word[i] = max(c.word[i], word)
		}
		for m, w := range widths {
			c.widest[m][i] = max(c.widest[m][i], w)
		}
	}
}

// fit shares room among the columns and reports whether a cell may wrap. A column gets its longest word before others
// get more than an equal share. It returns nil where the columns would get too narrow to read.
func (c *markdownColumns) fit(room int, marks markdownMarks) (widths []int, wraps bool) {
	widest := c.widest[marks]
	n := len(widest)
	room -= markdownGap * (n - 1)
	total := 0
	for _, w := range widest {
		total += max(w, 1)
	}
	widths = make([]int, n)
	if total <= room {
		for i, w := range widest {
			widths[i] = max(w, 1)
		}
		return widths, false
	}
	if room < markdownMinCell*n {
		return nil, true
	}
	share := func(level int) int {
		sum := 0
		for i, w := range widest {
			widths[i] = max(min(w, max(level, min(c.word[i], room/n))), 1)
			sum += widths[i]
		}
		return sum
	}
	low, high := 1, room
	for low < high {
		if mid := (low + high + 1) / 2; share(mid) <= room {
			low = mid
		} else {
			high = mid - 1
		}
	}
	rest := room - share(low)
	for i, w := range widest {
		if rest > 0 && widths[i] < w {
			widths[i]++
			rest--
		}
	}
	return widths, true
}

// layoutRow lays out a row of a table in columns, or each cell on rows of its own where the columns do not fit. Rows
// stand apart by a line where cells wrap.
func (d *markdownDoc) layoutRow(p *markdownPiece, fields [][]markdownCell, f markdownForm, room int,
	rule func(markdownSign, int, markdownRole) []markdownCell, add func(...[]markdownCell)) {
	widths, wraps := d.tables[p.block].fit(room, f.marks)
	line := func(sign, cross markdownSign) {
		if widths == nil {
			add(rule(sign, room, markdownLine))
			return
		}
		var cells []markdownCell
		for i, w := range widths {
			if i > 0 {
				cells = slices.Concat(cells, rule(sign, 1, markdownLine), rule(cross, 1, markdownLine), rule(sign, 1, markdownLine))
			}
			cells = append(cells, rule(sign, w, markdownLine)...)
		}
		add(cells)
	}
	if p.idx > 1 && wraps {
		line(markdownThin, markdownThinCross)
	}
	if widths == nil {
		for _, field := range fields {
			for _, cells := range wrapMarkdown(field, room) {
				add(cells)
			}
		}
	} else {
		d.layoutColumns(p, fields, f, widths, add)
	}
	if p.idx == 0 {
		line(markdownHeavy, markdownHeavyCross)
	}
}

func (d *markdownDoc) layoutColumns(p *markdownPiece, fields [][]markdownCell, f markdownForm, widths []int, add func(...[]markdownCell)) {
	columns := make([][][]markdownCell, len(fields))
	height := 1
	for i, field := range fields {
		columns[i] = wrapMarkdown(field, widths[i])
		height = max(height, len(columns[i]))
	}
	row := p.block.Table.Rows[p.idx]
	for y := range height {
		var cells []markdownCell
		pad := func(n, column int) {
			if n > 0 {
				cells = append(cells, addedCell(strings.Repeat(" ", n), n, row[column].Start, markdownBody))
			}
		}
		for i, column := range columns {
			if i > 0 {
				pad(1, i)
				cells = append(cells, addedCell(f.sign(markdownUpright), 1, row[i].Start, markdownLine))
				pad(1, i)
			}
			var part []markdownCell
			if y < len(column) {
				part = column[y]
			}
			rest := widths[i] - markdownWidth(part)
			left := 0
			switch p.block.Table.Align[i] {
			case markdown.AlignRight:
				left = rest
			case markdown.AlignCenter:
				left = rest / 2
			}
			pad(left, i)
			cells = append(cells, part...)
			if i < len(columns)-1 {
				pad(rest-left, i)
			}
		}
		add(cells)
	}
}
