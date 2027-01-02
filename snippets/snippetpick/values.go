package snippetpick

import (
	"maps"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/tui"
)

const (
	// windowRows and compactRows are the most rows the head of the page takes, the name and the finished line, in a
	// window and in the shell.
	windowRows, compactRows = 7, 4
	// valueRows is the most rows the field of a value of several lines shows.
	valueRows = 4
)

// help is what the entry says about its values.
func (o offer) help() map[string]snippets.Variable {
	if o.entry.Script != nil {
		return o.entry.Script.Variables
	}
	return o.entry.Snippet.Variables
}

// openValues opens the page with the fields of all values of the chosen entry, with the focus on the one named at, or
// on the first. A name without a value yet begins with its default.
func (p *Picker) openValues(at string) error {
	form, err := p.valuesForm(p.cur)
	if err != nil {
		return err
	}
	p.form, p.dialog, p.stage = form, nil, stageValues
	p.values = p.typed()
	if _, _, err := p.line(p.values); err != nil {
		return err
	}
	if at != "" {
		form.Focus(tui.FieldID(at))
	}
	return nil
}

func (p *Picker) valuesForm(o offer) (*tui.Form, error) {
	k := p.spec.Keys
	help := o.help()
	var fields []tui.FormField
	for _, name := range o.names {
		about := help[name]
		value, given := p.values[name]
		if !given {
			value = about.Default
		}
		f := tui.FormField{ID: tui.FieldID(name), Kind: tui.FieldText, LabelText: name, Offers: about.Choices,
			Note: strings.Join(strings.Fields(about.Comment), " "), Value: tui.FormValue{Text: value}}
		if strings.ContainsAny(value+about.Default+strings.Join(about.Choices, ""), "\n\t") {
			f.Kind, f.Rows = tui.FieldTextArea, valueRows
		}
		fields = append(fields, f)
	}
	spec := tui.FormSpec{Title: TextValuesTitle, Fields: fields, Creates: true, ButtonsBelow: true,
		Finish: k.Confirm, Above: p.finished, Scrolls: true, Compact: p.inShell,
		Keys: tui.FormKeys{Up: k.List.Up, Down: k.List.Down, Next: k.Next, Prev: k.Prev, PageUp: k.List.PageUp, PageDown: k.List.PageDown,
			Left: k.List.Left, Right: k.List.Right, First: k.List.First, Last: k.List.Last, Enter: k.List.Enter, Back: k.List.Back, Save: k.Confirm}}
	if !p.inShell { // the shell has no mouse, and its key line names the keys
		spec.Buttons = []tui.FormButton{{Action: k.List.Back, Label: TextValuesBack}, {Action: k.Confirm, Label: TextValuesUse, Primary: true}}
	}
	return tui.NewForm(spec, p.keys, p.text)
}

// typed are the values as they stand in the fields.
func (p *Picker) typed() map[string]string {
	out := map[string]string{}
	for id, v := range p.form.Values() {
		out[string(id)] = v.Text
	}
	return out
}

// onPage takes what the page returned for an input. byKey says that the key of Keys.Confirm itself was pressed.
func (p *Picker) onPage(act tui.ActionID, handled, byKey bool) (tui.ActionID, bool) {
	p.values = p.typed()
	switch act {
	case p.spec.Keys.Confirm:
		p.opener = ""
		if byKey {
			p.opener = act
		}
		if err := p.decide(); err != nil {
			p.fail(err)
		}
	case p.spec.Keys.List.Back:
		p.toList()
	default:
		return "", handled
	}
	return p.settle(true)
}

// pageHints are the hints of the page with what enter does in a field.
func (p *Picker) pageHints() []tui.Hint {
	k := p.spec.Keys
	_, onButton := p.form.FocusedButton()
	hints := slices.DeleteFunc(p.form.Hints(), func(h tui.Hint) bool {
		return h.Action == k.Confirm || !onButton && h.Label == tui.TextKeyNext // enter says so
	})
	if !onButton && !slices.ContainsFunc(hints, func(h tui.Hint) bool { return h.Action == k.List.Enter }) {
		label := tui.TextKeyNext
		if n := len(p.cur.names); string(p.form.Focused()) == p.cur.names[n-1] {
			label = TextValuesUse
		}
		hints = append([]tui.Hint{{Action: k.List.Enter, Label: label, Kind: tui.HintAnswer}}, hints...)
	}
	return append(hints, tui.Hint{Action: k.List.Back, Label: tui.TextKeyBack, Kind: tui.HintAlways})
}

