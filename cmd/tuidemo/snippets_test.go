package main

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// The window: the picker opens over the screen, asks for the values and leaves the finished line, which nothing
// runs.
func TestSnippetsWindowChoosesAsksAndKeepsTheLine(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.openArea("pickers")
	m.openSnippets()
	if topOf(m) == "" {
		t.Fatalf("did not open: %v", m.toast)
	}
	type_ := func(s string) {
		for _, r := range s {
			m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
	type_("greet")
	pressKey(m, "enter")
	type_("Ada")
	pressKey(m, "enter")
	type_("Lyon")
	pressKey(m, "enter")
	if topOf(m) != "" {
		t.Fatalf("the window stays open: %q", topOf(m))
	}
	if want := "echo hello 'Ada' from 'Lyon'"; m.snippet != want {
		t.Fatalf("line %q, want %q", m.snippet, want)
	}
	if m.toast.Text == "" || !strings.Contains(m.toast.Text, "greet") {
		t.Fatalf("message %+v", m.toast)
	}
}

// The page of the values: a choice by click, one by key, and an earlier value changed before the line is taken.
func TestSnippetsWindowTakesValuesOnOnePage(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.openArea("pickers")
	m.openSnippets()
	for _, r := range "plan" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	pressKey(m, "enter")
	m.refresh()
	screen := func() string { return ansi.Strip(m.View().Content) }
	at := func(word string) (x, y int) {
		t.Helper()
		for y, l := range strings.Split(screen(), "\n") {
			if i := strings.Index(l, word); i >= 0 {
				return ansi.StringWidth(l[:i]), y
			}
		}
		t.Fatalf("no %q in\n%s", word, screen())
		return 0, 0
	}
	x, y := at("roses")
	m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	at("echo 'monday' 'roses' '5' min 'hose'")
	pressKey(m, "enter")
	pressKeys(m, tea.KeyDown, tea.KeyRight, tea.KeyEnter)
	at("'roses' '10' min")
	for range 5 {
		pressKey(m, "enter")
	}
	at("sort plan.txt | head -n '3'") // the finished line follows the focus, and the fields scroll
	for range 7 {
		pressKeys(m, tea.KeyUp)
	}
	m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	at("echo 'mondays' 'roses'")
	for range 8 {
		if topOf(m) != "" {
			pressKey(m, "enter")
		}
	}
	if topOf(m) != "" || !strings.Contains(m.snippet, "echo 'mondays' 'roses' '10' min 'hose'") {
		t.Fatalf("line %q, top %q", m.snippet, topOf(m))
	}
}

func TestSnippetsWindowCancelsWithEsc(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.openArea("pickers")
	m.openSnippets()
	pressKey(m, "esc")
	if topOf(m) != "" || m.snippet != "" {
		t.Fatalf("top %q, line %q", topOf(m), m.snippet)
	}
}

// The shell: the list stands under the input line, the words start the filter, and the line chosen is printed
// once enter is pressed on it a second time.
func TestSnippetsShellFiltersChoosesAndPrintsTheLine(t *testing.T) {
	term := startProgram(t, "-icons none snippets count", t.TempDir())
	expect(t, term, "count-lines")
	if onScreen(term.Output(), "greet") {
		t.Fatal("the words do not filter")
	}
	act(t, term, "\r", "$ wc -l 'harvest.log' 'notes.txt' 'scratch.tmp'")
	if onScreen(term.Output(), "Line:") {
		t.Fatal("printed before the line was taken")
	}
	send(t, term, "\r")
	expect(t, term, "Line: wc -l 'harvest.log' 'notes.txt' 'scratch.tmp'")
	if code, err := term.Wait(wait); err != nil || code != 0 {
		t.Fatalf("the program ended with %d, %v: %q", code, err, term.Output())
	}
}

// The page of the values under the input line scrolls, with the finished line and the field with the focus on it.
func TestSnippetsShellScrollsTheValues(t *testing.T) {
	term := startProgram(t, "-icons none snippets plan", t.TempDir())
	expect(t, term, "plan-week")
	act(t, term, "\r", "> day")
	if onScreen(term.Output(), "  phone") {
		t.Fatal("every value fits, so nothing scrolls")
	}
	for _, name := range []string{"bed", "minutes", "tool", "helper", "note", "phone", "lines"} {
		act(t, term, "\r", "> "+name)
	}
	if !onScreen(term.Output(), "sort plan.txt | head -n '3'") {
		t.Fatal("the finished line does not show the focused value")
	}
	act(t, term, "\r", "Edit the line")
	send(t, term, keyEsc)
	expect(t, term, "Cancelled")
}

func TestSnippetsShellCancelPrintsNoLine(t *testing.T) {
	term := startProgram(t, "-icons none snippets", t.TempDir())
	expect(t, term, "show-tail")
	send(t, term, keyEsc)
	expect(t, term, "Cancelled")
	if code, err := term.Wait(wait); err != nil || code != 0 {
		t.Fatalf("the program ended with %d, %v", code, err)
	}
	if onScreen(term.Output(), "Line:") || onScreen(term.Output(), "show-tail") {
		t.Fatal("the list or a line stays")
	}
}

// The sources: a filter narrows the list, a missing script is explained, and a content of others is shown before it is
// given. The folder of the sources goes with the program.
func TestSnippetsWindowShowsSourcesAndAsksForForeignOnes(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.openArea("pickers")
	m.openSnippets()
	m.refresh()
	screen := func() string { return ansi.Strip(m.View().Content) }
	sees := func(words ...string) {
		t.Helper()
		for _, w := range words {
			if !strings.Contains(screen(), w) {
				t.Fatalf("no %q in\n%s", w, screen())
			}
		}
	}
	sees("Source: all", "Tag: all", "System:", "Garden team (team)", "water a bed", "Found by search only: 4.")
	for _, r := range "old" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	sees("script missing: report.sh")
	pressKey(m, "enter")
	sees("does not hold the script")
	pressKey(m, "esc")
	for _, r := range "forecast" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	pressKey(m, "enter")
	m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	pressKey(m, "enter")
	sees("Use forecast from Weather (weather)?", "echo sunny in {{place}}")
	pressKey(m, "y")
	if m.snippet != "echo sunny in 'x'" || topOf(m) != "" {
		t.Fatalf("line %q, top %q", m.snippet, topOf(m))
	}
	dir := m.sources.dir
	m.sources.remove()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("the folder stays")
	}
}
