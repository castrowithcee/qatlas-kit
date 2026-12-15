package main

import (
	"strconv"

	"github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The actions of the key table. A click on a target runs the same action as its key.
const (
	actQuit      tui.ActionID = tui.ActionQuit
	actForceQuit tui.ActionID = tui.ActionForceQuit
	actArea      tui.ActionID = "area"
	actLeft      tui.ActionID = "left"
	actRight     tui.ActionID = "right"
	actZoneNext  tui.ActionID = "zone.next"
	actZonePrev  tui.ActionID = "zone.prev"
	actTheme     tui.ActionID = "set.theme"
	actThemeBack tui.ActionID = "set.theme.back"
	actLanguage  tui.ActionID = "set.language"
	actIcons     tui.ActionID = "set.icons"
	actSymbols   tui.ActionID = "set.symbols"
	actImages    tui.ActionID = "set.images"
	actMouse     tui.ActionID = "set.mouse"
	actFooter    tui.ActionID = "set.footer"
	actCount     tui.ActionID = "count"
	actWork      tui.ActionID = "work.start"
	actWorkStop  tui.ActionID = "work.stop"
	actNavigate  tui.ActionID = "set.navigation"
	actMenu      tui.ActionID = tui.ActionMenu

	actBack     tui.ActionID = "back"
	actEnter    tui.ActionID = "enter"
	actUp       tui.ActionID = "up"
	actDown     tui.ActionID = "down"
	actPageUp   tui.ActionID = "page.up"
	actPageDown tui.ActionID = "page.down"
	actFirst    tui.ActionID = "first"
	actLast     tui.ActionID = "last"
	actHelp     tui.ActionID = "help"
	actHelpF9   tui.ActionID = tui.ActionHelpF9
	actInfo     tui.ActionID = "info"
	actCommands tui.ActionID = tui.ActionCommand
	actCmdF8    tui.ActionID = "command.f8"
	actAsk      tui.ActionID = "ask"
	actRename   tui.ActionID = "rename"
	actNotice   tui.ActionID = "notice"
	actYes      tui.ActionID = "answer.yes"
	actNo       tui.ActionID = "answer.no"
	actCopy     tui.ActionID = "copy"
	actLink     tui.ActionID = "link"
	actOutline  tui.ActionID = "help.outline"
	actSearch   tui.ActionID = tui.ActionSearch
	actFilter   tui.ActionID = tui.ActionFilter
	actToggle   tui.ActionID = "toggle"
	actReset    tui.ActionID = "reset"
	actAddCode  tui.ActionID = "code.add"
	actDropCode tui.ActionID = "code.drop"
	actPick     tui.ActionID = "pick"
	actSuggest  tui.ActionID = "suggest"
	actTake     tui.ActionID = "take"
	actClear    tui.ActionID = "clear"

	actDocPrev   tui.ActionID = "doc.prev"
	actDocNext   tui.ActionID = "doc.next"
	actDocLeft   tui.ActionID = "doc.left"
	actDocRight  tui.ActionID = "doc.right"
	actDocClose  tui.ActionID = "doc.close"
	actDocChoose tui.ActionID = "doc.choose"

	// The options of the file browser.
	actFileRange     tui.ActionID = "file.range"
	actFileUnselect  tui.ActionID = "file.unselect"
	actFileSort      tui.ActionID = "file.sort"
	actFileReverse   tui.ActionID = "file.reverse"
	actFileDirsFirst tui.ActionID = "file.dirsfirst"
	actFileHidden    tui.ActionID = "file.hidden"
	actFileColumns   tui.ActionID = "file.columns"

	// The quick replies of the chat; the other actions of the views are the kit's own, see tui.LogViewActions.
	actChatThanks tui.ActionID = "chat.thanks"
	actChatLater  tui.ActionID = "chat.later"
)

// keyTable is the key table of the program. The digits of actArea follow the number of areas, so a new
// group needs no new key.
func keyTable(areas int) []tui.Action {
	digits := make([]string, areas)
	for i := range digits {
		digits[i] = strconv.Itoa(i + 1)
	}
	act := func(id tui.ActionID, level tui.KeyLevel, help tui.TextID, keys ...string) tui.Action {
		return tui.Action{ID: id, Level: level, DefaultKeys: keys, Help: help}
	}
	table := []tui.Action{
		act(actQuit, tui.LevelLetter, tui.TextKeyQuit, "q"),
		act(actForceQuit, tui.LevelGlobal, tui.TextKeyQuit, "ctrl+c"),
		act(actArea, tui.LevelGlobal, textKeyArea, digits...),
		act(actLeft, tui.LevelMove, tui.TextKeyLeft, "left"),
		act(actRight, tui.LevelMove, tui.TextKeyRight, "right"),
		act(actZoneNext, tui.LevelMove, textKeyZone, "tab"),
		act(actZonePrev, tui.LevelMove, textKeyZone, "shift+tab"),
		act(actTheme, tui.LevelLetter, textKeyTheme, "t"),
		act(actThemeBack, tui.LevelLetter, textKeyThemeBack, "T"),
		act(actLanguage, tui.LevelLetter, textKeyLanguage, "l"),
		act(actIcons, tui.LevelLetter, textKeyIcons, "I"),
		act(actSymbols, tui.LevelLetter, textKeySymbols, "Y"),
		act(actImages, tui.LevelLetter, textKeyImages, "S"),
		act(actMouse, tui.LevelLetter, textKeyMouse, "M"),
		tui.UsageAction(tui.LevelLetter, usageKey),
		act(actFooter, tui.LevelLetter, textKeyFooter, "H"),
		act(actCount, tui.LevelLetter, textKeyCount, "+"),
		act(actWork, tui.LevelLetter, textKeyWork, "b"),
		act(actWorkStop, tui.LevelLetter, textKeyWorkStop, "B"),
		act(actNavigate, tui.LevelLetter, textKeyNavigation, "N"),
		act(actMenu, tui.LevelLetter, tui.TextKeyMenu, "m"),
		act(actBack, tui.LevelGlobal, tui.TextKeyBack, "esc"),
		act(tui.ActionActions, tui.LevelGlobal, tui.TextKeyActions, "k"),
		{ID: tui.ActionActionsF4, Level: tui.LevelGlobal, DefaultKeys: []string{"f4"}, Help: tui.TextKeyActions, SecondWayOf: tui.ActionActions},
		act(actHelp, tui.LevelGlobal, tui.TextKeyHelp, "?"),
		{ID: actHelpF9, Level: tui.LevelGlobal, DefaultKeys: []string{"f9"}, Help: tui.TextKeyHelp, SecondWayOf: actHelp},
		act(actCommands, tui.LevelGlobal, tui.TextKeyCommands, ":"),
		// f8 reaches the command line from a list that filters as typed, where ":" types a character.
		{ID: actCmdF8, Level: tui.LevelGlobal, DefaultKeys: []string{"f8"}, Help: tui.TextKeyCommands, SecondWayOf: actCommands},
		act(actEnter, tui.LevelMove, tui.TextKeyEnter, "enter"),
		act(actUp, tui.LevelMove, tui.TextKeyUp, "up"),
		act(actDown, tui.LevelMove, tui.TextKeyDown, "down"),
		act(actPageUp, tui.LevelMove, tui.TextKeyPageUp, "pgup"),
		act(actPageDown, tui.LevelMove, tui.TextKeyPageDown, "pgdown"),
		act(actFirst, tui.LevelMove, tui.TextKeyFirst, "home"),
		act(actLast, tui.LevelMove, tui.TextKeyLast, "end"),
		act(actSearch, tui.LevelLetter, tui.TextKeySearch, "/"),
		act(actFilter, tui.LevelLetter, tui.TextKeyFilter, "f"),
		act(actToggle, tui.LevelLetter, tui.TextKeyToggle, "space"),
		act(tui.ActionSave, tui.LevelGlobal, tui.TextKeySave, "f2"),
		act(actReset, tui.LevelGlobal, textKeyReset, "ctrl+r"),
		act(actAddCode, tui.LevelGlobal, textKeyAddCode, "f6"),
		act(actDropCode, tui.LevelGlobal, textKeyDropCode, "f7"),
		// The keys of the document tabs type no text, so they act in a document and in the choice as well.
		act(actDocPrev, tui.LevelGlobal, tui.TextDocTabsPrev, "ctrl+pgup"),
		act(actDocNext, tui.LevelGlobal, tui.TextDocTabsNext, "ctrl+pgdown"),
		act(actDocLeft, tui.LevelGlobal, tui.TextDocTabsMoveLeft, "alt+shift+left"),
		act(actDocRight, tui.LevelGlobal, tui.TextDocTabsMoveRight, "alt+shift+right"),
		act(actDocClose, tui.LevelGlobal, tui.TextDocTabsClose, "ctrl+]"),
		act(actDocChoose, tui.LevelGlobal, tui.TextDocTabsAll, "f3"),
		act(actPick, tui.LevelLetter, textKeyPick, "p"),
		act(actSuggest, tui.LevelLetter, textKeySuggest, "s"),
		act(actTake, tui.LevelLetter, textFileTake, "g"),
		act(actClear, tui.LevelLetter, textFileClear, "x"),
		act(actFileRange, tui.LevelLetter, tui.TextFileRange, "v"),
		act(actFileUnselect, tui.LevelLetter, tui.TextFileUnselect, "u"),
		act(actFileSort, tui.LevelLetter, tui.TextFileSort, "O"),
		act(actFileReverse, tui.LevelLetter, tui.TextFileReverse, "Z"),
		act(actFileDirsFirst, tui.LevelLetter, tui.TextFileDirsFirst, "A"),
		act(actFileHidden, tui.LevelLetter, tui.TextFileHidden, "."),
		act(actFileColumns, tui.LevelLetter, tui.TextFileColumns, "K"),
		act(actInfo, tui.LevelLetter, tui.TextKeyInfo, "i"),
		act(actAsk, tui.LevelLetter, textKeyAsk, "a"),
		act(actRename, tui.LevelLetter, tui.TextKeyRename, "r"),
		act(actNotice, tui.LevelLetter, textKeyNotice, "o"),
		// The answers of a question and the copy key of an explanation are overlay levels, which may repeat a
		// key of the main levels.
		act(actYes, tui.LevelConfirm, tui.TextKeyYes, "y"),
		act(actNo, tui.LevelConfirm, tui.TextKeyNo, "n"),
		act(actCopy, tui.LevelHelp, tui.TextKeyCopy, "c"),
		act(actLink, tui.LevelHelp, tui.TextInfoOpenLink, "u"),
		// The overview key of the help repeats the letter of actNotice, which an overlay level may.
		act(actOutline, tui.LevelHelp, tui.TextHelpOutline, "o"),
		act(tui.ActionReload, tui.LevelLetter, tui.TextKeyReload, "R"),
		act(actChatThanks, tui.LevelLetter, textChatThanks, "j"),
		act(actChatLater, tui.LevelLetter, textChatLater, "z"),
	}
	table = append(table, panelKeys()...)
	table = append(table, tui.TextViewActions()...)
	table = append(table, tui.EditorActions()...)
	table = append(table, doctorview.Actions()...)
	for _, a := range tui.LogViewActions() {
		// The default keys of the time column and the period are the workbench's theme switches.
		switch a.ID {
		case tui.ActionLogTimestamps:
			a.DefaultKeys = []string{"h"}
		case tui.ActionLogFilter:
			a.DefaultKeys = []string{"P"}
		}
		table = append(table, a)
	}
	// The keys the settings page binds.
	for i := range table {
		switch table[i].ID {
		case tui.ActionSave, actHelp, actCommands:
			table[i].Rebind = tui.RebindReplace
		case actInfo:
			table[i].Rebind = tui.RebindExtra
		}
		table[i].Explain = explainOf(table[i].ID)
	}
	return table
}
