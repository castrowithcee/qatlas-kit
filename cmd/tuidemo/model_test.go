package main

import (
	"cmp"
	"errors"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// TestMain gives the run a temporary folder of its own, which takes the sample sources of every model with it. A cleanup for
// each model would keep the thousands of models of some tests in memory. The program a test starts in this binary has the
// folder of that test.
func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) != "" {
		os.Exit(m.Run())
	}
	dir, err := os.MkdirTemp("", "tuidemo-test-")
	if err != nil {
		panic(err)
	}
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} { // the last two for Windows
		if err := os.Setenv(name, dir); err != nil {
			panic(err)
		}
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func testModel(t *testing.T, icons string) *model {
	t.Helper()
	prefs := uiprefs.Default(schema())
	prefs.Icons, prefs.Navigation = icons, uiprefs.NavigationTabs // the tests of the sidebar choose it
	root, err := newSampleRoot()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	m, err := newModel(prefs, tui.ProfileNone, tui.CharsetUnicode, []string{}, root, sampleToday)
	if err != nil {
		t.Fatal(err)
	}
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return m
}

func TestCatalogIsCompleteInBothLanguages(t *testing.T) {
	if err := tui.CheckCatalogs(catalog()); err != nil {
		t.Fatal(err)
	}
}

func TestTextsHaveNoSemicolonOrDash(t *testing.T) {
	mark := regexp.MustCompile(`;|\x{2014}| [-\x{2013}] `)
	for lang, texts := range catalog() {
		for id, text := range texts {
			if found := mark.FindString(text); found != "" {
				t.Errorf("%s %s: %q joins sentences with %q", lang, id, text, found)
			}
		}
	}
}

func TestEveryIconSetPassesTheFrameChecks(t *testing.T) {
	for _, icons := range []string{uiprefs.IconsUnicode, uiprefs.IconsNerdFont, uiprefs.IconsNone} {
		m := testModel(t, icons)
		spec := m.frameSpec()
		if err := errors.Join(tui.CheckFrame(spec), tui.CheckAreas(spec.Areas)); err != nil {
			t.Errorf("%s: %v", icons, err)
		}
	}
}

func TestSwitchesStepThroughEveryValueAndWrap(t *testing.T) {
	m := testModel(t, uiprefs.IconsUnicode)
	for _, want := range []string{uiprefs.IconsNerdFont, uiprefs.IconsNone, uiprefs.IconsUnicode} {
		m.run(actIcons, "")
		if m.prefs.Icons != want {
			t.Fatalf("icons %q, want %q", m.prefs.Icons, want)
		}
	}
	names := m.themes.Names()
	for range names {
		m.run(actTheme, "")
	}
	if m.prefs.Theme != tui.ThemeTerminal {
		t.Fatalf("theme %q after a full round of %d, want the first", m.prefs.Theme, len(names))
	}
}

func TestThemeStepsBackAndWrapsAtBothEnds(t *testing.T) {
	m := testModel(t, uiprefs.IconsUnicode)
	names := m.themes.Names()
	m.run(actThemeBack, "")
	if m.prefs.Theme != names[len(names)-1] {
		t.Fatalf("theme %q after a step back from the first, want the last %q", m.prefs.Theme, names[len(names)-1])
	}
	m.run(actTheme, "")
	if m.prefs.Theme != names[0] {
		t.Fatalf("theme %q after a step on from the last, want the first", m.prefs.Theme)
	}
	m.run(actThemeBack, "")
	m.run(actThemeBack, "")
	if m.prefs.Theme != names[len(names)-2] {
		t.Fatalf("theme %q after two steps back", m.prefs.Theme)
	}
}

func TestThemesAreTriedWithoutReopeningTheList(t *testing.T) {
	for _, page := range []bool{false, true} {
		m := testModel(t, uiprefs.IconsUnicode)
		m.settingsPage = page
		focusSetting(t, m, uiprefs.FieldTheme)
		pressKeys(m, tea.KeyEnter)
		for _, want := range m.themes.Names()[1:] {
			pressKeys(m, tea.KeyDown, tea.KeyEnter)
			if m.prefs.Theme != want || !m.settingsView.Unfolded() {
				t.Fatalf("page %v: theme %q, list open %v, want %q in an open list", page, m.prefs.Theme, m.settingsView.Unfolded(), want)
			}
		}
	}
}

func TestThemeStepsBackByCommandAndNotByLeftInTheForm(t *testing.T) {
	m := testModel(t, uiprefs.IconsUnicode)
	m.settingsPage = true
	focusSetting(t, m, uiprefs.FieldTheme)
	names, was := m.themes.Names(), m.prefs.Theme
	m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if m.prefs.Theme != was || m.zone != tui.ZoneForm {
		t.Fatalf("left and right in the theme field: theme %q, zone %s", m.prefs.Theme, m.zone)
	}
	m.run(actThemeBack, "")
	if m.prefs.Theme != names[len(names)-1] {
		t.Fatalf("theme %q after a step back, want %q", m.prefs.Theme, names[len(names)-1])
	}
	if i := slices.IndexFunc(commands(m.groups, m.text), func(c tui.Command) bool { return c.Action == actThemeBack }); i < 0 {
		t.Fatal("no command steps the theme back")
	}
}

// clickable reports whether a click somewhere on the screen runs action.
func clickable(m *model, action tui.ActionID) bool {
	for y := range m.height {
		for x := range m.width {
			if m.mouse.Hit(x, y).Action == action {
				return true
			}
		}
	}
	return false
}

func TestNoClickActsWhileTheMouseIsOff(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.run(actMouse, "")
	m.refresh()
	for y := range 30 {
		for x := range 100 {
			if m.mouse.Hit(x, y).Handled {
				t.Fatalf("a click at %d,%d acted with the mouse off", x, y)
			}
		}
	}
	if m.View().MouseMode != tea.MouseModeNone {
		t.Fatal("the terminal still reports the mouse")
	}
}

func TestSmallTerminalShowsOnlyTheHintAndTakesNoClick(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.Update(tea.WindowSizeMsg{Width: minWidth - 1, Height: minHeight})
	if !strings.Contains(m.view, "Terminal too small") {
		t.Fatalf("view %q", m.view)
	}
	if m.mouse.Hit(1, 1).Handled {
		t.Fatal("a click acted on a screen that is not drawn")
	}
}

func TestArgumentsAreChecked(t *testing.T) {
	for _, args := range [][]string{{"extra"}, {"-icons", "emoji"}, {"-language", "fr"}, {"-theme", "nope"}, {"-navigation", "nope"}, {"-bogus"}} {
		err := run(args, io.Discard, nil, sampleToday)
		var usage usageError
		if !errors.As(err, &usage) {
			t.Errorf("%v: error %v, want a usage error", args, err)
		}
	}
}

func TestFlagValuesAreChecked(t *testing.T) {
	for _, args := range [][]string{{"-theme", "nope"}, {"-language", "fr"}, {"-icons", "emoji"}, {"-navigation", "nope"}} {
		err := run(args, io.Discard, nil, sampleToday)
		var usage usageError
		if !errors.As(err, &usage) || !strings.Contains(err.Error(), args[1]) {
			t.Errorf("%v: error %v, want a usage error naming the value", args, err)
		}
	}
	for _, args := range []string{"-theme demo-light", "-language system", "-language deutsch", "-icons none"} {
		prefs := uiprefs.Default(schema())
		f := strings.Fields(args)
		switch f[0] {
		case "-theme":
			prefs.Theme = f[1]
		case "-language":
			prefs.Language = f[1]
		case "-icons":
			prefs.Icons = f[1]
		}
		if _, err := newModel(prefs, tui.ProfileNone, tui.CharsetUnicode, []string{}, "", sampleToday); err != nil {
			t.Errorf("%s: %v", args, err)
		}
	}
}

func modalOpeners() map[string]func(*model) {
	return map[string]func(*model){
		"question": (*model).openQuestion, "input": (*model).openInput, "notice": (*model).openNotice,
		"help": (*model).openHelp, "explanation": (*model).openExplanation, "picker": (*model).openPicker, "suggest": (*model).openSuggest,
		"keys": (*model).openActionOverview, "snippets": (*model).openSnippets,
	}
}

func TestAPartOverTheScreenDrawsAtEverySizeAndTakesAllClicks(t *testing.T) {
	screenActions := []tui.ActionID{actTheme, actLanguage, actIcons, actMouse, actCount, actAsk, actRename, actNotice, actHelp, actInfo, actCommands}
	for name, open := range modalOpeners() {
		for _, size := range [][2]int{{minWidth, minHeight}, {60, 16}, {100, 30}} {
			m := testModel(t, uiprefs.IconsNone)
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			open(m)
			m.refresh()
			if topOf(m) == "" {
				t.Fatalf("%s did not open: %v", name, m.toast)
			}
			if lines := strings.Split(m.view, "\n"); len(lines) != size[1] {
				t.Errorf("%s at %v: %d lines", name, size, len(lines))
			}
			for y := range size[1] {
				for x := range size[0] {
					res := m.mouse.Hit(x, y)
					// The line to the action overview is part of the help: a click on it runs the action of the overview.
					own := topOf(m) == topHelp || topOf(m) == topOverview || slices.ContainsFunc(m.windows.Top().(interface{ Hints() []tui.Hint }).Hints(), func(h tui.Hint) bool { return h.Action == res.Action })
					// A part without room over the screen stands below the action bar, where help and overview act as their keys.
					bar := y == m.frame.Workspace(m.styles, m.frameSpec()).Y-1 && (res.Action == actHelp || res.Action == tui.ActionActions)
					if res.Area != "" || (slices.Contains(screenActions, res.Action) && !own && !bar) {
						t.Fatalf("%s at %v: a click at %d,%d reaches the screen behind: %+v", name, size, x, y, res)
					}
				}
			}
		}
	}
}

func TestKeysStayInThePartOverTheScreen(t *testing.T) {
	for name, open := range modalOpeners() {
		if name == "keys" {
			continue // the overview runs the action of a key it lists, see TestActionOverviewRunsTheActionByKeyEnterAndClick
		}
		m := testModel(t, uiprefs.IconsNone)
		open(m)
		before := m.prefs
		for _, key := range []string{"t", "l", "I", "M", "+", "2", "q"} {
			if cmd := m.handle(tea.KeyPressMsg{Code: rune(key[0]), Text: key}); cmd != nil && key == "q" && name != "input" {
				t.Errorf("%s: q quit the program", name)
			}
		}
		if m.prefs.Theme != before.Theme || m.prefs.Language != before.Language || m.prefs.Icons != before.Icons || m.prefs.MouseEnabled != before.MouseEnabled || m.area != "overview" {
			t.Errorf("%s: a key reached the screen behind: %+v, area %s", name, m.prefs, m.area)
		}
	}
}

func TestBackClosesEveryPartAndCtrlCQuits(t *testing.T) {
	for name, open := range modalOpeners() {
		m := testModel(t, uiprefs.IconsNone)
		open(m)
		m.handle(tea.KeyPressMsg{Code: tea.KeyEscape})
		if topOf(m) != "" {
			t.Errorf("%s: esc did not close it", name)
		}
		open(m)
		// A part with a field takes text, where nothing quits, and esc leads out of it.
		typing := slices.Contains([]string{"input", "keys", "picker", "suggest", "snippets"}, name)
		ctrlC := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
		if quit := isQuit(m.handle(ctrlC)); quit == typing {
			t.Errorf("%s: ctrl+c quit: %v", name, quit)
		}
		m.handle(tea.KeyPressMsg{Code: tea.KeyEscape})
		if typing && !isQuit(m.handle(ctrlC)) {
			t.Errorf("%s: ctrl+c did not quit after esc", name)
		}
	}
}

func TestCommandLineStandsOverTheScreenAndTakesOnlyItsOwnClicks(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.run(actCommands, "")
	m.refresh()
	if !strings.Contains(m.view, "go overview") || !strings.Contains(m.view, "Kit workbench") {
		t.Fatalf("the line does not stand over the screen:\n%s", m.view)
	}
	for y := range m.height {
		for x := range m.width {
			res := m.mouse.Hit(x, y)
			if res.Area != "" && res.Zone != tui.ZoneRows || res.Handled && res.Zone != tui.ZoneRows && slices.Contains([]tui.ActionID{actTheme, actCommands, actHelp, actQuit}, res.Action) {
				t.Fatalf("a click at %d,%d reaches the screen behind: %+v", x, y, res)
			}
		}
	}
}

// clickWhere clicks the first cell that carries action and reports whether there was one.
func clickWhere(m *model, match func(tui.MouseResult) bool) bool {
	for y := range m.height {
		for x := range m.width {
			if match(m.mouse.Hit(x, y)) {
				m.handle(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
				return true
			}
		}
	}
	return false
}

func TestCommandLineClicksRunAMatchAndCloseOnBack(t *testing.T) {
	for _, size := range [][2]int{{100, 30}, {minWidth, minHeight}} {
		m := testModel(t, uiprefs.IconsNone)
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m.run(actCommands, "")
		m.refresh()
		if !clickWhere(m, func(r tui.MouseResult) bool { return r.Zone == tui.ZoneRows && r.Action == actTheme }) && size[0] == 100 {
			t.Fatal("no match to click at 100 by 30")
		}
		if size[0] == 100 && (topOf(m) == topCommands || m.prefs.Theme == tui.ThemeTerminal) {
			t.Fatalf("a click on a match did not run it: open %v, theme %q", topOf(m) == topCommands, m.prefs.Theme)
		}
		m.run(actCommands, "")
		m.refresh()
		if !clickWhere(m, func(r tui.MouseResult) bool { return r.Action == actBack }) {
			t.Fatalf("%v: no close key to click", size)
		}
		if topOf(m) == topCommands {
			t.Fatalf("%v: a click on the close key left the line open", size)
		}
	}
}

// The wheel over the open command line, on it or beside it, moves its choice and leaves the screen behind as
// it was.
func TestCommandLineTakesTheWheel(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.run(actCommands, "")
	m.refresh()
	area, tab, zone, wheel := m.area, m.tabs[m.area], m.zone, m.wheel
	wheelAt := func(x, y int, button tea.MouseButton) {
		m.handle(tea.MouseWheelMsg{X: x, Y: y, Button: button})
		m.refresh()
	}
	for range 40 {
		wheelAt(m.width/2, 6, tea.MouseWheelDown)
	}
	if _, _, bar := scrollBar(t, m); !strings.HasSuffix(bar, "▐") || strings.HasPrefix(bar, "▐") {
		t.Fatalf("the wheel did not move the choice to the end:\n%s", m.view)
	}
	for range 40 {
		wheelAt(0, m.height-3, tea.MouseWheelUp)
	}
	if _, _, bar := scrollBar(t, m); !strings.HasPrefix(bar, "▐") || strings.HasSuffix(bar, "▐") {
		t.Fatalf("the wheel beside the line did not move the choice to the top:\n%s", m.view)
	}
	if topOf(m) != topCommands || m.area != area || m.tabs[m.area] != tab || m.zone != zone || m.wheel != wheel {
		t.Errorf("the screen behind moved: open %v, area %q, tab %q, zone %q, wheel %d", topOf(m) == topCommands, m.area, m.tabs[m.area], m.zone, m.wheel)
	}
}

func TestCommandLineFillsTheWorkspaceInASmallTerminal(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
	m.run(actCommands, "")
	m.refresh()
	lines := strings.Split(m.view, "\n")
	if len(lines) != minHeight || !strings.Contains(m.view, "go overview") {
		t.Fatalf("%d lines:\n%s", len(lines), m.view)
	}
	if !strings.Contains(barText(m), "Back") || !clickWhere(m, func(r tui.MouseResult) bool { return r.Action == actBack }) || topOf(m) != "" {
		t.Errorf("the keys are not in the action bar:\n%s", m.view)
	}
}

func TestEveryCommandRunsLikeItsKey(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	for _, c := range commands(m.groups, m.text) {
		m.openCommandLine()
		for _, r := range string(c.Kind) + " " + c.Name {
			m.handle(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
		if topOf(m) != topCommands {
			t.Fatalf("typing %s closed the line", c.Name)
		}
		m.handle(tea.KeyPressMsg{Code: tea.KeyEnter})
		if topOf(m) == topCommands {
			t.Errorf("%s left the line open", c.Name)
		}
		closeAll(m)
	}
}

// A command is a go where it leads to a tab or only opens a window, else a do, and every tab and sub-tab has its go.
func TestCommandsAreGoWhereTheyOnlyOpenAndDoElsewhere(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.settingsPage = true
	opens := []tui.ActionID{actHelp, actInfo, actNotice, actPick, actSuggest, actSnippets, tui.ActionInbox, doctorview.ActionOpen,
		actGoLook, actGoGeneral, actGoKeys, actGoSources, actGoShared}
	reached := map[blockKey]bool{}
	for _, c := range commands(m.groups, m.text) {
		want := tui.CommandDo
		if c.Area != "" || slices.Contains(opens, c.Action) {
			want = tui.CommandGo
		}
		if c.Kind != want {
			t.Errorf("%s is of kind %q, want %q", c.Name, c.Kind, want)
		}
		if c.Area == "" {
			continue
		}
		reached[blockKey{c.Area, c.Tab}] = true
		m.command(c)
		if m.area != c.Area || c.Tab != "" && m.tab() != c.Tab {
			t.Errorf("%s opens %s/%s", c.Name, m.area, m.tab())
		}
	}
	for _, g := range m.groups {
		if !reached[blockKey{g.area.ID, ""}] {
			t.Errorf("no command opens %s", g.area.ID)
		}
		for _, tab := range g.area.Tabs {
			if g.area.ID != settingsArea && !reached[blockKey{g.area.ID, tab.ID}] {
				t.Errorf("no command opens %s/%s", g.area.ID, tab.ID)
			}
		}
	}
}

func TestNoKeyTakesAReservedKeyWithAnotherMeaning(t *testing.T) {
	owners := map[string]tui.ActionID{}
	for _, a := range tui.StandardActions() {
		for _, key := range a.DefaultKeys {
			owners[key] = a.ID
		}
	}
	table := keyTable()
	if _, err := tui.NewKeymap(table, tui.CharsetUnicode); err != nil {
		t.Fatal(err)
	}
	same := 0
	for _, a := range table {
		if a.Level == tui.LevelConfirm || a.Level == tui.LevelHelp {
			continue // overlay levels may repeat a key of the main levels
		}
		for _, key := range a.DefaultKeys {
			switch owner, ok := owners[key]; {
			case !ok:
			case owner != a.ID && !(key == "ctrl+c" && a.ID == tui.ActionEditorCopy): // the editor copies with it
				t.Errorf("key %q of %q is reserved for %q", key, a.ID, owner)
			default:
				same++
			}
		}
	}
	if same == 0 {
		t.Error("no key of the table is a standard key; the check found nothing to compare")
	}
}

func TestEachTabHintsItsOwnActionsOnly(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	own := map[tui.ActionID]tui.TabID{}
	for _, g := range m.groups {
		for tab, hints := range g.hints {
			for _, h := range hints {
				own[h.Action] = tab
			}
		}
	}
	for _, g := range m.groups {
		for _, tab := range g.area.Tabs {
			m.area, m.tabs[g.area.ID] = g.area.ID, tab.ID
			for _, h := range m.footerHints() {
				if want, ok := own[h.Action]; ok && (want != tab.ID || len(g.hints[tab.ID]) == 0) {
					t.Errorf("%s/%s shows the hint of %s", g.area.ID, tab.ID, h.Action)
				}
			}
		}
	}
	if len(own) != 13 {
		t.Errorf("%d tab actions, want ask, rename, notice, count and its reset, work start and stop, pick, suggest, snippets and the three panels", len(own))
	}
}

// press sends the key as the terminal would.
func press(m *model, code rune) {
	m.Update(tea.KeyPressMsg{Code: code})
}

var focusMark = regexp.MustCompile(`> [^<>\n]+ <`)

func TestOnlyTabsWithButtonsOrABlockHaveAWorkZone(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	for _, g := range m.groups {
		for _, tab := range g.area.Tabs {
			m.area, m.tabs[g.area.ID] = g.area.ID, tab.ID
			work := slices.DeleteFunc(m.zones(), func(z tui.FocusZone) bool { return z == tui.ZoneTabs || z == tui.ZoneSubtabs })
			if b := m.live(); b != nil {
				work = slices.DeleteFunc(work, func(z tui.FocusZone) bool { return z == tui.ZoneSections })
				if len(m.actions()) > 0 || !slices.Equal(work, b.zones()) {
					t.Errorf("%s/%s: work zones %v, buttons %d, want the block's %v only", g.area.ID, tab.ID, work, len(m.actions()), b.zones())
				}
				continue
			}
			if got, want := slices.Contains(work, tui.ZoneRows), len(m.actions()) > 0; got != want || len(work) > 1 {
				t.Errorf("%s/%s: work zones %v, buttons %d", g.area.ID, tab.ID, work, len(m.actions()))
			}
		}
	}
	m.area, m.tabs["frame"] = "frame", "tabs"
	if slices.Contains(m.zones(), tui.ZoneRows) {
		t.Error("the tab without buttons reports a work zone")
	}
}

func TestEveryButtonIsReachableByKeyAndFocusedAndTriggersLikeItsClick(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.settingsPage = true
	for _, g := range m.groups {
		for _, tab := range g.area.Tabs {
			m.openArea(g.area.ID)
			m.tabs[g.area.ID], m.zone, m.item = tab.ID, tui.ZoneTabs, 0
			m.refresh()
			buttons := m.actions()
			if len(buttons) == 0 {
				continue
			}
			if focusMark.MatchString(m.view) {
				t.Errorf("%s/%s: a button shows the focus before it is in the work area", g.area.ID, tab.ID)
			}
			press(m, tea.KeyDown) // tab line to sub-tab line
			press(m, tea.KeyDown) // into the work area
			for i, action := range buttons {
				if m.zone != tui.ZoneRows || m.item != i {
					t.Fatalf("%s/%s: focus at %s %d, want rows %d", g.area.ID, tab.ID, m.zone, m.item, i)
				}
				if n := len(focusMark.FindAllString(m.view, -1)); n != 1 {
					t.Errorf("%s/%s button %d: %d focus marks on the screen", g.area.ID, tab.ID, i, n)
				}
				if !clickable(m, action) {
					t.Errorf("%s: no click runs the action of the button", action)
				}
				press(m, tea.KeyDown)
			}
			if m.item != len(buttons)-1 {
				t.Errorf("%s/%s: down went past the last button", g.area.ID, tab.ID)
			}
			for range buttons {
				press(m, tea.KeyUp)
			}
			if m.zone != tui.ZoneSubtabs {
				t.Errorf("%s/%s: up from the first button leads to %s", g.area.ID, tab.ID, m.zone)
			}
			press(m, tea.KeyDown)
			press(m, tea.KeyEscape)
			if m.zone != tui.ZoneSubtabs {
				t.Errorf("%s/%s: esc from the buttons leads to %s", g.area.ID, tab.ID, m.zone)
			}
		}
	}
}

func TestEnterTriggersTheFocusedButtonAndLeadsIntoTheWorkArea(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.openArea("frame")
	m.tabs["frame"] = "mouse"
	press(m, tea.KeyEnter)
	if m.zone != tui.ZoneRows {
		t.Fatalf("enter on the tab line leads to %s", m.zone)
	}
	press(m, tea.KeyEnter)
	if m.count != 1 {
		t.Errorf("enter on the button counted %d", m.count)
	}
	m.openArea("dialogs")
	press(m, tea.KeyEnter)
	if topOf(m) == "" {
		t.Error("enter on the opener did not open the part")
	}
	m.zone = tui.ZoneTabs
	m.openArea("overview")
	press(m, tea.KeyEnter)
	if m.zone != tui.ZoneTabs {
		t.Errorf("enter on a tab without buttons moved the focus to %s", m.zone)
	}
}

func TestSideKeysSwitchTabsOnlyOnTheTabLines(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	for _, area := range []tui.AreaID{"dialogs", "lists"} { // buttons, and the form of a block
		m.zone = tui.ZoneTabs
		m.openArea(area)
		press(m, tea.KeyTab)
		press(m, tea.KeyTab) // tab line, sub-tab line, work area
		if m.zone != m.workZone() || m.zone == "" {
			t.Fatalf("%s: tab leads to %s", area, m.zone)
		}
		tab := m.tab()
		press(m, tea.KeyRight)
		press(m, tea.KeyLeft)
		if m.area != area || m.tab() != tab {
			t.Errorf("a side key in the work area of %s switched to %s/%s", area, m.area, m.tab())
		}
	}
}

func TestFooterNamesDownUpEnterWhereTheyAct(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	has := func(a tui.ActionID) bool {
		return slices.ContainsFunc(m.footerHints(), func(h tui.Hint) bool { return h.Action == a })
	}
	m.openArea("dialogs")
	if !has(actDown) || has(actUp) || !has(actEnter) {
		t.Error("tab line of a tab with buttons: want down and enter, no up")
	}
	m.zone = tui.ZoneRows
	if has(actDown) || !has(actUp) || !has(actEnter) {
		t.Error("its only button: want up and enter, no down")
	}
	m.zone = tui.ZoneTabs
	m.openArea("forms")
	if !has(actDown) || has(actUp) || !has(actEnter) {
		t.Error("tab line of a tab with a block: want down and enter, no up")
	}
	m.zone = tui.ZoneForm
	if hints := m.navHints(); len(hints) != 0 {
		t.Errorf("in the block: %d hints of the work area's own moves, want the block's only", len(hints))
	}
	m.openArea("overview")
	m.zone = tui.ZoneTabs
	if has(actEnter) || !has(actDown) || has(actUp) {
		t.Error("tab without buttons: want down only")
	}
}

// keepsUp are the blocks that take up at their top themselves, since up scrolls or selects there; esc leads
// out of them.
var keepsUp = map[blockKey]bool{{"views", "text"}: true, {"views", "editor"}: true, {"views", "log"}: true, {"views", "chat"}: true}

func TestEveryBlockIsReachedByKeyAndLeftByUpOrEsc(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.settingsPage = true
	for _, g := range m.groups {
		for _, tab := range g.area.Tabs {
			m.openArea(g.area.ID)
			m.tabs[g.area.ID], m.zone = tab.ID, tui.ZoneTabs
			m.refresh()
			b := m.live()
			if b == nil {
				continue
			}
			name := string(g.area.ID) + "/" + string(tab.ID)
			into := func(how string, keys ...rune) {
				t.Helper()
				for _, k := range keys {
					press(m, k)
				}
				if m.inBlock(m.zone) == nil {
					t.Errorf("%s: %s leads to %s, not into the block", name, how, m.zone)
				}
			}
			down, above := []rune{tea.KeyDown, tea.KeyDown}, tui.ZoneSubtabs
			if len(g.area.Tabs) == 1 {
				down, above = down[:1], tui.ZoneTabs
			}
			if len(m.tabSections()) > 0 {
				down, above = append(down, tea.KeyDown), tui.ZoneSections
			}
			into("down from the tab lines", down...)
			for i := 0; i < 50 && m.zone != above; i++ {
				press(m, tea.KeyUp)
			}
			if up := m.zone == above; up == keepsUp[blockKey{g.area.ID, tab.ID}] {
				t.Errorf("%s: up from the top leads to %s", name, m.zone)
			}
			m.zone = above
			into("enter on the sub-tab line", tea.KeyEnter)
			press(m, tea.KeyEscape)
			if m.zone != above {
				t.Errorf("%s: esc leads to %s", name, m.zone)
			}
			into("tab on the sub-tab line", tea.KeyTab)
		}
	}
}

func TestFooterNamesNoMoveOfABlock(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.Update(tea.WindowSizeMsg{Width: 300, Height: 30}) // wide enough for every hint in the action bar
	m.openArea("lists")
	m.zone = tui.ZoneRows
	m.refresh()
	if clickWhere(m, func(r tui.MouseResult) bool { return r.Action == actDown && m.inBlock(r.Zone) == nil }) {
		t.Error("a hint moves down in the list")
	}
}

func TestPathFormLeadsDownIntoEveryWorkAreaAndOutByEsc(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.setNavigation(uiprefs.NavigationPathLine)
	for _, g := range m.groups {
		for _, tab := range g.area.Tabs {
			m.openArea(g.area.ID)
			m.tabs[g.area.ID], m.zone = tab.ID, tui.ZonePath
			m.refresh()
			name := string(g.area.ID) + "/" + string(tab.ID)
			work := m.workZone()
			press(m, tea.KeyDown)
			if want := cmp.Or(work, tui.ZonePath); m.zone != want {
				t.Errorf("%s: down from the path leads to %s, want %s", name, m.zone, want)
			}
			press(m, tea.KeyEscape)
			if m.zone != tui.ZonePath || m.pathnav.Open() {
				t.Errorf("%s: esc leads to %s, overlay open %v", name, m.zone, m.pathnav.Open())
			}
		}
	}
}

func TestPathFormFooterNamesTheKeysWhereTheyAct(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	has := func(a tui.ActionID) bool {
		return slices.ContainsFunc(m.footerHints(), func(h tui.Hint) bool { return h.Action == a })
	}
	if !has(actMenu) {
		t.Error("the tab form does not name the menu key")
	}
	m.setNavigation(uiprefs.NavigationPathHeader)
	if !has(actMenu) || !has(actEnter) || !has(actLeft) || has(actDown) || has(actUp) || has(actZoneNext) {
		t.Error("path of a tab without a work area: want menu, enter and the side keys only")
	}
	m.openArea("help")
	press(m, tea.KeyDown)
	if m.zone != tui.ZoneRows || has(actLeft) || !has(actUp) || !has(actZoneNext) {
		t.Errorf("buttons at %s: want up and tab, no side keys", m.zone)
	}
	press(m, tea.KeyUp)
	m.openArea("views")
	m.tabs["views"] = "text"
	if !has(actDown) || !has(actLeft) || has(actUp) {
		t.Error("path of a tab with a block: want down and the side keys, no up")
	}
}

func TestChoiceFormFocusZonesAndKeys(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.setNavigation(uiprefs.NavigationHeaderChoice)
	m.openArea("frame")
	m.refresh()
	if got := m.zones(); got[0] != tui.ZoneTabs || got[1] != tui.ZoneSubtabs || m.zone != tui.ZoneTabs {
		t.Fatalf("zones %v, focus %s", got, m.zone)
	}
	press(m, tea.KeyDown)
	if m.zone != tui.ZoneSubtabs {
		t.Errorf("down leads to %s", m.zone)
	}
	press(m, tea.KeyRight)
	if m.tab() != "mouse" || m.area != "frame" {
		t.Errorf("right on the sub-tabs: %s/%s", m.area, m.tab())
	}
	press(m, tea.KeyUp)
	press(m, tea.KeyRight)
	if m.area != "dialogs" || m.zone != tui.ZoneTabs {
		t.Errorf("right on the field: area %s, zone %s", m.area, m.zone)
	}
	press(m, tea.KeyEnter)
	if !m.pathnav.Open() {
		t.Fatal("enter on the field opens no list")
	}
	press(m, tea.KeyDown)
	press(m, tea.KeyEnter)
	if m.pathnav.Open() || m.area != "help" || m.zone != tui.ZoneTabs {
		t.Errorf("a choice leaves area %s, zone %s, open %v", m.area, m.zone, m.pathnav.Open())
	}
	// A click on the field opens the list, not the area.
	m.refresh()
	if !clickWhere(m, func(r tui.MouseResult) bool { return r.Zone == tui.ZoneTabs && r.Area == "help" }) || !m.pathnav.Open() {
		t.Error("a click on the field opens no list")
	}
	m.pathnav.Close()
	// m opens the overview as on the path forms.
	press(m, 'm')
	if !m.pathnav.Open() {
		t.Error("m opens no overview")
	}
}

// In a narrow terminal the counters of hidden tabs are click targets that open the list of the areas, and
// the choice made there opens that area. The sub-tab lines of the demo fit at its smallest width, so the
// counters of that line are covered by the tests of the kit.
func TestCounterOfHiddenAreasOpensTheListByClick(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.Update(tea.WindowSizeMsg{Width: minWidth, Height: 30})
	m.openArea("dialogs")
	m.refresh()
	for _, side := range []string{"‹", "›"} {
		rows := strings.Split(ansi.Strip(m.view), "\n")
		x := strings.Index(rows[1], side)
		if x >= 0 {
			x = utf8.RuneCountInString(rows[1][:x])
		}
		if x < 0 {
			t.Fatalf("no counter %s in the tab line:\n%s", side, strings.Join(rows[:4], "\n"))
		}
		if side == "›" {
			x-- // the cell before the closing mark is the number
		}
		m.click(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: 1})
		if !m.pathnav.Open() {
			t.Fatalf("the counter %s opened no list: %q", side, rows[1])
		}
		m.refresh()
		if view := ansi.Strip(m.view); !strings.Contains(view, "Overview") || !strings.Contains(view, "Pickers") {
			t.Errorf("the list lacks the areas:\n%s", view)
		}
		m.pathnav.Close()
		m.refresh()
	}
	m.click(tea.MouseClickMsg{Button: tea.MouseLeft, X: 2, Y: 1})
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.pathnav.Open() || m.area == "dialogs" || m.zone != tui.ZoneTabs {
		t.Errorf("the choice did not open the next area on the tab line: area %q, zone %q, open %v", m.area, m.zone, m.pathnav.Open())
	}
}
