package tui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// FileKind says what an entry of a folder is. The zero value is a plain file, which is never opened as a
// folder.
type FileKind uint8

const (
	FileRegular FileKind = iota
	FileDir
	// FileLink is a link; enter reports it like a file unless the application set FileEntry.OpenLink.
	FileLink
)

// FileEntry is one entry of a folder as the application read it. Every text in it is untrusted plain text:
// control characters are escaped when it is drawn.
type FileEntry struct {
	// Name is the name of the entry alone, one part of a path. SetEntries refuses a name that is empty, ".",
	// "..", or holds "/", "\" or NUL, so no entry can lead out of the folder it was listed in.
	Name string
	Kind FileKind
	// LinkTarget is where a link points, shown behind the name.
	LinkTarget string
	// Size is the size in bytes of a regular file; a negative size and any other kind show none.
	Size int64
	// Rights are the permissions as text, such as "rwxr-xr-x".
	Rights string
	Owner  string
	// Group is the owning group, shown only with FileColumns.Group.
	Group string
	// Modified is the time of the last change; the zero Time shows none.
	Modified time.Time
	// Unreadable marks an entry the application could not read, so it is told by a word, not by colour.
	Unreadable bool
	// Hidden marks an entry as hidden beside those whose name starts with ".", for FileBrowserSpec.Hidden.
	Hidden bool
	// OpenLink makes a FileLink a folder to open: enter asks for it with the name of the link as the last part
	// of FileLoad.Dir. The browser does not know where the link leads, so the application sets this only for a
	// link whose target it lets the user open, and checks the target against its root again when it answers the
	// load. Any other kind ignores it.
	OpenLink bool
	// Mark is the sign of the entry, drawn only with FileBrowserSpec.Marks; the zero value is none.
	Mark FileMark
}

// isFolder reports whether enter opens the entry as a folder.
func (e FileEntry) isFolder() bool { return e.Kind == FileDir || e.Kind == FileLink && e.OpenLink }

// FileMark is a sign the application gives an entry, such as a letter for the state in a version control
// system or for a missing right to write. Sign is one printable character of one cell and carries the meaning;
// anything else shows as "?" in StyleWarn, never as it is. Style only adds to the sign, and with
// FileBrowserSpec.MarkNames colours the name too. An empty Sign draws no sign, so Style then colours the name
// alone, such as StyleHint for an ignored entry.
type FileMark struct {
	Sign  string
	Style TextStyle
}

// FileBrowserKeys are the actions of the key table a file browser reads.
type FileBrowserKeys struct {
	Up, Down, PageUp, PageDown, First, Last ActionID
	// Left and Right must name actions too. With FileBrowserSpec.Tree they close and open folders; the list has
	// no groups to fold, so there they do nothing.
	Left, Right ActionID
	// Enter opens the marked folder; on a file or a link it reports the action Enter.
	Enter ActionID
	// Search starts typing a filter. A filter that starts with "*" and goes on asks for matches below the
	// shown folder instead, see FileSearch.
	Search ActionID
	// Back leaves the list of matches, then clears the filter, then goes up one folder; at the root, and with
	// FileBrowserSpec.Tree in every folder, it is left to the application.
	Back ActionID
	// Reload asks for the entries of the shown folder again; empty for none.
	Reload ActionID

	// Toggle selects or unselects the marked entry, and in the choice of columns switches the marked one. It is
	// needed with FileBrowserSpec.Select or Columns. Each key from here on is needed with its option and refused
	// without it.
	Toggle ActionID
	// Range starts a range at the marked entry and, pressed again at its other end, selects it; Unselect clears
	// the selection. Both belong to FileBrowserSpec.Select.
	Range, Unselect ActionID
	// Sort takes the next of the four values to sort by, Reverse turns the direction and DirsFirst switches
	// whether folders come first. They belong to FileBrowserSpec.Sort.
	Sort, Reverse, DirsFirst ActionID
	// Hidden shows or hides the hidden entries and belongs to FileBrowserSpec.Hidden.
	Hidden ActionID
	// Columns opens and closes the choice of columns and belongs to FileBrowserSpec.Columns.
	Columns ActionID
}

// FileBrowserSpec is what a file browser shows and the keys it reads. The application supplies the entries.
type FileBrowserSpec struct {
	Keys FileBrowserKeys
	// Actions are what the application offers on the marked entry or the folder, such as open, edit, new,
	// rename, copy and delete. Each is an action of the key table with a label, goes to the action bar of the
	// frame as BarActions gives it and acts by its key or a click on its button.
	Actions []FormButton
	// RootLabel is the plain text the path line shows for the root; empty takes TextFileRoot.
	RootLabel string
	// Select puts a box before every entry and lets the user select any number of them, across folders, see
	// FileBrowser.Selection.
	Select bool
	// Sort makes the browser order the entries, starting with this order. FileSortNone, the zero value, keeps
	// the order of the application and offers no sorting.
	Sort FileSort
	// Hidden makes the hidden entries a switch. The zero value shows every entry given and offers none.
	Hidden FileHidden
	// Columns are the columns shown at the start, each of which the user can then switch. nil shows size, date,
	// rights and owner and offers no choice.
	Columns *FileColumns
	// Marks keeps room for FileEntry.Mark and FileMatch.Mark beside every name, before it unless MarksRight.
	Marks bool
	// MarksRight puts the sign at the end of the name column, where a long name is cut before it. It needs Marks.
	MarksRight bool
	// MarkNames draws the name of a file or folder in the style of its mark. It needs Marks, so a sign always
	// stands beside its colour.
	MarkNames bool
	// Menu says that the entries of a folder have a context menu, see MenuEntry. The matches of a search have none,
	// since enter is all they take. The default has no menu.
	Menu bool
	// Tree shows the folders as a tree below a row ".." that asks for the folder above, see FileResult.Up. Nil,
	// the default, lists one folder at a time.
	Tree *FileTree
	// IconColor picks the element colour of the icon of an entry or a match; nil takes FileTypeColor, which the
	// application may call for the entries it does not colour itself.
	IconColor func(e FileEntry) ElementColor
	// PlainIcons turns the icons by file type off: the list and the matches show none, and the tree those of folders
	// and files in no element colour.
	PlainIcons bool
	// OptionsPlace is where the bar with the controls of the options stands, below the entries by default.
	OptionsPlace FileOptionsPlace
}

