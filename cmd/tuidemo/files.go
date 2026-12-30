package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// filesBlock is a FileBrowser, as a list or a tree, with every option on over the sample folder in the temporary directory of the
// program. The browser reads no file system: this block lists a folder when it asks, below root and nowhere
// else, also where a link leads out of it.
type filesBlock struct {
	browser *tui.FileBrowser
	model   *model
	root    string
	chosen  string // the last file taken, as a "/" path below the root
	note    tui.TextID
	plain   bool
	cancel  context.CancelFunc // the search that runs, nil for none
	// stopLoad ends the parts of a folder that still come in, nil for none.
	stopLoad context.CancelFunc
	// options is where the browser draws the bar of its options; with none the block draws its own.
	options tui.FileOptionsPlace
}

// fileBarItem is the target item of a control of the block's own bar.
const fileBarItem = "demo.file.bar"

// pickBlocks are the tabs that list the sample folder: one folder at a time and as a tree, which starts one
// folder down so that ".." has somewhere to lead.
func pickBlocks(m *model) (map[tui.TabID]block, error) {
	files, err := newFilesBlock(m, "pickers", "files", nil, textNotePickFiles, nil, false)
	if err != nil {
		return nil, err
	}
	tree, err := newFilesBlock(m, "pickers", "tree", &tui.FileTree{}, textNotePickTree, []string{"beds"}, false)
	if err != nil {
		return nil, err
	}
	return map[tui.TabID]block{"files": files, "tree": tree}, nil
}

// newFilesBlock is the block of the tab of area, showing tree when that is not nil, with the folder dir listed. A
// plain one lists files only: no ticks, no marks of a state and no buttons.
func newFilesBlock(m *model, area tui.AreaID, tab tui.TabID, tree *tui.FileTree, note tui.TextID, dir []string, plain bool) (*filesBlock, error) {
	k := tui.FileBrowserKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst, Last: actLast,
		Left: actLeft, Right: actRight, Enter: actEnter, Search: actSearch, Back: actBack,
		Toggle: actToggle, Range: actFileRange, Unselect: actFileUnselect, Sort: actFileSort, Reverse: actFileReverse,
		DirsFirst: actFileDirsFirst, Hidden: actFileHidden, Columns: actFileColumns}
	spec := tui.FileBrowserSpec{Keys: k, RootLabel: m.text.Lookup(textFileRoot),
		Actions: []tui.FormButton{{Action: actTake, Label: textFileTake, Primary: true},
			{Action: actClear, Label: textFileClear}},
		// The tree shows the other look of the marks.
		Select: true, Marks: true, MarksRight: tree != nil, MarkNames: tree != nil, Hidden: tui.FileHiddenOff,
		Sort:    tui.FileSort{By: tui.FileSortName, DirsFirst: true},
		Columns: &tui.FileColumns{Size: true, Modified: true, Rights: true}, Tree: tree}
	if plain {
		spec.Actions, spec.Select, spec.Marks = nil, false, false
		spec.Keys.Range, spec.Keys.Unselect, spec.Keys.Toggle, spec.Keys.Columns = "", "", "", ""
		spec.Columns = nil
		spec.RootLabel = papersDir
	}
	br, err := tui.NewFileBrowser(spec, m.tabKeys(area, tab), m.text)
	if err != nil {
		return nil, err
	}
	b := &filesBlock{browser: br, model: m, root: m.root, note: note, plain: plain}
	if b.root != "" {
		if plain {
			b.root = filepath.Join(b.root, papersDir) // esc leaves the tab instead of going up
		}
		b.run(m, br.Load(dir))
	}
	return b, nil
}

// below joins the name parts of a folder below the root and refuses a result that leaves it.
func below(root string, parts []string) (string, error) {
	if len(parts) == 0 {
		return root, nil
	}
	rel := filepath.Join(parts...)
	if !filepath.IsLocal(rel) {
		return "", errors.New("the folder is outside the sample folder")
	}
	return filepath.Join(root, rel), nil
}

