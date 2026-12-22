package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func sectionKeys() SectionsKeys {
	return SectionsKeys{Up: "up", Down: "down", Enter: "enter", PageUp: "pageup", PageDown: "pagedown",
		First: "first", Last: "last", CollapseAll: "remove", ExpandAll: "new"}
}

func newSections(t *testing.T, sections ...Section) *Sections {
	t.Helper()
	keys, err := NewKeymap(sampleActions(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewSections(SectionsSpec{Keys: sectionKeys()}, keys, newTranslator(t, i18n.English, nil, keys))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSections(sections); err != nil {
		t.Fatal(err)
	}
	s.Focus(true)
	return s
}

func sectionLines(n int, prefix string) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s %d", prefix, i+1)
	}
	return out
}

func releases() []Section {
	return []Section{
		{ID: "a", Title: "v1.5.0", Lines: []string{"New: report"}},
		{ID: "b", Title: "v1.4.0", Closed: true, Lines: []string{"Fixed: zone"}},
		{ID: "f", Title: "About", Fixed: true, Lines: []string{"Always here"}},
	}
}

// screen draws the page and returns its plain lines and targets.
func draw(s *Sections, width, height int) ([]string, []Target) {
	view, targets := s.View(Styles{}, width, height)
	return strings.Split(ansi.Strip(view), "\n"), targets
}

func sectionRow(t *testing.T, lines []string, text string) int {
	t.Helper()
	i := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, text) })
	if i < 0 {
		t.Fatalf("%q is not on the screen:\n%s", text, strings.Join(lines, "\n"))
	}
	return i
}

