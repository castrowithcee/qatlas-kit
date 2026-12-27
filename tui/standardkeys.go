package tui

import "slices"

// The IDs of the actions StandardActions defines.
const (
	ActionSave      ActionID = "save"
	ActionHelp      ActionID = "help"
	ActionHelpF9    ActionID = "help.f9"
	ActionCommand   ActionID = "command"
	ActionLock      ActionID = "lock"
	ActionBack      ActionID = "back"
	ActionForceQuit ActionID = "forcequit"
	ActionSearch    ActionID = "search"
	ActionInfo      ActionID = "info"
	ActionMenu      ActionID = "menu"
	ActionQuit      ActionID = "quit"
	ActionCopy      ActionID = "copy"
	ActionClone     ActionID = "clone"
	ActionDelete    ActionID = "delete"
	ActionNew       ActionID = "new"
	ActionEdit      ActionID = "edit"
	ActionRename    ActionID = "rename"
	ActionFilter    ActionID = "filter"
	ActionReload    ActionID = "reload"
	ActionUpdate    ActionID = "update"
	ActionActions   ActionID = "keys"
	ActionActionsF4 ActionID = "keys.f4"
	// ActionActionsCtrlSpace is the second way of ActionActions on ctrl+space.
	ActionActionsCtrlSpace ActionID = "keys.ctrlspace"
)

