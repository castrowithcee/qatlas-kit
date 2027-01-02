package snippetpick

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// windowed is a picker in a window of a stack, with input by key and by mouse on what is drawn.
type windowed struct {
	t       *testing.T
	p       *Picker
	stack   *tui.WindowStack
	targets []tui.Target
	view    string
	answers []tui.ActionID
}

func inWindow(t *testing.T, spec Spec) *windowed {
	t.Helper()
	keys := keymap(t, tui.CharsetASCII)
	stack, err := tui.NewWindowStack(tui.WindowStackSpec{ForceQuit: tui.ActionForceQuit, Back: tui.ActionBack,
		OnForceQuit: func() tea.Cmd { return nil }}, keys, translator(t, i18n.English, keys))
	if err != nil {
		t.Fatal(err)
	}
	w := &windowed{t: t, p: newPicker(t, spec, i18n.English), stack: stack}
	stack.Open(w.p, func(id tui.ActionID) (tea.Cmd, bool) { w.answers = append(w.answers, id); return nil, true })
	w.draw()
	return w
}

func (w *windowed) draw() {
	keys := w.p.keys
	w.view, w.targets = w.stack.Draw(looks(w.t)["plain"], tui.NewFrame(keys, w.p.text), tui.FrameSpec{Width: 100, Height: 40,
		Product: "example", Workspace: "page", Input: tui.InputNavigation})
}

func (w *windowed) press(names ...string) {
	for _, name := range names {
		w.stack.Update(press(name), tui.NewMouseMap(w.targets, true, nil))
		w.draw()
	}
}

func (w *windowed) typeIn(s string) {
	w.stack.Update(tea.PasteMsg{Content: s}, tui.NewMouseMap(w.targets, true, nil))
	w.draw()
}

// click clicks the last place on the screen where word stands.
func (w *windowed) click(word string) {
	w.t.Helper()
	lines := strings.Split(w.view, "\n")
	for y := len(lines) - 1; y >= 0; y-- {
		if x := strings.LastIndex(lines[y], word); x >= 0 {
			mouse := tui.NewMouseMap(w.targets, true, nil)
			w.stack.Update(clickAt(x+1, y), mouse)
			w.stack.Update(tea.MouseReleaseMsg{X: x + 1, Y: y, Button: tea.MouseLeft}, mouse)
			w.draw()
			return
		}
	}
	w.t.Fatalf("no %q in\n%s", word, w.view)
}

func (w *windowed) marked() string {
	id, _ := w.p.list.Selected()
	return string(id)
}

// The way from the list to the form and back, by key and by mouse, with a variable that is asked for afterwards.
func TestNewAndEditFromTheList(t *testing.T) {
	list, dir := world(t)
	var saved []string
	w := inWindow(t, Spec{List: list, Keys: editKeys(), Entries: sampleEntries, Tool: "viewer", Saved: func(e snippetlist.Entry) { saved = append(saved, e.Key()) }})
	w.typeIn("sweep")
	w.click("[ New ]")
	contains(t, w.view, "New snippet", "[ Cancel ]", "[ Save ]")
	if w.p.Screen() != SaveScreenID {
		t.Error("the help is that of the list")
	}
	w.typeIn("Say it")
	w.press("tab", "tab")
	w.typeIn("echo {{word}}\necho done")
	w.click("empty") // the last field in view belongs to the variable
	w.click("[ Save ]")
	// The search hid it, so the search is gone.
	if w.p.Screen() != ScreenID || w.marked() != "mine/snippet/say-it" || w.p.list.Query() != "" {
		t.Fatalf("marked %q, search %q in\n%s", w.marked(), w.p.list.Query(), w.view)
	}
	contains(t, w.view, "Saved: Say it.", "echo {{word}} +1")

	w.press("f7")
	contains(t, w.view, "Edit snippet", "Asks for word")
	w.press("end")
	w.typeIn(" now")
	w.press("ctrl+s")
	if w.marked() != "mine/snippet/say-it" || !slices.Equal(saved, []string{"mine/snippet/say-it", "mine/snippet/say-it"}) {
		t.Fatalf("marked %q, saved %q", w.marked(), saved)
	}
	contains(t, files(t, dir)["mine/snippets/say-it.yaml"], "name: Say it now")
	w.press("enter")
	w.typeIn("it's")
	w.press("enter")
	if r, ok := w.p.Result(); !ok || r.Line != "echo $'it\\047s'\necho done" || w.stack.Active() {
		t.Errorf("result %+v", r)
	}
}

