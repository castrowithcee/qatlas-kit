package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// The window: the picker opens over the screen, asks for the values and leaves the finished line, which nothing
// runs.
func TestSnippetsWindowChoosesAsksAndKeepsTheLine(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.openArea("pickers")
	m.openSnippets()
	if topOf(m) == "" {
		t.Fatalf("did not open: %v", m.message)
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
	if m.message == nil || !strings.Contains(m.message.Text, "greet") {
		t.Fatalf("message %+v", m.message)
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
