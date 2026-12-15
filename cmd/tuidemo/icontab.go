package main

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

const (
	textTabIcons      tui.TextID = "demo.tab.icons"
	textSecMotifs     tui.TextID = "demo.section.motifs"
	textSecLogos      tui.TextID = "demo.section.logos"
	textKeyImages     tui.TextID = "demo.key.images"
	textSettingImages tui.TextID = "demo.setting.images"
	textStatusImages  tui.TextID = "demo.status.images"
	textImagesValue   tui.TextID = "demo.images.value"
	textStageImage    tui.TextID = "demo.stage.image"
	textStageNerdFont tui.TextID = "demo.stage.nerdfont"
	textStageSymbol   tui.TextID = "demo.stage.symbol"
	textStageNone     tui.TextID = "demo.stage.none"
	textIconsState    tui.TextID = "demo.icons.state"
	textIconsCell     tui.TextID = "demo.icons.cell"
	textIconsNoCell   tui.TextID = "demo.icons.nocell"
	textMethodWaiting tui.TextID = "demo.icons.waiting"
	textMethodNone    tui.TextID = "demo.icons.nomethod"
	textIconsName     tui.TextID = "demo.icons.name"
	textIconsSource   tui.TextID = "demo.icons.source"
	textIconsEmpty    tui.TextID = "demo.icons.empty"
	textLogosBody     tui.TextID = "demo.logos.body"
	textSecAnimations tui.TextID = "demo.section.animations"

	textKeySymbols     tui.TextID = "demo.key.symbols"
	textSettingSymbols tui.TextID = "demo.setting.symbols"
	textSymbolsState   tui.TextID = "demo.symbols.state"
	textSymbolsOutline tui.TextID = "demo.symbols.outline"
	textSymbolsBoxes   tui.TextID = "demo.symbols.boxes"
	textSymbolsSolid   tui.TextID = "demo.symbols.solid"

	textIconFolder  tui.TextID = "demo.icon.folder"
	textIconFile    tui.TextID = "demo.icon.file"
	textIconSearch  tui.TextID = "demo.icon.search"
	textIconWarning tui.TextID = "demo.icon.warning"
	textIconSuccess tui.TextID = "demo.icon.success"
)

const (
	sectionMotifs     tui.NavSectionID = "motifs"
	sectionLogos      tui.NavSectionID = "logos"
	sectionAnimations tui.NavSectionID = "animations"
)

// iconSections are the sections of the Icons tab: every icon with its name, the logos and the animations side
// by side.
func iconSections() []tui.NavSection {
	return []tui.NavSection{{ID: sectionMotifs, Title: textSecMotifs, Key: "n"}, {ID: sectionLogos, Title: textSecLogos, Key: "g"},
		{ID: sectionAnimations, Title: textSecAnimations, Key: "y"}}
}

// iconsBlock shows the motifs in a list, or the logos or the animations as cards that scroll where they do not
// fit.
type iconsBlock struct {
	model *model
	list  *tui.List
	// top is the first line of the cards in sight, hidden the lines that do not fit, page the height of a card.
	top, hidden, page int
}

func iconBlocks(m *model) (map[tui.TabID]block, error) {
	list, err := tui.NewList(tui.ListSpec{
		Columns: []tui.Column{{Title: textIconsName}, {Title: textIconsSource, Dimmed: true, Optional: true}},
		Keys: tui.ListKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst, Last: actLast,
			Left: actLeft, Right: actRight, Enter: actEnter, Back: actBack, Search: actSearch},
		Empty: textIconsEmpty}, m.keys, m.text)
	if err != nil {
		return nil, err
	}
	return map[tui.TabID]block{"icons": &iconsBlock{model: m, list: list}}, nil
}

func (m *model) motifName(x motif) string {
	if x.name != "" {
		return m.text.Lookup(x.name)
	}
	return x.brand
}

func (b *iconsBlock) cards() bool              { return b.model.section() != sectionMotifs }
func (b *iconsBlock) zones() []tui.FocusZone   { return []tui.FocusZone{tui.ZoneRows} }
func (b *iconsBlock) focus(zone tui.FocusZone) { b.list.SetFocused(zone == tui.ZoneRows) }
func (b *iconsBlock) input(tui.FocusZone) tui.InputFocus {
	if b.cards() {
		return tui.InputNavigation
	}
	return b.list.Input()
}

func (b *iconsBlock) paste(text string) {
	if !b.cards() {
		b.list.Paste(text)
	}
}

func (b *iconsBlock) key(m *model, msg tea.KeyPressMsg) bool {
	if !b.cards() {
		_, handled := b.list.Update(msg)
		return handled
	}
	for _, a := range []tui.ActionID{actUp, actDown, actPageUp, actPageDown, actFirst, actLast} {
		if m.keys.Is(msg, a, tui.InputNavigation) {
			return b.act(m, a)
		}
	}
	return false
}

// scroll moves the cards and reports whether they moved, so up from the top leads back to the tab lines.
func (b *iconsBlock) scroll(by int) bool {
	was := b.top
	b.top = min(max(b.top+by, 0), b.hidden)
	return b.top != was
}

