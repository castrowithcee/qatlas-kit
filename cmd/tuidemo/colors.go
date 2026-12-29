package main

import (
	"cmp"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
)

// The colours of the theme: the tiles of the About tab and the table of the Colors tab.
const (
	textTabColors     tui.TextID = "demo.tab.colors"
	textTileBeds      tui.TextID = "demo.tile.beds"
	textTileBedsNote  tui.TextID = "demo.tile.beds.note"
	textTileDue       tui.TextID = "demo.tile.due"
	textTileDueNote   tui.TextID = "demo.tile.due.note"
	textTileCrop      tui.TextID = "demo.tile.crop"
	textTileCropNote  tui.TextID = "demo.tile.crop.note"
	textTileDry       tui.TextID = "demo.tile.dry"
	textTileDryNote   tui.TextID = "demo.tile.dry.note"
	textColorsFixed   tui.TextID = "demo.colors.fixed"
	textColorsElement tui.TextID = "demo.colors.elements"
	textColorsLegend  tui.TextID = "demo.colors.legend"

	textColorAccent    tui.TextID = "demo.color.accent"
	textColorSecondary tui.TextID = "demo.color.secondary"
	textColorOK        tui.TextID = "demo.color.ok"
	textColorWarn      tui.TextID = "demo.color.warn"
	textColorFail      tui.TextID = "demo.color.fail"
	textColorInfo      tui.TextID = "demo.color.info"
	textColorTurquoise tui.TextID = "demo.color.turquoise"
	textColorBlue      tui.TextID = "demo.color.blue"
	textColorViolet    tui.TextID = "demo.color.violet"
	textColorPink      tui.TextID = "demo.color.pink"
	textColorOrange    tui.TextID = "demo.color.orange"
	textColorYellow    tui.TextID = "demo.color.yellow"
	textColorGreen     tui.TextID = "demo.color.green"
	textColorRed       tui.TextID = "demo.color.red"
)

const (
	tileWidth, tileHeight = 20, 5
	colorNameWidth        = 11
)

// tiles are the invented numbers of the garden, each with an icon and a number in an element colour of its kind.
func (m *model) tiles(width int) []string {
	list := []struct {
		title, note tui.TextID
		value       string
		icon        tui.IconName
		color       tui.ElementColor
	}{
		{textTileBeds, textTileBedsNote, "8", icons.LayoutGrid, tui.ElementTurquoise},
		{textTileDue, textTileDueNote, "3", icons.Flag, tui.ElementYellow},
		{textTileCrop, textTileCropNote, "42 kg", icons.ChartPie, tui.ElementOrange},
		{textTileDry, textTileDryNote, "1", icons.Sun, tui.ElementRed},
	}
	cols := max(min((width+2)/(tileWidth+2), len(list)), 1)
	w := min((width-2*(cols-1))/cols, tileWidth+8)
	var lines []string
	for start := 0; start < len(list); start += cols {
		row := make([]string, tileHeight)
		for i, t := range list[start:min(start+cols, len(list))] {
			card := m.styles.CardAs(m.text.Lookup(t.title), t.value, m.text.Lookup(t.note), w, tileHeight, false, tui.CardTrend{},
				tui.CardLook{Icon: t.icon, IconColor: t.color, ValueColor: t.color})
			for y := range row {
				if i > 0 {
					row[y] += "  "
				}
				row[y] += card[y]
			}
		}
		lines = append(lines, row...)
	}
	return lines
}

// colorRow is one colour with its three strengths.
type colorRow struct {
	name            string
	full, dim, fill lipgloss.Style
	what            tui.TextID
}

func (m *model) elementRow(name string, c tui.ElementColor, what tui.TextID) colorRow {
	p := m.styles.Palette()
	fill := m.styles.Element(c)
	if bg := p.Elements[c].Fill; bg != "" && !m.styles.Profile().Colorless() {
		fill = fill.Background(lipgloss.Color(string(bg)))
	}
	return colorRow{name, m.styles.Element(c), m.styles.ElementDim(c), fill, what}
}

