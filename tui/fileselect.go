package tui

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// fileSelection holds the selected entries of a file browser by the folder they lie in, each as the names of
// its parts below the root.
type fileSelection struct {
	// folders is keyed by folderKey, which only finds a folder; its path is selectedFolder.dir.
	folders map[string]*selectedFolder
	count   int
}

type selectedFolder struct {
	dir   []string
	names map[string]bool
}

// folderKey is unambiguous because no name holds a NUL.
func folderKey(dir []string) string { return strings.Join(dir, "\x00") }

func (s *fileSelection) has(dir []string, name string) bool {
	f := s.folders[folderKey(dir)]
	return f != nil && f.names[name]
}

func (s *fileSelection) set(dir []string, name string, on bool) {
	key := folderKey(dir)
	f := s.folders[key]
	if f == nil && on {
		if s.folders == nil {
			s.folders = map[string]*selectedFolder{}
		}
		f = &selectedFolder{dir: slices.Clone(dir), names: map[string]bool{}}
		s.folders[key] = f
	}
	if f == nil || f.names[name] == on {
		return
	}
	if on {
		f.names[name] = true
		s.count++
		return
	}
	delete(f.names, name)
	s.count--
	if len(f.names) == 0 {
		delete(s.folders, key)
	}
}

// paths are the selected entries in the order of their parts.
func (s *fileSelection) paths() [][]string {
	out := make([][]string, 0, s.count)
	for _, f := range s.folders {
		for name := range f.names {
			out = append(out, append(slices.Clone(f.dir), name))
		}
	}
	slices.SortFunc(out, slices.Compare)
	return out
}

// Selection is the selected entries with FileBrowserSpec.Select, of every folder the user selected in, each as
// the names of its parts below the root, as FileLoad.Dir and FileMatch.Path name a place. They are ordered by
// their parts, whatever the list is sorted by, and the slices are copies. The selection holds what the user
// selected, not what exists now: when a folder was read to its end, the entries no longer listed there, and
// what was selected below them, leave it, but a folder not shown again, one that could not be read and an entry
// the hidden switch or a filter hides keep theirs. It may hold a folder and entries below it. The application
// checks every path before it acts on it.
func (b *FileBrowser) Selection() [][]string { return b.selected.paths() }

// SelectionCount is the number of entries Selection returns.
func (b *FileBrowser) SelectionCount() int { return b.selected.count }

// ClearSelection unselects every entry in every folder; the marked entry stays marked.
func (b *FileBrowser) ClearSelection() { b.selected = fileSelection{} }

// dropGone unselects what the folder dir, just read to its end with the entries byID, no longer lists, and
// everything below that.
func (b *FileBrowser) dropGone(dir []string, byID map[ItemID]int) {
	listed := func(name string) bool { _, ok := byID[entryID(name)]; return ok }
	for _, f := range b.selected.folders {
		if len(f.dir) < len(dir) || !slices.Equal(f.dir[:len(dir)], dir) {
			continue
		}
		below := len(f.dir) > len(dir)
		if below && listed(f.dir[len(dir)]) {
			continue
		}
		for name := range f.names {
			if below || !listed(name) {
				b.selected.set(f.dir, name, false)
			}
		}
	}
}

// place is the folder and the name of the row id, an entry of the shown folder or a match.
func (b *FileBrowser) place(id ItemID) (dir []string, name string, ok bool) {
	if b.hits {
		m, ok := b.matches[id]
		if !ok {
			return nil, "", false
		}
		last := len(m.Path) - 1
		return m.Path[:last], m.Path[last], true
	}
	if b.spec.Tree != nil {
		r, ok := b.rows[id]
		return r.dir, r.entry.Name, ok
	}
	i, ok := b.byID[id]
	if !ok {
		return nil, "", false
	}
	return b.dir, b.entries[i].Name, true
}

func (b *FileBrowser) isSelected(id ItemID) bool {
	dir, name, ok := b.place(id)
	return ok && b.selected.has(dir, name)
}

