package tui

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// wrapClass says where a row may break beside a character. The zero value keeps to its neighbours.
type wrapClass uint8

const (
	wrapBlank wrapClass = 1 << iota // a row breaks behind it
	wrapAlone                       // of a script without spaces between words, so a row breaks on both sides
	wrapOpen                        // never at the end of a row
	wrapClose                       // never at the start of a row
)

// wrapClassOf is the class of a character as it is drawn; a tab is its spaces.
func wrapClassOf(text string) wrapClass {
	if len(text) == 1 && text[0] < utf8.RuneSelf {
		return asciiWrapClass[text[0]]
	}
	r, _ := utf8.DecodeRuneInString(text)
	if isWrapBlank(r) && strings.TrimLeftFunc(text, isWrapBlank) == "" {
		return wrapBlank
	}
	return runeWrapClass(r)
}

// asciiWrapClass spares long texts the Unicode tables.
var asciiWrapClass = func() (class [utf8.RuneSelf]wrapClass) {
	for r := range rune(utf8.RuneSelf) {
		class[r] = runeWrapClass(r)
	}
	class[' '] = wrapBlank
	return class
}()

func runeWrapClass(r rune) wrapClass {
	class := wrapClass(0)
	if isWrapAlone(r) {
		class = wrapAlone
	}
	switch {
	case unicode.In(r, unicode.Ps, unicode.Pi):
		class |= wrapOpen
	case unicode.IsPunct(r), unicode.Is(unicode.Lm, r):
		class |= wrapClose
	}
	return class
}

// isWrapBlank reports whether r is a space other than those that forbid a break.
func isWrapBlank(r rune) bool {
	return r == ' ' || r > 0xa0 && r != 0x2007 && r != 0x202f && unicode.Is(unicode.Zs, r)
}

// isWrapAlone leaves out Hangul, whose words have spaces between them.
func isWrapAlone(r rune) bool {
	switch {
	case r < 0xe00, r >= 0xac00 && r <= 0xd7a3:
		return false
	case wideAlone(r), r >= 0x3000 && r <= 0x303f, r == 0x30fb, r == 0x30fc, r >= 0xff01 && r <= 0xff70:
		return true
	}
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Bopomofo, unicode.Yi, unicode.Thai,
		unicode.Lao, unicode.Khmer, unicode.Myanmar)
}

// wrapsBetween reports whether a row may break between two characters.
func wrapsBetween(before, after wrapClass) bool {
	if after&wrapBlank != 0 {
		return false
	}
	return before&wrapBlank != 0 || (before|after)&wrapAlone != 0 && before&wrapOpen == 0 && after&wrapClose == 0
}

// wordWrap finds where the rows of a line start, in one pass over its characters: a word that does not fit moves to
// the next row whole, one wider than a row is split between characters, and blanks hang over the end of their row
// instead of starting one. from and brk start as the place of the first character.
type wordWrap struct {
	room   int
	from   int // where the row starts
	used   int // its cells
	brk    int // the last place to break it, none where it is from
	behind int // its cells from brk on
	last   wrapClass
}

// add takes the next character, drawn as text in cells, and calls start for every row that starts by it.
func (w *wordWrap) add(at int, text string, cells int, start func(at int)) {
	class := wrapClassOf(text)
	if at > w.from && wrapsBetween(w.last, class) {
		w.brk, w.behind = at, 0
	}
	w.last = class
	if class&wrapBlank == 0 && w.used+cells > w.room {
		if w.brk > w.from {
			start(w.brk)
			w.from, w.used = w.brk, w.behind
		}
		if w.used+cells > w.room && at > w.from {
			start(at)
			w.from, w.used = at, 0
		}
	}
	w.used += cells
	w.behind += cells
}

// eachWrap calls start with the rune at which each row of s but the first starts.
func eachWrap(s string, width int, cellsOf func(rune) int, start func(at int)) {
	w := wordWrap{room: width}
	for i, at := 0, 0; i < len(s); {
		if c := s[i]; c >= ' ' && c < 0x7f && (i+1 == len(s) || s[i+1] < utf8.RuneSelf) {
			w.add(at, s[i:i+1], 1, start)
			i, at = i+1, at+1
			continue
		}
		n := clusterLen(s[i:])
		runes, cells := 0, 0
		for _, r := range s[i : i+n] {
			runes++
			cells += cellsOf(r)
		}
		w.add(at, s[i:i+n], cells, start)
		i, at = i+n, at+runes
	}
}

// wrapCount is the number of rows wrapRanges breaks s into, without its cost.
func wrapCount(s string, width int) int {
	n := 1
	if len(s) > width { // no character takes more cells than bytes
		eachWrap(s, width, runeCells, func(int) { n++ })
	}
	return n
}

// wrapRange is one row of a wrapped line: the runes from up to to. Those from shown on are blanks that hang over its
// end and are not drawn.
type wrapRange struct {
	from, to, shown int
}

// wrapRanges breaks runes into rows of at most width drawn cells; there is always at least one row.
func wrapRanges(runes []rune, width int) []wrapRange { return wrapRangesBy(runes, width, runeCells) }

// wrapRangesBy is wrapRanges with the number of cells a rune takes as cellsOf says.
func wrapRangesBy(runes []rune, width int, cellsOf func(rune) int) []wrapRange {
	out := []wrapRange{{to: len(runes)}}
	eachWrap(string(runes), width, cellsOf, func(at int) {
		out[len(out)-1].to = at
		out = append(out, wrapRange{from: at, to: len(runes)})
	})
	for i := range out {
		row, used := &out[i], 0
		for _, r := range runes[row.from:row.to] {
			used += cellsOf(r)
		}
		row.shown = row.to
		for used > width && row.shown > row.from && isWrapBlank(runes[row.shown-1]) {
			row.shown--
			used -= cellsOf(runes[row.shown])
		}
	}
	return out
}
