package main

import (
	"cmp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// symbolModel is the program in a terminal that draws no images.
func symbolModel(t *testing.T) *model {
	t.Helper()
	return imageModel(t, tea.ImageProtocolHalfBlocks)
}

func openIcons(m *model, section tui.NavSectionID) tea.Cmd {
	m.openArea("overview")
	m.tabs["overview"] = "icons"
	m.sections[blockKey{"overview", "icons"}] = section
	_, cmd := m.Update(nil)
	return cmd
}

func TestSymbolsSwitchInTheColoursOfTheirRoles(t *testing.T) {
	m := symbolModel(t)
	m.Update(tea.WindowSizeMsg{Width: 150, Height: 40})
	showIcons(m, sectionMotifs)
	w := icons.General()[slices.IndexFunc(icons.General(), func(x tui.Icon) bool { return x.Name == icons.Warning })]
	warning := []string{w.Symbol, cmp.Or(w.Boxes, w.Symbol), cmp.Or(w.Filled, w.Symbol)}
	for set := range symbolSetNames {
		if int(m.symbols) != set {
			t.Fatalf("set %d is in force, want %d", m.symbols, set)
		}
		if hasPlaceholder(m.view) {
			t.Fatal("a placeholder is left")
		}
		var rows []string
		warned := false
		eachIconPage(m, func(plain []string) {
			rows = append(rows, plain...)
			warned = warned || strings.Contains(m.view, ansi.NewStyle().ForegroundColor(lipgloss.Color(string(m.styles.Palette().Warn))).String()+warning[set])
		})
		for _, x := range icons.General() {
			symbol := cmp.Or([]string{x.Symbol, x.Boxes, x.Filled}[set], x.Symbol)
			if !slices.ContainsFunc(rows, func(l string) bool { return strings.Contains(l, symbol+" "+string(x.Name)+" ") }) {
				t.Errorf("set %d: no row with %s before %s", set, symbol, x.Name)
			}
		}
		if !warned {
			t.Errorf("set %d: the warning does not stand in its colour", set)
		}
		m.Update(tea.KeyPressMsg{Code: 'y', Text: "Y", Mod: tea.ModShift})
	}
	if m.symbols != 0 {
		t.Error("the switch does not start over")
	}
	if _, ok := clickForCmd(m, actSymbols); !ok || m.symbols != 1 {
		t.Error("a click does not switch the set")
	}
}

// Without images a logo is its name alone or with the glyph of a Nerd Font, never block graphics.
func TestLogosWithoutImagesAreNoBlockGraphics(t *testing.T) {
	m := symbolModel(t)
	m.prefs.UsageLine = false
	for _, form := range []string{uiprefs.IconsUnicode, uiprefs.IconsNerdFont, uiprefs.IconsNone} {
		m.prefs.Icons = form
		showIcons(m, sectionLogos)
		if len(m.View().Images) != 0 {
			t.Errorf("%s: the program sends pictures", form)
		}
		plain := ansi.Strip(m.view)
		if i := strings.IndexFunc(plain, func(r rune) bool { return r >= 0x2580 && r <= 0x259F }); i >= 0 {
			t.Errorf("%s: block graphics at %d:\n%s", form, i, plain)
		}
		for _, x := range logos {
			want := x.brand
			if form == uiprefs.IconsNerdFont && x.nerd != "" {
				want = x.nerd + "  " + x.brand
			}
			if !strings.Contains(plain, want) {
				t.Errorf("%s: %q does not show", form, want)
			}
		}
	}
}

func TestAnimationsTickOnlyWhileTheyAreOpen(t *testing.T) {
	m := symbolModel(t)
	if m.animating {
		t.Fatal("the animations run at the start")
	}
	if cmd := openIcons(m, sectionMotifs); cmd != nil || m.animating {
		t.Fatal("the list of the icons starts the ticks")
	}
	if cmd := openIcons(m, sectionAnimations); cmd == nil || !m.animating {
		t.Fatal("the open section starts no tick")
	}
	before := m.view
	tick := animationTick{m.animGen}
	for range 2 {
		if _, cmd := m.Update(tick); cmd == nil {
			t.Fatal("a tick asks for no next one")
		}
	}
	if m.view == before || m.animStep != 2 {
		t.Error("the ticks move nothing")
	}
	m.openArea("frame")
	if _, cmd := m.Update(nil); cmd != nil || m.animating {
		t.Error("the closed tab asks for a tick")
	}
	openIcons(m, sectionAnimations)
	if _, cmd := m.Update(tick); cmd != nil || m.animStep != 2 {
		t.Error("a tick of the earlier run still counts")
	}
	if animationEvery < 50*time.Millisecond {
		t.Error("the ticks redraw the screen too often")
	}
}

func TestAnimationsInASCIIAreTheWaitIndicatorOfTheKit(t *testing.T) {
	m := symbolModel(t)
	m.charset = tui.CharsetASCII
	m.restyle()
	for m.animStep = range 20 {
		for _, card := range m.animationCards()[:len(animations)] {
			if frame, _, _ := strings.Cut(ansi.Strip(card[1]), " "); len(frame) != 1 || !strings.Contains("|/-\\", frame) {
				t.Errorf("%s: %q", card[0], frame)
			}
		}
	}
}
