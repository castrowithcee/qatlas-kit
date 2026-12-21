package main

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// large counts the pictures that are no icon.
func large(m *model) (n int) {
	for _, im := range m.shown {
		if im.Width > 2 {
			n++
		}
	}
	return n
}

// The Image section scales its picture off the event loop and shows it once the terminal draws images.
func TestImageSectionShowsThePictureOnceScaled(t *testing.T) {
	m := testModel(t, uiprefs.IconsUnicode)
	m.Update(tea.WindowSizeMsg{Width: 150, Height: 40})
	m.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 10, CellHeight: 20})
	showIcons(m, sectionImage)
	if large(m) != 0 {
		t.Fatalf("%d pictures before the scaling ran", large(m))
	}
	_, cmd := m.Update(nil)
	if cmd == nil {
		t.Fatal("drawing asked for no scaling")
	}
	m.Update(cmd())
	if large(m) != 1 {
		t.Fatalf("%d pictures after it, want 1", large(m))
	}
	m.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolHalfBlocks})
	if large(m) != 0 {
		t.Error("a terminal without images shows one")
	}
}
