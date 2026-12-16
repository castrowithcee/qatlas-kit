package main

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// docsBlock is a DocTabs line over invented documents. It runs what the line asks for, and asks itself before
// it closes a document with unsaved changes.
type docsBlock struct {
	line *tui.DocTabs
	tabs []tui.DocTab
	// closing is the document the open question is about.
	closing tui.DocTabID
}

func newDocsBlock(m *model) (*docsBlock, error) {
	line, err := tui.NewDocTabs(tui.DocTabsKeys{Prev: actDocPrev, Next: actDocNext, MoveLeft: actDocLeft, MoveRight: actDocRight,
		Close: actDocClose, Choose: actDocChoose, Choice: tui.ListKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown,
			First: actFirst, Last: actLast, Left: actLeft, Right: actRight, Enter: actEnter, Back: actBack}, CloseOutside: true}, m.tabKeys("views", "docs"), m.text)
	if err != nil {
		return nil, err
	}
	b := &docsBlock{line: line, tabs: sampleDocs()}
	return b, line.Set(b.tabs, b.tabs[0].ID)
}

// run does what the line asks for.
func (b *docsBlock) run(m *model, req tui.DocTabRequest) {
	at := slices.IndexFunc(b.tabs, func(t tui.DocTab) bool { return t.ID == req.ID })
	active := b.line.Active()
	switch {
	case at < 0:
	case req.Kind == tui.DocTabOpen:
		active = req.ID
	case req.Kind == tui.DocTabMove:
		tab := b.tabs[at]
		b.tabs = slices.Insert(slices.Delete(b.tabs, at, at+1), req.To, tab)
	case req.Kind == tui.DocTabClose:
		if b.tabs[at].Changed {
			b.ask(m, b.tabs[at])
			return
		}
		active = b.line.After(req.ID)
		b.tabs = slices.Delete(b.tabs, at, at+1)
	}
	if err := b.line.Set(b.tabs, active); err != nil {
		m.message = &tui.Message{Kind: tui.MessageError, Text: err.Error()}
	}
	if b.line.ChoiceOpen() && m.kind != kindDocChoice {
		m.show(docModal{b, m}, nil, kindDocChoice, tui.InputText)
	}
}

// ask opens the question before a changed document closes; it takes the place of the open choice.
func (b *docsBlock) ask(m *model, tab tui.DocTab) {
	b.closing = tab.ID
	b.line.CloseChoice()
	d, err := tui.NewDialog(tui.DialogSpec{
		Title:       textDocCloseTitle,
		Question:    m.text.Lookup(textDocCloseQuestion, tab.Title),
		Consequence: m.text.Lookup(textDocCloseConsequence),
		Answers:     []tui.Answer{{Action: actYes, Label: tui.TextKeyDiscard}, {Action: actNo, Label: tui.TextKeyNo}},
		Default:     actNo,
		Danger:      actYes,
		Keys:        dialogKeys(false),
	}, m.pageKeys(), m.text)
	if err != nil {
		m.show(nil, err, 0, 0)
		return
	}
	m.dialog = d
	m.show(d, nil, kindDocClose, d.Input())
}

// closeDoc takes the answer of the question: only yes closes the document.
func (m *model) closeDoc(act tui.ActionID) {
	m.closeModal()
	b, ok := m.live().(*docsBlock)
	if !ok || act != actYes {
		m.cancelled()
		return
	}
	for i := range b.tabs {
		if b.tabs[i].ID == b.closing {
			b.tabs[i].Changed = false
		}
	}
	b.run(m, tui.DocTabRequest{Kind: tui.DocTabClose, ID: b.closing})
}

func (b *docsBlock) zones() []tui.FocusZone             { return []tui.FocusZone{tui.ZoneDocTabs} }
func (b *docsBlock) focus(tui.FocusZone)                {}
func (b *docsBlock) input(tui.FocusZone) tui.InputFocus { return tui.InputNavigation }
func (b *docsBlock) paste(string)                       {}
func (b *docsBlock) wheel(res tui.MouseResult) {
	if req := b.line.Wheel(res.WheelSteps); req.Kind == tui.DocTabOpen {
		_ = b.line.Set(b.tabs, req.ID) // the line took these tabs before
	}
}

func (b *docsBlock) hints(tui.FocusZone) []tui.Hint {
	return append(b.line.Hints(), tui.Hint{Action: actReset, Label: textDocReset})
}

func (b *docsBlock) key(m *model, msg tea.KeyPressMsg) bool {
	for _, action := range []tui.ActionID{actLeft, actRight, actEnter, actReset} {
		if m.pageKeys().Is(msg, action, tui.InputNavigation) {
			return b.act(m, action)
		}
	}
	req, handled := b.line.Update(msg, tui.InputNavigation)
	b.run(m, req)
	return handled
}

func (b *docsBlock) click(m *model, res tui.MouseResult) {
	if res.Action != "" {
		b.act(m, res.Action)
		return
	}
	req, _ := b.line.Click(res)
	b.run(m, req)
}

// act lets left, right and enter stand for the keys of the line while it has the focus.
func (b *docsBlock) act(m *model, action tui.ActionID) bool {
	switch action {
	case actLeft:
		action = actDocPrev
	case actRight:
		action = actDocNext
	case actEnter:
		action = actDocChoose
	case actReset:
		b.tabs = sampleDocs()
		return b.line.Set(b.tabs, b.tabs[0].ID) == nil
	}
	req, handled := b.line.Act(action)
	b.run(m, req)
	return handled
}

func (b *docsBlock) draw(m *model, room tui.Rect) ([]string, []tui.Target) {
	lines := m.note(textNoteViewDocs, room)
	line, ts := b.line.View(m.styles, room.Width, m.zone == tui.ZoneDocTabs)
	lines, ts = underNote(lines, line, ts)
	lines = append(lines, "")
	for _, t := range b.tabs {
		if t.ID == b.line.Active() {
			lines = append(lines, m.styles.Render(tui.StyleTitle, tui.Escape(t.Title)),
				m.styles.Render(tui.StyleHint, tui.Escape(t.Origin+": /"+strings.Join(append(slices.Clone(t.Path), t.Title), "/"))))
		}
	}
	return lines, ts
}

// docModal stands for the open choice of the documents as the modal of the workbench, as logModal does.
type docModal struct {
	b *docsBlock
	m *model
}

func (p docModal) done(req tui.DocTabRequest) (tui.ActionID, bool) {
	p.b.run(p.m, req)
	if p.b.line.ChoiceOpen() || p.m.kind != kindDocChoice {
		return "", true
	}
	return actBack, true
}

func (p docModal) Update(msg tea.KeyPressMsg) (tui.ActionID, bool) {
	req, _ := p.b.line.Update(msg, tui.InputText)
	return p.done(req)
}

func (p docModal) Click(r tui.MouseResult) (tui.ActionID, bool) {
	req, _ := p.b.line.Click(r)
	return p.done(req)
}

func (p docModal) Wheel(steps int) { p.b.line.Wheel(steps) }
func (p docModal) Overlay(s tui.Styles, screen string, w, h int, room tui.Rect) (string, []tui.Target, bool) {
	return p.b.line.Overlay(s, screen, w, h, room)
}
func (p docModal) View(s tui.Styles, w, h int) (string, []tui.Target) {
	return p.b.line.ChoiceView(s, w, h)
}
func (p docModal) Hints() []tui.Hint { return p.b.line.Hints() }
