package tui

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	tooltipDelay = 500 * time.Millisecond
	tooltipStay  = 10 * time.Second
	tooltipWidth = 56 // the widest line of its text
)

// Tooltip shows a short text beside the target the pointer rests on: what the action of a button does with its key,
// what a sign without a label does, or in full what the screen cut short. An application that wants tooltips keeps
// one for the screen, beside its Hover, whose MouseMode reports the motion both read. The zero value is ready and on.
type Tooltip struct {
	// Off shows no tooltips.
	Off bool
	// Delay is how long the pointer rests on a target before its tooltip shows; zero takes half a second.
	Delay time.Duration
	// Stay is how long a tooltip shows at most, since no terminal reports that the pointer left its window; zero
	// takes ten seconds.
	Stay time.Duration

	// on is the target of the pointer. It stays when a key or a click ends the tooltip, so the next motion on the
	// same target does not bring it back.
	on    clickSpot
	x, y  int
	gen   int // tells a tick of the current target from a late one
	shown bool
	place Rect // where Draw put it, empty for nowhere
}

// TooltipSpec is what a tooltip needs of the screen it is drawn over.
type TooltipSpec struct {
	// Keys is the key table of the open page and Input its input focus: a tooltip names the keys that act there.
	Keys  *Keymap
	Input InputFocus
	Text  Translator
	// Width and Height are the size of the screen.
	Width, Height int
}

// TooltipTick is the message by which a tooltip shows and ends in time. The application hands it to Tooltip.Update
// like every other message.
type TooltipTick struct {
	gen int
	end bool
}

// Update reads every message the application gets, before it acts on it; m is the map of the frame on screen. The
// application runs cmd. changed is true where the tooltip came or went, so the application calls Draw again.
//
// A tooltip ends with its target, with every key, click, turn of the wheel, paste and change of the size, and in
// time. The next target shows its own at once while one stands.
func (t *Tooltip) Update(m *MouseMap, msg tea.Msg) (cmd tea.Cmd, changed bool) {
	stood := t.shown
	if t.Off || m == nil || !m.enabled {
		t.end()
		return nil, stood
	}
	switch msg := msg.(type) {
	case InputBatch:
		var cmds []tea.Cmd
		for _, one := range msg {
			c, ch := t.Update(m, one)
			cmds, changed = append(cmds, c), changed || ch
		}
		return tea.Batch(cmds...), changed
	case TooltipTick:
		switch {
		case msg.gen != t.gen:
			return nil, false
		case msg.end:
			t.end()
			return nil, stood
		}
		return t.show(), true
	case tea.MouseMotionMsg:
		if msg.Button != tea.MouseNone {
			break
		}
		target, spot, ok := m.tipped(msg.X, msg.Y)
		if spot == t.on {
			if !t.shown {
				t.x, t.y = msg.X, msg.Y
			}
			return nil, false
		}
		t.end()
		t.on, t.x, t.y = spot, msg.X, msg.Y
		switch {
		case !ok || !target.hasTip():
			return nil, stood
		case stood:
			return t.show(), true
		}
		return t.tick(t.Delay, tooltipDelay, false), false
	case tea.MouseMsg, tea.KeyPressMsg, tea.PasteMsg, tea.WindowSizeMsg:
	default:
		return nil, false
	}
	t.end()
	return nil, stood
}

func (t *Tooltip) show() tea.Cmd {
	t.shown = true
	return t.tick(t.Stay, tooltipStay, true)
}

// end takes the tooltip away and drops the ticks on their way.
func (t *Tooltip) end() {
	t.gen++
	t.shown, t.place = false, Rect{}
}

func (t *Tooltip) tick(after, standard time.Duration, end bool) tea.Cmd {
	if after <= 0 {
		after = standard
	}
	msg := TooltipTick{t.gen, end}
	return tea.Tick(after, func(time.Time) tea.Msg { return msg })
}

