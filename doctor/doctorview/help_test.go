package doctorview

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/helppages"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The pages load with every placeholder an action of the example table, have a German version each and name
// the keys of repair, check again, filter, back and the command line by placeholder.
func TestHelpPagesLoadInBothLanguagesAndNameKeysByPlaceholder(t *testing.T) {
	keys := keymap(t, tui.CharsetUnicode)
	set, err := helppages.Load(HelpPages(), helppages.Options{Placeholder: func(n string) bool { _, ok := keys.KeyLabel(tui.ActionID(n)); return ok }})
	if err != nil {
		t.Fatal(err)
	}
	topic, page, ok := set.Screen(ScreenID)
	if !ok || topic.ID != "doctor" || page != topic.Index {
		t.Fatalf("screen %q: topic %v, page %v, found %v", ScreenID, topic, page, ok)
	}
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		var named []string
		for _, p := range append([]*helppages.Page{topic.Index}, topic.Pages...) {
			c := p.In(lang)
			if lang == i18n.German && c.Title == p.In(i18n.English).Title {
				t.Errorf("page %q has no German title", p.Name)
			}
			named = append(named, helppages.Placeholders(c.Text)...)
		}
		for _, id := range []string{"doctor.repair", "reload", "search", "back", "command"} {
			if !slices.Contains(named, id) {
				t.Errorf("%s: no page names the key {%s}", lang, id)
			}
		}
	}
}
