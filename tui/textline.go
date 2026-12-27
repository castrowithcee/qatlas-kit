package tui

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// textLine is the text of a one-line input, its cursor, selection and history. Its view scrolls sideways so the
// cursor stays in view; the text itself is never cut.
type textLine struct {
	runes  []rune
	cursor int
	offset int

	// The selection lies between anchor and cursor while marked.
	anchor int
	marked bool

	// multiline keeps the line breaks of pasted text and has home and end stay in the line; list turns them into
	// the separator of entries.
	multiline, list bool

	// secret says the line is masked: nothing of it is copied or kept for undo.
	secret     bool
	undo, redo []lineState
	group      editorGroup
	groupAt    int

	mask string // what the last view drew for every character, for posAt
}

func newTextLine(text string) textLine {
	r := []rune(text)
	return textLine{runes: r, cursor: len(r)}
}

func (t *textLine) String() string { return string(t.runes) }

// keptRune says whether a text field takes r as typed or pasted: a printable character, a space of any kind or
// a joiner, never a control character or a direction mark.
func keptRune(r rune) bool {
	if unicode.Is(unicode.Bidi_Control, r) {
		return false
	}
	return unicode.IsPrint(r) || unicode.Is(unicode.Zs, r) || r == '\u200c' || r == '\u200d'
}

// fieldCell draws r of a text field in as many cells as runeCells counts for it: a space of any kind as blanks
// and a joiner as nothing, since their escape would be wider than the character.
func fieldCell(r rune) string {
	switch {
	case unicode.Is(unicode.Zs, r):
		return strings.Repeat(" ", runeCells(r))
	case r == '\u200c' || r == '\u200d':
		return ""
	}
	return Escape(string(r))
}

// insert puts pasted text at the cursor and reports whether any of it was taken. The text arrives whole and is
// never a key. Line breaks at its end are dropped, line breaks and tabs inside it become one space each, and
// other characters keptRune does not take and invalid UTF-8 are dropped.
func (t *textLine) insert(text string) bool {
	if t.multiline {
		return t.replace(cleanText(text), groupNone)
	}
	text = strings.TrimRight(text, "\r\n")
	if t.list {
		text = strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n", ",")
	}
	// Room for every character up front, so add never grows and leaves a copy behind.
	add := make([]rune, 0, utf8.RuneCountInString(text))
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		i += size
		switch {
		case r == utf8.RuneError && size <= 1:
		case r == '\r':
			if i < len(text) && text[i] == '\n' {
				i++
			}
			add = append(add, ' ')
		case r == '\n' || r == '\t':
			add = append(add, ' ')
		case !keptRune(r):
		default:
			add = append(add, r)
		}
	}
	return t.replace(add, groupNone)
}

// typed puts the characters of a key press that keptRune takes at the cursor.
func (t *textLine) typed(text string) bool {
	add := make([]rune, 0, utf8.RuneCountInString(text))
	for _, r := range text {
		if keptRune(r) {
			add = append(add, r)
		}
	}
	return t.replace(add, groupTyped)
}

// takesEnd reports whether msg moves to an end of the text. A part whose rows have the same keys asks before them; an
// empty field leaves the keys to the rows.
func (t *textLine) takesEnd(msg tea.KeyPressMsg) bool {
	op, ok := lineEditOf(msg)
	return ok && (op == editStart || op == editEnd) && len(t.runes) > 0
}

// minLineCap is the room a line takes at its first growth, so a typical secret never outgrows its buffer.
const minLineCap = 64

// put inserts add at the cursor and overwrites add, which may be a secret. A buffer that must grow is
// replaced, and the old one is overwritten before it is let go.
func (t *textLine) put(add []rune) bool {
	if len(add) == 0 {
		return false
	}
	defer clear(add)
	n := len(t.runes) + len(add)
	if n > cap(t.runes) {
		grown := make([]rune, len(t.runes), max(n, 2*cap(t.runes), minLineCap))
		copy(grown, t.runes)
		clear(t.runes[:cap(t.runes)])
		t.runes = grown
	}
	old := len(t.runes)
	t.runes = t.runes[:n]
	copy(t.runes[t.cursor+len(add):], t.runes[t.cursor:old])
	copy(t.runes[t.cursor:], add)
	t.cursor += len(add)
	return true
}

// edit applies a key press that moves the cursor, selects, types, deletes, copies, pastes or takes back.
// handled is false for any other key, for copy and cut without a selection or in a masked line, and for undo and
// redo with nothing to step to; changed reports that the text is not what it was. A masked line has no word
// boundaries to show: a word jump goes to the end of the line and a word deletion removes everything on that
// side of the cursor.
func (t *textLine) edit(msg tea.KeyPressMsg, masked bool, keys *Keymap) (handled, changed bool) {
	t.setSecret(masked)
	switch name := KeyName(msg); name {
	case selectAllKey:
		t.selectAll()
		return true, false
	case copyKey, cutKey:
		from, to, ok := t.selection()
		if !ok || t.secret {
			return false, false
		}
		keys.copyField(string(t.runes[from:to]))
		if name == cutKey {
			t.deleteRange(from, to, groupNone)
		}
		return true, name == cutKey
	case pasteKey:
		return true, t.insert(keys.Copied())
	case undoKey:
		ok := t.step(&t.undo, &t.redo)
		return ok, ok
	case redoKey:
		ok := t.step(&t.redo, &t.undo)
		return ok, ok
	default:
		if op, ok := lineSelects[name]; ok {
			t.extend(t.target(op))
			return true, false
		}
	}
	if op, ok := lineEditOf(msg); ok {
		return true, t.apply(op)
	}
	if msg.Text != "" && msg.Mod&^tea.ModShift == 0 {
		return true, t.typed(msg.Text)
	}
	return false, false
}

