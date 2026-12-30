package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// FileHidden says whether a file browser tells hidden entries apart, those whose name starts with "." and those
// marked with FileEntry.Hidden.
type FileHidden uint8

const (
	// FileHiddenAsGiven shows every entry the application gives and offers no switch.
	FileHiddenAsGiven FileHidden = iota
	// FileHiddenOff starts without the hidden entries, FileHiddenShown with them; the user can switch.
	FileHiddenOff
	FileHiddenShown
)

// FileColumns are the columns a file browser shows beside the name. Where the width runs short they are left
// out from the last to the first, so the group goes first, then owner, rights, date and size; the name always
// stays.
type FileColumns struct {
	Size, Modified, Rights, Owner, Group bool
}

// hidden says for each column of the table whether it is off; the first one is the name.
func (c FileColumns) hidden() []bool {
	return []bool{false, !c.Size, !c.Modified, !c.Rights, !c.Owner, !c.Group}
}

// Columns are the columns switched on, whether or not the width has room for them, so an application can keep
// them for the next start.
func (b *FileBrowser) Columns() FileColumns { return b.columns }

// ShowsHidden reports whether hidden entries show, so an application can keep the switch for the next start.
func (b *FileBrowser) ShowsHidden() bool { return b.showHidden }

// hides reports whether the hidden switch keeps back an entry, named by the parts below the shown folder.
func (b *FileBrowser) hides(marked bool, names ...string) bool {
	return !b.showHidden && (marked || slices.ContainsFunc(names, func(n string) bool { return strings.HasPrefix(n, ".") }))
}

// fileOptionKey is a key of an option: required where the option is on, with its label for FrameSpec.Footer.
type fileOptionKey struct {
	namedKey
	label TextID
}

// optionKeys are the keys of the options in the order of their bar.
func (s FileBrowserSpec) optionKeys() []fileOptionKey {
	k := s.Keys
	sorts, hidden, columns := s.Sort.By != FileSortNone, s.Hidden != FileHiddenAsGiven, s.Columns != nil
	return []fileOptionKey{
		{namedKey{"toggle", k.Toggle, s.Select || columns}, ""}, // the list names it
		{namedKey{"range", k.Range, s.Select}, TextFileRange},
		{namedKey{"unselect", k.Unselect, s.Select}, TextFileUnselect},
		{namedKey{"sort", k.Sort, sorts}, TextFileSort},
		{namedKey{"reverse", k.Reverse, sorts}, TextFileReverse},
		{namedKey{"folders first", k.DirsFirst, sorts}, TextFileDirsFirst},
		{namedKey{"hidden", k.Hidden, hidden}, TextFileHidden},
		{namedKey{"columns", k.Columns, columns}, TextFileColumns},
	}
}

// optionKey runs the key of an option that is on.
func (b *FileBrowser) optionKey(id ActionID) bool {
	i := slices.IndexFunc(b.spec.optionKeys(), func(o fileOptionKey) bool { return o.required && o.id == id })
	if i < 0 {
		return false
	}
	k := b.spec.Keys
	switch id {
	case k.Toggle:
		if !b.spec.Select {
			return false
		}
		if !b.missed() {
			b.toggleMarked()
		}
	case k.Range:
		if !b.missed() {
			b.startRange()
		}
	case k.Unselect:
		b.ClearSelection()
	case k.Sort:
		b.sortBy(FileSort{By: b.sort.By%FileSortType + 1, DirsFirst: b.sort.DirsFirst})
	case k.Reverse:
		b.sortByColumn(b.sort.By)
	case k.DirsFirst:
		s := b.sort
		s.DirsFirst = !s.DirsFirst
		b.sortBy(s)
	case k.Hidden:
		b.showHidden = !b.showHidden
		b.refresh()
	case k.Columns:
		b.choosing, b.list.searching, b.list.part.from = true, false, ""
	}
	return true
}

