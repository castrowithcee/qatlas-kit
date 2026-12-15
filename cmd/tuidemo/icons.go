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

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// The pictures are made from the originals in icons/svg; their sources are in THIRD_PARTY_NOTICES.md.
//
//go:embed icons/png
var iconFiles embed.FS

// motif is one icon in every form it can be drawn in. mono and color are pictures below icons/png without
// size and extension; mono holds only an opacity and takes the colour of the text. colorDark replaces color
// on a dark background.
type motif struct {
	id               string
	name             tui.TextID // empty for a logo, whose brand needs no translation
	brand            string
	unicode, nerd    string
	mono             string
	color, colorDark string
}

const iconProduct = "product"

// motifs are the icons of the workbench; the areas name theirs by its ID.
var motifs = func() []motif {
	general := func(id string, name tui.TextID, unicode, nerd, file string) motif {
		return motif{id: id, name: name, unicode: unicode, nerd: nerd, mono: "tabler/" + file}
	}
	logo := func(id, brand, unicode, nerd, color, colorDark string) motif {
		l := motif{id: id, brand: brand, unicode: unicode, nerd: nerd, mono: "simple-icons/" + id}
		if color != "" {
			l.color = "dashboard-icons/" + color
			l.colorDark = "dashboard-icons/" + colorDark
		}
		return l
	}
	return []motif{
		general("overview", textAreaOverview, "⌂", "", "home"),
		general("frame", textAreaFrame, "▣", "", "app-window"),
		general("settings", textAreaSettings, "✱", "", "settings"),
		general("dialogs", textAreaDialogs, "▤", "", "message"),
		general("help", textAreaHelp, "◈", "", "help-circle"),
		general("lists", textAreaLists, "☰", "", "list"),
		general("forms", textAreaForms, "✎", "", "edit"),
		general("pickers", textAreaPickers, "◉", "", "clipboard-list"),
		general("views", textAreaViews, "≣", "", "eye"),
		general(iconProduct, textProduct, "◆", "", "diamond"),
		general("folder", textIconFolder, "▭", "", "folder"),
		general("file", textIconFile, "▯", "", "file"),
		general("search", textIconSearch, "⌕", "", "search"),
		general("warning", textIconWarning, "▲", "", "alert-triangle"),
		general("success", textIconSuccess, "✓", "", "circle-check"),
		logo("github", "GitHub", "◐", "", "github", "github-light"),
		logo("telegram", "Telegram", "➤", "", "telegram", "telegram"),
		logo("todoist", "Todoist", "☑", "", "todoist", "todoist"),
		logo("n8n", "n8n", "∞", "", "n8n", "n8n"),
		logo("bookstack", "BookStack", "▥", "", "bookstack", "bookstack"),
		logo("matomo", "Matomo", "◕", "", "matomo", "matomo"),
		logo("infomaniak", "Infomaniak", "◧", "", "", ""),
		logo("make", "Make", "◭", "", "", ""),
		logo("googleanalytics", "Google Analytics", "▟", "", "google-analytics", "google-analytics"),
	}
}()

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

// tiles reports whether the large logos show. They are big enough for half blocks, which need colours.
func (m *model) tiles() bool {
	return m.stage() == stageImage ||
		m.img.on && m.charset == tui.CharsetUnicode && m.img.protocol == tea.ImageProtocolHalfBlocks && m.profile >= tui.ProfileANSI16
}

func (m *model) setImages(on bool) {
	m.img.on = on
	m.changed(textSettingImages, m.imagesValue())
}

func (m *model) imagesValue() string {
	return m.text.Lookup(textImagesValue, m.onOff(m.img.on), m.stageName())
}

func (m *model) stageName() string {
	return m.text.Lookup(map[iconStage]tui.TextID{stageNone: textStageNone, stageSymbol: textStageSymbol,
		stageNerdFont: textStageNerdFont, stageImage: textStageImage}[m.stage()])
}

// The place of a picture is found in the drawn screen: the text holds a placeholder, an unassigned code point
// two cells wide, so whatever is drawn over it also hides the picture. An icon is one placeholder; a tile is
// one per two cells, so each names the part of the tile it stands for.
const (
	iconMark = 0x3FF00
	tileMark = 0x3F000

	tileCols, tileRows = 8, 4
	tileParts          = tileCols / 2 * tileRows
)

func motifIndex(id string) int {
	return slices.IndexFunc(motifs, func(x motif) bool { return x.id == id })
}

// markIndex is the place of a motif, one-coloured or coloured, among the placeholders.
func markIndex(motif int, colored bool) rune {
	if colored {
		return rune(2*motif + 1)
	}
	return rune(2 * motif)
}

// icon is the one-coloured icon of the motif id in the stage in force, empty for none.
func (m *model) icon(id string) string {
	i := motifIndex(id)
	if i < 0 {
		return ""
	}
	switch x := motifs[i]; m.stage() {
	case stageImage:
		return string(iconMark + markIndex(i, false))
	case stageNerdFont:
		return x.nerd
	case stageSymbol:
		return x.unicode
	}
	return ""
}

// tileLines are the lines of the large picture of motif i.
func tileLines(i int, colored bool) []string {
	lines := make([]string, tileRows)
	for part := range rune(tileParts) {
		lines[part/(tileCols/2)] += string(tileMark + markIndex(i, colored)*tileParts + part)
	}
	return lines
}

// placeholder is what a code point of the text stands for; part is the piece of a tile.
type placeholder struct {
	motif         int
	colored, tile bool
	part          int
}

func placeholderOf(r rune) (placeholder, bool) {
	n := rune(2 * len(motifs))
	switch {
	case r >= iconMark && r < iconMark+n:
		return placeholder{motif: int(r-iconMark) / 2, colored: (r-iconMark)%2 == 1}, true
	case r >= tileMark && r < tileMark+n*tileParts:
		i := (r - tileMark) / tileParts
		return placeholder{motif: int(i) / 2, colored: i%2 == 1, tile: true, part: int(r-tileMark) % tileParts}, true
	}
	return placeholder{}, false
}

// placeImages takes the placeholders out of the drawn screen and returns the pictures for their cells.
// covered says that a part stands over the screen, whose background is dimmed.
func (m *model) placeImages(view string, covered bool) (string, []tea.Image) {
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
	x := motifs[k.motif]
	key := pictureKey{file: x.mono, tint: fg}
	if k.colored {
		key = pictureKey{file: x.color, faded: covered}
		if luma := 299*int(fg.R) + 587*int(fg.G) + 114*int(fg.B); luma > 127*1000 {
			key.file = x.colorDark // light text stands on a dark background
		}
	}
	key.file += "-64.png"
	if k.tile {
		key.file = strings.TrimSuffix(key.file, "-64.png") + "-128.png"
	}
	if pic, ok := m.img.made[key]; ok {
		return pic
	}
	pic, err := loadPicture(key.file)
	if err != nil {
		return nil
	}
	for i := 0; i < len(pic.Pix); i += 4 {
		if !k.colored {
			pic.Pix[i], pic.Pix[i+1], pic.Pix[i+2] = fg.R, fg.G, fg.B
		} else if covered {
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
