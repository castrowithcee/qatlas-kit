package tui

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	listItemPattern  = regexp.MustCompile(`^([ \t]*)([-*+]|([0-9]{1,9})([.)]))([ \t]+)(\[[ xX]\](?:[ \t]+|$))?`)
	listBreakPattern = regexp.MustCompile(`^[ \t]*((\*[ \t]*){3,}|(-[ \t]*){3,}|(_[ \t]*){3,})$`)
)

// listItem is the start of a line that is an item of a Markdown list.
type listItem struct {
	indent string
	marker string // the bullet, or the delimiter behind the number
	space  string
	digits int // 0 for a bullet
	number int
	box    bool
	prefix int // the bytes before the content
}

func parseListItem(line string) (listItem, bool) {
	m := listItemPattern.FindStringSubmatch(line)
	if m == nil || listBreakPattern.MatchString(line) {
		return listItem{}, false
	}
	it := listItem{indent: m[1], marker: m[2], space: m[5], box: m[6] != "", prefix: len(m[0])}
	if m[3] != "" {
		it.marker, it.digits = m[4], len(m[3])
		it.number, _ = strconv.Atoi(m[3])
	}
	return it, true
}

// listLines are the lines of the text without their line breaks, and where each starts.
type listLines struct {
	lines  []string
	starts []int
}

func (e *Editor) listLines() listLines {
	l := listLines{lines: strings.Split(e.m.text.String(), "\n")}
	l.starts = make([]int, len(l.lines))
	at := 0
	for i, line := range l.lines {
		l.starts[i] = at
		at += len(line) + 1
		l.lines[i] = strings.TrimSuffix(line, "\r")
	}
	return l
}

func (e *Editor) listLine(line int) string {
	return e.m.text.slice(e.m.text.lineStart(line), e.m.text.lineEnd(line))
}

func blankLine(line string) bool { return strings.TrimLeft(line, " \t") == "" }

// inList reports whether a line that is not blank can belong to a list: an item or an indented continuation.
func inList(line string) bool {
	_, ok := parseListItem(line)
	return ok || line != "" && (line[0] == ' ' || line[0] == '\t')
}

// bridges reports whether line carries a list on across blank lines. An item numbered 1 starts a new one.
func bridges(line string) bool {
	it, ok := parseListItem(line)
	if ok && (it.indent != "" || it.digits == 0 || it.number != 1) {
		return true
	}
	return !ok && inList(line)
}

// block is the range of lines of the list around the lines first to last.
func (l listLines) block(first, last int) (from, to int) {
	for from = first; from > 0; {
		k := from - 1
		for k > 0 && blankLine(l.lines[k]) {
			k--
		}
		if blankLine(l.lines[k]) || !inList(l.lines[k]) || k < from-1 && !bridges(l.lines[from]) {
			break
		}
		from = k
	}
	for to = last; to < len(l.lines)-1; {
		k := to + 1
		for k < len(l.lines)-1 && blankLine(l.lines[k]) {
			k++
		}
		if blankLine(l.lines[k]) || !inList(l.lines[k]) || k > to+1 && !bridges(l.lines[k]) {
			break
		}
		to = k
	}
	return from, to
}

// listEntry is a line of the list as it will be after the edit.
type listEntry struct {
	line  string
	orig  int  // the line in the text before the edit, -1 for a new one
	moved bool // its level changes
}

// numberList gives the number every ordered item of entries has to carry. A level counts on from its first
// item, which keeps its number unless it or the item above it changes its level; then it starts at 1.
func (e *Editor) numberList(entries []listEntry) []int {
	type level struct {
		width, number int
		kind          string
		moved         bool
	}
	numbers := make([]int, len(entries))
	var stack []level
	blank := false
	for i, entry := range entries {
		if blankLine(entry.line) {
			blank = true
			continue
		}
		if !inList(entry.line) || blank && !bridges(entry.line) {
			stack = stack[:0]
		}
		blank = false
		it, ok := parseListItem(entry.line)
		if !ok {
			continue
		}
		width := 0
		for _, r := range it.indent {
			if r == '\t' {
				width += e.spec.TabWidth - width%e.spec.TabWidth
			} else {
				width++
			}
		}
		for len(stack) > 0 && stack[len(stack)-1].width > width {
			stack = stack[:len(stack)-1]
		}
		kind := it.marker
		if it.digits > 0 {
			kind = "1" + it.marker
		}
		next := level{width: width, number: it.number, kind: kind, moved: entry.moved}
		sibling := len(stack) > 0 && stack[len(stack)-1].width == width
		below := len(stack)
		if sibling {
			below--
		}
		switch {
		case sibling && stack[below].kind == kind:
			next.number = stack[below].number + 1
		case entry.moved || below > 0 && stack[below-1].moved:
			next.number = 1
		}
		stack = append(stack[:below], next)
		numbers[i] = next.number
	}
	return numbers
}

// renumbered are the replacements that give the lines of the text in entries their new numbers.
func (l listLines) renumbered(entries []listEntry, numbers []int) []editorReplacement {
	var all []editorReplacement
	for i, entry := range entries {
		if entry.orig < 0 {
			continue
		}
		it, ok := parseListItem(l.lines[entry.orig])
		if !ok || it.digits == 0 || it.number == numbers[i] {
			continue
		}
		at := l.starts[entry.orig] + len(it.indent)
		all = append(all, editorReplacement{at, at + it.digits, strconv.Itoa(numbers[i])})
	}
	return all
}

