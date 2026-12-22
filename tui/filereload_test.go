package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// named are entries with these names; one that ends in "/" is a folder.
func named(names ...string) []FileEntry {
	var out []FileEntry
	for _, n := range names {
		name, dir := strings.CutSuffix(n, "/")
		e := FileEntry{Name: name, Size: 1}
		if dir {
			e.Kind = FileDir
		}
		out = append(out, e)
	}
	return out
}

// fileAnswers are the ways an application hands over a folder.
var fileAnswers = map[string]func(*FileBrowser, FileLoad, []FileEntry){
	"in one piece": func(b *FileBrowser, l FileLoad, e []FileEntry) { _, _ = b.SetEntries(l, e) },
	"in parts": func(b *FileBrowser, l FileLoad, e []FileEntry) {
		for i := range e {
			_, _ = b.AddEntries(l, e[i:i+1])
		}
		b.EndEntries(l)
	},
	"in parts and then whole": func(b *FileBrowser, l FileLoad, e []FileEntry) {
		_, _ = b.AddEntries(l, e[:len(e)/2])
		_, _ = b.SetEntries(l, e)
	},
}

func wantMark(t *testing.T, b *FileBrowser, name, vanished string) {
	t.Helper()
	e, _ := b.Selected()
	gone, ok := b.Vanished()
	if e.Name != name || gone.Name != vanished || ok != (vanished != "") {
		t.Errorf("marked %q, vanished %q %v, want %q and %q", e.Name, gone.Name, ok, name, vanished)
	}
}

// reloading is a browser on the second of entries whose shown folder is asked for again.
func reloading(t *testing.T, entries ...string) (*FileBrowser, FileLoad) {
	t.Helper()
	b := loaded(t, i18n.English, nil, named(entries...))
	b.Update(press("down"))
	return b, *b.Load(nil).Load
}

// The same keys act on the same entry without a reload and with an answer before any of them.
func TestFileBrowserReloadDoesNotChangeWhatKeysReach(t *testing.T) {
	keys := []string{"down", "down", "d"}
	for how, answer := range fileAnswers {
		for at := range len(keys) + 1 {
			for _, byKey := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s before key %d, reload key %v", how, at, byKey), func(t *testing.T) {
					b := loaded(t, i18n.English, nil, named("a", "b", "c", "d"))
					var load FileLoad
					if byKey {
						res, _ := b.Update(press("ctrl+r"))
						load = *res.Load
					} else {
						load = *b.Load(nil).Load
					}
					var res FileResult
					for i, key := range keys {
						if i == at {
							answer(b, load, named("a", "b", "c", "d"))
						}
						res, _ = b.Update(press(key))
					}
					if res.Action == nil || res.Action.Action != "delete" || res.Action.Entry.Name != "c" {
						t.Errorf("the keys reached %+v, want delete on c", res.Action)
					}
					if b.Loading() != (at == len(keys)) {
						t.Errorf("loading %v", b.Loading())
					}
				})
			}
		}
	}
}

func TestFileBrowserReloadKeepsTheMarkOnTheEntryTheUserWentTo(t *testing.T) {
	for how, answer := range fileAnswers {
		for _, tt := range []struct {
			name             string
			answer           []string
			marked, vanished string
		}{
			{"new entry above", []string{"0", "a", "b", "bb", "c", "d"}, "c", ""},
			{"entry above gone", []string{"b", "c", "d"}, "c", ""},
			{"other order", []string{"d", "c", "b", "a"}, "c", ""},
			{"gone", []string{"a", "b", "d"}, "d", "c"},
			{"gone at the end", []string{"a", "b"}, "b", "c"},
			{"all gone", nil, "", "c"},
		} {
			t.Run(how+", "+tt.name, func(t *testing.T) {
				b, load := reloading(t, "a", "b", "c", "d")
				b.Update(press("down")) // to c, while the folder loads
				answer(b, load, named(tt.answer...))
				wantMark(t, b, tt.marked, tt.vanished)
				if got := fileRows(b); len(got) != len(tt.answer) {
					t.Errorf("rows %q, want %q", got, tt.answer)
				}
			})
		}
	}
}

