package tui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// areaRowsDefault is the most rows a text area shows where FormField.Rows is 0.
const areaRowsDefault = 8

// areaLayout are the rows of the text of field as wrapped to width cells.
func areaLayout(field *formField, width int) ([]areaRow, textArea) {
	t := textArea{runes: field.line.runes, cursor: field.line.cursor}
	return t.rows(width), t
}

// mostRows is the most rows a text area shows.
func (field *formField) mostRows() int {
	if field.Rows == 0 {
		return areaRowsDefault
	}
	return field.Rows
}

// areaRows draws the text area i in width cells, at most its rows high and scrolled so the cursor stays in view
// while it has the focus, with a scroll bar where the text is higher.
func (f *Form) areaRows(i, width int, styles Styles) ([]string, []Target) {
	field := &f.fields[i]
	focused := f.showsFocus(i)
	if len(field.line.runes) == 0 && !focused {
		return []string{styles.Render(StyleHint, styles.Truncate(Escape(f.text.Lookup(TextFormEmpty)), width))}, nil
	}
	most := field.mostRows()
	if f.areaRoom > 0 && i == f.focus {
		most = min(most, f.areaRoom)
	}
	textW := width
	rows, area := areaLayout(field, textW)
	if len(rows) > most && width > 2 {
		textW = width - 1
		rows, area = areaLayout(field, textW)
	}
	field.areaW = textW
	n := max(min(len(rows), most), 1)
	cur := area.cursorRow(rows)
	if focused {
		field.top = min(field.top, cur)
		field.top = max(field.top, cur-n+1)
	}
	field.top = max(min(field.top, len(rows)-n), 0)

	plain := styles.profile == ProfileNone || styles.profile > ProfileTrueColor
	from, to, selected := field.line.selection()
	var lines []string
	var targets []Target
	for r := field.top; r < field.top+n; r++ {
		row := rows[r]
		var b strings.Builder
		for at := row.from; at < row.shown; at++ {
			cell := fieldCell(field.line.runes[at])
			switch {
			case focused && !plain && (selected && at >= from && at < to || !selected && at == field.line.cursor):
				cell = styles.Render(StyleActiveRow, cell)
			}
			b.WriteString(cell)
		}
		if focused && r == cur && field.line.cursor >= row.shown {
			if plain {
				b.WriteString("_")
			} else {
				b.WriteString(styles.Render(StyleActiveRow, " "))
			}
		}
		lines = append(lines, Pad(b.String(), textW))
		end := row.to
		if !row.last {
			end = max(row.to-1, row.from) // the position after the last rune belongs to the next row
		}
		targets = append(targets, rowTarget(&field.line.textLine, 0, r-field.top, textW, row.from, end))
	}
	if textW < width {
		bar := scrollbar{part: areaScroll{f, field.ID}, at: field.top, shown: n, total: len(rows)}
		lines, targets = styles.scrollBar(lines, targets, bar, textW, 0, n, ZoneForm)
	}
	return lines, targets
}

// areaScroll is the scroll bar of the text area id.
type areaScroll struct {
	f  *Form
	id FieldID
}

// scrollTo makes row at the first one shown; the cursor of the focused field moves along.
func (s areaScroll) scrollTo(at int) {
	i := s.f.index(s.id)
	if i < 0 {
		return
	}
	field := &s.f.fields[i]
	at = max(at, 0)
	if s.f.showsFocus(i) {
		field.moveRows(at - field.top)
	}
	field.top = at
}

// moveRows moves the cursor of a text area by n rows of the last drawing and keeps its cell column where the row
// is long enough. It reports false at the first or last row, where the cursor stays.
func (field *formField) moveRows(n int) bool {
	rows, area := areaLayout(field, field.areaW)
	r := area.cursorRow(rows)
	to := max(min(r+n, len(rows)-1), 0)
	if to == r {
		return false
	}
	col := 0
	for _, c := range field.line.runes[rows[r].from:field.line.cursor] {
		col += lipgloss.Width(fieldCell(c))
	}
	end := rows[to].to
	if !rows[to].last {
		end = max(end-1, rows[to].from)
	}
	at := rows[to].from
	for used := 0; at < end; at++ {
		if used += lipgloss.Width(fieldCell(field.line.runes[at])); used > col {
			break
		}
	}
	field.line.move(at)
	return true
}

// areaMove is moveRows for up and down in the focused text area; false leaves the key to the form.
func (f *Form) areaMove(by int) bool {
	if f.btn >= 0 || f.focus < 0 || f.fields[f.focus].Kind != FieldTextArea || f.fields[f.focus].areaW == 0 {
		return false
	}
	moved := f.fields[f.focus].moveRows(by)
	if moved {
		f.away = false
	}
	return moved
}

// entries are the chips of a tag field and the text still typed, which counts as one more.
func (field *formField) entries() []string {
	out := slices.Clone(field.tags)
	if typed := strings.TrimSpace(field.line.String()); typed != "" && !slices.Contains(out, typed) {
		out = append(out, typed)
	}
	return out
}

// wireTags gives the tag fields their suggestions, which leave out the entries held.
func (f *Form) wireTags() {
	for i := range f.fields {
		field := &f.fields[i]
		if field.Kind != FieldTags || field.Suggest == nil {
			continue
		}
		field.line.refPrefix = formPathRef
		field.line.source = func(typed string) []Suggestion {
			if strings.TrimSpace(typed) == "" {
				return nil
			}
			var out []Suggestion
			for _, s := range f.fields[i].Suggest(typed) {
				if s != "" && !slices.Contains(f.fields[i].tags, s) && len(out) < maxAnswered {
					out = append(out, Suggestion{Text: s})
				}
			}
			return out
		}
		field.line.refresh()
	}
}

