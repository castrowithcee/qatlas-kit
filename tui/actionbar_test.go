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

// barFrame is a frame whose key table has both ways to the action overview and both to the help.
func barFrame(t *testing.T, st Styles, lang i18n.Lang) styledFrame {
	t.Helper()
	actions := append(sampleActions(), overviewWays()...)
	for _, a := range StandardActions() {
		if a.ID == ActionHelpF9 {
			actions = append(actions, a)
		}
	}
	k, err := NewKeymap(actions, st.Charset())
	if err != nil {
		t.Fatal(err)
	}
	return styledFrame{NewFrame(k, newTranslator(t, lang, frameCatalogs(), k)), st}
}

func barSpec(width int) FrameSpec {
	spec := sampleSpec(width, 12)
	spec.Bar = []BarAction{
		{Action: "save", Label: "ex.save"},
		{Action: "new", Label: "ex.new"},
		{Action: "remove", Label: "ex.remove"},
	}
	return spec
}

func barRow(f styledFrame, spec FrameSpec) string {
	rows := plainRows(first(f.Render(spec)))
	return rows[f.Workspace(spec).Y-1]
}

// barOf is the bar with left and right at the ends of width cells.
func barOf(left, right string, width int) string {
	return left + strings.Repeat(" ", width-len(left)-len(right)) + right
}

// pageOverview is the overview an application opens over the page of spec without naming a row of it.
func pageOverview(t *testing.T, f styledFrame, spec FrameSpec) *ActionOverview {
	t.Helper()
	overview := ActionOverviewKeys{Up: "up", Down: "down", PageUp: "pageup", PageDown: "pagedown", First: "first", Last: "last",
		Enter: "enter", Search: "search", Back: "back", Overview: ActionActions}
	stack, err := NewWindowStack(WindowStackSpec{ForceQuit: "forcequit", OnForceQuit: func() tea.Cmd { return nil }, Back: "back"}, f.keys, f.text)
	if err != nil {
		t.Fatal(err)
	}
	stack.Draw(f.styles, f.Frame, spec)
	o, err := NewActionOverview(ActionOverviewSpec{Keys: overview}, f.keys, f.text)
	if err != nil {
		t.Fatal(err)
	}
	stack.Open(o, nil)
	return o
}

// A page that fills Footer alone has its actions at the top, the most important one first, with the action overview and
// the help at the right end; the footer keeps the position.
func TestThePageHasItsActionsAtTheTop(t *testing.T) {
	f := barFrame(t, looks(t)["noneascii"], i18n.English)
	spec := sampleSpec(80, 12)
	if got, want := barRow(f, spec), barOf(" open | save | quit | info ", " actions | help ", 80); got != want {
		t.Errorf("bar\n got %q\nwant %q", got, want)
	}
	if foot := strings.TrimSpace(strings.ReplaceAll(footerOf(f, spec), "-", "")); foot != "3/12" {
		t.Errorf("footer = %q", foot)
	}
	spec.Bar = []BarAction{{Action: "new", Label: "ex.new"}, {Action: "save", Label: "ex.save"}}
	if got, want := barRow(f, spec), barOf(" New | save | open | quit | info ", " actions | help ", 80); got != want {
		t.Errorf("with FrameSpec.Bar\n got %q\nwant %q", got, want)
	}
	// Answers stand before the other hints and a hint that stays behind them.
	spec.Bar = nil
	spec.Footer = append(spec.Footer, Hint{Action: "lock", Label: "ex.cmd", Kind: HintAlways}, Hint{Action: "yes", Label: "ex.yes", Kind: HintAnswer})
	if got, want := barRow(f, spec), barOf(" yes, remove it | open | save | quit | info | cmd ", " actions | help ", 80); got != want {
		t.Errorf("by kind\n got %q\nwant %q", got, want)
	}
}

