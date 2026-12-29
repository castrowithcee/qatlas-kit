package main

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

const (
	textTabIcons           tui.TextID = "demo.tab.icons"
	textSecMotifs          tui.TextID = "demo.section.motifs"
	textSecLogos           tui.TextID = "demo.section.logos"
	textSecStandard        tui.TextID = "demo.section.standard"
	textStandardBody       tui.TextID = "demo.standard.body"
	textKeyPictures        tui.TextID = "demo.key.pictures"
	textPicturesValue      tui.TextID = "demo.pictures.value"
	textStageImage         tui.TextID = "demo.stage.image"
	textStageNerdFont      tui.TextID = "demo.stage.nerdfont"
	textStageSymbol        tui.TextID = "demo.stage.symbol"
	textStageNone          tui.TextID = "demo.stage.none"
	textIconsState         tui.TextID = "demo.icons.state"
	textIconsCell          tui.TextID = "demo.icons.cell"
	textIconsNoCell        tui.TextID = "demo.icons.nocell"
	textMethodWaiting      tui.TextID = "demo.icons.waiting"
	textMethodNone         tui.TextID = "demo.icons.nomethod"
	textIconsKitName       tui.TextID = "demo.icons.kitname"
	textIconsSymbol        tui.TextID = "demo.icons.symbol"
	textIconsNerd          tui.TextID = "demo.icons.nerd"
	textIconsEmpty         tui.TextID = "demo.icons.empty"
	textGroupInterface     tui.TextID = "demo.icons.group.interface"
	textGroupActions       tui.TextID = "demo.icons.group.actions"
	textGroupState         tui.TextID = "demo.icons.group.state"
	textGroupFlow          tui.TextID = "demo.icons.group.flow"
	textGroupFiles         tui.TextID = "demo.icons.group.files"
	textGroupSystem        tui.TextID = "demo.icons.group.system"
	textGroupSecurity      tui.TextID = "demo.icons.group.security"
	textGroupCommunication tui.TextID = "demo.icons.group.communication"
	textGroupTime          tui.TextID = "demo.icons.group.time"
	textGroupBusiness      tui.TextID = "demo.icons.group.business"
	textGroupEnvironment   tui.TextID = "demo.icons.group.environment"
	textLogosBody          tui.TextID = "demo.logos.body"
	textSecAnimations      tui.TextID = "demo.section.animations"

	textKeySymbols     tui.TextID = "demo.key.symbols"
	textSettingSymbols tui.TextID = "demo.setting.symbols"
	textSymbolsState   tui.TextID = "demo.symbols.state"
	textSymbolsOutline tui.TextID = "demo.symbols.outline"
	textSymbolsBoxes   tui.TextID = "demo.symbols.boxes"
	textSymbolsSolid   tui.TextID = "demo.symbols.solid"
)

const (
	sectionMotifs     tui.NavSectionID = "motifs"
	sectionLogos      tui.NavSectionID = "logos"
	sectionAnimations tui.NavSectionID = "animations"
	sectionStandard   tui.NavSectionID = "standard"
)

// iconSections are the sections of the Icons tab: the icons of the kit with their names, the logos and the animations
// side by side.
func iconSections() []tui.NavSection {
	return []tui.NavSection{{ID: sectionMotifs, Title: textSecMotifs, Key: "n"}, {ID: sectionLogos, Title: textSecLogos, Key: "g"},
		{ID: sectionStandard, Title: textSecStandard, Key: "z"},
		{ID: sectionAnimations, Title: textSecAnimations, Key: "y"}, {ID: sectionImage, Title: textSecImage, Key: "j"}}
}

// iconsBlock shows the icons of the kit in a list, or the logos or the animations as cards that scroll where they do not
// fit.
type iconsBlock struct {
	model *model
	list  *tui.List
	// top is the first line of the cards in sight, hidden the lines that do not fit, page the height of a card.
	top, hidden, page int
}

