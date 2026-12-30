package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tuitest"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// startScreen starts the demo with the open tab, its section and the focus set by place, then presses keys.
func startScreen(place func(*model), pressed ...string) func(testing.TB, tuitest.Env) *tuitest.Program {
	return func(t testing.TB, env tuitest.Env) *tuitest.Program {
		t.Helper()
		prefs := uiprefs.Default(schema())
		prefs.Language, prefs.Navigation = uiprefs.LanguageEnglish, uiprefs.NavigationTabs // the sidebar has screens of its own
		if env.Language == i18n.German {
			prefs.Language = uiprefs.LanguageGerman
		}
		root, err := newSampleRoot()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(root) })
		m, err := newModel(prefs, env.ColorProfile(), tui.DetectCharsetMode(env.Environ), env.Environ, root, sampleToday)
		if err != nil {
			t.Fatal(err)
		}
		m.quick = true
		place(m)
		p := tuitest.Start(t, m, env, tuitest.Options{
			Mouse: func(m tea.Model) *tui.MouseMap { return m.(*model).mouse },
			Keys:  func(m tea.Model) *tui.Keymap { return m.(*model).pageKeys() },
			Hints: func(m tea.Model) []tui.Hint { return shownHints(m.(*model)) },
			Input: func(m tea.Model) tui.InputFocus { return shownInput(m.(*model)) },
			Look:  func(m tea.Model) string { return m.(*model).prefs.Theme + " " + m.(*model).prefs.Language },
			State: func(m tea.Model) string { return stateOf(m.(*model)) },
			Overview: func(m tea.Model) *tui.ActionOverview {
				o, _ := m.(*model).windows.Top().(*tui.ActionOverview)
				return o
			},
			Attach: func(send func(tea.Msg)) { m.send = send },
			Ticks: func(msg tea.Msg) bool {
				switch msg.(type) {
				case animationTick, workTick, gardenTick, toastTick:
					return true
				}
				return false
			},
		})
		p.Press(pressed...)
		return p
	}
}

// shownHints are the hints of the window on top, else those of the footer.
func shownHints(m *model) []tui.Hint {
	if top, ok := m.windows.Top().(interface{ Hints() []tui.Hint }); ok {
		return top.Hints()
	}
	return m.footerHints()
}

// fileTime is the time of a sample file, which the start of the program sets.
var fileTime = regexp.MustCompile(`\d{4}-\d{2}-\d{2} \d{2}:\d{2}`)

// digits change from start to start in the path of the folder of the snippets.
var digits = regexp.MustCompile(`[0-9]`)

// stateOf is the picture without the times of the sample files and without the line of the Mouse tab that tells
// where the last click was.
func stateOf(m *model) string {
	prefix, _, _ := strings.Cut(m.text.Lookup(textMouseLast, 0, 0, ""), " ")
	base := m.base
	if m.sourcesShown() {
		base = digits.ReplaceAllString(ansi.Strip(base), "0")
	}
	return strings.Join(slices.DeleteFunc(strings.Split(fileTime.ReplaceAllString(base, "<time>"), "\n"), func(line string) bool {
		return strings.HasPrefix(ansi.Strip(line), prefix+" ")
	}), "\n")
}

// shownInput is the input focus of the window on top, else that of the tab.
func shownInput(m *model) tui.InputFocus {
	if !m.windows.Active() {
		return m.input()
	}
	if top, ok := m.windows.Top().(interface{ Input() tui.InputFocus }); ok {
		return top.Input()
	}
	return tui.InputNavigation
}

// onTab opens a tab with the focus on zone, empty for the line of the navigation.
func onTab(area tui.AreaID, tab tui.TabID, section tui.NavSectionID, zone tui.FocusZone) func(*model) {
	return func(m *model) {
		m.openArea(area)
		m.tabs[area] = tab
		if section != "" {
			m.sections[blockKey{area, tab}] = section
		}
		if m.zone = zone; zone == "" {
			m.zone = m.top()
		}
	}
}

