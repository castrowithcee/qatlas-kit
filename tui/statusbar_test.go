package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func statusBarSpec(width, height int) FrameSpec {
	spec := sampleSpec(width, height)
	spec.UsageAction = "usage"
	spec.Usage = []UsageValue{
		{ID: "cpu", Label: "CPU", Short: "C", Text: "42%", Rank: 6},
		{ID: "memory", Label: "RAM", Short: "R", Text: "7%", Rank: 5},
		{ID: "swap", Label: "Swap", Short: "S", Text: "97%", Rank: 1, Level: UsageFail},
		{ID: "network", Label: "Net", Short: "N", Text: "↓1.2M ↑80K", Width: 11, Rank: 4},
	}
	spec.Version = HeaderVersion{Running: "v1.4.0", Newer: "v1.5.0", Action: ActionUpdate}
	spec.Status = []StatusMark{
		{Kind: StatusOK, Text: "store open", Short: []string{"open"}, Action: "store"},
		{Kind: StatusFail, Text: "session locked", Short: []string{"locked"}, Rank: MarkAlways, Action: "lock"},
		{Kind: StatusWarn, Text: "3 messages", Short: []string{"3"}, Glyph: GlyphWarning, Rank: MarkAlways, Action: ActionInbox},
	}
	spec.Footer = append(spec.Footer, Hint{Label: "ex.type"})
	return spec
}

func (f styledFrame) bar(spec FrameSpec) string {
	rows := plainRows(first(f.Render(spec)))
	return rows[len(rows)-1]
}

// The bar holds the values with their short labels, the position and the text at the left, the states and the note at
// the right end; the header keeps the name and the running version.
func TestStatusBarHoldsWhatTheHeaderLeaves(t *testing.T) {
	for look, sep := range map[string]string{"mono": "│", "noneascii": "|"} {
		f, _ := sampleFrame(t, looks(t)[look], i18n.English)
		spec := statusBarSpec(160, 24)
		spec.Usage[3].Text = "v1.2M ^80K"
		g := f.styles.Glyph
		left := "C  42%   R   7%   S  97%" + g(GlyphFail) + "  N  v1.2M ^80K  " + sep + " 3/12 " + sep + " type to filter"
		right := g(GlyphStatus) + " store open  " + g(GlyphStatus) + " session locked  " + g(GlyphWarning) + " 3 messages  Update v1.5.0"
		rows := plainRows(first(f.Render(spec)))
		if want := left + strings.Repeat(" ", 160-ansi.StringWidth(left+right)) + right; rows[23] != want {
			t.Errorf("%s: bar\n got %q\nwant %q", look, rows[23], want)
		}
		if got := strings.TrimRight(rows[0], " "); got != "example  v1.4.0" {
			t.Errorf("%s: header %q", look, got)
		}
		if strings.Contains(rows[1], "CPU") || strings.Trim(rows[22], "-─") != "" || rows[22] == "" {
			t.Errorf("%s: rows below the header and above the bar: %q / %q", look, rows[1], rows[22])
		}
	}
}

