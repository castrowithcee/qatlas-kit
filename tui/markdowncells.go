package tui

import (
	"math"
	"strings"

	"github.com/castrowithcee/qatlas-kit/markdown"
)

// markdownCell is one drawn character, or what the drawing adds, and the source byte it stands for.
type markdownCell struct {
	text  string
	cells int
	at    int // its place among the characters of the piece, negative for what the drawing adds
	src   int
	look  markdownLook
	link  *markdown.Link
	box   bool // part of the check box of a list item
}

// markdownAdded is the place of what the drawing adds, such as a line or an indent, and markdownMarker that of the
// marker of a list item, which is copied with the item.
const (
	markdownAdded  = -1
	markdownMarker = -2
)

type markdownRole uint8

const (
	markdownBody  markdownRole = iota
	markdownTitle              // markdownTitle+n is a heading of level n
	_
	_
	_
	_
	_
	_
	markdownHead // the header of a table
	markdownLink
	markdownDim
	markdownLine
	markdownQuoteBar
	markdownBullet
	markdownTicked
	markdownSyntax // markdownSyntax+r is a section of code with TextRole r
)

type markdownLook struct {
	role  markdownRole
	style markdown.Style
}

// markdownMarks says which styles stand between their Markdown marks, because the terminal cannot show them.
type markdownMarks uint8

const (
	markdownMarksNone markdownMarks = iota
	markdownMarksCode
	markdownMarksAll
)

// markdownStyleMarks are the marks of the styles, from the outside in.
var markdownStyleMarks = [...]struct {
	style markdown.Style
	mark  string
}{{markdown.Bold, "**"}, {markdown.Italic, "*"}, {markdown.Strike, "~~"}, {markdown.Code, "`"}}

var markdownTab = strings.Repeat(" ", textTabCells)

// markdownWriter collects the characters of a piece.
type markdownWriter struct {
	cells []markdownCell
	at    int
	marks markdownMarks
	tab   string
}

func (w *markdownWriter) added(text string, src int, look markdownLook, link *markdown.Link) {
	w.cells = append(w.cells, markdownCell{text: text, cells: len(text), at: markdownAdded, src: src, look: look, link: link})
}

// write appends the characters of text; srcAt is the source byte behind a byte of it.
func (w *markdownWriter) write(text string, look markdownLook, link *markdown.Link, srcAt func(int) int) {
	for i := 0; i < len(text); w.at++ {
		n, drawn, cells := drawnCluster(markdownWindow(text[i:]), w.tab)
		w.cells = append(w.cells, markdownCell{text: drawn, cells: cells, at: w.at, src: srcAt(i), look: look, link: link})
		i += n
	}
}

// spans appends n bytes of spans from byte from of the first one on, with the target behind each link.
func (w *markdownWriter) spans(d *markdownDoc, spans []markdown.Span, from, n int, role markdownRole) {
	var style markdown.Style
	var link *markdown.Link
	var linkText strings.Builder
	end := 0
	turn := func(to markdown.Style, next *markdown.Link, src int) {
		look := markdownLook{role: markdownDim}
		for i := len(markdownStyleMarks) - 1; i >= 0; i-- {
			if m := markdownStyleMarks[i]; style&^to&m.style != 0 && w.marked(m.style) {
				w.added(m.mark, end, look, link)
			}
		}
		if next != link {
			if link != nil {
				w.write(markdownTarget(link, linkText.String(), d.short[link]), look, link, func(int) int { return end })
			}
			link = next
			linkText.Reset()
		}
		for _, m := range markdownStyleMarks {
			if to&^style&m.style != 0 && w.marked(m.style) {
				w.added(m.mark, src, look, link)
			}
		}
		style = to
	}
	for i := 0; i < len(spans) && n > 0; i++ {
		s := &spans[i]
		text := s.Text[from:]
		text = text[:min(len(text), n)]
		if s.Style != style || s.Link != link {
			turn(s.Style, s.Link, s.Start)
		}
		if s.Break {
			w.cells = append(w.cells, markdownCell{text: "\n", at: w.at, src: s.Start})
			w.at++
		} else {
			look := markdownLook{role, s.Style}
			if link != nil {
				if look.role = markdownLink; role != markdownBody {
					look.style |= markdown.Bold
				}
				linkText.WriteString(text)
			}
			w.write(text, look, link, func(k int) int { return s.Offset(from + k) })
		}
		n, from, end = n-len(text), 0, s.End
	}
	turn(0, nil, end)
}

