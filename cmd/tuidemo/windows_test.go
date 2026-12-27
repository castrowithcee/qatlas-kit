package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// The names of what can stand on top of the screen, empty for nothing; a dialog goes by its title.
const (
	topHelp     = "help"
	topOverview = "overview"
	topExplain  = "explanation"
	topCommands = "command line"
	topPath     = "path"
	topPick     = "list"
	topDocs     = "documents"
	topPeriod   = "period"
	topFilters  = "filters"
)

// closeAll leaves whatever stands over the screen by esc.
func closeAll(m *model) {
	for range 10 {
		if m.windows.Active() {
			m.handle(tea.KeyPressMsg{Code: tea.KeyEscape})
		}
	}
}

// topOf names what stands on top of the screen.
func topOf(m *model) string {
	switch part := m.windows.Top().(type) {
	case nil:
		return ""
	case *tui.Help:
		return topHelp
	case *tui.ActionOverview:
		return topOverview
	case *tui.Explanation:
		return topExplain
	case *tui.CommandLine:
		return topCommands
	case *tui.PathNav:
		return topPath
	case *tui.List:
		return topPick
	case *tui.DocTabs:
		return topDocs
	case *tui.LogView:
		return topPeriod
	case *tui.FilterBar:
		return topFilters
	case *tui.Dialog:
		view, _, _ := part.Overlay(m.styles, "", 100, 40, tui.Rect{Width: 100, Height: 40})
		for _, id := range []tui.TextID{textAskTitle, textRenameTitle, textNoticeTitle, textSuggestTitle, textRevealTitle, textDocCloseTitle,
			tui.TextLeaveTitle, doctorview.TextRepairTitle, textGardenNewTitle, textGardenEditTitle, textGardenRenameTitle, textGardenDeleteTitle,
			textGardenApproveAllTitle, textGardenApproveTitle, textGardenLogTitle} {
			if strings.Contains(ansi.Strip(view), " "+m.text.Lookup(id)+" ") {
				return string(id)
			}
		}
	}
	return "unknown"
}

// windowOpeners open every window of the demo that is no help and no overview, each by the keys or the action
// that lead to it.
func windowOpeners() map[string]func(t *testing.T, m *model) {
	on := func(area tui.AreaID, tab tui.TabID, zone tui.FocusZone, pressed ...string) func(*testing.T, *model) {
		return func(t *testing.T, m *model) {
			m.openArea(area)
			m.tabs[area], m.zone = tab, zone
			m.refresh()
			pressNamed(t, m, pressed...)
		}
	}
	doctorOn := func(t *testing.T, m *model) {
		openByCommand(m)
		mark(t, m, "service")
		keys(m, "F")
	}
	return map[string]func(*testing.T, *model){
		"question":     on("dialogs", "question", tui.ZoneTabs, "a"),
		"input":        on("dialogs", "input", tui.ZoneTabs, "r"),
		"notice":       on("dialogs", "notice", tui.ZoneTabs, "o"),
		"explanation":  on("overview", "about", tui.ZoneTabs, "i"),
		"command line": on("overview", "about", tui.ZoneTabs, ":"),
		"menu":         on("overview", "about", tui.ZoneTabs, "m"),
		"beds":         on("pickers", "choose", tui.ZoneTabs, "p"),
		"suggestions":  on("pickers", "suggest", tui.ZoneTabs, "s"),
		"sample name":  on("overview", "sample", tui.ZoneRows, "n"),
		"sample log":   on("overview", "sample", tui.ZoneRows, "l"),
		"documents":    on("views", "docs", tui.ZoneDocTabs, "enter"),
		"unsaved":      on("views", "docs", tui.ZoneDocTabs, "right", "ctrl+]"),
		"reveal":       on("views", "text", tui.ZoneRows, "V"),
		"period":       on("views", "log", tui.ZoneRows, "T"),
		"leave":        on("forms", "long", tui.ZoneForm, "x", "esc"),
		"doctor":       doctorOn,
	}
}

