package tui

import (
	"fmt"
	"strings"
)

// FieldLook is how the input fields of a part are drawn: those of a Form and a FilterBar, the search fields of a
// List, a Help, an ActionOverview, a TextView, a LogView and an Editor, the input of a Dialog and the draft of a Chat.
type FieldLook uint8

const (
	// FieldsFramed is the zero value: a form draws each value in a frame, the other parts their usual field.
	FieldsFramed FieldLook = iota
	// FieldsFlat draws every field on a faint surface with a line below it, without frame and without the
	// marker ">". The line is heavy and in the accent colour while the field has the focus.
	// A form with FormSpec.Apply gives only the focused field a line, within its own row, and a mark before it.
	FieldsFlat
)

func (l FieldLook) check() error {
	if l > FieldsFlat {
		return fmt.Errorf("unknown field look %d", l)
	}
	return nil
}

// SetLook chooses the look for every part that takes this key table or a page view of it, those the parts open
// themselves included: with FieldsFlat they draw their input fields flat, whatever the FieldLook of their own spec,
// and the action bar of a Frame leaves out the points between its buttons. FieldsFramed, the zero value, leaves
// each part to the FieldLook of its spec. It counts from the next View on, so the look can be switched while the
// application runs. A form with FormSpec.Compact stays without lines. It refuses an unknown look.
func (k *Keymap) SetLook(look FieldLook) error {
	if err := look.check(); err != nil {
		return err
	}
	k.look = look
	return nil
}

// Look is the look SetLook chose.
func (k *Keymap) Look() FieldLook { return k.look }

// lookOf is the look of a part whose spec asks for own: flat where either own or SetLook says so. Every part asks
// here, or flat for what depends on the look without a field, so the framed look can be removed in one place.
func (k *Keymap) lookOf(own FieldLook) FieldLook { return max(own, k.look) }

// flat reports whether SetLook chose the flat look.
func (k *Keymap) flat() bool { return k.lookOf(FieldsFramed) == FieldsFlat }

// rows is the number of screen rows a field of one line takes beside the frames of a form.
func (l FieldLook) rows() int {
	if l == FieldsFlat {
		return 2
	}
	return 1
}

// pad is the number of cells the surface of a flat field keeps free on either side of its text.
func (l FieldLook) pad() int {
	if l == FieldsFlat {
		return 1
	}
	return 0
}

// flatInput draws a one-line input in width cells: text, already fitted to width-2, on the surface and, where under
// is set, the line below it. A part without room for both leaves the line out, never the input.
func (s Styles) flatInput(text string, width int, focused, under bool) []string {
	rows := []string{s.fieldSurface(" "+text, width)}
	if under {
		rows = append(rows, s.fieldRule(width, focused))
	}
	return rows
}

// fieldSurface draws row, cut and padded to width cells, on the faint surface of a flat field.
func (s Styles) fieldSurface(row string, width int) string {
	surface := fieldStyle(s, false)
	return surface.Render(keepOpen(Pad(Clip(row, width), width), openingOf(surface)))
}

// fieldRule is the line below a flat field. The focused one differs in its character too, so the focus shows
// without colour.
func (s Styles) fieldRule(width int, focused bool) string {
	line, style := s.Glyph(GlyphRule), StyleBorder
	if focused {
		line, style = "━", StyleActive
		if s.charset != CharsetUnicode {
			line = "="
		}
	}
	return s.Render(style, strings.Repeat(line, max(width, 0)))
}
