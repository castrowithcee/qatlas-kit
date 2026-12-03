package main

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The panels tab shows three panels in the two looks of tui.PanelLook side by side. Both columns share the
// focus, so one press or click moves it in both. The keys are capital letters: every digit opens an area and the small letters are taken.
const (
	actPanelA tui.ActionID = "panel.a"
	actPanelB tui.ActionID = "panel.b"
	actPanelC tui.ActionID = "panel.c"
)

var panelActions = [...]tui.ActionID{actPanelA, actPanelB, actPanelC}

const (
	textTabPanels    tui.TextID = "demo.tab.panels"
	textPanelsBody   tui.TextID = "demo.panels.body"
	textPanelsQuiet  tui.TextID = "demo.panels.quiet"
	textPanelsTinted tui.TextID = "demo.panels.tinted"
	textPanelsLine   tui.TextID = "demo.panels.line"
	textPanelsNote   tui.TextID = "demo.panels.note"
	textPanelA       tui.TextID = "demo.panels.a"
	textPanelB       tui.TextID = "demo.panels.b"
	textPanelC       tui.TextID = "demo.panels.c"
)

var panelTitles = [...]tui.TextID{textPanelA, textPanelB, textPanelC}

// panelKeys are the keys of the three panels; the key table checks them for collisions.
func panelKeys() []tui.Action {
	var out []tui.Action
	for i, key := range []string{"D", "E", "G"} {
		out = append(out, tui.Action{ID: panelActions[i], Level: tui.LevelLetter, DefaultKeys: []string{key}, Help: panelTitles[i]})
	}
	return out
}

func panelHints() []tui.Hint {
	var out []tui.Hint
	for i, a := range panelActions {
		out = append(out, tui.Hint{Action: a, Label: panelTitles[i], Priority: 1})
	}
	return out
}

// focusPanel moves the focus to the panel of action, by its key or by a click.
func (m *model) focusPanel(action tui.ActionID) {
	m.panel = max(slices.Index(panelActions[:], action), 0)
}

// drawPanels draws the two columns where the width holds both, else one above the other.
func (m *model) drawPanels(room tui.Rect) ([]string, []tui.Target) {
	lines := []string{m.title(textTabPanels), ""}
	lines = append(lines, m.paragraph(textPanelsBody, room.Width)...)
	lines = append(lines, "")
	const gap, panelHeight = 2, 4
	side := room.Width >= 2*30+gap
	width := room.Width
	if side {
		width = (room.Width - gap) / 2
	}
	column := func(look tui.PanelLook, label tui.TextID, x, y int) ([]string, []tui.Target) {
		out := []string{m.styles.Render(tui.StyleHint, tui.Pad(tui.Clip(tui.Escape(m.text.Lookup(label)), width), width))}
		var targets []tui.Target
		for i, action := range panelActions {
			targets = append(targets, tui.Target{Rect: tui.Rect{X: x, Y: y + len(out), Width: width, Height: panelHeight}, Action: action})
			out = append(out, m.styles.PanelWith(tui.PanelSpec{
				Title: m.text.Lookup(panelTitles[i]), Note: m.text.Lookup(textPanelsNote), Key: m.keys.Label(action),
				Color: m.styles.Palette().Brand[i], Look: look, Width: width, Height: panelHeight, Focused: i == m.panel,
				Lines: []string{tui.Clip(tui.Escape(m.text.Lookup(textPanelsLine)), width-4)},
			})...)
		}
		return out, targets
	}
	quiet, targets := column(tui.PanelQuiet, textPanelsQuiet, 0, len(lines))
	if !side {
		lines = append(lines, quiet...)
		tinted, more := column(tui.PanelTinted, textPanelsTinted, 0, len(lines))
		return append(lines, tinted...), append(targets, more...)
	}
	tinted, more := column(tui.PanelTinted, textPanelsTinted, width+gap, len(lines))
	for i := range quiet {
		lines = append(lines, quiet[i]+strings.Repeat(" ", gap)+tinted[i])
	}
	return lines, append(targets, more...)
}

func panelsCatalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			textTabPanels:    "Panels",
			textPanelsBody:   "Each panel shows the key that focuses it and a colour of its own. Press {panel.a}, {panel.b} or {panel.c}, or click a panel, to move the focus. Both looks stay selectable.",
			textPanelsQuiet:  "Quiet frame (default)",
			textPanelsTinted: "Tinted frame",
			textPanelsLine:   "Invented sample content.",
			textPanelsNote:   "ready",
			textPanelA:       "Beds",
			textPanelB:       "Watering",
			textPanelC:       "Notes",
		},
		i18n.German: {
			textTabPanels:    "Panels",
			textPanelsBody:   "Jedes Panel zeigt die Taste, die es fokussiert, und eine eigene Farbe. Mit {panel.a}, {panel.b} oder {panel.c} oder einem Klick auf ein Panel wechselt der Fokus. Beide Varianten bleiben wählbar.",
			textPanelsQuiet:  "Ruhiger Rahmen (Standard)",
			textPanelsTinted: "Getönter Rahmen",
			textPanelsLine:   "Erfundener Beispielinhalt.",
			textPanelsNote:   "bereit",
			textPanelA:       "Beete",
			textPanelB:       "Gießen",
			textPanelC:       "Notizen",
		},
	}
}
