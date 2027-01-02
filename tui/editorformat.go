package tui

import (
	"slices"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/markdown"
)

// formatAheadBytes is the least text behind an edit that is split anew once the blocks next to it do not meet those
// of the last split.
const formatAheadBytes = 4096

// editorFormat is the formatted display of an editor. It only draws the text of the model and never changes it: what
// it holds are the blocks of the last split, and an edit drops those it touches.
type editorFormat struct {
	on     bool
	active bool // shown, as of the last drawing
	// The blocks from byte srcFrom, the start of a line, to byte srcTo show their source: those of the selection at the
	// last drawing.
	srcFrom, srcTo int

	blocks []formatBlock
	// The offsets of the blocks from moved on lie by bytes further on than they say, so a key press does not move
	// every block behind it.
	moved, by int

	split              bool // the blocks are those of this text, but for its bytes from dirtyFrom to dirtyTo
	dirty              bool
	dirtyFrom, dirtyTo int
	// definitions says that the text may hold a link reference definition, which acts on the whole text.
	definitions bool
	ahead       int

	running    bool
	generation uint64 // of the loaded text
	edits      []formatEdit

	form  markdownForm
	kept  map[*markdownPiece][]markdownRow
	cells int
	// clicked says that the last press met formatted text: its block shows the source since, or its box was ticked.
	clicked bool
	// box is the "[" of the check box under the button held down, or 0.
	box int
}

// formatBlock is one of the lowest blocks of a text, such as a paragraph of a list item. It covers whole lines, and
// between two blocks lie blank lines only.
type formatBlock struct {
	start, end int
	doc        *markdownDoc // nil once its text was edited
	first, n   int          // its pieces in doc
	src        int          // where it starts in the text of doc
	// apart says that a block of the top level starts here behind a blank line or at the start of the text. From here on
	// a split depends on nothing before, but for link reference definitions.
	apart bool
}

// formatEdit is a replacement in a text of size bytes.
type formatEdit struct{ at, removed, inserted, size int }

// editorFormatted is the split of the text from byte from up to to of a revision.
type editorFormatted struct {
	editor               *Editor
	revision, generation uint64
	from, to             int
	whole, definitions   bool
	blocks               []formatBlock
}

// formatBlocks are the lowest blocks of d, which was made of blocks, with base added to their offsets.
func formatBlocks(d *markdownDoc, blocks []markdown.Block, base int) []formatBlock {
	out := make([]formatBlock, 0, len(blocks))
	piece := 0
	for k := range blocks {
		b := &blocks[k]
		first, end := len(out), b.Start
		for piece < len(d.pieces) && d.pieces[piece].block.Start < b.End {
			from, leaf := piece, d.pieces[piece].block
			for piece < len(d.pieces) && d.pieces[piece].block == leaf {
				d.pieces[piece].gap = false // the blank lines of the text stand as they are
				piece++
			}
			// A line that no block names, such as a lone ">", belongs to the block behind it.
			start := end
			if between := d.src[end:max(leaf.Start, end)]; between != "" {
				blank := len(between) - len(strings.TrimLeft(between, " \t\r\n"))
				if start += strings.LastIndexByte(between[:blank], '\n') + 1; blank == len(between) {
					start = leaf.Start
				}
			}
			end = max(leaf.End, start)
			out = append(out, formatBlock{start: base + start, end: base + end, doc: d, first: from, n: piece - from, src: start})
		}
		if len(out) == first {
			out = append(out, formatBlock{start: base + b.Start, doc: d, src: b.Start})
		}
		out[len(out)-1].end = base + b.End
		out[first].apart = k == 0 || blocks[k-1].End < b.Start
	}
	return out
}

func (f *editorFormat) start(i int) int { return f.blocks[i].start + b2i(i >= f.moved)*f.by }
func (f *editorFormat) end(i int) int   { return f.blocks[i].end + b2i(i >= f.moved)*f.by }

