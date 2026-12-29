package icons

import (
	"bytes"
	"cmp"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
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

// shared are the symbols that several icons carry on purpose: one mark for success and check, one page for the
// kinds of a plain file.
var shared = map[string][]tui.IconName{
	"\u2713": {Check, Success},
	"\u25af": {File, FileText, FileCode, FileSettings},
}

// checkSteady reports a symbol that some terminal may draw wider than one cell or as an emoji.
func checkSteady(t *testing.T, name, symbol string) {
	t.Helper()
	if err := tui.CheckIcon(symbol); err != nil {
		t.Errorf("%s: %v", name, err)
		return
	}
	r := []rune(symbol)[0]
	if r >= 0x2336 && r <= 0x237A || r == 0x2395 {
		t.Errorf("%s: %s (U+%04X) is of the APL block, which many terminal fonts lack", name, symbol, r)
	}
	known := r > 0x20 && r < 0x7f && !strings.ContainsRune("#*0123456789", r) || r >= 0x2000 && r < 0x2C00
	if !known || ansi.StringWidth(symbol) != 1 ||
		slices.ContainsFunc(unsteady, func(span [2]rune) bool { return r >= span[0] && r <= span[1] }) {
		t.Errorf("%s: %s (U+%04X) is not one cell wide everywhere or has an emoji form", name, symbol, r)
	}
}

// selected are the files of the Tabler Icons selection, which the groups hold in addition to the first icons.
var selected = []string{
	"menu-2", "apps", "dashboard", "layout-dashboard", "layout-grid", "layout-list", "layout-kanban",
	"layout-sidebar", "filter", "sort-ascending-2", "sort-descending-2", "link", "external-link", "pin",
	"bookmark", "star", "heart", "tag", "tags", "category", "stack-2", "browser", "plus", "check", "x", "trash",
	"copy", "pencil", "download", "send", "replace", "exchange", "archive", "share-3", "zoom-in", "zoom-out",
	"wand", "info-circle", "alert-circle", "circle-x", "circle-minus", "circle-plus", "circle-dot", "forbid",
	"bell", "bell-ringing", "hourglass", "flag", "bulb", "bolt", "player-play", "player-pause", "player-stop",
	"player-record", "player-skip-back", "player-skip-forward", "timeline-event", "settings-automation",
	"folder-open", "folders", "files", "file-text", "file-code", "file-check", "file-alert", "file-diff",
	"file-download", "file-upload", "file-spreadsheet", "file-settings", "clipboard", "clipboard-check", "notes",
	"book", "photo", "video", "server", "database", "device-desktop", "device-mobile", "device-tablet",
	"device-floppy", "device-usb", "terminal-2", "container", "package", "box", "cloud", "cloud-computing",
	"cloud-data-connection", "world", "sitemap", "gauge", "temperature", "bug", "code-circle", "puzzle", "tool",
	"versions", "lock", "key", "shield", "shield-check", "shield-lock", "vault", "id-badge", "user",
	"message-circle", "messages", "mail", "mail-opened", "inbox", "phone", "microphone", "headset", "calendar",
	"calendar-event", "clock", "alarm", "chart-pie", "chart-donut", "chart-area-line", "chart-dots",
	"report-analytics", "table", "calculator", "target", "briefcase", "credit-card", "coin-euro", "receipt",
	"shopping-cart", "truck", "ticket", "gift", "map", "map-pin", "compass", "trophy", "sun", "moon", "palette",
	"camera", "sparkles", "flame", "droplet", "leaf", "car", "plane",
	"arrow-big-up",
	"arrow-big-down",
	"arrow-big-left",
	"arrow-big-right",
	"caret-up",
	"caret-down",
	"layout-columns",
	"layout-rows",
	"layout-sidebar-right",
	"layout-navbar",
	"layout-bottombar",
	"maximize",
	"arrows-horizontal",
	"arrow-back-up",
	"arrow-forward-up",
	"refresh",
	"arrow-bar-to-right",
	"square-check",
	"dots",
	"backspace",
	"git-branch",
	"braces",
	"mouse",
}

// first are the files of the icons that were in the set first.
var first = []string{"alert-triangle", "app-window", "circle-check", "clipboard-list", "diamond", "edit", "eye", "file", "folder",
	"help-circle", "home", "list", "message", "search", "settings"}

// Every icon has its name once, a picture of the required form, a Nerd Font glyph and a steady symbol in every set, and
// no file lies unused.
func TestEveryIconHasEveryForm(t *testing.T) {
	all := General()
	if want := len(selected) + len(first); len(all) != want {
		t.Fatalf("%d icons, want %d", len(all), want)
	}
	if _, err := tui.NewIcons(tui.IconsSpec{Icons: all, Environ: []string{}}); err != nil {
		t.Fatal(err) // among others a name that is listed twice
	}
	nerd := map[string]tui.IconName{}
	symbols := [3]map[string]tui.IconName{{}, {}, {}}
	for _, icon := range all {
		for i, s := range [3]string{icon.Symbol, cmp.Or(icon.Boxes, icon.Symbol), cmp.Or(icon.Filled, icon.Symbol)} {
			checkSteady(t, string(icon.Name), s)
			if other, ok := symbols[i][s]; ok && !(slices.Contains(shared[s], icon.Name) && slices.Contains(shared[s], other)) {
				t.Errorf("%s and %s share the symbol %s in set %d", icon.Name, other, s, i)
			}
			symbols[i][s] = icon.Name
		}
		r := []rune(icon.NerdFont)
		if err := tui.CheckIcon(icon.NerdFont); err != nil || !(r[0] >= 0xE000 && r[0] <= 0xF8FF || r[0] >= 0xF0000 && r[0] <= 0xFFFFD) {
			t.Errorf("%s: glyph %q is not a private use code point of one cell: %v", icon.Name, icon.NerdFont, err)
		}
		if other, ok := nerd[icon.NerdFont]; ok {
			t.Errorf("%s and %s share the glyph U+%04X", icon.Name, other, r[0])
		}
		nerd[icon.NerdFont] = icon.Name
		checkPicture(t, string(icon.Name), icon.Picture.Mono)
	}
	pngs, err := fs.Glob(files, "png/*")
	if err != nil || len(pngs) != len(all) {
		t.Errorf("%d files for %d icons, %v", len(pngs), len(all), err)
	}
	for _, f := range pngs {
		if path.Ext(f) != ".png" {
			t.Errorf("%s is built in", f)
		}
		data, _ := files.ReadFile(f)
		if n := countPicture(all, data); n != 1 {
			t.Errorf("%s is used by %d icons, want 1", f, n)
		}
	}
}

func countPicture(all []tui.Icon, data []byte) int {
	n := 0
	for _, icon := range all {
		if bytes.Equal(icon.Picture.Mono, data) {
			n++
		}
	}
	return n
}

// checkPicture reports a picture that is not a 64 pixel PNG of white with an opacity, as the originals are scaled.
func checkPicture(t *testing.T, name string, data []byte) {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Errorf("%s has no picture: %v", name, err)
		return
	}
	b := img.Bounds()
	if b.Dx() != 64 || b.Dy() != 64 {
		t.Errorf("%s is %dx%d pixels, want 64x64", name, b.Dx(), b.Dy())
	}
	seen := false
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.A != 0 && (c.R != 255 || c.G != 255 || c.B != 255) {
				t.Errorf("%s has a pixel that is not white at %d,%d", name, x, y)
				return
			}
			seen = seen || c.A != 0
		}
	}
	if !seen {
		t.Errorf("%s is empty", name)
	}
}