// FileLoad asks the application for the entries of one folder. Dir is the folder as the names of its parts
// below the root, empty for the root itself; the application joins them below its own root and checks the
// result against it, since the browser only guarantees that no part is ".", ".." or holds a separator.
// Token identifies the request: the answer must carry the FileLoad it answers.
type FileLoad struct {
	Dir   []string
	Token uint64
}

// FileAction reports that the action Action was triggered. Dir is the folder Entry lies in, the shown folder
// except for an entry of an open folder of a tree, and Entry the marked
// entry, valid where HasEntry is true; the application runs the action and checks the names against its root.
// Before it acts on Entry it asks FileBrowser.Vanished whether the user chose that entry.
type FileAction struct {
	Action   ActionID
	Dir      []string
	Entry    FileEntry
	HasEntry bool
}

// FileSearch asks the application for the entries below the folder Dir, at any depth, whose name holds Query.
// Dir is the shown folder as in FileLoad, Query the text behind the "*" of the filter with the white space
// around it cut off, never empty. Token identifies the request: the answer must carry the FileSearch it
// answers. A new FileSearch or a FileLoad of another folder makes the application's running search superfluous;
// Searching says when the browser no longer waits for one.
type FileSearch struct {
	Dir   []string
	Query string
	Token uint64
}

// FileMatch is one entry found by a search. Path is the entry as the names of its parts below the root, not
// below the searched folder, so a match is a place in the same tree as a FileLoad. Like a FileEntry name, each
// part must be a plain name, and the path must lead below the searched folder.
type FileMatch struct {
	Path []string
	Kind FileKind
	// Mark is the sign of the match, as FileEntry.Mark.
	Mark FileMark
	// Hidden marks a match as hidden beside those with a part below the searched folder that starts with ".",
	// for FileBrowserSpec.Hidden.
	Hidden bool
}

// FileSearchEnd says why a search ended.
type FileSearchEnd uint8

// The reasons a search ended; the zero value is a search that read everything below the folder. An unknown
// value shows the generic text.
const (
	FileSearchComplete FileSearchEnd = iota
	// FileSearchEntryLimit: the limit of entries to read was reached.
	FileSearchEntryLimit
	// FileSearchTimeLimit: the time limit ran out.
	FileSearchTimeLimit
	// FileSearchMatchLimit: the limit of matches was reached.
	FileSearchMatchLimit
	// FileSearchCanceled: the search was stopped before its end.
	FileSearchCanceled
)

// FileFound is the answer to a FileSearch: the matches and, unless the search ran to its end, the reason it
// stopped. Limit is the limit that was reached, in entries, seconds or matches by End, and shown in the text
// for it; zero or less shows the text without a number.
type FileFound struct {
	Matches []FileMatch
	End     FileSearchEnd
	Limit   int
}

// FileResult is what a key press or a click asks the application to do: Load, Search, or the Action to run.
type FileResult struct {
	Load   *FileLoad
	Search *FileSearch
	Action *FileAction
	// Up says that the user asked for the folder above the shown one with the row ".." of a tree, also at the
	// root. The browser does not move: the application calls Load with the folder to show, which starts anew.
	Up bool
	// More are the further folders to ask for, only with FileBrowserSpec.Tree.
	More *FileReload
}

// FileBrowser shows the folders and files below a root as a table with a clickable path line. The actions of
// the application stand in the action bar of the frame, see BarActions. It reads no file system: the
// application answers a FileLoad with SetEntries or SetError, or in parts with AddEntries and EndEntries, a
// FileSearch with SetMatches or SetSearchError, and runs the actions. The browser walks only within the root, as a list of name
// parts, never as a joined string. Update, Act and Click return the result.
type FileBrowser struct {
	spec FileBrowserSpec
	keys *Keymap
	text Translator
	list *List

	dir []string
	// token is the last one given to a FileLoad, shown that of the shown folder.
	token, shown uint64
	loading      bool

	// The tree: the opened folders below the shown one by folderKey, what the rows show, the row of a vanished
	// entry, and left once the folder above was asked for.
	branches map[string]*fileBranch
	rows     map[ItemID]fileRow
	notes    map[ItemID]fileNote
	lost     ItemID
	// filtering says that the rows of the tree were built under a filter.
	filtering bool
	left      bool
	// keep is the entry to mark once it is listed, as long as the mark stays on keepFrom, where it stood when
	// the first entries came.
	keep, keepFrom ItemID

	// The entries of the shown folder, also while the matches are shown; listed says that they are, all or the
	// first of them. The list holds only those the hidden switch lets through, and sortKeys what to sort each of
	// them by.
	fileListing
	listed   bool
	sortKeys []fileSortKey
	empty    string
	// next collects the answer that replaces the shown entries at its end, nil while parts are shown at once.
	next *fileListing
	// vanished is the entry the mark stood on until a reload no longer listed it, nil once the user moved on.
	vanished *FileEntry

	sort       FileSort
	showHidden bool
	columns    FileColumns
	titles     []string // the column titles without the sort mark
	selected   fileSelection
	// chooser is the list of the columns to switch, nil without FileBrowserSpec.Columns, and choosing says that
	// it is open in place of the entries.
	chooser  *List
	choosing bool

	// The search: hits is true from the request until the list of matches is left, waiting while the answer
	// is due, and seen is the filter text the browser last decided on.
	hits    bool
	waiting bool
	stoken  uint64
	// pasted is the request of the last paste until TakeSearch hands it out.
	pasted  *FileSearch
	seen    string
	matches map[ItemID]FileMatch
	found   []ItemID // the matches in the order they were given
	none    string
	note    string
}

