package tui

import (
	"errors"
	"math/bits"
	"regexp"
	"regexp/syntax"
	"strings"
	"unicode/utf8"
)

// editorMatchBatch is how many matches of a line are found at once, so a line of nothing but matches takes no
// memory for all of them.
const editorMatchBatch = 4096

// editorPattern finds what the search field holds, always within one line, which is all the text it sees.
type editorPattern struct {
	re *regexp.Regexp
	// rest goes on behind a match: it takes the character before it, so that "^" and "\b" see that character,
	// and then matches as re. Literal text looks at no neighbour and needs none.
	rest *regexp.Regexp
	src  string
}

// editorPatternError says why a search text is no pattern: a text of the catalog and the part it names.
type editorPatternError struct {
	id   TextID
	part string
}

func (e *editorPatternError) Error() string { return string(e.id) + " " + e.part }

// newEditorPattern compiles the search text. Without isRegexp it stands for itself.
func newEditorPattern(text string, isRegexp, matchCase bool) (*editorPattern, error) {
	src := text
	if !isRegexp {
		src = regexp.QuoteMeta(text)
	} else if tree, err := syntax.Parse(text, syntax.Perl); err != nil {
		return nil, patternError(err)
	} else if namesLineBreak(tree) {
		return nil, &editorPatternError{id: TextEditorPatternLines}
	}
	if !matchCase {
		src = "(?i:" + src + ")"
	}
	re, err := regexp.Compile(src)
	if err != nil {
		return nil, patternError(err)
	}
	p := &editorPattern{re: re, src: src}
	if isRegexp {
		if p.rest, err = regexp.Compile(`\A(?s:.)|(?:` + src + `)`); err != nil {
			return nil, patternError(err)
		}
	}
	return p, nil
}

// namesLineBreak reports whether a part of the pattern is a line break, which no match holds.
func namesLineBreak(re *syntax.Regexp) bool {
	if re.Op == syntax.OpLiteral {
		for _, r := range re.Rune {
			if r == '\n' {
				return true
			}
		}
	}
	for _, sub := range re.Sub {
		if namesLineBreak(sub) {
			return true
		}
	}
	return false
}

func patternError(err error) error {
	out := &editorPatternError{id: TextEditorPatternInvalid}
	var bad *syntax.Error
	if !errors.As(err, &bad) {
		return out
	}
	named := true
	switch bad.Code {
	case syntax.ErrMissingParen:
		out.id, named = TextEditorPatternOpen, false
	case syntax.ErrUnexpectedParen:
		out.id, named = TextEditorPatternClose, false
	case syntax.ErrMissingBracket:
		out.id, named = TextEditorPatternBracket, false
	case syntax.ErrMissingRepeatArgument, syntax.ErrInvalidRepeatOp:
		out.id = TextEditorPatternRepeat
	case syntax.ErrInvalidRepeatSize, syntax.ErrLarge, syntax.ErrNestingDepth:
		out.id, named = TextEditorPatternLarge, false
	case syntax.ErrInvalidEscape:
		out.id = TextEditorPatternEscape
	case syntax.ErrTrailingBackslash:
		out.id, named = TextEditorPatternBackslash, false
	case syntax.ErrInvalidCharRange, syntax.ErrInvalidCharClass:
		out.id = TextEditorPatternRange
	case syntax.ErrInvalidNamedCapture, syntax.ErrInvalidPerlOp:
		out.id = TextEditorPatternGroup
	default:
		named = false
	}
	if named {
		out.part = bad.Expr
	}
	return out
}