// What gives way as the width shrinks, and that nothing comes back at a smaller one.
func TestStatusBarGivesWayInItsOrder(t *testing.T) {
	for _, look := range []string{"dark", "mono", "noneascii"} {
		f, _ := sampleFrame(t, looks(t)[look], i18n.English)
		marks := map[string]string{"swap": "S  97%", "network": "N ", "memory": "R   7%", "store open": "store open", "session locked": "session locked",
			"messages": "3 messages", "cpu": "C  42%", "text": "type to filter", "position": "3/12", "update": "Update", "open": "open"}
		seen, gone := map[string]bool{}, []string{}
		for width := 160; width >= 22; width-- {
			line := f.bar(statusBarSpec(width, 24))
			now := []string{}
			for name, text := range marks {
				switch has := strings.Contains(line, text); {
				case width == 160 && !has:
					t.Fatalf("%s: no %s in %q", look, name, line)
				case width == 160:
				case has && seen[name]:
					t.Fatalf("%s: %s comes back at %d: %q", look, name, width, line)
				case !has && !seen[name]:
					seen[name], now = true, append(now, name)
				}
			}
			slices.Sort(now)
			gone = append(gone, now...)
			if !strings.Contains(line, "locked") || !strings.Contains(line, f.styles.Glyph(GlyphWarning)+" 3") || !strings.Contains(line, " v1.5.0") {
				if width >= 24 {
					t.Fatalf("%s %d: a state, the messages or the note is gone: %q", look, width, line)
				}
			}
		}
		want := []string{"swap", "network", "memory", "store open", "messages", "session locked", "cpu", "text", "position", "update", "open"}
		if !slices.Equal(gone, want) {
			t.Errorf("%s: order\n got %q\nwant %q", look, gone, want)
		}
	}
}

// At 45 columns the position stands beside the states, and on a page without one the most important value.
func TestStatusBarAt45Columns(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
	spec := statusBarSpec(45, 24)
	if got, want := f.bar(spec), "3/12     ● open  ● locked  ⚠ 3  Update v1.5.0"; got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	spec.Position, spec.Footer = "", nil
	if got, want := f.bar(spec), "C  42%   ● open  ● locked  ⚠ 3  Update v1.5.0"; got != want {
		t.Errorf("without a position: got %q\nwant %q", got, want)
	}
}

// No number moves anything, from one digit to three.
func TestStatusBarValuesKeepTheirPlace(t *testing.T) {
	for _, look := range []string{"dark", "mono", "noneascii"} {
		f, _ := sampleFrame(t, looks(t)[look], i18n.English)
		for _, width := range []int{45, 80, 160} {
			var want []Target
			for i, value := range []UsageValue{{Text: "9%"}, {Text: "85%", Level: UsageWarn}, {Text: "100%", Level: UsageFail}} {
				spec := statusBarSpec(width, 24)
				for j := range 3 {
					spec.Usage[j].Text, spec.Usage[j].Level = value.Text, value.Level
				}
				_, targets := f.Render(spec)
				targets = slices.DeleteFunc(targets, func(t Target) bool { return t.Rect.Y != 23 })
				for j := range targets {
					targets[j].Tip = ""
				}
				if i == 0 {
					want = targets
				} else if fmt.Sprint(targets) != fmt.Sprint(want) {
					t.Errorf("%s %d: %s moves the bar:\n%+v\n%+v", look, width, value.Text, targets, want)
				}
			}
		}
	}
}

