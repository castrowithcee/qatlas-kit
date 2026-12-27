package uiprefs

import (
	"errors"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

const ownField tui.FieldID = "own"

// fullSettings offers everything, over a key table with the actions a form reads.
func fullSettings(t *testing.T) Settings {
	t.Helper()
	table := tui.StandardActions()
	for id, key := range map[tui.ActionID]string{"up": "up", "down": "down", "left": "left", "right": "right", "next": "tab",
		"prev": "shift+tab", "pgup": "pgup", "pgdown": "pgdown", "first": "home", "last": "end", "enter": "enter", "toggle": "space"} {
		table = append(table, tui.Action{ID: id, Level: tui.LevelMove, DefaultKeys: []string{key}, Help: tui.TextKeyEnter})
	}
	keys, err := tui.NewKeymap(table, tui.CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	return Settings{Editor: true, Section: "general", KeySection: "keys",
		Areas: []tui.Area{{ID: "home", Title: "sample.home"}, {ID: "items", Title: "sample.items"}},
		Schema: Schema{Themes: []string{tui.ThemeTerminal, "sample dark"}, Areas: []string{"home", "items"}, DefaultArea: "home", Keys: keys,
			Navigations: []string{NavigationTabs, NavigationPathLine, NavigationPathHeader, NavigationHeaderChoice}, DefaultNavigation: NavigationTabs,
			UsageLine: true, ReleaseCheck: true, Pictures: true, RightClick: true}}
}

// translator holds only the texts an application brings itself: its areas and its own field.
func translator(t *testing.T, lang i18n.Lang, keys *tui.Keymap) tui.Translator {
	t.Helper()
	text, err := tui.NewTranslator(lang, i18n.Catalogs[tui.TextID]{
		i18n.English: {"sample.home": "Home", "sample.items": "Items", "sample.own": "own setting"},
		i18n.German:  {"sample.home": "Start", "sample.items": "Einträge", "sample.own": "eigene Einstellung"},
	}, keys)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// page is the form of a settings page with an own field behind the start view.
func page(t *testing.T, s Settings, prefs Prefs, text tui.Translator) *tui.Form {
	t.Helper()
	fields, err := s.Fields(prefs)
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(fields, func(f tui.FormField) bool { return f.ID == FieldStart })
	fields = slices.Insert(fields, at+1, tui.FormField{ID: ownField, Section: s.Section, Kind: tui.FieldChoice, Label: "sample.own",
		Choices: []tui.Choice{{ID: "few", Text: "few"}, {ID: "many", Text: "many"}}})
	form, err := tui.NewForm(tui.FormSpec{Fields: fields,
		Sections: []tui.FormSection{{ID: "general", Title: tui.TextSettingsGeneral}, {ID: "keys", Title: tui.TextSettingsKeys}},
		Buttons:  []tui.FormButton{{Action: tui.ActionSave, Label: tui.TextKeySave, Primary: true}},
		Keys: tui.FormKeys{Up: "up", Down: "down", Next: "next", Prev: "prev", PageUp: "pgup", PageDown: "pgdown", Left: "left", Right: "right",
			First: "first", Last: "last", Enter: "enter", Toggle: "toggle", Save: tui.ActionSave, Back: tui.ActionBack}}, s.Schema.Keys, text)
	if err != nil {
		t.Fatal(err)
	}
	return form
}

func plain(t *testing.T) tui.Styles {
	t.Helper()
	themes, err := tui.NewThemeSet(nil)
	if err != nil {
		t.Fatal(err)
	}
	styles, _ := themes.Resolve(tui.ThemeTerminal, tui.ProfileNone, tui.CharsetUnicode, nil)
	return styles
}

func ids(fields []tui.FormField) []tui.FieldID {
	var out []tui.FieldID
	for _, f := range fields {
		out = append(out, f.ID)
	}
	return out
}

func TestSettingsFieldsFollowTheSchema(t *testing.T) {
	always := []tui.FieldID{FieldTheme, FieldLanguage, FieldStart, FieldIcons, FieldMouse, FieldFooter}
	bare := Settings{Schema: Schema{Themes: []string{tui.ThemeTerminal}, Areas: []string{"home"}, DefaultArea: "home"}}
	for _, tt := range []struct {
		name string
		add  func(*Settings)
		want tui.FieldID
	}{
		{"nothing", func(*Settings) {}, ""},
		{"navigation", func(s *Settings) {
			s.Schema.Navigations, s.Schema.DefaultNavigation = []string{NavigationTabs}, NavigationTabs
		}, FieldNavigation},
		{"usage line", func(s *Settings) { s.Schema.UsageLine = true }, FieldUsageLine},
		{"release check", func(s *Settings) { s.Schema.ReleaseCheck = true }, FieldReleaseCheck},
		{"pictures", func(s *Settings) { s.Schema.Pictures = true }, FieldPictures},
		{"right click", func(s *Settings) { s.Schema.RightClick = true }, FieldRightClick},
		{"editor", func(s *Settings) { s.Editor = true }, FieldEditor},
	} {
		s := bare
		tt.add(&s)
		fields, err := s.Fields(Default(s.Schema))
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		got := ids(fields)
		if tt.want != "" {
			if !slices.Contains(got, tt.want) {
				t.Errorf("%s: no field in %v", tt.name, got)
			}
			got = slices.DeleteFunc(got, func(id tui.FieldID) bool { return id == tt.want })
		}
		if !slices.Equal(got, always) {
			t.Errorf("%s: besides it %v, want %v", tt.name, got, always)
		}
	}

	s := fullSettings(t)
	fields, err := s.Fields(Default(s.Schema))
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range s.Schema.Keys.Actions() {
		at := slices.IndexFunc(fields, func(f tui.FormField) bool { return f.ID == KeyField(a.ID) })
		if (at >= 0) != (a.Rebind != tui.RebindNone) {
			t.Errorf("%s: a key field %v, rebinding %v", a.ID, at >= 0, a.Rebind)
		}
		if at >= 0 && (fields[at].Section != "keys" || fields[at].Value.Text != a.DefaultKeys[0]) {
			t.Errorf("%s: field %+v", a.ID, fields[at])
		}
	}
	if _, err := (Settings{}).Fields(Prefs{}); err == nil {
		t.Error("an invalid schema has fields")
	}
}

// The application brings no text for a common field, and its own field stands between them.
func TestSettingsPageReadsInBothLanguages(t *testing.T) {
	s := fullSettings(t)
	for lang, want := range map[i18n.Lang][]string{
		i18n.English: {"General", "theme", "language", "start view", "Home", "own setting", "navigation", "tabs", "usage line", "up to two lines", "check for updates"},
		i18n.German:  {"Allgemein", "Theme", "Sprache", "Startansicht", "Start", "eigene Einstellung", "Navigation", "Reiter", "Auslastungszeile", "bis zu zwei Zeilen", "Auf Updates prüfen"},
	} {
		text := translator(t, lang, s.Schema.Keys)
		form := page(t, s, Default(s.Schema), text)
		view, _ := form.View(plain(t), 100, 80)
		view = ansi.Strip(view)
		at := 0
		for _, w := range want {
			i := strings.Index(view[at:], w)
			if i < 0 {
				t.Fatalf("%s: no %q in its place:\n%s", lang, w, view)
			}
			at += i
		}
		fields, _ := s.Fields(Default(s.Schema))
		for _, f := range fields {
			texts := []tui.TextID{f.Label, f.Hint}
			for _, c := range f.Choices {
				if c.Text == "" {
					texts = append(texts, c.Label)
				}
			}
			for _, id := range texts {
				if got := text.Lookup(id); got == "" || got == string(id) {
					t.Errorf("%s: %s has no text %q", lang, f.ID, id)
				}
			}
		}
	}
}

func TestTakeChangesOnlyWhatHasAField(t *testing.T) {
	s := fullSettings(t)
	text := translator(t, i18n.English, s.Schema.Keys)
	prefs := Default(s.Schema)
	prefs.Theme, prefs.Editor, prefs.Keys = "sample dark", "micro", map[tui.ActionID]string{tui.ActionInfo: "f6", tui.ActionSave: "f7"}
	form := page(t, s, prefs, text)
	if got, problems := s.Take(prefs, form.Values(), text); !reflect.DeepEqual(got, prefs) || problems != nil {
		t.Fatalf("an untouched form gives %+v, %v; want %+v", got, problems, prefs)
	}

	want := prefs
	want.Language, want.MouseEnabled, want.FooterRows = LanguageGerman, false, 2
	got, problems := s.Take(prefs, map[tui.FieldID]tui.FormValue{FieldLanguage: {Choice: LanguageGerman}, FieldMouse: {Choice: ChoiceOff},
		FieldFooter: {Choice: "2"}, ownField: {Choice: "many"}, "theme": {Choice: "own"}}, text)
	if !reflect.DeepEqual(got, want) || problems != nil {
		t.Fatalf("Take() = %+v, %v; want %+v", got, problems, want)
	}

	all := Prefs{Theme: tui.ThemeTerminal, Start: "items", Icons: IconsNone, Language: LanguageSystem, Navigation: NavigationHeaderChoice,
		FooterRows: 2, Editor: "nano", Keys: map[tui.ActionID]string{tui.ActionInfo: "f7"}}
	got, problems = s.Take(prefs, map[tui.FieldID]tui.FormValue{FieldTheme: {Choice: tui.ThemeTerminal}, FieldStart: {Choice: "items"},
		FieldIcons: {Choice: IconsNone}, FieldLanguage: {Choice: LanguageSystem}, FieldNavigation: {Choice: NavigationHeaderChoice},
		FieldMouse: {Choice: ChoiceOff}, FieldUsageLine: {Choice: ChoiceOff}, FieldReleaseCheck: {Choice: ChoiceOff}, FieldPictures: {Choice: ChoiceOff}, FieldRightClick: {Choice: ChoiceOff}, FieldFooter: {Choice: "2"},
		FieldEditor: {Text: " nano "}, KeyField(tui.ActionInfo): {Text: "f7"}, KeyField(tui.ActionSave): {Text: "ctrl+s"}}, text)
	if !reflect.DeepEqual(got, all) || problems != nil {
		t.Fatalf("Take() = %+v, %v; want %+v", got, problems, all)
	}
	if len(prefs.Keys) != 2 || prefs.Keys[tui.ActionSave] != "f7" {
		t.Fatalf("Take changed the keys of its argument: %v", prefs.Keys)
	}
	path := Path(t.TempDir())
	if err := Save(path, got, s.Schema); err != nil {
		t.Fatal(err)
	}
	if loaded, warnings := Load(path, s.Schema); !reflect.DeepEqual(loaded, all) || len(warnings) > 0 {
		t.Fatalf("Load() = %+v, %v", loaded, warnings)
	}
}

// The default key of an action takes its binding back, for a replaced and for an extra key.
func TestDefaultKeyTakesTheBindingBack(t *testing.T) {
	s := fullSettings(t)
	prefs := Default(s.Schema)
	prefs.Keys = map[tui.ActionID]string{tui.ActionInfo: "f6", tui.ActionSave: "f7"}
	got, problems := s.Take(prefs, map[tui.FieldID]tui.FormValue{KeyField(tui.ActionInfo): {Text: "i"}, KeyField(tui.ActionSave): {Text: "ctrl+s"}},
		translator(t, i18n.English, s.Schema.Keys))
	if got.Keys != nil || problems != nil {
		t.Fatalf("Take() = %v, %v", got.Keys, problems)
	}
}

func TestTakeReportsAnInvalidValueAtItsField(t *testing.T) {
	s := fullSettings(t)
	bare := s
	bare.Schema.Navigations, bare.Schema.DefaultNavigation, bare.Schema.UsageLine, bare.Schema.ReleaseCheck, bare.Schema.Pictures, bare.Schema.RightClick = nil, "", false, false, false, false
	noKeys := bare
	noKeys.Schema.Keys = nil
	save, help, info := KeyField(tui.ActionSave), KeyField(tui.ActionHelp), KeyField(tui.ActionInfo)
	for _, tt := range []struct {
		name   string
		s      Settings
		lang   i18n.Lang
		values map[tui.FieldID]tui.FormValue
		want   []tui.FieldID
		cause  string
	}{
		{"theme", s, i18n.English, map[tui.FieldID]tui.FormValue{FieldTheme: {Choice: "none such"}}, []tui.FieldID{FieldTheme}, `"none such" is no value`},
		{"mouse", s, i18n.German, map[tui.FieldID]tui.FormValue{FieldMouse: {}}, []tui.FieldID{FieldMouse}, "ist kein Wert"},
		{"navigation not offered", bare, i18n.English, map[tui.FieldID]tui.FormValue{FieldNavigation: {Choice: NavigationTabs}}, []tui.FieldID{FieldNavigation}, "no value"},
		{"usage line not offered", bare, i18n.English, map[tui.FieldID]tui.FormValue{FieldUsageLine: {Choice: ChoiceOff}}, []tui.FieldID{FieldUsageLine}, "no value"},
		{"pictures not offered", bare, i18n.English, map[tui.FieldID]tui.FormValue{FieldPictures: {Choice: ChoiceOn}}, []tui.FieldID{FieldPictures}, "no value"},
		{"right click not offered", bare, i18n.English, map[tui.FieldID]tui.FormValue{FieldRightClick: {Choice: ChoiceOn}}, []tui.FieldID{FieldRightClick}, "no value"},
		{"release check not offered", bare, i18n.English, map[tui.FieldID]tui.FormValue{FieldReleaseCheck: {Choice: ChoiceOn}}, []tui.FieldID{FieldReleaseCheck}, "no value"},
		{"editor", s, i18n.English, map[tui.FieldID]tui.FormValue{FieldEditor: {Text: "vi\x07"}}, []tui.FieldID{FieldEditor}, "control character"},
		{"one key twice", s, i18n.German, map[tui.FieldID]tui.FormValue{save: {Text: "f6"}, info: {Text: "f6"}}, []tui.FieldID{save, info}, "f6 gehört zu „"},
		{"key of a fixed action", s, i18n.English, map[tui.FieldID]tui.FormValue{save: {Text: "f9"}}, []tui.FieldID{save}, "f9 belongs to “help”"},
		{"letter", s, i18n.English, map[tui.FieldID]tui.FormValue{help: {Text: "x"}}, []tui.FieldID{help}, "x cannot be used: letters"},
		{"no key table", noKeys, i18n.English, map[tui.FieldID]tui.FormValue{save: {Text: "f6"}}, []tui.FieldID{""}, "no keys to rebind"},
	} {
		prefs := Default(tt.s.Schema)
		tt.values[FieldFooter] = tui.FormValue{Choice: "2"}
		got, problems := tt.s.Take(prefs, tt.values, translator(t, tt.lang, s.Schema.Keys))
		if !reflect.DeepEqual(got, prefs) {
			t.Errorf("%s: the refused values changed the preferences: %+v", tt.name, got)
		}
		var fields []tui.FieldID
		for _, p := range problems {
			fields = append(fields, p.Field)
		}
		if !slices.Equal(fields, tt.want) || !strings.Contains(problems[0].Cause, tt.cause) {
			t.Errorf("%s: problems %+v, want %v with %q", tt.name, problems, tt.want, tt.cause)
		}
	}
	if _, problems := (Settings{}).Take(Prefs{}, nil, translator(t, i18n.English, nil)); len(problems) != 1 {
		t.Errorf("an invalid schema: %v", problems)
	}
}

// savePage does what an application does on the save key.
func savePage(t *testing.T, s Settings, path string, prefs Prefs, form *tui.Form, text tui.Translator) (Prefs, bool) {
	t.Helper()
	next, problems := s.Take(prefs, form.Values(), text)
	form.SetProblems(problems)
	if len(problems) > 0 {
		return prefs, false
	}
	if err := Save(path, next, s.Schema); err != nil {
		t.Fatal(err)
	}
	return next, true
}

func TestSettingsPageByKeyAndByClick(t *testing.T) {
	s := fullSettings(t)
	text := translator(t, i18n.English, s.Schema.Keys)
	path, prefs := Path(t.TempDir()), Default(s.Schema)
	form := page(t, s, prefs, text)
	styles := plain(t)

	press := func(code rune) tui.ActionID {
		act, _ := form.Update(tea.KeyPressMsg{Code: code})
		return act
	}
	clicks := &tui.Clicks{Now: func() time.Time { return time.Time{} }}
	click := func(item string) {
		t.Helper()
		_, targets := form.View(styles, 100, 80)
		at := slices.IndexFunc(targets, func(x tui.Target) bool { return strings.HasSuffix(x.Item, item) })
		if at < 0 {
			t.Fatalf("no target %q", item)
		}
		r := targets[at].Rect
		if _, ok := form.Click(tui.NewMouseMap(targets, true, clicks).Handle(tea.MouseClickMsg{X: r.X, Y: r.Y, Button: tea.MouseLeft})); !ok {
			t.Fatalf("the click on %q does nothing", item)
		}
	}

	// A taken key is refused at its field and nothing is written.
	form.Focus(KeyField(tui.ActionSave))
	press(tea.KeyEnter)
	press(tea.KeyF9)
	if act, _ := form.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}); act != tui.ActionSave {
		t.Fatal("ctrl+s does not save")
	}
	if _, ok := savePage(t, s, path, prefs, form, text); ok || form.Focused() != KeyField(tui.ActionSave) {
		t.Fatalf("the taken key passed, focus %s", form.Focused())
	}
	if view, _ := form.View(styles, 100, 80); !strings.Contains(ansi.Strip(view), "f9 belongs to “help”. Choose another key.") {
		t.Fatalf("no problem at the key:\n%s", ansi.Strip(view))
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the refused save wrote a file: %v", err)
	}
	press(tea.KeyEnter)
	press(tea.KeyF6)

	form.Focus(FieldTheme)
	press(tea.KeyRight) // the arrows leave the value alone
	press(tea.KeyEnter)
	press(tea.KeyDown)
	press(tea.KeyEnter)
	click(string(FieldIcons))
	if !form.Open() {
		t.Fatal("a click does not open the values")
	}
	click("\x00" + IconsNone)
	form.Focus(KeyField(tui.ActionSave))
	click(string(KeyField(tui.ActionInfo)))
	click(string(KeyField(tui.ActionInfo))) // the second click of the double click waits for the key
	press(tea.KeyF7)

	want := prefs
	want.Theme, want.Icons, want.Keys = "sample dark", IconsNone, map[tui.ActionID]string{tui.ActionSave: "f6", tui.ActionInfo: "f7"}
	got, ok := savePage(t, s, path, prefs, form, text)
	if loaded, warnings := Load(path, s.Schema); !ok || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(loaded, want) || len(warnings) > 0 {
		t.Fatalf("saved %+v, loaded %+v, %v; want %+v", got, loaded, warnings, want)
	}
}

// Every field of the kit says under it what it does, in both languages and without the focus once the flat look is
// chosen; without it only the focused field does.
func TestEverySettingCarriesItsHint(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		s := fullSettings(t)
		s.Section, s.KeySection = "", ""
		text := translator(t, lang, s.Schema.Keys)
		fields, err := s.Fields(Default(s.Schema))
		if err != nil {
			t.Fatal(err)
		}
		for _, look := range []tui.FieldLook{tui.FieldsFramed, tui.FieldsFlat} {
			if err := s.Schema.Keys.SetLook(look); err != nil {
				t.Fatal(err)
			}
			form, err := tui.NewForm(tui.FormSpec{Fields: fields,
				Keys: tui.FormKeys{Up: "up", Down: "down", Next: "next", Prev: "prev", PageUp: "pgup", PageDown: "pgdown", Left: "left", Right: "right",
					First: "first", Last: "last", Enter: "enter", Toggle: "toggle", Back: tui.ActionBack},
				Apply: func(tui.FieldID, tui.FormValue) []tui.FormProblem { return nil }}, s.Schema.Keys, text)
			if err != nil {
				t.Fatal(err)
			}
			view, _ := form.View(plain(t), 80, 200)
			drawn := strings.Join(strings.Fields(ansi.Strip(view)), " ")
			for i, f := range fields {
				hint := text.Lookup(f.Hint)
				if f.Hint == "" || hint == "" || hint == string(f.Hint) {
					t.Errorf("%s: %s has no hint", lang, f.ID)
				} else if shown := strings.Contains(drawn, hint); shown != (look == tui.FieldsFlat || i == 0) {
					t.Errorf("%s, look %d: the hint of %s shows: %v", lang, look, f.ID, shown)
				}
			}
		}
	}
}
