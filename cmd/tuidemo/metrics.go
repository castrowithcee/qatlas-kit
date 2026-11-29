package main

import (
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// drawMetrics shows the three metric displays with invented values: bars whose level stands in a word beside
// them, a sparkline, and cards, the second drawn as selected.
func (m *model) drawMetrics(room tui.Rect) []string {
	lines := []string{m.title(textMetricsHeading), ""}
	lines = append(lines, m.paragraph(textMetricsBody, room.Width)...)
	lines = append(lines, "")
	bars := []struct {
		label, value, word tui.TextID
		fraction           float64
		level              tui.BarLevel
	}{
		{textMetricCPU, textMetricCPUValue, textMetricOK, 0.42, tui.BarNormal},
		{textMetricMemory, textMetricMemValue, textMetricWarn, 0.78, tui.BarWarn},
		{textMetricDisk, textMetricDiskValue, textMetricCritical, 0.91, tui.BarCritical},
	}
	labelWidth := 0
	for _, b := range bars {
		labelWidth = max(labelWidth, len([]rune(m.text.Lookup(b.label))))
	}
	for _, b := range bars {
		label := tui.Pad(tui.Escape(m.text.Lookup(b.label)), labelWidth)
		tail := tui.Escape(m.text.Lookup(b.value) + " " + m.text.Lookup(b.word))
		width := min(room.Width-labelWidth-len([]rune(tail))-2, 30)
		lines = append(lines, tui.Clip(label+" "+m.styles.Bar(b.fraction, b.level, width)+" "+tail, room.Width))
	}
	trend := tui.Escape(m.text.Lookup(textMetricsTrend))
	load := sampleLoad()
	lines = append(lines, "", tui.Clip(trend+" "+m.styles.Sparkline(load, 0, 100, min(len(load), max(room.Width-len([]rune(trend))-1, 0))), room.Width), "")
	cards := []struct{ title, value, note tui.TextID }{
		{textMetricCPU, textMetricCPUValue, textMetricCPUNote},
		{textMetricMemory, textMetricMemValue, textMetricMemNote},
		{textMetricDisk, textMetricDiskValue, textMetricDiskNote},
	}
	// side by side where they fit at least 16 cells each, else one under the other
	across := room.Width >= len(cards)*17-1
	width := room.Width
	if across {
		width = (room.Width - (len(cards) - 1)) / len(cards)
	}
	var drawn [][]string
	for i, c := range cards {
		drawn = append(drawn, m.styles.Card(m.text.Lookup(c.title), m.text.Lookup(c.value), m.text.Lookup(c.note), width, 5, i == 1))
	}
	if !across {
		for _, d := range drawn {
			lines = append(lines, d...)
		}
		return lines
	}
	for row := range drawn[0] {
		parts := make([]string, len(drawn))
		for i := range drawn {
			parts[i] = drawn[i][row]
		}
		lines = append(lines, strings.Join(parts, " "))
	}
	return lines
}
