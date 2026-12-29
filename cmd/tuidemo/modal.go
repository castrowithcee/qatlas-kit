package main

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/helptopics"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetmanage"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetpick"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// explanationURL is an invented address, shown in full and linked where the terminal takes escapes.
const explanationURL = "https://example.org/garden-journal"

// journalName is the name the sample table shows; an answered rename replaces it.
func (m *model) journalName() string {
	if m.journal != "" {
		return m.journal
	}
	return m.text.Lookup(textSampleTitle)
}

func dialogKeys(ends bool) tui.DialogKeys {
	k := tui.DialogKeys{Enter: actEnter, Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown}
	if ends {
		k.First, k.Last = actFirst, actLast
	}
	return k
}

// newWindows is the empty stack that everything over the screen opens on.
func (m *model) newWindows() (*tui.WindowStack, error) {
	return tui.NewWindowStack(tui.WindowStackSpec{ForceQuit: actForceQuit, OnForceQuit: func() tea.Cmd { return tea.Quit },
		Back: actBack, Help: actHelp, NewHelp: m.newHelp, Overview: overviewKeys(), OverviewCloseOutside: true}, m.keys, m.text)
}

// fail reports why a part cannot be opened.
func (m *model) fail(err error) {
	m.say(tui.MessageError, err.Error())
}

// open puts part over the screen, or reports why it cannot be drawn.
func (m *model) open(part tui.Modal, err error, answer func(tui.ActionID) (tea.Cmd, bool)) {
	if err != nil {
		m.fail(err)
		return
	}
	m.windows.Open(part, answer)
}

// confirmed is the answer function of a question: yes runs on yes, and every other answer cancels.
func (m *model) confirmed(yes func()) func(tui.ActionID) (tea.Cmd, bool) {
	return func(act tui.ActionID) (tea.Cmd, bool) {
		if act == actYes {
			yes()
		} else {
			m.cancelled()
		}
		return nil, true
	}
}

// entered is the answer function of the input d: take gets the text on enter, an empty one keeps the dialog open
// with the sentence empty, and every other answer cancels.
func (m *model) entered(d *tui.Dialog, empty tui.TextID, take func(string)) func(tui.ActionID) (tea.Cmd, bool) {
	return func(act tui.ActionID) (tea.Cmd, bool) {
		if act != actEnter {
			m.cancelled()
			return nil, true
		}
		text := strings.TrimSpace(d.Value())
		if text == "" {
			d.SetMessage(&tui.Message{Kind: tui.MessageError, Text: m.text.Lookup(empty)})
			return nil, false
		}
		take(text)
		return nil, true
	}
}

// read is the answer function of a notice: the address is reported and leaves it open, and back cancels.
func (m *model) read(act tui.ActionID) (tea.Cmd, bool) {
	switch act {
	case actLink:
		m.linkOpened()
		return nil, false
	case actBack:
		m.cancelled()
	}
	return nil, true
}

func (m *model) openQuestion() {
	d, err := tui.NewDialog(tui.DialogSpec{
		Title:       textAskTitle,
		Question:    m.text.Lookup(textAskQuestion),
		Consequence: m.text.Lookup(textAskConsequence),
		Details:     []tui.DialogLine{{Text: m.text.Lookup(textAskDetail, m.count)}},
		Answers:     []tui.Answer{{Action: actYes, Label: tui.TextKeyYes}, {Action: actNo, Label: tui.TextKeyNo}},
		Default:     actNo,
		Danger:      actYes,
		Keys:        dialogKeys(true),
	}, m.pageKeys(), m.text)
	m.open(d, err, m.confirmed(func() {
		m.count = 0
		m.say(tui.MessageResult, m.text.Lookup(textAskDone))
	}))
}

func (m *model) openInput() {
	d, err := tui.NewDialog(tui.DialogSpec{
		Title:    textRenameTitle,
		Question: m.text.Lookup(textRenameQuestion),
		Input:    &tui.DialogInput{Value: m.journalName()},
		Answers:  []tui.Answer{{Action: actEnter, Label: textOK}, {Action: actBack, Label: tui.TextKeyBack}},
		Default:  actEnter,
		Keys:     dialogKeys(false),
		// A click beside the input answers back, as esc does.
		CloseOutside: actBack,
	}, m.pageKeys(), m.text)
	m.open(d, err, m.entered(d, textRenameEmpty, func(name string) {
		m.journal = name
		m.say(tui.MessageResult, m.text.Lookup(textRenameDone, name))
	}))
}

func (m *model) openNotice() {
	notice := dialogKeys(true)
	notice.Link = actLink
	d, err := tui.NewDialog(tui.DialogSpec{
		Title:    textNoticeTitle,
		Question: m.text.Lookup(textNoticeLineOne),
		Notice:   true,
		Details:  []tui.DialogLine{{Text: m.text.Lookup(textNoticeLineTwo)}, {Text: m.text.Lookup(textNoticeLink), URL: explanationURL}},
		Answers:  []tui.Answer{{Action: actEnter, Label: textOK}},
		Default:  actEnter,
		Keys:     notice,
		// A click beside the notice closes it. The question of the Dialogs tab sets none: its answer destroys.
		CloseOutside: actEnter,
	}, m.pageKeys(), m.text)
	m.open(d, err, m.read)
}

