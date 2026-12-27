package tui

import (
	"strings"
	"testing"
)

func TestOverlayPage(t *testing.T) {
	st := Styles{}
	asked := 0
	page := PageWindow{Title: "Sources", Back: ActionBack, Body: func(width, rows int) ([]string, []Target) {
		asked = rows
		return []string{strings.Repeat("x", width)}, []Target{{Rect: Rect{Width: 2, Height: 1}, Item: "a"}}
	}}
	view, targets, ok := st.OverlayPage("", page, 60, 20, Rect{Width: 60, Height: 20})
	if !ok || asked != 17 || !strings.Contains(view, "Sources") {
		t.Fatalf("ok %v, rows %d:\n%s", ok, asked, view)
	}
	lines := strings.Split(view, "\n")
	found := 0
	for _, tg := range targets {
		switch {
		case tg.Item == "a" && []rune(lines[tg.Rect.Y])[tg.Rect.X] == 'x':
			found++
		case tg.Action == ActionBack:
			found++
		}
	}
	if found != 2 {
		t.Errorf("targets %+v", targets)
	}
	for _, room := range []Rect{{Width: 40, Height: 20}, {Width: 60, Height: 7}} {
		if _, _, ok := st.OverlayPage("", page, room.Width, room.Height, room); ok {
			t.Errorf("%+v: no View instead", room)
		}
	}
}
