package tui

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func TestFileTypeColorFollowsTheEnding(t *testing.T) {
	for name, want := range map[string]ElementColor{
		"a.md": ElementBlue, "A.DOCX": ElementBlue, "a.Pdf": ElementRed, "a.xlsx": ElementGreen, "a.csv": ElementGreen,
		"a.pptx": ElementOrange, "a.PNG": ElementViolet, "a.mp3": ElementPink, "a.mkv": ElementPink, "a.tar.gz": ElementYellow,
		"a.yaml": ElementTurquoise, ".env": ElementTurquoise, "a.bin": ElementPlain, "pdf": ElementPlain,
	} {
		if got := FileTypeColor(FileEntry{Name: name}); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	if FileTypeColor(FileEntry{Name: "a.pdf", Kind: FileDir}) != ElementBlue {
		t.Error("a folder is not blue")
	}
}

// typeIcons is a set without most of the icons by type, so their files take "file". The role of "file-text" must
// give way to the element colour.
func typeIcons(t *testing.T) *Icons {
	t.Helper()
	return newIcons(t, IconsSpec{Icons: []Icon{
		{Name: "file", Symbol: "▯", Picture: Picture{Mono: squarePNG(t, 8, red)}},
		{Name: "folder", Symbol: "▱", Role: RoleWarn},
		{Name: "file-text", Symbol: "≣", Role: RoleWarn},
	}})
}

var typeEntries = []FileEntry{
	{Name: "beds", Kind: FileDir}, {Name: "plan.pdf"}, {Name: "seed.zip"}, {Name: "weed.bin"},
}

func typeBrowser(t *testing.T, edit func(*FileBrowserSpec)) *FileBrowser {
	t.Helper()
	keys := sampleKeymap(t, CharsetUnicode)
	spec := fileSpec()
	if edit != nil {
		edit(&spec)
	}
	b, err := NewFileBrowser(spec, keys, newTranslator(t, i18n.English, fileCatalog(), keys))
	if err != nil {
		t.Fatal(err)
	}
	res := b.Load(nil)
	if ok, err := b.SetEntries(*res.Load, typeEntries); !ok || err != nil {
		t.Fatalf("SetEntries = %v, %v", ok, err)
	}
	b.SetFocused(true)
	return b
}

func placed(st Styles, set *Icons, view string) (string, []image.Image) {
	out, images := set.Place(st, view, 80, 14)
	var pictures []image.Image
	for _, im := range images {
		pictures = append(pictures, im.Image)
	}
	return out, pictures
}

// sgr is the sequence that sets the foreground of the full element colour.
func sgr(st Styles, c ElementColor) string {
	return ansi.NewStyle().ForegroundColor(lipgloss.Color(string(st.Palette().Elements[c].Full))).String()
}

func rowOfText(t *testing.T, view, text string) string {
	t.Helper()
	for _, l := range strings.Split(view, "\n") {
		if strings.Contains(ansi.Strip(l), text) {
			return l
		}
	}
	t.Fatalf("no line with %q in\n%s", text, ansi.Strip(view))
	return ""
}

func TestFileIconsTakeTheColorOfTheirTypeInEveryTheme(t *testing.T) {
	themes := shippedSet(t)
	for _, name := range themes.Names()[1:] {
		for label, spec := range map[string]func(*FileBrowserSpec){"list": nil, "tree": func(s *FileBrowserSpec) { s.Tree = &FileTree{} }} {
			set := typeIcons(t)
			st := resolve(t, themes, name, ProfileTrueColor, nil).WithIcons(set)
			b := typeBrowser(t, spec)
			view, _ := b.View(st, 80, 14)
			out, _ := placed(st, set, view) // the first entry is marked
			for row, want := range map[string]struct {
				c     ElementColor
				glyph string
			}{"beds": {ElementBlue, "▱"}, "plan.pdf": {ElementRed, "≣"}, "seed.zip": {ElementYellow, "▯"}} {
				if l := rowOfText(t, out, row); !strings.Contains(l, sgr(st, want.c)+want.glyph) {
					t.Errorf("%s, %s: %s is not %s in %q", name, label, row, elementNames[want.c], l)
				}
			}
		}
	}
}

func TestFileIconPicturesTakeTheColorOfTheirType(t *testing.T) {
	set := drawnBy(typeIcons(t), tea.ImageProtocolKitty)
	st := resolve(t, shippedSet(t), exampleDark, ProfileTrueColor, nil).WithIcons(set)
	b := typeBrowser(t, func(s *FileBrowserSpec) {
		s.IconColor = func(e FileEntry) ElementColor { return ElementPink }
	})
	view, _ := b.View(st, 80, 14)
	_, pictures := placed(st, set, view)
	if len(pictures) == 0 {
		t.Fatal("no picture")
	}
	want := hexRGB(t, st.Palette().Elements[ElementPink].Full)
	for _, p := range pictures { // one of them stands on the marked row
		if got := color.NRGBAModel.Convert(p.At(4, 4)).(color.NRGBA); (rgb{got.R, got.G, got.B}) != want {
			t.Errorf("picture is %v, want %v", got, want)
		}
	}
}

func TestPlainIconsShowTheFormerRows(t *testing.T) {
	set := typeIcons(t)
	st := looks(t)["dark"].WithIcons(set)
	plain := func(s *FileBrowserSpec) { s.PlainIcons = true }
	with, _ := typeBrowser(t, plain).View(st, 80, 14)
	without, _ := typeBrowser(t, plain).View(looks(t)["dark"], 80, 14)
	if with != without {
		t.Errorf("list =\n%s\nwant\n%s", with, without)
	}
	tree, _ := typeBrowser(t, func(s *FileBrowserSpec) { s.Tree, s.PlainIcons = &FileTree{}, true }).View(st, 80, 14)
	out, _ := placed(st, set, tree)
	if l := rowOfText(t, out, "plan.pdf"); !strings.Contains(l, "▯") || strings.Contains(out, sgr(st, ElementRed)) {
		t.Errorf("tree =\n%s", out)
	}
}

func TestFileIconsKeepTheTextWithoutColor(t *testing.T) {
	var views []string
	for _, look := range []string{"dark", "mono"} {
		set := typeIcons(t)
		st := looks(t)[look].WithIcons(set)
		view, _ := typeBrowser(t, nil).View(st, 80, 14)
		out, _ := placed(st, set, view)
		views = append(views, strings.Replace(ansi.Strip(out), st.SelectionMark(), ">", 1))
	}
	if views[0] != views[1] {
		t.Errorf("colour changes the text:\n%s\n%s", views[0], views[1])
	}
}

func TestElementColorsOfCardsTagsAndGroups(t *testing.T) {
	set := typeIcons(t)
	st := looks(t)["dark"].WithIcons(set)

	if a, b := st.Card("t", "12", "n", 20, 6, false), st.CardAs("t", "12", "n", 20, 6, false, CardTrend{}, CardLook{}); !slices.Equal(a, b) {
		t.Error("the zero look changes a card")
	}
	card, _ := placed(st, set, strings.Join(st.CardAs("t", "12", "n", 20, 6, false, CardTrend{},
		CardLook{Icon: "file", IconColor: ElementPink, ValueColor: ElementOrange}), "\n"))
	if l := rowOfText(t, card, "12"); !strings.Contains(l, sgr(st, ElementPink)+"▯") || ansi.StringWidth(l) != 20 ||
		!strings.Contains(l, string(st.Element(ElementOrange).Bold(true).Render("12"))) {
		t.Errorf("card line %q", l)
	}

	keys := sampleKeymap(t, CharsetUnicode)
	tag := func(v string) ElementColor {
		if v == "new" {
			return ElementGreen
		}
		return ElementPlain
	}
	list, err := NewList(ListSpec{Columns: []Column{{Title: TextFileColName}, {Title: TextFileColSize, Tag: tag}, {Title: TextFileColOwner}},
		Keys: sampleListKeys(), Empty: TextFileEmpty}, keys, newTranslator(t, i18n.English, fileCatalog(), keys))
	if err != nil {
		t.Fatal(err)
	}
	if err := list.SetItems([]ListItem{{ID: "a", Cells: []string{"a", "new", "x"}}, {ID: "b", Cells: []string{"b", "old", "y"}}}); err != nil {
		t.Fatal(err)
	}
	view, _ := list.View(st, 60, 8)
	if l := rowOfText(t, view, "new"); !strings.Contains(l, st.Tag(ElementGreen, "new")) {
		t.Errorf("no tag in %q", l)
	}
	a, b := ansi.Strip(rowOfText(t, view, "new")), ansi.Strip(rowOfText(t, view, "old"))
	if ansi.StringWidth(a[:strings.Index(a, "x")]) != ansi.StringWidth(b[:strings.Index(b, "y")]) {
		t.Errorf("columns are not aligned:\n%q\n%q", a, b)
	}

	o := newActionOverview(t, i18n.English, "plants", func(s *ActionOverviewSpec) {
		s.FieldLook, s.GroupColors = FieldsFlat, map[TextID]ElementColor{TextHelpKeysAll: ElementOrange}
	})
	for group, want := range map[TextID]ElementColor{
		TextHelpKeysScreen: ElementTurquoise, TextHelpKeysAll: ElementOrange, "k.gdata": ElementBlue,
	} {
		if got := o.groupColor(group); got != want {
			t.Errorf("group %s: %v, want %v", group, got, want)
		}
	}
	overview, _ := placed(st, set, st.iconIn(o.groupColor(TextHelpKeysAll), "file"))
	if !strings.Contains(overview, sgr(st, ElementOrange)) {
		t.Errorf("group icon %q", overview)
	}
}

// Sidebar, tabs, frames, buttons and a measure in its normal range stay in one colour.
func TestQuietPartsHoldNoElementColor(t *testing.T) {
	themes := shippedSet(t)
	for _, name := range []string{exampleDark, examplePastel} {
		st := resolve(t, themes, name, ProfileTrueColor, nil)
		f, _ := sampleFrame(t, st, i18n.English)
		screen, _ := f.Render(sampleSpec(100, 20))
		tabs, _ := st.TabStrip([]string{"one", "two"}, 0, true)
		parts := map[string]string{
			"frame": screen, "tabs": tabs, "button": st.Button(ButtonPrimary, "save", true),
			"panel": strings.Join(st.Panel("t", "n", []string{"x"}, 20, 4, true), "\n"),
			"bar":   st.Bar(0.4, BarNormal, 10),
		}
		// Turquoise is the accent of these themes, green, yellow and red are their states.
		for part, view := range parts {
			colors := []ElementColor{ElementBlue, ElementViolet, ElementPink, ElementOrange}
			if part != "frame" && part != "bar" {
				colors = append(colors, ElementGreen, ElementYellow, ElementRed)
			}
			for _, c := range colors {
				if strings.Contains(view, sgr(st, c)) {
					t.Errorf("%s: %s holds %s", name, part, elementNames[c])
				}
			}
		}
	}
}

// Icons with a Role before areas and actions take the colour of their cell in the sidebar, on the tab line and on
// the buttons of the flat look.
func TestQuietPartsHoldNoRoleColorInIcons(t *testing.T) {
	themes := shippedSet(t)
	for _, name := range []string{exampleDark, examplePastel} {
		set := newIcons(t, IconsSpec{Own: []Icon{{Name: "mark", Symbol: "\u2302", Role: RoleFail}}, Environ: []string{}})
		st := resolve(t, themes, name, ProfileTrueColor, nil).WithIcons(set)
		keys := markedKeys(t, st, FieldsFlat)
		f := styledFrame{NewFrame(keys, newTranslator(t, i18n.English, frameCatalogs(), keys)), st}
		bar, err := NewSidebar(SidebarSpec{Keys: SidebarKeys{Up: "up", Down: "down", Left: "left", Right: "right",
			Enter: "enter", Back: "back", Toggle: "new"}}, keys)
		if err != nil {
			t.Fatal(err)
		}
		for part, nav := range map[string]NavForm{"tabs": NavTabs, "sidebar": NavSidebar} {
			spec := barSpec(100)
			spec.Nav, spec.Sidebar = nav, bar
			spec.Areas = sampleAreas()
			for i := range spec.Areas {
				spec.Areas[i].IconName = "mark"
			}
			view, _ := f.Render(spec)
			view, _ = set.Place(st, view, spec.Width, spec.Height)
			if n := strings.Count(view, "\u2302"); n < 4 { // every area and a button
				t.Fatalf("%s, %s: %d icons in\n%s", name, part, n, ansi.Strip(view))
			}
			fail := ansi.NewStyle().ForegroundColor(lipgloss.Color(string(st.Palette().Fail))).String()
			if strings.Contains(view, fail+"\u2302") {
				t.Errorf("%s, %s: an icon holds the colour of its role:\n%q", name, part, view)
			}
		}
	}
}
