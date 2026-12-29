package tui

import (
	"bytes"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// formListMinWidth is the width from which the sections stand as a list at the left of the fields.
	formListMinWidth = 100
	// minLabelColumn is the narrowest the label column is cut to; a longer label wraps inside it.
	minLabelColumn = 12
	// minBoxInner is the narrowest value a framed field shows; below it the fields lose their frames.
	minBoxInner = 8
	// minFlatValue is the narrowest value a one-line field shows; below it the form asks for a larger terminal.
	minFlatValue = 6
)

// problemMark leads the line of a problem, so the line reads as an error without colour.
const problemMark = "[!]"

// formLayout is one way to draw a form: the sections as a list beside the fields, framed fields, the
// headings of the sections between the fields, and only the section of the focused field.
type formLayout struct {
	list, boxed, headings, focused bool
}

// layoutResult says why a layout was not drawn: the width does not hold it, or the focused field does not fit
// the height even when the form scrolls.
type layoutResult int

const (
	layoutDrawn layoutResult = iota
	layoutNarrow
	layoutShort
)

// formBlock is what one field draws: its rows, the hint under the focused one and its problems.
type formBlock struct {
	field   int
	lines   []string
	targets []Target
	// row is the line a list of values below the field starts after, and x the column of the list.
	row, x int
	// top is the line the frame of the field starts on, which a calendar or list of values above it ends before.
	top int
	// hint are the lines of the hint under the focused field as wrapped, plain, starting at line hintAt and
	// drawn after indent in width cells, so the hint can give way to the height.
	hint          []string
	hintAt, width int
	indent        string
}

// formDrawing is a layout drawn into lines, with the position of the focused value.
type formDrawing struct {
	lines   []string
	targets []Target
	row, x  int
	top     int
}

// View draws the form with styles in width by height cells. Where the sections stand as a list at the left,
// the fields of the focused section stand beside it in a panel under the title and lead of the section;
// otherwise each section is a heading above its fields. Each field is its label in a column per section and
// its value in a frame, the focused one behind the marker ">" with the frame and label in the accent colour.
// With FieldsFlat each value stands on a surface with a line below, see FieldLook, under its label, and the sections
// at the left have no panel. With FormSpec.Apply too the value stands at the right of its label over its hint, and the
// form takes at most 100 of the width.
// A label longer than its column wraps inside it. The frames go only where the width does not hold them; then
// a value stands on its own surface only in the focused field, so two fields never run together. Where the
// height is short, the form scrolls: whole fields around the focus stand in the same layout beside a scroll bar, in
// the last column or in the padding of the panel. Only scrolling to read-only fields may leave the focus out of
// view. Where the focused field does not fit
// with its hint, the hint is cut short or left out; where even the field does not fit, the form asks for a
// larger terminal. It never drops the frames for the height. Problems stand under
// their fields, those without a field above the form. It returns a target for the free area of the form, one
// per visible field, tick box, section and value of the open list, and one per scroll bar.
func (f *Form) View(styles Styles, width, height int) (string, []Target) {
	f.wide = width
	most := f.mostWidth(width)
	view, targets, _ := f.viewLead(styles, most, height)
	if most < width && view != "" {
		view = strings.ReplaceAll(view, "\n", strings.Repeat(" ", width-most)+"\n") + strings.Repeat(" ", width-most)
	}
	return view, ownedBy(targets, f)
}

// viewLead is View under the lead; ok is false where the form asks for a larger terminal.
func (f *Form) viewLead(styles Styles, width, height int) (string, []Target, bool) {
	if f.above != nil {
		if view, targets, ok := f.viewAbove(styles, width, height); ok {
			return view, targets, true
		}
		return f.viewFields(styles, width, height)
	}
	lead := f.leadRows(styles, width)
	if len(lead) > 0 && height > len(lead)+1 {
		// The lead gives way only where the fields do not fit below it.
		if view, ts, ok := f.viewFields(styles, width, height-len(lead)-1); ok {
			n := len(lead) + 1
			ts[0].Rect.Height = height
			return strings.Join(lead, "\n") + "\n" + Pad("", width) + "\n" + view, append(ts[:1], OffsetTargets(ts[1:], 0, n)...), true
		}
	}
	return f.viewFields(styles, width, height)
}

// leadRows are the lines of the lead in width cells, the last one free as beside the fields, empty without one. With
// FormSpec.Apply it ends in the sentence that says so.
func (f *Form) leadRows(styles Styles, width int) []string {
	text := ""
	if f.lead != "" {
		text = f.text.Lookup(f.lead)
	}
	if f.shown != nil {
		text = f.shownLead()
	} else if f.apply != nil && f.focus >= 0 {
		text = strings.TrimSpace(text + " " + f.text.Lookup(TextFormAtOnce))
	}
	if text == "" || width < 1 {
		return nil
	}
	lines := wrapWords(Escape(text), max(width-1, 1))
	for i, l := range lines {
		lines[i] = Pad(styles.Render(StyleHint, l), width)
	}
	return lines
}

// viewFields is View without the lead.
func (f *Form) viewFields(styles Styles, width, height int) (string, []Target, bool) {
	width, height = max(width, 0), max(height, 0)
	if height == 0 {
		return "", nil, true
	}
	switch {
	case !f.below() && (f.focus < 0 || f.apply != nil):
		return f.fieldsView(styles, width, height) // nothing to save, and Hints names the buttons
	case !f.below():
		rows, targets := f.barRows(width, styles)
		return f.barView(rows, targets, f.barStands(), f.SaveBarRows, styles, width, height)
	case !f.window && f.focus >= 0 && len(f.buttons) > 0:
		rows, targets := f.buttonRows(max(width-1, 1), styles)
		alignRight(rows, targets, max(width-1, 1))
		count := func(width int) int { rows, _ := f.buttonRows(max(width-1, 1), styles); return len(rows) }
		return f.barView(rows, targets, true, count, styles, width, height)
	}
	if rows, targets := f.buttonRows(max(width-1, 1), styles); len(rows) > 0 {
		alignRight(rows, targets, max(width-1, 1))
		// The buttons keep the bottom rows. A field with the focus gives way to them only if it cannot be drawn
		// above them; a button with the focus never does, and the fields get what is left.
		need := len(rows) + 1
		var view string
		var ts []Target
		ok := false
		if height > need {
			view, ts, ok = f.fieldsView(styles, width, height-need)
		}
		if ok {
			lines := strings.Split(view, "\n")
			lines = append(lines, Pad("", width))
			for _, row := range rows {
				lines = append(lines, Pad(Clip(row, width), width))
			}
			// The free area of the form is the first target and reaches down to the buttons.
			ts[0].Rect.Height = height
			return strings.Join(lines, "\n"), append(ts, OffsetTargets(targets, 0, height-len(rows))...), true
		}
		if f.onButton() {
			if height < len(rows) {
				return f.sizeHint(width, height, styles), nil, false
			}
			lines := make([]string, height)
			for i := range lines {
				lines[i] = Pad("", width)
			}
			for i, row := range rows {
				lines[height-len(rows)+i] = Pad(Clip(row, width), width)
			}
			free := Target{Rect: Rect{Width: width, Height: height}, Zone: ZoneForm}
			return strings.Join(lines, "\n"), append([]Target{free}, OffsetTargets(targets, 0, height-len(rows))...), true
		}
	}
	return f.fieldsView(styles, width, height)
}

