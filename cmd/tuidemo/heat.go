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
	textHeatBraille      tui.TextID = "demo.heat.braille"
	textHeatSquare       tui.TextID = "demo.heat.square"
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

// drawHeat shows the layout of the open section once per cell form, side by side where the width allows,
// one under the other otherwise, each with its legend.
func (m *model) drawHeat(room tui.Rect) []string {
	lines := []string{m.title(textHeatHeading), ""}
	lines = append(lines, m.paragraph(textHeatBody, room.Width)...)
	lines = append(lines, "")
	rows := m.section() == "heatrows"
	least, want := tui.HeatColumnsMinWidth, 36
	if rows {
		least, want = tui.HeatRowsMinWidth, 50
	}
	const gap = 2
	side := room.Width >= 2*least+gap
	width := min(want, room.Width)
	if side {
		width = min(want, (room.Width-gap)/2)
	}
	forms := []struct {
		cell    tui.HeatCell
		caption tui.TextID
	}{{tui.HeatCellDefault, textHeatSquare}, {tui.HeatCellBraille, textHeatBraille}}
	var blocks [][]string
	for _, f := range forms {
		spec := tui.HeatSpec{Days: heatDays(m.now()), Today: m.now(), Cell: f.cell, MaxWeeks: 10}
		block := []string{m.styles.Render(tui.StyleActive, tui.Clip(tui.Escape(m.text.Lookup(f.caption)), width))}
		if rows {
			block = append(block, m.styles.HeatRows(spec, m.text, width)...)
		} else {
			block = append(block, m.styles.HeatColumns(spec, m.text, width)...)
		}
		if len(block) == 1 {
			block = append(block, tui.Clip(tui.Escape(m.text.Lookup(textHeatTooNarrow)), width))
		}
		block = append(block, m.styles.HeatLegend(f.cell, m.text, width))
		blocks = append(blocks, block)
	}
	if !side {
		for _, b := range blocks {
			lines = append(append(lines, b...), "")
		}
		return lines
	}
	for i := range max(len(blocks[0]), len(blocks[1])) {
		var left, right string
		if i < len(blocks[0]) {
			left = blocks[0][i]
		}
		if i < len(blocks[1]) {
			right = blocks[1][i]
		}
		lines = append(lines, tui.Pad(left, width)+"  "+right)
	}
	return lines
}
