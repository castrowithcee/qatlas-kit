package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

const tipWidth, tipHeight = 40, 12

func tipSpec(t *testing.T) TooltipSpec {
	t.Helper()
	keys, err := NewKeymap(StandardActions(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	text, err := NewTranslator(i18n.English, nil, keys)
	if err != nil {
		t.Fatal(err)
	}
	return TooltipSpec{Keys: keys, Input: InputNavigation, Text: text, Width: tipWidth, Height: tipHeight}
}

// tipScreen is a screen of dots without colour.
func tipScreen() string {
	return strings.TrimSuffix(strings.Repeat(strings.Repeat(".", tipWidth)+"\n", tipHeight), "\n")
}

func tipMap(targets ...Target) *MouseMap { return NewMouseMap(targets, true, nil) }

// restAt moves the pointer and shows the tooltip once it is due.
func restAt(tip *Tooltip, m *MouseMap, x, y int) {
	tip.Update(m, tea.MouseMotionMsg{X: x, Y: y})
	tip.Update(m, TooltipTick{gen: tip.gen})
}

// tipText are the words of the tooltip over the screen of dots, empty for none.
func tipText(t *testing.T, tip *Tooltip, m *MouseMap, spec TooltipSpec) string {
	t.Helper()
	view := tip.Draw(hoverStyles(ProfileTrueColor), tipScreen(), m, spec)
	rows := strings.Split(ansi.Strip(view), "\n")
	if len(rows) != tipHeight {
		t.Fatalf("the screen has %d rows", len(rows))
	}
	var words []string
	for i, row := range rows {
		if w := ansi.StringWidth(row); w != tipWidth {
			t.Fatalf("row %d is %d cells wide", i, w)
		}
		words = append(words, strings.Fields(strings.Trim(row, ".│╭╮╰╯─"))...)
	}
	return strings.Join(words, " ")
}

func TestTooltipSaysWhatATargetDoes(t *testing.T) {
	spec := tipSpec(t)
	typing := spec
	typing.Input = InputText
	at := Rect{X: 2, Y: 1, Width: 6, Height: 1}
	for name, c := range map[string]struct {
		target Target
		spec   TooltipSpec
		want   string
	}{
		"button":              {Target{Rect: at, Action: ActionMenu}, spec, "Shows all areas and their pages to go to one. m"},
		"key that is no key":  {Target{Rect: at, Action: ActionMenu}, typing, "Shows all areas and their pages to go to one."},
		"button with an item": {Target{Rect: at, Action: ActionMenu, Item: "b0", tipFor: ActionMenu}, spec, "Shows all areas and their pages to go to one. m"},
		"row":                 {Target{Rect: at, Action: ActionMenu, Item: "row"}, spec, ""},
		"row cut short":       {Target{Rect: at, Action: ActionMenu, Item: "row", Tip: "The whole\x1b[31m name\nSecond"}, spec, "The whole\\x1b[31m name Second"},
		"close sign":          {Target{Rect: at, Action: ActionBack, tipText: TextTooltipClose}, spec, "Closes this window. esc"},
		"own text and key":    {Target{Rect: at, Tip: "Splits it.", TipKey: "?"}, spec, "Splits it. ?"},
		"key of two parts":    {Target{Rect: at, Tip: "Splits it.", TipKey: "ctrl+k d"}, spec, "Splits it. ctrl+k d"},
		"key with a control":  {Target{Rect: at, Tip: "Splits it.", TipKey: "a\x1b[31m\n"}, spec, "Splits it. a\\x1b[31m\\n"},
		"own key, own action": {Target{Rect: at, Action: ActionMenu, Tip: "Splits it.", TipKey: "d"}, spec, "Splits it. d"},
		"own text, no key":    {Target{Rect: at, Action: ActionMenu, Tip: "Splits it."}, spec, "Splits it."},
		"key alone":           {Target{Rect: at, TipKey: "d"}, spec, "d"},
		"key alone, control":  {Target{Rect: at, TipKey: "a\x1b[31m\n"}, spec, "a\\x1b[31m\\n"},
		"key alone, action":   {Target{Rect: at, Action: ActionMenu, TipKey: "d"}, spec, "d"},
		"no text, no key":     {Target{Rect: at}, spec, ""},
		"unknown action":      {Target{Rect: at, Action: "nobody"}, spec, ""},
		"zone":                {Target{Rect: at, Zone: ZoneRows}, spec, ""},
		"outside":             {Target{Rect: at, Zone: ZoneOutside, Action: ActionBack}, spec, ""},
		"explains itself":     {Target{Rect: at, Action: ActionMenu, noTip: true}, spec, ""},
	} {
		t.Run(name, func(t *testing.T) {
			var tip Tooltip
			m := tipMap(c.target)
			restAt(&tip, m, 3, 1)
			if got := tipText(t, &tip, m, c.spec); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestTooltipKeyStandsOutAtTheEnd(t *testing.T) {
	spec := tipSpec(t)
	for name, st := range map[string]Styles{"colour": hoverStyles(ProfileTrueColor), "no colour": hoverStyles(ProfileMono)} {
		for _, key := range []string{"b", "?", "ctrl+s", "ctrl+k d"} {
			target := Target{Tip: "Runs it now.", TipKey: key}
			want := st.Render(StyleFooterKey, key)
			if want == key {
				t.Fatalf("%s: the key does not stand out", name)
			}
			if got := target.tipLines(st, spec, 30, ""); len(got) != 1 || got[0] != "Runs it now.  "+want {
				t.Errorf("%s: %q", name, got)
			}
			if got := (Target{TipKey: key}).tipLines(st, spec, 30, key); len(got) != 1 || got[0] != want {
				t.Errorf("%s, key alone: %q", name, got)
			}
			if got := target.tipLines(st, spec, 12, ""); len(got) != 2 || got[1] != want {
				t.Errorf("%s, full line: %q", name, got)
			}
		}
	}
}

func TestTooltipRepeatsNothing(t *testing.T) {
	spec := tipSpec(t)
	const width = 20
	for name, c := range map[string]struct {
		shown, tip, key string
		want            bool
	}{
		"same":             {"Backups", "Backups", "", false},
		"case and stop":    {" ▤ Run now ", "run now.", "", false},
		"stop on screen":   {"Backups daily.", "Backups daily.", "", false},
		"blank line":       {"Backups", "Backups\n\ndaily", "", true},
		"with a number":    {"Backups 3", "Backups", "", false},
		"every line":       {"Backups daily", "Backups\ndaily", "", false},
		"one line more":    {"Backups", "Backups\ndaily", "", true},
		"cut short":        {"Backu…", "Backups", "", true},
		"cut after a word": {"Backups…", "Backups daily", "", true},
		"part of a word":   {"Backups", "Backup", "", true},
		"only an icon":     {" ▤ ", "Backups", "", true},
		"a key is new":     {"Backups", "Backups", "b", true},
	} {
		t.Run(name, func(t *testing.T) {
			var tip Tooltip
			m := tipMap(Target{Rect: Rect{X: 2, Width: width, Height: 1}, Tip: c.tip, TipKey: c.key})
			restAt(&tip, m, 3, 0)
			rows := strings.Split(tipScreen(), "\n")
			rows[0] = ".." + c.shown + strings.Repeat(" ", width-ansi.StringWidth(c.shown)) + rows[0][width+2:]
			screen := strings.Join(rows, "\n")
			if got := tip.Draw(hoverStyles(ProfileTrueColor), screen, m, spec) != screen; got != c.want {
				t.Errorf("shows a tooltip: %v", got)
			}
		})
	}
}

func TestTooltipWaitsThenFollowsAtOnce(t *testing.T) {
	spec := tipSpec(t)
	m := tipMap(Target{Rect: Rect{Width: 4, Height: 1}, Action: ActionMenu}, Target{Rect: Rect{X: 4, Width: 4, Height: 1}, Action: ActionHelp})
	tip := Tooltip{Delay: time.Millisecond}
	cmd, changed := tip.Update(m, tea.MouseMotionMsg{X: 1})
	if cmd == nil || changed || tipText(t, &tip, m, spec) != "" {
		t.Fatal("it does not wait")
	}
	if cmd2, changed := tip.Update(m, tea.MouseMotionMsg{X: 2}); cmd2 != nil || changed {
		t.Fatal("a motion inside the target acts")
	}
	if _, changed = tip.Update(m, cmd()); !changed || tipText(t, &tip, m, spec) == "" {
		t.Fatal("it does not show")
	}
	first := tipText(t, &tip, m, spec)
	if cmd, changed = tip.Update(m, tea.MouseMotionMsg{X: 5}); cmd == nil || !changed {
		t.Fatal("the next target waits")
	}
	if got := tipText(t, &tip, m, spec); got == "" || got == first {
		t.Fatalf("the next target shows %q", got)
	}
	if _, changed = tip.Update(m, tea.MouseMotionMsg{X: 20, Y: 9}); !changed || tipText(t, &tip, m, spec) != "" {
		t.Fatal("it stays without its target")
	}
	// A tick for a target the pointer left brings nothing.
	late := TooltipTick{gen: tip.gen - 1}
	if _, changed = tip.Update(m, late); changed {
		t.Fatal("a late tick acts")
	}
}

func TestTooltipEnds(t *testing.T) {
	spec := tipSpec(t)
	target := Target{Rect: Rect{Width: 4, Height: 1}, Action: ActionMenu}
	for name, msg := range map[string]func(*Tooltip) tea.Msg{
		"key":     func(*Tooltip) tea.Msg { return tea.KeyPressMsg{Code: 'x', Text: "x"} },
		"click":   func(*Tooltip) tea.Msg { return tea.MouseClickMsg{X: 1, Button: tea.MouseLeft} },
		"wheel":   func(*Tooltip) tea.Msg { return tea.MouseWheelMsg{X: 1, Button: tea.MouseWheelDown} },
		"drag":    func(*Tooltip) tea.Msg { return tea.MouseMotionMsg{X: 1, Button: tea.MouseLeft} },
		"paste":   func(*Tooltip) tea.Msg { return tea.PasteMsg{Content: "x"} },
		"size":    func(*Tooltip) tea.Msg { return tea.WindowSizeMsg{Width: 9, Height: 9} },
		"time":    func(tip *Tooltip) tea.Msg { return TooltipTick{tip.gen, true} },
		"batched": func(*Tooltip) tea.Msg { return InputBatch{tea.KeyPressMsg{Code: 'x', Text: "x"}} },
	} {
		t.Run(name, func(t *testing.T) {
			var tip Tooltip
			m := tipMap(target)
			restAt(&tip, m, 1, 0)
			if tipText(t, &tip, m, spec) == "" {
				t.Fatal("no tooltip")
			}
			if _, changed := tip.Update(m, msg(&tip)); !changed || tipText(t, &tip, m, spec) != "" {
				t.Fatal("it stays")
			}
			if cmd, _ := tip.Update(m, tea.MouseMotionMsg{X: 2}); cmd != nil {
				t.Fatal("a motion on the same target brings it back")
			}
		})
	}
	t.Run("target gone", func(t *testing.T) {
		var tip Tooltip
		restAt(&tip, tipMap(target), 1, 0)
		if tipText(t, &tip, tipMap(), spec) != "" {
			t.Fatal("it stays without its target")
		}
	})
	t.Run("switched off", func(t *testing.T) {
		var tip Tooltip
		m := tipMap(target)
		restAt(&tip, m, 1, 0)
		tip.Off = true
		if _, changed := tip.Update(m, tea.MouseMotionMsg{X: 2}); !changed || tipText(t, &tip, m, spec) != "" {
			t.Fatal("it stays")
		}
		if cmd, _ := tip.Update(m, tea.MouseMotionMsg{X: 20}); cmd != nil {
			t.Fatal("it waits while off")
		}
	})
	t.Run("mouse off", func(t *testing.T) {
		var tip Tooltip
		if cmd, _ := tip.Update(NewMouseMap([]Target{target}, false, nil), tea.MouseMotionMsg{X: 1}); cmd != nil {
			t.Fatal("it waits without a mouse")
		}
	})
}

// It stands beside its target and whole on the screen wherever the target is, and shows nothing without room.
func TestTooltipPlace(t *testing.T) {
	spec := tipSpec(t)
	overlaps := func(a, b Rect) bool {
		return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
	}
	for _, at := range []Rect{{0, 0, 4, 1}, {36, 0, 4, 1}, {0, 11, 4, 1}, {36, 11, 4, 1}, {0, 5, 40, 1}, {10, 5, 3, 2}} {
		for x := at.X; x < at.X+at.Width; x++ {
			var tip Tooltip
			m := tipMap(Target{Rect: at, Item: "row", Tip: "A name"})
			restAt(&tip, m, x, at.Y)
			tipText(t, &tip, m, spec)
			p := tip.place
			if p.Width == 0 || p.X < 0 || p.Y < 0 || p.X+p.Width > tipWidth || p.Y+p.Height > tipHeight || overlaps(p, at) {
				t.Fatalf("target %+v, pointer at %d: tooltip at %+v", at, x, p)
			}
		}
	}
	var tip Tooltip
	m := tipMap(Target{Rect: Rect{0, 1, 4, 10}, Item: "row", Tip: "A name"})
	restAt(&tip, m, 1, 5)
	if tipText(t, &tip, m, spec) != "" {
		t.Error("it covers a target that leaves no room")
	}
}

func TestTooltipCoversNoPicture(t *testing.T) {
	spec := tipSpec(t)
	var tip Tooltip
	m := tipMap(Target{Rect: Rect{Width: 4, Height: 1}, Item: "row", Tip: "A name"})
	pictures := []tea.Image{{X: 1, Y: 2, Width: 2, Height: 1}, {X: 30, Y: 9, Width: 2, Height: 1}}
	if len(tip.Pictures(pictures)) != 2 {
		t.Fatal("a picture goes without a tooltip")
	}
	restAt(&tip, m, 1, 0)
	tipText(t, &tip, m, spec)
	if got := tip.Pictures(pictures); len(got) != 1 || got[0].X != 30 {
		t.Fatalf("left: %+v", got)
	}
}

func TestListRowNamesTheValuesItCutsShort(t *testing.T) {
	st := hoverStyles(ProfileTrueColor)
	list, _ := newSampleList(t, st, i18n.English, nil)
	if err := list.SetItems(samplePlants()); err != nil {
		t.Fatal(err)
	}
	tips := func(width int) map[string]string {
		got := map[string]string{}
		_, targets := list.View(st, width, 10)
		for _, target := range targets {
			if target.Tip != "" {
				got[target.Item] = target.Tip
			}
		}
		return got
	}
	got := tips(50)
	if got["basil"] != "on the sill by the kitchen window" || got["fern"] != "" {
		t.Errorf("narrow: %q", got)
	}
	if got := tips(100); len(got) != 0 {
		t.Errorf("wide: %q", got)
	}
}
