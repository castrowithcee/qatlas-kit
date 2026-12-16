package main

import "testing"

func TestViewsDocumentsByKeyAndClick(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("views"), "Sample configuration")
	clickOn(t, term, "Documents", "shed: /beds/east/plan.txt")
	act(t, term, "\t", "all tabs")
	// By key: next, then close, which asks because the document is changed.
	act(t, term, "\x1b[C", "shed: /beds/south/plan.txt")
	act(t, term, "\x1d", "without saving?")
	act(t, term, "n", "Cancelled")
	expect(t, term, "shed: /beds/south/plan.txt")
	act(t, term, "\x1d", "without saving?")
	act(t, term, "y", "shed: /beds")
	gone(t, term, "south")
	// The choice of all tabs filters as typed and opens one the line hides.
	act(t, term, "\x1bOR", "Type to search")
	act(t, term, "week-07", "barn: journal")
	act(t, term, "\r", "barn: /journal/week-07.txt")
	// By click: the counter opens the choice, and a second click on a row opens its tab.
	clickOn(t, term, "‹+", "Type to search")
	act(t, term, "basil", "greenhouse: seeds")
	act(t, term, "\r", "greenhouse: /seeds/basil.txt")
}
