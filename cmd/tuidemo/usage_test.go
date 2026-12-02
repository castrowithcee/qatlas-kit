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

func TestUsageLineEndsItsChainWhenSwitchedOffAndOnAgain(t *testing.T) {
	calls := 0
	m := usageModel(t, &calls)
	m.Init()
	stale := m.usageGen
	_, _ = m.Update(tea.KeyPressMsg{Code: 'W', Text: "W", Mod: tea.ModShift})
	if m.prefs.UsageLine || m.usageOn {
		t.Fatal("the key did not switch the line off")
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
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'W', Text: "W", Mod: tea.ModShift})
	if cmd == nil || !m.prefs.UsageLine || !m.usageOn || m.usageGen == stale {
		t.Fatal("the key did not start a new run")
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
	b.form.Focus(fieldUsage)
	m.refresh()
	m.Update(tea.KeyPressMsg{Code: tea.KeyLeft}) // on comes before off
	if !m.prefs.UsageLine || !m.usageOn {
		t.Fatalf("the form did not switch the line on: %v", b.form.Values()[fieldUsage])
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
	if cmd := m.Init(); cmd != nil || m.usageOn {
		t.Fatal("the line measures without a sampler")
	}
}
