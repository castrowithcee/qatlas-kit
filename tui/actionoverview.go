package tui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// ActionOverviewKeys are the actions of the key table the action overview reads. They act inside the overview and
// are not listed in it unless ActionOverviewSpec names them, nor are their second ways (Action.SecondWayOf).
type ActionOverviewKeys struct {
	// Up and Down move the selection and stop at the ends. PageUp and PageDown, where the table has them,
	// move by a page, and First and Last jump to the ends.
	Up, Down, PageUp, PageDown, First, Last ActionID
	// Enter hands over the action of the selected row, as its own key does.
	Enter ActionID
	// Search is the search key of the page. The search of the overview over keys, short names and sentences has the
	// focus from the start, so the key is typed there as any character and else does nothing.
	Search ActionID
	// Back closes the overview.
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
	// Commands are the entries of the command line, so that one window finds actions, commands and places. They show
	// only while text is typed, found by name, alias and description as CommandLine finds them. A chosen one is
	// returned by ActionOverview.Command. NewActionOverview rejects what NewCommandLine rejects. Default: nil, no
	// commands.
	Commands []Command
	// Context is the place the overview is opened from, which decides where a command acts.
	Context Context
	// Areas lists, before the rows and without typed text, the commands that name an area, hidden ones too, or
	// where none does the unhidden go commands: the window of the menu key. Default: false.
	Areas bool
	// Hints are the actions the page shows in its action bar: those of FrameSpec.Bar and FrameSpec.Footer. One that has
	// no row yet, such as enter, search and back, which the overview reads itself, gets one in "This screen" with the
	// label of the hint, so every button of the bar has its key here, also one the bar has no room for. Moves get none.
	// Default: nil, only the rows above; a WindowStack then sets the actions of the page it drew last.
	Hints []Hint
	// CloseOutside closes the overview drawn by Overlay on a click outside its frame, as Keys.Back does. The
	// default leaves such a click without effect.
	CloseOutside bool
	// GroupColors are the element colours of the icons of a group, by its heading: TextHelpKeysScreen,
	// TextHelpKeysAll or an Action.Group. A group without an entry is turquoise for "This screen", violet for
	// "Everywhere" and blue otherwise; ElementPlain leaves its icons as Styles.Icon draws them.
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
	actionOverviewCommandW    = 22
	actionOverviewMinSentence = 28
)

// keyRowRef starts the target item of a row of the overview, followed by the action of the row; filterRef is
// the target item of the filter line. cmdRowRef starts that of a command, followed by its number.
const (
	keyRowRef = "\x00K"
	cmdRowRef = "\x00C"
)

// ref is the target item of the row.
func (r keyRow) ref() string {
	if r.cmd > 0 {
		return cmdRowRef + strconv.Itoa(r.cmd)
	}
	return keyRowRef + string(r.action)
}

