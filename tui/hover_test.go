package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

func hoverStyles(profile ColorProfile) Styles {
	s := Styles{profile: profile, charset: CharsetUnicode}
	switch profile {
	case ProfileTrueColor:
		s.palette = Palette{Base: "#000000", Text: "#ffffff", Accent: "#0000ff", Selection: "#333333", Panel: "#111111"}
	case ProfileANSI256:
		s.palette = Palette{Base: "16", Text: "231", Accent: "21", Selection: "236"}
	case ProfileANSI16:
		s.palette = Palette{Base: "0", Text: "7", Accent: "4", Selection: "8"}
	}
	return s
}

// hoverAt moves the pointer and returns the screen drawn from view.
func hoverAt(t *testing.T, h *Hover, s Styles, m *MouseMap, view string, x, y int) string {
	t.Helper()
	bare, _ := h.Move(m, tea.MouseMotionMsg{X: x, Y: y})
	if !bare {
		t.Fatal("a motion without a button is not bare")
	}
	return h.Draw(s, view, m)
}

// changedCells are the columns of each line whose style differs, and fails where text or width do.
func changedCells(t *testing.T, before, after string) map[int]string {
	t.Helper()
	a, b := strings.Split(before, "\n"), strings.Split(after, "\n")
	if len(a) != len(b) {
		t.Fatalf("%d lines became %d", len(a), len(b))
	}
	out := map[int]string{}
	for y := range a {
		if ansi.Strip(a[y]) != ansi.Strip(b[y]) {
			t.Fatalf("line %d: text %q became %q", y, ansi.Strip(a[y]), ansi.Strip(b[y]))
		}
		w := ansi.StringWidth(a[y])
		one, two := uv.NewScreenBuffer(w, 1), uv.NewScreenBuffer(w, 1)
		uv.NewStyledString(a[y]).Draw(one, one.Bounds())
		uv.NewStyledString(b[y]).Draw(two, two.Bounds())
		mask := []byte(strings.Repeat(".", w))
		for x := range w {
			if !one.CellAt(x, 0).Equal(two.CellAt(x, 0)) {
				mask[x] = 'x'
			}
		}
		if strings.Contains(string(mask), "x") {
			out[y] = string(mask)
		}
	}
	return out
}

func TestHoverHighlightsEveryKindOfElement(t *testing.T) {
	for name, target := range map[string]Target{
		"action":  {Action: "a"},
		"area":    {Area: "a", Zone: ZoneTabs},
		"tab":     {Tab: "t", Zone: ZoneSubtabs},
		"section": {Section: "s", Zone: ZoneSections},
		"item":    {Item: "row", Zone: ZoneRows},
		"field":   {Item: chatFieldRef, Zone: ZoneForm},
		"bar":     {Item: scrollRef, Zone: ZoneRows},
	} {
		target.Rect = Rect{X: 1, Width: 2, Height: 1}
		m := NewMouseMap([]Target{{Rect: Rect{Width: 4, Height: 1}, Zone: ZoneRows}, target}, true, nil)
		var h Hover
		got := changedCells(t, "abcd", hoverAt(t, &h, hoverStyles(ProfileTrueColor), m, "abcd", 2, 0))
		if got[0] != ".xx." {
			t.Errorf("%s: cells %q", name, got[0])
		}
	}
	for name, target := range map[string]Target{
		"zone":        {Zone: ZoneRows},
		"outside":     {Zone: ZoneOutside},
		"panel":       {Zone: ZoneFilters, Item: panelRef},
		"list":        {Zone: ZoneForm, Item: formPanelRef},
		"explanation": {Item: explanationRef},
	} {
		target.Rect = Rect{Width: 4, Height: 1}
		var h Hover
		m := NewMouseMap([]Target{target}, true, nil)
		if got := hoverAt(t, &h, hoverStyles(ProfileTrueColor), m, "abcd", 2, 0); got != "abcd" {
			t.Errorf("%s: highlighted %q", name, got)
		}
	}
}

