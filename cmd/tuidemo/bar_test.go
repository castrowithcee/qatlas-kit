package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// footerText is the text of the footer of the screen.
func footerText(m *model) string {
	rows := strings.Split(ansi.Strip(strings.TrimRight(m.view, "\n")), "\n")
	return strings.Join(rows[len(rows)-footerRows(m):], "\n")
}

// No page has an action bar above its content: the footer alone holds the buttons.
func TestNoPageHasAnActionBar(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	for _, g := range m.groups {
		for _, tab := range g.area.Tabs {
			m.openArea(g.area.ID)
			m.tabs[g.area.ID] = tab.ID
			m.refresh()
			if spec := m.frameSpec(); len(spec.Bar) != 0 {
				t.Errorf("%s/%s has an action bar: %+v", g.area.ID, tab.ID, spec.Bar)
			}
		}
	}
}

// The files page names the actions of the browser as buttons of the footer, and a click on one runs like its key.
func TestFooterButtonsOfTheFilesPageRunLikeTheirKeys(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.openArea("pickers")
	m.tabs["pickers"] = "files"
	m.zone = tui.ZoneRows
	m.refresh()
	foot := footerText(m)
	if !strings.Contains(foot, "[ g choose file ]") || !strings.Contains(foot, "[ x clear chosen file ]") || strings.Count(m.view, "choose file") != 1 {
		t.Fatalf("the actions do not stand once in the footer:\n%s", m.view)
	}
	// The first row is a folder: the click warns as the key does.
	if !clickWhere(m, func(r tui.MouseResult) bool { return r.Action == actTake }) {
		t.Fatal("no button of the footer is a click target")
	}
	if m.message == nil || m.message.Kind != tui.MessageWarning {
		t.Errorf("click on the button: message %+v", m.message)
	}
	m.message = nil
	m.handle(tea.KeyPressMsg{Code: 'g', Text: "g"})
	if m.message == nil || m.message.Kind != tui.MessageWarning {
		t.Errorf("key: message %+v", m.message)
	}
	// The second button acts as its key: it forgets the file taken.
	b := m.live().(*filesBlock)
	b.chosen = "notes.txt"
	if !clickWhere(m, func(r tui.MouseResult) bool { return r.Action == actClear }) || b.chosen != "" {
		t.Errorf("click on clear: chosen %q", b.chosen)
	}
}

// The most important action of a page is the primary button, deleting the dangerous one, and the fixed keys are neutral.
func TestFooterMarksTheMainAndTheDangerousAction(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	kinds := func(area tui.AreaID, tab tui.TabID) map[tui.ActionID]tui.ButtonKind {
		m.openArea(area)
		m.tabs[area] = tab
		m.zone = tui.ZoneRows
		m.refresh()
		got := map[tui.ActionID]tui.ButtonKind{}
		for _, h := range m.footerHints() {
			got[h.Action] = h.Button
		}
		return got
	}
	if got := kinds("dialogs", "question"); got[actAsk] != tui.ButtonPrimary || got[actHelp] != tui.ButtonNormal || got[actMenu] != tui.ButtonNormal {
		t.Errorf("question page: %v", got)
	}
	if got := kinds("overview", "sample"); got[tui.ActionDelete] != tui.ButtonDanger {
		t.Errorf("sample page: %v", got)
	}
}

// A button of a page that has no block opens the part as its key does.
func TestFooterButtonOfTheDialogsPageRuns(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.openArea("dialogs")
	m.tabs["dialogs"] = "question"
	m.refresh()
	if !strings.Contains(footerText(m), "[ a ask question ]") {
		t.Errorf("footer = %q", footerText(m))
	}
	if !clickWhere(m, func(r tui.MouseResult) bool { return r.Action == actAsk }) || topOf(m) == "" {
		t.Errorf("click on ask did not open the question: open %q", topOf(m))
	}
}
