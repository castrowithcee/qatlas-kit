package icons

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// Every icon an action of the kit names is one of the set.
func TestActionsOfTheKitNameIconsOfTheSet(t *testing.T) {
	set, err := tui.NewIcons(tui.IconsSpec{Icons: General(), Environ: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	actions := append(tui.StandardActions(), tui.SuggestedActions(nil)...)
	actions = append(append(append(actions, tui.EditorActions()...), tui.LogViewActions()...), tui.TextViewActions()...)
	actions = append(append(actions, tui.MarkdownViewActions()...), tui.EditorFormatActions()...)
	actions = append(actions, tui.InboxAction(tui.LevelLetter, "N"), tui.UsageAction(tui.LevelLetter, "g"))
	for _, a := range actions {
		if a.IconName == "" {
			continue
		}
		if err := set.Check(a.IconName); err != nil {
			t.Errorf("%s: %v", a.ID, err)
		}
	}
}
