package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// The width of a tab in an editor. The application chooses it in EditorSpec; zero takes the default.
const (
	EditorDefaultTabWidth = 4
	EditorMaxTabWidth     = 16
)

// The IDs of the actions EditorActions defines.
const (
	ActionEditorUndo      ActionID = "editor.undo"
	ActionEditorUndoZ     ActionID = "editor.undo.z"
	ActionEditorRedo      ActionID = "editor.redo"
	ActionEditorCopy      ActionID = "editor.copy"
	ActionEditorCut       ActionID = "editor.cut"
	ActionEditorSelectAll ActionID = "editor.selectall"
	ActionEditorWrap      ActionID = "editor.wrap"
	ActionEditorNumbers   ActionID = "editor.numbers"

	ActionEditorFind        ActionID = "editor.find"
	ActionEditorFindF       ActionID = "editor.find.f"
	ActionEditorNextMatch   ActionID = "editor.nextmatch"
	ActionEditorPrevMatch   ActionID = "editor.prevmatch"
	ActionEditorMatchCase   ActionID = "editor.matchcase"
	ActionEditorRegexp      ActionID = "editor.regexp"
	ActionEditorInSelection ActionID = "editor.inselection"
	ActionEditorReplace     ActionID = "editor.replace"
	ActionEditorReplaceAll  ActionID = "editor.replaceall"

	// ActionEditorFormatted is the one of EditorFormatActions.
	ActionEditorFormatted ActionID = "editor.formatted"
)

// EditorActions are the actions only an editor needs, with their default keys, for an application to add to
// its table; EditorKeys then names them. Undo, redo, copy, cut and select all have the keys of desktop
// applications first, ctrl+z, ctrl+y, ctrl+c, ctrl+x and ctrl+a, and alt+z, alt+c and alt+a beside them.
// ActionEditorUndoZ, ctrl+z, is the second way of ActionEditorUndo and
// ActionEditorFindF, ctrl+f, that of ActionEditorFind, so a table that leaves out the first leaves out both. A
// user may give each of the others one more key.
func EditorActions() []Action {
	act := func(id ActionID, key string, help, explain TextID) Action {
		return Action{ID: id, Level: LevelCtrl, DefaultKeys: []string{key}, Help: help, Explain: explain, Rebind: RebindExtra}
	}
	both := func(id ActionID, key, second string, help, explain TextID) Action {
		a := act(id, key, help, explain)
		a.DefaultKeys = append(a.DefaultKeys, second)
		return a
	}
	actions := []Action{
		both(ActionEditorUndo, "ctrl+z", "alt+z", TextEditorUndo, TextExplainEditorUndo),
		{ID: ActionEditorUndoZ, Level: LevelCtrl, DefaultKeys: []string{"ctrl+z"}, Help: TextEditorUndo, Explain: TextExplainEditorUndo, SecondWayOf: ActionEditorUndo},
		act(ActionEditorRedo, "ctrl+y", TextEditorRedo, TextExplainEditorRedo),
		both(ActionEditorCopy, copyKey, "alt+c", TextKeyCopy, TextExplainEditorCopy),
		act(ActionEditorCut, "ctrl+x", TextEditorCut, TextExplainEditorCut),
		both(ActionEditorSelectAll, "ctrl+a", "alt+a", TextEditorSelectAll, TextExplainEditorSelectAll),
		act(ActionEditorWrap, "alt+w", TextLogWrap, TextExplainEditorWrap),
		act(ActionEditorNumbers, "alt+r", TextViewNumbers, TextExplainEditorNumbers),
		act(ActionEditorFind, "alt+s", TextKeySearch, TextExplainEditorFind),
		{ID: ActionEditorFindF, Level: LevelCtrl, DefaultKeys: []string{"ctrl+f"}, Help: TextKeySearch, Explain: TextExplainEditorFind, SecondWayOf: ActionEditorFind},
		act(ActionEditorNextMatch, "alt+g", TextLogNextMatch, TextExplainEditorNextMatch),
		act(ActionEditorPrevMatch, "alt+u", TextLogPrevMatch, TextExplainEditorPrevMatch),
		act(ActionEditorMatchCase, "alt+t", TextEditorMatchCase, TextExplainEditorMatchCase),
		act(ActionEditorRegexp, "alt+e", TextEditorRegexp, TextExplainEditorRegexp),
		act(ActionEditorInSelection, "alt+v", TextEditorInSelection, TextExplainEditorInSelection),
		act(ActionEditorReplace, "alt+x", TextEditorReplace, TextExplainEditorReplace),
		act(ActionEditorReplaceAll, "alt+y", TextEditorReplaceAll, TextExplainEditorReplaceAll),
	}
	// The second ways take the icons of their first, and an action no icon fits has none.
	icons := map[ActionID]IconName{ActionEditorUndo: "skip-back", ActionEditorRedo: "skip-forward", ActionEditorCopy: "copy",
		ActionEditorWrap: "list", ActionEditorNumbers: "layout-list", ActionEditorFind: "search",
		ActionEditorNextMatch: "sort-descending", ActionEditorPrevMatch: "sort-ascending", ActionEditorRegexp: "code",
		ActionEditorReplace: "replace", ActionEditorReplaceAll: "replace"}
	for i := range actions {
		actions[i].IconName = icons[actions[i].ID]
	}
	return actions
}