// FileOptionsPlace says where a file browser draws the bar with the controls of its options.
type FileOptionsPlace uint8

const (
	// FileOptionsBelow draws the bar under the entries.
	FileOptionsBelow FileOptionsPlace = iota
	// FileOptionsAbove draws the bar between the path line and the entries.
	FileOptionsAbove
	// FileOptionsNone draws no bar, so the application can draw one from FileBrowser.Options. The keys of the
	// options work all the same.
	FileOptionsNone
)

// SetOptionsPlace moves the bar of the options, as FileBrowserSpec.OptionsPlace does at the start. An unknown
// place changes nothing.
func (b *FileBrowser) SetOptionsPlace(p FileOptionsPlace) error {
	if p > FileOptionsNone {
		return fmt.Errorf("file browser: unknown place %d for the options", p)
	}
	b.spec.OptionsPlace = p
	return nil
}

// FileOption is one part of the bar of the options: a control where Action is set, else a text that informs.
type FileOption struct {
	// Action is what ActOption takes for this control: the key of the option, or FileBrowserKeys.Back for the
	// control that drops a range.
	Action ActionID
	// Text is the text in the language of the browser, escaped for drawing, without a box or an arrow.
	Text string
	// Switch marks a control with two states, of which On is the one in force.
	Switch, On bool

	styled bool
	style  TextStyle
}

// Options are the parts of the bar of the options as the browser draws it now, wherever it stands and also with
// FileOptionsNone: the number of selected entries, a control for every option that is on, while a range is chosen
// the way to drop it and the text that says how to end it, and while the columns are chosen the control that ends
// that. The direction of the order is in Sort.
func (b *FileBrowser) Options() []FileOption {
	switch {
	case b.choosing:
		return []FileOption{b.doneOption()}
	case b.ranging():
		return b.rangeOptions(func(name string) string { return name })
	}
	return b.options()
}

// ActOption does what a click on the control of the bar with this action does, for a bar the application draws:
// the action of the key, except that while a range is chosen every control drops the range.
func (b *FileBrowser) ActOption(id ActionID) (FileResult, bool) {
	if b.ranging() {
		b.list.part.from = "" // also while a filter is typed, where the back key belongs to the filter
		return FileResult{}, true
	}
	return b.Act(id)
}

// options are the parts of the bar outside a range and the choice of columns.
func (b *FileBrowser) options() []FileOption {
	k := b.spec.Keys
	label := func(id TextID, args ...any) string { return Escape(b.text.Lookup(id, args...)) }
	var out []FileOption
	if b.spec.Select {
		style := StyleHint
		if b.selected.count > 0 {
			style = StyleActive
		}
		out = append(out, FileOption{Text: label(TextFileSelected, b.selected.count), styled: true, style: style},
			FileOption{Action: k.Range, Text: label(TextFileRange)},
			FileOption{Action: k.Unselect, Text: label(TextFileUnselect)})
	}
	if b.sort.By != FileSortNone && !b.hits {
		by := []TextID{TextFileByName, TextFileBySize, TextFileByModified, TextFileByType}[b.sort.By-FileSortName]
		way := TextFileAscending
		if b.sort.Descending {
			way = TextFileDescending
		}
		out = append(out, FileOption{Action: k.Sort, Text: label(TextFileSortedBy, b.text.Lookup(by))},
			FileOption{Action: k.Reverse, Text: label(way)},
			FileOption{Action: k.DirsFirst, Text: label(TextFileDirsFirst), Switch: true, On: b.sort.DirsFirst})
	}
	if b.spec.Hidden != FileHiddenAsGiven {
		out = append(out, FileOption{Action: k.Hidden, Text: label(TextFileHidden), Switch: true, On: b.showHidden})
	}
	if b.chooser != nil {
		out = append(out, FileOption{Action: k.Columns, Text: label(TextFileColumns)})
	}
	return out
}