// newHelp is the help on the page of the first of screens that has one, then of the open tab and its area; nil,
// with the reason on the screen, where it cannot be built.
func (m *model) newHelp(screens ...string) *tui.Help {
	h, err := tui.NewHelp(tui.HelpSpec{
		Pages: helpPages(), Lang: uiprefs.Language(m.prefs.Language),
		Keys: tui.HelpKeys{Left: actLeft, Right: actRight, Next: actZoneNext, Prev: actZonePrev, Up: actUp, Down: actDown,
			PageUp: actPageUp, PageDown: actPageDown, First: actFirst, Last: actLast, Back: actBack, Help: actHelp,
			Outline: actOutline, Enter: actEnter, Search: actSearch},
		Note: textHelpNote, CloseOutside: true,
	}, m.pageKeys(), m.text)
	if err != nil {
		m.fail(err)
		return nil
	}
	if _, ok := m.live().(*doctorBlock); ok {
		screens = append(screens, doctorview.ScreenID)
	}
	if m.sourcesShown() {
		screens = append(screens, snippetmanage.ScreenID)
	}
	if p, open := m.windows.Top().(*snippetpick.Picker); open {
		screens = append(screens, p.Screen())
	} else if m.area == "pickers" && m.tab() == "snippets" {
		screens = append(screens, snippetpick.ScreenID)
	}
	h.OpenScreen(append(screens, string(m.area)+"/"+string(m.tab()), string(m.area))...)
	return h
}

func (m *model) openHelp() {
	h := m.newHelp()
	if h == nil {
		return
	}
	m.windows.Open(h, func(act tui.ActionID) (tea.Cmd, bool) {
		if act == actBack || act == actHelp {
			return nil, true
		}
		return m.run(act, ""), true // the line to the action overview
	})
}

func (m *model) openExplanation() {
	e, err := tui.NewExplanation(tui.ExplanationSpec{
		Item: tui.ExplanationItem{
			Title: m.text.Lookup(textExplainTitle), Body: m.text.Lookup(textExplainBody), URL: explanationURL,
			Term: helptopics.Term{ID: "raised-bed", Title: m.text.Lookup(textTermTitle), Text: m.text.Lookup(textTermText)},
		},
		Keys: tui.ExplanationKeys{Back: actBack, Info: actInfo, Copy: actCopy, Up: actUp, Down: actDown,
			PageUp: actPageUp, PageDown: actPageDown, First: actFirst, Last: actLast},
		CloseOutside: true,
	}, m.keys.Page(pageExplain), m.text)
	m.open(e, err, func(act tui.ActionID) (tea.Cmd, bool) {
		if act != actCopy {
			return nil, true
		}
		return m.copySelection(e.Text()), false
	})
}

func overviewKeys() tui.ActionOverviewKeys {
	return tui.ActionOverviewKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst,
		Last: actLast, Enter: actEnter, Search: actSearch, Back: actBack, Overview: tui.ActionActions}
}

// openActionOverview opens the overview of the open tab; the stack opens that of a window itself.
func (m *model) openActionOverview() {
	var targets []tui.ActionOverviewRow
	for _, g := range goSettings {
		targets = append(targets, tui.ActionOverviewRow{Action: g.action, Name: g.name})
	}
	o, err := tui.NewActionOverview(tui.ActionOverviewSpec{Keys: overviewKeys(), Targets: targets, CloseOutside: true}, m.pageKeys(), m.text)
	m.open(o, err, func(act tui.ActionID) (tea.Cmd, bool) {
		// A chosen row of back is an action of the page; the back key only closes.
		if (act == actBack || act == tui.ActionActions) && !o.Chosen() {
			return nil, true
		}
		// Every row runs as its click does, so a block of the screen behind still takes its own actions first.
		return m.run(act, ""), true
	})
}

func (m *model) cancelled() {
	m.say(tui.MessageStatus, m.text.Lookup(tui.TextCancelled))
}

// linkOpened reports what the application would do with the address; the kit and the demo open nothing.
func (m *model) linkOpened() {
	m.say(tui.MessageStatus, m.text.Lookup(textLinkOpened, explanationURL))
}

