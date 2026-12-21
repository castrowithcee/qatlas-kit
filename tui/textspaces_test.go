package tui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// spacedText holds a no-break space, an ideographic space and a zero width joiner, which a field must keep.
const spacedText = "ab\u00a0cd\u3000ef\u200dgh\u200ci"

func TestFieldsKeepSpacesAndJoinersTypedAndPasted(t *testing.T) {
	read := map[FieldID]func(*Form) string{
		"name":  func(f *Form) string { return f.Values()["name"].Text },
		"token": func(f *Form) string { return string(f.SecretBytes("token")) },
	}
	for id, value := range read {
		typed := newSampleForm(t, i18n.English, func(s *FormSpec) { s.Fields[0].Value.Text = "" })
		typed.Focus(id)
		typeForm(typed, spacedText)
		if got := value(typed); got != spacedText {
			t.Errorf("%s typed: %q, want %q", id, got, spacedText)
		}
		pasted := newSampleForm(t, i18n.English, func(s *FormSpec) { s.Fields[0].Value.Text = "" })
		pasted.Focus(id)
		if !pasted.Paste(spacedText) {
			t.Errorf("%s: the paste is refused", id)
		}
		if got := value(pasted); got != spacedText {
			t.Errorf("%s pasted: %q, want %q", id, got, spacedText)
		}
	}
}

func TestFieldsStillDropControlsAndDirectionMarks(t *testing.T) {
	for _, in := range []string{"a\u202eb", "a\u200eb", "a\u2066b", "a\x00b", "a\u0085b", "a\x1bb"} {
		line := newTextLine("")
		line.insert(in)
		if line.String() != "ab" {
			t.Errorf("paste of %q gives %q", in, line.String())
		}
		line = newTextLine("")
		line.typed(in)
		if line.String() != "ab" {
			t.Errorf("typing %q gives %q", in, line.String())
		}
		if got := string(cleanText(in)); got != "ab" {
			t.Errorf("a text area takes %q as %q", in, got)
		}
	}
}

func TestSpacesAndJoinersTakeTheirWidth(t *testing.T) {
	// a, b, the no-break space, c, the ideographic space of two cells, d, the joiner of none, e.
	const text = "ab\u00a0c\u3000d\u200de"
	const cells = 8
	st := looks(t)["dark"]
	for _, mask := range []string{"", "*"} {
		want := cells
		if mask != "" {
			want = len([]rune(text))
		}
		for cursor := 0; cursor <= len([]rune(text)); cursor++ {
			line := lineAt(text, cursor)
			view := line.view(20, st, true, mask)
			if w := lipgloss.Width(view); w != 20 {
				t.Errorf("mask %q, cursor %d: the line is %d cells wide", mask, cursor, w)
			}
			if strings.Contains(view, `\u`) {
				t.Errorf("mask %q, cursor %d: a character is drawn as its escape: %q", mask, cursor, view)
			}
			unfocused := line.view(20, st, false, mask)
			if got := lipgloss.Width(strings.TrimRight(unfocused, " ")); mask != "" && got != want {
				t.Errorf("mask %q: the text takes %d cells, want %d", mask, got, want)
			}
		}
		// The cursor at the end stands right after the text, in the cell a click there means.
		line := lineAt(text, len([]rune(text)))
		if got := line.view(want+1, st, true, mask); lipgloss.Width(got) != want+1 || line.offset != 0 {
			t.Errorf("mask %q: text and cursor need %d cells, the line scrolls to %d", mask, want+1, line.offset)
		}
	}
	area := textArea{limit: 1 << 10}
	area.set(text)
	rows := area.view(20, 3, st, false, "")
	if strings.Contains(rows[0], `\u`) || lipgloss.Width(rows[0]) != 20 {
		t.Errorf("a text area draws %q", rows[0])
	}
}