// fieldsView is View of the fields alone; ok is false where it asks for a larger terminal.
func (f *Form) fieldsView(styles Styles, width, height int) (view string, targets []Target, ok bool) {
	d, ok := f.pickLayout(styles, width, height)
	if !ok && f.peek != "" {
		// The section shown may not stand where the focused one does.
		f.unpeek()
		d, ok = f.pickLayout(styles, width, height)
	}
	if !ok {
		return f.sizeHint(width, height, styles), nil, false
	}
	view, targets = f.finish(d.lines, d.targets, d.row, d.top, d.x, width, height, styles)
	return view, targets, true
}

// pickLayout draws the fields in the first layout that holds the width and the height; ok is false where none
// does. Only where none does with the whole hint of the focused field does the hint give way, and then the line of
// the last saved value. At the last, a focused text area shows fewer rows.
func (f *Form) pickLayout(styles Styles, width, height int) (formDrawing, bool) {
	if d, ok := f.layoutOnce(styles, width, height); ok || f.focus < 0 {
		return d, ok
	}
	f.hintGives = true
	defer func() { f.hintGives, f.beforeGives = false, false }()
	if d, ok := f.layoutOnce(styles, width, height); ok {
		return d, ok
	}
	f.beforeGives = true
	d, ok := f.layoutOnce(styles, width, height)
	if ok || f.fields[f.focus].Kind != FieldTextArea {
		return d, ok
	}
	defer func() { f.areaRoom = 0 }()
	for f.areaRoom = min(f.fields[f.focus].mostRows(), height); f.areaRoom > 0; f.areaRoom-- {
		if d, ok = f.layoutOnce(styles, width, height); ok {
			break
		}
	}
	return d, ok
}

// layoutOnce is pickLayout with the hint as hintGives allows.
func (f *Form) layoutOnce(styles Styles, width, height int) (formDrawing, bool) {
	try := func(lay formLayout) (formDrawing, layoutResult) { return f.draw(lay, width, height, styles) }
	if f.listsSections(width) {
		if d, res := try(formLayout{list: true, boxed: true}); res == layoutDrawn {
			f.single = true
			return d, true
		} else if res == layoutNarrow {
			if d, res := try(formLayout{list: true}); res == layoutDrawn {
				f.single = true
				return d, true
			}
		}
	}
	f.single = false
	d, res := try(formLayout{boxed: !f.compact, headings: true})
	if res == layoutDrawn {
		return d, true
	}
	// The frames and headings give way to the width alone; where the height is short, the form asks for more.
	if res == layoutNarrow {
		if d, res = try(formLayout{headings: true}); res == layoutDrawn {
			return d, true
		}
		if d, res = try(formLayout{}); res == layoutDrawn {
			return d, true
		}
	}
	// Where another open section needs more width than the focused one, only the focused section stands with
	// its heading; the others come when the focus moves there.
	if res == layoutNarrow && f.focus >= 0 {
		if d, res = try(formLayout{headings: true, focused: true}); res == layoutDrawn {
			f.single = true
			return d, true
		}
	}
	return formDrawing{}, false
}

// finish cuts the lines to the screen, draws the open list of values below the focused field and adds the
// free area of the form beneath every other target.
func (f *Form) finish(lines []string, targets []Target, row, above, x, width, height int, styles Styles) (string, []Target) {
	out := make([]string, height)
	for i := range out {
		if i < len(lines) {
			out[i] = Pad(Clip(lines[i], width), width)
		} else {
			out[i] = strings.Repeat(" ", width)
		}
	}
	all := []Target{{Rect: Rect{Width: width, Height: height}, Zone: ZoneForm}}
	for _, t := range targets {
		// Under the open calendar only the symbol of its own field still answers.
		if t.Rect.Y < height && (!f.cal || t.Item == formCalendarRef+string(f.fields[f.focus].ID)) {
			all = append(all, t)
		}
	}
	if f.cal {
		box, ts := f.calendar(styles)
		boxW := lipgloss.Width(box[0])
		x0 := max(min(x, width-1-boxW), 0)
		// Below the field, else above it; it never covers the field itself.
		top := row + 1
		if top+len(box) > height && above-len(box) >= 0 {
			top = above - len(box)
		}
		if top >= height {
			top = 0 // nothing of it would show below the field
		}
		for i, line := range box {
			if y := top + i; y < height {
				line = Clip(line, width-x0)
				out[y] = ansi.Cut(out[y], 0, x0) + line + ansi.Cut(out[y], x0+lipgloss.Width(line), width)
			}
		}
		all = append(all, Target{Rect: Rect{X: x0, Y: top, Width: min(boxW, width-x0), Height: min(len(box), height-top)},
			Zone: ZoneForm, Item: formPanelRef})
		for _, t := range OffsetTargets(ts, x0, top) {
			if t.Rect.Y < height && t.Rect.X+t.Rect.Width <= width {
				all = append(all, t)
			}
		}
	}
	if f.open {
		n := len(f.fields[f.focus].Choices)
		below := height - row - 1
		// Below the field, else above it; it never covers the field itself. Where neither side holds every
		// value, the larger side shows a part of them around the mark, and where neither side holds even a
		// framed line, the list covers the form from its top.
		top, rows := row+1, n
		switch {
		case n+2 <= below:
		case n+2 <= above:
			top = above - n - 2
		case max(below, above) >= 3 && below >= above:
			rows = below - 2
		case max(below, above) >= 3:
			top, rows = 0, above-2
		default:
			top, rows = 0, max(height-2, 1)
		}
		box, ts := f.valueList(styles, width-1-x, rows, height >= 3)
		for i, line := range box {
			if y := top + i; y < height {
				out[y] = ansi.Cut(out[y], 0, x) + line + ansi.Cut(out[y], x+lipgloss.Width(line), width)
			}
		}
		all = append(all, Target{Rect: Rect{X: x, Y: top, Width: min(lipgloss.Width(box[0]), width-x), Height: min(len(box), height-top)},
			Zone: ZoneForm, Item: formPanelRef})
		for _, t := range OffsetTargets(ts, x, top) {
			if t.Rect.Y < height {
				all = append(all, t)
			}
		}
	}
	return strings.Join(out, "\n"), all
}

