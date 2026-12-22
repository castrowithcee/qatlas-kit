package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// buttonSpec is a frame whose footer has hints of one and of two keys and a move.
func buttonSpec(width int) FrameSpec {
	spec := sampleSpec(width, 14)
	spec.Footer = []Hint{
		{Action: "enter", Label: "ex.open"},
		{Action: "save", Label: "ex.save"},
		{Action: "yes", Label: "ex.info"}, {Action: "no", Label: "ex.info"},
		{Action: "help", Label: "ex.help", Kind: HintAlways},
		{Action: "up", Label: "ex.move", Kind: HintNavigation},
	}
	return spec
}

// Every hint with a key and a label is a button as the action bar draws it, in every colour profile; moves are
// not shown and the position stays text. The rows do not depend on the styles, and no button loses its end.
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
					st.KeyButton("enter", "open"), st.KeyButton("F2", "save"),
					st.KeyButton("y/n", "info"), st.KeyButton("?", "help"),
				} {
					if !strings.Contains(foot, want) {
						t.Errorf("%d columns: no button %q in\n%q", width, want, foot)
					}
				}
				if strings.Contains(ansi.Strip(foot), "move") {
					t.Errorf("%d columns: a move in\n%q", width, foot)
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
				action     ActionID
			}{{"enter", "open", "enter"}, {"F2", "save", "save"}, {"?", "help", "help"}} {
				text := ansi.Strip(st.KeyButton(b.key, b.label))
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
			text := ansi.Strip(st.KeyButton("y/n", "info"))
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
		if foot > 0 && plainRows(first(f.Render(spec)))[ws.Y+ws.Height] == strings.Repeat("-", spec.Width) {
			foot-- // the rule above the footer
		}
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
	// With colour the key stands in the accent colour, without a fill.
	f, _ = sampleFrame(t, looks(t)["dark"], i18n.English)
	lines := strings.Split(first(f.Render(spec)), "\n")
	st := looks(t)["dark"]
	if last := lines[len(lines)-1]; !strings.Contains(last, st.Render(StyleFooterKey, "F2")) || strings.Contains(last, "48;") {
		t.Errorf("coloured footer = %q", last)
	}
}

// The footer stands below the same rule as the header; in a low terminal the rule gives way first, then the
// second line of the footer, and Workspace counts what Render draws.
func TestFooterRuleGivesWayBeforeTheSecondLine(t *testing.T) {
	for _, name := range []string{"dark", "noneascii"} {
		f, _ := sampleFrame(t, looks(t)[name], i18n.English)
		char := "─"
		if name == "noneascii" {
			char = "-"
		}
		for _, maxRows := range []int{1, 2} {
			for height := 5; height <= 24; height++ {
				spec := wrapFooterSpec(50)
				spec.Height, spec.Message, spec.FooterRows = height, nil, maxRows
				ws := f.Workspace(spec)
				out, targets := f.Render(spec)
				rows := plainRows(out)
				below := rows[ws.Y+ws.Height:]
				rule := len(below) > 0 && below[0] == strings.Repeat(char, spec.Width)
				lines := len(below)
				if rule {
					lines--
				}
				wantLines := 1
				if maxRows == 2 && ws.Y+2+FooterMinWorkspace <= height {
					wantLines = 2
				}
				wantRule := ws.Y+wantLines+1+FooterMinWorkspace <= height
				if len(rows) != height || rule != wantRule || lines != wantLines {
					t.Errorf("%s, height %d, %d rows: %d footer lines, rule %v, workspace %d", name, height, maxRows, lines, rule, ws.Height)
				}
				for _, tg := range targets {
					if rule && tg.Rect.Y == ws.Y+ws.Height {
						t.Errorf("%s, height %d: a target on the rule: %+v", name, height, tg)
					}
				}
			}
		}
	}
}

// No key line names a key that only moves or scrolls, whatever its look; a window without another key has none.
func TestKeyLinesShowNoMoves(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	spec := buttonSpec(120)
	for _, look := range []FooterLook{FooterButtons, FooterPlain} {
		spec.FooterLook = look
		if out := first(f.Render(spec)); strings.Contains(out, "move") {
			t.Errorf("look %d: %q", look, out)
		}
	}
	moves := f.keys.Hints([]Hint{{Action: "up", Label: "ex.move", Kind: HintNavigation}}, InputNavigation, f.text)
	if lines, targets := looks(t)["noneascii"].keyLines(moves, 40, true); lines != nil || targets != nil {
		t.Errorf("moves alone give the line %q, %+v", lines, targets)
	}
}
