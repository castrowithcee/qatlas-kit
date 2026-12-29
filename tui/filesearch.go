package tui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// syncSearch looks at the filter after a key or a click changed it: a filter of "*" and a text asks for
// matches, any other leaves the list of matches. It asks once per change.
func (b *FileBrowser) syncSearch() FileResult {
	defer b.syncTreeFilter()
	q := b.list.Query()
	text, ok := strings.CutPrefix(q, "*")
	text = strings.TrimSpace(text)
	if ok && text != "" {
		q = "*" + text // white space around the text is no new search
	}
	if q == b.seen {
		return FileResult{}
	}
	b.seen = q
	if !ok || text == "" {
		b.leaveHits()
		return FileResult{}
	}
	b.stoken++
	b.hits, b.waiting, b.matches, b.found, b.note, b.vanished = true, true, nil, nil, "", nil
	b.list.part.from = ""
	b.showMatches(b.text.Lookup(TextFileSearching))
	return FileResult{Search: &FileSearch{Dir: slices.Clone(b.dir), Query: text, Token: b.stoken}}
}

// leaveHits shows the entries of the folder again; the filter text stays.
func (b *FileBrowser) leaveHits() {
	if !b.hits {
		return
	}
	b.hits, b.waiting, b.matches, b.found, b.note = false, false, nil, nil, ""
	b.list.part.from = ""
	b.refresh()
}

// dropSearch leaves the matches and their filter text and marks the first entry of the folder.
func (b *FileBrowser) dropSearch() {
	b.leaveHits()
	b.seen = ""
	b.list.Reset()
	b.syncTreeFilter()
}

// showMatches hands the list the matches the hidden switch lets through, in the order they were given, with the
// sentence none for a list without any.
func (b *FileBrowser) showMatches(none string) {
	b.none = none
	if len(b.found) > 0 {
		none = b.text.Lookup(TextFileAllHidden, b.keys.Label(b.spec.Keys.Hidden))
	}
	query := b.list.Query()
	var items []ListItem
	for _, id := range b.found {
		m := b.matches[id]
		below := m.Path[len(b.dir):]
		if b.hides(m.Hidden, below...) {
			continue
		}
		cells := make([]string, len(b.titles))
		cells[0] = strings.Join(below, "/")
		if m.Kind == FileDir {
			cells[0] += "/"
		}
		// The filter text is part of what the list matches, so the typed "*" does not hide a match.
		item := ListItem{ID: id, Cells: cells, SearchText: query}
		b.typeIcon(&item, FileEntry{Name: below[len(below)-1], Kind: m.Kind})
		items = append(items, item)
	}
	b.list.part.levels = nil
	b.list.replaceItems(items, nil)
	b.list.SetEmpty(none)
}

// hitKey reads back and enter in the list of matches: back leaves it, enter jumps to the marked match even
// while the filter is typed.
func (b *FileBrowser) hitKey(id ActionID) (FileResult, bool) {
	k := b.spec.Keys
	switch {
	case !b.hits:
	case id == k.Back:
		b.leaveHits()
		return FileResult{}, true
	case id == k.Enter:
		if sel, ok := b.list.Selected(); ok {
			return b.activate(sel), true
		}
	}
	return FileResult{}, false
}

// movesInMatches reports whether a key moved the mark in the matches of a browser whose options act on them. It
// ends typing there: enter opens a match and back leaves the list even while the filter is typed, so without it
// no key would lead from the filter to the letter keys of the options.
func (b *FileBrowser) movesInMatches(msg tea.KeyPressMsg, focus InputFocus) bool {
	if !b.spec.Select && b.spec.Hidden == FileHiddenAsGiven && b.spec.Columns == nil {
		return false
	}
	return b.isMove(msg, focus)
}

// moveIDs are the actions that move the mark.
func (b *FileBrowser) moveIDs() []ActionID {
	k := b.spec.Keys
	return []ActionID{k.Up, k.Down, k.PageUp, k.PageDown, k.First, k.Last}
}

func (b *FileBrowser) isMove(msg tea.KeyPressMsg, focus InputFocus) bool {
	if focus == InputText && b.list.query.takesEnd(msg) {
		return false
	}
	return slices.ContainsFunc(b.moveIDs(), func(id ActionID) bool { return b.keys.Is(msg, id, focus) })
}

// SetMatches shows the matches answering search. current is false, and nothing changes, when search is not the
// last request or the list of matches was left. A match that leads outside the root or the searched folder, or
// holds a part that is not a plain name, is dropped; dropped counts them. The reason found.End names stands
// in a line under the list.
func (b *FileBrowser) SetMatches(search FileSearch, found FileFound) (current bool, dropped int) {
	if search.Token != b.stoken || !b.hits || !b.waiting {
		return false, 0
	}
	b.waiting = false
	b.matches = map[ItemID]FileMatch{}
	for _, m := range found.Matches {
		if len(m.Path) <= len(search.Dir) || !slices.Equal(m.Path[:len(search.Dir)], search.Dir) || m.Kind > FileLink ||
			slices.ContainsFunc(m.Path, func(n string) bool { return !validFileName(n) }) {
			dropped++
			continue
		}
		id := ItemID("m" + strconv.Itoa(len(b.found)))
		b.matches[id] = m
		b.found = append(b.found, id)
	}
	b.showMatches(b.text.Lookup(TextFileSearchNone))
	b.note = b.endNote(found)
	return true, dropped
}

// SetSearchError shows that the search of search failed, with the reason cause gives; like SetMatches it
// ignores a search that is not the last request. cause is untrusted text and shown escaped.
func (b *FileBrowser) SetSearchError(search FileSearch, cause error) (current bool) {
	if search.Token != b.stoken || !b.hits || !b.waiting {
		return false
	}
	b.waiting = false
	reason := ""
	if cause != nil {
		reason = cause.Error()
	}
	b.showMatches(b.text.Lookup(TextFileSearchFailed, reason))
	return true
}

// endNote is the line that says why the search stopped early, empty for a complete one.
func (b *FileBrowser) endNote(f FileFound) string {
	var id TextID
	switch {
	case f.End == FileSearchComplete:
		return ""
	case f.End == FileSearchCanceled:
		return b.text.Lookup(TextFileSearchCanceled)
	case f.Limit <= 0:
		return b.text.Lookup(TextFileSearchStopped)
	case f.End == FileSearchEntryLimit:
		id = TextFileSearchEntries
	case f.End == FileSearchTimeLimit:
		id = TextFileSearchTime
	case f.End == FileSearchMatchLimit:
		id = TextFileSearchMatches
	default:
		return b.text.Lookup(TextFileSearchStopped)
	}
	return b.text.Lookup(id, f.Limit)
}
