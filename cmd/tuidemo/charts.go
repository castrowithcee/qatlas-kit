package main

import (
	"math"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// chartHeight is the number of lines of each chart of the demo.
const chartHeight = 4

// chartVariant is one look of a chart with the word that names it.
type chartVariant struct {
	label tui.TextID
	opts  tui.ChartOptions
}

func chartVariants() []chartVariant {
	return []chartVariant{
		{textChartAreaHeight, tui.ChartOptions{}},
		{textChartAreaValue, tui.ChartOptions{Color: tui.ChartColorValue}},
		{textChartLineHeight, tui.ChartOptions{Fill: tui.ChartLine}},
		{textChartLineValue, tui.ChartOptions{Fill: tui.ChartLine, Color: tui.ChartColorValue}},
	}
}

// exampleSeries is an invented load curve of n values from 0 to 100.
func exampleSeries(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		x := float64(i)
		out[i] = math.Min(math.Max(50+35*math.Sin(x/5)+15*math.Sin(x/1.7), 0), 100)
	}
	return out
}

// metricCharts shows the chart variants side by side in two columns, one column where the room is narrow.
func (m *model) metricCharts(room tui.Rect) []string {
	cols := 2
	if room.Width < 2*24+2 {
		cols = 1
	}
	width := (room.Width - 2*(cols-1)) / cols
	series := exampleSeries(2 * width)
	lines := []string{"", tui.Clip(m.title(textChartHeading), room.Width)}
	variants := chartVariants()
	for start := 0; start < len(variants); start += cols {
		var labels []string
		var charts [][]string
		for _, v := range variants[start:min(start+cols, len(variants))] {
			labels = append(labels, tui.Pad(m.styles.Truncate(tui.Escape(m.text.Lookup(v.label)), width), width))
			charts = append(charts, m.styles.Chart(series, 0, 100, width, chartHeight, v.opts))
		}
		lines = append(lines, strings.Join(labels, "  "))
		for row := 0; row < chartHeight; row++ {
			parts := make([]string, len(charts))
			for i := range charts {
				parts[i] = charts[i][row]
			}
			lines = append(lines, strings.Join(parts, "  "))
		}
	}
	return lines
}
