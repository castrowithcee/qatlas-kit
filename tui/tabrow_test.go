package tui

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// rowAreas are five areas with short forms on some, and four sub-tabs on the third, the second one starting a
// group.
func rowAreas() []Area {
	return []Area{
		{ID: "a", Title: "ex.overview", Short: "ex.overview.short"},
		{ID: "b", Title: "ex.items"},
		{ID: "c", Title: "ex.settings", Short: "ex.settings.short", Tabs: []Tab{
			{ID: "t1", Title: "ex.general"},
			{ID: "t2", Title: "ex.advanced", Short: "ex.advanced.short", GroupStart: true},
			{ID: "t3", Title: "ex.tools"},
			{ID: "t4", Title: "ex.items"},
		}},
		{ID: "d", Title: "ex.advanced", Short: "ex.advanced.short"},
		{ID: "e", Title: "ex.tools"},
	}
}

func rowSpec(width int, active AreaID, focus FocusZone) FrameSpec {
	return FrameSpec{Width: width, Height: 8, Areas: rowAreas(), ActiveArea: active, ActiveTab: "t2", Focus: focus}
}

// Both rows shorten in the same order: the padding goes, inactive tabs take their short form, then a window
// around the active tab stands with counters. Never a bare digit, never a wrap.
func TestTabRowsShortenInOrder(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	for _, c := range []struct {
		width    int
		tab, sub string
	}{
		{70, "1 Overview   2 Items  [3 Settings]  4 Advanced   5 Tools", ">  General  | (Advanced)  Tools   Items"},
		{58, "1 Overview 2 Items[3 Settings]4 Advanced 5 Tools", ">  General  | (Advanced)  Tools   Items"},
		{49, "1 Ovw 2 Items[3 Settings]4 Adv 5 Tools", ">  General  | (Advanced)  Tools   Items"},
		{37, "1 Ovw 2 Items[3 Settings]4 Adv +1>", "> General |(Advanced)Tools Items"},
		{28, "<+1 2 Items[3 Settings]+2>", "> General |(Advanced)+2>"},
		{22, "<+2[3 Settings]+2>", "> <+1(Advanced)+2>"},
		{16, "[3 Settings]+4>", ">(Advanced)+3>"},
		{13, "[3 Settings]", ">(Advanced)"},
	} {
		rows := plainRows(first(f.Render(rowSpec(c.width, "c", ZoneSubtabs))))
		if got := strings.TrimSpace(rows[1]); got != c.tab {
			t.Errorf("%d columns: tab line %q, want %q", c.width, got, c.tab)
		}
		if got := strings.TrimRight(rows[2], " "); got != c.sub {
			t.Errorf("%d columns: sub-tab line %q, want %q", c.width, got, c.sub)
		}
	}
	// The window follows the active tab: the neighbours stand where there is room and the rest is counted.
	for _, c := range []struct {
		active AreaID
		want   string
	}{
		{"a", ">[1 Overview]2 Items 3 Set +2>"},
		{"e", "> <+2 3 Set 4 Adv[5 Tools]"},
	} {
		if got := strings.TrimSpace(plainRows(first(f.Render(rowSpec(32, c.active, ZoneTabs))))[1]); got != c.want {
			t.Errorf("active %s: %q, want %q", c.active, got, c.want)
		}
	}
}

var (
	tabWord  = regexp.MustCompile(`^\d [^\s\d]`)
	moreLeft = regexp.MustCompile(`^[‹<]\+(\d+)$`)
	moreRght = regexp.MustCompile(`^\+(\d+)[›>]$`)
)

