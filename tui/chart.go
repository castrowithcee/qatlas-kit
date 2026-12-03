package tui

import (
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

// ChartFill is how a chart draws a value. The choice between the fills is provisional.
type ChartFill uint8

const (
	ChartArea ChartFill = iota // the column from the bottom up to the value
	ChartLine                  // only the dot or cell at the value
)

// ChartColor is what decides the colour of a chart cell. The choice between them is provisional.
type ChartColor uint8

const (
	ChartColorHeight ChartColor = iota // the height of the highest dot of the cell, so a column shows every colour up to its value (LED)
	ChartColorValue                    // the value of the cell's column, so the whole column has one colour
)

// ChartOptions picks the look of Sparkline and Chart; the zero value is the recommended one: an area, coloured
// by height, in LoadGradient. A gradient without points also means LoadGradient. The fill and colour choices
// are provisional.
type ChartOptions struct {
	Fill     ChartFill
	Color    ChartColor
	Gradient Gradient
}

// canvas is a grid of w by h cells whose braille cells hold 2 by 4 dots; whole cells can be put too. The
// zero cell is empty.
type canvas struct {
	w, h int
	cell []rune
	top  []int // per cell, the position of its highest set dot or the cell itself, from the bottom
}

// brailleBits[x][y] is the bit of the dot at column x of the cell and row y counted from the bottom.
var brailleBits = [2][4]rune{{0x40, 0x04, 0x02, 0x01}, {0x80, 0x20, 0x10, 0x08}}

func newCanvas(w, h int) *canvas {
	w, h = max(w, 0), max(h, 0)
	return &canvas{w, h, make([]rune, w*h), make([]int, w*h)}
}

// dot sets the dot at x of 2w and y of 4h, counted from the bottom.
func (c *canvas) dot(x, y int) {
	i := (c.h-1-y/4)*c.w + x/2
	if c.cell[i] == 0 {
		c.cell[i] = 0x2800
	}
	c.cell[i] |= brailleBits[x%2][y%4]
	c.top[i] = max(c.top[i], y)
}

// put sets the whole cell at col and row, counted from the bottom, to r; top is its position for colour.
func (c *canvas) put(col, row int, r rune, top int) {
	i := (c.h-1-row)*c.w + col
	c.cell[i], c.top[i] = r, top
}

// lines gives the rows, each exactly w cells; colorAt gives the colour of a set cell by its column, its row
// counted from the bottom and its top, and cells of one colour are drawn in one run.
func (c *canvas) lines(colorAt func(col, row, top int) Color) []string {
	out := make([]string, c.h)
	for row := range out {
		var b, run strings.Builder
		var runColor Color
		flush := func() {
			if run.Len() == 0 {
				return
			}
			if runColor == "" {
				b.WriteString(run.String())
			} else {
				b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(string(runColor))).Render(run.String()))
			}
			run.Reset()
		}
		for col := 0; col < c.w; col++ {
			i := row*c.w + col
			r, color := c.cell[i], Color("")
			if r == 0 {
				r = ' '
			} else {
				color = colorAt(col, c.h-1-row, c.top[i])
			}
			if color != runColor {
				flush()
				runColor = color
			}
			run.WriteRune(r)
		}
		flush()
		out[row] = b.String()
	}
	return out
}

// chartLevel is the height of v, 0 to n-1, from lo to hi; -1 is a gap (NaN or infinite).
func chartLevel(v, lo, hi float64, n int) int {
	switch {
	case math.IsNaN(v) || math.IsInf(v, 0):
		return -1
	case !(hi > lo):
		return 0
	}
	return int(math.Round(min(max((v-lo)/(hi-lo), 0), 1) * float64(n-1)))
}

func (o ChartOptions) gradient() Gradient {
	if o.Gradient.n == 0 {
		return LoadGradient()
	}
	return o.Gradient
}

// Chart draws values as width by height cells. In Unicode every cell is braille: two values wide and four
// dots high, so the chart has 4*height heights from lo (lowest, one dot) to hi (highest); values outside the
// range are held to it, a NaN or infinite value is a gap, a series longer than 2*width shows its last values
// and a shorter one leaves the rest blank, and where hi is not above lo every value has the lowest height.
// In ASCII every value is one cell wide and height cells high, drawn with whole cells of "#" (area) or "*"
// (line). The colour follows o.Gradient over the whole height; without colour the shape alone reads. The
// result has exactly height lines of exactly width cells, and none for a height of 0 or less.
func (s Styles) Chart(values []float64, lo, hi float64, width, height int, o ChartOptions) []string {
	width, height = max(width, 0), max(height, 0)
	c := newCanvas(width, height)
	ascii := s.charset != CharsetUnicode
	per, n := 2, 4*height
	if ascii {
		per, n = 1, height
	}
	if width == 0 || height == 0 {
		return c.lines(nil)
	}
	values = values[max(len(values)-per*width, 0):]
	levels := make([]int, len(values))
	for x, v := range values {
		l := chartLevel(v, lo, hi, n)
		levels[x] = l
		if l < 0 {
			continue
		}
		from, glyph := 0, '#'
		if o.Fill == ChartLine {
			from, glyph = l, '*'
		}
		for y := from; y <= l; y++ {
			if ascii {
				c.put(x, y, glyph, y)
			} else {
				c.dot(x, y)
			}
		}
	}
	return c.lines(s.chartColor(levels, per, n, o))
}

// chartColor is the colour of a cell at position (top or the value) over the n heights of the chart.
func (s Styles) chartColor(levels []int, per, n int, o ChartOptions) func(col, row, top int) Color {
	g := o.gradient()
	return func(col, _, top int) Color {
		if o.Color == ChartColorValue {
			top = 0
			for _, l := range levels[min(col*per, len(levels)):min(col*per+per, len(levels))] {
				top = max(top, l)
			}
		}
		return g.Color(s, (float64(top)+0.5)/float64(n))
	}
}

// asciiSpark are the heights of a sparkline in ASCII, one value per cell.
const asciiSpark = "_.:-=+*#"

// Sparkline draws values as one line of exactly width cells with the default ChartOptions.
func (s Styles) Sparkline(values []float64, lo, hi float64, width int) string {
	return s.SparklineWith(values, lo, hi, width, ChartOptions{})
}

// SparklineWith draws values as one line of exactly width cells. In Unicode it is a one line Chart: two
// values per cell, four heights from lo (lowest) to hi (highest). In ASCII one value per cell with one of
// eight heights "_.:-=+*#", whatever o.Fill says. Values outside the range are held to it; a NaN or infinite
// value is a gap and draws a blank; a series longer than the line shows its last values and a shorter one
// leaves the rest blank; where hi is not above lo every value draws the lowest height.
func (s Styles) SparklineWith(values []float64, lo, hi float64, width int, o ChartOptions) string {
	if width <= 0 {
		return ""
	}
	if s.charset == CharsetUnicode {
		return s.Chart(values, lo, hi, width, 1, o)[0]
	}
	c := newCanvas(width, 1)
	values = values[max(len(values)-width, 0):]
	levels := make([]int, len(values))
	for x, v := range values {
		levels[x] = chartLevel(v, lo, hi, len(asciiSpark))
		if levels[x] >= 0 {
			c.put(x, 0, rune(asciiSpark[levels[x]]), levels[x])
		}
	}
	return c.lines(s.chartColor(levels, 1, len(asciiSpark), o))[0]
}