// fileListing is the entries of one folder with their IDs and the place of each ID.
type fileListing struct {
	entries []FileEntry
	ids     []ItemID
	byID    map[ItemID]int
	// rowCells are the cells of the first entries, kept by a tree, which builds all its rows anew for every part.
	rowCells [][]string
}

// The target items of a file browser.
const (
	fileCrumbRef = "\x00p"
	fileHeadRef  = "\x00h" // followed by the FileSortBy of a column title
	fileCtlRef   = "\x00c" // a control of the options bar, which carries its action
)

// NewFileBrowser checks spec and returns a browser at the root with nothing loaded; Load asks for the first
// folder. It rejects a missing key or one that names no action of keys or that two keys share, and an action
// without label, whose key is no action of keys, is a key of the browser or is on another button. It also
// rejects an option without one of its keys, the key of an option that is off, a sort direction without a value
// to sort by and an unknown value of an option.
func NewFileBrowser(spec FileBrowserSpec, keys *Keymap, text Translator) (*FileBrowser, error) {
	if keys == nil || text == nil {
		return nil, errors.New("the file browser needs a key table and a translator")
	}
	k := spec.Keys
	named := []namedKey{{"up", k.Up, true}, {"down", k.Down, true}, {"page up", k.PageUp, true},
		{"page down", k.PageDown, true}, {"first", k.First, true}, {"last", k.Last, true}, {"left", k.Left, true},
		{"right", k.Right, true}, {"enter", k.Enter, true}, {"search", k.Search, true}, {"back", k.Back, true},
		{"reload", k.Reload, false}}
	var errs []error
	for _, o := range spec.optionKeys() {
		if o.id != "" && !o.required {
			errs = append(errs, fmt.Errorf("file browser: the %s key needs its option", o.name))
		}
		named = append(named, o.namedKey)
	}
	errs = append(errs, checkKeys("file browser", keys, named)...)
	if spec.Sort.By > FileSortType || spec.Sort.By == FileSortNone && spec.Sort != (FileSort{}) {
		errs = append(errs, fmt.Errorf("file browser: unknown order %+v", spec.Sort))
	}
	if !spec.Marks && (spec.MarksRight || spec.MarkNames) {
		errs = append(errs, errors.New("file browser: MarksRight and MarkNames need Marks"))
	}
	if spec.Hidden > FileHiddenShown {
		errs = append(errs, fmt.Errorf("file browser: unknown value %d for hidden entries", spec.Hidden))
	}
	if spec.OptionsPlace > FileOptionsNone {
		errs = append(errs, fmt.Errorf("file browser: unknown place %d for the options", spec.OptionsPlace))
	}
	for i, b := range spec.Actions {
		switch {
		case !keys.known(b.Action):
			errs = append(errs, fmt.Errorf("file browser: action %d: %q is no action of the key table", i, b.Action))
		case slices.ContainsFunc(named, func(n namedKey) bool { return n.id == b.Action }):
			errs = append(errs, fmt.Errorf("file browser: action %d: %q is a key of the browser", i, b.Action))
		case slices.ContainsFunc(spec.Actions[:i], func(o FormButton) bool { return o.Action == b.Action }):
			errs = append(errs, fmt.Errorf("file browser: action %d: %q is on another button", i, b.Action))
		}
		if b.Label == "" {
			errs = append(errs, fmt.Errorf("file browser: action %d has no label", i))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	listKeys := ListKeys{Up: k.Up, Down: k.Down, PageUp: k.PageUp, PageDown: k.PageDown, First: k.First, Last: k.Last,
		Left: k.Left, Right: k.Right, Enter: k.Enter, Search: k.Search, Back: k.Back, Toggle: k.Toggle}
	list, err := NewList(ListSpec{
		Columns: []Column{
			{Title: TextFileColName},
			{Title: TextFileColSize, Optional: true, Right: true},
			{Title: TextFileColModified, Optional: true},
			{Title: TextFileColRights, Optional: true, Dimmed: true},
			{Title: TextFileColOwner, Optional: true, Dimmed: true},
			{Title: TextFileColGroup, Optional: true, Dimmed: true},
		},
		Keys:  listKeys,
		Empty: TextFileEmpty,
		Ticks: spec.Select,
	}, keys, text)
	if err != nil {
		return nil, err
	}
	spec.Actions = slices.Clone(spec.Actions)
	b := &FileBrowser{spec: spec, keys: keys, text: text, list: list, titles: slices.Clone(list.titles),
		sort: spec.Sort, showHidden: spec.Hidden != FileHiddenOff, columns: FileColumns{Size: true, Modified: true, Rights: true, Owner: true}}
	if spec.Columns != nil {
		b.columns = *spec.Columns
		if b.chooser, err = newColumnChooser(listKeys, b.columns, keys, text); err != nil {
			return nil, err
		}
	}
	list.part.hidden = b.columns.hidden()
	if spec.Select {
		list.part.ticked = b.isSelected
	}
	if spec.Marks {
		list.part.sign, list.part.signRight = b.sign, spec.MarksRight
	}
	if spec.MarkNames {
		list.part.tone = b.nameStyle
	}
	if !spec.PlainIcons && (spec.Tree == nil || spec.Tree.Icon == nil) {
		list.part.fallback = "file"
	}
	if spec.Tree != nil {
		tree := *spec.Tree
		b.spec.Tree, list.part.tree = &tree, b.treeRow
	}
	return b, nil
}

// validFileName reports whether name is one part of a path that stays in the folder it is joined to.
func validFileName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00")
}

// entryID is the ID of an entry in the list: the quoted name, so a name with control characters is a valid ID.
func entryID(name string) ItemID { return ItemID(strconv.Quote(name)) }

// Dir is the shown folder as the names of its parts below the root, empty at the root.
func (b *FileBrowser) Dir() []string { return slices.Clone(b.dir) }

// Loading reports whether the answer to the last FileLoad is still due.
func (b *FileBrowser) Loading() bool { return b.loading }

// Searching reports whether a search is asked and its list of matches not left, whether the answer is due or
// shown. An application that runs the search stops it when this turns false or a new FileSearch comes.
func (b *FileBrowser) Searching() bool { return b.hits }

// Load asks for the entries of the folder dir, the names of its parts below the root. Another folder than the
// shown one empties the list until the answer comes. The shown folder is read again while its entries, or the
// matches of a search, stay and can be used: the end of the answer replaces the entries at once, see Vanished.
// It returns no request for a part that is not a plain name.
func (b *FileBrowser) Load(dir []string) FileResult {
	if slices.ContainsFunc(dir, func(n string) bool { return !validFileName(n) }) {
		return FileResult{}
	}
	if b.left {
		b.listed, b.left = false, false
	}
	return b.request(slices.Clone(dir), "")
}

func (b *FileBrowser) request(dir []string, keep ItemID) FileResult {
	b.left = false
	if b.listed && slices.Equal(dir, b.dir) {
		b.token++
		b.shown = b.token
		b.loading, b.next = true, &fileListing{}
		res := FileResult{Load: &FileLoad{Dir: slices.Clone(dir), Token: b.token}}
		if b.spec.Tree != nil {
			res.More = b.reloadBranches()
		}
		return res
	}
	b.dir, b.keep, b.keepFrom = dir, keep, ""
	b.hits, b.waiting, b.seen, b.matches, b.found, b.note = false, false, "", nil, nil, ""
	b.choosing, b.list.part.from = false, ""
	b.token++
	b.shown = b.token
	b.loading = true
	b.clear(b.text.Lookup(TextFileLoading))
	return FileResult{Load: &FileLoad{Dir: slices.Clone(dir), Token: b.token}}
}

// clear drops the entries and shows the sentence empty, which waits where the matches are shown.
func (b *FileBrowser) clear(empty string) {
	b.fileListing, b.listed, b.next, b.vanished, b.empty = fileListing{}, false, nil, nil, empty
	b.branches, b.rows = nil, nil
	if !b.hits {
		b.refresh()
		b.list.Reset()
	}
}

// SetEntries shows the entries answering load, all of them: after parts it replaces them. current is false, and
// nothing changes, when load is not the last request or is answered: a late answer for a folder left in the
// meantime never replaces the shown one. An entry with an invalid name, or a name listed twice, refuses the
// whole folder: it is shown as failed and err says why.
func (b *FileBrowser) SetEntries(load FileLoad, entries []FileEntry) (current bool, err error) {
	if load.Token != b.shown || !b.loading {
		br := b.pending(load)
		if br == nil {
			return false, nil
		}
		br.next = &fileListing{}
		if err := b.addBranch(br, entries); err != nil {
			return true, err
		}
		b.endBranch(br)
		return true, nil
	}
	b.next = &fileListing{}
	if err := b.store(b.next, entries); err != nil {
		return true, err
	}
	b.EndEntries(load)
	return true, nil
}

// AddEntries adds a part of the entries answering load to those already shown, which can be used at once:
// Loading stays true and the path line counts the entries until EndEntries, or SetEntries with all of them, ends
// the answer. The marked entry stays marked and on its line of the screen while others come in above it. current
// and err are those of SetEntries, and a name is checked against every part before, so a bad name in a late part
// refuses the whole folder too. Every part costs a pass over the entries shown, so an application hands over
// some hundreds of entries at once rather than single ones. The parts of a folder read again stay back until the
// end, since the entries from before are still shown.
func (b *FileBrowser) AddEntries(load FileLoad, entries []FileEntry) (current bool, err error) {
	if load.Token != b.shown || !b.loading {
		br := b.pending(load)
		if br == nil {
			return false, nil
		}
		return true, b.addBranch(br, entries)
	}
	if b.next != nil {
		return true, b.store(b.next, entries)
	}
	from := len(b.entries)
	if err := b.store(&b.fileListing, entries); err != nil {
		return true, err
	}
	b.listed = true
	if !b.hits {
		b.grow(from)
		b.restoreMark()
	}
	return true, nil
}

// EndEntries says that the entries AddEntries brought are the whole folder. current is false as for SetEntries.
// Only now is an entry that is not listed known to be gone: see Selection.
func (b *FileBrowser) EndEntries(load FileLoad) (current bool) {
	if load.Token != b.shown || !b.loading {
		br := b.pending(load)
		if br != nil {
			b.endBranch(br)
		}
		return br != nil
	}
	again := b.listed
	b.empty = b.text.Lookup(TextFileEmpty)
	if b.next != nil {
		b.replaceEntries()
	}
	b.loading, b.listed, b.keep = false, true, ""
	if b.spec.Tree != nil {
		b.prune(b.dir, &b.fileListing)
	}
	b.dropGone(b.dir, b.byID)
	if !b.hits {
		b.list.SetEmpty(b.emptyText())
		// A filter typed over the entries of before stays, so no key meant for it acts as a command.
		if len(b.entries) == 0 && !again {
			b.list.Reset()
		}
		if b.spec.Tree != nil {
			b.showTree(true)
		}
	}
	return true
}

// replaceEntries shows the collected answer in place of the entries of before. The mark stays on its entry, also
// on one that an earlier answer had missed and this one lists again.
func (b *FileBrowser) replaceEntries() {
	if b.spec.Tree != nil {
		b.fileListing, b.next = *b.next, nil
		b.showTree(true)
		b.restoreMark()
		return
	}
	marked, ok := b.Selected()
	if b.hits {
		ok = false
	}
	if b.vanished != nil {
		marked, ok = *b.vanished, true
	}
	b.fileListing, b.next, b.vanished = *b.next, nil, nil
	b.refresh()
	b.restoreMark()
	if ok && b.keep == "" && !b.list.reselect(listMark{id: entryID(marked.Name), ok: true}) {
		b.vanished = &marked
	}
}

// Vanished is the entry the user had marked when the shown folder was read again and no longer listed or showed
// it, or the match they jumped to within the shown folder when that folder did not list it. The mark then stands
// on an entry the user did not choose, or on nothing, so an application asks here before it runs an action on the
// marked entry. It is none once the user moves the mark or clicks a row, or a later answer shows the entry again.
// The browser itself neither opens that entry as a folder nor selects it or ends a range there: the first such
// key or click only takes the new mark as chosen.
func (b *FileBrowser) Vanished() (FileEntry, bool) {
	if b.vanished == nil {
		return FileEntry{}, false
	}
	return *b.vanished, true
}

// missed reports whether the mark stands on an entry the user did not choose, and takes it as chosen from here on.
func (b *FileBrowser) missed() bool {
	if b.vanished == nil {
		return false
	}
	b.vanished = nil
	return true
}

// moved forgets the vanished entry once the user moved the mark: by the key or action of a move, which counts at
// the end of the list too, or away from before in another way.
func (b *FileBrowser) moved(move bool, before ItemID) {
	if at, _ := b.list.Selected(); move || at != before {
		b.vanished = nil
	}
}

// store checks entries and keeps them in l; on a bad name it shows the folder as failed.
func (b *FileBrowser) store(l *fileListing, entries []FileEntry) error {
	name, err := l.add(entries)
	if err != nil {
		b.loading = false
		b.clear(b.text.Lookup(TextFileBadName, name))
	}
	return err
}

// add checks entries and keeps them in l. On a bad name it returns the name quoted and why.
func (l *fileListing) add(entries []FileEntry) (string, error) {
	if l.byID == nil {
		l.byID = make(map[ItemID]int, len(entries))
	}
	for _, e := range entries {
		id := entryID(e.Name)
		var err error
		if !validFileName(e.Name) {
			err = fmt.Errorf("the entry %q is not a plain name", e.Name)
		} else if _, twice := l.byID[id]; twice {
			err = fmt.Errorf("the entry %q is listed twice", e.Name)
		}
		if err != nil {
			return strconv.Quote(e.Name), err
		}
		l.byID[id] = len(l.entries)
		l.entries = append(l.entries, e)
		l.ids = append(l.ids, id)
	}
	return "", nil
}

// refresh hands the list everything it shows anew: the entries of the folder, or the matches.
func (b *FileBrowser) refresh() {
	if b.hits {
		b.showMatches(b.none)
		return
	}
	if b.spec.Tree != nil {
		b.showTree(false)
		return
	}
	b.sortKeys = nil
	at := b.list.cursor
	items := b.listItems(0)
	b.list.replaceItems(items, b.placeNew(nil, len(items)))
	b.list.offset += b.list.cursor - at // the marked entry keeps its line of the screen
	b.list.SetEmpty(b.emptyText())
}

// grow hands the list the entries from place from on.
func (b *FileBrowser) grow(from int) {
	if b.spec.Tree != nil {
		b.refresh()
		return
	}
	items := b.listItems(from)
	b.list.addItems(items, b.placeNew(b.list.part.order, len(items)))
	b.list.SetEmpty(b.emptyText())
}

// listItems are the rows of the entries from place from on that the hidden switch lets through.
func (b *FileBrowser) listItems(from int) []ListItem {
	items := make([]ListItem, 0, len(b.entries)-from)
	for i, e := range b.entries[from:] {
		if b.hides(e.Hidden, e.Name) {
			continue
		}
		item := ListItem{ID: b.ids[from+i], Cells: b.cells(e)}
		b.typeIcon(&item, e)
		items = append(items, item)
		if b.sort.By != FileSortNone {
			b.sortKeys = append(b.sortKeys, b.sort.key(e))
		}
	}
	return items
}

// emptyText is the sentence of a list without rows.
func (b *FileBrowser) emptyText() string {
	if len(b.entries) > 0 {
		return b.text.Lookup(TextFileAllHidden, b.keys.Label(b.spec.Keys.Hidden))
	}
	return b.empty
}

// restoreMark marks the entry to keep once it is listed, unless the user moved the mark in the meantime.
func (b *FileBrowser) restoreMark() {
	if b.keep == "" || b.hits {
		return
	}
	at, _ := b.list.Selected()
	if b.keepFrom == "" {
		b.keepFrom = at
	}
	_, listed := b.byID[b.keep]
	if listed && at == b.keepFrom {
		b.list.reselect(listMark{id: b.keep, ok: true})
	}
	if listed || at != b.keepFrom {
		b.keep = ""
	}
}

// SetError shows that the folder of load could not be read, with the reason cause gives, and drops the parts and
// the entries shown before; like SetEntries it ignores a load that is not the last request. cause is
// untrusted text and shown escaped.
func (b *FileBrowser) SetError(load FileLoad, cause error) (current bool) {
	reason := ""
	if cause != nil {
		reason = cause.Error()
	}
	if load.Token != b.shown || !b.loading {
		br := b.pending(load)
		if br != nil {
			b.failBranch(br, b.text.Lookup(TextFileFailed, reason))
		}
		return br != nil
	}
	b.loading = false
	b.clear(b.text.Lookup(TextFileFailed, reason))
	return true
}

// cells are the cells of an entry in the columns of the table.
func (b *FileBrowser) cells(e FileEntry) []string {
	name := e.Name
	switch e.Kind {
	case FileDir:
		name += "/"
	case FileLink:
		name += " -> " + e.LinkTarget
	}
	if e.Unreadable {
		name += " (" + b.text.Lookup(TextFileUnreadable) + ")"
	}
	size, modified := "", ""
	if e.Kind == FileRegular && e.Size >= 0 {
		size = fileSize(e.Size)
	}
	if !e.Modified.IsZero() {
		modified = e.Modified.Format("2006-01-02 15:04")
	}
	cells := []string{name, size, modified, e.Rights, e.Owner, e.Group}
	// A column that is off is no text the filter finds an entry by.
	for i, off := range b.list.part.hidden {
		if off {
			cells[i] = ""
		}
	}
	return cells
}

// fileSize writes n bytes with a binary unit and at most one decimal.
func fileSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	size := float64(n)
	for _, unit := range []string{"KiB", "MiB", "GiB", "TiB", "PiB"} {
		size /= 1024
		if size < 1024 || unit == "PiB" {
			return fmt.Sprintf("%.1f %s", size, unit)
		}
	}
	return ""
}