// At every width, in every form of the navigation, in every look and in every input focus the bar is one row of the
// width without a key, a click on any cell of a button does what the key of its action does, and every action of the
// page stands in the bar or, with its key, in the action overview.
func TestNoActionOfThePageIsLost(t *testing.T) {
	for name, st := range looks(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := barFrame(t, st, i18n.English)
			for _, nav := range []NavForm{NavTabs, NavPathLine, NavPathHeader, NavHeaderChoice} {
				for _, input := range []InputFocus{InputNavigation, InputText} {
					spec := barSpec(0)
					spec.Nav, spec.Input, spec.Height = nav, input, 24
					spec.Bar = spec.Bar[1:]
					spec.Footer = append(spec.Footer, Hint{Action: "search", Label: "ex.type", Priority: 9}, Hint{Action: "back", Label: "ex.back", Priority: 10},
						Hint{Action: "lock", Kind: HintAlways})
					listed := pageOverview(t, f, spec).rows()
					for _, h := range spec.Footer {
						if h.Kind == HintNavigation {
							continue
						}
						if !slices.ContainsFunc(listed, func(r keyRow) bool { return r.action == h.Action && strings.HasPrefix(r.keys, f.keys.Label(h.Action)) }) {
							t.Fatalf("nav %d, input %d: the overview lacks %q with its key", nav, input, h.Action)
						}
					}
					for width := 1; width <= 130; width++ {
						spec.Width = width
						out, targets := f.Render(spec)
						at := f.Workspace(spec).Y - 1
						for i, row := range plainRows(out) {
							if w := ansi.StringWidth(row); w != width {
								t.Fatalf("nav %d, %d columns: row %d of %d cells", nav, width, i, w)
							}
						}
						row := plainRows(out)[at]
						if strings.ContainsAny(row, "?/[]") || strings.Contains(row, "ctrl+") || strings.Contains(row, "F4") || strings.Contains(row, "esc") {
							t.Errorf("nav %d, %d columns: a key in %q", nav, width, row)
						}
						m := NewMouseMap(targets, true, nil)
						shown := map[ActionID]bool{}
						for _, tg := range targets {
							if tg.Rect.Y != at {
								continue
							}
							shown[f.keys.firstWay(tg.Action)] = true
							if _, acts := f.keys.barKey(tg.Action, input); !acts {
								t.Errorf("%d columns: %q has no key that acts", width, tg.Action)
							}
							for dx := range tg.Rect.Width {
								if got := m.Handle(click(tg.Rect.X+dx, at)); got.Action != tg.Action || got.Zone != "" {
									t.Errorf("%d columns: click on %q = %+v", width, tg.Action, got)
								}
							}
						}
						if width >= len(" actions ") && !shown[ActionActions] {
							t.Errorf("nav %d, input %d, %d columns: no way to the overview in %q", nav, input, width, row)
						}
						if width == 130 && input == InputNavigation {
							for _, id := range []ActionID{"new", "remove", "enter", "save", "quit", "info", "search", "back", "lock", ActionActions, "help"} {
								if !shown[id] {
									t.Errorf("nav %d: %q does not stand in the wide bar %q", nav, id, row)
								}
							}
						}
					}
				}
			}
		})
	}
}

// Where the width runs short the hints go first, the last one before the others, then the actions of FrameSpec.Bar, the
// hints that stay and at last the help.
func TestActionBarGivesWayInItsOrder(t *testing.T) {
	f := barFrame(t, looks(t)["noneascii"], i18n.English)
	spec := barSpec(0)
	spec.Footer = append(spec.Footer, Hint{Action: "lock", Label: "ex.cmd", Kind: HintAlways})
	order := []string{"info", "quit", "open", "Remove", "New", "save", "cmd", "help", "actions"}
	gone := 0
	for width := 100; width >= 1; width-- {
		spec.Width = width
		row := barRow(f, spec)
		for gone < len(order) && !strings.Contains(row, order[gone]) {
			gone++
		}
		for _, still := range order[gone:] {
			if !strings.Contains(row, still) {
				t.Errorf("%d columns drop %q before %q: %q", width, still, order[gone], row)
			}
		}
	}
	if gone != len(order) {
		t.Errorf("the narrowest bar keeps %q", order[gone:])
	}
	// The last cell before the right end is the point where nothing is left between both.
	spec.Bar, spec.Footer = nil, []Hint{{Action: "save", Label: "ex.save"}}
	spec.Width = len(" save | actions | help ")
	if got := barRow(f, spec); got != " save | actions | help " {
		t.Errorf("a full bar = %q", got)
	}
}