func iconBlocks(m *model) (map[tui.TabID]block, error) {
	list, err := tui.NewList(tui.ListSpec{Columns: []tui.Column{{Title: textIconsKitName}, {Title: textIconsSymbol}, {Title: textIconsNerd}},
		Outline: true,
		Keys: tui.ListKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst, Last: actLast,
			Left: actLeft, Right: actRight, Enter: actEnter, Back: actBack, Search: actSearch},
		Empty: textIconsEmpty}, m.tabKeys("overview", "icons"), m.text)
	if err != nil {
		return nil, err
	}
	var groups []tui.ListGroup
	for _, g := range icons.Groups() {
		groups = append(groups, tui.ListGroup{Key: g.Name, Title: m.text.Lookup(iconGroupTexts[g.Name])})
	}
	if err := list.SetItems(iconItems(m.text, m.symbols)); err != nil {
		return nil, err
	}
	if err := list.SetGroups(groups); err != nil {
		return nil, err
	}
	list.SetGrouped(true)
	return map[tui.TabID]block{"icons": &iconsBlock{model: m, list: list}}, nil
}

// nerdCell is the first of the characters that stand in the list for the Nerd Font glyphs, one for each icon of the set:
// a list shows a private use code point of a cell as its escape, so the glyph goes in after the list is drawn.
const nerdCell = '\u2800'

// withNerdGlyphs puts the Nerd Font glyphs of the set in the place of their stand-ins.
func withNerdGlyphs(view string) string {
	all := icons.General()
	return strings.Map(func(r rune) rune {
		if at := int(r - nerdCell); at >= 0 && at < len(all) {
			return []rune(all[at].NerdFont)[0]
		}
		return r
	}, view)
}

// iconItems are the rows of the list of icons: the icon in the form in force before the name, then its symbol in the set
// and its Nerd Font glyph, so the three forms stand side by side.
func iconItems(text tui.Translator, set tui.SymbolSet) []tui.ListItem {
	var items []tui.ListItem
	at := nerdCell
	for _, g := range icons.Groups() {
		title := text.Lookup(iconGroupTexts[g.Name])
		for _, x := range g.Icons {
			symbol := [...]string{tui.SymbolsOutline: x.Symbol, tui.SymbolsBoxes: x.Boxes, tui.SymbolsFilled: x.Filled}[set]
			items = append(items, tui.ListItem{ID: tui.ItemID(x.Name), Group: g.Name, SearchText: title, IconName: x.Name,
				Cells: []string{string(x.Name), cmp.Or(symbol, x.Symbol), string(at)}})
			at++
		}
	}
	return items
}

// iconGroupTexts titles the groups of the kit, by their English names.
var iconGroupTexts = map[string]tui.TextID{"Interface": textGroupInterface, "Actions": textGroupActions, "State": textGroupState,
	"Flow": textGroupFlow, "Files": textGroupFiles, "System": textGroupSystem, "Security": textGroupSecurity,
	"Communication": textGroupCommunication, "Time and data": textGroupTime, "Business and places": textGroupBusiness,
	"Environment": textGroupEnvironment}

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
	return []tui.BarAction{{Action: actSymbols, Label: textKeySymbols}}
}

func (b *iconsBlock) hints(tui.FocusZone) []tui.Hint {
	if b.cards() {
		return []tui.Hint{{Action: actDown, Label: tui.TextKeyDown, Kind: tui.HintNavigation}}
	}
	hints := []tui.Hint{{Action: actSymbols, Label: textKeySymbols, Priority: 1}}
	_, icon := b.list.Selected()
	for _, h := range b.list.Hints() {
		if h.Action != actEnter || !icon || b.list.Searching() { // an icon has nothing to open
			hints = append(hints, h)
		}
	}
	return hints
}

// iconForm names the form the icons show in.
func (m *model) iconForm() tui.TextID {
	switch {
	case m.charset != tui.CharsetUnicode || m.prefs.Icons == uiprefs.IconsNone:
		return textStageNone
	case m.icons.Pictures():
		return textStageImage
	case m.prefs.Icons == uiprefs.IconsNerdFont:
		return textStageNerdFont
	}
	return textStageSymbol
}

// iconsState names the form in force, how the terminal draws pictures and the size of a cell.
func (m *model) iconsState() string {
	method, cell := m.text.Lookup(textMethodWaiting), m.text.Lookup(textIconsNoCell)
	switch m.support.Protocol {
	case tea.ImageProtocolAuto:
	case tea.ImageProtocolKitty:
		method = "Kitty"
	case tea.ImageProtocolITerm2:
		method = "iTerm2"
	case tea.ImageProtocolSixel:
		method = "Sixel"
		if m.prefs.Pictures && m.prefs.Icons != uiprefs.IconsNone && !m.icons.Pictures() {
			method = m.text.Lookup(textMethodNone) // tmux has not named Sixel for the terminal behind it
		}
	default:
		method = m.text.Lookup(textMethodNone)
	}
	if m.support.CellWidth > 0 && m.support.CellHeight > 0 {
		cell = m.text.Lookup(textIconsCell, m.support.CellWidth, m.support.CellHeight)
	}
	return m.text.Lookup(textIconsState, m.text.Lookup(m.iconForm()), method, cell)
}

