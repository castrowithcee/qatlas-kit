package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func usageValues() []UsageValue {
	return []UsageValue{
		{ID: "cpu", Label: "CPU", Short: "C", Text: "42%", Rank: 5},
		{ID: "mem", Label: "RAM", Short: "R", Text: "7%", Rank: 4},
		{ID: "swap", Label: "Swap", Short: "S", Text: "100%", Rank: 1, Level: UsageFail},
		{ID: "net", Label: "Net", Short: "N", Text: "↓1.2M ↑80K", Width: 11, Rank: 3},
	}
}

func usageSpec(width, height int) FrameSpec {
	spec := sampleSpec(width, height)
	spec.Usage, spec.UsageAction = usageValues(), "usage"
	return spec
}

var navForms = map[string]NavForm{"tabs": NavTabs, "pathline": NavPathLine, "pathheader": NavPathHeader, "choice": NavHeaderChoice, "sidebar": NavSidebar}

// The usage line is the row directly below the header in every navigation form, one row taller than the
// frame without it, and the workspace starts one row lower.
func TestUsageLineStandsBelowTheHeader(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
	for name, nav := range navForms {
		spec := usageSpec(90, 14)
		spec.Nav = nav
		plain := spec
		plain.Usage = nil
		out, _ := f.Render(spec)
		rows := plainRows(out)
		if !strings.Contains(rows[0], "example") || !strings.Contains(rows[1], "CPU") || strings.Contains(rows[0], "CPU") {
			t.Errorf("%s: header and usage line: %q / %q", name, rows[0], rows[1])
		}
		before, after := f.Workspace(plain), f.Workspace(spec)
		if after.Y != before.Y+1 || after.Height != before.Height-1 {
			t.Errorf("%s: workspace %+v, without the line %+v", name, after, before)
		}
		// The workspace text stands where Workspace says.
		if !strings.HasPrefix(rowFrom(rows[after.Y], after.X), "first line") {
			t.Errorf("%s: row %d is %q", name, after.Y, rows[after.Y])
		}
	}
}

func TestNoValuesNoRow(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
	spec := usageSpec(90, 14)
	plain := spec
	plain.Usage = []UsageValue{}
	spec.Usage = nil
	a, _ := f.Render(spec)
	b, _ := f.Render(plain)
	if a != b || f.Workspace(spec) != f.Workspace(plain) {
		t.Error("an empty usage line changed the frame")
	}
}

// Numbers that change do not move anything: every value keeps its cells.
func TestUsageValuesKeepTheirWidth(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
	var starts [][]int
	for _, text := range []string{"0%", "9%", "42%", "100%", "100000%"} {
		spec := usageSpec(90, 14)
		spec.Usage[0].Text = text
		line := plainRows(first(f.Render(spec)))[1]
		if len(strings.TrimRight(line, " ")) == 0 || len([]rune(line)) != 90 {
			t.Fatalf("%q: line %q", text, line)
		}
		cut := func(w string) int { return len([]rune(line[:strings.Index(line, w)])) }
		starts = append(starts, []int{cut("RAM"), cut("Net"), cut("Swap")})
	}
	for _, s := range starts[1:] {
		if s[0] != starts[0][0] || s[1] != starts[0][1] || s[2] != starts[0][2] {
			t.Errorf("values moved: %v", starts)
		}
	}
}

// Too narrow: first every value takes its short label, then values go by rank, the lowest first.
func TestUsageLineGivesWayInItsOrder(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
	var seen []string
	for width := 90; width >= 0; width-- {
		line := strings.TrimSpace(plainRows(first(f.Render(usageSpec(width, 14))))[1])
		var form string
		switch {
		case strings.Contains(line, "CPU") && strings.Contains(line, "Swap"):
			form = "long"
		case strings.Contains(line, "S "):
			form = "short"
		case strings.Contains(line, "N "):
			form = "-swap"
		case strings.Contains(line, "R ") && strings.Contains(line, "C "):
			form = "-net"
		case strings.Contains(line, "C "):
			form = "cpu"
		default:
			form = "none"
		}
		if len(seen) == 0 || seen[len(seen)-1] != form {
			seen = append(seen, form)
		}
	}
	if got, want := strings.Join(seen, " "), "long short -swap -net cpu none"; got != want {
		t.Errorf("order %q, want %q", got, want)
	}
}

