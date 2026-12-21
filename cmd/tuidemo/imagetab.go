package main

import (
	"image"
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

const (
	textSecImage   tui.TextID       = "demo.section.image"
	textImageBody  tui.TextID       = "demo.image.body"
	textImageNone  tui.TextID       = "demo.image.none"
	sectionImage   tui.NavSectionID = "image"
	demoImageWidth                  = 960
)

// demoImage is a picture of 960 by 540 pixels drawn in code, so the demo carries no file of its own: a colour ramp
// with a frame, which shows the aspect ratio and every edge.
func demoImage() image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, demoImageWidth, 540))
	for y := range 540 {
		for x := range demoImageWidth {
			c := color.NRGBA{R: uint8(x * 255 / demoImageWidth), G: uint8(y * 255 / 540), B: 160, A: 255}
			if x < 6 || y < 6 || x >= demoImageWidth-6 || y >= 534 {
				c = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// drawImage is the section with the image view below a sentence; where the terminal draws no images it says so.
func (b *iconsBlock) drawImage(m *model, room tui.Rect) ([]string, []tui.Target) {
	b.top, b.hidden, b.page = 0, 0, 1
	body := textImageBody
	if !m.image.Available() {
		body = textImageNone
	}
	lines := append(m.paragraph(body, room.Width), "")
	target := []tui.Target{{Rect: tui.Rect{Y: len(lines), Width: room.Width, Height: max(room.Height-len(lines), 0)}, Zone: tui.ZoneRows}}
	if !m.image.Available() {
		return lines, target
	}
	view, cmd := m.image.View(room.Width, max(room.Height-len(lines), 0))
	if cmd != nil {
		m.imageWork = cmd // a later drawing that has nothing to do must not drop it
	}
	return append(lines, strings.Split(view, "\n")...), target
}

// imageCmd hands the event loop the scaling that drawing asked for, once.
func (m *model) imageCmd() tea.Cmd {
	cmd := m.imageWork
	m.imageWork = nil
	return cmd
}

func imageCatalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			textSecImage:  "Image",
			textImageBody: "An image in an area of cells: whole, in the middle, in its aspect ratio and not larger than it is. It disappears while a window covers any part of the area.",
			textImageNone: "This terminal draws no images, or the pictures are switched off in the settings, so there is nothing to show here.",
		},
		i18n.German: {
			textSecImage:  "Bild",
			textImageBody: "Ein Bild in einer Fläche aus Zellen: vollständig, mittig, im Seitenverhältnis und nicht größer als es ist. Es verschwindet, solange ein Fenster einen Teil der Fläche überdeckt.",
			textImageNone: "Dieses Terminal zeichnet keine Bilder oder die Bilder sind in den Einstellungen abgeschaltet, deshalb gibt es hier nichts zu zeigen.",
		},
	}
}
