package tui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// ItemID is the stable, untranslated ID of an entry of a list.
type ItemID string

// Column is one column of a list table. The first column names the entry and is never cut.
type Column struct {
	Title TextID
	// Optional lets a terminal too narrow for the column leave it out.
	Optional bool
	// Flex marks the free text of the table, which gives way first when a row does not fit.
	Flex bool
	// Right aligns the cells and the title at the right edge of the column.
	Right bool
	// Dimmed draws a secondary column in the hint style.
	Dimmed bool
	// Short maps values to the shorter labels the column shows when its values do not fit.
	Short map[string]string
	// Tone picks the style of a cell from its value, such as the colour of a state word; nil keeps the style
	// of the column. The cell text carries the meaning, the style only adds to it.
	Tone func(cell string) TextStyle
	// Tag draws a cell as Styles.Tag in the element colour it picks from the value, with a blank on either side;
	// Tone and Dimmed then do not count. Nil and ElementPlain keep the cell as it is. The cell text carries the
	// meaning, the colour only adds to it.
	Tag func(cell string) ElementColor
}

// ListItem is one entry of a list. Cells are plain text, one per column; Group is the key of the group the
// entry belongs to in a grouped list, empty for none. SearchText holds further words the filter reads beside
// the cells, such as the name of the group. IconName is an icon of Styles.WithIcons before the first column and
// IconColor its element colour, ElementPlain for none of its own; once an icon of any entry shows, every entry
// keeps its room, so the names stay aligned. The title of the column says nothing of the icon and the filter does
// not read it.
type ListItem struct {
	ID         ItemID
	Cells      []string
	Group      string
	SearchText string
	IconName   IconName
	IconColor  ElementColor
}

// ListGroup describes the group whose key is Key: the Title its row shows instead of the key and the Cells
// it carries in the columns of the list, one per column at most. The first column of a group row holds the
// group head, so the first cell is not shown; a missing cell is empty. With Keep the group row shows also
// while the group has no entry, with the count 0 and nothing below it; it can be marked, but folding and
// ticking change nothing there, and a typed filter hides it like a group without hit. Without Keep a
// description of a group without entries draws nothing.
type ListGroup struct {
	Key   string
	Title string
	Cells []string
	Keep  bool
}

// ListTickRow is a row above the groups that ticks, across all groups, every shown entry Match accepts, except
// those Exempt names: an exempt entry is never ticked by the row, only by its own toggle, and unticking the
// row clears it too. Key is stable and names the row for its mark, its memory and its click target. Title is
// the finished text of the application, as ListGroup.Title is. Match and Exempt are called when the entries
// or the rows are set, never while drawing; a nil Exempt exempts nothing.
type ListTickRow struct {
	Key    string
	Title  string
	Match  func(ListItem) bool
	Exempt func(ListItem) bool
}

// ListKeys are the actions of the key table a list reads.
type ListKeys struct {
	Up, Down, PageUp, PageDown, First, Last ActionID
	// Left and Right fold and unfold the groups.
	Left, Right ActionID
	// Enter opens the marked entry, folds a group row and keeps a typed filter.
	Enter ActionID
	// Search starts typing a filter; a list that filters as typed needs none.
	Search ActionID
	// Back clears the filter; without one the list leaves it to the application.
	Back ActionID
	// Toggle ticks or unticks the marked entry, or the whole group on a group row and every entry on the
	// row of all; a list with ListSpec.Ticks needs it.
	Toggle ActionID
}

// ListSearch says how a list takes its filter.
type ListSearch uint8

const (
	// SearchByKey starts the filter with the search key, for a list whose letters are actions.
	SearchByKey ListSearch = iota
	// SearchAsTyped filters with every typed character, for a pure choice list without letter actions.
	SearchAsTyped
	// SearchNone has no filter at all, for a short choice such as a menu: no search key, no search line, and
	// typed characters do nothing. The search key may stay empty.
	SearchNone
)

// ListSpec is what a list shows and how it reacts. The application supplies every text.
type ListSpec struct {
	Columns []Column
	Keys    ListKeys
	Search  ListSearch
	// Wrap makes up and down wrap round at the ends, for a list to choose a value from; a list of records
	// stops there.
	Wrap bool
	// Empty is the dimmed sentence of an empty list, with the next step.
	Empty TextID
	// NoGroup titles the group of entries without a group key; empty takes TextListNoGroup.
	NoGroup TextID
	// SearchInBar draws the search field in the FilterBar of the list instead of a line of its own.
	SearchInBar bool
	// FieldLook draws the search field framed, the zero value, or flat, with a line below it. In a FilterBar
	// that of the bar counts.
	FieldLook FieldLook
	// Ticks puts a tick box before every entry and a three-state box before every group, so the list picks
	// any number of entries. Toggle must name an action of the key table.
	Ticks bool
	// AllRow adds a row above all groups that ticks and unticks every shown entry; it needs Ticks and takes
	// its text from TextListAll.
	AllRow bool
	// TickWhileTyping makes the toggle key tick in the text focus of a list that filters as typed: every key
	// bound to Toggle, a text key such as space too, acts before the filter reads it, and the hints of the
	// list name it. The price is that the key no longer types its character into the filter.
	// It needs Ticks and SearchAsTyped.
	TickWhileTyping bool
	// Outline draws a grouped list as an outline: the groups stand in the order of SetGroups, not by title, and
	// a group row shows only its fold glyph and title, without category mark or count; a group without entry
	// has no fold glyph.
	Outline bool
	// Title is the text in the frame of the modal drawn by Overlay; without one the frame has no title.
	Title TextID
	// Buttons stand below the list in the modal, each an action of the key table and a label, which the button shows
	// alone. A click on one acts as its key does.
	Buttons []FormButton
	// CloseOutside makes a click outside the frame of Overlay act as the Back key does through Act: it clears
	// a filter and otherwise comes back with handled false, which the application closes the modal on as it
	// does on the key. The default leaves such a click to do nothing.
	CloseOutside bool
	// ClickOpens makes a click on an entry row open it at once, as enter does, for a list whose entries can do
	// nothing but open. A click on such a list without the focus only takes the focus and marks. With the
	// default a click marks the row and a double click opens it.
	ClickOpens bool
	// Menu says that the entries have a context menu, which MenuEntry names the entry for. A long press opens it too,
	// but not with ClickOpens. Groups and the rows that tick several entries have none. The default has no menu.
	Menu bool
	// Extra are hints of the application for the key line of the modal and the action bar, such as the command
	// line and the help. They stand behind the hints of the list in the order given and give way before them
	// where the line is short, by Priority as the other normal hints do. Each is a click target, but the list
	// does not act on it: Update and Click report it as not handled, so the application runs the action. Each
	// needs an action that is no list key and no button action and is listed once, and is a normal hint. An
	// extra whose keys would be typed text, while a filter is typed or in a list that filters as typed, is
	// not shown.
	Extra []Hint
}

// flexFloor is the narrowest a free text column is cut to before anything else of the row gives way.
const flexFloor = 12

// columnGap is the room between two columns.
const columnGap = "  "

// groupRef starts the target item of a group row; item IDs hold no control character, so it never names one.
const groupRef = "\x00g"

// allRef starts the target item of the row of all entries and tickRef that of a tick box, followed by the
// item of the row the box belongs to.
const (
	allRef  = "\x00a"
	tickRef = "\x00t"
	// tickRowRef starts the target item of a tick row, followed by its key.
	tickRowRef = "\x00r"
	// listButtonRef starts the target item of a button, followed by its index.
	listButtonRef = "\x00B"
	// foldRef starts the target item of the fold glyph of a tree row, followed by the item of the row.
	foldRef = "\x00f"
)

// groupIndent is the indent of the entries below their group row. The row of all keeps the shallower
// allIndent, in line with the boxes of the group rows.
const (
	groupIndent = "    "
	allIndent   = "  "
)

// tickWidth is the room of a tick box and the space after it.
const tickWidth = 4

// signWidth is the room of listPart.sign and the space between it and its neighbour.
const signWidth = 2

// listRow is one shown row: an entry by its index, the row of group with item -1, or the row of all.
type listRow struct {
	item   int
	group  string
	all    bool
	tick   string
	isTick bool
}

// tickScope names what a tick toggle acts on: every shown entry, those of one group or those a tick row
// matches.
type tickScope struct {
	all   bool
	group string
	row   string
	isRow bool
}

// tickInfo is a tick row with what its Match and Exempt said of each entry, so neither runs while drawing.
type tickInfo struct {
	row    ListTickRow
	match  []bool
	exempt []bool
	total  int
}

// tickCount is the state of the box of a scope: how many of its entries show and how many of those are
// ticked, and the same for the shown entries the scope may tick, which a tick row's exempt ones are not.
type tickCount struct {
	shown, on, free, freeOn int
}

// tickMemory is the partial selection of a scope from before it was first toggled, for the shown entries
// of one filter.
type tickMemory struct {
	ids   []ItemID
	query string
}

// listMark is the selected row by what it shows, so the selection follows an entry, not a position.
type listMark struct {
	id      ItemID
	group   string
	isGroup bool
	all     bool
	tick    string
	isTick  bool
	ok      bool
}

// List is a list of entries with selection, filter, groups and scroll position. The filter decides only
// which entries show: it never removes one and never changes their order. The selection follows the ID of an
// entry when the entries, the filter or the grouping change.
type List struct {
	spec   ListSpec
	keys   *Keymap
	text   Translator
	titles []string

	items []ListItem
	// search, widths, byGroup and icons are prepared in SetItems, so drawing and filtering never run over every
	// entry's cells: the lower-case text the filter reads, the natural width of each column with long and
	// short labels, the entries of each group and the names of the icons.
	search   []string
	widths   [][2]int
	byGroup  map[string][]int
	icons    map[IconName]bool
	grouped  bool
	groups   map[string]ListGroup
	order    map[string]int
	folded   map[string]bool
	ticked   map[ItemID]bool
	memory   map[tickScope]tickMemory
	tickRows []tickInfo
	tickBy   map[string]int

	rows []listRow
	// hit says per entry whether it passes the filter, and boxes counts per scope, as rebuild found them.
	hit    []bool
	boxes  map[tickScope]tickCount
	cursor int
	wheelView
	page      int
	query     textLine
	searching bool
	focused   bool
	empty     string
	notice    string
	noteWarn  bool
	drawn     listSel
	// above marks the entries of a tree the filter shows something below, unmatched says that it found nothing
	// and asked is the filter of the last rebuild.
	above     []bool
	unmatched bool
	asked     string
	part      listPart
	// match and bar are those of SetMatch and SetBar. barHidden says that the last drawing had no room for the bar.
	match     func(ItemID) bool
	bar       *FilterBar
	barHidden bool
}

