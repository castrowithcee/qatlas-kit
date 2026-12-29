package snippetpick

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/tui"
)

func TestFilterReadsNameCommandAndTags(t *testing.T) {
	for _, tt := range []struct {
		typed string
		want  []string
	}{
		{"", []string{"copy", "greet", "remove", "tail"}},
		{"greet", []string{"greet"}},
		{"TAIL -N", []string{"tail"}},
		{"cleanup", []string{"remove"}},
		{"files", []string{"copy", "tail"}},
		{"nothing like it", nil},
	} {
		p := newPicker(t, sampleSpec(t), i18n.English)
		typeText(p, tt.typed)
		if got := shown(p); !slices.Equal(got, tt.want) {
			t.Errorf("filter %q shows %v, want %v", tt.typed, got, tt.want)
		}
	}
}

func TestFilterStartsWithTheGivenWords(t *testing.T) {
	spec := sampleSpec(t)
	spec.Filter = "copy"
	p := newPicker(t, spec, i18n.English)
	if got := shown(p); !slices.Equal(got, []string{"copy"}) {
		t.Errorf("shown %v", got)
	}
}

// A pattern offers a snippet only where an entry matches, and {} stands for the matching entries.
func TestPatternSelectsEntries(t *testing.T) {
	for _, tt := range []struct {
		name    string
		entries []string
		want    []string
	}{
		{"all", sampleEntries, []string{"copy", "greet", "remove", "tail"}},
		{"base name of a path", []string{`C:\x\a.log`, "b.txt"}, []string{"copy", "greet", "tail"}},
		{"no match", []string{"b.txt"}, []string{"copy", "greet"}},
		{"no entries", nil, []string{"copy", "greet"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			spec := sampleSpec(t)
			spec.Entries = tt.entries
			if got := shown(newPicker(t, spec, i18n.English)); !slices.Equal(got, tt.want) {
				t.Errorf("shown %v, want %v", got, tt.want)
			}
		})
	}
	p := newPicker(t, sampleSpec(t), i18n.English)
	if got := p.offers["mine/snippet/tail"].list; !slices.Equal(got, []string{"a.log"}) {
		t.Errorf("{} of tail stands for %v", got)
	}
	if got := p.offers["mine/snippet/copy"].list; !slices.Equal(got, sampleEntries) {
		t.Errorf("{} of copy stands for %v", got)
	}
}

func TestSnippetsThatCannotBeUsedAreCountedNotOffered(t *testing.T) {
	spec := Spec{Entries: sampleEntries, List: mine(t, append(sample(),
		snippets.Snippet{Name: "badpattern", Command: "ls {}", Files: "[a"},
		snippets.Snippet{Name: "quoted", Command: `echo "$({{x}})"`})...)}
	p := newPicker(t, spec, i18n.English)
	if got := shown(p); len(got) != 4 || slices.Contains(got, "badpattern") || slices.Contains(got, "quoted") {
		t.Errorf("shown %v", got)
	}
	contains(t, plain(t, p, 100, 12), "2 not offered")
}

func choose(t *testing.T, p *Picker, name string) {
	t.Helper()
	typeText(p, name)
	if _, handled := p.Update(press("enter")); !handled {
		t.Fatalf("enter on %q is not handled", name)
	}
}

// Each name has one field, and the result holds the values as arguments, never in the script.
func TestAsksOncePerNameAndKeepsValuesApart(t *testing.T) {
	p := newPicker(t, sampleSpec(t), i18n.English)
	choose(t, p, "greet")
	if p.stage != stageValues {
		t.Fatal("no page for the values")
	}
	contains(t, plain(t, p, 80, 20), "who", "where", "$ echo hello '{{who}}' and '{{who}}', see '{{where}}'")
	typeText(p, "Ada")
	if act, _ := p.Update(press("enter")); act != "" {
		t.Fatalf("done after the first of two values: %q", act)
	}
	contains(t, plain(t, p, 80, 20), "$ echo hello 'Ada' and 'Ada', see '{{where}}'")
	typeText(p, `a'; rm -rf /`)
	act, _ := p.Update(press("enter"))
	if act != actEnter || !p.Done() {
		t.Fatalf("answer %q, done %v", act, p.Done())
	}
	r, ok := p.Result()
	if !ok {
		t.Fatal("no result")
	}
	if want := []string{"Ada", `a'; rm -rf /`}; !slices.Equal(r.Args, want) {
		t.Errorf("args %q, want %q", r.Args, want)
	}
	if strings.Contains(r.Script, "rm") || strings.Contains(r.Script, "Ada") {
		t.Errorf("a value is in the script: %s", r.Script)
	}
	if want := `echo hello 'Ada' and 'Ada', see 'a'\''; rm -rf /'`; r.Line != want || r.ListAt != -1 {
		t.Errorf("line %q at %d, want %q", r.Line, r.ListAt, want)
	}
}