// behind is the first block that ends behind off, and from that starts behind it.
func (f *editorFormat) behind(off int) int {
	return sort.Search(len(f.blocks), func(i int) bool { return f.end(i) > off })
}

func (f *editorFormat) from(off int) int {
	return sort.Search(len(f.blocks), func(i int) bool { return f.start(i) > off })
}

// settle makes i the first block whose offsets lie by bytes further on.
func (f *editorFormat) settle(i int) {
	for ; f.by != 0 && f.moved < i; f.moved++ {
		f.blocks[f.moved].start += f.by
		f.blocks[f.moved].end += f.by
	}
	for ; f.by != 0 && f.moved > i; f.moved-- {
		f.blocks[f.moved-1].start -= f.by
		f.blocks[f.moved-1].end -= f.by
	}
	f.moved = i
}

// load forgets the text.
func (f *editorFormat) load() {
	f.blocks, f.moved, f.by, f.split, f.dirty, f.definitions, f.ahead = nil, 0, 0, false, false, false, 0
	f.generation++
	f.edits, f.srcFrom, f.srcTo, f.clicked, f.box = nil, 0, 0, false, 0
	f.forget()
}

func (f *editorFormat) forget() { f.kept, f.cells = nil, 0 }

// swap moves the blocks along before a text takes a replacement, and drops those it touches.
func (f *editorFormat) swap(edit formatEdit) {
	f.box = 0
	if f.running {
		f.edits = append(f.edits, edit)
	}
	at, end, shift := edit.at, edit.at+edit.removed, edit.inserted-edit.removed
	for _, p := range []*int{&f.srcFrom, &f.srcTo} {
		if *p >= end {
			*p += shift
		} else if *p > at {
			*p = at + edit.inserted
		}
	}
	if !f.split {
		return
	}
	if f.dirty {
		f.dirtyFrom, f.dirtyTo = min(f.dirtyFrom, at), max(f.dirtyTo, end)+shift
	} else {
		f.dirty, f.dirtyFrom, f.dirtyTo = true, at, at+edit.inserted
	}
	f.ahead = 0
	// What is added at the end of the text may go on with its last line.
	i, j := f.behind(min(at, edit.size-1)), f.from(end)
	f.settle(max(i, j))
	for k := i; k < j; k++ {
		b := &f.blocks[k]
		if b.doc = nil; b.start >= at {
			b.start = at + edit.inserted
		}
		b.end = max(b.end, end) + shift
	}
	f.by += shift
}

// anchor reports whether a split may start or meet the last one at block i.
func (f *editorFormat) anchor(i int) bool { return f.blocks[i].apart && f.blocks[i].doc != nil }

// window is the part of t to split anew: from a block before the edited bytes, whose first line none of them touches,
// to one behind them with another in between that the split has to meet.
func (f *editorFormat) window(t *chunkText) (from, to int) {
	if !f.split || f.definitions {
		return 0, t.size
	}
	f.dirtyFront(t)
	i := f.from(t.lineStart(t.lineAt(f.dirtyFrom))-1) - 1
	for i >= 0 && !f.anchor(i) {
		i--
	}
	if i >= 0 {
		from = f.start(i)
	}
	to = t.size
	met := false
	for i = f.from(f.dirtyTo); i < len(f.blocks); i++ {
		if !f.anchor(i) {
			continue
		}
		if met && f.start(i) >= f.dirtyTo+f.ahead {
			to = f.start(i)
			break
		}
		met = true
	}
	if to-from > t.size/2 {
		return 0, t.size
	}
	return from, to
}

// dirtyFront widens the edited bytes to all of the frontmatter an edit may have made or changed: a line far below
// the edit, or above it, decides what the first lines are.
func (f *editorFormat) dirtyFront(t *chunkText) {
	if !f.dirty || f.dirtyFrom >= markdown.MaxFrontmatterBytes || t.size < 3 || t.slice(0, 3) != "---" {
		return
	}
	end := markdown.FrontmatterEnd([]byte(t.slice(0, min(t.size, markdown.MaxFrontmatterBytes+1))))
	if end > 0 && f.dirtyFrom <= end {
		f.dirtyFrom, f.dirtyTo = 0, max(f.dirtyTo, end)
	}
}

