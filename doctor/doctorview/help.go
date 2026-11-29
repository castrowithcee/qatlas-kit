package doctorview

import (
	"embed"
	"io/fs"
)

//go:embed help
var helpFiles embed.FS

// HelpPages are the Markdown help pages of the view, in English and German, as the topic "doctor" of a page
// tree for package helppages: the root holds the folder "doctor" and nothing else. The page of the view
// carries the screen ID ScreenID. An application hands them to tui.HelpSpec.Pages beside its own pages.
func HelpPages() fs.FS {
	pages, err := fs.Sub(helpFiles, "help")
	if err != nil {
		panic(err) // the directory is embedded above, so it exists
	}
	return pages
}

// ScreenID is the screen ID the first page of HelpPages carries, for tui.Help.OpenScreen.
const ScreenID = "doctor"
