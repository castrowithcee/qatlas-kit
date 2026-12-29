package tui

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
)

var (
	// ErrEditorStale says that the text is no longer that of the revision the ranges were found in.
	ErrEditorStale = errors.New("editor: the text changed since the ranges were found")
	// ErrEditorRange says that a range lies outside the text, splits a character or meets another one.
	ErrEditorRange = errors.New("editor: a range is invalid")
)

// EditorRange puts Text in place of the bytes From up to To, offsets in the text as Snapshot returns it.
type EditorRange struct {
	From, To int
	Text     string
}

// ReplaceRanges replaces all ranges of the text of revision, which Snapshot returned, as one undo step, in any
// order of ranges. The line breaks of each Text become those of the text, as in Paste. A range outside the
// text, one that splits a character or a "\r\n", two that overlap or start at the same place, another revision
// and a result over the limit are refused in EditorResult.Err and change nothing. handled is false while the
// editor is read-only.
func (e *Editor) ReplaceRanges(revision uint64, ranges []EditorRange) (result EditorResult, handled bool) {
	return e.edit(func() error {
		m := e.m
		if revision != m.revision() {
			return ErrEditorStale
		}
		sorted := slices.SortedFunc(slices.Values(ranges), func(a, b EditorRange) int {
			return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To))
		})
		all := make([]editorReplacement, len(sorted))
		for i, r := range sorted {
			if r.From < 0 || r.To < r.From || r.To > m.text.size || i > 0 && (r.From < sorted[i-1].To || r.From == sorted[i-1].From) {
				return fmt.Errorf("%w: %d to %d", ErrEditorRange, r.From, r.To)
			}
			for _, off := range []int{r.From, r.To} {
				if start, _ := m.text.cluster(off); start != off {
					return fmt.Errorf("%w: %d splits a character", ErrEditorRange, off)
				}
			}
			all[i] = editorReplacement{r.From, r.To, m.breaks(r.Text)}
		}
		return m.replaceAll(slices.Values(all))
	})
}
