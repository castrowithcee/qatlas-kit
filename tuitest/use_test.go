package tuitest

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

const (
	actWeigh tui.ActionID = "weigh"
	actSort  tui.ActionID = "sort"
	actUp    tui.ActionID = "up"
	actDown  tui.ActionID = "down"
	actEnter tui.ActionID = "enter"
)

func keeperTexts() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {"weigh": "weigh", "weigh.explain": "Weighs the hive.", "sort": "sort", "sort.explain": "Sorts the hives."},
		i18n.German:  {"weigh": "wiegen", "weigh.explain": "Wiegt die Beute.", "sort": "sortieren", "sort.explain": "Sortiert die Beuten."},
	}
}

// keeper is an invented tool with the standard keys, a page with two actions of its own, and windows over it.
type keeper struct {
	w, h   int
	keys   *tui.Keymap
	text   tui.Translator
	color  bool
	window string
	over   *tui.ActionOverview
	weighs int
	sorts  int
	theme  string
	typing bool
	// hints are the actions the tool names and unclickable those without a target; label is one all of them share.
	hints       []tui.ActionID
	unclickable []tui.ActionID
	label       tui.TextID
	// on takes a message before the tool does, to break a rule.
	on func(k *keeper, msg tea.Msg) (cmd tea.Cmd, done bool)
}

// keeperTable is the key table of the tool; change adapts it before it is checked.
func keeperTable(change func([]tui.Action) []tui.Action) *tui.Keymap {
	var table []tui.Action
	for _, a := range tui.StandardActions() {
		if slices.Contains(standards, a.ID) || a.ID == tui.ActionForceQuit || a.ID == tui.ActionSearch {
			table = append(table, a)
		}
	}
	table = append(table,
		tui.Action{ID: actWeigh, Level: tui.LevelLetter, DefaultKeys: []string{"w"}, Help: "weigh", Explain: "weigh.explain"},
		// s and t are keys the kit suggests for something else.
		tui.Action{ID: actSort, Level: tui.LevelLetter, DefaultKeys: []string{"s"}, Help: "sort", Explain: "sort.explain"},
		tui.Action{ID: actUp, Level: tui.LevelMove, DefaultKeys: []string{"up"}, Help: tui.TextKeyUp, Explain: tui.TextExplainMenu},
		tui.Action{ID: actDown, Level: tui.LevelMove, DefaultKeys: []string{"down"}, Help: tui.TextKeyDown, Explain: tui.TextExplainMenu},
		tui.Action{ID: actEnter, Level: tui.LevelMove, DefaultKeys: []string{"enter"}, Help: tui.TextKeyEnter, Explain: tui.TextExplainMenu})
	if change != nil {
		table = change(table)
	}
	keys, err := tui.NewKeymap(table, tui.CharsetUnicode)
	if err != nil {
		panic(err)
	}
	return keys
}

func (k *keeper) Init() tea.Cmd { return nil }

func (k *keeper) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		k.w, k.h = size.Width, size.Height
	}
	if k.on != nil {
		if cmd, done := k.on(k, msg); done {
			return k, cmd
		}
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if id, ok := k.keys.Match(msg, k.input()); ok {
			return k, k.run(id)
		}
	case tea.MouseClickMsg:
		if r := k.mouse().Handle(msg); r.Action != "" {
			return k, k.run(r.Action)
		}
	}
	return k, nil
}

func (k *keeper) input() tui.InputFocus {
	if k.typing && k.over == nil {
		return tui.InputText
	}
	return tui.InputNavigation
}

func (k *keeper) run(id tui.ActionID) tea.Cmd {
	open := func(name string) {
		if k.window == name {
			name = "page"
		}
		k.window, k.over = name, nil
	}
	if k.window != "page" && !slices.Contains([]tui.ActionID{tui.ActionBack, tui.ActionHelp, tui.ActionHelpF9, tui.ActionActions, tui.ActionActionsF4}, id) {
		return nil
	}
	switch id {
	case tui.ActionHelp, tui.ActionHelpF9:
		open("help")
	case tui.ActionCommand:
		open("commands")
	case tui.ActionMenu:
		open("menu")
	case tui.ActionActions, tui.ActionActionsF4:
		open("actions")
		var err error
		k.over, err = tui.NewActionOverview(tui.ActionOverviewSpec{Screen: []tui.ActionOverviewRow{{Action: actWeigh}, {Action: actSort}}, Keys: tui.ActionOverviewKeys{
			Up: actUp, Down: actDown, Enter: actEnter, Search: tui.ActionSearch, Back: tui.ActionBack, Overview: tui.ActionActions}}, k.keys, k.text)
		if err != nil {
			panic(err)
		}
	case tui.ActionBack:
		k.window, k.over = "page", nil
	case tui.ActionQuit:
		return tea.Quit
	case actWeigh:
		k.weighs++
	case actSort:
		k.sorts++
	}
	return nil
}