// SelectedDir is the folder the marked entry lies in: Dir, or an open folder below it in a tree. Without a
// marked entry it is Dir.
func (b *FileBrowser) SelectedDir() []string {
	if b.spec.Tree != nil && !b.hits {
		id, _ := b.list.Selected()
		if r, ok := b.rows[id]; ok {
			return slices.Clone(r.dir)
		}
	}
	return b.Dir()
}

// Selected is the marked entry; none while the list is empty or failed, or another folder loads. While the shown
// folder is read again it is an entry of before, which may be gone by now.
func (b *FileBrowser) Selected() (FileEntry, bool) {
	id, ok := b.list.Selected()
	if !ok {
		return FileEntry{}, false
	}
	if b.spec.Tree != nil && !b.hits {
		r, ok := b.rows[id]
		return r.entry, ok
	}
	i, ok := b.byID[id]
	if !ok {
		return FileEntry{}, false
	}
	return b.entries[i], true
}

// SetFocused says whether the rows have the focus; the marked row is drawn as marked only then.
func (b *FileBrowser) SetFocused(on bool) {
	b.list.SetFocused(on)
	if b.chooser != nil {
		b.chooser.SetFocused(on)
	}
}

// Input is the input focus the browser reads keys in: text while a filter is typed.
func (b *FileBrowser) Input() InputFocus { return b.list.Input() }