// listPart is what another part of the package that builds on a List sets on it. The zero value is a plain
// list.
type listPart struct {
	// order is the order the entries show in while the list is not grouped, as indexes of them; nil is their own.
	order []int
	// levels is the depth of every entry of a tree in preorder, whose first one is the way up; nil for none. A
	// filter then keeps that one and everything above a match.
	levels []int
	// heads are the target items of the column titles, empty for a title that takes no click.
	heads []string
	// hidden are the columns left out whatever the width.
	hidden []bool
	// ticked says which boxes are ticked, in place of the ticks of the list, so only one place holds them.
	ticked func(ItemID) bool
	// sign is the sign of one cell before the first column, or with signRight at the end of that column, which
	// is then cut to the room there is.
	sign      func(ItemID) (string, TextStyle)
	signRight bool
	// tone is the style of the first cell of an entry; nil keeps that of the column.
	tone func(ItemID) TextStyle
	// fallback is the icon of an entry whose own one does not show, folders aside; "" for none.
	fallback IconName
	// from is where a range starts that ends at the marked row; its boxes show "[+]".
	from ItemID
	// tree shapes the rows of a tree.
	tree func(ItemID) listTreeRow
}

// listTreeRow is what a row of a tree shows beside its cells. indent is the room before the icon, which ends in
// the two cells of the fold glyph. A plain row is no entry and takes no box and no menu; its note, if any, is
// drawn in place of the cells and widens no column.
type listTreeRow struct {
	indent      int
	fold, open  bool
	plain, warn bool
	note        string
	// openIcon takes the place of the icon of an open folder where it shows something.
	openIcon IconName
}