func TestLeavingTheFormLeadsToTheList(t *testing.T) {
	w := inWindow(t, sampleSpec(t))
	w.press("down", "f7", "esc")
	if w.p.save != nil || w.marked() != "mine/snippet/greet" {
		t.Fatalf("marked %q", w.marked())
	}
	w.press("f7")
	w.typeIn("x")
	w.click(" x =#") // the sign in the head of the window
	contains(t, w.view, "Drop what you typed?")
	w.press("esc")
	if w.p.save == nil || w.p.save.val(FieldName).Text != "greetx" {
		t.Fatal("the input is gone")
	}
	w.press("esc", "y")
	if w.p.save != nil || !w.stack.Active() || len(w.answers) != 0 {
		t.Errorf("answers %v", w.answers)
	}
	// Nothing is marked in an empty list.
	w = inWindow(t, Spec{Keys: editKeys()})
	w.click("[ Edit ]")
	contains(t, w.view, "Mark an entry first")
	w.press("f6")
	if w.p.save == nil {
		t.Error("no form for the first snippet")
	}
}

// An entry with a missing script leads to the form where it can be changed, and says why where not.
func TestMissingScriptLeadsToTheForm(t *testing.T) {
	list, _ := world(t)
	spec := Spec{List: list, Keys: editKeys(), Entries: sampleEntries, Writable: func(name string) bool { return name == "team" }}
	p := newPicker(t, spec, i18n.English)
	choose(t, p, "tidy")
	if p.save == nil || p.save.form.Focused() != missingField("no/such.sh") {
		t.Fatalf("no form: %q", p.failure)
	}
	p.Update(press("enter"))
	p.Update(press("down"))
	p.Update(press("enter"))
	p.Update(press("ctrl+s"))
	if id, _ := p.list.Selected(); p.save != nil || id != "team/snippet/gone" || len(p.offers[id].missing) != 0 {
		t.Fatalf("selected %q, search %q", id, p.list.Query())
	}

	list, _ = world(t)
	for _, s := range []Spec{{List: list, Keys: editKeys()}, {List: list, Writable: spec.Writable}} {
		p = newPicker(t, s, i18n.English)
		choose(t, p, "tidy")
		if p.save != nil || !strings.Contains(p.failure, "does not hold the script no/such.sh") {
			t.Errorf("failure %q", p.failure)
		}
	}
}

// What is saved shows although the filters or its source would hide it, and the person hears where it is not offered.
func TestSavedEntryShows(t *testing.T) {
	list, dir := world(t)
	spec := Spec{List: list, Keys: editKeys(), System: snippets.OSLinux, Writable: func(string) bool { return true }}
	add := func(p *Picker, change map[tui.FieldID]tui.FormValue) {
		t.Helper()
		p.Update(press("f6"))
		set(t, p.save, FieldName, text("fresh"))
		set(t, p.save, FieldText, text("true"))
		for id, v := range change {
			set(t, p.save, id, v)
		}
		p.Update(press("ctrl+s"))
	}
	p := newPicker(t, spec, i18n.English)
	add(p, map[tui.FieldID]tui.FormValue{FieldOS: {Selected: []tui.ChoiceID{snippets.OSWindows}}})
	if id, _ := p.list.Selected(); id != "mine/snippet/fresh" {
		t.Errorf("selected %q", id)
	}
	p = newPicker(t, spec, i18n.English)
	add(p, map[tui.FieldID]tui.FormValue{FieldSource: {Choice: ":web"}})
	if id, _ := p.list.Selected(); id != "web/snippet/fresh" || files(t, dir)["web/snippets/fresh.yaml"] == "" {
		t.Errorf("selected %q", id)
	}
	p = newPicker(t, spec, i18n.English)
	add(p, map[tui.FieldID]tui.FormValue{FieldShell: {Choice: snippets.ShellPowerShell}})
	contains(t, flowed(plain(t, p, 100, 12)), "Saved: fresh. It is not offered here")
	p = newPicker(t, spec, i18n.English)
	add(p, map[tui.FieldID]tui.FormValue{FieldText: text("# it's\necho {{a}}")})
	contains(t, flowed(plain(t, p, 200, 12)), "it may read the comment before a value as code", "Saved: fresh.")
}

