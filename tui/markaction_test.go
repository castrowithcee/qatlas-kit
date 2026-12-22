package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/charmbracelet/x/ansi"
)

func markActionStatus(action ActionID) []StatusMark {
	return []StatusMark{
		{Kind: StatusOK, Text: "store open", Short: []string{"open"}},
		{Kind: StatusBusy, Text: "日本語 update", Short: []string{"日本"}, Spin: true, Step: 1, Action: action},
		{Text: "session off", Short: []string{"off"}, Rank: MarkBeforeNormal},
	}
}

// markTargetsOf are the targets of the mark action, with the text each lies on.
func markTargetsOf(row string, targets []Target, action ActionID) (found []Target, texts []string) {
	plain := ansi.Strip(row)
	for _, tg := range targets {
		if tg.Action == action {
			found = append(found, tg)
			texts = append(texts, ansi.Cut(plain, tg.Rect.X, tg.Rect.X+tg.Rect.Width))
		}
	}
	return found, texts
}

func TestStatusMarkActionIsAClickTarget(t *testing.T) {
	for look, st := range looks(t) {
		f, _ := sampleFrame(t, st, i18n.English)
		spec := sampleSpec(120, 8)
		spec.Status = markActionStatus("busy")
		row, targets := headerRow(f, spec)
		found, texts := markTargetsOf(row, targets, "busy")
		want := ansi.Strip(st.statusGlyph(StatusBusy, st.Spinner(1), "日本語 update"))
		if len(found) != 1 || texts[0] != want || found[0].Rect.Height != 1 || found[0].Rect.Y != 0 {
			t.Errorf("%s: targets %+v on %q, want one on %q in %q", look, found, texts, want, ansi.Strip(row))
		}
	}
}

func TestStatusMarkWithoutActionIsUnchanged(t *testing.T) {
	for look, st := range looks(t) {
		f, _ := sampleFrame(t, st, i18n.English)
		for _, width := range []int{120, 60, 30, 12} {
			spec := sampleSpec(width, 8)
			spec.Status = markActionStatus("")
			row, targets := headerRow(f, spec)
			spec.Status = markActionStatus("busy")
			withRow, withTargets := headerRow(f, spec)
			if row != withRow {
				t.Errorf("%s %d: an action changes the drawing", look, width)
			}
			if len(withTargets) < len(targets) || len(withTargets) > len(targets)+1 {
				t.Errorf("%s %d: %d targets without action, %d with", look, width, len(targets), len(withTargets))
			}
			if found, _ := markTargetsOf(row, targets, "busy"); len(found) != 0 {
				t.Errorf("%s %d: mark without action has targets %+v", look, width, found)
			}
		}
	}
}

// At every width the target of a mark exists only where the mark is drawn, lies on exactly its cells in the
// form drawn, and the cut header keeps no target on the ellipsis.
func TestStatusMarkTargetFollowsTheDrawnMark(t *testing.T) {
	for look, st := range looks(t) {
		f, _ := sampleFrame(t, st, i18n.English)
		var forms []string
		for _, form := range []string{"日本語 update", "日本"} {
			forms = append(forms, ansi.Strip(st.statusGlyph(StatusBusy, st.Spinner(1), form)))
		}
		for width := 120; width >= 1; width-- {
			spec := sampleSpec(width, 8)
			spec.Status = markActionStatus("busy")
			row, targets := headerRow(f, spec)
			found, texts := markTargetsOf(row, targets, "busy")
			if len(found) > 1 {
				t.Fatalf("%s %d: %d targets for one mark", look, width, len(found))
			}
			for i, text := range texts {
				if !slices.Contains(forms, text) || found[i].Rect.X+found[i].Rect.Width > ansi.StringWidth(row) {
					t.Errorf("%s %d: target %+v lies on %q in %q", look, width, found[i].Rect, text, ansi.Strip(row))
				}
			}
			if drawn := strings.Contains(ansi.Strip(row), forms[0]) || strings.Contains(ansi.Strip(row), forms[1]); drawn != (len(found) == 1) {
				t.Errorf("%s %d: mark drawn %v, targets %d in %q", look, width, drawn, len(found), ansi.Strip(row))
			}
		}
	}
}

// Where the header is not cut, the marks end at the last cell, and the target of a mark lies on its cells.
func TestStatusMarkTargetsStandAtTheRight(t *testing.T) {
	for look, st := range looks(t) {
		f, _ := sampleFrame(t, st, i18n.English)
		for width := 120; width >= 60; width-- {
			spec := sampleSpec(width, 8)
			spec.Status = markActionStatus("busy")
			row, targets := headerRow(f, spec)
			plain := ansi.Strip(row)
			if strings.HasSuffix(plain, "…") {
				continue
			}
			found, _ := markTargetsOf(row, targets, "busy")
			if len(found) != 1 {
				t.Fatalf("%s %d: %d targets for the mark in %q", look, width, len(found), plain)
			}
			if r := found[0].Rect; r.X+r.Width > width {
				t.Errorf("%s %d: the mark target %+v reaches past the line in %q", look, width, r, plain)
			}
			if ansi.StringWidth(row) != width || !strings.HasSuffix(plain, "off") {
				t.Errorf("%s %d: the marks do not end at the last cell in %q", look, width, plain)
			}
		}
	}
}