// valueList draws the open list of values of the focused field in at most width cells and rows lines of values,
// framed where framed, and returns a target per value it shows and one for the scroll bar, counted from its top left.
// Where the values do not fit, it shows those around the mark.
func (f *Form) valueList(styles Styles, width, rows int, framed bool) ([]string, []Target) {
	field := f.fields[f.focus]
	labels := make([]string, len(field.Choices))
	inner := 0
	for j, c := range field.Choices {
		labels[j] = Escape(c.shown(f.text))
		inner = max(inner, lipgloss.Width(labels[j])+2)
	}
	inner = max(min(inner, width-4), 1)
	// The window moves just as far as the mark needs to stay in view, and never ends above the last value with room
	// left below it.
	f.listRows = min(max(rows, 1), len(labels))
	first := f.values.place(len(labels), f.listRows, max(min(f.values.offset, f.pick), f.pick-f.listRows+1))
	var lines []string
	var targets []Target
	for j := first; j < first+f.listRows; j++ {
		targets = append(targets, Target{Rect: Rect{Y: len(lines), Width: inner, Height: 1}, Zone: ZoneForm,
			Action: f.keys.Enter, Item: formOptionRef + string(field.ID) + "\x00" + string(field.Choices[j].ID)})
		lines = append(lines, styles.Row(labels[j], inner, j == f.pick))
	}
	bar := scrollbar{part: formValues{f}, at: first, shown: f.listRows, total: len(labels)}
	if lines, targets = styles.scrollBar(lines, targets, bar, inner, 0, f.listRows, ZoneForm); bar.last() > 0 {
		targets[len(targets)-1].Item = formPanelRef // a click beside the list closes it, and this one is none
	}
	if !framed {
		return lines, targets
	}
	return styles.PanelWith(PanelSpec{Lines: lines, Width: inner + 4, Height: len(lines) + 2, Focused: true, flush: true}), OffsetTargets(targets, 2, 1)
}

// draw lays the form out in lay and cuts it to height.
func (f *Form) draw(lay formLayout, width, height int, styles Styles) (formDrawing, layoutResult) {
	problems := f.otherProblems(max(width-1, 1), styles)
	for {
		d, res := f.drawBelow(lay, problems, width, height-len(problems), styles)
		if res != layoutShort || len(problems) == 0 {
			return d, res
		}
		// The problems without a field give way when the focused field does not fit beside them.
		problems = nil
	}
}

// drawBelow is draw under the lines of the problems without a field, in the height that is left.
func (f *Form) drawBelow(lay formLayout, problems []string, width, height int, styles Styles) (formDrawing, layoutResult) {
	top := len(problems)
	if !lay.list {
		var only SectionID
		if lay.focused {
			only = f.shownSection()
		}
		blocks, ok := f.blocks(max(width-1, 1), lay.boxed, lay.headings, only, styles)
		if !ok {
			return formDrawing{}, layoutNarrow
		}
		if f.compact && f.focus >= 0 {
			rows := 0
			for _, b := range blocks {
				rows += len(b.lines)
			}
			if rows > height {
				f.brief = true
				blocks, _ = f.blocks(max(width-1, 1), lay.boxed, lay.headings, only, styles)
				f.brief = false
			}
		}
		body, ok := f.fit(blocks, height, width-1, styles)
		if !ok {
			return formDrawing{}, layoutShort
		}
		body.targets = OffsetTargets(body.targets, 0, top)
		body.row += top
		body.top += top
		body.lines = append(append([]string(nil), problems...), body.lines...)
		return body, layoutDrawn
	}
	if f.look() == FieldsFlat {
		return f.drawBeside(problems, width, height, styles)
	}
	list, listTargets, listWidth := f.sectionList(styles)
	inner := width - listWidth - 1 - 4
	current := f.shownSection()
	section, _ := f.section(current)
	head := []string{styles.Render(StyleTitle, styles.Truncate(Escape(section.name(f.text)), inner))}
	if section.Lead != "" {
		head = append(head, styles.Render(StyleHint, styles.Truncate(Escape(f.text.Lookup(section.Lead)), inner)))
	}
	if lay.boxed {
		head = append(head, "")
	}
	blocks, ok := f.blocks(inner, lay.boxed, false, current, styles)
	if !ok {
		return formDrawing{}, layoutNarrow
	}
	if len(list) > height {
		return formDrawing{}, layoutShort
	}
	body, ok := f.fit(blocks, height-2-len(head), inner, styles)
	if !ok {
		return formDrawing{}, layoutShort
	}
	content := append(head, body.lines...)
	x0 := listWidth + 1 + 2
	d := formDrawing{lines: problems, row: top + 1 + len(head) + body.row, top: top + 1 + len(head) + body.top, x: x0 + body.x}
	panel := styles.PanelWith(PanelSpec{Lines: content, Width: inner + 4, Height: len(content) + 2, Focused: f.focused, flush: true})
	for i := range max(len(panel), len(list)) {
		left := strings.Repeat(" ", listWidth)
		if i < len(list) {
			left = list[i]
		}
		right := ""
		if i < len(panel) {
			right = panel[i]
		}
		d.lines = append(d.lines, left+" "+right)
	}
	d.targets = append(OffsetTargets(listTargets, 0, top), OffsetTargets(body.targets, x0, top+1+len(head))...)
	return d, layoutDrawn
}