func (w *markdownWriter) marked(s markdown.Style) bool {
	return w.marks == markdownMarksAll || w.marks == markdownMarksCode && s == markdown.Code
}

// markdownTarget is what stands behind the text of a link: its target, unless the text is the target, and its title.
func markdownTarget(l *markdown.Link, text string, short bool) string {
	to := l.Destination
	if to == text || to == "mailto:"+text {
		to = ""
	}
	switch {
	case short:
		return " (...)"
	case to == "" && l.Title == "":
		return ""
	case l.Title == "":
		return " (" + to + ")"
	case to == "":
		return ` ("` + l.Title + `")`
	}
	return " (" + to + ` "` + l.Title + `")`
}

// fields are the characters of piece i: one list, or for a table row one for each cell. But for what marks adds, they
// are the same in every width and look.
func (d *markdownDoc) fields(i int, marks markdownMarks) [][]markdownCell {
	p := &d.pieces[i]
	w := markdownWriter{marks: marks, tab: d.tab}
	switch p.kind {
	case markdownProse:
		w.spans(d, p.block.Inline[p.idx:], p.from, p.n, markdownBody)
	case markdownHeading:
		w.spans(d, p.block.Inline[p.idx:], p.from, p.n, markdownTitle+markdownRole(p.block.Level))
	case markdownInfo:
		first, _, _ := strings.Cut(d.src[p.block.Start:], "\n")
		at := strings.Index(first, p.block.Info)
		w.write(p.block.Info, markdownLook{role: markdownDim}, nil, func(k int) int { return p.block.Start + max(at, 0) + b2i(at >= 0)*k })
	case markdownCode, markdownPlain:
		if len(p.block.Lines) > 0 {
			d.line(&w, p)
		}
	case markdownRowSource:
		row := p.block.Table.Rows[p.idx]
		w.write(d.rowSource(row)[p.from:p.from+p.n], markdownLook{}, nil, func(k int) int { return row[0].Start + p.from + k })
	case markdownFront:
		return d.frontFields(&w, p)
	case markdownTableRow:
		role := markdownBody
		if p.idx == 0 {
			role = markdownHead
		}
		row := p.block.Table.Rows[p.idx]
		out := make([][]markdownCell, len(row))
		for c, from := range row {
			w.cells = nil
			w.spans(d, from.Inline, 0, math.MaxInt, role)
			out[c] = w.cells
		}
		return out
	}
	return [][]markdownCell{w.cells}
}

// line writes a line of a code block or a text block, a code block in its colours.
func (d *markdownDoc) line(w *markdownWriter, p *markdownPiece) {
	line := &p.block.Lines[p.idx]
	w.write(line.Text[p.from:p.from+p.n], markdownLook{}, nil, func(k int) int { return p.from + k })
	var runs []textRun
	if colors := d.colors[p.block]; p.idx < len(colors) {
		runs = colors[p.idx]
	}
	// The colours never divide a character, so a coloured text has the same places as a plain one.
	for i := range w.cells {
		c := &w.cells[i]
		for len(runs) > 0 && runs[0].end <= c.src {
			runs = runs[1:]
		}
		if len(runs) > 0 {
			c.look.role = markdownSyntax + markdownRole(runs[0].role)
		}
		c.src = line.Offset(c.src)
	}
}
