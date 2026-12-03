package tui

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// HeatCell is the form of one day in a heatmap. The zero value is HeatCellDefault, which draws the square.
// Both forms stay selectable by name.
type HeatCell uint8

const (
	// HeatCellDefault is the form the kit prefers, currently HeatCellSquare. It is the zero value, so a
	// spec without Cell and one with HeatCellSquare look the same.
	HeatCellDefault HeatCell = iota
	// HeatCellBraille draws a braille block whose dots rise with the level, so form and colour say the same.
	HeatCellBraille
	// HeatCellSquare draws a filled square in the colour of the level; only the colour tells the levels apart.
	HeatCellSquare
)

// Heatmap geometry. A day is heatDayCells cells wide; a week row may use twice that where the width allows.
const (
	heatDayCells   = 2
	heatLabelCols  = 4 // the weekday label of the column layout
	heatLabelRows  = 7 // the date that leads a week row, "Mon 02"
	heatLevels     = 5
	heatNameLength = 3 // the month name is cut to this many characters
)

// HeatColumnsMinWidth is the least width HeatColumns draws in: the label and one week.
const HeatColumnsMinWidth = heatLabelCols + heatDayCells

// HeatRowsMinWidth is the least width HeatRows draws in: the label and seven narrow days.
const HeatRowsMinWidth = heatLabelRows + 7*(heatDayCells+1) - 1

// heatRowsWideWidth is the width from which HeatRows draws wide days.
const heatRowsWideWidth = heatLabelRows + 7*(2*heatDayCells+1) - 1

// Where a level cannot rest on colour, a glyph carries it.
var (
	heatShade = [heatLevels]string{"·", "░", "▒", "▓", "█"}
	heatASCII = [heatLevels]string{".", "-", "=", "+", "#"}
	// The braille glyphs fill from the bottom: 1, 2, 4, 6 and 8 dots.
	heatBraille = [heatLevels]string{"⢀", "⣀", "⣤", "⣶", "⣿"}
)

// HeatMark replaces the level of a day with a mark of the tool, such as a day it flags. Glyph is one symbol
// of one cell and ASCII one printable ASCII character for an ASCII terminal; Style names the role of both.
// A mark that fails Check is ignored and the day shows its level.
type HeatMark struct {
	Glyph, ASCII string
	Style        TextStyle
}

// Check reports why m cannot be drawn: Glyph must pass CheckIcon and be one cell wide, ASCII one printable
// ASCII character. The zero mark is valid and means no mark. A tool checks its marks in a test.
func (m HeatMark) Check() error {
	if m == (HeatMark{}) {
		return nil
	}
	if err := CheckIcon(m.Glyph); err != nil {
		return err
	}
	if ansi.StringWidth(m.Glyph) != 1 {
		return fmt.Errorf("heat mark %q is not one cell wide", m.Glyph)
	}
	if len(m.ASCII) != 1 || m.ASCII[0] < 0x21 || m.ASCII[0] > 0x7e {
		return fmt.Errorf("heat mark ASCII form %q is not one printable ASCII character", m.ASCII)
	}
	return nil
}

func (m HeatMark) set() bool { return m != (HeatMark{}) && m.Check() == nil }

// HeatDay is one day of a heatmap. Only the calendar day of Date counts, in the zone it is given in. A value
// that is not above zero, NaN or infinite means no value. A later entry for the same day replaces an earlier.
type HeatDay struct {
	Date  time.Time
	Value float64
	Mark  HeatMark
}

// HeatSpec is the content of a heatmap. The days run from the earliest of Days to Today, a day without an
// entry having no value; days after Today stay empty. A zero Today is the latest day of Days.
type HeatSpec struct {
	Days  []HeatDay
	Today time.Time
	Cell  HeatCell
	// MaxWeeks limits the weeks drawn; 0 means as many as the width holds.
	MaxWeeks int
}

// HeatLevels returns the level of every value: 0 for a value that is not above zero, else 1 to 4 by the
// quartile of the value among the values above zero (nearest rank), so a few busy days do not flatten the rest.
// A value equal to a quartile bound takes the lower level.
func HeatLevels(values []float64) []int {
	var have []float64
	for _, v := range values {
		if heatHasValue(v) {
			have = append(have, v)
		}
	}
	slices.Sort(have)
	var bounds [heatLevels - 2]float64
	for i := range bounds {
		if len(have) > 0 {
			rank := ((i+1)*25*len(have) + 99) / 100
			bounds[i] = have[max(rank, 1)-1]
		}
	}
	levels := make([]int, len(values))
	for i, v := range values {
		if !heatHasValue(v) {
			continue
		}
		levels[i] = 1
		for _, b := range bounds {
			if v > b {
				levels[i]++
			}
		}
	}
	return levels
}