// What others wrote reaches the screen of the form without its control characters, in every field.
func TestFormShowsForeignTextEscaped(t *testing.T) {
	const esc = "\x1b"
	list, dir := folderOf(t, []snippets.Snippet{{Name: "own", Command: "true"}}, map[string]map[string]string{"team": {
		snippets.SourceFile: "name: \"Team \\u202e\"\n",
		"snippets/a.yaml": "name: \"a\\u202eb\"\nkind: text\ntext: \"x\\ty {{v}} {{script:\\u202e.sh}}\"\ntags: [\"t\\u202e\"]\nkeys: {viewer: \"\\u202e\"}\n" +
			"variables:\n  v:\n    comment: \"c\\u202e\\nd\"\n    default: \"d\\u202e\"\n    choices: [\"e\\u202e\", \"f\\ng\"]\n",
		"scripts/a.sh": "echo " + esc + "[31m\u202e\r\n",
	}})
	for _, name := range []string{"team/snippet/a", "team/script/a.sh"} {
		p := newPicker(t, Spec{List: list, Keys: editKeys(), Tool: "viewer"}, i18n.English)
		p.edit(p.offers[tui.ItemID(name)])
		if p.save == nil {
			t.Fatal(p.failure)
		}
		for range 14 {
			for _, look := range []string{"plain", "dark"} {
				out, _ := p.View(looks(t)[look], 80, 80)
				if look == "plain" && strings.ContainsAny(out, esc+"\r\t") || strings.Contains(out, "\u202e") || strings.Contains(out, esc+"[31m") {
					t.Fatalf("%s: raw characters in\n%q", name, out)
				}
			}
			p.Update(press("tab"))
		}
		if name == "team/script/a.sh" {
			set(t, p.save, FieldPath, text("mine.sh"))
			p.Update(press("ctrl+s"))
			if got := files(t, dir)["mine/scripts/mine.sh"]; got != "echo "+esc+"[31m\u202e\r\n" {
				t.Errorf("the content changed: %q", got)
			}
		}
	}
	put(t, filepath.Join(dir, "team/scripts/a.sh.yaml"), "name: \"x\\x1b\"\n")
	p := newPicker(t, Spec{List: list, Keys: editKeys()}, i18n.English)
	p.list.SetFilter("fresh")
	if out := plain(t, p, 80, 20); strings.Contains(out, esc) {
		t.Errorf("raw characters in\n%q", out)
	}
}

func TestSmallTerminalsKeepTheFocusedField(t *testing.T) {
	for _, look := range []string{"plain", "dark"} {
		for _, size := range [][2]int{{30, 14}, {40, 10}, {60, 9}, {120, 9}} {
			p := formFor(t, mine(t, snippets.Snippet{Name: "x", Command: "echo {{bed}}"}), "", i18n.German)
			for range 8 {
				out, _ := p.View(looks(t)[look], size[0], size[1])
				lines := strings.Split(out, "\n")
				_, onButton := p.save.form.FocusedButton()
				if len(lines) > size[1] || !onButton && !strings.Contains(out, "===") && !strings.Contains(out, "━━━") {
					t.Fatalf("%s %v: %d lines\n%s", look, size, len(lines), out)
				}
				p.Update(press("tab"))
			}
		}
	}
}

func TestShellHasNoForm(t *testing.T) {
	m := newShell(t, Spec{List: mine(t, sample()...), Keys: editKeys(), Entries: sampleEntries}, i18n.English, 80, 24)
	m.keysOf("f6")
	m.keysOf("f7")
	if m.picker.save != nil || strings.Contains(m.View().Content, "New") {
		t.Errorf("the shell has a form:\n%s", m.View().Content)
	}
}
