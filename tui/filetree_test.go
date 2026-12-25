package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func treeBrowser(t *testing.T, edit func(*FileBrowserSpec)) *FileBrowser {
	t.Helper()
	return optionLoaded(t, func(s *FileBrowserSpec) {
		s.Tree = &FileTree{}
		if edit != nil {
			edit(s)
		}
	})
}

// answerLoad answers the request of res, which has to ask for dir.
func answerLoad(t *testing.T, b *FileBrowser, res FileResult, dir string, entries ...FileEntry) {
	t.Helper()
	if res.Load == nil || strings.Join(res.Load.Dir, "/") != dir {
		t.Fatalf("result %+v asks for no %q", res.Load, dir)
	}
	if ok, err := b.SetEntries(*res.Load, entries); !ok || err != nil {
		t.Fatalf("SetEntries = %v, %v", ok, err)
	}
}

func treeText(t *testing.T, b *FileBrowser) string {
	t.Helper()
	return strings.Join(plainView(t, b, 100, 30), "\n")
}

// treeLine is the line of the view that holds text.
func treeLine(t *testing.T, b *FileBrowser, text string) (int, string) {
	t.Helper()
	for y, line := range plainView(t, b, 100, 30) {
		if strings.Contains(line, text) {
			return y, line
		}
	}
	t.Fatalf("no line with %q in\n%s", text, treeText(t, b))
	return 0, ""
}

func clickArrow(t *testing.T, b *FileBrowser, name string) FileResult {
	t.Helper()
	y, line := treeLine(t, b, name)
	x := strings.LastIndexAny(line[:strings.Index(line, name)], ">v")
	_, targets := b.View(looks(t)["noneascii"], 100, 30)
	res, _ := b.Click(NewMouseMap(targets, true, nil).Handle(click(x, y)))
	return res
}

func clickName(t *testing.T, b *FileBrowser, name string, double bool) FileResult {
	t.Helper()
	y, line := treeLine(t, b, name)
	_, targets := b.View(looks(t)["noneascii"], 100, 30)
	r := NewMouseMap(targets, true, nil).Handle(click(strings.Index(line, name), y))
	r.Double = double
	res, _ := b.Click(r)
	return res
}

func markedName(b *FileBrowser) string {
	e, _ := b.Selected()
	return e.Name
}

var (
	bedEntry  = FileEntry{Name: "bed", Kind: FileDir}
	seedEntry = FileEntry{Name: "seed.txt", Size: 5}
)

func TestFileTreeFoldsByArrowDoubleClickAndKeys(t *testing.T) {
	b := treeBrowser(t, nil)
	answerWith(t, b, nil, []FileEntry{bedEntry, seedEntry})
	treeLine(t, b, "..")

	if res := clickName(t, b, "bed/", false); res.Load != nil || markedName(b) != "bed" {
		t.Fatalf("a click: %+v, marked %q", res, markedName(b))
	}
	if res := clickName(t, b, "bed/", false); res.Load != nil {
		t.Fatalf("a click on the marked folder opens it: %+v", res)
	}
	res := clickArrow(t, b, "bed/")
	treeLine(t, b, "Loading")
	answerLoad(t, b, res, "bed", FileEntry{Name: "deep", Kind: FileDir}, FileEntry{Name: "leaf"})
	res, _ = b.Update(press("down"))
	res, _ = b.Update(press("right"))
	answerLoad(t, b, res, "bed/deep")
	treeLine(t, b, "This folder is empty.")
	treeLine(t, b, "seed.txt")

	// Left closes, then goes to the folder above, and from the top to "..".
	b.Update(press("left"))
	if markedName(b) != "deep" || strings.Contains(treeText(t, b), "empty") {
		t.Fatalf("left did not close deep:\n%s", treeText(t, b))
	}
	b.Update(press("left"))
	if markedName(b) != "bed" {
		t.Fatalf("left marks %q", markedName(b))
	}
	b.Update(press("left"))
	b.Update(press("left"))
	if _, ok := b.Selected(); ok || strings.Contains(treeText(t, b), "leaf") {
		t.Fatalf("left on a closed folder of the top does not go to ..:\n%s", treeText(t, b))
	}

	// What was read once opens without a request, by double click, enter and right.
	for name, open := range map[string]func() FileResult{
		"double click": func() FileResult { return clickName(t, b, "bed/", true) },
		"arrow":        func() FileResult { return clickArrow(t, b, "bed/") },
		"right": func() FileResult {
			clickName(t, b, "bed/", false)
			res, _ := b.Update(press("right"))
			return res
		},
		"enter": func() FileResult {
			clickName(t, b, "bed/", false)
			res, _ := b.Update(press("enter"))
			return res
		},
	} {
		if res := open(); res.Load != nil || !strings.Contains(treeText(t, b), "leaf") {
			t.Errorf("%s does not open: %+v", name, res)
		}
		clickArrow(t, b, "bed/")
		if strings.Contains(treeText(t, b), "leaf") {
			t.Errorf("%s: the arrow does not close", name)
		}
	}
}

