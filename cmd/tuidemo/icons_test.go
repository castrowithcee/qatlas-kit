package main

import (
	"bytes"
	"image"
	"image/color"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	logopkg "github.com/castrowithcee/qatlas-kit/tui/logos"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// imageModel is the program in a colour terminal that draws images by protocol.
func imageModel(t *testing.T, protocol tea.ImageProtocol) *model {
	t.Helper()
	m := testModel(t, uiprefs.IconsUnicode)
	m.profile = tui.ProfileTrueColor
	m.setTheme("demo-dark")
	m.Update(tea.WindowSizeMsg{Width: 150, Height: 32}) // wide enough for the icons of the tab line
	m.Update(tea.ImageSupportMsg{Protocol: protocol, CellWidth: 9, CellHeight: 18})
	return m
}

func showIcons(m *model, section tui.NavSectionID) {
	m.openArea("overview")
	m.tabs["overview"] = "icons"
	m.sections[blockKey{"overview", "icons"}] = section
	m.refresh()
}

// hasPlaceholder reports whether view holds a code point that is no character of any font but a Nerd Font.
func hasPlaceholder(view string) bool {
	return strings.ContainsFunc(ansi.Strip(view), func(r rune) bool {
		return r != '\n' && !unicode.IsPrint(r) && !slices.ContainsFunc(logos, func(x logo) bool { return x.nerd == string(r) }) &&
			!slices.ContainsFunc(icons.General(), func(x tui.Icon) bool { return x.NerdFont == string(r) })
	})
}

func TestEveryLogoHasItsPictures(t *testing.T) {
	m := testModel(t, uiprefs.IconsUnicode)
	for i, x := range logos {
		if err := m.icons.Check(x.name); err != nil {
			t.Error(err)
		}
		if x.brand == "" {
			t.Errorf("%s has no brand name", x.name)
		}
		marks := []string{tileLines(i)[tileRows-1][:4]}
		if x.nerd != "" {
			marks = append(marks, x.nerd)
		}
		for _, glyph := range marks {
			if err := tui.CheckIcon(glyph); err != nil {
				t.Errorf("%s: %v", x.brand, err)
			}
		}
		for _, data := range [][]byte{x.pic.Mono, x.pic.OnLight, x.pic.OnDark} {
			if len(data) == 0 {
				continue
			}
			if pic, err := loadPicture(data); err != nil || pic.Bounds().Dx() != pic.Bounds().Dy() {
				t.Errorf("%s: %v %v", x.brand, pic.Bounds(), err)
			}
		}
	}
	if len(logos) != len(logopkg.All()) {
		t.Errorf("%d logos for %d of the kit", len(logos), len(logopkg.All()))
	}
}

// Every name the workbench uses is an icon of the kit.
func TestEveryIconNameIsOneOfTheKit(t *testing.T) {
	m := testModel(t, uiprefs.IconsUnicode)
	names := []tui.IconName{m.frameSpec().IconName}
	for _, g := range groups() {
		names = append(names, g.area.IconName)
	}
	for _, c := range commands(m.groups, m.text) {
		if c.IconName != "" {
			names = append(names, c.IconName)
		}
	}
	if err := m.icons.Check(names...); err != nil {
		t.Error(err)
	}
}

// iconRow reports the name of the icon a line of the list shows.
func iconRow(line string) (string, bool) {
	if strings.Contains(line, "┃") { // the field of the typed filter
		return "", false
	}
	fields := strings.Fields(line)
	for _, x := range icons.General() {
		if slices.Contains(fields, string(x.Name)) {
			return string(x.Name), true
		}
	}
	return "", false
}

// eachIconPage calls fn with the lines of the list, without its scroll bar, at its top and after every page down, so
// each row is seen though not all fit at once.
func eachIconPage(m *model, fn func(plain []string)) {
	m.toast = tui.Toast{} // the toast of a setting switched before would cover rows of the list
	m.refresh()
	m.zone = tui.ZoneRows
	m.Update(tea.KeyPressMsg{Code: tea.KeyHome})
	for prev := ""; m.view != prev; m.Update(tea.KeyPressMsg{Code: tea.KeyPgDown}) {
		prev = m.view
		lines := strings.Split(strings.NewReplacer("▐", " ", "▕", " ").Replace(ansi.Strip(m.view)), "\n")
		lines[m.frame.Workspace(m.styles, m.frameSpec()).Y-1] = "" // the action bar ends in "help", which is an icon name
		fn(lines)
	}
}

func TestIconsShowAsImagesInTheColourOfTheirText(t *testing.T) {
	m := imageModel(t, tea.ImageProtocolKitty)
	showIcons(m, "motifs")
	if hasPlaceholder(m.View().Content) {
		t.Fatal("a placeholder is in the output")
	}
	lines := strings.Split(ansi.Strip(m.view), "\n")
	images := m.View().Images
	at := func(x, y int) *tea.Image {
		for i := range images {
			if images[i].X == x && images[i].Y == y && images[i].Width == 2 && images[i].Height == 1 {
				return &images[i]
			}
		}
		return nil
	}
	// The product, the nine areas and every row of the list in sight stand behind their image.
	for y, names := range map[int][]string{0: {"Kit workbench"}, 1: {"Overview", "Frame", "Settings", "Views"}} {
		for _, name := range names {
			x := ansi.StringWidth(lines[y][:strings.Index(lines[y], name)])
			if at(x-3, y) == nil {
				t.Errorf("no image before %q at %d,%d:\n%s", name, x, y, lines[y])
			}
		}
	}
	// Every row of the list stands behind its image, page by page.
	rows := map[string]bool{}
	eachIconPage(m, func(plain []string) {
		images := m.View().Images
		for y, line := range plain {
			name, ok := iconRow(line)
			if !ok {
				continue
			}
			rows[name] = true
			x := ansi.StringWidth(line[:strings.Index(line, " "+name+" ")+1])
			if !slices.ContainsFunc(images, func(im tea.Image) bool {
				return im.X == x-3 && im.Y == y && im.Width == 2 && im.Height == 1
			}) {
				t.Errorf("no image in the row %q", line)
			}
		}
	})
	if len(rows) != len(icons.General()) {
		t.Fatalf("%d rows of the list, want %d", len(rows), len(icons.General()))
	}
	seen := map[color.Color]bool{}
	for _, im := range images {
		c := im.Image.At(im.Image.Bounds().Dx()/2, im.Image.Bounds().Dy()/2).(color.NRGBA)
		c.A = 0xff
		seen[c] = true
	}
	if len(seen) < 2 {
		t.Errorf("the images have the colours %v, want that of the text and of the open tab", seen)
	}
	before := m.images()
	m.refresh()
	if !slices.Equal(before, m.images()) {
		t.Error("drawing again makes new pictures, which the terminal gets again")
	}
}

// The overview names each area with its icon, in full strength over the dimmed screen.
func TestOverviewShowsTheIconsOfTheAreas(t *testing.T) {
	m := symbolModel(t)
	m.openActionOverview(false)
	for _, r := range "go " {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	m.refresh()
	plain := ansi.Strip(m.view)
	for _, x := range icons.General() {
		for _, g := range m.groups {
			if g.area.IconName == x.Name && !strings.Contains(plain, x.Symbol+" go "+string(g.area.ID)+" ") {
				t.Errorf("no %s before go %s:\n%s", x.Symbol, g.area.ID, plain)
			}
		}
	}
}

// images are the pictures in sight, by their value.
func (m *model) images() []any {
	var out []any
	for _, im := range m.shown {
		out = append(out, im.Image)
	}
	return out
}

func TestSwitchingImagesActsAtOnceAndTheIconsTabNamesTheStage(t *testing.T) {
	m := imageModel(t, tea.ImageProtocolSixel)
	showIcons(m, sectionMotifs)
	shown := func() string {
		m.refresh()
		return ansi.Strip(m.view)
	}
	if !strings.Contains(shown(), "Shown as: picture") || len(m.shown) == 0 {
		t.Fatalf("the program does not start with images:\n%s", shown())
	}
	m.run(actPictures, "")
	if !strings.Contains(shown(), "Shown as: symbol") || len(m.shown) != 0 || !strings.Contains(m.view, "⌂") {
		t.Fatalf("the switch left the images:\n%s", shown())
	}
	m.run(actIcons, "")
	if !strings.Contains(shown(), "Shown as: nerd font") || !strings.Contains(m.view, "\uf015") {
		t.Fatalf("the nerd font does not show:\n%s", shown())
	}
	m.run(actPictures, "")
	if !strings.Contains(shown(), "Shown as: picture") {
		t.Fatalf("the images did not come back:\n%s", shown())
	}
	if strings.Contains(strings.Split(shown(), "\n")[0], "pictures") {
		t.Error("the header names the pictures")
	}
}

// The logos have the colours of their brand; Make is black or white and Infomaniak takes the colour of the text. The
// small logos come from the kit and the tiles from the demo, both from the same pictures.
func TestLogosShowInTheirOwnColours(t *testing.T) {
	for theme, dark := range map[string]bool{"demo-dark": true, "demo-light": false} {
		m := imageModel(t, tea.ImageProtocolKitty)
		m.setTheme(theme)
		showIcons(m, sectionLogos)
		small, large := map[tui.IconName]*image.NRGBA{}, map[tui.IconName]*image.NRGBA{}
		for _, im := range m.shown {
			pic, ok := im.Image.(*image.NRGBA)
			if !ok {
				t.Fatalf("%s: a picture of %T", theme, im.Image)
			}
			for _, x := range logos {
				if !isLogo(x, pic) {
					continue
				}
				if im.Height == tileRows {
					large[x.name] = pic
				} else {
					small[x.name] = pic
				}
			}
		}
		if len(small) != len(logos) || len(large) != len(logos) {
			t.Errorf("%s: %d small and %d large logos:\n%s", theme, len(small), len(large), ansi.Strip(m.view))
		}
		for _, x := range logos {
			for _, shown := range []map[tui.IconName]*image.NRGBA{small, large} {
				want := x.pic.OnLight
				if dark && x.pic.OnDark != nil {
					want = x.pic.OnDark
				}
				if pic := shown[x.name]; pic != nil && x.pic.Mono == nil {
					ref, _ := loadPicture(want)
					if !bytes.Equal(pic.Pix, ref.Pix) {
						t.Errorf("%s: %s does not show as the picture for its ground", theme, x.name)
					}
				}
			}
		}
	}
}

// isLogo reports whether pic has the shape of a picture of x, whatever its colours.
func isLogo(x logo, pic *image.NRGBA) bool {
	for _, data := range [][]byte{x.pic.Mono, x.pic.OnLight, x.pic.OnDark} {
		if len(data) == 0 {
			continue
		}
		ref, _ := loadPicture(data)
		if ref.Bounds() != pic.Bounds() {
			continue
		}
		same := true
		for i := 3; i < len(ref.Pix); i += 4 {
			same = same && ref.Pix[i] == pic.Pix[i]
		}
		if same {
			return true
		}
	}
	return false
}

// Whatever stands over the screen hides the images below it, also the covered part of a tile.
func TestNothingOverTheScreenIsCoveredByAnImage(t *testing.T) {
	for name, open := range map[string]func(m *model){
		"dialog":   (*model).openQuestion,
		"help":     (*model).openHelp,
		"overview": func(m *model) { m.openActionOverview(false) },
		"menu":     func(m *model) { m.setNavigation(uiprefs.NavigationPathLine); m.run(actMenu, "") },
	} {
		for _, section := range []tui.NavSectionID{"motifs", sectionLogos} {
			m := imageModel(t, tea.ImageProtocolKitty)
			showIcons(m, section)
			bare := len(m.shown)
			open(m)
			m.refresh()
			if hasPlaceholder(m.view) {
				t.Errorf("%s: a placeholder is left", name)
			}
			if len(m.shown) == bare && section == sectionLogos {
				t.Errorf("%s: it hides no image", name)
			}
			lines := strings.Split(ansi.Strip(m.view), "\n")
			for _, im := range m.shown {
				x0, y0, x1, y1 := im.X, im.Y, im.X+im.Width, im.Y+im.Height
				if im.Clip != nil {
					x0, y0, x1, y1 = im.Clip.Min.X, im.Clip.Min.Y, im.Clip.Max.X, im.Clip.Max.Y
				}
				for y := y0; y < y1; y++ {
					if under := ansi.Cut(lines[y], x0, x1); strings.TrimSpace(under) != "" {
						t.Errorf("%s: an image covers %q at %d,%d", name, under, x0, y)
					}
					// The frame of the part opens and closes left of the image equally often.
					left := ansi.Cut(lines[y], 0, x0)
					if strings.Count(left, "║")%2 != 0 {
						t.Errorf("%s: an image stands inside at %d,%d:\n%s", name, x0, y, strings.Join(lines, "\n"))
					}
				}
			}
		}
	}
}

func TestLogosScrollWhereTheyDoNotFit(t *testing.T) {
	m := imageModel(t, tea.ImageProtocolKitty)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	showIcons(m, sectionLogos)
	m.zone = tui.ZoneRows
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	if plain := ansi.Strip(m.view); !strings.Contains(plain, "SeaTable") || strings.Contains(plain, "Telegram") {
		t.Errorf("the last logos are not in sight:\n%s", plain)
	}
	if hasPlaceholder(m.view) {
		t.Error("a placeholder is left")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyHome})
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.zone != tui.ZoneSections {
		t.Errorf("up from the top leads to %s", m.zone)
	}
}

// iconsByTopic reads the list page by page into the names of the icons under each topic title.
func iconsByTopic(m *model) map[string][]string {
	got := map[string][]string{}
	topic := ""
	seen := map[string]bool{}
	eachIconPage(m, func(plain []string) {
		for _, line := range plain {
			if name, ok := iconRow(line); ok {
				if !seen[name] {
					seen[name] = true
					got[topic] = append(got[topic], name)
				}
			} else if _, title, ok := strings.Cut(strings.TrimSpace(line), "▾ "); ok {
				topic = title
			}
		}
	})
	return got
}

func TestEveryIconStandsUnderItsTopic(t *testing.T) {
	for _, language := range []string{"english", "deutsch"} {
		m := symbolModel(t)
		m.setLanguage(language)
		showIcons(m, sectionMotifs)
		got := iconsByTopic(m)
		for _, g := range icons.Groups() {
			var want []string
			for _, x := range g.Icons {
				want = append(want, string(x.Name))
			}
			if title := m.text.Lookup(iconGroupTexts[g.Name]); !slices.Equal(got[title], want) {
				t.Errorf("%s: under %q are %v, want %v", language, title, got[title], want)
			}
		}
	}
}

func TestSearchFindsIconsByNameAndByTopic(t *testing.T) {
	m := symbolModel(t)
	showIcons(m, sectionMotifs)
	search := func(query string) map[string][]string {
		m.zone = tui.ZoneRows
		m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
		for _, r := range query {
			m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
		return iconsByTopic(m)
	}
	if got := search("vault"); !reflect.DeepEqual(got, map[string][]string{"Security": {"vault"}}) {
		t.Errorf("by name: %v", got)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	got := search("business")
	if want := len(icons.Groups()[9].Icons); len(got) != 1 || len(got["Business and places"]) != want {
		t.Errorf("by topic: %v, want the %d icons of one topic", got, want)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := search("zzz"); len(got) != 0 || !strings.Contains(ansi.Strip(m.view), `No entry matches "zzz"`) {
		t.Errorf("without a hit: %v\n%s", got, ansi.Strip(m.view))
	}
}

// Every icon stands with its symbol and its Nerd Font glyph behind its name, and the names stand in one column.
func TestEveryIconShowsItsFormsSideBySide(t *testing.T) {
	m := symbolModel(t)
	showIcons(m, sectionMotifs)
	column, seen := -1, map[string]bool{}
	eachIconPage(m, func(plain []string) {
		for _, line := range plain {
			name, ok := iconRow(line)
			if !ok {
				continue
			}
			x := icons.General()[slices.IndexFunc(icons.General(), func(x tui.Icon) bool { return string(x.Name) == name })]
			seen[name] = true
			before, after, _ := strings.Cut(line, name)
			if column < 0 {
				column = ansi.StringWidth(before)
			}
			if at := ansi.StringWidth(before); at != column {
				t.Errorf("%s stands in column %d, want %d", name, at, column)
			}
			if !strings.Contains(before, x.Symbol) || !strings.Contains(after, x.Symbol) || !strings.Contains(after, x.NerdFont) {
				t.Errorf("%s lacks a form: %q", name, line)
			}
		}
	})
	if len(seen) != len(icons.General()) {
		t.Errorf("%d icons shown, want %d", len(seen), len(icons.General()))
	}
}