// From two rows on, in every form of the navigation and every look the frame keeps its size, there is one line below at
// most, the states that always stand, the messages and the note show, and each target lies on what it names.
func TestStatusBarStatesShowAndTakeClicksAtEverySize(t *testing.T) {
	for look, st := range looks(t) {
		t.Run(look, func(t *testing.T) {
			t.Parallel()
			f, _ := sampleFrame(t, st, i18n.English)
			for name, nav := range navForms {
				for _, width := range []int{24, 30, 45, 80, 160} {
					for height := 2; height <= 24; height++ {
						spec := statusBarSpec(width, height)
						spec.Nav = nav
						at := fmt.Sprintf("%s %dx%d", name, width, height)
						view, targets := f.Render(spec)
						rows := plainRows(view)
						if len(rows) != height {
							t.Fatalf("%s: %d rows", at, len(rows))
						}
						for i, row := range rows {
							if w := ansi.StringWidth(row); w != width {
								t.Fatalf("%s: row %d is %d cells", at, i, w)
							}
						}
						low := height-(&frameRun{styles: st, text: f.text, keys: f.keys}).baseRows(spec)-1 < UsageMinWorkspace
						row := height - 1
						if low {
							row = 0
						}
						mouse := NewMouseMap(targets, true, nil)
						for action, text := range map[ActionID]string{"lock": "locked", ActionInbox: " 3", ActionUpdate: "v1.5.0"} {
							var found []Target
							for _, tg := range targets {
								if tg.Action == action && tg.Rect.Y == row {
									found = append(found, tg)
								}
							}
							if len(found) != 1 {
								t.Fatalf("%s: %d targets for %s in\n%s", at, len(found), action, strings.Join(rows, "\n"))
							}
							r := found[0].Rect
							if on := ansi.Cut(rows[row], r.X, r.X+r.Width); !strings.Contains(on, text) || strings.TrimSpace(on) != on {
								t.Errorf("%s: %s lies on %q", at, action, on)
							}
							for x := r.X; x < r.X+r.Width; x++ {
								if got := mouse.Handle(tea.MouseClickMsg{X: x, Y: row, Button: tea.MouseLeft}).Action; got != action {
									t.Errorf("%s: a click at %d runs %q, want %s", at, x, got, action)
								}
							}
						}
						room := f.Workspace(spec)
						if low != (room.Y+room.Height == height) && room.Height > 0 {
							t.Errorf("%s: low %v, workspace %+v", at, low, room)
						}
						if !low && room.Height < UsageMinWorkspace {
							t.Errorf("%s: the bar leaves %d rows", at, room.Height)
						}
					}
				}
			}
		})
	}
}

// Where the bar gives way for the workspace, the header holds the states as with StatusTop.
func TestStatusBarGoesBackToTheHeader(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
	spec := statusBarSpec(160, 10) // five rows above the workspace
	if rows := plainRows(first(f.Render(spec))); !strings.HasPrefix(rows[0], "example  Update v1.4.0 → v1.5.0") || !strings.HasSuffix(rows[0], "⚠ 3 messages") || strings.Contains(rows[9], "3/12") {
		t.Errorf("10 rows: %q / %q", rows[0], rows[9])
	}
	if got := f.Workspace(spec).Height; got != UsageMinWorkspace {
		t.Errorf("workspace of %d rows", got)
	}
	spec.Height = 11
	if rows := plainRows(first(f.Render(spec))); strings.Contains(rows[0], "messages") || !strings.HasSuffix(rows[10], "Update v1.5.0") {
		t.Errorf("11 rows: %q / %q", rows[0], rows[10])
	}
}

// A state that only informs leaves the name of the product alone where the bar gave way.
func TestStatusBarLowHeaderKeepsTheNameWithoutNeed(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
	spec := statusBarSpec(12, 6)
	spec.Status, spec.Version.Newer = spec.Status[:1], ""
	if got := plainRows(first(f.Render(spec)))[0]; !strings.HasPrefix(got, "example") {
		t.Errorf("header %q", got)
	}
}

// Every usage value takes a click over its cells and says its full name; without an action it only says it.
func TestStatusBarUsageTargetsAndTooltips(t *testing.T) {
	for _, look := range []string{"dark", "mono", "noneascii"} {
		f, _ := sampleFrame(t, looks(t)[look], i18n.English)
		for _, action := range []ActionID{"usage", ""} {
			spec := statusBarSpec(160, 24)
			spec.UsageAction = action
			view, targets := f.Render(spec)
			row := plainRows(view)[23]
			m := NewMouseMap(targets, true, nil)
			for id, want := range map[string][2]string{"cpu": {"C  42%", "CPU 42%"}, "swap": {"S  97%", "Swap 97%"}} {
				x := ansi.StringWidth(row[:strings.Index(row, want[0])])
				if got := m.Hit(x, 23); got.Action != action || action != "" && got.Item != id || action == "" && got.Handled {
					t.Errorf("%s %q: click on %s: %+v", look, action, id, got)
				}
				var tip Tooltip
				restAt(&tip, m, x, 23)
				shown := tip.Draw(f.styles, view, m, TooltipSpec{Keys: f.keys, Input: InputNavigation, Text: f.text, Width: 160, Height: 24})
				rows := plainRows(shown)
				if !strings.Contains(rows[21], want[1]) || rows[23] != row {
					t.Errorf("%s %q: tooltip of %s:\n%s", look, action, id, strings.Join(rows[19:], "\n"))
				}
			}
			if action == "" { // the next value shows its own
				var tip Tooltip
				restAt(&tip, m, 0, 23)
				tip.Update(m, tea.MouseMotionMsg{X: 10, Y: 23})
				if rows := plainRows(tip.Draw(f.styles, view, m, TooltipSpec{Text: f.text, Width: 160, Height: 24})); !strings.Contains(rows[21], "RAM 7%") {
					t.Errorf("%s: tooltip beside: %q", look, rows[21])
				}
			}
		}
	}
}

