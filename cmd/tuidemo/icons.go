package main

import (
	"bytes"
	"context"
	"embed"
	"image"
	"image/color"
	"image/png"
	"os/exec"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// The pictures are made from the originals in icons/svg; their sources are in THIRD_PARTY_NOTICES.md.
//
//go:embed icons/png
var iconFiles embed.FS

// motif is one icon in every form it can be drawn in. mono and color are pictures below icons/png without
// size and extension; a motif has one of them. mono holds only an opacity and takes the colour of the text, or
// black or white where the brand allows no other. colorDark replaces color on a dark background.
type motif struct {
	id               string
	name             tui.TextID // empty for a logo, whose brand needs no translation
	brand            string
	symbols          [symbolSets]string // none for a logo: nothing but a picture stands for a brand
	nerd             string
	role             tui.PaletteRole // the colour of the symbol and the glyph
	mono             string
	blackOrWhite     bool
	color, colorDark string
}

// symbolSets is the number of symbol sets to compare: thin outlines, signs in one tall box, filled shapes.
const symbolSets = 3

var symbolSetNames = [symbolSets]tui.TextID{textSymbolsOutline, textSymbolsBoxes, textSymbolsSolid}

const iconProduct = "product"

// motifs are the icons of the workbench; the areas name theirs by its ID. Every symbol is one cell wide in
// every terminal and has no emoji form, which a test rules out for the rest.
var motifs = func() []motif {
	general := func(id string, name tui.TextID, role tui.PaletteRole, outline, boxed, solid, nerd, file string) motif {
		return motif{id: id, name: name, role: role, symbols: [symbolSets]string{outline, boxed, solid}, nerd: nerd, mono: "tabler/" + file}
	}
	logo := func(id, brand, nerd, color, colorDark string) motif {
		return motif{id: id, brand: brand, nerd: nerd, role: roleText, color: "dashboard-icons/" + color, colorDark: "dashboard-icons/" + colorDark}
	}
	oneColour := func(id, brand string, blackOrWhite bool) motif {
		return motif{id: id, brand: brand, role: roleText, mono: "simple-icons/" + id, blackOrWhite: blackOrWhite}
	}
	return []motif{
		general("overview", textAreaOverview, tui.RoleAccent, "⌂", "⍓", "☗", "\uf015", "home"),
		general("frame", textAreaFrame, tui.RoleBrand(0), "◫", "⎕", "⬒", "\uf2d0", "app-window"),
		general("settings", textAreaSettings, roleDim, "✲", "⌹", "✱", "\uf013", "settings"),
		general("dialogs", textAreaDialogs, tui.RoleBrand(1), "❏", "⍞", "❝", "\uf27a", "message"),
		general("help", textAreaHelp, tui.RoleAccent, "⍰", "⍰", "?", "\uf059", "help-circle"),
		general("lists", textAreaLists, tui.RoleBrand(6), "≣", "⌸", "≣", "\uf0ca", "list"),
		general("forms", textAreaForms, tui.RoleBrand(3), "✎", "⍁", "✎", "\uf044", "edit"),
		general("pickers", textAreaPickers, tui.RoleBrand(4), "⊡", "⌻", "◪", "\uf46d", "clipboard-list"),
		general("views", textAreaViews, tui.RoleBrand(5), "⌾", "⌼", "◉", "\uf06e", "eye"),
		general(iconProduct, textProduct, tui.RoleAccent, "◊", "⌺", "❖", "\uf121", "diamond"),
		general("folder", textIconFolder, tui.RoleBrand(2), "▱", "⍈", "▰", "\uf07b", "folder"),
		general("file", textIconFile, roleText, "▯", "⌷", "▮", "\uf15b", "file"),
		general("search", textIconSearch, tui.RoleAccent, "⌕", "⌕", "⌕", "\uf002", "search"),
		general("warning", textIconWarning, tui.RoleWarn, "◬", "⍍", "◭", "\uf071", "alert-triangle"),
		general("success", textIconSuccess, tui.RoleOK, "✓", "✓", "✓", "\uf058", "circle-check"),
		logo("github", "GitHub", "\uf09b", "github", "github-light"),
		logo("telegram", "Telegram", "\uf2c6", "telegram", "telegram"),
		logo("todoist", "Todoist", "", "todoist", "todoist"),
		logo("n8n", "n8n", "", "n8n", "n8n"),
		logo("bookstack", "BookStack", "", "bookstack", "bookstack"),
		logo("matomo", "Matomo", "", "matomo", "matomo"),
		oneColour("infomaniak", "Infomaniak", false),
		oneColour("make", "Make", true),
		logo("googleanalytics", "Google Analytics", "\U000f07cc", "google-analytics", "google-analytics"),
	}
}()

func roleText(p tui.Palette) tui.Color { return p.Text }
func roleDim(p tui.Palette) tui.Color  { return p.TextDim }

// glyph is the character of the motif in stage with symbol set set, empty for none.
func (x motif) glyph(stage iconStage, set int) string {
	switch stage {
	case stageNerdFont:
		return x.nerd
	case stageSymbol:
		return x.symbols[set]
	}
	return ""
}

// iconStage is the form the icons are drawn in, from the best to none.
type iconStage uint8

const (
	stageNone iconStage = iota
	stageSymbol
	stageNerdFont
	stageImage
)

// images is what the workbench knows about pictures in this terminal.
type images struct {
	on           bool
	protocol     tea.ImageProtocol // ImageProtocolAuto until the terminal has answered
	cellW, cellH int
	// features asks tmux for the features of the terminal behind it; nil outside tmux. tmux claims Sixel for
	// itself whatever that terminal draws and then writes a text in place of the picture, so Sixel counts
	// there only once sixel is true. gen tells a late answer.
	features func() (string, error)
	sixel    bool
	gen      int

	shown []tea.Image
	made  map[pictureKey]image.Image
}

type tmuxAnswered struct {
	gen   int
	sixel bool
}

// tmuxFeatures asks the tmux the program runs in, named by environ.
func tmuxFeatures(environ []string) func() (string, error) {
	if !slices.ContainsFunc(environ, func(v string) bool { return strings.HasPrefix(v, "TMUX=") && v != "TMUX=" }) {
		return nil
	}
	return func() (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "tmux", "display-message", "-p", "#{client_termfeatures}")
		cmd.Env = environ
		out, err := cmd.Output()
		return string(out), err
	}
}