// An earlier value can be changed at any time, and back keeps the search and what was typed.
func TestAnEarlierValueChangesBeforeTheEntryIsTaken(t *testing.T) {
	p := newPicker(t, sampleSpec(t), i18n.English)
	choose(t, p, "greet")
	typeText(p, "Ada")
	p.Update(press("enter"))
	typeText(p, "Lyon")
	keysTo(p, "up")
	typeText(p, " L.")
	contains(t, plain(t, p, 80, 20), "'Ada L.' and 'Ada L.', see 'Lyon'")
	if act, handled := p.Update(press("esc")); act != "" || !handled || p.stage != stageList || p.Done() {
		t.Fatalf("back: %q %v stage %d", act, handled, p.stage)
	}
	if got := shown(p); !slices.Equal(got, []string{"greet"}) {
		t.Errorf("the filter was lost: %v", got)
	}
	choose(t, p, "")
	contains(t, plain(t, p, 80, 20), "'Ada L.' and 'Ada L.', see 'Lyon'")
	if act, _ := keysTo(p, "enter", "enter"); act != actEnter {
		t.Fatalf("answer %q", act)
	}
	if r, _ := p.Result(); r.Line != "echo hello 'Ada L.' and 'Ada L.', see 'Lyon'" {
		t.Errorf("line %q", r.Line)
	}
}

func TestListsEntriesInTheResult(t *testing.T) {
	p := newPicker(t, sampleSpec(t), i18n.English)
	choose(t, p, "copy")
	typeText(p, "out dir")
	if act, _ := p.Update(press("enter")); act != actEnter {
		t.Fatalf("answer %q", act)
	}
	r, _ := p.Result()
	if want := []string{"out dir", "a.log", "b.txt", "dir/c.tmp"}; !slices.Equal(r.Args, want) {
		t.Errorf("args %q", r.Args)
	}
	if want := `cp 'a.log' 'b.txt' 'dir/c.tmp' 'out dir'`; r.Line != want || r.ListAt != len("cp ") {
		t.Errorf("line %q at %d", r.Line, r.ListAt)
	}
}

func TestSnippetThatConfirmsAsksBeforeItIsGiven(t *testing.T) {
	p := newPicker(t, sampleSpec(t), i18n.English)
	choose(t, p, "remove")
	if p.stage != stageConfirm || p.Done() {
		t.Fatalf("stage %d", p.stage)
	}
	out := plain(t, p, 80, 20)
	contains(t, out, "Use remove?", "rm -- 'dir/c.tmp'")
	// Enter answers nothing, a click beside does nothing, and no other key gives the result.
	for _, k := range []string{"enter", "x"} {
		if act, _ := p.Update(press(k)); act != "" || p.Done() {
			t.Fatalf("%q answered: %q", k, act)
		}
	}
	p.Click(tui.MouseResult{Zone: tui.ZoneOutside, Handled: true})
	if p.Done() {
		t.Fatal("a click beside answered")
	}
	// No: back to the list, nothing given.
	if act, _ := p.Update(press("n")); act != "" || p.stage != stageList || p.Done() {
		t.Fatalf("no: %q stage %d", act, p.stage)
	}
	choose(t, p, "")
	if p.stage != stageConfirm {
		t.Fatalf("stage %d", p.stage)
	}
	// Escape goes back to the list too, there is no value to go back to.
	p.Update(press("esc"))
	if p.stage != stageList {
		t.Fatalf("stage %d", p.stage)
	}
	choose(t, p, "")
	if act, _ := p.Update(press("y")); act != actEnter || !p.Done() {
		t.Fatalf("yes: %q", act)
	}
	if r, _ := p.Result(); r.Line != `rm -- 'dir/c.tmp'` || r.Script != `rm -- "$@"` || !slices.Equal(r.Args, []string{"dir/c.tmp"}) {
		t.Errorf("result %+v", r)
	}
}

