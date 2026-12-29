package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// FileTree shows the folders of a file browser as a tree: each folder folds open in place and is asked for with
// a FileLoad the first time it opens. A typed filter searches the entries read so far, those of closed folders
// too, keeps the folders above a match and asks for nothing.
type FileTree struct {
	// Icon picks the icon of an entry, open for a folder that is open; "" shows none. Nil takes "folder-open",
	// "folder" and by the type of a file "file-text", "file-spreadsheet", "file-settings", "photo", "video",
	// "headset", "archive" or "file", only "file" with FileBrowserSpec.PlainIcons. They show where Styles.WithIcons
	// holds icons of these names, and a file whose own one does not show takes "file". An open folder whose icon
	// shows nothing keeps that of the closed one.
	Icon func(e FileEntry, open bool) IconName
}

// FileReload asks again for the open folders of a tree whose shown folder is read again.
type FileReload struct {
	Loads []FileLoad
}

// fileBranch is a folder below the shown one that was opened in the tree.
type fileBranch struct {
	fileListing
	dir           []string
	open, loading bool
	listed        bool
	token         uint64
	// next collects the answer to a folder read again, as that of FileBrowser does.
	next   *fileListing
	failed string
}

// fileRow is the entry a row of the tree shows: the folder it lies in and the row of that folder, empty for
// an entry of the shown one.
type fileRow struct {
	dir    []string
	entry  FileEntry
	parent ItemID
	depth  int
	open   bool
}

// fileNote is a row that says the state of an open folder.
type fileNote struct {
	folder ItemID
	depth  int
	text   string
	failed bool
}

// The IDs of the rows that are no entry; the ID of an entry is a path of quoted names and starts with a quote.
const (
	fileUpID     ItemID = "up"
	fileNoteMark        = "!"
)

const fileUpName = ".."

func (b *FileBrowser) isOpen(dir []string) bool {
	br := b.branches[folderKey(dir)]
	return br != nil && br.open
}

func (b *FileBrowser) icon(e FileEntry, open bool) IconName {
	switch {
	case b.spec.Tree != nil && b.spec.Tree.Icon != nil:
		return b.spec.Tree.Icon(e, open)
	case !e.isFolder() && b.spec.PlainIcons:
		return "file"
	case !e.isFolder():
		return fileType(e.Name).icon
	case open:
		return "folder-open"
	}
	return "folder"
}

// showTree hands the list the rows of the tree anew. answer says that an answer changed them: a mark it moves
// is one the user did not choose, see Vanished.
func (b *FileBrowser) showTree(answer bool) {
	if b.hits {
		return
	}
	prev, had := b.list.Selected()
	was, entry := b.rows[prev]
	_, note := b.notes[prev]
	at := b.list.cursor
	b.filtering = b.list.queryKey() != ""
	room := len(b.list.items) + 1
	b.rows, b.notes = make(map[ItemID]fileRow, room), map[ItemID]fileNote{}
	items := append(make([]ListItem, 0, room), ListItem{ID: fileUpID, Cells: b.nameCells(fileUpName)})
	levels := append(make([]int, 0, room), 0)
	b.walk(&items, &levels, &b.fileListing, slices.Clone(b.dir), "", 0)
	b.list.part.levels = levels
	b.list.replaceItems(items, nil)
	b.list.offset += b.list.cursor - at // the marked entry keeps its line of the screen
	// The state of the shown folder stands above the rows, which always hold the way up.
	text := ""
	if len(items) == 1 {
		text = b.emptyText()
	}
	b.list.SetNote(text, !b.loading && !b.listed)
	now, _ := b.list.Selected()
	switch {
	case b.vanished != nil:
		if b.lost != "" && b.list.reselect(listMark{id: b.lost, ok: true}) {
			b.vanished = nil
		}
	case answer && had && now != prev && entry:
		b.vanished, b.lost = &was.entry, prev
	case answer && had && now != prev && note:
		b.vanished, b.lost = &FileEntry{}, ""
	}
}

