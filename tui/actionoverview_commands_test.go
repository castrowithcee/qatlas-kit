package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func overviewCommands() []Command {
	closed := func(Context) (bool, string) { return false, "open a bed first" }
	return []Command{
		{Name: "plants", Kind: CommandGo, Description: "k.report", Area: "plants", Available: Always},
		{Name: "beds old", Kind: CommandGo, Description: "k.report", Area: "beds", Hidden: true, Available: Always},
		{Name: "weigh", Aliases: []string{"scale"}, Kind: CommandDo, Description: "k.sort", Action: "weed", Available: Always},
		{Name: "harvest", Kind: CommandDo, Description: "k.export", Action: "export", Available: closed},
	}
}

func commandOverview(t *testing.T, edit ...func(*ActionOverviewSpec)) *ActionOverview {
	return newActionOverview(t, i18n.English, "plants", append([]func(*ActionOverviewSpec){
		func(s *ActionOverviewSpec) { s.Commands = overviewCommands() }}, edit...)...)
}

func TestActionOverviewFindsCommands(t *testing.T) {
	without := newActionOverview(t, i18n.English, "plants")
	o := commandOverview(t)
	// Without typed text nothing but the rows of the screen and everywhere.
	want := rowActions(without)
	if got := rowActions(o); !slices.Equal(got, want) {
		t.Errorf("rows %v, want %v", got, want)
	}
	for _, text := range []string{"weigh", "scale", "do scale"} {
		o = commandOverview(t)
		typeInOverview(o, text)
		act, _ := o.Update(press("enter"))
		cmd, ok := o.Command()
		if !ok || cmd.Name != "weigh" || act != "enter" || !o.Chosen() {
			t.Errorf("%q: %q %q %v", text, act, cmd.Name, ok)
		}
	}
	o = commandOverview(t)
	typeInOverview(o, "harvest")
	act, handled := o.Update(press("enter"))
	if _, ok := o.Command(); ok || act != "" || !handled {
		t.Errorf("an unavailable command ran: %q", act)
	}
	out, targets, _ := o.Overlay(looks(t)["noneascii"], sampleScreen(80, 40), 80, 40, Rect{Y: 2, Width: 80, Height: 38})
	if !strings.Contains(ansi.Strip(out), "do harvest: open a bed first") {
		t.Errorf("no reason:\n%s", ansi.Strip(out))
	}
	at := slices.IndexFunc(targets, func(tg Target) bool { return strings.HasPrefix(tg.Item, cmdRowRef) })
	if at < 0 {
		t.Fatal("the command takes no click")
	}
	if act, _ := o.Click(MouseResult{Handled: true, Item: targets[at].Item}); act != "" {
		t.Errorf("a click ran it: %q", act)
	}
}

func TestActionOverviewListsAreas(t *testing.T) {
	o := commandOverview(t, func(s *ActionOverviewSpec) { s.Areas = true })
	rows := o.shown()
	if len(rows) < 3 || rows[0].name != "go plants" || rows[1].name != "go beds old" || rows[2].cmd != 0 {
		t.Fatalf("rows %v", rows)
	}
	o.Update(press("enter"))
	if cmd, ok := o.Command(); !ok || cmd.Area != "plants" {
		t.Errorf("enter chose %v %v", cmd.Name, ok)
	}
}

// The overview is named ctrl+space, unless the table has no such way or the user moved it.
func TestActionOverviewIsNamedByCtrlSpace(t *testing.T) {
	keys, err := NewKeymap(StandardActions(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	name := func(k *Keymap, focus InputFocus) string {
		label, _ := k.labelUnder(ActionActions, focus)
		return label
	}
	if name(keys, InputNavigation) != "ctrl+space" || name(keys, InputText) != "ctrl+space" {
		t.Errorf("named %q and %q", name(keys, InputNavigation), name(keys, InputText))
	}
	if err := keys.Bind(map[ActionID]string{ActionActionsCtrlSpace: "f6"}); err != nil {
		t.Fatal(err)
	}
	if got := name(keys, InputNavigation); got != "F6" {
		t.Errorf("moved: %q", got)
	}
	held, err := NewKeymap(append(StandardActions(), Action{ID: "own", Level: LevelCtrl, DefaultKeys: []string{ctrlSpaceKey},
		Help: "k.water", SecondWayOf: ActionSave}), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	if got := name(held, InputNavigation); got != "k" {
		t.Errorf("held by another action: %q", got)
	}
	// The key in a text field is the same, as is that of the F4 way the action bar holds there.
	for _, id := range []ActionID{ActionActions, ActionActionsF4} {
		fresh, _ := NewKeymap(StandardActions(), CharsetUnicode)
		lines := Target{Action: id}.tipLines(looks(t)["noneascii"], TooltipSpec{Keys: fresh, Text: newTranslator(t, i18n.English, actionOverviewCatalogs(), fresh), Input: InputText}, 80, "")
		if !strings.Contains(ansi.Strip(strings.Join(lines, " ")), "ctrl+space") {
			t.Errorf("%s: tooltip %q", id, lines)
		}
	}
	// k, f4 and ctrl+space open the same window.
	fresh, _ := NewKeymap(StandardActions(), CharsetUnicode)
	for _, key := range []tea.KeyPressMsg{{Code: 'k', Text: "k"}, f4Key, {Code: tea.KeySpace, Mod: tea.ModCtrl}} {
		if id, ok := fresh.Match(key, InputNavigation); !ok || fresh.firstWay(id) != ActionActions {
			t.Errorf("%s: %q", key.String(), id)
		}
	}
}