// fit cuts blocks to height lines: all of them where they fit, otherwise whole fields around the focus beside a scroll
// bar in column barAt. It is not ok where the focused field does not fit.
func (f *Form) fit(blocks []formBlock, height, barAt int, styles Styles) (formDrawing, bool) {
	at := max(slices.IndexFunc(blocks, func(b formBlock) bool { return b.field == f.focus }), 0)
	above := []int{0}
	for _, b := range blocks {
		above = append(above, above[len(above)-1]+len(b.lines))
	}
	total := above[len(blocks)]
	// The blank row that ends the last field shown needs no room.
	whole := height + f.gap()
	if over := above[min(at+1, len(blocks))] - above[at] - whole; over > 0 && f.focus >= 0 && f.hintGives && len(blocks[at].hint) >= over {
		// The hint of the focused field gives way, its end first, before the form asks for more room.
		blocks = slices.Clone(blocks)
		blocks[at] = blocks[at].cutHint(over, styles)
		for i := at + 1; i < len(above); i++ {
			above[i] -= over
		}
	}
	// around are the whole blocks shown with block i in view, below it first.
	around := func(i int) (start, end int) {
		start, end = i, i+1
		for grew := true; grew; {
			grew = false
			if end < len(blocks) && above[end+1]-above[start] <= whole {
				end, grew = end+1, true
			}
			if f.focus >= 0 && start > 0 && above[end]-above[start-1] <= whole {
				start, grew = start-1, true
			}
		}
		return start, end
	}
	start, end := 0, len(blocks)
	f.stops, f.lastLine, f.seen = nil, 0, formWindow{}
	if f.focus < 0 {
		// Nothing has the focus: the fields scroll, and the last position shows the end of the fields.
		last := max(len(blocks)-1, 0)
		for last > 0 && total-above[last-1] <= whole {
			last--
		}
		f.maxScroll, f.scroll = last, max(min(f.scroll, last), 0)
	}
	if total > whole && height >= 0 {
		if start, end = around(at); f.focus < 0 {
			start, end = around(f.scroll)
		}
	}
	// Another section may stand without the focused field, and then even a tall field of it is shown cut.
	away := f.peek != "" && !slices.ContainsFunc(blocks, func(b formBlock) bool { return b.field == f.focus })
	if whole < above[end]-above[start] && (!away || height < 1) {
		return formDrawing{}, false
	}
	if f.focus < 0 {
		f.page = end - start
	}
	top, bottom := above[start], above[end]
	if total > whole && f.focus >= 0 && height > 0 {
		takes := func(b formBlock) bool { return b.field >= 0 && f.takes(b.field) }
		w := formWindow{above: above, height: height, whole: whole, hi: above[len(blocks)], row: -1}
		if blocks[at].field == f.focus {
			w.row = above[at] + blocks[at].row
		}
		for i := at - 1; i >= 0; i-- {
			if takes(blocks[i]) {
				w.lo = above[i+1]
				break
			}
		}
		if n := slices.IndexFunc(blocks[at+1:], takes); n >= 0 {
			w.hi = above[at+1+n]
		}
		if f.peek != "" && f.scroll < 0 {
			first := slices.IndexFunc(blocks, func(b formBlock) bool { return b.field >= 0 && f.fields[b.field].Section == f.peek })
			f.scroll = above[max(first, 0)]
		}
		switch {
		case f.away && f.wheeled:
			top = min(f.scroll, w.maxTop())
			if f.peek != "" {
				f.scroll = top
			}
			bottom = w.cut(top)
		case f.away:
			top = min(f.scroll, w.last())
			if f.peek != "" {
				f.scroll = top
			}
			bottom = w.bottom(top)
		}
		w.top, w.end = top, bottom
		f.seen = w
	}
	var d formDrawing
	for i, b := range blocks {
		from := above[i] - top
		if above[i+1] <= top || above[i] >= bottom {
			continue
		}
		if b.field == f.focus {
			d.row, d.x, d.top = from+b.row, b.x, from+b.top
		}
		for _, t := range OffsetTargets(b.targets, 0, from) {
			// The wheel cuts fields, and what is left of one still answers a click.
			if f.away && f.wheeled && t.Item != scrollRef {
				end := min(t.Rect.Y+t.Rect.Height, bottom-top, height)
				t.Rect.Y = max(t.Rect.Y, 0)
				if t.Rect.Height = end - t.Rect.Y; t.Rect.Height <= 0 {
					continue
				}
			}
			if t.Rect.Y >= 0 && t.Rect.Y+t.Rect.Height <= bottom-top {
				d.targets = append(d.targets, t)
			}
		}
		d.lines = append(d.lines, b.lines[max(-from, 0):min(len(b.lines), bottom-above[i])]...)
	}
	d.lines = d.lines[:min(len(d.lines), max(height, 0))]
	if total <= whole {
		if f.gap() > 0 && len(d.lines) == total {
			d.lines = d.lines[:total-1]
		}
		return d, true
	}
	if f.focus < 0 {
		f.stops = slices.Clone(above[:f.maxScroll+1])
	}
	bar := scrollbar{part: f, at: top, shown: bottom - top, total: above[len(blocks)]}
	f.lastLine = bar.last()
	d.lines, d.targets = styles.scrollBar(d.lines, d.targets, bar, barAt, 0, height, ZoneForm)
	return d, true
}

// cutHint is b with its last n hint lines left out; the last line that stays ends in "…", and where no line
// stays the hint is gone. Targets below the hint move up, those on a line left out go.
func (b formBlock) cutHint(n int, styles Styles) formBlock {
	keep := len(b.hint) - n
	end := b.hintAt + len(b.hint)
	out := b
	out.lines = append([]string(nil), b.lines[:b.hintAt]...)
	for j, l := range b.hint[:keep] {
		if j == keep-1 {
			l = styles.Truncate(l+styles.Glyph(GlyphEllipsis), max(b.width-len(b.indent), 1))
		}
		out.lines = append(out.lines, b.indent+styles.Render(StyleHint, l))
	}
	out.lines = append(out.lines, b.lines[end:]...)
	out.targets = nil
	for _, t := range b.targets {
		switch {
		case t.Rect.Y >= end:
			t.Rect.Y -= n
		case t.Rect.Y >= b.hintAt+keep:
			continue
		}
		out.targets = append(out.targets, t)
	}
	out.hint = b.hint[:keep]
	return out
}

// maxHintHeight bounds the search of sizeHint for the height a form needs.
const maxHintHeight = 1 << 12

// sizeHint asks for a terminal large enough for the focused field. The height is the least the layouts of
// the form draw in, found by drawing them, so every line they add to the field counts.
func (f *Form) sizeHint(width, height int, styles Styles) string {
	return f.sizeHintOver(width, height, nil, styles)
}

// sizeHintOver is sizeHint for fields over a save bar or buttons, whose rows bar counts for a width; nil for none.
func (f *Form) sizeHintOver(width, height int, bar func(width int) int, styles Styles) string {
	label := 0
	if f.focus < 0 || f.settings() {
		// Without a focused field the tallest one has to fit, and settings share one column of labels.
		for i := range f.fields {
			label = max(label, f.labelWidth(f.fields[i].Section))
		}
	} else {
		label = f.labelWidth(f.fields[f.focus].Section)
	}
	needW := f.markWidth() + 2 + min(label, minLabelColumn) + 1 + minFlatValue + 1
	if f.look() == FieldsFlat && f.apply == nil {
		needW = 2 + minFlatValue + 1
	}
	needH := 0
	single := f.single
	defer func() { f.single = single }() // the probes set theirs
	if f.focus >= 0 && (bar != nil || !f.onButton()) {
		needH = f.neededHeight(max(width, needW), styles)
		f.seen = formWindow{} // drawing the probes left theirs
	}
	if needH == 0 {
		// No field has the focus, or a button has it: the height is that of the tallest field in question.
		needH = 1
		if blocks, ok := f.blocks(max(width-1, f.markWidth()+2+minLabelColumn+1+minFlatValue), false, false, "", styles); ok {
			for _, b := range blocks {
				if b.field == f.focus || f.focus < 0 {
					needH = max(needH, len(b.lines))
				}
			}
		}
	}
	if bar != nil {
		needH += bar(max(width, needW))
	}
	lines := []string{
		styles.Render(StyleTitle, Escape(f.text.Lookup(TextResizeTitle))),
		Escape(f.text.Lookup(TextResizeNeed, needW, needH)),
		Escape(f.text.Lookup(TextResizeHave, max(width, f.wide), height)),
	}
	out := make([]string, height)
	for i := range out {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		out[i] = Pad(Clip(line, width), width)
	}
	return strings.Join(out, "\n")
}

