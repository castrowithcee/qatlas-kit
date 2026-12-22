package main

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The notices tab shows one tui.Notice of each kind, two short and two long ones. The warning has a button
// that removes its cause, and the notice with it.
const (
	textTabNotices     tui.TextID = "demo.tab.notices"
	textNoticeInfo     tui.TextID = "demo.notice.info"
	textNoticeInfoText tui.TextID = "demo.notice.info.text"
	textNoticeDone     tui.TextID = "demo.notice.done"
	textNoticeDoneText tui.TextID = "demo.notice.done.text"
	textNoticeTank     tui.TextID = "demo.notice.tank"
	textNoticeTankText tui.TextID = "demo.notice.tank.text"
	textNoticeValve    tui.TextID = "demo.notice.valve"
	textNoticeValveTxt tui.TextID = "demo.notice.valve.text"
	textKeyRefill      tui.TextID = "demo.key.refill"
)

type noticesBlock struct {
	notices []*tui.Notice
	// tank is the warning, nil once its button removed the cause.
	tank *tui.Notice
	// cursor is the notice the keys act on; follow brings it into view at the next drawing.
	cursor  int
	follow  bool
	focused bool
	offset  int
}

func newNoticesBlock(m *model) (*noticesBlock, error) {
	b := &noticesBlock{}
	for _, spec := range []tui.NoticeSpec{
		{ID: "winter", Kind: tui.NoticeInfo, Title: m.text.Lookup(textNoticeInfo), Text: m.text.Lookup(textNoticeInfoText)},
		{ID: "saved", Kind: tui.NoticeSuccess, Title: m.text.Lookup(textNoticeDone), Text: m.text.Lookup(textNoticeDoneText)},
		{ID: "tank", Kind: tui.NoticeWarning, Title: m.text.Lookup(textNoticeTank), Text: m.text.Lookup(textNoticeTankText),
			Button: m.text.Lookup(textKeyRefill)},
		{ID: "valve", Kind: tui.NoticeError, Title: m.text.Lookup(textNoticeValve), Text: m.text.Lookup(textNoticeValveTxt)},
	} {
		n, err := tui.NewNotice(spec)
		if err != nil {
			return nil, err
		}
		if spec.ID == "tank" {
			b.tank = n
		}
		b.notices = append(b.notices, n)
	}
	return b, nil
}

func (b *noticesBlock) refill() {
	b.notices = slices.DeleteFunc(b.notices, func(n *tui.Notice) bool { return n == b.tank })
	b.tank = nil
	b.cursor = min(b.cursor, len(b.notices)-1)
}

// move marks the next foldable notice in direction dir and reports whether there is one.
func (b *noticesBlock) move(dir int) bool {
	for i := b.cursor + dir; i >= 0 && i < len(b.notices); i += dir {
		if b.notices[i].Foldable() {
			b.cursor, b.follow = i, true
			return true
		}
	}
	return false
}

// settle marks another notice that folds, where there is one, without scrolling to it.
func (b *noticesBlock) settle() {
	if !b.move(1) {
		b.move(-1)
	}
	b.follow = false
}

func (b *noticesBlock) zones() []tui.FocusZone             { return []tui.FocusZone{tui.ZoneRows} }
func (b *noticesBlock) focus(zone tui.FocusZone)           { b.focused = zone == tui.ZoneRows }
func (b *noticesBlock) input(tui.FocusZone) tui.InputFocus { return tui.InputNavigation }
func (b *noticesBlock) wheel(res tui.MouseResult)          { b.offset += res.WheelSteps * tui.WheelTextLines }
func (b *noticesBlock) paste(string)                       {}

func (b *noticesBlock) hints(tui.FocusZone) []tui.Hint {
	var hints []tui.Hint
	if b.notices[b.cursor].Foldable() {
		hints = append(hints, tui.Hint{Action: actEnter, Label: tui.TextSectionsFold, Priority: 1})
	}
	if b.tank != nil {
		hints = append(hints, tui.Hint{Action: actRefill, Label: textKeyRefill, Priority: 1})
	}
	return hints
}