func (b *FileBrowser) nameCells(name string) []string {
	cells := make([]string, len(b.titles))
	cells[0] = name
	return cells
}

// walk appends the rows of the folder dir, listed in l, and of the folders below it that are open, or under a
// filter read, with their levels.
func (b *FileBrowser) walk(items *[]ListItem, levels *[]int, l *fileListing, dir []string, parent ItemID, depth int) {
	for _, e := range l.entries[len(l.rowCells):] {
		l.rowCells = append(l.rowCells, b.cells(e))
	}
	order := make([]int, 0, len(l.entries))
	var keys []fileSortKey
	for i, e := range l.entries {
		if b.sort.By != FileSortNone {
			keys = append(keys, b.sort.key(e))
		}
		if !b.hides(e.Hidden, e.Name) {
			order = append(order, i)
		}
	}
	if b.sort.By != FileSortNone {
		slices.SortFunc(order, func(i, j int) int { return b.sort.compare(&keys[i], &keys[j]) })
	}
	for _, i := range order {
		e, id := l.entries[i], l.ids[i]
		if parent != "" {
			id = parent + "/" + id
		}
		var br *fileBranch
		var child []string
		if e.isFolder() && len(b.branches) > 0 {
			child = append(slices.Clone(dir), e.Name)
			br = b.branches[folderKey(child)]
		}
		open := br != nil && br.open
		b.rows[id] = fileRow{dir: dir, entry: e, parent: parent, depth: depth, open: open}
		item := ListItem{ID: id, Cells: l.rowCells[i], IconName: b.icon(e, false)}
		if !b.spec.PlainIcons {
			item.IconColor = b.iconColor(e)
		}
		*items = append(*items, item)
		*levels = append(*levels, depth)
		if br == nil || !open && (!b.filtering || len(br.entries) == 0) {
			continue
		}
		before := len(*items)
		b.walk(items, levels, &br.fileListing, child, id, depth+1)
		note := fileNote{folder: id, depth: depth + 1}
		switch {
		case br.failed != "":
			note.text, note.failed = br.failed, true
		case br.loading && br.next == nil:
			note.text = b.text.Lookup(TextFileLoading)
		case len(*items) > before:
			continue
		case len(br.entries) > 0:
			note.text = b.text.Lookup(TextFileAllHidden, b.keys.Label(b.spec.Keys.Hidden))
		default:
			note.text = b.text.Lookup(TextFileEmpty)
		}
		noteID := fileNoteMark + id
		b.notes[noteID] = note
		*items = append(*items, ListItem{ID: noteID, Cells: b.nameCells("")})
		*levels = append(*levels, depth+1)
	}
}

// treeRow is what the list draws before and instead of the cells of a row.
func (b *FileBrowser) treeRow(id ItemID) listTreeRow {
	if b.hits {
		return listTreeRow{}
	}
	if r, ok := b.rows[id]; ok {
		t := listTreeRow{indent: 2*r.depth + 2}
		if r.entry.isFolder() {
			t.fold, t.open, t.openIcon = true, r.open, b.icon(r.entry, true)
		}
		return t
	}
	if n, ok := b.notes[id]; ok {
		return listTreeRow{indent: 2*n.depth + 2, plain: true, note: n.text, warn: n.failed}
	}
	return listTreeRow{indent: 2, plain: true}
}

// syncTreeFilter gives the tree the rows the filter searches: with one, also those of the closed folders
// that were read. Leaving it opens the folders above the marked entry, so the mark stays on it.
func (b *FileBrowser) syncTreeFilter() {
	filtering := b.list.queryKey() != ""
	if b.spec.Tree == nil || b.hits || filtering == b.filtering {
		return
	}
	if !filtering {
		id, _ := b.list.Selected()
		for r := b.rows[id]; r.parent != ""; r = b.rows[r.parent] {
			b.branches[folderKey(r.dir)].open = true
		}
	}
	b.list.asked = "" // the matches of the closed folders are new
	b.showTree(false)
}

