package tui

import (
	"errors"
	"testing"
)

func TestEditorLists(t *testing.T) {
	spec := EditorSpec{Lists: true, Indent: "  "}
	cases := []struct{ name, text, keys, want string }{}
	add := func(name, text, keys, want string) {
		cases = append(cases, struct{ name, text, keys, want string }{name, text, keys, want})
	}
	// child is the second item once it has moved a level.
	for _, m := range []struct{ first, second, third, child string }{
		{"- ", "- ", "- ", "- "}, {"* ", "* ", "* ", "* "}, {"+ ", "+ ", "+ ", "+ "},
		{"1. ", "2. ", "3. ", "1. "}, {"1) ", "2) ", "3) ", "1) "}, {"- [x] ", "- [ ] ", "- [ ] ", "- [ ] "},
	} {
		a, b, c, d := m.first, m.second, m.third, m.child
		add("end "+a, a+"one|", "enter", a+"one\n"+b+"|")
		add("middle "+a, a+"one| two\n"+b+"end", "enter", a+"one\n"+b+"|two\n"+c+"end")
		add("empty "+a, a+"one\n"+b+"|", "enter", a+"one\n|")
		add("empty nested "+a, a+"one\n  "+d+"|", "enter", a+"one\n"+b+"|")
		add("two levels "+a, a+"one\n"+b+"two|", "tab", a+"one\n  "+d+"two|")
		add("back "+a, a+"one\n  "+d+"two|", "shift+tab", a+"one\n"+b+"two|")
	}
	add("third level", "- a\n  - b\n  - c|", "tab", "- a\n  - b\n    - c|")
	add("out from third", "- a\n  - b\n    - |", "enter", "- a\n  - b\n  - |")
	add("wider child", "1. a\n   1. b|", "shift+tab", "1. a\n2. b|")
	add("indent renumbers", "1. a\n2. b|\n3. c\n4. d", "tab", "1. a\n  1. b|\n2. c\n3. d")
	add("indent joins sublist", "1. a\n  1. x\n2. b|", "tab", "1. a\n  1. x\n  2. b|")
	add("outdent renumbers children", "1. a\n  1. x|\n  2. y\n2. b", "shift+tab", "1. a\n2. x|\n  1. y\n3. b")
	add("custom start", "5. a|\n6. b", "enter", "5. a\n6. |\n7. b")
	add("other list untouched", "1. a|\n\ntext\n\n1. x\n3. y", "enter", "1. a\n2. |\n\ntext\n\n1. x\n3. y")
	add("list after blank untouched", "1. a|\n\n1. x\n3. y", "enter", "1. a\n2. |\n\n1. x\n3. y")
	add("loose list", "1. a|\n\n2. b", "enter", "1. a\n2. |\n\n3. b")
	add("ten", "9. a|\n10. b", "enter", "9. a\n10. |\n11. b")
	add("number grows before the cursor", "9. a\n9. b|", "enter", "9. a\n10. b\n11. |")
	add("crlf", "1. a|\r\n2. b", "enter", "1. a\r\n2. |\r\n3. b")
	add("selection", "- one ^two\n- three| four\n- five", "enter", "- one \n- |four\n- five")
	add("selection ordered", "1. x^a\n2. b|c\n3. d", "enter", "1. x\n2. |c\n3. d")
	add("selection leaves empty", "- a\n  - ^bc|", "enter", "- a\n- |")
	add("ending renumbers the rest", "1. a\n2. |\n3. b\n4. c", "enter", "1. a\n|\n2. b\n3. c")
	add("selection ends the list", "- ^a\n- b|", "enter", "|")
	add("indent selection", "1. a\n2. ^b\n3. c|\n4. d", "tab", "1. a\n  1. ^b\n  2. c|\n2. d")
	add("outdent selection", "1. a\n  1. ^b\n  2. c|\n2. d", "shift+tab", "1. a\n2. ^b\n3. c|\n4. d")
	add("before the marker", "  |- a", "enter", "  \n  |- a")
	add("rule", "- - -|", "enter", "- - -\n|")
	add("plain text", "ab|c", "tab", "ab  |c")
	for _, tt := range cases {
		e := editorAt(t, spec, tt.text)
		e.press(t, tt.keys)
		if got := e.marked(); got != tt.want {
			t.Errorf("%s: %q %s: %q, want %q", tt.name, tt.text, tt.keys, got, tt.want)
			continue
		}
		e.press(t, "alt+z")
		if got := e.marked(); got != tt.text {
			t.Errorf("%s: undo gives %q, want %q", tt.name, got, tt.text)
		}
		e.press(t, "ctrl+y")
		if got := e.marked(); got != tt.want {
			t.Errorf("%s: redo gives %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestEditorListsOffAndRefused(t *testing.T) {
	e := editorAt(t, EditorSpec{}, "1. a|")
	e.press(t, "enter")
	if got := e.marked(); got != "1. a\n|" {
		t.Errorf("off: %q", got)
	}
	e = editorAt(t, EditorSpec{Lists: true, MaxBytes: 9}, "1. a|\n2. b")
	if res := e.press(t, "enter"); !errors.Is(res.Err, ErrEditorTooLarge) || e.marked() != "1. a|\n2. b" {
		t.Errorf("over the limit: %v, %q", res.Err, e.marked())
	}
	e = editorAt(t, EditorSpec{Lists: true}, "- a|")
	e.SetReadOnly(true)
	if _, handled := e.Update(editKey("enter")); handled || e.marked() != "- a|" {
		t.Errorf("read only: %q", e.marked())
	}
}
