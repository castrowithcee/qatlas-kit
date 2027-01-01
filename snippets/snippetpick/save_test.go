package snippetpick

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// open is a form on list for the entry with the key, or for a new one.
func open(t *testing.T, list *snippetlist.List, key string, change func(*SaveSpec)) *SaveForm {
	t.Helper()
	f, err := tryOpen(t, list, key, change)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func tryOpen(t *testing.T, list *snippetlist.List, key string, change func(*SaveSpec)) (*SaveForm, error) {
	t.Helper()
	keys := keymap(t, tui.CharsetASCII)
	spec := SaveSpec{List: list, Keys: formKeys(), Confirm: actYes, Cancel: actNo, Tool: "viewer"}
	if key != "" {
		e := entryOf(t, list, key)
		spec.Entry = &e
	}
	if change != nil {
		change(&spec)
	}
	return NewSaveForm(spec, keys, translator(t, i18n.English, keys))
}

func entryOf(t *testing.T, list *snippetlist.List, key string) snippetlist.Entry {
	t.Helper()
	all, err := list.Load()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(all.Entries(), func(e snippetlist.Entry) bool { return e.Key() == key })
	if i < 0 {
		t.Fatalf("no entry %q", key)
	}
	return all.Entries()[i]
}

// set puts a value into a field as a person would leave it.
func set(t *testing.T, f *SaveForm, id tui.FieldID, v tui.FormValue) {
	t.Helper()
	if err := f.form.SetValue(id, v); err != nil {
		t.Fatal(err)
	}
	f.sync()
}

func text(s string) tui.FormValue { return tui.FormValue{Text: s} }

// write types s into the field id, replacing what it holds.
func write(t *testing.T, f *SaveForm, id tui.FieldID, s string) {
	t.Helper()
	if !f.form.Focus(id) {
		t.Fatalf("no field %q", id)
	}
	for range len([]rune(f.val(id).Text)) {
		f.Update(press("backspace"))
	}
	for _, r := range s {
		if r == '\n' {
			f.Update(press("enter"))
			continue
		}
		f.Update(press(string(r)))
	}
}

func saves(t *testing.T, f *SaveForm) {
	t.Helper()
	if act, _ := f.Update(press("ctrl+s")); act != tui.ActionSave {
		t.Fatalf("not saved: %q\n%s", act, plain(t, f, 99, 60))
	}
}

func refuses(t *testing.T, f *SaveForm, words ...string) {
	t.Helper()
	if act, handled := f.Update(press("ctrl+s")); act != "" || !handled {
		t.Fatalf("answer %q %v", act, handled)
	}
	contains(t, flowed(plain(t, f, 99, 120)), words...)
}

// flowed is a view as one text, without the wrapping of its lines.
func flowed(view string) string { return strings.Join(strings.Fields(view), " ") }

func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		at, err := filepath.Rel(dir, path)
		if at = filepath.ToSlash(at); !strings.Contains(at, snippets.WorkFolder) && !strings.HasPrefix(at, "local/") && !strings.HasSuffix(at, ".lock") {
			out[at] = readFile(t, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSaveNewSnippet(t *testing.T) {
	list, dir := folderOf(t, nil, nil)
	f := open(t, list, "", func(s *SaveSpec) { s.Command = "tail -n 5 {}" })
	if f.Changed() {
		t.Error("a new form counts as changed")
	}
	write(t, f, FieldName, "Tail a log")
	write(t, f, FieldTags, "logs,files")
	f.Update(press("tab"))
	f.Update(press("space")) // Linux
	set(t, f, FieldFiles, text("*.log"))
	set(t, f, FieldConfirm, tui.FormValue{Choice: "yes"})
	set(t, f, FieldKey, text("t"))
	saves(t, f)
	const want = "name: Tail a log\ntext: tail -n 5 {}\ntags:\n  - logs\n  - files\nos:\n  - linux\nfiles: '*.log'\nconfirm: true\nkeys:\n  viewer: t\n"
	if got := files(t, dir)["mine/snippets/tail-a-log.yaml"]; got != want {
		t.Errorf("got\n%s", got)
	}
	e, ok := f.Saved()
	if !ok || e.Key() != "mine/snippet/tail-a-log" || e.Name != "Tail a log" {
		t.Errorf("saved %+v %v", e, ok)
	}
	if entryOf(t, list, e.Key()).Name != e.Name {
		t.Error("the list has another entry")
	}
}

// A row for a variable comes while its name is typed and goes with it, and what was typed there comes back.
func TestVariablesFollowTheText(t *testing.T) {
	list, dir := folderOf(t, nil, nil)
	f := open(t, list, "", nil)
	write(t, f, FieldName, "x")
	write(t, f, FieldText, "echo {{ve")
	has := func(name string) bool {
		_, ok := f.form.Values()[variableField(name, partDefault)]
		return ok
	}
	if len(f.names) != 0 {
		t.Fatalf("names %q", f.names)
	}
	contains(t, flowed(plain(t, f, 80, 60)), "{{name}} asks for a value")
	for _, r := range "r}} --all" {
		f.Update(press(string(r)))
	}
	if !has("ver") || f.val(FieldText).Text != "echo {{ver}} --all" {
		t.Fatalf("text %q, names %q", f.val(FieldText).Text, f.names)
	}
	contains(t, plain(t, f, 80, 60), "Asks for ver", "Comment or example", "Default", "Choices (a, b)")
	write(t, f, variableField("ver", partComment), "a tag")
	write(t, f, variableField("ver", partDefault), "v1")
	write(t, f, variableField("ver", partChoices), "v1,v2")
	f.form.Focus(FieldText)
	// In the middle of the text, where the cursor has to stay.
	for range len("}} --all") {
		f.Update(press("left"))
	}
	f.Update(press("s"))
	if has("ver") || !has("vers") || f.val(FieldText).Text != "echo {{vers}} --all" {
		t.Fatalf("text %q, names %q", f.val(FieldText).Text, f.names)
	}
	f.Update(press("backspace"))
	if got := f.form.Values(); got[variableField("ver", partComment)].Text != "a tag" || !slices.Equal(got[variableField("ver", partChoices)].Tags, []string{"v1", "v2"}) {
		t.Fatalf("the input did not come back: %+v", got)
	}
	// A quote that is not closed yet refuses the place, and takes no input away.
	f.Update(press("home"))
	f.Update(press("'"))
	if !has("ver") {
		t.Fatal("an open quote takes the row away")
	}
	refuses(t, f, "A placeholder stands in quotes")
	f.Update(press("backspace"))
	saves(t, f)
	const want = "name: x\ntext: echo {{ver}} --all\nvariables:\n  ver:\n    comment: a tag\n    default: v1\n    choices:\n      - v1\n      - v2\n"
	if got := files(t, dir)["mine/snippets/x.yaml"]; got != want {
		t.Errorf("got\n%s", got)
	}
}

// rich is a file with all a form does not show or cannot show as it is.
const rich = `# how we do it
name: Deploy  # the old way
kind: command
text: |
  cd /srv/example
  	deploy {{version}} {{where}}
tags: [release, release, "a, b"]
os: [windows, linux, linux]
shell: sh
variables:
  version:
    default: |
      two
      lines
    choices: ["a, b", "", "c\nd", " e ", "a, b"]
    hint: 5
  other:
    comment: kept
keys: {viewer: d, elsewhere: x}
replaces: team/deploy
rating: [1, 2]
`

func richForm(t *testing.T) (*SaveForm, string) {
	t.Helper()
	list, dir := folderOf(t, nil, nil)
	put(t, filepath.Join(dir, "mine/snippets/deploy.yaml"), rich)
	return open(t, list, "mine/snippet/deploy", nil), dir
}

func TestSavingNothingKeepsEveryByte(t *testing.T) {
	f, dir := richForm(t)
	before := files(t, dir)
	if f.Changed() {
		t.Error("an open form counts as changed")
	}
	// Also after something was typed and taken back.
	write(t, f, FieldName, "Deployed")
	write(t, f, FieldName, "Deploy")
	saves(t, f)
	if got := files(t, dir); !reflect.DeepEqual(got, before) {
		t.Errorf("got %q", got)
	}
}

func TestChangeKeepsWhatTheFormDoesNotShow(t *testing.T) {
	f, dir := richForm(t)
	set(t, f, variableField("version", partComment), text("a tag"))
	saves(t, f)
	got := files(t, dir)["mine/snippets/deploy.yaml"]
	want := strings.Replace(rich, "    hint: 5\n", "    hint: 5\n    comment: a tag\n", 1)
	want = strings.Replace(want, "Deploy  # the", "Deploy # the", 1)
	if got != want {
		t.Errorf("got\n%s", got)
	}

	// Without the name in the text its row is gone, and the help stays in the file.
	f, dir = richForm(t)
	set(t, f, FieldText, text("deploy {{where}}"))
	set(t, f, FieldKey, text(""))
	saves(t, f)
	contains(t, files(t, dir)["mine/snippets/deploy.yaml"], "text: deploy {{where}}\n", "hint: 5", "      two\n", "comment: kept", "keys: {elsewhere: x}", "rating: [1, 2]")

	// A further choice leaves the odd ones.
	f, dir = richForm(t)
	f.form.Focus(variableField("version", partChoices))
	for _, r := range "new," {
		f.Update(press(string(r)))
	}
	saves(t, f)
	if got := entryOf(t, f.spec.List, "mine/snippet/deploy").Snippet.Variables["version"].Choices; !slices.Equal(got, []string{"a, b", "c\nd", " e ", "new"}) {
		t.Errorf("choices %q", got)
	}
	contains(t, files(t, dir)["mine/snippets/deploy.yaml"], "hint: 5")
}

// A change made meanwhile is never overwritten unseen, and no input is lost.
func TestConflictKeepsBothChanges(t *testing.T) {
	f, dir := richForm(t)
	at := filepath.Join(dir, "mine/snippets/deploy.yaml")
	set(t, f, FieldName, text("Mine"))
	set(t, f, FieldTags, tui.FormValue{Tags: []string{"mine"}})
	other := strings.NewReplacer("Deploy  #", "Theirs #", "comment: kept", "comment: theirs", "deploy {{version}}", "deploy --fast {{version}}").Replace(rich)
	put(t, at, other)
	refuses(t, f, "The file changed since you opened it. Nothing was written", "This changed there too and is now: Theirs")
	if readFile(t, at) != other {
		t.Fatal("the change of others is gone")
	}
	if f.val(FieldName).Text != "Mine" || !strings.Contains(f.val(FieldText).Text, "--fast") || !f.Changed() {
		t.Errorf("values %+v", f.vals)
	}
	saves(t, f)
	contains(t, readFile(t, at), "name: Mine", "tags: [mine]", "comment: theirs", "deploy --fast")

	// A file that is gone comes back as a new one, once the person knows.
	f, dir = richForm(t)
	set(t, f, FieldName, text("Mine"))
	if err := os.Remove(filepath.Join(dir, "mine/snippets/deploy.yaml")); err != nil {
		t.Fatal(err)
	}
	refuses(t, f, "The file is no longer there. Nothing was written", "adds it to mine as a new one")
	if got := files(t, dir); len(got) != 1 {
		t.Errorf("written: %q", got)
	}
	saves(t, f)
	contains(t, files(t, dir)["mine/snippets/mine.yaml"], "name: Mine", "replaces: team/deploy")

	// One that is damaged now is not written over.
	f, dir = richForm(t)
	set(t, f, FieldName, text("Mine"))
	put(t, filepath.Join(dir, "mine/snippets/deploy.yaml"), "name: [\n")
	refuses(t, f, "Nothing was saved")
	refuses(t, f, "Nothing was saved")
	if got := files(t, dir)["mine/snippets/deploy.yaml"]; got != "name: [\n" {
		t.Errorf("got %q", got)
	}
}

func TestSaveInOffersWhatTakesChanges(t *testing.T) {
	list, dir := world(t)
	f := open(t, list, "", nil)
	if _, ok := f.form.Values()[FieldSource]; ok {
		t.Error("a choice of one source")
	}
	f = open(t, list, "", func(s *SaveSpec) { s.Writable = func(name string) bool { return name == "team" } })
	view := plain(t, f, 80, 60)
	contains(t, view, "Save in", "mine")
	if f.target().Name != "mine" || strings.Contains(view, "Everyone who uses") {
		t.Fatalf("target %q in\n%s", f.target().Name, view)
	}
	write(t, f, FieldName, "watch")
	write(t, f, FieldText, "watch {{script:deploy.sh}}")
	contains(t, flowed(plain(t, f, 99, 60)), "script deploy.sh, but mine holds no scripts yet")
	f.form.Focus(FieldSource)
	f.Update(press("enter"))
	f.Update(press("down"))
	f.Update(press("enter"))
	contains(t, flowed(plain(t, f, 99, 60)), "Everyone who uses Garden team (team) gets it.")
	if len(f.missing) != 0 {
		t.Errorf("missing %q", f.missing)
	}
	saves(t, f)
	if files(t, dir)["team/snippets/watch.yaml"] == "" {
		t.Errorf("files %q", files(t, dir))
	}
	// Changing one of others that takes changes changes it there.
	g := open(t, list, "team/snippet/watch", func(s *SaveSpec) { s.Writable = func(name string) bool { return name == "team" } })
	set(t, g, FieldName, text("look"))
	saves(t, g)
	contains(t, files(t, dir)["team/snippets/watch.yaml"], "name: look")
}

func TestOwnVersionOfOthers(t *testing.T) {
	list, dir := world(t)
	put(t, filepath.Join(dir, "team/snippets/note.yaml"), "# kept\nname: handover\nkind: text\ntext: What is open?\nrating: 5\n")
	before := files(t, dir)
	f := open(t, list, "team/snippet/note", nil)
	contains(t, flowed(plain(t, f, 99, 60)), "This makes your own version. It takes the place of the one from Garden team (team), which stays as it is.")
	set(t, f, FieldText, text("What is left?"))
	saves(t, f)
	after := files(t, dir)
	if got := after["mine/snippets/handover.yaml"]; got != "# kept\nname: handover\nkind: text\ntext: What is left?\nrating: 5\nreplaces: team/note\n" {
		t.Errorf("got\n%s", got)
	}
	delete(after, "mine/snippets/handover.yaml")
	if !reflect.DeepEqual(after, before) {
		t.Error("something else changed")
	}
	all, err := list.Load()
	if err != nil || slices.ContainsFunc(all.Entries(), func(e snippetlist.Entry) bool { return e.Key() == "team/snippet/note" }) {
		t.Errorf("the original is still listed, %v", err)
	}

	// An own version would lose its script, so it waits until there is one of the person.
	f = open(t, list, "team/snippet/deploy", nil)
	refuses(t, f, "The script deploy.sh lies in Garden team (team) and not in your source")
	s := open(t, list, "team/script/deploy.sh", nil)
	set(t, s, FieldText, text("#!/bin/sh\necho mine\n"))
	saves(t, s)
	after = files(t, dir)
	if after["mine/scripts/deploy.sh"] != "#!/bin/sh\necho mine\n" || after["mine/scripts/deploy.sh.yaml"] != "replaces: team/deploy.sh\n" ||
		after["team/scripts/deploy.sh"] != before["team/scripts/deploy.sh"] {
		t.Errorf("files %q", after)
	}
	f = open(t, list, "team/snippet/deploy", nil)
	saves(t, f)
	contains(t, files(t, dir)["mine/snippets/deploy.yaml"], "replaces: team/deploy")
}

func TestFormChangesTheOriginalAndTranslationsStay(t *testing.T) {
	const names = "translations:\n  de:\n    name: Sichern\n    variables:\n      days:\n        comment: Tage\n"
	list, dir := folderOf(t, nil, map[string]map[string]string{"team": {
		"snippets/save.yaml": "name: Save\ntext: echo {{days}}\n" + names, "scripts/db.sh": "#!/bin/sh\n", "scripts/db.sh.yaml": "args: \"{{days}}\"\n" + names}})
	list.SetLanguage("de")
	writable := func(s *SaveSpec) { s.Writable = func(string) bool { return true } }
	for _, key := range []string{"team/snippet/save", "team/script/db.sh"} {
		f := open(t, list, key, writable)
		if got := f.form.Values()[FieldName].Text; got == "Sichern" {
			t.Errorf("%s: the form shows the translation", key)
		}
		set(t, f, FieldName, text("Backup"))
		saves(t, f)
	}
	after := files(t, dir)
	if got := after["team/snippets/save.yaml"]; got != "name: Backup\ntext: echo {{days}}\n"+names {
		t.Errorf("the snippet is\n%s", got)
	}
	if got := after["team/scripts/db.sh.yaml"]; got != "args: \"{{days}}\"\n"+names+"name: Backup\n" {
		t.Errorf("the metadata are\n%s", got)
	}

	// An own version begins with what the list shows.
	for _, key := range []string{"team/snippet/save", "team/script/db.sh"} {
		f := open(t, list, key, nil)
		saves(t, f)
	}
	after = files(t, dir)
	for _, at := range []string{"mine/snippets/sichern.yaml", "mine/scripts/db.sh.yaml"} {
		if got := after[at]; !strings.Contains(got, "name: Sichern") || !strings.Contains(got, "comment: Tage") || strings.Contains(got, "translations") {
			t.Errorf("%s is\n%s", at, got)
		}
	}
}

func TestWithoutASourceToWriteToThereIsNoForm(t *testing.T) {
	list, dir := world(t)
	put(t, filepath.Join(dir, "sources.yaml"), "version: 1\nsources:\n  - name: team\n")
	for _, key := range []string{"", "team/snippet/note"} {
		if _, err := tryOpen(t, list, key, nil); err == nil || !strings.Contains(err.Error(), "no source to write to") {
			t.Errorf("%q: error %v", key, err)
		}
	}
}

func scripts(t *testing.T) (*snippetlist.List, string) {
	t.Helper()
	list, dir := folderOf(t, []snippets.Snippet{{Name: "nightly", Command: "{{script:backup/db.sh}} {{days}}"}}, nil)
	put(t, filepath.Join(dir, "mine/scripts/backup/db.sh"), "#!/bin/sh\necho db\n")
	put(t, filepath.Join(dir, "mine/scripts/backup/db.sh.yaml"), "# about it\nargs: \"{{days}}\"\nrating: 5\n")
	put(t, filepath.Join(dir, "mine/scripts/other.sh"), "#!/bin/sh\n")
	put(t, filepath.Join(dir, "mine/scripts/tool.bin"), "\x7fELF\x00\xff\r\n")
	return list, dir
}

func TestNewScript(t *testing.T) {
	list, dir := scripts(t)
	before := files(t, dir)
	f := open(t, list, "", nil)
	f.form.Focus(FieldKind)
	f.Update(press("enter"))
	f.Update(press("down"))
	f.Update(press("down"))
	f.Update(press("enter"))
	if _, ok := f.form.Values()[FieldShell]; ok || f.val(FieldKind).Choice != kindScript {
		t.Fatalf("values %+v", f.form.Values())
	}
	write(t, f, FieldText, "#!/bin/sh\necho \"$1\"\n")
	write(t, f, FieldArgs, "{{bed}} 'x")
	refuses(t, f, "The script has no file", "The arguments cannot be read")
	write(t, f, FieldArgs, "{{bed}}")
	write(t, f, variableField("bed", partDefault), "herbs")
	for path, want := range map[string]string{"../a.sh": "cannot have this name", "Other.sh": "There is a file with this name already", "other.sh": "It was not touched"} {
		write(t, f, FieldPath, path)
		refuses(t, f, want)
	}
	if !reflect.DeepEqual(files(t, dir), before) {
		t.Fatal("a refused script was written")
	}
	write(t, f, FieldPath, "beds/water.sh")
	saves(t, f)
	after := files(t, dir)
	if after["mine/scripts/beds/water.sh"] != "#!/bin/sh\necho \"$1\"\n" || after["mine/scripts/beds/water.sh.yaml"] != "variables:\n  bed:\n    default: herbs\nargs: '{{bed}}'\n" {
		t.Errorf("files %q", after)
	}
	if e, _ := f.Saved(); e.Key() != "mine/script/beds/water.sh" || e.Name != "water.sh" {
		t.Errorf("saved %+v", e)
	}
}

func TestChangeScriptWithItsReferences(t *testing.T) {
	list, dir := scripts(t)
	f := open(t, list, "mine/script/backup/db.sh", nil)
	write(t, f, FieldPath, "save.sh")
	set(t, f, FieldText, text("#!/bin/sh\necho all\n"))
	set(t, f, FieldConfirm, tui.FormValue{Choice: "yes"})
	saves(t, f)
	after := files(t, dir)
	if after["mine/scripts/save.sh"] != "#!/bin/sh\necho all\n" || after["mine/scripts/save.sh.yaml"] != "# about it\nargs: \"{{days}}\"\nrating: 5\nconfirm: true\n" ||
		after["mine/scripts/backup/db.sh"] != "" || !strings.Contains(after["mine/snippets/nightly.yaml"], "{{script:save.sh}}") {
		t.Errorf("files %q", after)
	}
	if e, _ := f.Saved(); e.Key() != "mine/script/save.sh" || e.Name != "save.sh" {
		t.Errorf("saved %+v", e)
	}
	f = open(t, list, "mine/script/save.sh", nil)
	write(t, f, FieldPath, "other.sh")
	before := files(t, dir)
	refuses(t, f, "There is a file with this name already")
	if !reflect.DeepEqual(files(t, dir), before) {
		t.Error("something was written")
	}
}

// A step that fails is no saved script, and saving again goes on from there, also after somebody else changed the file.
func TestChangeScriptGoesOnAfterAFailure(t *testing.T) {
	list, dir := scripts(t)
	f := open(t, list, "mine/script/backup/db.sh", nil)
	write(t, f, FieldPath, "save.sh")
	set(t, f, FieldText, text(strings.Repeat("# too much\n", 100_000))) // the rename works, and the content is refused
	refuses(t, f, "Only a part is saved yet")
	after := files(t, dir)
	if _, ok := f.Saved(); ok || after["mine/scripts/save.sh"] != "#!/bin/sh\necho db\n" || !strings.Contains(after["mine/snippets/nightly.yaml"], "save.sh") {
		t.Fatalf("saved %v, files %q", ok, after)
	}
	if f.val(FieldName).Text != "save.sh" || !f.Changed() {
		t.Errorf("name %q", f.val(FieldName).Text)
	}
	put(t, filepath.Join(dir, "mine/scripts/save.sh.yaml"), "name: Theirs\nargs: \"{{days}}\"\n")
	set(t, f, FieldText, text("#!/bin/sh\necho all\n"))
	refuses(t, f, "Only a part is saved yet")
	if f.val(FieldName).Text != "Theirs" || f.val(FieldText).Text != "#!/bin/sh\necho all\n" {
		t.Errorf("name %q, text %q", f.val(FieldName).Text, f.val(FieldText).Text)
	}
	saves(t, f)
	after = files(t, dir)
	if after["mine/scripts/save.sh"] != "#!/bin/sh\necho all\n" || after["mine/scripts/save.sh.yaml"] != "name: Theirs\nargs: \"{{days}}\"\n" {
		t.Errorf("files %q", after)
	}
}

func TestScriptThatIsNoTextStays(t *testing.T) {
	list, dir := scripts(t)
	f := open(t, list, "mine/script/tool.bin", nil)
	contains(t, flowed(plain(t, f, 80, 60)), "No text (8 bytes). It stays as it is.")
	set(t, f, FieldName, text("A tool"))
	write(t, f, FieldPath, "bin/tool")
	saves(t, f)
	if after := files(t, dir); after["mine/scripts/bin/tool"] != "\x7fELF\x00\xff\r\n" || after["mine/scripts/bin/tool.yaml"] != "name: A tool\n" {
		t.Errorf("files %q", after)
	}
	list, dir = folderOf(t, nil, map[string]map[string]string{"team": {"scripts/tool.bin": "\x00", "scripts/bad.sh": "x", "scripts/bad.sh.yaml": "name: [\n"}})
	before := files(t, dir)
	for key, want := range map[string]string{"team/script/tool.bin": "the script is no text", "team/script/bad.sh": "metadata of the script are damaged"} {
		if _, err := tryOpen(t, list, key, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v", key, err)
		}
	}
	if !reflect.DeepEqual(files(t, dir), before) {
		t.Error("something was written")
	}
}

func TestMissingScriptIsChosenAnew(t *testing.T) {
	list, dir := scripts(t)
	put(t, filepath.Join(dir, "mine/snippets/nightly.yaml"), "name: nightly\ntext: \"{{script:gone.sh}} a {{script:gone.sh}}\"\n")
	f := open(t, list, "mine/snippet/nightly", nil)
	contains(t, flowed(plain(t, f, 99, 60)), "The text refers to the script gone.sh, which mine does not hold.")
	f.form.Focus(missingField("gone.sh"))
	f.Update(press("enter"))
	contains(t, plain(t, f, 99, 60), "backup/db.sh", "other.sh")
	f.Update(press("down"))
	f.Update(press("down"))
	f.Update(press("enter"))
	if f.val(FieldText).Text != "{{script:other.sh}} a {{script:other.sh}}" || len(f.missing) != 0 {
		t.Fatalf("text %q, missing %q", f.val(FieldText).Text, f.missing)
	}
	saves(t, f)
	contains(t, files(t, dir)["mine/snippets/nightly.yaml"], "{{script:other.sh}} a {{script:other.sh}}")
}

// secret is a made up value that looks like one, put together here so that no file holds it.
func secret() string { return "pass" + "word=" + strings.Repeat("x1", 8) }

func TestSecretsAreAskedAbout(t *testing.T) {
	for name, fill := range map[string]func(t *testing.T, f *SaveForm){
		"text":    func(t *testing.T, f *SaveForm) { set(t, f, FieldText, text("login --"+secret())) },
		"name":    func(t *testing.T, f *SaveForm) { set(t, f, FieldName, text(secret())) },
		"tag":     func(t *testing.T, f *SaveForm) { set(t, f, FieldTags, tui.FormValue{Tags: []string{secret()}}) },
		"comment": func(t *testing.T, f *SaveForm) { set(t, f, variableField("user", partComment), text(secret())) },
		"default by its name": func(t *testing.T, f *SaveForm) {
			set(t, f, FieldText, text("login {{pass"+"word}}"))
			set(t, f, variableField("pass"+"word", partDefault), text(strings.Repeat("x1", 8)))
		},
		"choice": func(t *testing.T, f *SaveForm) {
			set(t, f, variableField("user", partChoices), tui.FormValue{Tags: []string{"a", secret()}})
		},
		"script": func(t *testing.T, f *SaveForm) {
			set(t, f, FieldKind, tui.FormValue{Choice: kindScript})
			set(t, f, FieldPath, text("a.sh"))
			set(t, f, FieldText, text("export "+secret()))
		},
	} {
		t.Run(name, func(t *testing.T) {
			list, dir := folderOf(t, nil, nil)
			f := open(t, list, "", nil)
			set(t, f, FieldName, text("login"))
			set(t, f, FieldText, text("login {{user}}"))
			fill(t, f)
			refuses(t, f, "looks like a password or token?", "{{token}}")
			f.Update(press("ctrl+s"))
			f.Update(press("enter")) // the answer to enter goes back
			if f.dialog != nil || len(files(t, dir)) != 1 {
				t.Fatalf("written: %q", files(t, dir))
			}
			refuses(t, f, "Look at:")
			f.Update(press("esc"))
			if f.dialog != nil || !f.Changed() {
				t.Fatal("the way back leads elsewhere")
			}
			refuses(t, f, "Look at:")
			if act, _ := f.Update(press("y")); act != tui.ActionSave || len(files(t, dir)) == 1 {
				t.Fatalf("answer %q, files %q", act, files(t, dir))
			}
		})
	}
	// An answer counts for this content only.
	list, dir := folderOf(t, nil, nil)
	f := open(t, list, "", nil)
	set(t, f, FieldName, text("login"))
	set(t, f, FieldText, text("login --"+secret()))
	put(t, filepath.Join(dir, "mine", snippets.SourceFile), "version: 99\n")
	refuses(t, f, "Look at:")
	f.Update(press("y"))
	contains(t, flowed(plain(t, f, 99, 80)), "Nothing was saved")
	refuses(t, f, "Nothing was saved")
	write(t, f, FieldName, "log in")
	refuses(t, f, "Look at:")
}

func TestLeavingAsksOnceForChanges(t *testing.T) {
	list, _ := folderOf(t, nil, nil)
	f := open(t, list, "", nil)
	if act, _ := f.Update(press("esc")); act != tui.ActionBack {
		t.Fatalf("answer %q without a change", act)
	}
	write(t, f, FieldName, "x")
	if act, _ := f.Update(press("esc")); act != "" {
		t.Fatalf("answer %q", act)
	}
	contains(t, plain(t, f, 80, 20), "Drop what you typed?", "Leaving drops them.")
	f.Update(press("n"))
	if f.val(FieldName).Text != "x" {
		t.Error("the input is gone")
	}
	f.Update(press("esc"))
	if act, _ := f.Update(press("y")); act != tui.ActionBack {
		t.Errorf("answer %q", act)
	}
	// What was typed for a variable that came back counts too.
	list = mine(t, snippets.Snippet{Name: "x", Command: "echo {{a}}", Variables: map[string]snippets.Variable{"a": {Comment: "one"}}})
	f = open(t, list, "mine/snippet/x", nil)
	set(t, f, variableField("a", partComment), text("two"))
	set(t, f, FieldText, text("echo"))
	set(t, f, FieldText, text("echo {{a}}"))
	if f.val(variableField("a", partComment)).Text != "two" || !f.Changed() {
		t.Error("the changed comment is forgotten")
	}
}

// A comment before a value is no reason to refuse, since a window uses the snippet.
func TestCommentBeforeAValueIsSaidAndSaved(t *testing.T) {
	list, dir := folderOf(t, nil, nil)
	f := open(t, list, "", nil)
	write(t, f, FieldName, "x")
	write(t, f, FieldText, "# don't wait\necho {{a}}")
	contains(t, flowed(plain(t, f, 99, 60)), "it may read the comment before a value as code")
	saves(t, f)
	contains(t, files(t, dir)["mine/snippets/x.yaml"], "# don't wait\n  echo {{a}}")
	write(t, f, FieldText, `echo "Done!" "{{a}}"`)
	contains(t, flowed(plain(t, f, 99, 60)), "it may take a ! or ^ for its history")
}

func TestWhatTheFormatRefusesStaysInTheForm(t *testing.T) {
	for name, tt := range map[string]struct {
		id   tui.FieldID
		v    tui.FormValue
		want string
	}{
		"no name":                  {FieldName, text(" "), "The name is empty."},
		"no text":                  {FieldText, text(" \n"), "There is no text."},
		"quoted placeholder":       {FieldText, text(`echo "$({{a}})"`), "A placeholder stands in quotes"},
		"placeholder in a comment": {FieldText, text("ls # {{a}}"), "A placeholder stands where its value would not stay apart"},
		"invalid pattern":          {FieldFiles, text("[a"), "The pattern is invalid."},
		"control character":        {FieldText, text("a\x1b[31mb"), "Nothing was saved"},
	} {
		t.Run(name, func(t *testing.T) {
			list, dir := folderOf(t, nil, nil)
			f := open(t, list, "", func(s *SaveSpec) { s.Command = "ls {}" })
			set(t, f, FieldName, text("x"))
			set(t, f, tt.id, tt.v)
			refuses(t, f, tt.want)
			if got := files(t, dir); len(got) != 1 || strings.Contains(plain(t, f, 99, 60), "\x1b") {
				t.Errorf("files %q", got)
			}
			if !same(f.val(tt.id), tt.v) {
				t.Errorf("the input is gone: %+v", f.val(tt.id))
			}
		})
	}
	list, _ := folderOf(t, nil, nil)
	f := open(t, list, "", func(s *SaveSpec) { s.Command = "ls" })
	set(t, f, FieldName, text("x"))
	for range 30 {
		if act, _ := f.Update(press("enter")); act != "" {
			t.Fatalf("enter gave %q", act)
		}
	}
}

func TestSaveChoosesTheShell(t *testing.T) {
	list, dir := folderOf(t, nil, nil)
	// A backtick quotes in sh and not in PowerShell.
	f := open(t, list, "", func(s *SaveSpec) { s.Command, s.Shell = "echo `{}`", snippets.ShellPowerShell })
	set(t, f, FieldName, text("ps"))
	saves(t, f)
	contains(t, files(t, dir)["mine/snippets/ps.yaml"], "shell: powershell\n")
	// A text has none.
	f = open(t, list, "mine/snippet/ps", nil)
	set(t, f, FieldKind, tui.FormValue{Choice: snippets.KindText})
	if _, ok := f.form.Values()[FieldShell]; ok {
		t.Error("a text has a shell")
	}
	saves(t, f)
	if got := files(t, dir)["mine/snippets/ps.yaml"]; !strings.Contains(got, "kind: text\n") || strings.Contains(got, "shell") {
		t.Errorf("got\n%s", got)
	}
}

func TestNewSaveFormRefusesWhatCannotWork(t *testing.T) {
	list := mine(t)
	keys := keymap(t, tui.CharsetASCII)
	text := translator(t, i18n.English, keys)
	ok := SaveSpec{Keys: formKeys(), List: list, Confirm: actYes, Cancel: actNo}
	change := func(f func(*SaveSpec)) SaveSpec { s := ok; f(&s); return s }
	for name, tt := range map[string]struct {
		spec SaveSpec
		keys *tui.Keymap
		text tui.Translator
	}{
		"no keys":       {ok, nil, text},
		"no text":       {ok, keys, nil},
		"no catalog":    {ok, keys, mustTranslator(t, i18n.English, keys)},
		"no list":       {change(func(s *SaveSpec) { s.List = nil }), keys, text},
		"unknown shell": {change(func(s *SaveSpec) { s.Shell = "fish" }), keys, text},
		"no confirm":    {change(func(s *SaveSpec) { s.Confirm = "" }), keys, text},
		"no toggle":     {change(func(s *SaveSpec) { s.Keys.Toggle = "" }), keys, text},
	} {
		if _, err := NewSaveForm(tt.spec, tt.keys, tt.text); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := NewSaveForm(ok, keys, text); err != nil {
		t.Error(err)
	}
}

// A mistake in the syntax shows with its place before the save, follows the chosen shell, and never keeps anybody from saving.
func TestSyntaxIsCheckedForTheChosenShell(t *testing.T) {
	list, dir := folderOf(t, nil, nil)
	f := open(t, list, "", nil)
	write(t, f, FieldName, "x")
	form := func() string { return flowed(plain(t, f, 99, 60)) }
	shell := func(id string) { set(t, f, FieldShell, tui.FormValue{Choice: tui.ChoiceID(id)}) }
	quiet := func(why string) {
		t.Helper()
		if out := form(); strings.Contains(out, "Syntax error") || strings.Contains(out, "Not every sh") {
			t.Errorf("%s:\n%s", why, out)
		}
	}

	write(t, f, FieldText, "echo {{a}} {}\nshow ) 'v'")
	contains(t, form(), "Syntax error for General (sh) in line 2, character 6. Correct the command, or save it anyway.")
	shell(snippets.DialectZsh)
	contains(t, form(), "Syntax error for zsh in line 2, character 6.")
	shell(snippets.ShellPowerShell)
	quiet("PowerShell is not checked")
	shell(snippets.ShellSh)
	set(t, f, FieldKind, tui.FormValue{Choice: snippets.KindText})
	quiet("a text has no syntax")
	set(t, f, FieldKind, tui.FormValue{Choice: kindScript})
	quiet("a script is no command")
	set(t, f, FieldKind, tui.FormValue{Choice: snippets.KindCommand})

	write(t, f, FieldText, "[[ {{a}} ]] && echo {}")
	contains(t, form(), "Not every sh reads this command. Choose bash or zsh under Shell.")
	write(t, f, FieldText, "echo ${(U)x}")
	contains(t, form(), "Choose zsh under Shell.")
	shell(snippets.DialectBash)
	contains(t, form(), "Syntax error for bash in line 1, character 6.")
	shell(snippets.DialectZsh)
	quiet("zsh reads it")

	// Beside the other warning, and it is saved all the same.
	write(t, f, FieldText, "# don't\necho {{a}} )")
	contains(t, form(), "Syntax error for zsh in line 2, character 12.", "it may read the comment before a value as code")
	saves(t, f)
	const want = "name: x\ntext: |-\n  # don't\n  echo {{a}} )\ndialect: zsh\n"
	if got := files(t, dir)["mine/snippets/x.yaml"]; got != want {
		t.Errorf("got\n%s", got)
	}

	// An open form of it shows both again, and each way back takes the key away.
	for choice, want := range map[string]string{snippets.ShellSh: "", snippets.DialectBash: "dialect: bash\n", snippets.ShellPowerShell: "shell: powershell\n"} {
		put(t, filepath.Join(dir, "mine/snippets/x.yaml"), "name: x\ntext: ls )\ndialect: zsh\n")
		f = open(t, list, "mine/snippet/x", nil)
		if f.val(FieldShell).Choice != snippets.DialectZsh || f.Changed() {
			t.Errorf("shell %q", f.val(FieldShell).Choice)
		}
		contains(t, form(), "Syntax error for zsh in line 1, character 4.")
		shell(choice)
		saves(t, f)
		if got := files(t, dir)["mine/snippets/x.yaml"]; got != "name: x\ntext: ls )\n"+want {
			t.Errorf("%s: got\n%s", choice, got)
		}
	}
}

// A value of a later version shows as the general one and stays, as long as nobody chooses another.
func TestUnknownDialectStaysInTheFile(t *testing.T) {
	list, dir := folderOf(t, nil, map[string]map[string]string{"team": {"snippets/b.yaml": "name: b\ntext: ls\ndialect: bash\n"}})
	put(t, filepath.Join(dir, "mine/snippets/x.yaml"), "name: x\ntext: ls\ndialect: fish\n")
	f := open(t, list, "mine/snippet/x", nil)
	if f.val(FieldShell).Choice != snippets.ShellSh {
		t.Errorf("shell %q", f.val(FieldShell).Choice)
	}
	set(t, f, FieldName, text("y"))
	saves(t, f)
	if got := files(t, dir)["mine/snippets/x.yaml"]; got != "name: y\ntext: ls\ndialect: fish\n" {
		t.Errorf("got\n%s", got)
	}
	// An own version of what others wrote takes the shell along.
	f = open(t, list, "team/snippet/b", nil)
	set(t, f, FieldName, text("c"))
	saves(t, f)
	e, _ := f.Saved()
	if e.Snippet.Dialect != snippets.DialectBash || e.Shell != snippets.ShellSh || e.Source != "mine" {
		t.Errorf("saved %+v %+v", e, e.Snippet)
	}
}