// Answers are shortened, never dropped, and the two actions of one answer stand as one button.
func TestActionBarKeepsTheAnswers(t *testing.T) {
	f := barFrame(t, looks(t)["noneascii"], i18n.English)
	spec := sampleSpec(0, 12)
	spec.Footer = []Hint{{Action: "yes", Label: "ex.yes", Kind: HintAnswer}, {Action: "enter", Label: "ex.yes", Kind: HintAnswer},
		{Action: "no", Label: "ex.no", Kind: HintAnswer}, {Action: "save", Label: "ex.save"}}
	for width := 60; width >= 16; width-- {
		spec.Width = width
		_, targets := f.Render(spec)
		for _, id := range []ActionID{"yes", "no", ActionActions} {
			if !slices.ContainsFunc(targets, func(tg Target) bool { return tg.Action == id }) {
				t.Errorf("%d columns drop %q: %q", width, id, barRow(f, spec))
			}
		}
	}
	spec.Width = 60
	if got := barRow(f, spec); strings.Count(got, "yes") != 1 {
		t.Errorf("bar = %q", got)
	}
	spec.Width = 30
	if got := barRow(f, spec); !strings.Contains(got, "~") || strings.Contains(got, "save") {
		t.Errorf("a short answer carries no cut mark: %q", got)
	}
}

// The frame adds the first way to the overview and to the help that acts in the input focus, once, and none where the
// table has no such action; what the page names keeps its label.
func TestActionBarAddsTheOverviewAndTheHelp(t *testing.T) {
	f := barFrame(t, looks(t)["noneascii"], i18n.English)
	ways := func(f styledFrame, spec FrameSpec) []ActionID {
		var ids []ActionID
		_, targets := f.Render(spec)
		for _, tg := range targets {
			if tg.Action != "" {
				ids = append(ids, tg.Action)
			}
		}
		return ids
	}
	spec := sampleSpec(100, 12)
	spec.Footer = nil
	for input, want := range map[InputFocus][]ActionID{InputNavigation: {ActionActions, ActionHelp}, InputText: {ActionActionsF4, ActionHelpF9},
		InputNativeTerminal: nil, InputKeyCapture: nil} {
		spec.Input = input
		if got := ways(f, spec); !slices.Equal(got, want) {
			t.Errorf("input %d: %q, want %q", input, got, want)
		}
		if got, want := f.Workspace(spec), (Rect{Y: 5, Width: 100, Height: 6}); got != want {
			t.Errorf("input %d: the workspace moves to %+v, want %+v", input, got, want)
		}
	}
	spec.Input = InputNavigation
	spec.Bar = []BarAction{{Action: ActionActions, Label: "ex.tools"}}
	spec.Footer = []Hint{{Action: "help", Label: "ex.info", Kind: HintAlways}}
	if got := barRow(f, spec); got != barOf("", " Tools | info ", 100) {
		t.Errorf("own labels: %q", got)
	}
	plain, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	spec.Bar, spec.Footer = nil, nil
	if got := ways(plain, spec); !slices.Equal(got, []ActionID{ActionHelp}) {
		t.Errorf("a table without the overview gives %q", got)
	}
	german := barFrame(t, looks(t)["noneascii"], i18n.German)
	if got := barRow(german, spec); got != barOf("", " Aktionen | Hilfe ", 100) {
		t.Errorf("German bar = %q", got)
	}
}

// Hints that read the same share a button, which runs the first of them; the overview has a row for each. A hint without
// a label has the name of its action, and one the table does not know shows its placeholder.
func TestActionBarLabels(t *testing.T) {
	f := barFrame(t, looks(t)["noneascii"], i18n.German)
	spec := sampleSpec(100, 12)
	spec.Footer = []Hint{{Action: "down", Label: "ex.open"}, {Action: "area", Label: "ex.openarea"}, {Action: "nosuch", Label: "ex.save"}}
	if got := barRow(f, spec); !strings.HasPrefix(got, " öffnen | {nosuch} speichern  ") {
		t.Errorf("bar = %q", got)
	}
	if ids := rowActions(pageOverview(t, f, spec)); !slices.Contains(ids, "down") || !slices.Contains(ids, "area") {
		t.Errorf("rows %q", ids)
	}
	keys, err := NewKeymap(StandardActions(), CharsetASCII)
	if err != nil {
		t.Fatal(err)
	}
	named := styledFrame{NewFrame(keys, newTranslator(t, i18n.English, nil, keys)), f.styles}
	spec = FrameSpec{Width: 60, Height: 10, Input: InputNavigation, Footer: []Hint{{Action: ActionReload}}}
	if got := barRow(named, spec); !strings.HasPrefix(got, " "+named.text.Lookup(TextKeyReload)+" ") {
		t.Errorf("without a label: %q", got)
	}
	f = barFrame(t, looks(t)["noneascii"], i18n.English)
	spec = barSpec(100)
	spec.Bar = []BarAction{{Action: "save", Label: "bad\x1b[31mtext"}, {Action: "nothing", Label: "ex.open"}, {Action: "new"}}
	out := first(f.Render(spec))
	if strings.Contains(out, "\x1b[31m") || strings.Contains(barRow(f, spec), "nothing") {
		t.Errorf("bar = %q", barRow(f, spec))
	}
}

