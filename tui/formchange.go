package tui

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

const (
	// formChangesRef is the number of unsaved changes in the save bar.
	formChangesRef = "\x00N"
	// beforeGap stands between a changed value and the one before it.
	beforeGap = "  "
	// maxBefore is the widest the value before a change is drawn.
	maxBefore = 40
	// barGapHeight is the height from which a blank line stands above the save bar.
	barGapHeight = 12
)

// unsaved reports whether the field differs from its last saved value. A secret has none to compare with, so
// typing is the change, and a read-only field is never the change of a person.
func (f *formField) unsaved() bool {
	switch {
	case f.Kind == FieldReadOnly:
		return false
	case f.Kind.secret():
		return len(f.line.runes) > 0
	}
	return !f.value().equal(f.initial) || f.issue != dateOK
}

// changes are the indexes of the unsaved fields.
func (f *Form) changes() []int {
	var out []int
	for i := range f.fields {
		if f.fields[i].unsaved() && f.saves(i) {
			out = append(out, i)
		}
	}
	return out
}

// marks reports whether the form marks its changed fields, for which every field keeps a column free.
func (f *Form) marks() bool { return !f.creates && f.anySaves() && (f.focus >= 0 || f.shown != nil) }

// changeMark is the sign of an unsaved change. It is not in the accent colour, which says where the focus is.
func (f *Form) changeMark(styles Styles) string {
	return styles.Render(StyleWarn, styles.Glyph(GlyphStatus))
}

// markWidth is the width of the column of the mark.
func (f *Form) markWidth() int { return boolInt(f.marks()) }

// marked reports whether a field of section carries the mark.
func (f *Form) marked(section SectionID) bool {
	return f.marks() && slices.ContainsFunc(f.changes(), func(i int) bool { return f.fields[i].Section == section })
}

// MarkSaved makes the values of the last save the ones the form compares with, so the marks and the save bar go.
// The application calls it once a save succeeded. The values are those the fields held as the form reported
// Keys.Save, or the current ones where it reported none, so what a person types while a save still runs stays
// marked. A masked field that was saved is emptied and overwritten, and Stored from then on. A refused save calls
// SetProblems instead.
func (f *Form) MarkSaved() {
	for i := range f.fields {
		field := &f.fields[i]
		switch {
		case !f.saves(i):
		case field.Kind.secret():
			// The application may have wiped the secret itself once it had read it.
			if !f.asked {
				field.typed, field.edited = len(field.line.runes) > 0, false
			}
			field.Stored = field.Stored || field.typed
			if !field.edited {
				field.line.clear()
			}
		case f.asked:
			field.initial = field.asked
		default:
			field.initial = field.value()
		}
	}
	f.asked = false
}

// noteSave keeps the values of a save the form reports, for MarkSaved.
func (f *Form) noteSave() {
	f.asked = true
	for i := range f.fields {
		field := &f.fields[i]
		if field.Kind.secret() {
			field.typed, field.edited = len(field.line.runes) > 0, false
		} else {
			field.asked = field.value()
		}
	}
}

// below reports whether the buttons stand below the fields: always in a window, and where the form asks for it.
// Otherwise the save bar holds discard and save, and Hints names the other buttons.
func (f *Form) below() bool { return f.buttonsBelow || f.window }

// barStands reports whether the save bar is drawn.
func (f *Form) barStands() bool {
	return !f.below() && (f.focus >= 0 || f.shown != nil) && (f.creates || f.Changed())
}

// barButtons are the buttons of the save bar, with the labels spec gives its own save and back button.
func barButtons(spec FormSpec) []FormButton {
	bar := []FormButton{{Action: spec.Keys.Back, Label: TextKeyDiscard}, {Action: spec.Keys.Save, Label: TextKeySave, Primary: true}}
	for _, b := range spec.Buttons {
		for i := range bar {
			if bar[i].Action == b.Action {
				bar[i].Label = b.Label
			}
		}
	}
	return bar
}

// orderButtons is a copy of buttons in the order they are shown and reached in: further ones, then the one of
// Keys.Back, and the main one last, which is the Primary one, else the one of Keys.Save.
func orderButtons(buttons []FormButton, k FormKeys) []FormButton {
	primary := slices.ContainsFunc(buttons, func(b FormButton) bool { return b.Primary })
	rank := func(b FormButton) int {
		switch {
		case b.Primary || !primary && k.Save != "" && b.Action == k.Save:
			return 2
		case b.Action == k.Back:
			return 1
		}
		return 0
	}
	out := slices.Clone(buttons)
	slices.SortStableFunc(out, func(a, b FormButton) int { return cmp.Compare(rank(a), rank(b)) })
	return out
}

// buttonAt is the place of the button of id among the buttons of the spec.
func (f *Form) buttonAt(id ActionID) int {
	return max(slices.IndexFunc(f.buttons, func(b FormButton) bool { return b.Action == id }), 0)
}

