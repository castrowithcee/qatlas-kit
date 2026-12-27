package main

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/snippets/snippetmanage"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// snippetsPart is the management of package snippetmanage as a section of the settings. It is made and read when the
// section comes into view and closed when it goes, see model.snippetsCmd.
type snippetsPart struct {
	m     *model
	panel *snippetmanage.Panel
	// folder is the folder the manager of the panel works on, for tests to shorten the slow address.
	folder           *demoFolder
	visible, focused bool
	err              error
}

func (m *model) snippetsTab() *snippetsPart { return m.sourcesPart }

// reset closes the panel, which holds the texts of the language it was built with.
func (b *snippetsPart) reset() {
	if b.panel != nil {
		b.panel.Close()
	}
	b.panel, b.visible = nil, false
}

// newPanel builds the management over the sources the picker offers.
func (m *model) newPanel(b *snippetsPart) error {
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
		Manager: manager}, m.tabKeys(settingsArea, "page"), m.text)
	b.panel, b.folder = panel, folder
	return err
}

// sourcesShown reports whether the section of the sources is on screen, in the window or on the page.
func (m *model) sourcesShown() bool {
	if m.settingsView.Section() != sectionSources {
		return false
	}
	_, page := m.live().(*settingsBlock)
	return m.settingsOpen || page
}

// snippetsCmd starts the management when its section comes into view, closes it when the section goes and returns the
// commands the last input started.
func (m *model) snippetsCmd() tea.Cmd {
	b := m.sourcesPart
	if visible := m.sourcesShown(); visible != b.visible {
		b.visible = visible
		switch {
		case !visible && b.panel != nil:
			b.panel.Close()
		case visible && b.panel == nil:
			if b.err = m.newPanel(b); b.err == nil {
				b.panel.SetFocused(b.focused)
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

// SetFocused implements the focus of a part of tui.Settings.
func (b *snippetsPart) SetFocused(on bool) {
	b.focused = on
	if b.panel != nil {
		b.panel.SetFocused(on)
	}
}

func (b *snippetsPart) Input() tui.InputFocus {
	if b.panel == nil {
		return tui.InputNavigation
	}
	return b.panel.Input()
}

func (b *snippetsPart) View(styles tui.Styles, width, height int) (string, []tui.Target) {
	lines, targets := b.draw(styles, width, height)
	return strings.Join(lines, "\n"), targets
}

func (b *snippetsPart) draw(styles tui.Styles, width, height int) ([]string, []tui.Target) {
	m := b.m
	if b.err != nil {
		return tui.Wrap(tui.Escape(b.err.Error()), width), nil
	}
	if b.panel == nil {
		return nil, nil
	}
	// A question of the management needs the whole room for its text and answers.
	if slices.ContainsFunc(b.panel.Hints(), func(h tui.Hint) bool { return h.Action == actYes }) {
		return b.view(styles, width, height, nil)
	}
	note := m.paragraph(textNoteSettingsSnippets, width)
	for _, row := range []struct {
		id      tui.TextID
		address string
	}{{textSnippetsWorks, addressMine + "  " + addressHerbs}, {textSnippetsAccess, addressPrivate},
		{textSnippetsHostKey, addressNewKey}, {textSnippetsSlow, addressSlow}, {textSnippetsOffline, addressOffline}} {
		note = append(note, tui.Wrap(m.text.Lookup(row.id, row.address), width)...)
	}
	// The management keeps at least half of the room, so a small window says where the addresses went.
	if len(note) > height/2 {
		note = tui.Wrap(m.text.Lookup(textSnippetsTaller), width)
	}
	return b.view(styles, width, height, append(note, ""))
}

// view draws the management below note.
func (b *snippetsPart) view(styles tui.Styles, width, height int, note []string) ([]string, []tui.Target) {
	view, targets := b.panel.View(styles, width, max(height-len(note), 0))
	for i := range targets {
		targets[i].Zone = tui.ZoneForm
	}
	return underNote(note, view, targets)
}

func (b *snippetsPart) Update(msg tea.KeyPressMsg) (tui.ActionID, bool) {
	if b.panel == nil {
		return "", false
	}
	return b.panel.Update(msg)
}

func (b *snippetsPart) Click(res tui.MouseResult) (tui.ActionID, bool) {
	if b.panel == nil {
		return "", false
	}
	return b.panel.Click(res)
}

func (b *snippetsPart) Wheel(steps int) {
	if b.panel != nil {
		b.panel.Wheel(steps)
	}
}

func (b *snippetsPart) Paste(text string) bool { return b.panel != nil && b.panel.Paste(text) }

func (b *snippetsPart) Hints() []tui.Hint {
	if b.panel == nil {
		return nil
	}
	return b.panel.Hints()
}
