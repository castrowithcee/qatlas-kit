package tui

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func heatText(t *testing.T, lang i18n.Lang) Translator {
	t.Helper()
	return newTranslator(t, lang, nil, nil)
}

func heatDay(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 30, 0, 0, time.UTC) }

// The days at 1, 2, 3, 4 and 8 before today carry 1, 2, 4... values: the same series as the quartile reference.
func TestHeatLevelsFollowQuartiles(t *testing.T) {
	// Index is the number of days ago; 0 means no value.
	values := []float64{0, 3, 8, 4, 2, 0, 0, 0, 1}
	want := []int{0, 2, 4, 3, 1, 0, 0, 0, 1}
	if got := HeatLevels(values); !slices.Equal(got, want) {
		t.Errorf("levels = %v, want %v", got, want)
	}
	for name, in := range map[string][]float64{"empty": nil, "none": {0, -1, math.NaN(), math.Inf(1)}, "one": {5}} {
		got := HeatLevels(in)
		if len(got) != len(in) {
			t.Errorf("%s: %d levels for %d values", name, len(got), len(in))
		}
		for i, l := range got {
			if (name == "one" && l != 1) || (name != "one" && l != 0) {
				t.Errorf("%s: level %d at %d", name, l, i)
			}
		}
	}
}

// heatSpec is 10 weeks of invented days up to Thursday 2026-12-03, from Monday 2026-09-28.
func heatSpec() HeatSpec {
	spec := HeatSpec{Today: heatDay(2026, 12, 3)}
	start := heatDay(2026, 9, 28)
	for i := range 68 {
		d := HeatDay{Date: start.AddDate(0, 0, i), Value: float64((i*7)%11 + i%3)}
		if i%9 == 4 {
			d.Value = 0
		}
		spec.Days = append(spec.Days, d)
	}
	spec.Days[20].Mark = HeatMark{Glyph: "!", ASCII: "!", Style: StyleFail}
	spec.Days[30].Mark = HeatMark{Glyph: "…", ASCII: "~", Style: StyleWarn}
	return spec
}

func TestHeatLayoutsKeepTheWidthInEveryLook(t *testing.T) {
	for look, st := range looks(t) {
		for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
			text := heatText(t, lang)
			for _, cell := range []HeatCell{HeatCellDefault, HeatCellBraille, HeatCellSquare} {
				spec := heatSpec()
				spec.Cell = cell
				for width := range 130 {
					check := func(name string, lines []string, min int) {
						if width < min && lines != nil {
							t.Fatalf("%s %s %d: lines below the least width", look, name, width)
						}
						if width >= min && len(lines) == 0 {
							t.Fatalf("%s %s %d: nothing drawn", look, name, width)
						}
						for _, l := range lines {
							if w := ansi.StringWidth(l); w != width {
								t.Fatalf("%s %s %d: line %q is %d cells", look, name, width, ansi.Strip(l), w)
							}
						}
					}
					check("columns", st.HeatColumns(spec, text, width), HeatColumnsMinWidth)
					check("rows", st.HeatRows(spec, text, width), HeatRowsMinWidth)
					if w := ansi.StringWidth(st.HeatLegend(cell, text, width)); w != width {
						t.Fatalf("%s legend %d: %d cells", look, width, w)
					}
				}
			}
		}
	}
}

func TestHeatColumnsKeepTheNewestWeeksAndLeaveTheFutureEmpty(t *testing.T) {
	st, text := looks(t)["noneascii"], heatText(t, i18n.English)
	spec := heatSpec()
	lines := st.HeatColumns(spec, text, 60)
	// 60 cells hold 18 weeks, the data has 10: every Monday from 28 to the last.
	header := strings.TrimRight(lines[0], " ")
	if want := "Sep 28  5 12 19 26  2  9 16 23 30"; header != want {
		t.Errorf("header %q", header)
	}
	spec.MaxWeeks = 3
	lines = st.HeatColumns(spec, text, 60)
	if got := strings.TrimRight(lines[0], " "); got != "Nov 16 23 30" {
		t.Errorf("3 weeks: header %q", got)
	}
	// The week of Thursday 3 December: Friday to Sunday are empty, Monday to Thursday are drawn.
	for d, wantEmpty := range []bool{false, false, false, false, true, true, true} {
		row := lines[1+d]
		cell := row[heatLabelCols+2*(heatDayCells+1) : heatLabelCols+2*(heatDayCells+1)+heatDayCells]
		if (strings.TrimSpace(cell) == "") != wantEmpty {
			t.Errorf("row %d: last-but-two cell %q", d, cell)
		}
	}
	if lines := st.HeatColumns(spec, text, 30); lines == nil || !strings.Contains(lines[0], "30") {
		t.Errorf("a width that holds 9 weeks must keep the newest: %v", lines)
	}
}