// take puts the blocks of m in place of those it was split anew for. The rows kept go too: they would hold the document
// of the last split in memory.
func (f *editorFormat) take(m editorFormatted, size int) {
	f.forget()
	f.definitions = m.definitions
	switch {
	case m.whole:
		f.blocks, f.moved, f.by, f.split, f.dirty = m.blocks, len(m.blocks), 0, true, false
		return
	case m.definitions:
		return
	}
	i, j, blocks := f.from(m.from-1), len(f.blocks), m.blocks
	if m.to < size {
		if j = -1; !slices.ContainsFunc(blocks, func(b formatBlock) bool {
			if !b.apart || b.start <= f.dirtyTo {
				return false
			}
			k := f.behind(b.start)
			if k == len(f.blocks) || f.start(k) != b.start || !f.anchor(k) {
				return false
			}
			j = k
			return true
		}) {
			f.ahead = max(2*(m.to-f.dirtyTo), formatAheadBytes)
			return
		}
		n, _ := slices.BinarySearchFunc(blocks, f.start(j), func(b formatBlock, off int) int { return b.start - off })
		blocks = blocks[:n]
	}
	f.settle(j)
	f.blocks = slices.Replace(f.blocks, i, j, blocks...)
	f.moved = i + len(blocks)
	f.dirty, f.ahead = false, 0
}

// formats reports whether the text is small enough for the formatted display.
func (e *Editor) formats() bool { return e.m.text.size <= e.spec.MaxFormatBytes }

// Formatted reports whether the formatted display is switched on.
func (e *Editor) Formatted() bool { return e.format.on }

// SetFormatted switches the formatted display on or off. Only the drawing changes: the text, the cursor, the
// selection, the history and what counts as saved stay.
func (e *Editor) SetFormatted(on bool) { e.format.on = on }

// reformat returns the command that splits the text where it was edited since the last time.
func (e *Editor) reformat() tea.Cmd {
	f := &e.format
	if !f.on || f.running || f.split && !f.dirty || !e.formats() {
		return nil
	}
	f.running, f.edits = true, nil
	text, tab, highlight := e.m.text.frozen(), e.tab, e.spec.HighlightCode
	m := editorFormatted{editor: e, revision: e.m.revision(), generation: f.generation}
	m.from, m.to = f.window(text)
	m.whole = m.to-m.from == text.size
	return func() tea.Msg {
		src := text.slice(m.from, m.to)
		if m.definitions = strings.Contains(src, "]:"); m.definitions && !m.whole {
			return m
		}
		// Only a part from the first byte on may hold frontmatter.
		parse := markdown.Parse
		if m.from > 0 {
			parse = markdown.ParsePart
		}
		blocks := parse([]byte(src))
		d := newMarkdownDocTab(src, blocks, tab)
		if highlight != nil {
			d.colors = map[*markdown.Block][][]textRun{}
			for _, b := range d.codes {
				d.colors[b] = markdownColors(b, highlight)
			}
		}
		m.blocks = formatBlocks(d, blocks, m.from)
		return m
	}
}

// formatted takes the result of the command. That of the whole text also counts for a text edited meanwhile, but for
// the blocks edited; that of a part is dropped then, and the next Recolor asks again.
func (e *Editor) formatted(m editorFormatted) {
	f := &e.format
	edits := f.edits
	f.running, f.edits = false, nil
	if m.generation != f.generation || m.revision != e.m.revision() && !m.whole {
		return
	}
	e.keep(-1, func() {
		size := e.m.text.size
		from, to := f.srcFrom, f.srcTo
		f.take(m, size)
		for _, edit := range edits {
			f.swap(edit)
		}
		f.srcFrom, f.srcTo = from, to
	})
}
