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

// itemsSpec is statusBarSpec with two entries of the application, one at each side, and the messages apart.
func itemsSpec(width, height int) FrameSpec {
	spec := statusBarSpec(width, height)
	spec.StatusBar = DefaultStatusBar()
	spec.StatusBar.Left = append([]StatusItem{{Mark: StatusMark{Text: "main", IconName: "mark", Color: ElementBlue, Action: "branch"}}}, spec.StatusBar.Left...)
	spec.StatusBar.Right = []StatusItem{
		{Mark: StatusMark{Text: "terminals", Short: []string{"term"}, Value: "2", Width: 3, IconName: "mark", Rank: MarkBeforeNormal, Action: "terminals"}},
		{Part: StatusPartMessages}, {Part: StatusPartStates}, {Part: StatusPartUpdate},
	}
	return spec
}

// itemsFrame draws in look with an icon named "mark".
func itemsFrame(t *testing.T, look string) styledFrame {
	t.Helper()
	f, _ := sampleFrame(t, looks(t)[look].WithIcons(markIcons(t, IconChoice{NoPictures: true}, false)), i18n.English)
	return f
}

// bars are the rows of the status bar with "@" for every icon.
func (f styledFrame) bars(t *testing.T, spec FrameSpec) []string {
	t.Helper()
	room := f.Workspace(spec)
	rows := plainRows(first(f.Render(spec)))
	if len(rows) != spec.Height || strings.Contains(strings.Join(rows[:room.Y+1], ""), "locked") {
		t.Fatalf("%d rows, or a state above the bar:\n%s", len(rows), strings.Join(rows, "\n"))
	}
	below := rows[room.Y+room.Height:]
	if len(below) > 1 && strings.Trim(below[0], "─-") == "" {
		below = below[1:]
	}
	for i, row := range below {
		if w := ansi.StringWidth(row); w != spec.Width {
			t.Fatalf("row %q is %d cells, want %d", row, w, spec.Width)
		}
		below[i] = strings.Map(func(r rune) rune {
			if isIconPlaceholder(r) {
				return '@'
			}
			return r
		}, row)
	}
	return below
}

func TestStatusItemsStandWhereTheApplicationPutsThem(t *testing.T) {
	spec := itemsSpec(160, 24)
	spec.Usage = spec.Usage[:1]
	for look, want := range map[string][2]string{
		"mono":      {"@ main │ C  42%  │ 3/12 │ type to filter", "@ terminals   2  ⚠ 3 messages  ● store open  ● session locked  Update v1.5.0"},
		"noneascii": {"main | C  42%  | 3/12 | type to filter", "terminals   2  ! 3 messages  * store open  * session locked  Update v1.5.0"},
	} {
		got := itemsFrame(t, look).bars(t, spec)
		if len(got) != 1 || !strings.HasPrefix(got[0], want[0]+"  ") || !strings.HasSuffix(got[0], "  "+want[1]) {
			t.Errorf("%s:\n got %q\nwant %q", look, got, want)
		}
	}
	f := itemsFrame(t, "mono")
	spec.StatusBar = StatusBar{Left: []StatusItem{{Part: StatusPartStates}, {Part: StatusPartPosition}}, Right: []StatusItem{{Part: StatusPartUsage}}}
	want := "● store open  ● session locked  ⚠ 3 messages │ 3/12" + strings.Repeat(" ", 160-51-7) + "C  42% "
	if got := f.bars(t, spec); len(got) != 1 || got[0] != want {
		t.Errorf("moved:\n got %q\nwant %q", got, want)
	}
	if rows := plainRows(first(f.Render(spec))); strings.Contains(strings.Join(rows, "\n"), "v1.5.0") {
		t.Error("the note left out shows")
	}
}