// The key of a button stands in the overview alone, after a rebinding the new one.
func TestARebindingChangesTheOverviewAndNotTheBar(t *testing.T) {
	f := barFrame(t, looks(t)["noneascii"], i18n.English)
	spec := sampleSpec(100, 12)
	before := barRow(f, spec)
	if err := f.keys.Bind(map[ActionID]string{"save": "f3"}); err != nil {
		t.Fatal(err)
	}
	if got := barRow(f, spec); got != before {
		t.Errorf("bar = %q, was %q", got, before)
	}
	if !slices.ContainsFunc(pageOverview(t, f, spec).rows(), func(r keyRow) bool { return r.action == "save" && r.keys == "F3" }) {
		t.Error("the overview does not show the new key")
	}
}

// The bar takes one row from the workspace in every form of the navigation and is the first row below the rule; a
// terminal lower than the frame keeps it to the end.
func TestActionBarTakesOneRowInEveryNavForm(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	for _, nav := range []NavForm{NavTabs, NavPathLine, NavPathHeader, NavHeaderChoice} {
		spec := sampleSpec(100, 24)
		spec.Nav = nav
		ws := f.Workspace(spec)
		rows := plainRows(first(f.Render(spec)))
		if len(rows) != spec.Height || !strings.HasPrefix(rows[ws.Y-1], " open | save ") || !strings.HasPrefix(rows[ws.Y-2], "---") || !strings.HasPrefix(rows[ws.Y], "first line") {
			t.Errorf("nav %d: bar and rule misplaced:\n%s", nav, strings.Join(rows, "\n"))
		}
		for spec.Height = 1; spec.Height < 12; spec.Height++ {
			out, targets := f.Render(spec)
			rows := plainRows(out)
			at := slices.IndexFunc(rows, func(r string) bool { return strings.HasPrefix(r, " open | save ") })
			if len(rows) != spec.Height || at < 0 {
				t.Fatalf("nav %d, height %d: no bar in %d rows:\n%s", nav, spec.Height, len(rows), out)
			}
			if got := NewMouseMap(targets, true, nil).Handle(click(1, at)); got.Action != "enter" {
				t.Errorf("nav %d, height %d: click on the bar = %+v", nav, spec.Height, got)
			}
			for _, tg := range targets {
				if tg.Rect.Y >= spec.Height || tg.Rect.Y == at && tg.Action == "" {
					t.Errorf("nav %d, height %d: target %+v", nav, spec.Height, tg)
				}
			}
		}
	}
}

// With colour the bar is one fill over the whole width, the label in the text colour and the point in the accent; without
// a fill it is reversed, and without any style it is text.
func TestActionBarLooks(t *testing.T) {
	l := looks(t)
	bar := func(name string) string {
		f := barFrame(t, l[name], i18n.English)
		spec := sampleSpec(80, 12)
		return strings.Split(first(f.Render(spec)), "\n")[f.Workspace(spec).Y-1]
	}
	p := l["dark"].Palette()
	rgb := func(c Color) string { v := hexRGB(t, c); return fmt.Sprintf("%d;%d;%d", v.r, v.g, v.b) }
	_, _, accent, _ := l["dark"].buttonColors()
	out := bar("dark")
	for _, want := range []string{"38;2;" + rgb(p.Text), "38;2;" + rgb(accent)} {
		if !strings.Contains(out, want) {
			t.Errorf("the bar lacks %q: %q", want, out)
		}
	}
	for _, part := range strings.SplitAfter(strings.TrimSuffix(out, "\x1b[m"), "\x1b[m") {
		if !strings.Contains(part, "48;2;"+rgb(p.Surface)) {
			t.Errorf("%q leaves the fill", part)
		}
	}
	for _, name := range []string{"mono", "plain16"} {
		out := bar(name)
		noColorSequence(t, name, out)
		for _, part := range strings.SplitAfter(strings.TrimSuffix(out, "\x1b[m"), "\x1b[m") {
			if !strings.HasPrefix(part, "\x1b[7m") {
				t.Errorf("%s: %q is not reversed", name, part)
			}
		}
	}
	if out := bar("noneascii"); strings.Contains(out, "\x1b") {
		t.Errorf("a style without styles: %q", out)
	}
}

