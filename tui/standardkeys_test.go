package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func TestStandardActionsFormAValidTableWithTextsInBothLanguages(t *testing.T) {
	own := Action{ID: "deploy", Level: LevelLetter, DefaultKeys: []string{"D"}, Help: "app.deploy"}
	k, err := NewKeymap(append(StandardActions(), own), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	catalog := ModuleCatalog()
	for _, a := range StandardActions() {
		if len(k.Keys(a.ID)) == 0 || k.Label(a.ID) == "" {
			t.Errorf("%s has no key or label", a.ID)
		}
		for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
			if catalog[lang][a.Help] == "" {
				t.Errorf("%s: no text %q in %s", a.ID, a.Help, lang)
			}
			if a.Explain == "" || catalog[lang][a.Explain] == "" {
				t.Errorf("%s: no explanation %q in %s", a.ID, a.Explain, lang)
			}
		}
		if key := a.DefaultKeys[0]; reservedKeys[key] != a.ID {
			t.Errorf("%s: its key %q is not reserved for it", a.ID, key)
		}
	}
}

func TestStandardActionsAreFreshCopies(t *testing.T) {
	a := StandardActions()
	a[0].DefaultKeys[0] = "f19"
	a[1].ID = "changed"
	if b := StandardActions(); b[0].DefaultKeys[0] != "f2" || b[1].ID != ActionHelp {
		t.Errorf("a caller changed the standard actions: %v", b[:2])
	}
}

func TestReservedKeyIsRefusedAsTheDefaultOfAnotherAction(t *testing.T) {
	for key, owner := range reservedKeys {
		table := []Action{{ID: "other", Level: LevelLetter, DefaultKeys: []string{key}, Help: "x"}}
		_, err := NewKeymap(table, CharsetUnicode)
		if err == nil || !strings.Contains(err.Error(), `standard action "`+string(owner)+`"`) {
			t.Errorf("%q as the key of another action: %v, want a refusal naming %s", key, err, owner)
		}
	}
}