// A row too narrow for any value is no row: the workspace keeps its row.
func TestUsageLineFallsAwayWhereNothingFits(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
	spec := usageSpec(3, 14)
	plain := spec
	plain.Usage = nil
	if f.Workspace(spec) != f.Workspace(plain) {
		t.Errorf("workspace %+v", f.Workspace(spec))
	}
}

// Below UsageMinWorkspace rows of workspace the whole line goes, before the workspace loses a row.
func TestUsageLineFallsAwayOnALowTerminal(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
	for name, nav := range navForms {
		for height := 1; height <= 20; height++ {
			spec := usageSpec(90, height)
			spec.Nav = nav
			plain := spec
			plain.Usage = nil
			with, without := f.Workspace(spec), f.Workspace(plain)
			if without.Height >= UsageMinWorkspace+1 {
				if with.Height != without.Height-1 || with.Height < UsageMinWorkspace {
					t.Errorf("%s h%d: with %+v without %+v", name, height, with, without)
				}
			} else if with != without {
				t.Errorf("%s h%d: the line stayed: with %+v without %+v", name, height, with, without)
			}
		}
	}
}

func TestUsageLineAlignment(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
	spec := usageSpec(90, 14)
	right := plainRows(first(f.Render(spec)))[1]
	spec.UsageAlign = UsageLeft
	left := plainRows(first(f.Render(spec)))[1]
	body := strings.TrimSpace(left)
	n := len([]rune(body))
	if left != body+strings.Repeat(" ", 90-n) || !strings.HasPrefix(left, "CPU  42%") {
		t.Errorf("left: %q", left)
	}
	// The right form is the same line moved to the end of the row; without colour the mark cell of the last
	// value stands there as a blank.
	if r := strings.TrimLeft(right, " "); len([]rune(right)) != 90 || !strings.HasPrefix(left, r) || strings.TrimSpace(r) != body {
		t.Errorf("right: %q", right)
	}
}

// Colour only for warnings and failures; without colour a character carries the level, in ASCII an ASCII one.
func TestUsageLevelWithAndWithoutColour(t *testing.T) {
	values := []UsageValue{
		{ID: "a", Label: "A", Text: "10%"},
		{ID: "b", Label: "B", Text: "85%", Level: UsageWarn},
		{ID: "c", Label: "C", Text: "99%", Level: UsageFail},
	}
	for look, st := range looks(t) {
		f, _ := sampleFrame(t, st, i18n.English)
		spec := usageSpec(90, 14)
		spec.Usage = values
		out, _ := f.Render(spec)
		line := strings.Split(out, "\n")[1]
		plain := ansi.Strip(line)
		if st.Profile().Colorless() {
			warn, fail := "⚠", "✗"
			if st.Charset() == CharsetASCII {
				warn, fail = "!", "x"
			}
			if !strings.Contains(plain, "85%"+warn) || !strings.Contains(plain, "99%"+fail) || strings.Contains(plain, "10%"+warn) {
				t.Errorf("%s: %q", look, plain)
			}
			if st.Profile() == ProfileNone && line != plain {
				t.Errorf("%s: escapes in %q", look, line)
			}
		} else if strings.ContainsAny(plain, "⚠✗!x") {
			t.Errorf("%s: marks in a coloured line %q", look, plain)
		}
		if st.Charset() == CharsetASCII && !isASCII(plain) {
			t.Errorf("%s: not ASCII: %q", look, plain)
		}
	}
	st := looks(t)["dark"]
	f, _ := sampleFrame(t, st, i18n.English)
	spec := usageSpec(90, 14)
	spec.Usage = values
	line := strings.Split(first(f.Render(spec)), "\n")[1]
	warn, fail, text := st.Render(StyleWarn, "85%"), st.Render(StyleFail, "99%"), st.Render(StyleText, "10%")
	if !strings.Contains(line, warn) || !strings.Contains(line, fail) || !strings.Contains(line, text) {
		t.Errorf("styles of the values: %q", line)
	}
}