func TestHoverFollowsThePointerAndTheFrame(t *testing.T) {
	s, view := hoverStyles(ProfileTrueColor), "row one [x]\nrow two    "
	row := Target{Rect: Rect{Width: 11, Height: 1}, Zone: ZoneRows, Item: "1"}
	box := Target{Rect: Rect{X: 8, Width: 3, Height: 1}, Zone: ZoneRows, Item: "box"}
	other := Target{Rect: Rect{Y: 1, Width: 11, Height: 1}, Zone: ZoneRows, Item: "2"}
	m := NewMouseMap([]Target{row, box, other}, true, nil)
	var h Hover
	first := hoverAt(t, &h, s, m, view, 1, 0)
	if got := changedCells(t, view, first); got[0] != "xxxxxxxx..." || len(got) != 1 {
		t.Errorf("row without its box: %v", got)
	}
	if _, changed := h.Move(m, tea.MouseMotionMsg{X: 5, Y: 0}); changed {
		t.Error("a motion inside the target asks for a new frame")
	}
	for _, at := range [][2]int{{9, 0}, {1, 1}, {1, 5}, {1, 0}, {-1, -1}} {
		if _, changed := h.Move(m, tea.MouseMotionMsg{X: at[0], Y: at[1]}); !changed {
			t.Errorf("%v: no new frame", at)
		}
		h.Draw(s, view, m)
	}
	if got := h.Draw(s, view, m); got != view {
		t.Errorf("highlight outside the screen: %q", got)
	}
	// A new frame under a resting pointer shows what is there now.
	hoverAt(t, &h, s, m, view, 1, 0)
	toast := NewMouseMap([]Target{row, {Rect: Rect{Width: 3, Height: 1}, Item: ItemToast}}, true, nil)
	if got := changedCells(t, view, h.Draw(s, view, toast)); got[0] != "xxx........" {
		t.Errorf("under a toast: %v", got)
	}
	if got := h.Draw(s, view, NewMouseMap(nil, true, nil)); got != view {
		t.Errorf("a gone target stays: %q", got)
	}
	// A drag highlights nothing, the release does again.
	h.Move(m, tea.MouseMotionMsg{X: 1, Y: 1, Button: tea.MouseLeft})
	if got := h.Draw(s, view, m); got != view {
		t.Errorf("highlight while dragging: %q", got)
	}
	h.Move(m, tea.MouseReleaseMsg{X: 1, Y: 1, Button: tea.MouseLeft})
	if got := h.Draw(s, view, m); got == view {
		t.Error("no highlight after the drag")
	}
}

func TestHoverOffAndMouseOff(t *testing.T) {
	m := NewMouseMap([]Target{{Rect: Rect{Width: 4, Height: 1}, Action: "a"}}, false, nil)
	h := Hover{}
	if got := hoverAt(t, &h, hoverStyles(ProfileTrueColor), m, "abcd", 1, 0); got != "abcd" {
		t.Errorf("mouse off: %q", got)
	}
	off := Hover{Off: true}
	on := NewMouseMap([]Target{{Rect: Rect{Width: 4, Height: 1}, Action: "a"}}, true, nil)
	if got := hoverAt(t, &off, hoverStyles(ProfileTrueColor), on, "abcd", 1, 0); got != "abcd" {
		t.Errorf("off: %q", got)
	}
	if off.MouseMode() != tea.MouseModeCellMotion || h.MouseMode() != tea.MouseModeAllMotion {
		t.Error("wrong mouse mode")
	}
}

// Wide characters, links and graphics sequences pass through, and styling after the target stays as it was.
func TestHoverKeepsTheSequencesOfALine(t *testing.T) {
	const link, graphic = "\x1b]8;;https://example.com\x1b\\", "\x1b_Ga=p,i=1\x1b\\"
	view := "\x1b[31;48;2;17;17;17mab " + link + "漢字\x1b]8;;\x1b\\ " + graphic + "\x1b[m\x1b[1mz\x1b[m end"
	m := NewMouseMap([]Target{{Rect: Rect{X: 3, Width: 4, Height: 1}, Action: "a"}}, true, nil)
	var h Hover
	got := hoverAt(t, &h, hoverStyles(ProfileTrueColor), m, view, 4, 0)
	if mask := changedCells(t, view, got)[0]; !strings.HasPrefix(mask, "...x") || strings.Contains(mask[7:], "x") {
		t.Errorf("cells %q in %q", mask, got)
	}
	for _, seq := range []string{link, graphic} {
		if strings.Count(got, seq) != 1 {
			t.Errorf("%q is not once in %q", seq, got)
		}
	}
	if ansi.StringWidth(got) != ansi.StringWidth(view) {
		t.Errorf("width of %q", got)
	}
}

func TestHoverPerColourProfile(t *testing.T) {
	m := NewMouseMap([]Target{{Rect: Rect{Width: 1, Height: 1}, Action: "a"}}, true, nil)
	for _, c := range []struct {
		name    string
		profile ColorProfile
		view    string
		want    string
	}{
		{"truecolor plain", ProfileTrueColor, "a", "\x1b[48;2;51;51;51m"},
		{"truecolor selected", ProfileTrueColor, "\x1b[48;2;51;51;51ma\x1b[m", "\x1b[48;2;71;71;71m"},
		{"truecolor accent", ProfileTrueColor, "\x1b[48;2;0;0;255ma\x1b[m", "\x1b[48;2;51;51;255m"},
		{"truecolor reversed", ProfileTrueColor, "\x1b[7ma\x1b[m", "\x1b[4m"},
		{"256 plain", ProfileANSI256, "a", "\x1b[48;5;236m"},
		{"16", ProfileANSI16, "a", "\x1b[4m"},
		{"mono", ProfileMono, "a", "\x1b[4m"},
		{"mono underlined", ProfileMono, "\x1b[4ma\x1b[m", "\x1b[7m"},
		{"mono underlined and reversed", ProfileMono, "\x1b[4;7ma\x1b[m", "\x1b[27m"},
		{"none", ProfileNone, "a", ""},
	} {
		var h Hover
		got := hoverAt(t, &h, hoverStyles(c.profile), m, c.view, 0, 0)
		if c.want == "" {
			if got != c.view {
				t.Errorf("%s: %q", c.name, got)
			}
		} else if !strings.Contains(got, c.want+"a") {
			t.Errorf("%s: %q lacks %q", c.name, got, c.want)
		}
	}
}
