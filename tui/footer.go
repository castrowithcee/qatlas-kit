package tui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
)

// HintKind says where a hint stands and how it gives way when a line runs short.
type HintKind uint8

const (
	// HintNormal stands at the left and is dropped by its priority.
	HintNormal HintKind = iota
	// HintAnswer is an answer of an open question: its label is shortened, the hint is never dropped.
	HintAnswer
	// HintAlways stays at every width, such as the help key.
	HintAlways
	// HintNavigation moves through the screen: it stands dimmed at the right and is dropped first.
	HintNavigation
)

// Hint is one group of a key line: the keys of Action, then the text Label. Priority orders the normal
// hints when the line runs short: a lower priority stays longer, and of equal ones the later goes first.
// A hint without an action is text alone; a hint whose action has no key that acts in the input focus of
// the screen is left out, so a line never names a key that does nothing. With WhileTyping the keys are those
// the screen acts on in a text focus too, text keys included, so the hint names them there.
type Hint struct {
	Action   ActionID
	Label    TextID
	Priority int
	Kind     HintKind
	// WhileTyping names every key of Action, also the keys that type a character, for a screen that acts on
	// them before it reads text. Only a screen that does so sets it.
	WhileTyping bool
	// Button is the look of the hint where a line draws it as a button, as the footer of the frame does: the most
	// important action of the page is ButtonPrimary, one that destroys ButtonDanger. It never changes the place.
	Button ButtonKind
}

// FooterLook says how the footer of the frame draws its hints.
type FooterLook uint8

const (
	// FooterButtons draws every hint with a key and a label as a button, as KeyButton does. Hints that move
	// through the screen and the position stay dimmed text.
	FooterButtons FooterLook = iota
	// FooterPlain draws the key and beside it the dimmed label, without a fill.
	FooterPlain
)

// HintKey is one action of a drawn hint and the keys that trigger it now.
type HintKey struct {
	Action ActionID
	Keys   string
}

// HintGroup is a hint as a line draws it. Hints whose labels read the same in the language of the line
// share one group: their keys are joined by "/" in front of the label, at the place of the first and with
// the lowest priority of them. A language whose words are longer can so fold two hints into one by giving
// them the same text, instead of leaving one out.
type HintGroup struct {
	Keys     []HintKey
	Label    string
	Kind     HintKind
	Priority int
	// Button is the heaviest look of the folded hints, danger before primary before normal.
	Button ButtonKind
}

// Text is the group as plain text: its keys joined by "/", a blank and the label.
func (g HintGroup) Text() string {
	keys := g.keyText()
	switch {
	case keys == "":
		return g.Label
	case g.Label == "":
		return keys
	}
	return keys + " " + g.Label
}

func (g HintGroup) keyText() string {
	keys := make([]string, len(g.Keys))
	for i, k := range g.Keys {
		keys[i] = k.Keys
	}
	return strings.Join(keys, "/")
}

// Hints resolves hints for a screen in the input focus focus: each action to the keys that act there,
// each label to its text in text. A hint whose action has no such key is left out; an action the table
// does not know shows as its placeholder "{id}", so the mistake is visible; a hint of an action that only
// another page sees is left out whole. Hints with the same label text and kind fold into one group. Keys
// and labels are escaped.
func (k *Keymap) Hints(hints []Hint, focus InputFocus, text Translator) []HintGroup {
	var groups []HintGroup
	type foldKey struct {
		label string
		kind  HintKind
	}
	at := map[foldKey]int{}
	for _, h := range hints {
		label := ""
		if h.Label != "" {
			label = Escape(lookup(text, h.Label))
		}
		var key *HintKey
		if k != nil && k.otherPage(h.Action) {
			continue
		}
		if h.Action != "" {
			at := focus
			if h.WhileTyping && focus == InputText {
				at = InputNavigation
			}
			keys, ok := k.hintKeys(h.Action, at)
			if ok && keys == "" {
				continue
			}
			key = &HintKey{Action: h.Action, Keys: Escape(keys)}
		}
		if key == nil && label == "" {
			continue
		}
		fold := foldKey{label, h.Kind}
		if i, ok := at[fold]; ok && label != "" {
			g := &groups[i]
			g.Priority = min(g.Priority, h.Priority)
			g.Button = max(g.Button, h.Button)
			if key != nil && !slices.ContainsFunc(g.Keys, func(k HintKey) bool { return k.Action == key.Action }) {
				g.Keys = append(g.Keys, *key)
			}
			continue
		}
		g := HintGroup{Label: label, Kind: h.Kind, Priority: h.Priority, Button: h.Button}
		if key != nil {
			g.Keys = []HintKey{*key}
		}
		at[fold] = len(groups)
		groups = append(groups, g)
	}
	return groups
}