// Until the answer is whole nothing of it shows, and the path line says that the folder loads.
func TestFileBrowserReloadReplacesAtOnce(t *testing.T) {
	b, load := reloading(t, "a", "b", "c")
	path := func() string { return plainView(t, b, 80, 12)[0] }
	if got := path(); !strings.Contains(got, "Loading…") {
		t.Errorf("path line %q before the first part", got)
	}
	_, _ = b.AddEntries(load, named("x", "y"))
	if got := fileRows(b); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("rows %q after a part", got)
	}
	if got := path(); !strings.Contains(got, "Loading… 2 so far") {
		t.Errorf("path line %q after a part", got)
	}
	if !b.EndEntries(load) || b.Loading() || strings.Contains(path(), "Loading") {
		t.Error("the answer does not end")
	}
	if got := fileRows(b); !slices.Equal(got, []string{"x", "y"}) {
		t.Errorf("rows %q after the end", got)
	}
}

func TestFileBrowserReloadKeepsPositionFilterAndSelection(t *testing.T) {
	var many []string
	for i := range 60 {
		many = append(many, fmt.Sprintf("bed%02d", i))
	}
	b := optionBrowser(t, i18n.English, nil)
	_, _ = b.SetEntries(*b.Load(nil).Load, named(many...))
	for range 30 {
		b.Act("down")
	}
	b.View(looks(t)["noneascii"], 80, 20)
	for range 5 {
		b.Act("up")
	}
	b.Act("toggle")
	before := plainView(t, b, 80, 20)[1:]
	load := *b.Load(nil).Load
	for _, step := range []func(){func() {}, func() { _, _ = b.SetEntries(load, named(many...)) }} {
		step()
		if got := plainView(t, b, 80, 20)[1:]; !slices.Equal(got, before) {
			t.Errorf("the view changed to\n%s\nfrom\n%s", strings.Join(got, "\n"), strings.Join(before, "\n"))
		}
		if got := b.Selection(); len(got) != 1 || got[0][0] != "bed25" {
			t.Errorf("selection %q", got)
		}
	}

	// A filter being typed goes on, also over a folder that is empty now, so its letters are no commands.
	b, load = reloading(t, "a", "bd", "c")
	b.Update(press("/"))
	b.Update(press("b"))
	_, _ = b.SetEntries(load, nil)
	if res, _ := b.Update(press("d")); res != (FileResult{}) || b.list.Query() != "bd" {
		t.Errorf("a letter of the filter asked for %+v, filter %q", res, b.list.Query())
	}
}

// The flag lasts until the user moves the mark, in whatever way, or the entry is back.
func TestFileBrowserVanishedEndsWithTheNextMove(t *testing.T) {
	gone := func(t *testing.T) *FileBrowser {
		b, load := reloading(t, "a", "b", "c")
		_, _ = b.SetEntries(load, named("a", "c"))
		wantMark(t, b, "c", "b")
		return b
	}
	for name, move := range map[string]func(*FileBrowser){
		"key":           func(b *FileBrowser) { b.Update(press("up")) },
		"key at an end": func(b *FileBrowser) { b.Update(press("down")) },
		"action":        func(b *FileBrowser) { b.Act("first") },
		"wheel":         func(b *FileBrowser) { b.Wheel(-1) },
		"another folder": func(b *FileBrowser) {
			_, _ = b.SetEntries(*b.Load([]string{"x"}).Load, named("a"))
		},
		"failure": func(b *FileBrowser) { b.SetError(*b.Load(nil).Load, errors.New("denied")) },
		"back in the folder": func(b *FileBrowser) {
			_, _ = b.SetEntries(*b.Load(nil).Load, named("a", "b", "c"))
			wantMark(t, b, "b", "")
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := gone(t)
			move(b)
			if e, ok := b.Vanished(); ok {
				t.Errorf("%q is still reported", e.Name)
			}
		})
	}
	b := gone(t)
	for _, click := range []MouseResult{{Handled: true, Action: "delete"}, {Handled: true, Action: "search"},
		{Handled: true, Zone: ZoneOutside}} {
		b.Click(click)
		wantMark(t, b, "c", "b") // a click beside the rows chooses none
	}
	b.Update(press("esc"))
	if res, _ := b.Update(press("d")); res.Action == nil || res.Action.Entry.Name != "c" {
		t.Errorf("action = %+v", res.Action)
	}
	wantMark(t, b, "c", "b") // the application sees it when it runs the action
	_, _ = b.SetEntries(*b.Load(nil).Load, named("a", "c"))
	wantMark(t, b, "c", "b")
}