// Two values stand two blanks apart, with or without colour plus the mark cell, however short a text is; the
// padding to the fixed width stands between label and text, and on the right the last value ends at the edge.
func TestUsageGapBetweenValues(t *testing.T) {
	for _, look := range []string{"dark", "mono"} {
		st := looks(t)[look]
		f, _ := sampleFrame(t, st, i18n.English)
		line := plainRows(first(f.Render(usageSpec(90, 14))))[1]
		gap, end := "  ", "↑80K"
		if st.Profile().Colorless() {
			gap, end = "   ", "↑80K "
		}
		for _, pair := range [][2]string{{"42%", "RAM"}, {"7%", "Swap"}} {
			if !strings.Contains(line, pair[0]+gap+pair[1]) {
				t.Errorf("%s: %q and %q not %d cells apart in %q", look, pair[0], pair[1], len(gap), line)
			}
		}
		if !strings.Contains(line, "RAM   7%") || !strings.HasSuffix(line, end) {
			t.Errorf("%s: padding or end of %q", look, line)
		}
	}
}

func isASCII(s string) bool {
	for _, r := range s {
		if r > 126 {
			return false
		}
	}
	return true
}

// A click target stands over exactly the cells a value is drawn in, on the row of the line, and carries its
// ID; a value that went has none, and without an action there are none.
func TestUsageTargetsCoverTheDrawnCells(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
	for _, width := range []int{90, 40, 26} {
		spec := usageSpec(width, 14)
		out, targets := f.Render(spec)
		line := []rune(plainRows(out)[1])
		var got []string
		for _, tg := range targets {
			if tg.Action != "usage" {
				continue
			}
			if tg.Rect.Y != 1 || tg.Rect.Height != 1 || tg.Rect.X < 0 || tg.Rect.X+tg.Rect.Width > width {
				t.Errorf("w%d: rect %+v", width, tg.Rect)
				continue
			}
			cell := strings.TrimSpace(string(line[tg.Rect.X : tg.Rect.X+tg.Rect.Width]))
			if cell == "" {
				t.Errorf("w%d: target %s over %q", width, tg.Item, cell)
			}
			got = append(got, tg.Item)
		}
		shown := strings.Count(strings.TrimSpace(string(line)), "%")
		if len(got) != shown+boolInt(strings.Contains(string(line), "↓")) {
			t.Errorf("w%d: targets %v for line %q", width, got, string(line))
		}
	}
	spec := usageSpec(90, 14)
	spec.UsageAction = ""
	if _, targets := f.Render(spec); hasItem(targets) {
		t.Error("a line without action is a target")
	}
}

func hasItem(ts []Target) bool {
	for _, t := range ts {
		if t.Item != "" {
			return true
		}
	}
	return false
}

// Texts are escaped: a control character never reaches the terminal.
func TestUsageTextIsEscaped(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	spec := usageSpec(90, 14)
	spec.Usage = []UsageValue{{ID: "x", Label: "\x1b[31mL", Text: "\x07\x1b]0;t\x07", Width: 20}}
	out, _ := f.Render(spec)
	if strings.ContainsAny(out, "\x1b\x07") {
		t.Errorf("control characters in %q", out)
	}
	if !strings.Contains(out, `\x1b[31mL`) {
		t.Errorf("label not shown escaped: %q", out)
	}
}