// hintKeys is the label of the keys of id under focus; false for an action the table does not know, which
// reads as its placeholder.
func (k *Keymap) hintKeys(id ActionID, focus InputFocus) (string, bool) {
	if k != nil {
		if label, ok := k.labelUnder(id, focus); ok {
			return label, true
		}
	}
	return "{" + string(id) + "}", false
}

func lookup(text Translator, id TextID) string {
	if text == nil {
		return string(id)
	}
	return text.Lookup(id)
}

// footerItem is one group of the footer with what decides whether it stays.
type footerItem struct {
	group HintGroup
	right bool
	// position is the plain position text at the right; it names no key.
	position bool
	// button draws the group as a button.
	button bool
	index  int
}

// cells is the width of the item in every colour profile: a button counts as its plain form "[ key label ]",
// which is one cell wider than the filled one, so the rows of the footer do not depend on the styles.
func (it footerItem) cells() int {
	if it.button {
		return lipgloss.Width(it.group.Text()) + 4
	}
	return lipgloss.Width(it.group.Text())
}

// gap is the number of blanks after the item. A filled button leaves the last of its cells blank.
func (it footerItem) gap() int {
	if it.button {
		return 1
	}
	return len(footerGap)
}

// footerGap stands between two groups of the footer.
const footerGap = "  "

// minAnswerLabel is the number of cells an answer's label keeps at least before the line is cut instead.
const minAnswerLabel = 1

// footerItems are the groups of the footer in order and the position at the right end.
func footerItems(groups []HintGroup, position string, look FooterLook) []footerItem {
	items := make([]footerItem, 0, len(groups)+1)
	for i, g := range groups {
		items = append(items, footerItem{group: g, right: g.Kind == HintNavigation, index: i,
			button: look != FooterPlain && g.Kind != HintNavigation && len(g.Keys) > 0 && g.Label != ""})
	}
	if position = Escape(position); position != "" {
		items = append(items, footerItem{group: HintGroup{Label: position}, right: true, position: true, index: len(groups)})
	}
	return items
}

// dropOrder ranks an item for dropping, higher first: navigation before the position before the normal
// hints, the normal hints by priority, and among equals the later one. Answers and hints that always stay
// are never dropped.
func (it footerItem) dropOrder() (class, rank int, droppable bool) {
	switch {
	case it.group.Kind == HintNavigation:
		return 2, 0, true
	case it.position:
		return 1, 0, true
	case it.group.Kind == HintNormal:
		return 0, it.group.Priority, true
	}
	return 0, 0, false
}

// FooterMinWorkspace is the least number of rows the workspace keeps with a footer of two lines: in a terminal so
// low that it would keep fewer, the footer stays one line. The rows of the usage line and of a message are not
// counted.
const FooterMinWorkspace = 8

// footerRows is the number of lines the footer takes at width: one where max is 1 or the groups at the left fit,
// else two. Navigation and position open no line of their own, they give way first. It depends on the plain texts
// alone, so it needs no styles.
func footerRows(items []footerItem, width, max int) int {
	if max == 1 || width <= 0 || sideWidth(items, false, false) <= width {
		return 1
	}
	return 2
}