// demoScreens are every tab and section of the demo and every window that opens over them.
func demoScreens() []tuitest.Screen {
	var screens []tuitest.Screen
	for _, g := range groups() {
		if g.area.ID == settingsArea {
			screens = append(screens, tuitest.Screen{ID: "settings/page", Open: startScreen(onSettingsPage(""))})
			continue
		}
		for _, tab := range g.area.Tabs {
			id := string(g.area.ID) + "/" + string(tab.ID)
			if len(tab.Sections) == 0 {
				screens = append(screens, tuitest.Screen{ID: id, Open: startScreen(onTab(g.area.ID, tab.ID, "", ""))})
			}
			for _, s := range tab.Sections {
				screens = append(screens, tuitest.Screen{ID: id + "/" + string(s.ID), Open: startScreen(onTab(g.area.ID, tab.ID, s.ID, ""))})
			}
		}
	}
	// The work area of a tab in a state that gives more of its keys something to do.
	state := func(id string, area tui.AreaID, tab tui.TabID, zone tui.FocusZone, pressed ...string) {
		screens = append(screens, tuitest.Screen{ID: string(area) + "/" + string(tab) + "/" + id, Open: startScreen(onTab(area, tab, "", zone), pressed...)})
	}
	state("search", "views", "text", tui.ZoneRows, "/", "e", "enter")
	state("search", "views", "markdown", tui.ZoneRows, "/", "e", "enter")
	state("link", "views", "markdown", tui.ZoneRows, ">")
	state("search", "views", "log", tui.ZoneRows, "/", "e", "enter")
	state("selected", "views", "editor", tui.ZoneRows, "x", "alt+a")
	state("undone", "views", "editor", tui.ZoneRows, "x", "alt+z")
	state("find", "views", "editor", tui.ZoneRows, "alt+s", "e")
	state("source", "views", "formatted", tui.ZoneRows, "alt+m")
	state("undone", "views", "formatted", tui.ZoneRows, "x", "alt+z")
	state("find", "views", "formatted", tui.ZoneRows, "alt+s", "e")
	state("selected", "pickers", "files", tui.ZoneRows, "space", "end", "g")
	state("ticked", "lists", "ticks", tui.ZoneRows, "space")
	screens = append(screens,
		tuitest.Screen{ID: "settings/page/sources", Open: startScreen(onSettingsPage(sectionSources))},
		tuitest.Screen{ID: "settings/page/sources/connect", Open: startScreen(onSettingsPage(sectionSources), "enter")})
	// The sidebar, with the focus on it and on the button of the content. Over the content it takes every key,
	// which its own tests cover.
	for id, zone := range map[string]tui.FocusZone{"sidebar/focused": "", "sidebar/content": tui.ZoneRows} {
		screens = append(screens, tuitest.Screen{ID: id, Open: startScreen(func(m *model) {
			m.prefs.Navigation = uiprefs.NavigationSidebar
			onTab("dialogs", "question", "", zone)(m)
		})})
	}
	window := func(id string, area tui.AreaID, tab tui.TabID, zone tui.FocusZone, pressed ...string) {
		screens = append(screens, tuitest.Screen{ID: "window/" + id, Open: startScreen(onTab(area, tab, "", zone), pressed...)})
	}
	screens = append(screens, tuitest.Screen{ID: "window/settings", Open: startScreen(func(m *model) { m.goSettings(sectionShared) })})
	window("question", "dialogs", "question", "", "a")
	window("input", "dialogs", "input", "", "r")
	window("notice", "dialogs", "notice", "", "o")
	window("explanation", "overview", "about", "", "i")
	window("command-line", "overview", "about", "", ":")
	window("menu", "overview", "about", "", "m")
	window("help", "overview", "about", "", "?")
	window("actions", "overview", "about", "", "k")
	window("beds", "pickers", "choose", "", "p")
	window("suggestions", "pickers", "suggest", "", "s")
	window("sample-name", "overview", "sample", tui.ZoneRows, "n")
	window("sample-log", "overview", "sample", tui.ZoneRows, "l")
	window("sample-delete", "overview", "sample", tui.ZoneRows, "d")
	window("documents", "views", "docs", tui.ZoneDocTabs, "enter")
	window("unsaved", "views", "docs", tui.ZoneDocTabs, "right", "ctrl+]")
	window("reveal", "views", "text", tui.ZoneRows, "V")
	window("period", "views", "log", tui.ZoneRows, "T")
	window("leave", "forms", "long", tui.ZoneForm, "x", "esc")
	screens = append(screens, tuitest.Screen{ID: "window/context-menu", Open: func(t testing.TB, env tuitest.Env) *tuitest.Program {
		p := startScreen(onTab("frame", "mouse", "", ""))(t, env)
		for y := range 60 {
			if p.Mouse().Hit(4, y).Item == itemCount {
				p.Send(tea.MouseClickMsg{X: 4, Y: y, Button: tea.MouseRight})
				break
			}
		}
		return p
	}})
	screens = append(screens, tuitest.Screen{ID: "window/repair", Open: func(t testing.TB, env tuitest.Env) *tuitest.Program {
		p := startScreen(onTab("overview", "about", "", ""), append(strings.Split(":doctor", ""), "enter", "home")...)(t, env)
		for range 10 {
			if f, ok := p.Model().(*model).doctor().view.Selected(); ok && f.Check == "service" {
				p.Press("F")
				return p
			}
			p.Press("down")
		}
		t.Fatal("the finding to repair cannot be marked")
		return nil
	}})
	for i, s := range screens {
		if strings.HasPrefix(s.ID, "window/") {
			screens[i].Window = true
			screens[i].Open = func(t testing.TB, env tuitest.Env) *tuitest.Program {
				t.Helper()
				p := s.Open(t, env)
				if !p.Model().(*model).windows.Active() {
					t.Fatalf("%s: no window opened", env)
				}
				return p
			}
		}
	}
	return screens
}

func TestScreens(t *testing.T) {
	// Every form needs a key to save and one to toggle, so the overview of a tab with a form lists both.
	var exceptions []tuitest.Exception
	except := func(screen, reason string, actions ...tui.ActionID) {
		for _, action := range actions {
			exceptions = append(exceptions, tuitest.Exception{Rule: tuitest.RuleKey, Screen: screen, Item: string(action), Reason: reason})
		}
	}
	except("views/log", "both keys belong to the form in the window of the period", tui.ActionSave, actToggle)
	except("views/log/search", "both keys belong to the form in the window of the period", tui.ActionSave, actToggle)
	tuitest.Check(t, tuitest.App{Screens: demoScreens(), Languages: []i18n.Lang{i18n.English, i18n.German}, Width: minWidth, Height: minHeight,
		Catalogs: catalog(), Exceptions: exceptions})
}
