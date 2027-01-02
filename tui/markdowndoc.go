package tui

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/markdown"
)

const (
	// markdownPieceBytes is about how much of a long line or a long plain paragraph one piece holds.
	markdownPieceBytes = 4096
	// markdownClusterBytes is the longest character drawn as one; the marks behind it are drawn as escapes.
	markdownClusterBytes = 256
)

type markdownKind uint8

const (
	markdownProse markdownKind = iota
	markdownHeading
	markdownInfo // what stands behind the fence of a code block
	markdownCode
	markdownPlain
	markdownRule
	markdownTableRow
	markdownRowSource // a table row too long for columns
	markdownFront     // a line of frontmatter
)

// markdownPiece is what is laid out at once: a paragraph, a heading, a line of code or a row of a table, or a part of
// one that is very long. A drawing lays out the pieces in sight only.
type markdownPiece struct {
	block *markdown.Block
	lead  *markdownLead
	kind  markdownKind
	gap   bool // a blank row stands above
	cont  bool // it goes on where the piece before ends
	// The piece holds n bytes from byte from of span, line or row idx of the block on.
	idx, from, n int
}

// markdownLead is a quote or a list item around pieces, which draws a column before them.
type markdownLead struct {
	parent *markdownLead
	quote  bool
	task   *markdown.Task
	number int // of an item of an ordered list, else -1
	level  int // of nested lists without numbers
	width  int
	start  int // the first piece inside
	src    int
}

// markdownDoc is a text in pieces, ready to be laid out in any width. It never changes, except that its owner may set
// colors and find.
type markdownDoc struct {
	src    string
	pieces []markdownPiece
	tables map[*markdown.Block]*markdownColumns
	colors map[*markdown.Block][][]textRun
	codes  []*markdown.Block
	fronts map[*markdown.Block]*markdownFrontBlock
	links  []markdownLinkAt
	// short are the links that do not repeat a target shown before, see addLinks.
	short map[*markdown.Link]bool
	found markdownFind
	gap   bool // the next piece stands apart from the one before
	tab   string
}

// markdownLinkAt is a link of the text and the piece it stands in.
type markdownLinkAt struct {
	link  *markdown.Link
	piece int
}

// newMarkdownDoc splits blocks, which come from src, into pieces.
func newMarkdownDoc(src string, blocks []markdown.Block) *markdownDoc {
	return newMarkdownDocTab(src, blocks, markdownTab)
}

// newMarkdownDocTab is newMarkdownDoc with what is drawn for a tab.
func newMarkdownDocTab(src string, blocks []markdown.Block, tab string) *markdownDoc {
	d := &markdownDoc{src: src, tab: tab, tables: map[*markdown.Block]*markdownColumns{}, short: map[*markdown.Link]bool{}}
	links := markdownLinks{spare: len(src), seen: map[string]bool{}}
	d.addBlocks(blocks, nil, true, &links)
	return d
}

func (d *markdownDoc) addBlocks(blocks []markdown.Block, lead *markdownLead, apart bool, links *markdownLinks) {
	for i := range blocks {
		b := &blocks[i]
		d.gap = d.gap || i > 0 && apart
		switch b.Kind {
		case markdown.KindHeading:
			d.addProse(b, lead, markdownHeading, links)
		case markdown.KindParagraph:
			d.addProse(b, lead, markdownProse, links)
		case markdown.KindQuote:
			d.addBlocks(b.Children, &markdownLead{parent: lead, quote: true, number: -1, width: 2, start: len(d.pieces), src: b.Start}, true, links)
		case markdown.KindList:
			d.addList(b, lead, links)
		case markdown.KindCode:
			if b.Language != "" {
				d.codes = append(d.codes, b)
			}
			if b.Info != "" {
				d.add(markdownPiece{block: b, lead: lead, kind: markdownInfo, n: len(b.Info)})
			}
			if b.Info == "" && len(b.Lines) == 0 {
				d.add(markdownPiece{block: b, lead: lead, kind: markdownCode})
			}
			d.addLines(b, lead, markdownCode)
		case markdown.KindRule:
			d.add(markdownPiece{block: b, lead: lead, kind: markdownRule})
		case markdown.KindTable:
			d.addTable(b, lead, links)
		case markdown.KindFrontmatter:
			d.addFront(b, lead)
		default:
			d.addLines(b, lead, markdownPlain)
		}
	}
}

func (d *markdownDoc) add(p markdownPiece) {
	p.gap, d.gap = d.gap && len(d.pieces) > 0, false
	d.pieces = append(d.pieces, p)
}