// ActionOverview is the open action overview: the actions of the main levels that act on the active page and
// those without a page, one row each with its keys, short name and sentence, in groups, over the screen as a
// Modal. It holds the selection and the filter.
type ActionOverview struct {
	spec   ActionOverviewSpec
	keys   *Keymap
	text   Translator
	cursor int
	wheelView
	page   int
	query  textLine
	chosen bool
	// picked is the chosen command, counted from 1, and msg why the last one did not run.
	picked int
	msg    string
	// spans are the rows of the last drawing and view its height in lines.
	spans []keySpan
	view  int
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
	case TextActionsGo:
		return ElementGreen
	case TextActionsCommands:
		return ElementOrange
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
	// cmd is the command of the row, counted from 1; 0 for the row of an action.
	cmd int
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
	if err != nil {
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
	if len(spec.Commands) > 0 {
		var problems []error
		if spec.Commands, problems = checkCommands(spec.Commands, keys); len(problems) > 0 {
			return nil, errors.Join(problems...)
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

// Input is the input focus of the overview, InputText, because its search always has the focus. The application reads
// it for its footer and passes it on as for any screen.
func (o *ActionOverview) Input() InputFocus { return InputText }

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
	var ids []ActionID
	for _, w := range k.namedWays(a.ID) {
		// A listed action of another page names its own second ways; a row of this view shows only the ones it sees.
		if w == a.ID || k.known(w) || !k.known(a.ID) {
			ids = append(ids, w)
		}
	}
	var labels []string
	for _, id := range ids {
		if label, _ := k.ownLabel(id, InputNavigation); label != "" {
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
		name: capitalize(Escape(o.text.Lookup(name)))}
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
		r := keyRow{action: t.Action, ids: []ActionID{t.Action}, group: TextHelpKeysAll, name: capitalize(Escape(o.text.Lookup(t.Name)))}
		if t.Explain != "" {
			r.text = Escape(o.text.Lookup(t.Explain))
		}
		r.search = strings.ToLower(r.name + " " + r.text)
		out = append(out, r)
	}
	return out
}

// commandRow is the row of the command at i.
func (o *ActionOverview) commandRow(i int) keyRow {
	c := o.spec.Commands[i]
	group := TextActionsCommands
	if c.Kind == CommandGo {
		group = TextActionsGo
	}
	r := keyRow{action: c.Action, group: group, keys: commandKeyLabel(o.keys, c), name: Escape(c.fullName()),
		text: Escape(o.text.Lookup(c.Description, c.DescriptionArgs...)), cmd: i + 1}
	r.search = strings.ToLower(r.keys + " " + r.name + " " + r.text)
	return r
}

// areaRows are the rows of ActionOverviewSpec.Areas.
func (o *ActionOverview) areaRows() []keyRow {
	if !o.spec.Areas {
		return nil
	}
	var areas, goes []keyRow
	for i, c := range o.spec.Commands {
		switch {
		case c.Area != "":
			areas = append(areas, o.commandRow(i))
		case c.Kind == CommandGo && !c.Hidden:
			goes = append(goes, o.commandRow(i))
		}
	}
	if len(areas) == 0 {
		return goes
	}
	return areas
}

// initial are the rows without typed text.
func (o *ActionOverview) initial() []keyRow { return append(o.areaRows(), o.rows()...) }

// every are all rows typing can find, which set the columns.
func (o *ActionOverview) every() []keyRow {
	rows := o.rows()
	for i := range o.spec.Commands {
		rows = append(rows, o.commandRow(i))
	}
	return rows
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
	if len(rows) == 0 || rows[o.cursor].cmd > 0 {
		return "", false
	}
	return rows[o.cursor].action, true
}

// Actions are the actions of the rows shown now, in their order. The second ways of an action stand in its row
// and are not named, and the rows of commands not at all.
func (o *ActionOverview) Actions() []ActionID {
	var ids []ActionID
	for _, r := range o.shown() {
		if r.cmd == 0 {
			ids = append(ids, r.action)
		}
	}
	return ids
}

// Update handles a key press. act is what the application runs, after it has closed the overview: the action
// of a listed key, Keys.Back or Keys.Overview, which close without more. Moving and the filter are handled inside;
// handled is false for every other key, which the application drops. A key that types a character is text for the
// filter and acts on nothing.
func (o *ActionOverview) Update(msg tea.KeyPressMsg) (act ActionID, handled bool) {
	o.chosen, o.picked = false, 0
	// The keys of the filter come before the rows and the actions of an editor that share them.
	if isDesktopKey(KeyName(msg)) || o.query.takesEnd(msg) {
		if handled, changed := o.query.edit(msg, false, o.keys); handled {
			if changed {
				o.restart()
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
	handled, changed := o.query.edit(msg, false, o.keys)
	if changed {
		o.restart()
	}
	return "", handled
}

// restart marks the first row, after the typed text changed.
func (o *ActionOverview) restart() {
	o.cursor, o.msg = 0, ""
	o.follow()
}

// choose hands over the row r: the action of it, or for a command Keys.Enter, which Command then names. A command
// that does not act keeps the overview open and says why.
func (o *ActionOverview) choose(r keyRow) (ActionID, bool) {
	if r.cmd == 0 {
		o.chosen = true
		return r.action, true
	}
	c := o.spec.Commands[r.cmd-1]
	if ok, reason := c.Available(o.spec.Context); !ok {
		o.msg = c.fullName() + ": " + reason
		return "", true
	}
	o.chosen, o.picked, o.msg = true, r.cmd, ""
	return o.spec.Keys.Enter, true
}

// Command is the command the last Update, Click or Act chose; false where it chose none. The application asks it
// first and runs it as it runs one of the command line.
func (o *ActionOverview) Command() (Command, bool) {
	if o.picked == 0 {
		return Command{}, false
	}
	return o.spec.Commands[o.picked-1].clone(), true
}

// Paste puts pasted text into the filter at its cursor, cleaned as a text line cleans it, and reports whether
// the overview took it.
func (o *ActionOverview) Paste(text string) bool {
	if !o.query.insert(text) {
		return false
	}
	o.restart()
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
	o.chosen, o.picked = false, 0
	if id == "" {
		return "", false
	}
	if id = o.keys.firstWay(id); id != k.Enter {
		o.msg = ""
	}
	switch id {
	case k.Overview, k.Back:
		return id, true
	case k.Enter:
		if o.hidden() {
			o.follow()
			return "", true
		}
		if rows := o.shown(); len(rows) > 0 {
			o.clamp(len(rows))
			return o.choose(rows[o.cursor])
		}
	case k.Search:
	case k.Up:
		o.follow()
		o.cursor = max(o.cursor-1, 0)
	case k.Down:
		o.follow()
		o.cursor = min(o.cursor+1, max(n-1, 0))
	case k.PageUp:
		o.follow()
		o.cursor = max(o.cursor-max(o.page-1, 1), 0)
	case k.PageDown:
		o.follow()
		o.cursor = min(o.cursor+max(o.page-1, 1), max(n-1, 0))
	case k.First:
		o.follow()
		o.cursor = 0
	case k.Last:
		o.follow()
		o.cursor = max(n-1, 0)
	default:
		return "", false
	}
	return "", true
}

// Click handles a click on a target the overview drew, as the MouseMap of its targets reports it: a click
// on a row hands over its action, one on a key of the key line acts as its key does, and one
// outside the frame closes the overview as Back does where CloseOutside is set.
func (o *ActionOverview) Click(r MouseResult) (act ActionID, handled bool) {
	o.chosen, o.picked = false, 0
	switch {
	case !r.Handled:
		return "", false
	case r.Zone == ZoneOutside:
		if !o.spec.CloseOutside {
			return "", false
		}
		return o.spec.Keys.Back, true
	}
	if strings.HasPrefix(r.Item, keyRowRef) || strings.HasPrefix(r.Item, cmdRowRef) {
		for _, row := range o.shown() {
			if row.ref() == r.Item {
				return o.choose(row)
			}
		}
		return "", false
	}
	return o.Act(r.Action)
}

// Wheel scrolls the list by the notches of the wheel, WheelTextLines a notch, stops at its ends and leaves the
// selection where it is.
func (o *ActionOverview) Wheel(steps int) {
	o.msg = ""
	o.wheel(o.height(), o.view, steps)
}

// CanWheel reports whether Wheel(steps) would scroll.
func (o *ActionOverview) CanWheel(steps int) bool { return o.can(o.height(), o.view, steps) }

// height is the number of lines of the last drawing.
func (o *ActionOverview) height() int {
	if len(o.spans) == 0 {
		return 0
	}
	return o.spans[len(o.spans)-1].to
}

// hidden reports whether the wheel left the selected row out of sight.
func (o *ActionOverview) hidden() bool {
	if !o.free || o.cursor >= len(o.spans) {
		return false
	}
	sp := o.spans[o.cursor]
	return sp.to <= o.offset || sp.start >= o.offset+o.view
}

// scrollTo makes the line at the first one shown, as the wheel does.
func (o *ActionOverview) scrollTo(at int) { o.to(at, o.height(), o.view) }

// Hints are the keys of the overview as hints of a key line. The overview drawn over the screen shows them
// itself; in the workspace, the application puts them into FrameSpec.Footer.
func (o *ActionOverview) Hints() []Hint {
	k := o.spec.Keys
	// The overview key may be text for the filter, so its second way names the close.
	overview := k.Overview
	for _, w := range o.keys.namedWays(k.Overview) {
		if label, _ := o.keys.ownLabel(w, o.Input()); label != "" && o.keys.known(w) {
			overview = w
			break
		}
	}
	return []Hint{{Action: k.Enter, Label: TextActionsRun},
		{Action: k.Back, Label: TextHelpClose, Kind: HintAlways}, {Action: overview, Label: TextHelpClose, Kind: HintAlways},
		{Action: k.Up, Label: TextKeyUp, Kind: HintNavigation}, {Action: k.Down, Label: TextKeyDown, Kind: HintNavigation}}
}

func (o *ActionOverview) title() string { return o.text.Lookup(TextActionsTitle) }

// filterLine is the search bar in width cells and rows rows.
func (o *ActionOverview) filterLine(styles Styles, width, rows int) []string {
	return styles.searchBar(o.text, &o.query, width, true, rows)
}

// filterTargets is the text of the filter line in row y of width cells, where a click sets the cursor.
func (o *ActionOverview) filterTargets(styles Styles, y, width, rows int) []Target {
	if t := styles.searchTarget(&o.query, 0, y, width, rows); t.Rect.Width > 0 {
		return []Target{t}
	}
	return nil
}

// keySpan is the lines of one row in the drawn list, with the heading above the first row of a group.
type keySpan struct{ from, start, to int }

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
	var msg []string
	if o.msg != "" {
		msg = strings.Split(styles.Message(MessageError, o.text.Lookup(TextError, o.msg), width), "\n")
		msg = msg[:min(len(msg), max(room-1, 0))]
		room -= len(msg)
	}
	all := o.every()
	rows := o.shown()
	o.clamp(len(rows))
	if len(rows) == 0 {
		msg := o.text.Lookup(TextActionsNone)
		if len(o.query.runes) > 0 {
			msg = o.text.Lookup(TextActionsNoMatch, o.query.String())
		}
		var lines []string
		for _, l := range wrapWords(Escape(msg), max(width-2, 1)) {
			lines = append(lines, "  "+styles.Render(StyleHint, l))
		}
		return lines[:min(len(lines), max(room, 0))], nil
	}
	lines, spans := o.build(styles, width, rows, all, o.needle() == "")
	view := max(room, 1)
	want := o.offset
	if at := spans[o.cursor]; !o.free {
		want = min(want, at.from)
		if at.to > want+view {
			want = at.to - view
		}
	}
	o.spans, o.view = spans, view
	o.place(len(lines), view, want)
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
				Item: rows[i].ref()})
		}
	}
	out := slices.Clone(lines[o.offset:min(o.offset+view, len(lines))])
	if first >= 0 {
		o.page = last - first + 1
	}
	out, targets = styles.scrollBar(out, targets, scrollbar{part: o, at: o.offset, shown: len(out), total: len(lines)}, barAt, 0, len(out), "")
	return append(out, msg...), targets
}

// wanted is the height the list asks for in the frame: every row of every group, so the frame keeps its size
// while a filter is typed.
func (o *ActionOverview) wanted(styles Styles, width int) int {
	rows, high := o.initial(), 2
	if len(rows) > 0 {
		lines, _ := o.build(styles, width, rows, o.every(), true)
		high = len(lines)
	}
	// With commands the frame leaves room for what typing finds.
	return max(high, min(len(o.spec.Commands), maxCommandRows))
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
	filterH := searchHeight(avail, avail > actionOverviewMinBody)
	avail -= filterH - 1
	bodyH := min(o.wanted(styles, inner), avail)
	lines := append(o.filterLine(styles, inner, filterH), "")
	above := len(lines)
	body, bt := o.body(styles, inner+1, bodyH)
	ts := append(o.filterTargets(styles, 0, inner, filterH), OffsetTargets(bt, 0, len(lines))...)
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
		rows := searchHeight(height, height >= 6)
		targets = append(targets, o.filterTargets(styles, len(lines), width, rows)...)
		lines = append(append(lines, o.filterLine(styles, width, rows)...), "")
	}
	if room := height - len(lines); room > 0 {
		body, bt := o.body(styles, width, room)
		targets = append(targets, OffsetTargets(bt, 0, len(lines))...)
		lines = append(lines, body...)
	}
	return finishPage(lines, targets, width, height)
}