// roleRow is a colour of a fixed role without an element colour of its own; its weak area is a fill of the theme.
func (m *model) roleRow(name string, full lipgloss.Style, fill tui.Color, what tui.TextID) colorRow {
	weak := full
	if fill != "" && !m.styles.Profile().Colorless() {
		weak = full.Background(lipgloss.Color(string(fill)))
	}
	return colorRow{name, full, full.Faint(true), weak, what}
}

// colorTable is the table of the fixed and the element colours of the theme in force.
func (m *model) colorTable(width int) []string {
	p := m.styles.Palette()
	word := func(id tui.TextID) string { return m.text.Lookup(id) }
	info := m.styles.Style(tui.StyleActive)
	if c := cmp.Or(p.Info, p.Accent); c != "" && !m.styles.Profile().Colorless() {
		info = lipgloss.NewStyle().Foreground(lipgloss.Color(string(c)))
	}
	fixed := []colorRow{
		m.roleRow(word(textColorAccent), m.styles.Style(tui.StyleActive), p.Selection, textColorAccent+".what"),
		m.elementRow(word(textColorSecondary), tui.ElementSecondary, textColorSecondary+".what"),
		m.elementRow(word(textColorOK), tui.ElementGreen, textColorOK+".what"),
		m.elementRow(word(textColorWarn), tui.ElementYellow, textColorWarn+".what"),
		m.elementRow(word(textColorFail), tui.ElementRed, textColorFail+".what"),
		m.roleRow(word(textColorInfo), info, p.Surface, textColorInfo+".what"),
	}
	elements := []colorRow{}
	for _, e := range []struct {
		c  tui.ElementColor
		id tui.TextID
	}{{tui.ElementTurquoise, textColorTurquoise}, {tui.ElementBlue, textColorBlue}, {tui.ElementViolet, textColorViolet},
		{tui.ElementPink, textColorPink}, {tui.ElementOrange, textColorOrange}, {tui.ElementYellow, textColorYellow},
		{tui.ElementGreen, textColorGreen}, {tui.ElementRed, textColorRed}} {
		elements = append(elements, m.elementRow(word(e.id), e.c, e.id+".what"))
	}
	sample := "■■"
	if m.charset != tui.CharsetUnicode {
		sample = "##"
	}
	var lines []string
	for _, group := range []struct {
		title tui.TextID
		rows  []colorRow
	}{{textColorsFixed, fixed}, {textColorsElement, elements}} {
		lines = append(lines, m.title(group.title))
		for _, r := range group.rows {
			line := tui.Pad(tui.Escape(r.name), colorNameWidth) + " " + r.full.Render(sample) + " " + r.dim.Render(sample) + " " +
				r.fill.Render(" "+sample+" ") + "  "
			lines = append(lines, line+m.styles.Render(tui.StyleHint, m.styles.Truncate(tui.Escape(word(r.what)), max(width-lipgloss.Width(line), 0))))
		}
		lines = append(lines, "")
	}
	return append(lines, m.paragraph(textColorsLegend, width)...)
}

// colorsBlock is the Colors tab, a table that scrolls.
type colorsBlock struct {
	area *tui.ScrollArea
}

func newColorsBlock(m *model) (*colorsBlock, error) {
	area, err := tui.NewScrollArea(tui.ScrollAreaSpec{Keys: tui.ScrollAreaKeys{Up: actUp, Down: actDown,
		PageUp: actPageUp, PageDown: actPageDown, First: actFirst, Last: actLast}}, m.tabKeys("overview", "colors"))
	if err != nil {
		return nil, err
	}
	return &colorsBlock{area: area}, nil
}

