package tui

import (
	"cmp"
	"path"
	"slices"
	"strconv"
	"strings"
)

// FileSortBy is what a file browser orders the entries by.
type FileSortBy uint8

const (
	// FileSortNone keeps the order the application gives.
	FileSortNone FileSortBy = iota
	FileSortName
	// FileSortSize orders by FileEntry.Size; what shows no size comes before every size.
	FileSortSize
	// FileSortModified orders by FileEntry.Modified; what has no time comes before every time.
	FileSortModified
	// FileSortType orders folders before links before files, and each of them by the ending of the name.
	FileSortType
)

// FileSort is an order of the entries. They are compared by value, not by the text shown, and entries equal in
// it by name, so the order never depends on the one the application gave. Names compare without regard to
// upper and lower case first. DirsFirst keeps folders, and links that open as one, before everything else in
// both directions.
type FileSort struct {
	By         FileSortBy
	Descending bool
	DirsFirst  bool
}

// Sort is the order in force with FileBrowserSpec.Sort, so an application can keep it for the next start.
func (b *FileBrowser) Sort() FileSort { return b.sort }

// fileSortKey is what an entry is ordered by, prepared once per entry.
type fileSortKey struct {
	group       uint8
	num, sub    int64
	text        string
	lower, name string
}

func (s FileSort) key(e FileEntry) fileSortKey {
	k := fileSortKey{lower: strings.ToLower(e.Name), name: e.Name}
	if s.DirsFirst && !e.isFolder() {
		k.group = 1
	}
	switch s.By {
	case FileSortName:
		k.text = k.lower
	case FileSortSize:
		k.num = -1
		if e.Kind == FileRegular && e.Size >= 0 {
			k.num = e.Size
		}
	case FileSortModified:
		k.num, k.sub = e.Modified.Unix(), int64(e.Modified.Nanosecond())
	case FileSortType:
		switch {
		case e.isFolder():
		case e.Kind == FileLink:
			k.num = 1
		default:
			k.num = 2
		}
		// The dot of ".profile" starts a name, not an ending.
		k.text = path.Ext(strings.TrimLeft(k.lower, "."))
	}
	return k
}

func (s FileSort) compare(a, b *fileSortKey) int {
	if c := cmp.Compare(a.group, b.group); c != 0 {
		return c
	}
	c := cmp.Compare(a.num, b.num)
	if c == 0 {
		c = cmp.Compare(a.sub, b.sub)
	}
	if c == 0 {
		c = strings.Compare(a.text, b.text)
	}
	if c != 0 {
		if s.Descending {
			return -c
		}
		return c
	}
	if c := strings.Compare(a.lower, b.lower); c != 0 {
		return c
	}
	return strings.Compare(a.name, b.name)
}

// placeNew sorts the last n entries of the list into order, which holds the others; nil without sorting. It
// takes over order.
func (b *FileBrowser) placeNew(order []int, n int) []int {
	if b.sort.By == FileSortNone {
		return nil
	}
	compare := func(i, j int) int { return b.sort.compare(&b.sortKeys[i], &b.sortKeys[j]) }
	added := make([]int, n)
	for i := range added {
		added[i] = len(b.sortKeys) - n + i
	}
	slices.SortFunc(added, compare)
	// Both runs are sorted. From the back, each new entry finds its place by halves and the block behind it moves
	// at once, so a small part costs few comparisons however many entries there are.
	end := len(order)
	order = append(order, added...)
	for j := n - 1; j >= 0; j-- {
		at, _ := slices.BinarySearchFunc(order[:end], added[j], compare)
		copy(order[at+j+1:], order[at:end])
		order[at+j], end = added[j], at
	}
	return order
}

// sortBy puts an order in force. The matches of a search keep theirs, since they carry nothing to sort by.
func (b *FileBrowser) sortBy(s FileSort) {
	if b.hits || s == b.sort {
		return
	}
	b.sort = s
	if b.spec.Tree != nil {
		b.refresh()
		return
	}
	b.sortKeys = b.sortKeys[:0]
	for _, it := range b.list.items {
		b.sortKeys = append(b.sortKeys, s.key(b.entries[b.byID[it.ID]]))
	}
	b.list.setOrder(b.placeNew(nil, len(b.sortKeys)))
}

// sortByColumn is a click on a column title: a new column sorts in ascending order, the same one turns it.
func (b *FileBrowser) sortByColumn(by FileSortBy) {
	s := b.sort
	s.Descending = s.By == by && !s.Descending
	s.By = by
	b.sortBy(s)
}

// headClick reads a click on a column title.
func (b *FileBrowser) headClick(item string) bool {
	n, ok := strings.CutPrefix(item, fileHeadRef)
	if !ok || b.sort.By == FileSortNone {
		return false
	}
	by, err := strconv.Atoi(n)
	if err != nil || by <= int(FileSortNone) || by > int(FileSortType) {
		return false
	}
	b.sortByColumn(FileSortBy(by))
	return true
}

// drawTitles sets the column titles for the next drawing: while the order can be changed they are targets, and
// the column sorted by carries the direction.
func (b *FileBrowser) drawTitles(styles Styles) {
	b.list.titles, b.list.part.heads = b.titles, nil
	if b.sort.By == FileSortNone || b.hits {
		return
	}
	by := []FileSortBy{FileSortName, FileSortSize, FileSortModified}
	b.list.titles = slices.Clone(b.titles)
	for i, s := range by {
		b.list.part.heads = append(b.list.part.heads, fileHeadRef+strconv.Itoa(int(s)))
		if s == b.sort.By {
			b.list.titles[i] += " " + styles.Glyph(b.sort.glyph())
		}
	}
}

func (s FileSort) glyph() Glyph {
	if s.Descending {
		return GlyphSortDown
	}
	return GlyphSortUp
}
