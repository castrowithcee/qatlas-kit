package tui

import (
	"errors"
	"fmt"
	"iter"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The limit of the text of an editor in bytes. The application chooses it; zero takes the default, and a
// negative value or one above the maximum is refused.
const (
	EditorDefaultBytes = 8 << 20
	EditorMaxBytes     = 64 << 20
)

// ErrEditorTooLarge says that a text is, or an edit would make it, larger than the limit of the editor.
// Nothing is cut: a text over the limit is not loaded, and such an edit is refused whole and changes nothing.
var ErrEditorTooLarge = errors.New("editor: the text is larger than the limit")

const (
	// editorUndoBytes bounds the undo history, steps taken back included. The newest step always stays, and it
	// holds at most the text before and after it.
	editorUndoBytes = 32 << 20
	// editorStepCost and editorEditCost stand for the memory of a step and an edit beside their text.
	editorStepCost = 160
	editorEditCost = 48
	// editorGroupBytes ends a group of typed characters without a word boundary, as each key copies its group.
	editorGroupBytes = 1024
)

// editorSelection is the cursor, head, and the end that stays when the cursor selects, anchor. Both lie on
// boundaries of grapheme clusters, and where they are equal nothing is selected.
type editorSelection struct{ anchor, head int }

func (s editorSelection) span() (from, to int) { return min(s.anchor, s.head), max(s.anchor, s.head) }

// editorReplacement puts text in place of the bytes from up to to.
type editorReplacement struct {
	from, to int
	text     string
}

// editorEdit is a replacement as the history keeps it, at the offset it had before its step.
type editorEdit struct {
	at                int
	removed, inserted string
}

// editorStep is what one undo takes back. The edits are in ascending order and do not overlap.
type editorStep struct {
	edits         []editorEdit
	before, after editorSelection
	revision      uint64
}

func (s editorStep) cost() int {
	n := editorStepCost
	for _, e := range s.edits {
		n += editorEditCost + len(e.removed) + len(e.inserted)
	}
	return n
}

// editorGroup is the kind of key press that joins the step of the press before it.
type editorGroup uint8

const (
	groupNone editorGroup = iota
	groupTyped
	groupDeletedLeft
	groupDeletedRight
)

// editorModel is the text of an editor with its cursor, selection and history, without any drawing.
// Every change of the text but load goes through swap.
type editorModel struct {
	text      *chunkText
	sel       editorSelection
	limit     int
	lineBreak string
	// swapping hears of every replacement right before the text takes it.
	swapping func(at int, removed, inserted string)

	steps     []editorStep
	applied   int // steps before this one are in the text, the others were taken back
	undoBytes int
	undoLimit int
	group     editorGroup // what the last step still takes in

	// A revision names one state of the text and is never used again, so a saved state that the history no
	// longer reaches simply never matches.
	lastRevision, oldestRevision, savedRevision uint64
}

func newEditorModel(limit int) (*editorModel, error) {
	if limit < 0 || limit > EditorMaxBytes {
		return nil, fmt.Errorf("editor: the limit is %d bytes; it must be from 0 to %d", limit, EditorMaxBytes)
	}
	if limit == 0 {
		limit = EditorDefaultBytes
	}
	return &editorModel{text: newChunkText(""), limit: limit, lineBreak: "\n", undoLimit: editorUndoBytes}, nil
}

// load replaces the text, which counts as saved, and forgets the history. The cursor goes to the start. New
// lines take the line break most lines of text have, "\n" where there is none or no majority.
func (m *editorModel) load(text string) error {
	if err := m.checkSize(len(text)); err != nil {
		return err
	}
	m.text, m.sel = newChunkText(text), editorSelection{}
	m.lineBreak = "\n"
	if 2*strings.Count(text, "\r\n") > m.text.breaks {
		m.lineBreak = "\r\n"
	}
	m.steps, m.applied, m.undoBytes, m.group = nil, 0, 0, groupNone
	m.lastRevision++
	m.oldestRevision, m.savedRevision = m.lastRevision, m.lastRevision
	return nil
}

func (m *editorModel) checkSize(size int) error {
	if size > m.limit {
		return fmt.Errorf("%w: %d bytes, the limit is %d", ErrEditorTooLarge, size, m.limit)
	}
	return nil
}

// snapshot is the text to save and its revision, which markSaved takes once it is saved. Later typing starts
// a new step, so undo comes back to exactly this state.
func (m *editorModel) snapshot() (text string, revision uint64) {
	m.group = groupNone
	return m.text.String(), m.revision()
}

func (m *editorModel) markSaved(revision uint64) { m.savedRevision = revision }

func (m *editorModel) modified() bool { return m.revision() != m.savedRevision }

func (m *editorModel) revision() uint64 {
	if m.applied == 0 {
		return m.oldestRevision
	}
	return m.steps[m.applied-1].revision
}

// choose sets the selection; an offset inside a cluster moves to its end.
func (m *editorModel) choose(anchor, head int) {
	m.sel = m.snap(editorSelection{anchor, head})
	m.group = groupNone
}

// move puts the cursor at off; with extend the other end of the selection stays.
func (m *editorModel) move(off int, extend bool) {
	if extend {
		m.choose(m.sel.anchor, off)
	} else {
		m.choose(off, off)
	}
}

func (m *editorModel) snap(s editorSelection) editorSelection {
	_, s.anchor = m.text.cluster(s.anchor)
	_, s.head = m.text.cluster(s.head)
	return s
}

func (m *editorModel) selected() string { return m.text.slice(m.sel.span()) }

// insert puts text in place of the selection as a step of its own. Its line breaks become those of the text.
func (m *editorModel) insert(text string) error {
	from, to := m.sel.span()
	return m.replace(from, to, m.breaks(text), groupNone)
}

// typed is insert for the characters of a key press. It joins the step of the press before it until a new
// word starts, and not after a line break.
func (m *editorModel) typed(text string) error {
	group := groupTyped
	if strings.ContainsAny(text, "\r\n") {
		group = groupNone
	}
	from, to := m.sel.span()
	return m.replace(from, to, m.breaks(text), group)
}

// remove deletes the selection or, without one, the text between the cursor and off, such as the boundary or
// the word before it. Single characters in one direction join as typed ones do.
func (m *editorModel) remove(off int) {
	from, to := m.sel.span()
	group := groupNone
	if from == to {
		head := from
		_, off = m.text.cluster(off)
		from, to = min(head, off), max(head, off)
		switch off {
		case m.text.prev(head):
			group = groupDeletedLeft
		case m.text.next(head):
			group = groupDeletedRight
		}
	}
	// Less text always passes the limit.
	_ = m.replace(from, to, "", group)
}

func (m *editorModel) replace(from, to int, text string, group editorGroup) error {
	var edits []editorEdit
	if removed := m.text.slice(from, to); removed != text {
		edits = []editorEdit{{at: from, removed: strings.Clone(removed), inserted: text}}
	}
	end := from + len(text)
	return m.commit(edits, editorSelection{end, end}, group)
}

// replaceAll makes all replacements as one step, with their texts as they are. They are in ascending order and
// do not overlap. The ends of the selection stay at their characters; one inside or at the end of a replaced
// range goes to its new end. The first replacement past the limit ends it, and the text stays as it is.
func (m *editorModel) replaceAll(all iter.Seq[editorReplacement]) error {
	var edits []editorEdit
	var inserted strings.Builder
	start, end := 0, 0 // the range that inserted replaces
	flush := func() {
		if removed := m.text.slice(start, end); removed != inserted.String() {
			edits = append(edits, editorEdit{at: start, removed: strings.Clone(removed), inserted: inserted.String()})
		}
		inserted.Reset()
	}
	sel, shift := m.sel, 0
	first := true
	for r := range all {
		if r.from < end || r.to < r.from || r.to > m.text.size {
			return errors.New("editor: the replacements overlap, are out of order or lie outside the text")
		}
		// Near replacements share an edit with the text between them, as each edit rebuilds a chunk.
		if first || r.from-end > textChunkBytes {
			flush()
			start, first = r.from, false
		} else {
			inserted.WriteString(m.text.slice(end, r.from))
		}
		inserted.WriteString(r.text)
		end = r.to
		shift += len(r.text) - (r.to - r.from)
		if err := m.checkSize(end + shift); err != nil {
			return err
		}
		for _, p := range []struct{ old, moved *int }{{&m.sel.anchor, &sel.anchor}, {&m.sel.head, &sel.head}} {
			switch {
			case *p.old >= r.to:
				*p.moved = *p.old + shift
			case *p.old > r.from:
				*p.moved = r.to + shift
			}
		}
	}
	flush()
	return m.commit(edits, sel, groupNone)
}

// settle puts the selection that the newest step leaves, for one that replaceAll would not.
func (m *editorModel) settle(sel editorSelection) {
	m.sel = m.snap(sel)
	m.steps[m.applied-1].after = m.sel
}

// breaks is text with every "\r\n", "\r" and "\n" as the line break of the loaded text. Terminals paste a line
// break as "\r".
func (m *editorModel) breaks(text string) string {
	if !strings.ContainsAny(text, "\r\n") {
		return text
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if m.lineBreak != "\n" {
		text = strings.ReplaceAll(text, "\n", m.lineBreak)
	}
	return text
}

// commit applies edits as one step, or as a part of the last one, and forgets the steps taken back.
func (m *editorModel) commit(edits []editorEdit, after editorSelection, group editorGroup) error {
	size := m.text.size
	for _, e := range edits {
		size += len(e.inserted) - len(e.removed)
	}
	if err := m.checkSize(size); err != nil {
		return err
	}
	if len(edits) == 0 {
		m.choose(after.anchor, after.head)
		return nil
	}
	step := editorStep{edits: edits, before: m.sel}
	m.redoEdits(edits)
	m.sel = m.snap(after)
	step.after = m.sel
	m.lastRevision++
	step.revision = m.lastRevision

	for _, s := range m.steps[m.applied:] {
		m.undoBytes -= s.cost()
	}
	clear(m.steps[m.applied:])
	m.steps = m.steps[:m.applied]
	if group != groupNone && group == m.group && m.steps[m.applied-1].join(edits[0], group) {
		last := &m.steps[m.applied-1]
		last.after, last.revision = step.after, step.revision
		m.undoBytes += len(edits[0].removed) + len(edits[0].inserted)
	} else {
		m.steps = append(m.steps, step)
		m.applied++
		m.undoBytes += step.cost()
	}
	m.group = group

	for m.undoBytes > m.undoLimit && m.applied > 1 {
		m.undoBytes -= m.steps[0].cost()
		m.oldestRevision = m.steps[0].revision
		m.steps[0] = editorStep{}
		m.steps = m.steps[1:]
		m.applied--
	}
	return nil
}

// join takes e, the next key press of the group, into the step and reports whether it did: not where e does
// not continue the last press, where a new word starts after a space or where the group is full.
func (s *editorStep) join(e editorEdit, group editorGroup) bool {
	last := &s.edits[0]
	var grown *string
	var before, after rune
	switch {
	case group == groupTyped && e.removed == "" && e.at == last.at+len(last.inserted):
		grown = &last.inserted
		before, _ = utf8.DecodeLastRuneInString(last.inserted)
		after, _ = utf8.DecodeRuneInString(e.inserted)
	case group == groupDeletedLeft && e.at+len(e.removed) == last.at:
		grown = &last.removed
		before, _ = utf8.DecodeRuneInString(last.removed)
		after, _ = utf8.DecodeLastRuneInString(e.removed)
	case group == groupDeletedRight && e.at == last.at:
		grown = &last.removed
		before, _ = utf8.DecodeLastRuneInString(last.removed)
		after, _ = utf8.DecodeRuneInString(e.removed)
	default:
		return false
	}
	if unicode.IsSpace(before) && !unicode.IsSpace(after) || len(*grown)+len(e.removed)+len(e.inserted) > editorGroupBytes {
		return false
	}
	if group == groupDeletedLeft {
		last.at, last.removed = e.at, e.removed+last.removed
	} else {
		*grown += e.removed + e.inserted
	}
	return true
}

// undo takes the last step back and reports whether there was one.
func (m *editorModel) undo() bool {
	m.group = groupNone
	if m.applied == 0 {
		return false
	}
	m.applied--
	step := m.steps[m.applied]
	// The edits before an edit are already taken back, so it lies at its old offset again.
	for _, e := range step.edits {
		m.swap(e.at, e.inserted, e.removed)
	}
	m.sel = step.before
	return true
}

// redo applies the step undo took back last and reports whether there was one.
func (m *editorModel) redo() bool {
	m.group = groupNone
	if m.applied == len(m.steps) {
		return false
	}
	step := m.steps[m.applied]
	m.applied++
	m.redoEdits(step.edits)
	m.sel = step.after
	return true
}

// redoEdits goes from the last edit to the first, so the offsets of those to come stay valid.
func (m *editorModel) redoEdits(edits []editorEdit) {
	for i := len(edits) - 1; i >= 0; i-- {
		m.swap(edits[i].at, edits[i].removed, edits[i].inserted)
	}
}

func (m *editorModel) swap(at int, removed, inserted string) {
	if m.swapping != nil {
		m.swapping(at, removed, inserted)
	}
	m.text.replace(at, at+len(removed), inserted)
}
