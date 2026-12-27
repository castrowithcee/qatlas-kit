package main

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/snippets/snippetmanage"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// snippetsBlock is the management of package snippetmanage as a page of the settings. It is made and read when the tab
// comes into view and closed when it goes, see model.snippetsCmd.
type snippetsBlock struct {
	panel *snippetmanage.Panel
	// folder is the folder the manager of the panel works on, for tests to shorten the slow address.
	folder  *demoFolder
	visible bool
	err     error
}

// snippetsKey is the place of the block.
var snippetsKey = blockKey{"settings", "snippets"}

func (m *model) snippetsTab() *snippetsBlock {
	b, _ := m.blocks[snippetsKey].(*snippetsBlock)
	return b
}

// newPanel builds the management over the sources the picker offers.
func (m *model) newPanel(b *snippetsBlock) error {
	if m.sources == nil {
		sources, err := newSnippetSources()
		if err != nil {
			return err
		}
		m.sources = sources
	}
	folder := m.sources.folder
	manager, err := snippetsource.New(folder, snippetsource.Options{Own: "mine",
		Provided: []snippetsource.Provided{{Name: "orchard", Address: addressOrchard}}})
	if err != nil {
		return err
	}
	// The picker reads the sources anew each time it opens, so Spec.Changed has nothing to do here.
	panel, err := snippetmanage.New(snippetmanage.Spec{Keys: snippetmanage.Keys{Form: formKeys(), Confirm: actYes, Cancel: actNo},
		Manager: manager}, m.tabKeys("settings", "snippets"), m.text)
	b.panel, b.folder = panel, folder
	return err
}

// snippetsCmd starts the management when its tab comes into view, closes it when the tab goes and returns the commands
// the last input started.
func (m *model) snippetsCmd() tea.Cmd {
	b := m.snippetsTab()
	if b == nil {
		return nil
	}
	if visible := m.live() == block(b); visible != b.visible {
		b.visible = visible
		switch {
		case !visible && b.panel != nil:
			b.panel.Close()
		case visible && b.panel == nil:
			if b.err = m.newPanel(b); b.err == nil {
				return b.panel.Start()
			}
		case visible:
			return b.panel.Start()
		}
	}
	if b.panel == nil {
		return nil
	}
	return b.panel.TakeCmd()
}

func (b *snippetsBlock) zones() []tui.FocusZone { return []tui.FocusZone{tui.ZoneForm} }

func (b *snippetsBlock) focus(zone tui.FocusZone) {
	if b.panel != nil {
		b.panel.SetFocused(zone == tui.ZoneForm)
	}
}

func (b *snippetsBlock) input(tui.FocusZone) tui.InputFocus {
	if b.panel == nil {
		return tui.InputNavigation
	}
	return b.panel.Input()
}

func (b *snippetsBlock) draw(m *model, room tui.Rect) ([]string, []tui.Target) {
	if b.err != nil {
		return tui.Wrap(tui.Escape(b.err.Error()), room.Width), nil
	}
	if b.panel == nil {
		return nil, nil
	}
	// A question of the management needs the whole room for its text and answers.
	if slices.ContainsFunc(b.panel.Hints(), func(h tui.Hint) bool { return h.Action == actYes }) {
		return b.view(m, room, nil)
	}
	note := m.paragraph(textNoteSettingsSnippets, room.Width)
	for _, row := range []struct {
		id      tui.TextID
		address string
	}{{textSnippetsWorks, addressMine + "  " + addressHerbs}, {textSnippetsAccess, addressPrivate},
		{textSnippetsHostKey, addressNewKey}, {textSnippetsSlow, addressSlow}, {textSnippetsOffline, addressOffline}} {
		note = append(note, tui.Wrap(m.text.Lookup(row.id, row.address), room.Width)...)
	}
	// The management keeps at least half of the room, so a small window says where the addresses went.
	if len(note) > room.Height/2 {
		note = tui.Wrap(m.text.Lookup(textSnippetsTaller), room.Width)
	}
	return b.view(m, room, append(note, ""))
}

// view draws the management below note.
func (b *snippetsBlock) view(m *model, room tui.Rect, note []string) ([]string, []tui.Target) {
	view, targets := b.panel.View(m.styles, room.Width, max(room.Height-len(note), 0))
	for i := range targets {
		targets[i].Zone = tui.ZoneForm
	}
	return underNote(note, view, targets)
}

func (b *snippetsBlock) key(m *model, msg tea.KeyPressMsg) bool {
	if b.panel == nil {
		return false
	}
	act, handled := b.panel.Update(msg)
	// Back on the overview leaves the page, which the program does for every block.
	return handled && act != actBack
}

func (b *snippetsBlock) click(m *model, res tui.MouseResult) {
	if b.panel == nil {
		return
	}
	if act, _ := b.panel.Click(res); act == actBack {
		m.run(actBack, "click")
	}
}

func (b *snippetsBlock) act(m *model, action tui.ActionID) bool {
	if b.panel == nil || m.zone != tui.ZoneForm {
		return false
	}
	act, handled := b.panel.Click(tui.MouseResult{Handled: true, Action: action})
	return handled && act != actBack
}

func (b *snippetsBlock) wheel(res tui.MouseResult) {
	if b.panel != nil {
		b.panel.Wheel(res.WheelSteps)
	}
}

func (b *snippetsBlock) paste(text string) {
	if b.panel != nil {
		b.panel.Paste(text)
	}
}

func (b *snippetsBlock) hints(tui.FocusZone) []tui.Hint {
	if b.panel == nil {
		return nil
	}
	return b.panel.Hints()
}
