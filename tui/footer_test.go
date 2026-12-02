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

// keysFrame is a frame whose table holds the key overview action on f4, as the standard table does.
func keysFrame(t *testing.T, lang i18n.Lang) styledFrame {
	t.Helper()
	st := looks(t)["noneascii"]
	k, err := NewKeymap(append(sampleActions(), Action{ID: ActionKeys, Level: LevelGlobal, DefaultKeys: []string{"f4"}, Help: TextKeyKeys}), st.Charset())
	if err != nil {
		t.Fatal(err)
	}
	return styledFrame{NewFrame(k, newTranslator(t, lang, frameCatalogs(), k)), st}
}

// The footer is one line at every width and holds the fixed hint of the key overview, never dropped and a
// click target of its action; the rest leaves in the order of dropOrder: navigation, position, then the
// normal hints by priority. The workspace keeps the row the second line took.
func TestFooterIsOneLineWithTheFixedKeysHint(t *testing.T) {
	f := keysFrame(t, i18n.English)
	order := []string{"up move", "3/12", "info", "quit", "save", "open"}
	for width := 12; width <= 160; width++ {
		spec := wrapFooterSpec(width)
		out, targets := f.Render(spec)
		rows := plainRows(out)
		ws := f.Workspace(spec)
		if len(rows) != spec.Height || spec.Height-ws.Y-ws.Height != 1 {
			t.Fatalf("%d columns: %d rows, workspace %+v", width, len(rows), ws)
		}
		row := rows[len(rows)-1]
		if ansi.StringWidth(row) != width {
			t.Fatalf("%d columns: footer of %d cells", width, ansi.StringWidth(row))
		}
		if width >= 30 && (!strings.Contains(row, "? help") || !strings.Contains(row, "F4 keys")) {
			t.Errorf("%d columns: help or keys hint missing: %q", width, row)
		}
		for _, id := range rows[:len(rows)-1] {
			if strings.Contains(id, "F4 keys") {
				t.Errorf("%d columns: keys hint above the footer", width)
			}
		}
		if x := column(row, "F4 keys"); x >= 0 {
			mm := NewMouseMap(targets, true)
			for _, dx := range []int{0, 3, 6} {
				if got := mm.Handle(click(x+dx, spec.Height-1)); !got.Handled || got.Action != ActionKeys {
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
	spec.Footer = []Hint{{Action: "yes", Label: "ex.yes", Kind: HintAnswer}, {Action: "no", Label: "ex.no", Kind: HintAnswer}, {Action: "enter", Label: "ex.open", Priority: 1}}
	for width := 60; width >= 24; width-- {
		spec.Width = width
		row := plainRows(first(f.Render(spec)))[spec.Height-1]
		for _, want := range []string{"y ", "n ", "F4 keys"} {
			if !strings.Contains(row, want) {
				t.Errorf("%d columns: %q missing: %q", width, want, row)
			}
		}
	}
}

// The hint is not given twice where the application gives it itself, in the footer or the bar, and not at
// all where the table has no such key; in German it reads "F4 Tasten".
func TestFixedKeysHintStandsOnce(t *testing.T) {
	f := keysFrame(t, i18n.English)
	spec := wrapFooterSpec(100)
	count := func(f styledFrame, spec FrameSpec) int {
		return strings.Count(plainRows(first(f.Render(spec)))[spec.Height-1], "F4 ")
	}
	if got := count(f, spec); got != 1 {
		t.Errorf("fixed hint stands %d times", got)
	}
	spec.Footer = append(spec.Footer, Hint{Action: ActionKeys, Label: "ex.help", Priority: 1})
	if got := count(f, spec); got != 1 {
		t.Errorf("a hint of the application stands %d times", got)
	}
	spec = wrapFooterSpec(100)
	spec.Bar = []BarAction{{Action: ActionKeys, Label: "ex.help"}}
	if got := count(f, spec); got != 0 {
		t.Errorf("an action of the bar stands %d times in the footer", got)
	}
	plain, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	if got := count(plain, wrapFooterSpec(100)); got != 0 {
		t.Errorf("a table without the action shows the hint %d times", got)
	}
	if row := plainRows(first(keysFrame(t, i18n.German).Render(wrapFooterSpec(100))))[13]; !strings.Contains(row, "F4 Tasten") {
		t.Errorf("German footer = %q", row)
	}
}

// Workspace takes the one footer row into account: the drawn workspace has exactly its height, the footer
// stands in the last row and the frame is exactly Height lines tall.
func TestWorkspaceLeavesOneFooterRow(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	for _, width := range []int{120, 50} {
		spec := wrapFooterSpec(width)
		spec.Message = nil
		out, targets := f.Render(spec)
		rows := plainRows(out)
		ws := f.Workspace(spec)
		if len(rows) != spec.Height {
			t.Fatalf("%d columns: %d rows", width, len(rows))
		}
		if got := spec.Height - ws.Y - ws.Height; got != 1 {
			t.Errorf("%d columns: footer rows = %d, want 1", width, got)
		}
		if !strings.HasPrefix(rows[ws.Y], "first line") || !strings.HasPrefix(rows[ws.Y+1], "second line") {
			t.Errorf("%d columns: workspace not drawn at its rect %+v", width, ws)
		}
		for _, r := range rows[ws.Y+2 : ws.Y+ws.Height] {
			if strings.TrimSpace(r) != "" {
				t.Errorf("%d columns: workspace row is not empty: %q", width, r)
			}
		}
		if !strings.HasPrefix(rows[len(rows)-1], "? help") {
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
	for height := 1; height <= 8; height++ {
		spec.Height = height
		out, targets := f.Render(spec)
		rows := plainRows(out)
		if len(rows) != height {
			t.Fatalf("height %d: %d rows", height, len(rows))
		}
		if !strings.HasPrefix(rows[height-1], "? help") {
			t.Errorf("height %d: the last row is no footer: %q", height, rows[height-1])
		}
		for _, tg := range targets {
			if tg.Rect.Y >= height || tg.Rect.Y < 0 {
				t.Errorf("height %d: target outside the frame: %+v", height, tg)
			}
		}
	}
}