// EditorFormatActions are the actions of the formatted display of an editor, for the table of an application that names
// them in EditorKeys.
func EditorFormatActions() []Action {
	return []Action{{ID: ActionEditorFormatted, Level: LevelCtrl, DefaultKeys: []string{"alt+m"}, Help: TextEditorFormatted,
		Explain: TextExplainEditorFormatted, Rebind: RebindExtra, IconName: "eye"}}
}

// EditorKeys are the actions of the key table an editor reads. EditorActions defines those that are specific to
// it. The keys that move the cursor, select and delete are fixed, as in a text field, and no entry here.
type EditorKeys struct {
	Undo, Redo, Copy, Cut, SelectAll ActionID
	// Indent and Outdent are the application's actions on tab and shift+tab. Indent puts Indent of the spec at
	// the cursor, or before every line of a selection; Outdent takes it away again.
	Indent, Outdent ActionID
	// Wrap and Numbers switch the wrapping of long lines and the column of line numbers.
	Wrap, Numbers ActionID
	// Save asks the application to save, such as ActionSave. It is optional; without it the editor has no such
	// button.
	Save ActionID
	// Find opens the search, and Back, the application's action on esc, closes it. NextMatch and PrevMatch jump
	// between the matches, MatchCase, Regexp and InSelection switch how and where it looks, and Replace and
	// ReplaceAll put the replacement in. They come together; without Find the editor has no search.
	Find, Back, NextMatch, PrevMatch, MatchCase, Regexp, InSelection, Replace, ReplaceAll ActionID
	// Formatted switches the formatted display of a Markdown text. It is optional; without it only
	// Editor.SetFormatted does.
	Formatted ActionID
}

// EditorSpec is what an editor holds and the keys it reads.
type EditorSpec struct {
	Keys EditorKeys
	// MaxBytes is the largest text the editor holds. Zero takes EditorDefaultBytes; EditorMaxBytes is the most.
	MaxBytes int
	// TabWidth is how many cells every tab takes, wherever it stands in its line. Zero takes
	// EditorDefaultTabWidth.
	TabWidth int
	// Indent is what the indent key inserts, tabs or spaces only. Empty is one tab.
	Indent string
	// Wrap and Numbers are the start state of the two switches.
	Wrap, Numbers bool
	// Lists continues, indents and numbers Markdown lists.
	Lists bool
	// Highlight returns the sections of a text as TextView.SetText takes them, such as highlight.Highlight with
	// a file name. Recolor runs it outside of the editor. Nil leaves the text plain. TextSpan.Masked has no
	// effect: an editor shows its whole text.
	Highlight func(text string) [][]TextSpan
	// HighlightParts is Highlight in parts, such as highlight.Parts with a file name, for texts that take a while: the
	// colours show from the start of the text on as they are found, and an edit ends the run. Only one of the two is set.
	HighlightParts HighlightParts
	// Formatted is the start state of the formatted display, for a Markdown text: every block is drawn as a
	// MarkdownView draws it, and only the one with the cursor, or all a selection touches, show their source. Recolor
	// splits the text into blocks outside of the editor; until then, and where it was edited since, it shows its source.
	Formatted bool
	// MaxFormatBytes is the largest text that is formatted. Zero takes MarkdownDefaultBytes; MarkdownMaxBytes is the
	// most. A larger text shows its source, and the status row says so.
	MaxFormatBytes int
	// HighlightCode returns the sections of the text of a formatted code block, as MarkdownViewSpec.Highlight does. Nil
	// leaves it plain.
	HighlightCode func(name, text string) [][]TextSpan
}

