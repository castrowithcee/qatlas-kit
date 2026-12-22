package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func wrapFooterSpec(width int) FrameSpec {
	spec := sampleSpec(width, 14)
	spec.Footer = []Hint{
		{Action: "help", Label: "ex.help", Kind: HintAlways},
		{Action: "enter", Label: "ex.open", Priority: 3},
		{Action: "save", Label: "ex.save", Priority: 4},
		{Action: "quit", Label: "ex.quit", Priority: 6},
		{Action: "info", Label: "ex.info", Priority: 700},
		{Action: "yes", Label: "ex.yes", Kind: HintAnswer},
		{Action: "no", Label: "ex.no", Kind: HintAnswer},
		{Action: "up", Label: "ex.move", Kind: HintNavigation},
	}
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

// keysFrame is a frame whose table holds the ways to the action overview on k and f4, as the standard table does.
func keysFrame(t *testing.T, lang i18n.Lang) styledFrame {
	t.Helper()
	st := looks(t)["noneascii"]
	k, err := NewKeymap(append(sampleActions(), overviewWays()...), st.Charset())
	if err != nil {
		t.Fatal(err)
	}
	return styledFrame{NewFrame(k, newTranslator(t, lang, frameCatalogs(), k)), st}
}

// With FooterRows 1 the footer is one line at every width and holds the fixed hint of the action overview, never dropped and a
// click target of its action; the rest leaves in the order of dropOrder: position, then the normal hints by
// priority, and no move is shown. The workspace keeps the row the second line took.
func TestFooterIsOneLineWithTheFixedKeysHint(t *testing.T) {
	f := keysFrame(t, i18n.English)
	order := []string{"3/12", "info", "quit", "save", "open"}
	for width := 12; width <= 160; width++ {
		spec := wrapFooterSpec(width)
		spec.FooterRows = 1
		out, targets := f.Render(spec)
		rows := plainRows(out)
		ws := f.Workspace(spec)
		if len(rows) != spec.Height || spec.Height-ws.Y-ws.Height != 2 { // the rule and the line
			t.Fatalf("%d columns: %d rows, workspace %+v", width, len(rows), ws)
		}
		row := rows[len(rows)-1]
		if ansi.StringWidth(row) != width {
			t.Fatalf("%d columns: footer of %d cells", width, ansi.StringWidth(row))
		}
		if strings.Contains(row, "up move") {
			t.Errorf("%d columns: a move in the footer: %q", width, row)
		}
		if width >= 50 && (!strings.Contains(row, "? help") || !strings.Contains(row, "k actions")) {
			t.Errorf("%d columns: help or keys hint missing: %q", width, row)
		}
		for _, id := range rows[:len(rows)-1] {
			if strings.Contains(id, "k actions") {
				t.Errorf("%d columns: keys hint above the footer", width)
			}
		}
		if x := column(row, "k actions"); x >= 0 {
			mm := NewMouseMap(targets, true, nil)
			for _, dx := range []int{0, 2, 5} {
				if got := mm.Handle(click(x+dx, spec.Height-1)); !got.Handled || got.Action != ActionActions {
					t.Errorf("%d columns: click on the keys hint at +%d = %+v", width, dx, got)
				}
			}
		}
		gone := 0
		for gone < len(order) && !strings.Contains(row, order[gone]) {
			gone++
		}
		for _, still := range order[gone:] {
			if !strings.Contains(row, still) {
				t.Errorf("%d columns: %q is gone before %q: %q", width, still, order[gone], row)
			}
		}
	}
	// Answers are shortened, never dropped, and the keys hint stays beside them.
	spec := wrapFooterSpec(60)
	spec.FooterRows = 1
	spec.Footer = []Hint{{Action: "yes", Label: "ex.yes", Kind: HintAnswer}, {Action: "no", Label: "ex.no", Kind: HintAnswer}, {Action: "enter", Label: "ex.open", Priority: 1}}
	for width := 60; width >= 32; width-- {
		spec.Width = width
		row := plainRows(first(f.Render(spec)))[spec.Height-1]
		for _, want := range []string{"y ", "n ", "k actions"} {
			if !strings.Contains(row, want) {
				t.Errorf("%d columns: %q missing: %q", width, want, row)
			}
		}
	}
}

// The hint is not given twice where the application gives it itself, in the footer or the bar, and not at
// all where the table has no such key; in German it reads "k Aktionen".
func TestFixedKeysHintStandsOnce(t *testing.T) {
	f := keysFrame(t, i18n.English)
	spec := wrapFooterSpec(100)
	count := func(f styledFrame, spec FrameSpec) int {
		return strings.Count(" "+plainRows(first(f.Render(spec)))[spec.Height-1], " k ")
	}
	if got := count(f, spec); got != 1 {
		t.Errorf("fixed hint stands %d times", got)
	}
	spec.Footer = append(spec.Footer, Hint{Action: ActionActions, Label: "ex.help", Priority: 1})
	if got := count(f, spec); got != 1 {
		t.Errorf("a hint of the application stands %d times", got)
	}
	spec = wrapFooterSpec(100)
	spec.Bar = []BarAction{{Action: ActionActions, Label: "ex.help"}}
	if got := count(f, spec); got != 0 {
		t.Errorf("an action of the bar stands %d times in the footer", got)
	}
	plain, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	if got := count(plain, wrapFooterSpec(100)); got != 0 {
		t.Errorf("a table without the action shows the hint %d times", got)
	}
	if row := plainRows(first(keysFrame(t, i18n.German).Render(wrapFooterSpec(100))))[13]; !strings.Contains(row, "k Aktionen") {
		t.Errorf("German footer = %q", row)
	}
}

// The fixed hint names the way to the action overview that acts in the input focus, in one footer line and in two:
// k where nothing is typed, F4 in a text field, where k is text, and the keys the user bound in their place. A
// click on it yields the action of the key it names.
func TestFixedKeysHintNamesTheKeyOfTheFocus(t *testing.T) {
	f := keysFrame(t, i18n.English)
	moved := map[ActionID]string{ActionActions: "!", ActionActionsF4: "f6"}
	for _, tt := range []struct {
		bind   map[ActionID]string
		input  InputFocus
		want   string
		action ActionID
	}{
		{nil, InputNavigation, "k actions", ActionActions},
		{nil, InputText, "F4 actions", ActionActionsF4},
		{moved, InputNavigation, "! actions", ActionActions},
		{moved, InputText, "F6 actions", ActionActionsF4},
		{map[ActionID]string{ActionActions: "f14"}, InputText, "F14 actions", ActionActions},
	} {
		if err := f.keys.Bind(tt.bind); err != nil {
			t.Fatal(err)
		}
		for _, rows := range []int{1, 2} {
			spec := wrapFooterSpec(40)
			spec.Input, spec.FooterRows = tt.input, rows
			out, targets := f.Render(spec)
			ws := f.Workspace(spec)
			foot := plainRows(out)[ws.Y+ws.Height:]
			if rows == 2 && len(foot) != 2 {
				t.Fatalf("%d footer lines at 40 columns, want 2", len(foot))
			}
			text := strings.Join(foot, "\n")
			if !strings.Contains(text, tt.want) || strings.Count(text, " actions") != 1 {
				t.Errorf("%v, input %d, %d lines: want %q alone:\n%s", tt.bind, tt.input, rows, tt.want, text)
				continue
			}
			for y, row := range foot {
				if x := column(row, tt.want); x >= 0 {
					if got := NewMouseMap(targets, true, nil).Handle(click(x, ws.Y+ws.Height+y)); got.Action != tt.action {
						t.Errorf("%v, input %d, %d lines: click on %q = %+v", tt.bind, tt.input, rows, tt.want, got)
					}
				}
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
		spec.Message = nil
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
		if !strings.HasPrefix(rows[len(rows)-1], "[ ? help ]") {
			t.Errorf("%d columns: footer = %q", width, rows[len(rows)-1])
		}
		for _, tg := range targets {
			if tg.Rect.Y >= spec.Height {
				t.Errorf("%d columns: target outside the frame: %+v", width, tg)
			}
		}
	}
	// A terminal lower than the frame loses rows above the footer.
	spec := wrapFooterSpec(50)
	spec.FooterRows = 1
	for height := 1; height <= 8; height++ {
		spec.Height = height
		out, targets := f.Render(spec)
		rows := plainRows(out)
		if len(rows) != height {
			t.Fatalf("height %d: %d rows", height, len(rows))
		}
		if !strings.HasPrefix(rows[height-1], "[ ? help ]") {
			t.Errorf("height %d: the last row is no footer: %q", height, rows[height-1])
		}
		for _, tg := range targets {
			if tg.Rect.Y >= height || tg.Rect.Y < 0 {
				t.Errorf("height %d: target outside the frame: %+v", height, tg)
			}
		}
	}
}
