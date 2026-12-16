package main

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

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
		prefs.Language = uiprefs.LanguageEnglish
		if env.Language == i18n.German {
			prefs.Language = uiprefs.LanguageGerman
		}
		root, err := newSampleRoot()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(root) })
		m, err := newModel(prefs, env.ColorProfile(), tui.DetectCharsetMode(env.Environ), root, sampleToday)
		if err != nil {
			t.Fatal(err)
		}
		place(m)
		p := tuitest.Start(t, m, env, tuitest.Options{
			Mouse:  func(m tea.Model) *tui.MouseMap { return m.(*model).mouse },
			Keys:   func(m tea.Model) *tui.Keymap { return m.(*model).pageKeys() },
			Hints:  func(m tea.Model) []tui.Hint { return shownHints(m.(*model)) },
			Attach: func(send func(tea.Msg)) { m.send = send },
			Ticks: func(msg tea.Msg) bool {
				switch msg.(type) {
				case animationTick, workTick, gardenTick:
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
	window := func(id string, area tui.AreaID, tab tui.TabID, zone tui.FocusZone, pressed ...string) {
		screens = append(screens, tuitest.Screen{ID: "window/" + id, Open: startScreen(onTab(area, tab, "", zone), pressed...)})
	}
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
	window("leave", "settings", "page", tui.ZoneForm, "right", "esc")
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
	tuitest.Check(t, tuitest.App{Screens: demoScreens(), Languages: []i18n.Lang{i18n.English, i18n.German}, Width: minWidth, Height: minHeight})
}
