package tui

import (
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

// optionKeys are the keys of the options in the order of the status line.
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

// fileRowsFloor is the height the table keeps before the status line gives way: the titles, the rule and three
// rows.
const fileRowsFloor = 5

// fileChip is one part of the status line, a control where it has an action.
type fileChip struct {
	text   string
	action ActionID
}

// chips are the parts of the status line: the state of every option that is on, each the control that changes
// it.
func (b *FileBrowser) chips(styles Styles) []fileChip {
	k := b.spec.Keys
	label := func(id TextID, args ...any) string { return Escape(b.text.Lookup(id, args...)) }
	var out []fileChip
	if b.spec.Select {
		style := StyleHint
		if b.selected.count > 0 {
			style = StyleActive
		}
		out = append(out, fileChip{styles.Render(style, label(TextFileSelected, b.selected.count)), ""},
			fileChip{label(TextFileRange), k.Range}, fileChip{label(TextFileUnselect), k.Unselect})
	}
	if b.sort.By != FileSortNone && !b.hits {
		by := []TextID{TextFileByName, TextFileBySize, TextFileByModified, TextFileByType}[b.sort.By-FileSortName]
		way := TextFileAscending
		if b.sort.Descending {
			way = TextFileDescending
		}
		out = append(out, fileChip{label(TextFileSortedBy, b.text.Lookup(by)), k.Sort},
			fileChip{styles.Glyph(b.sort.glyph()) + " " + label(way), k.Reverse},
			fileChip{styles.TickBox(b.sort.DirsFirst) + " " + label(TextFileDirsFirst), k.DirsFirst})
	}
	if b.spec.Hidden != FileHiddenAsGiven {
		out = append(out, fileChip{styles.TickBox(b.showHidden) + " " + label(TextFileHidden), k.Hidden})
	}
	if b.chooser != nil {
		out = append(out, fileChip{label(TextFileColumns), k.Columns})
	}
	return out
}

// statusLine is the status line in at most rows lines. While a range is chosen it says how to end it, in as many
// lines as before, so no row moves away under the pointer.
func (b *FileBrowser) statusLine(styles Styles, width, rows int) ([]string, []Target) {
	lines, targets := styles.chipLines(b.chips(styles), width, rows)
	if !b.ranging() || len(lines) == 0 {
		return lines, targets
	}
	k := b.spec.Keys
	_, name, _ := b.place(b.list.part.from)
	name = styles.Truncate(Escape(name), 24)
	say, targets := styles.chipLines([]fileChip{{styles.Render(StyleActive, Escape(b.text.Lookup(TextFileRangeCancel))), k.Back},
		{styles.Render(StyleWarn, Escape(b.text.Lookup(TextFileRangeFrom, name, b.keys.Label(k.Range)))), ""}}, width, len(lines))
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

// chooserView draws the choice of columns under the path line in place of the entries.
func (b *FileBrowser) chooserView(path string, targets []Target, styles Styles, width, height int) (string, []Target) {
	done, dts := styles.chipLines([]fileChip{{Escape(b.text.Lookup(TextFileDone)), b.spec.Keys.Columns}}, width, height-1-fileRowsFloor)
	body, ts := b.chooser.View(styles, width, max(height-1-len(done), 1))
	lines := append([]string{path}, strings.Split(body, "\n")...)
	targets = append(targets, OffsetTargets(ts, 0, 1)...)
	targets = append(targets, OffsetTargets(dts, 0, len(lines))...)
	return finishPage(append(lines, done...), targets, width, height)
}
