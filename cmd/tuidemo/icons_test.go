package main

import (
	"fmt"
	"image/color"
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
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
	for i, x := range logos {
		marks := []string{string(rune(logoMark + i)), tileLines(i)[tileRows-1][:4]}
		if x.nerd != "" {
			marks = append(marks, x.nerd)
		}
		for _, glyph := range marks {
			if err := tui.CheckIcon(glyph); err != nil {
				t.Errorf("%s: %v", x.brand, err)
			}
		}
		if (x.mono == "") == (x.color == "") || (x.color == "") != (x.colorDark == "") {
			t.Errorf("%s has not exactly one kind of picture", x.brand)
		}
		for _, file := range []string{x.mono, x.color, x.colorDark} {
			if file == "" {
				continue
			}
			for _, size := range []int{64, 128} {
				pic, err := loadPicture(fmt.Sprintf("%s-%d.png", file, size))
				if err != nil {
					t.Errorf("%s: %v", x.brand, err)
				} else if pic.Bounds().Dx() != size || pic.Bounds().Dy() != size {
					t.Errorf("%s: the picture is %v, want %d", file, pic.Bounds(), size)
				}
			}
		}
	}
	_ = fs.WalkDir(logoFiles, ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && path.Ext(name) != ".png" {
			t.Errorf("%s is embedded", name)
		}
		return err
	})
}

// Every name the workbench uses is an icon of the kit, and every icon of the kit has its label in the list.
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
	if len(iconLabels) != len(icons.General()) {
		t.Errorf("%d labels for %d icons", len(iconLabels), len(icons.General()))
	}
	for _, x := range icons.General() {
		if iconLabels[x.Name] == "" {
			t.Errorf("%s has no label", x.Name)
		}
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
	rows := 0
	for y, line := range lines {
		if slices.ContainsFunc(icons.General(), func(x tui.Icon) bool {
			return strings.Contains(line, " "+m.text.Lookup(iconLabels[x.Name])+" ") && strings.HasSuffix(strings.TrimSpace(line), " "+string(x.Name))
		}) {
			rows++
			if at(2, y) == nil {
				t.Errorf("no image in the row %q", line)
			}
		}
	}
	if rows != len(icons.General()) {
		t.Fatalf("%d rows of the list:\n%s", rows, strings.Join(lines, "\n"))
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

// The command line names each area with its icon, in full strength over the dimmed screen.
func TestCommandLineShowsTheIconsOfTheAreas(t *testing.T) {
	m := symbolModel(t)
	m.openCommandLine()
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

// The logos have the colours of their brand; Make is black or white and Infomaniak takes the colour of the text.
func TestLogosShowInTheirOwnColours(t *testing.T) {
	white, black := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}, color.NRGBA{A: 0xff}
	for theme, want := range map[string]struct {
		github string
		make   color.NRGBA
	}{"demo-dark": {"dashboard-icons/github-light", white}, "demo-light": {"dashboard-icons/github", black}} {
		m := imageModel(t, tea.ImageProtocolKitty)
		m.setTheme(theme)
		showIcons(m, sectionLogos)
		small, large, keys := 0, 0, map[string]pictureKey{}
		for _, im := range m.shown {
			for key, pic := range m.pictures {
				if pic != im.Image {
					continue
				}
				keys[key.file] = key
				if im.Height == tileRows {
					large++
				} else {
					small++
				}
			}
		}
		if small != 9 || large != 9 {
			t.Errorf("%s: %d small and %d large logos:\n%s", theme, small, large, ansi.Strip(m.view))
		}
		for _, size := range []string{"-64.png", "-128.png"} {
			if _, ok := keys[want.github+size]; !ok {
				t.Errorf("%s: GitHub does not show as %s", theme, want.github+size)
			}
			if got := keys["simple-icons/make"+size].tint; got != want.make {
				t.Errorf("%s: Make has the colour %v, want %v", theme, got, want.make)
			}
			if got := keys["simple-icons/infomaniak"+size].tint; got.A == 0 {
				t.Errorf("%s: Infomaniak has no colour", theme)
			}
		}
	}
}

// Whatever stands over the screen hides the images below it, also the covered part of a tile.
func TestNothingOverTheScreenIsCoveredByAnImage(t *testing.T) {
	for name, open := range map[string]func(m *model){
		"dialog":       (*model).openQuestion,
		"help":         (*model).openHelp,
		"command line": (*model).openCommandLine,
		"menu":         func(m *model) { m.setNavigation(uiprefs.NavigationPathLine); m.run(actMenu, "") },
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
	if plain := ansi.Strip(m.view); !strings.Contains(plain, "Google Analytics") || strings.Contains(plain, "Telegram") {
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
