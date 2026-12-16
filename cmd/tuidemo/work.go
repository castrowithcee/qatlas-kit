package main

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// workTickEvery is the tick of the wait indicator. The kit starts no timer, so the program owns it and runs
// it only while the work runs.
const workTickEvery = 100 * time.Millisecond

// every is the time between two ticks, shortened where a test waits for them.
func (m *model) every(d time.Duration) time.Duration {
	if m.quick {
		return time.Microsecond
	}
	return d
}

// workTick is the tick of run gen of the work.
type workTick struct{ gen int }

func (m *model) tickCmd() tea.Cmd {
	gen := m.gen
	return tea.Tick(m.every(workTickEvery), func(time.Time) tea.Msg { return workTick{gen} })
}

// startWork starts the pretend work and its tick; running work is left alone, so one tick runs at a time.
func (m *model) startWork() tea.Cmd {
	if m.working {
		return nil
	}
	m.working, m.spinStep = true, 0
	m.gen++
	m.message = &tui.Message{Kind: tui.MessageStatus, Text: m.text.Lookup(textWorkStarted)}
	return m.tickCmd()
}

func (m *model) stopWork() {
	if !m.working {
		return
	}
	m.working = false
	m.message = &tui.Message{Kind: tui.MessageStatus, Text: m.text.Lookup(textWorkStopped)}
}

// tickWork steps the indicator and asks for the next tick; a tick of a stopped or an earlier run ends the chain.
func (m *model) tickWork(t workTick) tea.Cmd {
	if !m.working || t.gen != m.gen {
		return nil
	}
	m.spinStep++
	return m.tickCmd()
}

func (m *model) drawWork(room tui.Rect) ([]string, []tui.Target) {
	lines := []string{m.title(textTabWork), ""}
	lines = append(lines, tui.Wrap(m.text.Lookup(textWorkBody), room.Width)...)
	lines = append(lines, "")
	var targets []tui.Target
	for i, b := range []struct {
		action tui.ActionID
		label  tui.TextID
		kind   tui.ButtonKind
	}{{actWork, textKeyWork, tui.ButtonPrimary}, {actWorkStop, textKeyWorkStop, tui.ButtonNormal}} {
		label := tui.Escape(m.text.Lookup(b.label))
		targets = append(targets, tui.Target{Rect: tui.Rect{Y: len(lines), Width: len([]rune(label)) + 4, Height: 1}, Action: b.action})
		lines = append(lines, m.styles.Button(b.kind, label, m.focused(i)))
	}
	return lines, targets
}
