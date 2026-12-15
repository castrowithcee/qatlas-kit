package tui

import (
	"iter"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

const (
	// textChunkBytes is the size a chunk is split at. An edit rebuilds the chunks it touches and scans the table
	// of chunks, so its cost hardly depends on the size of the text or the length of a line.
	textChunkBytes = 4096
	// textClusterWindow is how far a cluster is searched for on both sides of an offset. Only a cluster longer
	// than that, or that many regional indicators in a row, is split where Unicode would not.
	textClusterWindow = 1024
)

// chunkText is an editable text as a table of immutable chunks. It keeps every byte as given, invalid UTF-8
// and NUL included. Offsets are bytes from the start; a line ends at "\n", a "\r" right before it belongs to
// the line break, and any other "\r" is a character of its line.
type chunkText struct {
	chunks []textChunk
	size   int
	breaks int
}

// textChunk never starts inside a valid UTF-8 sequence, so characters can be counted and read chunk by chunk.
type textChunk struct {
	s      string
	breaks int
	runes  int
}

func newChunkText(s string) *chunkText {
	t := &chunkText{size: len(s)}
	t.chunks = appendChunks(nil, s)
	for _, c := range t.chunks {
		t.breaks += c.breaks
	}
	return t
}

// appendChunks appends s in chunks of nearly the same size.
func appendChunks(out []textChunk, s string) []textChunk {
	for n := (len(s) + textChunkBytes - 1) / textChunkBytes; n > 0; n-- {
		piece := s
		if n > 1 {
			piece = s[:runeCut(s, (len(s)+n-1)/n)]
		}
		out = append(out, textChunk{s: piece, breaks: strings.Count(piece, "\n"), runes: utf8.RuneCountInString(piece)})
		s = s[len(piece):]
	}
	return out
}

// runeCut is the last offset up to n, which is less than the length of s, that splits no valid UTF-8 sequence.
func runeCut(s string, n int) int {
	for i := n; i > 0 && i > n-utf8.UTFMax; i-- {
		if utf8.RuneStart(s[i]) {
			return i
		}
	}
	return n
}

// frozen is the text as it is now for a command that reads it beside the typing. The chunks never change, so a
// table of its own is enough.
func (t *chunkText) frozen() *chunkText {
	return &chunkText{chunks: slices.Clone(t.chunks), size: t.size, breaks: t.breaks}
}

func (t *chunkText) String() string { return t.slice(0, t.size) }

// find is the chunk that holds the byte at off and the place in it; the end of the text is past the last one.
func (t *chunkText) find(off int) (chunk, at int) {
	for i := range t.chunks {
		if n := len(t.chunks[i].s); off >= n {
			off -= n
		} else {
			return i, off
		}
	}
	return len(t.chunks), 0
}

func (t *chunkText) slice(from, to int) string {
	if from >= to {
		return ""
	}
	i, a := t.find(from)
	if s := t.chunks[i].s; a+to-from <= len(s) {
		return s[a : a+to-from]
	}
	var b strings.Builder
	b.Grow(to - from)
	for b.Len() < to-from {
		s := t.chunks[i].s[a:]
		b.WriteString(s[:min(len(s), to-from-b.Len())])
		i, a = i+1, 0
	}
	return b.String()
}

// replace puts ins in place of the bytes from up to to.
func (t *chunkText) replace(from, to int, ins string) {
	i, a := t.find(from)
	j, b := t.find(to)
	mid := ins
	if a > 0 {
		mid = t.chunks[i].s[:a] + mid
	}
	if b > 0 {
		mid += t.chunks[j].s[b:]
		j++
	}
	if i > 0 && joinChunks(t.chunks[i-1].s, mid) {
		i--
		mid = t.chunks[i].s + mid
	}
	if j < len(t.chunks) && joinChunks(mid, t.chunks[j].s) {
		mid += t.chunks[j].s
		j++
	}
	for _, c := range t.chunks[i:j] {
		t.breaks -= c.breaks
	}
	fresh := appendChunks(nil, mid)
	for k := range fresh {
		if len(fresh) > 1 {
			// A chunk of its own, so one that stays does not keep all of a large insertion in memory.
			fresh[k].s = strings.Clone(fresh[k].s)
		}
		t.breaks += fresh[k].breaks
	}
	t.chunks = slices.Replace(t.chunks, i, j, fresh...)
	t.size += len(ins) - (to - from)
}

// joinChunks reports whether neighbours become one before they are split again: where one is so small that
// the table would grow without bound, or where a UTF-8 sequence may run across the border.
func joinChunks(left, right string) bool {
	return min(len(left), len(right)) < textChunkBytes/4 || !utf8.RuneStart(right[0])
}

// lines is the number of lines, at least one; a line break at the very end is followed by an empty line.
func (t *chunkText) lines() int { return t.breaks + 1 }

// lineAt is the line that holds off, counted from 0.
func (t *chunkText) lineAt(off int) int {
	i, at := t.find(off)
	line := 0
	for _, c := range t.chunks[:i] {
		line += c.breaks
	}
	if at > 0 {
		line += strings.Count(t.chunks[i].s[:at], "\n")
	}
	return line
}

// lineStart is where line starts; a line past the last one starts at the end of the text.
func (t *chunkText) lineStart(line int) int {
	if line <= 0 {
		return 0
	}
	off := 0
	for _, c := range t.chunks {
		if line > c.breaks {
			line -= c.breaks
			off += len(c.s)
			continue
		}
		for at := 0; ; {
			at += strings.IndexByte(c.s[at:], '\n') + 1
			if line--; line == 0 {
				return off + at
			}
		}
	}
	return t.size
}

// lineEnd is where the characters of line end, before its line break.
func (t *chunkText) lineEnd(line int) int {
	if line >= t.breaks {
		return t.size
	}
	end := t.lineStart(line+1) - 1
	if end > 0 && t.slice(end-1, end) == "\r" {
		end--
	}
	return end
}

// column is the number of characters, Unicode code points, between the start of the line and off.
func (t *chunkText) column(off int) int {
	return t.runesBefore(off) - t.runesBefore(t.lineStart(t.lineAt(off)))
}

func (t *chunkText) runesBefore(off int) int {
	i, at := t.find(off)
	n := 0
	for _, c := range t.chunks[:i] {
		n += c.runes
	}
	if at > 0 {
		n += utf8.RuneCountInString(t.chunks[i].s[:at])
	}
	return n
}

// cluster is the grapheme cluster that off lies inside; where off is a boundary, both ends are off.
func (t *chunkText) cluster(off int) (from, to int) { return clusterAt(t.size, t.slice, off) }

// clusterAt is cluster in a text of size bytes that slice reads.
func clusterAt(size int, slice func(from, to int) string, off int) (from, to int) {
	if off <= 0 {
		return 0, 0
	}
	if off >= size {
		return size, size
	}
	base := max(off-textClusterWindow, 0)
	s := slice(base, min(off+textClusterWindow, size))
	if base+len(s) < size {
		s = s[:runeCut(s, len(s)-1)]
	}
	// The search starts at a boundary that needs no context, so a long line is not read from its start.
	at := off - base
	i := at - 1
	for i > 0 && !plainBoundary(s[i-1], s[i]) {
		i--
	}
	if i == 0 && base > 0 {
		for i < utf8.UTFMax && i < at && !utf8.RuneStart(s[i]) {
			i++
		}
	}
	for i < at {
		n := clusterLen(s[i:])
		if i+n > at {
			return base + i, base + i + n
		}
		i += n
	}
	return off, off
}

// plainBoundary reports whether clusters always part between the bytes a and b.
func plainBoundary(a, b byte) bool {
	return a < utf8.RuneSelf && b < utf8.RuneSelf && !(a == '\r' && b == '\n')
}

// clusterLen is the length of the first grapheme cluster of s. A byte that is no valid UTF-8 is a cluster of
// its own; the segmentation would join one at the end of the text with its neighbours, a line break included.
func clusterLen(s string) int {
	if len(s) == 1 || plainBoundary(s[0], s[1]) {
		return 1
	}
	if r, n := utf8.DecodeRuneInString(s); r == utf8.RuneError && n == 1 {
		return 1
	}
	cluster, _ := ansi.FirstGraphemeCluster(s, ansi.GraphemeWidth)
	for i := 0; i < len(cluster); {
		r, n := utf8.DecodeRuneInString(cluster[i:])
		if r == utf8.RuneError && n == 1 {
			return i
		}
		i += n
	}
	return len(cluster)
}

// next and prev are the cluster boundaries after and before off; they stay at the ends of the text.
func (t *chunkText) next(off int) int {
	_, to := t.cluster(off + 1)
	return to
}

func (t *chunkText) prev(off int) int {
	from, _ := t.cluster(off - 1)
	return from
}

// runeClass tells words apart from the characters around them.
type runeClass uint8

const (
	classJoined runeClass = iota // belongs to the character before it, whatever that is
	classSpace
	classWord
	classOther
)

// asciiClass spares a very long word the Unicode tables.
var asciiClass = func() (class [utf8.RuneSelf]runeClass) {
	for r := range rune(utf8.RuneSelf) {
		switch {
		case unicode.IsSpace(r):
			class[r] = classSpace
		case r == '_', unicode.IsLetter(r), unicode.IsDigit(r):
			class[r] = classWord
		default:
			class[r] = classOther
		}
	}
	return class
}()

func classOf(r rune) runeClass {
	if r < utf8.RuneSelf {
		return asciiClass[r]
	}
	switch {
	case unicode.IsSpace(r):
		return classSpace
	case unicode.IsLetter(r), unicode.IsNumber(r):
		return classWord
	case unicode.In(r, unicode.M, unicode.Cf):
		return classJoined
	}
	return classOther
}

// wordRight is the end of the word at or after off: spaces are skipped, then a run of letters, digits and
// underscores or a run of other characters. It stops at the end of the line, and from there steps over the
// line break only.
func (t *chunkText) wordRight(off int) int {
	end := t.lineEnd(t.lineAt(off))
	if off >= end {
		return t.next(off)
	}
	run := classSpace
	for at, r := range t.runesFrom(off) {
		if at >= end {
			break
		}
		switch c := classOf(r); {
		case c == classJoined || c == run:
		case run == classSpace:
			run = c
		default:
			_, to := t.cluster(at)
			return to
		}
	}
	return end
}

// wordLeft is the start of the word at or before off, the mirror image of wordRight.
func (t *chunkText) wordLeft(off int) int {
	start := t.lineStart(t.lineAt(off))
	if off <= start {
		return t.prev(off)
	}
	run, word := classSpace, off
	for at, r := range t.runesBack(off) {
		if at < start {
			break
		}
		switch c := classOf(r); {
		case c == classJoined:
			continue
		case run == classSpace:
			run = c
		case c != run:
			from, _ := t.cluster(word)
			return from
		}
		word = at
	}
	return start
}

// runesFrom yields the characters from off on with their offsets.
func (t *chunkText) runesFrom(off int) iter.Seq2[int, rune] {
	return func(yield func(int, rune) bool) {
		i, at := t.find(off)
		base := off - at
		for ; i < len(t.chunks); i++ {
			s := t.chunks[i].s
			for at < len(s) {
				r, n := utf8.DecodeRuneInString(s[at:])
				if !yield(base+at, r) {
					return
				}
				at += n
			}
			base, at = base+len(s), 0
		}
	}
}

// runesBack yields the characters before off with their offsets, the nearest first.
func (t *chunkText) runesBack(off int) iter.Seq2[int, rune] {
	return func(yield func(int, rune) bool) {
		i, at := t.find(off)
		for base := off - at; ; at = len(t.chunks[i].s) {
			for at > 0 {
				r, n := utf8.DecodeLastRuneInString(t.chunks[i].s[:at])
				at -= n
				if !yield(base+at, r) {
					return
				}
			}
			if i--; i < 0 {
				return
			}
			base -= len(t.chunks[i].s)
		}
	}
}