// Wheel scrolls the entries by the notches of the wheel as List.Wheel does; the mark stays where it is.
func (b *FileBrowser) Wheel(steps int) {
	if b.choosing {
		b.chooser.Wheel(steps)
		return
	}
	b.list.Wheel(steps)
}

// CanWheel reports whether Wheel(steps) would scroll, as List.CanWheel does.
func (b *FileBrowser) CanWheel(steps int) bool {
	if b.choosing {
		return b.chooser.CanWheel(steps)
	}
	return b.list.CanWheel(steps)
}

// scrollTo is Wheel for the scroll bar of the entries.
func (b *FileBrowser) scrollTo(at int) { b.list.scrollTo(at) }

// hiddenMark reports whether id acts on the marked entry while that is out of sight, and then brings it into sight.
func (b *FileBrowser) hiddenMark(id ActionID) bool {
	k := b.spec.Keys
	acts := id == k.Enter && !b.list.searching || id == k.Toggle && b.spec.Select || id == k.Range ||
		slices.ContainsFunc(b.spec.Actions, func(a FormButton) bool { return a.Action == id }) && !b.keys.entryFree(id) ||
		b.spec.Tree != nil && (id == k.Left || id == k.Right)
	return id != "" && acts && b.list.revealMark()
}

// backGoesUp reports whether Back shows the folder above. A tree leaves that to its row "..".
func (b *FileBrowser) backGoesUp() bool { return b.spec.Tree == nil && len(b.dir) > 0 }

