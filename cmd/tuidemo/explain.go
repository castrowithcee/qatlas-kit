package main

import (
	"github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// explained are the sentences of the action overview for the actions that have no sentence of the kit. The text
// ID of an action is explainID(action).
var explained = []struct {
	action tui.ActionID
	en, de string
}{
	{actLeft, "Moves to the previous tab or value.", "Wechselt zum vorigen Tab oder Wert."},
	{actRight, "Moves to the next tab or value.", "Wechselt zum nächsten Tab oder Wert."},
	{actZoneNext, "Moves the focus to the next part of the screen.", "Setzt den Fokus auf den nächsten Teil des Bildschirms."},
	{actZonePrev, "Moves the focus to the previous part of the screen.", "Setzt den Fokus auf den vorigen Teil des Bildschirms."},
	{actSymbols, "Steps through the symbol sets, which show where the terminal draws no pictures and the icon set is unicode.", "Schaltet durch die Zeichensätze. Sie erscheinen, wo das Terminal keine Bilder zeichnet und der Symbolsatz auf unicode steht."},
	{actCount, "Raises the counter of the mouse sample by one.", "Erhöht den Zähler des Mausbeispiels um eins."},
	{actCountReset, "Sets the counter of the mouse sample back to zero, after asking.", "Setzt den Zähler des Mausbeispiels nach Rückfrage auf null."},
	{actFoldAll, "Closes every section that can be folded.", "Klappt alle einklappbaren Abschnitte ein."},
	{actUnfoldAll, "Opens every section.", "Klappt alle Abschnitte aus."},
	{actRefill, "Fills the water tank, so its warning goes.", "Füllt den Wassertank, damit seine Warnung verschwindet."},
	{actNextBed, "Marks the next bed and brings it into sight.", "Markiert das nächste Beet und holt es in Sicht."},
	{actWork, "Starts a pretend job that a busy mark shows while it runs.", "Startet eine vorgetäuschte Arbeit, die während des Laufs eine Busy-Marke zeigt."},
	{actPanelA, "Moves the focus to the first panel.", "Setzt den Fokus auf das erste Panel."},
	{actPanelB, "Moves the focus to the second panel.", "Setzt den Fokus auf das zweite Panel."},
	{actPanelC, "Moves the focus to the third panel.", "Setzt den Fokus auf das dritte Panel."},
	{actWorkStop, "Stops the pretend job.", "Beendet die vorgetäuschte Arbeit."},
	{actEnter, "Opens or confirms the selected item.", "Öffnet oder bestätigt das gewählte Element."},
	{actUp, "Moves the selection up.", "Bewegt die Auswahl nach oben."},
	{actDown, "Moves the selection down.", "Bewegt die Auswahl nach unten."},
	{actPageUp, "Moves the selection up by a page.", "Bewegt die Auswahl um eine Seite nach oben."},
	{actPageDown, "Moves the selection down by a page.", "Bewegt die Auswahl um eine Seite nach unten."},
	{actFirst, "Jumps to the first entry.", "Springt zum ersten Eintrag."},
	{actLast, "Jumps to the last entry.", "Springt zum letzten Eintrag."},
	{actToggle, "Ticks or unticks the selected entry, or opens the values of a choice.", "Setzt oder entfernt das Häkchen am gewählten Eintrag oder öffnet die Werte einer Auswahl."},
	{actReset, "Resets the form to its saved values.", "Setzt das Formular auf die gespeicherten Werte zurück."},
	{actInWindow, "Opens a form in a window, with its buttons inside.", "Öffnet ein Formular in einem Fenster, mit seinen Schaltflächen darin."},
	{actAddCode, "Adds a code field to the form and keeps what was typed.", "Fügt dem Formular ein Codefeld hinzu und behält das Getippte."},
	{actDropCode, "Removes the last code field and keeps the others.", "Entfernt das letzte Codefeld und behält die übrigen."},
	{actDocPrev, "Opens the previous document tab.", "Öffnet den vorigen Dokument-Tab."},
	{actDocNext, "Opens the next document tab.", "Öffnet den nächsten Dokument-Tab."},
	{actDocLeft, "Moves the document tab to the left.", "Verschiebt den Dokument-Tab nach links."},
	{actDocRight, "Moves the document tab to the right.", "Verschiebt den Dokument-Tab nach rechts."},
	{actDocClose, "Closes the document tab, after a question where it has unsaved changes.", "Schließt den Dokument-Tab, bei ungespeicherten Änderungen nach Rückfrage."},
	{actDocChoose, "Opens the choice of all document tabs.", "Öffnet die Auswahl aller Dokument-Tabs."},
	{actPick, "Opens the list of beds to pick one.", "Öffnet die Liste der Beete zur Auswahl."},
	{actSuggest, "Opens a dialog that suggests paths as you type.", "Öffnet einen Dialog, der beim Tippen Pfade vorschlägt."},
	{actSnippets, "Opens the list of stored commands to choose one and fill in its values.", "Öffnet die Liste gespeicherter Befehle zur Auswahl mit Abfrage ihrer Werte."},
	{actSnipNew, "Opens the form for a new snippet or script.", "Öffnet das Formular für ein neues Snippet oder Skript."},
	{actSnipEdit, "Opens the form for the marked snippet or script.", "Öffnet das Formular für das markierte Snippet oder Skript."},
	{actTake, "Takes the chosen file.", "Übernimmt die gewählte Datei."},
	{actRemoveAll, "Takes every message out.", "Entfernt alle Meldungen."},
	{actClear, "Clears the chosen file.", "Hebt die Auswahl der Datei auf."},
	{actFileRange, "Starts a range of files at the marked entry, and pressed again at its other end selects it.", "Beginnt einen Bereich von Dateien am markierten Eintrag und wählt ihn am anderen Ende mit derselben Taste aus."},
	{actFileUnselect, "Clears the selection of the file browser in every folder.", "Hebt die Auswahl des Dateibrowsers in allen Ordnern auf."},
	{actFileSort, "Sorts the files by the next of name, size, date and type.", "Sortiert die Dateien nach dem nächsten Merkmal: Name, Größe, Datum oder Typ."},
	{actFileReverse, "Turns the direction the files are sorted in.", "Kehrt die Richtung um, in der die Dateien sortiert sind."},
	{actFileDirsFirst, "Keeps folders before files or sorts them among the files.", "Hält Ordner vor den Dateien oder sortiert sie zwischen ihnen ein."},
	{actFileHidden, "Shows or hides the files whose name starts with a dot.", "Zeigt oder verbirgt die Dateien, deren Name mit einem Punkt beginnt."},
	{actFileColumns, "Chooses the columns of the file browser.", "Wählt die Spalten des Dateibrowsers."},
	{actFileBar, "Puts the options of the file browser above the list, into a bar of the page, or back below.", "Setzt die Optionen des Dateibrowsers über die Liste, in eine eigene Leiste der Seite oder wieder darunter."},
	{actAsk, "Asks whether to reset the counter.", "Fragt, ob der Zähler zurückgesetzt werden soll."},
	{actNotice, "Opens a notice with a link.", "Öffnet einen Hinweis mit einem Link."},
	{actYes, "Confirms the question.", "Bestätigt die Frage."},
	{actNo, "Declines the question.", "Lehnt die Frage ab."},
	{actLink, "Opens the address of the explanation.", "Öffnet die Adresse der Erklärung."},
	{actOutline, "Shows or hides the outline of the help topics.", "Zeigt oder verbirgt die Gliederung der Hilfethemen."},
	{actChatThanks, "Sends the quick reply thanks.", "Sendet die Schnellantwort danke."},
	{actChatLater, "Sends the quick reply later.", "Sendet die Schnellantwort später."},
	{tui.ActionTextNumbers, "Shows or hides the line numbers.", "Zeigt oder verbirgt die Zeilennummern."},
	{tui.ActionMarkdownNextLink, "Marks the next link of the Markdown text.", "Markiert den nächsten Link des Markdown-Textes."},
	{tui.ActionMarkdownPrevLink, "Marks the previous link of the Markdown text.", "Markiert den vorigen Link des Markdown-Textes."},
	{tui.ActionTextReveal, "Reveals or masks the hidden values.", "Deckt die verborgenen Werte auf oder maskiert sie."},
	{doctorview.ActionRepair, "Repairs the failed check, after asking.", "Behebt die fehlgeschlagene Prüfung, nach Rückfrage."},
	{tui.ActionLogFollow, "Keeps the view on the newest line as new ones arrive.", "Hält die Ansicht auf der neuesten Zeile, wenn neue eintreffen."},
	{tui.ActionLogNextMatch, "Jumps to the next match of the search.", "Springt zum nächsten Treffer der Suche."},
	{tui.ActionLogPrevMatch, "Jumps to the previous match of the search.", "Springt zum vorigen Treffer der Suche."},
	{tui.ActionLogWrap, "Wraps long lines or cuts them off.", "Bricht lange Zeilen um oder schneidet sie ab."},
	{tui.ActionLogTimestamps, "Shows or hides the time column.", "Zeigt oder verbirgt die Zeitspalte."},
	{tui.ActionLogFilter, "Limits the log to a period.", "Begrenzt das Protokoll auf einen Zeitraum."},
}

func explainID(action tui.ActionID) tui.TextID { return tui.TextID("demo.explain." + string(action)) }

// explainOf is the catalog text of the sentence of action, empty for none.
func explainOf(action tui.ActionID) tui.TextID {
	for _, e := range explained {
		if e.action == action {
			return explainID(action)
		}
	}
	return ""
}

// explainCatalog returns the sentences of explained in English and German.
func explainCatalog() i18n.Catalogs[tui.TextID] {
	cat := i18n.Catalogs[tui.TextID]{i18n.English: {}, i18n.German: {}}
	for _, e := range explained {
		cat[i18n.English][explainID(e.action)], cat[i18n.German][explainID(e.action)] = e.en, e.de
	}
	return cat
}