// splitFooter divides items over two lines: the groups at the left fill the first line, the rest and the
// groups at the right end stand in the second. A group is never broken, so one that is wider than the
// line stands alone in its line.
func splitFooter(items []footerItem, width int) (first, second []footerItem) {
	var left, right []footerItem
	for _, it := range items {
		if it.right {
			right = append(right, it)
		} else {
			left = append(left, it)
		}
	}
	n := 0
	for n < len(left) && footerWidth(left[:n+1]) <= width {
		n++
	}
	if n == 0 && len(left) > 0 {
		n = 1
	}
	return left[:n], append(append([]footerItem(nil), left[n:]...), right...)
}

// fitsRows reports whether items fit width in rows lines (1 or 2).
func fitsRows(items []footerItem, width, rows int) bool {
	if rows < 2 {
		return footerWidth(items) <= width
	}
	first, second := splitFooter(items, width)
	return footerWidth(first) <= width && footerWidth(second) <= width
}

// fitFooter drops groups until the footer fits width in rows lines, then shortens the labels of the
// answers, the longest first. The remaining groups keep their order.
func (s Styles) fitFooter(items []footerItem, width, rows int) []footerItem {
	items = append([]footerItem(nil), items...)
	for !fitsRows(items, width, rows) {
		drop := -1
		var bestClass, bestRank int
		for i, it := range items {
			class, rank, ok := it.dropOrder()
			if !ok {
				continue
			}
			if drop < 0 || class > bestClass || class == bestClass && (rank > bestRank || rank == bestRank && it.index > items[drop].index) {
				drop, bestClass, bestRank = i, class, rank
			}
		}
		if drop < 0 {
			break
		}
		items = append(items[:drop], items[drop+1:]...)
	}
	for !fitsRows(items, width, rows) {
		cut := -1
		for i, it := range items {
			w := lipgloss.Width(it.group.Label)
			if it.group.Kind == HintAnswer && w > minAnswerLabel && (cut < 0 || w > lipgloss.Width(items[cut].group.Label)) {
				cut = i
			}
		}
		if cut < 0 {
			break
		}
		label := items[cut].group.Label
		items[cut].group.Label = s.Truncate(label, lipgloss.Width(label)-1)
	}
	return items
}

// footerWidth is the width of items in one line, with the gap of each item before the next one of its side and
// between both sides.
func footerWidth(items []footerItem) int {
	return sideWidth(items, false, len(items) > 0) + sideWidth(items, true, false)
}

// sideWidth is the width of the items at the right end, or else of those at the left. With trail the gap after
// the last one counts where the other side has an item too.
func sideWidth(items []footerItem, right, trail bool) int {
	total, gap, other := 0, 0, false
	for _, it := range items {
		if it.right != right {
			other = true
			continue
		}
		total += gap + it.cells()
		gap = it.gap()
	}
	if trail && other {
		total += gap
	}
	return total
}

// footer draws a key line of plain hints as one line of width cells, as the dialogs and lists do.
func (s Styles) footer(groups []HintGroup, position string, width int) (string, []Target) {
	lines, targets := s.footerLines(footerItems(groups, position, FooterPlain), width, 1)
	return lines[0], targets
}

// footerLines draws items in exactly rows lines (1 or 2) of width cells: the buttons and plain hints at the
// left, navigation and position dimmed at the right end of the last line. Each key of a group is a target for
// its action, the label one for the first action of the group; the targets of a button cover it whole, and all
// count their Y from the first line. What does not fit leaves in the order of dropOrder, and a line too narrow
// for the groups that stay is cut.
func (s Styles) footerLines(items []footerItem, width, rows int) ([]string, []Target) {
	items = s.fitFooter(items, width, rows)
	parts := [][]footerItem{items}
	if rows >= 2 {
		if fitsRows(items, width, 1) {
			parts = [][]footerItem{items, nil}
		} else {
			first, second := splitFooter(items, width)
			parts = [][]footerItem{first, second}
		}
	}
	lines := make([]string, len(parts))
	var targets []Target
	for y, part := range parts {
		line, ts := s.footerRow(part, width)
		lines[y] = line
		targets = append(targets, OffsetTargets(ts, 0, y)...)
	}
	return lines, targets
}