// up goes one folder up; at the root there is none.
func (b *FileBrowser) up() FileResult {
	if len(b.dir) == 0 {
		return FileResult{}
	}
	return b.request(slices.Clone(b.dir[:len(b.dir)-1]), "")
}

// activate opens the entry id: a folder is loaded, anything else is reported as the action Enter.
func (b *FileBrowser) activate(id ItemID) FileResult {
	if b.hits {
		m, ok := b.matches[id]
		if !ok {
			return FileResult{}
		}
		dir, name := slices.Clone(m.Path[:len(m.Path)-1]), m.Path[len(m.Path)-1]
		if b.listed && slices.Equal(dir, b.dir) {
			b.dropSearch()
			if !b.list.reselect(listMark{id: entryID(name), ok: true}) {
				b.vanished = &FileEntry{Name: name, Kind: m.Kind, Hidden: m.Hidden} // the answer may list it
			}
		}
		return b.request(dir, entryID(name))
	}
	if b.spec.Tree != nil {
		return b.treeActivate(id)
	}
	i, ok := b.byID[id]
	if !ok {
		return FileResult{}
	}
	if e := b.entries[i]; e.isFolder() {
		if b.missed() {
			return FileResult{}
		}
		return b.request(append(slices.Clone(b.dir), e.Name), "")
	}
	return b.report(b.spec.Keys.Enter)
}

func (b *FileBrowser) report(action ActionID) FileResult {
	a := &FileAction{Action: action, Dir: b.SelectedDir()}
	a.Entry, a.HasEntry = b.Selected()
	return FileResult{Action: a}
}