func TestHeatRowsLeadWithTheMondayAndSwitchTheCellWidth(t *testing.T) {
	st, text := looks(t)["noneascii"], heatText(t, i18n.English)
	spec := heatSpec()
	spec.MaxWeeks = 2
	wide := st.HeatRows(spec, text, heatRowsWideWidth)
	narrow := st.HeatRows(spec, text, heatRowsWideWidth-1)
	if len(wide) != 3 || len(narrow) != 3 {
		t.Fatalf("rows: %d wide, %d narrow lines, want header and 2 weeks", len(wide), len(narrow))
	}
	if !strings.HasPrefix(wide[1], "Nov 23 ") || !strings.HasPrefix(wide[2], "Nov 30 ") {
		t.Errorf("week rows %q, %q", wide[1], wide[2])
	}
	if !strings.HasPrefix(wide[0], "       Mo   Tu   We") || !strings.HasPrefix(narrow[0], "       Mo Tu We") {
		t.Errorf("headers %q, %q", wide[0], narrow[0])
	}
	if got := strings.Count(wide[1], "#") + strings.Count(wide[1], "~"); got == 0 {
		t.Errorf("no marks in %q", wide[1])
	}
}

func TestHeatLevelsShowAsGlyphsWithoutColour(t *testing.T) {
	text := heatText(t, i18n.English)
	for look, want := range map[string]string{
		"noneascii": "less .. -- == ++ ## more",
		"mono":      "less ·· ░░ ▒▒ ▓▓ ██ more",
		"plain16":   "less ·· ░░ ▒▒ ▓▓ ██ more",
		"asciidark": "less .. -- == ++ ## more",
	} {
		st := looks(t)[look]
		for _, cell := range []HeatCell{HeatCellBraille, HeatCellSquare} {
			if got := strings.TrimRight(ansi.Strip(st.HeatLegend(cell, text, 40)), " "); got != want {
				t.Errorf("%s %d: legend %q, want %q", look, cell, got, want)
			}
		}
	}
	dark := looks(t)["dark"]
	if got := ansi.Strip(dark.HeatLegend(HeatCellBraille, text, 40)); !strings.Contains(got, "⢀⢀ ⣀⣀ ⣤⣤ ⣶⣶ ⣿⣿") {
		t.Errorf("braille legend %q", got)
	}
	if got := ansi.Strip(dark.HeatLegend(HeatCellSquare, text, 40)); !strings.Contains(got, "■■ ■■ ■■ ■■ ■■") {
		t.Errorf("square legend %q", got)
	}
	if a, b := dark.heatCell(HeatCellBraille, 1, HeatMark{}, 2), dark.heatCell(HeatCellBraille, 4, HeatMark{}, 2); a == b {
		t.Error("levels 1 and 4 look alike in colour")
	}
	for look, st := range looks(t) {
		if st.Profile().Colorless() {
			noColorSequence(t, look, strings.Join(st.HeatColumns(heatSpec(), text, 60), "\n"))
		}
	}
}

func TestHeatMarksReplaceTheLevelAndAreChecked(t *testing.T) {
	good := HeatMark{Glyph: "✗", ASCII: "x", Style: StyleFail}
	if err := good.Check(); err != nil {
		t.Fatal(err)
	}
	for name, m := range map[string]HeatMark{
		"emoji":      {Glyph: "🏠", ASCII: "x"},
		"selector":   {Glyph: "✗️", ASCII: "x"},
		"control":    {Glyph: "\x1b", ASCII: "x"},
		"empty":      {ASCII: "x"},
		"no ascii":   {Glyph: "✗"},
		"long ascii": {Glyph: "✗", ASCII: "xx"},
		"blank":      {Glyph: "✗", ASCII: " "},
	} {
		if m.Check() == nil {
			t.Errorf("%s: mark accepted", name)
		}
	}
	if (HeatMark{}).Check() != nil {
		t.Error("the zero mark is not valid")
	}
	text := heatText(t, i18n.English)
	for look, st := range looks(t) {
		spec := HeatSpec{Today: heatDay(2026, 12, 3), Days: []HeatDay{{Date: heatDay(2026, 12, 3), Value: 5, Mark: good}, {Date: heatDay(2026, 12, 2), Value: 5}}}
		rows := ansi.Strip(strings.Join(st.HeatRows(spec, text, 60), "\n"))
		want := "✗✗"
		if st.Charset() != CharsetUnicode {
			want = "xx"
		}
		if !strings.Contains(rows, want) {
			t.Errorf("%s: mark missing in\n%s", look, rows)
		}
		spec.Days[0].Mark = HeatMark{Glyph: "🏠", ASCII: "x"}
		if strings.Contains(ansi.Strip(strings.Join(st.HeatRows(spec, text, 60), "\n")), "🏠") {
			t.Errorf("%s: a bad mark is drawn", look)
		}
	}
}

