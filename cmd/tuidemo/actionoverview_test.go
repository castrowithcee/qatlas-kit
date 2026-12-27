package main

import (
	"maps"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

func TestEveryActionOfTheTableHasASentenceInBothLanguages(t *testing.T) {
	cat := tui.ModuleCatalog()
	for lang, texts := range catalog() {
		maps.Copy(cat[lang], texts)
	}
	for _, a := range keyTable() {
		if a.Explain == "" {
			t.Errorf("%s has no sentence", a.ID)
			continue
		}
		for lang, texts := range cat {
			if texts[a.Explain] == "" {
				t.Errorf("%s: no %s text %s", a.ID, lang, a.Explain)
			}
		}
	}
}

// kKey and f4Key are the key presses of the two ways to the action overview.
var (
	kKey  = tea.KeyPressMsg{Code: 'k', Text: "k"}
	f4Key = tea.KeyPressMsg{Code: tea.KeyF4}
)

// Framed, k opens the action overview outside a text field and F4 opens it everywhere; in a text field k is text. k, F4
// and esc close it. The button of the action bar shows no key and opens the overview by a click, the way of it that
// acts in the focus.
func TestActionOverviewOpensByKOutsideATextFieldAndByF4Everywhere(t *testing.T) {
	// Everywhere: the screen, a field of a form, the message field of the chat.
	for _, where := range []struct {
		area  tui.AreaID
		tab   tui.TabID
		zone  tui.FocusZone
		typed bool
	}{{"overview", "about", tui.ZoneTabs, false}, {"forms", "fields", tui.ZoneForm, true}, {"views", "chat", tui.ZoneForm, true}} {
		// A fresh program, as a second click on the same cell is a double click.
		m := testModel(t, uiprefs.IconsNone)
		at := func() {
			m.openArea(where.area)
			m.tabs[where.area], m.zone = where.tab, where.zone
			m.refresh()
		}
		at()
		if where.typed != (m.input() == tui.InputText) {
			t.Fatalf("%s/%s: the focus is %v", where.area, where.tab, m.input())
		}
		way, other, opens := tui.ActionActions, tui.ActionActionsF4, []tea.KeyPressMsg{kKey, f4Key}
		if where.typed {
			way, other, opens = tui.ActionActionsF4, tui.ActionActions, []tea.KeyPressMsg{f4Key}
			m.Update(kKey)
			if topOf(m) != "" {
				t.Errorf("%s/%s: k in a text field opened kind %q", where.area, where.tab, topOf(m))
			}
		}
		if bar := barText(m); !strings.HasSuffix(bar, "actions  help ") || strings.Contains(bar, "k actions") ||
			strings.Contains(bar, "F4") || clickable(m, other) {
			t.Errorf("%s/%s: the bar does not hold the button of %s alone: %q", where.area, where.tab, way, bar)
		}
		if !clickWhere(m, func(r tui.MouseResult) bool { return r.Action == way }) || topOf(m) != topOverview {
			t.Errorf("%s/%s: a click on the button opens kind %q, want the overview", where.area, where.tab, topOf(m))
		}
		closeAll(m)
		// Flat, k is text of the search, which TestCtrlSpaceOpensTheOverviewAndTypingFilters covers.
		m.setLook(tui.FieldsFramed)
		at()
		for _, open := range opens {
			for _, close := range []tea.KeyPressMsg{kKey, f4Key, {Code: tea.KeyEscape}} {
				m.Update(open)
				if topOf(m) != topOverview {
					t.Fatalf("%s/%s: %s opens kind %q, want the action overview", where.area, where.tab, open.String(), topOf(m))
				}
				if plain := ansi.Strip(m.view); !strings.Contains(plain, "Actions") || !strings.Contains(plain, m.text.Lookup(tui.TextExplainCommands)) {
					t.Errorf("the overview shows no title or sentence:\n%s", plain)
				}
				m.Update(close)
				if topOf(m) != "" {
					t.Errorf("%s/%s: %s does not close the overview", where.area, where.tab, close.String())
				}
			}
		}
	}
}

func TestActionOverviewRunsTheActionByKeyEnterAndClick(t *testing.T) {
	// The actions of the work tab, a page of its own, run from the overview; the overview names them for that page only.
	open := func() *model {
		m := testModel(t, uiprefs.IconsNone)
		m.setLook(tui.FieldsFramed)
		m.openArea("frame")
		m.tabs["frame"] = "work"
		m.Update(kKey)
		return m
	}
	// By its key.
	m := open()
	m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	if topOf(m) != "" || !m.working {
		t.Errorf("the key did not close the overview and run the action: open %q, working %v", topOf(m), m.working)
	}
	// By enter on the selected row, found by the filter.
	m = open()
	for _, k := range []string{"/", "s", "t", "a", "r", "t", "enter"} {
		keys(m, k)
	}
	if topOf(m) != topOverview {
		t.Fatal("enter ended the filter without keeping the overview open")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if topOf(m) != "" || !m.working {
		t.Errorf("enter did not run the selected action: open %q, working %v", topOf(m), m.working)
	}
	// By a click on its row.
	m = open()
	for _, k := range []string{"/", "s", "t", "a", "r", "t", "enter"} {
		keys(m, k)
	}
	for y, line := range strings.Split(ansi.Strip(m.view), "\n") {
		if x := strings.Index(line, "start work"); x >= 0 {
			m.Update(tea.MouseClickMsg{X: len([]rune(line[:x])), Y: y, Button: tea.MouseLeft})
			break
		}
	}
	if topOf(m) != "" || !m.working {
		t.Errorf("a click did not run the action: open %q, working %v", topOf(m), m.working)
	}
	// While the filter runs, letters are text.
	m = open()
	keys(m, "/", "q")
	if topOf(m) != topOverview || m.windows.Top().(*tui.ActionOverview).Input() != tui.InputText {
		t.Errorf("a letter in the filter acted: kind %q", topOf(m))
	}
}

// There is no footer, the workspace reaches the last row; at 100 columns help, commands, info, quit, the menu and
// the overview stand in the action bar as click targets, and a click on the last opens the overview.
func TestCommonActionsStayReachableInTheBar(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	for _, area := range []tui.AreaID{"overview", "settings", "lists", "forms"} {
		m.openArea(area)
		m.refresh()
		if ws := m.frame.Workspace(m.frameSpec()); ws.Y+ws.Height != m.height {
			t.Errorf("%s: %d rows below the workspace", area, m.height-ws.Y-ws.Height)
		}
		if bar := barText(m); !strings.HasSuffix(bar, "actions  help ") {
			t.Errorf("%s: bar %q", area, bar)
		}
		for _, a := range []tui.ActionID{actHelp, actCommands, actInfo, actQuit, tui.ActionActions, actMenu} {
			if !clickable(m, a) {
				t.Errorf("%s: no click target runs %s", area, a)
			}
		}
	}
	m.openArea("overview")
	m.refresh()
	if !clickWhere(m, func(r tui.MouseResult) bool { return r.Action == tui.ActionActions }) || topOf(m) != topOverview {
		t.Errorf("a click on actions opens kind %q, want the overview", topOf(m))
	}
}

// ctrl+space opens the overview, from a text field too, and typing filters it at once.
func TestCtrlSpaceOpensTheOverviewAndTypingFilters(t *testing.T) {
	ctrlSpace := tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCtrl}
	m := testModel(t, uiprefs.IconsNone)
	m.openArea("forms")
	m.tabs["forms"], m.zone = "fields", tui.ZoneForm
	m.refresh()
	m.Update(ctrlSpace)
	if topOf(m) != topOverview {
		t.Fatalf("opens kind %q", topOf(m))
	}
	for _, r := range "help" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	if ids := m.windows.Top().(*tui.ActionOverview).Actions(); len(ids) == 0 || ids[0] != actHelp {
		t.Errorf("typing did not filter: %v", ids)
	}
	m.Update(ctrlSpace)
	if topOf(m) != "" {
		t.Errorf("ctrl+space did not close: %q", topOf(m))
	}
}
