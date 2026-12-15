package main

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/helptopics"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// modalKind says which part is open; the zero value is none.
type modalKind uint8

const (
	kindQuestion modalKind = iota + 1
	kindInput
	kindNotice
	kindHelp
	kindExplain
	kindPick
	kindSuggest
	kindReveal
	kindLogFilter
	kindDoctor
	kindKeys
	kindDocChoice
	kindDocClose
	kindLeave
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

// show opens part, or reports why it cannot be drawn.
func (m *model) show(part tui.Modal, err error, kind modalKind, focus tui.InputFocus) {
	if err != nil {
		m.message = &tui.Message{Kind: tui.MessageError, Text: err.Error()}
		return
	}
	m.modal, m.kind, m.focus = part, kind, focus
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
	}, m.keys, m.text)
	if err == nil {
		m.dialog = d
		m.show(d, nil, kindQuestion, d.Input())
		return
	}
	m.show(nil, err, 0, 0)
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
	}, m.keys, m.text)
	if err == nil {
		m.dialog = d
		m.show(d, nil, kindInput, d.Input())
		return
	}
	m.show(nil, err, 0, 0)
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
	}, m.keys, m.text)
	if err == nil {
		m.dialog = d
		m.show(d, nil, kindNotice, d.Input())
		return
	}
	m.show(nil, err, 0, 0)
}

func (m *model) openHelp() {
	h, err := tui.NewHelp(tui.HelpSpec{
		Pages: helpPages(), Lang: uiprefs.Language(m.prefs.Language),
		Keys: tui.HelpKeys{Left: actLeft, Right: actRight, Next: actZoneNext, Prev: actZonePrev, Up: actUp, Down: actDown,
			PageUp: actPageUp, PageDown: actPageDown, First: actFirst, Last: actLast, Back: actBack, Help: actHelp,
			Outline: actOutline, Enter: actEnter, Search: actSearch},
		Note: textHelpNote, CloseOutside: true,
	}, m.keys, m.text)
	if err == nil {
		// The tab is the most specific screen, then its area.
		screens := []string{string(m.area) + "/" + string(m.tab()), string(m.area)}
		if _, ok := m.live().(*doctorBlock); ok {
			screens = append([]string{doctorview.ScreenID}, screens...)
		}
		h.OpenScreen(screens...)
		m.show(h, nil, kindHelp, tui.InputNavigation)
		return
	}
	m.show(nil, err, 0, 0)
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
	}, m.keys, m.text)
	if err == nil {
		m.explanation = e
		m.show(e, nil, kindExplain, tui.InputNavigation)
		return
	}
	m.show(nil, err, 0, 0)
}

func (m *model) openActionOverview() {
	o, err := tui.NewActionOverview(tui.ActionOverviewSpec{
		Keys: tui.ActionOverviewKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst,
			Last: actLast, Enter: actEnter, Search: actSearch, Back: actBack, Overview: tui.ActionActions},
		CloseOutside: true,
	}, m.keys, m.text)
	if err == nil {
		m.show(o, nil, kindKeys, o.Input())
		return
	}
	m.show(nil, err, 0, 0)
}

func (m *model) closeModal() {
	m.modal, m.kind, m.dialog, m.explanation, m.picker = nil, 0, nil, nil, nil
}

func (m *model) cancelled() {
	m.message = &tui.Message{Kind: tui.MessageStatus, Text: m.text.Lookup(tui.TextCancelled)}
}

// modalKey gives a key to the open part. Keys it does not handle never reach the screen behind it; back
// closes a part that has no answer of its own for it.
func (m *model) modalKey(msg tea.KeyPressMsg) tea.Cmd {
	if msg.String() == "ctrl+c" {
		return tea.Quit
	}
	act, ok := m.modal.Update(msg)
	m.takeHelpFocus()
	if !ok && m.kind == kindNotice && m.keys.Is(msg, actLink, m.focus) {
		m.linkOpened()
		return nil
	}
	if ok {
		// Only a key bound to the answered action names it; enter on a row names none.
		key := ""
		if m.keys.Is(msg, act, m.focus) {
			key = tui.KeyName(msg)
		}
		return m.finish(act, key)
	}
	if m.kind == kindPick {
		// The list leaves the keys of its extra hints to the application.
		if a, found := m.keys.Match(msg, m.focus); found && pickExtra(a) {
			return m.runFromPick(a)
		}
	}
	if m.keys.Is(msg, actBack, m.focus) {
		m.closeModal()
		m.cancelled()
	}
	return nil
}

// pickExtra says whether an action is one of the extra hints of the list of beds.
func pickExtra(a tui.ActionID) bool { return a == actHelpF9 || a == actCmdF8 }