func (b *colorsBlock) zones() []tui.FocusZone               { return []tui.FocusZone{tui.ZoneRows} }
func (b *colorsBlock) focus(tui.FocusZone)                  {}
func (b *colorsBlock) input(tui.FocusZone) tui.InputFocus   { return tui.InputNavigation }
func (b *colorsBlock) hints(tui.FocusZone) []tui.Hint       { return nil }
func (b *colorsBlock) paste(string)                         {}
func (b *colorsBlock) click(*model, tui.MouseResult)        {}
func (b *colorsBlock) wheel(res tui.MouseResult)            { b.area.Wheel(res.WheelSteps) }
func (b *colorsBlock) key(_ *model, k tea.KeyPressMsg) bool { return b.area.Update(k) }
func (b *colorsBlock) act(m *model, a tui.ActionID) bool {
	return m.zone == tui.ZoneRows && b.area.Act(a)
}

func (b *colorsBlock) draw(m *model, room tui.Rect) ([]string, []tui.Target) {
	view, ts := b.area.View(m.styles, m.colorTable(b.area.ContentWidth(room.Width)), nil, room.Width, room.Height)
	return strings.Split(view, "\n"), ts
}

func colorsCatalog() i18n.Catalogs[tui.TextID] {
	en := map[tui.TextID]string{
		textTabColors: "Colours", textTileBeds: "Beds", textTileBedsNote: "in 3 places",
		textTileDue: "To water", textTileDueNote: "since 3 days", textTileCrop: "Harvest", textTileCropNote: "this year",
		textTileDry: "Dry", textTileDryNote: "north bed",
		textColorsFixed: "Fixed meaning", textColorsElement: "Elements",
		textColorsLegend: "From the left: full colour, dimmed and as a weak area.",
	}
	de := map[tui.TextID]string{
		textTabColors: "Farbtafel", textTileBeds: "Beete", textTileBedsNote: "an 3 Orten",
		textTileDue: "Zu gießen", textTileDueNote: "seit 3 Tagen", textTileCrop: "Ernte", textTileCropNote: "dieses Jahr",
		textTileDry: "Trocken", textTileDryNote: "Nordbeet",
		textColorsFixed: "Feste Bedeutung", textColorsElement: "Elemente",
		textColorsLegend: "Von links: volle Farbe, gedämpft und als schwache Fläche.",
	}
	for _, c := range []struct {
		id                                 tui.TextID
		name, what, germanName, germanWhat string
	}{
		{textColorAccent, "Accent", "focus, selection, main button", "Akzent", "Fokus, Auswahl, wichtigste Schaltfläche"},
		{textColorSecondary, "Secondary", "second emphasis, such as groups", "Sekundär", "zweite Betonung, etwa Gruppen"},
		{textColorOK, "Success", "done, in order", "Erfolg", "erledigt, in Ordnung"},
		{textColorWarn, "Warning", "needs attention soon", "Warnung", "braucht bald Aufmerksamkeit"},
		{textColorFail, "Error", "failed, danger", "Fehler", "gescheitert, Gefahr"},
		{textColorInfo, "Info", "information, nothing to do", "Hinweis", "Information ohne Handlungsbedarf"},
		{textColorTurquoise, "Turquoise", "configuration, first series", "Türkis", "Konfiguration, erste Reihe"},
		{textColorBlue, "Blue", "folders, text documents", "Blau", "Ordner, Textdokumente"},
		{textColorViolet, "Violet", "pictures, second series", "Violett", "Bilder, zweite Reihe"},
		{textColorPink, "Pink", "sound and video", "Rosa", "Ton und Video"},
		{textColorOrange, "Orange", "presentations, amounts", "Orange", "Präsentationen, Mengen"},
		{textColorYellow, "Yellow", "archives", "Gelb", "Archive"},
		{textColorGreen, "Green", "tables", "Grün", "Tabellen"},
		{textColorRed, "Red", "PDF", "Rot", "PDF"},
	} {
		en[c.id], en[c.id+".what"] = c.name, c.what
		de[c.id], de[c.id+".what"] = c.germanName, c.germanWhat
	}
	return i18n.Catalogs[tui.TextID]{i18n.English: en, i18n.German: de}
}
