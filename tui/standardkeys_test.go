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
		// ctrl+space is not reserved, so a table with an action of its own on it stays valid.
		if key := a.DefaultKeys[0]; reservedKeys[key] != a.ID && a.ID != ActionActionsCtrlSpace {
			t.Errorf("%s: its key %q is not reserved for it", a.ID, key)
		}
	}
}

func TestStandardActionsAreFreshCopies(t *testing.T) {
	a := StandardActions()
	a[0].DefaultKeys[0] = "f19"
	a[1].ID = "changed"
	if b := StandardActions(); b[0].DefaultKeys[0] != "ctrl+s" || b[1].ID != ActionHelp {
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
	if _, err := k.CheckBinding(ActionSave, "ctrl+s", nil); err != nil {
		t.Errorf("save on its own key: %v", err)
	}
	if _, err := k.CheckBinding(ActionSave, "f14", nil); err != nil {
		t.Errorf("save on a free key: %v", err)
	}
	if _, err := k.CheckBinding(ActionSave, "?", nil); err == nil {
		t.Error("save takes the key of help")
	}
}

// An application that added ctrl+s as a second way of save still builds its table.
func TestCtrlSBelongsToSaveAndItsSecondWays(t *testing.T) {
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

// k opens the action overview where nothing is typed and F4 where k types a character. k is reserved for every
// tool; the user moves either way to a free key, never to a key that stays refused.
func TestActionOverviewIsOnKAndF4AndBothMayMove(t *testing.T) {
	k, err := NewKeymap(StandardActions(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	if got := k.Keys(ActionActions); !slices.Equal(got, []string{"k"}) {
		t.Errorf("keys action = %q, want k", got)
	}
	if got := k.SecondWays(ActionActions); !slices.Equal(got, []ActionID{ActionActionsF4, ActionActionsCtrlSpace}) || !slices.Equal(k.Keys(ActionActionsF4), []string{"f4"}) {
		t.Errorf("second way %v on %q, want keys.f4 on f4", got, k.Keys(ActionActionsF4))
	}
	for _, tt := range []struct {
		press InputFocus
		key   tea.KeyPressMsg
		want  ActionID
	}{
		{InputNavigation, typed('k'), ActionActions},
		{InputNavigation, tea.KeyPressMsg{Code: tea.KeyF4}, ActionActionsF4},
		{InputText, tea.KeyPressMsg{Code: tea.KeyF4}, ActionActionsF4},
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
	if err := k.Bind(map[ActionID]string{ActionActions: "f14", ActionActionsF4: "f6"}); err != nil {
		t.Fatalf("both ways moved to free keys: %v", err)
	}
	if id, _ := k.Match(tea.KeyPressMsg{Code: tea.KeyF6}, InputText); id != ActionActionsF4 {
		t.Errorf("f6 after the move = %q", id)
	}
	if id, _ := k.Match(typed('k'), InputNavigation); id != "" {
		t.Errorf("k after the move = %q", id)
	}
	for _, refused := range []struct {
		id  ActionID
		key string
	}{
		{ActionActionsF4, "f1"}, {ActionActionsF4, "f5"}, {ActionActionsF4, "f10"}, {ActionActionsF4, "f11"}, {ActionActionsF4, "f12"},
		{ActionActionsF4, "ctrl+s"}, {ActionActionsF4, "ctrl+k"}, {ActionActionsF4, "alt+k"}, {ActionActionsF4, "j"},
		{ActionActionsF4, "f9"}, {ActionActions, "f1"}, {ActionActions, "f12"}, {ActionActions, "ctrl+k"}, {ActionActions, "j"},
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

func TestDesktopKeysActAndDeleteOnlyEditsWhereTextIsTyped(t *testing.T) {
	k, err := NewKeymap(StandardActions(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	ctrlS := tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
	f2, del := tea.KeyPressMsg{Code: tea.KeyF2}, tea.KeyPressMsg{Code: tea.KeyDelete}
	for _, tt := range []struct {
		key   tea.KeyPressMsg
		focus InputFocus
		want  ActionID
	}{
		{ctrlS, InputNavigation, ActionSave}, {ctrlS, InputText, ActionSave},
		{f2, InputNavigation, ActionRename}, {f2, InputText, ActionRename}, {typed('r'), InputNavigation, ActionRename},
		{del, InputNavigation, ActionDelete}, {typed('d'), InputNavigation, ActionDelete},
		{del, InputText, ""}, {typed('d'), InputText, ""}, {typed('r'), InputText, ""},
	} {
		if id, _ := k.Match(tt.key, tt.focus); id != tt.want {
			t.Errorf("%s in focus %d = %q, want %q", tt.key, tt.focus, id, tt.want)
		}
	}
	if got := k.Label(ActionRename) + " " + k.Label(ActionDelete); got != "F2/r delete/d" {
		t.Errorf("labels = %q", got)
	}
}

// A save key stored by a user holds after the defaults moved, also the one that renames now.
func TestAStoredSaveKeyStillResolves(t *testing.T) {
	for _, key := range []string{"f2", "f7", "ctrl+x"} {
		k, err := NewKeymap(StandardActions(), CharsetUnicode)
		if err != nil {
			t.Fatal(err)
		}
		if err := k.Bind(map[ActionID]string{ActionSave: key}); err != nil {
			t.Fatalf("save on %s: %v", key, err)
		}
		if got := k.Keys(ActionSave); !slices.Equal(got, []string{key}) {
			t.Errorf("save = %q, want %s", got, key)
		}
		want := []string{"f2", "r"}
		if key == "f2" {
			want = []string{"r"}
		}
		if got := k.Keys(ActionRename); !slices.Equal(got, want) {
			t.Errorf("save on %s: rename = %q, want %q", key, got, want)
		}
		if _, err := k.CheckBinding(ActionSave, key, nil); err != nil {
			t.Errorf("CheckBinding(save, %s): %v", key, err)
		}
	}
}

// delete in a text field of a form removes the character at the cursor, even where a button deletes.
func TestDeleteInATextFieldOfAFormOnlyEdits(t *testing.T) {
	k, err := NewKeymap(StandardActions(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	spec := sampleFormSpec()
	spec.Keys = sampleFormKeys
	spec.Buttons = []FormButton{{Action: ActionDelete, Label: "f.name"}, {Action: ActionSave, Label: "b.save"}}
	full, err := NewKeymap(append(StandardActions(), slices.DeleteFunc(sampleActions(), func(a Action) bool {
		return slices.ContainsFunc(k.Actions(), func(s Action) bool { return s.ID == a.ID }) || a.Level != LevelMove
	})...), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	f, err := NewForm(spec, full, newTranslator(t, i18n.English, formCatalogs(), full))
	if err != nil {
		t.Fatal(err)
	}
	f.Focus("name")
	f.Update(press("home"))
	if act, _ := f.Update(tea.KeyPressMsg{Code: tea.KeyDelete}); act != "" {
		t.Errorf("delete while typing gave %q", act)
	}
	if got := f.Values()["name"].Text; got != "asil" {
		t.Errorf("name = %q, want asil", got)
	}
	if act, _ := f.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}); act != ActionSave {
		t.Errorf("ctrl+s in the form gave %q", act)
	}
}

// A table without a place for ctrl+space stays valid, and outside the flat look the way on it is not named.
func TestCtrlSpaceYieldsAndStaysUnnamedWhenFramed(t *testing.T) {
	own := Action{ID: "complete", Level: LevelLetter, DefaultKeys: []string{ctrlSpaceKey}, Help: "k.water", SecondWayOf: ActionSearch}
	without := slices.DeleteFunc(StandardActions(), func(a Action) bool { return a.ID == ActionActions || a.ID == ActionActionsF4 })
	for name, table := range map[string][]Action{"held": append(StandardActions(), own), "no first way": without} {
		k, err := NewKeymap(table, CharsetUnicode)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if k.named(ActionActionsCtrlSpace) {
			t.Errorf("%s: the way on ctrl+space stayed", name)
		}
	}
	k, err := NewKeymap(StandardActions(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	nul := tea.KeyPressMsg{Code: '@', Mod: tea.ModCtrl}
	if !k.Is(nul, ActionActionsCtrlSpace, InputText) {
		t.Error("ctrl+@ does not act")
	}
	if k.shows(ActionActionsCtrlSpace) {
		t.Error("named although framed")
	}
	if err := k.Bind(map[ActionID]string{ActionActionsCtrlSpace: "f6"}); err != nil {
		t.Error(err)
	}
	if err := k.Bind(map[ActionID]string{ActionSave: ctrlSpaceKey}); err == nil {
		t.Error("another action took ctrl+space")
	}
}
