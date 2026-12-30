package main

import (
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
)

func viewBlocks(m *model) (map[tui.TabID]block, error) {
	text, err := newTextBlock(m)
	if err != nil {
		return nil, err
	}
	editor, err := newEditorBlock(m)
	if err != nil {
		return nil, err
	}
	markdown, err := newMarkdownBlock(m)
	if err != nil {
		return nil, err
	}
	formatted, err := newFormattedBlock(m)
	if err != nil {
		return nil, err
	}
	log, err := newLogBlock(m)
	if err != nil {
		return nil, err
	}
	chat, err := newChatBlock(m)
	if err != nil {
		return nil, err
	}
	doctor, err := newDoctorBlock(m)
	if err != nil {
		return nil, err
	}
	docs, err := newDocsBlock(m)
	if err != nil {
		return nil, err
	}
	return map[tui.TabID]block{"docs": docs, "text": text, "editor": editor, "markdown": markdown, "formatted": formatted, "log": log, "chat": chat, "doctor": doctor}, nil
}

// note draws the explanation above a block where the room allows it, and returns the lines.
func (m *model) note(id tui.TextID, room tui.Rect) []string {
	if room.Height < 16 {
		return nil
	}
	return append(m.paragraph(id, room.Width), "")
}

// underNote adds the view drawn under the lines already there.
func underNote(lines []string, view string, ts []tui.Target) ([]string, []tui.Target) {
	return append(lines, strings.Split(view, "\n")...), tui.OffsetTargets(ts, 0, len(lines))
}

// reveal asks before it uncovers a masked section. The kit only asks; the workbench decides and chooses to
// ask, since what is uncovered stays on the screen and in what a bystander sees, and hiding needs no question.
func (b *textBlock) openReveal(m *model) {
	d, err := tui.NewDialog(tui.DialogSpec{
		Title:        textRevealTitle,
		Question:     m.text.Lookup(textRevealQuestion),
		Consequence:  m.text.Lookup(textRevealConsequence),
		Answers:      []tui.Answer{{Action: actYes, Label: tui.TextKeyYes}, {Action: actNo, Label: tui.TextKeyNo}},
		Default:      actNo,
		Keys:         dialogKeys(false),
		CloseOutside: actNo,
	}, m.pageKeys(), m.text)
	m.open(d, err, m.confirmed(func() {
		b.view.SetRevealed(true)
		m.say(tui.MessageStatus, m.text.Lookup(textRevealDone))
	}))
}
