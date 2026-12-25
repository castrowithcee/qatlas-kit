package uiprefs

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// A key another action holds is one problem, at the field entered, whichever side Take would name.
func TestTakeOneReportsATakenKeyAtItsFieldAlone(t *testing.T) {
	s := fullSettings(t)
	table := append(s.Schema.Keys.Actions(), tui.Action{ID: "weigh", Level: tui.LevelGlobal, DefaultKeys: []string{"f6"}, Help: "sample.own", Rebind: tui.RebindReplace})
	keys, err := tui.NewKeymap(table, tui.CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	s.Schema.Keys = keys
	text := translator(t, i18n.English, keys)
	prefs := Default(s.Schema)
	prefs.Keys = map[tui.ActionID]string{tui.ActionSave: "f6", "weigh": "f7"}
	saveHelp := ""
	for _, a := range keys.Actions() {
		if a.ID == tui.ActionSave {
			saveHelp = text.Lookup(a.Help)
		}
	}
	for _, tt := range []struct {
		name  string
		id    tui.FieldID
		value tui.FormValue
		cause string
	}{
		{"the key another binding holds", KeyField(tui.ActionInfo), tui.FormValue{Text: "f6"}, "f6 belongs to “" + saveHelp + "”"},
		{"the default key another binding took", KeyField("weigh"), tui.FormValue{Text: "f6"}, "f6 belongs to “" + saveHelp + "”"},
		{"the key of a fixed action", KeyField(tui.ActionSave), tui.FormValue{Text: "f9"}, "f9 belongs to “help”"},
		{"a letter", KeyField(tui.ActionHelp), tui.FormValue{Text: "x"}, "x cannot be used"},
		{"a theme", FieldTheme, tui.FormValue{Choice: "none such"}, "no value"},
		{"an editor", FieldEditor, tui.FormValue{Text: "vi\x07"}, "control character"},
	} {
		got, problems := s.TakeOne(prefs, tt.id, tt.value, text)
		if len(problems) != 1 || problems[0].Field != tt.id || !strings.Contains(problems[0].Cause, tt.cause) || problems[0].NextStep == "" {
			t.Errorf("%s: %+v, want %q at %s", tt.name, problems, tt.cause, tt.id)
		}
		if !reflect.DeepEqual(got, prefs) {
			t.Errorf("%s: the refused value changed the preferences: %+v", tt.name, got)
		}
	}
	got, problems := s.TakeOne(prefs, KeyField(tui.ActionSave), tui.FormValue{Text: "ctrl+s"}, text)
	if len(problems) > 0 || !reflect.DeepEqual(got.Keys, map[tui.ActionID]string{"weigh": "f7"}) || len(prefs.Keys) != 2 {
		t.Errorf("the default key gives %v, %v", got.Keys, problems)
	}
	if got, problems := s.TakeOne(prefs, "own", tui.FormValue{Choice: "many"}, text); len(problems) > 0 || !reflect.DeepEqual(got, prefs) {
		t.Errorf("a field of the application gives %+v, %v", got, problems)
	}
	bare := s
	bare.Schema.Keys = nil
	if _, problems := bare.TakeOne(Default(bare.Schema), KeyField(tui.ActionSave), tui.FormValue{Text: "f6"}, text); len(problems) != 1 || problems[0].Field != KeyField(tui.ActionSave) {
		t.Errorf("without a key table: %+v", problems)
	}
}

// The way of the package documentation: each value is in force and in the file at once, and one that is refused or
// cannot be written leaves both as they were.
func TestInstantSettingsPageSavesEachValue(t *testing.T) {
	s := fullSettings(t)
	text := translator(t, i18n.English, s.Schema.Keys)
	path, prefs := Path(filepath.Join(t.TempDir(), "sample")), Default(s.Schema)
	fields, err := s.Fields(prefs)
	if err != nil {
		t.Fatal(err)
	}
	var form *tui.Form
	form, err = tui.NewForm(tui.FormSpec{Fields: fields,
		Sections: []tui.FormSection{{ID: "general", Title: tui.TextSettingsGeneral}, {ID: "keys", Title: tui.TextSettingsKeys}},
		Keys: tui.FormKeys{Up: "up", Down: "down", Next: "next", Prev: "prev", PageUp: "pgup", PageDown: "pgdown", Left: "left", Right: "right",
			First: "first", Last: "last", Enter: "enter", Toggle: "toggle", Back: tui.ActionBack},
		Apply: func(id tui.FieldID, v tui.FormValue) []tui.FormProblem {
			next, problems := s.TakeOne(prefs, id, v, text)
			if len(problems) > 0 {
				return problems
			}
			if err := Save(path, next, s.Schema); err != nil {
				return []tui.FormProblem{{Cause: text.Lookup(tui.TextSettingsNotSaved), NextStep: text.Lookup(tui.TextSettingsNotSavedNext)}}
			}
			prefs = next
			return nil
		}}, s.Schema.Keys, text)
	if err != nil {
		t.Fatal(err)
	}
	press := func(codes ...rune) {
		for _, c := range codes {
			msg := tea.KeyPressMsg{Code: c}
			if c > ' ' && c < 0x7f {
				msg.Text = string(c)
			}
			form.Update(msg)
		}
	}
	saved := func(want Prefs) {
		t.Helper()
		if loaded, warnings := Load(path, s.Schema); !reflect.DeepEqual(loaded, want) || !reflect.DeepEqual(prefs, want) || len(warnings) > 0 {
			t.Fatalf("in force %+v, in the file %+v, %v; want %+v", prefs, loaded, warnings, want)
		}
	}
	want := prefs
	form.Focus(FieldTheme)
	press(tea.KeyEnter, tea.KeyDown, tea.KeyEnter)
	want.Theme = "sample dark"
	saved(want)
	form.Focus(FieldEditor)
	press('v', 'i', tea.KeyTab)
	want.Editor = "vi"
	saved(want)
	form.Focus(KeyField(tui.ActionSave))
	press(tea.KeyEnter, tea.KeyF9)
	saved(want)
	press(tea.KeyEnter, tea.KeyF6)
	want.Keys = map[tui.ActionID]string{tui.ActionSave: "f6"}
	saved(want)

	// A folder in place of the file cannot be written.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	form.Focus(FieldMouse)
	press(tea.KeyEnter, tea.KeyDown, tea.KeyEnter)
	view, _ := form.View(plain(t), 100, 80)
	view = ansi.Strip(view)
	if !prefs.MouseEnabled || form.Values()[FieldMouse].Choice != ChoiceOff || !strings.Contains(view, "The preferences could not be written.") ||
		!strings.Contains(view, "still in force: on") {
		t.Fatalf("mouse %v after the failed write:\n%s", prefs.MouseEnabled, view)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	press(tea.KeyEnter, tea.KeyEnter) // the same value again
	want.MouseEnabled = false
	saved(want)
	if form.Changed() || slices.ContainsFunc(form.Hints(), func(h tui.Hint) bool { return h.Action == tui.ActionSave }) {
		t.Fatal("the page still has something to save")
	}
}
