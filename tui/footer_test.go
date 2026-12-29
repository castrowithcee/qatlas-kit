package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// wrapFooterSpec has text for the footer that takes two lines below 53 columns.
func wrapFooterSpec(width int) FrameSpec {
	spec := topSpec(width, 15)
	spec.Footer = append(spec.Footer, Hint{Label: "ex.type", Kind: HintAlways}, Hint{Label: "ex.advanced", Priority: 2},
		Hint{Label: "ex.yes", Priority: 3}, Hint{Label: "ex.no", Priority: 700})
	return spec
}

// column is the cell of the first character of sub in row; -1 where row does not hold it.
func column(row, sub string) int {
	i := strings.Index(row, sub)
	if i < 0 {
		return -1
	}
	return ansi.StringWidth(row[:i])
}

// overviewWays are the two ways to the action overview as the standard table has them.
func overviewWays() []Action {
	var ways []Action
	for _, a := range StandardActions() {
		if a.ID == ActionActions || a.SecondWayOf == ActionActions {
			ways = append(ways, a)
		}
	}
	return ways
}

// The footer has no button and no click target. Without a position and a hint of text alone it goes with its rule, and
// the workspace reaches the last row.
func TestFooterGoesWithNothingToShow(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	for _, height := range []int{6, 12, 24} {
		for name, tt := range map[string]struct {
			position string
			text     bool
			rows     int
		}{"nothing": {}, "position": {position: "3/12", rows: 1}, "text": {text: true, rows: 1}, "both": {"3/12", true, 1}} {
			spec := topSpec(80, height)
			spec.Position = tt.position
			if tt.text {
				spec.Footer = append(spec.Footer, Hint{Label: "ex.type"})
			}
			out, targets := f.Render(spec)
			ws := f.Workspace(spec)
			below := plainRows(out)[ws.Y+ws.Height:]
			if len(below) > 0 && strings.Trim(below[0], "-") == "" {
				below = below[1:]
			}
			if len(below) != tt.rows {
				t.Errorf("%s, height %d: %d footer rows %q, want %d", name, height, len(below), below, tt.rows)
			}
			if text := strings.Join(below, ""); strings.Contains(text, "type to filter") != tt.text || strings.HasSuffix(text, "3/12") != (tt.position != "") || strings.Contains(strings.ToLower(text), "save") {
				t.Errorf("%s, height %d: footer = %q", name, height, text)
			}
			if slices.ContainsFunc(targets, func(tg Target) bool { return tg.Rect.Y >= ws.Y+ws.Height }) {
				t.Errorf("%s, height %d: a target in the footer", name, height)
			}
		}
	}
}

// Workspace takes the one footer row and its rule into account: the drawn workspace has exactly its height, the
// footer stands in the last row and the frame is exactly Height lines tall.
func TestWorkspaceLeavesOneFooterRow(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	for _, width := range []int{120, 50} {
		spec := wrapFooterSpec(width)
		spec.FooterRows = 1
		out, targets := f.Render(spec)
		rows := plainRows(out)
		ws := f.Workspace(spec)
		if len(rows) != spec.Height {
			t.Fatalf("%d columns: %d rows", width, len(rows))
		}
		if got := spec.Height - ws.Y - ws.Height; got != 2 {
			t.Errorf("%d columns: rows below the workspace = %d, want the rule and one footer row", width, got)
		}
		if !strings.HasPrefix(rows[ws.Y], "first line") || !strings.HasPrefix(rows[ws.Y+1], "second line") {
			t.Errorf("%d columns: workspace not drawn at its rect %+v", width, ws)
		}
		for _, r := range rows[ws.Y+2 : ws.Y+ws.Height] {
			if strings.TrimSpace(r) != "" {
				t.Errorf("%d columns: workspace row is not empty: %q", width, r)
			}
		}
		if !strings.HasPrefix(rows[len(rows)-1], "type to filter") {
			t.Errorf("%d columns: footer = %q", width, rows[len(rows)-1])
		}
		for _, tg := range targets {
			if tg.Rect.Y >= spec.Height {
				t.Errorf("%d columns: target outside the frame: %+v", width, tg)
			}
		}
	}
	// A terminal lower than the frame loses rows above the bar and keeps the footer below it.
	spec := wrapFooterSpec(50)
	spec.FooterRows = 1
	for height := 2; height <= 8; height++ {
		spec.Height = height
		rows := plainRows(first(f.Render(spec)))
		if len(rows) != height || !strings.HasPrefix(rows[height-1], "type to filter") {
			t.Errorf("height %d: %d rows, the last is no footer: %q", height, len(rows), rows[len(rows)-1])
		}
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
			for height := 6; height <= 24; height++ {
				spec := wrapFooterSpec(50)
				spec.Height, spec.FooterRows = height, maxRows
				ws := f.Workspace(spec)
				rows := plainRows(first(f.Render(spec)))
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
			}
		}
	}
}

// Neither the bar nor a key line names a key that only moves or scrolls; a window without another key has none.
func TestKeyLinesShowNoMoves(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	if out := first(f.Render(topSpec(120, 14))); strings.Contains(out, "move") {
		t.Errorf("frame: %q", out)
	}
	moves := f.keys.Hints([]Hint{{Action: "up", Label: "ex.move", Kind: HintNavigation}}, InputNavigation, f.text)
	if lines, targets := looks(t)["noneascii"].keyLines(moves, 40, true); lines != nil || targets != nil {
		t.Errorf("moves alone give the line %q, %+v", lines, targets)
	}
}
