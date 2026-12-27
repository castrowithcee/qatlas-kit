package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

const (
	// settingsValue is the width of the value column of settings, which widens for a longer choice.
	settingsValue = 26
	// settingsMost is the most cells settings take with the list of their sections at the left, and settingsAlone
	// without it, so the fields are about as wide in both.
	settingsMost  = formListMinWidth
	settingsAlone = 80
	// flatListWidth is the least width of the list of sections of a flat form.
	flatListWidth = 18
)

// settings reports whether the form draws its fields as settings: flat, with values that apply at once.
func (f *Form) settings() bool { return f.apply != nil && f.look() == FieldsFlat }

// gap is the number of blank rows that end each field.
func (f *Form) gap() int { return boolInt(f.settings()) }

// mostWidth is how much of width the form draws in. Settings stay narrow, so a name and its value stand close.
func (f *Form) mostWidth(width int) int {
	switch {
	case !f.settings():
		return width
	case f.listsSections(width):
		return min(width, settingsMost)
	}
	return min(width, settingsAlone)
}

// listsSections reports whether width holds the sections as a list at the left of the fields.
func (f *Form) listsSections(width int) bool {
	return len(f.sections) >= 2 && !f.compact && f.shown == nil && width >= formListMinWidth && f.focus >= 0
}

// settingsWidth is the width of the value column of settings, the same in every section. It comes from the choices
// and not from the typed text, so the column does not move while a person types.
func (f *Form) settingsWidth() int {
	w := settingsValue
	for i := range f.fields {
		for _, c := range f.fields[i].Choices {
			// The list of values adds its frame, its padding and the mark of a row to the longest one.
			w = max(w, lipgloss.Width(Escape(c.shown(f.text)))+6)
		}
	}
	return w
}

// settingRow draws row, a row of the value of a setting, on its surface of width cells behind one more cell. That cell
// marks the focused value, so the focus shows without colour. The line of a focused field stands within its last row,
// so no row moves with the focus.
func (s Styles) settingRow(row string, width int, focused, last bool) string {
	if !focused {
		return " " + s.fieldSurface(" "+row, width)
	}
	surface := s.fieldSurface(" "+row, width)
	if last && s.profile != ProfileNone && s.profile <= ProfileTrueColor {
		// lipgloss would underline cell by cell and take the look of the cursor with it.
		const underline = "\x1b[4m"
		surface = underline + keepOpen(surface, underline) + "\x1b[m"
	}
	return s.Render(StyleSelectionMark, s.SelectionMark()) + surface
}

// drawBeside draws a flat form with its sections as a list at the left, a line, and the fields of the section shown.
func (f *Form) drawBeside(problems []string, width, height int, styles Styles) (formDrawing, layoutResult) {
	list, targets, listWidth := f.flatSections(styles, f.shownSection(), f.focused, f.closed)
	x0 := listWidth + 3
	inner := width - x0 - 1
	current := f.shownSection()
	blocks, ok := f.blocks(inner, false, false, current, styles)
	if !ok {
		return formDrawing{}, layoutNarrow
	}
	if len(list) > height {
		return formDrawing{}, layoutShort
	}
	var head []string
	if section, _ := f.section(current); section.Lead != "" {
		for _, l := range wrapWords(Escape(f.text.Lookup(section.Lead)), inner) {
			head = append(head, styles.Render(StyleHint, l))
		}
		head = append(head, "")
	}
	body, ok := f.fit(blocks, height-len(head), inner, styles)
	if !ok {
		return formDrawing{}, layoutShort
	}
	content := append(head, body.lines...)
	top := len(problems)
	d := formDrawing{lines: problems, row: top + len(head) + body.row, top: top + len(head) + body.top, x: x0 + body.x}
	_, v, _ := styles.frameChars(false)
	line := " " + styles.Render(StyleBorder, v) + " "
	for i := range max(len(content), len(list)) {
		left, right := strings.Repeat(" ", listWidth), ""
		if i < len(list) {
			left = list[i]
		}
		if i < len(content) {
			right = content[i]
		}
		d.lines = append(d.lines, left+line+right)
	}
	d.targets = append(OffsetTargets(targets, 0, top), OffsetTargets(body.targets, x0, top+len(head))...)
	return d, layoutDrawn
}

// flatSections draws the sections one per row, the shown one behind the selection mark, filled where focused, and those
// dim names dimmed. It returns them with a target per section and their width.
func (f *Form) flatSections(styles Styles, shown SectionID, focused bool, dim func(SectionID) bool) ([]string, []Target, int) {
	texts := make([]string, len(f.sections))
	inner := 0
	for i, s := range f.sections {
		texts[i], _ = f.sectionTitle(s, styles)
		inner = max(inner, lipgloss.Width(texts[i]))
	}
	mark := 2 * f.markWidth() // a blank and the mark, kept free so the list keeps its width
	width := max(2+inner+mark+1, flatListWidth)
	lines := make([]string, len(texts))
	targets := make([]Target, len(texts))
	for i, s := range f.sections {
		text := Pad(texts[i], width-3-mark)
		current, changed := s.ID == shown, f.marked(s.ID)
		switch {
		case current && focused:
			if changed {
				text += " " + styles.Glyph(GlyphStatus)
			}
			lines[i] = styles.Row(text, width, true)
		case current:
			lines[i] = styles.Render(StyleTitle, styles.SelectionMark()+" "+text)
		case dim(s.ID):
			lines[i] = "  " + styles.Render(StyleHint, text)
		default:
			lines[i] = "  " + text
		}
		if changed && !(current && focused) {
			lines[i] += " " + f.changeMark(styles)
		}
		lines[i] = Pad(lines[i], width)
		targets[i] = Target{Rect: Rect{Y: i, Width: width, Height: 1}, Zone: ZoneForm, Item: formSectionRef + string(s.ID)}
	}
	return lines, targets, width
}