// button is button j, counted through the buttons of the spec and then those of the save bar.
func (f *Form) button(j int) FormButton {
	if j < len(f.buttons) {
		return f.buttons[j]
	}
	return f.bar[j-len(f.buttons)]
}

// shownButtons are the indexes for button of the buttons on screen, which tab reaches.
func (f *Form) shownButtons() []int {
	first, n := 0, 0
	switch {
	case f.below():
		n = len(f.buttons)
	case f.barStands():
		first, n = len(f.buttons), len(f.bar)
	}
	out := make([]int, n)
	for i := range out {
		out[i] = first + i
	}
	return out
}

// settle puts the focus back on its field where the button that has it is gone, such as the save bar after a save.
// Without it the focus would jump to the bar as soon as that stands again.
func (f *Form) settle() {
	if f.focus >= 0 && !f.onButton() {
		f.btn = -1
	}
}

// nextChange gives the focus to the first changed field, or to the next one where the focus still stands on the
// field it went to last. It opens the section of the field.
func (f *Form) nextChange() bool {
	at := f.changes()
	if len(at) == 0 {
		return false
	}
	next := at[0]
	if f.jumped == f.Focused() && !f.onButton() {
		for _, i := range at {
			if i > f.focus {
				next = i
				break
			}
		}
	}
	id := f.fields[next].ID
	f.Focus(id)
	f.jumped = id
	return true
}

// buttonHints are the hints of the actions no button on screen shows. Save stands in the save bar alone, so
// without a change it is named nowhere. In a window the buttons may give way to the fields, so save stays a hint.
// With FormSpec.Apply there is no save and no bar.
func (f *Form) buttonHints() []Hint {
	if f.below() {
		if f.focus < 0 || f.apply != nil || !f.window && slices.ContainsFunc(f.buttons, func(b FormButton) bool { return b.Action == f.keys.Save }) {
			return nil
		}
		return []Hint{{Action: f.keys.Save, Label: TextKeySave, Kind: HintAlways}}
	}
	var hints []Hint
	for _, b := range f.buttons {
		if f.focus < 0 || f.apply != nil || b.Action != f.keys.Save && b.Action != f.keys.Back {
			hints = append(hints, Hint{Action: b.Action, Label: b.Label})
		}
	}
	return hints
}

// beforeText is what field i shows of its last saved value, or of the one in force beside an input FormSpec.Apply
// refused, empty for nothing.
func (f *Form) beforeText(i int) string {
	field := &f.fields[i]
	if f.saves(i) && !f.marks() || !f.saves(i) && field.pending || field.Kind.secret() || !field.unsaved() {
		return ""
	}
	label := TextFormBefore
	if !f.saves(i) {
		label = TextFormInForce
	}
	text, none := field.initial.Text, TextFormEmpty
	switch field.Kind {
	case FieldChoice:
		at := slices.IndexFunc(field.Choices, func(c Choice) bool { return c.ID == field.initial.Choice })
		if at < 0 {
			return "" // Rebuild took the choice away, and its ID is no text for a person
		}
		text = field.Choices[at].shown(f.text)
	case FieldMultiple:
		none = TextValueNone
		var picked []string
		for _, c := range field.Choices {
			if slices.Contains(field.initial.Selected, c.ID) {
				picked = append(picked, c.shown(f.text))
			}
		}
		text = strings.Join(picked, ", ")
	case FieldDate:
		if !field.initial.Time.IsZero() {
			text = field.Date.format(field.initial.Time)
		}
	case FieldList:
		none = TextValueNone
	case FieldTextArea:
		text = strings.ReplaceAll(text, "\n", " ")
	case FieldTags:
		none = TextValueNone
		text = strings.Join(field.initial.Tags, ", ")
	}
	if text == "" {
		text = f.text.Lookup(none)
	}
	return Escape(f.text.Lookup(label, text))
}

// valueNeed is the width at which the value of field i stands whole in one line.
func (f *Form) valueNeed(i int, styles Styles) int {
	field := &f.fields[i]
	switch field.Kind {
	case FieldTextArea, FieldTags:
		return 1 << 16 // the value wraps, so the last saved one stands below
	case FieldChoice:
		return lipgloss.Width(Escape(field.Choices[field.choice].shown(f.text))) + 2
	case FieldMultiple:
		rows, _ := f.ticks(i, 1<<16, styles)
		return lipgloss.Width(rows[0])
	case FieldDate:
		return lipgloss.Width(Escape(field.line.String())) + 2 + lipgloss.Width(styles.Glyph(GlyphCalendar))
	}
	return lipgloss.Width(Escape(field.line.String())) + 1 // the cursor
}

