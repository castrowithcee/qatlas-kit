package tui

import "github.com/castrowithcee/qatlas-kit/i18n"

// The IDs of ModuleCatalog.
const (
	TextKeyUp       TextID = "tui.key.up"
	TextKeyDown     TextID = "tui.key.down"
	TextKeyLeft     TextID = "tui.key.left"
	TextKeyRight    TextID = "tui.key.right"
	TextKeyFirst    TextID = "tui.key.first"
	TextKeyLast     TextID = "tui.key.last"
	TextKeyPageUp   TextID = "tui.key.pageup"
	TextKeyPageDown TextID = "tui.key.pagedown"
	TextKeyNext     TextID = "tui.key.next"
	TextKeyPrevious TextID = "tui.key.previous"
	TextKeyEnter    TextID = "tui.key.enter"
	TextKeyToggle   TextID = "tui.key.toggle"
	TextKeySearch   TextID = "tui.key.search"
	TextKeyFilter   TextID = "tui.key.filter"
	TextKeyBack     TextID = "tui.key.back"
	TextKeyQuit     TextID = "tui.key.quit"
	TextKeyHelp     TextID = "tui.key.help"
	TextKeyInfo     TextID = "tui.key.info"
	TextKeyCommands TextID = "tui.key.commands"
	TextKeySave     TextID = "tui.key.save"
	TextKeyYes      TextID = "tui.key.yes"
	TextKeyNo       TextID = "tui.key.no"
	TextKeyNew      TextID = "tui.key.new"
	TextKeyEdit     TextID = "tui.key.edit"
	TextKeyRename   TextID = "tui.key.rename"
	TextKeyCopy     TextID = "tui.key.copy"
	TextKeyDelete   TextID = "tui.key.delete"
	TextKeyDiscard  TextID = "tui.key.discard"
	TextKeyReload   TextID = "tui.key.reload"
	TextKeyChoose   TextID = "tui.key.choose"
	TextKeyOpen     TextID = "tui.key.open"
	TextKeyComplete TextID = "tui.key.complete"
	TextKeyMark     TextID = "tui.key.mark"
	TextKeyMenu     TextID = "tui.key.menu"
	TextKeyClone    TextID = "tui.key.clone"
	TextKeyUpdate   TextID = "tui.key.update"
	TextKeyLock     TextID = "tui.key.lock"
	TextKeyActions  TextID = "tui.key.actions"
	TextKeyUsage    TextID = "tui.key.usage"
	TextKeyInbox    TextID = "tui.key.messages"

	TextTooltipClose    TextID = "tui.tooltip.close"
	TextTooltipCloseTab TextID = "tui.tooltip.closetab"
	TextTooltipCalendar TextID = "tui.tooltip.calendar"
	TextTooltipFold     TextID = "tui.tooltip.fold"
	// TextSidebarCollapse is the button at the lower end of the sidebar.
	TextSidebarCollapse TextID = "tui.sidebar.collapse"

	TextInboxTitle     TextID = "tui.messages.title"
	TextInboxOne       TextID = "tui.messages.one"
	TextInboxMany      TextID = "tui.messages.many"
	TextInboxShort     TextID = "tui.messages.short"
	TextInboxEmpty     TextID = "tui.messages.empty"
	TextInboxOpen      TextID = "tui.messages.open"
	TextInboxRemove    TextID = "tui.messages.remove"
	TextInboxRemoveAll TextID = "tui.messages.removeall"
	TextInboxError     TextID = "tui.messages.error"
	TextInboxWarning   TextID = "tui.messages.warning"
	TextInboxInfo      TextID = "tui.messages.info"

	TextHeaderUpdate TextID = "tui.header.update"
	// TextUsageOf is the used and the whole amount on the card of the usage values.
	TextUsageOf TextID = "tui.usage.of"

	TextKeyTest       TextID = "tui.key.test"
	TextKeyStart      TextID = "tui.key.start"
	TextKeyStop       TextID = "tui.key.stop"
	TextKeyRestart    TextID = "tui.key.restart"
	TextKeyLogs       TextID = "tui.key.logs"
	TextKeyApprove    TextID = "tui.key.approve"
	TextKeyApproveAll TextID = "tui.key.approveall"
	TextKeyReject     TextID = "tui.key.reject"
	TextKeyCancel     TextID = "tui.key.cancel"
	TextKeySidebar    TextID = "tui.key.sidebar"

	TextPathNavColumn   TextID = "tui.pathnav.column"
	TextPathNavKey      TextID = "tui.pathnav.key"
	TextPathNavOverview TextID = "tui.pathnav.overview"
	TextPathNavEmpty    TextID = "tui.pathnav.empty"

	TextDocTabsTitle     TextID = "tui.doctabs.title"
	TextDocTabsEmpty     TextID = "tui.doctabs.empty"
	TextDocTabsName      TextID = "tui.doctabs.name"
	TextDocTabsState     TextID = "tui.doctabs.state"
	TextDocTabsPlace     TextID = "tui.doctabs.place"
	TextDocTabsChanged   TextID = "tui.doctabs.changed"
	TextDocTabsClose     TextID = "tui.doctabs.close"
	TextDocTabsMoveLeft  TextID = "tui.doctabs.moveleft"
	TextDocTabsMoveRight TextID = "tui.doctabs.moveright"
	TextDocTabsPrev      TextID = "tui.doctabs.prev"
	TextDocTabsNext      TextID = "tui.doctabs.next"
	TextDocTabsAll       TextID = "tui.doctabs.all"

	TextCancelled      TextID = "tui.cancelled"
	TextCopyHandedOver TextID = "tui.copyhandedover"
	TextWarning        TextID = "tui.warning"
	TextError          TextID = "tui.error"
	TextResizeTitle    TextID = "tui.resize.title"
	TextResizeNeed     TextID = "tui.resize.need"
	TextResizeHave     TextID = "tui.resize.have"
	TextScrollPosition TextID = "tui.scroll.position"
	TextListFiltered   TextID = "tui.list.filtered"
	TextListNoMatch    TextID = "tui.list.nomatch"
	TextListNoGroup    TextID = "tui.list.nogroup"
	TextListAll        TextID = "tui.list.all"
	TextSearchBar      TextID = "tui.search.bar"
	TextFilterAll      TextID = "tui.filter.all"
	TextDialogUnread   TextID = "tui.dialog.unread"
	TextFilterButton   TextID = "tui.filter.button"
	TextFilterTitle    TextID = "tui.filter.title"
	TextFilterApply    TextID = "tui.filter.apply"
	TextFilterNoValue  TextID = "tui.filter.novalue"

	TextSectionsFold        TextID = "tui.sections.fold"
	TextSectionsCollapseAll TextID = "tui.sections.collapseall"
	TextSectionsExpandAll   TextID = "tui.sections.expandall"

	TextCommandTitle   TextID = "tui.command.title"
	TextCommandNoMatch TextID = "tui.command.nomatch"
	TextCommandUnknown TextID = "tui.command.unknown"

	TextKeyCalendar TextID = "tui.key.calendar"

	TextCalTitle     TextID = "tui.calendar.title"
	TextCalToday     TextID = "tui.calendar.today"
	TextCalPrevMonth TextID = "tui.calendar.prevmonth"
	TextCalNextMonth TextID = "tui.calendar.nextmonth"
	TextCalWeekStart TextID = "tui.calendar.weekstart"
	TextCalMonthJan  TextID = "tui.calendar.month.jan"
	TextCalMonthFeb  TextID = "tui.calendar.month.feb"
	TextCalMonthMar  TextID = "tui.calendar.month.mar"
	TextCalMonthApr  TextID = "tui.calendar.month.apr"
	TextCalMonthMay  TextID = "tui.calendar.month.may"
	TextCalMonthJun  TextID = "tui.calendar.month.jun"
	TextCalMonthJul  TextID = "tui.calendar.month.jul"
	TextCalMonthAug  TextID = "tui.calendar.month.aug"
	TextCalMonthSep  TextID = "tui.calendar.month.sep"
	TextCalMonthOct  TextID = "tui.calendar.month.oct"
	TextCalMonthNov  TextID = "tui.calendar.month.nov"
	TextCalMonthDec  TextID = "tui.calendar.month.dec"
	TextCalDaySun    TextID = "tui.calendar.day.sun"
	TextCalDayMon    TextID = "tui.calendar.day.mon"
	TextCalDayTue    TextID = "tui.calendar.day.tue"
	TextCalDayWed    TextID = "tui.calendar.day.wed"
	TextCalDayThu    TextID = "tui.calendar.day.thu"
	TextCalDayFri    TextID = "tui.calendar.day.fri"
	TextCalDaySat    TextID = "tui.calendar.day.sat"

	TextHeatLess TextID = "tui.heat.less"
	TextHeatMore TextID = "tui.heat.more"

	TextFormEmpty         TextID = "tui.form.empty"
	TextFormOffers        TextID = "tui.form.offers"
	TextFormMaskedEntered TextID = "tui.form.maskedentered"
	TextFormMaskedKept    TextID = "tui.form.maskedkept"
	TextFormKeyPress      TextID = "tui.form.keypress"

	TextFormBlockEmpty       TextID = "tui.form.blockempty"
	TextFormBlockEntered     TextID = "tui.form.blockentered"
	TextFormBlockBadChar     TextID = "tui.form.blockbadchar"
	TextFormBlockBadCharNext TextID = "tui.form.blockbadcharnext"
	TextFormBlockTooLong     TextID = "tui.form.blocktoolong"
	TextFormBlockTooLongNext TextID = "tui.form.blocktoolongnext"
	TextKeyNewLine           TextID = "tui.key.newline"
	TextKeyAddEntry          TextID = "tui.key.addentry"

	TextFormPathEndTime    TextID = "tui.form.pathendtime"
	TextFormPathEndEntries TextID = "tui.form.pathendentries"
	TextFormPathEndMatches TextID = "tui.form.pathendmatches"
	TextFormPathEndCancel  TextID = "tui.form.pathendcancel"

	TextFormAtOnce      TextID = "tui.form.atonce"
	TextFormInForce     TextID = "tui.form.inforce"
	TextFormBefore      TextID = "tui.form.before"
	TextFormUnsavedOne  TextID = "tui.form.unsavedone"
	TextFormUnsavedMany TextID = "tui.form.unsavedmany"
	TextFormNotSaved    TextID = "tui.form.notsaved"

	TextFormSectionClosed TextID = "tui.form.sectionclosed"
	TextFormDateFormat    TextID = "tui.form.dateformat"
	TextFormDateNoSuch    TextID = "tui.form.datenosuch"
	TextFormDateEarly     TextID = "tui.form.dateearly"
	TextFormDateLate      TextID = "tui.form.datelate"
	TextFormDateUseDate   TextID = "tui.form.dateusedate"
	TextFormDateUseTime   TextID = "tui.form.dateusetime"
	TextFormDateFrom      TextID = "tui.form.datefrom"
	TextFormDateUntil     TextID = "tui.form.dateuntil"

	TextLeaveTitle       TextID = "tui.leave.title"
	TextLeaveConsequence TextID = "tui.leave.consequence"

	TextHelpTitle      TextID = "tui.help.title"
	TextInfoTitle      TextID = "tui.info.title"
	TextHelpKeysScreen TextID = "tui.help.keysscreen"
	TextHelpKeysAll    TextID = "tui.help.keysall"
	TextHelpKeysRef    TextID = "tui.help.keysref"
	TextHelpTopic      TextID = "tui.help.topic"
	TextHelpScroll     TextID = "tui.help.scroll"
	TextHelpPage       TextID = "tui.help.page"
	TextHelpClose      TextID = "tui.help.close"
	TextHelpMore       TextID = "tui.help.more"
	TextHelpOutline    TextID = "tui.help.outline"
	TextHelpOutlineCol TextID = "tui.help.outlinecolumn"
	TextHelpOutlineNil TextID = "tui.help.outlineempty"
	TextHelpSearchNone TextID = "tui.help.searchnone"
	TextActionsTitle   TextID = "tui.actions.title"
	TextActionsRun     TextID = "tui.actions.run"
	TextActionsNone    TextID = "tui.actions.none"
	TextActionsNoMatch TextID = "tui.actions.nomatch"
	// TextActionsGo and TextActionsCommands head the commands in the action overview.
	TextActionsGo       TextID = "tui.actions.go"
	TextActionsCommands TextID = "tui.actions.commands"

	TextInfoLink     TextID = "tui.info.link"
	TextInfoOpenLink TextID = "tui.info.openlink"

	TextLogFollow        TextID = "tui.log.follow"
	TextLogNextMatch     TextID = "tui.log.nextmatch"
	TextLogPrevMatch     TextID = "tui.log.prevmatch"
	TextLogWrap          TextID = "tui.log.wrap"
	TextLogTimestamps    TextID = "tui.log.timestamps"
	TextLogFollowing     TextID = "tui.log.following"
	TextLogPaused        TextID = "tui.log.paused"
	TextLogPausedNew     TextID = "tui.log.pausednew"
	TextLogMatch         TextID = "tui.log.match"
	TextLogMatches       TextID = "tui.log.matches"
	TextLogOneMatch      TextID = "tui.log.onematch"
	TextLogNoMatches     TextID = "tui.log.nomatches"
	TextLogCut           TextID = "tui.log.cut"
	TextLogEmpty         TextID = "tui.log.empty"
	TextLogNew           TextID = "tui.log.new"
	TextLogOn            TextID = "tui.log.on"
	TextLogOff           TextID = "tui.log.off"
	TextLogPositionShort TextID = "tui.log.positionshort"
	TextLogFilter        TextID = "tui.log.filter"
	TextLogFilterAll     TextID = "tui.log.filterall"
	TextLogFilterLast    TextID = "tui.log.filterlast"
	TextLogFilterRange   TextID = "tui.log.filterrange"
	TextLogRangeEnded    TextID = "tui.log.rangeended"
	TextLogUnitMinutes   TextID = "tui.log.unitminutes"
	TextLogUnitHours     TextID = "tui.log.unithours"
	TextLogUnitDays      TextID = "tui.log.unitdays"
	TextLogUnitMonths    TextID = "tui.log.unitmonths"
	TextLogDateTime      TextID = "tui.log.datetime"
	TextLogDateTimeYear  TextID = "tui.log.datetimeyear"
	TextLogFilterTitle   TextID = "tui.log.filtertitle"
	TextLogKindLast      TextID = "tui.log.kindlast"
	TextLogKindRange     TextID = "tui.log.kindrange"
	TextLogFieldKind     TextID = "tui.log.fieldkind"
	TextLogFieldCount    TextID = "tui.log.fieldcount"
	TextLogFieldUnit     TextID = "tui.log.fieldunit"
	TextLogFieldFrom     TextID = "tui.log.fieldfrom"
	TextLogFieldUntil    TextID = "tui.log.fielduntil"
	TextLogUnitNameMin   TextID = "tui.log.unitnamemin"
	TextLogUnitNameHour  TextID = "tui.log.unitnamehour"
	TextLogUnitNameDay   TextID = "tui.log.unitnameday"
	TextLogUnitNameMonth TextID = "tui.log.unitnamemonth"
	TextLogProblemCount  TextID = "tui.log.problemcount"
	TextLogNextCount     TextID = "tui.log.nextcount"
	TextLogProblemOpen   TextID = "tui.log.problemopen"
	TextLogNextOpen      TextID = "tui.log.nextopen"
	TextLogProblemOrder  TextID = "tui.log.problemorder"
	TextLogNextOrder     TextID = "tui.log.nextorder"

	TextViewNumbers    TextID = "tui.textview.numbers"
	TextViewReveal     TextID = "tui.textview.reveal"
	TextViewHide       TextID = "tui.textview.hide"
	TextViewEmpty      TextID = "tui.textview.empty"
	TextViewLimitLines TextID = "tui.textview.limitlines"
	TextViewLimitLong  TextID = "tui.textview.limitlong"

	TextMarkdownNextLink   TextID = "tui.markdown.nextlink"
	TextMarkdownPrevLink   TextID = "tui.markdown.prevlink"
	TextMarkdownBusy       TextID = "tui.markdown.busy"
	TextMarkdownLarge      TextID = "tui.markdown.large"
	TextMarkdownLargeShort TextID = "tui.markdown.largeshort"

	TextEditorUndo          TextID = "tui.editor.undo"
	TextEditorRedo          TextID = "tui.editor.redo"
	TextEditorCut           TextID = "tui.editor.cut"
	TextEditorSelectAll     TextID = "tui.editor.selectall"
	TextEditorIndent        TextID = "tui.editor.indent"
	TextEditorOutdent       TextID = "tui.editor.outdent"
	TextEditorModified      TextID = "tui.editor.modified"
	TextEditorReadOnly      TextID = "tui.editor.readonly"
	TextEditorFormatted     TextID = "tui.editor.formatted"
	TextEditorPosition      TextID = "tui.editor.position"
	TextEditorPositionShort TextID = "tui.editor.positionshort"

	TextEditorMatchCase        TextID = "tui.editor.matchcase"
	TextEditorRegexp           TextID = "tui.editor.regexp"
	TextEditorInSelection      TextID = "tui.editor.inselection"
	TextEditorReplace          TextID = "tui.editor.replace"
	TextEditorReplaceBar       TextID = "tui.editor.replacebar"
	TextEditorReplaceAll       TextID = "tui.editor.replaceall"
	TextEditorReplaced         TextID = "tui.editor.replaced"
	TextEditorNothingSelected  TextID = "tui.editor.nothingselected"
	TextEditorUnknownGroup     TextID = "tui.editor.unknowngroup"
	TextEditorPatternInvalid   TextID = "tui.editor.pattern.invalid"
	TextEditorPatternOpen      TextID = "tui.editor.pattern.open"
	TextEditorPatternClose     TextID = "tui.editor.pattern.close"
	TextEditorPatternBracket   TextID = "tui.editor.pattern.bracket"
	TextEditorPatternRepeat    TextID = "tui.editor.pattern.repeat"
	TextEditorPatternLarge     TextID = "tui.editor.pattern.large"
	TextEditorPatternEscape    TextID = "tui.editor.pattern.escape"
	TextEditorPatternBackslash TextID = "tui.editor.pattern.backslash"
	TextEditorPatternRange     TextID = "tui.editor.pattern.range"
	TextEditorPatternGroup     TextID = "tui.editor.pattern.group"
	TextEditorPatternLines     TextID = "tui.editor.pattern.lines"

	TextChatSend        TextID = "tui.chat.send"
	TextChatSendKey     TextID = "tui.chat.sendkey"
	TextChatPlaceholder TextID = "tui.chat.placeholder"
	TextChatDetails     TextID = "tui.chat.details"
	TextChatDetailsKey  TextID = "tui.chat.detailskey"

	TextFileColName     TextID = "tui.file.col.name"
	TextFileColSize     TextID = "tui.file.col.size"
	TextFileColModified TextID = "tui.file.col.modified"
	TextFileColRights   TextID = "tui.file.col.rights"
	TextFileColOwner    TextID = "tui.file.col.owner"
	TextFileColGroup    TextID = "tui.file.col.group"
	TextFileEmpty       TextID = "tui.file.empty"
	TextFileLoading     TextID = "tui.file.loading"
	TextFileFailed      TextID = "tui.file.failed"
	TextFileBadName     TextID = "tui.file.badname"
	TextFileRoot        TextID = "tui.file.root"
	TextFileUnreadable  TextID = "tui.file.unreadable"

	TextFileLoadingMore TextID = "tui.file.loadingmore"
	TextFileAllHidden   TextID = "tui.file.allhidden"
	TextFileSelected    TextID = "tui.file.selected"
	TextFileRange       TextID = "tui.file.range"
	TextFileRangeFrom   TextID = "tui.file.range.from"
	TextFileRangeCancel TextID = "tui.file.range.cancel"
	TextFileUnselect    TextID = "tui.file.unselect"
	TextFileSort        TextID = "tui.file.sort"
	TextFileSortedBy    TextID = "tui.file.sort.by"
	TextFileByName      TextID = "tui.file.sort.name"
	TextFileBySize      TextID = "tui.file.sort.size"
	TextFileByModified  TextID = "tui.file.sort.modified"
	TextFileByType      TextID = "tui.file.sort.type"
	TextFileReverse     TextID = "tui.file.sort.reverse"
	TextFileAscending   TextID = "tui.file.sort.ascending"
	TextFileDescending  TextID = "tui.file.sort.descending"
	TextFileDirsFirst   TextID = "tui.file.dirsfirst"
	TextFileHidden      TextID = "tui.file.hidden"
	TextFileColumns     TextID = "tui.file.columns"
	TextFileDone        TextID = "tui.file.columns.done"

	TextFileSearching     TextID = "tui.file.search.running"
	TextFileSearchNone    TextID = "tui.file.search.none"
	TextFileSearchFailed  TextID = "tui.file.search.failed"
	TextFileSearchEntries TextID = "tui.file.search.entries"
	TextFileSearchTime    TextID = "tui.file.search.time"
	TextFileSearchMatches TextID = "tui.file.search.matches"
	TextFileSearchStopped TextID = "tui.file.search.stopped"
	// TextFileSearchCanceled has no number: the search stopped by itself, not at a limit.
	TextFileSearchCanceled TextID = "tui.file.search.canceled"

	TextSettingsTitle             TextID = "tui.settings.title"
	TextSettingsGeneral           TextID = "tui.settings.general"
	TextSettingTheme              TextID = "tui.setting.theme"
	TextSettingStart              TextID = "tui.setting.start"
	TextSettingIcons              TextID = "tui.setting.icons"
	TextSettingPictures           TextID = "tui.setting.pictures"
	TextSettingLanguage           TextID = "tui.setting.language"
	TextSettingMouse              TextID = "tui.setting.mouse"
	TextSettingRightClick         TextID = "tui.setting.rightclick"
	TextSettingDefault            TextID = "tui.setting.default"
	TextSettingsSaved             TextID = "tui.settings.saved"
	TextSettingsNotSaved          TextID = "tui.settings.notsaved"
	TextSettingsNotSavedNext      TextID = "tui.settings.notsaved.next"
	TextValueOn                   TextID = "tui.value.on"
	TextValueOff                  TextID = "tui.value.off"
	TextValueNone                 TextID = "tui.value.none"
	TextThemeUnknown              TextID = "tui.theme.unknown"
	TextPrefsSchemaInvalid        TextID = "tui.prefs.schema"
	TextPrefsUnreadable           TextID = "tui.prefs.unreadable"
	TextPrefsUnparsable           TextID = "tui.prefs.unparsable"
	TextPrefsNotOneOf             TextID = "tui.prefs.notoneof"
	TextPrefsNavigationNotOffered TextID = "tui.prefs.navigation.notoffered"
	TextPrefsUsageNotOffered      TextID = "tui.prefs.usage.notoffered"
	TextPrefsReleaseNotOffered    TextID = "tui.prefs.releasecheck.notoffered"
	TextPrefsPicturesNotOffered   TextID = "tui.prefs.pictures.notoffered"
	TextPrefsRightClickNotOffered TextID = "tui.prefs.rightclick.notoffered"
	TextPrefsSidebarNotOffered    TextID = "tui.prefs.sidebar.notoffered"
	TextPrefsSidebarWidthInvalid  TextID = "tui.prefs.sidebar.width.invalid"
	TextPrefsEditorInvalid        TextID = "tui.prefs.editor.invalid"
	TextPrefsKeysNone             TextID = "tui.prefs.keys.none"
	TextPrefsKeyInvalid           TextID = "tui.prefs.key.invalid"
	TextPrefsKeyInvalidNoExtra    TextID = "tui.prefs.key.invalidnoextra"

	// Settings, in a window or as a page.
	TextSettingsNoMatch       TextID = "tui.settings.nomatch"
	TextSettingsClear         TextID = "tui.settings.clear"
	TextSettingsOnSave        TextID = "tui.settings.onsave"
	TextSettingsLeave         TextID = "tui.settings.leave"
	TextSettingsSectionBefore TextID = "tui.settings.section.before"
	TextSettingsSectionNext   TextID = "tui.settings.section.next"

	// The settings page of package uiprefs.
	TextSettingsKeys                TextID = "tui.settings.keys"
	TextSettingsLook                TextID = "tui.settings.look"
	TextSettingNavigation           TextID = "tui.setting.navigation"
	TextSettingFooter               TextID = "tui.setting.footer"
	TextSettingEditor               TextID = "tui.setting.editor"
	TextSettingRelease              TextID = "tui.setting.release"
	TextSettingThemeHint            TextID = "tui.setting.theme.hint"
	TextSettingLanguageHint         TextID = "tui.setting.language.hint"
	TextSettingStartHint            TextID = "tui.setting.start.hint"
	TextSettingNavigationHint       TextID = "tui.setting.navigation.hint"
	TextSettingIconsHint            TextID = "tui.setting.icons.hint"
	TextSettingPicturesHint         TextID = "tui.setting.pictures.hint"
	TextSettingMouseHint            TextID = "tui.setting.mouse.hint"
	TextSettingRightClickHint       TextID = "tui.setting.rightclick.hint"
	TextSettingUsageHint            TextID = "tui.setting.usage.hint"
	TextSettingFooterHint           TextID = "tui.setting.footer.hint"
	TextSettingEditorHint           TextID = "tui.setting.editor.hint"
	TextSettingReleaseHint          TextID = "tui.setting.release.hint"
	TextSettingKeyHint              TextID = "tui.setting.key.hint"
	TextSettingKeySecondHint        TextID = "tui.setting.key.second.hint"
	TextSettingKeyExtraHint         TextID = "tui.setting.key.extra.hint"
	TextSettingLanguageEnglish      TextID = "tui.setting.language.english"
	TextSettingLanguageGerman       TextID = "tui.setting.language.german"
	TextSettingLanguageSystem       TextID = "tui.setting.language.system"
	TextSettingNavigationTabs       TextID = "tui.setting.navigation.tabs"
	TextSettingNavigationPathLine   TextID = "tui.setting.navigation.pathline"
	TextSettingNavigationPathHeader TextID = "tui.setting.navigation.header"
	TextSettingNavigationChoice     TextID = "tui.setting.navigation.choice"
	TextSettingNavigationSidebar    TextID = "tui.setting.navigation.sidebar"
	TextSettingIconsUnicode         TextID = "tui.setting.icons.unicode"
	TextSettingIconsNerdFont        TextID = "tui.setting.icons.nerdfont"
	TextSettingPicturesAuto         TextID = "tui.setting.pictures.auto"
	TextSettingFooterOne            TextID = "tui.setting.footer.one"
	TextSettingFooterTwo            TextID = "tui.setting.footer.two"
	TextSettingValueInvalid         TextID = "tui.setting.value.invalid"
	TextSettingChooseNext           TextID = "tui.setting.value.next"
	TextSettingEditorInvalid        TextID = "tui.setting.editor.invalid"
	TextSettingEditorNext           TextID = "tui.setting.editor.next"
	TextSettingKeyTaken             TextID = "tui.setting.key.taken"
	TextSettingKeyInvalid           TextID = "tui.setting.key.invalid"
	TextSettingKeyNext              TextID = "tui.setting.key.next"
)