func (b *noticesBlock) key(m *model, msg tea.KeyPressMsg) bool {
	for _, id := range []tui.ActionID{actUp, actDown, actEnter, actRefill} {
		if m.pageKeys().Is(msg, id, tui.InputNavigation) {
			return b.act(m, id)
		}
	}
	return false
}

func (b *noticesBlock) click(_ *model, res tui.MouseResult) {
	for i, n := range b.notices {
		button, handled := n.Click(res)
		if button {
			b.refill()
			return
		}
		if handled {
			b.cursor = i
			return
		}
	}
}

func (b *noticesBlock) act(m *model, action tui.ActionID) bool {
	if m.zone != tui.ZoneRows {
		return false
	}
	switch action {
	case actUp:
		return b.move(-1)
	case actDown:
		return b.move(1)
	case actEnter:
		b.notices[b.cursor].Toggle()
		b.follow = true
	case actRefill:
		if b.tank == nil {
			return false
		}
		b.refill()
	default:
		return false
	}
	return true
}

func (b *noticesBlock) draw(m *model, room tui.Rect) ([]string, []tui.Target) {
	head := []string{m.title(textTabNotices), ""}
	rows := max(room.Height-len(head), 0)
	// Whether a notice folds depends on the width, so it is known only once all are drawn.
	for _, n := range b.notices {
		n.Rows(m.styles, room.Width, false)
	}
	if !b.notices[b.cursor].Foldable() {
		b.settle()
	}
	var lines []string
	var targets []tui.Target
	top, end := 0, 0
	for i, n := range b.notices {
		card, ts := n.Rows(m.styles, room.Width, b.focused && i == b.cursor)
		if i == b.cursor {
			top, end = len(lines), len(lines)+len(card)
		}
		targets = append(targets, tui.OffsetTargets(ts, 0, len(lines))...)
		lines = append(lines, card...)
	}
	if b.follow {
		b.offset, b.follow = min(max(b.offset, end-rows), top), false
	}
	b.offset = max(min(b.offset, len(lines)-rows), 0)
	// A target that is not wholly in view is left out, so no click lands above or below the room.
	shown := []tui.Target{{Rect: tui.Rect{Width: room.Width, Height: rows}, Zone: tui.ZoneRows}}
	for _, t := range tui.OffsetTargets(targets, 0, -b.offset) {
		if t.Rect.Y >= 0 && t.Rect.Y+t.Rect.Height <= rows {
			shown = append(shown, t)
		}
	}
	view := lines[b.offset:min(b.offset+rows, len(lines))]
	return underNote(head, strings.Join(view, "\n"), shown)
}

func noticesCatalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			textTabNotices:     "Notices",
			textNoticeInfo:     "Winter plan",
			textNoticeInfoText: "Watering runs once a week.",
			textNoticeDone:     "Plan saved",
			textNoticeDoneText: "A copy is on the second disk.",
			textNoticeTank:     "Water tank is low",
			textNoticeTankText: "The tank holds about 40 litres and the beds need 120 litres until Friday. Refill the tank or move the herb bed to next week.",
			textNoticeValve:    "Valve of bed 3 does not answer",
			textNoticeValveTxt: "The last three calls had no reply.\nCheck the cable at the valve and the power of the pump. The bed gets no water until the valve answers.",
			textKeyRefill:      "refill the tank",
		},
		i18n.German: {
			textTabNotices:     "Hinweise",
			textNoticeInfo:     "Winterplan",
			textNoticeInfoText: "Gegossen wird einmal pro Woche.",
			textNoticeDone:     "Plan gespeichert",
			textNoticeDoneText: "Eine Kopie liegt auf der zweiten Platte.",
			textNoticeTank:     "Wassertank fast leer",
			textNoticeTankText: "Der Tank fasst noch etwa 40 Liter, die Beete brauchen bis Freitag 120 Liter. Füllen Sie den Tank oder verschieben Sie das Kräuterbeet auf nächste Woche.",
			textNoticeValve:    "Ventil von Beet 3 antwortet nicht",
			textNoticeValveTxt: "Die letzten drei Aufrufe blieben ohne Antwort.\nPrüfen Sie das Kabel am Ventil und den Strom der Pumpe. Das Beet bekommt kein Wasser, bis das Ventil antwortet.",
			textKeyRefill:      "Tank füllen",
		},
	}
}
