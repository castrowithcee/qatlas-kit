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
		{"dark", []float64{0, 1, 2, 3, 4, 5, 6, 7}, 0, 7, 8, "▁▂▃▄▅▆▇█"},
		{"noneascii", []float64{0, 1, 2, 3, 4, 5, 6, 7}, 0, 7, 8, "_.:-=+*#"},
		{"dark", []float64{-5, 100}, 0, 7, 2, "▁█"},
		{"dark", []float64{0, nan, 7, math.Inf(1)}, 0, 7, 4, "▁ █ "},
		{"dark", []float64{0, 7}, 0, 7, 4, "▁█  "},
		{"dark", []float64{1, 2, 3, 4, 5, 6}, 0, 7, 3, "▅▆▇"},
		{"dark", nil, 0, 7, 3, "   "},
		{"dark", []float64{3, 4}, 5, 5, 2, "▁▁"},
		{"dark", []float64{3, 4}, nan, 5, 2, "▁▁"},
		{"dark", []float64{3, 4}, 0, nan, 2, "▁▁"},
		{"dark", []float64{3, 4}, 7, 0, 2, "▁▁"},
	} {
		if got := ansi.Strip(looks(t)[tt.look].Sparkline(tt.values, tt.lo, tt.hi, tt.width)); got != tt.want {
			t.Errorf("%s Sparkline(%v, %v, %v, %d) = %q, want %q", tt.look, tt.values, tt.lo, tt.hi, tt.width, got, tt.want)
		}
	}
	if got := (Styles{}).Sparkline([]float64{0, 7}, 0, 7, 2); got != "_#" {
		t.Errorf("zero Styles Sparkline = %q", got)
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
				for _, selected := range []bool{false, true} {
					out := st.Card("Memory used", "12.5 GB", "of 32 GB", width, height, selected)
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
			a := st.Card("CPU", "42 %", "8 cores", 18, 5, false)
			b := st.Card("Memory", "12.5 GB", "", 18, 5, true)
			for i := range a {
				lines = append(lines, a[i]+" "+b[i])
			}
			checkGolden(t, tt.name, strings.Join(lines, "\n")+"\n")
		})
	}
}
