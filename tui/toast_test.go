package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

var toastStart = time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)

func toastSpec(width, height int) FrameSpec {
	spec := sampleSpec(width, height)
	spec.Workspace = strings.Repeat(strings.Repeat(".", width)+"\n", height)
	spec.Toast = Toast{Kind: MessageResult, Text: "Copied", Shown: toastStart}
	spec.Now = toastStart
	return spec
}

func toastTarget(targets []Target) (Rect, bool) {
	i := slices.IndexFunc(targets, func(t Target) bool { return t.Item == ItemToast })
	if i < 0 {
		return Rect{}, false
	}
	return targets[i].Rect, true
}

// toastRows are the plain lines of the card.
func toastRows(view string, at Rect) string {
	var out []string
	for _, row := range plainRows(view)[at.Y : at.Y+at.Height] {
		out = append(out, ansi.Cut(row, at.X, at.X+at.Width))
	}
	return strings.Join(out, "\n")
}

// A toast stands for its duration, its bar shrinking, and then it is gone.
func TestToastExpiresAndItsBarShrinks(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	bar := func(d, age time.Duration) (full, rest int, drawn bool) {
		spec := toastSpec(60, 20)
		spec.Toast.Duration, spec.Now = d, toastStart.Add(age)
		view, targets := f.Render(spec)
		at, ok := toastTarget(targets)
		if !ok {
			return 0, 0, false
		}
		line := strings.Split(toastRows(view, at), "\n")[at.Height-2]
		return strings.Count(line, "="), strings.Count(line, "-") - 0, true
	}
	full, rest, ok := bar(0, 0)
	if !ok || full != 20 || rest != 0 {
		t.Fatalf("new toast: %d full, %d empty, drawn %v", full, rest, ok)
	}
	if full, rest, _ = bar(0, ToastDuration/2); full != 10 || rest != 10 {
		t.Errorf("half way: %d full, %d empty", full, rest)
	}
	if full, _, ok = bar(0, ToastDuration-time.Millisecond); !ok || full != 1 {
		t.Errorf("just before the end: %d full, drawn %v", full, ok)
	}
	if _, _, ok = bar(0, ToastDuration); ok {
		t.Error("the toast stands past its duration")
	}
	if _, _, ok = bar(time.Minute, ToastDuration); !ok {
		t.Error("a longer duration is not kept")
	}
	if _, _, ok = bar(0, -time.Second); ok {
		t.Error("a toast stands before it was shown")
	}
	toast := Toast{Text: "x", Shown: toastStart}
	if !toast.Active(toastStart) || toast.Active(toastStart.Add(ToastDuration)) || (Toast{}).Active(toastStart) {
		t.Error("Active does not follow the duration")
	}
}

// A new toast takes the place of the one before and starts with its full duration.
func TestToastIsReplaced(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	spec := toastSpec(60, 20)
	spec.Now = toastStart.Add(3 * time.Second)
	spec.Toast = Toast{Kind: MessageError, Text: "Second", Shown: spec.Now}
	view, targets := f.Render(spec)
	at, _ := toastTarget(targets)
	card := toastRows(view, at)
	if strings.Contains(view, "Copied") || !strings.Contains(card, "x Second") || strings.Count(card, "=") != 20 {
		t.Errorf("card:\n%s", card)
	}
}

// The card stands at the lower right of the workspace, above the footer and the clearance, and moves nothing.
func TestToastCoversOnlyTheWorkspace(t *testing.T) {
	for name, st := range looks(t) {
		f, _ := sampleFrame(t, st, i18n.English)
		for _, clearance := range []int{0, 2} {
			spec := toastSpec(60, 20)
			spec.ToastClearance = clearance
			bare := spec
			bare.Toast = Toast{}
			if f.Workspace(spec) != f.Workspace(bare) {
				t.Fatalf("%s: a toast changes the workspace", name)
			}
			view, targets := f.Render(spec)
			without, _ := f.Render(bare)
			at, ok := toastTarget(targets)
			room := f.Workspace(spec)
			if !ok || at.Y+at.Height != room.Y+room.Height-clearance || at.X+at.Width != room.Width-1 || at.Y < room.Y {
				t.Fatalf("%s: toast %+v in workspace %+v", name, at, room)
			}
			got, want := plainRows(view), plainRows(without)
			if len(got) != len(want) {
				t.Fatalf("%s: %d rows, want %d", name, len(got), len(want))
			}
			for y := range got {
				if lipgloss.Width(got[y]) != 60 {
					t.Errorf("%s: row %d is %d cells", name, y, lipgloss.Width(got[y]))
				}
				if y >= at.Y && y < at.Y+at.Height {
					if ansi.Cut(got[y], 0, at.X) != ansi.Cut(want[y], 0, at.X) {
						t.Errorf("%s: row %d changed beside the card", name, y)
					}
				} else if got[y] != want[y] {
					t.Errorf("%s: row %d changed: %q", name, y, got[y])
				}
			}
			if st.Profile().Colorless() {
				noColorSequence(t, name, view)
			}
		}
	}
}