// runFromPick closes the list of beds and runs the action of an extra hint as the main screen does; the demo
// stacks no modals, so the list does not stay open behind the help or the command line.
func (m *model) runFromPick(a tui.ActionID) tea.Cmd {
	m.closeModal()
	return m.run(a, "")
}

// linkOpened reports what the application would do with the address; the kit and the demo open nothing.
func (m *model) linkOpened() {
	m.message = &tui.Message{Kind: tui.MessageStatus, Text: m.text.Lookup(textLinkOpened, explanationURL)}
}

// takeHelpFocus follows the input focus of the help and of the action overview, which take text while their
// search is open.
func (m *model) takeHelpFocus() {
	switch p := m.modal.(type) {
	case *tui.Help:
		m.focus = p.Input()
	case *tui.ActionOverview:
		m.focus = p.Input()
	}
}

// finish runs what the open part answered, for a key and for a click alike; key is the key that names the
// action, empty for a click or enter.
func (m *model) finish(act tui.ActionID, key string) tea.Cmd {
	if act == "" {
		return nil
	}
	switch m.kind {
	case kindHelp, kindExplain:
		switch act {
		case actBack, actHelp, actInfo:
			m.closeModal()
		case actCopy:
			m.message = &tui.Message{Kind: tui.MessageStatus, Text: m.text.Lookup(tui.TextCopyHandedOver)}
			return tea.SetClipboard(m.explanation.Text())
		default:
			// The line to the action overview yields its action, which runs as its key does on the screen.
			m.closeModal()
			return m.run(act, "")
		}
	case kindKeys:
		// The row of the area choice stands for every digit, so only a digit says which area to open. Every
		// other row runs as its click does, so a block of the screen behind still takes its own actions first.
		if act == actArea && key == "" {
			return nil
		}
		if act != actArea {
			key = ""
		}
		m.closeModal()
		// The same way as the line to the action overview in the help; the keys that close it run nothing.
		if act != actBack && act != tui.ActionActions {
			return m.run(act, key)
		}
	case kindQuestion:
		if act == actYes {
			m.count = 0
			m.message = &tui.Message{Kind: tui.MessageResult, Text: m.text.Lookup(textAskDone)}
		} else {
			m.cancelled()
		}
		m.closeModal()
	case kindInput:
		if act != actEnter {
			m.cancelled()
			m.closeModal()
			break
		}
		name := strings.TrimSpace(m.dialog.Value())
		if name == "" {
			m.dialog.SetMessage(&tui.Message{Kind: tui.MessageError, Text: m.text.Lookup(textRenameEmpty)})
			break
		}
		m.journal = name
		m.message = &tui.Message{Kind: tui.MessageResult, Text: m.text.Lookup(textRenameDone, name)}
		m.closeModal()
	case kindNotice:
		m.closeModal()
	case kindPick, kindSuggest:
		if m.kind == kindSuggest && act == actEnter && strings.TrimSpace(m.dialog.Value()) == "" {
			m.dialog.SetMessage(&tui.Message{Kind: tui.MessageError, Text: m.text.Lookup(textSuggestEmpty)})
			break
		}
		m.picked(act)
	case kindReveal:
		m.revealed(act)
	case kindLogFilter:
		m.filtered()
	case kindDocChoice:
		m.closeModal()
	case kindDocClose:
		m.closeDoc(act)
	case kindLeave:
		m.left(act)
	case kindDoctor:
		// The view took the answer; a confirmed repair runs by the command it returned, any other answer ends it.
		if b := m.doctor(); b != nil && !b.view.Busy() {
			m.cancelled()
		}
		m.closeModal()
	}
	return nil
}

// modalClick gives a click or a notch of the wheel to the open part, which holds the only targets.
func (m *model) modalClick(msg tea.MouseMsg) tea.Cmd {
	res := m.mouse.Handle(msg)
	if _, ok := msg.(tea.MouseWheelMsg); ok {
		// A dialog scrolls only under a notch over its details; help and explanation scroll under any notch.
		if m.kind == kindHelp || m.kind == kindExplain || m.kind == kindKeys || m.kind == kindPick || m.kind == kindLogFilter || m.kind == kindDocChoice || res.Zone == tui.ZoneDetail {
			m.modal.Wheel(res.WheelSteps)
		}
		return nil
	}
	act, _ := m.modal.Click(res)
	if m.kind == kindPick && pickExtra(res.Action) {
		return m.runFromPick(res.Action)
	}
	if m.kind == kindNotice && res.Action == actLink {
		m.linkOpened()
		return nil
	}
	m.takeHelpFocus()
	return m.finish(act, "")
}

