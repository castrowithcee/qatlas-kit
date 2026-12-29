package tui

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// ActionOverviewKeys are the actions of the key table the action overview reads. They act inside the overview and
// are not listed in it unless ActionOverviewSpec names them, nor are their second ways (Action.SecondWayOf).
type ActionOverviewKeys struct {
	// Up and Down move the selection and stop at the ends. PageUp and PageDown, where the table has them,
	// move by a page, and First and Last jump to the ends.
	Up, Down, PageUp, PageDown, First, Last ActionID
	// Enter hands over the action of the selected row, as its own key does; it also ends a typed filter.
	Enter ActionID
	// Search starts typing a filter over keys, short names and sentences. In the flat look the search has the
	// focus from the start, so it is typed there as any character.
	Search ActionID
	// Back ends the filter, and without one closes the overview; in the flat look it closes at once.
	Back ActionID
	// Overview is the action that opens the overview, ActionActions in the standard table; its key closes the
	// overview again.
	Overview ActionID
}

// ActionOverviewRow is one row of ActionOverviewSpec.Screen.
type ActionOverviewRow struct {
	// Action is the action the row hands over; its second ways stand in the row.
	Action ActionID
	// Name is the short name of this row, used instead of Action.Help. Empty keeps Action.Help.
	Name TextID
	// Explain is the sentence of this row, used instead of Action.Explain. Empty keeps Action.Explain.
	Explain TextID
	// Section is the subsection of "This screen" the row stands in. Empty puts the row before the subsections.
	Section TextID
}

// ActionOverviewSpec is the keys the action overview reads and how it closes. Without Screen and Everywhere, what it
// shows comes from the key table: the actions of the page of the Keymap it is built with. With either of them
// it shows exactly the rows of the lists. Hints adds rows to both.
type ActionOverviewSpec struct {
	Keys ActionOverviewKeys
	// Screen are the rows of "This screen", Everywhere the actions of "Everywhere", each in the order shown.
	// Action.Group has no effect with them.
	Screen     []ActionOverviewRow
	Everywhere []ActionID
	// Targets are places the overview leads to without a key, such as a section of the settings, behind "Everywhere" in
	// their order. Each needs Action, an ID of the application that the key table need not hold, and Name; Section is not
	// read. The overview hands Action over as that of any row. Default: nil.
	Targets []ActionOverviewRow
	// Hints are the actions the page shows in its action bar: those of FrameSpec.Bar and FrameSpec.Footer. One that has
	// no row yet, such as enter, search and back, which the overview reads itself, gets one in "This screen" with the
	// label of the hint, so every button of the bar has its key here, also one the bar has no room for. Moves get none.
	// Default: nil, only the rows above; a WindowStack then sets the actions of the page it drew last.
	Hints []Hint
	// CloseOutside closes the overview drawn by Overlay on a click outside its frame, as Keys.Back does. The
	// default leaves such a click without effect.
	CloseOutside bool
	// FieldLook draws the filter line framed, the zero value, or flat, with a line below it.
	FieldLook FieldLook
	// GroupColors are the element colours of the icons of a group, by its heading: TextHelpKeysScreen,
	// TextHelpKeysAll or an Action.Group. A group without an entry is turquoise for "This screen", violet for
	// "Everywhere" and blue otherwise; ElementPlain leaves its icons as Styles.Icon draws them. The icons show in
	// the flat look.
	GroupColors map[TextID]ElementColor
}

const (
	// actionOverviewMaxInner is the widest text of the overview over the screen, actionOverviewMinInner the narrowest
	// before it gives way to View, and actionOverviewMinBody the fewest rows of the list it keeps.
	actionOverviewMaxInner = 76
	actionOverviewMinInner = 30
	actionOverviewMinBody  = 3
	// actionOverviewKeyW and actionOverviewNameW cap the key and name columns; actionOverviewMinSentence is the
	// narrowest sentence column before the sentence moves under the name.
	actionOverviewKeyW        = 16
	actionOverviewNameW       = 18
	actionOverviewMinSentence = 28
)

// keyRowRef starts the target item of a row of the overview, followed by the action of the row; filterRef is
// the target item of the filter line.
const keyRowRef = "\x00K"