func TestGoldenActionBar(t *testing.T) {
	for _, tt := range []struct {
		name, look string
		lang       i18n.Lang
		width      int
	}{
		{"frame.bar.wide.golden", "light256", i18n.English, 100},
		{"frame.bar.wide.dark.golden", "dark", i18n.English, 100},
		{"frame.bar.wide.de.golden", "light256", i18n.German, 100},
		{"frame.bar.wide.de.dark.golden", "dark", i18n.German, 100},
		{"frame.bar.narrow.golden", "light256", i18n.English, 40},
		{"frame.bar.narrow.dark.golden", "dark", i18n.English, 40},
		{"frame.bar.narrow.de.golden", "light256", i18n.German, 40},
		{"frame.bar.narrow.de.dark.golden", "dark", i18n.German, 40},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := barFrame(t, looks(t)[tt.look], tt.lang)
			spec := barSpec(tt.width)
			spec.Height = 9
			checkGolden(t, tt.name, first(f.Render(spec))+"\n")
		})
	}
}

// The key and the label read on the fill of a button, in every theme the kit ships, light and dark, in true and
// 256 colours, and that fill stands off the ground. The key colour moves towards the text only as far as needed.
func TestButtonContrast(t *testing.T) {
	set := exampleSet(t)
	terms := []*TerminalColors{
		{Foreground: "#d0d0d0", Background: "#101010"},
		{Foreground: "#202020", Background: "#f4f4f4"},
	}
	for _, name := range set.Names() {
		for _, term := range terms {
			for _, profile := range []ColorProfile{ProfileTrueColor, ProfileANSI256} {
				st := resolve(t, set, name, profile, term)
				fill, text, key, ok := st.buttonColors()
				if !ok {
					continue
				}
				if fill == st.Palette().Base {
					t.Errorf("%s on %s: the fill is the ground", name, term.Background)
				}
				for what, c := range map[string]Color{"label": text, "key": key} {
					fg, okFg := rgbOfColor(c)
					bg, okBg := rgbOfColor(fill)
					if !okFg || !okBg {
						continue
					}
					if got := contrast(fg, bg); got < textContrast {
						t.Errorf("%s on %s, profile %d: the %s is %.2f:1", name, term.Background, profile, what, got)
					}
				}
			}
		}
	}
}

// A button that still names its key looks like every other: one fill, the key bold in the accent colour and the label in the text colour, and no
// cell of its own colour for the key. Without colour or a fill apart from the ground the block is reversed and
// the key bold; without any style the brackets tell. All forms are equally wide.
func TestButtonWithAKeyLooks(t *testing.T) {
	l := looks(t)
	p := l["dark"].Palette()
	rgb := func(c Color) string { v := hexRGB(t, c); return fmt.Sprintf("%d;%d;%d", v.r, v.g, v.b) }
	out := l["dark"].button(ButtonNormal, "F2", "Save", false)
	if got := ansi.Strip(out); got != "  F2 Save  " {
		t.Errorf("text %q", got)
	}
	_, _, key, ok := l["dark"].buttonColors()
	if !ok {
		t.Fatal("no fill")
	}
	for _, want := range []string{"48;2;" + rgb(p.Surface), "38;2;" + rgb(key), "38;2;" + rgb(p.Text)} {
		if !strings.Contains(out, want) {
			t.Errorf("button lacks %q: %q", want, out)
		}
	}
	for name, st := range l {
		out := st.button(ButtonNormal, "F2", "Save", false)
		if w := ansi.StringWidth(out); w != len("[ F2 Save ]") {
			t.Errorf("%s: %d cells", name, w)
		}
		for _, c := range []Color{st.Palette().Accent, st.Palette().Fail} {
			if v, ok := rgbOfColor(c); ok && c.isHex() && strings.Contains(out, fmt.Sprintf("48;2;%d;%d;%d", v.r, v.g, v.b)) {
				t.Errorf("%s: accent or failure fill in %q", name, out)
			}
		}
	}
	for _, name := range []string{"mono", "plain16"} {
		out := l[name].button(ButtonNormal, "F2", "Save", false)
		if i := strings.Index(out, "F2"); i < 0 || !strings.Contains(out[:i], "1;7m") || strings.Count(out, "1;7m") != 1 {
			t.Errorf("%s: only the key is bold in the reversed block: %q", name, out)
		}
	}
	noColorSequence(t, "mono", l["mono"].button(ButtonNormal, "F2", "Save", false))
	if got := l["noneascii"].button(ButtonNormal, "F2", "Speichern", false); got != "[ F2 Speichern ]" {
		t.Errorf("none: %q", got)
	}
}
