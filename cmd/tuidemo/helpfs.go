package main

import (
	"embed"
	"io/fs"

	"github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetmanage"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetpick"
)

//go:embed help
var helpFiles embed.FS

// helpPages is the Markdown help of the workbench, a topic per folder, and the topic of the doctor view that
// package doctorview brings; see package helppages.
func helpPages() fs.FS {
	pages, err := fs.Sub(helpFiles, "help")
	if err != nil {
		panic(err) // the directory is embedded above, so it exists
	}
	return topics{pages, doctorview.HelpPages(), snippetpick.HelpPages(), snippetmanage.HelpPages()}
}

// topics lists the topic folders of several page trees as one tree; package helppages reads the root and
// the folder of each topic only, so a topic belongs to the first tree that has it.
type topics []fs.FS

func (t topics) Open(name string) (fs.File, error) {
	for _, tree := range t {
		if f, err := tree.Open(name); err == nil && name != "." {
			return f, nil
		}
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

func (t topics) ReadDir(name string) ([]fs.DirEntry, error) {
	var all []fs.DirEntry
	for _, tree := range t {
		entries, err := fs.ReadDir(tree, name)
		if err == nil && name != "." {
			return entries, nil
		}
		all = append(all, entries...)
	}
	if name != "." {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	return all, nil
}
