package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// optionActions is the sample key table with the keys of the options of a file browser.
func optionActions() []Action {
	act := func(id ActionID, key string) Action {
		return Action{ID: id, Level: LevelLetter, DefaultKeys: []string{key}, Help: TextID("sample." + id)}
	}
	return append(sampleActions(), act("range", "v"), act("unselect", "u"), act("sort", "s"), act("reverse", "S"),
		act("dirsfirst", "F"), act("hidden", "."), act("columns", "t"))
}

// optionSpec is a browser with every option on.
func optionSpec() FileBrowserSpec {
	s := fileSpec()
	s.Keys.Toggle, s.Keys.Range, s.Keys.Unselect = "toggle", "range", "unselect"
	s.Keys.Sort, s.Keys.Reverse, s.Keys.DirsFirst = "sort", "reverse", "dirsfirst"
	s.Keys.Hidden, s.Keys.Columns = "hidden", "columns"
	s.Select, s.Marks, s.Hidden = true, true, FileHiddenOff
	s.Sort = FileSort{By: FileSortName, DirsFirst: true}
	s.Columns = &FileColumns{Size: true, Modified: true}
	return s
}

func optionBrowser(t *testing.T, lang i18n.Lang, edit func(*FileBrowserSpec)) *FileBrowser {
	t.Helper()
	keys, err := NewKeymap(optionActions(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	spec := optionSpec()
	if edit != nil {
		edit(&spec)
	}
	b, err := NewFileBrowser(spec, keys, newTranslator(t, lang, fileCatalog(), keys))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func optionEntries() []FileEntry {
	day := 24 * time.Hour
	return []FileEntry{
		{Name: "notes.txt", Size: 2048, Rights: "rw-r--r--", Owner: "gardener", Group: "garden", Modified: fileTime, Mark: FileMark{"M", StyleWarn}},
		{Name: "compost", Kind: FileDir, Rights: "rwxr-xr-x", Owner: "gardener", Group: "garden", Modified: fileTime.Add(-day)},
		{Name: ".secret", Size: 10, Rights: "rw-------", Owner: "root", Group: "root", Modified: fileTime.Add(-9 * day)},
		{Name: "Beds", Kind: FileDir, Rights: "rwxr-xr-x", Owner: "gardener", Group: "garden", Modified: fileTime.Add(-3 * day)},
		{Name: "plan.md", Size: 900, Rights: "r--r--r--", Owner: "root", Group: "root", Modified: fileTime.Add(-2 * day), Mark: FileMark{"!", StyleFail}},
		{Name: "current", Kind: FileLink, LinkTarget: "compost", OpenLink: true, Modified: fileTime.Add(-4 * day)},
		{Name: "aster.txt", Size: 10240, Rights: "rw-r--r--", Owner: "gardener", Group: "garden", Modified: fileTime.Add(-5 * day)},
	}
}

func answerWith(t *testing.T, b *FileBrowser, dir []string, entries []FileEntry) {
	t.Helper()
	res := b.Load(dir)
	if ok, err := b.SetEntries(*res.Load, entries); !ok || err != nil {
		t.Fatalf("SetEntries = %v, %v", ok, err)
	}
}

func optionLoaded(t *testing.T, edit func(*FileBrowserSpec)) *FileBrowser {
	t.Helper()
	b := optionBrowser(t, i18n.English, edit)
	answerWith(t, b, []string{"yard"}, optionEntries())
	return b
}

// fileRows are the names of the rows as the list shows them.
func fileRows(b *FileBrowser) []string {
	out := []string{}
	for _, r := range b.list.rows {
		_, name, _ := b.place(b.list.items[r.item].ID)
		out = append(out, name)
	}
	return out
}

func markName(t *testing.T, b *FileBrowser, name string) {
	t.Helper()
	if !b.list.Select(entryID(name)) {
		t.Fatalf("%q is not listed in %q", name, fileRows(b))
	}
}

func joined(paths [][]string) string {
	var out []string
	for _, p := range paths {
		out = append(out, strings.Join(p, "/"))
	}
	return strings.Join(out, " ")
}

// clickText clicks the first cell of text on the line that holds it and line, "" for any.
func clickText(t *testing.T, b *FileBrowser, width, height int, line, text string) FileResult {
	t.Helper()
	view, targets := b.View(looks(t)["noneascii"], width, height)
	for y, l := range strings.Split(view, "\n") {
		if x := strings.Index(l, text); x >= 0 && strings.Contains(l, line) {
			res, handled := b.Click(clickOn(t, targets, ansi.StringWidth(l[:x]), y))
			if !handled {
				t.Errorf("click on %q does nothing", text)
			}
			return res
		}
	}
	t.Fatalf("no %q to click in\n%s", text, view)
	return FileResult{}
}

func TestFileBrowserOptionsNeedTheirKeys(t *testing.T) {
	keys, err := NewKeymap(optionActions(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	text := newTranslator(t, i18n.English, fileCatalog(), keys)
	for _, tt := range []struct {
		name string
		edit func(*FileBrowserSpec)
		want string
	}{
		{"toggle", func(s *FileBrowserSpec) { s.Keys.Toggle = "" }, "toggle key is missing"},
		{"range", func(s *FileBrowserSpec) { s.Keys.Range = "" }, "range key is missing"},
		{"unselect", func(s *FileBrowserSpec) { s.Keys.Unselect = "" }, "unselect key is missing"},
		{"sort", func(s *FileBrowserSpec) { s.Keys.Sort = "" }, "sort key is missing"},
		{"reverse", func(s *FileBrowserSpec) { s.Keys.Reverse = "" }, "reverse key is missing"},
		{"folders first", func(s *FileBrowserSpec) { s.Keys.DirsFirst = "" }, "folders first key is missing"},
		{"hidden", func(s *FileBrowserSpec) { s.Keys.Hidden = "" }, "hidden key is missing"},
		{"columns", func(s *FileBrowserSpec) { s.Keys.Columns = "" }, "columns key is missing"},
		{"key without option", func(s *FileBrowserSpec) { s.Hidden = FileHiddenAsGiven }, "the hidden key needs its option"},
		{"shared key", func(s *FileBrowserSpec) { s.Keys.Sort = "enter" }, "also the enter key"},
		{"action is an option key", func(s *FileBrowserSpec) { s.Actions[0].Action = "range" }, "a key of the browser"},
		{"unknown order", func(s *FileBrowserSpec) { s.Sort.By = 9 }, "unknown order"},
		{"direction without order", func(s *FileBrowserSpec) { s.Sort.By = FileSortNone }, "unknown order"},
		{"unknown hidden", func(s *FileBrowserSpec) { s.Hidden = 9 }, "unknown value 9"},
	} {
		spec := optionSpec()
		tt.edit(&spec)
		if _, err := NewFileBrowser(spec, keys, text); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: err = %v, want %q", tt.name, err, tt.want)
		}
	}
}

// Without options the new fields of an entry change nothing on screen.
func TestFileBrowserWithoutOptionsIgnoresTheirFields(t *testing.T) {
	entries := mixedEntries()
	want := strings.Join(plainView(t, loaded(t, i18n.English, nil, entries), 120, 14), "\n")
	for i := range entries {
		entries[i].Hidden, entries[i].Group, entries[i].Mark = true, "garden", FileMark{"M", StyleWarn}
	}
	b := loaded(t, i18n.English, nil, entries)
	if got := strings.Join(plainView(t, b, 120, 14), "\n"); got != want {
		t.Errorf("view changed:\n%s\nwant:\n%s", got, want)
	}
	for _, id := range []ActionID{"toggle", ""} {
		if _, handled := b.Act(id); handled {
			t.Errorf("%q acts without its option", id)
		}
	}
	if b.SelectionCount() != 0 || b.Sort() != (FileSort{}) || !b.ShowsHidden() {
		t.Error("an option is on")
	}
}

func TestFileBrowserSelectsByKeyAndBox(t *testing.T) {
	b := optionLoaded(t, nil)
	markName(t, b, "plan.md")
	if _, handled := b.Update(press("space")); !handled || joined(b.Selection()) != "yard/plan.md" {
		t.Fatalf("selection = %v", b.Selection())
	}
	// A click on a box selects and never opens, not even a folder on the marked row, and without the focus.
	markName(t, b, "compost")
	for _, focused := range []bool{true, false} {
		b.SetFocused(focused)
		if r := clickText(t, b, 100, 16, "compost/", "["); r.Load != nil || r.Action != nil {
			t.Errorf("a click on a box opens: %+v", r)
		}
		if got := b.selected.has([]string{"yard"}, "compost"); got != focused {
			t.Errorf("focused %v: compost selected = %v", focused, got)
		}
	}
	if b.SelectionCount() != 1 {
		t.Errorf("count = %d", b.SelectionCount())
	}
	if view := strings.Join(plainView(t, b, 100, 16), "\n"); !strings.Contains(view, "1 selected") || !strings.Contains(view, "[x] ! plan.md") {
		t.Errorf("view:\n%s", view)
	}
	// The result is a copy.
	b.Selection()[0][0] = "changed"
	if joined(b.Selection()) != "yard/plan.md" {
		t.Error("Selection hands out the state of the browser")
	}
	clickText(t, b, 100, 16, "", "clear selection")
	if b.SelectionCount() != 0 {
		t.Error("the control keeps the selection")
	}
	b.Act("toggle")
	b.Update(press("u"))
	if b.SelectionCount() != 0 {
		t.Error("the key keeps the selection")
	}
}

func TestFileBrowserSelectionSurvivesFoldersSortingAndParts(t *testing.T) {
	b := optionLoaded(t, nil)
	for _, n := range []string{"plan.md", "Beds"} {
		markName(t, b, n)
		b.Act("toggle")
	}
	answerWith(t, b, []string{"yard", "compost"}, []FileEntry{{Name: "plan.md"}, {Name: "worm"}})
	if b.isSelected(entryID("plan.md")) {
		t.Error("the same name in another folder is selected")
	}
	markName(t, b, "worm")
	b.Act("toggle")
	const want = "yard/Beds yard/compost/worm yard/plan.md"
	check := func(step string) {
		t.Helper()
		if got := joined(b.Selection()); got != want || b.SelectionCount() != 3 {
			t.Errorf("%s: selection = %q, count %d", step, got, b.SelectionCount())
		}
	}
	check("other folder")

	// Back, in parts this time: the selected entries come in different parts and show their boxes at once.
	load := *b.Load([]string{"yard"}).Load
	entries := optionEntries()
	b.AddEntries(load, entries[:3])
	check("first part, with the selected entries not yet listed")
	b.AddEntries(load, entries[3:])
	b.EndEntries(load)
	check("all parts")
	for _, id := range []ActionID{"sort", "sort", "reverse", "dirsfirst", "hidden", "hidden"} {
		b.Act(id)
		check(string(id))
	}
	if !b.isSelected(entryID("plan.md")) || b.isSelected(entryID("compost")) {
		t.Error("the boxes do not show the selection")
	}
	typeFilter(t, b, "aster")
	check("filter")
	b.Act("back")
	res, _ := b.Act("reload")
	b.SetEntries(*res.Load, optionEntries())
	check("reload")
	res, _ = b.Act("reload")
	b.SetError(*res.Load, fmt.Errorf("denied"))
	check("failed reload")
}

// What a folder read to its end no longer lists leaves the selection, with all that was selected below it.
func TestFileBrowserSelectionDropsWhatIsGone(t *testing.T) {
	b := optionLoaded(t, nil)
	for _, p := range [][]string{{"yard", "plan.md"}, {"yard", "gone.txt"}, {"yard", "old", "deep", "x"}, {"yard", "Beds", "rose"},
		{"yardstick", "gone.txt"}, {"gone.txt"}, {"yard", ".secret"}} {
		b.selected.set(p[:len(p)-1], p[len(p)-1], true)
	}
	load := *b.Load([]string{"yard"}).Load
	b.AddEntries(load, optionEntries()[:1])
	if b.SelectionCount() != 7 {
		t.Errorf("a part drops entries: %s", joined(b.Selection()))
	}
	b.AddEntries(load, optionEntries()[1:])
	b.EndEntries(load)
	if got := joined(b.Selection()); got != "gone.txt yard/.secret yard/Beds/rose yard/plan.md yardstick/gone.txt" {
		t.Errorf("selection = %q", got)
	}
}

func TestFileBrowserSelectsARange(t *testing.T) {
	// Rows: Beds compost current aster.txt notes.txt plan.md
	b := optionLoaded(t, nil)
	markName(t, b, "compost")
	b.Update(press("v"))
	b.Update(press("down"))
	b.Update(press("down"))
	view := strings.Join(plainView(t, b, 100, 16), "\n")
	if strings.Count(view, "[+]") != 3 || !strings.Contains(view, "range from compost: press v or click the last entry") {
		t.Errorf("the range is not shown:\n%s", view)
	}
	b.Update(press("v"))
	if got := joined(b.Selection()); got != "yard/aster.txt yard/compost yard/current" {
		t.Errorf("range = %q", got)
	}
	// By mouse alone and upwards: mark a row, the control, then the other end, which opens nothing. The same
	// range twice undoes itself.
	for _, want := range []int{5, 2} {
		clickText(t, b, 100, 16, "plan.md", "plan.md")
		clickText(t, b, 100, 16, "", "range")
		if r := clickText(t, b, 100, 16, "compost/", "compost/"); r.Load != nil {
			t.Errorf("the end of a range opens %v", r.Load.Dir)
		}
		if b.ranging() {
			t.Error("the range goes on")
		}
		if want == 2 {
			want = 0
		}
		if b.SelectionCount() != want {
			t.Errorf("count = %d, want %d: %s", b.SelectionCount(), want, joined(b.Selection()))
		}
	}
	// A box ends it as well, enter too, and back and the control drop it.
	for _, end := range []struct {
		do   func()
		want int
	}{
		{func() { clickText(t, b, 100, 16, "compost/", "[") }, 2},
		{func() { b.Update(press("down")); b.Update(press("enter")) }, 2},
		{func() { b.Update(press("esc")) }, 0},
		{func() { clickText(t, b, 100, 16, "", "cancel") }, 0},
		{func() { typeFilter(t, b, "aster"); clickText(t, b, 100, 16, "", "cancel"); b.Act("back") }, 0},
		{func() { typeFilter(t, b, "aster"); b.Act("enter"); b.Act("range"); b.Act("back") }, 0}, // its start is filtered out
	} {
		b.ClearSelection()
		markName(t, b, "Beds")
		b.Act("range")
		end.do()
		if b.ranging() || b.SelectionCount() != end.want || b.Loading() {
			t.Errorf("ranging %v, %d selected, want %d", b.ranging(), b.SelectionCount(), end.want)
		}
	}
	// Leaving the folder drops it.
	b.Act("range")
	b.Load(nil)
	if b.ranging() {
		t.Error("a range outlives its folder")
	}
}

func TestFileBrowserSelectsMatchesByTheirPath(t *testing.T) {
	b := optionLoaded(t, nil)
	r := typeFilter(t, b, "*rose")
	b.SetMatches(*r.Search, FileFound{Matches: []FileMatch{
		{Path: []string{"yard", "Beds", "rose"}}, {Path: []string{"yard", ".cache", "rose"}}, {Path: []string{"yard", "rose.txt"}},
		{Path: []string{"yard", "rose.bak"}, Hidden: true}}})
	if got := fileRows(b); !slices.Equal(got, []string{"rose", "rose.txt"}) {
		t.Fatalf("matches = %q, want the hidden ones left out", got)
	}
	// A move ends typing, so the letter keys act on the matches.
	b.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if b.Update(press("space")); joined(b.Selection()) != "yard/rose.txt" || b.Input() == InputText {
		t.Errorf("selection by key = %v, input %v", b.Selection(), b.Input())
	}
	b.Update(press("."))
	if got := len(fileRows(b)); got != 4 {
		t.Errorf("%d matches with the hidden ones", got)
	}
	b.Update(press("/"))
	b.Update(tea.KeyPressMsg{Code: tea.KeyHome})
	if b.Input() != InputText {
		t.Error("home in the filter text ended typing")
	}
	b.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	b.Update(tea.KeyPressMsg{Code: tea.KeyHome})
	b.Update(press("/"))
	clickText(t, b, 100, 16, "", "range") // ends typing too
	b.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if res, _ := b.Update(press("enter")); res.Load != nil {
		t.Errorf("enter opens a match in a range: %v", res.Load.Dir)
	}
	if got := joined(b.Selection()); got != "yard/.cache/rose yard/Beds/rose yard/rose.txt" {
		t.Errorf("selection = %q", got)
	}
	// Nothing to sort a match by: no control, no title to click, and the key changes nothing.
	view := strings.Join(plainView(t, b, 100, 16), "\n")
	before := b.Sort()
	b.Act("sort")
	if strings.Contains(view, "sort:") || strings.Contains(view, "NAME ^") || b.Sort() != before || len(b.list.part.heads) != 0 {
		t.Errorf("the matches offer sorting:\n%s", view)
	}
	b.Act("back")
	b.Act("back")
	if got := joined(b.Selection()); got != "yard/.cache/rose yard/Beds/rose yard/rose.txt" || fileRows(b)[0] != ".secret" && fileRows(b)[0] != "Beds" {
		t.Errorf("after the search: %q, rows %q", got, fileRows(b))
	}
}

func TestFileBrowserSorts(t *testing.T) {
	entries := append(optionEntries(), FileEntry{Name: "b.txt", Size: 900, Modified: fileTime}, FileEntry{Name: "B.txt", Size: 900, Modified: fileTime},
		FileEntry{Name: "zero", Size: -1}, FileEntry{Name: "dead", Kind: FileLink})
	for _, tt := range []struct {
		sort FileSort
		want string
	}{
		{FileSort{By: FileSortName}, "aster.txt B.txt b.txt Beds compost current dead notes.txt plan.md zero"},
		{FileSort{By: FileSortName, Descending: true}, "zero plan.md notes.txt dead current compost Beds B.txt b.txt aster.txt"},
		{FileSort{By: FileSortName, Descending: true, DirsFirst: true}, "current compost Beds zero plan.md notes.txt dead B.txt b.txt aster.txt"},
		// By value: 900 B before 2.0 KiB before 10.0 KiB, and by name where the size is the same.
		{FileSort{By: FileSortSize}, "Beds compost current dead zero B.txt b.txt plan.md notes.txt aster.txt"},
		{FileSort{By: FileSortSize, Descending: true, DirsFirst: true}, "Beds compost current aster.txt notes.txt B.txt b.txt plan.md dead zero"},
		{FileSort{By: FileSortModified}, "dead zero aster.txt current Beds plan.md compost B.txt b.txt notes.txt"},
		{FileSort{By: FileSortType}, "Beds compost current dead zero plan.md aster.txt B.txt b.txt notes.txt"},
	} {
		b := optionBrowser(t, i18n.English, func(s *FileBrowserSpec) { s.Sort = tt.sort })
		answerWith(t, b, nil, entries)
		if got := strings.Join(fileRows(b), " "); got != tt.want {
			t.Errorf("%+v:\n got %s\nwant %s", tt.sort, got, tt.want)
		}
		// The order does not depend on the one given, nor on the parts.
		back := slices.Clone(entries)
		slices.Reverse(back)
		load := *b.Load(nil).Load
		for part := range slices.Chunk(back, 3) {
			b.AddEntries(load, part)
		}
		b.EndEntries(load)
		if got := strings.Join(fileRows(b), " "); got != tt.want {
			t.Errorf("%+v in parts:\n got %s\nwant %s", tt.sort, got, tt.want)
		}
	}
	b := loaded(t, i18n.English, nil, entries)
	if got := fileRows(b); got[0] != "notes.txt" || len(got) != len(entries) {
		t.Errorf("without the option the order changed: %q", got)
	}
}

// Every control of the order acts by its key and by a click, and the titles show the direction.
func TestFileBrowserSortsByKeyTitleAndControl(t *testing.T) {
	b := optionLoaded(t, nil)
	markName(t, b, "plan.md")
	want := func(s FileSort) {
		t.Helper()
		if b.Sort() != s {
			t.Errorf("sort = %+v, want %+v", b.Sort(), s)
		}
		if e, _ := b.Selected(); e.Name != "plan.md" {
			t.Errorf("%+v: the mark moved to %q", s, e.Name)
		}
	}
	clickText(t, b, 100, 16, "", "SIZE")
	want(FileSort{By: FileSortSize, DirsFirst: true})
	clickText(t, b, 100, 16, "", "SIZE ^")
	want(FileSort{By: FileSortSize, Descending: true, DirsFirst: true})
	if got := plainView(t, b, 100, 16)[1]; !strings.Contains(got, "SIZE v") {
		t.Errorf("titles = %q", got)
	}
	clickText(t, b, 100, 16, "", "MODIFIED")
	want(FileSort{By: FileSortModified, DirsFirst: true})
	clickText(t, b, 100, 16, "", "NAME")
	want(FileSort{By: FileSortName, DirsFirst: true})
	clickText(t, b, 100, 16, "", "sort: name")
	want(FileSort{By: FileSortSize, DirsFirst: true})
	clickText(t, b, 100, 16, "", "^ ascending")
	want(FileSort{By: FileSortSize, Descending: true, DirsFirst: true})
	clickText(t, b, 100, 16, "", "[x] folders first")
	want(FileSort{By: FileSortSize, Descending: true})
	for _, s := range []struct {
		key  string
		want FileSort
	}{{"F", FileSort{By: FileSortSize, Descending: true, DirsFirst: true}}, {"S", FileSort{By: FileSortSize, DirsFirst: true}},
		{"s", FileSort{By: FileSortModified, DirsFirst: true}}, {"s", FileSort{By: FileSortType, DirsFirst: true}},
		{"s", FileSort{By: FileSortName, DirsFirst: true}}} {
		b.Update(press(s.key))
		want(s.want)
	}
	// A title that is no target of the browser sorts nothing.
	for _, item := range []string{fileHeadRef, fileHeadRef + "0", fileHeadRef + "9", fileHeadRef + "x"} {
		if _, handled := b.Click(MouseResult{Item: item, Handled: true}); handled {
			t.Errorf("click on %q acts", item)
		}
	}
}

func TestFileBrowserSwitchesHiddenEntries(t *testing.T) {
	b := optionBrowser(t, i18n.English, nil)
	entries := append(optionEntries(), FileEntry{Name: "attr", Hidden: true})
	answerWith(t, b, nil, entries)
	if got := fileRows(b); slices.Contains(got, ".secret") || slices.Contains(got, "attr") {
		t.Errorf("hidden entries show: %q", got)
	}
	markName(t, b, "plan.md")
	b.Update(press("."))
	if got := fileRows(b); !slices.Contains(got, ".secret") || !slices.Contains(got, "attr") || !b.ShowsHidden() {
		t.Errorf("hidden entries stay away: %q", got)
	}
	clickText(t, b, 100, 16, "", "[x] hidden entries")
	if got := fileRows(b); slices.Contains(got, ".secret") || b.ShowsHidden() {
		t.Errorf("the control keeps them: %q", got)
	}
	if e, _ := b.Selected(); e.Name != "plan.md" {
		t.Errorf("the mark moved to %q", e.Name)
	}
	// A folder that seems empty says why.
	answerWith(t, b, nil, []FileEntry{{Name: ".a"}})
	if got := strings.Join(plainView(t, b, 100, 16), "\n"); !strings.Contains(got, "Only hidden entries here. Press . to show them.") {
		t.Errorf("view:\n%s", got)
	}
	b = optionBrowser(t, i18n.English, func(s *FileBrowserSpec) { s.Hidden = FileHiddenShown })
	answerWith(t, b, nil, entries)
	if !slices.Contains(fileRows(b), ".secret") {
		t.Error("FileHiddenShown starts without them")
	}
}

func TestFileBrowserChoosesColumns(t *testing.T) {
	b := optionLoaded(t, nil)
	titles := func(w int) string {
		return strings.Join(strings.Fields(plainView(t, b, w, 16)[1]), " ")
	}
	if got := titles(160); got != "NAME ^ SIZE MODIFIED" {
		t.Errorf("titles = %q", got)
	}
	b.Update(press("t"))
	if b.BarActions() != nil {
		t.Error("the actions of the entry stay on offer while no entry shows")
	}
	if res, handled := b.Act("delete"); handled || res.Action != nil {
		t.Errorf("an action runs on an entry that does not show: %+v", res)
	}
	b.Update(press("down")) // date
	b.Update(press("space"))
	clickText(t, b, 80, 16, "Group", "Group") // the row
	clickText(t, b, 80, 16, "Owner", "[")     // the box
	b.Update(press("enter"))                  // the marked row again: owner off
	clickText(t, b, 80, 16, "Rights", "[")
	b.Update(keyPress("up"))
	b.Update(keyPress("up"))
	b.Act("toggle") // size off
	clickText(t, b, 80, 16, "", "done")
	if got := titles(160); got != "NAME ^ RIGHTS GROUP" || b.Columns() != (FileColumns{Rights: true, Group: true}) {
		t.Errorf("titles = %q, columns %+v", got, b.Columns())
	}
	// A column that is off finds no entry; one that is on does.
	if typeFilter(t, b, "gardener"); len(fileRows(b)) != 0 {
		t.Errorf("the owner is found while it is off: %q", fileRows(b))
	}
	b.Act("back")
	if typeFilter(t, b, "root"); len(fileRows(b)) != 1 {
		t.Errorf("the group is not found: %q", fileRows(b))
	}
	b.Act("back")

	// The name stays and the others leave from the last one on.
	all := FileColumns{true, true, true, true, true}
	b = optionBrowser(t, i18n.English, func(s *FileBrowserSpec) { s.Columns = &all })
	answerWith(t, b, nil, optionEntries())
	order := []string{"NAME", "SIZE", "MODIFIED", "RIGHTS", "OWNER", "GROUP"}
	last := len(order)
	for w := 100; w >= 10; w-- {
		got := strings.Fields(strings.ReplaceAll(strings.Split(strings.Join(plainView(t, b, w, 16), "\n"), "\n")[1], "^", ""))
		if len(got) > last || len(got) == 0 || w > 25 && !slices.Equal(got, order[:len(got)]) {
			t.Fatalf("width %d: titles %q after %d columns", w, got, last)
		}
		last = len(got)
	}
	if last != 1 || b.Columns() != all {
		t.Errorf("%d columns at the end, switched %+v", last, b.Columns())
	}
	// Back closes the choice and opens nothing.
	b.Act("columns")
	if res, handled := b.Update(press("esc")); !handled || res.Load != nil || b.choosing {
		t.Errorf("back in the choice = %+v, %v", res, handled)
	}
}

func TestFileBrowserDrawsMarksInOneCell(t *testing.T) {
	signs := []struct{ sign, want string }{{"M", "M"}, {"●", "●"}, {"", " "}, {"MM", "?"}, {"\x1b", "?"}, {"\n", "?"}, {"世", "?"},
		{"\u202e", "?"}, {"e\u0301", "?"}, {"\xff", "?"}, {"\u200b", "?"}, {"🔒", "?"}}
	var entries []FileEntry
	for i, s := range signs {
		entries = append(entries, FileEntry{Name: fmt.Sprintf("bed%02d", i), Mark: FileMark{s.sign, StyleFail}})
	}
	b := optionBrowser(t, i18n.English, nil)
	answerWith(t, b, nil, entries)
	for look, st := range looks(t) {
		out, _ := b.View(st, 80, 24)
		lines := strings.Split(ansi.Strip(out), "\n")
		for i, s := range signs {
			if got, want := lines[3+i], fmt.Sprintf("[ ] %s bed%02d", s.want, i); !strings.Contains(got, want) {
				t.Errorf("%s: sign %q: %q, want %q", look, s.sign, got, want)
			}
		}
	}
	b = optionBrowser(t, i18n.English, func(s *FileBrowserSpec) { s.Marks = false })
	answerWith(t, b, nil, entries)
	if got := plainView(t, b, 80, 24)[3]; !strings.Contains(got, "[ ] bed00") {
		t.Errorf("marks without the option: %q", got)
	}
}

func TestFileBrowserOpensALinkOnlyWhereTheApplicationSays(t *testing.T) {
	b := optionLoaded(t, nil)
	markName(t, b, "current")
	res, _ := b.Act("enter")
	if res.Load == nil || !slices.Equal(res.Load.Dir, []string{"yard", "current"}) {
		t.Fatalf("enter on the link = %+v", res)
	}
	if up, _ := b.Act("back"); up.Load == nil || !slices.Equal(up.Load.Dir, []string{"yard"}) {
		t.Errorf("back = %+v", up)
	}
	answerWith(t, b, nil, []FileEntry{{Name: "link", Kind: FileLink}})
	if res, _ := b.Act("enter"); res.Load != nil || res.Action == nil {
		t.Errorf("a link is followed by default: %+v", res)
	}
	answerWith(t, b, nil, []FileEntry{{Name: "file", OpenLink: true}})
	if res, _ := b.Act("enter"); res.Load != nil {
		t.Errorf("a file opens as a folder: %+v", res)
	}
}

func TestFileBrowserShowsPartsAtOnce(t *testing.T) {
	b := optionBrowser(t, i18n.English, nil)
	load := *b.Load(nil).Load
	if got := strings.Join(plainView(t, b, 100, 16), "\n"); !strings.Contains(got, "Loading…") || strings.Contains(got, "so far") {
		t.Errorf("before the first part:\n%s", got)
	}
	if ok, err := b.AddEntries(load, optionEntries()[:4]); !ok || err != nil {
		t.Fatalf("AddEntries = %v, %v", ok, err)
	}
	if got := plainView(t, b, 100, 16)[0]; !b.Loading() || !strings.Contains(got, "Loading… 4 so far") {
		t.Errorf("loading %v, path line %q", b.Loading(), got)
	}
	if res, _ := b.Act("new"); res.Action == nil || !res.Action.HasEntry {
		t.Errorf("no action while loading: %+v", res)
	}
	b.AddEntries(load, nil)
	if !b.EndEntries(load) || b.Loading() {
		t.Error("the answer does not end")
	}
	if got := strings.Join(plainView(t, b, 100, 16), "\n"); strings.Contains(got, "Loading") {
		t.Errorf("after the end:\n%s", got)
	}
	// After the end, and for a folder left, parts and ends are late.
	if ok, _ := b.AddEntries(load, []FileEntry{{Name: "late"}}); ok || b.EndEntries(load) {
		t.Error("a part after the end is taken")
	}
	next := *b.Load([]string{"pots"}).Load
	if ok, _ := b.AddEntries(load, []FileEntry{{Name: "late"}}); ok || b.EndEntries(load) || !b.Loading() || len(fileRows(b)) != 0 {
		t.Error("a part for a folder left is taken")
	}
	// An empty folder.
	b.EndEntries(next)
	if got := strings.Join(plainView(t, b, 100, 16), "\n"); !strings.Contains(got, "This folder is empty.") {
		t.Errorf("empty folder:\n%s", got)
	}
	// The whole list after parts replaces them; a failure does as well.
	load = *b.Load(nil).Load
	b.AddEntries(load, []FileEntry{{Name: "a"}, {Name: "b"}})
	b.Act("down")
	if ok, err := b.SetEntries(load, []FileEntry{{Name: "b"}, {Name: "c"}}); !ok || err != nil {
		t.Errorf("SetEntries after a part = %v, %v", ok, err)
	}
	if e, _ := b.Selected(); e.Name != "b" || len(fileRows(b)) != 2 {
		t.Errorf("marked %q of %q", e.Name, fileRows(b))
	}
	load = *b.Load(nil).Load
	b.AddEntries(load, []FileEntry{{Name: "a"}})
	if !b.SetError(load, fmt.Errorf("denied")) || len(fileRows(b)) != 0 {
		t.Error("the parts of a failed folder stay")
	}
}

// The names of all parts are checked together, and a bad one refuses the whole folder.
func TestFileBrowserRefusesTheFolderForABadNameInALatePart(t *testing.T) {
	for _, bad := range []string{"a", "..", "x/y", "", "a\x00"} {
		b := optionBrowser(t, i18n.English, nil)
		load := *b.Load(nil).Load
		b.AddEntries(load, []FileEntry{{Name: "a"}, {Name: "b"}})
		ok, err := b.AddEntries(load, []FileEntry{{Name: "c"}, {Name: bad}})
		if !ok || err == nil || b.Loading() || len(fileRows(b)) != 0 {
			t.Errorf("%q: %v, %v, rows %q", bad, ok, err, fileRows(b))
		}
		if got := strings.Join(plainView(t, b, 100, 12), "\n"); !strings.Contains(got, "invalid name") {
			t.Errorf("%q: the refusal is not shown:\n%s", bad, got)
		}
		if ok, _ := b.AddEntries(load, []FileEntry{{Name: "d"}}); ok || b.EndEntries(load) {
			t.Errorf("%q: the refused folder takes another part", bad)
		}
	}
}

// While parts come in, the marked entry stays on its line of the screen, also where others sort in above it.
func TestFileBrowserPartsMoveNeitherMarkNorPage(t *testing.T) {
	for _, by := range []FileSortBy{FileSortNone, FileSortName} {
		b := optionBrowser(t, i18n.English, func(s *FileBrowserSpec) {
			if s.Sort = (FileSort{By: by}); by == FileSortNone {
				s.Keys.Sort, s.Keys.Reverse, s.Keys.DirsFirst = "", "", ""
			}
		})
		load := *b.Load(nil).Load
		part := func(n int) (out []FileEntry) {
			for i := range 40 {
				out = append(out, FileEntry{Name: fmt.Sprintf("bed%03d", i*10+n), Size: int64(i)})
			}
			return out
		}
		b.AddEntries(load, part(5))
		b.Act("pagedown")
		for range 15 {
			b.Act("down")
		}
		lineOf := func() (int, string) {
			for y, l := range plainView(t, b, 80, 20) {
				if strings.HasPrefix(l, ">") {
					return y, strings.Fields(l)[3]
				}
			}
			return -1, ""
		}
		y, name := lineOf()
		for _, n := range []int{3, 8, 1, 9} {
			b.AddEntries(load, part(n))
			if gotY, got := lineOf(); gotY != y || got != name {
				t.Errorf("sort %d: the mark moved from %s on line %d to %s on line %d", by, name, y, got, gotY)
			}
		}
		if by == FileSortName && !slices.IsSorted(fileRows(b)) {
			t.Errorf("rows out of order: %q", fileRows(b))
		}
	}
}

// A reload in parts finds the marked entry again in the part that brings it, unless the user moved on.
func TestFileBrowserReloadInPartsKeepsTheMark(t *testing.T) {
	for _, move := range []bool{false, true} {
		b := optionLoaded(t, nil)
		markName(t, b, "plan.md")
		res, _ := b.Act("reload")
		entries := optionEntries()
		b.AddEntries(*res.Load, entries[:4])
		want := "plan.md"
		if move {
			b.Act("down")
			e, _ := b.Selected()
			want = e.Name
		}
		b.AddEntries(*res.Load, entries[4:])
		b.EndEntries(*res.Load)
		if e, _ := b.Selected(); e.Name != want {
			t.Errorf("moved %v: marked %q, want %q", move, e.Name, want)
		}
	}
}

// Parts that come while the matches of a search show wait for the folder to be shown again.
func TestFileBrowserKeepsPartsBehindASearch(t *testing.T) {
	b := optionBrowser(t, i18n.English, nil)
	load := *b.Load(nil).Load
	b.AddEntries(load, optionEntries()[:2])
	r := typeFilter(t, b, "*rose")
	b.AddEntries(load, optionEntries()[2:])
	b.EndEntries(load)
	b.SetMatches(*r.Search, FileFound{Matches: []FileMatch{{Path: []string{"rose"}}}})
	if got := fileRows(b); !slices.Equal(got, []string{"rose"}) {
		t.Errorf("rows = %q", got)
	}
	b.Act("back")
	b.Act("back")
	if got := strings.Join(fileRows(b), " "); got != "Beds compost current aster.txt notes.txt plan.md" {
		t.Errorf("rows = %q", got)
	}
}

// Every function of an option has a key the footer names and a control to click.
func TestFileBrowserNamesEveryOptionInTheFooterAndTheStatusLine(t *testing.T) {
	b := optionLoaded(t, nil)
	_, targets := b.View(looks(t)["noneascii"], 80, 20)
	for _, id := range []ActionID{"toggle", "range", "unselect", "sort", "reverse", "dirsfirst", "hidden", "columns"} {
		if !slices.ContainsFunc(b.Hints(), func(h Hint) bool { return h.Action == id }) {
			t.Errorf("%s has no hint", id)
		}
		if !slices.ContainsFunc(targets, func(tg Target) bool { return tg.Action == id && tg.Item != "" }) {
			t.Errorf("%s has no target", id)
		}
	}
	// None of the keys types into a filter instead of acting there, and none acts on a typed character.
	b.Update(press("/"))
	for _, key := range []string{"s", "v", "u", "t"} {
		b.Update(press(key))
	}
	if b.list.Query() != "svut" || b.ranging() || b.choosing {
		t.Errorf("query = %q", b.list.Query())
	}
}

func TestFileBrowserOptionsViewKeepsItsSize(t *testing.T) {
	states := map[string]func(*FileBrowser){"rows": func(*FileBrowser) {}, "range": func(b *FileBrowser) { b.Act("range") },
		"columns": func(b *FileBrowser) { b.Act("columns") },
		"loading": func(b *FileBrowser) { b.AddEntries(*b.Load(nil).Load, optionEntries()) }}
	for state, set := range states {
		b := optionLoaded(t, nil)
		set(b)
		for look, st := range looks(t) {
			for w := 0; w <= 110; w += 3 {
				for h := 0; h <= 16; h++ {
					out, targets := b.View(st, w, h)
					lines := strings.Split(out, "\n")
					if h > 0 && len(lines) != h {
						t.Fatalf("%s %s %dx%d: %d lines", state, look, w, h, len(lines))
					}
					for _, l := range lines {
						if got := ansi.StringWidth(l); h > 0 && got != w {
							t.Fatalf("%s %s %dx%d: line is %d cells: %q", state, look, w, h, got, l)
						}
					}
					for _, tg := range targets {
						if tg.Rect.X < 0 || tg.Rect.Y < 0 || tg.Rect.X+tg.Rect.Width > w || tg.Rect.Y >= h {
							t.Fatalf("%s %s %dx%d: target %+v outside", state, look, w, h, tg)
						}
					}
				}
			}
		}
	}
}

// inOptionState loads an option browser in parts and brings it into state.
func inOptionState(t *testing.T, state string, lang i18n.Lang, edit func(*FileBrowserSpec)) *FileBrowser {
	t.Helper()
	b := optionBrowser(t, lang, func(s *FileBrowserSpec) {
		s.Columns = &FileColumns{true, true, true, true, true}
		if edit != nil {
			edit(s)
		}
	})
	load := *b.Load([]string{"yard"}).Load
	b.AddEntries(load, optionEntries())
	for _, n := range []string{"compost", "notes.txt"} {
		markName(t, b, n)
		b.Act("toggle")
	}
	if state != "parts" {
		b.EndEntries(load)
	}
	switch state {
	case "range":
		markName(t, b, "compost")
		b.Act("range")
		b.Act("down")
		b.Act("down")
	case "columns":
		b.Act("columns")
	case "hits":
		r := typeFilter(t, b, "*rose")
		b.SetMatches(*r.Search, FileFound{Matches: []FileMatch{{Path: []string{"yard", "Beds", "rose"}, Kind: FileDir},
			{Path: []string{"yard", "rose.txt"}}}, End: FileSearchTimeLimit, Limit: 3})
		b.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		b.Act("toggle")
	}
	return b
}

func TestGoldenFileBrowserOptions(t *testing.T) {
	for _, state := range []string{"selected", "range", "columns", "parts", "hits"} {
		for _, tt := range []struct {
			variant, look string
			lang          i18n.Lang
			w             int
		}{
			{"80", "noneascii", i18n.English, 80},
			{"80.dark", "dark", i18n.English, 80},
			{"80.de", "noneascii", i18n.German, 80},
			{"160", "noneascii", i18n.English, 160},
			{"160.dark", "dark", i18n.English, 160},
			{"160.de", "noneascii", i18n.German, 160},
		} {
			name := "filebrowser.options." + state + "." + tt.variant + ".golden"
			t.Run(name, func(t *testing.T) {
				b := inOptionState(t, state, tt.lang, nil)
				out, _ := b.View(looks(t)[tt.look], tt.w, 16)
				checkGolden(t, name, out+"\n")
			})
		}
	}
}

func TestFileBrowserMarksRightAndNames(t *testing.T) {
	long := "a-very-long-file-name-that-does-not-fit-any-narrow-row.txt"
	entries := []FileEntry{{Name: long, Mark: FileMark{"M", StyleWarn}}, {Name: "old.txt", Mark: FileMark{Style: StyleHint}},
		{Name: "beds", Kind: FileDir, Mark: FileMark{"A", StyleOK}}}
	for _, tree := range []*FileTree{nil, {}} {
		b := optionBrowser(t, i18n.English, func(s *FileBrowserSpec) { s.MarksRight, s.MarkNames, s.Tree = true, true, tree })
		answerWith(t, b, nil, entries)
		markName(t, b, long)
		for look, st := range looks(t) {
			for _, width := range []int{30, 80} {
				out, _ := b.View(st, width, 16)
				plain := ansi.Strip(out)
				row := func(part string) string {
					for _, l := range strings.Split(plain, "\n") {
						if strings.Contains(l, part) {
							return strings.TrimRight(l, " ")
						}
					}
					t.Fatalf("%s %d: no %q in\n%s", look, width, part, plain)
					return ""
				}
				if got := row("a-very"); !strings.Contains(got+" ", " M ") || strings.Contains(got, "[ ] M") {
					t.Errorf("%s %d: sign of the cut name: %q", look, width, got)
				}
				if got := row("beds/"); !strings.Contains(got+" ", " A ") {
					t.Errorf("%s %d: sign of the folder: %q", look, width, got)
				}
				for _, want := range []string{st.Render(StyleOK, "beds/"), st.Render(StyleHint, "old.txt")} {
					if !strings.Contains(out, want) {
						t.Errorf("%s %d: name not in its colour %q in\n%q", look, width, want, out)
					}
				}
			}
		}
	}
}

func TestFileBrowserMarksOfMatches(t *testing.T) {
	b := optionBrowser(t, i18n.English, func(s *FileBrowserSpec) { s.MarksRight, s.MarkNames = true, true })
	answerWith(t, b, nil, []FileEntry{{Name: "rose"}})
	r := typeFilter(t, b, "*rose")
	b.SetMatches(*r.Search, FileFound{Matches: []FileMatch{{Path: []string{"rose"}, Mark: FileMark{"M", StyleWarn}}}})
	st := looks(t)["dark"]
	out, _ := b.View(st, 80, 16)
	if !strings.Contains(out, st.Render(StyleWarn, "rose")) || !strings.Contains(ansi.Strip(out), "rose M") {
		t.Errorf("match without its mark:\n%s", ansi.Strip(out))
	}
}

func TestFileBrowserMarkOptionsNeedMarks(t *testing.T) {
	keys, err := NewKeymap(optionActions(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	for _, edit := range []func(*FileBrowserSpec){func(s *FileBrowserSpec) { s.MarksRight = true },
		func(s *FileBrowserSpec) { s.MarkNames = true }} {
		spec := optionSpec()
		spec.Marks = false
		edit(&spec)
		if _, err := NewFileBrowser(spec, keys, newTranslator(t, i18n.English, fileCatalog(), keys)); err == nil {
			t.Errorf("accepted without Marks: %+v", spec)
		}
	}
}