// Glyph and words say the kind, without colour as well.
func TestToastKindsHaveTheirOwnGlyph(t *testing.T) {
	for _, look := range []string{"dark", "noneascii"} {
		st := looks(t)[look]
		f, _ := sampleFrame(t, st, i18n.English)
		for kind, glyph := range map[MessageKind]Glyph{MessageResult: GlyphOK, MessageStatus: GlyphStatus,
			MessageWarning: GlyphWarning, MessageError: GlyphFail} {
			spec := toastSpec(60, 20)
			spec.Toast.Kind = kind
			view, targets := f.Render(spec)
			at, _ := toastTarget(targets)
			if card := toastRows(view, at); !strings.Contains(card, st.Glyph(glyph)+" Copied") {
				t.Errorf("%s, %s:\n%s", look, kind, card)
			}
		}
	}
}

// In a small window the bar goes first, then the frame, and the sentence stays whole and in the workspace.
func TestToastInASmallWindow(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	const text = "The sample file was copied to the shed"
	shapes := map[string]bool{}
	for _, width := range []int{14, 24, 40, 60} {
		for height := 4; height <= 16; height++ {
			spec := toastSpec(width, height)
			spec.Toast.Text, spec.Toast.Kind = text, MessageStatus
			view, targets := f.Render(spec)
			at, ok := toastTarget(targets)
			room := f.Workspace(spec)
			if !ok {
				if room.Height > 0 {
					t.Errorf("%dx%d: no toast in %d rows", width, height, room.Height)
				}
				continue
			}
			if at.Y < room.Y || at.Y+at.Height > room.Y+room.Height || at.X < 0 || at.X+at.Width > width {
				t.Fatalf("%dx%d: toast %+v outside %+v", width, height, at, room)
			}
			card := toastRows(view, at)
			framed, bar := strings.Contains(card, "+"), strings.Contains(card, "=")
			if bar && !framed {
				t.Errorf("%dx%d: a bar without a frame:\n%s", width, height, card)
			}
			words := strings.Join(strings.Fields(strings.NewReplacer("|", " ", "+", " ", "=", " ", "-", " ").Replace(card)), " ")
			if !framed && !strings.Contains(card, "~") && words != "* "+text {
				t.Errorf("%dx%d: %q", width, height, words)
			}
			switch {
			case bar:
				shapes["bar"] = true
			case framed:
				shapes["frame"] = true
			default:
				shapes["bare"] = true
			}
		}
	}
	if len(shapes) != 3 {
		t.Errorf("shapes seen: %v", shapes)
	}
}

// A click on the toast closes it and reaches nothing below, also where the application adds targets of its own
// after the frame; a click beside it stays what it was.
func TestToastClick(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	spec := toastSpec(60, 20)
	_, targets := f.Render(spec)
	at, _ := toastTarget(targets)
	room := f.Workspace(spec)
	targets = append(targets, Target{Rect: room, Item: "below", Zone: ZoneRows})
	m := NewMouseMap(targets, true, nil)
	click := func(x, y int) MouseResult { return m.Handle(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}) }
	toast := spec.Toast
	if r := click(room.X, room.Y); toast.Click(r) || r.Item != "below" || toast.Text == "" {
		t.Errorf("click beside: %+v", r)
	}
	r := click(at.X, at.Y)
	if !toast.Click(r) || toast != (Toast{}) || r.Action != "" || r.Zone != "" {
		t.Errorf("click on the toast: %+v, %+v", r, toast)
	}
	if r := m.Handle(tea.MouseClickMsg{X: at.X, Y: at.Y, Button: tea.MouseMiddle}); r.Handled {
		t.Errorf("middle click: %+v", r)
	}
	if r := m.Handle(tea.MouseWheelMsg{X: at.X, Y: at.Y, Button: tea.MouseWheelDown}); r.Zone != ZoneRows {
		t.Errorf("wheel: %+v", r)
	}
}

// Over an open window the toast stands as over a page, undimmed, and a click on it neither answers the window
// nor closes it, also one that closes on a click beside it.
func TestToastOverAWindow(t *testing.T) {
	st := looks(t)["dark"]
	app := newWindowApp(t, 80, 24)
	answered := 0
	d, err := NewDialog(DialogSpec{Title: "w.title", Question: "w.name", Consequence: "w.empty", CloseOutside: "back",
		Answers: []Answer{{Action: "back", Label: "w.a"}}}, app.keys, app.text)
	if err != nil {
		t.Fatal(err)
	}
	app.stack.Open(d, func(ActionID) (tea.Cmd, bool) { answered++; return nil, true })
	for _, size := range [][2]int{{80, 24}, {24, 10}} {
		spec := toastSpec(size[0], size[1])
		view, targets := app.stack.Draw(st, app.frame, spec)
		at, ok := toastTarget(targets)
		if !ok || targets[len(targets)-1].Item != ItemToast || !strings.Contains(toastRows(view, at), "Copied") {
			t.Fatalf("%v: no toast over the window: %+v\n%s", size, at, ansi.Strip(view))
		}
		if at.Y+at.Height > size[1] {
			t.Errorf("%v: toast %+v leaves the screen", size, at)
		}
		if size[0] == 24 && slices.ContainsFunc(targets, func(tg Target) bool { return tg.Action != "" && tg.Rect.Y >= at.Y }) {
			t.Errorf("%v: toast %+v covers the actions of the window", size, at)
		}
		m := NewMouseMap(targets, true, nil)
		if _, handled := app.stack.Update(tea.MouseClickMsg{X: at.X, Y: at.Y, Button: tea.MouseLeft}, m); !handled ||
			answered != 0 || !app.stack.Active() {
			t.Fatalf("%v: a click on the toast reached the window: %d answers", size, answered)
		}
	}
}