// hostileText answers the texts it holds and the ID itself for the rest.
type hostileText map[TextID]string

func (h hostileText) Lookup(id TextID, _ ...any) string {
	if v, ok := h[id]; ok {
		return v
	}
	return string(id)
}

func (h hostileText) Find(id TextID) (string, bool) { v, ok := h[id]; return v, ok }

func TestHeatNeverPanicsAndEscapesNames(t *testing.T) {
	st := looks(t)["dark"]
	text := hostileText{TextCalMonthDec: "D\x1b[2Jx", TextCalDayMon: "M\x07", TextHeatLess: "l\x1b]0;x\x07", TextHeatMore: "m\r"}
	day := heatDay(2026, 12, 3)
	for _, spec := range []HeatSpec{
		{}, {Today: day}, {Days: []HeatDay{{Date: day, Value: math.NaN()}}},
		{Days: []HeatDay{{Date: day, Value: math.Inf(1)}}, Today: day.AddDate(0, 0, -400)},
		{Days: []HeatDay{{Date: day, Value: 2}, {Date: day, Value: 3}}, Today: day.AddDate(0, 0, 400), MaxWeeks: -1},
	} {
		for _, w := range []int{-1, 0, 1, 7, 100} {
			st.HeatColumns(spec, text, w)
			st.HeatRows(spec, text, w)
			st.HeatLegend(spec.Cell, text, w)
		}
	}
	var out string
	spec := HeatSpec{Days: []HeatDay{{Date: day, Value: 2}}, Today: day}
	out = strings.Join(append(st.HeatColumns(spec, text, 40), st.HeatRows(spec, text, 60)...), "\n") + st.HeatLegend(0, text, 40)
	if strings.ContainsAny(ansi.Strip(out), "\x1b\x07\r") {
		t.Errorf("a name reaches the terminal raw: %q", out)
	}
	if lines := (Styles{}).HeatColumns(heatSpec(), heatText(t, i18n.English), 40); len(lines) != 8 {
		t.Errorf("zero Styles: %d lines", len(lines))
	}
}

func TestGoldenHeatmap(t *testing.T) {
	text := heatText(t, i18n.English)
	de := heatText(t, i18n.German)
	spec := heatSpec()
	spec.MaxWeeks = 8
	for _, tt := range []struct{ look, cell string }{
		{"dark", "braille"}, {"dark", "square"}, {"plain16", "braille"}, {"mono", "braille"}, {"noneascii", "braille"}, {"asciidark", "square"},
	} {
		st := looks(t)[tt.look]
		spec.Cell = HeatCellBraille
		if tt.cell == "square" {
			spec.Cell = HeatCellSquare
		}
		var b strings.Builder
		b.WriteString(strings.Join(st.HeatColumns(spec, text, 40), "\n") + "\n\n")
		b.WriteString(st.HeatLegend(spec.Cell, text, 40) + "\n\n")
		b.WriteString(strings.Join(st.HeatRows(spec, text, 50), "\n") + "\n\n")
		b.WriteString(strings.Join(st.HeatRows(spec, text, 30), "\n") + "\n\n")
		b.WriteString(strings.Join(st.HeatColumns(spec, de, 24), "\n") + "\n" + st.HeatLegend(spec.Cell, de, 30) + "\n")
		checkGolden(t, "heatmap."+tt.cell+"."+tt.look+".golden", b.String())
	}
}

// Every glyph of the levels and the square is one cell wide by the rules of CheckIcon.
func TestHeatGlyphsAreOneCell(t *testing.T) {
	glyphs := append(append([]string{"■"}, heatShade[:]...), heatBraille[:]...)
	for _, g := range glyphs {
		if err := CheckIcon(g); err != nil || ansi.StringWidth(g) != 1 {
			t.Errorf("glyph %q: %v, width %d", g, err, ansi.StringWidth(g))
		}
	}
}

// The zero value of HeatSpec.Cell draws the square, exactly as HeatCellSquare does, and braille stays apart.
func TestHeatZeroCellDrawsSquares(t *testing.T) {
	dark := looks(t)["dark"]
	if zero, square := dark.heatCell(HeatCell(0), 3, HeatMark{}, 2), dark.heatCell(HeatCellSquare, 3, HeatMark{}, 2); zero != square {
		t.Errorf("zero cell %q differs from the square %q", zero, square)
	}
	if got := ansi.Strip(dark.heatCell(HeatCell(0), 3, HeatMark{}, 2)); got != "■■" {
		t.Errorf("zero cell = %q, want squares", got)
	}
	if dark.heatCell(HeatCellBraille, 3, HeatMark{}, 2) == dark.heatCell(HeatCell(0), 3, HeatMark{}, 2) {
		t.Error("braille and the zero cell look alike")
	}
}