// rangeOptions are the parts while a range is chosen, with the name of its start as cut leaves it.
func (b *FileBrowser) rangeOptions(cut func(string) string) []FileOption {
	k := b.spec.Keys
	_, name, _ := b.place(b.list.part.from)
	return []FileOption{
		{Action: k.Back, Text: Escape(b.text.Lookup(TextFileRangeCancel)), styled: true, style: StyleActive},
		{Text: Escape(b.text.Lookup(TextFileRangeFrom, cut(Escape(name)), b.keys.Label(k.Range))), styled: true, style: StyleWarn},
	}
}

func (b *FileBrowser) doneOption() FileOption {
	return FileOption{Action: b.spec.Keys.Columns, Text: Escape(b.text.Lookup(TextFileDone))}
}

// fileRowsFloor is the height the table keeps before the bar of the options gives way: the titles, the rule and
// three rows.
const fileRowsFloor = 5

// fileChip is one part of the bar as drawn, a control where it has an action.
type fileChip struct {
	text   string
	action ActionID
}

// chips draws the parts of the bar with their boxes, arrow and styles.
func (b *FileBrowser) chips(styles Styles, options []FileOption) []fileChip {
	out := make([]fileChip, len(options))
	for i, o := range options {
		text := o.Text
		switch {
		case o.Switch:
			text = styles.TickBox(o.On) + " " + text
		case o.Action != "" && o.Action == b.spec.Keys.Reverse:
			text = styles.Glyph(b.sort.glyph()) + " " + text
		}
		if o.styled {
			text = styles.Render(o.style, text)
		}
		out[i] = fileChip{text, o.Action}
	}
	return out
}

// statusLine is the bar of the options in at most rows lines. While a range is chosen it says how to end it, in as
// many lines as before, so no row moves away under the pointer.
func (b *FileBrowser) statusLine(styles Styles, width, rows int) ([]string, []Target) {
	lines, targets := styles.chipLines(b.chips(styles, b.options()), width, rows)
	if !b.ranging() || len(lines) == 0 {
		return lines, targets
	}
	cut := func(name string) string { return styles.Truncate(name, 24) }
	say, targets := styles.chipLines(b.chips(styles, b.rangeOptions(cut)), width, len(lines))
	return append(say, make([]string, len(lines)-len(say))...), targets
}

// chipLines draws chips into at most rows lines of width cells, with a target for each that has an action. A
// chip that does not fit into a line starts the next one.
func (s Styles) chipLines(chips []fileChip, width, rows int) ([]string, []Target) {
	sep := s.Glyph(GlyphKeySeparator)
	var lines []string
	var targets []Target
	line, x := "", 0
	for _, c := range chips {
		w := lipgloss.Width(c.text)
		if x > 0 && x+lipgloss.Width(sep)+w > width {
			lines, line, x = append(lines, line), "", 0
		}
		if x == 0 {
			line, x = "  ", 2
		} else {
			line += s.Render(StyleHint, sep)
			x += lipgloss.Width(sep)
		}
		if c.action != "" {
			targets = append(targets, Target{Rect: Rect{X: x, Y: len(lines), Width: w, Height: 1}, Zone: ZoneRows, Action: c.action, Item: fileCtlRef, tipFor: c.action})
		}
		line += c.text
		x += w
	}
	if x > 0 {
		lines = append(lines, line)
	}
	rows = min(max(rows, 0), len(lines))
	return lines[:rows], slices.DeleteFunc(targets, func(t Target) bool { return t.Rect.Y >= rows })
}

// headLine is the path line. Its end says that the answer is due while entries show: with the number of entries
// that came, or without one as long as a folder read again brought none.
func (b *FileBrowser) headLine(styles Styles, width int) (string, []Target) {
	came := len(b.entries)
	if b.next != nil {
		came = len(b.next.entries)
	}
	if !b.loading || came == 0 && b.next == nil {
		return b.pathLine(styles, width)
	}
	note := b.text.Lookup(TextFileLoading)
	if came > 0 {
		note = b.text.Lookup(TextFileLoadingMore, came)
	}
	note = "  " + Escape(note)
	room := width - lipgloss.Width(note)
	if room < width/2 {
		return b.pathLine(styles, width)
	}
	path, targets := b.pathLine(styles, room)
	return path + styles.Render(StyleHint, note), targets
}

