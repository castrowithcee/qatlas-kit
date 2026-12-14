package tui

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
)

// FormStatus is a short status an application shows at the right end of the value of a field, with or without
// the focus. Text is finished text, drawn escaped; the empty Text draws nothing. Style is one of StyleText,
// StyleHint, StyleOK, StyleWarn and StyleFail. A FormField takes a status on FieldText, FieldMasked, FieldPath
// and FieldReadOnly only. The status is no part of the value, which is never cut for it.
type FormStatus struct {
	Text  string
	Style TextStyle
}

// statusErrors are the reasons s cannot be the status of f.
func statusErrors(f FormField, s FormStatus) []error {
	var errs []error
	if s == (FormStatus{}) {
		return nil
	}
	switch f.Kind {
	case FieldText, FieldMasked, FieldPath, FieldReadOnly:
	default:
		errs = append(errs, fmt.Errorf("field %q: only a text, masked, path or read-only field has a status", f.ID))
	}
	switch s.Style {
	case StyleText, StyleHint, StyleOK, StyleWarn, StyleFail:
	default:
		errs = append(errs, fmt.Errorf("field %q: a status has the style text, hint, ok, warn or fail", f.ID))
	}
	if strings.IndexFunc(s.Text, unicode.IsControl) >= 0 {
		errs = append(errs, fmt.Errorf("field %q: a status holds no control character", f.ID))
	}
	return errs
}

// SetStatus gives the field id a new status under the rules of NewForm. Value, focus, problems and an open
// list of values stay.
func (f *Form) SetStatus(id FieldID, s FormStatus) error {
	i := f.index(id)
	if i < 0 {
		return fmt.Errorf("field %q is no field of the form", id)
	}
	if err := errors.Join(statusErrors(f.fields[i].FormField, s)...); err != nil {
		return err
	}
	f.fields[i].Status = s
	return nil
}

// withStatus draws the value of field i in width cells with its status at the right end of the first line, one
// cell apart. Where less than minFlatValue is left for the value beside it, the status stands right-aligned in
// a line of its own under the value, cut with an ellipsis only where even width is too narrow.
func (f *Form) withStatus(i, width int, styles Styles, draw func(width int) ([]string, []Target)) ([]string, []Target) {
	s := f.fields[i].Status
	if s.Text == "" {
		return draw(width)
	}
	text := Escape(s.Text)
	sw := lipgloss.Width(text)
	if room := width - sw - 1; room >= minFlatValue {
		rows, targets := draw(room)
		if len(rows) == 0 {
			rows = []string{""}
		}
		rows[0] = Pad(rows[0], room) + " " + styles.Render(s.Style, text)
		return rows, targets
	}
	rows, targets := draw(width)
	text = styles.Truncate(text, width)
	return append(rows, strings.Repeat(" ", width-lipgloss.Width(text))+styles.Render(s.Style, text)), targets
}
