package tui

import (
	"maps"
	"slices"
)

// The IDs of the actions SuggestedActions defines.
const (
	ActionTest       ActionID = "test"
	ActionStart      ActionID = "start"
	ActionStop       ActionID = "stop"
	ActionRestart    ActionID = "restart"
	ActionLogs       ActionID = "logs"
	ActionApprove    ActionID = "approve"
	ActionApproveAll ActionID = "approve.all"
	ActionReject     ActionID = "reject"
	ActionCancel     ActionID = "cancel"
	ActionSidebar    ActionID = "sidebar"
)

// SuggestedActions returns the actions named in pages, common ones that many applications have, each on the key
// suggested for it, with a short name (Help) and a sentence (Explain). The value is the list of pages the action
// acts on, see Action.Pages; nil means every page. An application adds them to its table with
// append(StandardActions(), SuggestedActions(...)...).
//
// Unlike the keys of StandardActions, these keys are not reserved: an application may change DefaultKeys or put
// another action on the key. ActionReject and ActionCancel share x, so a table with both gives each its own
// pages. ActionTest shares t with the time column of LogViewActions, so a table with both needs pages as well.
//
// A nil map returns every suggested action without pages, as a list to read rather than a table to use. An ID
// that is no suggested action comes back as an action without level and key, which NewKeymap rejects by name.
// Every call returns a new copy.
func SuggestedActions(pages map[ActionID][]string) []Action {
	all := []Action{
		{ID: ActionTest, Level: LevelLetter, DefaultKeys: []string{"t"}, Help: TextKeyTest, Explain: TextExplainTest, IconName: "target"},
		{ID: ActionStart, Level: LevelLetter, DefaultKeys: []string{"s"}, Help: TextKeyStart, Explain: TextExplainStart, IconName: "play"},
		{ID: ActionStop, Level: LevelLetter, DefaultKeys: []string{"S"}, Help: TextKeyStop, Explain: TextExplainStop, IconName: "stop"},
		{ID: ActionRestart, Level: LevelCtrl, DefaultKeys: []string{"ctrl+r"}, Help: TextKeyRestart, Explain: TextExplainRestart, IconName: "exchange"},
		{ID: ActionLogs, Level: LevelLetter, DefaultKeys: []string{"l"}, Help: TextKeyLogs, Explain: TextExplainLogs, IconName: "file-text"},
		{ID: ActionApprove, Level: LevelLetter, DefaultKeys: []string{"y"}, Help: TextKeyApprove, Explain: TextExplainApprove, IconName: "check"},
		{ID: ActionApproveAll, Level: LevelLetter, DefaultKeys: []string{"Y"}, Help: TextKeyApproveAll, Explain: TextExplainApproveAll, IconName: "success"},
		{ID: ActionReject, Level: LevelLetter, DefaultKeys: []string{"x"}, Help: TextKeyReject, Explain: TextExplainReject, IconName: "forbidden"},
		{ID: ActionCancel, Level: LevelLetter, DefaultKeys: []string{"x"}, Help: TextKeyCancel, Explain: TextExplainCancel, IconName: "circle-cross"},
		{ID: ActionSidebar, Level: LevelLetter, DefaultKeys: []string{"b"}, Help: TextKeySidebar, Explain: TextExplainSidebar, IconName: "layout-sidebar"},
	}
	if pages == nil {
		return all
	}
	rest := maps.Clone(pages)
	var out []Action
	for _, a := range all {
		if on, ok := rest[a.ID]; ok {
			a.Pages = slices.Clone(on)
			out = append(out, a)
			delete(rest, a.ID)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(rest)) {
		out = append(out, Action{ID: id})
	}
	return out
}
