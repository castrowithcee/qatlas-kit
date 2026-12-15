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
	textLogosNoTiles  tui.TextID = "demo.logos.notiles"
	textLogosNoColor  tui.TextID = "demo.logos.nocolor"
	textIconFolder    tui.TextID = "demo.icon.folder"
	textIconFile      tui.TextID = "demo.icon.file"
	textIconSearch    tui.TextID = "demo.icon.search"
	textIconWarning   tui.TextID = "demo.icon.warning"
	textIconSuccess   tui.TextID = "demo.icon.success"
)

const sectionLogos tui.NavSectionID = "logos"

// iconSections are the sections of the Icons tab: every icon with its name, and the logos side by side.
func iconSections() []tui.NavSection {
	return []tui.NavSection{{ID: "motifs", Title: textSecMotifs, Key: "n"}, {ID: sectionLogos, Title: textSecLogos, Key: "g"}}
}

// iconsBlock shows the motifs in a list or the logos as cards that scroll where they do not fit.
type iconsBlock struct {
	model *model
	list  *tui.List
	// top is the first line of the cards in sight, hidden the lines that do not fit.
	top, hidden int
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

func (b *iconsBlock) logos() bool              { return b.model.section() == sectionLogos }
func (b *iconsBlock) zones() []tui.FocusZone   { return []tui.FocusZone{tui.ZoneRows} }
func (b *iconsBlock) focus(zone tui.FocusZone) { b.list.SetFocused(zone == tui.ZoneRows) }
func (b *iconsBlock) input(tui.FocusZone) tui.InputFocus {
	if b.logos() {
		return tui.InputNavigation
	}
	return b.list.Input()
}

func (b *iconsBlock) paste(text string) {
	if !b.logos() {
		b.list.Paste(text)
	}
}

func (b *iconsBlock) key(m *model, msg tea.KeyPressMsg) bool {
	if !b.logos() {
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
	if !b.logos() {
		_, handled := b.list.Act(action)
		return handled
	}
	switch action {
	case actUp:
		return b.scroll(-1)
	case actDown:
		b.scroll(1)
	case actPageUp:
		b.scroll(-cardHeight)
	case actPageDown:
		b.scroll(cardHeight)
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
	if !b.logos() {
		b.list.Click(res)
	}
}

func (b *iconsBlock) wheel(res tui.MouseResult) {
	if b.logos() {
		b.scroll(res.WheelSteps)
	} else {
		b.list.Wheel(res.WheelSteps)
	}
}

func (b *iconsBlock) hints(tui.FocusZone) []tui.Hint {
	own := []tui.Hint{{Action: actImages, Label: textKeyImages, Priority: 1}, {Action: actIcons, Label: textKeyIcons, Priority: 1}}
	if b.logos() {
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
	lines := append(tui.Wrap(m.iconsState(), room.Width), "")
	if b.logos() {
		return b.drawLogos(m, lines, room)
	}
	view, targets := b.drawList(m, room.Width, max(room.Height-len(lines), 0))
	return append(lines, view...), tui.OffsetTargets(targets, 0, len(lines))
}

// drawList draws the list of the motifs. A list escapes what it cannot print, the placeholders of the images
// among it, so the names leave two cells free and the placeholders go into the drawn rows.
func (b *iconsBlock) drawList(m *model, width, height int) ([]string, []tui.Target) {
	items := make([]tui.ListItem, len(motifs))
	for i, x := range motifs {
		lead := ""
		switch glyph := m.icon(x.id); {
		case m.stage() == stageImage:
			lead = "   "
		case glyph != "":
			lead = tui.Pad(glyph, 2) + " "
		}
		source, _, _ := strings.Cut(x.mono, "/")
		items[i] = tui.ListItem{ID: tui.ItemID(x.id), Cells: []string{lead + m.motifName(x), source}}
	}
	_ = b.list.SetItems(items) // the items are the fixed motifs, which a test draws
	view, targets := b.list.View(m.styles, width, height)
	lines := strings.Split(view, "\n")
	if m.stage() != stageImage {
		return lines, targets
	}
	const at = 2 // behind the mark of the selected row
	for _, t := range targets {
		if y := t.Rect.Y; t.Zone == tui.ZoneRows && y < len(lines) && motifIndex(t.Item) >= 0 && width > at+2 {
			// Replacing the cells behind the escape sequences of the cut keeps the colours of the row.
			lines[y] = ansi.Cut(lines[y], 0, at) + strings.Replace(ansi.Cut(lines[y], at, width), "  ", m.icon(t.Item), 1)
		}
	}
	return lines, targets
}

// A card is the name, the two logos in the height of a line and the two tiles below them.
const (
	cardWidth  = 2*tileCols + 1
	cardGap    = 3
	cardHeight = 2 + tileRows + 1
)

func (b *iconsBlock) drawLogos(m *model, lines []string, room tui.Rect) ([]string, []tui.Target) {
	lines = append(lines, m.paragraph(textLogosBody, room.Width)...)
	if !m.tiles() {
		lines = append(lines, m.paragraph(textLogosNoTiles, room.Width)...)
	}
	lines = append(lines, "")
	var cards [][]string
	for i, x := range motifs {
		if x.brand != "" {
			cards = append(cards, m.logoCard(i, x))
		}
	}
	perRow := max((room.Width+cardGap)/(cardWidth+cardGap), 1)
	var body []string
	for row := range slices.Chunk(cards, perRow) {
		for y := range row[0] {
			parts := make([]string, len(row))
			for i, card := range row {
				parts[i] = tui.Pad(card[y], cardWidth)
			}
			body = append(body, strings.Join(parts, strings.Repeat(" ", cardGap)))
		}
	}
	body = body[:len(body)-1] // the gap below the last cards
	height := max(room.Height-len(lines), 0)
	b.hidden = max(len(body)-height, 0)
	b.top = min(b.top, b.hidden)
	target := tui.Target{Rect: tui.Rect{Y: len(lines), Width: room.Width, Height: height}, Zone: tui.ZoneRows}
	for _, l := range body[b.top:min(b.top+height, len(body))] {
		lines = append(lines, tui.Clip(l, room.Width))
	}
	return lines, []tui.Target{target}
}

// logoCard shows a logo in one colour at the left and in its own colours at the right.
func (m *model) logoCard(i int, x motif) []string {
	half := func(text string) string { return tui.Pad(text, tileCols+1) }
	colored := ""
	switch {
	case x.color == "":
		colored = m.styles.Render(tui.StyleHint, m.text.Lookup(textLogosNoColor))
	case m.stage() == stageImage:
		colored = string(iconMark + markIndex(i, true))
	}
	card := []string{m.styles.Render(tui.StyleTitle, x.brand), half(m.icon(x.id)) + colored}
	if m.tiles() {
		right := make([]string, tileRows)
		if x.color != "" {
			right = tileLines(i, true)
		}
		for y, left := range tileLines(i, false) {
			card = append(card, half(left)+right[y])
		}
	}
	return append(card, "")
}

func iconsCatalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			textTabIcons:      "Icons",
			textSecMotifs:     "All icons",
			textSecLogos:      "Logos",
			textKeyImages:     "switch images",
			textSettingImages: "images",
			textStatusImages:  "images: %s",
			textImagesValue:   "%s (%s)",
			textStageImage:    "image",
			textStageNerdFont: "nerd font",
			textStageSymbol:   "symbol",
			textStageNone:     "no icon",
			textIconsState:    "Shown as: %s. Image method: %s. Cell: %s.",
			textIconsCell:     "%d×%d pixels",
			textIconsNoCell:   "unknown",
			textMethodWaiting: "not answered yet",
			textMethodNone:    "none",
			textIconsName:     "Icon",
			textIconsSource:   "Source",
			textIconsEmpty:    "No icon matches.",
			textLogosBody:     "Left in the colour of the text, right in the colours of the brand; small as in a line and as a tile.",
			textLogosNoTiles:  "The tiles need images that are switched on and a terminal that draws them.",
			textLogosNoColor:  "no colour",
			textIconFolder:    "Folder",
			textIconFile:      "File",
			textIconSearch:    "Search",
			textIconWarning:   "Warning",
			textIconSuccess:   "Success",
		},
		i18n.German: {
			textTabIcons:      "Icons",
			textSecMotifs:     "Alle Icons",
			textSecLogos:      "Logos",
			textKeyImages:     "Bilder wechseln",
			textSettingImages: "Bilder",
			textStatusImages:  "Bilder: %s",
			textImagesValue:   "%s (%s)",
			textStageImage:    "Bild",
			textStageNerdFont: "Nerd Font",
			textStageSymbol:   "Symbol",
			textStageNone:     "kein Icon",
			textIconsState:    "Gezeigt als: %s. Bildverfahren: %s. Zelle: %s.",
			textIconsCell:     "%d×%d Pixel",
			textIconsNoCell:   "unbekannt",
			textMethodWaiting: "noch keine Antwort",
			textMethodNone:    "keines",
			textIconsName:     "Icon",
			textIconsSource:   "Quelle",
			textIconsEmpty:    "Kein Icon passt.",
			textLogosBody:     "Links in der Farbe des Textes, rechts in den Farben der Marke. Klein wie in einer Zeile und als Kachel.",
			textLogosNoTiles:  "Die Kacheln brauchen eingeschaltete Bilder und ein Terminal, das sie zeichnet.",
			textLogosNoColor:  "ohne Farbe",
			textIconFolder:    "Ordner",
			textIconFile:      "Datei",
			textIconSearch:    "Suche",
			textIconWarning:   "Warnung",
			textIconSuccess:   "Erfolg",
		},
	}
}
