package markdown

import (
	"bytes"
	"sort"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	gtext "github.com/yuin/goldmark/text"
)

type converter struct {
	src    []byte
	starts []int // start of each line
}

func newConverter(src []byte) *converter {
	c := &converter{src: src}
	for i := 0; i < len(src); {
		c.starts = append(c.starts, i)
		n := bytes.IndexByte(src[i:], '\n')
		if n < 0 {
			break
		}
		i += n + 1
	}
	return c
}

func (c *converter) lineOf(pos int) int { return sort.SearchInts(c.starts, pos+1) - 1 }

func (c *converter) lineStart(line int) int {
	if line < len(c.starts) {
		return c.starts[line]
	}
	return len(c.src)
}

func (c *converter) blank(line int) bool {
	for _, b := range c.src[c.lineStart(line):c.lineStart(line+1)] {
		if b != ' ' && b != '\t' && b != '\r' && b != '\n' {
			return false
		}
	}
	return true
}

func (c *converter) place(b *Block, first, last int) {
	b.FirstLine, b.LastLine = first, last
	b.Range = Range{c.lineStart(first), c.lineStart(last + 1)}
}

// line returns the bytes [start, end) without their line end.
func (c *converter) line(start, end int) Line {
	if end > start && c.src[end-1] == '\n' {
		end--
		if end > start && c.src[end-1] == '\r' {
			end--
		}
	}
	return Line{Text: string(c.src[start:end]), Range: Range{start, end}}
}

func (c *converter) lines(segments *gtext.Segments) []Line {
	var lines []Line
	for i := range segments.Len() {
		s := segments.At(i)
		l := c.line(s.Start, s.Stop)
		if s.Padding > 0 {
			l.Text, l.Pad = string(bytes.Repeat([]byte(" "), s.Padding))+l.Text, s.Padding
		}
		lines = append(lines, l)
	}
	return lines
}

// gap appends the lines [from, to), which no node accounts for, as a text block unless they are blank.
func (c *converter) gap(from, to int, blocks []Block) []Block {
	for from < to && c.blank(from) {
		from++
	}
	for to > from && c.blank(to-1) {
		to--
	}
	if from == to {
		return blocks
	}
	b := Block{Kind: KindText}
	c.place(&b, from, to-1)
	b.Lines = c.sourceLines(from, to)
	return append(blocks, b)
}

func (c *converter) sourceLines(from, to int) []Line {
	lines := make([]Line, 0, to-from)
	for i := from; i < to; i++ {
		lines = append(lines, c.line(c.lineStart(i), c.lineStart(i+1)))
	}
	return lines
}

// blocks converts the children of parent, which lie in the lines [from, to). A block reaches to the line before
// the next one, so closing fences and underlines belong to it without the parser naming them.
func (c *converter) blocks(parent ast.Node, from, to int, top bool) []Block {
	var nodes []ast.Node
	var first []int
	var merged []bool
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		line := from
		if pos := n.Pos(); pos >= 0 && len(c.starts) > 0 {
			line = min(max(c.lineOf(pos), from), to-1)
		}
		// Two nodes on one line or out of order cannot be told apart: their lines become one text block.
		if k := len(first) - 1; k >= 0 && line <= first[k] {
			merged[k] = true
			continue
		}
		nodes, first, merged = append(nodes, n), append(first, line), append(merged, false)
	}
	if len(nodes) == 0 {
		if top {
			return c.gap(from, to, nil)
		}
		return nil
	}
	blocks := make([]Block, 0, len(nodes))
	if top {
		blocks = c.gap(from, first[0], blocks)
	}
	for i, n := range nodes {
		next := to
		if i+1 < len(nodes) {
			next = first[i+1]
		}
		last := next - 1
		for last > first[i] && c.blank(last) {
			last--
		}
		var b Block
		ok := !merged[i]
		if ok {
			b, ok = c.block(n, first[i], next)
		}
		if ok {
			// Blank lines at the end of an open code block are content.
			if k := len(b.Lines); k > 0 {
				last = max(last, min(c.lineOf(b.Lines[k-1].Start), next-1))
			}
			if k := len(b.Children); k > 0 {
				last = max(last, b.Children[k-1].LastLine)
			}
		} else {
			b = Block{Kind: KindText, Lines: c.sourceLines(first[i], last+1)}
		}
		c.place(&b, first[i], last)
		blocks = append(blocks, b)
	}
	return blocks
}

