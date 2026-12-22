package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// buttonSpec is a frame whose footer has a primary, a dangerous and a neutral hint, one of two keys and a move.
func buttonSpec(width int) FrameSpec {
	spec := sampleSpec(width, 14)
	spec.Footer = []Hint{
		{Action: "enter", Label: "ex.open", Button: ButtonPrimary},
		{Action: "save", Label: "ex.save", Button: ButtonDanger},
		{Action: "yes", Label: "ex.info"}, {Action: "no", Label: "ex.info"},
		{Action: "help", Label: "ex.help", Kind: HintAlways},
		{Action: "up", Label: "ex.move", Kind: HintNavigation},
	}
	return spec
}

// Every hint with a key and a label is a button as the action bar draws it, in every colour profile; moves and the
// position stay text. The rows do not depend on the styles, and no button loses its end.
func TestFooterDrawsItsHintsAsButtons(t *testing.T) {
	for name, st := range looks(t) {
		t.Run(name, func(t *testing.T) {
			f, _ := sampleFrame(t, st, i18n.English)
			for width := 60; width <= 120; width++ {
				spec := buttonSpec(width)
				out, _ := f.Render(spec)
				rows := strings.Split(out, "\n")
				ws := f.Workspace(spec)
				if len(rows) != spec.Height {
					t.Fatalf("%d columns: %d rows", width, len(rows))
				}
				foot := strings.Join(rows[ws.Y+ws.Height:], "\n")
				for _, want := range []string{
					st.KeyButton(ButtonPrimary, "enter", "open"), st.KeyButton(ButtonDanger, "F2", "save"),
					st.KeyButton(ButtonNormal, "y/n", "info"), st.KeyButton(ButtonNormal, "?", "help"),
				} {
					if !strings.Contains(foot, want) {
						t.Errorf("%d columns: no button %q in\n%q", width, want, foot)
					}
				}
				for _, r := range rows {
					if w := ansi.StringWidth(r); w != width {
						t.Fatalf("%d columns: row of %d cells", width, w)
					}
				}
			}
		})
	}
}

// A click on any cell of a button runs its action: the keys theirs, the label the one of the first key. The cells
// between two buttons run nothing.
func TestFooterButtonsAreTargetsOverTheirWholeWidth(t *testing.T) {
	for name, st := range looks(t) {
		t.Run(name, func(t *testing.T) {
			f, _ := sampleFrame(t, st, i18n.English)
			spec := buttonSpec(120)
			out, targets := f.Render(spec)
			row := strings.Split(ansi.Strip(out), "\n")[spec.Height-1]
			mm := NewMouseMap(targets, true, nil)
			at := func(x int) ActionID { return mm.Handle(click(x, spec.Height-1)).Action }
			for _, b := range []struct {
				key, label string
				kind       ButtonKind
				action     ActionID
			}{{"enter", "open", ButtonPrimary, "enter"}, {"F2", "save", ButtonDanger, "save"}, {"?", "help", ButtonNormal, "help"}} {
				text := ansi.Strip(st.KeyButton(b.kind, b.key, b.label))
				x := column(row, text)
				if x < 0 {
					t.Fatalf("no %q in %q", text, row)
				}
				for dx := range ansi.StringWidth(text) {
					if got := at(x + dx); got != b.action {
						t.Errorf("%s: cell %d runs %q", b.label, dx, got)
					}
				}
				if got := at(x + ansi.StringWidth(text)); got != "" {
					t.Errorf("%s: the gap behind it runs %q", b.label, got)
				}
			}
			text := ansi.Strip(st.KeyButton(ButtonNormal, "y/n", "info"))
			x := column(row, text)
			for sub, want := range map[string]ActionID{"y": "yes", "n/": "", "info": "yes"} {
				if want == "" {
					continue
				}
				if got := at(x + column(text, sub)); got != want {
					t.Errorf("%q runs %q, want %q", sub, got, want)
				}
			}
			if got := at(x + column(text, "y/n") + 2); got != "no" {
				t.Errorf("the second key runs %q", got)
			}
		})
	}
}

// In a terminal so low that two lines would leave the workspace too few rows, the footer stays one line.
func TestFooterStaysOneLineInALowTerminal(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	for height := 5; height <= 24; height++ {
		spec := wrapFooterSpec(50)
		spec.Height, spec.Message = height, nil
		ws := f.Workspace(spec)
		foot := height - ws.Y - ws.Height
		if want := ws.Y+2+FooterMinWorkspace <= height; (foot == 2) != want {
			t.Errorf("height %d: %d footer lines over a workspace of %d", height, foot, ws.Height)
		}
	}
}

// FooterPlain draws key and label as text, without brackets and fills.
func TestFooterPlainDrawsText(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	spec := buttonSpec(120)
	spec.FooterLook = FooterPlain
	row := plainRows(first(f.Render(spec)))[spec.Height-1]
	if !strings.HasPrefix(row, "enter open  F2 save  y/n info  ? help") {
		t.Errorf("footer = %q", row)
	}
}

// The answers of a dialog that stand in the footer keep the look of their buttons.
func TestFoldedHintsTakeTheHeaviestLook(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	g := f.keys.Hints([]Hint{{Action: "yes", Label: "ex.info"}, {Action: "no", Label: "ex.info", Button: ButtonDanger}}, InputNavigation, f.text)
	if len(g) != 1 || g[0].Button != ButtonDanger {
		t.Errorf("groups = %+v", g)
	}
}
