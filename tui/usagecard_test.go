package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func cardSpec(width int, top bool) FrameSpec {
	spec := statusBarSpec(width, 24)
	spec.Usage[1].Card = "  7% · 1.1 of 16 GB"
	spec.StatusTop, spec.Status, spec.Version = top, nil, HeaderVersion{}
	// Too wide for 56 columns beside the others, so it goes first there.
	spec.Usage = append(spec.Usage, UsageValue{ID: "disk", Label: "Disk", Short: "D", Text: "61%", Width: 20})
	return spec
}

// valueCells are the first cells of the usage targets of the drawn frame, in their order.
func valueCells(targets []Target) []Rect {
	var cells []Rect
	for _, t := range targets {
		if t.card != nil {
			cells = append(cells, t.Rect)
		}
	}
	return cells
}

// cardOn moves the pointer to the value and returns the screen with the card and where it stands.
func cardOn(tip *Tooltip, f styledFrame, spec FrameSpec, at Rect) ([]string, Rect) {
	view, targets := f.Render(spec)
	m := NewMouseMap(targets, true, nil)
	tip.Update(m, tea.MouseMotionMsg{X: at.X, Y: at.Y})
	if !tip.shown {
		tip.Update(m, TooltipTick{gen: tip.gen})
	}
	shown := tip.Draw(f.styles, view, m, TooltipSpec{Text: f.text, Width: spec.Width, Height: spec.Height})
	return plainRows(shown), tip.place
}

func TestUsageCardStandsAtOnePlaceForEveryValue(t *testing.T) {
	for _, look := range []string{"dark", "mono", "noneascii"} {
		for _, width := range []int{56, 160} {
			for _, top := range []bool{false, true} {
				f, _ := sampleFrame(t, looks(t)[look], i18n.English)
				spec := cardSpec(width, top)
				_, targets := f.Render(spec)
				cells := valueCells(targets)
				if len(cells) == 0 || width == 56 && len(cells) == len(spec.Usage) {
					t.Fatalf("%s %d %v: %d values drawn", look, width, top, len(cells))
				}
				var tip Tooltip
				var first Rect
				for i, at := range cells {
					rows, place := cardOn(&tip, f, spec, at)
					card := strings.Join(rows[place.Y:place.Y+place.Height], "\n")
					for _, name := range []string{"CPU", "RAM", "Swap", "Net", "Disk", "1.1 of 16 GB", "42%"} {
						if !strings.Contains(card, name) {
							t.Errorf("%s %d %v: no %s on the card:\n%s", look, width, top, name, card)
						}
					}
					marked := ""
					for _, row := range strings.Split(card, "\n") {
						if strings.Contains(row, f.styles.SelectionMark()+" ") {
							marked += row
						}
					}
					if name := []string{"CPU", "RAM", "Swap", "Net", "Disk"}; look != "dark" && width == 160 && !strings.Contains(marked, name[i]) {
						t.Errorf("%s %d %v: value %d marks %q", look, width, top, i, marked)
					}
					want := at.Y - place.Height
					if top {
						want = at.Y + 1
					}
					if place.Y != want || i > 0 && place != first {
						t.Errorf("%s %d %v: value %d at %+v, first %+v", look, width, top, i, place, first)
					}
					first = place
					for _, row := range rows {
						if ansi.StringWidth(row) != width {
							t.Fatalf("%s %d %v: row %q", look, width, top, row)
						}
					}
				}
			}
		}
	}
}

func TestUsageCardStaysWithNewValuesAndBetweenValues(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
	spec := cardSpec(160, false)
	spec.UsageAction = ""
	_, targets := f.Render(spec)
	cells := valueCells(targets)
	var tip Tooltip
	_, place := cardOn(&tip, f, spec, cells[0])
	gap := Rect{X: cells[0].X + cells[0].Width, Y: cells[0].Y}
	if _, got := cardOn(&tip, f, spec, gap); got != place {
		t.Errorf("between two values: %+v, want %+v", got, place)
	}
	spec.Usage[1].Card = "  9% · 2 of 16 GB" // shorter
	if rows, got := cardOn(&tip, f, spec, cells[1]); got != place || !strings.Contains(strings.Join(rows, "\n"), "2 of 16") {
		t.Errorf("new value: %+v, want %+v", got, place)
	}
	if _, got := cardOn(&tip, f, spec, Rect{X: 100, Y: 23}); got != (Rect{}) {
		t.Errorf("off the values: %+v", got)
	}
}

func TestUsageCardFollowsTheRulesOfATooltip(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
	spec := cardSpec(160, false)
	_, targets := f.Render(spec)
	at := valueCells(targets)[0]
	off := Tooltip{Off: true}
	if _, place := cardOn(&off, f, spec, at); place != (Rect{}) {
		t.Errorf("switched off: %+v", place)
	}
	var tip Tooltip
	cardOn(&tip, f, spec, at)
	_, targets = f.Render(spec)
	tip.Update(NewMouseMap(targets, true, nil), tea.KeyPressMsg{Code: 'x'})
	if tip.shown {
		t.Error("a key leaves the card")
	}
	spec.Height = 11
	spec.Usage = append(spec.Usage, UsageValue{ID: "a", Label: "A"}, UsageValue{ID: "b", Label: "B"}, UsageValue{ID: "c", Label: "C"}, UsageValue{ID: "d", Label: "D"}, UsageValue{ID: "e", Label: "E"}, UsageValue{ID: "g", Label: "G"})
	_, targets = f.Render(spec)
	var low Tooltip
	if _, place := cardOn(&low, f, spec, valueCells(targets)[0]); place != (Rect{}) {
		t.Errorf("too low a screen: %+v", place)
	}
}
