package tui

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// suggestedTable is what an application with both actions on x writes.
func suggestedTable() []Action {
	return append(StandardActions(), SuggestedActions(map[ActionID][]string{
		ActionTest: nil, ActionStart: nil, ActionStop: nil, ActionRestart: nil, ActionLogs: nil,
		ActionApprove: {"proposals"}, ActionApproveAll: {"proposals"}, ActionReject: {"proposals"},
		ActionCancel: {"jobs"}, ActionSidebar: nil,
	})...)
}

func TestSuggestedActionsAreTakenOverWithOneCall(t *testing.T) {
	k, err := NewKeymap(suggestedTable(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	catalog := ModuleCatalog()
	for _, a := range SuggestedActions(nil) {
		if len(k.Keys(a.ID)) != 1 {
			t.Errorf("%s: keys %q, want one", a.ID, k.Keys(a.ID))
		}
		for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
			if catalog[lang][a.Help] == "" || catalog[lang][a.Explain] == "" {
				t.Errorf("%s: no name or sentence in %s", a.ID, lang)
			}
		}
	}
	for page, want := range map[string]ActionID{"proposals": ActionReject, "jobs": ActionCancel} {
		if id, _ := k.Page(page).Match(typed('x'), InputNavigation); id != want {
			t.Errorf("x on page %s = %q, want %q", page, id, want)
		}
	}
	if id, ok := k.Page("jobs").Match(typed('y'), InputNavigation); ok {
		t.Errorf("y acts outside its page: %q", id)
	}
}

func TestSuggestedKeysAreNotReserved(t *testing.T) {
	table := SuggestedActions(map[ActionID][]string{ActionTest: nil})
	table[0].DefaultKeys = []string{"v"}
	for _, a := range SuggestedActions(nil) {
		if owner, ok := reservedKeys[a.DefaultKeys[0]]; ok {
			t.Errorf("the key of %s is reserved for %s", a.ID, owner)
		}
		if a.ID != ActionCancel { // shares x with ActionReject
			table = append(table, Action{ID: "own." + a.ID, Level: a.Level, DefaultKeys: a.DefaultKeys, Help: "x"})
		}
	}
	k, err := NewKeymap(append(StandardActions(), table...), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	if id, _ := k.Match(typed('v'), InputNavigation); id != ActionTest {
		t.Errorf("v = %q, want the moved action", id)
	}
	if id, _ := k.Match(typed('t'), InputNavigation); id != "own.test" {
		t.Errorf("t = %q, want the action of the application", id)
	}
}

func TestSuggestedActionsRefuseWhatCannotWork(t *testing.T) {
	for want, pages := range map[string]map[ActionID][]string{
		`share the key "x"`:        {ActionReject: nil, ActionCancel: nil},
		`action "reload": unknown`: {ActionReload: nil},
	} {
		if _, err := NewKeymap(SuggestedActions(pages), CharsetUnicode); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: %v, want %q", pages, err, want)
		}
	}
	if got := SuggestedActions(map[ActionID][]string{}); len(got) != 0 {
		t.Errorf("an empty map names %v", got)
	}
}

func TestSuggestedTestSharesItsKeyWithALogViewOnAnotherPage(t *testing.T) {
	table := SuggestedActions(map[ActionID][]string{ActionTest: {"channels"}})
	if _, err := NewKeymap(append(table, LogViewActions()...), CharsetUnicode); err == nil {
		t.Error("t means two things on one page")
	}
	for _, a := range LogViewActions() {
		a.Pages = []string{"logs"}
		table = append(table, a)
	}
	if _, err := NewKeymap(table, CharsetUnicode); err != nil {
		t.Error(err)
	}
}

var guideRow = regexp.MustCompile("(?m)^\\| `([^`]+)` \\| ([^|]+) \\|")

// guideRows returns "key name" of every row in the key table of one section of the guide.
func guideRows(t *testing.T, section string) []string {
	t.Helper()
	guide, err := os.ReadFile("../.qatlas-brain/project/project-terminal.md")
	if err != nil {
		t.Fatal(err)
	}
	// A checkout on Windows may turn the line ends of the guide into CRLF.
	_, text, ok := strings.Cut(strings.ReplaceAll(string(guide), "\r\n", "\n"), "\n## "+section+"\n")
	if !ok {
		t.Fatalf("the guide has no section %q", section)
	}
	text, _, _ = strings.Cut(text, "\n## ")
	var rows []string
	for _, m := range guideRow.FindAllStringSubmatch(text, -1) {
		rows = append(rows, m[1]+" "+strings.ToLower(m[2]))
	}
	return rows
}

func TestGuideListsTheKeysOfTheCode(t *testing.T) {
	for section, actions := range map[string][]Action{
		"Fixed in every terminal interface": StandardActions(),
		"Suggested keys":                    SuggestedActions(nil),
	} {
		var want []string
		for _, a := range actions {
			want = append(want, a.DefaultKeys[0]+" "+ModuleCatalog()[i18n.English][a.Help])
		}
		got := guideRows(t, section)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", section, got, want)
		}
	}
}