// Every icon of the selection has its original and its picture, is in the set once by its name and in exactly one group.
func TestSelectionIsComplete(t *testing.T) {
	set, err := tui.NewIcons(tui.IconsSpec{Icons: General(), Environ: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	var names []tui.IconName
	inGroup := map[tui.IconName]string{}
	for _, group := range Groups() {
		if group.Name == "" || len(group.Icons) == 0 {
			t.Errorf("group %q is empty or has no name", group.Name)
		}
		for _, icon := range group.Icons {
			if other, ok := inGroup[icon.Name]; ok {
				t.Errorf("%s is in the groups %s and %s", icon.Name, other, group.Name)
			}
			inGroup[icon.Name] = group.Name
			names = append(names, icon.Name)
		}
	}
	if err := set.Check(names...); err != nil {
		t.Error(err)
	}
	if !slices.EqualFunc(General(), General(), func(a, b tui.Icon) bool { return a.Name == b.Name }) || len(names) != len(General()) {
		t.Error("General does not hold the icons of Groups in order")
	}
	for i, icon := range General() {
		if icon.Name != names[i] {
			t.Errorf("General has %s at %d, Groups has %s", icon.Name, i, names[i])
			break
		}
	}
	svgs, err := os.ReadDir("svg")
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{"LICENSE": true}
	for _, file := range slices.Concat(selected, first) {
		pic, err := files.ReadFile("png/" + file + ".png")
		if err != nil || countPicture(General(), pic) != 1 {
			t.Errorf("%s has no icon of its own: %v", file, err)
		}
		if _, err := os.Stat("svg/" + file + ".svg"); err != nil {
			t.Error(err)
		}
		used[file+".svg"] = true
	}
	for _, e := range svgs {
		if !used[e.Name()] {
			t.Errorf("svg/%s belongs to no icon", e.Name())
		}
	}
}

// An icon without a symbol shows nothing but leaves its place, so a list keeps its columns aligned.
func TestIconWithoutSymbolKeepsListAligned(t *testing.T) {
	// Every icon of the set has a symbol, so the bare one is an icon of the application with a glyph of a patched font only.
	const bare, marked = tui.IconName("bare"), Home
	themes, err := tui.NewThemeSet([]tui.Theme{tui.DarkTheme("sample dark")})
	if err != nil {
		t.Fatal(err)
	}
	set, err := tui.NewIcons(tui.IconsSpec{Icons: General(), Own: []tui.Icon{{Name: bare, NerdFont: "\uf005"}}, Environ: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	st, _ := themes.Resolve("sample dark", tui.ProfileTrueColor, tui.CharsetUnicode, nil)
	st = st.WithIcons(set)
	if got := st.Icon(bare); got != "" {
		t.Errorf("%s has no symbol but shows %q", bare, got)
	}
	var actions []tui.Action
	for _, id := range []tui.ActionID{"up", "down", "pageup", "pagedown", "first", "last", "left", "right", "enter", "back", "search"} {
		actions = append(actions, tui.Action{ID: id, Level: tui.LevelMove, DefaultKeys: []string{string(id)}, Help: tui.TextID("list." + id)})
	}
	keys, err := tui.NewKeymap(actions, tui.CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	text, err := tui.NewTranslator(i18n.English, i18n.Catalogs[tui.TextID]{i18n.English: {"list.name": "Name", "list.empty": "none"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	list, err := tui.NewList(tui.ListSpec{Columns: []tui.Column{{Title: "list.name"}}, Empty: "list.empty",
		Keys: tui.ListKeys{Up: "up", Down: "down", PageUp: "pageup", PageDown: "pagedown", First: "first", Last: "last", Left: "left",
			Right: "right", Enter: "enter", Back: "back", Search: "search"}}, keys, text)
	if err != nil {
		t.Fatal(err)
	}
	if err := list.SetItems([]tui.ListItem{{ID: "a", Cells: []string{"first"}, IconName: bare}, {ID: "b", Cells: []string{"second"}, IconName: marked}}); err != nil {
		t.Fatal(err)
	}
	view, _ := list.View(st, 30, 6)
	view, _ = set.Place(st, view, 30, 6)
	column := map[string]int{}
	for _, line := range strings.Split(ansi.Strip(view), "\n") {
		for _, word := range []string{"first", "second"} {
			if at := strings.Index(line, word); at >= 0 {
				column[word] = ansi.StringWidth(line[:at])
			}
		}
	}
	if len(column) != 2 || column["first"] != column["second"] {
		t.Errorf("the names start at %v, want one column", column)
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
	Groups()[0].Icons[0].Name = "changed"
	if General()[0].Name == "changed" || Groups()[0].Icons[0].Name == "changed" {
		t.Error("the set is shared")
	}
}
