package main

import (
	"bytes"
	"embed"
	"image"
	"image/color"
	"image/png"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// The pictures are made from the originals in icons/svg; their sources are in THIRD_PARTY_NOTICES.md.
//
//go:embed icons/png
var logoFiles embed.FS

// logo is the sign of a service. mono and color are pictures below icons/png without size and extension; a logo
// has one of them. mono holds only an opacity and takes the colour of the text, or black or white where the brand
// allows no other. colorDark replaces color on a dark background. No symbol stands for a brand.
type logo struct {
	brand            string
	nerd             string
	mono             string
	blackOrWhite     bool
	color, colorDark string
}

var logos = func() []logo {
	colored := func(brand, nerd, light, dark string) logo {
		return logo{brand: brand, nerd: nerd, color: "dashboard-icons/" + light, colorDark: "dashboard-icons/" + dark}
	}
	return []logo{
		colored("GitHub", "", "github", "github-light"),
		colored("Telegram", "", "telegram", "telegram"),
		colored("Todoist", "", "todoist", "todoist"),
		colored("n8n", "", "n8n", "n8n"),
		colored("BookStack", "", "bookstack", "bookstack"),
		colored("Matomo", "", "matomo", "matomo"),
		{brand: "Infomaniak", mono: "simple-icons/infomaniak"},
		{brand: "Make", mono: "simple-icons/make", blackOrWhite: true},
		colored("Google Analytics", "\U000f07cc", "google-analytics", "google-analytics"),
	}
}()

// The place of a logo is found in the drawn screen, as tui.Icons does it for the icons: the text holds an
// unassigned code point two cells wide, so whatever is drawn over it also hides the logo. A small logo is one and
// a tile is one per two cells, so each names the part of the tile it stands for.
const (
	logoMark = 0x3FF00
	tileMark = 0x3F000

	tileCols, tileRows = 8, 4
	tileParts          = tileCols / 2 * tileRows
)

// logoIcon is what stands before the name of logo i: its picture, its glyph of a Nerd Font or nothing.
func (m *model) logoIcon(i int) string {
	switch {
	case m.iconForm() == textStageImage:
		return string(rune(logoMark + i))
	case m.iconForm() == textStageNerdFont:
		return logos[i].nerd
	}
	return ""
}

// tileLines are the lines of the large picture of logo i.
func tileLines(i int) []string {
	lines := make([]string, tileRows)
	for part := range tileParts {
		lines[part/(tileCols/2)] += string(rune(tileMark + i*tileParts + part))
	}
	return lines
}

// placeholder is what a code point of the text stands for; part is the piece of a tile.
type placeholder struct {
	logo int
	tile bool
	part int
}

func placeholderOf(r rune) (placeholder, bool) {
	n := rune(len(logos))
	switch {
	case r >= logoMark && r < logoMark+n:
		return placeholder{logo: int(r - logoMark)}, true
	case r >= tileMark && r < tileMark+n*tileParts:
		at := int(r - tileMark)
		return placeholder{logo: at / tileParts, tile: true, part: at % tileParts}, true
	}
	return placeholder{}, false
}

// placeLogos takes the placeholders out of the drawn screen and returns the pictures for their cells. covered says
// that a part stands over the screen, whose background is dimmed.
func (m *model) placeLogos(view string, covered bool) (string, []tea.Image) {
	if !strings.ContainsFunc(view, func(r rune) bool { _, ok := placeholderOf(r); return ok }) {
		return view, nil
	}
	screen := uv.NewScreenBuffer(m.width, m.height)
	uv.NewStyledString(view).Draw(screen, screen.Bounds())
	var shown []tea.Image
	for y := range m.height {
		for x := range m.width {
			cell := screen.CellAt(x, y)
			if cell == nil {
				continue
			}
			r, _ := utf8.DecodeRuneInString(cell.Content)
			k, ok := placeholderOf(r)
			if !ok {
				continue
			}
			pic := m.picture(k, m.cellColor(cell.Style), covered)
			if pic == nil {
				continue
			}
			im := tea.Image{Image: pic, X: x, Y: y, Width: 2, Height: 1}
			if k.tile {
				im.X, im.Y, im.Width, im.Height = x-k.part%(tileCols/2)*2, y-k.part/(tileCols/2), tileCols, tileRows
				clip := image.Rect(x, y, x+2, y+1)
				im.Clip = &clip
			}
			shown = append(shown, im)
		}
	}
	var out strings.Builder
	for _, r := range view {
		if _, ok := placeholderOf(r); ok {
			out.WriteString("  ")
		} else {
			out.WriteRune(r)
		}
	}
	return out.String(), wholeTiles(shown)
}

// wholeTiles draws a tile with all its parts in sight as one picture.
func wholeTiles(shown []tea.Image) []tea.Image {
	type place struct {
		pic  image.Image
		x, y int
	}
	parts := map[place]int{}
	for _, im := range shown {
		if im.Clip != nil {
			parts[place{im.Image, im.X, im.Y}]++
		}
	}
	var out []tea.Image
	for _, im := range shown {
		at := place{im.Image, im.X, im.Y}
		if im.Clip != nil && parts[at] >= tileParts {
			if parts[at] > tileParts {
				continue
			}
			parts[at]++ // the first part stands for all
			im.Clip = nil
		}
		out = append(out, im)
	}
	return out
}

// cellColor is the colour the text of a cell is drawn in.
func (m *model) cellColor(s uv.Style) color.NRGBA {
	dark := color.NRGBA{A: 0xff}
	light := color.NRGBA{R: 0xe6, G: 0xe6, B: 0xe6, A: 0xff}
	resolve := func(c color.Color, reported tui.Color, fallback color.NRGBA) color.NRGBA {
		if c == nil && reported != "" {
			c = lipgloss.Color(string(reported))
		}
		if c == nil {
			return fallback
		}
		n := color.NRGBAModel.Convert(c).(color.NRGBA)
		n.A = 0xff
		return n
	}
	fg, bg := resolve(s.Fg, m.fg, light), resolve(s.Bg, m.bg, dark)
	if s.Attrs&uv.AttrReverse != 0 {
		fg, bg = bg, fg
	}
	if s.Attrs&uv.AttrFaint != 0 {
		half := func(a, b uint8) uint8 { return uint8((int(a) + int(b)) / 2) }
		fg = color.NRGBA{R: half(fg.R, bg.R), G: half(fg.G, bg.G), B: half(fg.B, bg.B), A: 0xff}
	}
	return fg
}

// pictureKey names a finished picture: the file and the colour it is drawn in, or how far it is dimmed.
type pictureKey struct {
	file  string
	tint  color.NRGBA
	faded bool
}

// picture is the picture of k for text in the colour fg. The same picture is the same value every time, so
// Bubble Tea sends it to the terminal once. It is nil for a file that is missing, which a test rules out.
func (m *model) picture(k placeholder, fg color.NRGBA, covered bool) image.Image {
	x := logos[k.logo]
	onDark := 299*int(fg.R)+587*int(fg.G)+114*int(fg.B) > 127*1000 // light text stands on a dark background
	key := pictureKey{file: x.mono, tint: fg}
	switch {
	case x.color != "":
		key = pictureKey{file: x.color, faded: covered}
		if onDark {
			key.file = x.colorDark
		}
	case x.blackOrWhite:
		key.tint, key.faded = color.NRGBA{A: 0xff}, covered
		if onDark {
			key.tint = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
		}
	}
	if k.tile {
		key.file += "-128.png"
	} else {
		key.file += "-64.png"
	}
	if pic, ok := m.pictures[key]; ok {
		return pic
	}
	pic, err := loadPicture(key.file)
	if err != nil {
		return nil
	}
	for i := 0; i < len(pic.Pix); i += 4 {
		if x.color == "" {
			pic.Pix[i], pic.Pix[i+1], pic.Pix[i+2] = key.tint.R, key.tint.G, key.tint.B
		}
		if key.faded {
			pic.Pix[i+3] = uint8(int(pic.Pix[i+3]) * 2 / 5)
		}
	}
	if m.pictures == nil {
		m.pictures = map[pictureKey]image.Image{}
	}
	m.pictures[key] = pic
	return pic
}

// loadPicture reads a picture below icons/png into a copy of its own.
func loadPicture(file string) (*image.NRGBA, error) {
	data, err := logoFiles.ReadFile("icons/png/" + file)
	if err != nil {
		return nil, err
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			out.Set(x, y, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return out, nil
}
