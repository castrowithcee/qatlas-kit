package main

import "testing"

func TestViewsFormattedTicksAndSwitches(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("views"), "Sample configuration")
	clickOn(t, term, "Formatted", "[ ] Order seeds")
	gone(t, term, "**east bed**")
	clickOn(t, term, "[ ] Order seeds", "[x] Order seeds")
	gone(t, term, "- [x]") // the box shows no source
	expect(t, term, "modified")
	act(t, term, "\x1bm", "**east bed**") // alt+m
	act(t, term, keyCtrlS, "Saved in memory")
}
