package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// kindCommands are sample commands with a kind: the areas open as go, the actions run as do, and two stay
// without a kind.
func kindCommands() []Command {
	cmds := sampleCommands()
	for i := range cmds {
		cmds[i].Aliases = nil
	}
	set := func(i int, name string, kind CommandKind) { cmds[i].Name, cmds[i].Kind = name, kind }
	set(0, "overview", CommandGo)
	set(1, "items", CommandGo)
	set(2, "settings", CommandGo)
	set(3, "settings advanced", CommandGo)
	set(4, "reload", CommandDo)
	set(5, "upgrade", CommandDo)
	set(6, "export config", CommandDo)
	// help and quit keep no kind, and "go overview" stays a name that is not one of a kind.
	cmds = append(cmds, Command{Name: "go home", Description: "cmd.help", Action: "home", Available: Always})
	return cmds
}

func matchNames(t *testing.T, cmds []Command, query string) string {
	t.Helper()
	c, _ := sampleCommandLine(t, i18n.English, cmds)
	typeInto(c, query)
	return strings.Join(names(c.Matches()), "|")
}

func TestTheBareNameMatchesWithTheUsualRanking(t *testing.T) {
	for query, want := range map[string]string{
		"settings": "settings|settings advanced",
		"set":      "settings|settings advanced",
		"advanced": "settings advanced",
		"up":       "upgrade",
	} {
		if got := matchNames(t, kindCommands(), query); got != want {
			t.Errorf("%q matches %q, want %q", query, got, want)
		}
	}
}

func TestAKindWordFiltersTheLineToThatKind(t *testing.T) {
	cmds := kindCommands()
	for query, want := range map[string]string{
		"go settings":    "settings|settings advanced",
		"  GO  set":      "settings|settings advanced",
		"do up":          "upgrade",
		"do e":           "export config|reload|upgrade",
		"go reload":      "",
		"do overview":    "",
		"go ":            "overview|items|settings|go home",
		"do ":            "reload|upgrade|export config",
		"go":             "go home",
		"gone":           "",
		"do   ":          "reload|upgrade|export config",
		"go go":          "",
		"go home":        "go home",
		"go settingsx":   "",
		"do export conf": "export config",
	} {
		if got := matchNames(t, cmds, query); got != want {
			t.Errorf("%q matches %q, want %q", query, got, want)
		}
	}
}

func TestACommandWithoutKindMatchesTheWholeInput(t *testing.T) {
	// The names of the sample are the old ones, "go overview" and the like, with no kind.
	if got := matchNames(t, sampleCommands(), "go ov"); got != "go overview" {
		t.Errorf("go ov matches %q", got)
	}
	if got := matchNames(t, sampleCommands(), "go "); got != "go overview|go items|go settings|go settings advanced" {
		t.Errorf("go matches %q", got)
	}
	// Kinds and commands without kind mix in one list, each by its own rule.
	if got := matchNames(t, kindCommands(), "go ho"); got != "go home" {
		t.Errorf("go ho matches %q", got)
	}
}

func TestAHiddenCommandOfAKindStaysOutOfTheEmptyRest(t *testing.T) {
	cmds := kindCommands()
	cmds[3].Hidden = true
	if got := matchNames(t, cmds, "go "); got != "overview|items|settings|go home" {
		t.Errorf("go matches %q", got)
	}
	if got := matchNames(t, cmds, "go adv"); got != "settings advanced" {
		t.Errorf("a typed text still finds it: %q", got)
	}
}

func TestNewCommandLineRejectsAKindWithAnAmbiguousName(t *testing.T) {
	keys := sampleKeymap(t, CharsetUnicode)
	text := newTranslator(t, i18n.English, commandCatalogs(), keys)
	for _, tc := range []struct {
		name    string
		change  func(*Command)
		wantErr string
	}{
		{"name go", func(c *Command) { c.Name = "go home" }, "begins with the word go"},
		{"name do", func(c *Command) { c.Name = "do" }, "begins with the word do"},
		{"alias go", func(c *Command) { c.Aliases = []string{"go back"} }, "begins with the word go"},
		{"unknown kind", func(c *Command) { c.Kind = "run" }, "neither go nor do"},
	} {
		c := Command{Name: "help", Kind: CommandGo, Description: "cmd.help", Action: "help", Available: Always}
		tc.change(&c)
		_, err := NewCommandLine(CommandLineSpec{Commands: []Command{c}, Keys: sampleCommandKeys}, keys, text)
		if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("%s: error %v, want %q", tc.name, err, tc.wantErr)
		}
	}
	// A command without kind may keep such a name, as the tools did before the kinds.
	c := Command{Name: "go home", Description: "cmd.help", Action: "help", Available: Always}
	if _, err := NewCommandLine(CommandLineSpec{Commands: []Command{c}, Keys: sampleCommandKeys}, keys, text); err != nil {
		t.Errorf("a name without kind: %v", err)
	}
}

func TestTheKindColumnShowsWithOneKindAndLeavesGapsForTheRest(t *testing.T) {
	for _, look := range []string{"mono", "asciidark"} {
		st := looks(t)[look]
		none, _ := sampleCommandLine(t, i18n.English, sampleCommands())
		base, _ := viewIn(none, st, 80, 16, Context{})
		if strings.Contains(strings.Join(plainRows(base), "\n"), " do ") {
			t.Fatalf("a kind column without a kind:\n%s", base)
		}
		cmds := sampleCommands()
		cmds[4].Name, cmds[4].Kind, cmds[4].Aliases = "reload", CommandDo, nil
		c, _ := sampleCommandLine(t, i18n.English, cmds)
		view, _ := viewIn(c, st, 80, 16, Context{})
		rows := strings.Join(plainRows(view), "\n")
		if !strings.Contains(rows, "do reload") {
			t.Errorf("no prefix in front of reload:\n%s", view)
		}
		if got, want := nameColumn(view, "go overview"), nameColumn(base, "go overview")+3; got != want {
			t.Errorf("go overview starts at %d, want %d (the empty column):\n%s", got, want, view)
		}
		if got := nameColumn(view, "reload"); got != nameColumn(view, "quit") {
			t.Errorf("names are not flush: reload %d, quit %d", got, nameColumn(view, "quit"))
		}
		// The column keeps its width when the filter leaves no command with a kind.
		typeInto(c, "quit")
		if got, _ := viewIn(c, st, 80, 16, Context{}); nameColumn(got, "quit") != nameColumn(view, "quit") {
			t.Errorf("the column moved with the filter:\n%s", got)
		}
	}
}
