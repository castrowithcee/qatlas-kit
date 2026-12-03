package main

import (
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The timeline tab shows invented steps of a process in the bar forms of tui.TimelineForm.
// The program names the instant "now" itself: the kit reads no clock.
const (
	textTabTimeline     tui.TextID = "demo.tab.timeline"
	textTimelineBody    tui.TextID = "demo.timeline.body"
	textTimelineFull    tui.TextID = "demo.timeline.full"
	textTimelineSegment tui.TextID = "demo.timeline.segmented"
	textTimelineBlock   tui.TextID = "demo.timeline.block"
	textTimelineMinutes tui.TextID = "demo.timeline.minutes"
	textTimelineRunning tui.TextID = "demo.timeline.running"
	textTimelineFailed  tui.TextID = "demo.timeline.failed"
	textTimelinePrepare tui.TextID = "demo.timeline.prepare"
	textTimelineFetch   tui.TextID = "demo.timeline.fetch"
	textTimelineVerify  tui.TextID = "demo.timeline.verify"
	textTimelineInstall tui.TextID = "demo.timeline.install"
	textTimelineReport  tui.TextID = "demo.timeline.report"
)

// timelineStart is the invented start of the process; the minutes below count from it.
var timelineStart = time.Date(2030, 1, 15, 9, 0, 0, 0, time.UTC)

// timelineNow is the invented instant at which the last step still runs.
const timelineNow = 60

func (m *model) timelineEntries() []tui.TimelineEntry {
	at := func(minutes float64) time.Time {
		return timelineStart.Add(time.Duration(minutes * float64(time.Minute)))
	}
	minutes := func(n int) string { return m.text.Lookup(textTimelineMinutes, n) }
	return []tui.TimelineEntry{
		{Label: m.text.Lookup(textTimelinePrepare), Start: at(0), End: at(12), Category: "example", Text: minutes(12)},
		{Label: m.text.Lookup(textTimelineFetch), Start: at(4), End: at(31), Level: tui.BarWarn, Text: minutes(27)},
		{Label: m.text.Lookup(textTimelineVerify), Start: at(30), End: at(30.4), Text: "24 s"},
		{Label: m.text.Lookup(textTimelineInstall), Start: at(33), End: at(52), Level: tui.BarCritical,
			Text: minutes(19) + " " + m.text.Lookup(textTimelineFailed)},
		{Label: m.text.Lookup(textTimelineReport), Start: at(48), Category: "another", Text: m.text.Lookup(textTimelineRunning)},
	}
}

// drawTimeline draws the two forms, each under its name, as many rows as the room holds.
func (m *model) drawTimeline(room tui.Rect) []string {
	lines := []string{m.title(textTabTimeline), ""}
	lines = append(lines, m.paragraph(textTimelineBody, room.Width)...)
	entries := m.timelineEntries()
	spec := tui.TimelineSpec{Now: timelineStart.Add(timelineNow * time.Minute)}
	for _, form := range []struct {
		name tui.TextID
		spec tui.TimelineSpec
	}{
		{textTimelineSegment, spec},
		{textTimelineBlock, tui.TimelineSpec{Now: spec.Now, Segments: tui.SegmentsBlock}},
		{textTimelineFull, tui.TimelineSpec{Now: spec.Now, Form: tui.TimelineFull}},
	} {
		lines = append(lines, "", tui.Clip(m.styles.Render(tui.StyleHint, tui.Escape(m.text.Lookup(form.name))), room.Width))
		lines = append(lines, m.styles.Timeline(entries, room.Width, len(entries), form.spec)...)
	}
	return lines
}

func timelineCatalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			textTabTimeline: "Timeline",
			textTimelineBody: "Invented steps of a process on one time scale: the bar runs from start to end, the text " +
				"right of it says the duration. A running step has a mark before its name and an open end, so it reads without colour.",
			textTimelineFull:    "full bars, ends on half a cell",
			textTimelineSegment: "segments in braille (default)",
			textTimelineBlock:   "segments in blocks, like the level bar",
			textTimelineMinutes: "%d min",
			textTimelineRunning: "running",
			textTimelineFailed:  "failed",
			textTimelinePrepare: "Prepare",
			textTimelineFetch:   "Fetch packages",
			textTimelineVerify:  "Verify",
			textTimelineInstall: "Install a package with a long name",
			textTimelineReport:  "Report",
		},
		i18n.German: {
			textTabTimeline: "Zeitleiste",
			textTimelineBody: "Erfundene Schritte eines Vorgangs auf einer Zeitskala: Der Balken läuft von Start bis Ende, " +
				"der Text rechts nennt die Dauer. Ein laufender Schritt hat eine Marke vor dem Namen und ein offenes Ende, " +
				"auch ohne Farbe erkennbar.",
			textTimelineFull:    "volle Balken, Enden auf halber Zelle",
			textTimelineSegment: "Segmente in Braille (Standard)",
			textTimelineBlock:   "Segmente in Blöcken, wie der Stufenbalken",
			textTimelineMinutes: "%d Min.",
			textTimelineRunning: "läuft",
			textTimelineFailed:  "fehlgeschlagen",
			textTimelinePrepare: "Vorbereiten",
			textTimelineFetch:   "Pakete laden",
			textTimelineVerify:  "Prüfen",
			textTimelineInstall: "Ein Paket mit langem Namen installieren",
			textTimelineReport:  "Bericht",
		},
	}
}
