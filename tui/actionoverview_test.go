package tui

import (
	tea "charm.land/bubbletea/v2"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func actionOverviewCatalogs() i18n.Catalogs[TextID] {
	return i18n.Catalogs[TextID]{
		i18n.English: {
			"k.water": "water", "k.water.s": "Gives the plant its water.", "k.prune": "prune",
			"k.mulch": "mulch", "k.mulch.s": "Covers the bed with a layer of straw.", "k.weed": "weed", "k.weed.s": "Pulls the weeds of the bed.",
			"k.export": "export", "k.export.s": "Writes the garden to a file.", "k.report": "report", "k.report.s": "Shows the season report.",
			"k.sort": "sort", "k.sort.s": "Orders the beds by name.", "k.yes": "yes", "k.no": "no", "k.evil": "bad\x1b[2Jname",
			"k.evil.s": "worse\x1b]0;title\x07text", "k.gdata": "Data", "k.greport": "Reports",
		},
		i18n.German: {
			"k.water": "gießen", "k.water.s": "Gibt der Pflanze ihr Wasser.", "k.prune": "schneiden",
			"k.mulch": "mulchen", "k.mulch.s": "Deckt das Beet mit einer Schicht Stroh ab.", "k.weed": "jäten", "k.weed.s": "Zieht das Unkraut des Beets.",
			"k.export": "exportieren", "k.export.s": "Schreibt den Garten in eine Datei.", "k.report": "Bericht", "k.report.s": "Zeigt den Saisonbericht.",
			"k.sort": "sortieren", "k.sort.s": "Ordnet die Beete nach Namen.", "k.yes": "ja", "k.no": "nein", "k.evil": "böse",
			"k.evil.s": "schlimm", "k.gdata": "Daten", "k.greport": "Berichte",
		},
	}
}

// actionOverviewTable is the standard table with invented actions: two pages, groups of their own, a second way, a
// question and the keys of the overview.
func actionOverviewTable() []Action {
	act := func(id ActionID, level KeyLevel, help, explain TextID, keys ...string) Action {
		return Action{ID: id, Level: level, DefaultKeys: keys, Help: help, Explain: explain}
	}
	water := act("water", LevelLetter, "k.water", "k.water.s", "w")
	water.Pages = onPages("plants")
	prune := act("prune", LevelLetter, "k.prune", "", "P")
	prune.Pages = onPages("plants")
	waterAlt := act("water.alt", LevelCtrl, "k.water", "k.water.s", "ctrl+w")
	waterAlt.SecondWayOf, waterAlt.Pages = "water", onPages("plants")
	mulch := act("mulch", LevelCtrl, "k.mulch", "k.mulch.s", "ctrl+r")
	mulch.Pages = onPages("beds")
	weed := act("weed", LevelLetter, "k.weed", "k.weed.s", "w")
	weed.Pages = onPages("beds")
	sort := act("sort", LevelLetter, "k.sort", "k.sort.s", "o")
	sort.Pages, sort.Group = onPages("beds"), "k.gdata"
	export := act("export", LevelLetter, "k.export", "k.export.s", "E")
	export.Group = "k.gdata"
	report := act("report", LevelLetter, "k.report", "k.report.s", "O")
	report.Group = "k.greport"
	evil := act("evil", LevelLetter, "k.evil", "k.evil.s", "X")
	evil.Pages = onPages("plants")
	table := append(StandardActions(),
		water, prune, waterAlt, mulch, weed, sort, export, report, evil,
		act("yes", LevelConfirm, "k.yes", "", "y"), act("no", LevelConfirm, "k.no", "", "n"),
		act("up", LevelMove, TextKeyUp, "", "up"), act("down", LevelMove, TextKeyDown, "", "down"),
		act("pageup", LevelMove, TextKeyPageUp, "", "pgup"), act("pagedown", LevelMove, TextKeyPageDown, "", "pgdown"),
		act("first", LevelMove, TextKeyFirst, "", "home"), act("last", LevelMove, TextKeyLast, "", "end"),
		act("enter", LevelMove, TextKeyEnter, "", "enter"))
	return table
}

func actionOverviewKeys() ActionOverviewKeys {
	return ActionOverviewKeys{Up: "up", Down: "down", PageUp: "pageup", PageDown: "pagedown", First: "first", Last: "last",
		Enter: "enter", Search: ActionSearch, Back: ActionBack, Overview: ActionActions}
}

func newActionOverview(t *testing.T, lang i18n.Lang, page string, edit ...func(*ActionOverviewSpec)) *ActionOverview {
	t.Helper()
	base, err := NewKeymap(actionOverviewTable(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	keys := base.Page(page)
	spec := ActionOverviewSpec{Keys: actionOverviewKeys()}
	for _, e := range edit {
		e(&spec)
	}
	o, err := NewActionOverview(spec, keys, newTranslator(t, lang, actionOverviewCatalogs(), keys))
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// f4Key is the key press of F4, which press does not name.
var f4Key = tea.KeyPressMsg{Code: tea.KeyF4}

func rowActions(o *ActionOverview) []ActionID {
	var ids []ActionID
	for _, r := range o.shown() {
		ids = append(ids, r.action)
	}
	return ids
}

func TestNewActionOverviewRejectsWhatCannotWork(t *testing.T) {
	base, err := NewKeymap(actionOverviewTable(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	text := newTranslator(t, i18n.English, actionOverviewCatalogs(), base)
	for _, tt := range []struct {
		name string
		edit func(*ActionOverviewKeys)
		want string
	}{
		{"missing key", func(k *ActionOverviewKeys) { k.Enter = "" }, "enter key is missing"},
		{"missing overview", func(k *ActionOverviewKeys) { k.Overview = "" }, "overview key is missing"},
		{"unknown key", func(k *ActionOverviewKeys) { k.First = "top" }, "no action of the key table"},
		{"shared key", func(k *ActionOverviewKeys) { k.Back = "enter" }, "also the enter key"},
		{"page action", func(k *ActionOverviewKeys) { k.Search = "water" }, "no action of the key table"},
	} {
		keys := actionOverviewKeys()
		tt.edit(&keys)
		if _, err := NewActionOverview(ActionOverviewSpec{Keys: keys}, base.Page("beds"), text); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v, want %q", tt.name, err, tt.want)
		}
	}
	if _, err := NewActionOverview(ActionOverviewSpec{Keys: actionOverviewKeys()}, base, nil); err == nil {
		t.Error("an overview without translator was accepted")
	}
}

// Only the actions of the active page and those without a page are listed, with a key in force; the answers of
// a question, the keys of the overview and the action that opens it are not.
func TestActionOverviewListsTheActionsOfThePage(t *testing.T) {
	standard := []ActionID{ActionSave, ActionHelp, ActionCommand, ActionLock, ActionForceQuit, ActionInfo, ActionMenu, ActionQuit,
		ActionCopy, ActionClone, ActionDelete, ActionNew, ActionEdit, ActionRename, ActionFilter, ActionReload, ActionUpdate}
	for _, tt := range []struct {
		page string
		want []ActionID
		not  []ActionID
	}{
		{"plants", []ActionID{"water", "prune", "evil", "export", "report"}, []ActionID{"mulch", "weed", "sort", "water.alt"}},
		{"beds", []ActionID{"mulch", "weed", "sort", "export", "report"}, []ActionID{"water", "prune", "evil"}},
		{"", []ActionID{"export", "report"}, []ActionID{"water", "mulch", "weed", "sort"}},
	} {
		got := rowActions(newActionOverview(t, i18n.English, tt.page))
		for _, id := range append(slices.Clone(tt.want), standard...) {
			if !slices.Contains(got, id) {
				t.Errorf("page %q: %s is missing from %v", tt.page, id, got)
			}
		}
		own := []ActionID{"yes", "no", "up", "down", "pageup", "pagedown", "first", "last", "enter", ActionSearch, ActionBack, ActionActions, ActionActionsF4, ActionHelpF9}
		for _, id := range append(slices.Clone(tt.not), own...) {
			if slices.Contains(got, id) {
				t.Errorf("page %q: %s is listed in %v", tt.page, id, got)
			}
		}
	}
}

func TestActionOverviewSkipsAnActionWithoutAKeyInForce(t *testing.T) {
	o := newActionOverview(t, i18n.English, "plants")
	o.keys.bound[o.keys.index["prune"]] = nil
	if slices.Contains(rowActions(o), "prune") {
		t.Error("an action without a key is listed")
	}
}

// The group of the page comes first, groups of their own in the order of their first action, the group
// without a page last; a group without an action does not show.
func TestActionOverviewOrdersTheGroups(t *testing.T) {
	var groups []TextID
	for _, r := range newActionOverview(t, i18n.English, "beds").shown() {
		if len(groups) == 0 || groups[len(groups)-1] != r.group {
			groups = append(groups, r.group)
		}
	}
	// sort is on the page and in the group of its own: that group is the first of its own, after the page group.
	if want := []TextID{TextHelpKeysScreen, "k.gdata", "k.greport", TextHelpKeysAll}; !slices.Equal(groups, want) {
		t.Errorf("groups %v, want %v", groups, want)
	}
	rows := newActionOverview(t, i18n.English, "beds").shown()
	var screen, data []ActionID
	for _, r := range rows {
		switch r.group {
		case TextHelpKeysScreen:
			screen = append(screen, r.action)
		case "k.gdata":
			data = append(data, r.action)
		}
	}
	if want := []ActionID{"mulch", "weed"}; !slices.Equal(screen, want) {
		t.Errorf("screen group %v, want %v", screen, want)
	}
	if want := []ActionID{"sort", "export"}; !slices.Equal(data, want) {
		t.Errorf("group of its own %v, want %v in the order of the table", data, want)
	}
	// Without groups of their own there are two, and a group with no action leaves out its heading.
	plain := []Action{{ID: "water", Level: LevelLetter, DefaultKeys: []string{"w"}, Help: "k.water", Pages: []string{"plants", "pots"}},
		{ID: "back", Level: LevelGlobal, DefaultKeys: []string{"esc"}, Help: TextKeyBack},
		{ID: "up", Level: LevelMove, DefaultKeys: []string{"up"}, Help: TextKeyUp}, {ID: "down", Level: LevelMove, DefaultKeys: []string{"down"}, Help: TextKeyDown},
		{ID: "enter", Level: LevelMove, DefaultKeys: []string{"enter"}, Help: TextKeyEnter},
		{ID: ActionSearch, Level: LevelLetter, DefaultKeys: []string{"/"}, Help: TextKeySearch},
		{ID: ActionActions, Level: LevelGlobal, DefaultKeys: []string{"k"}, Help: TextKeyActions}}
	k, err := NewKeymap(plain, CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	view := k.Page("plants")
	o, err := NewActionOverview(ActionOverviewSpec{Keys: ActionOverviewKeys{Up: "up", Down: "down", Enter: "enter", Search: ActionSearch, Back: "back", Overview: ActionActions}},
		view, newTranslator(t, i18n.English, actionOverviewCatalogs(), view))
	if err != nil {
		t.Fatal(err)
	}
	out, _, ok := o.Overlay(looks(t)["noneascii"], sampleScreen(80, 20), 80, 20, Rect{Y: 2, Width: 80, Height: 18})
	if !ok {
		t.Fatal("no overlay")
	}
	if strings.Contains(out, "Everywhere") || !strings.Contains(out, "This screen") {
		t.Errorf("only the group of the page should show:\n%s", out)
	}
}

func TestActionOverviewRowHasKeysNameAndSentence(t *testing.T) {
	o := newActionOverview(t, i18n.English, "plants")
	out, _, ok := o.Overlay(looks(t)["noneascii"], sampleScreen(80, 40), 80, 40, Rect{Y: 2, Width: 80, Height: 38})
	if !ok {
		t.Fatal("no overlay")
	}
	rows := strings.Split(ansi.Strip(out), "\n")
	find := func(prefix string) string {
		for _, r := range rows {
			if strings.Contains(r, prefix) {
				return r
			}
		}
		t.Fatalf("no row with %q in\n%s", prefix, out)
		return ""
	}
	// A second way shares the row of its action, a second key of the standard help joins it too.
	if r := find("Gives the plant"); !strings.Contains(r, "w/ctrl+w") || !strings.Contains(r, "water") {
		t.Errorf("row of water: %q", r)
	}
	if r := find("Opens the help"); !strings.Contains(r, "?/F9") {
		t.Errorf("row of help: %q", r)
	}
	// An action without a sentence shows its name only.
	if r := find("prune"); strings.TrimSpace(strings.TrimRight(strings.SplitN(r, "prune", 2)[1], "|# ")) != "" {
		t.Errorf("row of prune holds more than the name: %q", r)
	}
}

func TestActionOverviewKeyOfAListedActionHandsItOver(t *testing.T) {
	for _, tt := range []struct {
		page, key string
		want      ActionID
	}{
		{"plants", "w", "water"}, {"beds", "w", "weed"}, {"plants", "ctrl+w", "water"}, {"plants", "ctrl+s", ActionSave},
		{"plants", "f9", ActionHelp}, {"plants", "?", ActionHelp}, {"beds", "ctrl+r", "mulch"}, {"plants", "E", "export"},
	} {
		o := newActionOverview(t, i18n.English, tt.page)
		if act, ok := o.Update(press(tt.key)); !ok || act != tt.want {
			t.Errorf("page %q key %q: %q, %v, want %q", tt.page, tt.key, act, ok, tt.want)
		}
	}
	// The key of an action of another page, of a question and a key nothing holds do nothing.
	for _, key := range []string{"ctrl+r", "o", "y", "f13", "z"} {
		if act, ok := newActionOverview(t, i18n.English, "plants").Update(press(key)); ok || act != "" {
			t.Errorf("key %q gave %q, %v", key, act, ok)
		}
	}
}

func TestActionOverviewMovesAndHandsOverTheSelection(t *testing.T) {
	o := newActionOverview(t, i18n.English, "beds")
	ids := rowActions(o)
	if sel, _ := o.Selected(); sel != ids[0] {
		t.Fatalf("starts on %s, want %s", sel, ids[0])
	}
	step := func(key string, want int) {
		t.Helper()
		if act, ok := o.Update(keyPress(key)); !ok || act != "" {
			t.Fatalf("%s gave %q, %v", key, act, ok)
		}
		if sel, _ := o.Selected(); sel != ids[want] {
			t.Fatalf("after %s on %s, want %s", key, sel, ids[want])
		}
	}
	step("up", 0)
	step("down", 1)
	step("end", len(ids)-1)
	step("down", len(ids)-1)
	step("home", 0)
	o.page = 4
	step("pgdown", 3)
	step("pgup", 0)
	o.Wheel(2)
	if sel, _ := o.Selected(); sel != ids[2] {
		t.Errorf("wheel down: %s", sel)
	}
	o.Wheel(-9)
	if sel, _ := o.Selected(); sel != ids[0] {
		t.Errorf("wheel up stops at the first: %s", sel)
	}
	o.Wheel(99)
	if sel, _ := o.Selected(); sel != ids[len(ids)-1] {
		t.Errorf("wheel down stops at the last: %s", sel)
	}
	o.Update(keyPress("down"))
	if act, ok := o.Update(keyPress("enter")); !ok || act != ids[len(ids)-1] {
		t.Errorf("enter: %q, %v", act, ok)
	}
}

func TestActionOverviewClickOnARowHandsItOver(t *testing.T) {
	o := newActionOverview(t, i18n.English, "beds")
	st := looks(t)["noneascii"]
	view, targets, ok := o.Overlay(st, sampleScreen(80, 40), 80, 40, Rect{Y: 2, Width: 80, Height: 38})
	if !ok {
		t.Fatal("no overlay")
	}
	rows := strings.Split(ansi.Strip(view), "\n")
	y := slices.IndexFunc(rows, func(r string) bool { return strings.Contains(r, "Pulls the weeds") })
	res := NewMouseMap(targets, true, nil).Handle(click(40, y))
	if act, ok := o.Click(res); !ok || act != "weed" {
		t.Errorf("click on the row of weed: %q, %v", act, ok)
	}
	// The key line acts as its keys do: the enter hint hands over the selection, the close hint closes.
	if act, ok := o.Click(MouseResult{Handled: true, Action: ActionActions}); !ok || act != ActionActions {
		t.Errorf("click on the overview key: %q, %v", act, ok)
	}
	o.Act("down")
	if act, ok := o.Click(MouseResult{Handled: true, Action: "enter"}); !ok || act != "weed" {
		t.Errorf("click on enter: %q, %v", act, ok)
	}
	if act, ok := o.Click(MouseResult{}); ok || act != "" {
		t.Errorf("an unhandled click: %q, %v", act, ok)
	}
}

func TestActionOverviewClosesOnEscAndItsOwnKey(t *testing.T) {
	for _, key := range []string{"esc", "k", "f4"} {
		o := newActionOverview(t, i18n.English, "plants")
		want := ActionBack
		if key != "esc" {
			want = ActionActions
		}
		if act, ok := o.Update(press(key)); !ok || act != want {
			t.Errorf("%s: %q, %v, want %q", key, act, ok, want)
		}
	}
}

func TestActionOverviewFilter(t *testing.T) {
	o := newActionOverview(t, i18n.English, "plants")
	all := rowActions(o)
	// A letter is an action before the filter starts.
	if act, _ := o.Update(press("w")); act != "water" {
		t.Fatalf("w before the filter: %q", act)
	}
	if act, ok := o.Update(press("/")); !ok || act != "" || o.Input() != InputText {
		t.Fatalf("/: %q, %v, input %v", act, ok, o.Input())
	}
	// While it runs, letters are text, also those that are keys of listed actions.
	for _, r := range "wat" {
		if act, ok := o.Update(typed(r)); !ok || act != "" {
			t.Fatalf("typing %q: %q, %v", r, act, ok)
		}
	}
	if o.query.String() != "wat" {
		t.Fatalf("query %q", o.query.String())
	}
	// It reads the sentence, the name and the keys.
	if got := rowActions(o); !slices.Equal(got, []ActionID{"water"}) {
		t.Errorf("wat: %v", got)
	}
	b := newActionOverview(t, i18n.English, "beds")
	b.query = newTextLine("straw")
	if got := rowActions(b); !slices.Equal(got, []ActionID{"mulch"}) {
		t.Errorf("sentence: %v", got)
	}
	b.query = newTextLine("ctrl+r")
	if got := rowActions(b); !slices.Equal(got, []ActionID{"mulch"}) {
		t.Errorf("keys: %v", got)
	}
	// Enter ends the typing and keeps the filter; letters act again; esc clears it; the next esc closes.
	if act, ok := o.Update(keyPress("enter")); !ok || act != "" || o.Input() != InputNavigation {
		t.Fatalf("enter in the filter: %q, %v", act, ok)
	}
	if len(rowActions(o)) != 1 {
		t.Error("enter dropped the filter")
	}
	if act, _ := o.Update(press("w")); act != "water" {
		t.Errorf("w after the filter: %q", act)
	}
	if act, ok := o.Update(press("esc")); !ok || act != "" || o.query.String() != "" || !slices.Equal(rowActions(o), all) {
		t.Errorf("esc with a filter: %q, %v, %q", act, ok, o.query.String())
	}
	if act, ok := o.Update(press("esc")); !ok || act != ActionBack {
		t.Errorf("esc without: %q, %v", act, ok)
	}
	// esc while typing ends the filter and does not close.
	o.Update(press("/"))
	o.Update(typed('x'))
	if act, _ := o.Update(press("esc")); act != "" || o.searching || o.query.String() != "" {
		t.Errorf("esc while typing: %q", act)
	}
	// F4 closes, also while typing, where k is text.
	o.Update(press("/"))
	if act, ok := o.Update(typed('k')); !ok || act != "" || o.query.String() != "k" {
		t.Errorf("k while typing: %q, %v, %q", act, ok, o.query.String())
	}
	if act, ok := o.Update(f4Key); !ok || act != ActionActions {
		t.Errorf("f4 while typing: %q, %v", act, ok)
	}
	// The close hint names F4 then, and a click on it closes as F4 does.
	o.Update(press("/"))
	var closeKeys []string
	for _, g := range o.keys.Hints(o.Hints(), o.Input(), nil) {
		if g.Label == string(TextHelpClose) {
			closeKeys = append(closeKeys, g.keyText())
		}
	}
	if !slices.Equal(closeKeys, []string{"F4"}) {
		t.Errorf("close hint while typing names %q, want F4", closeKeys)
	}
	if act, ok := o.Click(MouseResult{Handled: true, Action: ActionActionsF4}); !ok || act != ActionActions {
		t.Errorf("click on the F4 hint: %q, %v", act, ok)
	}
	// A filter without a hit names the text.
	o.query = newTextLine("zzz")
	out, _, _ := o.Overlay(looks(t)["noneascii"], sampleScreen(80, 30), 80, 30, Rect{Y: 2, Width: 80, Height: 28})
	if !strings.Contains(out, `No entry matches "zzz"`) {
		t.Errorf("no hint for an empty result:\n%s", out)
	}
}

func TestActionOverviewClickOutside(t *testing.T) {
	st := looks(t)["dark"]
	for _, on := range []bool{false, true} {
		o := newActionOverview(t, i18n.English, "plants", func(s *ActionOverviewSpec) { s.CloseOutside = on })
		_ = o
	}
	var current *ActionOverview
	frame, m := checkOutside(t, 80, 30, func(on bool) (string, []Target, bool) {
		current = newActionOverview(t, i18n.English, "plants", func(s *ActionOverviewSpec) { s.CloseOutside = on })
		return current.Overlay(st, sampleScreen(80, 30), 80, 30, Rect{Y: 2, Width: 80, Height: 28})
	})
	if act, ok := current.Click(outsideAt(m, frame)); !ok || act != ActionBack {
		t.Errorf("click outside: %q, %v", act, ok)
	}
	off := newActionOverview(t, i18n.English, "plants")
	if act, ok := off.Click(MouseResult{Handled: true, Zone: ZoneOutside}); ok || act != "" {
		t.Errorf("click outside without the option: %q, %v", act, ok)
	}
	if act, ok := current.Click(blankAt(m, frame)); ok || act != "" {
		t.Errorf("click on the padding: %q, %v", act, ok)
	}
}

// Every text goes through Escape, whatever the application's catalog holds.
func TestActionOverviewEscapesEveryText(t *testing.T) {
	o := newActionOverview(t, i18n.English, "plants")
	o.query = newTextLine("\x1b[31m")
	for _, query := range []string{"", "\x1b[31m"} {
		o.query = newTextLine(query)
		out, _, ok := o.Overlay(looks(t)["noneascii"], sampleScreen(80, 40), 80, 40, Rect{Y: 2, Width: 80, Height: 38})
		if !ok {
			t.Fatal("no overlay")
		}
		if strings.ContainsAny(out, "\x1b\x07") {
			t.Errorf("a control character reached the output: %q", out)
		}
	}
	o.query = newTextLine("")
	out, _, _ := o.Overlay(looks(t)["noneascii"], sampleScreen(80, 40), 80, 40, Rect{Y: 2, Width: 80, Height: 38})
	if !strings.Contains(out, "bad") || !strings.Contains(out, "worse") {
		t.Errorf("the texts are gone:\n%s", out)
	}
	view, _ := o.View(looks(t)["noneascii"], 60, 30)
	if strings.ContainsAny(view, "\x1b\x07") {
		t.Errorf("a control character reached View: %q", view)
	}
}

// At 80 cells every sentence of the standard actions reads whole, in both languages.
func TestActionOverviewShowsEveryStandardSentenceAt80Cells(t *testing.T) {
	own := actionOverviewKeys()
	skip := []ActionID{own.Search, own.Back, own.Overview, ActionHelpF9, ActionActionsF4, ActionActionsCtrlSpace}
	catalog := ModuleCatalog()
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		o := newActionOverview(t, lang, "plants")
		out, _, ok := o.Overlay(looks(t)["noneascii"], sampleScreen(80, 60), 80, 60, Rect{Y: 2, Width: 80, Height: 58})
		if !ok {
			t.Fatal("no overlay")
		}
		var flat []string
		for _, line := range strings.Split(ansi.Strip(out), "\n") {
			flat = append(flat, strings.Fields(strings.Trim(strings.TrimSpace(line), "|"))...)
		}
		text := strings.Join(flat, " ")
		for _, a := range StandardActions() {
			if slices.Contains(skip, a.ID) {
				continue
			}
			sentence := catalog[lang][a.Explain]
			if strings.Contains(sentence, "{") {
				continue
			}
			if !strings.Contains(text, sentence) {
				t.Errorf("%s: %q is not whole in\n%s", lang, sentence, out)
			}
		}
	}
}

// A narrow terminal still shows every word, and where the overlay does not fit View and Hints take over.
func TestActionOverviewFallsBackToTheWorkspace(t *testing.T) {
	o := newActionOverview(t, i18n.English, "plants")
	st := looks(t)["noneascii"]
	if _, _, ok := o.Overlay(st, sampleScreen(30, 20), 30, 20, Rect{Width: 30, Height: 20}); ok {
		t.Error("an overlay in 30 cells")
	}
	if _, _, ok := o.Overlay(st, sampleScreen(80, 8), 80, 8, Rect{Width: 80, Height: 8}); ok {
		t.Error("an overlay in 8 rows")
	}
	view, targets := o.View(st, 40, 12)
	rows := strings.Split(view, "\n")
	if len(rows) != 12 || !strings.HasPrefix(rows[0], "Actions") {
		t.Errorf("View:\n%s", view)
	}
	if len(targets) == 0 {
		t.Error("View has no target")
	}
	for _, r := range rows {
		if ansi.StringWidth(r) != 40 {
			t.Errorf("line %q is not 40 cells wide", r)
		}
	}
	hints := o.keys.Hints(o.Hints(), o.Input(), o.text)
	var texts []string
	for _, g := range hints {
		texts = append(texts, g.Text())
	}
	if want := "enter run"; !slices.Contains(texts, want) {
		t.Errorf("hints %v lack %q", texts, want)
	}
	if v, ts := o.View(st, 0, 0); v != "" || ts != nil {
		t.Errorf("View in nothing: %q %v", v, ts)
	}
}

func TestActionOverviewScrollsToTheSelectionAndStaysInItsFrame(t *testing.T) {
	o := newActionOverview(t, i18n.English, "plants")
	st := looks(t)["noneascii"]
	var heights []int
	for range rowActions(o) {
		out, _, ok := o.Overlay(st, sampleScreen(80, 16), 80, 16, Rect{Y: 2, Width: 80, Height: 14})
		if !ok {
			t.Fatal("no overlay")
		}
		plain := ansi.Strip(out)
		heights = append(heights, len(strings.Split(plain, "\n")))
		sel, _ := o.Selected()
		want := ""
		for _, r := range o.shown() {
			if r.action == sel {
				want = r.name
			}
		}
		if !strings.Contains(plain, ">") || !strings.Contains(plain, want) {
			t.Fatalf("selection %s (%q) is not in view:\n%s", sel, want, plain)
		}
		o.Act("down")
	}
	if _, targets, _ := o.Overlay(st, sampleScreen(80, 16), 80, 16, Rect{Y: 2, Width: 80, Height: 14}); !hasBar(targets) {
		t.Error("a list that scrolls has no scroll bar")
	}
	for _, h := range heights {
		if h != 16 {
			t.Errorf("the screen changed its height to %d", h)
		}
	}
}

// The hints of a page add a row for each action none is listed for, in the table and in lists alike: the ones the
// overview reads itself, with the label of the page. Moves, the overview itself and text add none.
func TestActionOverviewListsTheHintsOfThePage(t *testing.T) {
	hints := []Hint{{Action: "enter", Label: "k.water"}, {Action: ActionSearch}, {Action: ActionBack, Label: TextKeyBack}, {Action: "water", Label: "k.weed"},
		{Action: ActionActions, Label: TextKeyActions}, {Action: ActionHelpF9, Label: TextKeyHelp}, {Action: "down", Kind: HintNavigation}, {Label: "k.weed"},
		{Action: "nosuch", Label: "k.weed"}, {Action: "enter", Label: "k.weed"}}
	for name, list := range map[string]func(*ActionOverviewSpec){
		"table": func(*ActionOverviewSpec) {},
		"lists": func(s *ActionOverviewSpec) {
			s.Screen, s.Everywhere = []ActionOverviewRow{{Action: "water"}, {Action: "prune", Section: "k.weed"}}, []ActionID{ActionHelp}
		},
	} {
		before := newActionOverview(t, i18n.English, "plants", list).rows()
		o := newActionOverview(t, i18n.English, "plants", list, func(s *ActionOverviewSpec) { s.Hints = hints })
		var added []string
		for _, r := range o.rows() {
			if !slices.ContainsFunc(before, func(b keyRow) bool { return b.action == r.action }) {
				if r.group != TextHelpKeysScreen || r.sub != "" {
					t.Errorf("%s: %q stands in %q, %q", name, r.action, r.group, r.sub)
				}
				added = append(added, r.keys+" "+r.name)
			}
		}
		want := []string{"enter " + o.text.Lookup("k.water"), "/ " + o.text.Lookup(TextKeySearch), "esc " + o.text.Lookup(TextKeyBack)}
		if !slices.Equal(added, want) || len(o.rows()) != len(before)+len(want) {
			t.Errorf("%s: added %q, want %q", name, added, want)
		}
	}
}

// A chosen row of back is told from the back key, which closes the overview with the same action.
func TestActionOverviewTellsARowFromItsKeys(t *testing.T) {
	st := looks(t)["noneascii"]
	open := func() *ActionOverview {
		return newActionOverview(t, i18n.English, "plants", func(s *ActionOverviewSpec) { s.Screen = []ActionOverviewRow{{Action: ActionBack}, {Action: "water"}} })
	}
	o := open()
	_, targets, _ := o.Overlay(st, sampleScreen(100, 30), 100, 30, Rect{Width: 100, Height: 30})
	row := findTarget(t, targets, func(tg Target) bool { return tg.Item == keyRowRef+string(ActionBack) })
	for name, tt := range map[string]struct {
		do     func() (ActionID, bool)
		act    ActionID
		chosen bool
	}{
		"back key":  {func() (ActionID, bool) { return o.Update(keyOf("esc")) }, ActionBack, false},
		"enter":     {func() (ActionID, bool) { return o.Update(keyOf("enter")) }, ActionBack, true},
		"row":       {func() (ActionID, bool) { return o.Click(MouseResult{Handled: true, Item: row.Item}) }, ActionBack, true},
		"key line":  {func() (ActionID, bool) { return o.Click(MouseResult{Handled: true, Action: ActionBack}) }, ActionBack, false},
		"own key":   {func() (ActionID, bool) { return o.Update(f4Key) }, ActionActions, false},
		"moved":     {func() (ActionID, bool) { return o.Act("up") }, "", false},
		"other key": {func() (ActionID, bool) { return o.Update(press("w")) }, "water", true},
	} {
		o = open()
		o.Act("enter") // a choice before must not count
		if act, _ := tt.do(); act != tt.act || o.Chosen() != tt.chosen {
			t.Errorf("%s: %q, chosen %v", name, act, o.Chosen())
		}
	}
}

func TestGoldenActionOverview(t *testing.T) {
	for _, tt := range []struct {
		name, look string
		lang       i18n.Lang
		w, h       int
		query      string
		down       int
	}{
		{"actionoverview.dark.golden", "dark", i18n.English, 100, 40, "", 2},
		{"actionoverview.plain16.golden", "plain16", i18n.English, 100, 40, "", 2},
		{"actionoverview.mono.golden", "mono", i18n.English, 100, 40, "", 2},
		{"actionoverview.noneascii.golden", "noneascii", i18n.English, 100, 40, "", 2},
		{"actionoverview.de.golden", "noneascii", i18n.German, 100, 40, "", 2},
		{"actionoverview.80.golden", "noneascii", i18n.English, 80, 44, "", 0},
		{"actionoverview.80.de.golden", "noneascii", i18n.German, 80, 44, "", 0},
		{"actionoverview.narrow.golden", "noneascii", i18n.English, 46, 20, "", 5},
		{"actionoverview.filtered.golden", "noneascii", i18n.English, 100, 30, "copy", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			o := newActionOverview(t, tt.lang, "plants")
			o.query = newTextLine(tt.query)
			for range tt.down {
				o.Act("down")
			}
			view, _, ok := o.Overlay(looks(t)[tt.look], sampleScreen(tt.w, tt.h), tt.w, tt.h, Rect{Y: 2, Width: tt.w, Height: tt.h - 2})
			if !ok {
				t.Fatal("the overview does not fit")
			}
			checkGolden(t, tt.name, view+"\n")
		})
	}
}