// fold opens or closes the folder of the row id. A folder opened for the first time, or again after it could
// not be read, is asked for.
func (b *FileBrowser) fold(id ItemID, open bool) FileResult {
	r, ok := b.rows[id]
	if !ok || !r.entry.isFolder() {
		return FileResult{}
	}
	dir := append(slices.Clone(r.dir), r.entry.Name)
	key := folderKey(dir)
	br := b.branches[key]
	var res FileResult
	if open && (br == nil || br.failed != "") {
		b.token++
		br = &fileBranch{dir: dir, loading: true, token: b.token}
		if b.branches == nil {
			b.branches = map[string]*fileBranch{}
		}
		b.branches[key] = br
		res.Load = &FileLoad{Dir: slices.Clone(dir), Token: br.token}
	}
	if br != nil {
		br.open = open
	}
	b.showTree(false)
	return res
}

// openTree reports whether br shows: it and every folder between it and the shown one are open.
func (b *FileBrowser) openTree(br *fileBranch) bool {
	for n := len(b.dir) + 1; n <= len(br.dir); n++ {
		if !b.isOpen(br.dir[:n]) {
			return false
		}
	}
	return true
}

// reloadBranches asks again for the folders that show and forgets the others, which are asked for when they
// open the next time. The entries of before stay until the new ones are whole.
func (b *FileBrowser) reloadBranches() *FileReload {
	var open []*fileBranch
	for _, br := range b.branches {
		if b.openTree(br) {
			open = append(open, br)
		}
	}
	if len(open) == 0 {
		b.branches = nil
		b.showTree(true) // under a filter the rows held entries of closed folders
		return nil
	}
	slices.SortFunc(open, func(x, y *fileBranch) int { return slices.Compare(x.dir, y.dir) })
	b.branches = map[string]*fileBranch{}
	res := &FileReload{}
	for _, br := range open {
		b.token++
		br.loading, br.token, br.failed, br.next = true, b.token, "", nil
		if br.listed {
			br.next = &fileListing{}
		} else {
			br.fileListing = fileListing{}
		}
		b.branches[folderKey(br.dir)] = br
		res.Loads = append(res.Loads, FileLoad{Dir: slices.Clone(br.dir), Token: br.token})
	}
	b.showTree(true)
	return res
}

// pending is the folder of the tree that waits for the answer to load, nil for none.
func (b *FileBrowser) pending(load FileLoad) *fileBranch {
	br := b.branches[folderKey(load.Dir)]
	if br == nil || !br.loading || br.token != load.Token || !slices.Equal(br.dir, load.Dir) {
		return nil
	}
	return br
}

// addBranch is AddEntries for a folder of the tree.
func (b *FileBrowser) addBranch(br *fileBranch, entries []FileEntry) error {
	l := &br.fileListing
	if br.next != nil {
		l = br.next
	}
	if name, err := l.add(entries); err != nil {
		b.failBranch(br, b.text.Lookup(TextFileBadName, name))
		return err
	}
	if br.next == nil {
		b.showTree(true)
	}
	return nil
}

// endBranch is EndEntries for a folder of the tree.
func (b *FileBrowser) endBranch(br *fileBranch) {
	if br.next != nil {
		br.fileListing, br.next = *br.next, nil
	}
	br.loading, br.listed = false, true
	b.prune(br.dir, &br.fileListing)
	b.dropGone(br.dir, br.byID)
	b.showTree(true)
}

// failBranch drops what a folder of the tree showed and keeps the reason in its place.
func (b *FileBrowser) failBranch(br *fileBranch, reason string) {
	br.fileListing, br.next, br.loading, br.listed, br.failed = fileListing{}, nil, false, false, reason
	b.prune(br.dir, &br.fileListing)
	b.showTree(true)
}