// askImages asks again how the terminal draws pictures. Another terminal may have attached to tmux, so its
// last answer no longer counts.
func (m *model) askImages() tea.Cmd {
	m.img.sixel = false
	m.img.gen++
	return tea.RequestImageSupport
}

func (m *model) takeImageSupport(msg tea.ImageSupportMsg) tea.Cmd {
	m.img.protocol, m.img.cellW, m.img.cellH = msg.Protocol, msg.CellWidth, msg.CellHeight
	if msg.Protocol != tea.ImageProtocolSixel || m.img.features == nil {
		return nil
	}
	m.img.gen++
	gen, features := m.img.gen, m.img.features
	return func() tea.Msg {
		out, err := features()
		return tmuxAnswered{gen, err == nil && slices.Contains(strings.Split(strings.TrimSpace(out), ","), "sixel")}
	}
}

func (m *model) takeTmux(msg tmuxAnswered) {
	if msg.gen == m.img.gen {
		m.img.sixel = msg.sixel
	}
}

// stage is the form in force: pictures where the terminal draws real ones, else the icon set.
func (m *model) stage() iconStage {
	if m.charset != tui.CharsetUnicode {
		return stageNone
	}
	if m.img.on {
		switch m.img.protocol {
		case tea.ImageProtocolKitty, tea.ImageProtocolITerm2:
			return stageImage
		case tea.ImageProtocolSixel:
			if m.img.features == nil || m.img.sixel {
				return stageImage
			}
		}
	}
	switch m.prefs.Icons {
	case uiprefs.IconsNerdFont:
		return stageNerdFont
	case uiprefs.IconsUnicode:
		return stageSymbol
	}
	return stageNone
}

func (m *model) setImages(on bool) {
	m.img.on = on
	m.changed(textSettingImages, m.imagesValue())
}

func (m *model) imagesValue() string {
	return m.text.Lookup(textImagesValue, m.onOff(m.img.on), m.stageName())
}

// setSymbols switches the symbol set of the whole program.
func (m *model) setSymbols(set int) {
	m.symbols = set
	m.changed(textSettingSymbols, m.text.Lookup(symbolSetNames[set]))
}

func (m *model) stageName() string {
	return m.text.Lookup(map[iconStage]tui.TextID{stageNone: textStageNone, stageSymbol: textStageSymbol,
		stageNerdFont: textStageNerdFont, stageImage: textStageImage}[m.stage()])
}

