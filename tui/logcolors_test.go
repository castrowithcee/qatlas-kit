package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func colourLog(t *testing.T, spec LogViewSpec, lines ...LogLine) *LogView {
	t.Helper()
	spec.Colors = true
	l := newLog(t, spec, "en")
	l.Append(lines...)
	return l
}

func TestLogViewColorsEveryLevel(t *testing.T) {
	styles := looks(t)["truecolor"]
	for level, style := range map[string]TextStyle{"INFO": StyleInfo, "OK": StyleOK, "WARN": StyleWarn} {
		out, _ := colourLog(t, LogViewSpec{}, LogLine{Text: level + " took 5s"}).View(styles, 60, 3)
		for _, want := range []string{styles.Render(style, level), styles.Render(StyleSyntaxNumber, "5s")} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: %q is not drawn in %q", level, want, out)
			}
		}
	}
	for level, style := range map[string]TextStyle{"ERROR": StyleFail, "DEBUG": StyleSyntaxComment} {
		out, _ := colourLog(t, LogViewSpec{}, LogLine{Text: level + " took 5s"}).View(styles, 60, 3)
		if want := styles.Render(style, level+" took 5s"); !strings.Contains(out, want) {
			t.Errorf("%s: the message is not whole in %q: %q", level, want, out)
		}
	}
}

func TestLogViewColorsKeepTextAndMatches(t *testing.T) {
	styles := looks(t)["truecolor"]
	line := LogLine{Source: "scale", Text: `WARN é "Linden"	at 192.0.2.17 ` + strings.Repeat("word 5s ", 20)}
	for _, wrap := range []bool{false, true} {
		plain := newLog(t, LogViewSpec{Wrap: wrap}, "en")
		plain.Append(line)
		colored := colourLog(t, LogViewSpec{Wrap: wrap}, line)
		for _, l := range []*LogView{plain, colored} {
			l.Act("search")
			typeText(l, "lind")
		}
		for _, width := range []int{20, 40, 80} {
			a, _ := plain.View(styles, width, 6)
			b, _ := colored.View(styles, width, 6)
			if ansi.Strip(a) != ansi.Strip(b) {
				t.Errorf("wrap %v, width %d: colours changed the text", wrap, width)
			}
		}
		out, _ := colored.View(styles, 80, 6)
		if !strings.Contains(out, styles.Render(StyleActive, "Lind")) {
			t.Errorf("wrap %v: the match is not highlighted: %q", wrap, out)
		}
		if !strings.Contains(out, styles.Render(StyleSyntaxType, "192.0.2.17")) {
			t.Errorf("wrap %v: the address moved: %q", wrap, out)
		}
	}
}

// Drawing and scrolling read the lines in sight only, so their cost does not grow with the buffer.
func TestLogViewColorCostStaysWithTheSight(t *testing.T) {
	styles := looks(t)["truecolor"]
	cost := func(n int) float64 {
		lines := make([]LogLine, n)
		for i := range lines {
			lines[i] = LogLine{Time: time.Unix(0, 0), Text: fmt.Sprintf("INFO line %04d from 192.0.2.17", i%1000)}
		}
		l := colourLog(t, LogViewSpec{}, lines...)
		l.View(styles, 80, 24)
		return testing.AllocsPerRun(20, func() {
			l.Act("up")
			l.View(styles, 80, 24)
		})
	}
	small, full := cost(100), cost(LogViewDefaultLines)
	if full > small*1.2 {
		t.Errorf("drawing %d lines allocates %v times, 100 lines %v times", LogViewDefaultLines, full, small)
	}
}