// The default bar named by the application is the bar of a spec without one.
func TestStatusBarDefaultIsTheZeroValue(t *testing.T) {
	f := itemsFrame(t, "dark")
	for width := 16; width <= 160; width++ {
		spec := statusBarSpec(width, 24)
		want, wantTargets := f.Render(spec)
		spec.StatusBar = DefaultStatusBar()
		if got, targets := f.Render(spec); got != want || len(targets) != len(wantTargets) {
			t.Fatalf("%d:\n got %q\nwant %q", width, got, want)
		}
	}
}

// First every mark takes its shorter forms, an icon alone the last one, then the values, the texts, the position and the
// marks of the lowest rank leave, and only then a second row holds what must not leave.
func TestStatusItemsGiveWayInTheirOrder(t *testing.T) {
	f := itemsFrame(t, "mono")
	shown := map[string]func(string) bool{}
	for name, text := range map[string]string{"main": "main", "terminals": "terminals", "term": "@ term ", "store open": "store open", "open": "● open", "session": "session locked",
		"messages": "messages", "update": "Update", "swap": "S  97%", "network": "N ", "memory": "R   7%", "cpu": "C  42%", "text": "type to filter", "position": "3/12"} {
		shown[name] = func(row string) bool { return strings.Contains(row, text) }
	}
	shown["main icon"] = func(row string) bool { return strings.HasPrefix(row, "@") }
	gone := []string{}
	last, width := map[string]bool{"term": true}, 160
	for ; ; width-- {
		rows := f.bars(t, itemsSpec(width, 24))
		if len(rows) == 2 {
			break
		}
		now := []string{}
		for name, in := range shown {
			has := in(rows[0])
			if last[name] && !has && (name != "term" || !shown["terminals"](rows[0])) {
				now = append(now, name)
			}
			last[name] = has || name == "term" && last[name] && shown["terminals"](rows[0])
		}
		slices.Sort(now)
		gone = append(gone, now...)
		if !strings.Contains(rows[0], "locked") || !strings.Contains(rows[0], "⚠ 3") || !strings.Contains(rows[0], "v1.5.0") || strings.Count(rows[0], "@") < 1 {
			t.Fatalf("%d: an important entry is gone: %q", width, rows[0])
		}
	}
	want := []string{"main", "store open", "terminals", "term", "messages", "session", "update", "swap", "network", "memory", "cpu", "text", "position", "open", "main icon"}
	if !slices.Equal(gone, want) {
		t.Errorf("order\n got %q\nwant %q", gone, want)
	}
	// "@  ⚠ 3  ● locked  → v1.5.0" is what must not leave.
	if width != 25 {
		t.Errorf("the second row comes at %d columns", width)
	}
	for ; width >= 16; width-- {
		rows := f.bars(t, itemsSpec(width, 24))
		both := strings.Join(rows, "\n")
		if len(rows) != 2 || !strings.Contains(both, "@") || !strings.Contains(both, "⚠ 3") || !strings.Contains(both, "locked") || !strings.Contains(both, "v1.5.0") || strings.Contains(both, "…") {
			t.Errorf("%d columns: %q", width, rows)
		}
	}
}

// A state that needs a reaction keeps its word, also with an icon, and so does every mark of a kind; an entry whose icon
// does not show keeps its shortest text.
func TestStatusItemsBareIcons(t *testing.T) {
	mark := StatusMark{Text: "sync failed", Short: []string{"failed"}, IconName: "mark"}
	for _, tt := range []struct {
		look string
		room int
		kind StatusKind
		rank MarkRank
		want string
	}{
		{"mono", 7, "", MarkBeforeNormal, "@"}, {"mono", 8, "", MarkAlways, "@ failed"}, {"mono", 7, "", MarkAlways, "@ fail…"}, {"mono", 8, StatusFail, MarkBeforeNormal, "@ failed"},
		{"noneascii", 7, "", MarkBeforeNormal, "failed"}, {"noneascii", 8, StatusFail, MarkBeforeNormal, "* failed"},
	} {
		mark.Kind, mark.Rank = tt.kind, tt.rank
		spec := FrameSpec{Width: tt.room, Height: 24, StatusBar: StatusBar{Left: []StatusItem{{Mark: mark}}}}
		if got := itemsFrame(t, tt.look).bars(t, spec); len(got) != 1 || strings.TrimSpace(got[0]) != tt.want {
			t.Errorf("%s %d %q %d: %q, want %q", tt.look, tt.room, tt.kind, tt.rank, got, tt.want)
		}
	}
}

