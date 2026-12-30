package main

import (
	"slices"

	"github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetpick"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
)

// The actions of the program. A click on a target runs the same action as its key. Those that
// change a setting have no key: they run from the command line, and the settings hold the same values.
const (
	actQuit       tui.ActionID = tui.ActionQuit
	actForceQuit  tui.ActionID = tui.ActionForceQuit
	actLeft       tui.ActionID = "left"
	actRight      tui.ActionID = "right"
	actZoneNext   tui.ActionID = "zone.next"
	actZonePrev   tui.ActionID = "zone.prev"
	actTheme      tui.ActionID = "set.theme"
	actThemeBack  tui.ActionID = "set.theme.back"
	actLanguage   tui.ActionID = "set.language"
	actIcons      tui.ActionID = "set.icons"
	actSymbols    tui.ActionID = "set.symbols"
	actPictures   tui.ActionID = "set.pictures"
	actMouse      tui.ActionID = "set.mouse"
	actFooter     tui.ActionID = "set.footer"
	actRightClick tui.ActionID = "set.rightclick"
	actCount      tui.ActionID = "count"
	actCountReset tui.ActionID = "count.reset"
	actFoldAll    tui.ActionID = "fold.all"
	actUnfoldAll  tui.ActionID = "unfold.all"
	actRefill     tui.ActionID = "refill"
	actNextBed    tui.ActionID = "bed.next"
	actWork       tui.ActionID = "work.start"
	actWorkStop   tui.ActionID = "work.stop"
	actNavigate   tui.ActionID = "set.navigation"
	actMenu       tui.ActionID = tui.ActionMenu

	actBack     tui.ActionID = tui.ActionBack
	actEnter    tui.ActionID = "enter"
	actUp       tui.ActionID = "up"
	actDown     tui.ActionID = "down"
	actPageUp   tui.ActionID = "page.up"
	actPageDown tui.ActionID = "page.down"
	actFirst    tui.ActionID = "first"
	actLast     tui.ActionID = "last"
	actHelp     tui.ActionID = tui.ActionHelp
	actHelpF9   tui.ActionID = tui.ActionHelpF9
	actInfo     tui.ActionID = tui.ActionInfo
	actCommands tui.ActionID = tui.ActionCommand
	actCmdF8    tui.ActionID = "command.f8"
	actAsk      tui.ActionID = "ask"
	actRename   tui.ActionID = tui.ActionRename
	actNotice   tui.ActionID = "notice"
	actYes      tui.ActionID = "answer.yes"
	actNo       tui.ActionID = "answer.no"
	actCopy     tui.ActionID = tui.ActionCopy
	actLink     tui.ActionID = "link"
	actOutline  tui.ActionID = "help.outline"
	actSearch   tui.ActionID = tui.ActionSearch
	actFilter   tui.ActionID = tui.ActionFilter
	actToggle   tui.ActionID = "toggle"
	actReset    tui.ActionID = "reset"
	actAddCode  tui.ActionID = "code.add"
	actInWindow tui.ActionID = "form.window"
	actDropCode tui.ActionID = "code.drop"
	actPick     tui.ActionID = "pick"
	actSuggest  tui.ActionID = "suggest"
	actSnippets tui.ActionID = "snippets"
	// The direct targets into the settings have no key.
	actGoLook    tui.ActionID = "settings.go.look"
	actGoGeneral tui.ActionID = "settings.go.general"
	actGoKeys    tui.ActionID = "settings.go.keys"
	actGoSources tui.ActionID = "settings.go.sources"
	actGoShared  tui.ActionID = "settings.go.shared"

	actSnipNew  tui.ActionID = "snippets.new"
	actSnipEdit tui.ActionID = "snippets.edit"
	actTake     tui.ActionID = "take"
	actClear    tui.ActionID = "clear"
	// actRemoveAll empties the messages.
	actRemoveAll tui.ActionID = "messages.clear"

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
	actFileBar       tui.ActionID = "file.bar"

	// The quick replies of the chat; the other actions of the views are the kit's own, see tui.LogViewActions.
	actChatThanks tui.ActionID = "chat.thanks"
	actChatLater  tui.ActionID = "chat.later"
)

// Pages of the tabs that own actions: the key of a page is its area and tab, as the demo names them elsewhere.
func pageOf(area tui.AreaID, tab tui.TabID) string { return string(area) + "/" + string(tab) }

// pageExplain is the page of the explanation, where the copy key acts.
const pageExplain = "explanation"

// pageSnippets is the page of the window of the snippets, where the keys of its form act.
const pageSnippets = "snippets"