// chooseIcons puts the settings of the icons in force for the next drawing.
func (m *model) chooseIcons() {
	choice := m.prefs.IconChoice()
	choice.Symbols = m.symbols
	_ = m.icons.Choose(choice) // every value is one of the kit
	m.styles = m.styles.WithIcons(m.icons)
}

func (m *model) setPictures(on bool) {
	m.prefs.Pictures = on
	m.chooseIcons()
	m.changed(tui.TextSettingPictures, m.text.Lookup(textPicturesValue, m.onOff(on), m.text.Lookup(m.iconForm())))
}

// symbolSetNames are the symbol sets of the kit to compare.
var symbolSetNames = [...]tui.TextID{tui.SymbolsOutline: textSymbolsOutline, tui.SymbolsBoxes: textSymbolsBoxes,
	tui.SymbolsFilled: textSymbolsSolid}

// setSymbols switches the symbol set of the whole program.
func (m *model) setSymbols(set tui.SymbolSet) {
	m.symbols = set
	if b, ok := m.blocks[blockKey{"overview", "icons"}].(*iconsBlock); ok {
		_ = b.list.SetItems(iconItems(m.text, set)) // the rows were accepted when the list was made
	}
	m.changed(textSettingSymbols, m.text.Lookup(symbolSetNames[set]))
}

func (b *iconsBlock) draw(m *model, room tui.Rect) ([]string, []tui.Target) {
	if m.section() == sectionImage {
		return b.drawImage(m, room)
	}
	if m.section() == sectionAnimations {
		return b.drawCards(append(m.paragraph(textAnimationsBody, room.Width), ""), m.animationCards(), animationWidth, room)
	}
	lines := tui.Wrap(m.iconsState(), room.Width)
	if m.section() == sectionStandard {
		lines = append(append(lines, ""), m.paragraph(textStandardBody, room.Width)...)
		return b.drawCards(append(lines, ""), m.standardCards(), standardWidth, room)
	}
	if b.cards() {
		lines = append(lines, "")
		lines = append(lines, m.paragraph(textLogosBody, room.Width)...)
		var cards [][]string
		for i := range logos {
			cards = append(cards, m.logoCard(i))
		}
		return b.drawCards(append(lines, ""), cards, logoWidth, room)
	}
	if m.iconForm() == textStageSymbol {
		lines = append(lines, tui.Wrap(m.text.Lookup(textSymbolsState, m.text.Lookup(symbolSetNames[m.symbols]), m.symbols+1, len(symbolSetNames)), room.Width)...)
	}
	lines = append(lines, "")
	view, targets := b.list.View(m.styles, room.Width, max(room.Height-len(lines), 0))
	return append(lines, strings.Split(withNerdGlyphs(view), "\n")...), tui.OffsetTargets(targets, 0, len(lines))
}

const (
	standardWidth = 36
	standardRows  = 6
)