func TestFileTreeReportsTheFolderOfAnEntry(t *testing.T) {
	b := treeBrowser(t, nil)
	answerWith(t, b, []string{"farm"}, []FileEntry{bedEntry})
	b.Update(press("down"))
	res, _ := b.Update(press("right"))
	answerLoad(t, b, res, "farm/bed", seedEntry)
	b.Update(press("down"))
	res, _ = b.Update(press("enter"))
	if a := res.Action; a == nil || a.Entry.Name != "seed.txt" || !slices.Equal(a.Dir, []string{"farm", "bed"}) {
		t.Fatalf("action = %+v", res.Action)
	}
	if !slices.Equal(b.Dir(), []string{"farm"}) {
		t.Errorf("Dir = %q", b.Dir())
	}
}

func TestFileTreeUpRowAsksTheApplication(t *testing.T) {
	for _, dir := range [][]string{nil, {"farm"}} {
		b := treeBrowser(t, nil)
		answerWith(t, b, dir, []FileEntry{bedEntry})
		if res := clickName(t, b, "..", false); res.Up {
			t.Fatal("one click goes up")
		}
		for _, res := range []FileResult{clickName(t, b, "..", true), firstOf(b.Update(press("enter")))} {
			if !res.Up || res.Load != nil || !slices.Equal(b.Dir(), dir) {
				t.Fatalf("%q: %+v", dir, res)
			}
		}
		// The next folder shows from scratch, also when it is the root again.
		if res := b.Load(nil); res.Load == nil || strings.Contains(treeText(t, b), "bed") {
			t.Errorf("%q: the entries of before stay after up", dir)
		}
	}
}

func firstOf(res FileResult, _ bool) FileResult { return res }

func TestFileTreeIgnoresAnswersThatNoLongerBelong(t *testing.T) {
	b := treeBrowser(t, nil)
	answerWith(t, b, nil, []FileEntry{bedEntry})
	old := clickArrow(t, b, "bed/")
	clickArrow(t, b, "bed/")
	// Closed: the answer belongs to the folder, but does not show.
	answerLoad(t, b, old, "bed", seedEntry)
	if strings.Contains(treeText(t, b), "seed.txt") {
		t.Fatal("a closed folder shows entries")
	}
	// Read again: the request of before is stale, and a token answers only its own folder.
	clickArrow(t, b, "bed/")
	res, _ := b.Act("reload")
	if res.More == nil || len(res.More.Loads) != 1 {
		t.Fatalf("reload asks for %+v", res.More)
	}
	stale := res.More.Loads[0]
	res, _ = b.Act("reload")
	other := res.More.Loads[0]
	other.Dir = []string{"else"}
	for _, load := range []FileLoad{stale, other, *old.Load} {
		if ok, _ := b.SetEntries(load, []FileEntry{{Name: "wrong"}}); ok {
			t.Errorf("answer %+v is taken", load)
		}
	}
	treeLine(t, b, "seed.txt") // the entries of before stay until the answer
	// Another folder shown: nothing of the tree of before is taken.
	other = res.More.Loads[0]
	b.Load([]string{"elsewhere"})
	if ok, _ := b.SetEntries(other, []FileEntry{{Name: "wrong"}}); ok {
		t.Error("an answer for a folder left behind is taken")
	}
}

func TestFileTreeShowsAFailedFolderAndRetries(t *testing.T) {
	b := treeBrowser(t, nil)
	answerWith(t, b, nil, []FileEntry{bedEntry, seedEntry})
	res := clickArrow(t, b, "bed/")
	if !b.SetError(*res.Load, errors.New("no\x1b[2Jaccess")) {
		t.Fatal("the error is not taken")
	}
	treeLine(t, b, "Could not read this folder")
	if out, _ := b.View(looks(t)["noneascii"], 100, 30); strings.Contains(out, "\x1b[2J") {
		t.Error("the reason is not escaped")
	}
	b.Update(press("down")) // onto the row of the failure
	res, _ = b.Update(press("enter"))
	if res.Load == nil {
		t.Fatal("enter does not retry")
	}
	b.SetError(*res.Load, errors.New("still"))
	res, _ = b.Update(press("right"))
	answerLoad(t, b, res, "bed", FileEntry{Name: "leaf"})
	treeLine(t, b, "leaf")

	// A bad name fails that folder alone.
	res = b.Load([]string{"x"})
	answerLoad(t, b, res, "x", bedEntry, seedEntry)
	res = clickArrow(t, b, "bed/")
	if ok, err := b.SetEntries(*res.Load, []FileEntry{{Name: ".."}}); !ok || err == nil {
		t.Fatalf("SetEntries = %v, %v", ok, err)
	}
	treeLine(t, b, "invalid name")
	treeLine(t, b, "seed.txt")
}