// At every width, for both rows and every look: the line keeps its width, the active tab stays whole, each
// shown area keeps its digit before a name, and the tabs a counter names plus those shown are all of them.
func TestTabRowsKeepTheirInvariants(t *testing.T) {
	for look, st := range looks(t) {
		f, _ := sampleFrame(t, st, i18n.English)
		for _, active := range []AreaID{"a", "c", "e"} {
			for width := 80; width >= 1; width-- {
				out, targets := f.Render(rowSpec(width, active, ZoneTabs))
				rows := plainRows(out)
				for _, r := range rows {
					if w := ansi.StringWidth(r); w != width {
						t.Fatalf("%s %s %d: row is %d cells: %q", look, active, width, w, r)
					}
				}
				shown := map[int]int{} // zone line (1 tab line, 2 sub-tab line) to the tabs shown
				hidden := map[int]int{}
				for _, tg := range targets {
					if tg.Zone != ZoneTabs && tg.Zone != ZoneSubtabs || tg.Rect.Y < 1 || tg.Rect.Y > 2 {
						continue
					}
					cells := []rune(rows[tg.Rect.Y])
					text := strings.Trim(strings.TrimSpace(string(cells[tg.Rect.X:min(tg.Rect.X+tg.Rect.Width, len(cells))])), "[]()")
					if tg.Item == ItemTabsMore {
						m := moreLeft.FindStringSubmatch(text)
						if m == nil {
							m = moreRght.FindStringSubmatch(text)
						}
						if m == nil {
							t.Errorf("%s %s %d: counter covers %q", look, active, width, text)
							continue
						}
						n, _ := strconv.Atoi(m[1])
						hidden[tg.Rect.Y] += n
						continue
					}
					shown[tg.Rect.Y]++
					if tg.Zone == ZoneTabs && width >= 14 && !tabWord.MatchString(text) {
						t.Errorf("%s %s %d: area tab without digit and name: %q", look, active, width, text)
					}
				}
				if width >= 14 && !strings.Contains(rows[1], "3 Settings") && active == "c" {
					t.Errorf("%s %s %d: the active tab is cut: %q", look, active, width, rows[1])
				}
				if width >= 12 && active == "c" && !strings.Contains(rows[2], "Advanced") {
					t.Errorf("%s %s %d: the active sub-tab is cut: %q", look, active, width, rows[2])
				}
				if hidden[1] != 0 && shown[1]+hidden[1] != 5 || hidden[1] == 0 && shown[1] != 5 && width >= 25 {
					t.Errorf("%s %s %d: %d shown and %d hidden: %q", look, active, width, shown[1], hidden[1], rows[1])
				}
				if active == "c" && width >= 22 && shown[2]+hidden[2] != 4 {
					t.Errorf("%s %s %d: %d sub-tabs shown and %d hidden: %q", look, active, width, shown[2], hidden[2], rows[2])
				}
			}
		}
	}
}

// A counter is a click target over its cells; the click opens the choice of its level through the same call
// as the clicks of the path line: the areas for the tab line, the tabs of the active area for the sub-tab line.
func TestTabCountersOpenTheChoiceOfTheirLevel(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	spec := rowSpec(28, "c", ZoneTabs)
	out, targets := f.Render(spec)
	rows := plainRows(out)
	m := NewMouseMap(targets, true)
	for _, c := range []struct {
		zone FocusZone
		row  int
		word string
		want string
	}{
		{ZoneTabs, 1, "<+1", "Overview"},
		{ZoneTabs, 1, "+2>", "Overview"},
		{ZoneSubtabs, 2, "+2>", "General"},
	} {
		x := strings.Index(rows[c.row], c.word)
		for dx := 0; dx < len(c.word); dx++ {
			res := m.Handle(click(x+dx, c.row))
			if !res.Handled || res.Item != ItemTabsMore || res.Zone != c.zone {
				t.Fatalf("click on %q: %+v", c.word, res)
			}
			p := samplePathNav(t, i18n.English)
			if !p.OpenClick(spec, res) || !p.Open() {
				t.Fatalf("click on %q opens nothing", c.word)
			}
			view, _ := p.View(looks(t)["noneascii"], 40, 8)
			if !strings.Contains(view, c.want) {
				t.Errorf("click on %q opens:\n%s", c.word, view)
			}
			if c.zone == ZoneSubtabs && strings.Contains(view, "Overview") {
				t.Errorf("the sub-tab counter opens the areas:\n%s", view)
			}
		}
	}
	// The same item in another zone is no counter of the frame.
	p := samplePathNav(t, i18n.English)
	if p.OpenClick(spec, MouseResult{Handled: true, Zone: ZoneRows, Item: ItemTabsMore}) {
		t.Error("a counter in another zone opened the overlay")
	}
	// A tab click is no counter: it carries no item.
	for _, tg := range targets {
		if tg.Zone == ZoneTabs && tg.Item == "" && tg.Area == "" {
			t.Errorf("target without area or item: %+v", tg)
		}
	}
}

// Every tab keeps its width, active or not, where the line does not shorten for the active tab alone: the
// line of the same stage has the same cells whichever tab is active.
func TestTabsKeepTheirWidthWhenActive(t *testing.T) {
	for look, st := range looks(t) {
		f, _ := sampleFrame(t, st, i18n.English)
		for _, width := range []int{80, 58} {
			widths := map[AreaID]int{}
			for _, active := range []AreaID{"a", "b", "c", "d", "e"} {
				_, targets := f.Render(rowSpec(width, active, ZoneTabs))
				total := 0
				for _, tg := range targets {
					if tg.Zone == ZoneTabs {
						total += tg.Rect.Width
					}
				}
				widths[active] = total
			}
			for a, w := range widths {
				if w != widths["a"] {
					t.Errorf("%s %d: %s active covers %d cells, a covers %d", look, width, a, w, widths["a"])
				}
			}
		}
	}
}

