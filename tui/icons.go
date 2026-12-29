package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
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
)

// IconName names an icon of an Icons: lower-case ASCII letters, digits and hyphens, starting with a letter.
type IconName string

// Icon is one icon in every form it can be drawn in. A form that is empty is skipped, and a name without any form
// for the terminal at hand shows nothing.
type Icon struct {
	Name IconName
	// Symbol is the glyph for every terminal with Unicode; Boxes and Filled are its forms in the symbol sets
	// SymbolsBoxes and SymbolsFilled, empty for Symbol itself. NerdFont is the glyph of a patched font. Each passes
	// CheckIcon.
	Symbol, Boxes, Filled string
	NerdFont              string
	// Role is the theme colour of the glyphs. Nil keeps that of the text around them, as a fill does.
	Role    PaletteRole
	Picture Picture
}

// Picture is the picture of an icon, as PNG files of one square size. It is either Mono, of which only the opacity
// counts and which takes the colour of the text around it, or both OnLight and OnDark, which keep their colours and
// stand on a light and on a dark ground; a picture that suits both is named twice. The zero value is none.
type Picture struct {
	Mono            []byte
	OnLight, OnDark []byte
}

// IconForm is what the user chose to see where a terminal draws no pictures.
type IconForm uint8

const (
	// IconSymbols shows the symbols, which every font has.
	IconSymbols IconForm = iota
	// IconNerdFont shows the glyphs of a Nerd Font, and the symbol of an icon without one.
	IconNerdFont
	// IconNone shows no icon at all, no picture either.
	IconNone
)

// SymbolSet is the look of the symbols.
type SymbolSet uint8

const (
	// SymbolsOutline is thin outlines, Icon.Symbol.
	SymbolsOutline SymbolSet = iota
	// SymbolsBoxes is signs in a tall box, Icon.Boxes.
	SymbolsBoxes
	// SymbolsFilled is filled shapes, Icon.Filled.
	SymbolsFilled
)

// IconChoice is how the icons show. The zero value shows pictures where the terminal draws them and outlined
// symbols elsewhere.
type IconChoice struct {
	Form    IconForm
	Symbols SymbolSet
	// NoPictures leaves the pictures out in every terminal.
	NoPictures bool
}

// IconsSpec is the icons of an application.
type IconsSpec struct {
	// Icons is the set to start from, such as that of package tui/icons.
	Icons []Icon
	// Own are the icons of the application. One with a name of Icons takes the place of that icon as a whole.
	Own []Icon
	// Environ is the environment of the terminal in the form of os.Environ, which tells whether tmux runs. It is
	// required, because pictures in tmux need a further question.
	Environ []string
}

// Icons holds the icons of an application and what the terminal answered about pictures. The application passes every
// message to Update, draws with the styles of Styles.WithIcons and lets Place finish the drawn screen.
type Icons struct {
	defs   *iconDefs
	choice IconChoice

	protocol tea.ImageProtocol // ImageProtocolAuto until the terminal has answered
	// features asks tmux for the features of the terminal behind it; nil outside tmux. tmux claims Sixel for itself
	// whatever that terminal draws and then writes a text in place of the picture, so Sixel counts there only once
	// sixel is true. gen tells a late answer.
	features func() (string, error)
	sixel    bool
	gen      int
	fg, bg   color.Color // as the terminal reported them

	// made keeps every finished picture, because Bubble Tea sends one again unless it is the same value.
	made map[pictureKey]image.Image

	// views are the image views made by NewImageView; cellW and cellH are the size of a cell in pixels as the
	// terminal reported it, zero until then.
	views        []*ImageView
	cellW, cellH int
}

// iconDefs never changes after NewIcons, so styles can share it.
type iconDefs struct {
	icons []iconDef
	index map[IconName]int
}

type iconDef struct {
	Icon
	mono            *image.Alpha
	onLight, onDark image.Image
}

func (d iconDef) picture() bool { return d.mono != nil || d.onLight != nil }

type pictureKey struct {
	icon          int
	tint          color.NRGBA
	onDark, faded bool
}

// The text holds a placeholder where an icon stands, so whatever is drawn over it hides the icon too, and Place finds
// the cell and the colours it ended up in. A placeholder two cells wide is an unassigned code point of plane 3, one of
// a single cell a private one of plane 16; iconFaded marks one in the dimmed screen behind a window and iconTinted one
// whose glyph keeps the colour of its cell instead of that of its Role: in an element colour, or in a quiet part such
// as the navigation. None is printable, so Escape masks them in foreign text.
const (
	iconWide   = 0x3C000
	iconNarrow = 0x10C000
	iconFaded  = 0x800
	iconTinted = 0x1000
	maxIcons   = iconFaded
	iconCodes  = 4 * maxIcons
)