// commands are what the command line runs: every tab, and the actions that have a name of their own. A
// command names the action a key triggers, so the line is no second way to operate.
// The action that shows the help is "help" beside the area "help"; the kind prefix tells them apart.
func commands(groups []group, text tui.Translator) []tui.Command {
	var cmds []tui.Command
	for _, g := range groups {
		cmds = append(cmds, tui.Command{Name: string(g.area.ID), Kind: tui.CommandGo, Description: textCmdOpen,
			DescriptionArgs: []any{text.Lookup(g.area.Title)}, Area: g.area.ID, Available: tui.Always})
	}
	for _, c := range []struct {
		name   string
		action tui.ActionID
		text   tui.TextID
	}{
		{"theme", actTheme, textKeyTheme}, {"theme-back", actThemeBack, textKeyThemeBack}, {"language", actLanguage, textKeyLanguage}, {"icons", actIcons, textKeyIcons}, {"symbols", actSymbols, textKeySymbols}, {"images", actImages, textKeyImages},
		{"mouse", actMouse, textKeyMouse}, {"usage", tui.ActionUsage, tui.TextCommandUsage}, {"footer", actFooter, textKeyFooter}, {"work", actWork, textKeyWork}, {"work-stop", actWorkStop, textKeyWorkStop}, {"navigation", actNavigate, textKeyNavigation}, {"ask", actAsk, textKeyAsk}, {"rename", actRename, tui.TextKeyRename},
		{"notice", actNotice, textKeyNotice}, {"pick", actPick, textKeyPick}, {"suggest", actSuggest, textKeySuggest}, {"help", actHelp, tui.TextKeyHelp}, {"explain", actInfo, tui.TextKeyInfo},
		{"quit", actQuit, tui.TextKeyQuit},
	} {
		cmds = append(cmds, tui.Command{Name: c.name, Kind: tui.CommandDo, Description: c.text, Action: c.action, Available: tui.Always})
	}
	return append(cmds, doctorview.Command())
}

func (m *model) openCommandLine() {
	m.cmdline.Reset()
	m.cmdline.SetContext(tui.Context{Area: m.area, Tab: m.tab(), Zone: m.zone, Focus: tui.InputNavigation})
	m.cmdOpen = true
}

// commandKey gives a key to the open command line.
func (m *model) commandKey(msg tea.KeyPressMsg) tea.Cmd {
	if msg.String() == "ctrl+c" {
		return tea.Quit
	}
	cmd, done := m.cmdline.Update(msg)
	return m.commandDone(cmd, done)
}

// commandClick gives a click or the wheel to the open command line, which runs a match, the enter key or
// closes on the back key itself, and moves its choice by the wheel anywhere on the screen.
func (m *model) commandClick(msg tea.MouseMsg) tea.Cmd {
	if _, ok := msg.(tea.MouseWheelMsg); ok {
		m.cmdline.Wheel(m.mouse.Handle(msg).WheelSteps)
		return nil
	}
	if _, ok := msg.(tea.MouseClickMsg); !ok {
		return nil
	}
	return m.commandDone(m.cmdline.Click(m.mouse.Handle(msg)))
}

// commandDone closes the line and runs the command it chose, as its key or its tab click would.
func (m *model) commandDone(cmd tui.Command, done bool) tea.Cmd {
	if !done {
		return nil
	}
	m.cmdOpen = false
	switch {
	case cmd.Area != "":
		m.openArea(cmd.Area)
		if cmd.Tab != "" {
			m.tabs[cmd.Area] = cmd.Tab
		}
	case cmd.Action != "":
		return m.run(cmd.Action, "")
	}
	return nil
}

// pathKey gives a key to the open overlay of the path; keys it does not handle never reach the screen behind.
func (m *model) pathKey(msg tea.KeyPressMsg) tea.Cmd {
	if msg.String() == "ctrl+c" {
		return tea.Quit
	}
	choice, _ := m.pathnav.Update(msg)
	m.choose(choice)
	return nil
}

// pathClick gives a click or a notch of the wheel to the open overlay, which holds the only targets.
func (m *model) pathClick(msg tea.MouseMsg) tea.Cmd {
	res := m.mouse.Handle(msg)
	if _, ok := msg.(tea.MouseWheelMsg); ok {
		m.pathnav.Wheel(res.WheelSteps)
		return nil
	}
	choice, _ := m.pathnav.Click(res)
	m.choose(choice)
	return nil
}

// choose runs a choice of the overlay as the click on that tab; the zero value is no choice.
func (m *model) choose(c tui.PathChoice) {
	if c.Area == "" {
		return
	}
	m.openArea(c.Area)
	if c.Tab != "" {
		m.tabs[c.Area] = c.Tab
	}
	if c.Section != "" {
		m.sections[blockKey{c.Area, c.Tab}] = c.Section
	}
	m.zone, m.pathArea = tui.ZonePath, false
	if !m.pathForm() {
		m.zone = tui.ZoneTabs
		switch {
		case c.Section != "":
			m.zone = tui.ZoneSections
		case c.Tab != "":
			m.zone = tui.ZoneSubtabs
		}
	}
}