// commands are what the command line runs: every tab and sub-tab, and the actions that have a name of their own. A
// command names the action a key triggers, so the line is no second way to operate. The sub-tabs are found by typing
// and stay out of the empty line. The help is "help page", since "help" is the area of that name.
func commands(groups []group, text tui.Translator) []tui.Command {
	var cmds []tui.Command
	for _, g := range groups {
		area := text.Lookup(g.area.Title)
		cmds = append(cmds, tui.Command{Name: string(g.area.ID), Kind: tui.CommandGo, Description: textCmdOpen,
			DescriptionArgs: []any{area}, Area: g.area.ID, IconName: g.area.IconName, Available: tui.Always})
		if g.area.ID == settingsArea {
			continue // it has one page, and its sections are commands below
		}
		for _, t := range g.area.Tabs {
			cmds = append(cmds, tui.Command{Name: string(g.area.ID) + " " + string(t.ID), Kind: tui.CommandGo,
				Description: textCmdOpenSub, DescriptionArgs: []any{text.Lookup(t.Title), area}, Area: g.area.ID, Tab: t.ID,
				Hidden: true, Available: tui.Always})
		}
	}
	for _, c := range []struct {
		name   string
		kind   tui.CommandKind
		action tui.ActionID
		text   tui.TextID
	}{
		{"theme", tui.CommandDo, actTheme, textKeyTheme},
		{"theme-back", tui.CommandDo, actThemeBack, textKeyThemeBack},
		{"language", tui.CommandDo, actLanguage, textKeyLanguage},
		{"icons", tui.CommandDo, actIcons, textKeyIcons},
		{"symbols", tui.CommandDo, actSymbols, textKeySymbols},
		{"pictures", tui.CommandDo, actPictures, textKeyPictures},
		{"mouse", tui.CommandDo, actMouse, textKeyMouse},
		{"right-click", tui.CommandDo, actRightClick, textKeyRightClick},
		{"usage", tui.CommandDo, tui.ActionUsage, tui.TextExplainUsage},
		{"footer", tui.CommandDo, actFooter, textKeyFooter},
		{"update", tui.CommandDo, tui.ActionUpdate, tui.TextKeyUpdate},
		{"reminders", tui.CommandDo, actReminders, textKeyReminders},
		{"work", tui.CommandDo, actWork, textKeyWork},
		{"work-stop", tui.CommandDo, actWorkStop, textKeyWorkStop},
		{"navigation", tui.CommandDo, actNavigate, textKeyNavigation},
		{"ask", tui.CommandDo, actAsk, textKeyAsk},
		{"rename", tui.CommandDo, actRename, tui.TextKeyRename},
		{"help page", tui.CommandGo, actHelp, tui.TextKeyHelp},
		{"explain", tui.CommandGo, actInfo, tui.TextKeyInfo},
		{"notice", tui.CommandGo, actNotice, textKeyNotice},
		{"pick", tui.CommandGo, actPick, textKeyPick},
		{"suggest", tui.CommandGo, actSuggest, textKeySuggest},
		{"snippets", tui.CommandGo, actSnippets, textKeySnippets},
		{"messages", tui.CommandGo, tui.ActionInbox, tui.TextCommandInbox},
		{"quit", tui.CommandDo, actQuit, tui.TextKeyQuit},
	} {
		cmds = append(cmds, tui.Command{Name: c.name, Kind: c.kind, Description: c.text, Action: c.action, Available: tui.Always})
	}
	for _, g := range goSettings {
		cmds = append(cmds, tui.Command{Name: g.command, Kind: tui.CommandGo, Description: g.name, Action: g.action, Available: tui.Always})
	}
	return append(cmds, doctorview.Command())
}

func (m *model) openCommandLine() {
	m.cmdline.Reset()
	m.cmdline.SetContext(tui.Context{Area: m.area, Tab: m.tab(), Zone: m.zone, Focus: tui.InputNavigation})
	m.windows.OpenCommandLine(m.cmdline, m.command)
}

// command runs what the command line chose, as its key or its tab click would.
func (m *model) command(cmd tui.Command) tea.Cmd {
	if cmd.Area == "" {
		return m.run(cmd.Action, "")
	}
	m.openArea(cmd.Area)
	if cmd.Tab != "" {
		m.tabs[cmd.Area] = cmd.Tab
	}
	return nil
}

// openPath puts the overlay the path has opened over the screen; opened is what the call that opens one returned.
func (m *model) openPath(opened bool) {
	if opened {
		m.windows.OpenPathNav(m.pathnav, m.choose)
	}
}

// choose runs a choice of the overlay as the click on that tab.
func (m *model) choose(c tui.PathChoice) tea.Cmd {
	if m.windowEntry(c.Area) {
		m.openSettings()
		return nil
	}
	m.openArea(c.Area)
	if c.Tab != "" {
		m.tabs[c.Area] = c.Tab
	}
	if c.Section != "" {
		m.sections[blockKey{c.Area, c.Tab}] = c.Section
	}
	m.zone, m.pathArea = tui.ZonePath, false
	switch {
	case m.sidebarForm():
		m.zone = tui.ZoneSidebar
	case !m.pathForm():
		m.zone = tui.ZoneTabs
		switch {
		case c.Section != "":
			m.zone = tui.ZoneSections
		case c.Tab != "":
			m.zone = tui.ZoneSubtabs
		}
	}
	return nil
}
