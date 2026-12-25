package snippetpick

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/tui"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	golden := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("view differs from %s:\ngot:\n%s\nwant:\n%s", golden, got, want)
	}
}

// The actions of the example key table beside the standard ones.
const (
	actUp       tui.ActionID = "up"
	actDown     tui.ActionID = "down"
	actPageUp   tui.ActionID = "page.up"
	actPageDown tui.ActionID = "page.down"
	actFirst    tui.ActionID = "first"
	actLast     tui.ActionID = "last"
	actLeft     tui.ActionID = "left"
	actRight    tui.ActionID = "right"
	actEnter    tui.ActionID = "enter"
	actYes      tui.ActionID = "answer.yes"
	actNo       tui.ActionID = "answer.no"
	actToggle   tui.ActionID = "toggle"
)

func exampleActions() []tui.Action {
	act := func(id tui.ActionID, level tui.KeyLevel, help tui.TextID, key string) tui.Action {
		return tui.Action{ID: id, Level: level, DefaultKeys: []string{key}, Help: help}
	}
	return append(tui.StandardActions(),
		act(actUp, tui.LevelMove, tui.TextKeyUp, "up"),
		act(actDown, tui.LevelMove, tui.TextKeyDown, "down"),
		act(actPageUp, tui.LevelMove, tui.TextKeyPageUp, "pgup"),
		act(actPageDown, tui.LevelMove, tui.TextKeyPageDown, "pgdown"),
		act(actFirst, tui.LevelMove, tui.TextKeyFirst, "home"),
		act(actLast, tui.LevelMove, tui.TextKeyLast, "end"),
		act(actLeft, tui.LevelMove, tui.TextKeyLeft, "left"),
		act(actRight, tui.LevelMove, tui.TextKeyRight, "right"),
		act(actEnter, tui.LevelMove, tui.TextKeyEnter, "enter"),
		act(actToggle, tui.LevelMove, tui.TextKeyToggle, "space"),
		act(actYes, tui.LevelConfirm, tui.TextKeyYes, "y"),
		act(actNo, tui.LevelConfirm, tui.TextKeyNo, "n"),
	)
}

func exampleKeys() Keys {
	return Keys{
		List: tui.ListKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst,
			Last: actLast, Left: actLeft, Right: actRight, Enter: actEnter, Back: tui.ActionBack, Toggle: ""},
		Confirm: actYes, Cancel: actNo,
	}
}

func formKeys() tui.FormKeys {
	return tui.FormKeys{Up: actUp, Down: actDown, Next: "next", Prev: "prev", PageUp: actPageUp, PageDown: actPageDown,
		Left: actLeft, Right: actRight, First: actFirst, Last: actLast, Enter: actEnter, Toggle: actToggle,
		Save: tui.ActionSave, Back: tui.ActionBack}
}

func keymap(t *testing.T, charset tui.CharsetMode) *tui.Keymap {
	t.Helper()
	actions := append(exampleActions(),
		tui.Action{ID: "next", Level: tui.LevelMove, DefaultKeys: []string{"tab"}, Help: tui.TextKeyNext},
		tui.Action{ID: "prev", Level: tui.LevelMove, DefaultKeys: []string{"shift+tab"}, Help: tui.TextKeyPrevious})
	k, err := tui.NewKeymap(actions, charset)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func translator(t *testing.T, lang i18n.Lang, keys *tui.Keymap) tui.Translator {
	t.Helper()
	text, err := tui.NewTranslator(lang, Catalog(), keys)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// looks are the styles the tests draw with: without colour in ASCII, and a dark theme in Unicode.
func looks(t *testing.T) map[string]tui.Styles {
	t.Helper()
	set, err := tui.NewThemeSet([]tui.Theme{tui.DarkTheme("example dark")})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]tui.Styles{}
	for name, l := range map[string]struct {
		profile tui.ColorProfile
		charset tui.CharsetMode
	}{"plain": {tui.ProfileNone, tui.CharsetASCII}, "dark": {tui.ProfileTrueColor, tui.CharsetUnicode}} {
		st, known := set.Resolve("example dark", l.profile, l.charset, nil)
		if !known {
			t.Fatal("the example theme is unknown")
		}
		out[name] = st
	}
	return out
}

// press is the key press a terminal reports for a key name of the example table.
func press(name string) tea.KeyPressMsg {
	named := map[string]rune{"esc": tea.KeyEscape, "enter": tea.KeyEnter, "up": tea.KeyUp, "down": tea.KeyDown, "tab": tea.KeyTab}
	if name == "ctrl+s" {
		return tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
	}
	if code, ok := named[name]; ok {
		return tea.KeyPressMsg{Code: code}
	}
	return tea.KeyPressMsg{Code: []rune(name)[0], Text: name}
}

// typeText presses every character of s on a picker.
func typeText(p *Picker, s string) {
	for _, r := range s {
		p.Update(press(string(r)))
	}
}

// sample is a collection of invented snippets.
func sample() []snippets.Snippet {
	return []snippets.Snippet{
		{Name: "tail", Command: "tail -n 50 {}", Tags: []string{"logs", "files"}, Files: "*.log"},
		{Name: "greet", Command: "echo hello {{who}} and {{who}}, see {{where}}", Tags: []string{"demo"}},
		{Name: "remove", Command: "rm -- {}", Tags: []string{"cleanup"}, Confirm: true, Files: "*.tmp"},
		{Name: "copy", Command: "cp {} {{target}}", Tags: []string{"files"}},
	}
}

var sampleEntries = []string{"a.log", "b.txt", "dir/c.tmp"}

func newPicker(t *testing.T, spec Spec, lang i18n.Lang) *Picker {
	t.Helper()
	keys := keymap(t, tui.CharsetASCII)
	if spec.Keys == (Keys{}) {
		spec.Keys = exampleKeys()
	}
	p, err := New(spec, keys, translator(t, lang, keys))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func sampleSpec() Spec {
	return Spec{Snippets: sample(), Entries: sampleEntries, Save: tui.ActionSave}
}

// shown are the names of the snippets in the list.
func shown(p *Picker) []string {
	var out []string
	for _, id := range p.list.Shown() {
		out = append(out, string(id))
	}
	return out
}

func plain(t *testing.T, v interface {
	View(tui.Styles, int, int) (string, []tui.Target)
}, width, height int) string {
	t.Helper()
	out, _ := v.View(looks(t)["plain"], width, height)
	return out
}

func contains(t *testing.T, out string, words ...string) {
	t.Helper()
	for _, w := range words {
		if !strings.Contains(out, w) {
			t.Errorf("%q missing in\n%s", w, out)
		}
	}
}

// clickAt is a press of the left button at x, y.
func clickAt(x, y int) tea.MouseClickMsg { return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft} }

func writeFile(path, content string) error { return os.WriteFile(path, []byte(content), 0o600) }

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
