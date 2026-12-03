package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// With FooterRows 2 the footer takes a second line only where one does not fit; no group is broken over the
// lines, the position stands at the right end of the last line, the fixed keys hint is always there, and a
// click on a key in either line reaches its action. The workspace loses a row only while the line is used.
func TestFooterTakesASecondLineOnlyWhenOneDoesNotFit(t *testing.T) {
	f := keysFrame(t, i18n.English)
	sawTwo := false
	for width := 12; width <= 160; width++ {
		spec := wrapFooterSpec(width)
		spec.FooterRows = 2
		out, targets := f.Render(spec)
		rows := plainRows(out)
		ws := f.Workspace(spec)
		foot := rows[ws.Y+ws.Height:]
		if len(rows) != spec.Height || len(foot) < 1 || len(foot) > 2 {
			t.Fatalf("%d columns: %d rows, %d footer rows", width, len(rows), len(foot))
		}
		all := footerItems((&frameRun{text: f.text, keys: f.keys}).footerHints(spec), spec.Position)
		if oneFit := footerWidth(all) <= width; oneFit != (len(foot) == 1) {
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
		if width >= 30 && !strings.Contains(text, "k actions") {
			t.Errorf("%d columns: keys hint missing:\n%s", width, text)
		}
		if strings.Contains(text, "3/12") && !strings.HasSuffix(foot[len(foot)-1], "3/12") {
			t.Errorf("%d columns: position not at the right end of the last line:\n%s", width, text)
		}
		for y, row := range foot {
			for _, hint := range []string{"? help", "k actions"} {
				x := column(row, hint)
				if x < 0 {
					continue
				}
				want := ActionID("help")
				if hint == "k actions" {
					want = ActionActions
				}
				if got := NewMouseMap(targets, true).Handle(click(x, ws.Y+ws.Height+y)); got.Action != want {
					t.Errorf("%d columns: click on %q in footer line %d = %+v", width, hint, y, got)
				}
			}
		}
	}
	if !sawTwo {
		t.Error("no width took a second line")
	}
}

// Zero and 1 draw the one line of the frame as before, whatever the width.
func TestFooterRowsOneAndZeroDrawTheSame(t *testing.T) {
	f := keysFrame(t, i18n.English)
	for width := 12; width <= 160; width += 7 {
		spec := wrapFooterSpec(width)
		want, _ := f.Render(spec)
		spec.FooterRows = 1
		if got, _ := f.Render(spec); got != want {
			t.Errorf("%d columns: 1 differs from the zero value", width)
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
			f := keysFrame(t, tt.lang)
			spec := wrapFooterSpec(44)
			spec.FooterRows = 2
			checkGolden(t, tt.name, first(f.Render(spec))+"\n")
		})
	}
}