// each calls f for every match of line in order until it returns false, as regexp finds them one after the
// other, but for those that would split a character as it is drawn. The indexes are those of
// FindAllStringSubmatchIndex; without groups only the first two are given.
func (p *editorPattern) each(line string, groups bool, f func(m []int) bool) bool {
	base, re := 0, p.re
	for {
		var found [][]int
		if groups {
			found = re.FindAllStringSubmatchIndex(line[base:], editorMatchBatch)
		} else {
			found = re.FindAllStringIndex(line[base:], editorMatchBatch)
		}
		end := 0
		for i, m := range found {
			// The character before the rest, or an empty match right behind the last one.
			if i == 0 && base > 0 && (p.rest != nil || m[1] == 0) {
				continue
			}
			for k := range m {
				if m[k] >= 0 {
					m[k] += base
				}
			}
			end = m[1]
			if whole(line, m[0]) && whole(line, m[1]) && !f(m) {
				return false
			}
		}
		if len(found) < editorMatchBatch {
			return true
		}
		base = end
		if p.rest != nil {
			_, n := utf8.DecodeLastRuneInString(line[:end])
			base, re = end-n, p.rest
		}
	}
}

// whole reports whether off is the boundary of a grapheme cluster of line.
func whole(line string, off int) bool {
	if off == 0 || off == len(line) || plainBoundary(line[off-1], line[off]) {
		return true
	}
	from, _ := clusterAt(len(line), func(from, to int) string { return line[from:to] }, off)
	return from == off
}

// groupsAt are the groups of the match of line that starts at from.
func (p *editorPattern) groupsAt(line string, from int) []int {
	if from == 0 {
		return p.re.FindStringSubmatchIndex(line)
	}
	_, n := utf8.DecodeLastRuneInString(line[:from])
	re, err := regexp.Compile(`\A(?s:.)(?:` + p.src + `)`)
	if err != nil {
		return nil
	}
	m := re.FindStringSubmatchIndex(line[from-n:])
	for k := range m {
		if m[k] >= 0 {
			m[k] += from - n
		}
	}
	if m != nil {
		m[0] = from
	}
	return m
}

// editorTemplate is the replacement text in parts: literal text, and groups of the match.
type editorTemplate []editorTemplatePart

type editorTemplatePart struct {
	text  string
	group int // the group to insert, -1 for text
}

// newTemplate reads a replacement text. In a regular expression "$1", "${1}", "$name" and "${name}" stand for a group
// and "$$" for "$"; digits without braces end the number, so "$1x" is group 1 before an x. It returns the name
// of a group the pattern does not have.
func (p *editorPattern) newTemplate(text string) (out editorTemplate, unknown string) {
	add := func(text string, group int) { out = append(out, editorTemplatePart{text, group}) }
	if p.rest == nil {
		add(text, -1)
		return out, ""
	}
	for text != "" {
		before, after, found := strings.Cut(text, "$")
		if before != "" {
			add(before, -1)
		}
		if text = after; !found {
			break
		}
		if strings.HasPrefix(text, "$") {
			add("$", -1)
			text = text[1:]
			continue
		}
		name, rest := groupName(text)
		if name == "" {
			add("$", -1)
			continue
		}
		group := p.re.SubexpIndex(name)
		if name[0] >= '0' && name[0] <= '9' {
			group = 0
			for _, c := range name {
				if group = group*10 + int(c-'0'); c < '0' || c > '9' || group > p.re.NumSubexp() {
					return nil, name
				}
			}
		}
		if group < 0 {
			return nil, name
		}
		add("", group)
		text = rest
	}
	return out, ""
}

