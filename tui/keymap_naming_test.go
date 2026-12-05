package tui

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// namingCatalogs name an action of each page in a text, as a tool with one table for the whole program does.
func namingCatalogs() i18n.Catalogs[TextID] {
	return i18n.Catalogs[TextID]{
		i18n.English: {"sample.a.go": "go a", "sample.b.go": "go b", "n.both": "{a.go} or {b.go}", "cmd.go": "go",
			"sample.a.only": "only a", "sample.a.run": "run a", "sample.b.run": "run b", "sample.a.six": "six a",
			"sample.new": "new"},
	}
}

func TestPlaceholdersNameActionsOfEveryPage(t *testing.T) {
	k := pageKeymap(t)
	for _, view := range []*Keymap{k, k.Page("a"), k.Page("b")} {
		text, err := NewTranslator(i18n.English, namingCatalogs(), view)
		if err != nil {
			t.Fatal(err)
		}
		// Both pages hold "g" for their own action, so the key is the one of each action by its ID.
		if got := text.Lookup("n.both"); got != "g or g" {
			t.Errorf("n.both = %q", got)
		}
	}
	if err := k.Bind(map[ActionID]string{"a.run": "f7"}); err != nil {
		t.Fatal(err)
	}
	cat := namingCatalogs()
	cat[i18n.English]["n.run"] = "{a.run} {b.run}"
	text := newTranslator(t, i18n.English, cat, k.Page("b"))
	if got := text.Lookup("n.run"); got != "F7 F14" {
		t.Errorf("n.run = %q", got)
	}
	cat[i18n.English]["n.bad"] = "{nope}"
	if _, err := NewTranslator(i18n.English, cat, k.Page("a")); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("unknown placeholder: %v", err)
	}
}

func TestHelpPagesNameActionsOfEveryPage(t *testing.T) {
	k := pageKeymap(t)
	spec := samplePageSpec()
	spec.Pages.(fstest.MapFS)["start/keys.md"] = &fstest.MapFile{Data: []byte("---\ntitle: Keys\n---\nPress {a.run} or {b.run}.\n")}
	view := k.Page("a")
	h, err := NewHelp(spec, view, newTranslator(t, i18n.English, helpCatalogs(), view))
	if err != nil {
		t.Fatal(err)
	}
	if !h.SetPage("start", "keys") {
		t.Fatal("no keys page")
	}
	if got := pageView(h, looks(t)["noneascii"], 80); !strings.Contains(got, "Press F3 or F14.") {
		t.Errorf("page text %q", got)
	}
	spec.Pages.(fstest.MapFS)["start/keys.md"] = &fstest.MapFile{Data: []byte("---\ntitle: Keys\n---\nPress {nope}.\n")}
	if _, err := NewHelp(spec, view, newTranslator(t, i18n.English, helpCatalogs(), view)); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("unknown placeholder: %v", err)
	}
}

func TestCommandsNameActionsOfEveryPage(t *testing.T) {
	k := pageKeymap(t)
	view := k.Page("a")
	cmds := []Command{
		{Name: "run a", Description: "cmd.go", Action: "a.run", Available: Always},
		{Name: "run b", Description: "cmd.go", Action: "b.run", Available: Always},
		{Name: "go b", Description: "cmd.go", Action: "b.go", Key: 1, Available: Always},
	}
	cat := commandCatalogs()
	cat[i18n.English]["cmd.go"] = "go"
	c, err := NewCommandLine(CommandLineSpec{Commands: cmds, Keys: sampleCommandKeys}, view, newTranslator(t, i18n.English, cat, view))
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"F3", "F14", "g"} {
		if got := c.keyLabel(cmds[i]); got != want {
			t.Errorf("command %d key %q, want %q", i, got, want)
		}
	}
	bad := []Command{{Name: "x", Description: "cmd.go", Action: "nope", Key: 1, Available: Always}}
	if _, err := NewCommandLine(CommandLineSpec{Commands: bad, Keys: sampleCommandKeys}, view, newTranslator(t, i18n.English, cat, view)); err == nil ||
		!strings.Contains(err.Error(), "no key of action") {
		t.Errorf("unknown action: %v", err)
	}
}

