package main

import (
	"time"

	"github.com/castrowithcee/qatlas-kit/tui"
)

const (
	textTabHeat          tui.TextID = "demo.tab.heat"
	textSecHeatCols      tui.TextID = "demo.section.heatcols"
	textSecHeatColsShort tui.TextID = "demo.section.heatcols.short"
	textSecHeatRows      tui.TextID = "demo.section.heatrows"
	textSecHeatRowsShort tui.TextID = "demo.section.heatrows.short"
	textHeatHeading      tui.TextID = "demo.heat.heading"
	textHeatBody         tui.TextID = "demo.heat.body"
	textHeatTooNarrow    tui.TextID = "demo.heat.toonarrow"
)

// heatSections are the two sections of the Heatmap tab, one layout each.
func heatSections() []tui.NavSection {
	return []tui.NavSection{
		{ID: "heatcols", Title: textSecHeatCols, Short: textSecHeatColsShort, Key: "w"},
		{ID: "heatrows", Title: textSecHeatRows, Short: textSecHeatRowsShort, Key: "e"},
	}
}

// heatDays are invented values for the weeks up to today: busy workdays, quiet weekends, a few days
// without a value and two the tool flags.
func heatDays(today time.Time) []tui.HeatDay {
	const span = 26 * 7
	days := make([]tui.HeatDay, span)
	for i := range days {
		date := today.AddDate(0, 0, i-span+1)
		v := float64((i*37)%11 + i%4)
		if date.Weekday() == time.Saturday || date.Weekday() == time.Sunday {
			v /= 4
		}
		if i%13 == 5 {
			v = 0
		}
		days[i] = tui.HeatDay{Date: date, Value: v}
	}
	days[span-9].Mark = tui.HeatMark{Glyph: "✗", ASCII: "x", Style: tui.StyleFail}
	days[span-20].Mark = tui.HeatMark{Glyph: "…", ASCII: "~", Style: tui.StyleWarn}
	return days
}

// drawHeat shows the layout of the open section with its legend.
func (m *model) drawHeat(room tui.Rect) []string {
	lines := []string{m.title(textHeatHeading), ""}
	lines = append(lines, m.paragraph(textHeatBody, room.Width)...)
	lines = append(lines, "")
	rows := m.section() == "heatrows"
	want := 36
	if rows {
		want = 50
	}
	width := min(want, room.Width)
	spec := tui.HeatSpec{Days: heatDays(m.now()), Today: m.now(), MaxWeeks: 10}
	var block []string
	if rows {
		block = m.styles.HeatRows(spec, m.text, width)
	} else {
		block = m.styles.HeatColumns(spec, m.text, width)
	}
	if len(block) == 0 {
		block = []string{tui.Clip(tui.Escape(m.text.Lookup(textHeatTooNarrow)), width)}
	}
	return append(append(lines, block...), m.styles.HeatLegend(m.text, width))
}