// list answers a request of the browser with the entries of the folder, or the reason it cannot be read. It
// reads through an os.Root, which follows a link only as long as it stays below the root, so a folder behind a
// link is checked again at every request.
func (b *filesBlock) list(m *model, load tui.FileLoad) {
	if isArchive(load.Dir) {
		b.listArchive(m, load)
		return
	}
	entries, err := b.read(load.Dir)
	if err != nil {
		b.browser.SetError(load, err)
		return
	}
	_, _ = b.browser.SetEntries(load, entries) // an entry it refuses shows as the failed folder
}

func (b *filesBlock) read(dir []string) ([]tui.FileEntry, error) {
	if _, err := below(b.root, dir); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(b.root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	at := path.Join(append([]string{"."}, dir...)...)
	des, err := fs.ReadDir(root.FS(), at)
	if err != nil {
		return nil, err
	}
	var entries []tui.FileEntry
	for _, de := range des {
		info, ierr := de.Info()
		e := tui.FileEntry{Name: de.Name(), Size: -1, Unreadable: ierr != nil}
		switch {
		case de.IsDir():
			e.Kind = tui.FileDir
		case de.Type()&fs.ModeSymlink != 0:
			e.Kind = tui.FileLink
			e.LinkTarget, _ = root.Readlink(path.Join(at, e.Name))
			to, err := root.Stat(path.Join(at, e.Name))
			e.OpenLink = err == nil && to.IsDir()
		case ierr == nil:
			e.Size = info.Size()
		}
		if ierr == nil {
			e.Modified = info.ModTime()
		}
		e.Mark = sampleMarks[path.Join(at, e.Name)]
		sampleRights(&e)
		entries = append(entries, e)
	}
	if len(dir) == 0 && !b.plain {
		e := tui.FileEntry{Name: archiveDir, Kind: tui.FileDir, Modified: sampleToday()}
		sampleRights(&e)
		entries = append(entries, e)
	}
	return entries, nil
}

// opens reports what a link leads to: whether it is a folder, or an error for a target that is missing or not
// below the root.
func (b *filesBlock) opens(parts []string) (dir bool, err error) {
	root, err := os.OpenRoot(b.root)
	if err != nil {
		return false, err
	}
	defer func() { _ = root.Close() }()
	info, err := root.Stat(filepath.Join(parts...))
	return err == nil && info.IsDir(), err
}

// fetch answers load. The parts that still come in stop when the archive is asked for again or another folder
// is shown; a folder opened beside them in a tree leaves them running.
func (b *filesBlock) fetch(m *model, load tui.FileLoad) {
	if b.stopLoad != nil && (isArchive(load.Dir) || slices.Equal(load.Dir, b.browser.Dir())) {
		b.stopLoad()
		b.stopLoad = nil
	}
	b.list(m, load)
}

// run does what the browser asked: list a folder, search below it, take the marked file, or forget the chosen
// one.
func (b *filesBlock) run(m *model, res tui.FileResult) {
	if res.Load != nil {
		b.fetch(m, *res.Load)
	}
	if res.More != nil {
		for _, load := range res.More.Loads {
			b.fetch(m, load)
		}
	}
	if res.Up {
		// The browser never goes above the root by itself, and neither does this block.
		if dir := b.browser.Dir(); len(dir) > 0 {
			b.run(m, b.browser.Load(dir[:len(dir)-1]))
		} else {
			m.say(tui.MessageWarning, m.text.Lookup(textFileTop))
		}
		return
	}
	if res.Search != nil {
		b.search(m, *res.Search)
	}
	if !b.browser.Searching() {
		b.stopSearch()
	}
	a := res.Action
	if a != nil && a.Action == actClear {
		b.chosen = ""
		return
	}
	if a == nil || (a.Action != actEnter && a.Action != actTake) {
		return
	}
	if _, gone := b.browser.Vanished(); gone || !a.HasEntry || a.Entry.Kind == tui.FileDir {
		m.say(tui.MessageWarning, m.text.Lookup(textFileNeedFile))
		return
	}
	parts := append(slices.Clone(a.Dir), a.Entry.Name)
	if _, err := below(b.root, parts); err != nil {
		m.say(tui.MessageError, err.Error())
		return
	}
	if a.Entry.Kind == tui.FileLink {
		dir, err := b.opens(parts)
		if err != nil || dir {
			text := m.text.Lookup(textFileNeedFile)
			if err != nil {
				text = m.text.Lookup(textFileLinkOut, tui.Escape(a.Entry.Name))
			}
			m.say(tui.MessageWarning, text)
			return
		}
	}
	b.chosen = path.Join(parts...)
	m.say(tui.MessageResult, m.text.Lookup(textFileChosenMsg, tui.Escape(b.chosen)))
}

func (b *filesBlock) zones() []tui.FocusZone             { return []tui.FocusZone{tui.ZoneRows} }
func (b *filesBlock) focus(zone tui.FocusZone)           { b.browser.SetFocused(zone == tui.ZoneRows) }
func (b *filesBlock) input(tui.FocusZone) tui.InputFocus { return b.browser.Input() }
func (b *filesBlock) wheel(res tui.MouseResult) {
	if res.Zone == tui.ZoneRows {
		b.browser.Wheel(res.WheelSteps)
	}
}
func (b *filesBlock) hints(tui.FocusZone) []tui.Hint {
	hints := b.browser.Hints()
	if !b.plain {
		hints = append(hints, tui.Hint{Action: actFileBar, Label: textFileBar})
	}
	return hints
}

func (b *filesBlock) paste(text string) {
	if !b.browser.Paste(text) {
		return
	}
	var res tui.FileResult
	if s, ok := b.browser.TakeSearch(); ok {
		res.Search = &s
	}
	b.run(b.model, res)
}

func (b *filesBlock) key(m *model, msg tea.KeyPressMsg) bool {
	res, handled := b.browser.Update(msg)
	b.run(m, res)
	return handled
}

func (b *filesBlock) click(m *model, res tui.MouseResult) {
	var r tui.FileResult
	if res.Item == fileBarItem {
		r, _ = b.browser.ActOption(res.Action)
	} else {
		r, _ = b.browser.Click(res)
	}
	b.run(m, r)
}

// act takes the file from anywhere, as the button or its key names it; the moves act only in the rows.
func (b *filesBlock) act(m *model, action tui.ActionID) bool {
	if action != actTake && m.zone != tui.ZoneRows {
		return false
	}
	if action == actFileBar {
		b.options = (b.options + 1) % (tui.FileOptionsNone + 1)
		return b.browser.SetOptionsPlace(b.options) == nil
	}
	res, handled := b.browser.Act(action)
	b.run(m, res)
	return handled
}

func (b *filesBlock) draw(m *model, room tui.Rect) ([]string, []tui.Target) {
	var lines []string
	if room.Height >= 16 {
		lines = append(m.paragraph(b.note, room.Width), "")
	}
	if !b.plain {
		chosen := m.text.Lookup(textNone)
		if b.chosen != "" {
			chosen = tui.Escape(b.chosen)
		}
		lines = append(lines, m.text.Lookup(textFileChosen, chosen))
	}
	var targets []tui.Target
	if b.options == tui.FileOptionsNone {
		bar, ts := b.ownBar(m, room.Width)
		targets = tui.OffsetTargets(ts, 0, len(lines))
		lines = append(lines, bar...)
	}
	view, ts := b.browser.View(m.styles, room.Width, max(room.Height-len(lines), 0))
	targets = append(targets, tui.OffsetTargets(ts, 0, len(lines))...)
	return append(lines, strings.Split(view, "\n")...), targets
}

// ownBar draws the options of the browser as buttons of the block, as an application with a look of its own does.
func (b *filesBlock) ownBar(m *model, width int) (lines []string, targets []tui.Target) {
	line, x := "", 0
	for _, o := range b.browser.Options() {
		text, style := o.Text, tui.StyleHint
		if o.Action != "" {
			text, style = "<"+text+">", tui.StyleText
		}
		if o.Switch && o.On {
			style = tui.StyleActive
		}
		text = m.styles.Truncate(text, width)
		w := lipgloss.Width(text)
		if x > 0 && x+1+w > width {
			lines, line, x = append(lines, line), "", 0
		}
		if x > 0 {
			line, x = line+" ", x+1
		}
		if o.Action != "" {
			targets = append(targets, tui.Target{Rect: tui.Rect{X: x, Y: len(lines), Width: w, Height: 1}, Zone: tui.ZoneRows,
				Action: o.Action, Item: fileBarItem})
		}
		line, x = line+m.styles.Render(style, text), x+w
	}
	return append(lines, line), targets
}