func TestStatusItemsColours(t *testing.T) {
	f := itemsFrame(t, "dark")
	want := f.styles.Element(ElementBlue).Render(quietIcon(f.styles.Icon("mark")) + " main")
	view := first(f.Render(itemsSpec(160, 24)))
	if row := view[strings.LastIndex(view, "\n")+1:]; !strings.HasPrefix(row, want) {
		t.Errorf("row %q does not begin with %q", row, want)
	}
}

// The second row stands only while the workspace keeps its rows; a further row of the action bar gives way before it.
func TestStatusBarSecondRowLeavesTheWorkspace(t *testing.T) {
	f := itemsFrame(t, "mono")
	for height := 8; height <= 30; height++ {
		spec := itemsSpec(22, height)
		room := f.Workspace(spec)
		_, targets := f.Render(spec)
		rows := 0
		for _, tg := range targets {
			if tg.Action == ActionUpdate || tg.Action == "lock" || tg.Action == ActionInbox || tg.Action == "terminals" {
				if rows == 0 || tg.Rect.Y < height-rows {
					rows = height - tg.Rect.Y
				}
			}
		}
		run := &frameRun{styles: f.styles, text: f.text, keys: f.keys}
		base := run.baseRows(spec)
		want := 1
		switch {
		case height-base-1 < UsageMinWorkspace:
			want = height // in the header
		case height-base-2 >= FooterMinWorkspace:
			want = 2
		}
		if rows != want {
			t.Errorf("%d rows: the bar takes %d, want %d", height, rows, want)
		}
		if want == 2 && room.Height < FooterMinWorkspace {
			t.Errorf("%d rows: workspace of %d", height, room.Height)
		}
		if bar := run.barHeight(spec); bar > 1 && want != 2 {
			t.Errorf("%d rows: %d rows of the action bar beside a short status bar", height, bar)
		}
	}
}

// No number changes the height at any width.
func TestStatusBarNumbersKeepTheHeight(t *testing.T) {
	for _, look := range []string{"dark", "mono", "noneascii"} {
		f := itemsFrame(t, look)
		for width := 12; width <= 130; width++ {
			var want Rect
			for i, n := range []int{1, 9, 10, InboxLimit} {
				spec := itemsSpec(width, 24)
				spec.StatusBar.Right[0].Mark.Value = fmt.Sprint(n * n)
				spec.StatusBar.Right[0].Mark.IconName = ""
				spec.Position = fmt.Sprint(n, "/1000")
				spec.Usage[0].Text = fmt.Sprint(n, "%")
				inbox := &Inbox{}
				for id := range n {
					inbox.Put(InboxEntry{ID: fmt.Sprint(id), Kind: MessageWarning, Title: "x"})
				}
				spec.Status[2], _ = inbox.Mark(f.text)
				room := f.Workspace(spec)
				if i == 0 {
					want = room
				} else if room != want {
					t.Errorf("%s %d: %d changes the workspace from %+v to %+v", look, width, n, want, room)
				}
				f.bars(t, spec)
			}
		}
	}
}

func TestStatusItemValueKeepsItsCells(t *testing.T) {
	f := itemsFrame(t, "noneascii")
	for value, want := range map[string]string{"": "terminals    ", "2": "terminals   2", "420": "terminals 420", "4200": "terminals 42~"} {
		spec := itemsSpec(160, 24)
		spec.StatusBar.Right[0].Mark.Value = value
		if row := f.bars(t, spec)[0]; !strings.Contains(row, "  "+want+"  ! 3") {
			t.Errorf("%q: %q", value, row)
		}
	}
}