func (b *FileBrowser) ranging() bool { return b.list.part.from != "" }

// toggleMarked selects or unselects the marked entry.
func (b *FileBrowser) toggleMarked() {
	if id, ok := b.list.Selected(); ok {
		if dir, name, ok := b.place(id); ok {
			b.selected.set(dir, name, !b.selected.has(dir, name))
		}
	}
}

// startRange makes the marked entry the start of a range.
func (b *FileBrowser) startRange() {
	if id, ok := b.list.Selected(); ok {
		if _, _, entry := b.place(id); entry {
			b.list.part.from, b.list.searching = id, false
		}
	}
}

// endRange selects the rows from the start of the range to the marked one, or unselects them where all are
// selected, so the same range twice undoes itself. A start that shows no more ends the range without effect.
func (b *FileBrowser) endRange() {
	l := b.list
	from := l.rowOf(l.part.from)
	l.part.from = ""
	if from < 0 {
		return
	}
	rows := l.rows[min(from, l.cursor) : max(from, l.cursor)+1]
	on := slices.ContainsFunc(rows, func(r listRow) bool {
		_, _, entry := b.place(l.items[r.item].ID)
		return entry && !l.onlyAbove(r.item) && !b.isSelected(l.items[r.item].ID)
	})
	for _, r := range rows {
		if dir, name, ok := b.place(l.items[r.item].ID); ok && !l.onlyAbove(r.item) {
			b.selected.set(dir, name, on)
		}
	}
}

// rangeKey reads the keys while a range is chosen: enter, toggle and range end it at the marked entry and open
// nothing, back drops it. While a filter is typed enter and back belong to the filter, except that enter would
// open a match.
func (b *FileBrowser) rangeKey(id ActionID) bool {
	k := b.spec.Keys
	typing := b.list.Input() == InputText
	switch {
	case !b.ranging():
		return false
	case id == k.Range, id == k.Toggle, id == k.Enter && (!typing || b.hits):
		if !b.missed() {
			b.endRange()
		}
	case id == k.Back && !typing:
		b.list.part.from = ""
	default:
		return false
	}
	return true
}

// boxClick reads a click on the box of a row, and on the row itself while a range is chosen.
func (b *FileBrowser) boxClick(item string) bool {
	id, box := strings.CutPrefix(item, tickRef)
	if !b.spec.Select || id == "" || !box && !b.ranging() || !b.list.reselect(listMark{id: ItemID(id), ok: true}) {
		return false
	}
	b.list.searching, b.vanished = false, nil
	b.list.follow()
	if b.ranging() {
		b.endRange()
	} else {
		b.toggleMarked()
	}
	return true
}

// mark is the mark the application gave the entry or match id.
func (b *FileBrowser) mark(id ItemID) FileMark {
	switch {
	case b.hits:
		return b.matches[id].Mark
	case b.spec.Tree != nil:
		return b.rows[id].entry.Mark
	}
	if i, ok := b.byID[id]; ok {
		return b.entries[i].Mark
	}
	return FileMark{}
}

// nameStyle is the style of the name of the entry id with FileBrowserSpec.MarkNames.
func (b *FileBrowser) nameStyle(id ItemID) TextStyle {
	if m := b.mark(id); m.Sign == "" {
		return m.Style
	}
	_, style := b.sign(id)
	return style
}

// sign is the mark of the entry id as it is drawn: exactly one cell.
func (b *FileBrowser) sign(id ItemID) (string, TextStyle) {
	m := b.mark(id)
	if m.Sign == "" {
		return " ", StyleText
	}
	// Escape also catches a byte that is no UTF-8, which CheckIcon reads as the replacement character.
	if CheckIcon(m.Sign) != nil || Escape(m.Sign) != m.Sign || ansi.StringWidth(m.Sign) != 1 {
		return "?", StyleWarn
	}
	return m.Sign, m.Style
}
