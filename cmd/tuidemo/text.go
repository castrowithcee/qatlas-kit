package main

import (
	"maps"

	"github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetmanage"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetpick"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The texts of the program. The IDs are stable and untranslated; a text names the key of an action as
// "{action}", so a rebinding shows in every text.
const (
	textProduct tui.TextID = "demo.product"

	textKeyZone       tui.TextID = "demo.key.zone"
	textKeyTheme      tui.TextID = "demo.key.theme"
	textKeyLanguage   tui.TextID = "demo.key.language"
	textKeyThemeBack  tui.TextID = "demo.key.theme.back"
	textKeyIcons      tui.TextID = "demo.key.icons"
	textKeyMouse      tui.TextID = "demo.key.mouse"
	textKeyRightClick tui.TextID = "demo.key.rightclick"
	textKeyCount      tui.TextID = "demo.key.count"
	textKeyCountReset tui.TextID = "demo.key.count.reset"
	textKeyNavigation tui.TextID = "demo.key.navigation"
	textUsageLeft     tui.TextID = "demo.usage.left"
	textUsageRight    tui.TextID = "demo.usage.right"
	textKeyFooter     tui.TextID = "demo.key.footer"

	textHintStep tui.TextID = "demo.hint.step"
	textHintZone tui.TextID = "demo.hint.zone"
	textHintOpen tui.TextID = "demo.hint.open"

	textAreaOverview tui.TextID = "demo.area.overview"
	textAreaFrame    tui.TextID = "demo.area.frame"
	textAreaSettings tui.TextID = "demo.area.settings"

	// The short forms the tab lines take as room runs out.
	textAreaSettingsShort tui.TextID = "demo.area.settings.short"
	textAreaDialogsShort  tui.TextID = "demo.area.dialogs.short"
	textTabSampleShort    tui.TextID = "demo.tab.sample.short"

	textTabAbout   tui.TextID = "demo.tab.about"
	textTabSample  tui.TextID = "demo.tab.sample"
	textTabMetrics tui.TextID = "demo.tab.metrics"
	textTabTabs    tui.TextID = "demo.tab.tabs"
	textTabMouse   tui.TextID = "demo.tab.mouse"
	textTabWork    tui.TextID = "demo.tab.work"
	textTabInput   tui.TextID = "demo.tab.input"

	textAboutHeading tui.TextID = "demo.about.heading"
	textAboutBody    tui.TextID = "demo.about.body"
	textAboutKeys    tui.TextID = "demo.about.keys"

	textSampleTitle tui.TextID = "demo.sample.title"
	textSampleNote  tui.TextID = "demo.sample.note"
	textSampleName  tui.TextID = "demo.sample.name"
	textSampleBed   tui.TextID = "demo.sample.bed"
	textSampleDate  tui.TextID = "demo.sample.date"

	textMetricsHeading  tui.TextID = "demo.metrics.heading"
	textMetricsBody     tui.TextID = "demo.metrics.body"
	textMetricsTrend    tui.TextID = "demo.metrics.trend"
	textSecBars         tui.TextID = "demo.section.bars"
	textSecTrend        tui.TextID = "demo.section.trend"
	textSecTrendShort   tui.TextID = "demo.section.trend.short"
	textSecCards        tui.TextID = "demo.section.cards"
	textMetricCPU       tui.TextID = "demo.metrics.cpu"
	textMetricMemory    tui.TextID = "demo.metrics.memory"
	textMetricDisk      tui.TextID = "demo.metrics.disk"
	textMetricSwap      tui.TextID = "demo.metrics.swap"
	textMetricGPU       tui.TextID = "demo.metrics.gpu"
	textMetricGPUMemory tui.TextID = "demo.metrics.gpu.memory"
	textMetricNet       tui.TextID = "demo.metrics.net"
	textMetricNetIn     tui.TextID = "demo.metrics.net.in"
	textMetricNetOut    tui.TextID = "demo.metrics.net.out"
	textMetricOf        tui.TextID = "demo.metrics.of"
	textMetricNA        tui.TextID = "demo.metrics.na"
	textMetricWaiting   tui.TextID = "demo.metrics.waiting"
	textMetricOK        tui.TextID = "demo.metrics.ok"
	textMetricWarn      tui.TextID = "demo.metrics.warn"
	textMetricCritical  tui.TextID = "demo.metrics.critical"
	textGradHeading     tui.TextID = "demo.metrics.gradient.heading"
	textGradLoad        tui.TextID = "demo.metrics.gradient.load"
	textGradCategory    tui.TextID = "demo.metrics.gradient.category"
	textChartHeading    tui.TextID = "demo.metrics.chart.heading"
	textChartAreaHeight tui.TextID = "demo.metrics.chart.area.height"
	textChartAreaValue  tui.TextID = "demo.metrics.chart.area.value"
	textChartLineHeight tui.TextID = "demo.metrics.chart.line.height"
	textChartLineValue  tui.TextID = "demo.metrics.chart.line.value"
	textBarBraille      tui.TextID = "demo.metrics.bar.braille"
	textBarBlock        tui.TextID = "demo.metrics.bar.block"
	textBarPartial      tui.TextID = "demo.metrics.bar.partial"
	textDefault         tui.TextID = "demo.default"

	textTabsHeading tui.TextID = "demo.tabs.heading"
	textTabsBody    tui.TextID = "demo.tabs.body"
	textTabsFocus   tui.TextID = "demo.tabs.focus"

	textMouseHeading  tui.TextID = "demo.mouse.heading"
	textMouseBody     tui.TextID = "demo.mouse.body"
	textMouseLast     tui.TextID = "demo.mouse.last"
	textMouseNone     tui.TextID = "demo.mouse.none"
	textMouseWheel    tui.TextID = "demo.mouse.wheel"
	textMouseCount    tui.TextID = "demo.mouse.count"
	textMouseCountTip tui.TextID = "demo.mouse.count.tip"
	textMouseButton   tui.TextID = "demo.mouse.button"

	textStatusWork tui.TextID = "demo.status.work"

	textReleaseFound     tui.TextID = "demo.release.found"
	textReleaseInstalled tui.TextID = "demo.release.installed"

	textWorkBody    tui.TextID = "demo.work.body"
	textWorkStarted tui.TextID = "demo.work.started"
	textWorkStopped tui.TextID = "demo.work.stopped"
	textKeyWork     tui.TextID = "demo.key.work"
	textKeyWorkStop tui.TextID = "demo.key.workstop"

	textKeyAsk    tui.TextID = "demo.key.ask"
	textKeyNotice tui.TextID = "demo.key.notice"

	textAreaDialogs tui.TextID = "demo.area.dialogs"
	textAreaHelp    tui.TextID = "demo.area.help"

	textTabQuestion tui.TextID = "demo.tab.question"
	textTabNotice   tui.TextID = "demo.tab.notice"
	textTabHelp     tui.TextID = "demo.tab.help"
	textTabExplain  tui.TextID = "demo.tab.explain"
	textTabCommands tui.TextID = "demo.tab.commands"

	textBodyQuestion tui.TextID = "demo.body.question"
	textBodyInput    tui.TextID = "demo.body.input"
	textBodyNotice   tui.TextID = "demo.body.notice"
	textBodyHelp     tui.TextID = "demo.body.help"
	textBodyExplain  tui.TextID = "demo.body.explain"
	textBodyCommands tui.TextID = "demo.body.commands"

	textOK tui.TextID = "demo.ok"

	textAskTitle       tui.TextID = "demo.ask.title"
	textAskQuestion    tui.TextID = "demo.ask.question"
	textAskConsequence tui.TextID = "demo.ask.consequence"
	textAskDetail      tui.TextID = "demo.ask.detail"
	textAskDone        tui.TextID = "demo.ask.done"

	textRenameTitle    tui.TextID = "demo.rename.title"
	textRenameQuestion tui.TextID = "demo.rename.question"
	textRenameEmpty    tui.TextID = "demo.rename.empty"
	textRenameDone     tui.TextID = "demo.rename.done"
	textRenameValue    tui.TextID = "demo.rename.value"

	textNoticeTitle   tui.TextID = "demo.notice.title"
	textNoticeLineOne tui.TextID = "demo.notice.lineone"
	textNoticeLineTwo tui.TextID = "demo.notice.linetwo"
	textNoticeLink    tui.TextID = "demo.notice.link"
	textLinkOpened    tui.TextID = "demo.notice.linkopened"

	textHelpNote tui.TextID = "demo.help.note"

	textExplainTitle tui.TextID = "demo.explain.title"
	textExplainBody  tui.TextID = "demo.explain.body"
	textTermTitle    tui.TextID = "demo.term.title"
	textTermText     tui.TextID = "demo.term.text"

	textCmdOpen    tui.TextID = "demo.cmd.open"
	textCmdOpenSub tui.TextID = "demo.cmd.opensub"

	textChanged  tui.TextID = "demo.changed"
	textTooSmall tui.TextID = "demo.toosmall"

	textAreaLists     tui.TextID = "demo.area.lists"
	textTabListFilter tui.TextID = "demo.tab.list.filter"
	textTabListGroups tui.TextID = "demo.tab.list.groups"
	textTabListTicks  tui.TextID = "demo.tab.list.ticks"

	textNoteListFilter tui.TextID = "demo.note.list.filter"
	textNoteListGroups tui.TextID = "demo.note.list.groups"
	textNoteListTicks  tui.TextID = "demo.note.list.ticks"

	textListTickRecent tui.TextID = "demo.list.tick.recent"
	textListTickPot    tui.TextID = "demo.list.tick.pot"

	textListEmpty     tui.TextID = "demo.list.empty"
	textListBarGroup  tui.TextID = "demo.list.bar.group"
	textListBarNone   tui.TextID = "demo.list.bar.none"
	textListBarPlace  tui.TextID = "demo.list.bar.place"
	textListBarWater  tui.TextID = "demo.list.bar.water"
	textListBarAny    tui.TextID = "demo.list.bar.any"
	textListBarRecent tui.TextID = "demo.list.bar.recent"
	textListOpened    tui.TextID = "demo.list.opened"
	textListTicked    tui.TextID = "demo.list.ticked"

	textAreaForms      tui.TextID = "demo.area.forms"
	textTabFormFields  tui.TextID = "demo.tab.form.fields"
	textTabFormDates   tui.TextID = "demo.tab.form.dates"
	textTabFormPaths   tui.TextID = "demo.tab.form.paths"
	textTabFormStatic  tui.TextID = "demo.tab.form.static"
	textTabFormLong    tui.TextID = "demo.tab.form.long"
	textTabFormCodes   tui.TextID = "demo.tab.form.codes"
	textTabFormEntries tui.TextID = "demo.tab.form.entries"
	textKeyReset       tui.TextID = "demo.key.reset"
	textKeyAddCode     tui.TextID = "demo.key.code.add"
	textKeyInWindow    tui.TextID = "demo.key.form.window"
	textKeyDropCode    tui.TextID = "demo.key.code.drop"

	textNoteFormFields  tui.TextID = "demo.note.form.fields"
	textNoteFormDates   tui.TextID = "demo.note.form.dates"
	textNoteFormPaths   tui.TextID = "demo.note.form.paths"
	textNoteFormStatic  tui.TextID = "demo.note.form.static"
	textNoteFormLong    tui.TextID = "demo.note.form.long"
	textNoteFormCodes   tui.TextID = "demo.note.form.codes"
	textNoteFormEntries tui.TextID = "demo.note.form.entries"

	textFormBedTitle         tui.TextID = "demo.form.bed.title"
	textFormDatesTitle       tui.TextID = "demo.form.dates.title"
	textFormPathsTitle       tui.TextID = "demo.form.paths.title"
	textFormStaticTitle      tui.TextID = "demo.form.static.title"
	textFormLongTitle        tui.TextID = "demo.form.long.title"
	textFormRow              tui.TextID = "demo.form.row"
	textFormFolder           tui.TextID = "demo.form.folder"
	textFormFolderHint       tui.TextID = "demo.form.folder.hint"
	textFormFile             tui.TextID = "demo.form.file"
	textFormFileHint         tui.TextID = "demo.form.file.hint"
	textFormPathsSaved       tui.TextID = "demo.form.paths.saved"
	textFormSave             tui.TextID = "demo.form.save"
	textFormReset            tui.TextID = "demo.form.reset"
	textFormName             tui.TextID = "demo.form.name"
	textFormNameHint         tui.TextID = "demo.form.name.hint"
	textFormNote             tui.TextID = "demo.form.note"
	textFormNoteOK           tui.TextID = "demo.form.note.ok"
	textFormNoteMissing      tui.TextID = "demo.form.note.missing"
	textFormPlace            tui.TextID = "demo.form.place"
	textFormPlaceEast        tui.TextID = "demo.form.place.east"
	textFormPlaceSouth       tui.TextID = "demo.form.place.south"
	textFormPlaceNorth       tui.TextID = "demo.form.place.north"
	textFormExtras           tui.TextID = "demo.form.extras"
	textFormExtraMulch       tui.TextID = "demo.form.extra.mulch"
	textFormExtraNet         tui.TextID = "demo.form.extra.net"
	textFormExtraFrame       tui.TextID = "demo.form.extra.frame"
	textFormCode             tui.TextID = "demo.form.code"
	textFormCodeHint         tui.TextID = "demo.form.code.hint"
	textFormPlanted          tui.TextID = "demo.form.planted"
	textFormPlantedHint      tui.TextID = "demo.form.planted.hint"
	textFormHarvest          tui.TextID = "demo.form.harvest"
	textFormHarvestHint      tui.TextID = "demo.form.harvest.hint"
	textFormNeedName         tui.TextID = "demo.form.need.name"
	textFormNeedNameNext     tui.TextID = "demo.form.need.name.next"
	textFormNoNote           tui.TextID = "demo.form.no.note"
	textFormNeedDay          tui.TextID = "demo.form.need.day"
	textFormNeedDayNext      tui.TextID = "demo.form.need.day.next"
	textFormHarvestEarly     tui.TextID = "demo.form.harvest.early"
	textFormHarvestEarlyNext tui.TextID = "demo.form.harvest.early.next"
	textFormBedSaved         tui.TextID = "demo.form.bed.saved"
	textFormDatesSaved       tui.TextID = "demo.form.dates.saved"
	textFormRefused          tui.TextID = "demo.form.refused"
	textFormCleared          tui.TextID = "demo.form.cleared"
	textFormCodesTitle       tui.TextID = "demo.form.codes.title"
	textFormEntriesTitle     tui.TextID = "demo.form.entries.title"
	textFormEntriesSaved     tui.TextID = "demo.form.entries.saved"
	textFormSteps            tui.TextID = "demo.form.steps"
	textFormTags             tui.TextID = "demo.form.tags"
	textFormTagsHint         tui.TextID = "demo.form.tags.hint"
	textFormCodesSaved       tui.TextID = "demo.form.codes.saved"
	textFormCodesLimit       tui.TextID = "demo.form.codes.limit"
	textFormAddCode          tui.TextID = "demo.form.code.add"
	textFormSoil             tui.TextID = "demo.form.soil"
	textFormInWindow         tui.TextID = "demo.form.window"
	textFormWindowTitle      tui.TextID = "demo.form.window.title"
	textFormLongSaved        tui.TextID = "demo.form.long.saved"
	textFormWindowSaved      tui.TextID = "demo.form.window.saved"
	textFormCode1            tui.TextID = "demo.form.code.1"
	textFormCode2            tui.TextID = "demo.form.code.2"
	textFormCode3            tui.TextID = "demo.form.code.3"
	textFormCode4            tui.TextID = "demo.form.code.4"
	textFormDropCode         tui.TextID = "demo.form.code.drop"

	textAreaPickers      tui.TextID = "demo.area.pickers"
	textTabPickChoose    tui.TextID = "demo.tab.pick.choose"
	textTabPickFiles     tui.TextID = "demo.tab.pick.files"
	textTabPickSuggest   tui.TextID = "demo.tab.pick.suggest"
	textTabPickTree      tui.TextID = "demo.tab.pick.tree"
	textNotePickTree     tui.TextID = "demo.note.pick.tree"
	textFileTop          tui.TextID = "demo.file.top"
	textKeyPick          tui.TextID = "demo.key.pick"
	textKeySuggest       tui.TextID = "demo.key.suggest"
	textKeySnippets      tui.TextID = "demo.key.snippets"
	textTabPickSnippets  tui.TextID = "demo.tab.pick.snippets"
	textNotePickSnippets tui.TextID = "demo.note.pick.snippets"
	textSnippetDone      tui.TextID = "demo.snippet.done"
	textSnippetLine      tui.TextID = "demo.snippet.line"

	textNoteSettingsSnippets tui.TextID = "demo.note.settings.snippets"
	textSnippetsWorks        tui.TextID = "demo.snippets.works"
	textSnippetsAccess       tui.TextID = "demo.snippets.access"
	textSnippetsHostKey      tui.TextID = "demo.snippets.hostkey"
	textSnippetsSlow         tui.TextID = "demo.snippets.slow"
	textSnippetsOffline      tui.TextID = "demo.snippets.offline"
	textSnippetsTaller       tui.TextID = "demo.snippets.taller"
	textNotePickChoose       tui.TextID = "demo.note.pick.choose"
	textNotePickFiles        tui.TextID = "demo.note.pick.files"
	textNotePickSuggest      tui.TextID = "demo.note.pick.suggest"
	textNone                 tui.TextID = "demo.none"

	textPickTitle tui.TextID = "demo.pick.title"
	textPickBed   tui.TextID = "demo.pick.bed"
	textPickDone  tui.TextID = "demo.pick.done"
	textPickNote  tui.TextID = "demo.pick.note"

	textPickPlants tui.TextID = "demo.pick.plants"
	textPickAbout  tui.TextID = "demo.pick.about"
	textPickBedRow tui.TextID = "demo.pick.bedrow"

	textFileRoot      tui.TextID = "demo.file.root"
	textFileTake      tui.TextID = "demo.file.take"
	textFileClear     tui.TextID = "demo.file.clear"
	textFileBar       tui.TextID = "demo.file.optionsbar"
	textFileChosen    tui.TextID = "demo.file.chosen"
	textFileChosenMsg tui.TextID = "demo.file.chosen.msg"
	textFileNeedFile  tui.TextID = "demo.file.need"
	textFileLinkOut   tui.TextID = "demo.file.link.out"

	textSuggestTitle    tui.TextID = "demo.suggest.title"
	textSuggestQuestion tui.TextID = "demo.suggest.question"
	textSuggestEmpty    tui.TextID = "demo.suggest.empty"
	textSuggestDone     tui.TextID = "demo.suggest.done"
	textSuggestPath     tui.TextID = "demo.suggest.path"

	textAreaViews         tui.TextID = "demo.area.views"
	textTabViewText       tui.TextID = "demo.tab.view.text"
	textTabViewEditor     tui.TextID = "demo.tab.view.editor"
	textTabViewMarkdown   tui.TextID = "demo.tab.view.markdown"
	textTabViewFormatted  tui.TextID = "demo.tab.view.formatted"
	textNoteViewFormatted tui.TextID = "demo.note.view.formatted"
	textNoteViewMarkdown  tui.TextID = "demo.note.view.markdown"
	textMarkdownLink      tui.TextID = "demo.markdown.link"
	textNoteViewEditor    tui.TextID = "demo.note.view.editor"
	textEditorSaved       tui.TextID = "demo.editor.saved"
	textTabViewLog        tui.TextID = "demo.tab.view.log"
	textTabViewChat       tui.TextID = "demo.tab.view.chat"
	textNoteViewText      tui.TextID = "demo.note.view.text"
	textNoteViewLog       tui.TextID = "demo.note.view.log"
	textNoteViewChat      tui.TextID = "demo.note.view.chat"

	textTabViewDocs         tui.TextID = "demo.tab.view.docs"
	textNoteViewDocs        tui.TextID = "demo.note.view.docs"
	textDocCloseTitle       tui.TextID = "demo.doc.close.title"
	textDocCloseQuestion    tui.TextID = "demo.doc.close.question"
	textDocCloseConsequence tui.TextID = "demo.doc.close.consequence"
	textDocReset            tui.TextID = "demo.doc.reset"

	textRevealTitle       tui.TextID = "demo.reveal.title"
	textRevealQuestion    tui.TextID = "demo.reveal.question"
	textRevealConsequence tui.TextID = "demo.reveal.consequence"
	textRevealDone        tui.TextID = "demo.reveal.done"

	textLogReloaded tui.TextID = "demo.log.reloaded"

	textChatEmpty      tui.TextID = "demo.chat.empty"
	textChatThanks     tui.TextID = "demo.chat.thanks"
	textChatLater      tui.TextID = "demo.chat.later"
	textChatThanksText tui.TextID = "demo.chat.thanks.text"
	textChatLaterText  tui.TextID = "demo.chat.later.text"
	textChatYou        tui.TextID = "demo.chat.you"
	textChatDelivered  tui.TextID = "demo.chat.delivered"
	textChatAnswer     tui.TextID = "demo.chat.answer"
	textChatSent       tui.TextID = "demo.chat.sent"
)

// catalog returns the texts of the program in English and German.
func catalog() i18n.Catalogs[tui.TextID] {
	cat := baseCatalog()
	for _, extra := range []i18n.Catalogs[tui.TextID]{doctorview.Catalog(), snippetpick.Catalog(), snippetmanage.Catalog(), doctorCatalog(), explainCatalog(), panelsCatalog(), timelineCatalog(), foldingCatalog(), cardsCatalog(), noticesCatalog(), iconsCatalog(), settingsCatalog(), animationsCatalog(), imageCatalog(), gardenCatalog(), statusEntryCatalog(), colorsCatalog(), colorListsCatalog()} {
		for lang, texts := range extra {
			maps.Copy(cat[lang], texts)
		}
	}
	return cat
}

func baseCatalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			textProduct: "Kit workbench",

			textKeyZone:       "move focus",
			textKeyTheme:      "switch theme",
			textKeyThemeBack:  "switch theme back",
			textKeyLanguage:   "switch language",
			textKeyIcons:      "switch icons",
			textKeyMouse:      "switch mouse",
			textKeyRightClick: "switch right click",
			textKeyCount:      "count",
			textKeyCountReset: "reset",
			textKeyNavigation: "switch navigation",
			textUsageLeft:     "left",
			textUsageRight:    "right",
			textKeyFooter:     "switch footer",

			textHintStep: "step",
			textHintZone: "focus",
			textHintOpen: "open",

			textAreaOverview:      "Overview",
			textAreaFrame:         "Frame",
			textAreaSettings:      "Settings",
			textAreaSettingsShort: "Set",
			textAreaDialogsShort:  "Dlg",
			textTabSampleShort:    "Sample",

			textTabAbout:   "About",
			textTabSample:  "Sample data",
			textTabMetrics: "Metrics",
			textTabTabs:    "Tabs",
			textTabMouse:   "Mouse",
			textTabWork:    "Work",
			textTabHeat:    "Heatmap",
			textTabInput:   "Input",

			textAboutHeading: "Terminal building blocks at work",
			textAboutBody: "Every tab shows one group of blocks with invented data. Open the overview of all areas with {menu}, " +
				"step with {left} and {right}, move the focus between navigation and content with {zone.next}. " +
				"Everything also works by click while the mouse is on.",
			textAboutKeys: "Theme, language, icons, pictures and mouse are values of the settings. {quit} quits.",

			textSecHeatCols:      "Heatmap, weeks as columns",
			textSecHeatColsShort: "Weeks",
			textSecHeatRows:      "Heatmap, weeks as rows",
			textSecHeatRowsShort: "Rows",
			textHeatHeading:      "Heatmap over days",
			textHeatBody: "Invented values per day, shown in both forms of a day: in the braille block the dots rise with the level, in the square only the colour tells it. The level, from the empty cell " +
				"to the strongest, follows the quartiles of the days with a value. Without colour, with 16 colours and in ASCII a " +
				"character carries the level. A cross marks a flagged day and an ellipsis a day the tool marks as a gap. Both stand in " +
				"place of the level. Days after today stay empty.",
			textHeatBraille:   "Braille block",
			textHeatSquare:    "Square (default)",
			textHeatTooNarrow: "Too narrow.",

			textMetricsHeading: "Metrics at a glance",
			textMetricsBody: "The last measurement of this machine, one display per section of this tab: bars, a sparkline " +
				"of the CPU and cards, with one per graphics card. The level of a bar shows in the word beside it, never in colour alone.",
			textMetricsTrend:    "CPU load, recent measurements",
			textSecBars:         "Level bars",
			textSecTrend:        "Load trend",
			textSecTrendShort:   "Trend",
			textSecCards:        "Cards",
			textMetricCPU:       "CPU",
			textMetricMemory:    "Memory",
			textMetricDisk:      "Disk",
			textMetricSwap:      "Swap",
			textMetricGPU:       "GPU %s",
			textMetricGPUMemory: "GPU %s memory",
			textMetricNet:       "Network",
			textMetricNetIn:     "In %s/s",
			textMetricNetOut:    "Out %s/s",
			textMetricOf:        "%s of %s",
			textMetricNA:        "not available",
			textMetricWaiting:   "measuring ...",
			textMetricOK:        "ok",
			textMetricWarn:      "warning",
			textMetricCritical:  "critical",
			textGradHeading:     "Segment variants, the colour follows the position on the whole scale",
			textGradLoad:        "load",
			textGradCategory:    "category",
			textChartHeading:    "Charts, the looks side by side: area or line, colour by height or by value",
			textChartAreaHeight: "area, colour by height (default)",
			textChartAreaValue:  "area, colour by value",
			textChartLineHeight: "line, colour by height",
			textChartLineValue:  "line, colour by value",
			textBarBraille:      "braille",
			textBarBlock:        "block",
			textBarPartial:      "partial",
			textDefault:         "(default)",

			textSampleTitle: "Garden journal",
			textSampleNote:  "invented data",
			textSampleName:  "Plant",
			textSampleBed:   "Bed",
			textSampleDate:  "Watered",

			textTabsHeading: "Tabs and sub-tabs",
			textTabsBody: "With tabs as the form of the navigation, the tab line holds one tab per group of blocks, the line below it the sub-tabs of the open " +
				"tab. Both can be clicked. A narrow terminal first gives the inactive tabs their short form, then shows a " +
				"window around the open one. The counters at its sides (\u2039+n and +n\u203a) open the list of the rest.",
			textTabsFocus: "Focus: %s",

			textMouseHeading:  "Mouse probe",
			textMouseBody:     "Click anywhere and turn the wheel: the frame reports what the click hit. {count} or a click on the button counts. A right click on the card opens its menu.",
			textMouseLast:     "Last click: column %d, row %d, hit: %s",
			textMouseNone:     "nothing",
			textMouseWheel:    "Wheel notches: %d",
			textMouseCount:    "Count",
			textMouseCountTip: "Counts how often the button below or its key was used.",
			textMouseButton:   "Count",

			textStatusWork: "working",

			textReleaseFound:     "Pretend check: %s is available",
			textReleaseInstalled: "Pretend update: %s is running now",

			textWorkBody:    "Start the work with {work.start} or its button: a busy mark appears with a wait indicator that turns on the tick of this program, and a click on the mark stops the work ({work.stop}). Without work there is no tick and nothing is redrawn.",
			textWorkStarted: "Work started",
			textWorkStopped: "Work stopped",
			textKeyWork:     "start work",
			textKeyWorkStop: "stop work",

			textKeyAsk:    "ask question",
			textKeyNotice: "show notice",

			textAreaDialogs: "Dialogs",
			textAreaHelp:    "Help",

			textTabQuestion: "Question",
			textTabNotice:   "Notice",
			textTabHelp:     "Help",
			textTabExplain:  "Explanation",
			textTabCommands: "Command line",

			textBodyQuestion: "A question over the screen: {answer.yes} or {answer.no} answers it, {enter} gives the default, {back} cancels. " +
				"The buttons answer by click.",
			textBodyInput:    "A short input: type a name, {enter} takes it, {back} cancels. An empty name is refused inside the dialog.",
			textBodyNotice:   "A calm message without a question, closed with {enter} or {back}.",
			textBodyHelp:     "The help shows topics: {left} and {right} change the topic, {up} and {down} scroll, {help} or {back} closes it.",
			textBodyExplain:  "The explanation of the focused element: {info} or {back} closes it, {copy} hands its text to the terminal for the clipboard.",
			textBodyCommands: "Commands work by name in the action overview: go opens a tab or a view, do runs an action such as a setting. Type to find one, {enter} runs, {back} closes.",

			textOK: "OK",

			textAskTitle:       "Reset counter",
			textAskQuestion:    "Reset the counter?",
			textAskConsequence: "The count of the mouse probe goes back to 0.",
			textAskDetail:      "Current count: %d",
			textAskDone:        "Counter reset",

			textRenameTitle:    "Rename journal",
			textRenameQuestion: "Name of the garden journal:",
			textRenameEmpty:    "The name must not be empty.",
			textRenameDone:     "Journal renamed to %s",
			textRenameValue:    "Herb garden",

			textNoticeTitle:   "Notice",
			textNoticeLineOne: "This is a calm message without a question.",
			textNoticeLineTwo: "Nothing was changed.",
			textNoticeLink:    "More about the garden journal:",
			textLinkOpened:    "The application would now open %s",

			textHelpNote: "Invented help pages.",

			textExplainTitle: "Garden journal",
			textExplainBody:  "The sample data of this workbench is an invented journal of herbs and vegetables in a few beds and pots. No real garden is behind it.",
			textTermTitle:    "Raised bed",
			textTermText:     "A raised bed is a garden bed built above the ground. It is a word of the sample data, not of the kit.",

			textCmdOpen:    "Open the tab %s",
			textCmdOpenSub: "Open the sub-tab %s of %s",

			textChanged:  "%s: %s",
			textTooSmall: "Terminal too small",

			textAreaLists:     "Lists",
			textTabListFilter: "Filter",
			textTabListGroups: "Groups",
			textTabListTicks:  "Ticks",

			textNoteListFilter: "{search} types a filter, {filter} moves to the filter bar: {left} and {right} change a value, " +
				"{enter} opens its values. A click marks a row, a double click or {enter} opens it, and so does a click on open in the bar at the top.",
			textNoteListGroups: "{left} and {right} fold a group, so do {enter} and a click on its row. {search} types a filter. " +
				"A filter opens the groups with hits. A click on an entry opens it at once.",
			textNoteListTicks: "Typing filters. {toggle} ticks the marked row, a group or the row of all. A click on a box does the same. " +
				"The rows under the row of all tick by a trait across the groups. Thyme stays out of the pot row. {back} clears the filter.",

			textListTickRecent: "Recently watered",
			textListTickPot:    "In a pot",

			textListEmpty:     "No plants here. {back} clears the filter.",
			textListBarGroup:  "Group",
			textListBarNone:   "none",
			textListBarPlace:  "by place",
			textListBarWater:  "Watered",
			textListBarAny:    "any time",
			textListBarRecent: "recently",
			textListOpened:    "Opened %s",
			textListTicked:    "Ticked: %d",

			textAreaForms:     "Forms",
			textTabFormFields: "Fields",
			textTabFormDates:  "Dates",
			textTabFormPaths:  "Paths",
			textTabFormStatic: "Read-only",
			textTabFormLong:   "Long",
			textKeyReset:      "reset",

			textNoteFormFields: "A bed to add: {enter} goes on, opens the values of a choice, and {toggle} ticks an extra. {save} checks the form " +
				"and reports what is missing. The name is required. The code is a masked field: what is typed never shows.",
			textNoteFormDates: "{enter}, or a click on the calendar symbol, opens the month: {left} and {right} move a day, {up} and {down} a week, " +
				"{page.up} and {page.down} a month, {first} goes to today. The planting day is required. A harvest has a time.",
			textNoteFormPaths: "Type a path: the entries of the level show below the field, the known folders first. {up} and {down} mark an entry, " +
				"{zone.next} takes it, and with a * the field searches over several levels. The entries come from the folders of this machine.",
			textNoteFormStatic: "No field takes input: the focus lies on the button, and {zone.next} cycles over the buttons.",
			textNoteFormLong:   "Change a bed and scroll: the bar at the foot stays. Empty the soil and go to a bed: its section closes, and a click on the number of changes opens it.",

			textFormBedTitle:         "Add a bed",
			textFormDatesTitle:       "Planting dates",
			textFormPathsTitle:       "Garden paths",
			textFormStaticTitle:      "Bed summary",
			textFormLongTitle:        "Bed list",
			textFormRow:              "Bed",
			textFormFolder:           "Folder",
			textFormFolderHint:       "Type a path: the entries of the level show below. Add * to search, as in ~/*notes.",
			textFormFile:             "File",
			textFormFileHint:         "Folders to go on in and files. A * searches below the folder typed before it.",
			textFormPathsSaved:       "Paths taken: folder %s, file %s",
			textFormSave:             "Save",
			textFormReset:            "Reset",
			textFormName:             "Name",
			textFormNameHint:         "Required, for example Herb corner.",
			textFormNote:             "Note",
			textFormNoteOK:           "ok",
			textFormNoteMissing:      "missing",
			textFormPlace:            "Place",
			textFormPlaceEast:        "East side",
			textFormPlaceSouth:       "South side",
			textFormPlaceNorth:       "North side",
			textFormExtras:           "Extras",
			textFormExtraMulch:       "Mulch",
			textFormExtraNet:         "Net",
			textFormExtraFrame:       "Frame",
			textFormCode:             "Shed code",
			textFormCodeHint:         "An invented code. It is never shown.",
			textFormPlanted:          "Planting day",
			textFormPlantedHint:      "Required, as YYYY-MM-DD, or pick it in the calendar.",
			textFormHarvest:          "Harvest",
			textFormHarvestHint:      "Optional, as YYYY-MM-DD HH:MM, after the planting day.",
			textFormNeedName:         "The name is empty.",
			textFormNeedNameNext:     "Type a name for the bed.",
			textFormNoNote:           "Without a note the bed is hard to tell from the others. You can still save.",
			textFormNeedDay:          "The planting day is empty.",
			textFormNeedDayNext:      "Type a day or pick one in the calendar.",
			textFormHarvestEarly:     "The harvest is before the planting day.",
			textFormHarvestEarlyNext: "Pick a later time.",
			textFormBedSaved:         "Added bed %s with %d extras",
			textFormDatesSaved:       "Planting on %s saved",
			textFormRefused:          "Not saved: see the form",
			textFormCleared:          "Form cleared",
			textTabFormCodes:         "Codes",
			textKeyAddCode:           "add code",
			textKeyInWindow:          "in a window",
			textKeyDropCode:          "remove code",
			textNoteFormCodes: "Type invented codes, then {code.add} adds a field and {code.drop} removes the last one. The form is built anew each time, " +
				"yet what is typed into the other fields stays. It is masked and the workbench never reads it back.",
			textFormCodesTitle: "Shed codes",
			textTabFormEntries: "Entries",
			textNoteFormEntries: "The first field takes several lines and grows with them. The second takes tags: {enter} or a comma makes one, " +
				"and typing \"h\" or \"s\" offers some.",
			textFormEntriesTitle: "Bed notes",
			textFormEntriesSaved: "Saved %d tags",
			textFormSteps:        "Steps",
			textFormTags:         "Tags",
			textFormTagsHint:     "Enter or a comma adds a tag, backspace removes the last one.",
			textFormCodesSaved:   "Saved %d codes",
			textFormCodesLimit:   "The form holds between one and four codes",
			textFormAddCode:      "Add code",
			textFormSoil:         "Soil",
			textFormInWindow:     "In a window",
			textFormWindowTitle:  "Bed in a window",
			textFormLongSaved:    "Bed list saved",
			textFormWindowSaved:  "Bed saved",
			textFormCode1:        "Code 1",
			textFormCode2:        "Code 2",
			textFormCode3:        "Code 3",
			textFormCode4:        "Code 4",
			textFormDropCode:     "Remove code",

			textAreaPickers:      "Pickers",
			textTabPickChoose:    "Choice",
			textTabPickFiles:     "Files",
			textTabPickTree:      "Tree",
			textFileTop:          "This is the top of the sample folder.",
			textNotePickTree:     "The same folder as a tree, from beds on. {enter}, a double click, {right} or a click on an arrow opens a folder in place, {left} closes it. A double click or {enter} on .. asks for the folder above. A filter keeps the folders above a match and searches what was read. Signs stand at the right, and names take their colour.",
			textTabPickSuggest:   "Suggestions",
			textKeyPick:          "choose bed",
			textKeySuggest:       "enter path",
			textKeySnippets:      "choose snippet",
			textTabPickSnippets:  "Snippets",
			textNotePickSnippets: "{snippets} opens the list of stored commands, texts and scripts of three sources over the screen: typing searches, {zone.next} leads to the filters, {up} and {down} move, {enter} takes one and asks for its values, {back} closes. What others wrote is shown in full before you agree to it. {snippets.new} writes a new one and {snippets.edit} changes the marked one, also of the team. Nothing is ever run. In a shell, run the demo as: tuidemo snippets words. The list then takes a few rows under the input line without the screen, and the finished line stands there to edit: a second {enter} hands it over.",
			textSnippetDone:      "Snippet %s chosen",
			textSnippetLine:      "Line: %s",

			textNoteSettingsSnippets: "Invented servers, nothing leaves this device. Addresses to try:",
			textSnippetsWorks:        "Works: %s",
			textSnippetsAccess:       "Token or deploy key: %s",
			textSnippetsHostKey:      "Unknown server key: %s",
			textSnippetsSlow:         "Slow, cancel it: %s",
			textSnippetsOffline:      "Unreachable: %s",
			textSnippetsTaller:       "A taller window shows example addresses.",
			textNotePickChoose:       "{pick} opens the list of beds over the screen: typing filters, {up} and {down} move, {enter} or a double click takes the marked row, {back} closes.",
			textNotePickFiles:        "Folders and files of a sample folder that the program wrote for this run and removes at the end. {enter} or a double click opens a folder or takes a file, {back} goes up, {take} takes the marked file. {toggle} or a click on a box selects, {file.range} a range. Invented signs: M changed, A new, ! not writable. yields loads 50000 entries in parts.",
			textNotePickSuggest:      "{suggest} opens an input that offers sample paths while you type: {up} and {down} mark one, {zone.next} completes it, {enter} takes the marked one. A folder keeps the input open.",
			textNone:                 "none yet",

			textPickTitle: "Choose a bed",
			textPickBed:   "Bed: %s",
			textPickDone:  "Bed %s chosen",
			textPickNote:  "The watering plan stays tied to the bed you choose here.",

			textPickPlants: "Plants",
			textPickAbout:  "About",
			textPickBedRow: "Last watered on %s. Plants in this bed: %d",

			textFileRoot:      "sample folder",
			textFileTake:      "choose file",
			textFileClear:     "clear chosen file",
			textFileBar:       "move options",
			textFileChosen:    "File: %s",
			textFileChosenMsg: "File %s chosen",
			textFileNeedFile:  "Mark a file, not a folder.",
			textFileLinkOut:   "The link %s leads nowhere below the sample folder, so it stays closed.",

			textSuggestTitle:    "Enter a path",
			textSuggestQuestion: "Path in the sample folder:",
			textSuggestEmpty:    "The path must not be empty.",
			textSuggestDone:     "Path %s taken",
			textSuggestPath:     "Path: %s",

			textAreaViews:        "Views",
			textTabViewText:      "Text",
			textTabViewEditor:    "Editor",
			textTabViewMarkdown:  "Markdown",
			textTabViewFormatted: "Formatted",
			textNoteViewFormatted: "A Markdown text to edit formatted: only the block with the cursor shows its source. A click on a check box ticks it, " +
				"{editor.formatted} switches to the source and back, {save} saves in the memory of the program. {back} leads out of the editor.",
			textNoteViewMarkdown: "A Markdown text shown formatted and read-only. {search} searches, {log.next} and {log.prev} jump between matches, " +
				"{markdown.nextlink} and {markdown.prevlink} mark a link, {enter} or a click opens it. The program only reports its address and opens nothing.",
			textMarkdownLink: "Link not opened: %s",
			textTabViewLog:   "Log",
			textTabViewChat:  "Chat",

			textNoteViewText: "A read-only text with syntax colours. {search} searches, {log.next} and {log.prev} jump between matches, " +
				"{text.numbers} switches the line numbers, {log.wrap} the wrapping. The secret is masked: {text.reveal} asks before it shows it, " +
				"and a second press hides it again.",
			textNoteViewEditor: "A text to edit with syntax colours. {save} saves it in the memory of the program, {editor.undo} and {editor.redo} undo and redo, " +
				"{editor.copy} and {editor.cut} hand the selection to the clipboard, {editor.find} searches and replaces. Shift with a move key or dragging selects. " +
				"{zone.next} indents, so {back} leads out of the editor.",
			textEditorSaved: "Saved in memory, %d bytes",
			textNoteViewLog: "Lines over time with a fixed clock. {log.follow} follows the newest line, {search} searches, {log.wrap} wraps, " +
				"{log.time} shows the time column. {log.filter} opens the period: all, the last n units or a range with dates and calendar.",
			textNoteViewChat: "Messages above a field for several lines: {enter} adds a line break, {zone.next} leads to the send button, " +
				"where {enter} sends. {chat.thanks} and {chat.later} answer the selected message, and {enter} on a message unfolds its details.",

			textTabViewDocs: "Documents",
			textNoteViewDocs: "Tabs of open documents that come and go: {doc.prev} and {doc.next} or the wheel switch, {doc.left}, {doc.right} or a drag move, " +
				"{doc.close}, the close sign or the middle button close. {doc.choose} or the counter at the edge opens a filtered choice of all.",
			textDocCloseTitle:       "Close document",
			textDocCloseQuestion:    "Close %s without saving?",
			textDocCloseConsequence: "The unsaved changes are lost.",
			textDocReset:            "reopen all",

			textRevealTitle:       "Show the secret",
			textRevealQuestion:    "Show the masked secret?",
			textRevealConsequence: "It stays on the screen until you hide it again.",
			textRevealDone:        "Secret shown",

			textLogReloaded: "Period applied: %d of %d lines",

			textChatEmpty:      "No messages yet. Type one and send it.",
			textChatThanks:     "thanks",
			textChatLater:      "later",
			textChatThanksText: "Thanks, that helps.",
			textChatLaterText:  "Later, please.",
			textChatYou:        "You",
			textChatDelivered:  "delivered",
			textChatAnswer:     "Noted: %s",
			textChatSent:       "Message sent",
		},
		i18n.German: {
			textProduct: "Kit-Werkbank",

			textKeyZone:       "Fokus wechseln",
			textKeyTheme:      "Theme wechseln",
			textKeyThemeBack:  "Theme zurück wechseln",
			textKeyLanguage:   "Sprache wechseln",
			textKeyIcons:      "Icons wechseln",
			textKeyMouse:      "Maus umschalten",
			textKeyRightClick: "Rechtsklick umschalten",
			textKeyCount:      "zählen",
			textKeyCountReset: "zurücksetzen",
			textKeyNavigation: "Navigation wechseln",
			textUsageLeft:     "links",
			textUsageRight:    "rechts",
			textKeyFooter:     "Fußzeile umschalten",

			textHintStep: "wechseln",
			textHintZone: "Fokus",
			textHintOpen: "öffnen",

			textAreaOverview:      "Übersicht",
			textAreaFrame:         "Rahmen",
			textAreaSettings:      "Einstellungen",
			textAreaSettingsShort: "Einst",
			textAreaDialogsShort:  "Dlg",
			textTabSampleShort:    "Daten",

			textTabAbout:   "Info",
			textTabSample:  "Beispieldaten",
			textTabMetrics: "Kennzahlen",
			textTabTabs:    "Reiter",
			textTabMouse:   "Maus",
			textTabWork:    "Arbeit",
			textTabHeat:    "Heatmap",
			textTabInput:   "Eingabe",

			textAboutHeading: "Terminal-Bausteine im Betrieb",
			textAboutBody: "Jeder Reiter zeigt eine Gruppe von Bausteinen mit erfundenen Daten. Öffne die Übersicht aller " +
				"Bereiche mit {menu}, wechsle mit {left} und {right}, bewege den Fokus zwischen Navigation und Inhalt mit {zone.next}. " +
				"Alles geht auch per Klick, solange die Maus an ist.",
			textAboutKeys: "Theme, Sprache, Icons, Bilder und Maus sind Werte der Einstellungen. {quit} beendet.",

			textSecHeatCols:      "Heatmap, Wochen als Spalten",
			textSecHeatColsShort: "Wochen",
			textSecHeatRows:      "Heatmap, Wochen als Zeilen",
			textSecHeatRowsShort: "Zeilen",
			textHeatHeading:      "Heatmap über Tage",
			textHeatBody: "Erfundene Werte je Tag, in beiden Formen eines Tages: im Braille-Block steigen die Punkte mit der Stufe, im Quadrat zeigt nur die Farbe sie. Die Stufe, von der leeren Zelle bis zur " +
				"stärksten, folgt den Quartilen der Tage mit Wert. Ohne Farbe, mit 16 Farben und in ASCII trägt ein Zeichen die Stufe. " +
				"Ein Kreuz steht für einen markierten Tag und Auslassungspunkte für eine Lücke, beide anstelle der Stufe. Tage nach " +
				"heute bleiben leer.",
			textHeatBraille:   "Braille-Block",
			textHeatSquare:    "Quadrat (Standard)",
			textHeatTooNarrow: "Zu schmal.",

			textMetricsHeading: "Kennzahlen auf einen Blick",
			textMetricsBody: "Die letzte Messung dieses Rechners, eine Ansicht je Abschnitt dieses Tabs: Balken, Verlaufslinie " +
				"der CPU und Karten, je Grafikkarte eine. Die Stufe eines Balkens steht im Wort daneben, nie nur in der Farbe.",
			textMetricsTrend:    "CPU-Last, letzte Messungen",
			textSecBars:         "Füllstände",
			textSecTrend:        "Lastverlauf",
			textSecTrendShort:   "Verlauf",
			textSecCards:        "Karten",
			textMetricCPU:       "CPU",
			textMetricMemory:    "Speicher",
			textMetricDisk:      "Platte",
			textMetricSwap:      "Swap",
			textMetricGPU:       "GPU %s",
			textMetricGPUMemory: "GPU-Speicher %s",
			textMetricNet:       "Netzwerk",
			textMetricNetIn:     "Ein %s/s",
			textMetricNetOut:    "Aus %s/s",
			textMetricOf:        "%s von %s",
			textMetricNA:        "nicht verfügbar",
			textMetricWaiting:   "Messung läuft ...",
			textMetricOK:        "ok",
			textMetricWarn:      "Warnung",
			textMetricCritical:  "kritisch",
			textGradHeading:     "Segmentformen, die Farbe folgt der Position auf der ganzen Skala",
			textGradLoad:        "Last",
			textGradCategory:    "Kategorie",
			textChartHeading:    "Diagramme, die Gestaltungen nebeneinander: Fläche oder Linie, Farbe nach Höhe oder nach Wert",
			textChartAreaHeight: "Fläche, Farbe nach Höhe (Standard)",
			textChartAreaValue:  "Fläche, Farbe nach Wert",
			textChartLineHeight: "Linie, Farbe nach Höhe",
			textChartLineValue:  "Linie, Farbe nach Wert",
			textBarBraille:      "Braille",
			textBarBlock:        "Block",
			textBarPartial:      "Teilfüllung",
			textDefault:         "(Standard)",

			textSampleTitle: "Gartentagebuch",
			textSampleNote:  "erfundene Daten",
			textSampleName:  "Pflanze",
			textSampleBed:   "Beet",
			textSampleDate:  "Gegossen",

			textTabsHeading: "Reiter und Unterreiter",
			textTabsBody: "Mit Reitern als Form der Navigation hält die Reiterzeile je Gruppe von Bausteinen einen Reiter, die Zeile darunter die Unterreiter " +
				"des offenen Reiters. Beide lassen sich anklicken. Ein schmales Terminal gibt den inaktiven Reitern zuerst ihre Kurzform und zeigt dann einen " +
				"Ausschnitt um den offenen. Die Zähler an dessen Seiten (\u2039+n und +n\u203a) öffnen die Liste der übrigen.",
			textTabsFocus: "Fokus: %s",

			textMouseHeading:  "Maus-Sonde",
			textMouseBody:     "Klicke irgendwo und drehe das Rad: Der Rahmen meldet, was der Klick getroffen hat. {count} oder ein Klick auf die Schaltfläche zählt. Ein Rechtsklick auf die Karte öffnet ihr Menü.",
			textMouseLast:     "Letzter Klick: Spalte %d, Zeile %d, getroffen: %s",
			textMouseNone:     "nichts",
			textMouseWheel:    "Radschritte: %d",
			textMouseCount:    "Zähler",
			textMouseCountTip: "Zählt, wie oft die Schaltfläche darunter oder ihre Taste benutzt wurde.",
			textMouseButton:   "Zählen",

			textStatusWork: "arbeitet",

			textReleaseFound:     "Gespielte Prüfung: %s ist verfügbar",
			textReleaseInstalled: "Gespieltes Update: %s läuft jetzt",

			textWorkBody:    "Starte die Arbeit mit {work.start} oder ihrer Schaltfläche: Es erscheint eine Busy-Marke mit Warteanzeige, die im Takt dieses Programms läuft, und ein Klick auf die Marke hält die Arbeit an ({work.stop}). Ohne Arbeit gibt es keinen Takt und nichts wird neu gezeichnet.",
			textWorkStarted: "Arbeit gestartet",
			textWorkStopped: "Arbeit angehalten",
			textKeyWork:     "Arbeit starten",
			textKeyWorkStop: "Arbeit anhalten",

			textKeyAsk:    "Frage stellen",
			textKeyNotice: "Hinweis zeigen",

			textAreaDialogs: "Dialoge",
			textAreaHelp:    "Hilfe",

			textTabQuestion: "Rückfrage",
			textTabNotice:   "Hinweis",
			textTabHelp:     "Hilfe",
			textTabExplain:  "Erklärung",
			textTabCommands: "Befehlszeile",

			textBodyQuestion: "Eine Rückfrage über dem Bild: {answer.yes} oder {answer.no} beantwortet sie, {enter} gibt die Vorgabe, {back} bricht ab. " +
				"Die Schaltflächen antworten per Klick.",
			textBodyInput:    "Eine kurze Eingabe: Tippe einen Namen, {enter} übernimmt ihn, {back} bricht ab. Ein leerer Name wird im Dialog abgelehnt.",
			textBodyNotice:   "Eine ruhige Meldung ohne Frage, geschlossen mit {enter} oder {back}.",
			textBodyHelp:     "Die Hilfe zeigt Themen: {left} und {right} wechseln das Thema, {up} und {down} scrollen, {help} oder {back} schließt sie.",
			textBodyExplain:  "Die Erklärung des fokussierten Elements: {info} oder {back} schließt sie, {copy} reicht ihren Text für die Zwischenablage ans Terminal.",
			textBodyCommands: "Befehle arbeiten in der Aktionsübersicht mit Namen: go öffnet einen Reiter oder eine Ansicht, do führt eine Aktion aus, etwa eine Einstellung. Tippen findet sie, {enter} führt aus, {back} schließt.",

			textOK: "OK",

			textAskTitle:       "Zähler zurücksetzen",
			textAskQuestion:    "Zähler zurücksetzen?",
			textAskConsequence: "Der Zähler der Maus-Sonde geht auf 0 zurück.",
			textAskDetail:      "Aktueller Stand: %d",
			textAskDone:        "Zähler zurückgesetzt",

			textRenameTitle:    "Tagebuch umbenennen",
			textRenameQuestion: "Name des Gartentagebuchs:",
			textRenameEmpty:    "Der Name darf nicht leer sein.",
			textRenameDone:     "Tagebuch umbenannt in %s",
			textRenameValue:    "Kräutergarten",

			textNoticeTitle:   "Hinweis",
			textNoticeLineOne: "Das ist eine ruhige Meldung ohne Frage.",
			textNoticeLineTwo: "Es wurde nichts geändert.",
			textNoticeLink:    "Mehr zum Gartentagebuch:",
			textLinkOpened:    "Die Anwendung würde jetzt %s öffnen",

			textHelpNote: "Erfundene Hilfeseiten.",

			textExplainTitle: "Gartentagebuch",
			textExplainBody:  "Die Beispieldaten dieser Werkbank sind ein erfundenes Tagebuch über Kräuter und Gemüse in einigen Beeten und Töpfen. Kein echter Garten steht dahinter.",
			textTermTitle:    "Hochbeet",
			textTermText:     "Ein Hochbeet ist ein Gartenbeet, das über dem Boden gebaut ist. Es ist ein Wort der Beispieldaten, nicht des Kits.",

			textCmdOpen:    "Reiter %s öffnen",
			textCmdOpenSub: "Unterreiter %s von %s öffnen",

			textChanged:  "%s: %s",
			textTooSmall: "Terminal zu klein",

			textAreaLists:     "Listen",
			textTabListFilter: "Filter",
			textTabListGroups: "Gruppen",
			textTabListTicks:  "Ankreuzen",

			textNoteListFilter: "{search} tippt einen Filter, {filter} geht zur Filterleiste: {left} und {right} ändern einen Wert, " +
				"{enter} öffnet seine Werte. Ein Klick markiert eine Zeile, ein Doppelklick oder {enter} öffnet sie, ebenso ein Klick auf Öffnen in der Leiste oben.",
			textNoteListGroups: "{left} und {right} falten eine Gruppe, ebenso {enter} und ein Klick auf ihre Zeile. {search} tippt einen Filter. " +
				"Ein Filter öffnet die Gruppen mit Treffern. Ein Klick auf einen Eintrag öffnet ihn sofort.",
			textNoteListTicks: "Tippen filtert. {toggle} kreuzt die markierte Zeile, eine Gruppe oder die Zeile für alle an. Ein Klick auf ein Kästchen tut dasselbe. " +
				"Die Zeilen unter der Zeile für alle kreuzen nach einem Merkmal quer durch die Gruppen an, die Topfzeile lässt Thyme aus. {back} löscht den Filter.",

			textListTickRecent: "Zuletzt gegossen",
			textListTickPot:    "Im Topf",

			textListEmpty:     "Hier gibt es keine Pflanzen. {back} löscht den Filter.",
			textListBarGroup:  "Gruppe",
			textListBarNone:   "keine",
			textListBarPlace:  "nach Ort",
			textListBarWater:  "Gegossen",
			textListBarAny:    "jederzeit",
			textListBarRecent: "zuletzt",
			textListOpened:    "Geöffnet: %s",
			textListTicked:    "Angekreuzt: %d",

			textAreaForms:     "Formulare",
			textTabFormFields: "Felder",
			textTabFormDates:  "Datum",
			textTabFormPaths:  "Pfade",
			textTabFormStatic: "Nur lesen",
			textTabFormLong:   "Lang",
			textKeyReset:      "zurücksetzen",

			textNoteFormFields: "Ein Beet anlegen: {enter} geht weiter und öffnet die Werte eines Wahlfelds, {toggle} kreuzt ein Extra an. " +
				"{save} prüft das Formular und meldet, was fehlt. Der Name ist Pflicht. Der Code ist ein maskiertes Feld: Getipptes erscheint nie.",
			textNoteFormDates: "{enter} oder ein Klick auf das Kalendersymbol öffnet den Monat: {left} und {right} bewegen einen Tag, {up} und {down} eine Woche, " +
				"{page.up} und {page.down} einen Monat, {first} geht zu heute. Der Pflanztag ist Pflicht. Die Ernte hat eine Uhrzeit.",
			textNoteFormPaths: "Einen Pfad tippen: unter dem Feld stehen die Einträge der Ebene, zuerst die bekannten Ordner. {up} und {down} markieren einen Eintrag, " +
				"{zone.next} übernimmt ihn, und mit einem * sucht das Feld über mehrere Ebenen. Die Einträge stammen aus den Ordnern dieses Rechners.",
			textNoteFormStatic: "Kein Feld nimmt Eingabe: der Fokus liegt auf dem Knopf, und {zone.next} läuft über die Knöpfe.",
			textNoteFormLong:   "Ändere ein Beet und scrolle: die Leiste unten bleibt stehen. Leere den Boden und geh zu einem Beet: sein Abschnitt klappt ein, und ein Klick auf die Zahl der Änderungen öffnet ihn.",

			textFormBedTitle:         "Beet anlegen",
			textFormDatesTitle:       "Pflanzdaten",
			textFormPathsTitle:       "Gartenpfade",
			textFormStaticTitle:      "Beet-Übersicht",
			textFormLongTitle:        "Beetliste",
			textFormRow:              "Beet",
			textFormFolder:           "Ordner",
			textFormFolderHint:       "Pfad tippen: darunter stehen die Einträge der Ebene. Mit * wird gesucht, etwa ~/*notizen.",
			textFormFile:             "Datei",
			textFormFileHint:         "Ordner zum Weitergehen und Dateien. Ein * sucht unterhalb des davor getippten Ordners.",
			textFormPathsSaved:       "Pfade übernommen: Ordner %s, Datei %s",
			textFormSave:             "Speichern",
			textFormReset:            "Zurücksetzen",
			textFormName:             "Name",
			textFormNameHint:         "Pflicht, zum Beispiel Kräuterecke.",
			textFormNote:             "Notiz",
			textFormNoteOK:           "ok",
			textFormNoteMissing:      "fehlt",
			textFormPlace:            "Lage",
			textFormPlaceEast:        "Ostseite",
			textFormPlaceSouth:       "Südseite",
			textFormPlaceNorth:       "Nordseite",
			textFormExtras:           "Extras",
			textFormExtraMulch:       "Mulch",
			textFormExtraNet:         "Netz",
			textFormExtraFrame:       "Rahmen",
			textFormCode:             "Schuppencode",
			textFormCodeHint:         "Ein erfundener Code. Er wird nie gezeigt.",
			textFormPlanted:          "Pflanztag",
			textFormPlantedHint:      "Pflicht, als JJJJ-MM-TT, oder im Kalender wählen.",
			textFormHarvest:          "Ernte",
			textFormHarvestHint:      "Optional, als JJJJ-MM-TT HH:MM, nach dem Pflanztag.",
			textFormNeedName:         "Der Name ist leer.",
			textFormNeedNameNext:     "Gib dem Beet einen Namen.",
			textFormNoNote:           "Ohne Notiz ist das Beet schwer von den anderen zu unterscheiden. Du kannst trotzdem speichern.",
			textFormNeedDay:          "Der Pflanztag ist leer.",
			textFormNeedDayNext:      "Tippe einen Tag oder wähle ihn im Kalender.",
			textFormHarvestEarly:     "Die Ernte liegt vor dem Pflanztag.",
			textFormHarvestEarlyNext: "Wähle einen späteren Zeitpunkt.",
			textFormBedSaved:         "Beet %s mit %d Extras angelegt",
			textFormDatesSaved:       "Pflanzung am %s gespeichert",
			textFormRefused:          "Nicht gespeichert: siehe Formular",
			textFormCleared:          "Formular geleert",
			textTabFormCodes:         "Codes",
			textKeyAddCode:           "Code hinzufügen",
			textKeyInWindow:          "im Fenster",
			textKeyDropCode:          "Code entfernen",
			textNoteFormCodes: "Erfundene Codes tippen, dann fügt {code.add} ein Feld hinzu und {code.drop} entfernt das letzte. Das Formular wird jedes Mal neu gebaut, " +
				"doch Getipptes in den anderen Feldern bleibt. Es ist maskiert und die Werkbank liest es nie zurück.",
			textFormCodesTitle: "Schuppencodes",
			textTabFormEntries: "Einträge",
			textNoteFormEntries: "Das erste Feld nimmt mehrere Zeilen und wächst mit ihnen. Das zweite nimmt Tags: {enter} oder ein Komma legt einen an, " +
				"und bei \"h\" oder \"s\" werden welche vorgeschlagen.",
			textFormEntriesTitle: "Beetnotizen",
			textFormEntriesSaved: "%d Tags gespeichert",
			textFormSteps:        "Schritte",
			textFormTags:         "Tags",
			textFormTagsHint:     "Enter oder Komma legt einen Tag an, die Rücktaste entfernt den letzten.",
			textFormCodesSaved:   "%d Codes gespeichert",
			textFormCodesLimit:   "Das Formular hält ein bis vier Codes",
			textFormAddCode:      "Code hinzufügen",
			textFormSoil:         "Boden",
			textFormInWindow:     "Im Fenster",
			textFormWindowTitle:  "Beet im Fenster",
			textFormLongSaved:    "Beetliste gespeichert",
			textFormWindowSaved:  "Beet gespeichert",
			textFormCode1:        "Code 1",
			textFormCode2:        "Code 2",
			textFormCode3:        "Code 3",
			textFormCode4:        "Code 4",
			textFormDropCode:     "Code entfernen",

			textAreaPickers:      "Picker",
			textTabPickChoose:    "Auswahl",
			textTabPickFiles:     "Dateien",
			textTabPickTree:      "Baum",
			textFileTop:          "Das ist die oberste Ebene des Beispielordners.",
			textNotePickTree:     "Derselbe Ordner als Baum, ab beds. {enter}, ein Doppelklick, {right} oder ein Klick auf einen Pfeil öffnet einen Ordner an Ort und Stelle, {left} schließt ihn. Ein Doppelklick oder {enter} auf .. fragt nach dem Ordner darüber. Ein Filter behält die Ordner über einem Treffer und durchsucht, was gelesen wurde. Die Zeichen stehen rechts, und die Namen tragen ihre Farbe.",
			textTabPickSuggest:   "Vorschlag",
			textKeyPick:          "Beet wählen",
			textKeySuggest:       "Pfad eingeben",
			textKeySnippets:      "Snippet wählen",
			textTabPickSnippets:  "Snippets",
			textNotePickSnippets: "{snippets} öffnet die Liste gespeicherter Befehle, Texte und Skripte aus drei Quellen über dem Bild: Tippen sucht, {zone.next} führt zu den Filtern, {up} und {down} bewegen, {enter} nimmt einen Eintrag und fragt nach seinen Werten, {back} schließt. Was andere geschrieben haben, wird ganz gezeigt, bevor du zustimmst. {snippets.new} legt einen neuen Eintrag an und {snippets.edit} ändert den markierten, auch den des Teams. Nichts wird je ausgeführt. In einer Shell startest du die Demo mit: tuidemo snippets Wörter. Die Liste belegt dann einige Zeilen unter der Eingabezeile ohne den Bildschirm, und die fertige Zeile steht zum Ändern da: Ein zweites {enter} gibt sie weiter.",
			textSnippetDone:      "Snippet %s gewählt",
			textSnippetLine:      "Zeile: %s",

			textNoteSettingsSnippets: "Erfundene Server, nichts verlässt dieses Gerät. Adressen zum Probieren:",
			textSnippetsWorks:        "Geht: %s",
			textSnippetsAccess:       "Token oder Deploy-Key: %s",
			textSnippetsHostKey:      "Unbekannter Serverschlüssel: %s",
			textSnippetsSlow:         "Langsam, zum Abbrechen: %s",
			textSnippetsOffline:      "Nicht erreichbar: %s",
			textSnippetsTaller:       "Ein höheres Fenster zeigt Beispieladressen.",
			textNotePickChoose:       "{pick} öffnet die Liste der Beete über dem Bild: Tippen filtert, {up} und {down} bewegen, {enter} oder ein Doppelklick übernimmt die markierte Zeile, {back} schließt.",
			textNotePickFiles:        "Ordner und Dateien eines Beispielordners, den das Programm für diesen Lauf schreibt und am Ende entfernt. {enter} oder ein Doppelklick öffnet einen Ordner oder wählt eine Datei, {back} geht hoch, {take} wählt die markierte Datei. {toggle} oder ein Klick auf ein Kästchen wählt aus, {file.range} einen Bereich. Erfundene Zeichen: M geändert, A neu, ! nicht beschreibbar. yields lädt 50000 Einträge in Teilen.",
			textNotePickSuggest:      "{suggest} öffnet eine Eingabe, die beim Tippen Beispielpfade anbietet: {up} und {down} markieren einen, {zone.next} vervollständigt ihn, {enter} übernimmt den markierten. Ein Ordner hält die Eingabe offen.",
			textNone:                 "noch keiner",

			textPickTitle: "Beet wählen",
			textPickBed:   "Beet: %s",
			textPickDone:  "Beet %s gewählt",
			textPickNote:  "Der Gießplan bleibt an das Beet gebunden, das du hier wählst.",

			textPickPlants: "Pflanzen",
			textPickAbout:  "Hinweis",
			textPickBedRow: "Zuletzt gegossen am %s. Pflanzen im Beet: %d",

			textFileRoot:      "Beispielordner",
			textFileTake:      "Datei wählen",
			textFileClear:     "Datei vergessen",
			textFileBar:       "Optionen versetzen",
			textFileChosen:    "Datei: %s",
			textFileChosenMsg: "Datei %s gewählt",
			textFileNeedFile:  "Markiere eine Datei, keinen Ordner.",
			textFileLinkOut:   "Der Link %s führt zu nichts unterhalb des Beispielordners und bleibt geschlossen.",

			textSuggestTitle:    "Pfad eingeben",
			textSuggestQuestion: "Pfad im Beispielordner:",
			textSuggestEmpty:    "Der Pfad darf nicht leer sein.",
			textSuggestDone:     "Pfad %s übernommen",
			textSuggestPath:     "Pfad: %s",

			textAreaViews:        "Ansichten",
			textTabViewText:      "Text",
			textTabViewEditor:    "Editor",
			textTabViewMarkdown:  "Markdown",
			textTabViewFormatted: "Gestaltet",
			textNoteViewFormatted: "Ein Markdown-Text, gestaltet bearbeitet: Nur der Block mit der Schreibmarke zeigt seinen Quelltext. Ein Klick auf ein Kästchen hakt es ab, " +
				"{editor.formatted} wechselt zum Quelltext und zurück, {save} speichert im Speicher des Programms. {back} führt aus dem Editor.",
			textNoteViewMarkdown: "Ein Markdown-Text, gestaltet und nur zum Lesen. {search} sucht, {log.next} und {log.prev} springen zwischen Treffern, " +
				"{markdown.nextlink} und {markdown.prevlink} markieren einen Link, {enter} oder ein Klick öffnet ihn. Das Programm meldet nur seine Adresse und öffnet nichts.",
			textMarkdownLink: "Link nicht geöffnet: %s",
			textTabViewLog:   "Protokoll",
			textTabViewChat:  "Chat",

			textNoteViewText: "Ein Text zum Lesen mit Syntaxfarben. {search} sucht, {log.next} und {log.prev} springen zwischen Treffern, " +
				"{text.numbers} schaltet die Zeilennummern um, {log.wrap} den Umbruch. Das Geheimnis ist maskiert: {text.reveal} fragt, bevor es zeigt, " +
				"ein zweiter Druck verbirgt es wieder.",
			textNoteViewEditor: "Ein Text zum Bearbeiten mit Syntaxfarben. {save} speichert ihn im Speicher des Programms, {editor.undo} und {editor.redo} machen rückgängig und wiederholen, " +
				"{editor.copy} und {editor.cut} geben die Auswahl an die Zwischenablage, {editor.find} sucht und ersetzt. Umschalt mit einer Bewegungstaste oder Ziehen wählt aus. " +
				"{zone.next} rückt ein, deshalb führt {back} aus dem Editor.",
			textEditorSaved: "Im Speicher gesichert, %d Bytes",
			textNoteViewLog: "Zeilen über die Zeit mit fester Uhr. {log.follow} folgt der neuesten Zeile, {search} sucht, {log.wrap} bricht um, " +
				"{log.time} zeigt die Zeitspalte. {log.filter} öffnet den Zeitraum: alle, die letzten n Einheiten oder ein Bereich mit Datum und Kalender.",
			textNoteViewChat: "Nachrichten über einem Feld für mehrere Zeilen: {enter} macht einen Zeilenumbruch, {zone.next} führt zur Sendetaste, " +
				"dort sendet {enter}. {chat.thanks} und {chat.later} antworten auf die markierte Nachricht, und {enter} auf einer Nachricht klappt ihre Details auf.",

			textTabViewDocs: "Dokumente",
			textNoteViewDocs: "Tabs geöffneter Dokumente, die kommen und gehen: {doc.prev} und {doc.next} oder das Rad wechseln, {doc.left}, {doc.right} oder Ziehen verschieben, " +
				"{doc.close}, das Schließzeichen oder die mittlere Maustaste schließen. {doc.choose} oder der Zähler am Rand öffnet eine Auswahl aller mit Filter.",
			textDocCloseTitle:       "Dokument schließen",
			textDocCloseQuestion:    "%s ohne Speichern schließen?",
			textDocCloseConsequence: "Die ungespeicherten Änderungen gehen verloren.",
			textDocReset:            "alle wieder öffnen",

			textRevealTitle:       "Geheimnis zeigen",
			textRevealQuestion:    "Das maskierte Geheimnis zeigen?",
			textRevealConsequence: "Es bleibt auf dem Bildschirm, bis du es wieder verbirgst.",
			textRevealDone:        "Geheimnis gezeigt",

			textLogReloaded: "Zeitraum übernommen: %d von %d Zeilen",

			textChatEmpty:      "Noch keine Nachrichten. Schreibe eine und sende sie.",
			textChatThanks:     "danke",
			textChatLater:      "später",
			textChatThanksText: "Danke, das hilft.",
			textChatLaterText:  "Später bitte.",
			textChatYou:        "Du",
			textChatDelivered:  "zugestellt",
			textChatAnswer:     "Notiert: %s",
			textChatSent:       "Nachricht gesendet",
		},
	}
}
