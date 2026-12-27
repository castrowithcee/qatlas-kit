package snippetpick

import (
	"embed"
	"io/fs"
)

//go:embed help
var helpFiles embed.FS

// HelpPages are the Markdown help pages of the picker and of the form for snippets and scripts, in English and
// German, as the topic "snippets" of a page tree for package helppages: the root holds the folder "snippets"
// and nothing else. The page of the picker carries the screen ID ScreenID and that of the form SaveScreenID.
// They name the keys of tui.ActionBack and tui.ActionSave by placeholder. An application hands them to
// tui.HelpSpec.Pages beside its own pages.
func HelpPages() fs.FS {
	pages, err := fs.Sub(helpFiles, "help")
	if err != nil {
		panic(err) // the directory is embedded above, so it exists
	}
	return pages
}

// The screen IDs of the pages of HelpPages, for tui.Help.OpenScreen.
const (
	ScreenID     = "snippets"
	SaveScreenID = "snippets/save"
)
