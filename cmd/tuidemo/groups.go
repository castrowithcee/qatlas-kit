package main

import (
	"strconv"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
)

// group is one tab of the workbench and the group of building blocks it shows. groups lists them in the
// order of the tab line; a new group is one more entry, the frame and the key table follow.
type group struct {
	area tui.Area
	// draw returns the lines and the click targets of the open tab, relative to the workspace.
	draw func(m *model, tab tui.TabID, room tui.Rect) ([]string, []tui.Target)
	// actions are the buttons of a tab in the order of the focus, as the actions their clicks run.
	actions func(area tui.Area, tab tui.TabID) []tui.ActionID
	// hints are the action bar hints of a tab, behind the common ones: each tab shows the keys of its own
	// actions only.
	hints map[tui.TabID][]tui.Hint
	// blocks returns the live block of each tab that shows one, see block; nil for a group without any. A
	// tab shows either a block or buttons.
	blocks func(m *model) (map[tui.TabID]block, error)
}

func groups() []group {
	return []group{
		{
			area: tui.Area{ID: "overview", IconName: icons.Home, Key: "o", Title: textAreaOverview,
				Tabs: []tui.Tab{{ID: "about", Title: textTabAbout}, {ID: "sample", Title: textTabSample, Short: textTabSampleShort}, {ID: "metrics", Title: textTabMetrics, Sections: metricSections()},
					{ID: "icons", Title: textTabIcons, Sections: iconSections()},
					{ID: "colors", Title: textTabColors}}},
			draw:   drawOverview,
			blocks: overviewBlocks,
		},
		{
			area: tui.Area{ID: "frame", IconName: icons.Window, Key: "f", Title: textAreaFrame,
				Tabs: []tui.Tab{{ID: "tabs", Title: textTabTabs}, {ID: "mouse", Title: textTabMouse}, {ID: "work", Title: textTabWork},
					{ID: "panels", Title: textTabPanels}, {ID: "heat", Title: textTabHeat, Sections: heatSections()},
					{ID: "timeline", Title: textTabTimeline}}},
			draw: drawFrame,
			actions: func(_ tui.Area, tab tui.TabID) []tui.ActionID {
				switch tab {
				case "mouse":
					return []tui.ActionID{actCount}
				case "work":
					return []tui.ActionID{actWork, actWorkStop}
				}
				return nil
			},
			hints: map[tui.TabID][]tui.Hint{"mouse": {{Action: actCount, Label: textKeyCount, Priority: 1}, {Action: actCountReset, Label: textKeyCountReset, Priority: 1, GroupStart: true}},
				"work":   {{Action: actWork, Label: textKeyWork, Priority: 1}, {Action: actWorkStop, Label: textKeyWorkStop, Priority: 1}},
				"panels": panelHints()},
		},
		{
			area: tui.Area{ID: "settings", IconName: icons.Settings, Key: "s", Title: textAreaSettings, Short: textAreaSettingsShort,
				Tabs: []tui.Tab{{ID: "page", Title: textAreaSettings}}},
			draw:   drawLive,
			blocks: settingsBlocks,
		},
		{
			area: tui.Area{ID: "dialogs", IconName: icons.Message, Key: "d", Title: textAreaDialogs, Short: textAreaDialogsShort,
				Tabs: []tui.Tab{{ID: "question", Title: textTabQuestion, Key: "u"}, {ID: "input", Title: textTabInput, Key: "i"}, {ID: "notice", Title: textTabNotice, Key: "a"}}},
			draw:    drawDialogs,
			actions: openerAction,
			hints: map[tui.TabID][]tui.Hint{
				"question": {{Action: actAsk, Label: textKeyAsk, Priority: 1}},
				"input":    {{Action: actRename, Label: tui.TextKeyRename, Priority: 1}},
				"notice":   {{Action: actNotice, Label: textKeyNotice, Priority: 1}},
			},
		},
		{
			area: tui.Area{ID: "help", IconName: icons.Help, Key: "h", Title: textAreaHelp,
				Tabs: []tui.Tab{{ID: "help", Title: textTabHelp}, {ID: "explain", Title: textTabExplain}, {ID: "commands", Title: textTabCommands}}},
			draw:    drawHelp,
			actions: openerAction,
		},
		{
			area: tui.Area{ID: "lists", IconName: icons.List, Key: "l", Title: textAreaLists,
				Tabs: []tui.Tab{{ID: "filter", Title: textTabListFilter}, {ID: "groups", Title: textTabListGroups}, {ID: "ticks", Title: textTabListTicks}, {ID: "folding", Title: textTabFolding}, {ID: "notices", Title: textTabNotices}, {ID: "cards", Title: textTabCards},
					{ID: "files", Title: textTabFileTypes}, {ID: "import", Title: textTabImport}}},
			draw:   drawLive,
			blocks: listBlocks,
		},
		{
			area: tui.Area{ID: "forms", IconName: icons.Edit, Key: "r", Title: textAreaForms,
				Tabs: []tui.Tab{{ID: "fields", Title: textTabFormFields}, {ID: "dates", Title: textTabFormDates}, {ID: "paths", Title: textTabFormPaths},
					{ID: "codes", Title: textTabFormCodes}, {ID: "static", Title: textTabFormStatic}, {ID: "long", Title: textTabFormLong},
					{ID: "entries", Title: textTabFormEntries}}},
			draw:   drawLive,
			blocks: formBlocks,
		},
		{
			area: tui.Area{ID: "pickers", IconName: icons.ClipboardList, Key: "p", Title: textAreaPickers,
				Tabs: []tui.Tab{{ID: "choose", Title: textTabPickChoose}, {ID: "files", Title: textTabPickFiles}, {ID: "tree", Title: textTabPickTree}, {ID: "suggest", Title: textTabPickSuggest}, {ID: "snippets", Title: textTabPickSnippets}}},
			draw:    drawPicker,
			actions: pickAction,
			hints: map[tui.TabID][]tui.Hint{
				"choose":   {{Action: actPick, Label: textKeyPick, Priority: 1}},
				"suggest":  {{Action: actSuggest, Label: textKeySuggest, Priority: 1}},
				"snippets": {{Action: actSnippets, Label: textKeySnippets, Priority: 1}},
			},
			blocks: pickBlocks,
		},
		{
			area: tui.Area{ID: "views", IconName: icons.Eye, Key: "v", Title: textAreaViews,
				Tabs: []tui.Tab{{ID: "text", Title: textTabViewText}, {ID: "editor", Title: textTabViewEditor}, {ID: "markdown", Title: textTabViewMarkdown}, {ID: "formatted", Title: textTabViewFormatted}, {ID: "log", Title: textTabViewLog}, {ID: "chat", Title: textTabViewChat}, {ID: "doctor", Title: textTabViewDoctor}, {ID: "docs", Title: textTabViewDocs}}},
			draw:   drawLive,
			blocks: viewBlocks,
		},
	}
}