func TestConfirmAfterValuesGoesBackToThem(t *testing.T) {
	spec := Spec{List: mine(t, snippets.Snippet{Name: "send", Command: "mail {{to}}", Confirm: true})}
	p := newPicker(t, spec, i18n.English)
	choose(t, p, "")
	typeText(p, "ada@example.org")
	p.Update(press("enter"))
	if p.stage != stageConfirm {
		t.Fatalf("stage %d", p.stage)
	}
	contains(t, plain(t, p, 80, 20), "mail 'ada@example.org'")
	p.Update(press("esc"))
	if p.stage != stageValues || p.values["to"] != "ada@example.org" {
		t.Fatalf("stage %d values %q", p.stage, p.values)
	}
	typeText(p, ".uk")
	p.Update(press("enter"))
	contains(t, plain(t, p, 80, 20), "mail 'ada@example.org.uk'")
}

func TestEscapeCancelsOnlyWithoutAFilter(t *testing.T) {
	p := newPicker(t, sampleSpec(t), i18n.English)
	typeText(p, "tai")
	if act, handled := p.Update(press("esc")); act != "" || !handled {
		t.Fatalf("esc with a filter: %q %v", act, handled)
	}
	if len(shown(p)) != 4 {
		t.Errorf("the filter stayed: %v", shown(p))
	}
	if act, handled := p.Update(press("esc")); act != tui.ActionBack || !handled || p.Done() {
		t.Fatalf("esc without a filter: %q %v", act, handled)
	}
	if _, ok := p.Result(); ok {
		t.Error("a result after cancel")
	}
}

func TestEnterOnNothingChoosesNothing(t *testing.T) {
	p := newPicker(t, Spec{}, i18n.English)
	if act, _ := p.Update(press("enter")); act != "" || p.Done() || p.stage != stageList {
		t.Fatalf("answer %q", act)
	}
}

func TestMouseChoosesAndAnswers(t *testing.T) {
	p := newPicker(t, sampleSpec(t), i18n.English)
	click := func() {
		_, targets := p.View(looks(t)["plain"], 80, 12)
		var row tui.Target
		for _, tg := range targets {
			if tg.Item == "mine/snippet/greet" {
				row = tg
			}
		}
		if row.Item == "" {
			t.Fatalf("no row of greet in %v", targets)
		}
		clicks := &tui.Clicks{Now: func() time.Time { return time.Time{} }}
		for i := 0; i < 2 && p.stage == stageList; i++ { // the first click marks, the double click takes
			p.Click(tui.NewMouseMap(targets, true, clicks).Handle(clickAt(row.Rect.X, row.Rect.Y)))
		}
	}
	click()
	if p.stage != stageValues {
		t.Fatalf("stage %d after a click", p.stage)
	}
	screen := strings.Repeat(strings.Repeat(" ", 80)+"\n", 23) + strings.Repeat(" ", 80)
	_, targets, ok := p.Overlay(looks(t)["plain"], screen, 80, 24, tui.Rect{Width: 80, Height: 24})
	if !ok {
		t.Fatal("the values do not fit")
	}
	var use tui.Target
	for _, tg := range targets {
		if tg.Action == actYes {
			use = tg
		}
	}
	if use.Action == "" {
		t.Fatalf("no button that takes the values in %v", targets)
	}
	if act, _ := p.Click(tui.NewMouseMap(targets, true, nil).Handle(clickAt(use.Rect.X, use.Rect.Y))); act != actEnter {
		t.Errorf("the button gave %q", act)
	}
	// An empty value stays one, as before.
	if r, _ := p.Result(); r.Line != "echo hello '' and '', see ''" {
		t.Errorf("line %q", r.Line)
	}
}

