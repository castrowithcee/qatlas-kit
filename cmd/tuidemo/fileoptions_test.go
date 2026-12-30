package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// filesPage opens the file browser over the sample folder with the focus on its rows.
func filesPage(t *testing.T) (*model, *filesBlock) {
	t.Helper()
	m := testModel(t, uiprefs.IconsNone)
	m.openArea("pickers")
	m.tabs["pickers"] = "files"
	m.zone = tui.ZoneRows
	m.refresh()
	return m, m.live().(*filesBlock)
}

func pressKey(m *model, key string) {
	msg := tea.KeyPressMsg{Code: rune(key[0]), Text: key}
	switch key {
	case "space":
		msg = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "enter":
		msg = tea.KeyPressMsg{Code: tea.KeyEnter}
	case "down":
		msg = tea.KeyPressMsg{Code: tea.KeyDown}
	case "esc":
		msg = tea.KeyPressMsg{Code: tea.KeyEscape}
	}
	m.Update(msg)
}

// markFile moves the mark to the entry name.
func markFile(t *testing.T, m *model, b *filesBlock, name string) {
	t.Helper()
	b.browser.Act(actFirst)
	for range 20 {
		if e, ok := b.browser.Selected(); ok && e.Name == name {
			m.refresh()
			return
		}
		pressKey(m, "down")
	}
	t.Fatalf("%q is not listed in\n%s", name, m.view)
}

func picked(b *filesBlock) string {
	var out []string
	for _, p := range b.browser.Selection() {
		out = append(out, strings.Join(p, "/"))
	}
	return strings.Join(out, " ")
}

// Each option acts by its key and by a click on its control, which both end in the same state.
func TestFilesOptionsActByKeyAndByClick(t *testing.T) {
	m, b := filesPage(t)
	state := func() []any {
		return []any{b.browser.Sort(), b.browser.ShowsHidden(), b.browser.SelectionCount(), strings.Contains(m.view, "COLUMNS"), strings.Contains(m.view, "range from")}
	}
	for _, o := range []struct {
		key    string
		action tui.ActionID
	}{{"space", actToggle}, {"u", actFileUnselect}, {"v", actFileRange}, {"O", actFileSort}, {"Z", actFileReverse},
		{"A", actFileDirsFirst}, {".", actFileHidden}, {"K", actFileColumns}} {
		var after [2][]any
		for i, click := range []bool{false, true} {
			m, b = filesPage(t)
			if o.action == actFileUnselect {
				pressKey(m, "space")
			}
			before := state()
			if !click {
				pressKey(m, o.key)
			} else if !clickWhere(m, func(r tui.MouseResult) bool { return r.Action == o.action && r.Item != "" }) {
				t.Errorf("%s: no click target", o.action)
			}
			m.refresh()
			if after[i] = state(); slices.Equal(after[i], before) {
				t.Errorf("%s: click %v changes nothing", o.action, click)
			}
		}
		if !slices.Equal(after[0], after[1]) {
			t.Errorf("%s: key gives %v, click %v", o.action, after[0], after[1])
		}
	}
}

func TestFilesSelectionSpansFolders(t *testing.T) {
	m, b := filesPage(t)
	markFile(t, m, b, "notes.txt")
	pressKey(m, "space")
	markFile(t, m, b, "seeds")
	pressKey(m, "enter")
	pressKey(m, "v")
	pressKey(m, "down")
	pressKey(m, "v")
	pressKey(m, "esc")
	if got := picked(b); got != "notes.txt seeds/basil.txt seeds/thyme.txt" || !strings.Contains(m.view, "3 selected") {
		t.Errorf("selection = %q\n%s", got, m.view)
	}
	for _, want := range []string{"[x] M notes.txt", "[ ]   seeds/"} {
		if !strings.Contains(m.view, want) {
			t.Errorf("no %q in\n%s", want, m.view)
		}
	}
	if strings.Contains(m.view, ".draft.txt") {
		t.Error("the hidden file shows")
	}
}

// partsModel opens the invented large folder with the parts going to a channel.
func partsModel(t *testing.T) (*model, *filesBlock, chan filePart) {
	t.Helper()
	m, b := filesPage(t)
	ch := make(chan filePart, 2*archiveSize/archivePart)
	m.send = func(msg tea.Msg) {
		if p, ok := msg.(filePart); ok {
			ch <- p
		}
	}
	b.run(m, b.browser.Load([]string{archiveDir}))
	return m, b, ch
}

func nextPart(t *testing.T, ch chan filePart) filePart {
	t.Helper()
	select {
	case p := <-ch:
		return p
	case <-time.After(10 * time.Second):
		t.Fatal("no part comes")
		return filePart{}
	}
}