func TestCheckFrameRefusesBadUsageValues(t *testing.T) {
	spec := usageSpec(90, 14)
	if err := CheckFrame(spec); err != nil {
		t.Fatal(err)
	}
	spec.Usage = []UsageValue{{ID: "", Text: "1"}, {ID: "a"}, {ID: "a"}, {ID: "b", Level: 9}}
	if err := CheckFrame(spec); err == nil || strings.Count(err.Error(), "\n") != 2 {
		t.Errorf("err = %v", err)
	}
}

// The product name stands bold in the accent colour; without colour it stands bold.
func TestProductNameIsBoldInTheAccentColour(t *testing.T) {
	for look, st := range map[string]Styles{"dark": looks(t)["dark"], "mono": looks(t)["mono"]} {
		f, _ := sampleFrame(t, st, i18n.English)
		line := strings.Split(first(f.Render(sampleSpec(90, 8))), "\n")[0]
		if want := st.Render(StyleActive, "example"); !strings.HasPrefix(line, want) || !strings.Contains(want, "\x1b[1") {
			t.Errorf("%s: %q does not start with %q", look, line, want)
		}
	}
}

func TestGoldenUsageLine(t *testing.T) {
	for _, tt := range []struct {
		name, look string
		width      int
		left       bool
		nav        NavForm
	}{
		{"frame.usage.wide.golden", "mono", 90, false, NavTabs},
		{"frame.usage.left.golden", "mono", 90, true, NavPathLine},
		{"frame.usage.short.golden", "mono", 46, false, NavPathHeader},
		{"frame.usage.dark.golden", "dark", 90, false, NavHeaderChoice},
		{"frame.usage.noneascii.golden", "noneascii", 90, false, NavTabs},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f, _ := sampleFrame(t, looks(t)[tt.look], i18n.English)
			spec := usageSpec(tt.width, 14)
			spec.Nav = tt.nav
			if tt.left {
				spec.UsageAlign = UsageLeft
			}
			checkGolden(t, tt.name, first(f.Render(spec))+"\n")
		})
	}
}

// The switch has no standard key: StandardActions does not hold it, the application gives key and level, and
// its texts exist in English and German.
func TestUsageActionHasNoStandardKey(t *testing.T) {
	for _, a := range StandardActions() {
		if a.ID == ActionUsage {
			t.Fatal("a standard action holds the usage switch")
		}
	}
	if _, err := NewKeymap(append(StandardActions(), UsageAction(LevelLetter, "U")), CharsetUnicode); err == nil {
		t.Error("the key U of the standard update action was accepted")
	}
	keys, err := NewKeymap(append(StandardActions(), UsageAction(LevelLetter, "u")), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := keys.KeyLabel(ActionUsage); got != "u" {
		t.Errorf("label %q", got)
	}
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		cat := ModuleCatalog()[lang]
		for _, id := range []TextID{TextKeyUsage, TextExplainUsage, TextCommandUsage} {
			if cat[id] == "" {
				t.Errorf("%s: no text %s", lang, id)
			}
		}
	}
}

// A footer of two lines counts against the workspace the usage line must leave.
func TestUsageLineFallsAwayAboveAFooterOfTwoLines(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
	for height := 1; height <= 20; height++ {
		spec := usageSpec(40, height)
		spec.Footer, spec.FooterRows = wrapFooterSpec(40).Footer, 2
		plain := spec
		plain.Usage = nil
		one := plain
		one.FooterRows = 1
		with, without := f.Workspace(spec), f.Workspace(plain)
		if height == 20 && f.Workspace(one).Height-without.Height != 1 {
			t.Fatalf("the footer does not take two lines at 40 columns")
		}
		if without.Height >= UsageMinWorkspace+1 {
			if with.Height != without.Height-1 || with.Height < UsageMinWorkspace {
				t.Errorf("h%d: with %+v without %+v", height, with, without)
			}
		} else if with != without {
			t.Errorf("h%d: the line stayed: with %+v without %+v", height, with, without)
		}
	}
}