// paragraph wraps the text id to width cells.
func (m *model) paragraph(id tui.TextID, width int) []string {
	return tui.Wrap(m.text.Lookup(id), width)
}

func (m *model) title(id tui.TextID) string {
	return m.styles.Render(tui.StyleTitle, tui.Escape(m.text.Lookup(id)))
}

func drawOverview(m *model, tab tui.TabID, room tui.Rect) ([]string, []tui.Target) {
	switch tab {
	case "sample":
		return m.live().draw(m, room)
	case "metrics":
		return m.drawMetrics(room), nil
	case "icons", "colors":
		return m.live().draw(m, room)
	}
	lines := []string{m.title(textAboutHeading), ""}
	lines = append(lines, m.paragraph(textAboutBody, room.Width)...)
	lines = append(lines, "")
	lines = append(lines, m.paragraph(textAboutKeys, room.Width)...)
	if tiles := m.tiles(room.Width); len(lines)+1+len(tiles) <= room.Height {
		lines = append(append(lines, ""), tiles...)
	}
	return lines, nil
}

func drawFrame(m *model, tab tui.TabID, room tui.Rect) ([]string, []tui.Target) {
	switch tab {
	case "mouse":
		return m.drawMouse(room)
	case "work":
		return m.drawWork(room)
	case "panels":
		return m.drawPanels(room)
	case "heat":
		return m.drawHeat(room), nil
	case "timeline":
		return m.drawTimeline(room), nil
	}
	lines := []string{m.title(textTabsHeading), ""}
	lines = append(lines, m.paragraph(textTabsBody, room.Width)...)
	return append(lines, "", m.text.Lookup(textTabsFocus, m.zone)), nil
}

