package main

import (
	"errors"
	"fmt"
	"image/color"
	"io/fs"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// onlyAsksForImages reports whether cmd is nothing but the question how the terminal draws images.
func onlyAsksForImages(cmd tea.Cmd) bool {
	return cmd != nil && reflect.ValueOf(cmd).Pointer() == reflect.ValueOf(tea.RequestImageSupport).Pointer()
}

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

func hasPlaceholder(view string) bool {
	return strings.ContainsFunc(view, func(r rune) bool { _, ok := placeholderOf(r); return ok })
}

func TestEveryMotifHasItsPicturesGlyphsAndOriginals(t *testing.T) {
	for i, x := range motifs {
		marks := []string{string(rune(glyphMark + i)), string(rune(iconMark + i)), tileLines(i)[tileRows-1][:4]}
		if x.brand == "" || x.nerd != "" {
			marks = append(marks, x.nerd)
		}
		for _, glyph := range marks {
			if err := tui.CheckIcon(glyph); err != nil {
				t.Errorf("%s: %v", x.id, err)
			}
		}
		if (x.mono == "") == (x.color == "") || (x.color == "") != (x.colorDark == "") {
			t.Errorf("%s has not exactly one kind of picture", x.id)
		}
		for _, file := range []string{x.mono, x.color, x.colorDark} {
			if file == "" {
				continue
			}
			sizes := []int{64}
			if x.brand != "" {
				sizes = append(sizes, 128)
			}
			for _, size := range sizes {
				pic, err := loadPicture(fmt.Sprintf("%s-%d.png", file, size))
				if err != nil {
					t.Errorf("%s: %v", x.id, err)
				} else if pic.Bounds().Dx() != size || pic.Bounds().Dy() != size {
					t.Errorf("%s: the picture is %v, want %d", file, pic.Bounds(), size)
				}
			}
		}
	}
	for _, g := range groups() {
		if motifIndex(string(g.area.ID)) < 0 {
			t.Errorf("the area %s has no icon", g.area.ID)
		}
	}
	_ = fs.WalkDir(iconFiles, ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && path.Ext(name) != ".png" {
			t.Errorf("%s is embedded", name)
		}
		return err
	})
}

// The stage follows from the protocol, the feature of tmux, the switch, the icon set and the character set.
func TestIconStageForEveryCombination(t *testing.T) {
	sets := map[string]iconStage{uiprefs.IconsUnicode: stageSymbol, uiprefs.IconsNerdFont: stageNerdFont, uiprefs.IconsNone: stageNone}
	protocols := []tea.ImageProtocol{tea.ImageProtocolAuto, tea.ImageProtocolHalfBlocks, tea.ImageProtocolKitty,
		tea.ImageProtocolSixel, tea.ImageProtocolITerm2}
	// Outside tmux, tmux with and without the feature, and a tmux that does not answer.
	answers := map[string]func() (string, error){"outside": nil,
		"sixel":  func() (string, error) { return "256,RGB,sixel,title\n", nil },
		"plain":  func() (string, error) { return "256,RGB,nosixel,title\n", nil },
		"failed": func() (string, error) { return "sixel", errors.New("no server") }}
	for icons, fallback := range sets {
		for _, protocol := range protocols {
			for mux, features := range answers {
				for _, on := range []bool{true, false} {
					for _, charset := range []tui.CharsetMode{tui.CharsetUnicode, tui.CharsetASCII} {
						m := testModel(t, icons)
						m.charset, m.profile, m.img.on, m.img.features = charset, tui.ProfileTrueColor, on, features
						if cmd := m.takeImageSupport(tea.ImageSupportMsg{Protocol: protocol}); cmd != nil {
							if m.stage() == stageImage {
								t.Errorf("%v in tmux: images before tmux answered", protocol)
							}
							m.Update(cmd())
						}
						real := protocol == tea.ImageProtocolKitty || protocol == tea.ImageProtocolITerm2 ||
							protocol == tea.ImageProtocolSixel && (mux == "outside" || mux == "sixel")
						want := fallback
						switch {
						case charset == tui.CharsetASCII:
							want = stageNone
						case on && real:
							want = stageImage
						}
						name := fmt.Sprintf("%v, tmux %s, images %v, icons %s, charset %v", protocol, mux, on, icons, charset)
						if got := m.stage(); got != want {
							t.Errorf("%s: stage %d, want %d", name, got, want)
						}
					}
				}
			}
		}
	}
}

