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
