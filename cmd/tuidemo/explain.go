package main

import (
	"github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// explained are the sentences of the action overview for the actions that have no sentence of the kit. The text
// ID of an action is explainID(action); the standard actions of the table keep the kit's sentences.
var explained = []struct {
	action tui.ActionID
	en, de string
}{
	{actArea, "Opens the area with that number.", "Öffnet den Bereich mit dieser Nummer."},
	{actLeft, "Moves to the previous tab or value.", "Wechselt zum vorigen Tab oder Wert."},
	{actRight, "Moves to the next tab or value.", "Wechselt zum nächsten Tab oder Wert."},
	{actZoneNext, "Moves the focus to the next part of the screen.", "Setzt den Fokus auf den nächsten Teil des Bildschirms."},
	{actZonePrev, "Moves the focus to the previous part of the screen.", "Setzt den Fokus auf den vorigen Teil des Bildschirms."},
	{actTheme, "Switches to the next theme.", "Wechselt zum nächsten Theme."},
	{actThemeBack, "Switches to the previous theme.", "Wechselt zum vorigen Theme."},
	{actLanguage, "Switches between English and German.", "Wechselt zwischen Englisch und Deutsch."},
	{actIcons, "Steps through the icon sets.", "Schaltet durch die Symbolsätze."},
	{actSymbols, "Steps through the symbol sets, which show where the terminal draws no images and the icon set is unicode.", "Schaltet durch die Zeichensätze. Sie erscheinen, wo das Terminal keine Bilder zeichnet und der Symbolsatz auf unicode steht."},
	{actImages, "Switches between icons drawn as images, where the terminal can, and the icon set.", "Wechselt zwischen Icons als Bild, wo das Terminal das kann, und dem Symbolsatz."},
	{tui.ActionUsage, "Shows or hides the usage line under the header, which measures this machine every two seconds.", "Zeigt die Auslastungszeile unter dem Kopf oder blendet sie aus. Sie misst diesen Rechner alle zwei Sekunden."},
	{actFooter, "Switches the footer between one line and up to two lines, where the hints do not fit one.", "Schaltet die Fußzeile zwischen einer Zeile und bis zu zwei Zeilen um, wo die Hinweise nicht in eine passen."},
	{actMouse, "Switches mouse support on or off.", "Schaltet die Mausunterstützung ein oder aus."},
	{actCount, "Raises the counter of the mouse sample by one.", "Erhöht den Zähler des Mausbeispiels um eins."},
	{actWork, "Starts a pretend job whose busy mark runs in the header.", "Startet eine vorgetäuschte Arbeit, deren Marke im Kopf läuft."},
	{actPanelA, "Moves the focus to the first panel.", "Setzt den Fokus auf das erste Panel."},
	{actPanelB, "Moves the focus to the second panel.", "Setzt den Fokus auf das zweite Panel."},
	{actPanelC, "Moves the focus to the third panel.", "Setzt den Fokus auf das dritte Panel."},
	{actWorkStop, "Stops the pretend job.", "Beendet die vorgetäuschte Arbeit."},
	{actNavigate, "Switches the form of navigation between tabs, path line, header and choice.", "Wechselt die Navigationsform zwischen Tabs, Pfadzeile, Kopf und Auswahl."},
	{actEnter, "Opens or confirms the selected item.", "Öffnet oder bestätigt das gewählte Element."},
	{actUp, "Moves the selection up.", "Bewegt die Auswahl nach oben."},
	{actDown, "Moves the selection down.", "Bewegt die Auswahl nach unten."},
	{actPageUp, "Moves the selection up by a page.", "Bewegt die Auswahl um eine Seite nach oben."},
	{actPageDown, "Moves the selection down by a page.", "Bewegt die Auswahl um eine Seite nach unten."},
	{actFirst, "Jumps to the first entry.", "Springt zum ersten Eintrag."},
	{actLast, "Jumps to the last entry.", "Springt zum letzten Eintrag."},
	{actToggle, "Ticks or unticks the selected entry.", "Setzt oder entfernt das Häkchen am gewählten Eintrag."},
	{actReset, "Resets the form to its saved values.", "Setzt das Formular auf die gespeicherten Werte zurück."},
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
	{actTake, "Takes the chosen file.", "Übernimmt die gewählte Datei."},
	{actClear, "Clears the chosen file.", "Hebt die Auswahl der Datei auf."},
	{actFileRange, "Starts a range of files at the marked entry, and pressed again at its other end selects it.", "Beginnt einen Bereich von Dateien am markierten Eintrag und wählt ihn am anderen Ende mit derselben Taste aus."},
	{actFileUnselect, "Clears the selection of the file browser in every folder.", "Hebt die Auswahl des Dateibrowsers in allen Ordnern auf."},
	{actFileSort, "Sorts the files by the next of name, size, date and type.", "Sortiert die Dateien nach dem nächsten Merkmal: Name, Größe, Datum oder Typ."},
	{actFileReverse, "Turns the direction the files are sorted in.", "Kehrt die Richtung um, in der die Dateien sortiert sind."},
	{actFileDirsFirst, "Keeps folders before files or sorts them among the files.", "Hält Ordner vor den Dateien oder sortiert sie zwischen ihnen ein."},
	{actFileHidden, "Shows or hides the files whose name starts with a dot.", "Zeigt oder verbirgt die Dateien, deren Name mit einem Punkt beginnt."},
	{actFileColumns, "Chooses the columns of the file browser.", "Wählt die Spalten des Dateibrowsers."},
	{actAsk, "Asks whether to reset the counter.", "Fragt, ob der Zähler zurückgesetzt werden soll."},
	{actNotice, "Opens a notice with a link.", "Öffnet einen Hinweis mit einem Link."},
	{actYes, "Confirms the question.", "Bestätigt die Frage."},
	{actNo, "Declines the question.", "Lehnt die Frage ab."},
	{actLink, "Opens the address of the explanation.", "Öffnet die Adresse der Erklärung."},
	{actOutline, "Shows or hides the outline of the help topics.", "Zeigt oder verbirgt die Gliederung der Hilfethemen."},
	{actChatThanks, "Sends the quick reply thanks.", "Sendet die Schnellantwort danke."},
	{actChatLater, "Sends the quick reply later.", "Sendet die Schnellantwort später."},
	{tui.ActionTextNumbers, "Shows or hides the line numbers.", "Zeigt oder verbirgt die Zeilennummern."},
	{tui.ActionTextReveal, "Reveals or masks the hidden values.", "Deckt die verborgenen Werte auf oder maskiert sie."},
	{doctorview.ActionRepair, "Repairs the failed check, after asking.", "Behebt die fehlgeschlagene Prüfung, nach Rückfrage."},
	{tui.ActionLogFollow, "Keeps the view on the newest line as new ones arrive.", "Hält die Ansicht auf der neuesten Zeile, wenn neue eintreffen."},
	{tui.ActionLogNextMatch, "Jumps to the next match of the search.", "Springt zum nächsten Treffer der Suche."},
	{tui.ActionLogPrevMatch, "Jumps to the previous match of the search.", "Springt zum vorigen Treffer der Suche."},
	{tui.ActionLogWrap, "Wraps long lines or cuts them off.", "Bricht lange Zeilen um oder schneidet sie ab."},
	{tui.ActionLogTimestamps, "Shows or hides the time column.", "Zeigt oder verbirgt die Zeitspalte."},
	{tui.ActionLogFilter, "Limits the log to a period.", "Begrenzt das Protokoll auf einen Zeitraum."},
}

// standardSentences are the sentences of the kit for the table's actions that are standard ones.
var standardSentences = map[tui.ActionID]tui.TextID{
	actQuit: tui.TextExplainQuit, actForceQuit: tui.TextExplainForceQuit, actBack: tui.TextExplainBack,
	tui.ActionActions: tui.TextExplainActions, tui.ActionActionsF4: tui.TextExplainActions, actHelp: tui.TextExplainHelp, actHelpF9: tui.TextExplainHelp,
	actCommands: tui.TextExplainCommands, actCmdF8: tui.TextExplainCommands, actMenu: tui.TextExplainMenu,
	actInfo: tui.TextExplainInfo, actSearch: tui.TextExplainSearch, actFilter: tui.TextExplainFilter,
	tui.ActionSave: tui.TextExplainSave, actCopy: tui.TextExplainCopy, tui.ActionReload: tui.TextExplainReload,
	actRename:            tui.TextExplainRename,
	tui.ActionEditorUndo: tui.TextExplainEditorUndo, tui.ActionEditorUndoZ: tui.TextExplainEditorUndo, tui.ActionEditorRedo: tui.TextExplainEditorRedo,
	tui.ActionEditorCopy: tui.TextExplainEditorCopy, tui.ActionEditorCut: tui.TextExplainEditorCut, tui.ActionEditorSelectAll: tui.TextExplainEditorSelectAll,
	tui.ActionEditorWrap: tui.TextExplainEditorWrap, tui.ActionEditorNumbers: tui.TextExplainEditorNumbers,
	tui.ActionEditorFind: tui.TextExplainEditorFind, tui.ActionEditorFindF: tui.TextExplainEditorFind,
	tui.ActionEditorNextMatch: tui.TextExplainEditorNextMatch, tui.ActionEditorPrevMatch: tui.TextExplainEditorPrevMatch,
	tui.ActionEditorMatchCase: tui.TextExplainEditorMatchCase, tui.ActionEditorRegexp: tui.TextExplainEditorRegexp,
	tui.ActionEditorInSelection: tui.TextExplainEditorInSelection,
	tui.ActionEditorReplace:     tui.TextExplainEditorReplace, tui.ActionEditorReplaceAll: tui.TextExplainEditorReplaceAll,
}

func explainID(action tui.ActionID) tui.TextID { return tui.TextID("demo.explain." + string(action)) }

// explainOf is the catalog text of the sentence of action, empty for none.
func explainOf(action tui.ActionID) tui.TextID {
	if id, ok := standardSentences[action]; ok {
		return id
	}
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