// What the browser does itself with the marked entry spares the neighbour once.
func TestFileBrowserSparesTheNeighbourOfAVanishedEntry(t *testing.T) {
	gone := func(t *testing.T) *FileBrowser {
		b := optionBrowser(t, i18n.English, func(s *FileBrowserSpec) {
			s.Sort, s.Keys.Sort, s.Keys.Reverse, s.Keys.DirsFirst = FileSort{}, "", "", ""
		})
		_, _ = b.SetEntries(*b.Load(nil).Load, named("a/", "b/", "c/"))
		b.Act("down")
		return b
	}
	vanish := func(b *FileBrowser) { _, _ = b.SetEntries(*b.Load(nil).Load, named("a/", "c/")) }

	b := gone(t)
	vanish(b)
	if res, handled := b.Act("enter"); res != (FileResult{}) || !handled {
		t.Errorf("enter opened the neighbour: %+v", res)
	}
	if res, _ := b.Act("enter"); res.Load == nil || !slices.Equal(res.Load.Dir, []string{"c"}) {
		t.Errorf("the second enter = %+v", res)
	}

	b = gone(t)
	vanish(b)
	if b.Act("toggle"); b.SelectionCount() != 0 {
		t.Errorf("toggle selected the neighbour: %q", b.Selection())
	}
	if b.Act("toggle"); b.SelectionCount() != 1 {
		t.Error("the second toggle selects nothing")
	}

	b = gone(t)
	b.Act("first")
	b.Act("range")
	b.Act("down")
	vanish(b)
	if b.Act("range"); b.SelectionCount() != 0 || !b.ranging() {
		t.Errorf("the range ended at the neighbour: %q", b.Selection())
	}
	if b.Act("range"); b.SelectionCount() != 2 {
		t.Errorf("the second key selected %q", b.Selection())
	}

	// Two clicks on one entry with the answer between them.
	b = gone(t)
	vanish(b)
	_, targets := b.View(looks(t)["noneascii"], 80, 12)
	i := slices.IndexFunc(targets, func(tg Target) bool { return tg.Item == string(entryID("c")) })
	if i < 0 {
		t.Fatal("no row for c")
	}
	click := func(double bool) FileResult {
		r := clickOn(t, targets, targets[i].Rect.X+10, targets[i].Rect.Y)
		r.Double = double
		res, _ := b.Click(r)
		return res
	}
	if res := click(true); res != (FileResult{}) {
		t.Errorf("the second click opened the neighbour: %+v", res)
	}
	if res := click(false); res != (FileResult{}) {
		t.Errorf("a single click on the marked folder opened it: %+v", res)
	}
	if res := click(true); res.Load == nil || !slices.Equal(res.Load.Dir, []string{"c"}) {
		t.Errorf("the double click = %+v", res)
	}
}