func (k *keeper) targets() []tui.Target {
	var out []tui.Target
	for i, id := range k.hints {
		if !slices.Contains(k.unclickable, id) {
			out = append(out, tui.Target{Rect: tui.Rect{X: 3 * i, Y: k.h - 1, Width: 2, Height: 1}, Action: id})
		}
	}
	return append(out, tui.Target{Rect: tui.Rect{Width: 5, Height: 1}, Item: "logo"})
}

func (k *keeper) mouse() *tui.MouseMap { return tui.NewMouseMap(k.targets(), true, nil) }

func (k *keeper) View() tea.View {
	name := "Hives"
	if k.color {
		name = "\x1b[33mHives\x1b[m"
	}
	lines := make([]string, k.h)
	lines[0], lines[1], lines[2] = name+" "+k.theme, k.window, fmt.Sprintf("weighed %d, sorted %d", k.weighs, k.sorts)
	return tea.NewView(strings.Join(lines, "\n"))
}

// keeperScreen opens the tool on its page after build changed it.
func keeperScreen(id string, build func(k *keeper)) Screen {
	return Screen{ID: id, Open: func(t testing.TB, env Env) *Program {
		k := &keeper{keys: keeperTable(nil), window: "page", color: !env.ColorProfile().Colorless(),
			hints: []tui.ActionID{actWeigh, tui.ActionHelp, tui.ActionQuit}}
		if build != nil {
			build(k)
		}
		var err error
		if k.text, err = tui.NewTranslator(env.Language, keeperTexts(), k.keys); err != nil {
			t.Fatal(err)
		}
		return Start(t, k, env, keeperOptions())
	}}
}

func keeperOptions() Options {
	return Options{
		Mouse: func(m tea.Model) *tui.MouseMap { return m.(*keeper).mouse() },
		Keys:  func(m tea.Model) *tui.Keymap { return m.(*keeper).keys },
		Hints: func(m tea.Model) []tui.Hint {
			var hints []tui.Hint
			for _, id := range m.(*keeper).hints {
				label := m.(*keeper).label
				if label == "" {
					label = tui.TextID(id)
				}
				hints = append(hints, tui.Hint{Action: id, Label: label})
			}
			return hints
		},
		Input:    func(m tea.Model) tui.InputFocus { return m.(*keeper).input() },
		Overview: func(m tea.Model) *tui.ActionOverview { return m.(*keeper).over },
		Look:     func(m tea.Model) string { return m.(*keeper).theme },
	}
}

func keeperApp(screens ...Screen) App {
	return App{Screens: screens, Languages: []i18n.Lang{i18n.English, i18n.German}, Width: 30, Height: 10, Catalogs: keeperTexts()}
}

// isKey reports whether msg is one of the named keys.
func isKey(msg tea.Msg, names ...string) bool {
	key, ok := msg.(tea.KeyPressMsg)
	return ok && slices.Contains(names, tui.KeyName(key))
}

// wantAtBothSizes is wantOnly for a finding of a screen at the smallest and at the roomy size.
func wantAtBothSizes(t *testing.T, got []string, parts ...string) {
	t.Helper()
	if len(got) != 2 {
		t.Fatalf("%d problems, want two with %q:\n%s", len(got), parts, strings.Join(got, "\n"))
	}
	wantOnly(t, got[1:], append(parts, " at 400x24 en")...)
	wantOnly(t, got[:1], append(parts, " at 30x10 en")...)
}

func TestAToolThatKeepsItsOwnKeysPasses(t *testing.T) {
	window := keeperScreen("hives/help", func(k *keeper) { k.window, k.hints = "help", []tui.ActionID{tui.ActionBack} })
	window.Window = true
	typing := keeperScreen("hives/name", func(k *keeper) { k.typing, k.hints = true, []tui.ActionID{tui.ActionHelpF9} })
	if got := problemsOf(t, keeperApp(keeperScreen("hives", nil), window, typing)); len(got) != 0 {
		t.Errorf("problems:\n%s", strings.Join(got, "\n"))
	}
}