// atEachSize opens every window at a common size and at the smallest the demo draws.
func atEachSize(t *testing.T, check func(t *testing.T, m *model)) {
	for _, size := range [][2]int{{100, 30}, {minWidth, minHeight}} {
		for name, open := range windowOpeners() {
			t.Run(fmt.Sprint(name, " ", size), func(t *testing.T) {
				m := testModel(t, uiprefs.IconsNone)
				open(t, m)
				m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
				if !m.windows.Active() {
					t.Fatalf("nothing opened:\n%s", ansi.Strip(m.view))
				}
				check(t, m)
			})
		}
	}
}

func pressNamed(t *testing.T, m *model, names ...string) {
	t.Helper()
	for _, name := range names {
		m.Update(keyNamed(t, name))
	}
}

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	switch msg := cmd().(type) {
	case tea.QuitMsg:
		return true
	case tea.BatchMsg:
		return slices.ContainsFunc(msg, isQuit)
	}
	return false
}

func TestHelpAndOverviewOpenOverEveryWindowAndCloseBackToIt(t *testing.T) {
	f9 := tea.KeyPressMsg{Code: tea.KeyF9}
	atEachSize(t, func(t *testing.T, m *model) {
		part, view := m.windows.Top(), m.view
		for _, over := range []struct {
			key  tea.KeyPressMsg
			want string
		}{{f9, topHelp}, {f4Key, topOverview}} {
			for _, shut := range []tea.KeyPressMsg{over.key, {Code: tea.KeyEscape}} {
				m.Update(over.key)
				if topOf(m) != over.want {
					t.Fatalf("%s opens %q, want %q", over.key, topOf(m), over.want)
				}
				m.Update(shut)
				if m.windows.Top() != part || m.view != view {
					t.Errorf("%s leaves %q and another screen:\n%s", shut, topOf(m), ansi.Strip(m.view))
				}
			}
		}
	})
}

func TestCtrlCQuitsOverEveryWindowAndItsHelp(t *testing.T) {
	ctrlC := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	atEachSize(t, func(t *testing.T, m *model) {
		if !isQuit(m.handle(ctrlC)) {
			// The window takes text, where nothing quits, and esc leads out of it.
			m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
			if !isQuit(m.handle(ctrlC)) {
				t.Error("ctrl+c does not quit over the window, also after esc")
			}
			return
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyF9})
		if !isQuit(m.handle(ctrlC)) {
			t.Error("ctrl+c does not quit over its help")
		}
	})
}

// The overview over a window names no action of the tab behind, whose key then does nothing either.
func TestTheOverviewOverAWindowLeavesTheTabAlone(t *testing.T) {
	atEachSize(t, func(t *testing.T, m *model) {
		own := m.windows.Top().(interface{ Hints() []tui.Hint }).Hints()
		area, tab, count := m.area, m.tab(), m.count
		m.Update(f4Key)
		o := m.windows.Top().(*tui.ActionOverview)
		for range 30 {
			a, ok := o.Selected()
			if !ok {
				t.Fatal("the overview is empty")
			}
			if a != actHelp && a != actBack && a != actCommands && !slices.ContainsFunc(own, func(h tui.Hint) bool { return h.Action == a }) {
				t.Errorf("the overview lists %s, which is not of the window", a)
			}
			m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		}
		for name, action := range map[string]tui.ActionID{"q": actQuit, ":": actCmdF8, "m": actMenu, "i": actInfo, "R": tui.ActionReload, "f": actFilter} {
			if slices.ContainsFunc(own, func(h tui.Hint) bool { return h.Action == action }) {
				continue
			}
			if cmd := m.handle(keyNamed(t, name)); isQuit(cmd) {
				t.Errorf("%s quits", name)
			}
		}
		if m.windows.Top() != o || m.area != area || m.tab() != tab || m.count != count {
			t.Errorf("a key of the tab acted: %q is open on %s/%s", topOf(m), m.area, m.tab())
		}
	})
}