func TestReservedKeyIsRefusedAsARebindingWhateverTheTable(t *testing.T) {
	zoom := Action{ID: "zoom", Level: LevelCtrl, DefaultKeys: []string{"f3"}, Help: "x", Rebind: RebindReplace}
	k, err := NewKeymap([]Action{zoom}, CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	for key, owner := range reservedKeys {
		_, err := k.CheckBinding("zoom", key, nil)
		var be *BindingError
		if !errors.As(err, &be) {
			t.Errorf("CheckBinding(zoom, %q) = %v, want a *BindingError", key, err)
		} else if key != "ctrl+c" && key != "esc" && !strings.Contains(be.Reason, string(owner)) {
			t.Errorf("CheckBinding(zoom, %q): %q does not name %s", key, be.Reason, owner)
		}
		usable, errs := k.Resolve(map[ActionID]string{"zoom": key})
		if len(usable) != 0 || len(errs) != 1 {
			t.Errorf("Resolve(zoom: %q) = %v, %v, want one refusal", key, usable, errs)
		}
	}
	if err := k.Bind(map[ActionID]string{"zoom": "?"}); err == nil {
		t.Error("Bind takes a reserved key")
	}
}

func TestStandardActionKeepsItsOwnKeyAndMayMoveToAFreeOne(t *testing.T) {
	k, err := NewKeymap(StandardActions(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.CheckBinding(ActionSave, "f2", nil); err != nil {
		t.Errorf("save on its own key: %v", err)
	}
	if _, err := k.CheckBinding(ActionSave, "f14", nil); err != nil {
		t.Errorf("save on a free key: %v", err)
	}
	if _, err := k.CheckBinding(ActionSave, "?", nil); err == nil {
		t.Error("save takes the key of help")
	}
}

func TestCtrlSIsOnlyASecondWayOfSave(t *testing.T) {
	second := Action{ID: "save.alt", Level: LevelCtrl, DefaultKeys: []string{"ctrl+s"}, Help: "x", SecondWayOf: ActionSave}
	if _, err := NewKeymap(append(StandardActions(), second), CharsetUnicode); err != nil {
		t.Errorf("ctrl+s as the second way of save: %v", err)
	}
	second.SecondWayOf = ""
	if _, err := NewKeymap(append(StandardActions(), second), CharsetUnicode); err == nil {
		t.Error("ctrl+s without a first way is accepted")
	}
}

func TestOverlayLevelsMayRepeatReservedKeys(t *testing.T) {
	var overlay []Action
	for _, level := range []KeyLevel{LevelConfirm, LevelHelp} {
		overlay = append(overlay, Action{ID: ActionID("o." + level), Level: level, DefaultKeys: []string{"d", "esc"}, Help: "x"})
	}
	k, err := NewKeymap(append(StandardActions(), overlay...), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	if id, ok := k.Match(typed('d'), InputNavigation, LevelConfirm); !ok || id != "o.confirm" {
		t.Errorf("d under the confirm overlay = %q, %v", id, ok)
	}
	if !slices.Contains(k.Keys(ActionDelete), "d") {
		t.Error("delete lost its key")
	}
}

// k opens the key overview where nothing is typed and F4 where k types a character. k is reserved for every
// tool; the user moves either way to a free key, never to a key that stays refused.
func TestKeyOverviewIsOnKAndF4AndBothMayMove(t *testing.T) {
	k, err := NewKeymap(StandardActions(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	if got := k.Keys(ActionKeys); !slices.Equal(got, []string{"k"}) {
		t.Errorf("keys action = %q, want k", got)
	}
	if got := k.SecondWays(ActionKeys); !slices.Equal(got, []ActionID{ActionKeysF4}) || !slices.Equal(k.Keys(ActionKeysF4), []string{"f4"}) {
		t.Errorf("second way %v on %q, want keys.f4 on f4", got, k.Keys(ActionKeysF4))
	}
	for _, tt := range []struct {
		press InputFocus
		key   tea.KeyPressMsg
		want  ActionID
	}{
		{InputNavigation, typed('k'), ActionKeys},
		{InputNavigation, tea.KeyPressMsg{Code: tea.KeyF4}, ActionKeysF4},
		{InputText, tea.KeyPressMsg{Code: tea.KeyF4}, ActionKeysF4},
		{InputText, typed('k'), ""},
	} {
		if id, _ := k.Match(tt.key, tt.press); id != tt.want {
			t.Errorf("%s in focus %d = %q, want %q", tt.key, tt.press, id, tt.want)
		}
	}
	for _, other := range []Action{
		{ID: "other", Level: LevelLetter, DefaultKeys: []string{"k"}, Help: "x"},
		{ID: "other", Level: LevelGlobal, DefaultKeys: []string{"f4"}, Help: "x"},
	} {
		if _, err := NewKeymap(append(StandardActions(), other), CharsetUnicode); err == nil || !strings.Contains(err.Error(), "reserved for the standard action") {
			t.Errorf("%s for another action: %v, want a refusal", other.DefaultKeys[0], err)
		}
		if _, err := NewKeymap([]Action{other}, CharsetUnicode); err == nil {
			t.Errorf("%s for an action of a table without the standard actions: accepted", other.DefaultKeys[0])
		}
	}
	if err := k.Bind(map[ActionID]string{ActionKeys: "f14", ActionKeysF4: "f6"}); err != nil {
		t.Fatalf("both ways moved to free keys: %v", err)
	}
	if id, _ := k.Match(tea.KeyPressMsg{Code: tea.KeyF6}, InputText); id != ActionKeysF4 {
		t.Errorf("f6 after the move = %q", id)
	}
	if id, _ := k.Match(typed('k'), InputNavigation); id != "" {
		t.Errorf("k after the move = %q", id)
	}
	for _, refused := range []struct {
		id  ActionID
		key string
	}{
		{ActionKeysF4, "f1"}, {ActionKeysF4, "f5"}, {ActionKeysF4, "f10"}, {ActionKeysF4, "f11"}, {ActionKeysF4, "f12"},
		{ActionKeysF4, "ctrl+s"}, {ActionKeysF4, "ctrl+k"}, {ActionKeysF4, "alt+k"}, {ActionKeysF4, "j"},
		{ActionKeysF4, "f9"}, {ActionKeys, "f1"}, {ActionKeys, "f12"}, {ActionKeys, "ctrl+k"}, {ActionKeys, "j"},
	} {
		if _, err := k.CheckBinding(refused.id, refused.key, nil); err == nil {
			t.Errorf("%s on %s: accepted", refused.id, refused.key)
		}
	}
	// The second way of the help stays fixed.
	if _, err := k.CheckBinding(ActionHelpF9, "f6", nil); err == nil {
		t.Error("help.f9 may be moved")
	}
}

func TestExplainAndGroupAreOptionalAndChecked(t *testing.T) {
	base := Action{ID: "x", Level: LevelLetter, DefaultKeys: []string{"x"}, Help: "app.x"}
	if _, err := NewKeymap([]Action{base}, CharsetUnicode); err != nil {
		t.Fatalf("an action without sentence and group: %v", err)
	}
	ok := base
	ok.Explain, ok.Group = "app.x.explain", "app.group"
	if _, err := NewKeymap([]Action{ok}, CharsetUnicode); err != nil {
		t.Errorf("an action with sentence and group: %v", err)
	}
	for name, edit := range map[string]func(*Action){
		"explain is help": func(a *Action) { a.Explain = a.Help },
		"group is help":   func(a *Action) { a.Group = a.Help },
		"group is explain": func(a *Action) {
			a.Explain, a.Group = "app.x.explain", "app.x.explain"
		},
	} {
		a := base
		edit(&a)
		if _, err := NewKeymap([]Action{a}, CharsetUnicode); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