func TestAKeyThatDoesNothingIsReported(t *testing.T) {
	dead := func(key string) func(*keeper) {
		return func(k *keeper) { k.on = func(_ *keeper, msg tea.Msg) (tea.Cmd, bool) { return nil, isKey(msg, key) } }
	}
	got := problemsOf(t, keeperApp(keeperScreen("hives", dead("w"))))
	// The click on the hint still acts, so it differs from its key as well.
	if len(got) != 4 {
		t.Fatalf("%d problems, want 4:\n%s", len(got), strings.Join(got, "\n"))
	}
	wantAtBothSizes(t, slices.DeleteFunc(slices.Clone(got), func(p string) bool { return strings.Contains(p, "rule mouse") }),
		"hives", `rule key: "weigh"`, `the key "w" in a hint`)
	wantAtBothSizes(t, problemsOf(t, keeperApp(keeperScreen("hives", dead("s")))), "hives", `rule key: "sort"`, `the key "s" in the action overview`)
}

// sortsAfterWeighing is a tool whose sort key acts only once something was weighed.
func sortsAfterWeighing(weighs int, key bool) func(*keeper) {
	return func(k *keeper) {
		k.weighs = weighs
		k.on = func(k *keeper, msg tea.Msg) (tea.Cmd, bool) {
			return nil, isKey(msg, "s") && k.weighs == 0 || !key && isKey(msg, "w")
		}
		if !key {
			k.hints = []tui.ActionID{tui.ActionHelp}
		}
	}
}

func TestAKeyThatNeedsAnotherStateIsNotDead(t *testing.T) {
	if got := problemsOf(t, keeperApp(keeperScreen("hives", sortsAfterWeighing(0, true)))); len(got) != 0 {
		t.Errorf("a key that acts after another one:\n%s", strings.Join(got, "\n"))
	}
	dead := func(p string) bool { return !strings.Contains(p, `"sort"`) }
	if got := slices.DeleteFunc(problemsOf(t, keeperApp(keeperScreen("hives", sortsAfterWeighing(0, false)))), dead); len(got) != 2 {
		t.Errorf("a key that acts in no state: %d problems:\n%s", len(got), strings.Join(got, "\n"))
	}
	both := keeperApp(keeperScreen("hives", sortsAfterWeighing(0, false)), keeperScreen("hives/weighed", sortsAfterWeighing(1, false)))
	if got := slices.DeleteFunc(problemsOf(t, both), dead); len(got) != 0 {
		t.Errorf("a key that acts in another state of the page:\n%s", strings.Join(got, "\n"))
	}
}

func TestADoubtAnotherScreenMayRefuteWaitsForIt(t *testing.T) {
	page := doubt{finding{Rule: RuleKey, Item: "sort", Env: Env{Screen: "hives"}}, []string{"a", "b"}}
	window := doubt{finding{Rule: RuleKey, Item: "copy", Env: Env{Screen: "hives/log"}}, []string{"c"}}
	u := &uses{worked: map[string]bool{}, doubts: []doubt{page, window}}
	if found, undecided := u.open(false); len(found) != 1 || found[0].Item != "copy" || len(undecided) != 1 {
		t.Errorf("found %v, undecided %v", found, undecided)
	}
	if found, undecided := u.open(true); len(found) != 2 || len(undecided) != 0 {
		t.Errorf("found %v, undecided %v", found, undecided)
	}
	a := keeperApp(keeperScreen("hives", nil))
	a.Exceptions = []Exception{{Rule: RuleKey, Screen: "hives", Item: "sort", Reason: "sorting comes next"}}
	if got := a.problems(nil, []finding{page.finding}, map[string]bool{"hives": true}); len(got) != 0 {
		t.Errorf("an exception for something undecided is a problem: %q", got)
	}
}

func TestAKeyWithoutAClickTargetIsReported(t *testing.T) {
	got := problemsOf(t, keeperApp(keeperScreen("hives", func(k *keeper) { k.unclickable = []tui.ActionID{actWeigh} })))
	wantOnly(t, got, "hives at 400x24 en", `rule mouse: "weigh"`, "no place of it takes a click")
}