// ActionOverview is the open action overview: the actions of the main levels that act on the active page and
// those without a page, one row each with its keys, short name and sentence, in groups, over the screen as a
// Modal. It holds the selection and the filter.
type ActionOverview struct {
	spec      ActionOverviewSpec
	keys      *Keymap
	text      Translator
	cursor    int
	offset    int
	page      int
	query     textLine
	searching bool
	chosen    bool
	// spans are the rows of the last drawing and drawn its width and height in lines. placed is the drawn in which
	// the scroll bar chose offset, which then stays as it is until the selection moves.
	spans         []keySpan
	drawn, placed [2]int
}

func (o *ActionOverview) groupColor(group TextID) ElementColor {
	if c, ok := o.spec.GroupColors[group]; ok {
		return c
	}
	switch group {
	case TextHelpKeysScreen:
		return ElementTurquoise
	case TextHelpKeysAll:
		return ElementViolet
	}
	return ElementBlue
}

// keyRow is one listed action: the action it hands over and the ones whose keys trigger it, its group, its
// subsection of the group where the tool lists one, and the finished texts, escaped.
type keyRow struct {
	action ActionID
	ids    []ActionID
	group  TextID
	sub    TextID
	keys   string
	name   string
	text   string
	search string
}

// NewActionOverview checks spec and returns the overview on its first row. keys is the view of the active page
// (Keymap.Page); without lists it lists the actions that view sees. It rejects a missing key of Up, Down, Enter,
// Search, Back or Overview, a key that names no action of keys or that two keys share, and a list entry that
// names no action of the table, a second way, or that stands twice in the lists. A list entry may be an action of
// another page or an overview key.
func NewActionOverview(spec ActionOverviewSpec, keys *Keymap, text Translator) (*ActionOverview, error) {
	if keys == nil || text == nil {
		return nil, errors.New("the action overview needs a key table and a translator")
	}
	k := spec.Keys
	err := errors.Join(checkKeys("action overview", keys, []namedKey{
		{"up", k.Up, true}, {"down", k.Down, true}, {"enter", k.Enter, true}, {"search", k.Search, true},
		{"back", k.Back, true}, {"overview", k.Overview, true}, {"page up", k.PageUp, false},
		{"page down", k.PageDown, false}, {"first", k.First, false}, {"last", k.Last, false},
	})...)
	if err = errors.Join(err, spec.FieldLook.check()); err != nil {
		return nil, err
	}
	if err := checkOverviewLists(spec, keys); err != nil {
		return nil, err
	}
	for _, r := range spec.Targets {
		if r.Action == "" || r.Name == "" {
			return nil, fmt.Errorf("action overview: target %q needs Action and Name", r.Action)
		}
	}
	return &ActionOverview{spec: spec, keys: keys, text: text, page: 5}, nil
}

// checkOverviewLists rejects what the lists of spec cannot show: an action that is in no page of the table, a
// second way, which shares the row of its first action, and a repeat. An overview key may be listed: its row shows
// the keys with a sentence, and the key itself still acts inside the overview.
func checkOverviewLists(spec ActionOverviewSpec, keys *Keymap) error {
	var errs []error
	seen := map[ActionID]string{}
	check := func(list string, id ActionID) {
		switch other, dup := seen[id]; {
		case !keys.named(id):
			errs = append(errs, fmt.Errorf("action overview: %s lists %q, which is no action of the key table", list, id))
		case keys.firstWay(id) != id:
			errs = append(errs, fmt.Errorf("action overview: %s lists %q, a second way of %q", list, id, keys.firstWay(id)))
		case dup:
			errs = append(errs, fmt.Errorf("action overview: %q is listed twice, in %s and in %s", id, other, list))
		default:
			seen[id] = list
		}
	}
	for _, r := range spec.Screen {
		check("Screen", r.Action)
	}
	for _, id := range spec.Everywhere {
		check("Everywhere", id)
	}
	return errors.Join(errs...)
}

// Input is the input focus of the overview: InputText while a filter is typed, which in the flat look is always,
// else InputNavigation. The application reads it for its footer and passes it on as for any screen.
func (o *ActionOverview) Input() InputFocus {
	if o.typing() {
		return InputText
	}
	return InputNavigation
}

