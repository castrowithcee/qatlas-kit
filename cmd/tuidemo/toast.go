package main

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// toastTickEvery moves the bar of the toast. The kit starts no timer, so the program owns the tick and runs it
// only while a toast stands.
const toastTickEvery = 100 * time.Millisecond

type toastTick struct{}

// say shows a toast for what just happened, in place of the one that stands.
func (m *model) say(kind tui.MessageKind, text string) {
	switch kind {
	case tui.MessageError:
		text = m.text.Lookup(tui.TextError, text)
	case tui.MessageWarning:
		text = m.text.Lookup(tui.TextWarning, text)
	}
	m.toast = tui.Toast{Kind: kind, Text: text, Shown: m.now()}
}

// toastCmd asks for the next tick while a toast stands and none is on its way.
func (m *model) toastCmd() tea.Cmd {
	if m.toasting || !m.toast.Active(m.now()) {
		return nil
	}
	m.toasting = true
	return tea.Tick(m.every(toastTickEvery), func(time.Time) tea.Msg { return toastTick{} })
}

// tickToast ends the tick; a toast past its time is dropped, and toastCmd asks for the next tick otherwise.
func (m *model) tickToast() {
	m.toasting = false
	if !m.toast.Active(m.now()) {
		m.toast = tui.Toast{}
	}
}
