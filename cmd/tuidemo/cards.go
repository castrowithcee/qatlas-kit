package main

import (
	"strconv"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The cards tab is a page the program draws itself, framed invented beds with a button each, and scrolls in a
// tui.ScrollArea.
const (
	textTabCards     tui.TextID = "demo.tab.cards"
	textCardsBed     tui.TextID = "demo.cards.bed"
	textCardsSoil    tui.TextID = "demo.cards.soil"
	textCardsDry     tui.TextID = "demo.cards.dry"
	textCardsWatered tui.TextID = "demo.cards.watered"
	textCardsWater   tui.TextID = "demo.cards.water"
	textCardsDone    tui.TextID = "demo.cards.done"
	textKeyNextBed   tui.TextID = "demo.key.nextbed"
)

const (
	cardsBeds = 5
	// cardsHeight is the rows of a card with its frame, and cardsButton the row of its button among them.
	cardsHeight = 7
	cardsButton = 5
	cardsItem   = "water:"
)

type cardsBlock struct {
	area    *tui.ScrollArea
	keys    *tui.Keymap
	watered [cardsBeds]bool
	marked  int
	focused bool
}

func newCardsBlock(m *model) (*cardsBlock, error) {
	keys := m.tabKeys("lists", "cards")
	area, err := tui.NewScrollArea(tui.ScrollAreaSpec{Keys: tui.ScrollAreaKeys{Up: actUp, Down: actDown,
		PageUp: actPageUp, PageDown: actPageDown, First: actFirst, Last: actLast}}, keys)
	if err != nil {
		return nil, err
	}
	return &cardsBlock{area: area, keys: keys}, nil
}

func (b *cardsBlock) zones() []tui.FocusZone             { return []tui.FocusZone{tui.ZoneRows} }
func (b *cardsBlock) focus(zone tui.FocusZone)           { b.focused = zone == tui.ZoneRows }
func (b *cardsBlock) input(tui.FocusZone) tui.InputFocus { return tui.InputNavigation }
func (b *cardsBlock) wheel(res tui.MouseResult)          { b.area.Wheel(res.WheelSteps) }
func (b *cardsBlock) paste(string)                       {}

func (b *cardsBlock) hints(tui.FocusZone) []tui.Hint {
	return []tui.Hint{{Action: actEnter, Label: textCardsWater, Priority: 1}, {Action: actNextBed, Label: textKeyNextBed, Priority: 2}}
}

func (b *cardsBlock) key(m *model, msg tea.KeyPressMsg) bool {
	for _, action := range []tui.ActionID{actEnter, actNextBed} {
		if b.keys.Is(msg, action, tui.InputNavigation) {
			return b.act(m, action)
		}
	}
	return b.area.Update(msg)
}

func (b *cardsBlock) click(m *model, res tui.MouseResult) {
	for i := range cardsBeds {
		if res.Item == cardsItem+strconv.Itoa(i) {
			b.water(m, i)
		}
	}
}

func (b *cardsBlock) act(m *model, action tui.ActionID) bool {
	if m.zone != tui.ZoneRows {
		return false
	}
	switch action {
	case actEnter:
		b.water(m, b.marked)
	case actNextBed:
		b.marked = (b.marked + 1) % cardsBeds
		row := b.marked * cardsHeight
		if b.marked > 0 {
			row += cardsButton
		}
		b.area.Show(row)
	default:
		return b.area.Act(action)
	}
	return true
}

func (b *cardsBlock) water(m *model, bed int) {
	b.marked, b.watered[bed] = bed, true
	m.say(tui.MessageStatus, m.text.Lookup(textCardsDone, bed+1))
}

// cards are the rows of all beds in width cells and the targets of their buttons.
func (b *cardsBlock) cards(m *model, width int) (lines []string, targets []tui.Target) {
	text := func(id tui.TextID) string { return tui.Escape(m.text.Lookup(id)) }
	for i := range cardsBeds {
		state := textCardsDry
		if b.watered[i] {
			state = textCardsWatered
		}
		button := m.styles.Button(tui.ButtonNormal, m.text.Lookup(textCardsWater), b.focused && i == b.marked)
		targets = append(targets, tui.Target{Rect: tui.Rect{X: 2, Y: len(lines) + cardsButton, Width: lipgloss.Width(button), Height: 1},
			Zone: tui.ZoneRows, Item: cardsItem + strconv.Itoa(i)})
		lines = append(lines, m.styles.Panel(tui.Escape(m.text.Lookup(textCardsBed, i+1)), "",
			[]string{text(textCardsSoil), text(state), "", "", button}, width, cardsHeight, b.focused && i == b.marked)...)
	}
	return lines, targets
}

func (b *cardsBlock) draw(m *model, room tui.Rect) ([]string, []tui.Target) {
	lines := []string{m.title(textTabCards), ""}
	rows, targets := b.cards(m, b.area.ContentWidth(room.Width))
	view, ts := b.area.View(m.styles, rows, targets, room.Width, max(room.Height-len(lines), 0))
	return underNote(lines, view, ts)
}

func cardsCatalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			textTabCards:     "Cards",
			textCardsBed:     "Bed %d",
			textCardsSoil:    "Invented soil: loam",
			textCardsDry:     "State: dry",
			textCardsWatered: "State: watered",
			textCardsWater:   "water",
			textCardsDone:    "Bed %d watered",
			textKeyNextBed:   "next bed",
		},
		i18n.German: {
			textTabCards:     "Karten",
			textCardsBed:     "Beet %d",
			textCardsSoil:    "Erfundener Boden: Lehm",
			textCardsDry:     "Zustand: trocken",
			textCardsWatered: "Zustand: gegossen",
			textCardsWater:   "gießen",
			textCardsDone:    "Beet %d gegossen",
			textKeyNextBed:   "nächstes Beet",
		},
	}
}