// NewList checks spec and returns an empty list. It rejects a list without columns, a column without title,
// a first column that is free text or optional, more than one free text column, a list without the text of
// its empty state, the row of all without tick boxes, and a key that names no action of keys or that two list
// keys share; only a list that filters as typed or has no filter may go without the search key, and only a
// list with tick boxes needs the toggle key. A button needs a label and an action of the key table that no
// other button has.
func NewList(spec ListSpec, keys *Keymap, text Translator) (*List, error) {
	if keys == nil || text == nil {
		return nil, errors.New("the list needs a key table and a translator")
	}
	var errs []error
	if len(spec.Columns) == 0 {
		errs = append(errs, errors.New("the list has no column"))
	}
	flex := 0
	for i, c := range spec.Columns {
		switch {
		case c.Title == "":
			errs = append(errs, fmt.Errorf("column %d has no title", i+1))
		case i == 0 && (c.Flex || c.Optional):
			errs = append(errs, errors.New("the first column names the entry and is never cut or left out"))
		}
		if c.Flex {
			flex++
		}
	}
	if flex > 1 {
		errs = append(errs, fmt.Errorf("%d free text columns; a table has at most one", flex))
	}
	if spec.Empty == "" {
		errs = append(errs, errors.New("the list has no text for its empty state"))
	}
	if err := spec.FieldLook.check(); err != nil {
		errs = append(errs, err)
	}
	if spec.Search > SearchNone {
		errs = append(errs, fmt.Errorf("unknown search mode %d", spec.Search))
	}
	if spec.AllRow && !spec.Ticks {
		errs = append(errs, errors.New("the row of all needs tick boxes"))
	}
	if spec.TickWhileTyping && (!spec.Ticks || spec.Search != SearchAsTyped) {
		errs = append(errs, errors.New("ticking while typing needs tick boxes and a list that filters as typed"))
	}
	k := spec.Keys
	named := []struct {
		name string
		id   ActionID
	}{{"up", k.Up}, {"down", k.Down}, {"page up", k.PageUp}, {"page down", k.PageDown}, {"first", k.First},
		{"last", k.Last}, {"left", k.Left}, {"right", k.Right}, {"enter", k.Enter}, {"search", k.Search}, {"back", k.Back}}
	if spec.Ticks || k.Toggle != "" {
		named = append(named, struct {
			name string
			id   ActionID
		}{"toggle", k.Toggle})
	}
	used := map[ActionID]string{}
	for _, n := range named {
		if n.id == "" && n.name == "search" && spec.Search != SearchByKey {
			continue
		}
		if !keys.known(n.id) {
			errs = append(errs, fmt.Errorf("list key %s %q is no action of the key table", n.name, n.id))
		}
		if other, dup := used[n.id]; dup && n.id != "" {
			errs = append(errs, fmt.Errorf("list keys %s and %s are both %q", other, n.name, n.id))
		}
		used[n.id] = n.name
	}
	pressed := map[ActionID]bool{}
	for i, b := range spec.Buttons {
		switch {
		case !keys.known(b.Action):
			errs = append(errs, fmt.Errorf("button %d: %q is no action of the key table", i, b.Action))
		case pressed[b.Action]:
			errs = append(errs, fmt.Errorf("button %d: action %q is on another button", i, b.Action))
		}
		pressed[b.Action] = true
		if b.Label == "" {
			errs = append(errs, fmt.Errorf("button %d has no label", i))
		}
	}
	var extras []ActionID
	for i, h := range spec.Extra {
		switch {
		case h.Action == "":
			errs = append(errs, fmt.Errorf("extra hint %d has no action; it is a click target", i))
		case !keys.known(h.Action):
			errs = append(errs, fmt.Errorf("extra hint %q is no action of the key table", h.Action))
		case slices.Contains(extras, h.Action):
			errs = append(errs, fmt.Errorf("extra hint %q is listed twice", h.Action))
		case used[h.Action] != "":
			// Update would run a list key itself and report it handled.
			errs = append(errs, fmt.Errorf("extra hint %q is also the list key %s", h.Action, used[h.Action]))
		case pressed[h.Action]:
			errs = append(errs, fmt.Errorf("extra hint %q is also a button", h.Action))
		case h.Kind != HintNormal || h.WhileTyping:
			errs = append(errs, fmt.Errorf("extra hint %q is a normal hint that names no text keys", h.Action))
		}
		extras = append(extras, h.Action)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	spec.Columns = slices.Clone(spec.Columns)
	spec.Buttons = slices.Clone(spec.Buttons)
	spec.Extra = slices.Clone(spec.Extra)
	l := &List{spec: spec, keys: keys, text: text, folded: map[string]bool{},
		ticked: map[ItemID]bool{}, memory: map[tickScope]tickMemory{}, boxes: map[tickScope]tickCount{}, page: 1, focused: true}
	l.index(0)
	for _, c := range spec.Columns {
		l.titles = append(l.titles, strings.ToUpper(Escape(text.Lookup(c.Title))))
	}
	return l, nil
}

// SetItems replaces the entries and keeps the filter, the fold state, the ticks of the IDs that remain and,
// where it still shows, the selected entry. A partial selection a group remembers is forgotten. It rejects an entry without ID or with a control character in it, an ID listed twice and an entry
// whose cells do not match the columns, and then changes nothing.
func (l *List) SetItems(items []ListItem) error {
	var errs []error
	seen := make(map[ItemID]bool, len(items))
	for i, it := range items {
		switch {
		case it.ID == "":
			errs = append(errs, fmt.Errorf("entry %d has no ID", i+1))
		case strings.IndexFunc(string(it.ID), unicode.IsControl) >= 0:
			errs = append(errs, fmt.Errorf("entry %q holds a control character in its ID", it.ID))
		case seen[it.ID]:
			errs = append(errs, fmt.Errorf("entry %q is listed twice", it.ID))
		}
		seen[it.ID] = true
		if len(it.Cells) != len(l.spec.Columns) {
			errs = append(errs, fmt.Errorf("entry %q has %d cells for %d columns", it.ID, len(it.Cells), len(l.spec.Columns)))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	own := make([]ListItem, len(items))
	for i, it := range items {
		it.Cells = slices.Clone(it.Cells)
		own[i] = it
	}
	for id := range l.ticked {
		if !seen[id] {
			delete(l.ticked, id)
		}
	}
	l.replaceItems(own, nil)
	return nil
}

// replaceItems is SetItems for checked entries the list may keep, shown in order.
func (l *List) replaceItems(items []ListItem, order []int) {
	prev := l.mark()
	l.items, l.part.order = items, order
	l.index(0)
	clear(l.memory)
	l.classify()
	l.rebuild(prev)
	if !prev.ok {
		l.cursor = l.firstEntry()
	}
}

// addItems adds checked entries behind the others, shown in order, and reads only the new ones. The marked
// entry stays where it stands on the screen while rows come in above it.
func (l *List) addItems(items []ListItem, order []int) {
	from := len(l.items)
	l.items = append(l.items, items...)
	l.index(from)
	l.classify()
	l.setOrder(order)
}

// setOrder shows the entries in order and keeps the marked one where it stands on the screen.
func (l *List) setOrder(order []int) {
	prev, at := l.mark(), l.cursor
	l.part.order = order
	l.rebuild(prev)
	l.offset += l.cursor - at
}

// at is the entry at place k of the order a list without groups shows.
func (l *List) at(k int) int {
	if l.part.order == nil {
		return k
	}
	return l.part.order[k]
}

// rowOf is the row that shows the entry id, -1 for none.
func (l *List) rowOf(id ItemID) int {
	return slices.IndexFunc(l.rows, func(r listRow) bool { return r.item >= 0 && l.items[r.item].ID == id })
}

// SetGroups replaces the descriptions of the groups: the title and the cells a group row shows. The fold
// state, the partial selection of the ticks and the marked row follow the key, so a new title or new cells
// lose none of them; the filter and the scroll position stay. A group without description shows its key and
// no cells, and a description of a key without entries draws nothing unless it sets Keep. It rejects an
// empty key, a key with a control character, a key listed twice and a group with more cells than the list
// has columns, and then changes nothing.
func (l *List) SetGroups(groups []ListGroup) error {
	var errs []error
	seen := map[string]bool{}
	for i, g := range groups {
		switch {
		case g.Key == "":
			errs = append(errs, fmt.Errorf("group %d has no key", i+1))
		case strings.IndexFunc(g.Key, unicode.IsControl) >= 0:
			errs = append(errs, fmt.Errorf("group %q holds a control character in its key", Escape(g.Key)))
		case seen[g.Key]:
			errs = append(errs, fmt.Errorf("group %q is listed twice", g.Key))
		}
		seen[g.Key] = true
		if len(g.Cells) > len(l.spec.Columns) {
			errs = append(errs, fmt.Errorf("group %q has %d cells for %d columns", Escape(g.Key), len(g.Cells), len(l.spec.Columns)))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	prev := l.mark()
	l.groups = make(map[string]ListGroup, len(groups))
	l.order = make(map[string]int, len(groups))
	for i, g := range groups {
		g.Cells = slices.Clone(g.Cells)
		l.groups[g.Key] = g
		l.order[g.Key] = i
	}
	l.rebuild(prev)
	return nil
}

// SetTickRows replaces the tick rows, which show in this order under the row of all and above the groups. The
// mark and the partial selection of a row follow its key. It rejects a list without Ticks, an empty key, a key
// with a control character, a key listed twice, an empty title and a nil Match, and then changes nothing.
func (l *List) SetTickRows(rows []ListTickRow) error {
	if !l.spec.Ticks {
		return errors.New("tick rows need a list with tick boxes")
	}
	var errs []error
	seen := map[string]bool{}
	for i, r := range rows {
		switch {
		case r.Key == "":
			errs = append(errs, fmt.Errorf("tick row %d has no key", i+1))
		case strings.IndexFunc(r.Key, unicode.IsControl) >= 0:
			errs = append(errs, fmt.Errorf("tick row %q holds a control character in its key", Escape(r.Key)))
		case seen[r.Key]:
			errs = append(errs, fmt.Errorf("tick row %q is listed twice", r.Key))
		}
		seen[r.Key] = true
		if r.Title == "" {
			errs = append(errs, fmt.Errorf("tick row %d has no title", i+1))
		}
		if r.Match == nil {
			errs = append(errs, fmt.Errorf("tick row %d has no Match", i+1))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	prev := l.mark()
	l.tickRows = make([]tickInfo, len(rows))
	l.tickBy = make(map[string]int, len(rows))
	for i, r := range rows {
		l.tickRows[i].row = r
		l.tickBy[r.Key] = i
	}
	for k := range l.memory {
		if _, ok := l.tickBy[k.row]; k.isRow && !ok {
			delete(l.memory, k)
		}
	}
	l.classify()
	l.rebuild(prev)
	return nil
}

// classify asks Match and Exempt once for every entry and tick row.
func (l *List) classify() {
	for i := range l.tickRows {
		t := &l.tickRows[i]
		t.match, t.exempt, t.total = make([]bool, len(l.items)), make([]bool, len(l.items)), 0
		for j, it := range l.items {
			if t.row.Match(it) {
				t.match[j] = true
				t.total++
				t.exempt[j] = t.row.Exempt != nil && t.row.Exempt(it)
			}
		}
	}
}

// Reset forgets the filter, the selection and the scroll position and marks the first entry; the fold state
// and the ticks stay.
func (l *List) Reset() {
	l.query.clear()
	l.searching, l.wheelView = false, wheelView{}
	l.rebuild(listMark{})
	l.cursor = l.firstEntry()
}

// SetFocused says whether the rows have the focus. Without it the marked row is drawn like any other, so
// only one mark shows on screen, and with ListSpec.ClickOpens a click opens nothing; the mark stays and shows again with the
// focus. The modal always draws it. A new list has the focus. The application sets it when the focus enters
// or leaves the rows.
func (l *List) SetFocused(on bool) { l.focused = on }

// SetEmpty replaces the sentence of the empty list with text, so it can name the state the list is in and
// the next step. text is final: the application resolves it from its own catalogue with its Translator,
// arguments and key placeholders included. The list escapes, dims and wraps it as it does ListSpec.Empty; an
// empty text restores ListSpec.Empty. The sentence of a filter without match stays the list's own.
func (l *List) SetEmpty(text string) { l.empty = text }

// SetNote sets a note that stays above the column titles, under the search line, in View and Overlay
// while it is set, whatever the list shows below it. text is the finished sentence of the application, as
// with SetEmpty; control characters are escaped and it wraps to the width. With warn the note reads as a
// warning, in the warning style behind the warning sign; otherwise it is dimmed. Empty text removes it.
func (l *List) SetNote(text string, warn bool) { l.notice, l.noteWarn = text, warn }

// SetGrouped shows the entries under their groups or as one flat list.
func (l *List) SetGrouped(on bool) {
	prev := l.mark()
	l.grouped = on
	l.rebuild(prev)
}

// SetFilter sets the filter text without typing it.
func (l *List) SetFilter(query string) {
	prev := l.mark()
	l.query.clear()
	l.query = newTextLine(query)
	l.follow()
	l.rebuild(prev)
}

// Paste puts pasted text into the filter at its cursor, cleaned as a text line cleans it, and rebuilds the
// rows. Nothing is taken unless the filter takes text.
func (l *List) Paste(text string) bool {
	if l.onBar() {
		if l.bar.Open() {
			return l.bar.Paste(text)
		}
		l.bar.Blur()
	}
	if l.Input() != InputText || !l.query.insert(text) {
		return false
	}
	l.follow()
	l.rebuild(l.mark())
	return true
}

// Query is the filter text.
func (l *List) Query() string { return l.query.String() }

// Searching reports whether a filter is being typed after the search key.
func (l *List) Searching() bool { return l.searching }

// Input is the input focus the list reads keys in: text while a filter is typed or the list filters as
// typed, navigation otherwise. While a list of values or the modal of the bar of SetBar is open, it is that of the bar.
func (l *List) Input() InputFocus {
	if l.onBar() && l.bar.modal {
		return InputNavigation
	}
	if l.onBar() && l.bar.open {
		return InputText
	}
	if l.searching || l.spec.Search == SearchAsTyped {
		return InputText
	}
	return InputNavigation
}

// Selected is the marked entry; a group row, a tick row or an empty list mark none.
func (l *List) Selected() (ItemID, bool) {
	m := l.mark()
	return m.id, m.ok && !m.isGroup && !m.all && !m.isTick
}

// SelectedTickRow is the key of the marked tick row; ok is false on any other row and in an empty list.
func (l *List) SelectedTickRow() (key string, ok bool) {
	m := l.mark()
	return m.tick, m.ok && m.isTick
}

// SelectedGroup is the key of the marked group row, empty for the group without key; ok is false on an entry,
// on the row of all and in an empty list.
func (l *List) SelectedGroup() (key string, ok bool) {
	m := l.mark()
	if !m.ok || !m.isGroup {
		return "", false
	}
	return m.group, true
}

// Current is the marked entry with its cells, for a panel that explains it; a group row, the row of all and
// an empty list mark none.
func (l *List) Current() (ListItem, bool) {
	id, ok := l.Selected()
	if !ok {
		return ListItem{}, false
	}
	for _, it := range l.items {
		if it.ID == id {
			it.Cells = slices.Clone(it.Cells)
			return it, true
		}
	}
	return ListItem{}, false
}

// Ticked is the IDs of the ticked entries in the order of the entries, shown or not.
func (l *List) Ticked() []ItemID {
	var ids []ItemID
	for _, it := range l.items {
		if l.ticked[it.ID] {
			ids = append(ids, it.ID)
		}
	}
	return ids
}

// Shown is the IDs of the entries the filter lets through, in the order they show and without group rows or
// the row of all. Entries of a folded group count, at the place of their group. The slice is a copy.
func (l *List) Shown() []ItemID {
	ids := []ItemID{}
	if !l.grouped {
		for k := range l.items {
			if i := l.at(k); l.hit[i] {
				ids = append(ids, l.items[i].ID)
			}
		}
		return ids
	}
	for _, g := range l.groupOrder() {
		for _, i := range l.byGroup[g] {
			if l.hit[i] {
				ids = append(ids, l.items[i].ID)
			}
		}
	}
	return ids
}

// SetTicked replaces the ticks. It rejects an ID that names no entry and then changes nothing. A partial
// selection a group remembers is forgotten.
func (l *List) SetTicked(ids []ItemID) error {
	known := make(map[ItemID]bool, len(l.items))
	for _, it := range l.items {
		known[it.ID] = true
	}
	var errs []error
	for _, id := range ids {
		if !known[id] {
			errs = append(errs, fmt.Errorf("entry %q is unknown", Escape(string(id))))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	clear(l.ticked)
	for _, id := range ids {
		l.ticked[id] = true
	}
	clear(l.memory)
	l.recount()
	return nil
}

// Select marks the entry id, unfolding its group where it is folded, and reports whether it is listed. An entry
// that was not marked before comes into sight, also where the wheel scrolled away.
func (l *List) Select(id ItemID) bool {
	for _, it := range l.items {
		if it.ID == id && l.grouped && l.folded[it.Group] && len(l.query.runes) == 0 {
			delete(l.folded, it.Group)
			l.rebuild(l.mark())
		}
	}
	before, _ := l.Selected()
	ok := l.reselect(listMark{id: id, ok: true})
	if ok && id != before {
		l.follow()
	}
	return ok
}

// Position says where the selection stands among the entries, group rows not counted: "pos/total", or with
// a filter "pos/shown (N total)"; empty for an empty list without filter. The list does not draw it; it is for
// FrameSpec.Position.
func (l *List) Position() string {
	shown, pos := 0, 0
	for i, r := range l.rows {
		if r.item < 0 {
			continue
		}
		shown++
		if i <= l.cursor {
			pos++
		}
	}
	// A group row counts as the entry above it, at least the first.
	pos = max(pos, min(shown, 1))
	switch {
	case l.searching || len(l.query.runes) > 0:
		return l.text.Lookup(TextListFiltered, pos, shown, len(l.items))
	case len(l.items) > 0:
		return fmt.Sprintf("%d/%d", pos, len(l.items))
	}
	return ""
}

// Update handles a key. open is the entry whose enter key was pressed, which the application opens as it
// opens any entry; handled is false for a key the list leaves to the application, such as up from the first
// row of a list that stops, which may lead to the zone above, and back without a filter.
func (l *List) Update(msg tea.KeyPressMsg) (open ItemID, handled bool) {
	if l.barKey(msg) {
		return "", true
	}
	focus := l.Input()
	k := l.spec.Keys
	if focus == InputText && l.query.takesEnd(msg) {
		l.query.edit(msg, false, l.keys)
		return "", true
	}
	for _, id := range []ActionID{k.Back, k.Enter, k.Search, k.Up, k.Down, k.PageUp, k.PageDown, k.First, k.Last, k.Left, k.Right, k.Toggle} {
		at := focus
		if id == k.Toggle && l.spec.TickWhileTyping {
			at = InputNavigation
		}
		if id == "" || !l.keys.Is(msg, id, at) {
			continue
		}
		open, handled = l.Act(id)
		// Where no group is left to fold, left and right move the cursor in the filter text.
		if handled || focus != InputText || id != k.Left && id != k.Right {
			return open, handled
		}
		break
	}
	if focus != InputText {
		// A key of the application on an entry out of sight only brings it into sight.
		id, ok := l.keys.Match(msg, focus)
		return "", ok && l.keys.actsOnEntry(id) && l.revealMark()
	}
	handled, changed := l.query.edit(msg, false, l.keys)
	if changed {
		l.follow()
		l.rebuild(l.mark())
	}
	return "", handled
}

// Act runs one of the list keys as its key does, for a click or a command that stands for the key.
func (l *List) Act(id ActionID) (open ItemID, handled bool) {
	k := l.spec.Keys
	n := len(l.rows)
	if id == "" {
		return "", false
	}
	if l.barAct(id) {
		return "", true
	}
	switch id {
	case k.Up, k.Down, k.PageUp, k.PageDown, k.First, k.Last:
		l.follow()
	case k.Enter:
		if !l.searching && l.revealMark() {
			return "", true
		}
	case k.Left, k.Right:
		if l.folds() && l.revealMark() {
			return "", true
		}
	case k.Toggle:
		if l.spec.Ticks && l.revealMark() {
			return "", true
		}
	default:
		if l.keys.actsOnEntry(id) && l.revealMark() {
			return "", true
		}
	}
	switch id {
	case k.Back:
		if !l.searching && len(l.query.runes) == 0 {
			return "", false
		}
		l.searching = false
		l.SetFilter("")
	case k.Enter:
		if l.searching {
			l.searching = false
			return "", true
		}
		if l.cursor >= n {
			return "", true
		}
		r := l.rows[l.cursor]
		if r.item >= 0 {
			return l.items[r.item].ID, true
		}
		if l.folds() && !r.all && !r.isTick {
			l.setFolded(r.group, !l.folded[r.group])
		}
	case k.Search:
		if l.spec.Search == SearchByKey {
			if !l.searching {
				l.query.move(len(l.query.runes))
			}
			l.searching = true
		}
	case k.Up:
		switch {
		case l.cursor > 0:
			l.cursor--
		case l.spec.Wrap && n > 0:
			l.cursor = n - 1
		case !l.searching:
			return "", false
		}
	case k.Down:
		switch {
		case l.cursor < n-1:
			l.cursor++
		case l.spec.Wrap:
			l.cursor = 0
		}
	case k.PageUp:
		l.jump(-max(l.page-1, 1))
	case k.PageDown:
		l.jump(max(l.page-1, 1))
	case k.First:
		l.cursor = 0
	case k.Last:
		l.cursor = max(n-1, 0)
	case k.Left, k.Right:
		if !l.folds() {
			return "", false
		}
		if l.cursor >= n {
			return "", true
		}
		r := l.rows[l.cursor]
		if r.all || r.isTick {
			return "", true
		}
		group := r.group
		if r.item >= 0 {
			group = l.items[r.item].Group
		}
		switch {
		case id == k.Left && !l.folded[group]:
			l.setFolded(group, true)
		case id == k.Right && r.item < 0 && l.folded[group]:
			l.setFolded(group, false)
		}
	case k.Toggle:
		if !l.spec.Ticks {
			return "", false
		}
		l.toggleRow()
	default:
		return "", false
	}
	return "", true
}

// Click handles a click on a target the list drew, as the MouseMap of its targets reports it. A click marks a
// row and a double click opens it, as enter does, also in a list that got the focus by the first of the two clicks.
// With ListSpec.ClickOpens one click opens it while the rows have the focus, as SetFocused said before the
// click. A click on a group row folds or unfolds it, and one on the search line starts the search. A
// filter being typed is kept and stops. A click on a tick box ticks or unticks its entry, group or the row of
// all and opens and folds nothing; a click on the title of a group only folds it. A click on a button acts as
// its key does through Act, so an action that is no list key comes back with handled false, and the application
// runs the Action of the MouseResult as it runs the key.
func (l *List) Click(r MouseResult) (open ItemID, handled bool) {
	if l.barClick(r) {
		return "", true
	}
	if !r.Handled {
		return "", false
	}
	if r.Zone == ZoneOutside {
		if !l.spec.CloseOutside {
			return "", false
		}
		return l.Act(l.spec.Keys.Back)
	}
	if j, ok := strings.CutPrefix(r.Item, listButtonRef); ok {
		n, err := strconv.Atoi(j)
		if err != nil || n < 0 || n >= len(l.spec.Buttons) {
			return "", false
		}
		return l.Act(l.spec.Buttons[n].Action)
	}
	if r.Item == "" {
		if r.Action != "" && r.Action == l.spec.Keys.Search {
			return l.Act(r.Action)
		}
		if l.keys.actsOnEntry(r.Action) && l.revealMark() {
			return "", true
		}
		return "", false
	}
	item, tick := strings.CutPrefix(r.Item, tickRef)
	if tick && !l.spec.Ticks {
		return "", false
	}
	target := listMark{id: ItemID(item), ok: true}
	if group, ok := strings.CutPrefix(item, groupRef); ok {
		target = listMark{group: group, isGroup: true, ok: true}
	} else if item == allRef {
		target = listMark{all: true, ok: true}
	} else if key, ok := strings.CutPrefix(item, tickRowRef); ok {
		target = listMark{tick: key, isTick: true, ok: true}
	}
	if !l.reselect(target) {
		return "", false
	}
	l.follow()
	switch {
	case l.searching:
		l.searching = false
		if tick {
			l.toggleRow()
		}
	case tick:
		l.toggleRow()
	case target.isGroup && l.folds():
		l.setFolded(target.group, !l.folded[target.group])
	case !target.isGroup && !target.all && !target.isTick && (r.Double || l.spec.ClickOpens && l.focused):
		return target.id, true
	}
	return "", true
}

// MenuEntry marks the entry whose context menu r asks for (MouseResult.Menu) and returns it. ok is false for any
// other result and once the list no longer shows the entry, so ContextMenuSpec.Acts asks it again with the same r.
func (l *List) MenuEntry(r MouseResult) (id ItemID, ok bool) {
	id = ItemID(strings.TrimPrefix(strings.TrimPrefix(r.Item, tickRef), foldRef))
	if !l.spec.Menu || !r.Menu || !l.reselect(listMark{id: id, ok: true}) {
		return "", false
	}
	l.searching = false
	l.follow()
	return id, true
}

// Wheel scrolls the rows by the notches of the wheel, WheelTextLines a notch, stops at their ends and leaves the
// selection where it is. The next key that moves the selection brings it back into sight; a key that acts on a
// selection out of sight only brings it into sight.
func (l *List) Wheel(steps int) {
	switch {
	case l.onBar() && l.bar.open:
		l.bar.wheelValues(steps)
	case l.onBar() && l.bar.modal:
		l.bar.wheelFields(steps)
	default:
		l.wheel(len(l.rows), l.page, steps)
	}
}

// CanWheel reports whether Wheel(steps) would scroll, so that the application may scroll what surrounds the list
// where it would not.
func (l *List) CanWheel(steps int) bool {
	switch {
	case l.onBar() && l.bar.open:
		return l.bar.canWheelValues(steps)
	case l.onBar() && l.bar.modal:
		return l.bar.canWheelFields(steps)
	}
	return l.can(len(l.rows), l.page, steps)
}

// revealMark is reveal for the marked row.
func (l *List) revealMark() bool {
	return !l.onBar() && l.cursor < len(l.rows) && l.reveal(l.cursor, l.page)
}

// scrollTo makes at the first row in sight, as the wheel does.
func (l *List) scrollTo(at int) { l.to(at, len(l.rows), l.page) }

// View draws the list with styles in width by height cells: the search line where the list has one, the
// bold column titles over a rule, and the rows that fit, the selection among them unless the wheel scrolled away; an empty list shows its
// sentence, a filter without match names the text and the key that clears it. Where the height is short, the
// rule gives way first, then the titles, then the note, then the bar of SetBar, last the search line, so that one line
// stays for the rows or the sentence. The scroll position stays while the selection is on the page. The last column of the rows
// is kept for the scroll bar of a list that does not fit. It returns a target for the free area of the rows, one per
// drawn row and one each for the search line and the scroll bar, counted from the top left of the list.
func (l *List) View(styles Styles, width, height int) (string, []Target) {
	return l.view(styles, width, height, false)
}

// view is View; modal keeps the search line of a list that filters as typed also where the search field
// stands in a bar, which the modal does not draw.
func (l *List) view(styles Styles, width, height int, modal bool) (string, []Target) {
	width, height = max(width, 0), max(height, 0)
	if height == 0 {
		return "", nil
	}
	targets := []Target{{Rect: Rect{Width: width, Height: height}, Zone: ZoneRows}}
	search := l.searchLine() || modal && l.spec.Search == SearchAsTyped
	note := l.fixedNote(width, styles)
	table := len(l.items) > 0
	// With too little height the head gives way until one line is left for the rows or their sentence: first
	// the rule, then the column titles, then the note, then the filter bar, last the search line.
	showRule, showTitle, showNote, showSearch := table, table, len(note) > 0, search
	showUnder := search && l.keys.lookOf(l.spec.FieldLook) == FieldsFlat
	showBar := l.bar != nil
	over := len(note) + 2*b2i(table) + b2i(search) + b2i(showUnder) + l.barHeight() - (height - 1)
	if over > 0 && showRule {
		showRule, over = false, over-1
	}
	if over > 0 && showTitle {
		showTitle, over = false, over-1
	}
	if over > 0 && showNote {
		showNote, over = false, over-len(note)
	}
	if over > 0 && showBar {
		showBar, over = false, over-l.barHeight()
	}
	if over > 0 && showUnder {
		showUnder, over = false, over-1
	}
	if over > 0 {
		showSearch = false
	}
	var lines []string
	if showSearch {
		if l.spec.Keys.Search != "" {
			targets = append(targets, Target{Rect: Rect{Y: len(lines), Width: width, Height: 1 + b2i(showUnder)}, Zone: ZoneRows, Action: l.spec.Keys.Search})
		}
		if t, ok := l.queryTarget(0, len(lines), width, l.keys.lookOf(l.spec.FieldLook), styles); ok {
			targets = append(targets, t)
		}
		field := l.searchField(width, l.keys.lookOf(l.spec.FieldLook), styles, l.searchFocused())
		lines = append(lines, field[:1+b2i(showUnder)]...)
	}
	if l.barHidden = l.bar != nil && !showBar; l.barHidden {
		l.bar.Blur()
	}
	below := 0
	if showBar {
		view, ts := l.bar.View(styles, width)
		targets = append(targets, OffsetTargets(ts, 0, len(lines))...)
		lines = append(lines, strings.Split(view, "\n")...)
		below = len(lines)
	}
	if showNote {
		lines = append(lines, note...)
	}
	indent, allAt := "", ""
	if l.grouped {
		indent, allAt = groupIndent, allIndent
	}
	tick := 0
	if l.spec.Ticks {
		tick = tickWidth
	}
	sign := l.signLead()
	icon := l.iconWidth(styles)
	// The scroll bar stands in the padding of the modal, and in the last column of the view. The rows leave that
	// column free, also while there is no bar, so no text moves when it comes or goes.
	rowWidth := width
	if !modal {
		rowWidth = max(width-1, 1)
	}
	room := max(rowWidth-2-len(indent)-tick-sign-icon, 0)
	layout := l.layout(room, styles)
	switch {
	case !table:
		lines = append(lines, l.note(l.emptyText(), width, styles)...)
	default:
		lead := "  " + indent + strings.Repeat(" ", tick+sign+icon)
		if showTitle {
			targets = append(targets, l.headTargets(layout, len(lead), len(lines))...)
			lines = append(lines, lead+styles.Render(StyleTitle, l.header(layout, styles)))
		}
		if showRule {
			lines = append(lines, lead+styles.Render(StyleHint, strings.Repeat(styles.Glyph(GlyphRule), min(tableWidth(layout.widths), room))))
		}
		if len(l.rows) == 0 && l.match != nil && len(l.query.runes) == 0 {
			lines = append(lines, l.note(l.emptyText(), width, styles)...)
		} else if len(l.rows) == 0 || l.unmatched {
			lines = append(lines, l.note(l.text.Lookup(TextListNoMatch, l.query.String(), l.keys.Label(l.spec.Keys.Back)), width, styles)...)
		}
	}
	start, end := l.window(height - len(lines))
	l.page = max(end-start, 1)
	first := len(lines)
	bar := scrollbar{part: l, at: start, shown: end - start, total: len(l.rows)}
	hasBar := end > start && bar.last() > 0 && (modal || width > 1)
	l.drawn = listSel{start: start, sel: l.drawn.sel}
	rangeFrom := -1
	if l.part.from != "" {
		rangeFrom = l.rowOf(l.part.from)
	}
	for i := start; i < end; i++ {
		r := l.rows[i]
		ref, text, boxAt := "", "", 0
		var d listDrawn
		foldAt, plain, tip := 0, false, ""
		switch {
		case r.all:
			box := l.box(tickScope{all: true}, styles)
			ref, text, boxAt = allRef, allAt+box+" "+l.allRow(styles), len(allAt)
			d.x, d.chars = 2+len(allAt)+len(box)+1, valueChars(Escape(l.text.Lookup(TextListAll)), 0)
		case r.item < 0 && !r.isTick:
			ref, text, boxAt = groupRef+r.group, l.groupLine(r.group, layout, styles), lipgloss.Width(styles.Glyph(GlyphExpanded))+1
			d.x, d.chars = l.groupChars(r.group, layout, styles)
		case r.isTick:
			box := l.box(tickScope{row: r.tick, isRow: true}, styles)
			ref, text, boxAt = tickRowRef+r.tick, allAt+box+" "+l.tickRow(r.tick, styles), len(allAt)
			d.x, d.chars = 2+len(allAt)+lipgloss.Width(box)+1, valueChars(Escape(l.tickRows[l.tickBy[r.tick]].row.Title), 0)
		default:
			it := l.items[r.item]
			ref, text, boxAt = string(it.ID), indent, len(indent)
			var node listTreeRow
			if l.part.tree != nil {
				node = l.part.tree(it.ID)
			}
			switch {
			case !l.spec.Ticks:
			case node.plain:
				text += strings.Repeat(" ", tickWidth)
			case rangeFrom >= 0 && min(rangeFrom, l.cursor) <= i && i <= max(rangeFrom, l.cursor) && !l.onlyAbove(r.item):
				text += styles.Render(StyleActive, "[+]") + " "
			case l.part.ticked != nil:
				text += styles.TickBox(l.part.ticked(it.ID)) + " "
			default:
				text += styles.TickBox(l.ticked[it.ID]) + " "
			}
			if sign > 0 {
				mark, style := l.part.sign(it.ID)
				text += Pad(styles.Render(style, mark), signWidth)
			}
			lay := layout
			if node.indent > 0 {
				arrow := ""
				if node.fold {
					g := GlyphCollapsed
					if node.open || r.item < len(l.above) && l.above[r.item] {
						g = GlyphExpanded
					}
					arrow = styles.Glyph(g)
					foldAt = 2 + len(indent) + tick + sign + node.indent - 2
				}
				text += strings.Repeat(" ", node.indent-2) + Pad(arrow, 2)
				lay.widths = slices.Clone(layout.widths)
				lay.widths[0] = max(lay.widths[0]-node.indent, 0)
			}
			name := it.IconName
			if (node.open || r.item < len(l.above) && l.above[r.item]) && styles.Icon(node.openIcon) != "" {
				name = node.openIcon
			}
			if l.part.fallback != "" && name != "" && !strings.HasPrefix(string(name), "folder") && styles.Icon(name) == "" {
				name = l.part.fallback
			}
			text += Pad(styles.iconIn(it.IconColor, name), icon)
			d.x = 2 + len(indent) + tick + sign + node.indent + icon
			if node.note != "" {
				note := styles.Truncate(Escape(node.note), max(rowWidth-d.x, 0))
				style := StyleHint
				if node.warn {
					style = StyleWarn
				}
				text += styles.Render(style, note)
				d.chars = valueChars(note, 0)
			} else {
				text += l.line(it, lay, styles)
				tip = l.cutCells(it.Cells, lay, styles, rowWidth-d.x)
				d.chars = l.rowChars(it.Cells, 0, 0, lay, styles)
			}
			plain = node.plain
		}
		if l.spec.Ticks && !plain {
			d.boxX, d.boxW = 2+boxAt, 3
		}
		a, b := l.drawn.sel.cells(uint64(i), len(d.chars))
		marked := i == l.cursor && (modal || l.focused) && !l.onBar()
		text = d.highlight(text, a, b, marked, styles)
		l.drawn.rows = append(l.drawn.rows, d)
		l.drawn.layout = append(l.drawn.layout, d.selRow(uint64(i)))
		menu := l.spec.Menu && r.item >= 0 && !plain
		targets = append(targets, Target{Rect: Rect{Y: len(lines), Width: width, Height: 1}, Zone: ZoneRows,
			Action: l.spec.Keys.Enter, Item: ref, Menu: menu, MenuHold: menu && !l.spec.ClickOpens, Tip: tip})
		if foldAt > 0 {
			targets = append(targets, Target{Rect: Rect{X: foldAt, Y: len(lines), Width: 2, Height: 1}, Zone: ZoneRows,
				Action: l.spec.Keys.Enter, Item: foldRef + ref, Menu: menu})
		}
		if l.spec.Ticks && !plain {
			// The box is drawn after the row, so it lies on top of it and a click on it never folds or opens.
			targets = append(targets, Target{Rect: Rect{X: 2 + boxAt, Y: len(lines), Width: 3, Height: 1}, Zone: ZoneRows,
				Action: l.spec.Keys.Toggle, Item: tickRef + ref, Menu: menu})
		}
		lines = append(lines, styles.Row(text, rowWidth, marked))
	}
	out := make([]string, height)
	for i := range out {
		if i < len(lines) {
			out[i] = Pad(Clip(lines[i], width), width)
		} else {
			out[i] = strings.Repeat(" ", width)
		}
	}
	if end > start {
		targets = append(targets, Target{Rect: Rect{Y: first, Width: width, Height: end - start}, Zone: ZoneRows, selection: l})
	}
	if hasBar {
		targets = append(targets, bar.target(Rect{X: rowWidth, Y: first, Width: 1, Height: end - start}, ZoneRows))
		if !modal {
			styles.drawBars(out, targets[len(targets)-1:])
		}
	}
	kept := targets[:0]
	for _, t := range targets {
		if t.Rect.Y < height {
			kept = append(kept, t)
		}
	}
	if l.onBar() && l.bar.Open() {
		out, kept = l.drawBarList(out, kept, below, styles, width)
	}
	return strings.Join(out, "\n"), ownedBy(kept, l)
}

// emptyText is the sentence of the empty list.
func (l *List) emptyText() string {
	if l.empty == "" {
		return l.text.Lookup(l.spec.Empty)
	}
	return l.empty
}

func (l *List) searchLine() bool {
	return !l.spec.SearchInBar && (l.spec.Search == SearchAsTyped || l.searching || len(l.query.runes) > 0)
}

// searchField draws the filter in width cells. Flat, it is the search bar and the line below it, focused as given.
// Else it is one row: after the search key while it is typed or kept, with a cursor while it is typed, and the
// placeholder while it is empty.
func (l *List) searchField(width int, look FieldLook, styles Styles, focused bool) []string {
	if look == FieldsFlat {
		return styles.searchBar(l.text, &l.query, width, focused)
	}
	typing := l.searching || l.spec.Search == SearchAsTyped
	lead := ""
	if l.spec.Search == SearchByKey {
		lead = Escape(l.keys.Label(l.spec.Keys.Search)) + " "
	}
	if len(l.query.runes) == 0 && !l.searching {
		hint := l.text.Lookup(TextSearchPrompt)
		if l.spec.Search == SearchByKey {
			hint = l.text.Lookup(TextSearchKey, l.keys.Label(l.spec.Keys.Search))
		}
		return []string{styles.Field(Pad(styles.placeholder(styles.Truncate(Escape(hint), width)), width))}
	}
	room := max(width-lipgloss.Width(lead), 0)
	return []string{styles.Field(Pad(Clip(lead+l.query.view(room, styles, typing, ""), width), width))}
}

// searchFocused reports whether what is typed goes into the search field.
func (l *List) searchFocused() bool {
	return l.focused && (l.searching || l.spec.Search == SearchAsTyped)
}

// searchRows is the height the modal keeps for the search line, with the line below a flat one.
func (l *List) searchRows() int {
	if l.spec.Search == SearchNone || l.spec.SearchInBar {
		return 1
	}
	return l.keys.lookOf(l.spec.FieldLook).rows()
}

// queryTarget marks the filter text in the search field drawn from column x of row y in width cells, where it
// draws text.
func (l *List) queryTarget(x, y, width int, look FieldLook, styles Styles) (Target, bool) {
	if len(l.query.runes) == 0 && !l.searching {
		return Target{}, false
	}
	if look == FieldsFlat {
		t := styles.searchTarget(&l.query, x, y, width)
		return t, t.Rect.Width > 0
	}
	lead := 0
	if l.spec.Search == SearchByKey {
		lead = lipgloss.Width(Escape(l.keys.Label(l.spec.Keys.Search))) + 1
	}
	if width <= lead {
		return Target{}, false
	}
	return lineTarget(&l.query, x+lead, y, width-lead), true
}

// note is a dimmed sentence wrapped into width cells.
func (l *List) note(text string, width int, styles Styles) []string {
	lines := Wrap(Escape(text), max(width-2, 1))
	for i, line := range lines {
		lines[i] = "  " + styles.Render(StyleHint, line)
	}
	return lines
}

// fixedNote draws the note of SetNote in width cells; the lines after the first of a warning stand under
// its text, not under the sign, like the question of a dialog.
func (l *List) fixedNote(width int, styles Styles) []string {
	if l.notice == "" {
		return nil
	}
	if !l.noteWarn {
		return l.note(l.notice, width, styles)
	}
	lead := styles.Render(StyleWarn, styles.Glyph(GlyphWarning)) + " "
	lw := 2 + lipgloss.Width(lead)
	lines := Wrap(Escape(l.notice), max(width-lw, 1))
	for i, line := range lines {
		prefix := strings.Repeat(" ", lw)
		if i == 0 {
			prefix = "  " + lead
		}
		lines[i] = prefix + styles.Render(StyleWarn, line)
	}
	return lines
}

// allRow is how the row of all reads: the title in the accent colour and, dimmed, the number of shown entries.
func (l *List) allRow(styles Styles) string {
	n := l.boxes[tickScope{all: true}].shown
	return styles.Render(StyleActive, Escape(l.text.Lookup(TextListAll))) + styles.Render(StyleHint, fmt.Sprintf(" (%d)", n))
}

// tickRow is how a tick row reads: the title in the accent colour and, dimmed, the number of entries Match
// accepts, whatever the filter.
func (l *List) tickRow(key string, styles Styles) string {
	t := l.tickRows[l.tickBy[key]]
	return styles.Render(StyleActive, Escape(t.row.Title)) + styles.Render(StyleHint, fmt.Sprintf(" (%d)", t.total))
}

// exempt reports whether the scope s never ticks the entry i.
func (l *List) exempt(s tickScope, i int) bool {
	return s.isRow && l.tickRows[l.tickBy[s.row]].exempt[i]
}

// box is the box of a scope: all shown entries ticked, some, or none. The characters alone tell the three
// apart.
func (l *List) box(s tickScope, styles Styles) string {
	c := l.boxes[s]
	switch {
	case c.on == 0:
		return "[ ]"
	case c.freeOn == c.free:
		return styles.TickBox(true)
	}
	return styles.Render(StyleActive, "[-]")
}

// groupRow is how a group row reads: the fold glyph, the tick box where the list has them, the category mark,
// the title in the accent colour and, dimmed, the number of its entries.
func (l *List) groupRow(group string, styles Styles) string {
	prefix, title, suffix := l.groupParts(group, styles)
	return prefix + title + suffix
}

// groupParts are the parts of a group row: what stands before the title, the title and what follows it.
func (l *List) groupParts(group string, styles Styles) (prefix, title, suffix string) {
	glyph := GlyphExpanded
	count := l.count(group)
	if l.folded[group] && len(l.query.runes) == 0 && count > 0 {
		glyph = GlyphCollapsed
	}
	name := l.groupTitle(group)
	title = styles.Render(StyleActive, Escape(name))
	if l.spec.Outline {
		lead := " "
		if count > 0 {
			lead = styles.Glyph(glyph)
		}
		return styles.Render(StyleHint, lead) + " ", title, ""
	}
	box := ""
	if l.spec.Ticks {
		box = l.box(tickScope{group: group}, styles) + " "
	}
	return styles.Render(StyleHint, styles.Glyph(glyph)) + " " + box + styles.CategoryMark(group) + " ", title,
		styles.Render(StyleHint, fmt.Sprintf(" (%d)", count))
}

// groupTitle is what a group row shows as its title: the described title, else the key, and for the group
// without key the text of the list.
func (l *List) groupTitle(group string) string {
	if group == "" {
		id := l.spec.NoGroup
		if id == "" {
			id = TextListNoGroup
		}
		return l.text.Lookup(id)
	}
	if g, ok := l.groups[group]; ok && g.Title != "" {
		return g.Title
	}
	return group
}

// count is the number of entries of a group, whatever the filter.
func (l *List) count(group string) int { return len(l.byGroup[group]) }

func (l *List) folds() bool { return l.grouped && len(l.query.runes) == 0 }

func (l *List) setFolded(group string, folded bool) {
	if l.count(group) == 0 {
		return
	}
	if folded {
		l.folded[group] = true
	} else {
		delete(l.folded, group)
	}
	l.rebuild(listMark{group: group, isGroup: true, ok: true})
}

func (l *List) jump(by int) { l.cursor = min(max(l.cursor+by, 0), max(len(l.rows)-1, 0)) }

func (l *List) mark() listMark {
	if l.cursor < 0 || l.cursor >= len(l.rows) {
		return listMark{}
	}
	r := l.rows[l.cursor]
	switch {
	case r.all:
		return listMark{all: true, ok: true}
	case r.isTick:
		return listMark{tick: r.tick, isTick: true, ok: true}
	case r.item < 0:
		return listMark{group: r.group, isGroup: true, ok: true}
	}
	return listMark{id: l.items[r.item].ID, ok: true}
}

// reselect marks the row of m and reports whether it shows.
func (l *List) reselect(m listMark) bool {
	if !m.ok {
		return false
	}
	for i, r := range l.rows {
		if (m.all && r.all) || (m.isTick && r.isTick && r.tick == m.tick) ||
			(m.isGroup && r.item < 0 && !r.all && !r.isTick && r.group == m.group) ||
			(!m.isGroup && !m.all && r.item >= 0 && l.items[r.item].ID == m.id) {
			l.cursor = i
			return true
		}
	}
	return false
}

func (l *List) firstEntry() int {
	for i, r := range l.rows {
		if r.item >= 0 {
			return i
		}
	}
	return 0
}

// rebuild recomputes the shown rows and marks prev where it still shows. Without a filter a grouped list
// shows every group row and the entries of the open groups; with one, every entry that matches under its
// group, folded or not, and the group rows of those entries. The fold state itself stays.
func (l *List) rebuild(prev listMark) {
	l.drawn.sel = textRange{}
	query := l.queryKey()
	l.hit = slices.Grow(l.hit[:0], len(l.items))[:len(l.items)]
	for i := range l.items {
		if l.match != nil {
			l.hit[i] = l.match(l.items[i].ID)
		} else {
			l.hit[i] = query == "" || strings.Contains(l.search[i], query)
		}
	}
	first := l.keepAbove(query)
	l.recount()
	l.rows = l.rows[:0]
	if l.spec.Ticks && l.spec.AllRow && l.boxes[tickScope{all: true}].shown > 0 {
		l.rows = append(l.rows, listRow{item: -1, all: true})
	}
	if l.spec.Ticks {
		for _, t := range l.tickRows {
			if l.boxes[tickScope{row: t.row.Key, isRow: true}].shown > 0 {
				l.rows = append(l.rows, listRow{item: -1, tick: t.row.Key, isTick: true})
			}
		}
	}
	if !l.grouped {
		for k := range l.items {
			if i := l.at(k); l.hit[i] {
				l.rows = append(l.rows, listRow{item: i})
			}
		}
	} else {
		for _, g := range l.groupOrder() {
			if l.boxes[tickScope{group: g}].shown == 0 && (query != "" || l.match != nil) {
				continue
			}
			l.rows = append(l.rows, listRow{item: -1, group: g})
			for _, i := range l.byGroup[g] {
				if l.hit[i] && (query != "" || !l.folded[g]) {
					l.rows = append(l.rows, listRow{item: i})
				}
			}
		}
	}
	found := l.reselect(prev)
	if !found {
		l.cursor = min(max(l.cursor, 0), max(len(l.rows)-1, 0))
	}
	// A newly typed filter of a tree moves the mark to a match where it has none or stands on the way up.
	if first.ok && query != l.asked && (!found || prev.id == l.items[0].ID) {
		l.reselect(first)
	}
	l.asked = query
}

// keepAbove lets the folders above every match of a tree through the filter, and the way up, and returns the
// first match.
func (l *List) keepAbove(query string) (first listMark) {
	l.above, l.unmatched = l.above[:0], false
	if l.part.levels == nil || query == "" {
		return first
	}
	l.above = slices.Grow(l.above, len(l.items))[:len(l.items)]
	clear(l.above)
	need := 0 // the entries of a lower level before this place are above something shown
	for i := len(l.items) - 1; i > 0; i-- {
		level, hit := l.part.levels[i], l.hit[i]
		l.above[i] = level < need
		if hit {
			first = listMark{id: l.items[i].ID, ok: true}
		}
		if hit || l.above[i] {
			l.hit[i], need = true, level
		}
	}
	l.hit[0], l.unmatched = true, !first.ok
	return first
}

// onlyAbove reports whether entry i of a tree shows under the filter for what is below it, not as a match.
func (l *List) onlyAbove(i int) bool {
	query := l.queryKey()
	return l.part.levels != nil && query != "" && !strings.Contains(l.search[i], query)
}

// groupOrder is the groups of a grouped list in the order they show.
func (l *List) groupOrder() []string {
	groups := make([]string, 0, len(l.byGroup))
	for g := range l.byGroup {
		groups = append(groups, g)
	}
	for k, g := range l.groups {
		if _, ok := l.byGroup[k]; !ok && g.Keep {
			groups = append(groups, k)
		}
	}
	// Groups go in alphabetical order of their shown title, the group without key last; an outline keeps
	// the order of SetGroups first, the groups it does not describe after them.
	slices.SortFunc(groups, func(a, b string) int {
		if l.spec.Outline {
			ia, oka := l.order[a]
			ib, okb := l.order[b]
			switch {
			case oka && okb && ia != ib:
				return ia - ib
			case oka != okb:
				if oka {
					return -1
				}
				return 1
			}
		}
		if (a == "") != (b == "") {
			if a == "" {
				return 1
			}
			return -1
		}
		if c := strings.Compare(l.groupTitle(a), l.groupTitle(b)); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	return groups
}

// queryKey is the filter as the entries are matched against it.
func (l *List) queryKey() string { return strings.ToLower(strings.TrimSpace(l.query.String())) }

// index prepares search, widths and byGroup from the entries, for those from place from on; the ones before
// keep what they have.
func (l *List) index(from int) {
	cols := l.spec.Columns
	if from == 0 {
		l.widths = make([][2]int, len(cols))
		l.byGroup = map[string][]int{}
		l.icons = map[IconName]bool{}
		if l.part.fallback != "" {
			l.icons[l.part.fallback] = true
		}
	}
	items := l.items[from:]
	// One buffer holds the search text of every entry, which saves an allocation per entry.
	var b strings.Builder
	size := 0
	for _, it := range items {
		for _, v := range it.Cells {
			size += len(v) + 1
		}
		size += len(it.SearchText)
	}
	b.Grow(size)
	ends := make([]int, len(items))
	for i, it := range items {
		for _, v := range it.Cells {
			writeLower(&b, v)
			b.WriteByte(' ')
		}
		writeLower(&b, it.SearchText)
		ends[i] = b.Len()
		l.byGroup[it.Group] = append(l.byGroup[it.Group], from+i)
		if it.IconName != "" {
			l.icons[it.IconName] = true
		}
		for c, v := range it.Cells {
			long, short := cellWidth(v), 0
			if s, ok := cols[c].Short[v]; ok {
				short = cellWidth(s)
			} else {
				short = long
			}
			if l.tag(c, v) != ElementPlain {
				long, short = long+2, short+2
			}
			if c == 0 && l.part.tree != nil {
				node := l.part.tree(it.ID)
				long, short = long+node.indent, short+node.indent
				if node.openIcon != "" {
					l.icons[node.openIcon] = true
				}
			}
			l.widths[c] = [2]int{max(l.widths[c][0], long), max(l.widths[c][1], short)}
		}
	}
	all := b.String()
	l.search = slices.Grow(l.search[:from], len(items))
	start := 0
	for _, end := range ends {
		l.search = append(l.search, all[start:end])
		start = end
	}
}

// writeLower writes strings.ToLower(v) to b, without an allocation for ASCII.
func writeLower(b *strings.Builder, v string) {
	upper := false
	for i := 0; i < len(v); i++ {
		if v[i] >= utf8.RuneSelf {
			b.WriteString(strings.ToLower(v))
			return
		}
		upper = upper || 'A' <= v[i] && v[i] <= 'Z'
	}
	if !upper {
		b.WriteString(v)
		return
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		b.WriteByte(c)
	}
}

// cellWidth is the width of v as cell shows it; printable ASCII, the common case, needs no escaping.
func cellWidth(v string) int {
	for i := 0; i < len(v); i++ {
		if v[i] < 0x20 || v[i] > 0x7e {
			return lipgloss.Width(Escape(v))
		}
	}
	return len(v)
}

// in reports whether entry i belongs to scope s, shown or not.
func (l *List) in(s tickScope, i int) bool {
	switch {
	case s.all:
		return true
	case s.isRow:
		return l.tickRows[l.tickBy[s.row]].match[i]
	}
	return l.items[i].Group == s.group
}

// recount sets boxes from hit and the ticks, for every scope in names. It goes group by group, which saves a
// lookup per entry.
func (l *List) recount() {
	clear(l.boxes)
	var all tickCount
	for g, idx := range l.byGroup {
		var c tickCount
		for _, i := range idx {
			if l.hit[i] {
				c.shown++
				if l.ticked[l.items[i].ID] {
					c.on++
				}
			}
		}
		c.free, c.freeOn = c.shown, c.on
		l.boxes[tickScope{group: g}] = c
		all.shown, all.on = all.shown+c.shown, all.on+c.on
	}
	all.free, all.freeOn = all.shown, all.on
	l.boxes[tickScope{all: true}] = all
	for _, t := range l.tickRows {
		var c tickCount
		for i, m := range t.match {
			if !m || !l.hit[i] {
				continue
			}
			on := l.ticked[l.items[i].ID]
			c.shown++
			if on {
				c.on++
			}
			if !t.exempt[i] {
				c.free++
				if on {
					c.freeOn++
				}
			}
		}
		l.boxes[tickScope{row: t.row.Key, isRow: true}] = c
	}
}

// tally adds on to the ticked entries of every scope that holds the shown entry i.
func (l *List) tally(i, on int) {
	add := func(s tickScope, free bool) {
		c := l.boxes[s]
		c.on += on
		if free {
			c.freeOn += on
		}
		l.boxes[s] = c
	}
	add(tickScope{all: true}, true)
	add(tickScope{group: l.items[i].Group}, true)
	for _, t := range l.tickRows {
		if t.match[i] {
			add(tickScope{row: t.row.Key, isRow: true}, !t.exempt[i])
		}
	}
}

// members are the indexes of the entries a scope covers: those that pass the filter, whether their group is
// folded or not, so ticking acts on what the filter shows and never on what it hides.
func (l *List) members(s tickScope) []int {
	var idx []int
	for i := range l.items {
		if l.hit[i] && l.in(s, i) {
			idx = append(idx, i)
		}
	}
	return idx
}

// toggleRow ticks what the marked row stands for.
func (l *List) toggleRow() {
	if l.cursor < 0 || l.cursor >= len(l.rows) {
		return
	}
	switch r := l.rows[l.cursor]; {
	case r.all:
		l.toggleScope(tickScope{all: true})
	case r.isTick:
		l.toggleScope(tickScope{row: r.tick, isRow: true})
	case r.item < 0:
		l.toggleScope(tickScope{group: r.group})
	default:
		it := l.items[r.item]
		l.ticked[it.ID] = !l.ticked[it.ID]
		if l.ticked[it.ID] {
			l.tally(r.item, 1)
		} else {
			delete(l.ticked, it.ID)
			l.tally(r.item, -1)
		}
		// A single toggle makes the remembered partial selections of every scope that holds the entry stale.
		for k := range l.memory {
			if k.all || !k.isRow && k.group == it.Group || k.isRow && l.tickRows[l.tickBy[k.row]].match[r.item] {
				delete(l.memory, k)
			}
		}
	}
}

// toggleScope steps the shown entries of s through partial selection, all, none and back to the partial
// selection, which it remembers at the first step. Without a partial selection it alternates between all and
// none. The memory belongs to the filter it was made under. A tick row ticks only the entries it does not
// exempt, but unticking clears them all; the partial selection it restores never holds an exempt entry.
func (l *List) toggleScope(s tickScope) {
	idx := l.members(s)
	if len(idx) == 0 {
		return
	}
	var on, free []ItemID
	off := 0
	for _, i := range idx {
		id := l.items[i].ID
		if l.ticked[id] {
			on = append(on, id)
		} else if !l.exempt(s, i) {
			off++
		}
		if !l.exempt(s, i) {
			free = append(free, id)
		}
	}
	tick := func(ids ...ItemID) {
		for _, id := range ids {
			l.ticked[id] = true
		}
	}
	clearAll := func() {
		for _, i := range idx {
			delete(l.ticked, l.items[i].ID)
		}
	}
	mem, remembered := l.memory[s]
	remembered = remembered && mem.query == l.queryKey()
	var restore []ItemID
	if remembered {
		for _, id := range mem.ids {
			if slices.Contains(free, id) {
				restore = append(restore, id)
			}
		}
	}
	switch {
	case len(on) > 0 && off > 0:
		l.memory[s] = tickMemory{ids: on, query: l.queryKey()}
		tick(free...)
	case len(on) > 0:
		clearAll()
	case len(restore) > 0:
		tick(restore...)
	default:
		tick(free...)
	}
	// A group overlaps no other group; every other pair of scopes may share entries, so their memory is stale.
	for k := range l.memory {
		if k != s && (s.all || k.all || s.isRow || k.isRow) {
			delete(l.memory, k)
		}
	}
	l.recount()
}

// window is the range of rows that fits into room rows. The scroll position stays while it shows the selection
// or the wheel moved it; else a selection outside it comes in at the nearest edge. Left-over room is filled from
// above.
func (l *List) window(room int) (start, end int) {
	n := len(l.rows)
	if n == 0 || room <= 0 {
		return 0, 0
	}
	start = min(max(l.offset, 0), max(n-room, 0))
	switch {
	case l.cursor < start:
		start = l.cursor
	case l.cursor >= start+room:
		start = l.cursor - room + 1
	}
	start = l.place(n, room, start)
	return start, min(start+room, n)
}

// tableLayout is how a table fits a width: the width of every column, 0 for a column left out, and whether
// a column shows its short labels.
type tableLayout struct {
	widths []int
	short  []bool
}

// cell is what column i shows of a row's cells, escaped; a missing cell of a group is empty.
func (l *List) cell(cells []string, i int, short bool) string {
	v := ""
	if i < len(cells) {
		v = cells[i]
	}
	if s, ok := l.spec.Columns[i].Short[v]; ok && short {
		v = s
	}
	return Escape(v)
}

// layout fits the table into width cells. The widths come from every entry, the filtered-out ones included,
// so the columns keep their width while a filter is typed. When a row does not fit, the free text gives way
// first, down to flexFloor; then a column with short labels shows them; then the optional columns are left
// out from the right; and only then are the remaining values cut, the widest first, never below the width
// of their title. The first column is never cut, except with listPart.signRight. The free text gets whatever
// room is left. A described group with entries counts like an entry: its cells in their columns and its head,
// beyond the room before the first column, in the first.
func (l *List) layout(width int, styles Styles) tableLayout {
	cols := l.spec.Columns
	n := len(cols)
	lay := tableLayout{widths: make([]int, n), short: make([]bool, n)}
	title := func(i int) int { return lipgloss.Width(l.titles[i]) }
	described := l.describedGroups()
	natural := func(i int) int {
		w := title(i)
		if lay.short[i] {
			w = max(w, l.widths[i][1])
		} else {
			w = max(w, l.widths[i][0])
		}
		if i == 0 && l.part.signRight {
			w = max(w, l.widths[i][0]+signWidth)
		}
		for _, g := range described {
			if i == 0 {
				w = max(w, lipgloss.Width(l.groupRow(g.Key, styles))-l.lead(styles))
			} else {
				w = max(w, lipgloss.Width(l.cell(g.Cells, i, lay.short[i])))
			}
		}
		return w
	}
	flex, flexWidth := -1, 0
	for i, c := range cols {
		if i < len(l.part.hidden) && l.part.hidden[i] {
			continue
		}
		lay.widths[i] = natural(i)
		if c.Flex {
			flex, flexWidth = i, lay.widths[i]
			lay.widths[i] = min(flexWidth, max(title(i), flexFloor))
		}
	}
	for i, c := range cols {
		if c.Short != nil && i != flex && tableWidth(lay.widths) > width {
			lay.short[i] = true
			lay.widths[i] = natural(i)
		}
	}
	for i := n - 1; i > 0 && tableWidth(lay.widths) > width; i-- {
		if cols[i].Optional {
			lay.widths[i] = 0
		}
	}
	for tableWidth(lay.widths) > width {
		widest := -1
		for i := 1; i < n; i++ {
			if i != flex && lay.widths[i] > title(i) && (widest < 0 || lay.widths[i] >= lay.widths[widest]) {
				widest = i
			}
		}
		if widest < 0 && flex >= 0 && lay.widths[flex] > title(flex) {
			widest = flex
		}
		if widest < 0 {
			break
		}
		lay.widths[widest]--
	}
	if l.part.signRight { // the sign stays in sight behind a cut name
		lay.widths[0] = min(lay.widths[0], max(width, signWidth))
	}
	if flex >= 0 && lay.widths[flex] > 0 {
		lay.widths[flex] = min(flexWidth, lay.widths[flex]+max(width-tableWidth(lay.widths), 0))
	}
	return lay
}

// tableWidth is how wide a line of columns of the given widths is, the gaps between them included.
func tableWidth(widths []int) int {
	total, shown := 0, 0
	for _, w := range widths {
		if w > 0 {
			total += w
			shown++
		}
	}
	return total + len(columnGap)*max(shown-1, 0)
}

// header is the line of column titles, aligned with the rows.
func (l *List) header(lay tableLayout, styles Styles) string {
	var parts []string
	for i, c := range l.spec.Columns {
		if w := lay.widths[i]; w > 0 {
			parts = append(parts, align(styles.Truncate(l.titles[i], w), w, c.Right))
		}
	}
	return strings.TrimRight(strings.Join(parts, columnGap), " ")
}

// headTargets are the targets of the column titles that take a click, drawn in line y from column x on.
func (l *List) headTargets(lay tableLayout, x, y int) []Target {
	var out []Target
	for i, item := range l.part.heads {
		w := lay.widths[i]
		if w <= 0 {
			continue
		}
		if item != "" {
			out = append(out, Target{Rect: Rect{X: x, Y: y, Width: w, Height: 1}, Zone: ZoneRows, Item: item})
		}
		x += w + len(columnGap)
	}
	return out
}

// iconWidth is the room of the icons and the space after them, 0 where none of them shows.
func (l *List) iconWidth(styles Styles) int {
	n := 0
	for name := range l.icons {
		if w := lipgloss.Width(styles.Icon(name)); w > 0 {
			n = max(n, w+1)
		}
	}
	return n
}

// lead is the room before the first column: the indent of a grouped list, the tick box, the sign and the icon.
func (l *List) lead(styles Styles) int {
	n := 0
	if l.grouped {
		n = len(groupIndent)
	}
	if l.spec.Ticks {
		n += tickWidth
	}
	return n + l.signLead() + l.iconWidth(styles)
}

// signLead is the room of the sign before the first column.
func (l *List) signLead() int {
	if l.part.sign == nil || l.part.signRight {
		return 0
	}
	return signWidth
}

// describedGroups are the groups with a description that have entries or are kept, in no order.
func (l *List) describedGroups() []ListGroup {
	if !l.grouped || len(l.groups) == 0 {
		return nil
	}
	var out []ListGroup
	for k, g := range l.groups {
		if _, has := l.byGroup[k]; has || g.Keep {
			out = append(out, g)
		}
	}
	return out
}

// line draws the cells of an entry into the columns, each cut to its width and marked where it is cut.
func (l *List) line(it ListItem, lay tableLayout, styles Styles) string {
	first := StyleText
	if l.part.tone != nil {
		first = l.part.tone(it.ID)
	}
	parts := l.columns(it.Cells, 0, first, lay, styles)
	if l.part.signRight && lay.widths[0] > 0 {
		mark, style := l.part.sign(it.ID)
		if mark != " " {
			mark = styles.Render(style, mark)
		}
		parts[0] += " " + mark
	}
	return strings.TrimRight(strings.Join(parts, columnGap), " ")
}

// groupLine draws a group row: the group head padded to the first column and, flush with the entries, the
// cells of the group from the second column on. The head is never cut.
func (l *List) groupLine(group string, lay tableLayout, styles Styles) string {
	head := l.groupRow(group, styles)
	g, ok := l.groups[group]
	if !ok || len(g.Cells) == 0 {
		return head
	}
	rest := l.columns(g.Cells, 1, StyleText, lay, styles)
	if len(rest) == 0 {
		return head
	}
	head += strings.Repeat(" ", max(l.lead(styles)+lay.widths[0]-lipgloss.Width(head), 0))
	return strings.TrimRight(head+columnGap+strings.Join(rest, columnGap), " ")
}

// shown is what column i shows of a row's cells: the escaped value cut to the width of the column.
func (l *List) shown(cells []string, i int, lay tableLayout, styles Styles) string {
	w := lay.widths[i]
	if i == 0 && l.part.signRight {
		w -= signWidth
	}
	if i < len(cells) && l.tag(i, cells[i]) != ElementPlain {
		return " " + styles.Truncate(l.cell(cells, i, lay.short[i]), max(w-2, 0)) + " "
	}
	return styles.Truncate(l.cell(cells, i, lay.short[i]), w)
}

// tag is the element colour of the tag that the value v of column i is drawn as, ElementPlain for no tag.
func (l *List) tag(i int, v string) ElementColor {
	if i >= len(l.spec.Columns) || l.spec.Columns[i].Tag == nil || v == "" {
		return ElementPlain
	}
	return l.spec.Columns[i].Tag(v)
}

// cutCells are the values of a row that its columns in room cells do not show in full, one per line.
func (l *List) cutCells(cells []string, lay tableLayout, styles Styles, room int) string {
	var cut []string
	x := 0
	for i := range min(len(l.spec.Columns), len(cells)) {
		w := lay.widths[i]
		if w <= 0 {
			continue
		}
		text := l.shown(cells, i, lay, styles)
		whole := Escape(cells[i])
		if l.tag(i, cells[i]) != ElementPlain {
			whole = " " + whole + " "
		}
		if text != whole || x+lipgloss.Width(text) > room {
			cut = append(cut, cells[i])
		}
		x += w + len(columnGap)
	}
	return strings.Join(cut, "\n")
}

// columns draws the cells of one row into the shown columns from column from on, the first column in the
// style first. With listPart.signRight it leaves that column short by the room of the sign.
func (l *List) columns(cells []string, from int, first TextStyle, lay tableLayout, styles Styles) []string {
	var parts []string
	for i := from; i < len(l.spec.Columns); i++ {
		c := l.spec.Columns[i]
		w := lay.widths[i]
		if w <= 0 {
			continue
		}
		text := l.shown(cells, i, lay, styles)
		style := StyleText
		if i == 0 {
			style = first
			if l.part.signRight {
				w = max(w-signWidth, 0)
			}
		}
		switch {
		case c.Tone != nil:
			raw := ""
			if i < len(cells) {
				raw = cells[i]
			}
			style = c.Tone(raw)
		case c.Dimmed:
			style = StyleHint
		}
		if text != "" {
			pad := w - lipgloss.Width(text)
			tag := ElementPlain
			if i < len(cells) {
				tag = l.tag(i, cells[i])
			}
			if tag != ElementPlain {
				text = styles.tagStyle(tag).Render(text)
			} else {
				text = styles.Render(style, text)
			}
			if c.Right {
				text = strings.Repeat(" ", pad) + text
			} else {
				text += strings.Repeat(" ", pad)
			}
		} else {
			text = strings.Repeat(" ", w)
		}
		parts = append(parts, text)
	}
	return parts
}

func align(text string, width int, right bool) string {
	if right {
		return strings.Repeat(" ", max(width-lipgloss.Width(text), 0)) + text
	}
	return Pad(text, width)
}

// Hints are the keys of the list for FrameSpec.Footer and the key line of the modal: the buttons first, then enter,
// which reads "open" while an entry is marked that it opens, toggle on a list with tick boxes, the search key, back and the moves, then ListSpec.Extra. An action of a
// button stands once, as the button.
func (l *List) Hints() []Hint {
	if l.onBar() {
		return l.barHints()
	}
	k := l.spec.Keys
	var hints []Hint
	for _, b := range l.spec.Buttons {
		hints = append(hints, Hint{Action: b.Action, Label: b.Label})
	}
	own := []Hint{{Action: k.Enter, Label: TextKeyChoose}}
	if _, entry := l.Selected(); entry && !l.searching && l.part.from == "" {
		own[0].Label = TextKeyOpen
	}
	if l.spec.Ticks {
		own = append(own, Hint{Action: k.Toggle, Label: TextKeyToggle, WhileTyping: l.spec.TickWhileTyping})
	}
	if l.spec.Search == SearchByKey {
		own = append(own, Hint{Action: k.Search, Label: TextKeySearch})
	}
	own = append(own, Hint{Action: k.Back, Label: TextKeyBack})
	if l.bar != nil && !l.barHidden {
		own = append(own, Hint{Action: l.bar.nav.Next, Label: TextKeyFilter})
	}
	own = append(own,
		Hint{Action: k.Up, Label: TextKeyUp, Kind: HintNavigation}, Hint{Action: k.Down, Label: TextKeyDown, Kind: HintNavigation})
	for _, h := range own {
		if !slices.ContainsFunc(l.spec.Buttons, func(b FormButton) bool { return b.Action == h.Action }) {
			hints = append(hints, h)
		}
	}
	return append(hints, l.spec.Extra...)
}

// buttonRows draws the buttons in rows of at most width cells, with a target per button, counted from the top
// left of the rows.
func (l *List) buttonRows(width int, styles Styles) ([]string, []Target) {
	var cells []buttonCell
	for j, b := range l.spec.Buttons {
		cells = append(cells, buttonCell{styles.Button(ButtonNormal, l.text.Lookup(b.Label), false),
			Target{Zone: ZoneRows, Action: b.Action, Item: listButtonRef + strconv.Itoa(j), tipFor: b.Action}})
	}
	return flowButtons(cells, width)
}

// wanted is the height the list asks for in the modal: the search line, the note, the titles with their rule
// and every row without a filter, so the frame keeps its size while a filter is typed.
func (l *List) wanted(inner int, styles Styles) int {
	rows := len(l.items)
	if l.grouped {
		rows += len(l.byGroup)
		for k, g := range l.groups {
			if _, has := l.byGroup[k]; !has && g.Keep {
				rows++
			}
		}
	}
	if l.spec.AllRow {
		rows++
	}
	for _, t := range l.tickRows {
		if t.total > 0 {
			rows++
		}
	}
	return l.searchRows() + l.barHeight() + len(l.fixedNote(inner, styles)) + 2 + max(rows, 2, l.barRows())
}

// need is the inner width of the modal that shows every row whole: the mark, the room before the first
// column and the table at its natural width, and the group heads, the row of all and the tick rows, which
// the table does not measure. It comes from every entry, not from the rows shown, so the modal keeps its width
// while a filter is typed, the list scrolls or a group folds. The row of all counts its widest number.
func (l *List) need(styles Styles) int {
	n := 2 + l.lead(styles) + tableWidth(l.layout(1<<20, styles).widths)
	allAt := 0
	if l.grouped {
		allAt = len(allIndent)
		for k, g := range l.groups {
			if _, has := l.byGroup[k]; has || g.Keep {
				n = max(n, 2+lipgloss.Width(l.groupRow(k, styles)))
			}
		}
		for k := range l.byGroup {
			n = max(n, 2+lipgloss.Width(l.groupRow(k, styles)))
		}
	}
	if l.spec.AllRow {
		n = max(n, 2+allAt+3+1+lipgloss.Width(Escape(l.text.Lookup(TextListAll)))+len(fmt.Sprintf(" (%d)", len(l.items))))
	}
	for _, t := range l.tickRows {
		if t.total > 0 {
			n = max(n, 2+allAt+3+1+lipgloss.Width(l.tickRow(t.row.Key, styles)))
		}
	}
	return n
}

// Overlay draws the list with styles over screen, the drawn screen of width by height cells, in the way of
// Dialog.Overlay: the screen dimmed and without its colours, and in its frame under ListSpec.Title the search
// line, the list, the buttons and the key line of Hints that no button stands for, centred in room, the part
// of the screen it may cover. The frame is as wide as the entries need, at least as wide as a dialog and at
// most the room less its margin, and it keeps that width while the list changes. The list scrolls in the
// height that is left and keeps the marked row in view.
// The targets are the modal's alone, so the screen behind it takes no click. ok is false where room is too
// small for the search line, the note, the titles, one row, the buttons and the key line; the application
// then draws View in the workspace and Hints in the action bar.
func (l *List) Overlay(styles Styles, screen string, width, height int, room Rect) (view string, targets []Target, ok bool) {
	inner := min(max(l.need(styles), dialogMaxInner), room.Width-8)
	if inner < dialogMinInner {
		return "", nil, false
	}
	var rows []string
	var bt []Target
	if len(l.spec.Buttons) > 0 {
		rows, bt = l.buttonRows(inner, styles)
	}
	// The gap above the buttons, the gap above the key line and the key line, or the gap and the key line.
	fixed := 2
	if len(rows) > 0 {
		fixed += len(rows) + 1
	}
	avail := room.Height - 2 - fixed
	noteH := len(l.fixedNote(inner, styles)) + l.barHeight()
	listH := min(l.wanted(inner, styles), avail)
	if listH < 3+l.searchRows()+noteH {
		return "", nil, false
	}
	body, ts := l.view(styles, inner, listH, true)
	lines := strings.Split(body, "\n")
	if len(rows) > 0 {
		lines = append(lines, "")
		ts = append(ts, OffsetTargets(bt, 0, len(lines))...)
		lines = append(lines, rows...)
	}
	var hints []Hint
	for _, h := range l.Hints() {
		if !slices.ContainsFunc(l.spec.Buttons, func(b FormButton) bool { return b.Action == h.Action }) {
			hints = append(hints, h)
		}
	}
	keyLine, kt := styles.keyLines(l.keys.Hints(hints, l.Input(), l.text), inner, true)
	ts = append(ts, OffsetTargets(kt, 0, len(lines))...)
	lines = append(lines, keyLine...)
	for i, line := range lines {
		lines[i] = Pad(Clip(line, inner), inner)
	}
	styles.drawBars(lines, ts)
	title := ""
	if l.spec.Title != "" {
		title = l.text.Lookup(l.spec.Title)
	}
	box, closing := styles.windowPanel(PanelSpec{Title: title, Lines: lines, Width: inner + 4, Height: len(lines) + 2, Focused: true, flush: true}, l.spec.Keys.Back)
	ts = append(ts, OffsetTargets(closing, -2, -1)...)
	top := room.Y + (room.Height-len(box))/2
	left := room.X + (room.Width-inner-4)/2
	ts = withOutside(l.spec.CloseOutside, l, OffsetTargets(ts, left+2, top+1), width, height, Rect{X: left, Y: top, Width: inner + 4, Height: len(box)})
	return overlay(screen, box, width, height, top, left, styles), ts, true
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