// modalKeys are the actions that act inside the overview.
func (o *ActionOverview) modalKeys() []ActionID {
	k := o.spec.Keys
	var ids []ActionID
	for _, id := range []ActionID{k.Up, k.Down, k.PageUp, k.PageDown, k.First, k.Last, k.Enter, k.Search, k.Back, k.Overview} {
		if id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// row is the row of action a: the keys of it and its second ways, its short name and its sentence, those of the
// tool where name and explain are set. It reports false where no key is in force.
func (o *ActionOverview) row(a Action, name, explain TextID) (keyRow, bool) {
	k := o.keys
	ids := []ActionID{a.ID}
	for _, w := range k.SecondWays(a.ID) {
		// A listed action of another page names its own second ways; a row of this view shows only the ones it sees.
		if k.known(w) || !k.known(a.ID) {
			ids = append(ids, w)
		}
	}
	var labels []string
	for _, id := range ids {
		if label, _ := k.labelUnder(id, InputNavigation); label != "" && k.shows(id) {
			labels = append(labels, label)
		}
	}
	if len(labels) == 0 {
		return keyRow{}, false
	}
	if name == "" {
		name = a.Help
	}
	r := keyRow{action: a.ID, ids: ids, group: a.Group, keys: strings.Join(labels, "/"),
		name: Escape(o.text.Lookup(name))}
	if explain == "" {
		explain = a.Explain
	}
	if explain != "" {
		r.text = Escape(o.text.Lookup(explain))
	}
	r.search = strings.ToLower(r.keys + " " + r.name + " " + r.text)
	return r, true
}

// rows are the listed rows: those of the lists of the tool where it gave any, else those of the table, with those of
// the hints none of them holds.
func (o *ActionOverview) rows() []keyRow {
	rows := o.tableRows
	if len(o.spec.Screen)+len(o.spec.Everywhere) > 0 {
		rows = o.listedRows
	}
	out := o.withHints(rows())
	for _, t := range o.spec.Targets {
		r := keyRow{action: t.Action, ids: []ActionID{t.Action}, group: TextHelpKeysAll, name: Escape(o.text.Lookup(t.Name))}
		if t.Explain != "" {
			r.text = Escape(o.text.Lookup(t.Explain))
		}
		r.search = strings.ToLower(r.name + " " + r.text)
		out = append(out, r)
	}
	return out
}

// withHints adds the missing rows of the hints behind the rows of "This screen" without a subsection.
func (o *ActionOverview) withHints(rows []keyRow) []keyRow {
	k := o.keys
	at := 0
	for at < len(rows) && rows[at].group == TextHelpKeysScreen && rows[at].sub == "" {
		at++
	}
	for _, h := range o.spec.Hints {
		id := k.firstWay(h.Action)
		if !h.onBar() || !k.known(id) || id == o.spec.Keys.Overview ||
			slices.ContainsFunc(rows, func(r keyRow) bool { return slices.Contains(r.ids, id) }) {
			continue
		}
		if r, ok := o.row(k.actions[k.index[id]], h.Label, ""); ok {
			r.group = TextHelpKeysScreen
			rows = slices.Insert(rows, at, r)
			at++
		}
	}
	return rows
}

// listedRows are exactly the rows of the lists, "This screen" first: the rows without a subsection, then the
// subsections in the order of their first row; "Everywhere" last. A row without a key in force is left out.
func (o *ActionOverview) listedRows() []keyRow {
	var screen, rest, everywhere []keyRow
	var subs []TextID
	add := func(e ActionOverviewRow, group TextID) (keyRow, bool) {
		r, ok := o.row(o.keys.actions[o.keys.index[e.Action]], e.Name, e.Explain)
		r.group, r.sub = group, e.Section
		return r, ok
	}
	for _, e := range o.spec.Screen {
		r, ok := add(e, TextHelpKeysScreen)
		if !ok {
			continue
		}
		if e.Section == "" {
			screen = append(screen, r)
			continue
		}
		if !slices.Contains(subs, e.Section) {
			subs = append(subs, e.Section)
		}
		rest = append(rest, r)
	}
	for _, s := range subs {
		for _, r := range rest {
			if r.sub == s {
				screen = append(screen, r)
			}
		}
	}
	for _, id := range o.spec.Everywhere {
		if r, ok := add(ActionOverviewRow{Action: id}, TextHelpKeysAll); ok {
			everywhere = append(everywhere, r)
		}
	}
	return append(screen, everywhere...)
}

// tableRows are the actions of the table, grouped: the group of the page first, groups of their own in the
// order of their first action, the group without a page last; inside a group in the order of the table.
func (o *ActionOverview) tableRows() []keyRow {
	k := o.keys
	own := o.modalKeys()
	var rows []keyRow
	for i, a := range k.actions {
		if !k.visible(i) || a.Level.overlay() || slices.Contains(own, a.ID) {
			continue
		}
		// A second way shares the row of its first action, or is left out with it.
		if first, ok := k.index[a.SecondWayOf]; ok && (slices.Contains(own, a.SecondWayOf) ||
			k.visible(first) && !k.actions[first].Level.overlay()) {
			continue
		}
		r, ok := o.row(a, "", "")
		if !ok {
			continue
		}
		if r.group == "" {
			r.group = TextHelpKeysAll
			if len(a.Pages) > 0 {
				r.group = TextHelpKeysScreen
			}
		}
		rows = append(rows, r)
	}
	order := []TextID{TextHelpKeysScreen}
	for _, r := range rows {
		if r.group != TextHelpKeysScreen && r.group != TextHelpKeysAll && !slices.Contains(order, r.group) {
			order = append(order, r.group)
		}
	}
	order = append(order, TextHelpKeysAll)
	grouped := make([]keyRow, 0, len(rows))
	for _, g := range order {
		for _, r := range rows {
			if r.group == g {
				grouped = append(grouped, r)
			}
		}
	}
	return grouped
}

func (o *ActionOverview) clamp(n int) { o.cursor = max(min(o.cursor, n-1), 0) }

// Selected is the action of the selected row; false where no row shows.
func (o *ActionOverview) Selected() (ActionID, bool) {
	rows := o.shown()
	o.clamp(len(rows))
	if len(rows) == 0 {
		return "", false
	}
	return rows[o.cursor].action, true
}

// Actions are the actions of the rows shown now, in their order. The second ways of an action stand in its row
// and are not named.
func (o *ActionOverview) Actions() []ActionID {
	var ids []ActionID
	for _, r := range o.shown() {
		ids = append(ids, r.action)
	}
	return ids
}

// Update handles a key press. act is what the application runs, after it has closed the overview: the action
// of a listed key, Keys.Back or Keys.Overview, which close without more. Moving, the filter and the end of
// the filter are handled inside; handled is false for every other key, which the application drops. While a
// filter is typed, which in the flat look is always, a key that types a character is text and acts on nothing.
func (o *ActionOverview) Update(msg tea.KeyPressMsg) (act ActionID, handled bool) {
	o.chosen = false
	// The keys of the filter come before the rows and the actions of an editor that share them.
	if o.typing() && (isDesktopKey(KeyName(msg)) || o.query.takesEnd(msg)) {
		if handled, changed := o.query.edit(msg, false, o.keys); handled {
			if changed {
				o.cursor, o.placed = 0, [2]int{}
			}
			return "", true
		}
	}
	if id, ok := o.keys.Match(msg, o.Input()); ok {
		if base := o.keys.firstWay(id); slices.Contains(o.modalKeys(), base) {
			return o.Act(base)
		}
		for _, r := range o.shown() {
			if slices.Contains(r.ids, id) {
				o.chosen = true
				return r.action, true
			}
		}
	}
	if !o.typing() {
		return "", false
	}
	handled, changed := o.query.edit(msg, false, o.keys)
	if changed {
		o.cursor, o.placed = 0, [2]int{}
	}
	return "", handled
}

// Paste puts pasted text into the filter at its cursor, cleaned as a text line cleans it, and reports whether
// the overview took it. Nothing is taken unless a filter is being typed.
func (o *ActionOverview) Paste(text string) bool {
	if !o.typing() || !o.query.insert(text) {
		return false
	}
	o.cursor, o.placed = 0, [2]int{}
	return true
}

// Chosen reports whether the last action Update, Click or Act returned is that of a row. It tells a chosen row of
// Keys.Back from the key that only closes the overview.
func (o *ActionOverview) Chosen() bool { return o.chosen }

// Act runs one of the overview keys as its key does, for a click or a command that stands for the key; a second
// way acts as its first. An action of the table that is no overview key is not handled here.
func (o *ActionOverview) Act(id ActionID) (act ActionID, handled bool) {
	k := o.spec.Keys
	n := len(o.shown())
	o.chosen = false
	if id == "" {
		return "", false
	}
	o.placed = [2]int{}
	switch id = o.keys.firstWay(id); id {
	case k.Overview:
		return id, true
	case k.Back:
		if o.instant() || !o.searching && len(o.query.runes) == 0 {
			return id, true
		}
		o.searching = false
		o.query.clear()
		o.cursor = 0
	case k.Enter:
		if o.searching && !o.instant() {
			o.searching = false
			return "", true
		}
		if a, ok := o.Selected(); ok {
			o.chosen = true
			return a, true
		}
	case k.Search:
		if o.instant() {
			break
		}
		if !o.searching {
			o.query.move(len(o.query.runes))
		}
		o.searching = true
	case k.Up:
		o.cursor = max(o.cursor-1, 0)
	case k.Down:
		o.cursor = min(o.cursor+1, max(n-1, 0))
	case k.PageUp:
		o.cursor = max(o.cursor-max(o.page-1, 1), 0)
	case k.PageDown:
		o.cursor = min(o.cursor+max(o.page-1, 1), max(n-1, 0))
	case k.First:
		o.cursor = 0
	case k.Last:
		o.cursor = max(n-1, 0)
	default:
		return "", false
	}
	return "", true
}

// Click handles a click on a target the overview drew, as the MouseMap of its targets reports it: a click
// on a row hands over its action, one on a key of the key line or the filter acts as its key does, and one
// outside the frame closes the overview as Back does where CloseOutside is set.
func (o *ActionOverview) Click(r MouseResult) (act ActionID, handled bool) {
	o.chosen = false
	switch {
	case !r.Handled:
		return "", false
	case r.Zone == ZoneOutside:
		if !o.spec.CloseOutside {
			return "", false
		}
		return o.spec.Keys.Back, true
	}
	if id, ok := strings.CutPrefix(r.Item, keyRowRef); ok {
		for _, row := range o.shown() {
			if row.action == ActionID(id) {
				o.chosen = true
				return row.action, true
			}
		}
		return "", false
	}
	return o.Act(r.Action)
}

// Wheel moves the selection by the notches of the wheel and stops at the ends.
func (o *ActionOverview) Wheel(steps int) {
	o.cursor, o.placed = WheelStep(o.cursor, len(o.shown()), steps), [2]int{}
}

// scrollTo makes the line at the first one shown and selects the row nearest to where the selected one stood on the
// screen, a whole one where there is any.
func (o *ActionOverview) scrollTo(at int) {
	view := o.drawn[1]
	if len(o.spans) == 0 || o.cursor >= len(o.spans) {
		return
	}
	at = max(min(at, o.spans[len(o.spans)-1].to-view), 0)
	want, best := o.spans[o.cursor].start+at-o.offset, [2]int{math.MaxInt, 0}
	for i, sp := range o.spans {
		hidden := max(at-sp.start, 0) + max(sp.to-at-view, 0)
		if d := [2]int{hidden, max(sp.start-want, want-sp.start)}; slices.Compare(d[:], best[:]) < 0 {
			o.cursor, best = i, d
		}
	}
	o.offset, o.placed = at, o.drawn
}

// Hints are the keys of the overview as hints of a key line. The overview drawn over the screen shows them
// itself; in the workspace, the application puts them into FrameSpec.Footer.
func (o *ActionOverview) Hints() []Hint {
	k := o.spec.Keys
	back := TextHelpClose
	if !o.instant() && (o.searching || len(o.query.runes) > 0) {
		back = TextKeyBack
	}
	// While a filter is typed the overview key may be text, so its second way names the close.
	overview := k.Overview
	if w, ok := o.keys.wayUnder(k.Overview, o.Input()); ok {
		overview = w
	}
	return []Hint{{Action: k.Enter, Label: TextActionsRun}, {Action: k.Search, Label: TextKeySearch},
		{Action: k.Back, Label: back, Kind: HintAlways}, {Action: overview, Label: TextHelpClose, Kind: HintAlways},
		{Action: k.Up, Label: TextKeyUp, Kind: HintNavigation}, {Action: k.Down, Label: TextKeyDown, Kind: HintNavigation}}
}

func (o *ActionOverview) title() string { return o.text.Lookup(TextActionsTitle) }

// filterLine is the filter in width cells. Flat, it is the search bar, under adds the line below it. Else it is
// the placeholder with the search key while it is empty, else the key and the text with its cursor while it is typed.
func (o *ActionOverview) filterLine(styles Styles, width int, under bool) []string {
	if o.instant() {
		return styles.searchBar(o.text, &o.query, width, true)[:1+b2i(under)]
	}
	lead := Escape(o.keys.Label(o.spec.Keys.Search))
	var text string
	if len(o.query.runes) == 0 && !o.searching {
		hint := Escape(o.text.Lookup(TextSearchKey, lead))
		text = Pad(styles.placeholder(styles.Truncate(hint, width)), width)
	} else {
		room := max(width-lipgloss.Width(lead)-1, 0)
		text = Pad(Clip(lead+" "+o.query.view(room, styles, o.searching, ""), width), width)
	}
	return []string{styles.Field(text)}
}

// filterTargets are the target filter of the filter line in width cells and, where it draws text, that of the text.
// Flat, the search has the focus already, so only the text takes a click, which sets the cursor.
func (o *ActionOverview) filterTargets(styles Styles, filter Target, width int) []Target {
	if o.instant() {
		if t := styles.searchTarget(&o.query, filter.Rect.X, filter.Rect.Y, width); t.Rect.Width > 0 {
			return []Target{t}
		}
		return nil
	}
	if len(o.query.runes) == 0 && !o.searching {
		return []Target{filter}
	}
	lead := lipgloss.Width(Escape(o.keys.Label(o.spec.Keys.Search))) + 1
	if width <= lead {
		return []Target{filter}
	}
	return []Target{filter, lineTarget(&o.query, filter.Rect.X+lead, filter.Rect.Y, width-lead)}
}

// keyColumns are the widths of the columns, from every row so they do not change with the filter. A
// sentence column too narrow moves the sentence under the name, stacked.
type keyColumns struct {
	key, name, sentence, indent int
	stacked                     bool
}

func actionOverviewColumns(rows []keyRow, width int) keyColumns {
	var c keyColumns
	for _, r := range rows {
		if r.keys == "" {
			continue // a target has no sentence beside it, so its name takes that room too
		}
		c.key = max(c.key, min(lipgloss.Width(r.keys), actionOverviewKeyW))
		c.name = max(c.name, min(lipgloss.Width(r.name), actionOverviewNameW))
	}
	room := width - 2
	c.sentence = room - c.key - c.name - 4
	c.indent = c.key + 2 + c.name + 2
	if c.sentence < actionOverviewMinSentence {
		c.stacked = true
		c.indent = c.key + 2
		c.sentence = room - c.indent
		if c.sentence < 12 {
			c.indent, c.sentence = 0, room
		}
	}
	c.sentence = max(c.sentence, 1)
	return c
}

// keySpan is the lines of one row in the drawn list, with the heading above the first row of a group.
type keySpan struct{ from, start, to int }

// draw draws rows in width cells with the columns of all, grouped under headings where grouped, in the layout of
// the look in force.
func (o *ActionOverview) draw(styles Styles, width int, rows, all []keyRow, grouped bool) ([]string, []keySpan) {
	if o.instant() {
		return o.buildFlat(styles, width, rows, all, grouped)
	}
	return o.build(styles, width, rows, actionOverviewColumns(all, width))
}

// build draws the shown rows in width cells: a heading above each group with a blank line between groups, the
// selected row filled. It returns the lines and the span of every row.
func (o *ActionOverview) build(styles Styles, width int, rows []keyRow, cols keyColumns) ([]string, []keySpan) {
	var lines []string
	spans := make([]keySpan, len(rows))
	var group, sub TextID
	for i, r := range rows {
		from := len(lines)
		lines, from = o.headings(styles, width, lines, i == 0, r, &group, &sub)
		key := styles.Render(StyleFooterKey, Pad(styles.Truncate(Escape(r.keys), cols.key), cols.key))
		room := cols.name
		if r.keys == "" && r.text == "" {
			room = max(width-cols.key-4, 1)
		}
		name := styles.Truncate(r.name, room)
		sentence := wrapWords(r.text, cols.sentence)
		if r.text == "" {
			sentence = nil
		}
		var texts []string
		if cols.stacked {
			texts = append(texts, key+"  "+name)
			for _, s := range sentence {
				texts = append(texts, strings.Repeat(" ", cols.indent)+styles.Render(StyleHint, s))
			}
		} else {
			head := key + "  " + Pad(name, cols.name) + "  "
			for j := 0; j == 0 || j < len(sentence); j++ {
				s := ""
				if j < len(sentence) {
					s = styles.Render(StyleHint, sentence[j])
				}
				lead := strings.Repeat(" ", cols.indent)
				if j == 0 {
					lead = head
				}
				texts = append(texts, lead+s)
			}
		}
		spans[i] = keySpan{from: from, start: len(lines)}
		for _, t := range texts {
			lines = append(lines, styles.Row(t, width, i == o.cursor))
		}
		spans[i].to = len(lines)
	}
	return lines, spans
}

// headings appends the heading of the group and subsection of r where it starts one and returns where the lines of
// r begin: at its group heading, else at its subsection or first line.
func (o *ActionOverview) headings(styles Styles, width int, lines []string, first bool, r keyRow, group, sub *TextID) ([]string, int) {
	from := len(lines)
	if first || r.group != *group {
		if !first {
			lines = append(lines, "")
		}
		*group, *sub = r.group, ""
		from = len(lines)
		lines = append(lines, styles.Render(StyleTitle, styles.Truncate(Escape(o.text.Lookup(*group)), width)))
	}
	if r.sub != *sub {
		// A subsection heading is dimmed and indented under the heading of its group.
		*sub = r.sub
		lines = append(lines, "  "+styles.Render(StyleHint, styles.Truncate(Escape(o.text.Lookup(*sub)), max(width-2, 0))))
	}
	return lines, from
}

// body is the list in width by room cells: the rows that fit with the selected one among them, and the last column
// for the scroll bar. The targets are counted from its top left.
func (o *ActionOverview) body(styles Styles, width, room int) ([]string, []Target) {
	barAt := width - 1
	width = max(width-1, 1)
	all := o.rows()
	rows := o.shown()
	o.clamp(len(rows))
	if len(rows) == 0 {
		msg := o.text.Lookup(TextActionsNone)
		if len(o.query.runes) > 0 {
			msg = o.text.Lookup(TextListNoMatch, o.query.String(), o.keys.Label(o.spec.Keys.Back))
			if o.instant() {
				msg = o.text.Lookup(TextActionsNoMatch, o.query.String())
			}
		}
		var lines []string
		for _, l := range wrapWords(Escape(msg), max(width-2, 1)) {
			lines = append(lines, "  "+styles.Render(StyleHint, l))
		}
		return lines[:min(len(lines), max(room, 0))], nil
	}
	lines, spans := o.draw(styles, width, rows, all, !o.instant() || o.needle() == "")
	view := max(room, 1)
	if at := spans[o.cursor]; o.placed != [2]int{width, view} {
		if at.from < o.offset {
			o.offset = at.from
		}
		if at.to > o.offset+view {
			o.offset = at.to - view
		}
	}
	o.spans, o.drawn = spans, [2]int{width, view}
	o.offset = max(min(o.offset, len(lines)-view), 0)
	var targets []Target
	first, last := -1, -1
	for i, sp := range spans {
		if sp.from >= o.offset && sp.to <= o.offset+view {
			if first < 0 {
				first = i
			}
			last = i
		}
		from, to := max(sp.start, o.offset), min(sp.to, o.offset+view)
		if to > from {
			targets = append(targets, Target{Rect: Rect{Y: from - o.offset, Width: width, Height: to - from},
				Item: keyRowRef + string(rows[i].action)})
		}
	}
	out := slices.Clone(lines[o.offset:min(o.offset+view, len(lines))])
	if first >= 0 {
		o.page = last - first + 1
	}
	return styles.scrollBar(out, targets, scrollbar{part: o, at: o.offset, shown: len(out), total: len(lines)}, barAt, 0, len(out), "")
}

// wanted is the height the list asks for in the frame: every row of every group, so the frame keeps its size
// while a filter is typed.
func (o *ActionOverview) wanted(styles Styles, width int) int {
	rows := o.rows()
	if len(rows) == 0 {
		return 2
	}
	lines, _ := o.draw(styles, width, rows, rows, true)
	return len(lines)
}

// Overlay draws the overview with styles over screen, the drawn screen of width by height cells: the screen
// dimmed and the overview in its frame titled TextActionsTitle, centred in room, the part of the screen it may
// cover, with the filter, the rows in their groups, a scroll bar where they do not fit, and the key line. The
// frame is as high as all rows need and room allows and keeps that height while the filter changes. Every
// row and key is a target, and with CloseOutside so is the screen around the frame. ok is false where room is
// too small; the application then draws View in the workspace and Hints in the action bar.
func (o *ActionOverview) Overlay(styles Styles, screen string, width, height int, room Rect) (view string, targets []Target, ok bool) {
	inner := min(actionOverviewMaxInner, room.Width-8)
	// The frame, the filter and the gap under it, the gap above the key line and the key line.
	avail := room.Height - 2 - 4
	if inner < actionOverviewMinInner || avail < actionOverviewMinBody {
		return "", nil, false
	}
	under := o.instant() && avail > actionOverviewMinBody
	if under {
		avail--
	}
	bodyH := min(o.wanted(styles, inner), avail)
	lines := o.filterLine(styles, inner, under)
	filter := Target{Rect: Rect{Width: inner, Height: len(lines)}, Action: o.spec.Keys.Search}
	lines = append(lines, "")
	above := len(lines)
	body, bt := o.body(styles, inner+1, bodyH)
	ts := append(o.filterTargets(styles, filter, inner), OffsetTargets(bt, 0, len(lines))...)
	lines = append(lines, body...)
	for len(lines) < above+bodyH {
		lines = append(lines, "")
	}
	keyLine, kt := styles.keyLines(o.keys.Hints(o.Hints(), o.Input(), o.text), inner, true)
	ts = append(ts, OffsetTargets(kt, 0, len(lines))...)
	lines = append(lines, keyLine...)
	box, closing := styles.windowPanel(PanelSpec{Title: o.title(), Lines: lines, Width: inner + 4, Height: len(lines) + 2, Focused: true, flush: true}, o.spec.Keys.Back)
	ts = append(ts, OffsetTargets(closing, -2, -1)...)
	top := room.Y + (room.Height-len(box))/2
	left := room.X + (room.Width-inner-4)/2
	frame := Rect{X: left, Y: top, Width: inner + 4, Height: len(box)}
	all := withOutside(o.spec.CloseOutside, o, OffsetTargets(ts, left+2, top+1), width, height, frame)
	return overlay(screen, box, width, height, top, left, styles), all, true
}

// View draws the overview with styles as the content of a workspace of width by height cells, for a terminal
// too small to draw it over the screen: the title, the filter and the rows; the keys stand in the action bar.
func (o *ActionOverview) View(styles Styles, width, height int) (string, []Target) {
	width, height = max(width, 0), max(height, 0)
	if width == 0 || height == 0 {
		return finishPage(nil, nil, width, height)
	}
	lines := []string{styles.TitleLine(o.title(), "", width), ""}
	var targets []Target
	if height > len(lines) {
		// The line needs room for itself beside the gap and a row of the list.
		field := o.filterLine(styles, width, o.instant() && height >= 6)
		targets = append(targets, o.filterTargets(styles, Target{Rect: Rect{Y: len(lines), Width: width, Height: len(field)}, Action: o.spec.Keys.Search}, width)...)
		lines = append(append(lines, field...), "")
	}
	if room := height - len(lines); room > 0 {
		body, bt := o.body(styles, width, room)
		targets = append(targets, OffsetTargets(bt, 0, len(lines))...)
		lines = append(lines, body...)
	}
	return finishPage(lines, targets, width, height)
}