func (d *markdownDoc) addList(b *markdown.Block, lead *markdownLead, links *markdownLinks) {
	level := 0
	for l := lead; l != nil; l = l.parent {
		level += b2i(!l.quote && l.number < 0)
	}
	for i := range b.Children {
		item := &b.Children[i]
		l := &markdownLead{parent: lead, task: item.Task, number: -1, level: level, width: 2, start: len(d.pieces), src: item.Start}
		if b.Ordered {
			l.number, l.width = b.Number+i, len(strconv.Itoa(b.Number+len(b.Children)-1))+2
		}
		if l.task != nil {
			l.src, l.width = l.task.Offset, 4+b2i(b.Ordered)*l.width
		}
		d.gap = d.gap || i > 0 && !b.Tight
		d.addBlocks(item.Children, l, !b.Tight, links)
		if len(d.pieces) == l.start {
			d.add(markdownPiece{block: item, lead: l})
		}
	}
}

func (d *markdownDoc) addProse(b *markdown.Block, lead *markdownLead, kind markdownKind, links *markdownLinks) {
	size, plain := 0, true
	for i := range b.Inline {
		size += len(b.Inline[i].Text)
		plain = plain && b.Inline[i].Style == 0 && b.Inline[i].Link == nil
	}
	d.addLinks(b.Inline, links)
	p := markdownPiece{block: b, lead: lead, kind: kind, n: size}
	if !plain || size <= markdown.MaxInlineBytes {
		d.add(p)
		return
	}
	for i, from := 0, 0; i < len(b.Inline); p.cont = true {
		p.idx, p.from, p.n = i, from, 0
		for i < len(b.Inline) && p.n < markdownPieceBytes {
			rest := b.Inline[i].Text[from:]
			n := markdownCut(rest)
			p.n += n
			if n < len(rest) {
				from += n
				break
			}
			i, from = i+1, 0
		}
		d.add(p)
	}
}

func (d *markdownDoc) addLines(b *markdown.Block, lead *markdownLead, kind markdownKind) {
	d.pieces = slices.Grow(d.pieces, len(b.Lines))
	for i := range b.Lines {
		d.addLong(markdownPiece{block: b, lead: lead, kind: kind, idx: i}, b.Lines[i].Text)
	}
}

// addLong adds text in as many pieces as its length takes.
func (d *markdownDoc) addLong(p markdownPiece, text string) {
	for {
		p.n = markdownCut(text[p.from:])
		d.add(p)
		p.from += p.n
		if p.from == len(text) {
			return
		}
		p.cont = true
	}
}

func (d *markdownDoc) addTable(b *markdown.Block, lead *markdownLead, links *markdownLinks) {
	columns := newMarkdownColumns(len(b.Table.Align))
	d.tables[b] = columns
	for i, row := range b.Table.Rows {
		p := markdownPiece{block: b, lead: lead, kind: markdownTableRow, idx: i}
		if source := d.rowSource(row); len(source) > markdown.MaxInlineBytes {
			p.kind = markdownRowSource
			d.addLong(p, source)
			continue
		}
		for c := range row {
			d.addLinks(row[c].Inline, links)
		}
		d.add(p)
		columns.measure(d.fields(len(d.pieces)-1, markdownMarksAll))
	}
}

func (d *markdownDoc) rowSource(row []markdown.Cell) string {
	if len(row) == 0 {
		return ""
	}
	return d.src[row[0].Start:row[len(row)-1].End]
}

// markdownLinks bounds what the targets of links add to a text. Many links may name one long definition, so a target
// shown before is only repeated while spare bytes are left.
type markdownLinks struct {
	spare int
	seen  map[string]bool
}

// addLinks takes the links of spans, which stand in the next piece, and decides which stand without their target.
func (d *markdownDoc) addLinks(spans []markdown.Span, links *markdownLinks) {
	var last *markdown.Link
	for i := range spans {
		l := spans[i].Link
		if l == nil || l == last {
			continue
		}
		last = l
		d.links = append(d.links, markdownLinkAt{l, len(d.pieces)})
		target := l.Destination + "\n" + l.Title
		switch {
		case !links.seen[target]:
			links.seen[target] = true
		case links.spare < len(target):
			d.short[l] = true
		default:
			links.spare -= len(target)
		}
	}
}