// listBreak runs enter in a list item behind its marker and reports whether the cursor was there. It continues
// the list, or on an empty item leads one level out and ends the list on the outermost.
func (e *Editor) listBreak() (bool, error) {
	from, to := e.m.sel.span()
	first := e.m.text.lineAt(from)
	it, ok := parseListItem(e.listLine(first))
	if !ok || from-e.m.text.lineStart(first) < it.prefix {
		return false, nil
	}
	l := e.listLines()
	last := e.m.text.lineAt(to)
	head, tail := l.lines[first][:from-l.starts[first]], l.lines[last][to-l.starts[last]:]
	start, end := l.block(first, last)
	var entries []listEntry
	for i := start; i <= first; i++ {
		entries = append(entries, listEntry{line: l.lines[i], orig: i})
	}
	rest := func() {
		for i := last + 1; i <= end; i++ {
			entries = append(entries, listEntry{line: l.lines[i], orig: i})
		}
	}

	if blankLine(head[it.prefix:] + tail) {
		parent, found := l.parent(start, first, it.indent)
		if !found {
			entries[len(entries)-1] = listEntry{orig: first}
			rest()
			all := []editorReplacement{{l.starts[first], l.starts[last] + len(l.lines[last]), ""}}
			for _, r := range l.renumbered(entries, e.numberList(entries)) {
				if r.from < l.starts[first] {
					all = slices.Insert(all, len(all)-1, r)
				} else if r.from > l.starts[last] {
					all = append(all, r)
				}
			}
			return true, e.m.replaceAll(slices.Values(all))
		}
		entries[len(entries)-1] = listEntry{line: parent + head[len(it.indent):] + tail, orig: first, moved: true}
		rest()
		// The number stands behind the indent, so it follows the replacement of that.
		all := []editorReplacement{{l.starts[first], l.starts[first] + len(it.indent), parent}}
		all = append(all, l.renumbered(entries, e.numberList(entries))...)
		if from < to {
			all = append(all, editorReplacement{from, to, ""})
		}
		slices.SortStableFunc(all, func(a, b editorReplacement) int { return a.from - b.from })
		return true, e.m.replaceAll(slices.Values(all))
	}

	trimmed := strings.TrimLeft(tail, " \t")
	to += len(tail) - len(trimmed)
	marker := it.marker
	if it.digits > 0 {
		marker = strconv.Itoa(it.number+1) + it.marker
	}
	box := ""
	if it.box {
		box = "[ ] "
	}
	added := len(entries)
	entries = append(entries, listEntry{line: it.indent + marker + it.space + box + trimmed, orig: -1})
	rest()
	numbers := e.numberList(entries)
	if it.digits > 0 {
		marker = strconv.Itoa(numbers[added]) + it.marker
	}
	inserted := e.m.lineBreak + it.indent + marker + it.space + box
	all := l.renumbered(entries, numbers)
	cursor := from + len(inserted)
	for _, r := range all {
		if r.to <= from {
			cursor += len(r.text) - (r.to - r.from)
		}
	}
	all = append(all, editorReplacement{from, to, inserted})
	slices.SortStableFunc(all, func(a, b editorReplacement) int { return a.from - b.from })
	if err := e.m.replaceAll(slices.Values(all)); err != nil {
		return true, err
	}
	e.m.settle(editorSelection{cursor, cursor})
	return true, nil
}

// parent is the indent of the item that the one on line, indented by indent, lies under.
func (l listLines) parent(start, line int, indent string) (string, bool) {
	for i := line - 1; i >= start; i-- {
		if it, ok := parseListItem(l.lines[i]); ok && len(it.indent) < len(indent) {
			return it.indent, true
		}
	}
	return "", false
}

// listShift indents or outdents the lines of the selection, or the line of the cursor, where one of them is a
// list item, and numbers the list anew. It reports whether there was such an item.
func (e *Editor) listShift(outdent bool) (bool, error) {
	first, last := e.selectedLines()
	found := false
	e.eachSelectedLine(func(_ int, line string) {
		_, ok := parseListItem(line)
		found = found || ok
	})
	if !found {
		return false, nil
	}
	from, to := e.m.sel.span()
	l := e.listLines()
	start, end := l.block(first, last)
	var entries []listEntry
	var all []editorReplacement
	for i := start; i <= end; i++ {
		line := l.lines[i]
		entry := listEntry{line: line, orig: i}
		if i >= first && i <= last && line != "" {
			n, add := 0, e.spec.Indent
			if outdent {
				n, add = e.outdentWidth(line), ""
				if it, ok := parseListItem(line); ok && from == to {
					if parent, found := l.parent(start, i, it.indent); found {
						n, add = len(it.indent), parent
					}
				}
			}
			if line[:n] != add {
				entry.line, entry.moved = add+line[n:], true
				all = append(all, editorReplacement{l.starts[i], l.starts[i] + n, add})
			}
		}
		entries = append(entries, entry)
	}
	if len(all) == 0 {
		return true, nil
	}
	all = append(all, l.renumbered(entries, e.numberList(entries))...)
	slices.SortStableFunc(all, func(a, b editorReplacement) int { return a.from - b.from })
	return true, e.m.replaceAll(slices.Values(all))
}