func TestPasteGoesToTheFilterAndToTheValue(t *testing.T) {
	p := newPicker(t, sampleSpec(t), i18n.English)
	if !p.Paste("greet") || !slices.Equal(shown(p), []string{"greet"}) {
		t.Fatalf("shown %v", shown(p))
	}
	p.Update(press("enter"))
	if !p.Paste("Ada") || p.values["who"] != "Ada" || p.Input() != tui.InputText {
		t.Errorf("values %q", p.values)
	}
}

func TestEmptyCollectionNamesTheNextStep(t *testing.T) {
	for _, tt := range []struct {
		name string
		spec Spec
		lang i18n.Lang
		want string
	}{
		{"missing, with key", Spec{Keys: editKeys()}, i18n.English, "No snippets yet. Press F6 to write the first one."},
		{"missing, with key in German", Spec{Keys: editKeys()}, i18n.German, "Noch keine Snippets. F6 legt das erste an."},
		{"empty, no key", Spec{}, i18n.English, "No snippets yet. Save a command as a snippet"},
		{"none fits", Spec{List: mine(t, sample()[0]), Entries: []string{"b.txt"}}, i18n.English, "No snippet fits the selected entries."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			contains(t, plain(t, newPicker(t, tt.spec, tt.lang), 100, 8), tt.want)
		})
	}
}

// The reason of a collection that cannot be used is shown, from the real errors of the snippets package.
func TestUnreadableAndNewerCollectionsShowTheirReason(t *testing.T) {
	for _, tt := range []struct {
		name, content string
		want, wantDE  []string
	}{
		{"damaged", "version: 1\nsources: [\n", []string{"The snippets cannot be read:", "sources.yaml"}, []string{"Die Snippets lassen sich nicht lesen:"}},
		{"newer", "version: 99\nsources: []\n", []string{"written by a newer version", "version 99", "Update the program"}, []string{"stammen von einer neueren Version"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			list, dir := folderOf(t, sample(), nil)
			put(t, filepath.Join(dir, "sources.yaml"), tt.content)
			spec := Spec{List: list, Keys: editKeys()}
			// Wide enough that a long temporary path, as on macOS, is not wrapped.
			contains(t, plain(t, newPicker(t, spec, i18n.English), 400, 8), tt.want...)
			contains(t, plain(t, newPicker(t, spec, i18n.German), 400, 8), tt.wantDE...)
			p := newPicker(t, spec, i18n.English)
			if act, _ := p.Update(press("enter")); act != "" || len(shown(p)) != 0 {
				t.Errorf("a broken collection offers rows: %v", shown(p))
			}
		})
	}
	p := newPicker(t, Spec{}, i18n.English)
	breakWith(p, errors.New("disk gone"))
	contains(t, plain(t, p, 80, 6), "could not be loaded: disk gone")
}

// A narrow or low terminal keeps every line within the room, with and without colour, and keeps the marked row.
func TestSmallTerminalsKeepTheRows(t *testing.T) {
	for _, look := range []string{"plain", "dark"} {
		for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
			for _, size := range [][2]int{{20, 3}, {24, 6}, {30, 4}, {40, 2}, {16, 1}, {60, 12}} {
				p := newPicker(t, sampleSpec(t), lang)
				out, _ := p.View(looks(t)[look], size[0], size[1])
				lines := strings.Split(out, "\n")
				if len(lines) > size[1] {
					t.Errorf("%s %s %v: %d lines", look, lang, size, len(lines))
				}
				for _, l := range lines {
					if w := lipgloss.Width(l); w > size[0] {
						t.Errorf("%s %s %v: line of %d cells: %q", look, lang, size, w, l)
					}
				}
				if !strings.Contains(out, "copy") {
					t.Errorf("%s %s %v: the marked snippet is not shown:\n%s", look, lang, size, out)
				}
			}
		}
	}
}

