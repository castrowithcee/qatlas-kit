package main

import (
	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// pageMessages is the page of the window of the messages, where its keys to remove act.
const pageMessages = "messages"

// actShowSample is the action of a message about a watering job: it opens the sample list.
const actShowSample tui.ActionID = "messages.sample"

// runID is the ID of the message about the failed run of the watering job id.
func runID(id tui.ItemID) string { return "run:" + string(id) }

// report keeps what the person must not miss in the messages; the toast alone would be gone.
func (m *model) report(e tui.InboxEntry) {
	e.Time = m.now()
	if err := m.inbox.Put(e); err != nil {
		m.fail(err)
	}
}

func (m *model) openInbox() {
	v, err := tui.NewInboxView(&m.inbox, tui.InboxViewSpec{Keys: tui.InboxKeys{Back: actBack, Up: actUp, Down: actDown,
		Enter: actEnter, Remove: tui.ActionDelete, RemoveAll: actRemoveAll, PageUp: actPageUp, PageDown: actPageDown,
		First: actFirst, Last: actLast}, CloseOutside: true}, m.keys.Page(pageMessages), m.text)
	if err != nil {
		m.fail(err)
		return
	}
	m.windows.Open(v, func(act tui.ActionID) (tea.Cmd, bool) {
		if act == actBack {
			return nil, true
		}
		return m.run(act, ""), true
	}).Screen(pageMessages)
}
