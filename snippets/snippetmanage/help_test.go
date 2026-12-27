package snippetmanage

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/helppages"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The page loads with every placeholder an action of the example table, has a German version and names the key of back
// by placeholder.
func TestHelpPagesLoadInBothLanguagesAndNameKeysByPlaceholder(t *testing.T) {
	k := keymap(t)
	set, err := helppages.Load(HelpPages(), helppages.Options{Placeholder: func(n string) bool { _, ok := k.KeyLabel(tui.ActionID(n)); return ok }})
	if err != nil {
		t.Fatal(err)
	}
	topic, page, ok := set.Screen(ScreenID)
	if !ok || topic.ID != "sources" || page == nil {
		t.Fatalf("screen %q: topic %v, page %v, found %v", ScreenID, topic, page, ok)
	}
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		c := page.In(lang)
		if lang == i18n.German && c.Title == page.In(i18n.English).Title {
			t.Errorf("page %q has no German title", page.Name)
		}
		if !slices.Contains(helppages.Placeholders(c.Text), "back") {
			t.Errorf("%s: the page names no key {back}", lang)
		}
	}
}