// pending is what stands in the finished line for a value that is still empty.
func pending(name string) string { return "{{" + name + "}}" }

// preview is the finished line as the values are now, made by the same functions as the result, with the mark of the
// placeholder for each empty value. from and to are where the value of name stands first in it.
func (p *Picker) preview(name string) (line string, from, to int) {
	values := maps.Clone(p.values)
	var marks []string
	for n, v := range values {
		if v == "" {
			values[n] = pending(n)
			// In $' ' the mark means the same without the escapes the line gives it.
			marks = append(marks, `\173\173`+n+`\175\175`, pending(n))
		}
	}
	readable := strings.NewReplacer(marks...)
	line, _, err := p.line(values)
	if err != nil {
		return err.Error(), 0, 0
	}
	// Two values that differ in a letter before the value part the line where it begins, and two that differ in one
	// after it part it where it ends. A letter leaves the quotes of the value as they are.
	with := func(value string) string {
		other := maps.Clone(values)
		other[name] = value
		l, _, _ := p.line(other)
		return readable.Replace(l)
	}
	v := values[name]
	return readable.Replace(line), common(with("a"+v), with("b"+v)), common(with(v+"a"), with(v+"b"))
}

// common is the length of the start two texts share, in whole characters.
func common(a, b string) int {
	for i, r := range a {
		if !strings.HasPrefix(b[min(i, len(b)):], string(r)) {
			return i
		}
	}
	return len(a)
}

// finished draws the name of the entry and the finished line for tui.FormSpec.Above, with the value of the focused
// field in the active style and in view.
func (p *Picker) finished(styles tui.Styles, width, most int) []string {
	limit := windowRows
	if p.inShell {
		limit = compactRows
	}
	most = min(most, limit)
	var out []string
	if most > 2 {
		name := tui.Escape(p.cur.entry.Name)
		if !p.cur.from.Own {
			name = tui.Escape(p.text.Lookup(TextValuesFrom, p.cur.entry.Name, nameOf(p.cur.from)))
		}
		out = append(out, styles.Render(tui.StyleTitle, styles.Truncate(name, width)))
		most--
	}
	line, from, to := p.preview(string(p.form.Focused()))
	prefix := linePrefix
	if sn := p.cur.entry.Snippet; sn != nil && sn.KindOf() == snippets.KindText {
		prefix = strings.Repeat(" ", len(linePrefix))
	}
	rows, focus := wrapLine(styles, line, from, to, max(width-len(prefix)-1, 1))
	shown := min(most, len(rows))
	top := max(focus-shown+1, 0)
	for i, row := range rows[top : top+shown] {
		lead, tail := strings.Repeat(" ", len(prefix)), ""
		switch {
		case top+i == 0:
			lead = prefix
		case i == 0:
			lead = tui.Pad(styles.Glyph(tui.GlyphEllipsis), len(prefix))
		}
		if i == shown-1 && top+shown < len(rows) {
			tail = styles.Glyph(tui.GlyphEllipsis)
		}
		out = append(out, styles.Render(tui.StyleHint, lead)+row+styles.Render(tui.StyleHint, tail))
	}
	return out
}

// wrapLine draws text in rows of width cells with every space kept and what cannot be shown escaped, the bytes from
// to to in the active style, and returns the row that holds the end of them.
func wrapLine(styles tui.Styles, text string, from, to, width int) (rows []string, focus int) {
	var row, run strings.Builder
	used, active := 0, false
	flush := func() {
		style := tui.StyleText
		if active {
			style = tui.StyleActive
		}
		if run.Len() > 0 {
			row.WriteString(styles.Render(style, run.String()))
			run.Reset()
		}
	}
	next := func() {
		flush()
		rows, used = append(rows, row.String()), 0
		row.Reset()
	}
	for i, r := range text {
		if on := i >= from && i < to; on != active {
			flush()
			active = on
		}
		if i <= to {
			focus = len(rows)
		}
		if r == '\n' {
			next()
			continue
		}
		for _, c := range tui.Escape(string(r)) {
			w := ansi.StringWidth(string(c))
			if used+w > width && used > 0 {
				next()
			}
			run.WriteRune(c)
			used += w
		}
		if i < to {
			focus = len(rows)
		}
	}
	next()
	return rows, focus
}