// EditorResult is what a key press, a click or a paste asks of the application.
type EditorResult struct {
	// Changed says that the text is not what it was.
	Changed bool
	// Copy says that Text goes to the clipboard, the bytes of the text as they are.
	Copy bool
	Text string
	// Paste says that the user pressed ctrl+v: the application hands Editor.Paste a text, which by default is
	// Text, what was copied last in the application (Keymap.Copied).
	Paste bool
	// Save says that the user asked to save: Snapshot gives what to save.
	Save bool
	// Err says why a change was refused, ErrEditorTooLarge. The text is then as before.
	Err error
}

// Editor edits a text of many lines and keeps every byte it does not edit. The application loads and saves
// the text and owns the clipboard; the editor only asks for both through EditorResult.
//
// The text is foreign content: control characters, direction marks and invalid UTF-8 are drawn as visible
// escapes, and the editor cannot be told otherwise.
type Editor struct {
	spec EditorSpec
	keys *Keymap
	text Translator

	m        *editorModel
	tab      string
	readOnly bool
	wrap     bool
	numbers  bool
	blurred  bool

	colors editorColors
	search editorSearch
	format editorFormat

	// top is the first shown row: its line and the bytes from there to the row. follow brings the cursor into
	// view at the next drawing, which the wheel does not ask for.
	topLine, topByte int
	topAt            markdownPlace // of a formatted block, which topLine starts
	follow           bool
	// The horizontal place without wrapping: the line of the cursor starts at leftByte bytes from its start,
	// every other line at shift cells.
	leftLine, leftByte, shift int

	// goal is the column that up and down keep to.
	goal editorGoal

	dragging     bool
	dragX, dragY int
	origin       Rect

	// firstButton is the first button of the status row where not all fit, and nextButton the one that the sign
	// for the others leads to.
	firstButton, nextButton int

	// What the last drawing found.
	body, room int
	// num and mark are the columns of the line numbers and of the marks of the matches.
	num, mark int
	plain     bool
	block     editorBlock
	above     editorRowsAbove
}

