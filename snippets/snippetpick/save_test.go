package snippetpick

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/tui"
)

func newFile(t *testing.T) *snippets.File {
	t.Helper()
	f, err := snippets.New(filepath.Join(t.TempDir(), "snippets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func newSaveForm(t *testing.T, spec SaveSpec, lang i18n.Lang) *SaveForm {
	t.Helper()
	keys := keymap(t, tui.CharsetASCII)
	spec.Keys = formKeys()
	f, err := NewSaveForm(spec, keys, translator(t, lang, keys))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func fill(t *testing.T, f *SaveForm, values map[tui.FieldID]tui.FormValue) {
	t.Helper()
	for id, v := range values {
		if err := f.form.SetValue(id, v); err != nil {
			t.Fatal(err)
		}
	}
}

func text(s string) tui.FormValue { return tui.FormValue{Text: s} }

func loaded(t *testing.T, file *snippets.File) []snippets.Snippet {
	t.Helper()
	items, _, err := file.Load()
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func TestSaveWritesTheSnippetThroughApply(t *testing.T) {
	file := newFile(t)
	f := newSaveForm(t, SaveSpec{File: file, Command: "tail -n 5 {}", Tool: "viewer"}, i18n.English)
	fill(t, f, map[tui.FieldID]tui.FormValue{
		FieldName: text(" tail "), FieldTags: text("logs, , files"), FieldFiles: text("*.log"),
		FieldConfirm: {Choice: "yes"}, FieldKey: text("t"),
	})
	act, _ := f.Update(press("ctrl+s"))
	if act != tui.ActionSave {
		t.Fatalf("answer %q", act)
	}
	want := snippets.Snippet{Name: "tail", Command: "tail -n 5 {}", Tags: []string{"logs", "files"}, Files: "*.log",
		Confirm: true, Keys: map[string]string{"viewer": "t"}}
	got := loaded(t, file)
	if len(got) != 1 || got[0].Name != want.Name || got[0].Command != want.Command || !slices.Equal(got[0].Tags, want.Tags) ||
		got[0].Files != want.Files || !got[0].Confirm || got[0].Keys["viewer"] != "t" {
		t.Errorf("saved %+v, want %+v", got, want)
	}
	if s, ok := f.Saved(); !ok || s.Name != "tail" {
		t.Errorf("saved %+v %v", s, ok)
	}
}

func TestSaveWithoutToolHasNoKeyField(t *testing.T) {
	f := newSaveForm(t, SaveSpec{File: newFile(t), Command: "ls"}, i18n.English)
	if _, ok := f.form.Values()[FieldKey]; ok {
		t.Error("a key field without a tool")
	}
}

// Enter never saves, and a refused save keeps every input and says why under the field.
func TestRefusedSaveKeepsTheFormAndWritesNothing(t *testing.T) {
	for _, tt := range []struct {
		name   string
		values map[tui.FieldID]tui.FormValue
		want   string
	}{
		{"no name", map[tui.FieldID]tui.FormValue{FieldName: text("")}, "The name is empty."},
		{"no command", map[tui.FieldID]tui.FormValue{FieldName: text("x"), FieldCommand: text(" ")}, "The command is empty."},
		{"quoted placeholder", map[tui.FieldID]tui.FormValue{FieldName: text("x"), FieldCommand: text(`echo "{{a}}"`)}, "A placeholder stands in quotes"},
		{"placeholder in a comment", map[tui.FieldID]tui.FormValue{FieldName: text("x"), FieldCommand: text("ls # {{a}}")}, "A placeholder stands where its value would not stay apart"},
		{"reference to a script", map[tui.FieldID]tui.FormValue{FieldName: text("x"), FieldCommand: text("sh {{script:a.sh}}")}, "The command refers to a script"},
		{"invalid pattern", map[tui.FieldID]tui.FormValue{FieldName: text("x"), FieldFiles: text("[a")}, "The pattern is invalid."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			file := newFile(t)
			f := newSaveForm(t, SaveSpec{File: file, Command: "ls {}"}, i18n.English)
			fill(t, f, tt.values)
			if act, handled := f.Update(press("ctrl+s")); act != "" || !handled {
				t.Fatalf("answer %q %v", act, handled)
			}
			if _, ok := f.Saved(); ok {
				t.Error("saved")
			}
			if items := loaded(t, file); len(items) != 0 {
				t.Errorf("written: %+v", items)
			}
			contains(t, plain(t, f, 100, 40), tt.want)
		})
	}
	f := newSaveForm(t, SaveSpec{File: newFile(t), Command: "ls"}, i18n.English)
	fill(t, f, map[tui.FieldID]tui.FormValue{FieldName: text("x")})
	if act, _ := f.Update(press("enter")); act == tui.ActionSave {
		t.Error("enter saved")
	}
}

func TestSaveRefusesAUsedName(t *testing.T) {
	file := newFile(t)
	if err := file.Apply(snippets.Add(snippets.Snippet{Name: "x", Command: "true"})); err != nil {
		t.Fatal(err)
	}
	f := newSaveForm(t, SaveSpec{File: file, Command: "false"}, i18n.German)
	fill(t, f, map[tui.FieldID]tui.FormValue{FieldName: text("x")})
	if act, _ := f.Update(press("ctrl+s")); act != "" {
		t.Fatalf("answer %q", act)
	}
	contains(t, plain(t, f, 100, 40), "Ein Snippet mit diesem Namen gibt es schon.")
	if items := loaded(t, file); len(items) != 1 || items[0].Command != "true" {
		t.Errorf("changed: %+v", items)
	}
}

// With the revision a person saw, a change made since then writes nothing, takes the new revision and the next
// save goes through.
func TestSaveFromARevisionRefusesAChangeMadeMeanwhile(t *testing.T) {
	file := newFile(t)
	_, seen, err := file.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Apply(snippets.Add(snippets.Snippet{Name: "other", Command: "true"})); err != nil {
		t.Fatal(err)
	}
	f := newSaveForm(t, SaveSpec{File: file, Seen: &seen, Command: "ls"}, i18n.English)
	fill(t, f, map[tui.FieldID]tui.FormValue{FieldName: text("mine")})
	if act, _ := f.Update(press("ctrl+s")); act != "" {
		t.Fatalf("answer %q", act)
	}
	contains(t, plain(t, f, 100, 40), "changed since they were read. Nothing was written.")
	if items := loaded(t, file); len(items) != 1 {
		t.Fatalf("written: %+v", items)
	}
	if act, _ := f.Update(press("ctrl+s")); act != tui.ActionSave {
		t.Fatalf("second save: %q", act)
	}
	if items := loaded(t, file); len(items) != 2 || items[1].Name != "mine" {
		t.Errorf("saved %+v", items)
	}
}

func TestSaveNeverWritesAFileOfANewerFormat(t *testing.T) {
	file := newFile(t)
	if err := writeFile(file.Path(), "version: 99\nsnippets: []\n"); err != nil {
		t.Fatal(err)
	}
	f := newSaveForm(t, SaveSpec{File: file, Command: "ls"}, i18n.English)
	fill(t, f, map[tui.FieldID]tui.FormValue{FieldName: text("x")})
	if act, _ := f.Update(press("ctrl+s")); act != "" {
		t.Fatalf("answer %q", act)
	}
	contains(t, plain(t, f, 100, 40), "The snippet was not saved:", "newer")
	if got := readFile(t, file.Path()); got != "version: 99\nsnippets: []\n" {
		t.Errorf("the file changed: %q", got)
	}
}

func TestNewSaveFormRefusesWhatCannotWork(t *testing.T) {
	keys := keymap(t, tui.CharsetASCII)
	text := translator(t, i18n.English, keys)
	ok := SaveSpec{Keys: formKeys(), File: newFile(t), Command: "ls"}
	for name, tt := range map[string]struct {
		spec SaveSpec
		keys *tui.Keymap
	}{
		"no keys":              {ok, nil},
		"no file":              {SaveSpec{Keys: formKeys(), Command: "ls"}, keys},
		"control in a command": {SaveSpec{Keys: formKeys(), File: ok.File, Command: "ls\n"}, keys},
	} {
		if _, err := NewSaveForm(tt.spec, tt.keys, text); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
