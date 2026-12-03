package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/castrowithcee/qatlas-kit/hostmetrics"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// metricSections are the sections of the Metrics tab, one metric display each; the first is the one it opens on.
func metricSections() []tui.NavSection {
	return []tui.NavSection{
		{ID: "bars", Title: textSecBars, Key: "b"},
		{ID: "trend", Title: textSecTrend, Short: textSecTrendShort, Key: "t"},
		{ID: "cards", Title: textSecCards, Key: "c", GroupStart: true},
	}
}

// Levels of a bar, as the usage line takes them (the defaults of tui/hostusage).
const (
	levelWarn = 80
	levelFail = 95
)

// drawMetrics shows the last measurement of this machine, the display of the active section below the text:
// bars whose level stands in a word beside them, a sparkline of the CPU, or cards.
func (m *model) drawMetrics(room tui.Rect) []string {
	lines := []string{m.title(textMetricsHeading), ""}
	lines = append(lines, m.paragraph(textMetricsBody, room.Width)...)
	lines = append(lines, "")
	if !m.measured {
		word := textMetricWaiting
		if m.sample == nil {
			word = textMetricNA
		}
		return append(lines, tui.Clip(tui.Escape(m.text.Lookup(word)), room.Width))
	}
	switch m.section() {
	case "trend":
		lines = append(lines, m.metricTrend(room)...)
		return append(lines, m.metricCharts(room)...)
	case "cards":
		return append(lines, m.metricCards(room)...)
	}
	lines = append(lines, m.metricBars(room)...)
	return append(lines, m.metricGradients(room)...)
}

// percentText is a percentage as the bars and cards show it; a value out of range is held to it.
func percentText(p float64) string { return fmt.Sprintf("%.0f %%", math.Min(math.Max(p, 0), 100)) }

// bytesText is a size in binary units.
func bytesText(n uint64) string {
	v, unit := float64(n), 0
	for ; v >= 1024 && unit < 4; unit++ {
		v /= 1024
	}
	if unit == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", v, []string{"B", "KiB", "MiB", "GiB", "TiB"}[unit])
}

// metricRow is one bar: its raw label, which may hold foreign text, and the value it shows.
type metricRow struct {
	label   string
	percent float64
	ok      bool
}

func (m *model) metricRows() []metricRow {
	s := m.snap
	rows := []metricRow{
		{m.text.Lookup(textMetricCPU), s.CPU.Percent, s.CPU.Available},
		{m.text.Lookup(textMetricMemory), s.Memory.Percent, s.Memory.Available},
	}
	if !s.Swap.Available || s.Swap.Total > 0 { // available with a total of 0 means no swap
		rows = append(rows, metricRow{m.text.Lookup(textMetricSwap), s.Swap.Percent, s.Swap.Available})
	}
	for _, f := range s.Filesystems {
		rows = append(rows, metricRow{f.Path, f.Percent, f.Available})
	}
	for _, g := range s.GPUs {
		rows = append(rows,
			metricRow{m.text.Lookup(textMetricGPU, g.Name), g.Utilization.Percent, g.Utilization.Available},
			metricRow{m.text.Lookup(textMetricGPUMemory, g.Name), g.Memory.Percent, g.Memory.Available})
	}
	return rows
}

func (m *model) metricBars(room tui.Rect) []string {
	rows := m.metricRows()
	na := tui.Escape(m.text.Lookup(textMetricNA))
	labelWidth, valueWidth := 0, 0
	for _, r := range rows {
		labelWidth = max(labelWidth, len([]rune(tui.Escape(r.label))))
		valueWidth = max(valueWidth, len([]rune(percentText(r.percent)+" "+m.text.Lookup(textMetricCritical))))
	}
	labelWidth = min(labelWidth, max(room.Width/3, 8)) // a long name must not push the bar out
	// the bar draws its value, after a warning glyph and blanks: 3 cells more than the value
	width := min(room.Width-labelWidth-1, 30+3+valueWidth)
	var lines []string
	for _, r := range rows {
		label := tui.Pad(m.styles.Truncate(tui.Escape(r.label), labelWidth), labelWidth)
		if !r.ok {
			lines = append(lines, tui.Clip(label+" "+na, room.Width))
			continue
		}
		level, word := tui.BarNormal, textMetricOK
		switch {
		case r.percent >= levelFail:
			level, word = tui.BarCritical, textMetricCritical
		case r.percent >= levelWarn:
			level, word = tui.BarWarn, textMetricWarn
		}
		value := tui.Pad(percentText(r.percent)+" "+m.text.Lookup(word), valueWidth)
		bar := m.styles.BarWith(r.percent/100, width, tui.BarSpec{Level: level, Value: value})
		lines = append(lines, tui.Clip(label+" "+bar, room.Width))
	}
	return lines
}

// gradientRow is one ready-made gradient with the word that names it.
type gradientRow struct {
	label string
	g     tui.Gradient
}

func (m *model) gradientRows() []gradientRow {
	row := func(id tui.TextID, g tui.Gradient) gradientRow { return gradientRow{m.text.Lookup(id), g} }
	return []gradientRow{
		row(textMetricOK, tui.LevelGradient(tui.BarNormal)),
		row(textMetricWarn, tui.LevelGradient(tui.BarWarn)),
		row(textMetricCritical, tui.LevelGradient(tui.BarCritical)),
		row(textGradLoad, tui.LoadGradient()),
		row(textGradCategory, tui.CategoryGradient("example")),
	}
}

