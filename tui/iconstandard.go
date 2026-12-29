package tui

// Meaning is something that has one icon in every application: a place, such as the files, or an action, such as
// refresh. StandardIcons is the table of them. A meaning the table lacks is added to it, not given an icon by one
// application; only what exists in one application alone has its own icon there.
type Meaning string

// The places of the table.
const (
	MeaningOverview  Meaning = "overview"
	MeaningFiles     Meaning = "files"
	MeaningGit       Meaning = "git"
	MeaningBranches  Meaning = "branches"
	MeaningTerminal  Meaning = "terminal"
	MeaningMachines  Meaning = "machines"
	MeaningSettings  Meaning = "settings"
	MeaningSnippets  Meaning = "snippets"
	MeaningDoctor    Meaning = "doctor"
	MeaningTransfers Meaning = "transfers"
	MeaningVault     Meaning = "vault"
)

// The actions of the table. Those of StandardActions and SuggestedActions are named like their ActionID, see
// MeaningOf for the exceptions. Reading again, syncing and reconnecting are MeaningRefresh, adding and connecting
// MeaningNew, removing MeaningDelete.
const (
	MeaningActions        Meaning = "actions"
	MeaningApply          Meaning = "apply"
	MeaningApprove        Meaning = "approve"
	MeaningApproveAll     Meaning = "approve.all"
	MeaningBack           Meaning = "back"
	MeaningBackup         Meaning = "backup"
	MeaningCancel         Meaning = "cancel"
	MeaningCheck          Meaning = "check"
	MeaningClear          Meaning = "clear"
	MeaningClone          Meaning = "clone"
	MeaningClose          Meaning = "close"
	MeaningCollapse       Meaning = "collapse"
	MeaningColumns        Meaning = "columns"
	MeaningCommand        Meaning = "command"
	MeaningCommit         Meaning = "commit"
	MeaningCopy           Meaning = "copy"
	MeaningDelete         Meaning = "delete"
	MeaningDetails        Meaning = "details"
	MeaningDiff           Meaning = "diff"
	MeaningDisable        Meaning = "disable"
	MeaningDiscard        Meaning = "discard"
	MeaningDisconnect     Meaning = "disconnect"
	MeaningDone           Meaning = "done"
	MeaningDownload       Meaning = "download"
	MeaningEdit           Meaning = "edit"
	MeaningEnable         Meaning = "enable"
	MeaningExpand         Meaning = "expand"
	MeaningExport         Meaning = "export"
	MeaningFetch          Meaning = "fetch"
	MeaningFilter         Meaning = "filter"
	MeaningFullScreen     Meaning = "full.screen"
	MeaningHelp           Meaning = "help"
	MeaningHistory        Meaning = "history"
	MeaningImport         Meaning = "import"
	MeaningInfo           Meaning = "info"
	MeaningInsert         Meaning = "insert"
	MeaningInstall        Meaning = "install"
	MeaningLock           Meaning = "lock"
	MeaningLogs           Meaning = "logs"
	MeaningMenu           Meaning = "menu"
	MeaningMore           Meaning = "more"
	MeaningMove           Meaning = "move"
	MeaningNew            Meaning = "new"
	MeaningNext           Meaning = "next"
	MeaningOpenExternal   Meaning = "open.external"
	MeaningPack           Meaning = "pack"
	MeaningParent         Meaning = "parent"
	MeaningPause          Meaning = "pause"
	MeaningPin            Meaning = "pin"
	MeaningPreview        Meaning = "preview"
	MeaningPull           Meaning = "pull"
	MeaningPush           Meaning = "push"
	MeaningQuit           Meaning = "quit"
	MeaningRedo           Meaning = "redo"
	MeaningRefresh        Meaning = "refresh"
	MeaningReject         Meaning = "reject"
	MeaningRename         Meaning = "rename"
	MeaningResize         Meaning = "resize"
	MeaningRestart        Meaning = "restart"
	MeaningResume         Meaning = "resume"
	MeaningSave           Meaning = "save"
	MeaningSearch         Meaning = "search"
	MeaningSelect         Meaning = "select"
	MeaningSend           Meaning = "send"
	MeaningSidebar        Meaning = "sidebar"
	MeaningSidebarBottom  Meaning = "sidebar.bottom"
	MeaningSidebarRight   Meaning = "sidebar.right"
	MeaningSidebarTop     Meaning = "sidebar.top"
	MeaningSignIn         Meaning = "sign.in"
	MeaningSort           Meaning = "sort"
	MeaningSortAscending  Meaning = "sort.ascending"
	MeaningSortDescending Meaning = "sort.descending"
	MeaningSplit          Meaning = "split"
	MeaningSplitRows      Meaning = "split.rows"
	MeaningStage          Meaning = "stage"
	MeaningStagePart      Meaning = "stage.part"
	MeaningStart          Meaning = "start"
	MeaningStash          Meaning = "stash"
	MeaningStashPop       Meaning = "stash.pop"
	MeaningStop           Meaning = "stop"
	MeaningSudo           Meaning = "sudo"
	MeaningSudoEnd        Meaning = "sudo.end"
	MeaningSwitch         Meaning = "switch"
	MeaningTest           Meaning = "test"
	MeaningTop            Meaning = "top"
	MeaningUndo           Meaning = "undo"
	MeaningUnpack         Meaning = "unpack"
	MeaningUnstage        Meaning = "unstage"
	MeaningUnstagePart    Meaning = "unstage.part"
	MeaningUpdate         Meaning = "update"
	MeaningUpload         Meaning = "upload"
	MeaningVersions       Meaning = "versions"
)

