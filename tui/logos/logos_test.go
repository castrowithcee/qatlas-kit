package logos

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
)

var names = []tui.IconName{BookStack, GitHub, Infomaniak, Lexware, Make, Matomo, N8n, SeaTable, Telegram, Todoist}

// glyphs are the logos for which Nerd Fonts 3 has a glyph: nf-fa-github and nf-fa-telegram.
var glyphs = map[tui.IconName]string{GitHub: "", Telegram: ""}

// Every logo has its name and a picture of 128 pixels, no logo has a symbol, and no file lies unused.
func TestEveryLogoHasItsPicture(t *testing.T) {
	set, err := tui.NewIcons(tui.IconsSpec{Icons: All(), Environ: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	if err := set.Check(names...); err != nil {
		t.Error(err)
	}
	all := All()
	if len(all) != len(names) {
		t.Errorf("%d logos for %d names", len(all), len(names))
	}
	used := map[string]bool{}
	for _, icon := range all {
		if icon.Symbol+icon.Boxes+icon.Filled != "" || icon.NerdFont != glyphs[icon.Name] {
			t.Errorf("%s has the symbols %q %q %q and the glyph %q", icon.Name, icon.Symbol, icon.Boxes, icon.Filled, icon.NerdFont)
		}
		p := icon.Picture
		for _, pic := range [][]byte{p.Mono, p.OnLight, p.OnDark} {
			if len(pic) == 0 {
				continue
			}
			cfg, err := png.DecodeConfig(bytes.NewReader(pic))
			if err != nil || cfg.Width != 128 || cfg.Height != 128 {
				t.Errorf("%s: a picture of %dx%d pixels, %v, want 128x128", icon.Name, cfg.Width, cfg.Height, err)
			}
		}
		if (len(p.Mono) == 0) == (len(p.OnLight) == 0) {
			t.Errorf("%s has not exactly one kind of picture", icon.Name)
		}
	}
	files, err := fs.Glob(files, "png/*")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if path.Ext(f) != ".png" {
			t.Errorf("%s is built in", f)
		}
		used[f] = false
	}
	for _, f := range []string{"bookstack", "github", "github-light", "infomaniak", "lexware", "make-black", "make-white", "matomo",
		"n8n", "seatable", "telegram", "todoist"} {
		if _, ok := used["png/"+f+".png"]; !ok {
			t.Errorf("%s is missing", f)
		}
		delete(used, "png/"+f+".png")
	}
	if len(used) > 0 {
		t.Errorf("files that no logo uses: %v", used)
	}
}

// pixels decodes a picture of the set.
func pixels(t *testing.T, name tui.IconName, pick func(tui.Picture) []byte) *image.NRGBA {
	t.Helper()
	for _, icon := range All() {
		if icon.Name == name {
			img, err := png.Decode(bytes.NewReader(pick(icon.Picture)))
			if err != nil {
				t.Fatal(err)
			}
			out := image.NewNRGBA(img.Bounds())
			for y := range img.Bounds().Dy() {
				for x := range img.Bounds().Dx() {
					out.Set(x, y, img.At(x, y))
				}
			}
			return out
		}
	}
	t.Fatalf("no logo %s", name)
	return nil
}

// show draws the logo with the theme and returns what stands for it and the pictures.
func show(t *testing.T, theme tui.Theme, choice tui.IconChoice, name tui.IconName, protocol tea.ImageProtocol) (string, []tea.Image) {
	t.Helper()
	themes, err := tui.NewThemeSet([]tui.Theme{theme})
	if err != nil {
		t.Fatal(err)
	}
	set, err := tui.NewIcons(tui.IconsSpec{Icons: icons.General(), Own: All(), Environ: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	if err := set.Choose(choice); err != nil {
		t.Fatal(err)
	}
	set.Update(tea.ImageSupportMsg{Protocol: protocol})
	st, _ := themes.Resolve(theme.Name, tui.ProfileTrueColor, tui.CharsetUnicode, nil)
	st = st.WithIcons(set)
	out, images := set.Place(st, st.Paint(st.Icon(name)+" name", 8, 1), 8, 1)
	return ansi.Strip(out), images
}

func TestLogosShowAsPicturesInTheirColours(t *testing.T) {
	black, white := color.NRGBA{A: 0xff}, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	for _, theme := range []tui.Theme{tui.DarkTheme("sample dark"), tui.LightTheme("sample light")} {
		dark := theme.Name == "sample dark"
		for _, name := range names {
			out, images := show(t, theme, tui.IconChoice{}, name, tea.ImageProtocolKitty)
			if len(images) != 1 || strings.TrimRight(out, " ") != "   name" || images[0].Width != 2 || images[0].Height != 1 {
				t.Errorf("%s on %s shows %q and %d pictures", name, theme.Name, out, len(images))
				continue
			}
			got := images[0].Image.(*image.NRGBA)
			var want *image.NRGBA
			switch name {
			case GitHub:
				want = pixels(t, name, func(p tui.Picture) []byte { return map[bool][]byte{true: p.OnDark, false: p.OnLight}[dark] })
			case Make:
				want = pixels(t, name, func(p tui.Picture) []byte { return map[bool][]byte{true: p.OnDark, false: p.OnLight}[dark] })
				c := black
				if dark {
					c = white
				}
				if at := want.NRGBAAt(want.Bounds().Dx()/2, want.Bounds().Dy()/2); at.A != 0 && (at.R != c.R || at.G != c.G || at.B != c.B) {
					t.Errorf("Make on %s is not black on light and white on dark: %v", theme.Name, at)
				}
			case Infomaniak: // one colour, that of the text
				want = pixels(t, name, func(p tui.Picture) []byte { return p.Mono })
				var fg color.NRGBA
				for i := 0; i < len(got.Pix); i += 4 {
					if got.Pix[i+3] != 0 {
						fg = color.NRGBA{R: got.Pix[i], G: got.Pix[i+1], B: got.Pix[i+2], A: 0xff}
						break
					}
				}
				for i := 0; i < len(want.Pix); i += 4 {
					want.Pix[i], want.Pix[i+1], want.Pix[i+2] = fg.R, fg.G, fg.B
				}
				if fg.A == 0 {
					t.Errorf("Infomaniak has no pixel")
				}
			default: // the same colours on both
				want = pixels(t, name, func(p tui.Picture) []byte { return p.OnLight })
			}
			if !bytes.Equal(got.Pix, want.Pix) {
				t.Errorf("%s on %s does not show its own picture", name, theme.Name)
			}
		}
	}
}

// Without pictures a logo is nothing but the name, with a Nerd Font its glyph where the font has one.
func TestLogosWithoutPicturesAreNameOrGlyph(t *testing.T) {
	theme := tui.DarkTheme("sample dark")
	for _, name := range names {
		for _, choice := range []tui.IconChoice{{}, {Form: tui.IconNerdFont}, {Form: tui.IconNerdFont, NoPictures: true}, {Form: tui.IconNone}} {
			for _, protocol := range []tea.ImageProtocol{tea.ImageProtocolAuto, tea.ImageProtocolKitty} {
				if protocol == tea.ImageProtocolKitty && !choice.NoPictures && choice.Form != tui.IconNone {
					continue // pictures
				}
				out, images := show(t, theme, choice, name, protocol)
				want := "name"
				if choice.Form == tui.IconNerdFont {
					if glyph := glyphs[name]; glyph != "" {
						want = glyph + " name"
					}
				}
				if len(images) != 0 || strings.TrimSpace(out) != want ||
					slices.ContainsFunc([]rune(out), func(r rune) bool { return r >= 0x2580 && r <= 0x259F }) {
					t.Errorf("%s with %+v shows %q and %d pictures, want %q", name, choice, out, len(images), want)
				}
			}
		}
	}
}

// The general icons hold no logo, so the logos reach a program only through this package.
func TestGeneralIconsHoldNoLogo(t *testing.T) {
	for _, icon := range icons.General() {
		if slices.Contains(names, icon.Name) {
			t.Errorf("the general icons hold %s", icon.Name)
		}
	}
}

// A changed slice reaches no other caller.
func TestAllReturnsNewValues(t *testing.T) {
	All()[0].Name = "changed"
	if All()[0].Name == "changed" {
		t.Error("the set is shared")
	}
}
