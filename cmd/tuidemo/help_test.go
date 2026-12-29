package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

func TestHelpShowsThePageOfTheScreenInTheLanguageOfTheDemo(t *testing.T) {
	cases := []struct {
		area, tab, language, topic, page string
	}{
		{"overview", "about", uiprefs.LanguageEnglish, "start", "index"},
		{"frame", "mouse", uiprefs.LanguageEnglish, "controls", "mouse"},
		{"help", "commands", uiprefs.LanguageEnglish, "controls", "keys"},
		{"help", "help", uiprefs.LanguageEnglish, "controls", "index"},
		{"lists", "filter", uiprefs.LanguageEnglish, "start", "index"}, // no page: the first one
	}
	for _, c := range cases {
		m := testModel(t, uiprefs.IconsNone)
		m.openArea(tui.AreaID(c.area))
		m.tabs[tui.AreaID(c.area)] = tui.TabID(c.tab)
		m.openHelp()
		h, ok := m.windows.Top().(*tui.Help)
		if !ok {
			t.Fatalf("%s/%s: no help opened", c.area, c.tab)
		}
		if topic, page := h.Page(); topic != c.topic || page != c.page {
			t.Errorf("%s/%s: page %s/%s, want %s/%s", c.area, c.tab, topic, page, c.topic, c.page)
		}
	}
}

func TestHelpFollowsTheLanguageOfTheDemo(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.setLanguage(uiprefs.LanguageGerman)
	m.openHelp()
	view, _ := m.windows.Top().(*tui.Help).View(m.styles, 80, 24)
	if !strings.Contains(ansi.Strip(view), "Über die Werkbank") {
		t.Errorf("the help is not German:\n%s", ansi.Strip(view))
	}
}

func TestHelpAnswersToF9AndOpensFromAnywhere(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.Update(tea.KeyPressMsg{Code: tea.KeyF9})
	if topOf(m) != topHelp {
		t.Fatalf("f9 opens kind %q, want the help", topOf(m))
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyF9})
	if topOf(m) != "" {
		t.Error("f9 does not close the open help")
	}
	m.Update(tea.KeyPressMsg{Code: '?', Text: "?"})
	m.Update(tea.KeyPressMsg{Code: '?', Text: "?"})
	if topOf(m) != "" {
		t.Error("? does not close the open help")
	}
}

func TestHelpSearchTakesTextAndFindsPages(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.openHelp()
	m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	if focus := m.windows.Top().(*tui.Help).Input(); focus != tui.InputText {
		t.Fatalf("the focus after the search key is %v, want text", focus)
	}
	// Letters that are actions elsewhere, such as q for quit, are typed.
	for _, r := range "quit" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	if topOf(m) != topHelp {
		t.Fatal("a typed letter closed the help")
	}
	view, _ := m.windows.Top().(*tui.Help).View(m.styles, 80, 24)
	if plain := ansi.Strip(view); !strings.Contains(plain, "About the workbench") {
		t.Errorf("the search found no page for the word quit:\n%s", plain)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if focus := m.windows.Top().(*tui.Help).Input(); focus != tui.InputNavigation {
		t.Errorf("the focus after a hit opened is %v, want navigation", focus)
	}
	if topic, page := m.windows.Top().(*tui.Help).Page(); topic != "start" || page != "index" {
		t.Errorf("enter opened %s/%s", topic, page)
	}
}

// The help lists no keys. Its line to the action overview closes it and a click on it opens the overview.
func TestHelpPointsToTheActionOverviewAndAClickOpensIt(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	// Tall enough for the whole first page, whose last line leads to the overview.
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	m.Update(tea.KeyPressMsg{Code: '?', Text: "?"})
	if topOf(m) != topHelp {
		t.Fatalf("? opens kind %q, want the help", topOf(m))
	}
	plain := ansi.Strip(m.view)
	if !strings.Contains(plain, "All keys: ctrl+space/k/F4") || strings.Contains(plain, "This screen") || strings.Contains(plain, "Everywhere") {
		t.Errorf("the help has no line to the overview or still lists keys:\n%s", plain)
	}
	clickAction(t, m, tui.ActionActions)
	if topOf(m) != topOverview {
		t.Errorf("a click on the line opened kind %q, want the action overview", topOf(m))
	}
}