// page is the page of the open tab.
func (m *model) page() string {
	if g, ok := m.live().(*gardenBlock); ok {
		return g.page(m)
	}
	return pageOf(m.area, m.tab())
}

// pageKeys is the key table as the open page sees it; a component built or opened for a page gets this view.
func (m *model) pageKeys() *tui.Keymap {
	if m.sidebarForm() {
		return m.keys.Page(sidebarPage(m.page()))
	}
	return m.keys.Page(m.page())
}

// tabKeys is the key table as the page of a tab sees it, for a block built before its tab is open.
func (m *model) tabKeys(area tui.AreaID, tab tui.TabID) *tui.Keymap {
	return m.keys.Page(pageOf(area, tab))
}

// onPages ties the actions to the pages; the table keeps every action at its page, so a key a tab does not use is
// free for the other tabs.
func onPages(actions []tui.Action, pages ...string) []tui.Action {
	for i := range actions {
		actions[i].Pages = slices.Clone(pages)
	}
	return actions
}

// savedPages are the tabs with a form that is saved; the filter of the log view is one too.
var savedPages = []string{pageOf("forms", "fields"), pageOf("forms", "dates"), pageOf("forms", "paths"), pageOf("forms", "static"), pageOf("forms", "codes"),
	pageOf("forms", "long"), pageOf("forms", "entries"), pageOf("views", "log"), pageOf("settings", "page")}

// formPages are the tabs with a form, whose keys a form needs.
var formPages = savedPages

// actionIcons are the icons of the program's own actions; those of the kit bring theirs.
var actionIcons = map[tui.ActionID]tui.IconName{
	actEnter: icons.ExternalLink, actLink: icons.ExternalLink, actYes: icons.Check, actNo: icons.Cross,
	actCount: icons.CirclePlus, actCountReset: icons.CircleMinus, actFoldAll: icons.CircleMinus, actUnfoldAll: icons.CirclePlus,
	actRefill: icons.Exchange, actNextBed: icons.SkipForward, actWork: icons.Play, actWorkStop: icons.Stop,
	actAsk: icons.Help, actNotice: icons.Bell, actReset: icons.Exchange, actRemoveAll: icons.Trash,
	actAddCode: icons.Plus, actDropCode: icons.Trash, actInWindow: icons.Window, actSymbols: icons.Palette,
	actPick: icons.List, actSuggest: icons.Lightbulb, actSnippets: icons.Clipboard, actSnipNew: icons.Plus,
	actSnipEdit: icons.Edit, actTake: icons.Check, actClear: icons.Cross,
	actDocClose: icons.Cross, actDocChoose: icons.Files,
	actFileRange: icons.List, actFileUnselect: icons.CircleMinus, actFileSort: icons.SortAscending,
	actFileReverse: icons.SortDescending, actFileDirsFirst: icons.Folder, actFileHidden: icons.Eye,
	actFileColumns: icons.LayoutList, actFileBar: icons.Exchange, actChatThanks: icons.Heart, actChatLater: icons.Clock,
	panelActions[0]: icons.LayoutList, panelActions[1]: icons.LayoutGrid, panelActions[2]: icons.LayoutDashboard,
}