func TestResizeAsksTmuxAgainAndDropsALateAnswer(t *testing.T) {
	m := testModel(t, uiprefs.IconsUnicode)
	m.img.features = func() (string, error) { return "sixel", nil }
	late := m.takeImageSupport(tea.ImageSupportMsg{Protocol: tea.ImageProtocolSixel})
	m.Update(late())
	if m.stage() != stageImage {
		t.Fatal("tmux names the feature, but no image shows")
	}
	m.Update(tea.WindowSizeMsg{Width: 90, Height: 30})
	m.Update(late())
	if m.stage() != stageSymbol {
		t.Fatal("the answer from before the resize still counts")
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
		if i := strings.Index(line, "tabler"); i > 0 {
			rows++
			if at(2, y) == nil {
				t.Errorf("no image in the row %q", line)
			}
		}
	}
	if rows < 5 {
		t.Fatalf("%d rows of the list:\n%s", rows, strings.Join(lines, "\n"))
	}
	seen := map[color.NRGBA]bool{}
	for key := range m.img.made {
		seen[key.tint] = true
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

// images are the pictures in sight, by their value.
func (m *model) images() []any {
	var out []any
	for _, im := range m.img.shown {
		out = append(out, im.Image)
	}
	return out
}

func TestSwitchingImagesActsAtOnceAndNamesTheStage(t *testing.T) {
	m := imageModel(t, tea.ImageProtocolSixel)
	press := func() { m.Update(tea.KeyPressMsg{Code: 's', Text: "S", Mod: tea.ModShift}) }
	header := func() string { return strings.Split(ansi.Strip(m.view), "\n")[0] }
	if !strings.Contains(header(), "on (image)") || len(m.img.shown) == 0 {
		t.Fatalf("the program does not start with images: %q", header())
	}
	press()
	if !strings.Contains(header(), "off (symbol)") || len(m.img.shown) != 0 || !strings.Contains(m.view, "⌂") {
		t.Fatalf("the switch left the images: %q", header())
	}
	m.run(actIcons, "")
	m.refresh()
	if !strings.Contains(header(), "off (nerd font)") || !strings.Contains(m.view, "\uf015") {
		t.Fatalf("the nerd font does not show: %q", header())
	}
	press()
	if !strings.Contains(header(), "on (image)") {
		t.Fatalf("the images did not come back: %q", header())
	}
	if !clickable(m, actImages) {
		t.Error("no click target switches the images")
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
		for _, im := range m.img.shown {
			for key, pic := range m.img.made {
				if pic != im.Image || strings.HasPrefix(key.file, "tabler/") {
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
		"menu":         func(m *model) { m.setNavigation(uiprefs.NavigationPathLine); m.pathnav.OpenOverview(m.frameSpec()) },
	} {
		for _, section := range []tui.NavSectionID{"motifs", sectionLogos} {
			m := imageModel(t, tea.ImageProtocolKitty)
			showIcons(m, section)
			bare := len(m.img.shown)
			open(m)
			m.refresh()
			if hasPlaceholder(m.view) {
				t.Errorf("%s: a placeholder is left", name)
			}
			if len(m.img.shown) == bare && section == sectionLogos {
				t.Errorf("%s: it hides no image", name)
			}
			lines := strings.Split(ansi.Strip(m.view), "\n")
			for _, im := range m.img.shown {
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
