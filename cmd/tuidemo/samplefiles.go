package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// sampleHidden is the file only the file browser offers, once its hidden entries show.
var sampleHidden = sampleFile{".draft.txt", "Ideas for next year.\n"}

// The links of the sample folder: linkInside leads to a folder of it, linkOutside beside it, to a place that
// does not exist, so no path typed elsewhere in the workbench reads a real folder through it.
const (
	linkInside  = "latest-bed"
	linkOutside = "elsewhere"
)

// newSampleLinks adds the links to the sample folder. A system that lets the program create none, such as
// Windows without the right to, goes without them.
func newSampleLinks(root string) {
	_ = os.Symlink(filepath.Join("beds", "pots"), filepath.Join(root, linkInside))
	_ = os.Symlink(filepath.Join("..", linkOutside), filepath.Join(root, linkOutside))
}

// sampleMarks are invented signs by the "/" path below the sample folder: M for a file changed since the last
// commit, A for a new one and ! for one that must not be written. A mark without a sign only dims the name.
var sampleMarks = map[string]tui.FileMark{
	"notes.txt":        {Sign: "M", Style: tui.StyleWarn},
	"seeds/basil.txt":  {Sign: "A", Style: tui.StyleOK},
	"seeds/tomato.txt": {Sign: "M", Style: tui.StyleWarn},
	"beds/east.txt":    {Sign: "!", Style: tui.StyleFail},
	"beds/pots":        {Style: tui.StyleHint},
}

// sampleRights gives an entry invented rights, owner and group, so they read the same on every system.
func sampleRights(e *tui.FileEntry) {
	e.Rights, e.Owner, e.Group = "rw-r--r--", "gardener", "garden"
	switch {
	case e.Kind != tui.FileRegular:
		e.Rights = "rwxr-xr-x"
	case e.Mark.Sign == "!":
		e.Rights, e.Owner, e.Group = "r--r--r--", "head-gardener", "staff"
	}
}

// archiveDir is an invented folder at the sample root with archiveSize entries, which exist in memory only. It
// comes in parts of archivePart, one every archiveEvery, as a slow disk or a remote host would give them.
const (
	archiveDir   = "yields"
	archiveSize  = 50_000
	archivePart  = 1_000
	archiveEvery = 40 * time.Millisecond
)

func isArchive(dir []string) bool { return len(dir) == 1 && dir[0] == archiveDir }

// archiveEntries are the entries from place from to to of the archive, in no order, as a file system gives them.
func archiveEntries(from, to int) []tui.FileEntry {
	out := make([]tui.FileEntry, 0, to-from)
	for i := from; i < to; i++ {
		// 7919 shares no factor with archiveSize, so every number comes exactly once.
		n := i * 7919 % archiveSize
		e := tui.FileEntry{Name: fmt.Sprintf("harvest-%05d.%s", n, []string{"csv", "txt", "log"}[n%3]), Size: int64(n*n%900_000 + 80),
			Modified: sampleToday().Add(-time.Duration(n) * 7 * time.Minute)}
		if n%40 == 0 {
			e.Mark = tui.FileMark{Sign: "M", Style: tui.StyleWarn}
		}
		sampleRights(&e)
		out = append(out, e)
	}
	return out
}

// filePart is one part of the archive for the block and the request that asked for it; end says it is the last.
type filePart struct {
	block   *filesBlock
	load    tui.FileLoad
	entries []tui.FileEntry
	end     bool
}

// listArchive sends the archive part by part until it is whole or the user left it.
func (b *filesBlock) listArchive(m *model, load tui.FileLoad) {
	ctx, cancel := context.WithCancel(context.Background())
	b.stopLoad = cancel
	send := m.send
	if send == nil {
		return
	}
	go func() {
		for from := 0; from < archiveSize; from += archivePart {
			select {
			case <-ctx.Done():
				return
			case <-time.After(archiveEvery):
			}
			to := min(from+archivePart, archiveSize)
			send(filePart{b, load, archiveEntries(from, to), to == archiveSize})
		}
	}()
}

// takePart hands a part to the browser, which drops one that comes after its folder was left.
func (b *filesBlock) takePart(p filePart) {
	if current, err := b.browser.AddEntries(p.load, p.entries); current && err == nil && p.end {
		b.browser.EndEntries(p.load)
	}
}
