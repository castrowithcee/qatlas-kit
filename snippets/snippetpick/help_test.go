package snippetpick

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/helppages"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The pages load with every placeholder an action of the example table, have a German version each and name
// the keys of back and save by placeholder.
func TestHelpPagesLoadInBothLanguagesAndNameKeysByPlaceholder(t *testing.T) {
	keys := keymap(t, tui.CharsetUnicode)
	set, err := helppages.Load(HelpPages(), helppages.Options{Placeholder: func(n string) bool { _, ok := keys.KeyLabel(tui.ActionID(n)); return ok }})
	if err != nil {
		t.Fatal(err)
	}
	for screen, key := range map[string]string{ScreenID: "back", SaveScreenID: "save"} {
		topic, page, ok := set.Screen(screen)
		if !ok || topic.ID != "snippets" || page == nil {
			t.Fatalf("screen %q: topic %v, page %v, found %v", screen, topic, page, ok)
		}
		for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
			c := page.In(lang)
			if lang == i18n.German && c.Title == page.In(i18n.English).Title {
				t.Errorf("page %q has no German title", page.Name)
			}
			if !slices.Contains(helppages.Placeholders(c.Text), key) {
				t.Errorf("%s: the page of %q names no key {%s}", lang, screen, key)
			}
		}
	}
}
