package main

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
)

// Two lists of the sample files of the folder papers: a plain file list with icons by type and the outcome of an
// invented import, where every row is green, yellow or red.
const (
	textTabFileTypes  tui.TextID = "demo.tab.filetypes"
	textTabImport     tui.TextID = "demo.tab.import"
	textNoteFileTypes tui.TextID = "demo.note.filetypes"
	textNoteImport    tui.TextID = "demo.note.import"
	textImportDone    tui.TextID = "demo.import.done"
	textImportResult  tui.TextID = "demo.import.result"
	textImportName    tui.TextID = "demo.import.name"
	textImportSize    tui.TextID = "demo.import.size"
	textImportTaken   tui.TextID = "demo.import.taken"
	textImportRenamed tui.TextID = "demo.import.renamed"
	textImportFailed  tui.TextID = "demo.import.failed"
)

// papersDir is the folder of the sample files that holds every kind of file.
const papersDir = "papers"

type importOutcome uint8

const (
	importTaken importOutcome = iota
	importRenamed
	importFailed
)

var importWords = [...]struct {
	text  tui.TextID
	style tui.TextStyle
	// glyph and ascii are the sign beside the word.
	glyph, ascii string
}{
	importTaken:   {textImportTaken, tui.StyleOK, "●", "+"},
	importRenamed: {textImportRenamed, tui.StyleWarn, "▲", "!"},
	importFailed:  {textImportFailed, tui.StyleFail, "■", "x"},
}

var importRows = []struct {
	name, size string
	dir        bool
	outcome    importOutcome
}{
	{"invoices", "", true, importTaken},
	{"seed-prices.pdf", "214 KB", false, importTaken},
	{"harvest.xlsx", "48 KB", false, importRenamed},
	{"letter-to-the-club.docx", "31 KB", false, importTaken},
	{"talk-garden-year.pptx", "2.1 MB", false, importTaken},
	{"east-bed.jpg", "3.4 MB", false, importTaken},
	{"birdsong.mp3", "5.0 MB", false, importFailed},
	{"backup.zip", "88 MB", false, importTaken},
	{"sensor.yaml", "2 KB", false, importRenamed},
	{"soil-probe.bin", "1 KB", false, importTaken},
}

func (m *model) outcomeText(o importOutcome) string {
	w := importWords[o]
	sign := w.glyph
	if m.charset != tui.CharsetUnicode {
		sign = w.ascii
	}
	return sign + " " + m.text.Lookup(w.text)
}

type importBlock struct{ *listBlock }

func newImportBlock(m *model) (*importBlock, error) {
	tone := func(cell string) tui.TextStyle {
		for o, w := range importWords {
			if cell == m.outcomeText(importOutcome(o)) {
				return w.style
			}
		}
		return tui.StyleText
	}
	list, err := tui.NewList(tui.ListSpec{
		Columns: []tui.Column{{Title: textImportName}, {Title: textImportSize, Right: true, Dimmed: true, Optional: true},
			{Title: textImportResult, Tone: tone}},
		Keys: tui.ListKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst, Last: actLast,
			Left: actLeft, Right: actRight, Enter: actEnter, Back: actBack, Search: actSearch}, Empty: textListEmpty},
		m.tabKeys("lists", "import"), m.text)
	if err != nil {
		return nil, err
	}
	var items []tui.ListItem
	for _, r := range importRows {
		e, icon := tui.FileEntry{Name: r.name}, icons.File // not every form of the icons has one for each type
		if r.dir {
			e.Kind, icon = tui.FileDir, icons.Folder
		}
		items = append(items, tui.ListItem{ID: tui.ItemID(r.name), Cells: []string{r.name, r.size, m.outcomeText(r.outcome)},
			IconName: icon, IconColor: tui.FileTypeColor(e)})
	}
	if err := list.SetItems(items); err != nil {
		return nil, err
	}
	return &importBlock{&listBlock{list: list, items: items, note: textNoteImport, search: true}}, nil
}

// summary counts the outcomes, on one line where the width allows it.
func (m *model) importSummary(width int) []string {
	var counts [len(importWords)]int
	for _, r := range importRows {
		counts[r.outcome]++
	}
	parts := []string{m.title(textImportDone)}
	for o, n := range counts {
		w := importWords[o]
		sign, word, _ := strings.Cut(m.outcomeText(importOutcome(o)), " ")
		parts = append(parts, m.styles.Render(w.style, fmt.Sprintf("%s %d %s", sign, n, tui.Escape(word))))
	}
	if line := strings.Join(parts, "  "); lipgloss.Width(line) <= width {
		return []string{line}
	}
	return parts
}

func (b *importBlock) draw(m *model, room tui.Rect) ([]string, []tui.Target) {
	head := m.importSummary(room.Width)
	lines, targets := b.listBlock.draw(m, tui.Rect{Width: room.Width, Height: max(room.Height-len(head), 0)})
	return append(head, lines...), tui.OffsetTargets(targets, 0, len(head))
}

func colorListsCatalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			textTabFileTypes:  "File types",
			textTabImport:     "Import",
			textNoteFileTypes: "A plain list of files without a column for a state: the icon and its colour tell the type.",
			textNoteImport:    "The outcome of an invented import: every row is green, yellow or red, with a sign and a word.",
			textImportDone:    "Import finished",
			textImportResult:  "Result",
			textImportName:    "Name",
			textImportSize:    "Size",
			textImportTaken:   "taken over",
			textImportRenamed: "renamed",
			textImportFailed:  "not readable",
		},
		i18n.German: {
			textTabFileTypes:  "Dateitypen",
			textTabImport:     "Import",
			textNoteFileTypes: "Eine gewöhnliche Dateiliste ohne Zustandsspalte: Icon und Farbe zeigen die Art.",
			textNoteImport:    "Das Ergebnis eines erfundenen Imports: Jede Zeile ist grün, gelb oder rot, mit Zeichen und Wort.",
			textImportDone:    "Import abgeschlossen",
			textImportResult:  "Ergebnis",
			textImportName:    "Name",
			textImportSize:    "Größe",
			textImportTaken:   "übernommen",
			textImportRenamed: "umbenannt",
			textImportFailed:  "nicht lesbar",
		},
	}
}