func (b *iconsBlock) act(m *model, action tui.ActionID) bool {
	if m.zone != tui.ZoneRows {
		return false
	}
	if !b.cards() {
		_, handled := b.list.Act(action)
		return handled
	}
	switch action {
	case actUp:
		return b.scroll(-1)
	case actDown:
		b.scroll(1)
	case actPageUp:
		b.scroll(-b.page)
	case actPageDown:
		b.scroll(b.page)
	case actFirst:
		b.scroll(-b.top)
	case actLast:
		b.scroll(b.hidden)
	default:
		return false
	}
	return true
}

func (b *iconsBlock) click(_ *model, res tui.MouseResult) {
	if !b.cards() {
		b.list.Click(res)
	}
}

func (b *iconsBlock) wheel(res tui.MouseResult) {
	if b.cards() {
		b.scroll(res.WheelSteps)
	} else {
		b.list.Wheel(res.WheelSteps)
	}
}

// bar puts the switch of the symbol set above the list it changes, a click target like every button.
func (b *iconsBlock) bar() []tui.BarAction {
	if b.cards() {
		return nil
	}
	return []tui.BarAction{{Action: actSymbols, Label: textKeySymbols, Kind: tui.ButtonPrimary}}
}

func (b *iconsBlock) hints(tui.FocusZone) []tui.Hint {
	own := []tui.Hint{{Action: actImages, Label: textKeyImages, Priority: 1}, {Action: actIcons, Label: textKeyIcons, Priority: 1}}
	if b.cards() {
		return append(own, tui.Hint{Action: actDown, Label: tui.TextKeyDown, Kind: tui.HintNavigation})
	}
	return append(own, b.list.Hints()...)
}

// iconsState names the stage in force, how the terminal draws images and the size of a cell.
func (m *model) iconsState() string {
	method, cell := m.text.Lookup(textMethodWaiting), m.text.Lookup(textIconsNoCell)
	switch m.img.protocol {
	case tea.ImageProtocolAuto:
	case tea.ImageProtocolKitty:
		method = "Kitty"
	case tea.ImageProtocolITerm2:
		method = "iTerm2"
	case tea.ImageProtocolSixel:
		method = "Sixel"
		if m.img.features != nil && !m.img.sixel {
			method = m.text.Lookup(textMethodNone)
		}
	default:
		method = m.text.Lookup(textMethodNone)
	}
	if m.img.cellW > 0 && m.img.cellH > 0 {
		cell = m.text.Lookup(textIconsCell, m.img.cellW, m.img.cellH)
	}
	return m.text.Lookup(textIconsState, m.stageName(), method, cell)
}

func (b *iconsBlock) draw(m *model, room tui.Rect) ([]string, []tui.Target) {
	if m.section() == sectionAnimations {
		return b.drawCards(append(m.paragraph(textAnimationsBody, room.Width), ""), m.animationCards(), animationWidth, room)
	}
	lines := tui.Wrap(m.iconsState(), room.Width)
	if b.cards() {
		lines = append(lines, "")
		lines = append(lines, m.paragraph(textLogosBody, room.Width)...)
		var cards [][]string
		for i, x := range motifs {
			if x.brand != "" {
				cards = append(cards, m.logoCard(i, x))
			}
		}
		return b.drawCards(append(lines, ""), cards, logoWidth, room)
	}
	if m.stage() == stageSymbol {
		lines = append(lines, tui.Wrap(m.text.Lookup(textSymbolsState, m.text.Lookup(symbolSetNames[m.symbols]), m.symbols+1, symbolSets), room.Width)...)
	}
	lines = append(lines, "")
	view, targets := b.drawList(m, room.Width, max(room.Height-len(lines), 0))
	return append(lines, view...), tui.OffsetTargets(targets, 0, len(lines))
}

// drawList draws the list of the motifs. A list escapes what it cannot print, the placeholders of the icons
// among it, so the names leave the cells free and the placeholders go into the drawn rows.
func (b *iconsBlock) drawList(m *model, width, height int) ([]string, []tui.Target) {
	lead := ""
	if m.stage() != stageNone {
		lead = "   "
	}
	items := make([]tui.ListItem, len(motifs))
	for i, x := range motifs {
		source, _, _ := strings.Cut(x.mono+x.color, "/")
		items[i] = tui.ListItem{ID: tui.ItemID(x.id), Cells: []string{lead + m.motifName(x), source}}
	}
	_ = b.list.SetItems(items) // the items are the fixed motifs, which a test draws
	view, targets := b.list.View(m.styles, width, height)
	lines := strings.Split(view, "\n")
	const at = 2 // behind the mark of the selected row
	for _, t := range targets {
		icon := m.icon(string(t.Item))
		if y := t.Rect.Y; icon != "" && t.Zone == tui.ZoneRows && y < len(lines) && width > at+2 {
			// Replacing the cells behind the escape sequences of the cut keeps the colours of the row.
			lines[y] = ansi.Cut(lines[y], 0, at) + strings.Replace(ansi.Cut(lines[y], at, width), "  ", tui.Pad(icon, 2), 1)
		}
	}
	return lines, targets
}