func TestHintsWithOneLabelShareAButton(t *testing.T) {
	got := problemsOf(t, keeperApp(keeperScreen("hives", func(k *keeper) { k.label, k.unclickable = "weigh", []tui.ActionID{actWeigh} })))
	if len(got) != 0 {
		t.Errorf("problems:\n%s", strings.Join(got, "\n"))
	}
}

func TestAClickThatDiffersFromItsKeyIsReported(t *testing.T) {
	got := problemsOf(t, keeperApp(keeperScreen("hives", func(k *keeper) {
		k.on = func(k *keeper, msg tea.Msg) (tea.Cmd, bool) {
			if click, ok := msg.(tea.MouseClickMsg); ok && k.mouse().Handle(click).Action == actWeigh {
				return k.run(actSort), true
			}
			return nil, false
		}
	})))
	wantAtBothSizes(t, got, "hives", `rule mouse: "weigh"`, `does not do what the key "w" does`, `"weighed 1, sorted 0" and "weighed 0, sorted 1"`)
}

func TestAButtonThatDoesNothingIsReported(t *testing.T) {
	got := problemsOf(t, keeperApp(keeperScreen("hives", func(k *keeper) { k.hints = append(k.hints, "unbound") })))
	wantAtBothSizes(t, got, `rule mouse: "unbound"`, "does nothing")
}

func TestAPanicIsReportedWithItsPlace(t *testing.T) {
	panics := func(on func(msg tea.Msg) bool, inCommand bool) App {
		return keeperApp(keeperScreen("hives", func(k *keeper) {
			k.on = func(_ *keeper, msg tea.Msg) (tea.Cmd, bool) {
				if !on(msg) {
					return nil, false
				}
				if inCommand {
					return func() tea.Msg { panic("no hive") }, true
				}
				panic("no hive")
			}
		}))
	}
	corner := func(msg tea.Msg) bool {
		click, ok := msg.(tea.MouseClickMsg)
		return ok && click.X == 29 && click.Y == 9
	}
	for _, inCommand := range []bool{false, true} {
		wantOnly(t, problemsOf(t, panics(corner, inCommand)), "hives at 30x10 en", "rule mouse", "column 30, line 10 panics: no hive")
		got := problemsOf(t, panics(func(msg tea.Msg) bool { return isKey(msg, "s") }, inCommand))
		wantAtBothSizes(t, got, `rule key: "sort"`, `the key "s" panics: no hive`)
	}
}

func TestAnActionWithoutItsTextsIsReported(t *testing.T) {
	a := keeperApp(keeperScreen("hives", nil))
	delete(a.Catalogs[i18n.German], "weigh.explain")
	wantOnly(t, problemsOf(t, a), "key table in de", `rule action: "weigh"`, "no sentence")
	a.Exceptions = []Exception{{Rule: RuleAction, Item: "weigh", Reason: "the translation comes with the next text round"}}
	if got := problemsOf(t, a); len(got) != 0 {
		t.Errorf("an exception of the key table:\n%s", strings.Join(got, "\n"))
	}
	a = keeperApp(keeperScreen("hives", nil))
	delete(a.Catalogs[i18n.English], "sort")
	wantOnly(t, problemsOf(t, a), "key table in en", `rule action: "sort"`, "no short name")
}

// helpOn is the tool with its help on another key.
func helpOn(key string) func(*keeper) {
	return func(k *keeper) {
		k.keys = keeperTable(func(table []tui.Action) []tui.Action {
			for i := range table {
				if table[i].ID == tui.ActionHelp {
					table[i].DefaultKeys = []string{key}
				}
			}
			return table
		})
	}
}

func TestADeviationFromTheStandardIsReportedOnceAndConfirmedWithAReason(t *testing.T) {
	a := keeperApp(keeperScreen("hives", helpOn("f3")), keeperScreen("harvest", helpOn("f3")))
	wantOnly(t, problemsOf(t, a), "key table", `rule standard: "help"`, `the standard key "?"`, "App.Deviations")

	a.Deviations = []Deviation{{Action: tui.ActionHelp, Key: "f3"}}
	wantOnly(t, problemsOf(t, a), `"help"`, "no reason")

	a.Deviations[0].Reason = "the question mark starts a note in this tool"
	if got := problemsOf(t, a); len(got) != 0 {
		t.Errorf("a confirmed deviation is a problem:\n%s", strings.Join(got, "\n"))
	}

	// The key chosen instead is checked like any other.
	a.Screens[1] = keeperScreen("harvest", func(k *keeper) {
		helpOn("f3")(k)
		k.hints = nil
		k.on = func(_ *keeper, msg tea.Msg) (tea.Cmd, bool) { return nil, isKey(msg, "f3") }
	})
	wantAtBothSizes(t, problemsOf(t, a), "harvest", `rule standard: "help"`, `the key "f3" does nothing here`)
}