// Every entry takes the click, the highlight and the tooltip over its own cells, in both rows.
func TestStatusItemsTakeThePointerInBothRows(t *testing.T) {
	f := itemsFrame(t, "mono")
	spec := itemsSpec(22, 24)
	spec.StatusBar.Right[0].Mark.Text = "main terminals"
	spec.StatusBar.Right = append(spec.StatusBar.Right, StatusItem{Mark: StatusMark{Text: "ok", Tip: "nothing to do", Rank: MarkAlways}})
	view, targets := f.Render(spec)
	rows := plainRows(view)
	m := NewMouseMap(targets, true, nil)
	seen := map[int]bool{}
	for action, text := range map[ActionID]string{"terminals": "", ActionInbox: "⚠ 3", "lock": "● locked", ActionUpdate: "→ v1.5.0"} {
		r := findTarget(t, targets, func(tg Target) bool { return tg.Action == action }).Rect
		seen[r.Y] = true
		if on := ansi.Cut(rows[r.Y], r.X, r.X+r.Width); text != "" && on != text || r.Y < 22 {
			t.Errorf("%s lies at %+v on %q", action, r, on)
		}
		if got := m.Handle(tea.MouseClickMsg{X: r.X, Y: r.Y, Button: tea.MouseLeft}); got.Action != action {
			t.Errorf("a click on %s runs %q", action, got.Action)
		}
		var hover Hover
		hover.Move(m, tea.MouseMotionMsg{X: r.X, Y: r.Y})
		if drawn := hover.Draw(f.styles, view, m); drawn == view || hover.drawn.rect != r {
			t.Errorf("no highlight on %s", action)
		}
	}
	if !seen[22] || !seen[23] {
		t.Errorf("entries in rows %v", seen)
	}
	tip := func(match func(Target) bool) string {
		var tip Tooltip
		r := findTarget(t, targets, match).Rect
		screen, place := cardOn(&tip, f, spec, r)
		if place.Width == 0 || place.Y+place.Height > r.Y {
			t.Fatalf("tooltip at %+v for %+v", place, r)
		}
		return strings.Join(screen[place.Y:place.Y+place.Height], "\n")
	}
	if got := tip(func(tg Target) bool { return tg.Action == "terminals" }); !strings.Contains(got, "main terminals 2") {
		t.Errorf("the icon alone is not named as written:\n%s", got)
	}
	if got := tip(func(tg Target) bool { return tg.Tip != "" }); !strings.Contains(got, "nothing to do") {
		t.Errorf("no tooltip without an action:\n%s", got)
	}
	spec.Toast, spec.Now = Toast{Text: "Copied", Shown: toastStart}, toastStart
	_, targets = f.Render(spec)
	if at, ok := toastTarget(targets); !ok || at.Y+at.Height > 21 {
		t.Errorf("toast at %+v", at)
	}
}

// The card of the usage values stands over both rows, at one place for the values of either.
func TestUsageCardOverTwoRows(t *testing.T) {
	f := itemsFrame(t, "mono")
	for _, right := range []bool{false, true} {
		spec := itemsSpec(40, 24)
		usage, wide := StatusItem{Part: StatusPartUsage}, StatusItem{Mark: StatusMark{Text: strings.Repeat("w", 20), Rank: MarkAlways}}
		spec.StatusBar = StatusBar{Left: []StatusItem{wide, usage, wide}}
		if right {
			spec.StatusBar = StatusBar{Left: []StatusItem{wide}, Right: []StatusItem{usage, wide}}
		}
		_, targets := f.Render(spec)
		var tip Tooltip
		var want Rect
		seen := map[int]bool{}
		for i, at := range valueCells(targets) {
			_, place := cardOn(&tip, f, spec, at)
			if i == 0 {
				want = place
			}
			seen[at.Y] = true
			if place != want || place.Y+place.Height != 22 || (place.X == 0) == right {
				t.Errorf("right %v: value at %+v has its card at %+v, first %+v", right, at, place, want)
			}
		}
		if len(seen) != 2 {
			t.Errorf("right %v: values in rows %v", right, seen)
		}
	}
}