func TestKeysStillActOnlyOnTheirPage(t *testing.T) {
	k := pageKeymap(t)
	a, b := k.Page("a"), k.Page("b")
	if got, ok := a.Match(press("g"), InputNavigation); !ok || got != "a.go" {
		t.Errorf("page a g = %q, %v", got, ok)
	}
	if got, ok := b.Match(press("g"), InputNavigation); !ok || got != "b.go" {
		t.Errorf("page b g = %q, %v", got, ok)
	}
	if a.Is(press("g"), "b.go", InputNavigation) || b.Is(press("g"), "a.go", InputNavigation) {
		t.Error("Is matched an action of another page")
	}
	if _, ok := b.Match(press("f3"), InputNavigation); ok {
		t.Error("page b matched the key of a page a action")
	}
}

func TestActionOverviewAcceptsItsOwnKeys(t *testing.T) {
	o := newActionOverview(t, i18n.English, "beds", withLists(
		[]ActionOverviewRow{{Action: "enter", Explain: "k.sort.s"}, {Action: ActionSearch}, {Action: "water"}},
		ActionBack, ActionActions))
	want := []ActionID{"enter", ActionSearch, "water", ActionBack, ActionActions}
	if got := rowActions(o); !slices.Equal(got, want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
	lines := overviewText(t, o)
	if i := lineWith(lines, "Orders the beds by name."); i < 0 || !strings.Contains(lines[i], "enter") {
		t.Errorf("enter row has no sentence: %q", lines)
	}
	// The key still acts inside the overview; choosing its row hands the action over.
	if a, handled := o.Update(keyPress("enter")); !handled || a != "enter" {
		// enter on the first row hands over the selected action, which is "enter" itself.
		t.Errorf("enter = %q, %v", a, handled)
	}
	if a, ok := o.Selected(); !ok || a != "enter" {
		t.Errorf("selected %q", a)
	}
	o.Act("down")
	if a, _ := o.Act(ActionSearch); a != "" || o.Input() != InputText {
		t.Errorf("the search key does not search: %q", a)
	}
}

// A second way of the action overview that only page "p" holds shows, as a key that acts, on that page only.
func TestSecondWayOfAnotherPageIsNotShownAsActing(t *testing.T) {
	st := looks(t)["noneascii"]
	var ways []Action
	for _, a := range overviewWays() {
		if a.SecondWayOf != "" {
			a.Pages = []string{"p"}
		}
		ways = append(ways, a)
	}
	k, err := NewKeymap(append(sampleActions(), ways...), st.Charset())
	if err != nil {
		t.Fatal(err)
	}
	for page, want := range map[string]bool{"q": false, "p": true} {
		view := k.Page(page)
		if _, ok := view.wayUnder(ActionActions, InputText); ok != want {
			t.Errorf("page %s: wayUnder in a text line = %v, want %v", page, ok, want)
		}
		f := styledFrame{NewFrame(view, newTranslator(t, i18n.English, frameCatalogs(), view)), st}
		spec := wrapFooterSpec(120)
		spec.Input = InputText
		out, _ := f.Render(spec)
		rows := plainRows(out)
		if got := strings.Contains(rows[len(rows)-1], "F4 actions"); got != want {
			t.Errorf("page %s: footer %q, F4 actions shown = %v, want %v", page, rows[len(rows)-1], got, want)
		}
		h := newSampleHelp(t, view, i18n.English)
		helpRows, _ := framed(t, h.View, "noneascii", 70, 40)
		if got := strings.Contains(strings.Join(helpRows, "\n"), "All keys: k/F4"); got != want {
			t.Errorf("page %s: help ref shows k/F4 = %v, want %v:\n%s", page, got, want, strings.Join(helpRows, "\n"))
		}
	}
}