// commitTags makes the text still typed into the focused tag field a chip.
func (f *Form) commitTags() {
	if f.focus < 0 || f.focus >= len(f.fields) {
		return
	}
	if field := &f.fields[f.focus]; field.Kind == FieldTags && len(field.line.runes) > 0 {
		field.tags = field.entries()
		field.line.reset("")
	}
}

// splitTags makes chips of the text of the focused tag field where a separator stands in it.
func (f *Form) splitTags() {
	field := &f.fields[f.focus]
	if field.Kind != FieldTags || !slices.Contains(field.line.runes, ',') {
		return
	}
	for _, part := range strings.Split(field.line.String(), ",") {
		if part = strings.TrimSpace(part); part != "" && !slices.Contains(field.tags, part) {
			field.tags = append(field.tags, part)
		}
	}
	field.line.reset("")
	f.confirmTags()
}

// addTag takes a suggestion as a chip in place of the typed text, cleaned as typed text is.
func (f *Form) addTag(text string) {
	field := &f.fields[f.focus]
	var clean textLine
	clean.insert(text)
	if tag := strings.TrimSpace(clean.String()); tag != "" && !slices.Contains(field.tags, tag) {
		field.tags = append(field.tags, tag)
	}
	field.line.reset("")
	f.changed(f.focus)
	f.confirmTags()
}

// addTyped is enter in a tag field: it takes the marked suggestion or the typed text and reports whether there was
// either.
func (f *Form) addTyped() bool {
	field := &f.fields[f.focus]
	switch {
	case field.line.marked && field.line.shown():
		f.addTag(field.line.items[field.line.mark].Text)
	case len(field.line.runes) > 0:
		f.commitTags()
		f.changed(f.focus)
		f.confirmTags()
	default:
		return false
	}
	return true
}

// removeLast is backspace in the empty input of a tag field, which removes the last chip.
func (f *Form) removeLast(msg tea.KeyPressMsg) bool {
	field := &f.fields[f.focus]
	if op, ok := lineEditOf(msg); !ok || op != editDeleteLeft || len(field.line.runes) > 0 || len(field.tags) == 0 {
		return false
	}
	f.removeTag(f.focus, len(field.tags)-1)
	return true
}

func (f *Form) removeTag(i, j int) {
	field := &f.fields[i]
	field.tags = slices.Delete(slices.Clone(field.tags), j, j+1)
	field.line.refresh()
	f.changed(i)
	f.confirmTags()
}

// confirmTags hands a change of the chips to FormSpec.Apply at once.
func (f *Form) confirmTags() {
	if f.apply != nil {
		f.confirm()
	}
}

// clickChip removes the chip whose sign a click names.
func (f *Form) clickChip(item string) bool {
	id, at, _ := strings.Cut(strings.TrimPrefix(item, formChipRef), "\x00")
	i := f.index(FieldID(id))
	j, err := strconv.Atoi(at)
	if i < 0 || !f.takes(i) || err != nil || j < 0 || j >= len(f.fields[i].tags) {
		return false
	}
	f.setFocus(i)
	f.removeTag(i, j)
	return true
}

// chips draws the entries of tag field i in width cells, each with its remove sign, and behind them the input. A
// chip wider than the line wraps inside, so no text is cut.
func (f *Form) chips(i, width int, styles Styles) ([]string, []Target) {
	field := &f.fields[i]
	focused := f.showsFocus(i)
	if len(field.tags) == 0 && len(field.line.runes) == 0 && !focused {
		return []string{styles.Render(StyleHint, styles.Truncate(Escape(f.text.Lookup(TextFormEmpty)), width))}, nil
	}
	sign := styles.Glyph(GlyphClose)
	var lines []string
	var targets []Target
	line, x := "", 0
	flush := func() {
		if x > 0 {
			lines, line, x = append(lines, line), "", 0
		}
	}
	// remove is the target of the sign of chip j at column at of the line being built.
	remove := func(j, at int) {
		targets = append(targets, Target{Rect: Rect{X: at, Y: len(lines), Width: min(2, width-at), Height: 1}, Zone: ZoneForm,
			Item: formChipRef + string(field.ID) + "\x00" + strconv.Itoa(j)})
	}
	for j, tag := range field.tags {
		label := Escape(tag)
		chip := "[" + label + " " + sign + "]"
		w := lipgloss.Width(chip)
		if w <= width {
			if x > 0 && x+1+w > width {
				flush()
			}
			if x > 0 {
				line, x = line+" ", x+1
			}
			remove(j, x+w-2)
			line, x = line+chip, x+w
			continue
		}
		flush()
		parts := Wrap(label, max(width-4, 1))
		parts[0] = "[" + parts[0]
		lines = append(lines, parts[:len(parts)-1]...)
		line = parts[len(parts)-1] + " " + sign + "]"
		x = lipgloss.Width(line)
		remove(j, x-2)
	}
	if focused || len(field.line.runes) > 0 {
		if x > 0 && width-x-1 < minFlatValue {
			flush()
		}
		if x > 0 {
			line, x = line+" ", x+1
		}
		room := max(width-x, 1)
		if focused {
			targets = append(targets, lineTarget(&field.line.textLine, x, len(lines), room))
		}
		line += field.line.view(room, styles, focused, "")
		x += room
	}
	flush()
	return lines, targets
}
