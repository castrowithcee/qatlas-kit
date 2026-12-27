package tui

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
)

const (
	// formOfferRef is a value of FormField.Offers, followed by the field ID and its index.
	formOfferRef = "\x00V"
	// offerRowsMost is how many rows of offered values stand under a field at once.
	offerRowsMost = 3
	// noteRowsMost is how many rows of its note a field without the focus shows.
	noteRowsMost = 2
)

// offerErrors are the reasons the offers of f are wrong.
func offerErrors(f FormField) []error {
	switch {
	case len(f.Offers) == 0:
		return nil
	case f.Kind != FieldText && f.Kind != FieldTextArea:
		return []error{errors.New("only a text field and a text area offer values")}
	case f.Kind == FieldText && slices.ContainsFunc(f.Offers, func(v string) bool { return strings.IndexFunc(v, unicode.IsControl) >= 0 }):
		return []error{errors.New("a one-line value on offer holds no control character")}
	}
	return nil
}

// offering is the focused field where it offers values, else nil.
func (f *Form) offering() *formField {
	if f.btn >= 0 || f.focus < 0 || len(f.fields[f.focus].Offers) == 0 {
		return nil
	}
	return &f.fields[f.focus]
}

// markedOffer is the focused field where one of the values it offers is marked, else nil.
func (f *Form) markedOffer() *formField {
	if field := f.offering(); field != nil && field.offer > 0 {
		return field
	}
	return nil
}

// offerHeld reports whether the marked value is the one in the field.
func (f *formField) offerHeld() bool { return f.Offers[f.offer-1] == f.line.String() }

// enterOffers marks the value that is in the focused field, else the first one, or takes the mark away for up. It
// reports false where the key is left to the form: up without a mark, down with one, and a field without offers.
func (f *Form) enterOffers(down bool) bool {
	field := f.offering()
	if field == nil || (field.offer > 0) == down {
		return false
	}
	field.offer = 0
	if down {
		field.offer = max(slices.Index(field.Offers, field.line.String()), 0) + 1
	}
	return true
}

// takeOffer puts value i of the offers into the focused field as one step of its history.
func (f *Form) takeOffer(i int) {
	field := &f.fields[f.focus]
	field.offer = 0
	if field.Offers[i] == field.line.String() {
		return
	}
	field.line.selectAll()
	if add := []rune(field.Offers[i]); len(add) > 0 {
		field.line.replace(add, groupNone)
	} else {
		field.line.deleteRange(0, len(field.line.runes), groupNone)
	}
	f.changed(f.focus)
}

// clickOffer takes the offered value a click names and gives its field the focus.
func (f *Form) clickOffer(item string) bool {
	id, at, _ := strings.Cut(strings.TrimPrefix(item, formOfferRef), "\x00")
	i := f.index(FieldID(id))
	j, err := strconv.Atoi(at)
	if i < 0 || !f.takes(i) || err != nil || j < 0 || j >= len(f.fields[i].Offers) {
		return false
	}
	f.setFocus(i)
	f.takeOffer(j)
	return true
}

// offerRows draws the values field i offers in width cells, the one in the field ticked and the marked one behind
// ">", with a target for each and a scroll bar where they take more rows than there are.
func (f *Form) offerRows(i, width int, styles Styles) ([]string, []Target) {
	field := &f.fields[i]
	most := offerRowsMost
	if i == f.focus {
		switch {
		case f.beforeGives && field.offer == 0: // a marked value never goes out of sight
			return nil, nil
		case f.hintGives:
			most = 1
		}
	}
	var lines []string
	var targets []Target
	markRow := -1
	line, x := "", 0
	room := max(width-1, 1) // the last cell is for the scroll bar
	value := field.line.String()
	for j, v := range field.Offers {
		lead, box := " ", "( )"
		marked := f.showsFocus(i) && j == field.offer-1
		if marked {
			lead = styles.Render(StyleActive, ">")
		}
		if v == value {
			box = styles.Render(StyleOK, "(x)")
		}
		text := Escape(v)
		if v == "" {
			text = Escape(f.text.Lookup(TextFormEmpty))
		}
		text = styles.Truncate(text, max(room-5, 1))
		if marked {
			text = styles.Render(StyleActive, text)
		}
		part := lead + box + " " + text
		w := lipgloss.Width(part)
		if x > 0 && x+1+w > room {
			lines, line, x = append(lines, line), "", 0
		}
		if x > 0 {
			line, x = line+" ", x+1
		}
		if marked {
			markRow = len(lines)
		}
		targets = append(targets, Target{Rect: Rect{X: x, Y: len(lines), Width: w, Height: 1}, Zone: ZoneForm,
			Item: formOfferRef + string(field.ID) + "\x00" + strconv.Itoa(j)})
		line, x = line+part, x+w
	}
	lines = append(lines, line)
	total, shown := len(lines), min(len(lines), most)
	if markRow >= 0 {
		field.offerTop = max(min(field.offerTop, markRow), markRow-shown+1)
	}
	field.offerTop = max(min(field.offerTop, total-shown), 0)
	top := field.offerTop
	targets = slices.DeleteFunc(OffsetTargets(targets, 0, -top), func(t Target) bool { return t.Rect.Y < 0 || t.Rect.Y >= shown })
	return styles.scrollBar(lines[top:top+shown], targets, scrollbar{part: offerScroll{f, field.ID}, at: top, shown: shown, total: total},
		width-1, 0, shown, ZoneForm)
}

// offerScroll is the scroll bar of the values the field id offers.
type offerScroll struct {
	f  *Form
	id FieldID
}

func (s offerScroll) scrollTo(at int) {
	if i := s.f.index(s.id); i >= 0 {
		s.f.fields[i].offer, s.f.fields[i].offerTop = 0, at
	}
}

// onLast reports whether the focus stands on the last field that takes input.
func (f *Form) onLast() bool {
	for i := f.focus + 1; i < len(f.fields); i++ {
		if f.takes(i) {
			return false
		}
	}
	return f.focus >= 0 && !f.onButton()
}

// viewAbove is View with the rows of FormSpec.Above over the fields. They get at most half of the height, and fewer
// where the focused field does not fit below them; ok is false where it does not fit below one row.
func (f *Form) viewAbove(styles Styles, width, height int) (string, []Target, bool) {
	gap := boolInt(!f.compact)
	for most := max(height/2, 1); most > 0; most-- {
		rows := f.above(styles, max(width-1, 1), most)
		rows = rows[:min(len(rows), most)]
		n := len(rows) + gap
		if len(rows) == 0 || height <= n {
			continue
		}
		most = len(rows)
		view, targets, ok := f.viewFields(styles, width, height-n)
		if !ok {
			continue
		}
		var b strings.Builder
		for _, row := range rows {
			b.WriteString(Pad(Clip(row, width), width) + "\n")
		}
		b.WriteString(strings.Repeat(Pad("", width)+"\n", gap))
		targets[0].Rect.Height = height
		return b.String() + view, append(targets[:1], OffsetTargets(targets[1:], 0, n)...), true
	}
	return "", nil, false
}