// The sentences that explain the keys of the standard actions, one per action.
const (
	TextExplainSave      TextID = "tui.explain.save"
	TextExplainHelp      TextID = "tui.explain.help"
	TextExplainCommands  TextID = "tui.explain.commands"
	TextExplainLock      TextID = "tui.explain.lock"
	TextExplainBack      TextID = "tui.explain.back"
	TextExplainForceQuit TextID = "tui.explain.forcequit"
	TextExplainSearch    TextID = "tui.explain.search"
	TextExplainInfo      TextID = "tui.explain.info"
	TextExplainMenu      TextID = "tui.explain.menu"
	TextExplainQuit      TextID = "tui.explain.quit"
	TextExplainCopy      TextID = "tui.explain.copy"
	TextExplainClone     TextID = "tui.explain.clone"
	TextExplainDelete    TextID = "tui.explain.delete"
	TextExplainNew       TextID = "tui.explain.new"
	TextExplainEdit      TextID = "tui.explain.edit"
	TextExplainRename    TextID = "tui.explain.rename"
	TextExplainFilter    TextID = "tui.explain.filter"
	TextExplainReload    TextID = "tui.explain.reload"
	TextExplainUpdate    TextID = "tui.explain.update"
	TextExplainActions   TextID = "tui.explain.actions"
	TextExplainUsage     TextID = "tui.explain.usage"
	TextExplainInbox     TextID = "tui.explain.messages"

	// The sentences of the suggested actions, one per action.
	TextExplainTest       TextID = "tui.explain.test"
	TextExplainStart      TextID = "tui.explain.start"
	TextExplainStop       TextID = "tui.explain.stop"
	TextExplainRestart    TextID = "tui.explain.restart"
	TextExplainLogs       TextID = "tui.explain.logs"
	TextExplainApprove    TextID = "tui.explain.approve"
	TextExplainApproveAll TextID = "tui.explain.approveall"
	TextExplainReject     TextID = "tui.explain.reject"
	TextExplainCancel     TextID = "tui.explain.cancel"
	TextExplainSidebar    TextID = "tui.explain.sidebar"

	TextExplainEditorUndo        TextID = "tui.explain.editor.undo"
	TextExplainEditorRedo        TextID = "tui.explain.editor.redo"
	TextExplainEditorCopy        TextID = "tui.explain.editor.copy"
	TextExplainEditorCut         TextID = "tui.explain.editor.cut"
	TextExplainEditorSelectAll   TextID = "tui.explain.editor.selectall"
	TextExplainEditorWrap        TextID = "tui.explain.editor.wrap"
	TextExplainEditorNumbers     TextID = "tui.explain.editor.numbers"
	TextExplainEditorFormatted   TextID = "tui.explain.editor.formatted"
	TextExplainEditorFind        TextID = "tui.explain.editor.find"
	TextExplainEditorNextMatch   TextID = "tui.explain.editor.nextmatch"
	TextExplainEditorPrevMatch   TextID = "tui.explain.editor.prevmatch"
	TextExplainEditorMatchCase   TextID = "tui.explain.editor.matchcase"
	TextExplainEditorRegexp      TextID = "tui.explain.editor.regexp"
	TextExplainEditorInSelection TextID = "tui.explain.editor.inselection"
	TextExplainEditorReplace     TextID = "tui.explain.editor.replace"
	TextExplainEditorReplaceAll  TextID = "tui.explain.editor.replaceall"

	TextCommandUsage TextID = "tui.command.usage"
	TextCommandInbox TextID = "tui.command.messages"

	// The texts of the status bar setting.
	TextPrefsStatusBarNotOffered TextID = "tui.prefs.statusbar.notoffered"
	TextSettingStatus            TextID = "tui.setting.status"
	TextSettingStatusHint        TextID = "tui.setting.status.hint"
	TextSettingStatusTop         TextID = "tui.setting.status.top"
	TextSettingStatusBottom      TextID = "tui.setting.status.bottom"
)