// NewEditor checks spec and returns an editor with an empty text. It rejects a negative or too large limit or
// tab width, an indent of anything but tabs and spaces, a missing key, a key that names no action of keys and
// one that two entries share.
func NewEditor(spec EditorSpec, keys *Keymap, text Translator) (*Editor, error) {
	if keys == nil || text == nil {
		return nil, errors.New("the editor needs a key table and a translator")
	}
	m, err := newEditorModel(spec.MaxBytes)
	errs := []error{err}
	if spec.TabWidth < 0 || spec.TabWidth > EditorMaxTabWidth {
		errs = append(errs, fmt.Errorf("editor: the tab width is %d; it must be from 0 to %d", spec.TabWidth, EditorMaxTabWidth))
	}
	if strings.Trim(spec.Indent, " \t") != "" {
		errs = append(errs, fmt.Errorf("editor: the indent %q holds more than tabs and spaces", spec.Indent))
	}
	if spec.Highlight != nil && spec.HighlightParts != nil {
		errs = append(errs, errors.New("editor: Highlight and HighlightParts are both set"))
	}
	if spec.MaxFormatBytes < 0 || spec.MaxFormatBytes > MarkdownMaxBytes {
		errs = append(errs, fmt.Errorf("editor: the limit of the formatted display is %d bytes; it must be from 0 to %d", spec.MaxFormatBytes, MarkdownMaxBytes))
	}
	k := spec.Keys
	search := k.Find != ""
	errs = append(errs, checkKeys("editor", keys, []namedKey{
		{"undo", k.Undo, true}, {"redo", k.Redo, true}, {"copy", k.Copy, true}, {"cut", k.Cut, true},
		{"select all", k.SelectAll, true}, {"indent", k.Indent, true}, {"outdent", k.Outdent, true},
		{"wrap", k.Wrap, true}, {"numbers", k.Numbers, true}, {"save", k.Save, false},
		{"find", k.Find, false}, {"back", k.Back, search}, {"next match", k.NextMatch, search}, {"previous match", k.PrevMatch, search},
		{"match case", k.MatchCase, search}, {"regular expression", k.Regexp, search}, {"in selection", k.InSelection, search},
		{"replace", k.Replace, search}, {"replace all", k.ReplaceAll, search}, {"formatted", k.Formatted, false},
	})...)
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	if spec.TabWidth == 0 {
		spec.TabWidth = EditorDefaultTabWidth
	}
	if spec.Indent == "" {
		spec.Indent = "\t"
	}
	if spec.MaxFormatBytes == 0 {
		spec.MaxFormatBytes = MarkdownDefaultBytes
	}
	e := &Editor{spec: spec, keys: keys, text: text, m: m, tab: strings.Repeat(" ", spec.TabWidth),
		wrap: spec.Wrap, numbers: spec.Numbers, body: 23, room: 80}
	e.format.on = spec.Formatted
	m.swapping = e.swapping
	return e, nil
}

// Load replaces the text, which then counts as saved, forgets the history and puts the cursor at the start. A
// text over the limit is refused with ErrEditorTooLarge, and the editor keeps what it has.
func (e *Editor) Load(text string) error {
	if err := e.m.load(text); err != nil {
		return err
	}
	e.colors.stop()
	e.colors.lines, e.colors.err, e.colors.edited, e.colors.pausing = nil, nil, false, false
	e.topLine, e.topByte, e.leftLine, e.leftByte, e.shift = 0, 0, 0, 0, 0
	e.topAt = markdownPlace{}
	e.format.load()
	e.goal, e.dragging, e.follow = editorGoal{}, false, true
	e.search.inSelection = false
	e.search.changed()
	return nil
}

// Snapshot is the text as it is now and its revision, for the application to save. Undo comes back to exactly
// this text, whatever is typed after it.
func (e *Editor) Snapshot() (text string, revision uint64) { return e.m.snapshot() }

// MarkSaved says that the text of revision was saved. Text typed while it was being saved stays modified.
func (e *Editor) MarkSaved(revision uint64) { e.m.markSaved(revision) }

// Modified reports whether the text differs from the one loaded or saved last; undo and redo lead back to it.
func (e *Editor) Modified() bool { return e.m.modified() }

// Position is the line and the column of the cursor, both from 1. A column is a Unicode code point.
func (e *Editor) Position() (line, column int) {
	return e.m.text.lineAt(e.m.sel.head) + 1, e.m.text.column(e.m.sel.head) + 1
}

// SetReadOnly refuses every change of the text while on is true. The cursor, the selection and copying stay.
func (e *Editor) SetReadOnly(on bool) { e.readOnly = on }

// Selected reports whether text is selected, which ctrl+c then copies.
func (e *Editor) Selected() bool { from, to := e.m.sel.span(); return from != to }

// ReadOnly reports whether the editor refuses changes.
func (e *Editor) ReadOnly() bool { return e.readOnly }

// Wrapping and LineNumbers report the state of the two switches.
func (e *Editor) Wrapping() bool    { return e.wrap }
func (e *Editor) LineNumbers() bool { return e.numbers }