func TestFilesLoadTheArchiveInParts(t *testing.T) {
	m, b, ch := partsModel(t)
	m.Update(nextPart(t, ch))
	if !b.browser.Loading() || !strings.Contains(m.view, "Loading… 1000 so far") {
		t.Fatalf("the first part does not show:\n%s", m.view)
	}
	// The list works while more comes in, and the mark stays.
	pressKey(m, "down")
	pressKey(m, "space")
	marked, _ := b.browser.Selected()
	for n := archivePart; ; n += archivePart {
		p := nextPart(t, ch)
		m.Update(p)
		if p.end {
			if n+archivePart != archiveSize {
				t.Errorf("the end comes after %d entries", n+archivePart)
			}
			break
		}
	}
	if e, _ := b.browser.Selected(); b.browser.Loading() || e.Name != marked.Name || picked(b) != archiveDir+"/"+marked.Name {
		t.Errorf("loading %v, marked %q, want %q, selected %q", b.browser.Loading(), e.Name, marked.Name, picked(b))
	}
	// A search there finds the invented names, up to the limit.
	typeInto(m, b, "*00007")
	if m.refresh(); !strings.Contains(m.view, "harvest-00007.") {
		t.Errorf("the search finds nothing:\n%s", m.view)
	}
}

func TestFilesDropPartsOfAFolderLeft(t *testing.T) {
	m, b, ch := partsModel(t)
	late := nextPart(t, ch)
	pressKey(m, "esc")
	if len(b.browser.Dir()) != 0 || b.stopLoad != nil {
		t.Fatalf("dir %q, still loading %v", b.browser.Dir(), b.stopLoad != nil)
	}
	late.end = true
	if m.Update(late); strings.Contains(m.view, "harvest-") || !strings.Contains(m.view, "notes.txt") {
		t.Errorf("a late part shows:\n%s", m.view)
	}
}

// The link inside opens as a folder; the one outside does not, neither where its target exists nor by a request
// made up for it.
func TestFilesOpenOnlyLinksBelowTheRoot(t *testing.T) {
	m, b := filesPage(t)
	if _, err := os.Readlink(filepath.Join(b.root, linkInside)); err != nil {
		t.Skipf("no links here: %v", err)
	}
	markFile(t, m, b, linkInside)
	pressKey(m, "enter")
	if !slices.Equal(b.browser.Dir(), []string{linkInside}) || !strings.Contains(m.view, "pot-1.txt") {
		t.Errorf("the inner link does not open:\n%s", m.view)
	}
	pressKey(m, "esc")

	closed := func(step string) {
		t.Helper()
		markFile(t, m, b, linkOutside)
		for _, key := range []string{"enter", "g"} {
			m.toast = tui.Toast{}
			pressKey(m, key)
			if len(b.browser.Dir()) != 0 || b.chosen != "" || m.toast.Text == "" || m.toast.Kind != tui.MessageWarning || !strings.Contains(m.view, "stays closed") {
				t.Errorf("%s, %s: dir %q, chosen %q, message %+v", step, key, b.browser.Dir(), b.chosen, m.toast)
			}
		}
	}
	closed("missing target")
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "private.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(b.root, linkOutside)
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	b.run(m, b.browser.Load(nil))
	closed("real folder outside")
	b.run(m, b.browser.Load([]string{linkOutside}))
	if m.refresh(); strings.Contains(m.view, "private.txt") || !strings.Contains(m.view, "Could not read this folder") {
		t.Errorf("the folder outside is read:\n%s", m.view)
	}
}

// A folder that takes no links still serves the browser.
func TestSampleFolderWorksWithoutLinks(t *testing.T) {
	root := filepath.Join(t.TempDir(), "missing")
	newSampleLinks(root) // both links fail here, as on a system that allows none
	m, b := filesPage(t)
	_, _ = os.Remove(filepath.Join(b.root, linkInside)), os.Remove(filepath.Join(b.root, linkOutside))
	b.run(m, b.browser.Load(nil))
	if m.refresh(); !strings.Contains(m.view, "notes.txt") || strings.Contains(m.view, linkInside) {
		t.Errorf("view:\n%s", m.view)
	}
}

// The switch moves the options below, above and into a bar of the block, where a click acts as below.
func TestFilesMoveTheOptionsBar(t *testing.T) {
	m, b := filesPage(t)
	row := func(text string) int {
		return slices.IndexFunc(strings.Split(m.view, "\n"), func(l string) bool { return strings.Contains(l, text) })
	}
	for _, want := range []struct {
		place  tui.FileOptionsPlace
		option string
		above  bool
	}{{tui.FileOptionsBelow, "hidden entries", false}, {tui.FileOptionsAbove, "hidden entries", true},
		{tui.FileOptionsNone, "<hidden entries>", true}, {tui.FileOptionsBelow, "hidden entries", false}} {
		m.refresh()
		if b.options != want.place || (row(want.option) < row("notes.txt")) != want.above || row(want.option) < 0 {
			t.Fatalf("place %d, want %d:\n%s", b.options, want.place, m.view)
		}
		shown := b.browser.ShowsHidden()
		if !clickWhere(m, func(r tui.MouseResult) bool { return r.Action == actFileHidden && r.Item != "" }) || b.browser.ShowsHidden() == shown {
			t.Errorf("place %d: the click does not switch", want.place)
		}
		pressKey(m, "B")
	}
}
