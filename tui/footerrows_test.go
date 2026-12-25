package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// Without FooterRows the footer takes a second line only where its text does not fit one; no hint is broken over the
// lines, and the position stands at the right end of the last line. The workspace loses a row only while the line is
// used.
func TestFooterTakesASecondLineOnlyWhenOneDoesNotFit(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	sawTwo := false
	for width := 12; width <= 160; width++ {
		spec := wrapFooterSpec(width)
		spec.Height += 4 // room for the rule with two footer lines too
		out, _ := f.Render(spec)
		rows := plainRows(out)
		ws := f.Workspace(spec)
		foot := rows[ws.Y+ws.Height:]
		if len(foot) > 0 && strings.Trim(foot[0], "─-") == "" {
			foot = foot[1:]
		}
		if len(rows) != spec.Height || len(foot) < 1 || len(foot) > 2 {
			t.Fatalf("%d columns: %d rows, %d footer rows", width, len(rows), len(foot))
		}
		all := (&frameRun{text: f.text, keys: f.keys}).footerItems(spec)
		if oneFit := sideWidth(all, false, false) <= width; oneFit != (len(foot) == 1) {
			t.Errorf("%d columns: %d footer rows where one fits is %v", width, len(foot), oneFit)
		}
		one := spec
		one.FooterRows = 1
		if len(foot) == 2 {
			sawTwo = true
			if got := f.Workspace(one).Height - ws.Height; got != 1 {
				t.Errorf("%d columns: the workspace gives up %d rows", width, got)
			}
		}
		text := strings.Join(foot, "\n")
		for _, r := range rows {
			if w := ansi.StringWidth(r); w != width {
				t.Fatalf("%d columns: row of %d cells: %q", width, w, r)
			}
		}
		if width >= 14 && !strings.Contains(text, "type to filter") {
			t.Errorf("%d columns: the hint that stays is missing:\n%s", width, text)
		}
		if strings.Contains(text, "3/12") && !strings.HasSuffix(foot[len(foot)-1], "3/12") {
			t.Errorf("%d columns: position not at the right end of the last line:\n%s", width, text)
		}
	}
	if !sawTwo {
		t.Error("no width took a second line")
	}
}

// Zero and 2 draw the same, whatever the width.
func TestFooterRowsZeroAndTwoDrawTheSame(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	for width := 12; width <= 160; width += 7 {
		spec := wrapFooterSpec(width)
		want, _ := f.Render(spec)
		spec.FooterRows = 2
		if got, _ := f.Render(spec); got != want {
			t.Errorf("%d columns: 2 differs from the zero value", width)
		}
	}
}

func TestGoldenFooterTwoLines(t *testing.T) {
	for _, tt := range []struct {
		name string
		lang i18n.Lang
	}{
		{"frame.footer.two.narrow.golden", i18n.English},
		{"frame.footer.two.narrow.de.golden", i18n.German},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := barFrame(t, looks(t)["noneascii"], tt.lang)
			spec := wrapFooterSpec(44)
			checkGolden(t, tt.name, first(f.Render(spec))+"\n")
		})
	}
}