// isIconPlaceholder reports whether r stands for an icon in drawn text.
func isIconPlaceholder(r rune) bool {
	return r >= iconWide && r < iconWide+iconCodes || r >= iconNarrow && r < iconNarrow+iconCodes || isImagePlaceholder(r)
}

// fadeIcons marks the placeholders of text that a window pushes into the background. An image has no dimmed form, so
// its area goes blank.
func fadeIcons(text string) string {
	return strings.Map(func(r rune) rune {
		if isImagePlaceholder(r) {
			return ' '
		}
		if isIconPlaceholder(r) {
			return r | iconFaded
		}
		return r
	}, text)
}

// maxPicture is the largest side of a picture in pixels; an icon is two cells wide.
const maxPicture = 512

// NewIcons checks spec and reads its pictures. It refuses a name that is malformed or listed twice in one of the
// lists, a glyph that fails CheckIcon, an icon without any form, a picture that is no square PNG of at most 512
// pixels, mixes the two kinds, lacks one of OnLight and OnDark or is a Mono without a transparent pixel, more than
// 2048 icons and a nil Environ.
func NewIcons(spec IconsSpec) (*Icons, error) {
	defs := &iconDefs{index: map[IconName]int{}}
	var errs []error
	for _, list := range [][]Icon{spec.Icons, spec.Own} {
		seen := map[IconName]bool{}
		for _, icon := range list {
			def, err := newIconDef(icon)
			if err == nil && seen[icon.Name] {
				err = errors.New("is listed twice")
			}
			seen[icon.Name] = true
			if err != nil {
				errs = append(errs, fmt.Errorf("icon %q: %w", icon.Name, err))
				continue
			}
			if at, ok := defs.index[icon.Name]; ok {
				defs.icons[at] = def
				continue
			}
			defs.index[icon.Name] = len(defs.icons)
			defs.icons = append(defs.icons, def)
		}
	}
	if spec.Environ == nil {
		errs = append(errs, errors.New("the icons need the environment of the terminal"))
	}
	if len(defs.icons) > maxIcons {
		errs = append(errs, fmt.Errorf("%d icons, at most %d", len(defs.icons), maxIcons))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return &Icons{defs: defs, features: tmuxFeatures(spec.Environ), made: map[pictureKey]image.Image{}}, nil
}

func newIconDef(icon Icon) (iconDef, error) {
	def := iconDef{Icon: icon}
	for i, r := range icon.Name {
		if !(r >= 'a' && r <= 'z' || i > 0 && (r == '-' || r >= '0' && r <= '9')) {
			return def, errors.New("the name is not lower-case letters, digits and hyphens")
		}
	}
	if icon.Name == "" {
		return def, errors.New("no name")
	}
	for _, glyph := range []string{icon.Symbol, icon.Boxes, icon.Filled, icon.NerdFont} {
		if glyph != "" {
			if err := CheckIcon(glyph); err != nil {
				return def, err
			}
		}
	}
	p := icon.Picture
	def.Picture = Picture{} // only the decoded form is kept
	switch {
	case len(p.Mono) > 0 && len(p.OnLight)+len(p.OnDark) > 0:
		return def, errors.New("the picture is both of one colour and coloured")
	case len(p.Mono) > 0:
		src, err := decodePicture(p.Mono)
		if err != nil {
			return def, err
		}
		def.mono = opacity(src)
		if slices.Min(def.mono.Pix) == 0xff {
			return def, errors.New("the picture of one colour has no transparent pixel, so it is a filled square")
		}
	case (len(p.OnLight) > 0) != (len(p.OnDark) > 0):
		return def, errors.New("a coloured picture needs its form for a light and for a dark ground")
	case len(p.OnLight) > 0:
		var err error
		if def.onLight, err = decodePicture(p.OnLight); err != nil {
			return def, err
		}
		if def.onDark, err = decodePicture(p.OnDark); err != nil {
			return def, err
		}
	case icon.Symbol+icon.Boxes+icon.Filled+icon.NerdFont == "":
		return def, errors.New("neither a glyph nor a picture")
	}
	return def, nil
}

// opacity is the alpha channel of src. A PNG with transparency decodes to NRGBA, which is copied as it is, because a
// program reads all pictures of its icons when it starts.
func opacity(src image.Image) *image.Alpha {
	b := src.Bounds()
	out := image.NewAlpha(image.Rect(0, 0, b.Dx(), b.Dy()))
	if n, ok := src.(*image.NRGBA); ok && n.Stride == 4*b.Dx() {
		for i := range out.Pix {
			out.Pix[i] = n.Pix[4*i+3]
		}
		return out
	}
	for y := range b.Dy() {
		for x := range b.Dx() {
			out.Set(x, y, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return out
}

func decodePicture(data []byte) (image.Image, error) {
	size, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("the picture: %w", err)
	}
	if size.Width != size.Height || size.Width > maxPicture {
		return nil, fmt.Errorf("the picture has %d×%d pixels, want a square of at most %d", size.Width, size.Height, maxPicture)
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("the picture: %w", err)
	}
	return src, nil
}

// Check reports the names that are none of the icons. Drawing leaves an unknown name out, so an application checks the
// names it uses in a test or at start.
func (i *Icons) Check(names ...IconName) error {
	var errs []error
	for _, name := range names {
		if _, ok := i.defs.index[name]; !ok {
			errs = append(errs, fmt.Errorf("icon %q is unknown", name))
		}
	}
	return errors.Join(errs...)
}

// Choose sets how the icons show from the next Styles.WithIcons on. It refuses an unknown form or symbol set and then
// changes nothing.
func (i *Icons) Choose(c IconChoice) error {
	if c.Form > IconNone || c.Symbols > SymbolsFilled {
		return fmt.Errorf("unknown icon form %d or symbol set %d", c.Form, c.Symbols)
	}
	i.choice = c
	return nil
}

// Pictures reports whether a terminal with Unicode shows the icons as pictures: it draws real ones, not block graphics,
// and the choice in force does not leave them out.
func (i *Icons) Pictures() bool {
	return i.choice.Form != IconNone && i.Images()
}

// Images reports whether the terminal draws real images and the choice does not leave pictures out. Unlike Pictures it
// does not depend on the form of the icons, as an image is no icon.
func (i *Icons) Images() bool {
	if i.choice.NoPictures {
		return false
	}
	switch i.protocol {
	case tea.ImageProtocolKitty, tea.ImageProtocolITerm2:
		return true
	case tea.ImageProtocolSixel:
		return i.features == nil || i.sixel
	}
	return false
}

// tmuxAnswered is what tmux said about Sixel to the question gen of icons.
type tmuxAnswered struct {
	icons *Icons
	gen   int
	sixel bool
}

// Update takes what the terminal reports: its size, how it draws pictures and its colours. The application passes every
// message and runs the command it returns next to its own. A new size asks again how pictures are drawn, as another
// terminal may have attached to tmux; the first one comes when the program starts.
func (i *Icons) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		i.sixel = false
		i.gen++
		if i.fg == nil || i.bg == nil {
			return tea.Batch(tea.RequestImageSupport, tea.RequestForegroundColor, tea.RequestBackgroundColor)
		}
		return tea.RequestImageSupport
	case tea.ForegroundColorMsg:
		i.fg = msg.Color
	case tea.BackgroundColorMsg:
		i.bg = msg.Color
	case imageScaled:
		if msg.view.icons == i {
			msg.view.take(msg)
		}
	case tea.ImageSupportMsg:
		i.protocol = msg.Protocol
		i.cellW, i.cellH = msg.CellWidth, msg.CellHeight
		if msg.Protocol != tea.ImageProtocolSixel || i.features == nil {
			return nil
		}
		i.gen++
		gen, features := i.gen, i.features
		return func() tea.Msg {
			out, err := features()
			return tmuxAnswered{i, gen, err == nil && slices.Contains(strings.Split(strings.TrimSpace(out), ","), "sixel")}
		}
	case tmuxAnswered:
		if msg.icons == i && msg.gen == i.gen {
			i.sixel = msg.sixel
		}
	}
	return nil
}

// tmuxFeatures asks the tmux that environ names for the features of the terminal attached to it; nil outside tmux.
func tmuxFeatures(environ []string) func() (string, error) {
	if envValue(environ, "TMUX") == "" {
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

// iconLook is what styles know of the icons: the choice and the answers of the terminal as they were at WithIcons.
type iconLook struct {
	defs     *iconDefs
	form     IconForm
	symbols  SymbolSet
	pictures bool
}

// WithIcons returns the styles with the icons of i, so that every part drawn with them shows its IconName. It holds the
// choice and the answers of the terminal of this moment, so the application calls it for each drawing. Nil takes the
// icons away; then no IconName shows.
func (s Styles) WithIcons(i *Icons) Styles {
	s.icons = iconLook{}
	if i != nil {
		s.icons = iconLook{i.defs, i.choice.Form, i.choice.Symbols, i.Pictures()}
	}
	return s
}

// glyph is the character of d, empty for none.
func (l iconLook) glyph(d iconDef) string {
	if l.form == IconNerdFont && d.NerdFont != "" {
		return d.NerdFont
	}
	set := d.Symbol
	switch {
	case l.symbols == SymbolsBoxes && d.Boxes != "":
		set = d.Boxes
	case l.symbols == SymbolsFilled && d.Filled != "":
		set = d.Filled
	}
	return set
}

// Icon is the icon name for styled text of the application: a placeholder as wide as the icon, one or two cells, that
// Icons.Place replaces. It is empty where the icon has no form for the terminal, in an ASCII terminal, for an unknown
// name and without WithIcons. It must not go through Escape.
func (s Styles) Icon(name IconName) string {
	l := s.icons
	if l.defs == nil || s.charset != CharsetUnicode || l.form == IconNone {
		return ""
	}
	at, ok := l.defs.index[name]
	if !ok {
		return ""
	}
	d := l.defs.icons[at]
	if l.pictures && d.picture() {
		return string(rune(iconWide + at))
	}
	switch ansi.StringWidth(l.glyph(d)) {
	case 1:
		return string(rune(iconNarrow + at))
	case 2:
		return string(rune(iconWide + at))
	}
	return ""
}

// iconIn is Icon in the element colour c, which counts for a picture of one colour and for the glyph. Without c and
// without colour it is Icon.
func (s Styles) iconIn(c ElementColor, name IconName) string {
	icon := s.Icon(name)
	if _, ok := s.elementShades(c); !ok || icon == "" {
		return icon
	}
	r, _ := utf8.DecodeRuneInString(icon)
	return s.Element(c).Render(string(r | iconTinted))
}

// iconOr is the icon name where the styles hold one of that name, whether or not it shows, else glyph where it may
// stand.
func (s Styles) iconOr(name IconName, glyph string) string {
	if s.icons.defs != nil && name != "" {
		if _, ok := s.icons.defs.index[name]; ok {
			return s.Icon(name)
		}
	}
	if glyph == "" || s.charset != CharsetUnicode || CheckIcon(glyph) != nil {
		return ""
	}
	return glyph
}

// quietIcon is icon in the colour of its cell, for navigation and buttons, which stay in one colour. A glyph given as
// text and a coloured picture are unchanged.
func quietIcon(icon string) string {
	r, n := utf8.DecodeRuneInString(icon)
	if n != len(icon) || !isIconPlaceholder(r) {
		return icon
	}
	return string(r | iconTinted)
}

// Place finishes the drawn screen of width by height cells: every icon in it becomes its glyph, or leaves its cells
// free for a picture, which is returned for tea.View.Images. It is the last step before the screen is shown, after
// everything that is drawn over it, because an icon below a dialog, the command line or a menu is gone by then and no
// picture covers them. The same holds for the area of an ImageView, whose image shows only while all of its cells are
// left. styles are those the screen was drawn with. A screen without icons comes back as it is.
func (i *Icons) Place(styles Styles, view string, width, height int) (string, []tea.Image) {
	if !strings.ContainsFunc(view, isIconPlaceholder) {
		return view, nil
	}
	seen := make([]imageCells, len(i.views))
	screen := uv.NewScreenBuffer(max(width, 0), max(height, 0))
	uv.NewStyledString(view).Draw(screen, screen.Bounds())
	var images []tea.Image
	drawn := make([][]string, max(height, 0)) // what stands for the icons of each line, from the left
	for y := range drawn {
		for x := range max(width, 0) {
			cell := screen.CellAt(x, y)
			if cell == nil {
				continue
			}
			r, _ := utf8.DecodeRuneInString(cell.Content)
			if !isIconPlaceholder(r) {
				continue
			}
			if isImagePlaceholder(r) {
				if at := int(r - imageMark); at < len(seen) {
					seen[at].add(x, y)
				}
				drawn[y] = append(drawn[y], " ")
				continue
			}
			text, pic := i.draw(styles, r, cell.Style)
			if pic != nil {
				images = append(images, tea.Image{Image: pic, X: x, Y: y, Width: 2, Height: 1})
			}
			drawn[y] = append(drawn[y], text)
		}
	}
	for at, v := range i.views {
		if im, ok := v.placed(seen[at]); ok {
			images = append(images, im)
		}
	}
	var out strings.Builder
	y := 0
	for _, r := range view {
		switch {
		case !isIconPlaceholder(r):
			out.WriteRune(r)
			if r == '\n' {
				y++
			}
		case y < len(drawn) && len(drawn[y]) > 0:
			out.WriteString(drawn[y][0])
			drawn[y] = drawn[y][1:]
		default: // outside the screen
			out.WriteString(blankIcon(r))
		}
	}
	return out.String(), images
}

func blankIcon(r rune) string {
	if r >= iconNarrow {
		return " "
	}
	return "  "
}

// draw is what stands for the placeholder r in a cell of style around: the glyph, or free cells and the picture.
func (i *Icons) draw(styles Styles, r rune, around uv.Style) (string, image.Image) {
	base := rune(iconWide)
	if r >= iconNarrow {
		base = iconNarrow
	}
	at, faded, tinted := int(r-base)&(maxIcons-1), (r-base)&iconFaded != 0, (r-base)&iconTinted != 0
	if styles.icons.defs != i.defs || at >= len(i.defs.icons) {
		return blankIcon(r), nil
	}
	d := i.defs.icons[at]
	if styles.icons.pictures && d.picture() {
		return blankIcon(r), i.picture(at, around, faded)
	}
	glyph := styles.icons.glyph(d)
	// A fill, such as the open tab, and the dimmed background keep the colour of their text, which reads there.
	p := styles.palette
	if tinted || d.Role == nil || d.Role(p) == "" || styles.profile.Colorless() || faded || around.Attrs&uv.AttrReverse != 0 ||
		around.Bg != nil && ColorOf(around.Bg) != ColorOf(lipgloss.Color(string(p.Base))) {
		return glyph, nil
	}
	fg := func(c color.Color) string { return ansi.NewStyle().ForegroundColor(c).String() }
	return fg(lipgloss.Color(string(d.Role(p)))) + glyph + fg(around.Fg), nil
}

// picture is the picture of icon at for text in a cell of style around.
func (i *Icons) picture(at int, around uv.Style, faded bool) image.Image {
	d := i.defs.icons[at]
	fg, bg := i.colors(around)
	key := pictureKey{icon: at, tint: fg}
	if d.mono == nil {
		key = pictureKey{icon: at, onDark: 299*int(bg.R)+587*int(bg.G)+114*int(bg.B) < 128*1000, faded: faded}
	}
	if pic, ok := i.made[key]; ok {
		return pic
	}
	var src image.Image = d.mono
	if d.mono == nil {
		src = d.onLight
		if key.onDark {
			src = d.onDark
		}
	}
	b := src.Bounds()
	pic := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			c := color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			if d.mono != nil {
				c = color.NRGBA{R: fg.R, G: fg.G, B: fg.B, A: c.A}
			}
			if key.faded {
				c.A = uint8(int(c.A) * 2 / 5)
			}
			pic.SetNRGBA(x, y, c)
		}
	}
	i.made[key] = pic
	return pic
}

// colors are the colours of the text and the ground of a cell; a terminal that reports none counts as light on dark.
func (i *Icons) colors(s uv.Style) (fg, bg color.NRGBA) {
	resolve := func(c, reported color.Color, fallback color.NRGBA) color.NRGBA {
		if c == nil {
			c = reported
		}
		if c == nil {
			return fallback
		}
		n := color.NRGBAModel.Convert(c).(color.NRGBA)
		n.A = 0xff
		return n
	}
	fg = resolve(s.Fg, i.fg, color.NRGBA{R: 0xe6, G: 0xe6, B: 0xe6, A: 0xff})
	bg = resolve(s.Bg, i.bg, color.NRGBA{A: 0xff})
	if s.Attrs&uv.AttrReverse != 0 {
		fg, bg = bg, fg
	}
	if s.Attrs&uv.AttrFaint != 0 {
		half := mix(rgb{bg.R, bg.G, bg.B}, rgb{fg.R, fg.G, fg.B}, 0.5)
		fg = color.NRGBA{R: half.r, G: half.g, B: half.b, A: 0xff}
	}
	return fg, bg
}