func TestFileBrowserReloadThatFailsEmptiesTheList(t *testing.T) {
	for name, fail := range map[string]func(*FileBrowser, FileLoad){
		"error":              func(b *FileBrowser, l FileLoad) { b.SetError(l, errors.New("denied")) },
		"bad name":           func(b *FileBrowser, l FileLoad) { _, _ = b.SetEntries(l, named("a", "..")) },
		"bad name in a part": func(b *FileBrowser, l FileLoad) { _, _ = b.AddEntries(l, named("a", "a")) },
	} {
		b, load := reloading(t, "a", "b")
		fail(b, load)
		if b.Loading() || len(fileRows(b)) != 0 {
			t.Errorf("%s: loading %v, rows %q", name, b.Loading(), fileRows(b))
		}
		wantMark(t, b, "", "")
		// What failed is loaded anew, not read again behind entries.
		if load = *b.Load(nil).Load; !strings.Contains(strings.Join(plainView(t, b, 80, 8), "\n"), "Loading…") {
			t.Errorf("%s: no sign of the next load", name)
		}
		if _, _ = b.AddEntries(load, named("c")); len(fileRows(b)) != 1 {
			t.Errorf("%s: the first part does not show at once", name)
		}
	}
}

func TestFileBrowserLoadOfAnotherFolderEmptiesTheList(t *testing.T) {
	b, stale := reloading(t, "a", "b")
	b.Load([]string{"x"})
	if len(fileRows(b)) != 0 {
		t.Errorf("rows %q", fileRows(b))
	}
	if ok, _ := b.SetEntries(stale, named("a")); ok || len(fileRows(b)) != 0 {
		t.Error("the answer to the reload is taken for another folder")
	}
	b, stale = reloading(t, "a", "b")
	load := *b.Load(nil).Load
	_, _ = b.AddEntries(load, named("n"))
	if ok, _ := b.AddEntries(stale, named("old")); ok {
		t.Error("a part of an earlier reload is taken")
	}
	if b.EndEntries(load); !slices.Equal(fileRows(b), []string{"n"}) {
		t.Errorf("rows %q", fileRows(b))
	}
}

// A reload the application starts leaves the matches of a search in use; the reload key leaves them as before.
func TestFileBrowserReloadDuringASearch(t *testing.T) {
	b, s := searched(t, i18n.English, []string{"beds"})
	b.SetMatches(s, FileFound{Matches: hitPaths()})
	b.Act("down")
	rows := fileRows(b)
	marked, _ := b.list.Selected()
	load := *b.Load([]string{"beds"}).Load
	_, _ = b.SetEntries(load, named("a", "new", "n8n-data/"))
	if at, _ := b.list.Selected(); !b.Searching() || at != marked || !slices.Equal(fileRows(b), rows) {
		t.Errorf("searching %v, rows %q", b.Searching(), fileRows(b))
	}
	// The jump within the folder marks the match at once, without waiting for the answer.
	res, _ := b.Update(press("enter"))
	if res.Load == nil || b.Searching() {
		t.Fatalf("enter = %+v, searching %v", res, b.Searching())
	}
	wantMark(t, b, "n8n-data", "")

	b, s = searched(t, i18n.English, []string{"beds"})
	b.SetMatches(s, FileFound{Matches: hitPaths()})
	if res, _ := b.Act("reload"); res.Load == nil || b.Searching() || b.list.Query() != "" {
		t.Errorf("reload = %+v, searching %v, filter %q", res, b.Searching(), b.list.Query())
	}

	// A match the shown folder does not list yet is reported until the answer brings it.
	b, s = searched(t, i18n.English, []string{"beds"})
	b.SetMatches(s, FileFound{Matches: hitPaths()})
	b.Act("down")
	res, _ = b.Update(press("enter"))
	if gone, ok := b.Vanished(); !ok || gone.Name != "n8n-data" {
		t.Errorf("vanished %q, %v", gone.Name, ok)
	}
	_, _ = b.SetEntries(*res.Load, named("a", "n8n-data/"))
	wantMark(t, b, "n8n-data", "")
}
