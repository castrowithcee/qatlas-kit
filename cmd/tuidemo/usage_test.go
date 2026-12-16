package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/hostmetrics"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// fakeSampler answers with an invented measurement and counts its calls.
func fakeSampler(calls *int, cpu float64) sampler {
	return func(context.Context) (hostmetrics.Snapshot, error) {
		*calls++
		return hostmetrics.Snapshot{CPU: hostmetrics.Load{Percent: cpu, Available: true}}, nil
	}
}

func usageModel(t *testing.T, calls *int) *model {
	m := testModel(t, uiprefs.IconsNone)
	m.sample = fakeSampler(calls, 42)
	return m
}

// feed runs the command a step returned and delivers its message, as the program would.
func feed(t *testing.T, m *model, cmd tea.Cmd) tea.Cmd {
	t.Helper()
	if cmd == nil {
		t.Fatal("no command to run")
	}
	_, next := m.Update(cmd())
	return next
}

func TestUsageLineMeasuresInTheCommandAndTicksEveryTwoSeconds(t *testing.T) {
	calls := 0
	m := usageModel(t, &calls)
	if !m.prefs.UsageLine {
		t.Fatal("the line is off by default")
	}
	m.Init()
	if calls != 0 {
		t.Fatal("Init measured on the screen's thread")
	}
	m.Update(m.sampleCmd()()) // the result of the first measurement
	if calls != 1 || len(m.usage) == 0 {
		t.Fatalf("calls %d, values %v", calls, m.usage)
	}
	m.refresh()
	if !strings.Contains(m.view, "42%") {
		t.Fatalf("no value in the line:\n%s", m.view)
	}
	// The result schedules the tick, the tick the next measurement.
	_, tick := m.Update(usageSampled{gen: m.usageGen, snap: hostmetrics.Snapshot{}})
	if tick == nil {
		t.Fatal("no tick after a result")
	}
	if _, next := m.Update(usageTick{m.usageGen}); next == nil {
		t.Fatal("no measurement after a tick")
	}
	if usageEvery.Seconds() != 2 {
		t.Fatalf("tick %v", usageEvery)
	}
}

// runAction runs an action as its command does and draws the screen once, which starts or ends the chain of the line.
func runAction(m *model, action tui.ActionID) tea.Cmd {
	m.run(action, "")
	_, cmd := m.Update(nil)
	return cmd
}

func TestUsageLineEndsItsChainWhenSwitchedOffAndOnAgain(t *testing.T) {
	calls := 0
	m := usageModel(t, &calls)
	m.Init()
	stale := m.usageGen
	runAction(m, tui.ActionUsage)
	if m.prefs.UsageLine || m.usageOn {
		t.Fatal("the command did not switch the line off")
	}
	if _, cmd := m.Update(usageTick{stale}); cmd != nil {
		t.Error("a tick of the earlier run went on")
	}
	if _, cmd := m.Update(usageSampled{gen: stale}); cmd != nil {
		t.Error("a result of the earlier run went on")
	}
	m.refresh()
	if strings.Contains(m.view, "42%") {
		t.Error("the line shows while off")
	}
	cmd := runAction(m, tui.ActionUsage)
	if cmd == nil || !m.prefs.UsageLine || !m.usageOn || m.usageGen == stale {
		t.Fatal("the command did not start a new run")
	}
}

func TestUsageLineFailedMeasurementKeepsTheValuesAndTheChain(t *testing.T) {
	calls := 0
	m := usageModel(t, &calls)
	m.Init()
	m.Update(m.sampleCmd()())
	before := m.usage
	_, cmd := m.Update(usageSampled{gen: m.usageGen, err: errors.New("source failed")})
	if cmd == nil || len(m.usage) != len(before) {
		t.Fatal("a failed measurement ended the chain or dropped the values")
	}
}