// block converts one node in the lines [from, to); false shows its source instead.
func (c *converter) block(n ast.Node, from, to int) (Block, bool) {
	switch n := n.(type) {
	case *ast.Paragraph, *ast.TextBlock:
		return Block{Kind: KindParagraph, Inline: c.inline(n)}, true
	case *ast.Heading:
		return Block{Kind: KindHeading, Level: n.Level, Inline: c.inline(n)}, true
	case *ast.ThematicBreak:
		return Block{Kind: KindRule}, true
	case *ast.Blockquote:
		return Block{Kind: KindQuote, Children: c.blocks(n, from, to, false)}, true
	case *ast.List:
		b := Block{Kind: KindList, Ordered: n.IsOrdered(), Tight: n.IsTight, Children: c.blocks(n, from, to, false)}
		if b.Ordered {
			b.Number = n.Start
		}
		return b, true
	case *ast.ListItem:
		return Block{Kind: KindListItem, Task: c.task(n), Children: c.blocks(n, from, to, false)}, true
	case *ast.FencedCodeBlock:
		b := Block{Kind: KindCode, Lines: c.lines(n.Lines())}
		if n.Info != nil {
			b.Info = resolve(n.Info.Segment.Value(c.src))
			b.Language = resolve(n.Language(c.src))
		} else if c.lineStart(from+1) == len(c.src) {
			// The parser misses an info of one byte at the end of the text.
			b.Info = string(bytes.Trim(c.src[len(c.src)-1:], "`~ \t\r\n"))
			b.Language = b.Info
		}
		return b, true
	case *ast.CodeBlock:
		return Block{Kind: KindCode, Lines: c.lines(n.Lines())}, true
	case *ast.HTMLBlock:
		lines := c.lines(n.Lines())
		if n.HasClosure() {
			lines = append(lines, c.line(n.ClosureLine.Start, n.ClosureLine.Stop))
		}
		return Block{Kind: KindText, Lines: lines}, true
	case *ast.LinkReferenceDefinition:
		return Block{Kind: KindText, Lines: c.lines(n.Lines())}, true
	case *east.Table:
		t, ok := c.table(n)
		return Block{Kind: KindTable, Table: t}, ok
	}
	return Block{}, false
}

func (c *converter) task(item *ast.ListItem) *Task {
	p := item.FirstChild()
	if p == nil || p.Lines() == nil || p.Lines().Len() == 0 {
		return nil
	}
	box, ok := p.FirstChild().(*east.TaskCheckBox)
	if !ok {
		return nil
	}
	s := p.Lines().At(0)
	i := bytes.IndexByte(s.Value(c.src), '[')
	if i < 0 {
		return nil
	}
	return &Task{Checked: box.IsChecked, Offset: s.Start + i - s.Padding}
}

// table converts a table; false if a row has more cells than the header, which the parser leaves out.
func (c *converter) table(n *east.Table) (*Table, bool) {
	t := &Table{}
	for _, a := range n.Alignments {
		align := AlignNone
		switch a {
		case east.AlignLeft:
			align = AlignLeft
		case east.AlignCenter:
			align = AlignCenter
		case east.AlignRight:
			align = AlignRight
		}
		t.Align = append(t.Align, align)
	}
	for r := n.FirstChild(); r != nil; r = r.NextSibling() {
		row := make([]Cell, 0, len(t.Align))
		end := r.Pos()
		for cell := r.FirstChild(); cell != nil; cell = cell.NextSibling() {
			out := Cell{Inline: c.inline(cell)}
			if cell.Lines().Len() > 0 {
				s := cell.Lines().At(0)
				out.Range = Range{s.Start, s.Stop}
				end = s.Stop
			} else {
				out.Range = Range{end, end}
			}
			row = append(row, out)
		}
		rest := c.src[end:c.lineStart(c.lineOf(end)+1)]
		if len(bytes.Trim(rest, " \t\r\n\v\f|")) > 0 {
			return nil, false
		}
		t.Rows = append(t.Rows, row)
	}
	return t, true
}
