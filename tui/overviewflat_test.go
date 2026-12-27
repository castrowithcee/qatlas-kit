package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func typeInOverview(o *ActionOverview, text string) {
	for _, r := range text {
		o.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// Flat, the search has the focus from the start: letters are text, enter runs the first match, esc closes at once
// and the way on ctrl+space closes too.
func TestFlatActionOverviewSearchesFromTheStart(t *testing.T) {
	open := func() *ActionOverview {
		return newActionOverview(t, i18n.German, "plants", func(s *ActionOverviewSpec) { s.FieldLook = FieldsFlat })
	}
	o := open()
	if o.Input() != InputText {
		t.Fatal("the search has no focus")
	}
	for _, r := range "k?/q " {
		if act, handled := o.Update(tea.KeyPressMsg{Code: r, Text: string(r)}); act != "" || !handled {
			t.Errorf("%q: %q %v, want text", r, act, handled)
		}
	}
	if o.query.String() != "k?/q " {
		t.Errorf("query %q", o.query.String())
	}
	if act, _ := o.Update(press("esc")); act != ActionBack {
		t.Errorf("esc: %q, want the close at once", act)
	}
	o = open()
	typeInOverview(o, "BÖ")
	if got := rowActions(o); !slices.Equal(got, []ActionID{"evil"}) {
		t.Fatalf("rows %v", got)
	}
	if act, _ := o.Update(press("enter")); act != "evil" || !o.Chosen() {
		t.Errorf("enter: %q", act)
	}
	o = open()
	if act, _ := o.Update(tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCtrl}); act != ActionActions || o.Chosen() {
		t.Errorf("ctrl+space: %q", act)
	}
	out, targets, ok := o.Overlay(looks(t)["noneascii"], sampleScreen(80, 40), 80, 40, Rect{Y: 2, Width: 80, Height: 38})
	if !ok || !strings.Contains(ansi.Strip(out), "Suchen…") {
		t.Fatalf("no search bar:\n%s", out)
	}
	if !slices.ContainsFunc(targets, func(tg Target) bool { return tg.Item == keyRowRef+"water" }) {
		t.Error("the row of water takes no click")
	}
	typeInOverview(o, "zzz")
	if out, _, _ := o.Overlay(looks(t)["noneascii"], sampleScreen(80, 40), 80, 40, Rect{Y: 2, Width: 80, Height: 38}); !strings.Contains(ansi.Strip(out), "Keine Aktion passt zu") {
		t.Errorf("no message:\n%s", out)
	}
}

func TestSearchRank(t *testing.T) {
	row := func(name, text string) keyRow {
		return keyRow{name: name, text: text, search: strings.ToLower("n " + name + " " + text)}
	}
	for _, tt := range []struct {
		row  keyRow
		q    string
		rank int
	}{
		{row("Neues Volk", ""), "nv", 1}, {row("Neues Volk", ""), "neu", 1}, {row("Ändern Öl", ""), "äö", 1},
		{row("Neues Volk", ""), "vol", 2}, {row("Neues Volk", "Legt ein Volk an."), "legt", 3},
		{row("Neues Volk", ""), "n neues", 4}, {row("Neues Volk", ""), "x", 0},
	} {
		if got := searchRank(tt.row, tt.q); got != tt.rank {
			t.Errorf("%s / %q: rank %d, want %d", tt.row.name, tt.q, got, tt.rank)
		}
	}
}
