package tui

import (
	"math"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestBarFillsInEighthsAndInWholeCellsInASCII(t *testing.T) {
	for _, tt := range []struct {
		look     string
		fraction float64
		want     string
	}{
		{"dark", 0, "░░░░░░░░"},
		{"dark", 1.0 / 16, "▌░░░░░░░"},
		{"dark", 1.0 / 64, "▏░░░░░░░"},
		{"dark", 0.5, "████░░░░"},
		{"dark", 0.55, "████▍░░░"},
		{"dark", 1, "████████"},
		{"dark", -3, "░░░░░░░░"},
		{"dark", 7, "████████"},
		{"dark", math.NaN(), "░░░░░░░░"},
		{"dark", math.Inf(1), "████████"},
		{"dark", math.Inf(-1), "░░░░░░░░"},
		{"noneascii", 0, "--------"},
		{"noneascii", 1.0 / 16, "#-------"},
		{"noneascii", 0.5, "####----"},
		{"noneascii", 1, "########"},
		{"noneascii", math.NaN(), "--------"},
		{"asciidark", 0.25, "##------"},
	} {
		if got := ansi.Strip(looks(t)[tt.look].Bar(tt.fraction, BarNormal, 8)); got != tt.want {
			t.Errorf("%s Bar(%v) = %q, want %q", tt.look, tt.fraction, got, tt.want)
		}
	}
	if got := (Styles{}).Bar(0.5, BarCritical, 4); got != "##--" {
		t.Errorf("zero Styles Bar = %q, want plain ASCII", got)
	}
}

func TestBarLevelColoursOnlyTheFill(t *testing.T) {
	dark := looks(t)["dark"]
	normal, warn, crit := dark.Bar(0.5, BarNormal, 8), dark.Bar(0.5, BarWarn, 8), dark.Bar(0.5, BarCritical, 8)
	if normal == warn || warn == crit || normal == crit {
		t.Errorf("levels look alike: %q %q %q", normal, warn, crit)
	}
	for _, look := range []string{"noneascii", "mono", "plain16"} {
		st := looks(t)[look]
		a, b := st.Bar(0.5, BarNormal, 8), st.Bar(0.5, BarCritical, 8)
		if ansi.Strip(a) != ansi.Strip(b) {
			t.Errorf("%s: the level changes the characters", look)
		}
	}
	noColorSequence(t, "noneascii", looks(t)["noneascii"].Bar(0.5, BarCritical, 8))
}

func TestSparklineHeightsGapsAndTail(t *testing.T) {
	nan := math.NaN()
	for _, tt := range []struct {
		look   string
		values []float64
		lo, hi float64
		width  int
		want   string
	}{
		{"dark", []float64{0, 1, 2, 3, 4, 5, 6, 7}, 0, 7, 4, "⣀⣤⣶⣿"},
		{"noneascii", []float64{0, 1, 2, 3, 4, 5, 6, 7}, 0, 7, 8, "_.:-=+*#"},
		{"dark", []float64{-5, 100}, 0, 7, 2, "⣸ "},
		{"noneascii", []float64{-5, 100}, 0, 7, 2, "_#"},
		{"dark", []float64{0, nan, 7, math.Inf(1)}, 0, 7, 4, "⡀⡇  "},
		{"noneascii", []float64{0, nan, 7, math.Inf(1)}, 0, 7, 4, "_ # "},
		{"dark", []float64{0, 7}, 0, 7, 4, "⣸   "},
		{"dark", []float64{1, 2, 3, 4, 5, 6, 7}, 0, 7, 3, "⣤⣶⣿"},
		{"noneascii", []float64{1, 2, 3, 4, 5, 6}, 0, 7, 3, "=+*"},
		{"dark", []float64{3, 4, 7}, 0, 7, 1, "⣾"},
		{"dark", nil, 0, 7, 3, "   "},
		{"dark", []float64{3, 4}, 5, 5, 2, "⣀ "},
		{"dark", []float64{3, 4}, nan, 5, 2, "⣀ "},
		{"dark", []float64{3, 4}, 0, nan, 2, "⣀ "},
		{"dark", []float64{3, 4}, 7, 0, 2, "⣀ "},
		{"noneascii", []float64{3, 4}, 7, 0, 2, "__"},
	} {
		if got := ansi.Strip(looks(t)[tt.look].Sparkline(tt.values, tt.lo, tt.hi, tt.width)); got != tt.want {
			t.Errorf("%s Sparkline(%v, %v, %v, %d) = %q, want %q", tt.look, tt.values, tt.lo, tt.hi, tt.width, got, tt.want)
		}
	}
	if got := (Styles{}).Sparkline([]float64{0, 7}, 0, 7, 2); got != "_#" {
		t.Errorf("zero Styles Sparkline = %q", got)
	}
}

func TestChartDrawsFourHeightsPerRowAndWholeCellsInASCII(t *testing.T) {
	nan := math.NaN()
	area, line := ChartOptions{}, ChartOptions{Fill: ChartLine}
	for _, tt := range []struct {
		look   string
		values []float64
		lo, hi float64
		w, h   int
		o      ChartOptions
		want   []string
	}{
		{"dark", []float64{0, 3, 4, 7}, 0, 7, 2, 2, area, []string{" ⣸", "⣸⣿"}},
		{"dark", []float64{0, 3, 4, 7}, 0, 7, 2, 2, line, []string{" ⡈", "⡈ "}},
		{"noneascii", []float64{0, 1, 2, nan, 5}, 0, 2, 5, 3, area, []string{"  # #", " ## #", "### #"}},
		{"noneascii", []float64{0, 1, 2, nan, 5}, 0, 2, 5, 3, line, []string{"  * *", " *   ", "*    "}},
		{"dark", nil, 0, 1, 3, 2, area, []string{"   ", "   "}},
		{"dark", []float64{1}, 0, 1, 0, 2, area, []string{"", ""}},
		{"dark", []float64{1}, 0, 1, 3, 0, area, nil},
	} {
		got := looks(t)[tt.look].Chart(tt.values, tt.lo, tt.hi, tt.w, tt.h, tt.o)
		for i := range got {
			got[i] = ansi.Strip(got[i])
		}
		if strings.Join(got, "|") != strings.Join(tt.want, "|") || len(got) != len(tt.want) {
			t.Errorf("%s Chart(%v, %d, %d) = %q, want %q", tt.look, tt.values, tt.w, tt.h, got, tt.want)
		}
	}
}

func TestChartColourFollowsTheGradientOverTheHeight(t *testing.T) {
	dark := looks(t)["dark"]
	byHeight := dark.Chart([]float64{10, 10}, 0, 10, 1, 3, ChartOptions{})
	byValue := dark.Chart([]float64{10, 10}, 0, 10, 1, 3, ChartOptions{Color: ChartColorValue})
	if byHeight[0] == byHeight[1] || byHeight[1] == byHeight[2] {
		t.Errorf("rows of a LED chart share a colour: %q", byHeight)
	}
	if byValue[0] != byValue[1] || byValue[1] != byValue[2] {
		t.Errorf("a column coloured by value changes colour: %q", byValue)
	}
	if byHeight[0] == byValue[0] && byHeight[2] == byValue[2] {
		t.Error("the two colourings look alike")
	}
	for _, look := range []string{"noneascii", "mono"} {
		for _, line := range looks(t)[look].Chart([]float64{1, 5, 9}, 0, 10, 4, 3, ChartOptions{}) {
			noColorSequence(t, look, line)
		}
	}
	flat := dark.Chart([]float64{10, 10}, 0, 10, 1, 3, ChartOptions{Gradient: LevelGradient(BarWarn)})
	if flat[0] == byHeight[0] {
		t.Error("the gradient option is ignored")
	}
}

func TestBrailleCellsAreOneCellWide(t *testing.T) {
	for r := rune(0x2801); r <= 0x28FF; r++ {
		if err := CheckIcon(string(r)); err != nil {
			t.Errorf("%U: %v", r, err)
		}
	}
}

func TestCardTrendDrawsALineUnderTheValue(t *testing.T) {
	st := looks(t)["noneascii"]
	out := ansi.Strip(strings.Join(st.CardWith("CPU", "42 %", "8 cores", 16, 6, false, CardTrend{Values: []float64{0, 7}, Lo: 0, Hi: 7}), "\n"))
	for _, want := range []string{"42 %", "_#", "8 cores"} {
		if !strings.Contains(out, want) {
			t.Errorf("card lacks %q:\n%s", want, out)
		}
	}
	if i, j, k := strings.Index(out, "42 %"), strings.Index(out, "_#"), strings.Index(out, "8 cores"); !(i < j && j < k) {
		t.Errorf("trend is not between value and note:\n%s", out)
	}
	if st.CardWith("CPU", "42 %", "n", 16, 6, false, CardTrend{})[2] != st.Card("CPU", "42 %", "n", 16, 6, false)[2] {
		t.Error("a trend without values changes the card")
	}
}

func TestMetricsKeepTheirWidthAtEverySize(t *testing.T) {
	values := []float64{1, math.NaN(), 3, 9, 2, 5, 8, 4, 7, 6, 0}
	for look, st := range looks(t) {
		for width := -1; width <= 14; width++ {
			w := max(width, 0)
			if got := ansi.StringWidth(st.Bar(0.37, BarWarn, width)); got != w {
				t.Errorf("%s Bar width %d: %d cells", look, width, got)
			}
			if got := ansi.StringWidth(st.Sparkline(values, 0, 9, width)); got != w {
				t.Errorf("%s Sparkline width %d: %d cells", look, width, got)
			}
			for height := 0; height <= 6; height++ {
				for _, kind := range []ChartOptions{{}, {Fill: ChartLine, Color: ChartColorValue}} {
					rows := st.Chart(values, 0, 9, width, height, kind)
					if len(rows) != height {
						t.Fatalf("%s Chart %dx%d: %d lines", look, width, height, len(rows))
					}
					for i, l := range rows {
						if got := ansi.StringWidth(l); got != w {
							t.Errorf("%s Chart %dx%d: line %d is %d cells", look, width, height, i, got)
						}
					}
				}
				for _, selected := range []bool{false, true} {
					out := st.CardWith("Memory used", "12.5 GB", "of 32 GB", width, height, selected, CardTrend{Values: values, Lo: 0, Hi: 9})
					if len(out) != height {
						t.Fatalf("%s Card %dx%d: %d lines", look, width, height, len(out))
					}
					for i, l := range out {
						if got := ansi.StringWidth(l); got != w {
							t.Errorf("%s Card %dx%d selected %v: line %d is %d cells", look, width, height, selected, i, got)
						}
					}
				}
			}
		}
	}
}

func TestCardShowsTheSelectionWithoutColour(t *testing.T) {
	st := looks(t)["noneascii"]
	plain := ansi.Strip(strings.Join(st.Card("CPU", "42 %", "8 cores", 16, 5, false), "\n"))
	picked := ansi.Strip(strings.Join(st.Card("CPU", "42 %", "8 cores", 16, 5, true), "\n"))
	wantPlain := "+- CPU --------+\n|     42 %     |\n|   8 cores    |\n|              |\n+--------------+"
	wantPicked := "#= > CPU ======#\n|     42 %     |\n|   8 cores    |\n|              |\n#==============#"
	if plain != wantPlain {
		t.Errorf("plain card:\n%s\nwant:\n%s", plain, wantPlain)
	}
	if picked != wantPicked {
		t.Errorf("selected card:\n%s\nwant:\n%s", picked, wantPicked)
	}
}

func TestCardEscapesItsText(t *testing.T) {
	out := strings.Join(looks(t)["noneascii"].Card("a\x1b[2Jb", "c\nd", "e\x07", 20, 5, false), "\n")
	if strings.ContainsAny(out, "\x1b\x07") || strings.Count(out, "\n") != 4 {
		t.Errorf("card passes control characters: %q", out)
	}
}

func TestGoldenMetrics(t *testing.T) {
	for _, tt := range []struct{ name, look string }{
		{"metrics.noneascii.golden", "noneascii"},
		{"metrics.asciidark.golden", "asciidark"},
		{"metrics.dark.golden", "dark"},
		{"metrics.plain16.golden", "plain16"},
		{"metrics.mono.golden", "mono"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			st := looks(t)[tt.look]
			lines := []string{
				st.Bar(0.12, BarNormal, 20) + " 12 %",
				st.Bar(0.74, BarWarn, 20) + " 74 %",
				st.Bar(0.97, BarCritical, 20) + " 97 %",
				st.Sparkline([]float64{3, 5, 4, 8, 9, math.NaN(), 6, 2, 1, 4, 7, 9, 10}, 0, 10, 16),
				"",
			}
			series := []float64{1, 2, 4, 3, 6, 9, 8, math.NaN(), 5, 7, 10, 9, 6, 4, 2, 3, 5, 8, 7, 4}
			lines = append(lines, st.Chart(series, 0, 10, 12, 3, ChartOptions{})...)
			lines = append(lines, "")
			lines = append(lines, st.Chart(series, 0, 10, 12, 3, ChartOptions{Fill: ChartLine, Color: ChartColorValue})...)
			lines = append(lines, "")
			a := st.CardWith("CPU", "42 %", "8 cores", 18, 6, false, CardTrend{Values: series, Lo: 0, Hi: 10})
			b := st.Card("Memory", "12.5 GB", "", 18, 6, true)
			for i := range a {
				lines = append(lines, a[i]+" "+b[i])
			}
			checkGolden(t, tt.name, strings.Join(lines, "\n")+"\n")
		})
	}
}
