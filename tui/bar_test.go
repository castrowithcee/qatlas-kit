package tui

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestBarDrawsWholeSegmentsInUnicodeAndASCII(t *testing.T) {
	for _, tt := range []struct {
		look     string
		spec     BarSpec
		fraction float64
		want     string
	}{
		{"dark", BarSpec{}, 0, "▖▖▖▖▖▖▖▖"}, // the zero value draws block segments
		{"dark", BarSpec{}, 0.5, "▊▊▊▊▖▖▖▖"},
		{"dark", BarSpec{}, 1, "▊▊▊▊▊▊▊▊"},
		{"dark", BarSpec{}, 0.6, "▊▊▊▊▊▖▖▖"},
		{"dark", BarSpec{}, -3, "▖▖▖▖▖▖▖▖"},
		{"dark", BarSpec{}, 7, "▊▊▊▊▊▊▊▊"},
		{"dark", BarSpec{}, math.NaN(), "▖▖▖▖▖▖▖▖"},
		{"dark", BarSpec{}, math.Inf(1), "▊▊▊▊▊▊▊▊"},
		{"dark", BarSpec{}, math.Inf(-1), "▖▖▖▖▖▖▖▖"},
		{"dark", BarSpec{Segments: SegmentsDefault}, 0.5, "▊▊▊▊▖▖▖▖"},
		{"dark", BarSpec{Segments: SegmentsBlock}, 0.5, "▊▊▊▊▖▖▖▖"},
		{"dark", BarSpec{Segments: SegmentsBraille}, 0.5, "⣿⣿⣿⣿⣀⣀⣀⣀"},
		{"dark", BarSpec{Partial: true}, 0.3125, "▊▊▌▖▖▖▖▖"},
		{"dark", BarSpec{Partial: true, Segments: SegmentsBraille}, 0.3125, "⣿⣿⡇⣀⣀⣀⣀⣀"},
		{"dark", BarSpec{Partial: true}, 1, "▊▊▊▊▊▊▊▊"},
		{"noneascii", BarSpec{}, 0, "--------"},
		{"noneascii", BarSpec{}, 1.0 / 16, "#-------"},
		{"noneascii", BarSpec{}, 0.5, "####----"},
		{"noneascii", BarSpec{}, 1, "########"},
		{"noneascii", BarSpec{}, math.NaN(), "--------"},
		{"asciidark", BarSpec{Segments: SegmentsBraille, Partial: true}, 0.3125, "###-----"}, // ASCII has whole cells only
		{"asciidark", BarSpec{}, 0.25, "##------"},
	} {
		if got := ansi.Strip(looks(t)[tt.look].BarWith(tt.fraction, 8, tt.spec)); got != tt.want {
			t.Errorf("%s BarWith(%v, %+v) = %q, want %q", tt.look, tt.fraction, tt.spec.Segments, got, tt.want)
		}
	}
	if got := (Styles{}).Bar(0.5, BarCritical, 4); got != "##--" {
		t.Errorf("zero Styles Bar = %q, want plain ASCII", got)
	}
}

// The segment characters are one cell wide in every terminal, checked as the icons are.
func TestBarSegmentsAreOneCellWide(t *testing.T) {
	for i, f := range barForms {
		if SegmentsDefault == BarSegments(i) {
			continue // the zero value has no cells of its own, see segmentForm
		}
		for _, cell := range []string{f.full, f.half, f.empty} {
			if err := CheckIcon(cell); err != nil {
				t.Errorf("form %d: %v", i, err)
			} else if w := ansi.StringWidth(cell); w != 1 {
				t.Errorf("form %d: %q is %d cells", i, cell, w)
			}
		}
		if f.full == f.empty || f.half == f.empty || f.full == f.half {
			t.Errorf("form %d: segments are not told apart by character", i)
		}
	}
	if barASCII.full == barASCII.empty {
		t.Error("ASCII segments are not told apart")
	}
}

// A bar at 40 % in the load gradient shows only the colours of the first 40 % of the scale: each segment has
// the colour of its position on the whole scale, so the segments are the first ones of the full bar.
func TestBarShowsOnlyTheColoursUpToItsFraction(t *testing.T) {
	st := looks(t)["dark"]
	g := LoadGradient()
	const n = 20
	var want strings.Builder
	for i := 0; i < 8; i++ {
		want.WriteString(g.Style(st, (float64(i)+0.5)/n).Render("▊"))
	}
	want.WriteString(st.Render(StyleBorder, strings.Repeat("▖", 12)))
	got := st.BarWith(0.4, n, BarSpec{Gradient: g})
	if got != want.String() {
		t.Errorf("bar at 40 %% = %q, want %q", got, want.String())
	}
	// the colours past 40 % of the scale (the warm point at 60 % and the hot end) are not in the bar
	for _, at := range []float64{0.6, 1} {
		c := hexRGB(t, g.Color(st, at))
		if seq := fmt.Sprintf("38;2;%d;%d;%d", c.r, c.g, c.b); strings.Contains(got, seq) {
			t.Errorf("the bar at 40 %% holds the colour of position %v", at)
		}
	}
}