// SetFocused says whether the editor has the focus; without it no cursor is drawn. It starts with the focus.
func (e *Editor) SetFocused(on bool) { e.blurred = !on }

// Input is the input focus the editor reads keys in: text, or navigation while it is read-only and no field of
// the search has the focus.
func (e *Editor) Input() InputFocus {
	if e.readOnly && e.field() == editorInText {
		return InputNavigation
	}
	return InputText
}

// Update handles a key while the editor has the focus. handled is false for a key the editor leaves to the
// application, such as back without an open search, which leads out of the editor since tab indents, and in a
// read-only editor every key that would change the text.
func (e *Editor) Update(msg tea.KeyPressMsg) (result EditorResult, handled bool) {
	k := e.spec.Keys
	for _, id := range []ActionID{k.Undo, k.Redo, k.Copy, k.Cut, k.SelectAll, k.Indent, k.Outdent, k.Wrap, k.Numbers, k.Save,
		k.Find, k.Back, k.NextMatch, k.PrevMatch, k.MatchCase, k.Regexp, k.InSelection, k.Replace, k.ReplaceAll, k.Formatted} {
		if e.field() != editorInText && isDesktopKey(KeyName(msg)) {
			break // it belongs to the field
		}
		if id == k.Copy && KeyName(msg) == copyKey && !e.Selected() {
			continue // nothing to copy: the key is the application's
		}
		for _, way := range e.keys.ways(id) {
			if id != "" && e.keys.Is(msg, way, e.Input()) {
				return e.Act(id)
			}
		}
	}
	if KeyName(msg) == pasteKey {
		if e.readOnly && e.field() == editorInText {
			return EditorResult{}, false
		}
		return EditorResult{Paste: true, Text: e.keys.Copied()}, true
	}
	if e.field() != editorInText {
		return e.fieldKey(msg)
	}
	if key, ok := editorKeyOf(msg); ok {
		switch {
		case key.newLine:
			return e.edit(e.breakLine)
		case key.delete:
			return e.edit(func() error { e.m.remove(e.target(key.move)); return nil })
		}
		e.moveCursor(key)
		return EditorResult{}, true
	}
	if msg.Text != "" && msg.Mod&^tea.ModShift == 0 {
		return e.edit(func() error { return e.m.typed(msg.Text) })
	}
	return EditorResult{}, false
}

// Paste puts pasted text in place of the selection, as one step, or into the field of the search that has the
// focus. In the text its line breaks become those of the text, and nothing else in it changes. Over the
// limit it is refused whole with ErrEditorTooLarge.
func (e *Editor) Paste(text string) (result EditorResult, handled bool) {
	if text == "" {
		return EditorResult{}, false
	}
	if line := e.fieldLine(); line != nil {
		if line.insert(text) {
			e.fieldChanged()
		}
		return EditorResult{}, true
	}
	return e.edit(func() error { return e.m.insert(text) })
}

// Act runs one of the editor keys as its key does, for a click or a command that stands for the key.
func (e *Editor) Act(id ActionID) (result EditorResult, handled bool) {
	k := e.spec.Keys
	if id == "" {
		return EditorResult{}, false
	}
	if slices.Contains([]ActionID{k.Undo, k.Find}, e.keys.firstWay(id)) {
		id = e.keys.firstWay(id)
	}
	switch id {
	case k.Undo:
		return e.edit(func() error { e.m.undo(); return nil })
	case k.Redo:
		return e.edit(func() error { e.m.redo(); return nil })
	case k.Copy:
		text := e.m.selected()
		if text != "" {
			e.keys.KeepCopy(text)
		}
		return EditorResult{Copy: text != "", Text: text}, true
	case k.Cut:
		text := e.m.selected()
		if text == "" {
			return EditorResult{}, !e.readOnly
		}
		result, handled = e.edit(func() error { return e.m.insert("") })
		if handled {
			result.Copy, result.Text = true, text
			e.keys.KeepCopy(text)
		}
		return result, handled
	case k.SelectAll:
		e.goal = editorGoal{}
		e.m.choose(0, e.m.text.size)
	case k.Indent, k.Outdent:
		switch {
		case e.field() != editorInText:
			e.otherField()
			return EditorResult{}, true
		case id == k.Indent:
			return e.edit(e.indent)
		}
		return e.edit(e.outdent)
	case k.Wrap:
		e.wrap = !e.wrap
		e.goal, e.follow = editorGoal{}, true
	case k.Numbers:
		e.numbers = !e.numbers
		e.follow = true
	case k.Formatted:
		e.SetFormatted(!e.format.on)
	case k.Save:
		return EditorResult{Save: true}, true
	default:
		return e.searchAct(id)
	}
	return EditorResult{}, true
}