// neededHeight is the least height the fields draw in at width, 0 where none up to maxHintHeight does. Drawing
// scrolls the line of a field to its cursor, so the offsets are put back.
func (f *Form) neededHeight(width int, styles Styles) int {
	offsets := make([]int, len(f.fields))
	tops := make([]int, len(f.fields))
	for i := range f.fields {
		offsets[i], tops[i] = f.fields[i].line.offset, f.fields[i].top
	}
	defer func() {
		for i := range f.fields {
			f.fields[i].line.offset, f.fields[i].top = offsets[i], tops[i]
		}
	}()
	fits := func(h int) bool { _, ok := f.pickLayout(styles, width, h); return ok }
	hi := 1
	for !fits(hi) {
		if hi *= 2; hi > maxHintHeight {
			return 0
		}
	}
	// A height that draws is always followed by one that does, so the least is found by halving.
	lo := hi/2 + 1
	for lo < hi {
		if mid := (lo + hi) / 2; fits(mid) {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	return hi
}

// otherProblems are the lines of the problems that stand under no field.
func (f *Form) otherProblems(width int, styles Styles) []string {
	var lines []string
	for _, p := range f.other {
		lines = append(lines, f.problemLines(p, width, "", styles)...)
	}
	for _, w := range f.warnOther {
		lines = append(lines, f.warningLines(w, width, "", styles)...)
	}
	return lines
}

// warningLines is a warning in the style of a warning, led by the warning glyph, which tells it from a problem
// without colour.
func (f *Form) warningLines(w FormWarning, width int, indent string, styles Styles) []string {
	var lines []string
	for _, l := range Wrap(styles.Glyph(GlyphWarning)+" "+Escape(f.redact(w.Text)), max(width-len(indent), 1)) {
		lines = append(lines, indent+styles.Render(StyleWarn, l))
	}
	return lines
}

func (f *Form) problemLines(p FormProblem, width int, indent string, styles Styles) []string {
	text := p.Cause
	if p.NextStep != "" {
		sep := ": "
		if strings.HasSuffix(text, ".") {
			sep = " "
		}
		text += sep + p.NextStep
	}
	var lines []string
	for _, l := range Wrap(problemMark+" "+Escape(f.redact(text)), max(width-len(indent), 1)) {
		lines = append(lines, indent+styles.Render(StyleFail, l))
	}
	return lines
}

// redact replaces what was typed into a masked field wherever a problem repeats it.
func (f *Form) redact(text string) string {
	for i := range f.fields {
		field := &f.fields[i]
		if !field.Kind.secret() {
			continue
		}
		secret := field.line.bytes()
		text = redactSecret(text, secret)
		if field.Kind == FieldMaskedBlock {
			// A problem may quote one line of a block, which redactSecret alone would not find.
			for _, line := range bytes.Split(secret, []byte("\n")) {
				if len(bytes.TrimSpace(line)) > 0 {
					text = redactSecret(text, line)
				}
			}
		}
		clear(secret)
	}
	return text
}

func (f *Form) label(i int) string {
	if text := f.fields[i].LabelText; text != "" {
		return Escape(text)
	}
	return Escape(f.text.Lookup(f.fields[i].Label))
}

// labelWidth is the width of the longest label of the fields of a section, in settings of all sections.
func (f *Form) labelWidth(section SectionID) int {
	w := 0
	for i := range f.fields {
		if f.fields[i].Section == section || f.settings() {
			w = max(w, lipgloss.Width(f.label(i)))
		}
	}
	return w
}

// sectionTitle is the title of a section with the marks of a closed section, of one with a problem and, where
// no field has a problem, of one with a warning.
func (f *Form) sectionTitle(s FormSection, styles Styles) (string, bool) {
	closed := f.closed(s.ID)
	text := Escape(s.name(f.text))
	if closed {
		text += " " + Escape(f.text.Lookup(TextFormSectionClosed))
	}
	warned := false
	for i := range f.fields {
		if f.fields[i].Section != s.ID {
			continue
		}
		if len(f.problems[f.fields[i].ID]) > 0 || f.dateShown(i) {
			text += " " + problemMark
			warned = false
			break
		}
		warned = warned || len(f.warnings[f.fields[i].ID]) > 0
	}
	if warned {
		text += " " + styles.Glyph(GlyphWarning)
	}
	return text, closed
}

// sectionList draws the numbered sections in a panel, the one of the focus behind ">" as a filled bar while
// the form has the focus and a closed one dimmed, and returns it with a target per section and its width.
func (f *Form) sectionList(styles Styles) ([]string, []Target, int) {
	current := f.shownSection()
	texts := make([]string, len(f.sections))
	dim := make([]bool, len(f.sections))
	inner := 0
	for i, s := range f.sections {
		title, closed := f.sectionTitle(s, styles)
		texts[i], dim[i] = strconv.Itoa(i+1)+" "+title, closed
		inner = max(inner, 2+lipgloss.Width(texts[i]))
	}
	mark := 0
	if f.marks() {
		mark = 2 // a blank and the mark, kept free so the list keeps its width
	}
	inner += mark
	lines := make([]string, len(texts))
	var targets []Target
	for i, s := range f.sections {
		text := Pad(texts[i], inner-2-mark)
		changed := mark > 0 && f.marked(s.ID)
		line := "  " + text
		if dim[i] {
			line = styles.Render(StyleHint, line)
		}
		switch {
		case s.ID == current && f.focused && changed:
			line = styles.Render(StyleActiveRow, "> "+text+" "+styles.Glyph(GlyphStatus))
		case s.ID == current && f.focused:
			line = styles.Render(StyleActiveRow, Pad("> "+text, inner))
		case changed:
			line += " " + f.changeMark(styles)
		}
		line = Pad(line, inner)
		lines[i] = line
		targets = append(targets, Target{Rect: Rect{X: 2, Y: 1 + i, Width: inner, Height: 1}, Zone: ZoneForm,
			Item: formSectionRef + string(s.ID)})
	}
	return styles.Panel("", "", lines, inner+4, len(lines)+2, false), targets, inner + 4
}

// blocks lays out the fields in width cells, framed or on one line, with the headings of the sections where
// headings is set, and only the fields of the section only where it is set. Each section has its own label
// column. ok is false where the values do not fit beside the labels. A heading stands in the block of the
// first field of its section, so it scrolls with it.
func (f *Form) blocks(width int, boxed, headings bool, only SectionID, styles Styles) ([]formBlock, bool) {
	cols := map[SectionID]int{}
	for i := range f.fields {
		section := f.fields[i].Section
		if _, ok := cols[section]; !ok {
			cols[section] = min(f.labelWidth(section), max(minLabelColumn, width/3))
		}
		valueW := width - (f.markWidth() + f.markerWidth() + cols[section] + 1)
		if f.look() == FieldsFlat {
			if f.apply == nil {
				valueW = width // the label stands above
			}
			valueW -= 2 // the padding of the surface
		}
		if (only == "" || section == only) && !f.closed(section) && !f.hides(i) &&
			(boxed && f.look() == FieldsFramed && valueW-4 < minBoxInner || valueW < minFlatValue) {
			return nil, false
		}
	}
	var out []formBlock
	var last SectionID
	var head *formBlock
	gap := make([]string, f.gap())
	flush := func() {
		if head != nil {
			out = append(out, *head)
			head = nil
		}
	}
	for i := range f.fields {
		field := &f.fields[i]
		if only != "" && field.Section != only || f.hides(i) {
			continue
		}
		if headings && f.shown.titles() && field.Section != "" && field.Section != last {
			flush()
			last = field.Section
			s, _ := f.section(field.Section)
			title, closed := f.sectionTitle(s, styles)
			if closed && f.marked(s.ID) {
				title += " " + f.changeMark(styles)
			}
			head = &formBlock{field: -1, lines: []string{styles.Render(StyleTitle, title)},
				targets: []Target{{Rect: Rect{Width: width, Height: 1}, Zone: ZoneForm, Item: formSectionRef + string(s.ID)}}}
			head.lines = append(head.lines, gap...)
		}
		if f.closed(field.Section) {
			continue
		}
		b := f.block(i, width, cols[field.Section], boxed, styles)
		if head != nil {
			n := len(head.lines)
			b.lines, b.targets = append(head.lines, b.lines...), append(head.targets, OffsetTargets(b.targets, 0, n)...)
			b.row, b.top, b.hintAt = n+b.row, n+b.top, n+b.hintAt
			head = nil
		}
		b.lines = append(b.lines, gap...)
		out = append(out, b)
	}
	flush()
	return out, true
}

// block draws field i: the mark of a changed field, the marker and label in their column, the value framed or on
// its surface, the hint under the focused field, in settings under every one, and the problems of the field. A label
// longer than the column wraps inside it.
func (f *Form) block(i, width, labelCol int, boxed bool, styles Styles) formBlock {
	field := &f.fields[i]
	focused := f.showsFocus(i)
	headW := f.markWidth() + f.markerWidth() + labelCol + 1
	valueW := width - headW
	flat := f.look() == FieldsFlat
	settings := f.settings()
	stacked := flat && !settings
	if stacked {
		headW, valueW, labelCol = 0, width, width-f.markWidth()-1
	}
	if settings {
		valueW = min(valueW, f.settingsWidth())
		headW = width - valueW
		labelCol = headW - f.markWidth() - f.markerWidth() - 1
	}
	labels := Wrap(f.label(i), max(labelCol, 1))
	heads := make([]string, len(labels))
	for j, l := range labels {
		marker := "  "
		if focused && j == 0 {
			marker = "> "
		}
		if flat {
			marker = ""
		}
		heads[j] = marker + Pad(l, labelCol) + " "
		if focused {
			heads[j] = styles.Render(StyleActive, heads[j])
		}
		switch {
		case j == 0 && f.marks() && f.saves(i) && field.unsaved():
			heads[j] = f.changeMark(styles) + heads[j]
		case f.marks():
			heads[j] = " " + heads[j]
		}
	}
	blank := strings.Repeat(" ", headW)
	b := formBlock{field: i}
	// head is the label part of line j of the value, counted from the first line of the value.
	head := func(j int) string {
		if j < len(heads) {
			return heads[j]
		}
		return blank
	}
	switch {
	case stacked:
		values, ticks := f.valueLines(i, valueW-2, styles)
		b.lines = append(b.lines, heads...)
		for _, v := range values {
			b.lines = append(b.lines, styles.fieldSurface(" "+v, valueW))
		}
		b.targets = append(b.targets, OffsetTargets(ticks, 1, len(heads))...)
		b.row, b.x = len(b.lines), 0
		b.lines = append(b.lines, styles.fieldRule(valueW, focused))
	case settings:
		values, ticks := f.valueLines(i, valueW-2, styles)
		for len(values) < len(heads) {
			values = append(values, "")
		}
		for j, v := range values {
			b.lines = append(b.lines, Clip(head(j), headW-1)+styles.settingRow(v, valueW, focused, j == len(values)-1))
		}
		b.targets = append(b.targets, OffsetTargets(ticks, headW+1, 0)...)
		b.row, b.x = len(b.lines)-1, headW
	case boxed:
		values, ticks := f.valueLines(i, valueW-4, styles)
		for len(values) < len(heads) {
			values = append(values, "")
		}
		box := styles.Panel("", "", values, valueW, len(values)+2, focused)
		for j, line := range box {
			if j == 0 || j == len(box)-1 {
				b.lines = append(b.lines, blank+line)
			} else {
				b.lines = append(b.lines, head(j-1)+line)
			}
		}
		b.targets = append(b.targets, OffsetTargets(ticks, headW+2, 1)...)
		b.row, b.x = len(box)-1, headW
	default:
		values, ticks := f.valueLines(i, valueW, styles)
		for len(values) < len(heads) {
			values = append(values, "")
		}
		// Only the focused field stands on a surface, so two fields never run together.
		surface := lipgloss.NewStyle()
		if focused {
			surface = fieldStyle(styles, true)
		}
		for j, v := range values {
			b.lines = append(b.lines, head(j)+surface.Render(keepOpen(Pad(Clip(v, valueW), valueW), openingOf(surface))))
		}
		b.targets = append(b.targets, OffsetTargets(ticks, headW, 0)...)
		b.row, b.x = 0, headW
	}
	action := ActionID("")
	if field.Kind == FieldChoice || field.Kind == FieldList {
		action = f.keys.Enter
	}
	if field.Kind != FieldReadOnly {
		row := Target{Rect: Rect{Width: width, Height: len(b.lines)}, Zone: ZoneForm, Action: action, Item: formFieldRef + string(field.ID)}
		b.targets = append([]Target{row}, b.targets...)
	}
	indent := blank
	if flat {
		indent = strings.Repeat(" ", f.markWidth())
	} else if valueW < 2*minFlatValue {
		indent = "    "
	}
	if focused && (field.Kind == FieldPath || field.Kind == FieldTags) {
		rows, targets := field.line.rows(max(width-len(indent), 1), styles)
		b.targets = append(b.targets, OffsetTargets(targets, len(indent), len(b.lines))...)
		for _, r := range rows {
			b.lines = append(b.lines, indent+r)
		}
	}
	extras := !f.brief || i == f.focus
	if len(field.Offers) > 0 && extras {
		rows, targets := f.offerRows(i, max(width-len(indent), 1), styles)
		b.targets = append(b.targets, OffsetTargets(targets, len(indent), len(b.lines))...)
		for _, r := range rows {
			b.lines = append(b.lines, indent+r)
		}
	}
	showHint := field.Hint != "" && (settings || focused && field.Kind != FieldReadOnly)
	text := ""
	if showHint {
		text = Escape(f.text.Lookup(field.Hint))
	}
	// Settings show the hint without the focus too, so a note with the same text would stand twice.
	if field.Note != "" && extras && !(settings && Escape(field.Note) == text) {
		lines := Wrap(Escape(field.Note), max(width-len(indent), 1))
		if i == f.focus {
			b.hint, b.hintAt, b.width, b.indent = lines, len(b.lines), width, indent
		} else if len(lines) > noteRowsMost {
			lines = lines[:noteRowsMost]
			lines[noteRowsMost-1] = styles.Truncate(lines[noteRowsMost-1]+styles.Glyph(GlyphEllipsis), max(width-len(indent), 1))
		}
		for _, l := range lines {
			b.lines = append(b.lines, indent+styles.Render(StyleHint, l))
		}
	}
	sign := strings.TrimSpace(styles.Glyph(GlyphInfo))
	showSign := focused && field.More && f.keys.Info != "" && !f.explained
	if showHint || showSign {
		if showSign {
			// The sign wraps with the hint as one more word, so it is never cut.
			text = strings.TrimSpace(text + styles.Glyph(GlyphInfo))
		}
		lines := Wrap(text, max(width-len(indent), 1))
		if i == f.focus {
			if len(b.hint) == 0 {
				b.hintAt = len(b.lines)
			}
			b.hint, b.width, b.indent = append(b.hint, lines...), width, indent
		}
		for j, l := range lines {
			b.lines = append(b.lines, indent+styles.Render(StyleHint, l))
			if showSign && j == len(lines)-1 {
				w := lipgloss.Width(sign)
				b.targets = append(b.targets, Target{Rect: Rect{X: len(indent) + lipgloss.Width(l) - w, Y: len(b.lines) - 1, Width: w, Height: 1},
					Zone: ZoneForm, Action: f.keys.Info, Item: formInfoRef + string(field.ID)})
			}
		}
	}
	for _, p := range f.problems[field.ID] {
		b.lines = append(b.lines, f.problemLines(p, width, indent, styles)...)
	}
	if p, ok := f.dateProblem(i); ok {
		b.lines = append(b.lines, f.problemLines(p, width, indent, styles)...)
	}
	for _, w := range f.warnings[field.ID] {
		b.lines = append(b.lines, f.warningLines(w, width, indent, styles)...)
	}
	return b
}

// markerWidth is the width of the column of the marker ">", which a flat form leaves out.
func (f *Form) markerWidth() int {
	if f.look() == FieldsFlat {
		return 0
	}
	return 2
}

// valueRows draws the value of field i in width cells and returns the targets of its tick boxes, counted
// from the top left of the value.
func (f *Form) valueRows(i, width int, styles Styles) ([]string, []Target) {
	field := &f.fields[i]
	focused := f.showsFocus(i)
	hint := func(id TextID) []string {
		return []string{styles.Render(StyleHint, styles.Truncate(Escape(f.text.Lookup(id)), width))}
	}
	// A secret is never turned into a string, here nor in shownValue.
	var text string
	if !field.Kind.secret() {
		text = field.line.String()
	}
	switch field.Kind {
	case FieldTextArea:
		return f.areaRows(i, width, styles)
	case FieldTags:
		return f.chips(i, width, styles)
	case FieldText, FieldPath:
		switch {
		case focused:
			return []string{field.line.view(width, styles, true, "")}, []Target{lineTarget(&field.line.textLine, 0, 0, width)}
		case text == "":
			return hint(TextFormEmpty), nil
		}
		return Wrap(Escape(text), width), nil
	case FieldMasked:
		switch {
		case focused:
			return []string{field.line.view(width, styles, true, styles.Glyph(GlyphMask))}, []Target{lineTarget(&field.line.textLine, 0, 0, width)}
		case len(field.line.runes) > 0:
			return hint(TextFormMaskedEntered), nil
		case field.Stored:
			return hint(TextFormMaskedKept), nil
		}
		return hint(TextFormEmpty), nil
	case FieldMaskedBlock:
		switch {
		case len(field.line.runes) > 0:
			lines := 0
			for _, r := range field.line.runes {
				if r == '\n' {
					lines++
				}
			}
			if field.line.runes[len(field.line.runes)-1] != '\n' {
				lines++
			}
			return []string{styles.Render(StyleHint, styles.Truncate(Escape(f.text.Lookup(TextFormBlockEntered, lines)), width))}, nil
		case field.Stored:
			return hint(TextFormMaskedKept), nil
		case focused:
			return hint(TextFormBlockEmpty), nil
		}
		return hint(TextFormEmpty), nil
	case FieldChoice:
		label := Escape(field.Choices[field.choice].shown(f.text))
		room := max(width-2, 1)
		return []string{Pad(styles.Truncate(label, room), room) + " " + styles.Glyph(GlyphExpanded)}, nil
	case FieldMultiple:
		return f.ticks(i, width, styles)
	case FieldKey:
		switch {
		case focused && f.capture:
			return hint(TextFormKeyPress), nil
		case text == "":
			return hint(TextFormEmpty), nil
		}
		return []string{styles.Truncate(Escape(text), width)}, nil
	case FieldDate:
		symbol := styles.Glyph(GlyphCalendar)
		sw := lipgloss.Width(symbol)
		room, targets := width, []Target(nil)
		if width-sw-1 >= minFlatValue {
			// The symbol is the entry to the calendar and stays at the right end of the value.
			room = width - sw - 1
			targets = []Target{{Rect: Rect{X: room + 1, Width: sw, Height: 1}, Zone: ZoneForm, Action: f.keys.Enter, Item: formCalendarRef + string(field.ID), tipText: TextTooltipCalendar}}
		}
		var value string
		switch {
		case focused:
			value = field.line.view(room, styles, true, "")
			targets = append(targets, lineTarget(&field.line.textLine, 0, 0, room))
		case text == "":
			value = Pad(styles.Render(StyleHint, styles.Truncate(Escape(f.text.Lookup(TextFormEmpty)), room)), room)
		default:
			value = Pad(styles.Truncate(Escape(text), room), room)
		}
		if width-sw-1 < minFlatValue {
			return []string{value}, targets
		}
		return []string{value + " " + symbol}, targets
	case FieldList:
		if text == "" {
			return hint(TextValueNone), nil
		}
		return []string{styles.Truncate(Escape(text), width)}, nil
	}
	line := Escape(text)
	if field.Hint != "" && !f.settings() {
		line += " (" + Escape(f.text.Lookup(field.Hint)) + ")"
	}
	return Wrap(line, width), nil
}

// ticks draws the values of a multiple choice as tick boxes, the one under the cursor of the focused field
// behind ">", and breaks the line between values only. Each value is a target of the toggle key.
func (f *Form) ticks(i, width int, styles Styles) ([]string, []Target) {
	field := &f.fields[i]
	var lines []string
	var targets []Target
	line, x := "", 0
	for j, c := range field.Choices {
		lead := " "
		if f.showsFocus(i) && j == field.cursor {
			lead = styles.Render(StyleActive, ">")
		}
		part := lead + styles.TickBox(field.ticked[j]) + " " + Escape(c.shown(f.text))
		w := lipgloss.Width(part)
		if x > 0 && x+1+w > width {
			lines, line, x = append(lines, line), "", 0
		}
		if x > 0 {
			line += " "
			x++
		}
		targets = append(targets, Target{Rect: Rect{X: x, Y: len(lines), Width: min(w, width-x), Height: 1}, Zone: ZoneForm,
			Action: f.keys.Toggle, Item: formTickRef + string(field.ID) + "\x00" + string(c.ID)})
		line += part
		x += w
	}
	return append(lines, line), targets
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// enterAnswers reports whether enter now gives the button of the action id without it having the focus.
func (f *Form) enterAnswers(id ActionID) bool {
	return (f.enter == id || f.lastEnter == id && f.markedOffer() == nil && f.onLast()) && id != "" && !f.onButton() && !f.open && !f.cal && !f.capture && f.focus >= 0 &&
		f.fields[f.focus].Kind != FieldDate
}

// buttonRows draws the buttons in rows of at most width cells and returns a target per button, counted from the
// top left of the rows. The one enter gives from a field is marked as the focused one is.
func (f *Form) buttonRows(width int, styles Styles) ([]string, []Target) {
	var cells []buttonCell
	for j, b := range f.buttons {
		kind, enter := ButtonNormal, f.enterAnswers(b.Action)
		if enter {
			kind = ButtonPrimary
		}
		cells = append(cells, buttonCell{styles.Button(kind, f.text.Lookup(b.Label), enter || f.focused && f.btn == j),
			Target{Zone: ZoneForm, Action: b.Action, Item: formButtonRef + strconv.Itoa(j), tipFor: b.Action}})
	}
	return flowButtons(cells, width)
}

// unanswered is hints without those the buttons already show. An open list, the calendar and a captured key
// give the keys another meaning, so their hints all stay.
func (f *Form) unanswered(hints []Hint) []Hint {
	if f.open || f.cal || f.capture {
		return hints
	}
	return slices.DeleteFunc(slices.Clone(hints), func(h Hint) bool {
		if h.Action == f.keys.Enter && (f.onButton() || f.enterAnswers(f.enter) || f.enterAnswers(f.lastEnter)) {
			return true
		}
		return slices.ContainsFunc(f.buttons, func(b FormButton) bool { return b.Action == h.Action })
	})
}

// fieldRows is the height the form needs at width with no list or calendar open.
func (f *Form) fieldRows(styles Styles, width int) int {
	c := *f
	// The buttons keep the bottom rows of the form, so they are measured apart from the fields, and with the
	// focus on a field, which may add the line of its hint.
	c.open, c.cal, c.btn = false, false, -1
	buttons, _ := c.buttonRows(max(width-1, 1), styles)
	c.buttons = nil
	view, _ := c.View(styles, width, 60)
	rows := strings.Split(view, "\n")
	for len(rows) > 1 && strings.TrimSpace(rows[len(rows)-1]) == "" {
		rows = rows[:len(rows)-1]
	}
	return len(rows) + len(buttons) + 1
}

// Overlay draws the form with styles over screen, the drawn screen of width by height cells, in the way of
// Dialog.Overlay: the screen dimmed and without its colours, and the form with its buttons and the key line of
// Hints in its frame under FormSpec.Title, centred in room, the part of the screen it may cover. The targets are
// the form's alone, so the screen behind it takes no click. ok is false where room is too small for the
// form, also where only the open list of values or the calendar no longer fits; the application then draws
// View in the workspace and Hints in the action bar.
func (f *Form) Overlay(styles Styles, screen string, width, height int, room Rect) (view string, targets []Target, ok bool) {
	title := ""
	if f.title != "" {
		title = f.text.Lookup(f.title)
	}
	f.window = true
	return f.drawModal(styles, title, f.Hints(), f.table, f.text, screen, width, height, room)
}

// drawModal is the form in its frame over screen, shared by Form.Overlay and the modal of the log view: the
// fields with the open list or calendar, the buttons, a gap and the key line made of the hints no button
// shows.
func (f *Form) drawModal(styles Styles, title string, hints []Hint, keys *Keymap, text Translator, screen string, width, height int, room Rect) (string, []Target, bool) {
	// The modal always has the focus; SetFocused concerns View alone.
	defer func(on bool) { f.focused = on }(f.focused)
	f.focused = true
	inner := min(dialogMaxInner, room.Width-8)
	if inner < dialogMinInner {
		return "", nil, false
	}
	extra := 0
	switch {
	case f.cal:
		box, _ := f.calendar(styles)
		extra = len(box)
	case f.open:
		extra = len(f.fields[f.focus].Choices) + 2
	}
	formH := f.fieldRows(styles, inner+1) + extra
	if formH+2+2 > room.Height {
		if !f.scrolls {
			return "", nil, false
		}
		formH = room.Height - 2 - 2
		if _, _, fits := f.viewLead(styles, inner+1, formH); !fits || formH < 1 {
			return "", nil, false
		}
	}
	// The last column of the form, for its scroll bar, is the padding of the frame.
	body, ts := f.View(styles, inner+1, formH)
	lines := strings.Split(body, "\n")
	keyLine, kt := styles.keyLines(keys.Hints(f.unanswered(hints), f.Input(), text), inner, true)
	ts = append(ts, OffsetTargets(kt, 0, len(lines))...)
	lines = append(lines, keyLine...)
	for i, line := range lines {
		lines[i] = Pad(Clip(line, inner+1), inner+1)
	}
	box, closing := styles.windowPanel(PanelSpec{Title: title, Lines: lines, Width: inner + 4, Height: len(lines) + 2, Focused: true, flush: true}, f.keys.Back)
	top := room.Y + (room.Height-len(box))/2
	left := room.X + (room.Width-inner-4)/2
	ts = append(ts, OffsetTargets(closing, -2, -1)...)
	ts = withOutside(f.outside, f, OffsetTargets(ts, left+2, top+1), width, height, Rect{X: left, Y: top, Width: inner + 4, Height: len(box)})
	return overlay(screen, box, width, height, top, left, styles), ts, true
}