// The bar takes nothing from the action bar, which holds every hint with an action, and is no line beside a footer.
func TestStatusBarReplacesTheFooterAlone(t *testing.T) {
	for _, width := range []int{45, 80, 160} {
		f := barFrame(t, looks(t)["mono"], i18n.English)
		spec := statusBarSpec(width, 24)
		plain := spec
		plain.StatusTop, plain.Usage = true, nil
		if got, want := barRow(f, spec), barRow(f, plain); got != want {
			t.Errorf("%d: action bar\n got %q\nwant %q", width, got, want)
		}
		rows := plainRows(first(f.Render(spec)))
		if text := strings.Join(rows[f.Workspace(spec).Y:23], "\n"); strings.Contains(text, "3/12") || strings.Contains(text, "type to") {
			t.Errorf("%d: a footer beside the bar:\n%s", width, text)
		}
	}
}

// A spec that says nothing about the place has its states in a bar in the last row; StatusTop puts them into the header.
func TestStatusBarIsTheDefaultAndStatusTopTheHeader(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
	spec := FrameSpec{Width: 45, Height: 24, Product: "example", Status: []StatusMark{{Kind: StatusFail, Text: "locked"}}}
	rows := plainRows(first(f.Render(spec)))
	if strings.Contains(rows[0], "locked") || !strings.HasSuffix(rows[23], "locked") {
		t.Errorf("default: %q / %q", rows[0], rows[23])
	}
	spec.StatusTop = true
	rows = plainRows(first(f.Render(spec)))
	if !strings.HasSuffix(rows[0], "locked") || strings.Contains(rows[23], "locked") {
		t.Errorf("StatusTop: %q / %q", rows[0], rows[23])
	}
}

// With nothing to show there is no bar and no row for it, also no rule above it.
func TestStatusBarTakesNoRowWithNothingToShow(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
	spec := FrameSpec{Width: 45, Height: 24, Product: "example", Version: HeaderVersion{Running: "v1.4.0"}}
	if got, want := f.Workspace(spec), (Rect{Y: 3, Width: 45, Height: 21}); got != want {
		t.Errorf("workspace %+v, want %+v", got, want)
	}
	spec.Position = "3/12"
	if got := f.Workspace(spec).Height; got != 19 {
		t.Errorf("workspace of %d rows with a position", got)
	}
}

