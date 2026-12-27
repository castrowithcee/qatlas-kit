package snippetmanage

import (
	"embed"
	"io/fs"
)

//go:embed help
var helpFiles embed.FS

// HelpPages are the Markdown help pages of the panel, in English and German, as the topic "sources" of a page tree for
// package helppages: the root holds the folder "sources" and nothing else. The page carries the screen ID ScreenID and
// names the key of tui.ActionBack by placeholder. An application hands them to tui.HelpSpec.Pages beside its own pages.
func HelpPages() fs.FS {
	pages, err := fs.Sub(helpFiles, "help")
	if err != nil {
		panic(err) // the directory is embedded above, so it exists
	}
	return pages
}