const (
	logoWidth = 20
	cardGap   = 3
)

// drawCards draws cards of one height, width cells each, side by side below lines.
func (b *iconsBlock) drawCards(lines []string, cards [][]string, width int, room tui.Rect) ([]string, []tui.Target) {
	perRow := max((room.Width+cardGap)/(width+cardGap), 1)
	var body []string
	for row := range slices.Chunk(cards, perRow) {
		for y := range row[0] {
			parts := make([]string, len(row))
			for i, card := range row {
				parts[i] = tui.Pad(card[y], width)
			}
			body = append(body, strings.Join(parts, strings.Repeat(" ", cardGap)))
		}
	}
	body = body[:len(body)-1] // the gap below the last cards
	height := max(room.Height-len(lines), 0)
	b.page = len(cards[0])
	b.hidden = max(len(body)-height, 0)
	b.top = min(b.top, b.hidden)
	target := tui.Target{Rect: tui.Rect{Y: len(lines), Width: room.Width, Height: height}, Zone: tui.ZoneRows}
	for _, l := range body[b.top:min(b.top+height, len(body))] {
		lines = append(lines, tui.Clip(l, room.Width))
	}
	return lines, []tui.Target{target}
}

// logoCard is the name of a logo behind its icon, where there is one, and as an image the large logo below.
func (m *model) logoCard(i int, x motif) []string {
	head := m.styles.Render(tui.StyleTitle, x.brand)
	if icon := m.icon(x.id); icon != "" {
		head = tui.Pad(icon, 2) + " " + head
	}
	card := []string{head}
	if m.stage() == stageImage {
		card = append(card, tileLines(i)...)
	}
	return append(card, "")
}

func iconsCatalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			textTabIcons:       "Icons",
			textSecMotifs:      "All icons",
			textSecLogos:       "Logos",
			textKeyImages:      "switch images",
			textSettingImages:  "images",
			textStatusImages:   "images: %s",
			textImagesValue:    "%s (%s)",
			textStageImage:     "image",
			textStageNerdFont:  "nerd font",
			textStageSymbol:    "symbol",
			textStageNone:      "no icon",
			textIconsState:     "Shown as: %s. Image method: %s. Cell: %s.",
			textIconsCell:      "%d×%d pixels",
			textIconsNoCell:    "unknown",
			textMethodWaiting:  "not answered yet",
			textMethodNone:     "none",
			textIconsName:      "Icon",
			textIconsSource:    "Source",
			textIconsEmpty:     "No icon matches.",
			textLogosBody:      "As images the logos have the colours of their brand; Infomaniak and Make have one colour only. Without images the name stands alone, with a Nerd Font behind its glyph where the font has one.",
			textIconFolder:     "Folder",
			textIconFile:       "File",
			textIconSearch:     "Search",
			textIconWarning:    "Warning",
			textIconSuccess:    "Success",
			textSecAnimations:  "Animations",
			textKeySymbols:     "switch symbol set",
			textSettingSymbols: "symbol set",
			textSymbolsState:   "Symbol set: %s (%d of %d).",
			textSymbolsOutline: "outline",
			textSymbolsBoxes:   "boxes",
			textSymbolsSolid:   "solid",
		},
		i18n.German: {
			textTabIcons:       "Icons",
			textSecMotifs:      "Alle Icons",
			textSecLogos:       "Logos",
			textKeyImages:      "Bilder wechseln",
			textSettingImages:  "Bilder",
			textStatusImages:   "Bilder: %s",
			textImagesValue:    "%s (%s)",
			textStageImage:     "Bild",
			textStageNerdFont:  "Nerd Font",
			textStageSymbol:    "Symbol",
			textStageNone:      "kein Icon",
			textIconsState:     "Gezeigt als: %s. Bildverfahren: %s. Zelle: %s.",
			textIconsCell:      "%d×%d Pixel",
			textIconsNoCell:    "unbekannt",
			textMethodWaiting:  "noch keine Antwort",
			textMethodNone:     "keines",
			textIconsName:      "Icon",
			textIconsSource:    "Quelle",
			textIconsEmpty:     "Kein Icon passt.",
			textLogosBody:      "Als Bild haben die Logos die Farben ihrer Marke, Infomaniak und Make nur eine Farbe. Ohne Bilder steht nur der Name da, bei einer Nerd Font hinter dem Zeichen, wo die Schrift eines hat.",
			textIconFolder:     "Ordner",
			textIconFile:       "Datei",
			textIconSearch:     "Suche",
			textIconWarning:    "Warnung",
			textIconSuccess:    "Erfolg",
			textSecAnimations:  "Animationen",
			textKeySymbols:     "Zeichensatz wechseln",
			textSettingSymbols: "Zeichensatz",
			textSymbolsState:   "Zeichensatz: %s (%d von %d).",
			textSymbolsOutline: "Umriss",
			textSymbolsBoxes:   "Kästen",
			textSymbolsSolid:   "gefüllt",
		},
	}
}
