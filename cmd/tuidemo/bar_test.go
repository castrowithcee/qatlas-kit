package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// barText is the text of the action bar, the row directly above the workspace.
// barText is the text of every row of the action bar, the first one last, so it ends the text.
func barText(m *model) string {
	rows := strings.Split(ansi.Strip(m.view), "\n")
	bar := ""
	for y := m.frame.Workspace(m.styles, m.frameSpec()).Y - 1; y >= 0 && !strings.Contains(rows[y], "────") && !strings.Contains(rows[y], "----"); y-- {
		bar += rows[y]
	}
	return bar
}

// hasRow reports whether the action overview on top shows a row that runs action.
func hasRow(m *model, action tui.ActionID) bool {
	o, ok := m.windows.Top().(*tui.ActionOverview)
	if !ok {
		return false
	}
	for y := range m.height {
		for x := range m.width {
			if act, ok := o.Click(m.mouse.Hit(x, y)); ok && act == action {
				return true
			}
		}
	}
	return false
}

// Every tab holds each action of its hints as a button of the action bar, or as a row of the action overview where
// the bar has no room, and keys nowhere in the bar; there is no footer.
func TestEveryHintOfEveryTabIsInTheBarOrTheOverview(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.prefs.StatusTop = true // a footer, which these tabs have none of
	m.settingsPage = true
	for _, g := range m.groups {
		for _, tab := range g.area.Tabs {
			m.Update(tea.WindowSizeMsg{Width: 60, Height: 120}) // every row of the overview on screen
			m.openArea(g.area.ID)
			m.tabs[g.area.ID], m.zone = tab.ID, m.top()
			m.refresh()
			where := string(g.area.ID) + "/" + string(tab.ID)
			if ws := m.frame.Workspace(m.styles, m.frameSpec()); ws.Y+ws.Height != m.height {
				t.Errorf("%s: %d rows below the workspace", where, m.height-ws.Y-ws.Height)
			}
			if bar := barText(m); !strings.HasSuffix(bar, "Actions  Help ") || strings.Contains(bar, "[") {
				t.Errorf("%s: bar %q", where, bar)
			}
			var gone []tui.ActionID
			for _, h := range m.footerHints() {
				if h.Action != "" && h.Kind != tui.HintNavigation && len(m.keys.Hints([]tui.Hint{h}, m.input(), m.text)) > 0 &&
					!clickable(m, h.Action) {
					gone = append(gone, h.Action)
				}
			}
			if len(gone) == 0 {
				continue
			}
			m.Update(kKey)
			for _, a := range gone {
				if !hasRow(m, a) {
					t.Errorf("%s: %s is neither in the bar nor in the overview", where, a)
				}
			}
			closeAll(m)
		}
	}
}

// The files page names the actions of the browser as buttons of the action bar, and a click on one runs like its key.
func TestBarButtonsOfTheFilesPageRunLikeTheirKeys(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.openArea("pickers")
	m.tabs["pickers"] = "files"
	m.zone = tui.ZoneRows
	m.refresh()
	bar := barText(m)
	if !strings.Contains(bar, "Choose file") || !strings.Contains(bar, "Clear chosen file") || strings.Contains(bar, "g choose") ||
		strings.Count(m.view, "Choose file") != 1 {
		t.Fatalf("the actions do not stand once in the action bar:\n%s", m.view)
	}
	// The first row is a folder: the click warns as the key does.
	if !clickWhere(m, func(r tui.MouseResult) bool { return r.Action == actTake }) {
		t.Fatal("no button of the action bar is a click target")
	}
	if m.toast.Text == "" || m.toast.Kind != tui.MessageWarning {
		t.Errorf("click on the button: message %+v", m.toast)
	}
	m.toast = tui.Toast{}
	m.handle(tea.KeyPressMsg{Code: 'g', Text: "g"})
	if m.toast.Text == "" || m.toast.Kind != tui.MessageWarning {
		t.Errorf("key: message %+v", m.toast)
	}
	// The second button acts as its key: it forgets the file taken.
	b := m.live().(*filesBlock)
	b.chosen = "notes.txt"
	if !clickWhere(m, func(r tui.MouseResult) bool { return r.Action == actClear }) || b.chosen != "" {
		t.Errorf("click on clear: chosen %q", b.chosen)
	}
}

// A button of a page that has no block opens the part as its key does.
func TestBarButtonOfTheDialogsPageRuns(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.openArea("dialogs")
	m.tabs["dialogs"] = "question"
	m.refresh()
	if !strings.Contains(barText(m), "Ask question") {
		t.Errorf("bar = %q", barText(m))
	}
	if !clickWhere(m, func(r tui.MouseResult) bool { return r.Action == actAsk }) || topOf(m) == "" {
		t.Errorf("click on ask did not open the question: open %q", topOf(m))
	}
}