func TestAToolWithoutAStandardActionConfirmsThat(t *testing.T) {
	without := func(k *keeper) {
		k.keys = keeperTable(func(table []tui.Action) []tui.Action {
			return slices.DeleteFunc(table, func(a tui.Action) bool { return a.ID == tui.ActionMenu })
		})
	}
	a := keeperApp(keeperScreen("hives", without))
	wantOnly(t, problemsOf(t, a), `rule standard: "menu"`)
	a.Deviations = []Deviation{{Action: tui.ActionMenu, Reason: "the tool has one area"}}
	if got := problemsOf(t, a); len(got) != 0 {
		t.Errorf("problems:\n%s", strings.Join(got, "\n"))
	}
}

func TestADeviationThatConfirmsNothingIsReported(t *testing.T) {
	for name, c := range map[string]struct {
		deviations []Deviation
		want       string
	}{
		"on the standard key": {[]Deviation{{Action: tui.ActionHelp, Key: "f3", Reason: "wanted"}}, "is none"},
		"standard key named":  {[]Deviation{{Action: tui.ActionMenu, Key: "m", Reason: "wanted"}}, "is none"},
		"no such rule":        {[]Deviation{{Action: tui.ActionTest, Key: "T", Reason: "wanted"}}, "names no action"},
	} {
		a := keeperApp(keeperScreen("hives", nil))
		a.Deviations = c.deviations
		if got := a.deviationProblems(keeperTable(nil)); len(got) != 1 || !strings.Contains(got[0], c.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
	a := keeperApp(keeperScreen("hives", helpOn("f3")))
	a.Deviations = []Deviation{{Action: tui.ActionHelp, Key: "f3", Reason: "wanted"}, {Action: tui.ActionHelp, Key: "f3", Reason: "wanted"}}
	wantOnly(t, problemsOf(t, a), "listed twice")
	a.Deviations = []Deviation{{Action: tui.ActionHelp, Key: "F3", Reason: "wanted"}}
	wantOnly(t, problemsOf(t, a), `"F3" is no key name`)
}

func TestAStandardKeyThatDoesNothingOnAScreenIsReported(t *testing.T) {
	dead := func(keys ...string) func(*keeper) {
		return func(k *keeper) {
			k.on = func(_ *keeper, msg tea.Msg) (tea.Cmd, bool) { return nil, isKey(msg, keys...) }
		}
	}
	for key, id := range map[string]tui.ActionID{":": tui.ActionCommand, "m": tui.ActionMenu, "k": tui.ActionActions, "f9": tui.ActionHelpF9} {
		wantAtBothSizes(t, problemsOf(t, keeperApp(keeperScreen("hives", nil), keeperScreen("harvest", dead(key)))),
			"harvest", fmt.Sprintf("rule standard: %q", id), fmt.Sprintf("the key %q does nothing here", key))
	}
	// Over a window f9 and f4 have to act, while the keys of a page need not.
	window := func(keys ...string) Screen {
		s := keeperScreen("hives/menu", func(k *keeper) {
			dead(keys...)(k)
			k.window, k.hints = "menu", nil
		})
		s.Window = true
		return s
	}
	if got := problemsOf(t, keeperApp(keeperScreen("hives", nil), window())); len(got) != 0 {
		t.Errorf("a window without the keys of a page:\n%s", strings.Join(got, "\n"))
	}
	for key, id := range map[string]tui.ActionID{"f9": tui.ActionHelpF9, "f4": tui.ActionActionsF4, "esc": tui.ActionBack} {
		got := problemsOf(t, keeperApp(keeperScreen("hives", nil), window(key)))
		wantAtBothSizes(t, got, "hives/menu", fmt.Sprintf("rule standard: %q", id))
	}
}

func TestEscThatDoesNotLeadBackIsReported(t *testing.T) {
	got := problemsOf(t, keeperApp(keeperScreen("hives", func(k *keeper) {
		k.on = func(k *keeper, msg tea.Msg) (tea.Cmd, bool) { return nil, isKey(msg, "esc") && k.window == "menu" }
	})))
	wantAtBothSizes(t, got, `rule standard: "back"`, `does not lead back from what "m" opens`)
}

func TestAThemeSwitchOutsideTheSettingsIsReported(t *testing.T) {
	switches := func(k *keeper) {
		k.keys = keeperTable(func(table []tui.Action) []tui.Action {
			return append(table, tui.Action{ID: "theme", Level: tui.LevelLetter, DefaultKeys: []string{"t"}, Help: "sort", Explain: "sort.explain"})
		})
		k.on = func(k *keeper, msg tea.Msg) (tea.Cmd, bool) {
			click, ok := msg.(tea.MouseClickMsg)
			if !isKey(msg, "t") && !(ok && click.Y == 0 && click.X < 5) {
				return nil, false
			}
			k.theme += "dark"
			return nil, true
		}
	}
	got := problemsOf(t, keeperApp(keeperScreen("hives", switches)))
	byKey := slices.DeleteFunc(slices.Clone(got), func(p string) bool { return strings.Contains(p, "column 1 of the header") })
	wantOnly(t, byKey, "hives at 30x10 en", `rule look: "t"`)
	if len(got) != 3 {
		t.Errorf("want the header at both sizes and the key once:\n%s", strings.Join(got, "\n"))
	}
	settings := keeperScreen("settings", switches)
	settings.Settings = true
	if got := problemsOf(t, keeperApp(settings)); len(got) != 0 {
		t.Errorf("the settings page:\n%s", strings.Join(got, "\n"))
	}
}

// A suggested action may be missing, sit on another key or lose its key to another action.
func TestSuggestedKeysAreNeverMentioned(t *testing.T) {
	a := keeperApp(keeperScreen("hives", func(k *keeper) {
		k.keys = keeperTable(func(table []tui.Action) []tui.Action {
			start := tui.SuggestedActions(map[tui.ActionID][]string{tui.ActionStart: nil})[0]
			start.DefaultKeys = []string{"g"}
			return append(table, start, tui.Action{ID: "label", Level: tui.LevelLetter, DefaultKeys: []string{"l"}, Help: "sort", Explain: "sort.explain"})
		})
	}))
	if got := problemsOf(t, a); len(got) != 0 {
		t.Errorf("problems:\n%s", strings.Join(got, "\n"))
	}
}

func TestAScreenThatOpensDifferentlyFails(t *testing.T) {
	opened := 0
	changing := keeperScreen("hives", func(k *keeper) { opened++; k.weighs = opened })
	got := failureOf(func(t testing.TB) { keeperApp(changing).use(t, changing) })
	if !strings.Contains(got, "opens differently each time") || !strings.Contains(got, `"weighed 1, sorted 0" and "weighed 2, sorted 0"`) {
		t.Errorf("failure %q", got)
	}
}

func TestCheckNamesAMissingOption(t *testing.T) {
	for name, drop := range map[string]func(*Options){
		"Mouse": func(o *Options) { o.Mouse = nil }, "Keys": func(o *Options) { o.Keys = nil }, "Hints": func(o *Options) { o.Hints = nil },
		"Input": func(o *Options) { o.Input = nil }, "Look": func(o *Options) { o.Look = nil }, "Overview": func(o *Options) { o.Overview = nil },
	} {
		s := keeperScreen("hives", nil)
		open := s.Open
		s.Open = func(t testing.TB, env Env) *Program {
			p := open(t, env)
			drop(&p.opts)
			return p
		}
		if got := failureOf(func(t testing.TB) { keeperApp(s).use(t, s) }); !strings.Contains(got, "Check needs Options."+name) {
			t.Errorf("%s: failure %q", name, got)
		}
	}
}

// A key that only hands something over, such as a copy, acts although the picture stays.
func TestACommandCountsAsAnEffect(t *testing.T) {
	got := problemsOf(t, keeperApp(keeperScreen("hives", func(k *keeper) {
		k.on = func(k *keeper, msg tea.Msg) (tea.Cmd, bool) {
			if isKey(msg, "s") {
				return after(time.Microsecond, "copied"), true
			}
			return nil, false
		}
	})))
	if len(got) != 0 {
		t.Errorf("problems:\n%s", strings.Join(got, "\n"))
	}
}