// The place of an icon is found in the drawn screen: the text holds a placeholder, so whatever is drawn over
// it also hides the icon. The placeholder of a picture is an unassigned code point two cells wide; an icon is
// one and a tile is one per two cells, so each names the part of the tile it stands for. The placeholder of a
// character is a private code point of one cell.
const (
	glyphMark = 0x100000
	iconMark  = 0x3FF00
	tileMark  = 0x3F000

	tileCols, tileRows = 8, 4
	tileParts          = tileCols / 2 * tileRows
)

func motifIndex(id string) int {
	return slices.IndexFunc(motifs, func(x motif) bool { return x.id == id })
}

// icon is the placeholder of the motif id in the stage in force, empty where it has no icon.
func (m *model) icon(id string) string {
	i := motifIndex(id)
	switch stage := m.stage(); {
	case i < 0:
		return ""
	case stage == stageImage:
		return string(rune(iconMark + i))
	case motifs[i].glyph(stage, m.symbols) != "":
		return string(rune(glyphMark + i))
	}
	return ""
}

// tileLines are the lines of the large picture of motif i.
func tileLines(i int) []string {
	lines := make([]string, tileRows)
	for part := range tileParts {
		lines[part/(tileCols/2)] += string(rune(tileMark + i*tileParts + part))
	}
	return lines
}

// placeholder is what a code point of the text stands for; part is the piece of a tile.
type placeholder struct {
	motif       int
	glyph, tile bool
	part        int
}

func placeholderOf(r rune) (placeholder, bool) {
	n := rune(len(motifs))
	switch {
	case r >= glyphMark && r < glyphMark+n:
		return placeholder{motif: int(r - glyphMark), glyph: true}, true
	case r >= iconMark && r < iconMark+n:
		return placeholder{motif: int(r - iconMark)}, true
	case r >= tileMark && r < tileMark+n*tileParts:
		at := int(r - tileMark)
		return placeholder{motif: at / tileParts, tile: true, part: at % tileParts}, true
	}
	return placeholder{}, false
}

// placeIcons takes the placeholders out of the drawn screen: a character takes its place there, and the
// pictures are returned for their cells. covered says that a part stands over the screen, whose background is
// dimmed.
func (m *model) placeIcons(view string, covered bool) (string, []tea.Image) {
	if !strings.ContainsFunc(view, func(r rune) bool { _, ok := placeholderOf(r); return ok }) {
		return view, nil
	}
	screen := uv.NewScreenBuffer(m.width, m.height)
	uv.NewStyledString(view).Draw(screen, screen.Bounds())
	var shown []tea.Image
	glyphs := make([][]string, m.height) // the characters of each line, from the left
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
			if k.glyph {
				glyphs[y] = append(glyphs[y], m.glyph(motifs[k.motif], cell.Style, covered))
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
	y := 0
	for _, r := range view {
		k, ok := placeholderOf(r)
		switch {
		case !ok:
			out.WriteRune(r)
			if r == '\n' {
				y++
			}
		case !k.glyph:
			out.WriteString("  ")
		case y < len(glyphs) && len(glyphs[y]) > 0:
			out.WriteString(glyphs[y][0])
			glyphs[y] = glyphs[y][1:]
		default: // outside the screen
			out.WriteByte(' ')
		}
	}
	return out.String(), wholeTiles(shown)
}

// glyph is the character of x in the colour of its role, followed by the colour of the text around it. On a
// fill, such as the open tab, and in the dimmed background it keeps the colour of the text, which reads there.
func (m *model) glyph(x motif, around uv.Style, covered bool) string {
	glyph := x.glyph(m.stage(), m.symbols)
	same := func(c color.Color, role tui.Color) bool {
		return c != nil && role != "" && color.NRGBAModel.Convert(c) == color.NRGBAModel.Convert(lipgloss.Color(string(role)))
	}
	p := m.styles.Palette()
	role := x.role(p)
	if m.profile.Colorless() || role == "" || around.Attrs&uv.AttrReverse != 0 ||
		around.Bg != nil && !same(around.Bg, p.Base) || covered && same(around.Fg, p.TextDim) {
		return glyph
	}
	fg := func(c color.Color) string { return ansi.NewStyle().ForegroundColor(c).String() }
	return fg(lipgloss.Color(string(role))) + glyph + fg(around.Fg)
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
	x := motifs[k.motif]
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
	if pic, ok := m.img.made[key]; ok {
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
	if m.img.made == nil {
		m.img.made = map[pictureKey]image.Image{}
	}
	m.img.made[key] = pic
	return pic
}

// loadPicture reads a picture below icons/png into a copy of its own.
func loadPicture(file string) (*image.NRGBA, error) {
	data, err := iconFiles.ReadFile("icons/png/" + file)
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
