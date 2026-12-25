package main

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// A field of the demo hands what it copies to the application, which takes it to the clipboard.
func TestCopyOfAFieldIsTaken(t *testing.T) {
	m := testModel(t, "unicode")
	for _, msg := range []tea.KeyPressMsg{{Code: ':', Text: ":"}, {Code: 'g', Text: "g"}, {Code: 'o', Text: "o"},
		{Code: 'a', Mod: tea.ModCtrl}, {Code: 'c', Mod: tea.ModCtrl}} {
		m.Update(msg)
	}
	if got := m.keys.Copied(); got != "go" {
		t.Fatalf("copied %q", got)
	}
	if _, ok := m.keys.TakeCopy(); ok {
		t.Error("the application did not take the copy")
	}
}