// The bar runs below the sidebar over the full width, and the strip has the place in the header.
func TestStatusBarBelowTheSidebar(t *testing.T) {
	for _, width := range []int{45, 160} {
		s := newSidebarScreen(t, "mono", width, 24)
		base := statusBarSpec(width, 24)
		s.spec.StatusTop, s.spec.Usage, s.spec.UsageAction, s.spec.Status, s.spec.Version = false, base.Usage, base.UsageAction, base.Status, base.Version
		s.draw()
		rows := s.rows()
		if !strings.HasPrefix(rows[23], map[int]string{45: "3/12", 160: "C  42%"}[width]) || !strings.HasSuffix(rows[23], "Update v1.5.0") || !strings.Contains(rows[22], "┴") {
			t.Errorf("%d: %q / %q", width, rows[22], rows[23])
		}
		if want := "example  v1.4.0"; !strings.HasPrefix(rows[0], want) || strings.Contains(rows[0], "locked") || width == 45 && strings.TrimSpace(rows[0]) == want {
			t.Errorf("%d: header %q", width, rows[0])
		}
		if r := findTarget(t, s.targets, func(t Target) bool { return t.Action == ActionInbox }).Rect; r.Y != 23 || !strings.HasPrefix(rowFrom(rows[23], r.X), "⚠ 3") {
			t.Errorf("%d: messages at %+v", width, r)
		}
		for _, tg := range s.targets {
			if tg.Zone == ZoneSidebar && tg.Rect.Y+tg.Rect.Height > 22 {
				t.Errorf("%d: the sidebar reaches into the bar: %+v", width, tg)
			}
		}
	}
}

func TestStatusBarStaysBelowAToastAndAWindow(t *testing.T) {
	for _, width := range []int{45, 80, 160} {
		f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
		spec := statusBarSpec(width, 24)
		want := f.bar(spec)
		spec.Toast, spec.Now = Toast{Text: "Copied", Shown: toastStart}, toastStart
		view, targets := f.Render(spec)
		if at, ok := toastTarget(targets); !ok || at.Y+at.Height != 22 || plainRows(view)[23] != want {
			t.Errorf("%d: toast at %+v over %q", width, at, plainRows(view)[23])
		}
	}
	a := newWindowApp(t, 40, 12)
	a.spec.StatusTop, a.spec.Status = false, statusBarSpec(40, 12).Status
	a.stack.Open(a.newForm(nil), a.answer("form"))
	a.draw()
	if rows := plainRows(a.view); !strings.Contains(rows[len(rows)-1], "locked") {
		t.Errorf("below a window:\n%s", strings.Join(rows, "\n"))
	}
}

func TestStatusBarEscapesItsTexts(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	spec := statusBarSpec(160, 24)
	spec.Position, spec.Version.Newer, spec.Status[0].Text, spec.Usage[0].Short = "\x1b[2J", "v2\r", "\x07", "\x1b"
	spec.Usage[3].Text = "v1.2M ^80K"
	if view := first(f.Render(spec)); strings.ContainsAny(view, "\x1b\x07\r") || !isASCII(strings.ReplaceAll(view, "\n", "")) {
		t.Errorf("control characters or no ASCII: %q", view)
	}
}

func TestGoldenStatusBar(t *testing.T) {
	for _, tt := range []struct {
		name, look    string
		width, height int
	}{
		{"frame.statusbar.golden", "mono", 160, 14},
		{"frame.statusbar.dark.golden", "dark", 80, 14},
		{"frame.statusbar.narrow.golden", "mono", 45, 14},
		{"frame.statusbar.noneascii.golden", "noneascii", 80, 14},
		{"frame.statusbar.low.golden", "mono", 45, 9},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f, _ := sampleFrame(t, looks(t)[tt.look], i18n.English)
			spec := statusBarSpec(tt.width, tt.height)
			if f.styles.charset == CharsetASCII {
				spec.Usage[3].Text = "v1.2M ^80K"
			}
			checkGolden(t, tt.name, first(f.Render(spec))+"\n")
		})
	}
}

// Marks alone that fill the line exactly are not cut: no gap counts where nothing stands at the left.
func TestStatusBarFitsMarksOfFullWidth(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
	spec := FrameSpec{Width: 45, Height: 24, Status: []StatusMark{
		{Text: strings.Repeat("a", 20), Rank: MarkAlways}, {Text: strings.Repeat("b", 19), Rank: MarkAlways}}}
	spec.Status[0].NoGlyph, spec.Status[1].NoGlyph = true, true
	if line := f.bar(spec); !strings.HasSuffix(line, strings.Repeat("b", 19)) {
		t.Errorf("bar %q", line)
	}
}