// Draw returns view, the finished screen of the frame m belongs to, with the tooltip over it: below its target, or
// above it where room ends there, and never on it. Where neither has room, none shows. The application calls it after
// Hover.Draw and for every newly drawn screen, so no tooltip stays where its target is gone. view stays as it is.
func (t *Tooltip) Draw(styles Styles, view string, m *MouseMap, spec TooltipSpec) string {
	t.place = Rect{}
	if !t.shown {
		return view
	}
	if m == nil || !m.enabled {
		t.end()
		return view
	}
	target, spot, _ := m.tipped(t.x, t.y)
	if spot != t.on {
		t.end()
		return view
	}
	lines := target.tipLines(styles, spec, min(tooltipWidth, spec.Width-4))
	if len(lines) == 0 {
		return view
	}
	width := 0
	for _, line := range lines {
		width = max(width, ansi.StringWidth(line))
	}
	at := target.Rect
	place := Rect{X: at.X, Y: at.Y + at.Height, Width: width + 4, Height: len(lines) + 2}
	if at.Width > place.Width {
		place.X = t.x // on a wide target, such as a row, it stands at the pointer
	}
	place.X = max(min(place.X, spec.Width-place.Width), 0)
	if place.Y+place.Height > spec.Height {
		place.Y = at.Y - place.Height
	}
	rows := strings.Split(view, "\n")
	if place.Y < 0 || place.Y+place.Height > len(rows) {
		return view
	}
	box := strings.Join(styles.PanelWith(PanelSpec{Lines: lines, Width: place.Width, Height: place.Height}), "\n")
	for i, line := range strings.Split(styles.Paint(box, place.Width, place.Height), "\n") {
		rows[place.Y+i] = pasteCells(rows[place.Y+i], line, place.X, place.Width, spec.Width)
	}
	t.place = place
	return strings.Join(rows, "\n")
}

// Pictures returns the pictures of the screen without those the tooltip of the last Draw covers, since a terminal
// draws a picture over the text.
func (t *Tooltip) Pictures(pictures []tea.Image) []tea.Image {
	p := t.place
	if p.Width == 0 {
		return pictures
	}
	return slices.DeleteFunc(slices.Clone(pictures), func(i tea.Image) bool {
		return i.X < p.X+p.Width && p.X < i.X+max(i.Width, 1) && i.Y < p.Y+p.Height && p.Y < i.Y+max(i.Height, 1)
	})
}

// tipAction is the action the tooltip of t explains, empty for none. An element with an Item reads its Action as a
// key, so only a button among them names the action it runs.
func (t Target) tipAction() ActionID {
	if t.tipFor != "" || t.Item != "" || t.Area != "" {
		return t.tipFor
	}
	return t.Action
}

// tipped is the target whose tooltip the cell shows and what tells it from another one. A target with nothing but a Tip
// takes no click, so its place tells it apart.
func (m *MouseMap) tipped(x, y int) (Target, clickSpot, bool) {
	t, ok := m.at(x, y, func(t Target) bool { return t.element() || t.Zone == "" && t.Tip != "" })
	if ok && !t.element() {
		return t, clickSpot{owner: t.Rect}, true
	}
	t, ok = m.under(x, y)
	return t, m.spot(x, y), ok
}

func (t Target) hasTip() bool {
	return !t.noTip && t.Zone != ZoneOutside && (t.Tip != "" || t.tipText != "" || t.tipAction() != "")
}

// tipLines are the lines of the tooltip of t, at most width cells wide, none for no tooltip.
func (t Target) tipLines(styles Styles, spec TooltipSpec, width int) []string {
	if !t.hasTip() || width < 1 || spec.Text == nil {
		return nil
	}
	text, key := t.Tip, ""
	if action := t.tipAction(); text == "" && action != "" && spec.Keys != nil {
		// The action bar holds the way that acts here, such as f4; the overview is named by one key everywhere.
		if spec.Keys.firstWay(action) == ActionActions {
			key, _ = spec.Keys.labelUnder(ActionActions, spec.Input)
		}
		if key == "" {
			key, _ = spec.Keys.labelUnder(action, spec.Input)
		}
		if i, ok := spec.Keys.index[action]; ok && t.tipText == "" {
			a := spec.Keys.actions[i]
			switch {
			case a.Explain != "":
				text = spec.Text.Lookup(a.Explain)
			case key != "":
				text = spec.Text.Lookup(a.Help)
			}
		}
	}
	if text == "" && t.tipText != "" {
		text = spec.Text.Lookup(t.tipText)
	}
	if text == "" {
		return nil
	}
	var lines []string
	for _, part := range strings.Split(text, "\n") {
		lines = append(lines, Wrap(Escape(part), width)...)
	}
	if key == "" {
		return lines
	}
	// In brackets, since a key can be a punctuation mark, and below the sentence where its last line is full.
	key = "[" + Escape(key) + "]"
	last := len(lines) - 1
	if ansi.StringWidth(lines[last])+2+ansi.StringWidth(key) > width {
		return append(lines, styles.Render(StyleFooterKey, styles.Truncate(key, width)))
	}
	lines[last] += "  " + styles.Render(StyleFooterKey, key)
	return lines
}