// StandardIcons returns the table of the icon of each meaning. The names are those of the set of package tui/icons,
// which this package does not import. Every call returns a new copy.
func StandardIcons() map[Meaning]IconName {
	return map[Meaning]IconName{
		MeaningOverview:  "layout-grid",
		MeaningFiles:     "folder",
		MeaningGit:       "git-branch",
		MeaningBranches:  "git-branch",
		MeaningTerminal:  "terminal",
		MeaningMachines:  "server",
		MeaningSettings:  "settings",
		MeaningSnippets:  "snippet",
		MeaningDoctor:    "tool",
		MeaningTransfers: "exchange",
		MeaningVault:     "vault",

		MeaningActions:        "bolt",
		MeaningApply:          "check",
		MeaningApprove:        "check",
		MeaningApproveAll:     "success",
		MeaningBack:           "skip-back",
		MeaningBackup:         "archive",
		MeaningCancel:         "circle-cross",
		MeaningCheck:          "clipboard-check",
		MeaningClear:          "clear",
		MeaningClone:          "files",
		MeaningClose:          "cross",
		MeaningCollapse:       "collapse",
		MeaningColumns:        "table",
		MeaningCommand:        "code",
		MeaningCommit:         "check",
		MeaningCopy:           "copy",
		MeaningDelete:         "trash",
		MeaningDetails:        "eye",
		MeaningDiff:           "file-diff",
		MeaningDisable:        "circle-minus",
		MeaningDiscard:        "trash",
		MeaningDisconnect:     "cross",
		MeaningDone:           "check",
		MeaningDownload:       "download",
		MeaningEdit:           "edit",
		MeaningEnable:         "circle-plus",
		MeaningExpand:         "expand",
		MeaningExport:         "file-upload",
		MeaningFetch:          "cloud-connection",
		MeaningFilter:         "filter",
		MeaningFullScreen:     "full-screen",
		MeaningHelp:           "help",
		MeaningHistory:        "clock",
		MeaningImport:         "file-download",
		MeaningInfo:           "info",
		MeaningInsert:         "insert",
		MeaningInstall:        "download",
		MeaningLock:           "lock",
		MeaningLogs:           "file-text",
		MeaningMenu:           "menu",
		MeaningMore:           "more",
		MeaningMove:           "arrow-right",
		MeaningNew:            "plus",
		MeaningNext:           "skip-forward",
		MeaningOpenExternal:   "external-link",
		MeaningPack:           "archive",
		MeaningParent:         "arrow-up",
		MeaningPause:          "pause",
		MeaningPin:            "pin",
		MeaningPreview:        "globe",
		MeaningPull:           "arrow-down",
		MeaningPush:           "arrow-up",
		MeaningQuit:           "cross",
		MeaningRedo:           "redo",
		MeaningRefresh:        "refresh",
		MeaningReject:         "forbidden",
		MeaningRename:         "pencil",
		MeaningResize:         "resize",
		MeaningRestart:        "exchange",
		MeaningResume:         "play",
		MeaningSave:           "floppy",
		MeaningSearch:         "search",
		MeaningSelect:         "select",
		MeaningSend:           "send",
		MeaningSidebar:        "layout-sidebar",
		MeaningSidebarBottom:  "sidebar-bottom",
		MeaningSidebarRight:   "sidebar-right",
		MeaningSidebarTop:     "sidebar-top",
		MeaningSignIn:         "key",
		MeaningSort:           "sort-descending",
		MeaningSortAscending:  "arrow-up",
		MeaningSortDescending: "arrow-down",
		MeaningSplit:          "split",
		MeaningSplitRows:      "split-rows",
		MeaningStage:          "plus",
		MeaningStagePart:      "circle-plus",
		MeaningStart:          "play",
		MeaningStash:          "archive",
		MeaningStashPop:       "file-upload",
		MeaningStop:           "stop",
		MeaningSudo:           "key",
		MeaningSudoEnd:        "circle-cross",
		MeaningSwitch:         "exchange",
		MeaningTest:           "target",
		MeaningTop:            "home",
		MeaningUndo:           "undo",
		MeaningUnpack:         "package",
		MeaningUnstage:        "undo",
		MeaningUnstagePart:    "circle-minus",
		MeaningUpdate:         "sparkles",
		MeaningUpload:         "file-upload",
		MeaningVersions:       "versions",
	}
}

// MeaningOf returns the meaning of the table that an action of that ID has: the one of the same name, refresh for
// ActionReload, actions for ActionActions and quit for ActionForceQuit.
func MeaningOf(id ActionID) (Meaning, bool) {
	m := Meaning(id)
	switch id {
	case ActionReload:
		m = MeaningRefresh
	case ActionActions:
		m = MeaningActions
	case ActionForceQuit:
		m = MeaningQuit
	}
	_, ok := StandardIcons()[m]
	return m, ok
}
