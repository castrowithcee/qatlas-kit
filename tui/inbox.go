package tui

import (
	"errors"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// InboxLimit is the number of messages an Inbox keeps; one more drops the oldest.
const InboxLimit = 50

// ActionInbox is the ID of the action InboxAction defines.
const ActionInbox ActionID = "messages"

// InboxAction is the action that opens the messages, with its help, explanation and command texts
// (TextCommandInbox is the Description for a Command that runs it). It has no standard key, because a standard
// key would be reserved in every tool: the application chooses level and key and opens the window itself. It
// is also what a click on the mark of Inbox.Mark runs.
func InboxAction(level KeyLevel, key string) Action {
	return Action{ID: ActionInbox, Level: level, DefaultKeys: []string{key}, Help: TextKeyInbox, Explain: TextExplainInbox}
}

// InboxEntry is one message. Title and Details are plain text the window escapes; neither may hold a secret.
type InboxEntry struct {
	// ID is stable and untranslated. A message with the ID of another one replaces it.
	ID string
	// Kind is MessageWarning, MessageError, or MessageStatus for an information, which every other value counts
	// as. A success is no message.
	Kind  MessageKind
	Title string
	// Details may hold several lines; empty is none.
	Details string
	// Time is when it happened, by the clock of the application; the zero value shows no time.
	Time time.Time
	// Action leads to the cause; empty is none. ActionLabel names it on its button, zero is "open".
	Action      ActionID
	ActionLabel TextID
}

// Inbox holds the messages of a running application, the newest first, in memory only: after a restart it is
// empty and the application reports again what still holds. It keeps at most InboxLimit of them. The zero
// value is empty and ready. It is not safe for concurrent use.
type Inbox struct{ entries []InboxEntry }

// Put adds e, in place of the message with its ID. It rejects a message without ID or title.
func (b *Inbox) Put(e InboxEntry) error {
	if e.ID == "" || strings.TrimSpace(e.Title) == "" {
		return errors.New("inbox: a message needs an ID and a title")
	}
	b.Remove(e.ID)
	at := slices.IndexFunc(b.entries, func(o InboxEntry) bool { return !o.Time.After(e.Time) })
	if at < 0 {
		at = len(b.entries)
	}
	b.entries = slices.Insert(b.entries, at, e)
	b.entries = b.entries[:min(len(b.entries), InboxLimit)]
	return nil
}

// Remove takes the message with id out, as the person does and as the application does once its cause is
// gone. An unknown id is no error.
func (b *Inbox) Remove(id string) {
	b.entries = slices.DeleteFunc(b.entries, func(e InboxEntry) bool { return e.ID == id })
}

// Clear takes every message out.
func (b *Inbox) Clear() { b.entries = nil }

// Entries are the messages, the newest first.
func (b *Inbox) Entries() []InboxEntry { return slices.Clone(b.entries) }

// Mark is the status mark of the header: the number of messages behind the glyph in the colour of the most
// severe one, a click on which runs ActionInbox. ok is false without a message, so nothing stands there.
func (b *Inbox) Mark(text Translator) (mark StatusMark, ok bool) {
	n := len(b.entries)
	if n == 0 {
		return StatusMark{}, false
	}
	worst := MessageStatus
	for _, e := range b.entries {
		if e.Kind == MessageError || e.Kind == MessageWarning && worst != MessageError {
			worst = e.Kind
		}
	}
	mark = StatusMark{Kind: StatusInfo, Text: text.Lookup(TextInboxMany, n), Short: []string{text.Lookup(TextInboxShort, n)},
		Rank: MarkAlways, Action: ActionInbox}
	switch worst {
	case MessageError:
		mark.Kind, mark.Glyph = StatusFail, GlyphFail
	case MessageWarning:
		mark.Kind, mark.Glyph = StatusWarn, GlyphWarning
	}
	if n == 1 {
		mark.Text = text.Lookup(TextInboxOne)
	}
	return mark, true
}

// InboxKeys are the actions of the key table the window of the messages reads.
type InboxKeys struct {
	// Back closes the window, Up and Down move between the messages and scroll a long one, Enter runs the action
	// of the marked message.
	Back, Up, Down, Enter ActionID
	// Remove takes the marked message out, RemoveAll every one.
	Remove, RemoveAll ActionID
	// PageUp, PageDown, First and Last, where the table has them, scroll a page and jump to the newest and the
	// oldest message.
	PageUp, PageDown, First, Last ActionID
}

// InboxViewSpec is what the window of the messages needs.
type InboxViewSpec struct {
	Keys InboxKeys
	// CloseOutside closes the window on a click beside it, as Back does; the default leaves the click to do
	// nothing.
	CloseOutside bool
}

// InboxView is the window of the messages of an Inbox, to be opened on a WindowStack. It reads the Inbox each
// time it draws, so it shows what the application has reported or taken back meanwhile, and the mark stays on
// its message as long as that one exists.
type InboxView struct {
	inbox  *Inbox
	spec   InboxViewSpec
	keys   *Keymap
	text   Translator
	scroll textScroll
	// sel is the ID of the marked message and at its place; reveal asks the next drawing to show it.
	sel    string
	at     int
	reveal bool
	// start and end are the lines of the marked message in the last drawing, and drawn its ID.
	start, end int
	drawn      string
}

// inboxRef is the start of the target item of a message.
const inboxRef = "\x00m"

// NewInboxView checks spec and returns the window with the newest message marked. It rejects a missing key of
// Back, Up, Down, Enter, Remove or RemoveAll, a key that names no action of keys and a key two entries share.
func NewInboxView(inbox *Inbox, spec InboxViewSpec, keys *Keymap, text Translator) (*InboxView, error) {
	if inbox == nil || keys == nil || text == nil {
		return nil, errors.New("the messages need an inbox, a key table and a translator")
	}
	k := spec.Keys
	err := errors.Join(checkKeys("inbox", keys, []namedKey{
		{"back", k.Back, true}, {"up", k.Up, true}, {"down", k.Down, true}, {"enter", k.Enter, true},
		{"remove", k.Remove, true}, {"remove all", k.RemoveAll, true}, {"page up", k.PageUp, false},
		{"page down", k.PageDown, false}, {"first", k.First, false}, {"last", k.Last, false},
	})...)
	if err != nil {
		return nil, err
	}
	return &InboxView{inbox: inbox, spec: spec, keys: keys, text: text}, nil
}

// Selected is the marked message; ok is false while there is none.
func (v *InboxView) Selected() (InboxEntry, bool) {
	entries := v.inbox.entries
	if len(entries) == 0 {
		return InboxEntry{}, false
	}
	i := slices.IndexFunc(entries, func(e InboxEntry) bool { return e.ID == v.sel })
	if i < 0 {
		// The marked message is gone: the mark takes the one at its place.
		i = min(v.at, len(entries)-1)
		v.reveal = v.sel != ""
	}
	v.sel, v.at = entries[i].ID, i
	return entries[i], true
}

func (v *InboxView) mark(i int) {
	entries := v.inbox.entries
	if len(entries) == 0 {
		return
	}
	i = max(min(i, len(entries)-1), 0)
	v.sel, v.at, v.reveal = entries[i].ID, i, true
}

// Update handles a key. act is Back, which closes the window, or the action of the marked message, which the
// application runs.
func (v *InboxView) Update(msg tea.KeyPressMsg) (act ActionID, handled bool) {
	for _, h := range v.navKeys() {
		if h != "" && v.keys.Is(msg, h, InputNavigation) {
			return v.Act(h)
		}
	}
	return "", false
}

func (v *InboxView) navKeys() []ActionID {
	k := v.spec.Keys
	return []ActionID{k.Back, k.Up, k.Down, k.Enter, k.Remove, k.RemoveAll, k.PageUp, k.PageDown, k.First, k.Last}
}

// Act runs one of the keys of the window as its key does.
func (v *InboxView) Act(id ActionID) (act ActionID, handled bool) {
	k := v.spec.Keys
	sel, ok := v.Selected()
	switch {
	case id == "":
		return "", false
	case id == k.Back:
		return id, true
	case id == k.Up:
		if v.start < v.scroll.offset {
			v.scroll.by(-1)
		} else {
			v.mark(v.at - 1)
		}
	case id == k.Down:
		if v.end > v.scroll.offset+v.scroll.page && v.scroll.offset < v.scroll.last {
			v.scroll.by(1)
		} else {
			v.mark(v.at + 1)
		}
	case id == k.Enter:
		return sel.Action, true
	case id == k.Remove:
		if ok {
			v.inbox.Remove(sel.ID)
		}
	case id == k.RemoveAll:
		v.inbox.Clear()
	case id == k.PageUp:
		v.scroll.by(-v.scroll.step())
	case id == k.PageDown:
		v.scroll.by(v.scroll.step())
	case id == k.First:
		v.mark(0)
	case id == k.Last:
		v.mark(len(v.inbox.entries) - 1)
	default:
		return "", false
	}
	return "", true
}

// Click handles a click on a target the window drew: a message marks it, a double click runs its action as
// Enter does, and a button acts as its key.
func (v *InboxView) Click(r MouseResult) (act ActionID, handled bool) {
	switch {
	case !r.Handled:
		return "", false
	case r.Zone == ZoneOutside:
		if !v.spec.CloseOutside {
			return "", false
		}
		return v.spec.Keys.Back, true
	}
	if id, ok := strings.CutPrefix(r.Item, inboxRef); ok {
		if i := slices.IndexFunc(v.inbox.entries, func(e InboxEntry) bool { return e.ID == id }); i >= 0 {
			v.sel, v.at = id, i
			if r.Double {
				return v.Act(v.spec.Keys.Enter)
			}
		}
		return "", true
	}
	return v.Act(r.Action)
}

// Wheel scrolls the messages, WheelTextLines a notch.
func (v *InboxView) Wheel(steps int) { v.scroll.by(steps * WheelTextLines) }

// Hints are the keys of the window: its buttons over the screen, the action bar in the workspace.
func (v *InboxView) Hints() []Hint {
	k := v.spec.Keys
	var hints []Hint
	if sel, ok := v.Selected(); ok {
		if sel.Action != "" {
			label := sel.ActionLabel
			if label == "" {
				label = TextInboxOpen
			}
			hints = append(hints, Hint{Action: k.Enter, Label: label})
		}
		hints = append(hints, Hint{Action: k.Up, Label: TextKeyUp, Kind: HintNavigation},
			Hint{Action: k.Down, Label: TextKeyDown, Kind: HintNavigation},
			Hint{Action: k.Remove, Label: TextInboxRemove, Priority: 1},
			Hint{Action: k.RemoveAll, Label: TextInboxRemoveAll, Priority: 2})
	}
	return append(hints, Hint{Action: k.Back, Label: TextHelpClose, Kind: HintAlways})
}

// buttons draws the hints of the window as buttons in rows of width cells.
func (v *InboxView) buttons(width int, styles Styles) ([]string, []Target) {
	var cells []buttonCell
	for _, h := range v.Hints() {
		if h.Kind == HintNavigation {
			continue
		}
		key := ""
		if g := v.keys.Hints([]Hint{h}, InputNavigation, v.text); len(g) > 0 {
			key = g[0].keyText()
		}
		kind := ButtonNormal
		if h.Action == v.spec.Keys.Enter {
			kind = ButtonPrimary
		}
		cells = append(cells, buttonCell{styles.button(kind, key, v.text.Lookup(h.Label), false), Target{Action: h.Action}})
	}
	return flowButtons(cells, width)
}

// kindMark is the glyph, the style and the word of the kind of a message.
func (v *InboxView) kindMark(kind MessageKind, styles Styles) (string, TextStyle, string) {
	switch kind {
	case MessageError:
		return styles.Glyph(GlyphFail), StyleFail, v.text.Lookup(TextInboxError)
	case MessageWarning:
		return styles.Glyph(GlyphWarning), StyleWarn, v.text.Lookup(TextInboxWarning)
	}
	return styles.Glyph(GlyphStatus), StyleActive, v.text.Lookup(TextInboxInfo)
}

// clock is the time of an entry, with the day where it is not that of the newest one.
func (v *InboxView) clock(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	y, m, d := at.Date()
	if ny, nm, nd := v.inbox.entries[0].Time.Date(); y != ny || m != nm || d != nd {
		return at.Format("2006-01-02 15:04")
	}
	return at.Format("15:04")
}

// rows are all messages in width cells; v.start and v.end are set to the lines of the marked one.
func (v *InboxView) rows(width int, styles Styles) []textRow {
	sel, ok := v.Selected()
	v.start, v.end = 0, 0
	if !ok {
		var rows []textRow
		for _, l := range Wrap(Escape(v.text.Lookup(TextInboxEmpty)), width) {
			rows = append(rows, textRow{text: styles.Render(StyleHint, l)})
		}
		return rows
	}
	inner := max(width-4, 1)
	var rows []textRow
	for _, e := range v.inbox.entries {
		marked := e.ID == sel.ID
		start := len(rows)
		glyph, style, word := v.kindMark(e.Kind, styles)
		meta := Escape(word)
		if at := v.clock(e.Time); at != "" {
			meta += "  " + at
		}
		// The title wraps beside the word and time; where that leaves too little, they take a line of their own.
		room := inner - lipgloss.Width(meta) - 2
		own := room < min(12, inner)
		if own {
			room = inner
		}
		title := Wrap(Escape(e.Title), room)
		add := func(text string, selected bool) {
			rows = append(rows, textRow{text: styles.Row(text, width, selected),
				targets: []Target{{Rect: Rect{Width: width, Height: 1}, Item: inboxRef + e.ID}}})
		}
		for i, l := range title {
			head := "  "
			if i == 0 {
				head = styles.Render(style, glyph) + " "
				if !own {
					l = Pad(l, room) + "  " + styles.Render(StyleHint, meta)
				}
			}
			add(head+l, marked)
		}
		if own {
			for _, l := range Wrap(meta, inner) {
				add("  "+styles.Render(StyleHint, l), marked)
			}
		}
		if e.Details != "" {
			for _, line := range strings.Split(e.Details, "\n") {
				for _, l := range Wrap(Escape(line), inner) {
					add("  "+l, false)
				}
			}
		}
		if marked {
			v.start, v.end = start, len(rows)
		}
	}
	return rows
}

// place appends the messages, cut to room lines of width cells, the last one for the scroll bar. The view keeps
// its place while messages come and go above the marked one.
func (v *InboxView) place(lines []string, targets []Target, room, width int, styles Styles) ([]string, []Target) {
	before := v.start
	rows := v.rows(max(width-1, 1), styles)
	if !v.reveal && v.drawn == v.sel {
		v.scroll.offset += v.start - before
	}
	v.drawn = v.sel
	if v.reveal {
		if v.end > v.scroll.offset+room {
			v.scroll.offset = v.end - room
		}
		v.scroll.offset = min(v.scroll.offset, v.start)
		v.reveal = false
	}
	start, end := v.scroll.window(len(rows), room)
	top := len(lines)
	lines, targets = place(lines, targets, rows[start:end], 0)
	return styles.scrollBar(lines, targets, scrollbar{part: &v.scroll, at: start, shown: end - start, total: len(rows)}, width-1, top, end-start, "")
}

// Overlay draws the window over screen, centred in room, with its buttons below the messages. ok is false
// where room is too small; the window then stands in the workspace with its keys in the action bar.
func (v *InboxView) Overlay(styles Styles, screen string, width, height int, room Rect) (view string, targets []Target, ok bool) {
	inner := min(dialogMaxInner, room.Width-8)
	if inner < dialogMinInner {
		return "", nil, false
	}
	buttons, bt := v.buttons(inner, styles)
	avail := room.Height - 2 - 1 - len(buttons)
	if avail < dialogMinDetails {
		return "", nil, false
	}
	lines, ts := v.place(nil, nil, avail, inner+1, styles)
	lines = append(lines, "")
	ts = append(ts, OffsetTargets(bt, 0, len(lines))...)
	lines = append(lines, buttons...)
	box, closing := styles.windowPanel(PanelSpec{Title: v.text.Lookup(TextInboxTitle), Lines: lines, Width: inner + 4, Height: len(lines) + 2,
		Focused: true, flush: true}, v.spec.Keys.Back)
	ts = append(ts, OffsetTargets(closing, -2, -1)...)
	top := room.Y + (room.Height-len(box))/2
	left := room.X + (room.Width-inner-4)/2
	targets = withOutside(v.spec.CloseOutside, v, OffsetTargets(ts, left+2, top+1), width, height,
		Rect{X: left, Y: top, Width: inner + 4, Height: len(box)})
	return overlay(screen, box, width, height, top, left, styles), targets, true
}

// View draws the window as the content of a workspace of width by height cells; its keys stand in the action bar.
func (v *InboxView) View(styles Styles, width, height int) (string, []Target) {
	width, height = max(width, 0), max(height, 0)
	if width == 0 || height == 0 {
		return finishPage(nil, nil, width, height)
	}
	lines := []string{styles.TitleLine(v.text.Lookup(TextInboxTitle), "", width), ""}
	var targets []Target
	if height > len(lines) {
		lines, targets = v.place(lines, targets, height-len(lines), width, styles)
	}
	return finishPage(lines, targets, width, height)
}

func (v *InboxView) windowTraits() windowTraits {
	return windowTraits{part: v, keys: v.keys, text: v.text, left: []ActionID{v.spec.Keys.Back}, act: v.Act}
}
