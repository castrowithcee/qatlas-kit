package main

import (
	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/highlight"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// markdownBlock is a MarkdownView of the sample notes. A link the person opens is only reported: the workbench opens
// nothing.
type markdownBlock struct {
	view *tui.MarkdownView
}

func newMarkdownBlock(m *model) (*markdownBlock, error) {
	view, err := tui.NewMarkdownView(tui.MarkdownViewSpec{Keys: tui.MarkdownViewKeys{
		Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst, Last: actLast,
		Search: actSearch, Enter: actEnter, Back: actBack, NextMatch: tui.ActionLogNextMatch, PrevMatch: tui.ActionLogPrevMatch,
		NextLink: tui.ActionMarkdownNextLink, PrevLink: tui.ActionMarkdownPrevLink},
		Highlight: highlight.Highlight}, m.tabKeys("views", "markdown"), m.text)
	if err != nil {
		return nil, err
	}
	view.SetText(sampleMarkdown)
	return &markdownBlock{view: view}, nil
}

func (m *model) markdownView() *markdownBlock {
	b, _ := m.blocks[blockKey{"views", "markdown"}].(*markdownBlock)
	return b
}

// markdownCmd is the command that formats the text and then colours its code, see tui.MarkdownView.Parse.
func (m *model) markdownCmd() tea.Cmd {
	b := m.markdownView()
	if b == nil {
		return nil
	}
	return b.view.Parse()
}

// opened reports the link the person opened. Its destination is foreign content, so it is escaped.
func (b *markdownBlock) opened(m *model) {
	if link, ok := b.view.TakeLink(); ok {
		m.say(tui.MessageResult, m.text.Lookup(textMarkdownLink, tui.Escape(link.Destination)))
	}
}

func (b *markdownBlock) zones() []tui.FocusZone             { return []tui.FocusZone{tui.ZoneRows} }
func (b *markdownBlock) focus(tui.FocusZone)                {}
func (b *markdownBlock) input(tui.FocusZone) tui.InputFocus { return b.view.Input() }
func (b *markdownBlock) wheel(res tui.MouseResult)          { b.view.Wheel(res.WheelSteps) }
func (b *markdownBlock) paste(text string)                  { b.view.Paste(text) }
func (b *markdownBlock) hints(tui.FocusZone) []tui.Hint     { return b.view.Hints() }

func (b *markdownBlock) key(m *model, msg tea.KeyPressMsg) bool {
	handled := b.view.Update(msg)
	b.opened(m)
	return handled
}

func (b *markdownBlock) click(m *model, res tui.MouseResult) {
	b.view.Click(res)
	b.opened(m)
}

func (b *markdownBlock) act(m *model, action tui.ActionID) bool {
	switch {
	case action == actSearch:
		m.zone = tui.ZoneRows
	case m.zone != tui.ZoneRows:
		return false
	}
	handled := b.view.Act(action)
	b.opened(m)
	return handled
}

func (b *markdownBlock) draw(m *model, room tui.Rect) ([]string, []tui.Target) {
	lines := m.note(textNoteViewMarkdown, room)
	view, ts := b.view.View(m.styles, room.Width, max(room.Height-len(lines), 0))
	return underNote(lines, view, ts)
}