// The mark of the tab line and the sub-tab line tell the levels apart without colour: brackets for the tab
// line, parentheses for the sub-tab line, and the focus mark at the focused line only.
func TestTabLevelsDifferWithoutColour(t *testing.T) {
	for _, look := range []string{"noneascii", "mono"} {
		f, _ := sampleFrame(t, looks(t)[look], i18n.English)
		for _, focus := range []FocusZone{ZoneTabs, ZoneSubtabs, ZoneRows} {
			rows := plainRows(first(f.Render(rowSpec(80, "c", focus))))
			if !strings.Contains(rows[1], "[3 Settings]") || strings.ContainsAny(rows[2], "[]") || !strings.Contains(rows[2], "(Advanced)") {
				t.Errorf("%s %s: levels\n%s\n%s", look, focus, rows[1], rows[2])
			}
			if (focus == ZoneTabs) != strings.HasPrefix(rows[1], ">") || (focus == ZoneSubtabs) != strings.HasPrefix(rows[2], ">") {
				t.Errorf("%s %s: focus mark\n%s\n%s", look, focus, rows[1], rows[2])
			}
		}
	}
}

// With colour the active sub-tab is accent text, underlined, with no fill, and bold with the focus; the active
// tab of the tab line keeps its fill. The cells of a tab do not change with the focus.
func TestSubTabIsUnderlinedTextNotAFill(t *testing.T) {
	sgr := regexp.MustCompile("\x1b\\[([0-9;:]*)m")
	// paramsBefore are the attributes in force just before word on a raw line. The underline is drawn cell by
	// cell, so the first letter of a word stands alone.
	paramsBefore := func(raw, word string) map[string]bool {
		on := map[string]bool{}
		for _, m := range sgr.FindAllStringSubmatchIndex(raw[:strings.Index(raw, word)], -1) {
			for _, p := range strings.Split(raw[m[2]:m[3]], ";") {
				if p == "" || p == "0" {
					on = map[string]bool{}
					continue
				}
				on[p] = true
			}
		}
		return on
	}
	fill := func(on map[string]bool) bool {
		for p := range on {
			if p == "7" || p == "48" || len(p) == 2 && (p[0] == '4' && p[1] >= '0' && p[1] <= '7') {
				return true
			}
		}
		return false
	}
	f, _ := sampleFrame(t, looks(t)["dark"], i18n.English)
	var cells []string
	for _, focus := range []FocusZone{ZoneSubtabs, ZoneRows} {
		out, _ := f.Render(rowSpec(80, "c", focus))
		raw := strings.Split(out, "\n")
		sub := paramsBefore(raw[2], "A")
		if !sub["4"] || fill(sub) || sub["1"] != (focus == ZoneSubtabs) {
			t.Errorf("%s: active sub-tab attributes %v", focus, sub)
		}
		if tab := paramsBefore(raw[1], "3 Settings"); !fill(tab) {
			t.Errorf("%s: active tab without a fill: %v", focus, tab)
		}
		cells = append(cells, ansi.Strip(raw[2]))
	}
	if cells[0][2:] != cells[1][2:] {
		t.Errorf("the sub-tab line moves with the focus:\n%q\n%q", cells[0], cells[1])
	}
}

func TestShortFormsAreChecked(t *testing.T) {
	ok := rowAreas()
	if err := CheckAreas(ok); err != nil {
		t.Fatalf("CheckAreas: %v", err)
	}
	same := rowAreas()
	same[0].Short = same[0].Title
	same[2].Tabs[0].Short = same[2].Tabs[0].Title
	err := CheckAreas(same)
	if err == nil || !strings.Contains(err.Error(), `area "a": the short form is the title`) ||
		!strings.Contains(err.Error(), fmt.Sprintf("tab %q: the short form is the title", "t1")) {
		t.Errorf("CheckAreas: %v", err)
	}
}

func TestGoldenTabRows(t *testing.T) {
	for _, tt := range []struct {
		name, look string
		width      int
		focus      FocusZone
	}{
		{"frame.tabrows.short.noneascii.golden", "noneascii", 44, ZoneSubtabs},
		{"frame.tabrows.window.noneascii.golden", "noneascii", 26, ZoneSubtabs},
		{"frame.tabrows.window.mono.golden", "mono", 26, ZoneTabs},
		{"frame.tabrows.window.dark.golden", "dark", 26, ZoneSubtabs},
		{"frame.tabrows.window.unfocused.dark.golden", "dark", 26, ZoneRows},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f, _ := sampleFrame(t, looks(t)[tt.look], i18n.English)
			checkGolden(t, tt.name, first(f.Render(rowSpec(tt.width, "c", tt.focus)))+"\n")
		})
	}
}
