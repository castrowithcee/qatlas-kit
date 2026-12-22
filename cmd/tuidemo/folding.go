package main

import (
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The folding tab shows invented release notes and a list of packages in sections that fold: open and closed
// ones, short and long ones, and one that stays open.
const (
	textTabFolding     tui.TextID = "demo.tab.folding"
	textFoldingAbout   tui.TextID = "demo.folding.about"
	textFoldingBody    tui.TextID = "demo.folding.body"
	textFoldingNew     tui.TextID = "demo.folding.new"
	textFoldingFixed   tui.TextID = "demo.folding.fixed"
	textFoldingPackage tui.TextID = "demo.folding.packages"
	textKeyFoldAll     tui.TextID = "demo.key.foldall"
	textKeyUnfoldAll   tui.TextID = "demo.key.unfoldall"
)

type foldingBlock struct{ page *tui.Sections }

func newFoldingBlock(m *model) (*foldingBlock, error) {
	page, err := tui.NewSections(tui.SectionsSpec{Keys: tui.SectionsKeys{Up: actUp, Down: actDown, Enter: actEnter,
		PageUp: actPageUp, PageDown: actPageDown, First: actFirst, Last: actLast, CollapseAll: actFoldAll, ExpandAll: actUnfoldAll}},
		m.tabKeys("lists", "folding"), m.text)
	if err != nil {
		return nil, err
	}
	if err := page.SetSections(m.foldingSections()); err != nil {
		return nil, err
	}
	return &foldingBlock{page}, nil
}

func (m *model) foldingSections() []tui.Section {
	line := func(id tui.TextID) string { return tui.Escape(m.text.Lookup(id)) }
	var packages []string
	for i := 1; i <= 24; i++ {
		packages = append(packages, "sample-package-"+strconv.Itoa(i))
	}
	return []tui.Section{
		{ID: "about", Title: m.text.Lookup(textFoldingAbout), Fixed: true, Lines: []string{line(textFoldingBody)}},
		{ID: "v1.5.0", Title: "v1.5.0", Lines: []string{line(textFoldingNew), line(textFoldingFixed)}},
		{ID: "v1.4.0", Title: "v1.4.0", Closed: true, Lines: []string{line(textFoldingFixed)}},
		{ID: "v1.3.0", Title: "v1.3.0", Closed: true, Lines: []string{line(textFoldingNew)}},
		{ID: "packages", Title: m.text.Lookup(textFoldingPackage), Note: strconv.Itoa(len(packages)), Lines: packages},
	}
}

func (b *foldingBlock) zones() []tui.FocusZone             { return []tui.FocusZone{tui.ZoneRows} }
func (b *foldingBlock) focus(zone tui.FocusZone)           { b.page.Focus(zone == tui.ZoneRows) }
func (b *foldingBlock) input(tui.FocusZone) tui.InputFocus { return tui.InputNavigation }
func (b *foldingBlock) wheel(res tui.MouseResult)          { b.page.Wheel(res.WheelSteps) }
func (b *foldingBlock) paste(string)                       {}
func (b *foldingBlock) hints(tui.FocusZone) []tui.Hint     { return b.page.Hints() }

func (b *foldingBlock) key(_ *model, msg tea.KeyPressMsg) bool { return b.page.Update(msg) }
func (b *foldingBlock) click(_ *model, res tui.MouseResult)    { b.page.Click(res) }

func (b *foldingBlock) act(m *model, action tui.ActionID) bool {
	return m.zone == tui.ZoneRows && b.page.Act(action)
}

func (b *foldingBlock) draw(m *model, room tui.Rect) ([]string, []tui.Target) {
	lines := []string{m.title(textTabFolding), ""}
	view, ts := b.page.View(m.styles, room.Width, max(room.Height-len(lines), 0))
	return underNote(lines, view, ts)
}

func foldingCatalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			textTabFolding:     "Folding",
			textFoldingAbout:   "About these notes",
			textFoldingBody:    "Invented release notes. This section stays open, the others fold by enter or a click on their title.",
			textFoldingNew:     "New: weekly report by mail",
			textFoldingFixed:   "Fixed: wrong time zone in the log",
			textFoldingPackage: "Packages",
			textKeyFoldAll:     "collapse all",
			textKeyUnfoldAll:   "expand all",
		},
		i18n.German: {
			textTabFolding:     "Klappen",
			textFoldingAbout:   "Über diese Notizen",
			textFoldingBody:    "Erfundene Versionshinweise. Dieser Abschnitt bleibt offen, die anderen klappen mit Enter oder einem Klick auf ihren Titel.",
			textFoldingNew:     "Neu: Wochenbericht per Mail",
			textFoldingFixed:   "Behoben: falsche Zeitzone im Protokoll",
			textFoldingPackage: "Pakete",
			textKeyFoldAll:     "alle einklappen",
			textKeyUnfoldAll:   "alle ausklappen",
		},
	}
}
