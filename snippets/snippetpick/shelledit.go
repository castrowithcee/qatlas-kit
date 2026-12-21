package snippetpick

import (
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// lineEdit is the finished line of a snippet as one editable text. It wraps at the width of the terminal, so the
// whole line is on screen, or reachable by moving the cursor down where the rows are more than the room. It
// knows which rows were on screen since the text last changed, so the line is handed over only once all of it was
// seen. The text is foreign: every character is drawn escaped, so no control character reaches the terminal.
type lineEdit struct {
	runes []rune
	at    int // cursor, as an index into runes

	// layout of the text at the current width
	units []editUnit
	start []int // index into units of each rune, and one past the last
	rows  []editRow
	width int // cells of text per row
	room  int // rows on screen
	top   int
	seen  []bool
}

// editUnit is one drawn character: a rune, or one character of the escape of an unprintable rune.
type editUnit struct {
	s string
	w int
}

// editRow is the units from to to, not including to, of one row.
type editRow struct{ from, to int }

func newLineEdit(line string, at int) *lineEdit {
	e := &lineEdit{runes: []rune(line)}
	e.at = len(e.runes)
	if at >= 0 && at <= len(line) {
		e.at = len([]rune(line[:at]))
	}
	return e
}

func (e *lineEdit) String() string { return string(e.runes) }

// layout wraps the text to width cells per row for room rows on screen; follow or more then show some. A change
// of the size forgets what was seen.
func (e *lineEdit) layout(width, room int) {
	width, room = max(width, 2), max(room, 1)
	if width != e.width || room != e.room {
		e.width, e.room, e.seen = width, room, nil
		e.wrap()
	}
}

// follow scrolls so the cursor is on screen.
func (e *lineEdit) follow() {
	row, _ := e.cursor()
	e.top = min(max(e.top, row-e.room+1), row)
	e.show()
}

// show marks the rows on screen as seen.
func (e *lineEdit) show() {
	e.top = max(min(e.top, len(e.rows)-1), 0)
	for i := e.top; i < min(e.top+e.room, len(e.rows)); i++ {
		e.seen[i] = true
	}
}

// more scrolls to the first row not seen since the text last changed, which is a row below or above the screen.
func (e *lineEdit) more() {
	for i, s := range e.seen {
		if !s {
			e.top = i
			break
		}
	}
	e.show()
}

// wrap sets the units and rows for the text and the width, and forgets what was seen.
func (e *lineEdit) wrap() {
	e.units, e.start, e.rows = e.units[:0], e.start[:0], e.rows[:0]
	for _, r := range e.runes {
		e.start = append(e.start, len(e.units))
		for _, c := range tui.Escape(string(r)) {
			e.units = append(e.units, editUnit{string(c), ansi.StringWidth(string(c))})
		}
	}
	e.start = append(e.start, len(e.units))
	from, col := 0, 0
	for i, u := range e.units {
		if col+u.w > e.width && col > 0 {
			e.rows = append(e.rows, editRow{from, i})
			from, col = i, 0
		}
		col += u.w
	}
	e.rows = append(e.rows, editRow{from, len(e.units)})
	if col >= e.width { // the cursor at the end needs a cell of its own
		e.rows = append(e.rows, editRow{len(e.units), len(e.units)})
	}
	e.seen = make([]bool, len(e.rows))
}

// changed lays the text out again after an edit; nothing of it counts as seen then.
func (e *lineEdit) changed() {
	e.wrap()
	e.follow()
}

// cursor is the row and the cell column of the cursor.
func (e *lineEdit) cursor() (row, col int) {
	u := e.start[e.at]
	for i, r := range e.rows {
		if u >= r.from && (u < r.to || i == len(e.rows)-1) {
			for _, c := range e.units[r.from:u] {
				col += c.w
			}
			return i, col
		}
	}
	return 0, 0
}

// complete reports whether every row was on screen since the text last changed.
func (e *lineEdit) complete() bool {
	for _, s := range e.seen {
		if !s {
			return false
		}
	}
	return true
}

// view is the rows on screen, each without a prefix, and the cursor in them.
func (e *lineEdit) view() (lines []string, curRow, curCol int) {
	for i := e.top; i < min(e.top+e.room, len(e.rows)); i++ {
		var b strings.Builder
		for _, u := range e.units[e.rows[i].from:e.rows[i].to] {
			b.WriteString(u.s)
		}
		lines = append(lines, b.String())
	}
	row, col := e.cursor()
	return lines, row - e.top, col
}

// onScreen reports whether the row of the cursor is on screen.
func (e *lineEdit) onScreen() bool {
	row, _ := e.cursor()
	return row >= e.top && row < e.top+e.room
}

// insert puts typed or pasted text at the cursor; what cannot be shown or is a line break is dropped, tabs and
// breaks inside become blanks.
func (e *lineEdit) insert(text string) {
	var add []rune
	for _, r := range strings.TrimRight(text, "\r\n") {
		switch {
		case r == '\r' || r == '\n' || r == '\t':
			add = append(add, ' ')
		case unicode.IsPrint(r) && !unicode.Is(unicode.Bidi_Control, r):
			add = append(add, r)
		}
	}
	e.replace(e.at, e.at, add)
}

// replace swaps runes from to to for add and puts the cursor after it.
func (e *lineEdit) replace(from, to int, add []rune) {
	if from == to && len(add) == 0 {
		return
	}
	e.runes = append(e.runes[:from:from], append(add, e.runes[to:]...)...)
	e.at = from + len(add)
	e.changed()
}

func (e *lineEdit) wordStart() int {
	i := e.at
	for i > 0 && e.runes[i-1] == ' ' {
		i--
	}
	for i > 0 && e.runes[i-1] != ' ' {
		i--
	}
	return i
}

// vertical moves the cursor by n rows to the nearest cell of the target row.
func (e *lineEdit) vertical(n int) {
	row, col := e.cursor()
	row += n
	if row < 0 || row >= len(e.rows) {
		return
	}
	r, cells, i := e.rows[row], 0, e.rows[row].from
	for ; i < r.to && cells+e.units[i].w <= col; i++ {
		cells += e.units[i].w
	}
	e.at = e.runeOf(i)
}

// runeOf is the rune that unit belongs to; the end of the text for one past the last. Every rune has a unit.
func (e *lineEdit) runeOf(unit int) int {
	for r := range e.runes {
		if unit < e.start[r+1] {
			return r
		}
	}
	return len(e.runes)
}

// update applies a key to the text and reports whether it was one of the keys of a text field.
func (e *lineEdit) update(msg tea.KeyPressMsg) bool {
	switch msg.String() {
	case "left":
		e.at = max(e.at-1, 0)
	case "right":
		e.at = min(e.at+1, len(e.runes))
	case "home", "ctrl+a":
		e.at = 0
	case "end", "ctrl+e":
		e.at = len(e.runes)
	case "up":
		e.vertical(-1)
	case "down":
		e.vertical(1)
	case "backspace":
		e.replace(max(e.at-1, 0), e.at, nil)
	case "delete", "ctrl+d":
		e.replace(e.at, min(e.at+1, len(e.runes)), nil)
	case "ctrl+w", "alt+backspace":
		e.replace(e.wordStart(), e.at, nil)
	case "ctrl+u":
		e.replace(0, e.at, nil)
	case "ctrl+k":
		e.replace(e.at, len(e.runes), nil)
	default:
		if msg.Text == "" || msg.Mod&^tea.ModShift != 0 {
			return false
		}
		e.insert(msg.Text)
	}
	e.follow()
	return true
}