// keyTable is the key table of the program: the standard actions of the kit that the program has, the fixed
// keys every terminal interface shares, then the actions of single tabs, each bound to its page.
func keyTable() []tui.Action {
	act := func(id tui.ActionID, level tui.KeyLevel, help tui.TextID, keys ...string) tui.Action {
		return tui.Action{ID: id, Level: level, DefaultKeys: keys, Help: help}
	}
	own := func(pages []string, a ...tui.Action) []tui.Action { return onPages(a, pages...) }
	var table []tui.Action
	sample, suggested := gardenKeys()
	for _, a := range tui.StandardActions() {
		switch a.ID {
		case tui.ActionLock:
			continue // the program has no such action
		case tui.ActionCopy: // the sample list copies, and so does the explanation
			a.Pages = append(sample[a.ID], pageExplain)
		case tui.ActionDelete:
			a.Pages = append(sample[a.ID], pageMessages)
		case tui.ActionRename:
			a.Pages = append(sample[a.ID], pageOf("dialogs", "input"))
		case tui.ActionFilter:
			a.Pages = append(sample[a.ID], pageOf("lists", "filter"))
		case tui.ActionSave:
			a.Pages = append(slices.Clone(savedPages), pageOf("views", "editor"), pageOf("views", "formatted"), pageSnippets)
		case tui.ActionReload:
			a.Pages = append(sample[a.ID], pageOf("views", "doctor"))
		default:
			if pages, ok := sample[a.ID]; ok {
				a.Pages = pages
			}
		}
		table = append(table, a)
	}
	table = append(table, suggested...)
	table = append(table,
		// f8 reaches the command line from a list that filters as typed, where ":" types a character.
		tui.Action{ID: actCmdF8, Level: tui.LevelGlobal, DefaultKeys: []string{"f8"}, Help: tui.TextKeyCommands, Explain: tui.TextExplainCommands, SecondWayOf: actCommands},
		act(actLeft, tui.LevelMove, tui.TextKeyLeft, "left"),
		act(actRight, tui.LevelMove, tui.TextKeyRight, "right"),
		act(actZoneNext, tui.LevelMove, textKeyZone, "tab"),
		act(actZonePrev, tui.LevelMove, textKeyZone, "shift+tab"),
		act(actEnter, tui.LevelMove, tui.TextKeyEnter, "enter"),
		act(actUp, tui.LevelMove, tui.TextKeyUp, "up"),
		act(actDown, tui.LevelMove, tui.TextKeyDown, "down"),
		act(actPageUp, tui.LevelMove, tui.TextKeyPageUp, "pgup"),
		act(actPageDown, tui.LevelMove, tui.TextKeyPageDown, "pgdown"),
		act(actFirst, tui.LevelMove, tui.TextKeyFirst, "home"),
		act(actLast, tui.LevelMove, tui.TextKeyLast, "end"),
		// The answers of a question are overlay levels, which may repeat a key of the main levels.
		act(actYes, tui.LevelConfirm, tui.TextKeyYes, "y"),
		act(actNo, tui.LevelConfirm, tui.TextKeyNo, "n"),
		act(actLink, tui.LevelHelp, tui.TextInfoOpenLink, "u"),
		// The overview key of the help repeats the letter of actNotice, which an overlay level may.
		act(actOutline, tui.LevelHelp, tui.TextHelpOutline, "o"),
	)
	table = append(table, own(append(slices.Clone(formPages), pageOf("lists", "ticks"), pageOf("pickers", "files"), pageOf("pickers", "tree"), pageSnippets), act(actToggle, tui.LevelLetter, tui.TextKeyToggle, "space"))...)
	// The keys of the document tabs type no text, so they act in a document and in the choice as well.
	table = append(table, own([]string{pageOf("views", "docs")},
		act(actDocPrev, tui.LevelGlobal, tui.TextDocTabsPrev, "ctrl+pgup"),
		act(actDocNext, tui.LevelGlobal, tui.TextDocTabsNext, "ctrl+pgdown"),
		act(actDocLeft, tui.LevelGlobal, tui.TextDocTabsMoveLeft, "alt+shift+left"),
		act(actDocRight, tui.LevelGlobal, tui.TextDocTabsMoveRight, "alt+shift+right"),
		act(actDocClose, tui.LevelGlobal, tui.TextDocTabsClose, "ctrl+]"),
		act(actDocChoose, tui.LevelGlobal, tui.TextDocTabsAll, "f3"))...)
	table = append(table, own([]string{pageOf("overview", "icons")}, act(actSymbols, tui.LevelLetter, textKeySymbols, "Y"))...)
	table = append(table, own([]string{pageOf("frame", "mouse")}, act(actCount, tui.LevelLetter, textKeyCount, "+"),
		act(actCountReset, tui.LevelLetter, textKeyCountReset, "x"))...)
	table = append(table, own([]string{pageOf("frame", "work")},
		act(actWork, tui.LevelLetter, textKeyWork, "s"),
		act(actWorkStop, tui.LevelLetter, textKeyWorkStop, "S"))...)
	table = append(table, panelKeys()...)
	table = append(table, own([]string{pageOf("lists", "folding")},
		act(actFoldAll, tui.LevelLetter, textKeyFoldAll, "-"),
		act(actUnfoldAll, tui.LevelLetter, textKeyUnfoldAll, "+"))...)
	table = append(table, own([]string{pageOf("lists", "cards")}, act(actNextBed, tui.LevelLetter, textKeyNextBed, "j"))...)
	table = append(table, own([]string{pageOf("lists", "notices")}, act(actRefill, tui.LevelLetter, textKeyRefill, "t"))...)
	table = append(table, own([]string{pageOf("dialogs", "question")}, act(actAsk, tui.LevelLetter, textKeyAsk, "a"))...)
	table = append(table, own([]string{pageOf("dialogs", "notice")}, act(actNotice, tui.LevelLetter, textKeyNotice, "o"))...)
	table = append(table, own([]string{pageOf("pickers", "choose")}, act(actPick, tui.LevelLetter, textKeyPick, "p"))...)
	table = append(table, own([]string{pageOf("pickers", "suggest")}, act(actSuggest, tui.LevelLetter, textKeySuggest, "s"))...)
	table = append(table, own([]string{pageOf("pickers", "snippets")}, act(actSnippets, tui.LevelLetter, textKeySnippets, "t"))...)
	// The list searches as typed, so the keys of its form type no character.
	table = append(table, own([]string{pageSnippets},
		act(actSnipNew, tui.LevelGlobal, snippetpick.TextButtonNew, "f6"),
		act(actSnipEdit, tui.LevelGlobal, snippetpick.TextButtonEdit, "f7"))...)
	filePages := []string{pageOf("pickers", "files"), pageOf("pickers", "tree")}
	table = append(table, own(filePages,
		act(actTake, tui.LevelLetter, textFileTake, "g"),
		act(actClear, tui.LevelLetter, textFileClear, "x"),
		act(actFileRange, tui.LevelLetter, tui.TextFileRange, "v"),
		act(actFileUnselect, tui.LevelLetter, tui.TextFileUnselect, "u"),
		act(actFileColumns, tui.LevelLetter, tui.TextFileColumns, "K"),
		act(actFileBar, tui.LevelLetter, textFileBar, "B"))...)
	table = append(table, own(append(slices.Clone(filePages), pageOf("lists", "files")),
		act(actFileSort, tui.LevelLetter, tui.TextFileSort, "O"),
		act(actFileReverse, tui.LevelLetter, tui.TextFileReverse, "Z"),
		act(actFileDirsFirst, tui.LevelLetter, tui.TextFileDirsFirst, "A"),
		act(actFileHidden, tui.LevelLetter, tui.TextFileHidden, "."))...)
	table = append(table, own([]string{pageOf("forms", "fields"), pageOf("forms", "dates"), pageOf("forms", "paths"), pageOf("forms", "static"),
		pageOf("forms", "entries"), pageOf("views", "docs")}, act(actReset, tui.LevelGlobal, textKeyReset, "ctrl+r"))...)
	table = append(table, own([]string{pageOf("forms", "long")}, act(actInWindow, tui.LevelGlobal, textKeyInWindow, "f6"))...)
	table = append(table, own([]string{pageOf("forms", "codes")},
		act(actAddCode, tui.LevelGlobal, textKeyAddCode, "f6"),
		act(actDropCode, tui.LevelGlobal, textKeyDropCode, "f7"))...)
	table = append(table, own([]string{pageOf("views", "chat")},
		act(actChatThanks, tui.LevelLetter, textChatThanks, "j"),
		act(actChatLater, tui.LevelLetter, textChatLater, "z"))...)
	table = append(table, tui.InboxAction(tui.LevelLetter, "N"))
	table = append(table, own([]string{pageMessages}, act(actRemoveAll, tui.LevelLetter, tui.TextInboxRemoveAll, "D"))...)
	table = append(table, onPages(tui.TextViewActions(), pageOf("views", "text"))...)
	table = append(table, onPages(tui.EditorActions(), pageOf("views", "editor"), pageOf("views", "formatted"))...)
	table = append(table, onPages(tui.EditorFormatActions(), pageOf("views", "formatted"))...)
	table = append(table, onPages(tui.MarkdownViewActions(), pageOf("views", "markdown"))...)
	table = append(table, onPages(doctorview.Actions(), pageOf("views", "doctor"))...)
	for _, a := range tui.LogViewActions() {
		a.Pages = []string{pageOf("views", "log")}
		if a.ID == tui.ActionLogNextMatch || a.ID == tui.ActionLogPrevMatch || a.ID == tui.ActionLogWrap {
			a.Pages = append(a.Pages, pageOf("views", "text"))
		}
		if a.ID == tui.ActionLogNextMatch || a.ID == tui.ActionLogPrevMatch {
			a.Pages = append(a.Pages, pageOf("views", "markdown"))
		}
		table = append(table, a)
	}
	table = sidebarTwins(table)
	// The keys the settings bind.
	for i := range table {
		switch table[i].ID {
		case tui.ActionSave, actHelp, actCommands:
			table[i].Rebind = tui.RebindReplace
		case actInfo:
			table[i].Rebind = tui.RebindExtra
		}
		if table[i].Explain == "" {
			table[i].Explain = explainOf(table[i].ID)
		}
		if name, ok := actionIcons[table[i].ID]; ok {
			table[i].IconName = name
		}
	}
	return table
}