func TestNewRefusesWhatCannotWork(t *testing.T) {
	keys := keymap(t, tui.CharsetASCII)
	text := translator(t, i18n.English, keys)
	for name, tt := range map[string]struct {
		spec Spec
		keys *tui.Keymap
		text tui.Translator
		want string
	}{
		"no keys":           {sampleSpec(t), nil, text, "key table"},
		"no text":           {sampleSpec(t), keys, nil, "translator"},
		"unknown confirm":   {Spec{List: mine(t), Keys: Keys{List: exampleKeys().List, Confirm: "nope", Cancel: actNo}}, keys, text, `confirm key "nope"`},
		"cancel is a list":  {Spec{List: mine(t), Keys: Keys{List: exampleKeys().List, Confirm: actYes, Cancel: actUp}}, keys, text, "another key"},
		"half a form":       {Spec{List: mine(t), Keys: func() Keys { k := editKeys(); k.Toggle = ""; return k }()}, keys, text, "all of the new"},
		"unknown save":      {Spec{List: mine(t), Keys: func() Keys { k := editKeys(); k.Save = "nope"; return k }()}, keys, text, `save "nope"`},
		"new is a letter":   {Spec{List: mine(t), Keys: func() Keys { k := editKeys(); k.New = tui.ActionNew; return k }()}, keys, text, "types no character"},
		"edit is new":       {Spec{List: mine(t), Keys: func() Keys { k := editKeys(); k.Edit = k.New; return k }()}, keys, text, "key of its own"},
		"no list":           {Spec{Keys: exampleKeys()}, keys, text, "list of the sources"},
		"unknown system":    {func() Spec { s := sampleSpec(t); s.System = "plan9"; return s }(), keys, text, "unknown system"},
		"next is a list":    {Spec{List: mine(t), Keys: Keys{List: exampleKeys().List, Next: actDown, Prev: "prev", Confirm: actYes, Cancel: actNo}}, keys, text, "another key"},
		"list key missing":  {Spec{List: mine(t), Keys: Keys{Confirm: actYes, Cancel: actNo, Next: "next", Prev: "prev"}}, keys, text, "list key"},
		"lacks the catalog": {Spec{List: mine(t), Keys: exampleKeys()}, keys, mustTranslator(t, i18n.English, keys), "lacks the text"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := New(tt.spec, tt.keys, tt.text)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %v, want %q", err, tt.want)
			}
		})
	}
}

func mustTranslator(t *testing.T, lang i18n.Lang, keys *tui.Keymap) tui.Translator {
	t.Helper()
	text, err := tui.NewTranslator(lang, nil, keys)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestCatalogHoldsEveryTextInBothLanguages(t *testing.T) {
	c := Catalog()
	for id := range c[i18n.English] {
		if c[i18n.German][id] == "" {
			t.Errorf("no German text for %q", id)
		}
	}
	for id := range c[i18n.German] {
		if c[i18n.English][id] == "" {
			t.Errorf("no English text for %q", id)
		}
	}
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		for id, text := range c[lang] {
			if strings.Count(text, "%") != strings.Count(c[i18n.English][id], "%") {
				t.Errorf("%s %q: format verbs differ from English", lang, id)
			}
		}
	}
}

func TestFieldLookReachesEveryInput(t *testing.T) {
	spec := sampleSpec(t)
	framed := plain(t, newPicker(t, spec, i18n.English), 80, 20)
	spec.FieldLook = tui.FieldsFlat
	if flat := plain(t, newPicker(t, spec, i18n.English), 80, 20); flat == framed || !strings.Contains(flat, "====") {
		t.Errorf("the filter is not flat:\n%s", flat)
	}
	p := newPicker(t, spec, i18n.English)
	if p.Update(press("f6")); !strings.Contains(plain(t, p, 80, 40), "====") || strings.Contains(plain(t, p, 80, 40), "+--") {
		t.Errorf("the form is not flat:\n%s", plain(t, p, 80, 40))
	}
	spec.FieldLook = tui.FieldsFlat + 1
	keys := keymap(t, tui.CharsetASCII)
	spec.Keys = exampleKeys()
	if _, err := New(spec, keys, translator(t, i18n.English, keys)); err == nil {
		t.Error("the picker takes an unknown look")
	}
}