func sectionClick(s *Sections, targets []Target, x, y int) bool {
	r := NewMouseMap(targets, true, nil).Handle(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	return s.Click(r)
}

func TestSectionsStartOpenUnlessClosedAndFixedHasNoArrowOrTarget(t *testing.T) {
	s := newSections(t, releases()...)
	lines, targets := draw(s, 40, 20)
	all := strings.Join(lines, "\n")
	if !s.IsOpen("a") || s.IsOpen("b") || !s.IsOpen("f") {
		t.Errorf("defaults: %v %v %v", s.IsOpen("a"), s.IsOpen("b"), s.IsOpen("f"))
	}
	if !strings.Contains(all, "v v1.5.0") || !strings.Contains(all, "> v1.4.0") || strings.Contains(all, "Fixed: zone") {
		t.Errorf("arrows and lines:\n%s", all)
	}
	row := sectionRow(t, lines, "About")
	if l := lines[row]; strings.ContainsAny(strings.TrimSpace(l)[:1], "v>") {
		t.Errorf("the fixed section has an arrow: %q", l)
	}
	if sectionClick(s, targets, 5, row) || !s.IsOpen("f") {
		t.Error("a click on the fixed title folded it")
	}
}

func TestSectionsFoldByClickAndEnter(t *testing.T) {
	s := newSections(t, releases()...)
	lines, targets := draw(s, 40, 20)
	if !sectionClick(s, targets, 35, sectionRow(t, lines, "v1.4.0")) || !s.IsOpen("b") {
		t.Fatal("a click at the end of the title line did not open it")
	}
	lines, targets = draw(s, 40, 20)
	if sectionClick(s, targets, 8, sectionRow(t, lines, "Fixed: zone")) || !s.IsOpen("b") {
		t.Error("a click on text folded a section")
	}
	s.Update(press("enter"))
	if s.IsOpen("b") {
		t.Error("enter did not close the marked section")
	}
}

func TestSectionsMarkWithKeysAndLeaveTheEdges(t *testing.T) {
	s := newSections(t, releases()...)
	draw(s, 40, 20)
	if s.Current() != "a" || s.Update(press("up")) {
		t.Errorf("up at the top was taken, current %q", s.Current())
	}
	if !s.Update(press("down")) || s.Current() != "b" || s.Update(press("down")) {
		t.Errorf("down: current %q", s.Current())
	}
}

func TestSectionsFoldAll(t *testing.T) {
	s := newSections(t, releases()...)
	lines, targets := draw(s, 60, 20)
	row := sectionRow(t, lines, "[ Collapse all ]")
	if !sectionClick(s, targets, 3, row) || s.IsOpen("a") || s.IsOpen("b") || !s.IsOpen("f") {
		t.Fatal("collapse all by click")
	}
	lines, targets = draw(s, 60, 20)
	if !sectionClick(s, targets, strings.Index(lines[0], "Expand"), 0) || !s.IsOpen("a") || !s.IsOpen("b") {
		t.Fatal("expand all by click")
	}
	if !s.Update(press("f8")) || s.IsOpen("a") || !s.Update(press("n")) || !s.IsOpen("b") {
		t.Error("collapse and expand by action")
	}
	// Narrow: the buttons stand one below the other and still click.
	lines, targets = draw(s, 20, 20)
	if !sectionClick(s, targets, 3, sectionRow(t, lines, "Expand all")) {
		t.Error("the second button line takes no click")
	}
	one := newSections(t, releases()[0], releases()[2])
	lines, _ = draw(one, 60, 20)
	if strings.Contains(strings.Join(lines, "\n"), "Collapse all") || len(one.Hints()) != 1 {
		t.Error("one foldable section offers no folding of all")
	}
}

func TestSectionsKeepWhatWasFoldedThroughNewContent(t *testing.T) {
	s := newSections(t, releases()...)
	draw(s, 40, 20)
	s.Update(press("enter")) // close a
	next := []Section{{ID: "new", Title: "v1.6.0", Lines: []string{"New"}}, releases()[0], releases()[1]}
	if err := s.SetSections(next[:1]); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSections(next); err != nil {
		t.Fatal(err)
	}
	if s.IsOpen("a") || s.IsOpen("b") || !s.IsOpen("new") {
		t.Errorf("state: a %v b %v new %v", s.IsOpen("a"), s.IsOpen("b"), s.IsOpen("new"))
	}
}

func TestSectionsKeepTheTitleLineInPlaceWhenFolding(t *testing.T) {
	sections := []Section{
		{ID: "a", Title: "Alpha", Lines: sectionLines(30, "alpha")},
		{ID: "b", Title: "Beta", Lines: sectionLines(30, "beta")},
		{ID: "c", Title: "Gamma", Lines: sectionLines(3, "gamma")},
	}
	for _, width := range []int{40, 14} {
		s := newSections(t, sections...)
		draw(s, width, 10)
		s.Update(press("end"))
		lines, targets := draw(s, width, 10)
		row := sectionRow(t, lines, "Gamma")
		for range 2 {
			if !sectionClick(s, targets, 1, row) {
				t.Fatalf("no click at row %d:\n%s", row, strings.Join(lines, "\n"))
			}
			lines, targets = draw(s, width, 10)
			if got := sectionRow(t, lines, "Gamma"); got != row {
				t.Errorf("width %d: title moved from row %d to %d:\n%s", width, row, got, strings.Join(lines, "\n"))
			}
		}
	}
}

func TestSectionsScrollLongContentAndMarkTitlesInView(t *testing.T) {
	s := newSections(t, Section{ID: "a", Title: "Alpha", Lines: sectionLines(12, "alpha")},
		Section{ID: "b", Title: "Beta", Note: "3", Lines: sectionLines(3, "beta")})
	draw(s, 30, 8)
	seen := map[string]bool{}
	for range 30 {
		lines, _ := draw(s, 30, 8)
		for _, l := range lines {
			seen[strings.TrimSpace(ansi.Cut(l, 0, 29))] = true // without the scroll bar
		}
		if !s.Update(press("down")) {
			break
		}
	}
	for _, want := range []string{"alpha 12", "beta 3"} {
		if !seen[want] {
			t.Errorf("%q never showed", want)
		}
	}
	if s.Current() != "b" {
		t.Errorf("current %q after scrolling down", s.Current())
	}
	for range 40 {
		draw(s, 30, 8)
		if !s.Update(press("up")) {
			break
		}
	}
	lines, _ := draw(s, 30, 8)
	if s.Current() != "a" || !strings.Contains(strings.Join(lines, "\n"), "Alpha") {
		t.Errorf("up did not lead back: %q\n%s", s.Current(), strings.Join(lines, "\n"))
	}
	s.Wheel(10)
	lines, _ = draw(s, 30, 8)
	if !strings.Contains(strings.Join(lines, "\n"), "beta 3") {
		t.Error("the wheel did not reach the end")
	}
}

func TestSectionsSelectTextButNotTitles(t *testing.T) {
	s := newSections(t, Section{ID: "a", Title: "Alpha", Lines: []string{"\x1b[1mbold\x1b[0m words that wrap in a narrow window"}})
	lines, targets := draw(s, 24, 12)
	first := sectionRow(t, lines, "bold")
	var sel TextSelection
	m := NewMouseMap(targets, true, nil)
	sel.Mouse(m, tea.MouseClickMsg{X: 4, Y: first, Button: tea.MouseLeft})
	if !sel.Holds() {
		t.Fatal("a press on text is not held")
	}
	sel.Mouse(m, tea.MouseMotionMsg{X: 23, Y: first + 3, Button: tea.MouseLeft})
	text, ok := sel.Mouse(m, tea.MouseReleaseMsg{X: 23, Y: first + 3, Button: tea.MouseLeft})
	if !ok || text != "bold words that wrap in a narrow window" {
		t.Errorf("selected %q %v", text, ok)
	}
	sel.Clear()
	sel.Mouse(m, tea.MouseClickMsg{X: 4, Y: sectionRow(t, lines, "Alpha"), Button: tea.MouseLeft})
	if sel.Holds() {
		t.Error("a press on a title line starts a selection")
	}
}

func TestSectionsFitEverySizeAndProfile(t *testing.T) {
	set := exampleSet(t)
	sections := append(releases(), Section{ID: "c", Title: "A very long title that does not fit", Note: "12", Lines: sectionLines(12, "long line of text")})
	for _, profile := range []ColorProfile{ProfileNone, ProfileMono, ProfileANSI16, ProfileANSI256, ProfileTrueColor} {
		st := resolve(t, set, ThemeTerminal, profile, nil)
		for _, size := range [][2]int{{80, 24}, {40, 8}, {16, 4}, {9, 2}, {1, 1}, {0, 0}} {
			s := newSections(t, sections...)
			view, targets := s.View(st, size[0], size[1])
			lines := strings.Split(view, "\n")
			if size[1] > 0 && len(lines) != size[1] {
				t.Errorf("%v %v: %d lines", profile, size, len(lines))
			}
			for _, l := range lines {
				if w := ansi.StringWidth(l); w > size[0] {
					t.Errorf("%v %v: line %d wide: %q", profile, size, w, ansi.Strip(l))
				}
			}
			for _, tg := range targets {
				if tg.Rect.Y+tg.Rect.Height > size[1] || tg.Rect.X+tg.Rect.Width > size[0] {
					t.Errorf("%v %v: target outside %+v", profile, size, tg.Rect)
				}
			}
		}
	}
}

func TestSectionsRejectWhatCannotWork(t *testing.T) {
	s := newSections(t, releases()...)
	for _, bad := range [][]Section{{{Title: "x"}}, {{ID: "a\x1b", Title: "x"}}, {{ID: "a"}, {ID: "a"}}} {
		if s.SetSections(bad) == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
	if !s.IsOpen("a") {
		t.Error("a rejected call replaced the sections")
	}
	keys, _ := NewKeymap(sampleActions(), CharsetUnicode)
	if _, err := NewSections(SectionsSpec{}, keys, newTranslator(t, i18n.English, nil, keys)); err == nil {
		t.Error("sections without keys accepted")
	}
}

func TestCollapsibleStandsAlone(t *testing.T) {
	c, err := NewCollapsible(Section{ID: "note", Title: "Notice", Closed: true, Lines: []string{"Restart the service."}})
	if err != nil {
		t.Fatal(err)
	}
	lines, targets := c.Rows(Styles{}, 30, true)
	if len(lines) != 1 || c.Open() {
		t.Fatalf("closed: %q", lines)
	}
	r := NewMouseMap(targets, true, nil).Handle(tea.MouseClickMsg{X: 3, Y: 0, Button: tea.MouseLeft})
	if !c.Click(r) || !c.Open() {
		t.Fatal("click did not open")
	}
	if err := c.SetSection(Section{ID: "note", Title: "Notice", Closed: true, Lines: []string{"New."}}); err != nil {
		t.Fatal(err)
	}
	if lines, _ = c.Rows(Styles{}, 30, false); !c.Open() || len(lines) != 2 {
		t.Errorf("state lost: %q", lines)
	}
	c.Toggle()
	if c.Open() {
		t.Error("toggle did not close")
	}
}
