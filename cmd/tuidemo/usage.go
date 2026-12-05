package main

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/hostmetrics"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/hostusage"
)

// usageEvery is the tick of the usage line. The kit starts no timer, so the program owns it and runs it only
// while the line shows.
const usageEvery = 2 * time.Second

// cpuHistMax bounds the CPU history; it is longer than any terminal line, so the trend always fills the line.
const cpuHistMax = 400

// actUsageOpen is the click on a value of the usage line; it opens the metrics tab.
const actUsageOpen tui.ActionID = "usage.open"

// usageKey is the key of tui.ActionUsage: a free letter, since the kit gives the action no standard key.
const usageKey = "W"

// sampler measures the host once; the program takes hostmetrics.Sampler.Sample, tests an invented one.
type sampler func(context.Context) (hostmetrics.Snapshot, error)

// usageTick asks for the next measurement of run gen; usageSampled is its result.
type (
	usageTick    struct{ gen int }
	usageSampled struct {
		gen  int
		snap hostmetrics.Snapshot
		err  error
	}
)

// measuring tells whether a measurement is wanted: the usage line shows or the Metrics tab is open.
func (m *model) measuring() bool {
	return m.sample != nil && (m.prefs.UsageLine || (m.area == "overview" && m.tab() == "metrics"))
}

// usageCmd starts or ends the measuring chain to match what shows, so a key, a command, the settings form and
// a tab change share one path. One run is one generation: a tick or result of an earlier one is dropped. The
// measurement runs in the command, never in Update, so a slow source cannot block the screen.
func (m *model) usageCmd() tea.Cmd {
	switch want := m.measuring(); {
	case want && !m.usageOn:
		m.usageOn = true
		m.usageGen++
		return m.sampleCmd()
	case !want && m.usageOn:
		m.usageOn = false
		m.usageGen++ // a tick or a result of the earlier run ends the chain
	}
	return nil
}

func (m *model) sampleCmd() tea.Cmd {
	gen, sample := m.usageGen, m.sample
	return func() tea.Msg {
		snap, err := sample(context.Background())
		return usageSampled{gen, snap, err}
	}
}

func (m *model) tickUsage(t usageTick) tea.Cmd {
	if !m.usageOn || t.gen != m.usageGen {
		return nil
	}
	return m.sampleCmd()
}

// takeUsage keeps the snapshot, its usage values and the CPU history of a measurement and asks for the next
// tick; a result of an earlier run is dropped.
func (m *model) takeUsage(s usageSampled) tea.Cmd {
	if !m.usageOn || s.gen != m.usageGen {
		return nil
	}
	gen := s.gen
	if s.err == nil {
		m.snap, m.measured = s.snap, true
		if s.snap.CPU.Available {
			m.cpuHist = append(m.cpuHist, s.snap.CPU.Percent)[max(len(m.cpuHist)+1-cpuHistMax, 0):]
		}
		m.usage, _ = hostusage.Values(s.snap, hostusage.Options{Charset: m.charset}) // zero options never fail
	}
	return tea.Tick(usageEvery, func(time.Time) tea.Msg { return usageTick{gen} })
}

// setUsage shows or hides the line.
func (m *model) setUsage(on bool) {
	m.prefs.UsageLine = on
	m.changed(tui.TextKeyUsage, m.onOff(on))
}

func (m *model) setUsageAlign(a tui.UsageAlign) {
	m.usageAlign = a
	m.changed(textSettingUsageAlign, m.text.Lookup(usageAlignText(a)))
}

func usageAlignText(a tui.UsageAlign) tui.TextID {
	if a == tui.UsageLeft {
		return textUsageLeft
	}
	return textUsageRight
}

// openUsage opens the page the line stands for.
func (m *model) openUsage() {
	m.openArea("overview")
	m.tabs["overview"] = "metrics"
}
