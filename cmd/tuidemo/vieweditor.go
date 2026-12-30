package main

import (
	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/highlight"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// editorBlock is an Editor of an invented text: the sample configuration or, shown formatted, the sample plan.
// Saving keeps the text in the memory of the program, and a switch of the language builds the editor again with the
// text saved last.
type editorBlock struct {
	m      *model
	note   tui.TextID
	saved  *string // in the model, so it outlasts the block
	editor *tui.Editor
	cmd    tea.Cmd // what the last key, click or action asked of the terminal, see model.editorCmd
}

func newEditorBlock(m *model) (*editorBlock, error) {
	if m.edited == nil {
		text := sampleConfig
		m.edited = &text
	}
	return newEditorOf(m, "editor", textNoteViewEditor, m.edited, tui.EditorSpec{
		Numbers: true, Highlight: func(text string) [][]tui.TextSpan { return highlight.Highlight("sample.yaml", text) },
	})
}

// newFormattedBlock is the editor of the sample plan, which starts with the formatted display.
func newFormattedBlock(m *model) (*editorBlock, error) {
	if m.written == nil {
		text := samplePlan
		m.written = &text
	}
	return newEditorOf(m, "formatted", textNoteViewFormatted, m.written, tui.EditorSpec{
		Keys: tui.EditorKeys{Formatted: tui.ActionEditorFormatted}, Wrap: true, Formatted: true, HighlightCode: highlight.Highlight,
	})
}

// newEditorOf builds the editor of a tab with what spec sets beside the keys and the list help of every editor here.
func newEditorOf(m *model, tab tui.TabID, note tui.TextID, saved *string, spec tui.EditorSpec) (*editorBlock, error) {
	spec.Keys = tui.EditorKeys{Undo: tui.ActionEditorUndo, Redo: tui.ActionEditorRedo, Copy: tui.ActionEditorCopy, Cut: tui.ActionEditorCut,
		SelectAll: tui.ActionEditorSelectAll, Indent: actZoneNext, Outdent: actZonePrev, Wrap: tui.ActionEditorWrap,
		Numbers: tui.ActionEditorNumbers, Save: tui.ActionSave, Find: tui.ActionEditorFind, Back: actBack,
		NextMatch: tui.ActionEditorNextMatch, PrevMatch: tui.ActionEditorPrevMatch, MatchCase: tui.ActionEditorMatchCase,
		Regexp: tui.ActionEditorRegexp, InSelection: tui.ActionEditorInSelection, Replace: tui.ActionEditorReplace,
		ReplaceAll: tui.ActionEditorReplaceAll, Formatted: spec.Keys.Formatted}
	spec.Indent, spec.Lists = "  ", true
	editor, err := tui.NewEditor(spec, m.tabKeys("views", tab), m.text)
	if err != nil {
		return nil, err
	}
	if err := editor.Load(*saved); err != nil {
		return nil, err
	}
	return &editorBlock{m: m, note: note, saved: saved, editor: editor}, nil
}

// took runs what the editor asked of the application.
func (b *editorBlock) took(res tui.EditorResult) {
	m := b.m
	status := func(text string) { m.say(tui.MessageStatus, text) }
	switch {
	case res.Err != nil:
		m.say(tui.MessageError, res.Err.Error())
	case res.Paste:
		pasted, _ := b.editor.Paste(res.Text)
		b.took(pasted)
	case res.Copy:
		b.cmd = tea.SetClipboard(res.Text)
		status(m.text.Lookup(tui.TextCopyHandedOver))
	case res.Save:
		text, revision := b.editor.Snapshot()
		*b.saved = text
		b.editor.MarkSaved(revision)
		status(m.text.Lookup(textEditorSaved, len(text)))
	}
}

func (m *model) editor() *editorBlock { return m.editorOf("editor") }

func (m *model) editorOf(tab tui.TabID) *editorBlock {
	b, _ := m.blocks[blockKey{"views", tab}].(*editorBlock)
	return b
}

// editors are the editor blocks built so far.
func (m *model) editors() []*editorBlock {
	var out []*editorBlock
	for _, tab := range []tui.TabID{"editor", "formatted"} {
		if b := m.editorOf(tab); b != nil {
			out = append(out, b)
		}
	}
	return out
}

// editorCmd takes the commands the editors left and those that colour, search and split their texts anew.
func (m *model) editorCmd() tea.Cmd {
	var cmds []tea.Cmd
	for _, b := range m.editors() {
		cmds = append(cmds, b.cmd, b.editor.Recolor())
		b.cmd = nil
	}
	return tea.Batch(cmds...)
}

// editorMouse gives a mouse event on the text of the open editor to it and reports whether it was one.
func (m *model) editorMouse(msg tea.MouseMsg) bool {
	b, ok := m.live().(*editorBlock)
	if !ok || !b.editor.Mouse(m.mouse, msg) {
		return false
	}
	m.zone = tui.ZoneRows
	return true
}

func (b *editorBlock) zones() []tui.FocusZone             { return []tui.FocusZone{tui.ZoneRows} }
func (b *editorBlock) focus(zone tui.FocusZone)           { b.editor.SetFocused(zone == tui.ZoneRows) }
func (b *editorBlock) input(tui.FocusZone) tui.InputFocus { return b.editor.Input() }
func (b *editorBlock) wheel(res tui.MouseResult)          { b.editor.Wheel(res.WheelSteps) }
func (b *editorBlock) hints(tui.FocusZone) []tui.Hint     { return b.editor.Hints() }

func (b *editorBlock) paste(text string) {
	res, _ := b.editor.Paste(text)
	b.took(res)
}

func (b *editorBlock) key(_ *model, msg tea.KeyPressMsg) bool {
	res, handled := b.editor.Update(msg)
	b.took(res)
	return handled
}

func (b *editorBlock) click(_ *model, res tui.MouseResult) {
	r, _ := b.editor.Click(res)
	b.took(r)
}

func (b *editorBlock) act(m *model, action tui.ActionID) bool {
	if m.zone != tui.ZoneRows {
		return false
	}
	res, handled := b.editor.Act(action)
	b.took(res)
	return handled
}

func (b *editorBlock) draw(m *model, room tui.Rect) ([]string, []tui.Target) {
	lines := m.note(b.note, room)
	view, ts := b.editor.View(m.styles, room.Width, max(room.Height-len(lines), 0))
	return underNote(lines, view, ts)
}