// Click handles a click on a button of the status row or a field of the search, as the MouseMap of the targets
// of View reports it: a button does what its key does, the sign for the buttons that do not fit shows the next
// ones, and a field takes the focus. Mouse handles the clicks on the text.
func (e *Editor) Click(r MouseResult) (result EditorResult, handled bool) {
	if !r.Handled {
		return EditorResult{}, false
	}
	switch r.Item {
	case editorMoreButtons:
		e.firstButton = e.nextButton
		return EditorResult{}, true
	case editorFindItem:
		e.search.field = editorInFind
		return EditorResult{}, true
	case editorReplaceItem:
		e.search.field = editorInReplace
		return EditorResult{}, true
	}
	return e.Act(r.Action)
}

// edit runs a change of the text and reports what came of it.
func (e *Editor) edit(change func() error) (EditorResult, bool) {
	if e.readOnly {
		return EditorResult{}, false
	}
	was := e.m.revision()
	e.goal, e.dragging, e.follow = editorGoal{}, false, true
	e.colors.splices = 0
	e.search.seek, e.search.note = editorSeek{}, ""
	err := change()
	return EditorResult{Changed: e.m.revision() != was, Err: err}, true
}

// breakLine starts a new line with the white space the line of the cursor starts with.
func (e *Editor) breakLine() error {
	if e.spec.Lists {
		if done, err := e.listBreak(); done {
			return err
		}
	}
	from, _ := e.m.sel.span()
	start := e.m.text.lineStart(e.m.text.lineAt(from))
	return e.m.insert("\n" + e.leadingSpace(start, from))
}

// leadingSpace is the tabs and spaces from start on, up to end at most.
func (e *Editor) leadingSpace(start, end int) string {
	const most = 1024
	s := e.m.text.slice(start, min(end, start+most))
	return s[:len(s)-len(strings.TrimLeft(s, " \t"))]
}

// selectedLines are the first and the last line the selection touches; a line it only reaches the start of
// is not among them.
func (e *Editor) selectedLines() (first, last int) {
	from, to := e.m.sel.span()
	first, last = e.m.text.lineAt(from), e.m.text.lineAt(to)
	if last > first && e.m.text.lineStart(last) == to {
		last--
	}
	return first, last
}

// indent puts the indent at the cursor or before every line of the selection that is not empty.
func (e *Editor) indent() error {
	if e.spec.Lists {
		if done, err := e.listShift(false); done {
			return err
		}
	}
	if from, to := e.m.sel.span(); from == to {
		return e.m.insert(e.spec.Indent)
	}
	var all []editorReplacement
	e.eachSelectedLine(func(start int, line string) {
		if line != "" {
			all = append(all, editorReplacement{start, start, e.spec.Indent})
		}
	})
	return e.m.replaceAll(slices.Values(all))
}

// outdent takes one indent, a tab or as many spaces as either is wide, from the start of every line of the
// selection or of the line of the cursor.
func (e *Editor) outdent() error {
	if e.spec.Lists {
		if done, err := e.listShift(true); done {
			return err
		}
	}
	var all []editorReplacement
	e.eachSelectedLine(func(start int, line string) {
		if n := e.outdentWidth(line); n > 0 {
			all = append(all, editorReplacement{start, start + n, ""})
		}
	})
	return e.m.replaceAll(slices.Values(all))
}