// barVariants are the segment forms the demo shows side by side, the default first.
var barVariants = []struct {
	segments tui.BarSegments
	partial  bool
}{
	{tui.SegmentsDefault, false}, {tui.SegmentsBlock, true}, {tui.SegmentsBraille, false}, {tui.SegmentsBraille, true},
}

// metricGradients shows each ready-made gradient as a bar at 73 % in the four segment variants, so the colour
// at every position, the dimmed rest and the end segment with and without a partial fill show.
func (m *model) metricGradients(room tui.Rect) []string {
	rows := m.gradientRows()
	labelWidth := 0
	for _, r := range rows {
		labelWidth = max(labelWidth, len([]rune(tui.Escape(r.label))))
	}
	count := len(barVariants)
	width := min((room.Width-labelWidth-1-(count-1))/count, 20)
	head := tui.Pad("", labelWidth+1)
	for _, v := range barVariants {
		name := m.text.Lookup(textBarBlock)
		if v.segments == tui.SegmentsBraille {
			name = m.text.Lookup(textBarBraille)
		}
		if v.partial {
			name += ", " + m.text.Lookup(textBarPartial)
		} else if v.segments == tui.SegmentsDefault {
			name += " " + m.text.Lookup(textDefault)
		}
		head += tui.Pad(m.styles.Truncate(tui.Escape(name), width), width) + " "
	}
	lines := []string{"", tui.Clip(m.title(textGradHeading), room.Width), tui.Clip(m.styles.Render(tui.StyleHint, head), room.Width)}
	for _, r := range rows {
		label := tui.Pad(m.styles.Truncate(tui.Escape(r.label), labelWidth), labelWidth)
		line := label
		for _, v := range barVariants {
			line += " " + m.styles.BarWith(0.73, width, tui.BarSpec{Gradient: r.g, Segments: v.segments, Partial: v.partial})
		}
		lines = append(lines, tui.Clip(line, room.Width))
	}
	return lines
}

func (m *model) metricTrend(room tui.Rect) []string {
	trend := tui.Escape(m.text.Lookup(textMetricsTrend))
	if len(m.cpuHist) == 0 {
		return []string{tui.Clip(trend+" "+tui.Escape(m.text.Lookup(textMetricNA)), room.Width)}
	}
	return []string{tui.Clip(trend+" "+m.styles.Sparkline(m.cpuHist, 0, 100, max(room.Width-len([]rune(trend))-1, 0)), room.Width)}
}

// metricCard is one card; its texts may hold foreign text, which Card escapes.
type metricCard struct {
	title, value, note string
	trend              []float64 // the recent values under the value, if any
}

func (m *model) metricCardList() []metricCard {
	s, na := m.snap, m.text.Lookup(textMetricNA)
	percent := func(l hostmetrics.Load) string {
		if !l.Available {
			return na
		}
		return percentText(l.Percent)
	}
	amount := func(u hostmetrics.Usage) string {
		if !u.Available {
			return na
		}
		return m.text.Lookup(textMetricOf, bytesText(u.Used), bytesText(u.Total))
	}
	cards := []metricCard{
		{m.text.Lookup(textMetricCPU), percent(s.CPU), "", m.cpuHist},
		{m.text.Lookup(textMetricMemory), percent(hostmetrics.Load{Percent: s.Memory.Percent, Available: s.Memory.Available}), amount(s.Memory), nil},
	}
	disk := metricCard{m.text.Lookup(textMetricDisk), na, "", nil}
	best := -1.0
	for _, f := range s.Filesystems {
		if f.Available && f.Percent > best {
			best = f.Percent
			disk.value, disk.note = percentText(f.Percent), f.Path
		}
	}
	cards = append(cards, disk)
	for _, g := range s.GPUs {
		cards = append(cards, metricCard{m.text.Lookup(textMetricGPU, g.Name), percent(g.Utilization), amount(g.Memory), nil})
	}
	net := metricCard{m.text.Lookup(textMetricNet), na, "", nil}
	if s.Network.Available {
		net.value = m.text.Lookup(textMetricNetIn, bytesText(uint64(max(s.Network.ReceivedPerSecond, 0))))
		net.note = m.text.Lookup(textMetricNetOut, bytesText(uint64(max(s.Network.SentPerSecond, 0))))
	}
	return append(cards, net)
}

func (m *model) metricCards(room tui.Rect) []string {
	cards := m.metricCardList()
	// at most three side by side, each at least 16 cells, so a long card name keeps room; the rest in further rows
	cols := min(max((room.Width+1)/17, 1), 3, len(cards))
	width := (room.Width - (cols - 1)) / cols
	var lines []string
	for start := 0; start < len(cards); start += cols {
		var drawn [][]string
		for _, c := range cards[start:min(start+cols, len(cards))] {
			drawn = append(drawn, m.styles.CardWith(c.title, c.value, c.note, width, 6, false, tui.CardTrend{Values: c.trend, Lo: 0, Hi: 100}))
		}
		for row := range drawn[0] {
			parts := make([]string, len(drawn))
			for i := range drawn {
				parts[i] = drawn[i][row]
			}
			lines = append(lines, strings.Join(parts, " "))
		}
	}
	return lines
}