// footerRow draws one line of the footer from items.
func (s Styles) footerRow(items []footerItem, width int) (string, []Target) {
	var b strings.Builder
	var targets []Target
	x := 0
	place := func(right bool) {
		gap := 0
		for _, it := range items {
			if it.right != right {
				continue
			}
			b.WriteString(strings.Repeat(" ", gap))
			x += gap
			line, spans := s.hintGroup(it.group, it.right)
			if it.button {
				line, spans = s.hintButton(it.group)
			}
			b.WriteString(Pad(line, it.cells()))
			for _, sp := range spans {
				if r, ok := clipRect(Rect{X: x + sp.start, Width: sp.end - sp.start, Height: 1}, width); ok {
					targets = append(targets, Target{Rect: r, Action: sp.action})
				}
			}
			x += it.cells()
			gap = it.gap()
		}
	}
	place(false)
	if right := sideWidth(items, true, false); right > 0 {
		pad := max(width-right-x, 0)
		if x > 0 {
			pad = max(pad, 1)
		}
		b.WriteString(strings.Repeat(" ", pad))
		x += pad
		place(true)
	}
	return Pad(Clip(b.String(), width), width), targets
}

// hintButton draws one group as a button and returns the cells of its actions, which cover it without a gap:
// the first key begins with the button, every further one with the stroke before it, and the label belongs to
// the first action.
func (s Styles) hintButton(g HintGroup) (string, []actionSpan) {
	line := s.KeyButton(g.Button, g.keyText(), g.Label)
	width := lipgloss.Width(line)
	label := width - lipgloss.Width(g.Label) - 2 // the fill of the label has a blank on each side
	spans := make([]actionSpan, 0, len(g.Keys)+1)
	if len(g.Keys) == 1 {
		return line, append(spans, actionSpan{0, width, g.Keys[0].Action})
	}
	x := label - 1 - lipgloss.Width(g.keyText()) // a blank stands between the keys and the fill
	start := 0
	for i, k := range g.Keys {
		x += lipgloss.Width(k.Keys)
		end := x
		if i == len(g.Keys)-1 {
			end = label
		}
		spans = append(spans, actionSpan{start, end, k.Action})
		start = end
		x++
	}
	return line, append(spans, actionSpan{label, width, g.Keys[0].Action})
}

// actionSpan is the cells of a drawn hint that trigger one action.
type actionSpan struct {
	start, end int
	action     ActionID
}

// hintGroup draws one group, dimmed as a whole where dim is set, and returns the cells of its actions.
func (s Styles) hintGroup(g HintGroup, dim bool) (string, []actionSpan) {
	keyStyle := StyleFooterKey
	if dim {
		keyStyle = StyleHint
	}
	var b strings.Builder
	var spans []actionSpan
	x := 0
	for i, k := range g.Keys {
		if i > 0 {
			b.WriteString(s.Render(keyStyle, "/"))
			x++
		}
		w := lipgloss.Width(k.Keys)
		b.WriteString(s.Render(keyStyle, k.Keys))
		spans = append(spans, actionSpan{x, x + w, k.Action})
		x += w
	}
	if g.Label == "" {
		return b.String(), spans
	}
	if len(g.Keys) > 0 {
		b.WriteString(" ")
		x++
	}
	b.WriteString(s.Render(StyleHint, g.Label))
	if len(g.Keys) > 0 {
		spans = append(spans, actionSpan{x, x + lipgloss.Width(g.Label), g.Keys[0].Action})
	}
	return b.String(), spans
}
