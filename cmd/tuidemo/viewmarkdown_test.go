package main

import "testing"

func TestViewsMarkdownFormatsAndOnlyReportsAnOpenedLink(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("views"), "Sample configuration")
	clickOn(t, term, "Markdown", "Garden notes")
	gone(t, term, "**watered**")
	act(t, term, "\t", "Order seeds")
	act(t, term, ">", "Open link 1/")
	act(t, term, "\r", "Link not opened:")
}