// target is where the move or deletion op leads from the cursor.
func (t *textLine) target(op lineEdit) int {
	switch op {
	case editLeft, editDeleteLeft:
		return t.cursor - 1
	case editRight, editDeleteRight:
		return t.cursor + 1
	case editWordLeft, editDeleteWordLeft:
		return t.wordStart(t.secret)
	case editWordRight, editDeleteWordRight:
		return t.wordEnd(t.secret)
	case editStart, editDeleteToStart:
		at := t.cursor
		for at > 0 && !(t.multiline && t.runes[at-1] == '\n') {
			at--
		}
		return at
	}
	at := t.cursor
	for at < len(t.runes) && !(t.multiline && t.runes[at] == '\n') {
		at++
	}
	return at
}

func (t *textLine) apply(op lineEdit) (changed bool) {
	switch op {
	case editLeft:
		t.stepCursor(-1)
	case editRight:
		t.stepCursor(1)
	case editWordLeft, editWordRight, editStart, editEnd:
		t.move(t.target(op))
	default:
		from, to, ok := t.selection()
		group := groupNone
		if !ok {
			from, to = t.cursor, t.target(op)
			from, to = max(min(from, to), 0), min(max(from, to), len(t.runes))
			switch op {
			case editDeleteLeft:
				group = groupDeletedLeft
			case editDeleteRight:
				group = groupDeletedRight
			}
		}
		return t.deleteRange(from, to, group)
	}
	return false
}

// cut removes the characters from to and puts the cursor at from.
func (t *textLine) cut(from, to int) bool {
	from, to = max(from, 0), min(to, len(t.runes))
	if from >= to {
		return false
	}
	t.runes = slices.Delete(t.runes, from, to)
	t.cursor = from
	return true
}

// wordStart is where the word before the cursor begins: the spaces before the cursor are skipped, then the
// word. A word ends at white space.
func (t *textLine) wordStart(masked bool) int {
	if masked {
		return 0
	}
	i := t.cursor
	for i > 0 && unicode.IsSpace(t.runes[i-1]) {
		i--
	}
	for i > 0 && !unicode.IsSpace(t.runes[i-1]) {
		i--
	}
	return i
}

// wordEnd is where the word at or after the cursor ends.
func (t *textLine) wordEnd(masked bool) int {
	if masked {
		return len(t.runes)
	}
	i := t.cursor
	for i < len(t.runes) && unicode.IsSpace(t.runes[i]) {
		i++
	}
	for i < len(t.runes) && !unicode.IsSpace(t.runes[i]) {
		i++
	}
	return i
}

// move puts the cursor at to and ends the selection.
func (t *textLine) move(to int) {
	t.cursor = max(min(to, len(t.runes)), 0)
	t.marked, t.group = false, groupNone
}

// clear empties the line and overwrites its buffer and its history.
func (t *textLine) clear() {
	clear(t.runes[:cap(t.runes)])
	t.forget()
	t.runes, t.cursor, t.offset, t.marked = nil, 0, 0, false
}

// byteLen is the length of the text as UTF-8.
func (t *textLine) byteLen() int {
	n := 0
	for _, r := range t.runes {
		n += utf8.RuneLen(r)
	}
	return n
}

// bytes is the text as UTF-8 in a new slice that the caller owns.
func (t *textLine) bytes() []byte {
	out := make([]byte, 0, t.byteLen())
	for _, r := range t.runes {
		out = utf8.AppendRune(out, r)
	}
	return out
}

// view draws the line in width cells. A masked line draws mask for every character and never the character.
// While focused, the selected characters are drawn in reverse video, without a selection the cell of the cursor,
// or "_" at the end of a line in a terminal without attributes.
func (t *textLine) view(width int, styles Styles, focused bool, mask string) string {
	t.mask = mask
	if width <= 0 {
		return ""
	}
	cells := make([]string, len(t.runes))
	for i, r := range t.runes {
		if mask != "" {
			cells[i] = mask
		} else {
			cells[i] = fieldCell(r)
		}
	}
	// The cursor cell is at least one cell wide and never wider than the line: a character of no width gets a
	// blank to stand on, and a character too wide for the line is shown as a blank.
	at := " "
	if t.cursor < len(cells) {
		at = cells[t.cursor]
	}
	if w := lipgloss.Width(at); focused && w == 0 {
		at = " " + at
	} else if focused && w > width {
		at = " "
	}
	cursorWidth := max(lipgloss.Width(at), 1)
	span := func(from, to int) int {
		w := 0
		for _, c := range cells[from:to] {
			w += lipgloss.Width(c)
		}
		return w
	}
	t.offset = min(t.offset, t.cursor)
	for t.offset < t.cursor && span(t.offset, t.cursor)+cursorWidth > width {
		t.offset++
	}
	plain := styles.profile == ProfileNone || styles.profile > ProfileTrueColor
	from, to, selected := t.selection()
	var b strings.Builder
	used := 0
	for i := t.offset; i <= len(cells); i++ {
		cell := " "
		if i < len(cells) {
			cell = cells[i]
		}
		if i == t.cursor {
			cell = at
		}
		w := lipgloss.Width(cell)
		if used+w > width || i == len(cells) && !(focused && i == t.cursor) {
			break
		}
		switch {
		case focused && i == t.cursor && plain && i == len(cells):
			b.WriteString("_")
		case focused && !plain && selected && i >= from && i < to:
			b.WriteString(styles.Render(StyleActiveRow, cell))
		case focused && i == t.cursor && !plain && !selected:
			b.WriteString(styles.Render(StyleActiveRow, cell))
		default:
			b.WriteString(cell)
		}
		used += w
	}
	return Pad(b.String(), width)
}