// StandardActions returns the standard actions, each with its default keys, so that every tool feels the
// same, each with a short name (Help) and a sentence (Explain). An application adds them to its table with append(StandardActions(), own...); it may leave some out,
// but no other action may hold their keys, see NewKeymap. ActionHelpF9 is the second way of ActionHelp and
// ActionActionsF4 and ActionActionsCtrlSpace those of ActionActions, so a table that leaves out the first way leaves
// them out too; NewKeymap itself drops ActionActionsCtrlSpace where the first way is missing or another action of the
// table holds ctrl+space. Outside the flat look of Keymap.SetLook the key acts but is named nowhere. Every call
// returns a new copy.
func StandardActions() []Action {
	return []Action{
		{ID: ActionSave, Level: LevelGlobal, DefaultKeys: []string{"ctrl+s"}, Help: TextKeySave, Explain: TextExplainSave, Rebind: RebindReplace, IconName: "floppy"},
		{ID: ActionHelp, Level: LevelGlobal, DefaultKeys: []string{"?"}, Help: TextKeyHelp, Explain: TextExplainHelp, Rebind: RebindReplace, IconName: "help"},
		// f9 reaches the help from a text field, where "?" types a character; it is a separate action because
		// a replaceable action has exactly one key, and it is not rebindable.
		{ID: ActionHelpF9, Level: LevelGlobal, DefaultKeys: []string{"f9"}, Help: TextKeyHelp, Explain: TextExplainHelp, SecondWayOf: ActionHelp},
		{ID: ActionActions, Level: LevelGlobal, DefaultKeys: []string{"k"}, Help: TextKeyActions, Explain: TextExplainActions, Rebind: RebindReplace, IconName: "bolt"},
		// f4 reaches the action overview from a text field, where "k" types a character. Unlike f9 a user may move
		// it, since some systems take f4 for themselves.
		{ID: ActionActionsF4, Level: LevelGlobal, DefaultKeys: []string{"f4"}, Help: TextKeyActions, Explain: TextExplainActions, SecondWayOf: ActionActions, Rebind: RebindReplace},
		// ctrl+space reaches it from a text field as well. Many terminals send it as NUL, which some call ctrl+@.
		{ID: ActionActionsCtrlSpace, Level: LevelGlobal, DefaultKeys: []string{ctrlSpaceKey}, Help: TextKeyActions, Explain: TextExplainActions, SecondWayOf: ActionActions, Rebind: RebindReplace},
		{ID: ActionCommand, Level: LevelGlobal, DefaultKeys: []string{":"}, Help: TextKeyCommands, Explain: TextExplainCommands, Rebind: RebindReplace, IconName: "terminal"},
		{ID: ActionLock, Level: LevelGlobal, DefaultKeys: []string{"ctrl+l"}, Help: TextKeyLock, Explain: TextExplainLock, Rebind: RebindReplace, IconName: "lock"},
		{ID: ActionBack, Level: LevelGlobal, DefaultKeys: []string{"esc"}, Help: TextKeyBack, Explain: TextExplainBack, IconName: "skip-back"},
		{ID: ActionForceQuit, Level: LevelGlobal, DefaultKeys: []string{"ctrl+c"}, Help: TextKeyQuit, Explain: TextExplainForceQuit, IconName: "cross"},
		{ID: ActionSearch, Level: LevelLetter, DefaultKeys: []string{"/"}, Help: TextKeySearch, Explain: TextExplainSearch, IconName: "search"},
		{ID: ActionInfo, Level: LevelLetter, DefaultKeys: []string{"i"}, Help: TextKeyInfo, Explain: TextExplainInfo, Rebind: RebindExtra, IconName: "info"},
		{ID: ActionMenu, Level: LevelLetter, DefaultKeys: []string{"m"}, Help: TextKeyMenu, Explain: TextExplainMenu, IconName: "menu"},
		{ID: ActionQuit, Level: LevelLetter, DefaultKeys: []string{"q"}, Help: TextKeyQuit, Explain: TextExplainQuit, IconName: "cross"},
		{ID: ActionCopy, Level: LevelLetter, DefaultKeys: []string{"c"}, Help: TextKeyCopy, Explain: TextExplainCopy, IconName: "copy"},
		{ID: ActionClone, Level: LevelLetter, DefaultKeys: []string{"C"}, Help: TextKeyClone, Explain: TextExplainClone, IconName: "files"},
		{ID: ActionDelete, Level: LevelLetter, DefaultKeys: []string{"delete", "d"}, Help: TextKeyDelete, Explain: TextExplainDelete, IconName: "trash"},
		{ID: ActionNew, Level: LevelLetter, DefaultKeys: []string{"n"}, Help: TextKeyNew, Explain: TextExplainNew, IconName: "plus"},
		{ID: ActionEdit, Level: LevelLetter, DefaultKeys: []string{"e"}, Help: TextKeyEdit, Explain: TextExplainEdit, IconName: "pencil"},
		{ID: ActionRename, Level: LevelLetter, DefaultKeys: []string{"f2", "r"}, Help: TextKeyRename, Explain: TextExplainRename, IconName: "edit"},
		{ID: ActionFilter, Level: LevelLetter, DefaultKeys: []string{"f"}, Help: TextKeyFilter, Explain: TextExplainFilter, IconName: "filter"},
		{ID: ActionReload, Level: LevelLetter, DefaultKeys: []string{"R"}, Help: TextKeyReload, Explain: TextExplainReload, IconName: "exchange"},
		{ID: ActionUpdate, Level: LevelLetter, DefaultKeys: []string{"U"}, Help: TextKeyUpdate, Explain: TextExplainUpdate, IconName: "download"},
	}
}

// yieldCtrlSpace drops the standard second way on ctrl+space where the table has no place for it, so that a table
// written without it stays valid: no first way, or another action that holds the key.
func yieldCtrlSpace(actions []Action) []Action {
	at := slices.IndexFunc(actions, func(a Action) bool { return a.ID == ActionActionsCtrlSpace && a.SecondWayOf == ActionActions })
	if at < 0 {
		return actions
	}
	first := slices.ContainsFunc(actions, func(a Action) bool { return a.ID == ActionActions })
	held := slices.ContainsFunc(actions, func(a Action) bool {
		return a.ID != ActionActionsCtrlSpace && slices.Contains(a.DefaultKeys, ctrlSpaceKey)
	})
	if first && !held {
		return actions
	}
	return slices.Delete(slices.Clone(actions), at, at+1)
}