// In the header, with StatusTop and where the bar gives way, the entries of the application stand among the states, and a
// part left out stands nowhere.
func TestStatusItemsInTheHeader(t *testing.T) {
	f := itemsFrame(t, "mono")
	for _, height := range []int{9, 24} {
		spec := itemsSpec(200, height)
		spec.StatusTop = height == 24
		row := plainRows(first(f.Render(spec)))[0]
		for _, text := range []string{"main  ", "terminals   2  ⚠ 3 messages  ● store open  ● session locked", "→ v1.5.0"} {
			if !strings.Contains(row, text) {
				t.Errorf("%d rows: no %q in %q", height, text, row)
			}
		}
		spec.StatusBar = StatusBar{Left: spec.StatusBar.Left[:1]}
		view := strings.Join(plainRows(first(f.Render(spec))), "\n")
		for _, text := range []string{"locked", "v1.5.0", "3/12", "42%", "type to filter"} {
			if strings.Contains(view, text) {
				t.Errorf("%d rows: %q is left out but shows:\n%s", height, text, view)
			}
		}
	}
}

func TestStatusItemsEscapeTheirTexts(t *testing.T) {
	f := itemsFrame(t, "noneascii")
	for _, width := range []int{8, 160} {
		spec := itemsSpec(width, 24)
		mark := &spec.StatusBar.Right[0].Mark
		mark.Text, mark.Short, mark.Value, mark.Tip, mark.Rank = "\x1b[2J", []string{"\x07"}, "\r", "\x1b[2J", MarkAlways
		spec.Usage, spec.Position = nil, "3\r"
		if view := first(f.Render(spec)); strings.ContainsAny(view, "\x1b\x07\r") || !isASCII(strings.ReplaceAll(view, "\n", "")) {
			t.Errorf("%d: %q", width, view)
		}
	}
}

func TestCheckFrameReportsStatusItems(t *testing.T) {
	good := itemsSpec(80, 24)
	if err := CheckFrame(good); err != nil {
		t.Errorf("a valid bar: %v", err)
	}
	own := func(change func(*StatusMark)) StatusItem {
		m := StatusMark{Text: "own"}
		change(&m)
		return StatusItem{Mark: m}
	}
	for want, item := range map[string]StatusItem{
		"unknown part":   {Part: statusPartCount},
		"no text":        {Mark: StatusMark{IconName: "mark"}},
		"names part":     {Part: StatusPartUsage, Mark: StatusMark{Text: "own"}},
		"two places":     {Part: StatusPartStates},
		"unknown rank":   own(func(m *StatusMark) { m.Rank = MarkAlways + 1 }),
		"unknown colour": own(func(m *StatusMark) { m.Color = elementCount }),
		"beside the one": own(func(m *StatusMark) { m.Color, m.Kind = ElementBlue, StatusFail }),
		"negative width": own(func(m *StatusMark) { m.Width = -1 }),
	} {
		spec := itemsSpec(80, 24)
		spec.StatusBar.Left = append(spec.StatusBar.Left, item)
		if err := CheckFrame(spec); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
		f := itemsFrame(t, "mono")
		for _, width := range []int{10, 24, 80} {
			spec.Width = width
			f.bars(t, spec) // a wrong entry is drawn within the frame all the same
		}
	}
	good.Status[0].Width = -1
	if err := CheckFrame(good); err == nil {
		t.Error("a wrong mark of Status passes")
	}
}