func TestUsageLineSwitchesByCommandAndSettingsForm(t *testing.T) {
	calls := 0
	m := usageModel(t, &calls)
	m.run(actCommands, "")
	for _, c := range "usage" {
		m.Update(tea.KeyPressMsg{Code: c, Text: string(c)})
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.prefs.UsageLine {
		t.Fatal("the command did not switch the line off")
	}

	m.openArea("settings")
	m.tabs["settings"] = "look"
	m.zone = tui.ZoneForm
	b := m.blocks[blockKey{"settings", "look"}].(*formBlock)
	b.form.Focus(uiprefs.FieldUsageLine)
	m.refresh()
	m.Update(tea.KeyPressMsg{Code: tea.KeyLeft}) // on comes before off
	if !m.prefs.UsageLine || !m.usageOn {
		t.Fatalf("the form did not switch the line on: %v", b.form.Values()[uiprefs.FieldUsageLine])
	}

	b.form.Focus(fieldUsageAl)
	m.refresh()
	m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if m.usageAlign != tui.UsageLeft {
		t.Fatalf("the form did not move the line to the left: %v", m.usageAlign)
	}
}

func TestClickOnTheUsageLineOpensMetrics(t *testing.T) {
	calls := 0
	m := usageModel(t, &calls)
	m.Init()
	m.Update(m.sampleCmd()())
	m.refresh()
	if m.tab() == "metrics" {
		t.Fatal("metrics is open at the start")
	}
	if _, ok := clickForCmd(m, actUsageOpen); !ok {
		t.Fatalf("no click target on the line:\n%s", m.view)
	}
	if m.area != "overview" || m.tab() != "metrics" {
		t.Fatalf("area %q tab %q", m.area, m.tab())
	}
}

func TestUsageLineNeedsNoHostWithoutASampler(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	if cmd := m.Init(); !onlyAsksForImages(cmd) || m.usageOn {
		t.Fatal("the line measures without a sampler")
	}
}

// setLine presses the key of the usage line until it shows or hides as wanted.
func setLine(m *model, on bool) {
	if m.prefs.UsageLine != on {
		runAction(m, tui.ActionUsage)
	}
}

func showTab(m *model, tab string) tea.Cmd {
	m.area, m.tabs["overview"] = "overview", tui.TabID(tab)
	_, cmd := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return cmd
}

func TestMetricsTabMeasuresWithTheLineOffAndEndsWithBoth(t *testing.T) {
	calls := 0
	m := usageModel(t, &calls)
	m.Init()
	setLine(m, false)
	if m.usageOn {
		t.Fatal("the chain runs with nothing to show")
	}
	if cmd := showTab(m, "metrics"); onlyAsksForImages(cmd) || !m.usageOn {
		t.Fatal("the open Metrics tab did not start the chain")
	}
	run := m.usageGen
	// The line comes and goes while the tab shows: the same run goes on, so no second chain starts.
	setLine(m, true)
	setLine(m, false)
	if !m.usageOn || m.usageGen != run {
		t.Fatalf("switching the line restarted the chain: on %v, run %d, was %d", m.usageOn, m.usageGen, run)
	}
	if _, cmd := m.Update(usageTick{run}); cmd == nil {
		t.Fatal("the tick of the run was dropped")
	}
	if cmd := showTab(m, "about"); !onlyAsksForImages(cmd) || m.usageOn {
		t.Fatal("the chain goes on with neither line nor tab")
	}
	if _, cmd := m.Update(usageTick{run}); cmd != nil {
		t.Error("a tick of the ended run went on")
	}
	if _, cmd := m.Update(usageSampled{gen: run}); cmd != nil {
		t.Error("a result of the ended run went on")
	}
}

func TestMetricsTabAndLineInTurnStartOneChainEach(t *testing.T) {
	calls := 0
	m := usageModel(t, &calls)
	m.Init()
	setLine(m, false)
	showTab(m, "metrics")
	first := m.usageGen
	setLine(m, true)
	showTab(m, "about") // the line still shows: the run goes on
	if !m.usageOn || m.usageGen != first {
		t.Fatalf("the line lost its run: on %v, run %d, was %d", m.usageOn, m.usageGen, first)
	}
	setLine(m, false)
	if m.usageOn {
		t.Fatal("the chain outlived line and tab")
	}
	showTab(m, "metrics")
	second := m.usageGen
	if second == first {
		t.Fatal("a new run reuses the generation of an ended one")
	}
	if _, cmd := m.Update(usageTick{first}); cmd != nil {
		t.Error("a tick of the earlier run went on beside the new one")
	}
	if _, cmd := m.Update(usageTick{second}); cmd == nil {
		t.Error("the new run has no tick")
	}
}

func TestMeasurementKeepsTheSnapshotAndABoundedCPUHistory(t *testing.T) {
	calls := 0
	m := usageModel(t, &calls)
	m.Init()
	for i := 0; i < cpuHistMax+10; i++ {
		m.Update(usageSampled{gen: m.usageGen, snap: hostmetrics.Snapshot{CPU: hostmetrics.Load{Percent: float64(i % 100), Available: true}}})
	}
	m.Update(usageSampled{gen: m.usageGen, snap: hostmetrics.Snapshot{}}) // not available: no point in the history
	m.Update(usageSampled{gen: m.usageGen, err: errors.New("source failed")})
	if len(m.cpuHist) != cpuHistMax || m.cpuHist[len(m.cpuHist)-1] != float64((cpuHistMax+9)%100) || !m.measured {
		t.Fatalf("history %d long, last %v, measured %v", len(m.cpuHist), m.cpuHist[len(m.cpuHist)-1], m.measured)
	}
	if m.snap.CPU.Available {
		t.Error("the failed measurement replaced the snapshot or the unavailable one was dropped")
	}
}