// prune forgets the folders below dir that l, the entries of dir, no longer lists as folders.
func (b *FileBrowser) prune(dir []string, l *fileListing) {
	for key, br := range b.branches {
		if len(br.dir) <= len(dir) || !slices.Equal(br.dir[:len(dir)], dir) {
			continue
		}
		if i, ok := l.byID[entryID(br.dir[len(dir)])]; !ok || !l.entries[i].isFolder() {
			delete(b.branches, key)
		}
	}
}

// treeActivate is enter or a double click on a row of the tree.
func (b *FileBrowser) treeActivate(id ItemID) FileResult {
	if id == fileUpID {
		b.left = true
		return FileResult{Up: true}
	}
	if n, ok := b.notes[id]; ok {
		if !n.failed {
			return FileResult{}
		}
		return b.retry(n)
	}
	r, ok := b.rows[id]
	switch {
	case !ok:
		return FileResult{}
	case !r.entry.isFolder():
		return b.report(b.spec.Keys.Enter)
	case b.missed():
		return FileResult{}
	}
	return b.fold(id, !b.isOpen(append(slices.Clone(r.dir), r.entry.Name)))
}

func (b *FileBrowser) retry(n fileNote) FileResult {
	b.list.reselect(listMark{id: n.folder, ok: true})
	b.list.follow()
	b.vanished = nil
	return b.fold(n.folder, true)
}

// treeKey reads left and right in the tree: right opens a folder, left closes it or else goes to the folder
// above.
func (b *FileBrowser) treeKey(id ActionID) (FileResult, bool) {
	k := b.spec.Keys
	if b.spec.Tree == nil || b.hits || id != k.Left && id != k.Right {
		return FileResult{}, false
	}
	b.vanished = nil
	at, ok := b.list.Selected()
	if !ok || at == fileUpID {
		return FileResult{}, true
	}
	if n, ok := b.notes[at]; ok {
		if id == k.Left {
			b.list.reselect(listMark{id: n.folder, ok: true})
			b.list.follow()
		} else if n.failed {
			return b.retry(n), true
		}
		return FileResult{}, true
	}
	r := b.rows[at]
	dir := append(slices.Clone(r.dir), r.entry.Name)
	open := r.entry.isFolder() && b.isOpen(dir)
	switch {
	case id == k.Right:
		if !open || b.branches[folderKey(dir)].failed != "" {
			return b.fold(at, true), true
		}
	case open:
		return b.fold(at, false), true
	default:
		up := r.parent
		if up == "" {
			up = fileUpID
		}
		b.list.reselect(listMark{id: up, ok: true})
		b.list.follow()
	}
	return FileResult{}, true
}

func (b *FileBrowser) treeKeyPress(msg tea.KeyPressMsg, focus InputFocus) (FileResult, bool) {
	if focus == InputText {
		return FileResult{}, false
	}
	for _, id := range []ActionID{b.spec.Keys.Left, b.spec.Keys.Right} {
		if b.keys.Is(msg, id, focus) {
			return b.treeKey(id)
		}
	}
	return FileResult{}, false
}

// foldClick reads a click on the arrow of a folder.
func (b *FileBrowser) foldClick(item string) (FileResult, bool) {
	id, ok := strings.CutPrefix(item, foldRef)
	if !ok {
		return FileResult{}, false
	}
	r, ok := b.rows[ItemID(id)]
	if !ok || !b.list.reselect(listMark{id: ItemID(id), ok: true}) {
		return FileResult{}, true
	}
	b.list.searching, b.vanished = false, nil
	b.list.follow()
	return b.fold(ItemID(id), !b.isOpen(append(slices.Clone(r.dir), r.entry.Name))), true
}

// failedNote is the whole reason why the marked folder, or the folder of the marked row, could not be read,
// which the row itself may cut short.
func (b *FileBrowser) failedNote() string {
	if b.spec.Tree == nil || b.hits {
		return ""
	}
	id, ok := b.list.Selected()
	if !ok {
		return ""
	}
	if n, ok := b.notes[id]; ok && n.failed {
		return n.text
	}
	if n, ok := b.notes[fileNoteMark+id]; ok && n.failed {
		return n.text
	}
	return ""
}