// markdownCut is how much of text one piece takes: all of it, or about markdownPieceBytes up to a place between two
// characters, behind a blank where one is near.
func markdownCut(text string) int {
	if len(text) <= markdownPieceBytes {
		return len(text)
	}
	if i := strings.LastIndexByte(text[markdownPieceBytes/2:markdownPieceBytes], ' '); i >= 0 {
		if at := markdownPieceBytes/2 + i + 1; text[at] < utf8.RuneSelf {
			return at
		}
	}
	for i := markdownPieceBytes; i > markdownPieceBytes-markdownClusterBytes; i-- {
		if plainBoundary(text[i-1], text[i]) {
			return i
		}
		if before, _ := utf8.DecodeLastRuneInString(text[:i]); utf8.RuneStart(text[i]) && wideAlone(before) {
			if after, _ := utf8.DecodeRuneInString(text[i:]); wideAlone(after) {
				return i
			}
		}
	}
	at := 0
	for at < markdownPieceBytes {
		at += clusterLen(markdownWindow(text[at:]))
	}
	return at
}

// markdownWindow is as much of the start of s as its first character may take.
func markdownWindow(s string) string {
	if len(s) <= markdownClusterBytes {
		return s
	}
	n := markdownClusterBytes
	for n > markdownClusterBytes-utf8.UTFMax && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// srcOf is the first source byte of piece i.
func (d *markdownDoc) srcOf(i int) int {
	p := &d.pieces[i]
	b := p.block
	switch {
	case p.idx == 0 && p.from == 0:
		return b.Start
	case p.kind == markdownFront:
		return d.fronts[b].lines[p.idx].srcOf(p.from)
	case p.kind == markdownTableRow:
		return b.Table.Rows[p.idx][0].Start
	case p.kind == markdownRowSource:
		return b.Table.Rows[p.idx][0].Start + p.from
	case p.kind == markdownProse || p.kind == markdownHeading:
		return b.Inline[p.idx].Offset(p.from)
	}
	return b.Lines[p.idx].Offset(p.from)
}

// pieceAt is the last piece that starts at or before source byte off.
func (d *markdownDoc) pieceAt(off int) int {
	return max(sort.Search(len(d.pieces), func(i int) bool { return d.srcOf(i) > off })-1, 0)
}

// markdownFind is the drawn text of all pieces, folded, for a search. Piece i starts at starts[i]; a line break ends
// each piece the next one does not continue, and each cell of a table.
type markdownFind struct {
	text   string
	starts []int
}

func (d *markdownDoc) buildFind() markdownFind {
	var b strings.Builder
	starts := make([]int, len(d.pieces)+1)
	for i := range d.pieces {
		starts[i] = b.Len()
		for f, cells := range d.fields(i, markdownMarksNone) {
			if f > 0 {
				b.WriteByte('\n')
			}
			for _, c := range cells {
				b.WriteString(strings.ToLower(c.text))
			}
		}
		if i+1 < len(d.pieces) && !d.pieces[i+1].cont {
			b.WriteByte('\n')
		}
	}
	starts[len(d.pieces)] = b.Len()
	return markdownFind{b.String(), starts}
}

// matches appends the pieces in which a match of needle starts to hits.
func (f markdownFind) matches(needle string, hits []int) []int {
	piece := 0
	for at := 0; ; at = f.starts[piece+1] {
		i := strings.Index(f.text[at:], needle)
		if i < 0 {
			return hits
		}
		for at += i; f.starts[piece+1] <= at; {
			piece++
		}
		hits = append(hits, piece)
	}
}

// in marks the characters of piece i that belong to a match; ends are the ends of its characters in the folded text,
// counted from the start of the piece.
func (f markdownFind) in(i int, needle string, ends []int32) []bool {
	if needle == "" || len(f.starts) == 0 || len(ends) == 0 {
		return nil
	}
	start := f.starts[i]
	// A match may reach in from the piece before or out into the next one.
	from, to := max(start-len(needle)+1, 0), min(start+int(ends[len(ends)-1])+len(needle)-1, len(f.text))
	var mask []bool
	cell := 0
	for {
		k := strings.Index(f.text[from:to], needle)
		if k < 0 {
			return mask
		}
		a, b := from+k-start, from+k+len(needle)-start
		for cell < len(ends) && int(ends[cell]) <= a {
			cell++
		}
		for c := cell; c < len(ends) && (c == 0 || int(ends[c-1]) < b); c++ {
			if mask == nil {
				mask = make([]bool, len(ends))
			}
			mask[c] = true
		}
		from += k + len(needle)
	}
}