// ModuleCatalog returns the general texts of this package in English and German. Each call returns a new
// copy.
func ModuleCatalog() i18n.Catalogs[TextID] {
	return i18n.Catalogs[TextID]{
		i18n.English: {
			TextKeyUp:            "up",
			TextKeyDown:          "down",
			TextKeyLeft:          "left",
			TextKeyRight:         "right",
			TextKeyFirst:         "first",
			TextKeyLast:          "last",
			TextKeyPageUp:        "page up",
			TextKeyPageDown:      "page down",
			TextKeyNext:          "next field",
			TextKeyPrevious:      "previous field",
			TextKeyEnter:         "open or confirm",
			TextKeyToggle:        "toggle",
			TextKeySearch:        "search",
			TextKeyFilter:        "filter",
			TextKeyBack:          "back",
			TextKeyQuit:          "quit",
			TextKeyHelp:          "help",
			TextKeyInfo:          "info",
			TextKeyCommands:      "commands",
			TextKeySave:          "save",
			TextKeyYes:           "yes",
			TextKeyNo:            "no",
			TextKeyNew:           "new",
			TextKeyEdit:          "edit",
			TextKeyRename:        "rename",
			TextKeyCopy:          "copy",
			TextKeyDelete:        "delete",
			TextKeyDiscard:       "discard",
			TextKeyReload:        "reload",
			TextKeyChoose:        "choose",
			TextKeyOpen:          "open",
			TextKeyComplete:      "complete",
			TextKeyMark:          "mark",
			TextKeyMenu:          "menu",
			TextKeyClone:         "clone",
			TextKeyUpdate:        "update",
			TextKeyLock:          "lock or unlock",
			TextKeyActions:       "actions",
			TextKeyUsage:         "usage line",
			TextKeyInbox:         "messages",
			TextTooltipClose:     "Closes this window.",
			TextTooltipCloseTab:  "Closes this tab.",
			TextTooltipCalendar:  "Opens the calendar.",
			TextTooltipFold:      "Shows or hides the pages of this area.",
			TextSidebarCollapse:  "Collapse",
			TextInboxTitle:       "Messages",
			TextInboxOne:         "1 message",
			TextInboxMany:        "%d messages",
			TextInboxShort:       "%d",
			TextInboxEmpty:       "No messages.",
			TextInboxOpen:        "open",
			TextInboxRemove:      "remove",
			TextInboxRemoveAll:   "remove all",
			TextInboxError:       "error",
			TextInboxWarning:     "warning",
			TextInboxInfo:        "info",
			TextExplainInbox:     "Shows the messages with their details.",
			TextCommandInbox:     "Shows the messages with their details.",
			TextHeaderUpdate:     "Update",
			TextUsageOf:          "%s of %s",
			TextExplainSave:      "Saves your changes.",
			TextExplainHelp:      "Opens the help with topics and the keys of this screen.",
			TextExplainCommands:  "Goes to a page or runs an action by its name.",
			TextExplainLock:      "Locks the screen, or unlocks it again.",
			TextExplainBack:      "Goes back one step or closes what is open.",
			TextExplainForceQuit: "Ends the program at once, without asking.",
			TextExplainSearch:    "Searches the text or list in view.",
			TextExplainInfo:      "Shows details and background of the selected item.",
			TextExplainMenu:      "Shows all areas and their pages to go to one.",
			TextExplainQuit:      "Quits the program.",
			TextExplainCopy:      "Copies the selected item or its text.",
			TextExplainClone:     "Creates a copy of the selected item.",
			TextExplainDelete:    "Deletes the selected item, after asking.",
			TextExplainNew:       "Creates a new item.",
			TextExplainEdit:      "Edits the selected item.",
			TextExplainRename:    "Gives the selected item a new name.",
			TextExplainFilter:    "Shows only the entries that match what you type.",
			TextExplainReload:    "Reads the data again from its source.",
			TextExplainUpdate:    "Checks for a new version and installs it.",
			TextExplainActions:   "Lists the actions of this screen and those that work everywhere, each with its key and a sentence.",
			TextExplainUsage:     "Shows or hides the usage values.",
			TextCommandUsage:     "Shows or hides the usage values.",

			TextKeyTest:           "test",
			TextKeyStart:          "start",
			TextKeyStop:           "stop",
			TextKeyRestart:        "restart",
			TextKeyLogs:           "logs",
			TextKeyApprove:        "approve",
			TextKeyApproveAll:     "approve all",
			TextKeyReject:         "reject",
			TextKeyCancel:         "cancel",
			TextKeySidebar:        "sidebar",
			TextExplainTest:       "Tries out the selected connection, channel or setting.",
			TextExplainStart:      "Starts the selected item.",
			TextExplainStop:       "Stops the selected item.",
			TextExplainRestart:    "Stops the selected item and starts it again.",
			TextExplainLogs:       "Opens the output or log of the selected item.",
			TextExplainApprove:    "Approves or accepts the selected item.",
			TextExplainApproveAll: "Approves everything that is open at once, after asking.",
			TextExplainReject:     "Rejects the selected proposal.",
			TextExplainCancel:     "Cancels the running operation.",
			TextExplainSidebar:    "Collapses the sidebar to a strip of icons or expands it.",

			TextCancelled:      "Cancelled",
			TextCopyHandedOver: "Handed to the terminal for the clipboard. The terminal does not confirm it.",
			TextWarning:        "warning: %s",
			TextError:          "error: %s",
			TextResizeTitle:    "Resize terminal",
			TextResizeNeed:     "Need %dx%d",
			TextResizeHave:     "Have %dx%d",
			TextScrollPosition: "lines %d-%d of %d",
			TextListFiltered:   "%d/%d (%d total)",
			TextListNoMatch:    "No entry matches %q. %s clears the filter.",
			TextListNoGroup:    "no group",

			TextPathNavColumn:    "Place",
			TextPathNavKey:       "Key",
			TextPathNavOverview:  "All areas",
			TextPathNavEmpty:     "Nothing to choose here.",
			TextListAll:          "all",
			TextSearchBar:        "Search…",
			TextEditorReplaceBar: "Replace with…",
			TextFilterAll:        "all",
			TextDialogUnread:     "Not read yet: %d lines. %s shows the next ones.",
			TextFilterButton:     "Filter (%d)",
			TextFilterTitle:      "Filter",
			TextFilterApply:      "apply",
			TextFilterNoValue:    "No value matches %q. Delete the search or press %s to close.",

			TextDocTabsTitle:     "Open tabs",
			TextDocTabsEmpty:     "No tab is open.",
			TextDocTabsName:      "Name",
			TextDocTabsState:     "State",
			TextDocTabsPlace:     "Place",
			TextDocTabsChanged:   "unsaved",
			TextDocTabsClose:     "close",
			TextDocTabsMoveLeft:  "move left",
			TextDocTabsMoveRight: "move right",
			TextDocTabsPrev:      "previous tab",
			TextDocTabsNext:      "next tab",
			TextDocTabsAll:       "all tabs",

			TextSectionsFold:        "open or close",
			TextSectionsCollapseAll: "Collapse all",
			TextSectionsExpandAll:   "Expand all",

			TextCommandTitle:   "Commands",
			TextCommandNoMatch: "no command matches",
			TextCommandUnknown: "Unknown command %q. Clear the line to list them all.",

			TextFormEmpty:         "empty",
			TextFormOffers:        "values",
			TextFormMaskedEntered: "(entered, hidden)",
			TextFormMaskedKept:    "(stored, unchanged)",

			TextFormBlockEmpty:       "(empty: paste the value or type it)",
			TextFormBlockEntered:     "(hidden, lines: %d)",
			TextFormBlockBadChar:     "The text holds a character the field cannot take.",
			TextFormBlockBadCharNext: "Nothing was changed. Paste the value again as plain text.",
			TextFormBlockTooLong:     "The value would be longer than %d KiB.",
			TextFormBlockTooLongNext: "Nothing was changed. Use a shorter value.",
			TextKeyNewLine:           "new line",
			TextKeyAddEntry:          "add entry",
			TextFormPathEndTime:      "Search ended after %d s, give the start path more precisely",
			TextFormPathEndEntries:   "Search ended after %d entries, give the start path more precisely",
			TextFormPathEndMatches:   "Only the first %d matches shown, give more of the name",
			TextFormPathEndCancel:    "Search canceled",
			TextFormKeyPress:         "press the new key",
			TextFormAtOnce:           "Each change applies at once, without saving.",
			TextFormInForce:          "still in force: %s",
			TextFormBefore:           "was: %s",
			TextFormUnsavedOne:       "1 unsaved change",
			TextFormUnsavedMany:      "%d unsaved changes",
			TextFormNotSaved:         "not saved yet",
			TextFormSectionClosed:    "(closed)",
			TextFormDateFormat:       "not a date",
			TextFormDateNoSuch:       "that date or time does not exist",
			TextFormDateEarly:        "too early",
			TextFormDateLate:         "too late",
			TextFormDateUseDate:      "type it as YYYY-MM-DD",
			TextFormDateUseTime:      "type it as YYYY-MM-DD HH:MM",
			TextFormDateFrom:         "type %s or later",
			TextFormDateUntil:        "type %s or earlier",

			TextLeaveTitle:       "Unsaved changes",
			TextLeaveConsequence: "Leaving drops them.",

			TextHelpTitle:      "Help",
			TextInfoTitle:      "Info",
			TextHelpKeysScreen: "This screen",
			TextHelpKeysAll:    "Everywhere",
			TextHelpKeysRef:    "All keys:",
			TextHelpTopic:      "topic",
			TextHelpScroll:     "scroll",
			TextHelpPage:       "page",
			TextHelpClose:      "close",
			TextHelpMore:       "More",
			TextHelpOutline:    "overview",
			TextHelpOutlineCol: "Page",
			TextHelpOutlineNil: "No help pages.",
			TextHelpSearchNone: "No page matches %q.",
			TextActionsTitle:   "Actions",
			TextActionsRun:     "run",
			TextActionsNone:    "No actions to show.",
			TextActionsNoMatch: "No action matches %q.",

			TextActionsGo:       "Go to",
			TextActionsCommands: "Commands",

			TextInfoLink:     "Documentation:",
			TextInfoOpenLink: "open link",

			TextKeyCalendar:  "calendar",
			TextCalTitle:     "%s %d",
			TextCalToday:     "today",
			TextCalPrevMonth: "previous month",
			TextCalNextMonth: "next month",
			TextCalWeekStart: "0",
			TextCalMonthJan:  "January",
			TextCalMonthFeb:  "February",
			TextCalMonthMar:  "March",
			TextCalMonthApr:  "April",
			TextCalMonthMay:  "May",
			TextCalMonthJun:  "June",
			TextCalMonthJul:  "July",
			TextCalMonthAug:  "August",
			TextCalMonthSep:  "September",
			TextCalMonthOct:  "October",
			TextCalMonthNov:  "November",
			TextCalMonthDec:  "December",
			TextCalDaySun:    "Su",
			TextCalDayMon:    "Mo",
			TextCalDayTue:    "Tu",
			TextCalDayWed:    "We",
			TextCalDayThu:    "Th",
			TextCalDayFri:    "Fr",
			TextCalDaySat:    "Sa",

			TextHeatLess: "less",
			TextHeatMore: "more",

			TextLogFollow:        "follow",
			TextLogNextMatch:     "next match",
			TextLogPrevMatch:     "previous match",
			TextLogWrap:          "wrap lines",
			TextLogTimestamps:    "timestamps",
			TextLogFollowing:     "following",
			TextLogPaused:        "paused",
			TextLogPausedNew:     "paused, %d new",
			TextLogMatch:         "match %d/%d",
			TextLogMatches:       "%d matches",
			TextLogOneMatch:      "1 match",
			TextLogNoMatches:     "no matches",
			TextLogCut:           "[cut]",
			TextLogEmpty:         "No lines yet.",
			TextLogNew:           "%d new",
			TextLogOn:            "on",
			TextLogOff:           "off",
			TextLogPositionShort: "%d-%d/%d",
			TextLogFilter:        "period",
			TextLogFilterAll:     "all",
			TextLogFilterLast:    "last %d %s",
			TextLogFilterRange:   "%s–%s",
			TextLogRangeEnded:    "range ended",
			TextLogUnitMinutes:   "min",
			TextLogUnitHours:     "h",
			TextLogUnitDays:      "d",
			TextLogUnitMonths:    "mo",
			TextLogDateTime:      "Jan 2 15:04",
			TextLogDateTimeYear:  "Jan 2 2006 15:04",
			TextLogFilterTitle:   "Time period",
			TextLogKindLast:      "last n units",
			TextLogKindRange:     "from … to",
			TextLogFieldKind:     "Show",
			TextLogFieldCount:    "Count",
			TextLogFieldUnit:     "Unit",
			TextLogFieldFrom:     "From",
			TextLogFieldUntil:    "Until",
			TextLogUnitNameMin:   "minutes",
			TextLogUnitNameHour:  "hours",
			TextLogUnitNameDay:   "days",
			TextLogUnitNameMonth: "months",
			TextLogProblemCount:  "not a whole number from 1 to %d",
			TextLogNextCount:     "type the count in digits",
			TextLogProblemOpen:   "no date or time",
			TextLogNextOpen:      "type one or pick it in the calendar",
			TextLogProblemOrder:  "the end is before the start",
			TextLogNextOrder:     "set the end to the start or later",

			TextViewNumbers:    "line numbers",
			TextViewReveal:     "reveal",
			TextViewHide:       "hide",
			TextViewEmpty:      "No text.",
			TextViewLimitLines: "first %d of %d lines",
			TextViewLimitLong:  "%d long lines cut",

			TextMarkdownNextLink:   "next link",
			TextMarkdownPrevLink:   "previous link",
			TextMarkdownBusy:       "formatting…",
			TextMarkdownLarge:      "too large to format, shown as text",
			TextMarkdownLargeShort: "as text",

			TextEditorUndo:          "undo",
			TextEditorRedo:          "redo",
			TextEditorCut:           "cut",
			TextEditorSelectAll:     "select all",
			TextEditorIndent:        "indent",
			TextEditorOutdent:       "outdent",
			TextEditorModified:      "modified",
			TextEditorReadOnly:      "read-only",
			TextEditorFormatted:     "formatted",
			TextEditorPosition:      "line %d, column %d",
			TextEditorPositionShort: "%d:%d",

			TextEditorMatchCase:        "match case",
			TextEditorRegexp:           "regular expression",
			TextEditorInSelection:      "in selection",
			TextEditorReplace:          "replace",
			TextEditorReplaceAll:       "replace all",
			TextEditorReplaced:         "%d replaced",
			TextEditorNothingSelected:  "nothing is selected",
			TextEditorUnknownGroup:     "no group %s",
			TextEditorPatternInvalid:   "not a valid expression",
			TextEditorPatternOpen:      "a ( is not closed",
			TextEditorPatternClose:     "a ) closes nothing",
			TextEditorPatternBracket:   "a [ is not closed",
			TextEditorPatternRepeat:    "%s repeats nothing",
			TextEditorPatternLarge:     "the expression is too large",
			TextEditorPatternEscape:    "unknown escape %s",
			TextEditorPatternBackslash: "a \\ at the end escapes nothing",
			TextEditorPatternRange:     "invalid range %s",
			TextEditorPatternGroup:     "invalid group %s",
			TextEditorPatternLines:     "a match lies within one line",

			TextExplainEditorUndo:        "Takes back the last change of the text.",
			TextExplainEditorRedo:        "Makes the change again that was taken back last.",
			TextExplainEditorCopy:        "Copies the selected text to the clipboard.",
			TextExplainEditorCut:         "Moves the selected text to the clipboard.",
			TextExplainEditorSelectAll:   "Selects the whole text.",
			TextExplainEditorWrap:        "Wraps long lines or cuts them off.",
			TextExplainEditorNumbers:     "Shows or hides the line numbers.",
			TextExplainEditorFormatted:   "Shows Markdown formatted, with the source at the cursor, or the source alone.",
			TextExplainEditorFind:        "Opens the search or returns to its field.",
			TextExplainEditorNextMatch:   "Jumps to the next match in the text.",
			TextExplainEditorPrevMatch:   "Jumps to the previous match in the text.",
			TextExplainEditorMatchCase:   "Lets the search tell capital letters from small ones.",
			TextExplainEditorRegexp:      "Reads the search text as a regular expression.",
			TextExplainEditorInSelection: "Searches only the text selected now.",
			TextExplainEditorReplace:     "Replaces the current match and jumps to the next one.",
			TextExplainEditorReplaceAll:  "Replaces every match in one step.",

			TextChatSend:        "send",
			TextChatSendKey:     "ctrl+enter send",
			TextChatPlaceholder: "Write a message…",
			TextChatDetails:     "details (%d)",
			TextChatDetailsKey:  "details",

			TextFileColName:     "Name",
			TextFileColSize:     "Size",
			TextFileColModified: "Modified",
			TextFileColRights:   "Rights",
			TextFileColOwner:    "Owner",
			TextFileColGroup:    "Group",
			TextFileEmpty:       "This folder is empty.",
			TextFileLoading:     "Loading…",
			TextFileFailed:      "Could not read this folder: %s",
			TextFileBadName:     "This folder lists an entry with an invalid name: %s",
			TextFileRoot:        "root",
			TextFileUnreadable:  "unreadable",

			TextFileLoadingMore: "Loading… %d so far",
			TextFileAllHidden:   "Only hidden entries here. Press %s to show them.",
			TextFileSelected:    "%d selected",
			TextFileRange:       "range",
			TextFileRangeFrom:   "range from %s: press %s or click the last entry",
			TextFileRangeCancel: "cancel",
			TextFileUnselect:    "clear selection",
			TextFileSort:        "sort",
			TextFileSortedBy:    "sort: %s",
			TextFileByName:      "name",
			TextFileBySize:      "size",
			TextFileByModified:  "date",
			TextFileByType:      "type",
			TextFileReverse:     "reverse order",
			TextFileAscending:   "ascending",
			TextFileDescending:  "descending",
			TextFileDirsFirst:   "folders first",
			TextFileHidden:      "hidden entries",
			TextFileColumns:     "columns",
			TextFileDone:        "done",

			TextFileSearching:      "Searching…",
			TextFileSearchNone:     "No match below this folder.",
			TextFileSearchFailed:   "The search failed: %s",
			TextFileSearchEntries:  "Search stopped after %d entries. More may exist.",
			TextFileSearchTime:     "Search stopped after %d seconds. More may exist.",
			TextFileSearchMatches:  "Only the first %d matches are shown.",
			TextFileSearchStopped:  "The search stopped early. More may exist.",
			TextFileSearchCanceled: "The search was canceled. More may exist.",

			TextSettingsTitle:             "Settings",
			TextSettingsGeneral:           "General",
			TextSettingTheme:              "theme",
			TextSettingStart:              "start view",
			TextSettingIcons:              "icons",
			TextSettingPictures:           "pictures",
			TextSettingLanguage:           "language",
			TextSettingMouse:              "mouse",
			TextSettingRightClick:         "right click",
			TextSettingDefault:            "(default)",
			TextSettingsSaved:             "Saved on this device.",
			TextSettingsNotSaved:          "The preferences could not be written.",
			TextSettingsNotSavedNext:      "Check the free space and the rights of the settings folder, then confirm the value again.",
			TextValueOn:                   "on",
			TextValueOff:                  "off",
			TextValueNone:                 "none",
			TextThemeUnknown:              "theme %q is not a theme of this version, using %s",
			TextPrefsSchemaInvalid:        "invalid preferences schema: %s",
			TextPrefsUnreadable:           "cannot read %s, using the defaults: %s",
			TextPrefsUnparsable:           "cannot parse %s, using the defaults: %s",
			TextPrefsNotOneOf:             "%s %q is not one of %q, using %s",
			TextPrefsNavigationNotOffered: "navigation: this application does not offer the setting, using its own form",
			TextPrefsUsageNotOffered:      "usage: this application does not offer the setting, using its own choice",
			TextPrefsReleaseNotOffered:    "release_check: this application does not offer the setting, ignoring the value",
			TextPrefsPicturesNotOffered:   "pictures: this application does not offer the setting, ignoring the value",
			TextPrefsRightClickNotOffered: "right_click: this application does not offer the setting, ignoring the value",
			TextPrefsSidebarNotOffered:    "%s: this application does not offer the sidebar, ignoring the value",
			TextPrefsSidebarWidthInvalid:  "sidebar_width %q is not a number from %d to %d, using %d",
			TextPrefsEditorInvalid:        "editor %q holds a control character or invalid UTF-8, using none",
			TextPrefsKeysNone:             "keys: this application has no keys to rebind, using the defaults",
			TextPrefsKeyInvalid:           "keys.%s %s, using %s",
			TextPrefsKeyInvalidNoExtra:    "keys.%s %s, using no extra key",

			TextSettingsKeys: "Keys",
			TextSettingsLook: "Appearance",

			TextSettingsNoMatch:       "No setting matches %q. %s clears the search.",
			TextSettingsClear:         "clear search",
			TextSettingsOnSave:        "Changes here take effect once you save them.",
			TextSettingsLeave:         "Leave without saving?",
			TextSettingsSectionBefore: "previous section",
			TextSettingsSectionNext:   "next section",

			TextSettingNavigation:           "navigation",
			TextSettingFooter:               "footer",
			TextSettingEditor:               "editor",
			TextSettingRelease:              "check for updates",
			TextSettingThemeHint:            "Interface colors. The value terminal uses those of your terminal.",
			TextSettingLanguageHint:         "The language of the interface. System follows this device.",
			TextSettingStartHint:            "The view the program opens on. It applies from the next start.",
			TextSettingNavigationHint:       "How the areas and their tabs are shown.",
			TextSettingIconsHint:            "Nerd Font needs a patched font. A terminal without UTF-8 shows no icons.",
			TextSettingPicturesHint:         "Automatic shows the icons as pictures where the terminal draws them. Off always keeps characters.",
			TextSettingMouseHint:            "Clicks and the wheel in the program. Off leaves the mouse to the terminal. The keys always work.",
			TextSettingRightClickHint:       "Opens the menu of what lies under the pointer. Off ignores it, for a terminal that takes the right click itself.",
			TextSettingUsageHint:            "The load of this machine.",
			TextSettingFooterHint:           "How many lines the text at the bottom may take. No effect with the status at the bottom.",
			TextSettingEditorHint:           "The command line of your editor. Empty takes VISUAL, then EDITOR, then micro, nano or vi.",
			TextSettingReleaseHint:          "Asks the release server whether a newer version exists. Off sends nothing.",
			TextSettingKeyHint:              "Replaces the default key.",
			TextSettingKeySecondHint:        "The second key of this action, which also works while you type.",
			TextSettingKeyExtraHint:         "Joins the default key and also works while you type. The default key takes it back.",
			TextSettingLanguageEnglish:      "English",
			TextSettingLanguageGerman:       "Deutsch",
			TextSettingLanguageSystem:       "System",
			TextSettingNavigationTabs:       "tabs",
			TextSettingNavigationPathLine:   "path line",
			TextSettingNavigationPathHeader: "path in the header",
			TextSettingNavigationChoice:     "area choice in the header",
			TextSettingNavigationSidebar:    "sidebar",
			TextSettingIconsUnicode:         "Unicode",
			TextSettingIconsNerdFont:        "Nerd Font",
			TextSettingPicturesAuto:         "automatic",
			TextSettingFooterOne:            "one line",
			TextSettingFooterTwo:            "up to two lines",
			TextSettingValueInvalid:         "%q is no value of this setting.",
			TextSettingChooseNext:           "Choose one of the values of the list.",
			TextSettingEditorInvalid:        "The command line holds a control character or invalid UTF-8.",
			TextSettingEditorNext:           "Type it again, or leave it empty.",
			TextSettingKeyTaken:             "%s belongs to “%s”.",
			TextSettingKeyInvalid:           "%s cannot be used: %s.",
			TextSettingKeyNext:              "Choose another key.",

			TextPrefsStatusBarNotOffered: "status_bar: this application does not offer the setting, ignoring the value",
			TextSettingStatus:            "status",
			TextSettingStatusHint:        "Where states, messages, usage and the note on a release stand. At the bottom they form a status bar.",
			TextSettingStatusTop:         "at the top",
			TextSettingStatusBottom:      "at the bottom",
		},
		i18n.German: {
			TextKeyUp:            "Hoch",
			TextKeyDown:          "Runter",
			TextKeyLeft:          "Links",
			TextKeyRight:         "Rechts",
			TextKeyFirst:         "Anfang",
			TextKeyLast:          "Ende",
			TextKeyPageUp:        "Seite hoch",
			TextKeyPageDown:      "Seite runter",
			TextKeyNext:          "Nächstes Feld",
			TextKeyPrevious:      "Voriges Feld",
			TextKeyEnter:         "Öffnen oder bestätigen",
			TextKeyToggle:        "Umschalten",
			TextKeySearch:        "Suchen",
			TextKeyFilter:        "Filter",
			TextKeyBack:          "Zurück",
			TextKeyQuit:          "Beenden",
			TextKeyHelp:          "Hilfe",
			TextKeyInfo:          "Info",
			TextKeyCommands:      "Befehle",
			TextKeySave:          "Speichern",
			TextKeyYes:           "Ja",
			TextKeyNo:            "Nein",
			TextKeyNew:           "Neu",
			TextKeyEdit:          "Bearbeiten",
			TextKeyRename:        "Umbenennen",
			TextKeyCopy:          "Kopieren",
			TextKeyDelete:        "Löschen",
			TextKeyDiscard:       "Verwerfen",
			TextKeyReload:        "Neu laden",
			TextKeyChoose:        "Auswählen",
			TextKeyOpen:          "Öffnen",
			TextKeyComplete:      "Übernehmen",
			TextKeyMark:          "Markieren",
			TextKeyMenu:          "Menü",
			TextKeyClone:         "Klonen",
			TextKeyUpdate:        "Aktualisieren",
			TextKeyLock:          "Sperren oder entsperren",
			TextKeyActions:       "Aktionen",
			TextKeyUsage:         "Auslastungszeile",
			TextKeyInbox:         "Meldungen",
			TextTooltipClose:     "Schließt dieses Fenster.",
			TextTooltipCloseTab:  "Schließt diesen Tab.",
			TextTooltipCalendar:  "Öffnet den Kalender.",
			TextTooltipFold:      "Zeigt oder verbirgt die Seiten dieses Bereichs.",
			TextSidebarCollapse:  "Einklappen",
			TextInboxTitle:       "Meldungen",
			TextInboxOne:         "1 Meldung",
			TextInboxMany:        "%d Meldungen",
			TextInboxShort:       "%d",
			TextInboxEmpty:       "Keine Meldungen.",
			TextInboxOpen:        "öffnen",
			TextInboxRemove:      "entfernen",
			TextInboxRemoveAll:   "alle entfernen",
			TextInboxError:       "Fehler",
			TextInboxWarning:     "Warnung",
			TextInboxInfo:        "Info",
			TextExplainInbox:     "Zeigt die Meldungen mit ihren Details.",
			TextCommandInbox:     "Zeigt die Meldungen mit ihren Details.",
			TextHeaderUpdate:     "Update",
			TextUsageOf:          "%s von %s",
			TextExplainSave:      "Speichert Ihre Änderungen.",
			TextExplainHelp:      "Öffnet die Hilfe mit Themen und den Tasten dieses Bildschirms.",
			TextExplainCommands:  "Öffnet eine Seite oder führt eine Aktion aus, jeweils über den Namen.",
			TextExplainLock:      "Sperrt den Bildschirm oder entsperrt ihn wieder.",
			TextExplainBack:      "Geht einen Schritt zurück oder schließt, was offen ist.",
			TextExplainForceQuit: "Beendet das Programm sofort, ohne Rückfrage.",
			TextExplainSearch:    "Durchsucht den angezeigten Text oder die Liste.",
			TextExplainInfo:      "Zeigt Details und Hintergrund zum gewählten Eintrag.",
			TextExplainMenu:      "Zeigt alle Bereiche und ihre Seiten, um dorthin zu wechseln.",
			TextExplainQuit:      "Beendet das Programm.",
			TextExplainCopy:      "Kopiert den gewählten Eintrag oder seinen Text.",
			TextExplainClone:     "Legt eine Kopie des gewählten Eintrags an.",
			TextExplainDelete:    "Löscht den gewählten Eintrag nach einer Rückfrage.",
			TextExplainNew:       "Legt einen neuen Eintrag an.",
			TextExplainEdit:      "Bearbeitet den gewählten Eintrag.",
			TextExplainRename:    "Gibt dem gewählten Eintrag einen neuen Namen.",
			TextExplainFilter:    "Zeigt nur die Einträge, die zu Ihrer Eingabe passen.",
			TextExplainReload:    "Liest die Daten erneut aus ihrer Quelle.",
			TextExplainUpdate:    "Sucht nach einer neuen Version und installiert sie.",
			TextExplainActions:   "Listet die Aktionen dieses Bildschirms und die überall gültigen auf, jede mit Taste und einem Satz.",
			TextExplainUsage:     "Zeigt die Auslastungswerte oder blendet sie aus.",
			TextCommandUsage:     "Zeigt die Auslastungswerte oder blendet sie aus.",

			TextKeyTest:           "Testen",
			TextKeyStart:          "Starten",
			TextKeyStop:           "Stoppen",
			TextKeyRestart:        "Neu starten",
			TextKeyLogs:           "Logs",
			TextKeyApprove:        "Freigeben",
			TextKeyApproveAll:     "Alle freigeben",
			TextKeyReject:         "Ablehnen",
			TextKeyCancel:         "Abbrechen",
			TextKeySidebar:        "Seitenleiste",
			TextExplainTest:       "Probiert die gewählte Verbindung, den Kanal oder die Einstellung aus.",
			TextExplainStart:      "Startet den gewählten Eintrag.",
			TextExplainStop:       "Stoppt den gewählten Eintrag.",
			TextExplainRestart:    "Stoppt den gewählten Eintrag und startet ihn wieder.",
			TextExplainLogs:       "Öffnet die Ausgabe oder das Protokoll zum gewählten Eintrag.",
			TextExplainApprove:    "Gibt den gewählten Eintrag frei oder nimmt ihn an.",
			TextExplainApproveAll: "Gibt alles Offene auf einmal frei, nach einer Rückfrage.",
			TextExplainReject:     "Lehnt den gewählten Vorschlag ab.",
			TextExplainCancel:     "Bricht den laufenden Vorgang ab.",
			TextExplainSidebar:    "Klappt die Seitenleiste zu einem Streifen mit Icons ein oder wieder aus.",

			TextCancelled:      "Abgebrochen",
			TextCopyHandedOver: "An das Terminal für die Zwischenablage übergeben. Das Terminal bestätigt es nicht.",
			TextWarning:        "Warnung: %s",
			TextError:          "Fehler: %s",
			TextResizeTitle:    "Terminal vergrößern",
			TextResizeNeed:     "Benötigt: %dx%d",
			TextResizeHave:     "Aktuell: %dx%d",
			TextScrollPosition: "Zeilen %d-%d von %d",
			TextListFiltered:   "%d/%d (%d gesamt)",
			TextListNoMatch:    "Kein Eintrag passt zu %q. %s leert den Filter.",
			TextListNoGroup:    "ohne Gruppe",

			TextPathNavColumn:    "Ziel",
			TextPathNavKey:       "Taste",
			TextPathNavOverview:  "Alle Bereiche",
			TextPathNavEmpty:     "Hier gibt es nichts zu wählen.",
			TextListAll:          "alle",
			TextSearchBar:        "Suchen…",
			TextEditorReplaceBar: "Ersetzen durch…",
			TextFilterAll:        "alle",
			TextDialogUnread:     "Noch nicht gelesen: %d Zeilen. %s zeigt die nächsten.",
			TextFilterButton:     "Filter (%d)",
			TextFilterTitle:      "Filter",
			TextFilterApply:      "übernehmen",
			TextFilterNoValue:    "Kein Wert passt zu %q. Suche löschen oder mit %s schließen.",

			TextDocTabsTitle:     "Offene Tabs",
			TextDocTabsEmpty:     "Kein Tab ist offen.",
			TextDocTabsName:      "Name",
			TextDocTabsState:     "Zustand",
			TextDocTabsPlace:     "Ort",
			TextDocTabsChanged:   "ungespeichert",
			TextDocTabsClose:     "schließen",
			TextDocTabsMoveLeft:  "nach links",
			TextDocTabsMoveRight: "nach rechts",
			TextDocTabsPrev:      "voriger Tab",
			TextDocTabsNext:      "nächster Tab",
			TextDocTabsAll:       "alle Tabs",

			TextSectionsFold:        "auf- oder zuklappen",
			TextSectionsCollapseAll: "Alle einklappen",
			TextSectionsExpandAll:   "Alle ausklappen",

			TextCommandTitle:   "Befehle",
			TextCommandNoMatch: "Kein Befehl passt",
			TextCommandUnknown: "Unbekannter Befehl %q. Zeile leeren, um alle zu listen.",

			TextFormEmpty:         "leer",
			TextFormOffers:        "Werte",
			TextFormMaskedEntered: "(eingegeben, verborgen)",
			TextFormMaskedKept:    "(gespeichert, unverändert)",

			TextFormBlockEmpty:       "(leer: Wert einfügen oder tippen)",
			TextFormBlockEntered:     "(verborgen, Zeilen: %d)",
			TextFormBlockBadChar:     "Der Text enthält ein Zeichen, das das Feld nicht annimmt.",
			TextFormBlockBadCharNext: "Nichts wurde geändert. Fügen Sie den Wert erneut als reinen Text ein.",
			TextFormBlockTooLong:     "Der Wert wäre länger als %d KiB.",
			TextFormBlockTooLongNext: "Nichts wurde geändert. Verwenden Sie einen kürzeren Wert.",
			TextKeyNewLine:           "Neue Zeile",
			TextKeyAddEntry:          "Eintrag anlegen",
			TextFormPathEndTime:      "Suche nach %d s beendet, Startpfad genauer angeben",
			TextFormPathEndEntries:   "Suche nach %d Einträgen beendet, Startpfad genauer angeben",
			TextFormPathEndMatches:   "Nur die ersten %d Treffer gezeigt, mehr vom Namen angeben",
			TextFormPathEndCancel:    "Suche abgebrochen",
			TextFormKeyPress:         "neue Taste drücken",
			TextFormAtOnce:           "Jede Änderung gilt sofort, ohne Speichern.",
			TextFormInForce:          "gilt weiter: %s",
			TextFormBefore:           "vorher: %s",
			TextFormUnsavedOne:       "1 ungespeicherte Änderung",
			TextFormUnsavedMany:      "%d ungespeicherte Änderungen",
			TextFormNotSaved:         "noch nicht gespeichert",
			TextFormSectionClosed:    "(zu)",
			TextFormDateFormat:       "kein Datum",
			TextFormDateNoSuch:       "dieses Datum oder diese Uhrzeit gibt es nicht",
			TextFormDateEarly:        "zu früh",
			TextFormDateLate:         "zu spät",
			TextFormDateUseDate:      "als JJJJ-MM-TT eingeben",
			TextFormDateUseTime:      "als JJJJ-MM-TT HH:MM eingeben",
			TextFormDateFrom:         "%s oder später eingeben",
			TextFormDateUntil:        "%s oder früher eingeben",

			TextLeaveTitle:       "Ungespeicherte Änderungen",
			TextLeaveConsequence: "Beim Verlassen gehen sie verloren.",

			TextHelpTitle:      "Hilfe",
			TextInfoTitle:      "Info",
			TextHelpKeysScreen: "Dieser Bildschirm",
			TextHelpKeysAll:    "Überall",
			TextHelpKeysRef:    "Alle Tasten:",
			TextHelpTopic:      "Thema",
			TextHelpScroll:     "Scrollen",
			TextHelpPage:       "Seite",
			TextHelpClose:      "Schließen",
			TextHelpMore:       "Mehr dazu",
			TextHelpOutline:    "Übersicht",
			TextHelpOutlineCol: "Seite",
			TextHelpOutlineNil: "Keine Hilfeseiten.",
			TextHelpSearchNone: "Keine Seite passt zu %q.",
			TextActionsTitle:   "Aktionen",
			TextActionsRun:     "ausführen",
			TextActionsNone:    "Keine Aktionen zu zeigen.",
			TextActionsNoMatch: "Keine Aktion passt zu %q.",

			TextActionsGo:       "Gehe zu",
			TextActionsCommands: "Befehle",

			TextInfoLink:     "Dokumentation:",
			TextInfoOpenLink: "Link öffnen",

			TextKeyCalendar:  "Kalender",
			TextCalTitle:     "%s %d",
			TextCalToday:     "heute",
			TextCalPrevMonth: "voriger Monat",
			TextCalNextMonth: "nächster Monat",
			TextCalWeekStart: "1",
			TextCalMonthJan:  "Januar",
			TextCalMonthFeb:  "Februar",
			TextCalMonthMar:  "März",
			TextCalMonthApr:  "April",
			TextCalMonthMay:  "Mai",
			TextCalMonthJun:  "Juni",
			TextCalMonthJul:  "Juli",
			TextCalMonthAug:  "August",
			TextCalMonthSep:  "September",
			TextCalMonthOct:  "Oktober",
			TextCalMonthNov:  "November",
			TextCalMonthDec:  "Dezember",
			TextCalDaySun:    "So",
			TextCalDayMon:    "Mo",
			TextCalDayTue:    "Di",
			TextCalDayWed:    "Mi",
			TextCalDayThu:    "Do",
			TextCalDayFri:    "Fr",
			TextCalDaySat:    "Sa",

			TextHeatLess: "weniger",
			TextHeatMore: "mehr",

			TextLogFollow:        "mitlaufen",
			TextLogNextMatch:     "nächster Treffer",
			TextLogPrevMatch:     "voriger Treffer",
			TextLogWrap:          "Zeilen umbrechen",
			TextLogTimestamps:    "Zeitstempel",
			TextLogFollowing:     "mitlaufend",
			TextLogPaused:        "angehalten",
			TextLogPausedNew:     "angehalten, %d neu",
			TextLogMatch:         "Treffer %d/%d",
			TextLogMatches:       "%d Treffer",
			TextLogOneMatch:      "1 Treffer",
			TextLogNoMatches:     "keine Treffer",
			TextLogCut:           "[gekürzt]",
			TextLogEmpty:         "Noch keine Zeilen.",
			TextLogNew:           "%d neu",
			TextLogOn:            "an",
			TextLogOff:           "aus",
			TextLogPositionShort: "%d-%d/%d",
			TextLogFilter:        "Zeitraum",
			TextLogFilterAll:     "alle",
			TextLogFilterLast:    "letzte %d %s",
			TextLogFilterRange:   "%s–%s",
			TextLogRangeEnded:    "Zeitraum vorbei",
			TextLogUnitMinutes:   "Min.",
			TextLogUnitHours:     "Std.",
			TextLogUnitDays:      "Tg.",
			TextLogUnitMonths:    "Mon.",
			TextLogDateTime:      "02.01. 15:04",
			TextLogDateTimeYear:  "02.01.2006 15:04",
			TextLogFilterTitle:   "Zeitraum",
			TextLogKindLast:      "letzte n Einheiten",
			TextLogKindRange:     "von … bis",
			TextLogFieldKind:     "Anzeigen",
			TextLogFieldCount:    "Anzahl",
			TextLogFieldUnit:     "Einheit",
			TextLogFieldFrom:     "Von",
			TextLogFieldUntil:    "Bis",
			TextLogUnitNameMin:   "Minuten",
			TextLogUnitNameHour:  "Stunden",
			TextLogUnitNameDay:   "Tage",
			TextLogUnitNameMonth: "Monate",
			TextLogProblemCount:  "keine ganze Zahl von 1 bis %d",
			TextLogNextCount:     "die Anzahl in Ziffern eingeben",
			TextLogProblemOpen:   "kein Datum und keine Uhrzeit",
			TextLogNextOpen:      "eingeben oder im Kalender wählen",
			TextLogProblemOrder:  "das Ende liegt vor dem Anfang",
			TextLogNextOrder:     "das Ende auf den Anfang oder später legen",

			TextViewNumbers:    "Zeilennummern",
			TextViewReveal:     "aufdecken",
			TextViewHide:       "verdecken",
			TextViewEmpty:      "Kein Text.",
			TextViewLimitLines: "erste %d von %d Zeilen",
			TextViewLimitLong:  "%d lange Zeilen gekürzt",

			TextMarkdownNextLink:   "nächster Link",
			TextMarkdownPrevLink:   "voriger Link",
			TextMarkdownBusy:       "wird gestaltet…",
			TextMarkdownLarge:      "zu groß zum Gestalten, als Text gezeigt",
			TextMarkdownLargeShort: "als Text",

			TextEditorUndo:          "Rückgängig",
			TextEditorRedo:          "Wiederholen",
			TextEditorCut:           "Ausschneiden",
			TextEditorSelectAll:     "Alles auswählen",
			TextEditorIndent:        "Einrücken",
			TextEditorOutdent:       "Ausrücken",
			TextEditorModified:      "geändert",
			TextEditorReadOnly:      "nur lesen",
			TextEditorFormatted:     "Gestaltet",
			TextEditorPosition:      "Zeile %d, Spalte %d",
			TextEditorPositionShort: "%d:%d",

			TextEditorMatchCase:        "Groß/klein",
			TextEditorRegexp:           "Regulärer Ausdruck",
			TextEditorInSelection:      "Nur Auswahl",
			TextEditorReplace:          "Ersetzen",
			TextEditorReplaceAll:       "Alle ersetzen",
			TextEditorReplaced:         "%d ersetzt",
			TextEditorNothingSelected:  "nichts ist ausgewählt",
			TextEditorUnknownGroup:     "keine Gruppe %s",
			TextEditorPatternInvalid:   "kein gültiger Ausdruck",
			TextEditorPatternOpen:      "eine ( ist nicht geschlossen",
			TextEditorPatternClose:     "eine ) schließt nichts",
			TextEditorPatternBracket:   "eine [ ist nicht geschlossen",
			TextEditorPatternRepeat:    "%s wiederholt nichts",
			TextEditorPatternLarge:     "der Ausdruck ist zu groß",
			TextEditorPatternEscape:    "unbekannte Escape-Folge %s",
			TextEditorPatternBackslash: "ein \\ am Ende steht vor nichts",
			TextEditorPatternRange:     "ungültiger Bereich %s",
			TextEditorPatternGroup:     "ungültige Gruppe %s",
			TextEditorPatternLines:     "ein Treffer liegt in einer Zeile",

			TextExplainEditorUndo:        "Nimmt die letzte Änderung am Text zurück.",
			TextExplainEditorRedo:        "Führt die zuletzt zurückgenommene Änderung wieder aus.",
			TextExplainEditorCopy:        "Kopiert den ausgewählten Text in die Zwischenablage.",
			TextExplainEditorCut:         "Verschiebt den ausgewählten Text in die Zwischenablage.",
			TextExplainEditorSelectAll:   "Wählt den ganzen Text aus.",
			TextExplainEditorWrap:        "Bricht lange Zeilen um oder schneidet sie ab.",
			TextExplainEditorNumbers:     "Zeigt oder verbirgt die Zeilennummern.",
			TextExplainEditorFormatted:   "Zeigt Markdown gestaltet, mit dem Quelltext am Cursor, oder nur den Quelltext.",
			TextExplainEditorFind:        "Öffnet die Suche oder führt zurück in ihr Feld.",
			TextExplainEditorNextMatch:   "Springt zum nächsten Treffer im Text.",
			TextExplainEditorPrevMatch:   "Springt zum vorigen Treffer im Text.",
			TextExplainEditorMatchCase:   "Lässt die Suche zwischen Groß- und Kleinbuchstaben unterscheiden.",
			TextExplainEditorRegexp:      "Liest den Suchtext als regulären Ausdruck.",
			TextExplainEditorInSelection: "Sucht nur in dem jetzt ausgewählten Text.",
			TextExplainEditorReplace:     "Ersetzt den aktuellen Treffer und springt zum nächsten.",
			TextExplainEditorReplaceAll:  "Ersetzt alle Treffer in einem Schritt.",

			TextChatSend:        "Senden",
			TextChatSendKey:     "ctrl+enter senden",
			TextChatPlaceholder: "Nachricht schreiben…",
			TextChatDetails:     "Details (%d)",
			TextChatDetailsKey:  "Details",

			TextFileColName:     "Name",
			TextFileColSize:     "Größe",
			TextFileColModified: "Geändert",
			TextFileColRights:   "Rechte",
			TextFileColOwner:    "Besitzer",
			TextFileColGroup:    "Gruppe",
			TextFileEmpty:       "Dieser Ordner ist leer.",
			TextFileLoading:     "Lädt…",
			TextFileFailed:      "Der Ordner ließ sich nicht lesen: %s",
			TextFileBadName:     "Der Ordner enthält einen Eintrag mit ungültigem Namen: %s",
			TextFileRoot:        "Wurzel",
			TextFileUnreadable:  "nicht lesbar",

			TextFileLoadingMore: "Lädt… bisher %d",
			TextFileAllHidden:   "Hier sind nur versteckte Einträge. Mit %s anzeigen.",
			TextFileSelected:    "%d ausgewählt",
			TextFileRange:       "Bereich",
			TextFileRangeFrom:   "Bereich ab %s: %s drücken oder letzten Eintrag anklicken",
			TextFileRangeCancel: "Abbrechen",
			TextFileUnselect:    "Auswahl aufheben",
			TextFileSort:        "Sortieren",
			TextFileSortedBy:    "Sortiert: %s",
			TextFileByName:      "Name",
			TextFileBySize:      "Größe",
			TextFileByModified:  "Datum",
			TextFileByType:      "Typ",
			TextFileReverse:     "Richtung umkehren",
			TextFileAscending:   "Aufsteigend",
			TextFileDescending:  "Absteigend",
			TextFileDirsFirst:   "Ordner zuerst",
			TextFileHidden:      "Versteckte Einträge",
			TextFileColumns:     "Spalten",
			TextFileDone:        "Fertig",

			TextFileSearching:      "Sucht…",
			TextFileSearchNone:     "Kein Treffer unter diesem Ordner.",
			TextFileSearchFailed:   "Die Suche ist fehlgeschlagen: %s",
			TextFileSearchEntries:  "Suche nach %d Einträgen beendet, es kann mehr geben.",
			TextFileSearchTime:     "Suche nach %d Sekunden beendet, es kann mehr geben.",
			TextFileSearchMatches:  "Nur die ersten %d Treffer werden gezeigt.",
			TextFileSearchStopped:  "Die Suche endete früh, es kann mehr geben.",
			TextFileSearchCanceled: "Die Suche wurde abgebrochen, es kann mehr geben.",

			TextSettingsTitle:             "Einstellungen",
			TextSettingsGeneral:           "Allgemein",
			TextSettingTheme:              "Theme",
			TextSettingStart:              "Startansicht",
			TextSettingIcons:              "Symbole",
			TextSettingPictures:           "Bilder",
			TextSettingLanguage:           "Sprache",
			TextSettingMouse:              "Maus",
			TextSettingRightClick:         "Rechtsklick",
			TextSettingDefault:            "(Standard)",
			TextSettingsSaved:             "Auf diesem Gerät gespeichert.",
			TextSettingsNotSaved:          "Die Einstellungen ließen sich nicht schreiben.",
			TextSettingsNotSavedNext:      "Prüfen Sie freien Platz und Rechte des Einstellungsordners und bestätigen Sie den Wert dann erneut.",
			TextValueOn:                   "an",
			TextValueOff:                  "aus",
			TextValueNone:                 "keine",
			TextThemeUnknown:              "Theme %q gibt es in dieser Version nicht, verwendet wird %s",
			TextPrefsSchemaInvalid:        "Ungültiges Schema der Einstellungen: %s",
			TextPrefsUnreadable:           "%s lässt sich nicht lesen, verwendet werden die Standardwerte: %s",
			TextPrefsUnparsable:           "%s lässt sich nicht auswerten, verwendet werden die Standardwerte: %s",
			TextPrefsNotOneOf:             "%s %q ist keiner von %q, verwendet wird %s",
			TextPrefsNavigationNotOffered: "navigation: Diese Anwendung bietet die Einstellung nicht an, verwendet wird ihre eigene Form",
			TextPrefsUsageNotOffered:      "usage: Diese Anwendung bietet die Einstellung nicht an, verwendet wird ihre eigene Wahl",
			TextPrefsReleaseNotOffered:    "release_check: Diese Anwendung bietet die Einstellung nicht an, der Wert wird ignoriert",
			TextPrefsPicturesNotOffered:   "pictures: Diese Anwendung bietet die Einstellung nicht an, der Wert wird ignoriert",
			TextPrefsRightClickNotOffered: "right_click: Diese Anwendung bietet die Einstellung nicht an, der Wert wird ignoriert",
			TextPrefsSidebarNotOffered:    "%s: Diese Anwendung bietet die Seitenleiste nicht an, der Wert wird ignoriert",
			TextPrefsSidebarWidthInvalid:  "sidebar_width %q ist keine Zahl von %d bis %d, verwendet wird %d",
			TextPrefsEditorInvalid:        "Der Editor %q enthält ein Steuerzeichen oder ungültiges UTF-8, verwendet wird keiner",
			TextPrefsKeysNone:             "keys: Diese Anwendung hat keine Tasten zum Umbelegen, verwendet werden die Standardtasten",
			TextPrefsKeyInvalid:           "keys.%s %s, verwendet wird %s",
			TextPrefsKeyInvalidNoExtra:    "keys.%s %s, verwendet wird keine zusätzliche Taste",

			TextSettingsKeys: "Tasten",
			TextSettingsLook: "Aussehen",

			TextSettingsNoMatch:       "Keine Einstellung passt zu %q. %s leert die Suche.",
			TextSettingsClear:         "Suche leeren",
			TextSettingsOnSave:        "Änderungen gelten hier erst nach dem Speichern.",
			TextSettingsLeave:         "Ohne Speichern verlassen?",
			TextSettingsSectionBefore: "vorheriger Abschnitt",
			TextSettingsSectionNext:   "nächster Abschnitt",

			TextSettingNavigation:           "Navigation",
			TextSettingFooter:               "Fußzeile",
			TextSettingEditor:               "Editor",
			TextSettingRelease:              "Auf Updates prüfen",
			TextSettingThemeHint:            "Farben der Oberfläche. Der Wert terminal übernimmt die Ihres Terminals.",
			TextSettingLanguageHint:         "Die Sprache der Oberfläche. System folgt diesem Gerät.",
			TextSettingStartHint:            "Die Ansicht, mit der das Programm öffnet. Sie gilt ab dem nächsten Start.",
			TextSettingNavigationHint:       "Wie die Bereiche und ihre Reiter erscheinen.",
			TextSettingIconsHint:            "Nerd Font braucht eine gepatchte Schrift. Ein Terminal ohne UTF-8 zeigt keine Symbole.",
			TextSettingPicturesHint:         "Automatisch zeigt die Symbole als Bilder, wo das Terminal sie zeichnet. Aus bleibt immer bei Schriftzeichen.",
			TextSettingMouseHint:            "Klicks und das Rad im Programm. Aus überlässt die Maus dem Terminal. Die Tasten gehen immer.",
			TextSettingRightClickHint:       "Öffnet das Menü dessen, was unter dem Zeiger liegt. Aus ignoriert ihn, für ein Terminal, das den Rechtsklick selbst nutzt.",
			TextSettingUsageHint:            "Die Auslastung dieses Rechners.",
			TextSettingFooterHint:           "Wie viele Zeilen der Text unten belegen darf. Wirkt nicht mit dem Status unten.",
			TextSettingEditorHint:           "Die Befehlszeile Ihres Editors. Leer nimmt VISUAL, dann EDITOR, dann micro, nano oder vi.",
			TextSettingReleaseHint:          "Fragt den Release-Server, ob es eine neuere Version gibt. Aus sendet nichts.",
			TextSettingKeyHint:              "Ersetzt die Standardtaste.",
			TextSettingKeySecondHint:        "Die zweite Taste dieser Aktion, die auch beim Tippen wirkt.",
			TextSettingKeyExtraHint:         "Ergänzt die Standardtaste und wirkt auch beim Tippen. Die Standardtaste nimmt sie zurück.",
			TextSettingLanguageEnglish:      "English",
			TextSettingLanguageGerman:       "Deutsch",
			TextSettingLanguageSystem:       "System",
			TextSettingNavigationTabs:       "Reiter",
			TextSettingNavigationPathLine:   "Pfadzeile",
			TextSettingNavigationPathHeader: "Pfad in der Kopfzeile",
			TextSettingNavigationChoice:     "Bereichsauswahl in der Kopfzeile",
			TextSettingNavigationSidebar:    "Seitenleiste",
			TextSettingIconsUnicode:         "Unicode",
			TextSettingIconsNerdFont:        "Nerd Font",
			TextSettingPicturesAuto:         "automatisch",
			TextSettingFooterOne:            "eine Zeile",
			TextSettingFooterTwo:            "bis zu zwei Zeilen",
			TextSettingValueInvalid:         "%q ist kein Wert dieser Einstellung.",
			TextSettingChooseNext:           "Wählen Sie einen Wert der Liste.",
			TextSettingEditorInvalid:        "Die Befehlszeile enthält ein Steuerzeichen oder ungültiges UTF-8.",
			TextSettingEditorNext:           "Geben Sie sie neu ein oder lassen Sie das Feld leer.",
			TextSettingKeyTaken:             "%s gehört zu „%s“.",
			TextSettingKeyInvalid:           "%s ist nicht möglich: %s.",
			TextSettingKeyNext:              "Wählen Sie eine andere Taste.",

			TextPrefsStatusBarNotOffered: "status_bar: Diese Anwendung bietet die Einstellung nicht an, der Wert wird ignoriert",
			TextSettingStatus:            "Statusangaben",
			TextSettingStatusHint:        "Wo Zustände, Meldungen, Auslastung und der Hinweis auf ein Release stehen. Unten bilden sie eine Statusleiste.",
			TextSettingStatusTop:         "oben",
			TextSettingStatusBottom:      "unten",
		},
	}
}
