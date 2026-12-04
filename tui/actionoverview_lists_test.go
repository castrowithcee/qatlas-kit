package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func withLists(screen []ActionOverviewRow, everywhere ...ActionID) func(*ActionOverviewSpec) {
	return func(s *ActionOverviewSpec) { s.Screen, s.Everywhere = screen, everywhere }
}

func overviewText(t *testing.T, o *ActionOverview) []string {
	t.Helper()
	out, _, ok := o.Overlay(looks(t)["noneascii"], sampleScreen(80, 40), 80, 40, Rect{Y: 2, Width: 80, Height: 38})
	if !ok {
		t.Fatal("no overlay")
	}
	if strings.Contains(out, "\x1b[2J") || strings.Contains(out, "\x1b]0") {
		t.Error("an unescaped control sequence is drawn")
	}
	return strings.Split(ansi.Strip(out), "\n")
}

func lineWith(lines []string, s string) int {
	return slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, s) })
}

// With lists the overview shows exactly their rows in their order, subsections after the rows without one in
// the order of their first row, whatever Page and Group say.
func TestActionOverviewShowsTheListsOfTheTool(t *testing.T) {
	o := newActionOverview(t, i18n.English, "beds", withLists([]ActionOverviewRow{
		{Action: "weed", Section: "k.greport"},
		{Action: "mulch"},
		{Action: "sort", Section: "k.gdata"},
		{Action: "export", Section: "k.greport", Explain: "k.sort.s"},
	}, "report", "yes"))
	if got, want := rowActions(o), []ActionID{"mulch", "weed", "export", "sort", "report", "yes"}; !slices.Equal(got, want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
	var groups []TextID
	for _, r := range o.shown() {
		if len(groups) == 0 || groups[len(groups)-1] != r.group {
			groups = append(groups, r.group)
		}
	}
	if want := []TextID{TextHelpKeysScreen, TextHelpKeysAll}; !slices.Equal(groups, want) {
		t.Errorf("groups %v, want %v: Action.Group must not act", groups, want)
	}
	lines := overviewText(t, o)
	idx := func(s string) int {
		i := lineWith(lines, s)
		if i < 0 {
			t.Fatalf("%q is not drawn in %q", s, lines)
		}
		return i
	}
	if !(idx("This screen") < idx("mulch") && idx("mulch") < idx("Reports") && idx("Reports") < idx("weed") &&
		idx("weed") < idx("export") && idx("export") < idx("Data") && idx("Data") < idx("sort") &&
		idx("sort") < idx("Everywhere") && idx("Everywhere") < idx("report")) {
		t.Errorf("order of headings and rows is wrong: %q", lines)
	}
	if !strings.Contains(lines[idx("export")], "Orders the beds by name.") ||
		strings.Contains(strings.Join(lines, "\n"), "Writes the garden to a file.") {
		t.Error("the sentence of the row does not stand instead of Action.Explain")
	}
}

func TestActionOverviewListsTranslateAndEscape(t *testing.T) {
	o := newActionOverview(t, i18n.German, "beds", withLists([]ActionOverviewRow{{Action: "mulch", Section: "k.evil"}}, "report"))
	lines := strings.Join(overviewText(t, o), "\n")
	for _, want := range []string{"Dieser Bildschirm", "böse", "Überall"} {
		if !strings.Contains(lines, want) {
			t.Errorf("%q is missing in %q", want, lines)
		}
	}
	o = newActionOverview(t, i18n.English, "beds", withLists([]ActionOverviewRow{{Action: "mulch", Section: "k.evil"}}))
	overviewText(t, o)
}

// One list alone shows its section only; a row without a key in force is left out.
func TestActionOverviewListsLeaveOutEmptySections(t *testing.T) {
	o := newActionOverview(t, i18n.English, "beds", withLists(nil, "report"))
	lines := strings.Join(overviewText(t, o), "\n")
	if strings.Contains(lines, "This screen") || !strings.Contains(lines, "Everywhere") {
		t.Errorf("sections wrong: %q", lines)
	}
	o = newActionOverview(t, i18n.English, "beds", withLists([]ActionOverviewRow{{Action: "mulch"}, {Action: "weed"}}))
	o.keys.bound[o.keys.index["weed"]] = nil
	if got := rowActions(o); !slices.Equal(got, []ActionID{"mulch"}) {
		t.Errorf("rows %v", got)
	}
}

func TestActionOverviewListsHandOverTheirAction(t *testing.T) {
	o := newActionOverview(t, i18n.English, "plants", withLists([]ActionOverviewRow{{Action: "prune"}, {Action: "water"}}))
	if got := rowActions(o); !slices.Equal(got, []ActionID{"prune", "water"}) {
		t.Fatalf("rows %v", got)
	}
	// The second way of water shares its row and hands over water.
	if o.shown()[1].keys != "w/ctrl+w" {
		t.Errorf("keys %q", o.shown()[1].keys)
	}
	o.Act("down")
	if a, ok := o.Selected(); !ok || a != "water" {
		t.Errorf("selected %q", a)
	}
	if a, _ := o.Update(keyPress("ctrl+w")); a != "water" {
		t.Errorf("second way hands over %q", a)
	}
}

func TestNewActionOverviewRejectsBadLists(t *testing.T) {
	base, err := NewKeymap(actionOverviewTable(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	text := newTranslator(t, i18n.English, actionOverviewCatalogs(), base)
	row := func(id ActionID) []ActionOverviewRow { return []ActionOverviewRow{{Action: id}} }
	for _, tt := range []struct {
		name string
		spec ActionOverviewSpec
		want string
	}{
		{"unknown", ActionOverviewSpec{Screen: row("nope")}, "no action of the key table"},
		{"other page", ActionOverviewSpec{Screen: row("water")}, "no action of the key table"},
		{"unknown everywhere", ActionOverviewSpec{Everywhere: []ActionID{"nope"}}, "no action of the key table"},
		{"both lists", ActionOverviewSpec{Screen: row("mulch"), Everywhere: []ActionID{"mulch"}}, "listed twice"},
		{"twice", ActionOverviewSpec{Screen: []ActionOverviewRow{{Action: "mulch"}, {Action: "mulch"}}}, "listed twice"},
		{"twice everywhere", ActionOverviewSpec{Everywhere: []ActionID{"report", "report"}}, "listed twice"},
		{"overview key", ActionOverviewSpec{Everywhere: []ActionID{"up"}}, "key of the overview"},
		{"second way of an overview key", ActionOverviewSpec{Everywhere: []ActionID{ActionActions}}, "key of the overview"},
	} {
		tt.spec.Keys = actionOverviewKeys()
		if _, err := NewActionOverview(tt.spec, base.Page("beds"), text); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v, want %q", tt.name, err, tt.want)
		}
	}
	plants := base.Page("plants")
	spec := ActionOverviewSpec{Keys: actionOverviewKeys(), Screen: row("water.alt")}
	if _, err := NewActionOverview(spec, plants, text); err == nil || !strings.Contains(err.Error(), "second way") {
		t.Errorf("second way: %v", err)
	}
}