func heatHasValue(v float64) bool { return v > 0 && !math.IsInf(v, 0) }

// heatDate is the calendar day of t as midnight UTC, so adding days never meets a daylight saving change.
func heatDate(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// heatGrid holds the weeks to draw: the Monday of the first, and the mark of every cell, "" for an empty one.
type heatGrid struct {
	monday time.Time
	weeks  int
	cells  [][7]string // by week, then Monday to Sunday, each already n cells wide
}

// heatWeeks lays out at most fit of the newest weeks of spec (and spec.MaxWeeks), each day as a cell n cells wide. It
// reports false where there is nothing to draw.
func (s Styles) heatWeeks(spec HeatSpec, fit, n int) (heatGrid, bool) {
	var g heatGrid
	if len(spec.Days) == 0 || fit < 1 {
		return g, false
	}
	byDay := map[time.Time]HeatDay{}
	first, last := heatDate(spec.Days[0].Date), heatDate(spec.Days[0].Date)
	for _, d := range spec.Days {
		day := heatDate(d.Date)
		byDay[day] = d
		first, last = minTime(first, day), maxTime(last, day)
	}
	today := last
	if !spec.Today.IsZero() {
		today = heatDate(spec.Today)
	}
	if today.Before(first) {
		return g, false
	}
	offset := (int(first.Weekday()) + 6) % 7
	total := (offset + int(today.Sub(first).Hours()/24) + 7) / 7
	weeks := min(total, fit)
	if spec.MaxWeeks > 0 {
		weeks = min(weeks, spec.MaxWeeks)
	}
	g.weeks = weeks
	g.monday = first.AddDate(0, 0, -offset+7*(total-weeks))
	var values []float64
	var days []time.Time
	for i := range weeks * 7 {
		day := g.monday.AddDate(0, 0, i)
		if day.Before(first) || day.After(today) {
			continue
		}
		days = append(days, day)
		values = append(values, byDay[day].Value)
	}
	levels := HeatLevels(values)
	level := map[time.Time]int{}
	for i, day := range days {
		level[day] = levels[i]
	}
	g.cells = make([][7]string, weeks)
	for w := range g.cells {
		for d := range g.cells[w] {
			day := g.monday.AddDate(0, 0, 7*w+d)
			if _, ok := level[day]; !ok {
				g.cells[w][d] = strings.Repeat(" ", n)
				continue
			}
			g.cells[w][d] = s.heatCell(spec.Cell, level[day], byDay[day].Mark, n)
		}
	}
	return g, true
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func maxTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// heatCell is the mark of a level, or of the day's own mark, n cells wide.
func (s Styles) heatCell(cell HeatCell, level int, mark HeatMark, n int) string {
	if mark.set() {
		glyph := mark.Glyph
		if s.charset != CharsetUnicode {
			glyph = mark.ASCII
		}
		return s.Render(mark.Style, strings.Repeat(glyph, n))
	}
	level = max(0, min(level, heatLevels-1))
	heat := s.palette.Heat[level]
	if s.profile > ProfileANSI16 && s.profile <= ProfileTrueColor && heat != "" {
		glyph := heatASCII[level]
		if s.charset == CharsetUnicode {
			glyph = heatBraille[level]
			if cell != HeatCellBraille {
				glyph = "■"
			}
		}
		return lipgloss.NewStyle().Foreground(lipgloss.Color(string(heat))).Render(strings.Repeat(glyph, n))
	}
	// Without colour, and with 16 colours, which are too few greens for four levels, the glyph carries the level.
	glyph := heatASCII[level]
	if s.charset == CharsetUnicode {
		glyph = heatShade[level]
	}
	style := StyleHint
	if level > 0 {
		style = StyleOK
	}
	return s.Render(style, strings.Repeat(glyph, n))
}

// heatName is the first characters of a catalog name, escaped.
func heatName(text string, n int) string {
	return Clip(Escape(text), n)
}

var (
	heatMonthIDs = [12]TextID{TextCalMonthJan, TextCalMonthFeb, TextCalMonthMar, TextCalMonthApr, TextCalMonthMay,
		TextCalMonthJun, TextCalMonthJul, TextCalMonthAug, TextCalMonthSep, TextCalMonthOct, TextCalMonthNov, TextCalMonthDec}
	// Monday first.
	heatWeekdayIDs = [7]TextID{TextCalDayMon, TextCalDayTue, TextCalDayWed, TextCalDayThu, TextCalDayFri, TextCalDaySat, TextCalDaySun}
)

func heatMonth(text Translator, t time.Time) string {
	return heatName(text.Lookup(heatMonthIDs[t.Month()-1]), heatNameLength)
}

// heatLine pads a line to width cells and cuts what is wider.
func heatLine(line string, width int) string { return Pad(Clip(line, width), width) }

// HeatColumns draws the days as seven weekday rows under a header, one column of weeks each: the header
// holds the month of the first week at its left and the date of every Monday above its column. It keeps the
// newest weeks that fit in width and returns every line exactly width cells wide, or nil below
// HeatColumnsMinWidth or without days.
func (s Styles) HeatColumns(spec HeatSpec, text Translator, width int) []string {
	if width < HeatColumnsMinWidth {
		return nil
	}
	n := heatDayCells
	g, ok := s.heatWeeks(spec, (width-heatLabelCols+1)/(n+1), n)
	if !ok {
		return nil
	}
	dates := make([]string, g.weeks)
	for w := range dates {
		dates[w] = fmt.Sprintf("%*d", n, g.monday.AddDate(0, 0, 7*w).Day())
	}
	lines := []string{s.Render(StyleHint, heatLine(Pad(heatMonth(text, g.monday), heatLabelCols)+strings.Join(dates, " "), width))}
	for d := range 7 {
		cells := make([]string, g.weeks)
		for w := range cells {
			cells[w] = g.cells[w][d]
		}
		label := s.Render(StyleHint, Pad(heatName(text.Lookup(heatWeekdayIDs[d]), heatLabelCols-1), heatLabelCols))
		lines = append(lines, heatLine(label+strings.Join(cells, " "), width))
	}
	return lines
}

// HeatRows draws the days as one row per week, oldest first, under a header of the weekdays: Monday to
// Sunday as columns, each row led by the date of its Monday. Days are wide where the width allows and narrow
// otherwise. It keeps the newest weeks, at most spec.MaxWeeks where that is set, and returns every line exactly
// width cells wide, or nil below HeatRowsMinWidth or without days.
func (s Styles) HeatRows(spec HeatSpec, text Translator, width int) []string {
	if width < HeatRowsMinWidth {
		return nil
	}
	n := heatDayCells
	if width >= heatRowsWideWidth {
		n *= 2
	}
	g, ok := s.heatWeeks(spec, math.MaxInt, n)
	if !ok {
		return nil
	}
	names := make([]string, 7)
	for d := range names {
		names[d] = Pad(heatName(text.Lookup(heatWeekdayIDs[d]), n), n)
	}
	lines := []string{s.Render(StyleHint, heatLine(strings.Repeat(" ", heatLabelRows)+strings.Join(names, " "), width))}
	for w := range g.cells {
		day := g.monday.AddDate(0, 0, 7*w)
		label := fmt.Sprintf("%s %02d", heatMonth(text, day), day.Day())
		lines = append(lines, heatLine(s.Render(StyleHint, Pad(label, heatLabelRows))+strings.Join(g.cells[w][:], " "), width))
	}
	return lines
}

// HeatLegend is the line that explains the levels from weak to strong: the empty level and the four above it,
// each as one day of the form of cell, between the catalog words for less and more. It is width cells wide.
func (s Styles) HeatLegend(cell HeatCell, text Translator, width int) string {
	marks := make([]string, heatLevels)
	for level := range marks {
		marks[level] = s.heatCell(cell, level, HeatMark{}, heatDayCells)
	}
	less, more := Escape(text.Lookup(TextHeatLess)), Escape(text.Lookup(TextHeatMore))
	return heatLine(s.Render(StyleHint, less)+" "+strings.Join(marks, " ")+" "+s.Render(StyleHint, more), width)
}
