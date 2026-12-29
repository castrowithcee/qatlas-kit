package tui

import (
	"slices"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Without a frame the bar has the cells and the targets it has in the frame, in one row and in two.
func TestStatusBarWithoutAFrameMatchesTheFrame(t *testing.T) {
	f := itemsFrame(t, "dark")
	for _, width := range []int{130, 24} {
		spec := itemsSpec(width, 24)
		view, all := f.Render(spec)
		lines, targets := f.Frame.StatusBar(f.styles, spec, 2)
		rows := strings.Split(view, "\n")
		top := len(rows) - len(lines)
		if want := map[int]int{130: 1, 24: 2}[width]; len(lines) != want {
			t.Fatalf("%d: %d lines, want %d:\n%s", width, len(lines), want, strings.Join(plainRows(strings.Join(lines, "\n")), "\n"))
		}
		if !slices.Equal(rows[top:], lines) {
			t.Fatalf("%d: the frame draws %q, without it %q", width, rows[top:], lines)
		}
		inBar := slices.DeleteFunc(all, func(t Target) bool { return t.Rect.Y < top })
		moved := OffsetTargets(targets, 0, top)
		if len(moved) != len(inBar) {
			t.Fatalf("%d: %d targets, the frame has %d", width, len(moved), len(inBar))
		}
		for i, a := range moved {
			b := inBar[i]
			if a.Rect != b.Rect || a.Action != b.Action || a.Item != b.Item || a.Tip != b.Tip || a.tipName != b.tipName || (a.card == nil) != (b.card == nil) {
				t.Errorf("%d: target %+v, in the frame %+v", width, a, b)
			}
		}
		if width == 130 && !slices.ContainsFunc(targets, func(t Target) bool { return t.card != nil }) {
			t.Errorf("%d: no card of the usage values", width)
		}
		for _, line := range lines {
			if w := lipgloss.Width(ansi.Strip(line)); w != width {
				t.Errorf("%d: a line of %d cells", width, w)
			}
		}
	}
	if lines, _ := f.Frame.StatusBar(f.styles, itemsSpec(40, 24), 1); len(lines) != 1 {
		t.Errorf("at most one row: %d lines", len(lines))
	}
}

// Neither a key table nor a translator is needed, and without content there is no line.
func TestStatusBarWithoutAFrameNeedsNothingElse(t *testing.T) {
	st := itemsFrame(t, "dark").styles
	f := NewFrame(nil, nil)
	if lines, targets := f.StatusBar(st, FrameSpec{Width: 40}, 2); lines != nil || targets != nil {
		t.Errorf("an empty bar: %q %v", lines, targets)
	}
	lines, targets := f.StatusBar(st, FrameSpec{Width: 40, Footer: []Hint{{Label: "typed"}}, Status: []StatusMark{{Text: "idle", Action: "go"}}}, 2)
	if len(lines) != 1 || !strings.Contains(ansi.Strip(lines[0]), "idle") || len(targets) != 1 || targets[0].Action != "go" {
		t.Errorf("%q %+v", lines, targets)
	}
}