// withBefore draws the value of field i in width cells and, for a changed field, its last saved value dimmed at
// the right end of the first line, or in a line of its own below where the value would not stand whole beside it.
func (f *Form) withBefore(i, width int, styles Styles, draw func(width int) ([]string, []Target)) ([]string, []Target) {
	text := f.beforeText(i)
	if text == "" {
		return draw(width)
	}
	text = styles.Truncate(text, max(min(width, maxBefore), 1))
	if room := width - lipgloss.Width(text) - len(beforeGap); room >= max(f.valueNeed(i, styles), 2*minFlatValue) {
		rows, targets := draw(room)
		rows[0] = Pad(rows[0], room) + beforeGap + styles.Render(StyleHint, text)
		return rows, targets
	}
	rows, targets := draw(width)
	if f.beforeGives {
		return rows, targets
	}
	return append(rows, styles.Render(StyleHint, text)), targets
}

// changesText is the text of the save bar for n changes.
func (f *Form) changesText(n int) string {
	switch {
	case f.creates:
		return f.text.Lookup(TextFormNotSaved)
	case n == 1:
		return f.text.Lookup(TextFormUnsavedOne)
	}
	return f.text.Lookup(TextFormUnsavedMany, n)
}

// barButtonRows are the buttons of the save bar in rows of at most width cells.
func (f *Form) barButtonRows(width int, styles Styles) ([]string, []Target) {
	c := *f
	c.buttons, c.btn = f.bar, f.btn-len(f.buttons)
	rows, targets := c.buttonRows(width, styles)
	for i := range targets {
		targets[i].Item = formButtonRef + strconv.Itoa(len(f.buttons)+i)
	}
	return rows, targets
}

// SaveBarRows is the number of rows View keeps at its bottom in width cells for the save bar. They stay blank
// while nothing is unsaved, so nothing moves when the bar comes or goes. It is 0 for a form without a save bar:
// in a window, with FormSpec.ButtonsBelow or Apply and where no field takes input. An application keeps these rows free
// of what it draws over the form, such as a toast.
func (f *Form) SaveBarRows(width int) int {
	if f.below() || !f.anySaves() || f.focus < 0 && f.shown == nil || width < 1 {
		return 0
	}
	rows, _ := f.barButtonRows(width, Styles{})
	// The longest text decides, so the height does not follow the number of changes.
	label := max(lipgloss.Width(Escape(f.changesText(1))), lipgloss.Width(Escape(f.changesText(max(len(f.fields), 2)))))
	if len(rows) == 1 && 2+label+len(beforeGap)+lipgloss.Width(rows[0]) <= width {
		return 1
	}
	return len(rows) + 1
}

// barRows draws the save bar in the rows of SaveBarRows: the changes at the left, discard and save at the right end,
// or below them where the width does not hold one line. While the bar does not stand, the rows are blank.
func (f *Form) barRows(width int, styles Styles) ([]string, []Target) {
	out := make([]string, f.SaveBarRows(width))
	if !f.barStands() {
		return out, nil
	}
	n := len(f.changes())
	label := styles.Truncate(Escape(f.changesText(n)), max(width-2, 1))
	left := f.changeMark(styles) + " " + label
	var targets []Target
	if !f.creates {
		targets = []Target{{Rect: Rect{Width: min(lipgloss.Width(left), width), Height: 1}, Zone: ZoneForm, Item: formChangesRef}}
	}
	rows, buttons := f.barButtonRows(width, styles)
	if len(out) == 1 {
		x := width - lipgloss.Width(rows[0])
		out[0] = Pad(left, x) + rows[0]
		return out, append(targets, OffsetTargets(buttons, x, 0)...)
	}
	alignRight(rows, buttons, width)
	return append([]string{left}, rows...), append(targets, OffsetTargets(buttons, 0, 1)...)
}

// barView is the fields over rows, the save bar or the buttons, whose targets are bar. Where the fields do not fit
// above them, the form asks for a larger terminal, in which count gives the rows of a width, and while stands holds
// the rows stay, so a change can still be saved.
func (f *Form) barView(rows []string, bar []Target, stands bool, count func(width int) int, styles Styles, width, height int) (string, []Target, bool) {
	for i, row := range rows {
		rows[i] = Pad(Clip(row, width), width)
	}
	for gap := boolInt(height >= barGapHeight); gap >= 0; gap-- {
		over := height - len(rows) - gap
		if over < 1 {
			continue
		}
		view, targets, ok := f.fieldsView(styles, width, over)
		if !ok {
			continue
		}
		if gap > 0 {
			view += "\n" + Pad("", width)
		}
		targets[0].Rect.Height = height
		return view + "\n" + strings.Join(rows, "\n"), append(targets, OffsetTargets(bar, 0, height-len(rows))...), true
	}
	lines := strings.Split(f.sizeHintOver(width, height, count, styles), "\n")
	at := height - len(rows)
	if !stands || at < 0 || at == 0 && !f.onButton() {
		return strings.Join(lines, "\n"), nil, false
	}
	if at == 1 {
		lines[0] = lines[1] // the size asked for says more than the title above it
	}
	copy(lines[at:], rows)
	free := Target{Rect: Rect{Width: width, Height: height}, Zone: ZoneForm}
	return strings.Join(lines, "\n"), append([]Target{free}, OffsetTargets(bar, 0, at)...), false
}