// The entries of the choice of columns, in the order of the table.
var fileColumnIDs = []struct {
	id    ItemID
	title TextID
}{{"size", TextFileColSize}, {"modified", TextFileColModified}, {"rights", TextFileColRights},
	{"owner", TextFileColOwner}, {"group", TextFileColGroup}}

// newColumnChooser is the list of the columns with a box for each, those of shown ticked.
func newColumnChooser(nav ListKeys, shown FileColumns, keys *Keymap, text Translator) (*List, error) {
	l, err := NewList(ListSpec{Columns: []Column{{Title: TextFileColumns}}, Keys: nav, Search: SearchNone,
		Empty: TextFileEmpty, Ticks: true, ClickOpens: true}, keys, text)
	if err != nil {
		return nil, err
	}
	var items []ListItem
	for i, c := range fileColumnIDs {
		items = append(items, ListItem{ID: c.id, Cells: []string{text.Lookup(c.title)}})
		l.ticked[c.id] = !shown.hidden()[i+1]
	}
	return l, l.SetItems(items)
}

// chooseKey handles a key while the choice of columns is open.
func (b *FileBrowser) chooseKey(msg tea.KeyPressMsg) bool {
	for _, id := range []ActionID{b.spec.Keys.Columns, b.spec.Keys.Back} {
		if b.keys.Is(msg, id, InputNavigation) {
			return b.chooseAct(id)
		}
	}
	return b.chosen(b.chooser.Update(msg))
}

func (b *FileBrowser) chooseAct(id ActionID) bool {
	if id == b.spec.Keys.Columns || id == b.spec.Keys.Back {
		b.choosing = false
		return true
	}
	return b.chosen(b.chooser.Act(id))
}

func (b *FileBrowser) chooseClick(r MouseResult) bool { return b.chosen(b.chooser.Click(r)) }

// chosen takes what the list of columns answered: enter on a row, or a click on it, switches it like its box.
func (b *FileBrowser) chosen(open ItemID, handled bool) bool {
	if open != "" {
		b.chooser.toggleRow()
	}
	on := func(id ItemID) bool { return b.chooser.ticked[id] }
	c := FileColumns{Size: on("size"), Modified: on("modified"), Rights: on("rights"), Owner: on("owner"), Group: on("group")}
	if c != b.columns {
		b.columns, b.list.part.hidden = c, c.hidden()
		b.rowCells = nil
		for _, br := range b.branches {
			br.rowCells = nil
		}
		b.refresh()
	}
	return handled
}

// chooserView draws the choice of columns under the path line in place of the entries, with the control that ends
// it where the bar of the options stands.
func (b *FileBrowser) chooserView(path string, targets []Target, styles Styles, width, height int) (string, []Target) {
	var done []string
	var dts []Target
	if b.spec.OptionsPlace != FileOptionsNone {
		done, dts = styles.chipLines(b.chips(styles, []FileOption{b.doneOption()}), width, height-1-fileRowsFloor)
	}
	body, ts := b.chooser.View(styles, width, max(height-1-len(done), 1))
	lines := []string{path}
	if b.spec.OptionsPlace == FileOptionsAbove {
		targets = append(targets, OffsetTargets(dts, 0, len(lines))...)
		lines = append(lines, done...)
	}
	targets = append(targets, OffsetTargets(ts, 0, len(lines))...)
	lines = append(lines, strings.Split(body, "\n")...)
	if b.spec.OptionsPlace == FileOptionsBelow {
		targets = append(targets, OffsetTargets(dts, 0, len(lines))...)
		lines = append(lines, done...)
	}
	return finishPage(lines, targets, width, height)
}
