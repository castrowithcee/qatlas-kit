package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-kit/tui"
	logopkg "github.com/castrowithcee/qatlas-kit/tui/logos"
)

// logo is the sign of a service: the name it has in the kit and the name it carries in the demo. The kit shows the
// small logo in the line; the demo draws the large one itself, from the picture of the kit.
type logo struct {
	name  tui.IconName
	brand string
	pic   tui.Picture
	nerd  string
}

var logos = func() []logo {
	brands := map[tui.IconName]string{logopkg.GitHub: "GitHub", logopkg.Telegram: "Telegram", logopkg.Todoist: "Todoist",
		logopkg.N8n: "n8n", logopkg.BookStack: "BookStack", logopkg.Matomo: "Matomo", logopkg.Infomaniak: "Infomaniak",
		logopkg.Make: "Make", logopkg.Lexware: "Lexware", logopkg.SeaTable: "SeaTable"}
	var out []logo
	for _, icon := range logopkg.All() {
		out = append(out, logo{name: icon.Name, brand: brands[icon.Name], pic: icon.Picture, nerd: icon.NerdFont})
	}
	return out
}()

// The place of a tile is found in the drawn screen, as tui.Icons does it for the icons: the text holds an
// unassigned code point two cells wide for each two cells, so whatever is drawn over it also hides the tile, and
// each names the part of the tile it stands for.
const (
	tileMark = 0x3F000

	tileCols, tileRows = 8, 4
	tileParts          = tileCols / 2 * tileRows
)

// tileLines are the lines of the large picture of logo i.
func tileLines(i int) []string {
	lines := make([]string, tileRows)
	for part := range tileParts {
		lines[part/(tileCols/2)] += string(rune(tileMark + i*tileParts + part))
	}
	return lines
}

// placeholder is what a code point of the text stands for: the piece part of the tile of a logo.
type placeholder struct {
	logo, part int
}

func placeholderOf(r rune) (placeholder, bool) {
	if r >= tileMark && r < tileMark+rune(len(logos)*tileParts) {
		at := int(r - tileMark)
		return placeholder{logo: at / tileParts, part: at % tileParts}, true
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
			clip := image.Rect(x, y, x+2, y+1)
			shown = append(shown, tea.Image{Image: pic, X: x - k.part%(tileCols/2)*2, Y: y - k.part/(tileCols/2),
				Width: tileCols, Height: tileRows, Clip: &clip})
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

// pictureKey names a finished picture: the logo, the colour it is drawn in if it takes that of the text, whether it
// stands on a dark ground and how far it is dimmed.
type pictureKey struct {
	name          tui.IconName
	tint          color.NRGBA
	onDark, faded bool
}

// picture is the picture of the tile k for text in the colour fg. The same picture is the same value every time, so
// Bubble Tea sends it to the terminal once. It is nil for a picture that does not decode, which a test rules out.
func (m *model) picture(k placeholder, fg color.NRGBA, covered bool) image.Image {
	x := logos[k.logo]
	onDark := 299*int(fg.R)+587*int(fg.G)+114*int(fg.B) > 127*1000 // light text stands on a dark background
	key, data := pictureKey{name: x.name, onDark: onDark, faded: covered}, x.pic.OnLight
	switch {
	case x.pic.Mono != nil:
		key.tint, key.onDark, key.faded, data = fg, false, false, x.pic.Mono
	case onDark:
		data = x.pic.OnDark
	}
	if pic, ok := m.pictures[key]; ok {
		return pic
	}
	pic, err := loadPicture(data)
	if err != nil {
		return nil
	}
	for i := 0; i < len(pic.Pix); i += 4 {
		if x.pic.Mono != nil {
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

// loadPicture decodes a picture of the kit into a copy of its own.
func loadPicture(data []byte) (*image.NRGBA, error) {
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