// outdentWidth is how many bytes one outdent takes from the start of line.
func (e *Editor) outdentWidth(line string) int {
	if strings.HasPrefix(line, "\t") {
		return 1
	}
	most := e.spec.TabWidth
	if e.spec.Indent[0] == ' ' {
		most = len(e.spec.Indent)
	}
	n := 0
	for n < min(most, len(line)) && line[n] == ' ' {
		n++
	}
	return n
}

// eachSelectedLine calls f with the start and the first bytes of every line of selectedLines, in one pass over
// the text.
func (e *Editor) eachSelectedLine(f func(start int, line string)) {
	first, last := e.selectedLines()
	start := e.m.text.lineStart(first)
	rest := e.m.text.slice(start, e.m.text.lineEnd(last))
	for range last - first + 1 {
		line, after, _ := strings.Cut(rest, "\n")
		f(start, strings.TrimSuffix(line, "\r"))
		start += len(rest) - len(after)
		rest = after
	}
}

// target is where move leads from the cursor, for the moves within the text itself.
func (e *Editor) target(move editorMove) int {
	t, head := e.m.text, e.m.sel.head
	switch move {
	case moveLeft:
		return t.prev(head)
	case moveRight:
		return t.next(head)
	case moveWordLeft:
		return t.wordLeft(head)
	case moveWordRight:
		return t.wordRight(head)
	case moveLineStart:
		return t.lineStart(t.lineAt(head))
	case moveLineEnd:
		return t.lineEnd(t.lineAt(head))
	case moveTextStart:
		return 0
	case moveTextEnd:
		return t.size
	}
	return head
}

// moveCursor runs a key that moves the cursor.
func (e *Editor) moveCursor(key editorKey) {
	e.reshape(-1)
	e.dragging, e.follow = false, true
	e.search.seek, e.search.note = editorSeek{}, ""
	page := max(e.body-1, 1)
	switch key.move {
	case moveUp:
		e.vertical(-1, key.extend)
		return
	case moveDown:
		e.vertical(1, key.extend)
		return
	case movePageUp:
		e.scroll(-page)
		e.vertical(-page, key.extend)
		return
	case movePageDown:
		e.scroll(page)
		e.vertical(page, key.extend)
		return
	}
	e.goal = editorGoal{}
	to := e.target(key.move)
	// Without shift a selection gives way to its end on the side of the arrow.
	if from, end := e.m.sel.span(); from != end && !key.extend {
		switch key.move {
		case moveLeft:
			to = from
		case moveRight:
			to = end
		}
	}
	e.m.move(to, key.extend)
}

// Hints are the keys of the editor for a key line.
func (e *Editor) Hints() []Hint {
	k := e.spec.Keys
	hints := e.searchHints()
	if e.field() != editorInText {
		return hints
	}
	if k.Save != "" {
		hints = append(hints, Hint{Action: k.Save, Label: TextKeySave})
	}
	if !e.readOnly {
		hints = append(hints, Hint{Action: k.Undo, Label: TextEditorUndo, Priority: 1}, Hint{Action: k.Redo, Label: TextEditorRedo, Priority: 2})
	}
	hints = append(hints, Hint{Action: k.Copy, Label: TextKeyCopy, Priority: 1})
	if !e.readOnly {
		hints = append(hints, Hint{Action: k.Cut, Label: TextEditorCut, Priority: 1})
	}
	hints = append(hints, Hint{Action: k.SelectAll, Label: TextEditorSelectAll, Priority: 3})
	if !e.readOnly {
		hints = append(hints, Hint{Action: k.Indent, Label: TextEditorIndent, Priority: 3}, Hint{Action: k.Outdent, Label: TextEditorOutdent, Priority: 3})
	}
	if k.Formatted != "" {
		hints = append(hints, Hint{Action: k.Formatted, Label: TextEditorFormatted, Priority: 2})
	}
	return append(hints, Hint{Action: k.Wrap, Label: TextLogWrap, Priority: 2}, Hint{Action: k.Numbers, Label: TextViewNumbers, Priority: 3})
}