func TestFileTreeRootStatesKeepTheWayUp(t *testing.T) {
	b := treeBrowser(t, nil)
	res := b.Load([]string{"farm"})
	treeLine(t, b, "..")
	treeLine(t, b, "Loading")
	b.SetError(*res.Load, errors.New("gone"))
	treeLine(t, b, "..")
	treeLine(t, b, "gone")
}

func TestFileTreeMarkThatVanishesIsNotAChoice(t *testing.T) {
	b := treeBrowser(t, nil)
	answerWith(t, b, nil, []FileEntry{bedEntry})
	answerLoad(t, b, clickArrow(t, b, "bed/"), "bed", seedEntry, FileEntry{Name: "other"})
	clickName(t, b, "seed.txt", false)
	res, _ := b.Act("reload")
	answerLoad(t, b, res, "", bedEntry)
	if ok, err := b.SetEntries(res.More.Loads[0], []FileEntry{{Name: "other"}}); !ok || err != nil {
		t.Fatalf("SetEntries = %v, %v", ok, err)
	}
	if e, ok := b.Vanished(); !ok || e.Name != "seed.txt" {
		t.Errorf("Vanished = %+v, %v", e, ok)
	}
}

func TestFileTreeSortsAndHidesOnEveryLevel(t *testing.T) {
	b := treeBrowser(t, func(s *FileBrowserSpec) {
		s.Sort = FileSort{By: FileSortName, DirsFirst: true}
	})
	answerWith(t, b, nil, []FileEntry{{Name: "a"}, bedEntry})
	answerLoad(t, b, clickArrow(t, b, "bed/"), "bed", FileEntry{Name: "z"}, FileEntry{Name: "m"})
	order := func() []string {
		var out []string
		for _, l := range plainView(t, b, 100, 30) {
			for _, f := range strings.Fields(l) {
				if slices.Contains([]string{"..", "bed/", "a", "m", "z"}, f) {
					out = append(out, f)
					break
				}
			}
		}
		return out
	}
	if got := order(); !slices.Equal(got, []string{"..", "bed/", "m", "z", "a"}) {
		t.Errorf("order = %q\n%s", got, treeText(t, b))
	}
}

func TestFileTreeIcons(t *testing.T) {
	var asked []string
	b := treeBrowser(t, func(s *FileBrowserSpec) {
		s.Tree.Icon = func(e FileEntry, open bool) IconName {
			if open {
				asked = append(asked, "open:"+e.Name)
			}
			return "file"
		}
	})
	answerWith(t, b, nil, []FileEntry{bedEntry})
	answerLoad(t, b, clickArrow(t, b, "bed/"), "bed", seedEntry)
	if !slices.Contains(asked, "open:bed") {
		t.Errorf("asked = %q", asked)
	}
	plain := treeBrowser(t, nil)
	for want, open := range map[IconName]bool{"folder": false, "folder-open": true} {
		if got := plain.icon(bedEntry, open); got != want {
			t.Errorf("icon = %q, want %q", got, want)
		}
	}
}

// openedYard is a tree with bed and, below it, deep opened.
func openedYard(t *testing.T, edit func(*FileBrowserSpec)) *FileBrowser {
	t.Helper()
	b := treeBrowser(t, edit)
	answerWith(t, b, nil, []FileEntry{bedEntry, {Name: "shed", Kind: FileDir}, seedEntry})
	answerLoad(t, b, clickArrow(t, b, "bed/"), "bed", FileEntry{Name: "deep", Kind: FileDir}, FileEntry{Name: "leaf"},
		FileEntry{Name: ".moss"})
	answerLoad(t, b, clickArrow(t, b, "deep/"), "bed/deep", FileEntry{Name: "root.txt", Mark: FileMark{"A", StyleOK}},
		FileEntry{Name: "bulb.txt", Size: 9})
	return b
}