// standardCards are the table of the icon standard, a few meanings each, in the order of their names.
func (m *model) standardCards() [][]string {
	table := tui.StandardIcons()
	var cards [][]string
	for chunk := range slices.Chunk(slices.Sorted(maps.Keys(table)), standardRows) {
		card := make([]string, standardRows+1) // the last line is the gap below
		for i, meaning := range chunk {
			card[i] = tui.Pad(m.styles.Icon(table[meaning]), 2) + " " + tui.Pad(string(meaning), 16) + string(table[meaning])
		}
		cards = append(cards, card)
	}
	return cards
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

// logoCard is the name of a logo behind its icon, where there is one, and as a picture the large logo below.
func (m *model) logoCard(i int) []string {
	head := m.styles.Render(tui.StyleTitle, logos[i].brand)
	if icon := m.styles.Icon(logos[i].name); icon != "" {
		head = tui.Pad(icon, 2) + " " + head
	}
	card := []string{head}
	if m.iconForm() == textStageImage {
		card = append(card, tileLines(i)...)
	}
	return append(card, "")
}

func iconsCatalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			textTabIcons:           "Icons",
			textSecMotifs:          "Kit icons",
			textSecLogos:           "Logos",
			textSecStandard:        "Icon standard",
			textStandardBody:       "Each meaning has one icon in every program. A missing meaning is added to the table of the kit.",
			textKeyPictures:        "switch pictures",
			textPicturesValue:      "%s (%s)",
			textStageImage:         "picture",
			textStageNerdFont:      "nerd font",
			textStageSymbol:        "symbol",
			textStageNone:          "no icon",
			textIconsState:         "Shown as: %s. Picture method: %s. Cell: %s.",
			textIconsCell:          "%d×%d pixels",
			textIconsNoCell:        "unknown",
			textMethodWaiting:      "not answered yet",
			textMethodNone:         "none",
			textIconsKitName:       "Name in the kit",
			textIconsSymbol:        "Symbol",
			textIconsNerd:          "Nerd Font",
			textIconsEmpty:         "No icon matches.",
			textGroupInterface:     "Interface",
			textGroupActions:       "Actions",
			textGroupState:         "State",
			textGroupFlow:          "Flow",
			textGroupFiles:         "Files",
			textGroupSystem:        "System",
			textGroupSecurity:      "Security",
			textGroupCommunication: "Communication",
			textGroupTime:          "Time and data",
			textGroupBusiness:      "Business and places",
			textGroupEnvironment:   "Environment",
			textLogosBody:          "As pictures the logos have the colours of their brand. Infomaniak has one colour only and Make is black or white. Without pictures the name stands alone, with a Nerd Font behind its glyph where the font has one.",
			textSecAnimations:      "Animations",
			textKeySymbols:         "switch symbol set",
			textSettingSymbols:     "symbol set",
			textSymbolsState:       "Symbol set: %s (%d of %d).",
			textSymbolsOutline:     "outline",
			textSymbolsBoxes:       "boxes",
			textSymbolsSolid:       "solid",
		},
		i18n.German: {
			textTabIcons:           "Icons",
			textSecMotifs:          "Icons des Kits",
			textSecLogos:           "Logos",
			textSecStandard:        "Icon-Standard",
			textStandardBody:       "Jede Bedeutung hat in jedem Programm ein Icon. Eine fehlende Bedeutung wird in der Tabelle des Kits ergänzt.",
			textKeyPictures:        "Bilder wechseln",
			textPicturesValue:      "%s (%s)",
			textStageImage:         "Bild",
			textStageNerdFont:      "Nerd Font",
			textStageSymbol:        "Symbol",
			textStageNone:          "kein Icon",
			textIconsState:         "Gezeigt als: %s. Bildverfahren: %s. Zelle: %s.",
			textIconsCell:          "%d×%d Pixel",
			textIconsNoCell:        "unbekannt",
			textMethodWaiting:      "noch keine Antwort",
			textMethodNone:         "keines",
			textIconsKitName:       "Name im Kit",
			textIconsSymbol:        "Symbol",
			textIconsNerd:          "Nerd Font",
			textIconsEmpty:         "Kein Icon passt.",
			textGroupInterface:     "Oberfläche",
			textGroupActions:       "Aktionen",
			textGroupState:         "Status",
			textGroupFlow:          "Ablauf",
			textGroupFiles:         "Dateien",
			textGroupSystem:        "System",
			textGroupSecurity:      "Sicherheit",
			textGroupCommunication: "Kommunikation",
			textGroupTime:          "Zeit und Daten",
			textGroupBusiness:      "Geschäft und Orte",
			textGroupEnvironment:   "Umgebung",
			textLogosBody:          "Als Bild haben die Logos die Farben ihrer Marke, Infomaniak und Make nur eine Farbe. Ohne Bilder steht nur der Name da, bei einer Nerd Font hinter dem Zeichen, wo die Schrift eines hat.",
			textSecAnimations:      "Animationen",
			textKeySymbols:         "Zeichensatz wechseln",
			textSettingSymbols:     "Zeichensatz",
			textSymbolsState:       "Zeichensatz: %s (%d von %d).",
			textSymbolsOutline:     "Umriss",
			textSymbolsBoxes:       "Kästen",
			textSymbolsSolid:       "gefüllt",
		},
	}
}