// What was typed into a dialog and into a form survives the help and the overview, and their rows act there.
func TestInputSurvivesHelpAndOverview(t *testing.T) {
	for _, size := range [][2]int{{100, 30}, {minWidth, minHeight}} {
		m := testModel(t, uiprefs.IconsNone)
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		windowOpeners()["input"](t, m)
		d := m.windows.Top().(*tui.Dialog)
		was := d.Value()
		pressNamed(t, m, "X", "f9", "esc", "f4", "esc", "Y")
		if d.Value() != was+"XY" {
			t.Errorf("%v: the dialog holds %q, want %q", size, d.Value(), was+"XY")
		}
		choose(t, m, actEnter)
		if m.windows.Active() || m.journalName() != was+"XY" {
			t.Errorf("%v: the enter row left %q open, name %q", size, topOf(m), m.journalName())
		}

		windowOpeners()["period"](t, m)
		pressNamed(t, m, "space", "down", "enter", "tab", "5", "f9", "down", "esc", "f4", "esc")
		choose(t, m, tui.ActionSave)
		if f := m.live().(*logBlock).view.Filter(); f.Kind != tui.LogFilterLast || f.Count != 15 || m.windows.Active() {
			t.Errorf("%v: the save row applied %+v, %q is open", size, f, topOf(m))
		}
	}
}

// choose opens the overview over the window on top and runs the row of id.
func choose(t *testing.T, m *model, id tui.ActionID) {
	t.Helper()
	m.Update(f4Key)
	o := m.windows.Top().(*tui.ActionOverview)
	for range 30 {
		if a, _ := o.Selected(); a == id {
			m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			return
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	t.Fatalf("no row of %s", id)
}

func TestTheHelpOverTheDoctorQuestionShowsItsPage(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	windowOpeners()["doctor"](t, m)
	m.Update(tea.KeyPressMsg{Code: tea.KeyF9})
	if topic, page := m.windows.Top().(*tui.Help).Page(); topic != doctorview.ScreenID || page != "index" {
		t.Errorf("the help opens %s/%s", topic, page)
	}
}

// A bar too narrow for its fields opens them as a window, over the screen where it fits and else in the workspace.
func TestNarrowFilterBarOpensAWindow(t *testing.T) {
	for _, width := range []int{minWidth + 4, minWidth} {
		m := testModel(t, uiprefs.IconsNone)
		m.setLook(tui.FieldsFramed) // the flat bar cuts its values short and opens no window at these widths
		m.Update(tea.WindowSizeMsg{Width: width, Height: 20})
		m.openArea("lists")
		m.zone = tui.ZoneRows
		m.refresh()
		pressNamed(t, m, "/", "i", "enter", "f", "enter") // a typed search takes the room of the fields
		if topOf(m) != topFilters {
			t.Fatalf("%d cells: enter opens %q:\n%s", width, topOf(m), ansi.Strip(m.view))
		}
		if framed := strings.Contains(ansi.Strip(m.view), " Filter ═"); framed != (width > minWidth) {
			t.Errorf("%d cells: over the screen %v:\n%s", width, framed, ansi.Strip(m.view))
		}
		pressNamed(t, m, "f9", "esc", "f4", "esc", "down", "right", "enter")
		b := m.live().(*listBlock)
		b.list.SetFilter("")
		if m.windows.Active() || b.bar.Value("water") != "recent" || len(b.list.Shown()) == len(b.items) {
			t.Errorf("%d cells: the filter is %q with %d entries, %q is open", width, b.bar.Value("water"), len(b.list.Shown()), topOf(m))
		}
	}
}

// A command that changes the language runs from a window and leaves the next ones in the new language.
func TestWindowsFollowTheLanguage(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.openCommandLine()
	for _, r := range "do language" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.windows.Active() || m.prefs.Language != uiprefs.LanguageGerman {
		t.Fatalf("%q is open, language %q", topOf(m), m.prefs.Language)
	}
	windowOpeners()["input"](t, m)
	m.Update(f4Key)
	if plain := ansi.Strip(m.view); !strings.Contains(plain, "Dieser Bildschirm") {
		t.Errorf("the overview is not German:\n%s", plain)
	}
}