func TestFileTreeFilterKeepsTheFoldersAboveAMatch(t *testing.T) {
	b := openedYard(t, nil)
	clickName(t, b, "..", false)
	typeFilter(t, b, "root")
	view := treeText(t, b)
	for _, want := range []string{"..", "bed/", "deep/", "root.txt"} {
		if !strings.Contains(view, want) {
			t.Fatalf("no %q in\n%s", want, view)
		}
	}
	for _, not := range []string{"leaf", "shed", "seed", "bulb", "empty", "No entry"} {
		if strings.Contains(view, not) {
			t.Errorf("%q shows in\n%s", not, view)
		}
	}
	if markedName(b) != "root.txt" {
		t.Errorf("marked %q", markedName(b))
	}

	// A closed folder read before is searched, and leaving the filter opens the way to the marked match.
	b.Update(press("esc"))
	clickArrow(t, b, "bed/")
	typeFilter(t, b, "bulb")
	if markedName(b) != "bed" {
		t.Errorf("the mark leaves a folder above a match: %q", markedName(b))
	}
	b.Act("last")
	if markedName(b) != "bulb.txt" || !strings.Contains(treeText(t, b), "deep/") {
		t.Fatalf("closed folders are not searched: %q\n%s", markedName(b), treeText(t, b))
	}
	b.Update(press("esc"))
	if markedName(b) != "bulb.txt" || !strings.Contains(treeText(t, b), "leaf") {
		t.Errorf("the mark does not follow its entry: %q\n%s", markedName(b), treeText(t, b))
	}

	// A folder never read is not asked for, and a filter without match says so.
	typeFilter(t, b, "nothing")
	if view := treeText(t, b); !strings.Contains(view, "No entry") || !strings.Contains(view, "..") {
		t.Errorf("view:\n%s", view)
	}
}

func TestFileTreeFilterStatesOfFolders(t *testing.T) {
	b := treeBrowser(t, nil)
	answerWith(t, b, nil, []FileEntry{bedEntry, {Name: "empty", Kind: FileDir}, {Name: "bad", Kind: FileDir}})
	answerLoad(t, b, clickArrow(t, b, "empty/"), "empty")
	b.SetError(*clickArrow(t, b, "bad/").Load, errors.New("denied"))
	clickArrow(t, b, "bed/")
	typeFilter(t, b, "be")
	view := treeText(t, b)
	for _, not := range []string{"Loading", "This folder", "Could not"} {
		if strings.Contains(view, not) {
			t.Errorf("%q shows in\n%s", not, view)
		}
	}
}

func TestFileTreeSelectsAcrossLevels(t *testing.T) {
	b := openedYard(t, nil)
	clickName(t, b, "leaf", false)
	b.Act("toggle")
	clickName(t, b, "root.txt", false)
	b.Act("toggle")
	want := [][]string{{"bed", "deep", "root.txt"}, {"bed", "leaf"}}
	if got := b.Selection(); !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("Selection = %q", got)
	}

	// A range over every row takes the entries of all levels, and the same range takes them back.
	b.ClearSelection()
	for _, n := range []int{7, 0} {
		b.Act("first")
		b.Act("down")
		b.Act("range")
		b.Act("last")
		b.Act("range")
		if b.SelectionCount() != n {
			t.Fatalf("SelectionCount = %d, want %d\n%q", b.SelectionCount(), n, b.Selection())
		}
	}

	// Under a filter the folders above a match are not part of a range.
	typeFilter(t, b, "root")
	b.Update(press("enter"))
	b.Act("first")
	b.Act("down")
	b.Act("range")
	b.Act("last")
	b.Act("range")
	if got := b.Selection(); !slices.EqualFunc(got, want[:1], slices.Equal) {
		t.Fatalf("a filtered range selects %q", got)
	}
	b.Update(press("esc"))

	// An entry gone from an open folder leaves the selection, as does what was below a folder gone.
	clickName(t, b, "leaf", false)
	b.Act("toggle")
	res, _ := b.Act("reload")
	answerLoad(t, b, res, "", bedEntry)
	for _, load := range res.More.Loads {
		entries := []FileEntry{{Name: "leaf"}}
		if len(load.Dir) == 1 {
			entries = append(entries, FileEntry{Name: "other"})
		}
		b.SetEntries(load, entries)
	}
	if got := b.Selection(); !slices.EqualFunc(got, want[1:], slices.Equal) {
		t.Errorf("Selection after reload = %q", got)
	}
}

