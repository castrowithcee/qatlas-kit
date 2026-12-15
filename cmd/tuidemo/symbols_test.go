package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// unsteady are the code points from U+2000 to U+2BFF whose East Asian Width is W, F or A or that have the
// property Emoji: a terminal may draw them two cells wide or as a coloured emoji. From EastAsianWidth.txt and
// emoji-data.txt of Unicode 16.0.
var unsteady = [][2]rune{
	{0x2010, 0x2010}, {0x2013, 0x2016}, {0x2018, 0x2019}, {0x201C, 0x201D}, {0x2020, 0x2022}, {0x2024, 0x2027},
	{0x2030, 0x2030}, {0x2032, 0x2033}, {0x2035, 0x2035}, {0x203B, 0x203C}, {0x203E, 0x203E}, {0x2049, 0x2049},
	{0x2074, 0x2074}, {0x207F, 0x207F}, {0x2081, 0x2084}, {0x20AC, 0x20AC}, {0x2103, 0x2103}, {0x2105, 0x2105},
	{0x2109, 0x2109}, {0x2113, 0x2113}, {0x2116, 0x2116}, {0x2121, 0x2122}, {0x2126, 0x2126}, {0x212B, 0x212B},
	{0x2139, 0x2139}, {0x2153, 0x2154}, {0x215B, 0x215E}, {0x2160, 0x216B}, {0x2170, 0x2179}, {0x2189, 0x2189},
	{0x2190, 0x2199}, {0x21A9, 0x21AA}, {0x21B8, 0x21B9}, {0x21D2, 0x21D2}, {0x21D4, 0x21D4}, {0x21E7, 0x21E7},
	{0x2200, 0x2200}, {0x2202, 0x2203}, {0x2207, 0x2208}, {0x220B, 0x220B}, {0x220F, 0x220F}, {0x2211, 0x2211},
	{0x2215, 0x2215}, {0x221A, 0x221A}, {0x221D, 0x2220}, {0x2223, 0x2223}, {0x2225, 0x2225}, {0x2227, 0x222C},
	{0x222E, 0x222E}, {0x2234, 0x2237}, {0x223C, 0x223D}, {0x2248, 0x2248}, {0x224C, 0x224C}, {0x2252, 0x2252},
	{0x2260, 0x2261}, {0x2264, 0x2267}, {0x226A, 0x226B}, {0x226E, 0x226F}, {0x2282, 0x2283}, {0x2286, 0x2287},
	{0x2295, 0x2295}, {0x2299, 0x2299}, {0x22A5, 0x22A5}, {0x22BF, 0x22BF}, {0x2312, 0x2312}, {0x231A, 0x231B},
	{0x2328, 0x232A}, {0x23CF, 0x23CF}, {0x23E9, 0x23F3}, {0x23F8, 0x23FA}, {0x2460, 0x24E9}, {0x24EB, 0x254B},
	{0x2550, 0x2573}, {0x2580, 0x258F}, {0x2592, 0x2595}, {0x25A0, 0x25A1}, {0x25A3, 0x25AB}, {0x25B2, 0x25B3},
	{0x25B6, 0x25B7}, {0x25BC, 0x25BD}, {0x25C0, 0x25C1}, {0x25C6, 0x25C8}, {0x25CB, 0x25CB}, {0x25CE, 0x25D1},
	{0x25E2, 0x25E5}, {0x25EF, 0x25EF}, {0x25FB, 0x25FE}, {0x2600, 0x2606}, {0x2609, 0x2609}, {0x260E, 0x260F},
	{0x2611, 0x2611}, {0x2614, 0x2615}, {0x2618, 0x2618}, {0x261C, 0x261E}, {0x2620, 0x2620}, {0x2622, 0x2623},
	{0x2626, 0x2626}, {0x262A, 0x262A}, {0x262E, 0x263A}, {0x2640, 0x2640}, {0x2642, 0x2642}, {0x2648, 0x2653},
	{0x265F, 0x2661}, {0x2663, 0x266A}, {0x266C, 0x266D}, {0x266F, 0x266F}, {0x267B, 0x267B}, {0x267E, 0x267F},
	{0x268A, 0x268F}, {0x2692, 0x2697}, {0x2699, 0x2699}, {0x269B, 0x269C}, {0x269E, 0x26A1}, {0x26A7, 0x26A7},
	{0x26AA, 0x26AB}, {0x26B0, 0x26B1}, {0x26BD, 0x26BF}, {0x26C4, 0x26E1}, {0x26E3, 0x26E3}, {0x26E8, 0x26FF},
	{0x2702, 0x2702}, {0x2705, 0x2705}, {0x2708, 0x270D}, {0x270F, 0x270F}, {0x2712, 0x2712}, {0x2714, 0x2714},
	{0x2716, 0x2716}, {0x271D, 0x271D}, {0x2721, 0x2721}, {0x2728, 0x2728}, {0x2733, 0x2734}, {0x273D, 0x273D},
	{0x2744, 0x2744}, {0x2747, 0x2747}, {0x274C, 0x274C}, {0x274E, 0x274E}, {0x2753, 0x2755}, {0x2757, 0x2757},
	{0x2763, 0x2764}, {0x2776, 0x277F}, {0x2795, 0x2797}, {0x27A1, 0x27A1}, {0x27B0, 0x27B0}, {0x27BF, 0x27BF},
	{0x2934, 0x2935}, {0x2B05, 0x2B07}, {0x2B1B, 0x2B1C}, {0x2B50, 0x2B50}, {0x2B55, 0x2B59},
}

