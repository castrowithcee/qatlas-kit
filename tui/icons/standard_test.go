package icons

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// Meanings that share an icon on purpose, each with the reason why they do not mean different things side by side.
// All others can stand on one page, so each has its own.
var sharedIcons = map[tui.IconName][]tui.Meaning{
	// The branches are the place of Git itself.
	GitBranch: {tui.MeaningBranches, tui.MeaningGit},
	// Each confirms what is shown; a screen asks for one of them.
	Check: {tui.MeaningApply, tui.MeaningApprove, tui.MeaningCommit, tui.MeaningDone},
	// Both remove for good: discard is delete for changes.
	Trash: {tui.MeaningDelete, tui.MeaningDiscard},
	// Each ends what is open; the label says which.
	Cross: {tui.MeaningClose, tui.MeaningDisconnect, tui.MeaningQuit},
	// Both end something that runs.
	CircleCross: {tui.MeaningCancel, tui.MeaningSudoEnd},
	// Both bring something onto this machine.
	Download: {tui.MeaningDownload, tui.MeaningInstall},
	// Each puts things away together.
	Archive: {tui.MeaningBackup, tui.MeaningPack, tui.MeaningStash},
	// Each takes something out of where it is kept.
	FileUpload: {tui.MeaningExport, tui.MeaningStashPop, tui.MeaningUpload},
	// Restart acts on what runs, switch on a branch, transfers is a list of its own.
	Exchange: {tui.MeaningRestart, tui.MeaningSwitch, tui.MeaningTransfers},
	// A direction: of a push, of the next folder up and of the order.
	ArrowUp: {tui.MeaningParent, tui.MeaningPush, tui.MeaningSortAscending},
	// A direction: of a pull and of the order.
	ArrowDown: {tui.MeaningPull, tui.MeaningSortDescending},
	// Staging adds to the next commit; it stands at a change, new at a list.
	Plus: {tui.MeaningNew, tui.MeaningStage},
	// Parts of a change and services are never on one page.
	CirclePlus: {tui.MeaningEnable, tui.MeaningStagePart},
	// Parts of a change and services are never on one page.
	CircleMinus: {tui.MeaningDisable, tui.MeaningUnstagePart},
	// Unstaging undoes staging, and Git offers no other undo.
	Undo: {tui.MeaningUndo, tui.MeaningUnstage},
	// Resuming is starting what was paused; an item offers one of them.
	Play: {tui.MeaningResume, tui.MeaningStart},
	// Both ask for a secret to get more access.
	Key: {tui.MeaningSignIn, tui.MeaningSudo},
}

func TestStandardIcons(t *testing.T) {
	set, err := tui.NewIcons(tui.IconsSpec{Icons: General(), Environ: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	table := tui.StandardIcons()
	by := map[tui.IconName][]tui.Meaning{}
	for meaning, name := range table {
		if err := set.Check(name); err != nil {
			t.Errorf("%s: %v", meaning, err)
		}
		by[name] = append(by[name], meaning)
	}
	for name, meanings := range by {
		slices.Sort(meanings)
		if len(meanings) > 1 && !slices.Equal(meanings, sharedIcons[name]) {
			t.Errorf("%s stands for %v", name, meanings)
		}
	}
	for name, meanings := range sharedIcons {
		if !slices.Equal(by[name], meanings) {
			t.Errorf("%s no longer stands for %v", name, meanings)
		}
	}
}

// Every standard and suggested action has the icon of the table.
func TestActionsOfTheKitFollowTheTable(t *testing.T) {
	table := tui.StandardIcons()
	for _, a := range append(tui.StandardActions(), tui.SuggestedActions(nil)...) {
		if a.SecondWayOf != "" {
			continue
		}
		meaning, ok := tui.MeaningOf(a.ID)
		if !ok {
			t.Errorf("%s has no meaning in the table", a.ID)
		} else if a.IconName != table[meaning] {
			t.Errorf("%s shows %q, the table %q", a.ID, a.IconName, table[meaning])
		}
	}
}
