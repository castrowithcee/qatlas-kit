package icons

import (
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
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

var names = []tui.IconName{ClipboardList, Diamond, Edit, Eye, File, Folder, Help, Home, List, Message, Search, Settings, Success, Warning, Window}

// Every icon has its name, its picture, its glyph and a steady symbol in every set, and no file lies unused.
func TestEveryIconHasEveryForm(t *testing.T) {
	set, err := tui.NewIcons(tui.IconsSpec{Icons: General(), Environ: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	if err := set.Check(names...); err != nil {
		t.Error(err)
	}
	all := General()
	if len(all) != len(names) {
		t.Errorf("%d icons for %d names", len(all), len(names))
	}
	for _, icon := range all {
		checkSteady(t, string(icon.Name)+" outline", icon.Symbol)
		checkSteady(t, string(icon.Name)+" boxes", icon.Boxes)
		checkSteady(t, string(icon.Name)+" filled", icon.Filled)
		if err := tui.CheckIcon(icon.NerdFont); err != nil {
			t.Errorf("%s: %v", icon.Name, err)
		}
		if len(icon.Picture.Mono) == 0 {
			t.Errorf("%s has no picture", icon.Name)
		}
	}
	files, err := fs.Glob(files, "png/*")
	if err != nil || len(files) != len(all) {
		t.Errorf("%d files for %d icons, %v", len(files), len(all), err)
	}
	for _, f := range files {
		if path.Ext(f) != ".png" {
			t.Errorf("%s is built in", f)
		}
	}
}

func TestEverySpinnerIsSteady(t *testing.T) {
	for _, sp := range []tui.Spinner{tui.SpinnerBraille, tui.SpinnerStar, tui.SpinnerArc, tui.SpinnerBox, tui.SpinnerFill} {
		for _, frame := range string(sp) {
			checkSteady(t, string(sp), string(frame))
		}
	}
}

// An application shows an icon of the set by its name as a picture and, without pictures, as its outline.
func TestIconsShowByTheirNames(t *testing.T) {
	themes, err := tui.NewThemeSet([]tui.Theme{tui.DarkTheme("sample dark")})
	if err != nil {
		t.Fatal(err)
	}
	set, err := tui.NewIcons(tui.IconsSpec{Icons: General(), Environ: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	draw := func(name tui.IconName) (string, int) {
		st, _ := themes.Resolve("sample dark", tui.ProfileTrueColor, tui.CharsetUnicode, nil)
		st = st.WithIcons(set)
		out, images := set.Place(st, st.Icon(name), 4, 1)
		return ansi.Strip(out), len(images)
	}
	for _, icon := range General() {
		if out, n := draw(icon.Name); out != icon.Symbol || n != 0 {
			t.Errorf("%s shows %q and %d pictures, want %q", icon.Name, out, n, icon.Symbol)
		}
	}
	set.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty})
	for _, icon := range General() {
		if out, n := draw(icon.Name); out != "  " || n != 1 {
			t.Errorf("%s shows %q and %d pictures, want its picture", icon.Name, out, n)
		}
	}
}

// A changed slice reaches no other caller.
func TestGeneralReturnsNewValues(t *testing.T) {
	General()[0].Name = "changed"
	if General()[0].Name == "changed" {
		t.Error("the set is shared")
	}
}