func TestBarChoosesTheGradient(t *testing.T) {
	st := looks(t)["dark"]
	level := st.Bar(0.5, BarWarn, 8)
	if level != st.BarWith(0.5, 8, BarSpec{Level: BarWarn}) {
		t.Error("Bar differs from BarWith with the level")
	}
	want := ""
	g := LevelGradient(BarWarn)
	for i := 0; i < 4; i++ {
		want += g.Style(st, (float64(i)+0.5)/8).Render("▊")
	}
	if !strings.HasPrefix(level, want) {
		t.Errorf("Bar with a level is not drawn in its gradient: %q", level)
	}
	category := st.BarWith(0.5, 8, BarSpec{Category: "example"})
	custom := st.BarWith(0.5, 8, BarSpec{Level: BarCritical, Category: "example", Gradient: LoadGradient()})
	if category == level || custom == category || category != st.BarWith(0.5, 8, BarSpec{Gradient: CategoryGradient("example")}) {
		t.Error("level, category and own gradient are not told apart")
	}
	noColorSequence(t, "noneascii", looks(t)["noneascii"].BarWith(0.5, 8, BarSpec{Gradient: LoadGradient(), Value: "50 %"}))
}

func TestBarValueLeadsWithTheWarningGlyphWhenCritical(t *testing.T) {
	for _, tt := range []struct {
		look  string
		level BarLevel
		want  string
	}{
		{"dark", BarNormal, "▊▊▊▊▖▖▖▖   50 %"},
		{"dark", BarWarn, "▊▊▊▊▖▖▖▖   50 %"},
		{"dark", BarCritical, "▊▊▊▊▖▖▖▖ ⚠ 50 %"},
		{"noneascii", BarCritical, "####---- ! 50 %"},
		{"noneascii", BarNormal, "####----   50 %"},
	} {
		st := looks(t)[tt.look]
		got := st.BarWith(0.5, 15, BarSpec{Level: tt.level, Value: "50 %"})
		if plain := ansi.Strip(got); plain != tt.want || ansi.StringWidth(got) != 15 {
			t.Errorf("%s level %d: %q (%d cells), want %q", tt.look, tt.level, plain, ansi.StringWidth(got), tt.want)
		}
	}
	got := looks(t)["noneascii"].BarWith(0.5, 12, BarSpec{Value: "a\x1b[2Jb"})
	if strings.ContainsAny(got, "\x1b\x07") {
		t.Errorf("value passes a control character: %q", got)
	}
}

func TestBarKeepsItsWidthAtEverySize(t *testing.T) {
	fractions := []float64{0, 0.37, 0.5, 1, -1, 4, math.NaN(), math.Inf(1)}
	for look, st := range looks(t) {
		for width := -1; width <= 24; width++ {
			w := max(width, 0)
			for _, f := range fractions {
				for _, spec := range []BarSpec{
					{}, {Segments: SegmentsBlock, Partial: true}, {Level: BarCritical, Value: "97 % critical", Partial: true},
					{Category: "x", Value: "wide value that is too long", Segments: SegmentsBlock}, {Gradient: LoadGradient(), Value: "é"},
				} {
					if got := ansi.StringWidth(st.BarWith(f, width, spec)); got != w {
						t.Errorf("%s BarWith(%v, %d, %+v): %d cells", look, f, width, spec, got)
					}
				}
			}
		}
	}
}

func TestBarGradientColoursWithoutColourProfile(t *testing.T) {
	for _, look := range []string{"mono", "noneascii"} {
		a := ansi.Strip(looks(t)[look].BarWith(0.5, 8, BarSpec{Gradient: LoadGradient()}))
		b := ansi.Strip(looks(t)[look].BarWith(0.5, 8, BarSpec{Level: BarCritical}))
		if a != b || strings.Count(a, string([]rune(a)[0])) != 4 {
			t.Errorf("%s: %q and %q differ or do not show four filled segments", look, a, b)
		}
	}
}

func TestGoldenBar(t *testing.T) {
	for _, tt := range []struct{ name, look string }{
		{"bar.noneascii.golden", "noneascii"},
		{"bar.asciidark.golden", "asciidark"},
		{"bar.dark.golden", "dark"},
		{"bar.plain16.golden", "plain16"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			st := looks(t)[tt.look]
			var lines []string
			for _, seg := range []BarSegments{SegmentsBraille, SegmentsBlock} {
				for _, partial := range []bool{false, true} {
					lines = append(lines,
						st.BarWith(0.4, 20, BarSpec{Gradient: LoadGradient(), Segments: seg, Partial: partial}),
						st.BarWith(0.74, 20, BarSpec{Level: BarWarn, Segments: seg, Partial: partial, Value: "74 %"}),
						st.BarWith(0.93, 24, BarSpec{Level: BarCritical, Segments: seg, Partial: partial, Value: "93 % critical"}),
						st.BarWith(0.47, 20, BarSpec{Category: "example", Segments: seg, Partial: partial}))
				}
			}
			checkGolden(t, tt.name, strings.Join(lines, "\n")+"\n")
		})
	}
}