func TestFileTreeSortsHidesAndMarksOnEveryLevel(t *testing.T) {
	old, young := fileTime, fileTime.Add(1)
	entries := func() []FileEntry {
		return []FileEntry{{Name: "a.z", Size: 3, Modified: young}, {Name: "b.a", Size: 9, Modified: old, Mark: FileMark{"M", StyleWarn}},
			{Name: ".h"}}
	}
	for by, want := range map[FileSortBy]string{
		FileSortName: "a.z b.a", FileSortSize: "a.z b.a", FileSortModified: "b.a a.z", FileSortType: "b.a a.z",
	} {
		b := treeBrowser(t, func(s *FileBrowserSpec) { s.Sort = FileSort{By: by, DirsFirst: true} })
		answerWith(t, b, nil, append(entries(), bedEntry))
		answerLoad(t, b, clickArrow(t, b, "bed/"), "bed", entries()...)
		var got []string
		marks := 0
		for _, l := range plainView(t, b, 100, 30) {
			for _, f := range strings.Fields(l) {
				if f == "a.z" || f == "b.a" {
					got = append(got, f)
					marks += strings.Count(l, " M ")
					break
				}
			}
		}
		if strings.Join(got, " ") != want+" "+want || marks != 2 || strings.Contains(treeText(t, b), ".h") {
			t.Errorf("sort %d: %q, %d marks\n%s", by, got, marks, treeText(t, b))
		}
		b.Act("hidden")
		if n := strings.Count(treeText(t, b), ".h"); n != 2 {
			t.Errorf("sort %d: %d hidden entries shown", by, n)
		}
	}
}

func TestFileTreeOpenFolderAlwaysShowsAnIcon(t *testing.T) {
	icons, err := NewIcons(IconsSpec{Icons: []Icon{{Name: "folder", Symbol: "\u25b1", NerdFont: "\uf07b"},
		{Name: "folder-open", NerdFont: "\U000f0770"}}, Environ: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	b := treeBrowser(t, nil)
	answerWith(t, b, nil, []FileEntry{bedEntry})
	answerLoad(t, b, clickArrow(t, b, "bed/"), "bed", seedEntry)
	for form, want := range map[IconForm]string{IconSymbols: "\u25b1", IconNerdFont: "\U000f0770"} {
		if err := icons.Choose(IconChoice{Form: form, NoPictures: true}); err != nil {
			t.Fatal(err)
		}
		styles := looks(t)["dark"].WithIcons(icons)
		view, _ := b.View(styles, 100, 30)
		view, _ = icons.Place(styles, view, 100, 30)
		if !strings.Contains(view, want) {
			t.Errorf("form %d: no %q in\n%s", form, want, view)
		}
	}
}

func TestFileTreeColumnsAndSearchJump(t *testing.T) {
	b := openedYard(t, nil)
	b.Act("columns")
	b.Act("toggle")
	b.Act("columns")
	if view := treeText(t, b); strings.Contains(view, "9 B") {
		t.Errorf("the size stays:\n%s", view)
	}

	search := typeFilter(t, b, "*bulb").Search
	b.SetMatches(*search, FileFound{Matches: []FileMatch{{Path: []string{"bed", "deep", "bulb.txt"}}}})
	res, _ := b.Update(press("enter"))
	answerLoad(t, b, res, "bed/deep", FileEntry{Name: "root.txt"}, FileEntry{Name: "bulb.txt"})
	if !slices.Equal(b.Dir(), []string{"bed", "deep"}) || markedName(b) != "bulb.txt" {
		t.Errorf("jumped to %q, %q", b.Dir(), markedName(b))
	}
}

// A closed folder is searched only by the filter, and a reload forgets it: leaving the filter then opens nothing.
func TestFileTreeLeavesTheFilterAfterAReload(t *testing.T) {
	b := treeBrowser(t, nil)
	answerWith(t, b, nil, []FileEntry{bedEntry, seedEntry})
	answerLoad(t, b, clickArrow(t, b, "bed/"), "bed", FileEntry{Name: "leaf"})
	clickArrow(t, b, "bed/")
	b.Update(press("/"))
	for _, r := range "leaf" {
		b.Update(press(string(r)))
	}
	b.Update(press("enter"))
	if markedName(b) != "leaf" {
		t.Fatalf("the filter marks %q", markedName(b))
	}
	b.Act("reload")
	if markedName(b) == "leaf" {
		t.Fatalf("a forgotten folder still shows its entries:\n%s", treeText(t, b))
	}
	b.Act("back")
	treeLine(t, b, "seed.txt")
}

func TestFileTreeLeavesBackToTheApplication(t *testing.T) {
	b := treeBrowser(t, nil)
	answerWith(t, b, []string{"farm"}, []FileEntry{bedEntry})
	if res, handled := b.Update(press("esc")); handled || res.Load != nil {
		t.Errorf("back key: %+v, handled %v", res, handled)
	}
	if res, handled := b.Act("back"); handled || res.Load != nil {
		t.Errorf("back action: %+v, handled %v", res, handled)
	}
}