// Update handles a key. handled is false for a key the browser leaves to the application, such as back at the
// root.
func (b *FileBrowser) Update(msg tea.KeyPressMsg) (FileResult, bool) {
	if b.choosing {
		return FileResult{}, b.chooseKey(msg)
	}
	focus := b.list.Input()
	for _, id := range []ActionID{b.spec.Keys.Enter, b.spec.Keys.Left, b.spec.Keys.Right} {
		if (focus != InputText || id == b.spec.Keys.Enter) && b.keys.Is(msg, id, focus) && b.hiddenMark(id) {
			return FileResult{}, true
		}
	}
	for _, o := range b.spec.optionKeys() {
		if b.keys.Is(msg, o.id, focus) {
			return b.Act(o.id)
		}
	}
	if focus != InputText {
		for _, a := range b.actionIDs() {
			if b.keys.Is(msg, a, focus) {
				return b.Act(a)
			}
		}
	}
	for _, id := range []ActionID{b.spec.Keys.Back, b.spec.Keys.Enter} {
		if b.keys.Is(msg, id, focus) {
			if b.rangeKey(id) {
				return FileResult{}, true
			}
			if res, ok := b.hitKey(id); ok {
				return res, true
			}
		}
	}
	if res, ok := b.treeKeyPress(msg, focus); ok {
		return res, true
	}
	before, _ := b.list.Selected()
	open, handled := b.list.Update(msg)
	b.moved(b.isMove(msg, focus), before)
	if b.hits && b.movesInMatches(msg, focus) {
		b.list.searching = false
	}
	switch {
	case open != "":
		return b.activate(open), true
	case handled:
		return b.syncSearch(), true
	case b.keys.Is(msg, b.spec.Keys.Back, focus) && b.backGoesUp():
		return b.up(), true
	}
	return FileResult{}, false
}

// Paste puts pasted text into the filter at its cursor, cleaned as a text line cleans it, and reports whether
// the browser took it. Nothing is taken unless the filter takes text. A filter that asks for a search leaves
// the request to TakeSearch.
func (b *FileBrowser) Paste(text string) bool {
	if b.choosing {
		return false
	}
	before, _ := b.list.Selected()
	if !b.list.Paste(text) {
		return false
	}
	b.moved(false, before)
	b.pasted = b.syncSearch().Search
	return true
}

// TakeSearch returns the search the last Paste asks the application to run, once: the application calls it
// after a paste. ok is false when there is none or the browser no longer waits for it.
func (b *FileBrowser) TakeSearch() (search FileSearch, ok bool) {
	p := b.pasted
	b.pasted = nil
	if p == nil || !b.waiting || p.Token != b.stoken {
		return FileSearch{}, false
	}
	return *p, true
}

// actionIDs are the actions of the buttons and the reload key.
func (b *FileBrowser) actionIDs() []ActionID {
	var ids []ActionID
	for _, a := range b.spec.Actions {
		ids = append(ids, a.Action)
	}
	if b.spec.Keys.Reload != "" {
		ids = append(ids, b.spec.Keys.Reload)
	}
	return ids
}

// Act runs an action of the browser as its key does, for a click or a command that stands for the key.
func (b *FileBrowser) Act(id ActionID) (FileResult, bool) {
	k := b.spec.Keys
	switch {
	case id == "":
		return FileResult{}, false
	case b.choosing:
		return FileResult{}, b.chooseAct(id)
	case b.hiddenMark(id):
		return FileResult{}, true
	case b.rangeKey(id), b.optionKey(id):
		return FileResult{}, true
	case id == k.Reload:
		if b.hits {
			b.dropSearch()
		}
		keep, _ := b.list.Selected()
		return b.request(slices.Clone(b.dir), keep), true
	case slices.ContainsFunc(b.spec.Actions, func(a FormButton) bool { return a.Action == id }):
		return b.report(id), true
	}
	if res, ok := b.hitKey(id); ok {
		return res, true
	}
	if res, ok := b.treeKey(id); ok {
		return res, true
	}
	before, _ := b.list.Selected()
	open, handled := b.list.Act(id)
	b.moved(slices.Contains(b.moveIDs(), id), before)
	switch {
	case open != "":
		return b.activate(open), true
	case handled:
		return b.syncSearch(), true
	case id == k.Back && b.backGoesUp():
		return b.up(), true
	}
	return FileResult{}, false
}

// Click handles a click on a target the browser drew, as the MouseMap of its targets reports it: a part of
// the path line goes to that folder, a click on a row marks it and a double click opens it, a box selects or unselects its entry and
// never opens it, a column title sorts by the column or turns the direction, and a control of the options bar
// acts as its key. While a range is chosen a click on a row or its box ends the range there. A button of the action bar is no target
// of the browser: its click comes as MouseResult.Action, which the application runs with Act.
func (b *FileBrowser) Click(r MouseResult) (FileResult, bool) {
	if !r.Handled {
		return FileResult{}, false
	}
	if n, ok := strings.CutPrefix(r.Item, fileCrumbRef); ok {
		depth, err := strconv.Atoi(n)
		if err != nil || depth < 0 || depth > len(b.dir) {
			return FileResult{}, false
		}
		if depth == len(b.dir) {
			return FileResult{}, true
		}
		return b.request(slices.Clone(b.dir[:depth]), ""), true
	}
	if r.Item == fileCtlRef {
		return b.ActOption(r.Action)
	}
	if b.choosing {
		return FileResult{}, b.chooseClick(r)
	}
	if res, ok := b.foldClick(r.Item); ok {
		return res, true
	}
	if b.headClick(r.Item) || b.boxClick(r.Item) {
		return FileResult{}, true
	}
	open, handled := b.list.Click(r)
	if handled && r.Item != "" && b.missed() && open != "" {
		return FileResult{}, true // the second click of two meant the vanished entry
	}
	if open != "" {
		return b.activate(open), true
	}
	if handled {
		return b.syncSearch(), true
	}
	return FileResult{}, false
}

// MenuEntry marks the entry whose context menu r asks for (MouseResult.Menu), as the user's choice, and returns it.
// ok is false for any other result and once the browser no longer shows the entry, so ContextMenuSpec.Acts asks it
// again with the same r.
func (b *FileBrowser) MenuEntry(r MouseResult) (entry FileEntry, ok bool) {
	if b.choosing || b.hits {
		return FileEntry{}, false
	}
	if _, ok := b.list.MenuEntry(r); !ok {
		return FileEntry{}, false
	}
	b.vanished = nil
	return b.Selected()
}

