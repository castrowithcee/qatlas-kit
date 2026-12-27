package uiprefs

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The sections hold every field once, each with a hint, and make settings in which the search finds the field.
func TestSectionsHoldEveryField(t *testing.T) {
	s := fullSettings(t)
	prefs := Default(s.Schema)
	fields, err := s.Fields(prefs)
	if err != nil {
		t.Fatal(err)
	}
	sections, err := s.Sections(prefs, func(tui.FieldID, tui.FormValue) []tui.FormProblem { return nil })
	if err != nil {
		t.Fatal(err)
	}
	var got, want []tui.FieldID
	for _, sec := range sections {
		got = append(got, ids(sec.Fields)...)
		for _, f := range sec.Fields {
			if _, key := KeyAction(f.ID); key != (sec.ID == SectionKeys) {
				t.Errorf("%s stands in %s", f.ID, sec.ID)
			}
		}
	}
	want = ids(fields)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) || len(sections) != 3 {
		t.Errorf("the sections hold %v, want %v", got, want)
	}
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		text := translator(t, lang, s.Schema.Keys)
		settings, err := tui.NewSettings(tui.SettingsSpec{Sections: sections, Keys: tui.SettingsKeys{Search: tui.ActionSearch, Form: tui.FormKeys{
			Up: "up", Down: "down", Next: "next", Prev: "prev", PageUp: "pgup", PageDown: "pgdown", Left: "left", Right: "right",
			First: "first", Last: "last", Enter: "enter", Toggle: "toggle", Back: tui.ActionBack}}}, s.Schema.Keys, text)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []tui.SectionID{SectionLook, SectionGeneral, SectionKeys} {
			if !settings.Show(id) {
				t.Errorf("no section %s", id)
			}
		}
		settings.Act(tui.ActionSearch)
		settings.Paste("sample dark")
		view, _ := settings.View(plain(t), 80, 20)
		if view = ansi.Strip(view); !strings.Contains(view, text.Lookup(tui.TextSettingTheme)) || strings.Contains(view, text.Lookup(tui.TextSettingFooter)) {
			t.Errorf("%s: the search for a theme shows\n%s", lang, view)
		}
	}
}

func TestSectionsLeaveAnEmptyOneOut(t *testing.T) {
	bare := Settings{Schema: Schema{Themes: []string{tui.ThemeTerminal}, Areas: []string{"home"}, DefaultArea: "home"}}
	sections, err := bare.Sections(Default(bare.Schema), nil)
	if err != nil || len(sections) != 2 {
		t.Errorf("%d sections without a key table, %v", len(sections), err)
	}
	if _, err := (Settings{}).Sections(Prefs{}, nil); err == nil {
		t.Error("an invalid schema gives sections")
	}
}