// checkSteady reports a symbol that some terminal may draw wider than one cell or as an emoji.
func checkSteady(t *testing.T, name, symbol string) {
	t.Helper()
	if err := tui.CheckIcon(symbol); err != nil {
		t.Errorf("%s: %v", name, err)
		return
	}
	r := []rune(symbol)[0]
	known := r > 0x20 && r < 0x7f && !strings.ContainsRune("#*0123456789", r) || r >= 0x2000 && r < 0x2C00
	if !known || ansi.StringWidth(symbol) != 1 ||
		slices.ContainsFunc(unsteady, func(span [2]rune) bool { return r >= span[0] && r <= span[1] }) {
		t.Errorf("%s: %s (U+%04X) is not one cell wide everywhere or has an emoji form", name, symbol, r)
	}
}

func TestEverySymbolAndFrameIsOneCellAndNoEmoji(t *testing.T) {
	for _, x := range motifs {
		for set, symbol := range x.symbols {
			if x.brand != "" {
				if symbol != "" {
					t.Errorf("the logo %s has the symbol %s", x.id, symbol)
				}
				continue
			}
			checkSteady(t, x.id+" of "+string(symbolSetNames[set]), symbol)
		}
	}
	for _, a := range animations {
		for _, frame := range a.frames {
			checkSteady(t, string(a.name), frame)
		}
	}
}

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
	for set := range symbolSets {
		if m.symbols != set {
			t.Fatalf("set %d is in force, want %d", m.symbols, set)
		}
		if hasPlaceholder(m.view) {
			t.Fatal("a placeholder is left")
		}
		plain := strings.Split(ansi.Strip(m.view), "\n")
		for _, x := range motifs {
			name := m.motifName(x)
			row := slices.IndexFunc(plain, func(l string) bool {
				return strings.Contains(l, " "+name+" ") && (strings.Contains(l, "tabler") || strings.Contains(l, "-icons"))
			})
			if row < 0 {
				continue // below the rows in sight
			}
			if x.brand == "" && !strings.Contains(plain[row], x.symbols[set]+"  "+name) {
				t.Errorf("set %d: %s does not stand before its name: %q", set, x.symbols[set], plain[row])
			}
			if x.brand != "" && !strings.HasPrefix(strings.TrimSpace(plain[row]), name) {
				t.Errorf("set %d: something stands before the logo name: %q", set, plain[row])
			}
		}
		warning := motifs[motifIndex("warning")]
		if want := ansi.NewStyle().ForegroundColor(lipgloss.Color(string(warning.role(m.styles.Palette())))).String() + warning.symbols[set]; !strings.Contains(m.view, want) {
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
	for _, icons := range []string{uiprefs.IconsUnicode, uiprefs.IconsNerdFont, uiprefs.IconsNone} {
		m.prefs.Icons = icons
		showIcons(m, sectionLogos)
		if len(m.View().Images) != 0 {
			t.Errorf("%s: the program sends images", icons)
		}
		plain := ansi.Strip(m.view)
		if i := strings.IndexFunc(plain, func(r rune) bool { return r >= 0x2580 && r <= 0x259F }); i >= 0 {
			t.Errorf("%s: block graphics at %d:\n%s", icons, i, plain)
		}
		for _, x := range motifs {
			if x.brand == "" {
				continue
			}
			want := x.brand
			if icons == uiprefs.IconsNerdFont && x.nerd != "" {
				want = x.nerd + "  " + x.brand
			}
			if !strings.Contains(plain, want) {
				t.Errorf("%s: %q does not show", icons, want)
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
	m.openArea("settings")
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
		for _, a := range animations {
			if frame := m.frameOf(a); len(frame) != 1 || !strings.Contains("|/-\\", frame) {
				t.Errorf("%s: %q", a.name, frame)
			}
		}
	}
}