// groupName is the name of a group at the start of text, behind its "$", and what follows it.
func groupName(text string) (name, rest string) {
	if strings.HasPrefix(text, "{") {
		name, rest, ok := strings.Cut(text[1:], "}")
		if !ok {
			return "", text
		}
		return name, rest
	}
	digit := func(c byte) bool { return c >= '0' && c <= '9' }
	word := func(c byte) bool { return digit(c) || c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
	in := word
	if text != "" && digit(text[0]) {
		in = digit
	}
	n := 0
	for n < len(text) && in(text[n]) {
		n++
	}
	return text[:n], text[n:]
}

// expand is the replacement for the match m of line.
func (t editorTemplate) expand(line string, m []int) string {
	if len(t) == 1 && t[0].group < 0 {
		return t[0].text
	}
	var b strings.Builder
	for _, part := range t {
		if part.group < 0 {
			b.WriteString(part.text)
		} else if i := 2 * part.group; i+1 < len(m) && m[i] >= 0 {
			b.WriteString(line[m[i]:m[i+1]])
		}
	}
	return b.String()
}

// matchSet holds the matches of a text as three bits for each of its offsets, so its size depends on the text
// alone. Matches do not overlap and no two start at the same offset.
type matchSet struct {
	start, end []uint64 // the ends of the matches that are not empty
	empty      []uint64
}

func newMatchSet(size int) *matchSet {
	n := size/64 + 1 // the end of the text is an offset too
	return &matchSet{make([]uint64, n), make([]uint64, n), make([]uint64, n)}
}

func (s *matchSet) add(from, to int) {
	if from == to {
		s.empty[from/64] |= 1 << (from % 64)
		return
	}
	s.start[from/64] |= 1 << (from % 64)
	s.end[to/64] |= 1 << (to % 64)
}

// next is the first match that starts at off or later.
func (s *matchSet) next(off int) (from, to int, ok bool) {
	for i := max(off, 0) / 64; i < len(s.start); i++ {
		w := s.start[i] | s.empty[i]
		if i == off/64 {
			w &= ^uint64(0) << (off % 64)
		}
		if w != 0 {
			from = i*64 + bits.TrailingZeros64(w)
			return from, s.endOf(from), true
		}
	}
	return 0, 0, false
}

// prev is the last match that starts before off.
func (s *matchSet) prev(off int) (from, to int, ok bool) {
	off = min(off, len(s.start)*64)
	for i := (off+63)/64 - 1; i >= 0; i-- {
		w := s.start[i] | s.empty[i]
		if rest := off - i*64; rest < 64 {
			w &= 1<<rest - 1
		}
		if w != 0 {
			from = i*64 + 63 - bits.LeadingZeros64(w)
			return from, s.endOf(from), true
		}
	}
	return 0, 0, false
}

func (s *matchSet) endOf(from int) int {
	if s.empty[from/64]>>(from%64)&1 != 0 {
		return from
	}
	for i := from / 64; i < len(s.end); i++ {
		w := s.end[i]
		if i == from/64 {
			w &= ^uint64(1) << (from % 64)
		}
		if w != 0 {
			return i*64 + bits.TrailingZeros64(w)
		}
	}
	return from
}

// before is the number of matches that start before off.
func (s *matchSet) before(off int) int {
	n := 0
	for i := range min(off/64, len(s.start)) {
		n += bits.OnesCount64(s.start[i] | s.empty[i])
	}
	if i := off / 64; i < len(s.start) {
		n += bits.OnesCount64((s.start[i] | s.empty[i]) & (1<<(off%64) - 1))
	}
	return n
}

func (s *matchSet) count() int { return s.before(len(s.start) * 64) }

// clear forgets the matches from from up to to, both included.
func (s *matchSet) clear(from, to int) {
	for _, set := range [][]uint64{s.start, s.end, s.empty} {
		for i := from / 64; i <= to/64; i++ {
			mask := ^uint64(0)
			if i == from/64 {
				mask <<= from % 64
			}
			if i == to/64 {
				mask &= ^uint64(0) >> (63 - to%64)
			}
			set[i] &^= mask
		}
	}
}

// swap moves the matches behind a replacement at at along in a text that has size bytes after it.
func (s *matchSet) swap(at, removed, inserted, size int) {
	for _, set := range []*[]uint64{&s.start, &s.end, &s.empty} {
		out := make([]uint64, size/64+1)
		n := at / 64
		copy(out, (*set)[:n])
		out[n] = (*set)[n] & (1<<(at%64) - 1)
		for src, dst := at+removed, at+inserted; dst <= size; {
			out[dst/64] |= bitsFrom(*set, src) << (dst % 64)
			step := 64 - dst%64
			src, dst = src+step, dst+step
		}
		*set = out
	}
}

// bitsFrom are the 64 bits from bit i on.
func bitsFrom(set []uint64, i int) uint64 {
	var w uint64
	if k := i / 64; k < len(set) {
		w = set[k] >> (i % 64)
		if k+1 < len(set) && i%64 > 0 {
			w |= set[k+1] << (64 - i%64)
		}
	}
	return w
}
