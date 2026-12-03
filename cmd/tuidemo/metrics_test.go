package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/hostmetrics"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

func usageOf(percent float64, total uint64) hostmetrics.Usage {
	return hostmetrics.Usage{Used: uint64(percent / 100 * float64(total)), Total: total, Percent: percent, Available: true}
}

// exampleSnapshot is an invented measurement: two graphics cards, one without a memory value, two file
// systems, no swap and a CPU in the warning range.
func exampleSnapshot() hostmetrics.Snapshot {
	return hostmetrics.Snapshot{
		CPU:         hostmetrics.Load{Percent: 83, Available: true},
		Memory:      usageOf(50, 16<<30),
		Swap:        hostmetrics.Usage{Available: true},
		Filesystems: []hostmetrics.Filesystem{{Path: "/example/data", Usage: usageOf(40, 100<<30)}, {Path: "/example/full", Usage: usageOf(97, 50<<30)}},
		Network:     hostmetrics.Network{ReceivedPerSecond: 2048, SentPerSecond: 512, Available: true},
		GPUs: []hostmetrics.GPU{
			{Name: "Example GPU A", Utilization: hostmetrics.Load{Percent: 12, Available: true}, Memory: usageOf(25, 8<<30)},
			{Name: "Example GPU B", Utilization: hostmetrics.Load{Percent: 5, Available: true}},
		},
	}
}

// metricsShown draws the three sections of the metrics tab at the given width.
func metricsShown(m *model, width int) string {
	m.Update(tea.WindowSizeMsg{Width: width, Height: 40})
	m.area, m.tabs["overview"] = "overview", "metrics"
	var shown string
	for _, section := range []string{"bars", "trend", "cards"} {
		m.sections[blockKey{"overview", "metrics"}] = tui.NavSectionID(section)
		m.refresh()
		shown += m.view
	}
	return shown
}

func TestOverviewMetricsTabShowsTheMeasurementInBothLanguages(t *testing.T) {
	for _, tt := range []struct {
		language string
		want     []string
		absent   []string
	}{
		{uiprefs.LanguageEnglish, []string{"warning", "critical", "ok", "GPU Example GPU A", "GPU Example GPU B memory", "not available", "/example/full", "50 %", "2.0 GiB of 8.0 GiB", "In 2.0 KiB/s", "Out 512 B/s", "CPU load, recent measurements", "⣿"}, []string{"Swap"}},
		{uiprefs.LanguageGerman, []string{"Warnung", "kritisch", "GPU Example GPU A", "GPU-Speicher Example GPU B", "nicht verfügbar", "/example/full", "2.0 GiB von 8.0 GiB", "Ein 2.0 KiB/s", "Aus 512 B/s", "CPU-Last, letzte Messungen", "⣿"}, []string{"Swap"}},
	} {
		m := testModel(t, uiprefs.IconsNone)
		m.setLanguage(tt.language)
		m.snap, m.measured = exampleSnapshot(), true
		m.cpuHist = []float64{10, 50, 83}
		shown := metricsShown(m, 100)
		for _, w := range tt.want {
			if !strings.Contains(shown, w) {
				t.Errorf("%s: the sections lack %q:\n%s", tt.language, w, shown)
			}
		}
		for _, w := range tt.absent {
			if strings.Contains(shown, w) {
				t.Errorf("%s: the sections show %q for a host without it:\n%s", tt.language, w, shown)
			}
		}
		if strings.Contains(shown, "invented") || strings.Contains(shown, "42 %") {
			t.Errorf("%s: the old invented values are still there", tt.language)
		}
	}
}

func TestOverviewMetricsTabFitsEverySizeWithoutAMeasurement(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.sample = fakeSampler(new(int), 1)
	metricsShown(m, minWidth)
	if !strings.Contains(m.view, "measuring") {
		t.Errorf("no wait text before the first measurement:\n%s", m.view)
	}
	m.sample = nil
	m.refresh()
	if !strings.Contains(m.view, "not available") {
		t.Errorf("no word for a platform without a source:\n%s", m.view)
	}
	m.sample = fakeSampler(new(int), 1)
	m.snap, m.measured = exampleSnapshot(), true
	for _, width := range []int{minWidth - 2, 60, 120} {
		for _, section := range []tui.NavSectionID{"bars", "trend", "cards"} {
			m.sections[blockKey{"overview", "metrics"}] = section
			for _, line := range m.drawMetrics(tui.Rect{Width: width, Height: 30}) {
				if w := len([]rune(ansi.Strip(line))); w > width {
					t.Fatalf("%s at %d: a line is %d cells wide: %q", section, width, w, line)
				}
			}
		}
	}
}

func TestOverviewMetricsTabShowsUnavailableValuesNotZero(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.snap, m.measured = hostmetrics.Snapshot{}, true
	m.sections[blockKey{"overview", "metrics"}] = "bars"
	shown := metricsShown(m, 100)
	if strings.Contains(shown, "0 %") || strings.Count(shown, "not available") < 4 {
		t.Errorf("a missing value shows as zero or not at all:\n%s", shown)
	}
}

func TestOverviewMetricsTabMasksForeignNames(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	snap := exampleSnapshot()
	snap.GPUs[0].Name = "Bad\x1b[31m\nName"
	snap.Filesystems[0].Path = "/bad\x1b]0;x\a"
	m.snap, m.measured = snap, true
	shown := metricsShown(m, 100)
	if strings.Contains(shown, "\x1b[31m") || strings.Contains(shown, "\x1b]0") || strings.Contains(shown, "\a") || !strings.Contains(shown, `\x1b`) {
		t.Errorf("a control character of a name reaches the screen:\n%q", shown)
	}
}

func TestOverviewMetricsBarsShowTheSegmentVariants(t *testing.T) {
	for _, icons := range []string{uiprefs.IconsUnicode, uiprefs.IconsNone} {
		m := testModel(t, icons)
		m.snap, m.measured = exampleSnapshot(), true
		shown := ansi.Strip(metricsShown(m, 100))
		for _, w := range []string{"Segment variants", "load", "category", "braille", "block", "partial"} {
			if !strings.Contains(shown, w) {
				t.Errorf("%s: the bars lack %q:\n%s", icons, w, shown)
			}
		}
	}
}

func TestOverviewMetricsTrendShowsTheChartVariantsSideBySide(t *testing.T) {
	for _, icons := range []string{uiprefs.IconsUnicode, uiprefs.IconsNone} {
		m := testModel(t, icons)
		m.snap, m.measured = exampleSnapshot(), true
		m.cpuHist = []float64{10, 50, 83}
		shown := ansi.Strip(metricsShown(m, 100))
		for _, w := range []string{"area, colour by height", "line, colour by value"} {
			if !strings.Contains(shown, w) {
				t.Errorf("%s: the trend lacks %q:\n%s", icons, w, shown)
			}
		}
		if icons == uiprefs.IconsUnicode && !strings.ContainsAny(shown, "⣀⣿⡇") {
			t.Errorf("no braille in the charts:\n%s", shown)
		}
		var sideBySide bool
		for _, l := range strings.Split(shown, "\n") {
			sideBySide = sideBySide || (strings.Contains(l, "area, colour by height") && strings.Contains(l, "area, colour by value"))
		}
		if !sideBySide {
			t.Errorf("%s: the first two variants are not on one line:\n%s", icons, shown)
		}
	}
}