// BarActions are the actions of the application for FrameSpec.Bar, in the order of FileBrowserSpec.Actions. Hints names
// them too, and the frame draws each once. There are none while the columns are chosen, since no entry shows then.
func (b *FileBrowser) BarActions() []BarAction {
	if b.choosing {
		return nil
	}
	out := make([]BarAction, len(b.spec.Actions))
	for i, a := range b.spec.Actions {
		out[i] = BarAction{Action: a.Action, Label: a.Label}
	}
	return out
}

// Hints are the keys of the browser for FrameSpec.Footer: the actions of the application first, then the keys of
// the list, the reload key and the keys of the options. Each carries its action, so the frame shows none twice.
func (b *FileBrowser) Hints() []Hint {
	if b.choosing {
		hints := b.chooser.Hints()
		for i := range hints {
			if hints[i].Action == b.spec.Keys.Enter {
				hints[i].Label = TextKeyChoose // enter switches the column
			}
		}
		return append(hints, Hint{Action: b.spec.Keys.Columns, Label: TextFileDone})
	}
	var hints []Hint
	for _, a := range b.BarActions() {
		hints = append(hints, Hint{Action: a.Action, Label: a.Label})
	}
	if b.spec.Keys.Reload != "" {
		hints = append(hints, Hint{Action: b.spec.Keys.Reload, Label: TextKeyReload})
	}
	hints = append(hints, b.list.Hints()...)
	for _, o := range b.spec.optionKeys() {
		if o.required && o.label != "" {
			hints = append(hints, Hint{Action: o.id, Label: o.label})
		}
	}
	return hints
}

// pathLine draws the path as parts a click leads to, the deepest folder last. Where the width runs short the
// upper parts give way to a mark that leads to the nearest hidden folder.
func (b *FileBrowser) pathLine(styles Styles, width int) (string, []Target) {
	label := b.spec.RootLabel
	if label == "" {
		label = b.text.Lookup(TextFileRoot)
	}
	parts := append([]string{label}, b.dir...)
	const sep = " / "
	ell := lipgloss.Width(styles.Glyph(GlyphEllipsis))
	room := max(width-2, 0)
	first := len(parts) - 1
	used := lipgloss.Width(Escape(parts[first]))
	for i := first - 1; i >= 0; i-- {
		w := lipgloss.Width(Escape(parts[i])) + len(sep)
		hidden := 0
		if i > 0 {
			hidden = ell + len(sep)
		}
		if used+w+hidden > room {
			break
		}
		first, used = i, used+w
	}
	limit := room
	if first > 0 {
		limit -= ell + len(sep)
	}
	var out strings.Builder
	var targets []Target
	x := 2
	out.WriteString("  ")
	add := func(text string, style TextStyle, depth int) {
		w := lipgloss.Width(text)
		out.WriteString(styles.Render(style, text))
		targets = append(targets, Target{Rect: Rect{X: x, Width: w, Height: 1}, Zone: ZoneRows, Item: fileCrumbRef + strconv.Itoa(depth)})
		x += w
	}
	if first > 0 {
		add(styles.Glyph(GlyphEllipsis), StyleHint, first-1)
		out.WriteString(sep)
		x += len(sep)
	}
	for i := first; i < len(parts); i++ {
		text := Escape(parts[i])
		if i == first {
			text = styles.Truncate(text, max(limit, 0))
		}
		style := StyleHint
		if i == len(parts)-1 {
			style = StyleTitle
		}
		add(text, style, i)
		if i < len(parts)-1 {
			out.WriteString(sep)
			x += len(sep)
		}
	}
	return out.String(), targets
}

// View draws the browser with styles in width by height cells: the path line, the table and, with
// FileBrowserSpec.Select, Sort, Hidden or Columns, the options bar with a control for each, which wraps where the
// width is short and gives way where the height is. OptionsPlace puts that bar below or above the table, or nowhere.
// It returns a target for every part of the path, every row, every box, every column title that sorts and every
// control, counted from the top left.
func (b *FileBrowser) View(styles Styles, width, height int) (string, []Target) {
	width, height = max(width, 0), max(height, 0)
	if width == 0 || height == 0 {
		return finishPage(nil, nil, width, height)
	}
	path, targets := b.headLine(styles, width)
	if b.choosing {
		return b.chooserView(path, targets, styles, width, height)
	}
	var note []string
	if b.hits && b.note != "" {
		note = []string{"  " + styles.Render(StyleHint, styles.Truncate(Escape(b.note), max(width-2, 0)))}
	}
	if failed := b.failedNote(); failed != "" {
		note = b.list.note(failed, width, styles)
	}
	var controls []string
	var cts []Target
	if b.spec.OptionsPlace != FileOptionsNone {
		controls, cts = b.statusLine(styles, width, height-1-len(note)-fileRowsFloor)
	}
	b.drawTitles(styles)
	b.list.spec.Menu = b.spec.Menu && !b.hits
	body, ts := b.list.View(styles, width, max(height-1-len(note)-len(controls), 1))
	for i := range ts {
		if ts[i].bar.part != nil {
			ts[i].bar.part = b
		}
	}
	lines := []string{path}
	if b.spec.OptionsPlace == FileOptionsAbove {
		targets = append(targets, OffsetTargets(cts, 0, len(lines))...)
		lines = append(lines, controls...)
	}
	targets = append(targets, OffsetTargets(ts, 0, len(lines))...)
	lines = append(lines, strings.Split(body, "\n")...)
	lines = append(lines, note...)
	if b.spec.OptionsPlace == FileOptionsBelow {
		targets = append(targets, OffsetTargets(cts, 0, len(lines))...)
		lines = append(lines, controls...)
	}
	return finishPage(lines, targets, width, height)
}