func (m *model) drawMouse(room tui.Rect) ([]string, []tui.Target) {
	lines := []string{m.title(textMouseHeading), ""}
	lines = append(lines, m.paragraph(textMouseBody, room.Width)...)
	last := m.text.Lookup(textMouseNone)
	if m.hit != "" {
		last = tui.Escape(m.hit)
	}
	lines = append(lines, "", m.text.Lookup(textMouseLast, m.clickX+1, m.clickY+1, last),
		m.text.Lookup(textMouseWheel, m.wheel), "")
	const cardWidth, cardHeight = 24, 3
	card := tui.Target{Rect: tui.Rect{Y: len(lines), Width: cardWidth, Height: cardHeight}, Item: itemCount, Menu: true, MenuHold: true,
		Tip: m.text.Lookup(textMouseCountTip), TipKey: m.pageKeys().Label(actCount)}
	lines = append(lines, m.styles.Card(m.text.Lookup(textMouseCount), strconv.Itoa(m.count), "", cardWidth, cardHeight, true)...)
	lines = append(lines, "")
	label := m.text.Lookup(textMouseButton)
	button := m.styles.Button(tui.ButtonNormal, label, m.focused(0))
	target := tui.Target{Rect: tui.Rect{X: 0, Y: len(lines), Width: len([]rune(label)) + 4, Height: 1}, Action: actCount}
	return append(lines, button), []tui.Target{card, target}
}

// openers are what a tab of the dialogs and help groups shows: its text and the action that opens the part.
type opener struct {
	body   tui.TextID
	action tui.ActionID
	label  tui.TextID
}

func openers() map[tui.TabID]opener {
	return map[tui.TabID]opener{
		"question": {textBodyQuestion, actAsk, textKeyAsk},
		"input":    {textBodyInput, actRename, tui.TextKeyRename},
		"notice":   {textBodyNotice, actNotice, textKeyNotice},
		"help":     {textBodyHelp, actHelp, tui.TextKeyHelp},
		"explain":  {textBodyExplain, actInfo, tui.TextKeyInfo},
		"commands": {textBodyCommands, actCommands, tui.TextKeyCommands},
	}
}

func openerAction(_ tui.Area, tab tui.TabID) []tui.ActionID {
	return []tui.ActionID{openers()[tab].action}
}

func drawDialogs(m *model, tab tui.TabID, room tui.Rect) ([]string, []tui.Target) {
	return m.drawOpener(tab, room)
}

func drawHelp(m *model, tab tui.TabID, room tui.Rect) ([]string, []tui.Target) {
	return m.drawOpener(tab, room)
}

// drawOpener draws the text of a tab and the button that opens its part, a click target for the action of
// its key.
func (m *model) drawOpener(tab tui.TabID, room tui.Rect) ([]string, []tui.Target) {
	o := openers()[tab]
	lines := m.paragraph(o.body, room.Width)
	label := tui.Escape(m.text.Lookup(o.label))
	target := tui.Target{Rect: tui.Rect{Y: len(lines) + 1, Width: len([]rune(label)) + 4, Height: 1}, Action: o.action}
	return append(lines, "", m.styles.Button(tui.ButtonNormal, label, m.focused(0))), []tui.Target{target}
}
