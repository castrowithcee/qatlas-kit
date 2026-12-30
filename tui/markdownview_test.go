package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/markdown"
)

func markdownKeys() MarkdownViewKeys {
	return MarkdownViewKeys{Up: "up", Down: "down", PageUp: "pageup", PageDown: "pagedown", First: "first", Last: "last",
		Search: "search", Enter: "enter", Back: "back", NextMatch: ActionLogNextMatch, PrevMatch: ActionLogPrevMatch,
		NextLink: ActionMarkdownNextLink, PrevLink: ActionMarkdownPrevLink}
}

func markdownKeymap(t testing.TB) *Keymap {
	t.Helper()
	keys, err := NewKeymap(append(append(sampleActions(), LogViewActions()...), MarkdownViewActions()...), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

// rawMarkdown is a view of text before any command of Parse ran.
func rawMarkdown(t testing.TB, spec MarkdownViewSpec, lang i18n.Lang, text string) *MarkdownView {
	t.Helper()
	keys := markdownKeymap(t)
	spec.Keys = markdownKeys()
	tr, err := NewTranslator(lang, nil, keys)
	if err != nil {
		t.Fatal(err)
	}
	v, err := NewMarkdownView(spec, keys, tr)
	if err != nil {
		t.Fatal(err)
	}
	v.SetText(text)
	return v
}

func newMarkdown(t testing.TB, spec MarkdownViewSpec, lang i18n.Lang, text string) *MarkdownView {
	t.Helper()
	v := rawMarkdown(t, spec, lang, text)
	settle(v)
	return v
}

// settle runs the commands of v as the runtime does.
func settle(v *MarkdownView) {
	for cmd := v.Parse(); cmd != nil; cmd = v.Parse() {
		v.Handle(cmd())
	}
}

// markdownScreen is the text of a drawing without its status row and blanks at the ends.
func markdownScreen(t *testing.T, v *MarkdownView, look string, w, h int) []string {
	t.Helper()
	out, _ := v.View(looks(t)[look], w, h)
	rows := strings.Split(ansi.Strip(out), "\n")
	for i := range rows {
		rows[i] = strings.TrimRight(rows[i], " ▕▐|#")
	}
	return rows[:len(rows)-1]
}

func (v *MarkdownView) typeQuery(text string) {
	v.Update(typed('/'))
	for _, r := range text {
		v.Update(typed(r))
	}
}

func TestNewMarkdownViewRejectsWhatCannotWork(t *testing.T) {
	keys := markdownKeymap(t)
	text := newTranslator(t, i18n.English, nil, keys)
	for _, tt := range []struct {
		name string
		edit func(*MarkdownViewSpec)
		want string
	}{
		{"negative limit", func(s *MarkdownViewSpec) { s.MaxBytes = -1 }, "must be from 0"},
		{"limit over the maximum", func(s *MarkdownViewSpec) { s.MaxBytes = MarkdownMaxBytes + 1 }, "must be from 0"},
		{"unknown action", func(s *MarkdownViewSpec) { s.Keys.NextLink = "fold" }, "no action of the key table"},
		{"missing key", func(s *MarkdownViewSpec) { s.Keys.PrevLink = "" }, "previous link key is missing"},
		{"shared action", func(s *MarkdownViewSpec) { s.Keys.NextLink = ActionLogNextMatch }, "also the next match key"},
	} {
		spec := MarkdownViewSpec{Keys: markdownKeys()}
		tt.edit(&spec)
		if _, err := NewMarkdownView(spec, keys, text); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: err = %v, want %q", tt.name, err, tt.want)
		}
	}
	spec := MarkdownViewSpec{Keys: markdownKeys(), MaxBytes: MarkdownMaxBytes}
	spec.Keys.First, spec.Keys.Last = "", ""
	if _, err := NewMarkdownView(spec, keys, text); err != nil {
		t.Errorf("a valid spec is refused: %v", err)
	}
	if _, err := NewMarkdownView(MarkdownViewSpec{Keys: markdownKeys()}, nil, text); err == nil {
		t.Error("a missing key table is accepted")
	}
}

// Its actions stand in a table beside those of the other views.
func TestMarkdownViewActionsFitATable(t *testing.T) {
	actions := slices.Concat(StandardActions(), EditorActions(), LogViewActions(), TextViewActions(), MarkdownViewActions(), EditorFormatActions())
	if _, err := NewKeymap(actions, CharsetUnicode); err != nil {
		t.Fatal(err)
	}
}

func markdownNumbered(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "Bed %04d holds **roses**.\n\n", i)
	}
	return b.String()
}

func TestMarkdownViewScrolls(t *testing.T) {
	v := newMarkdown(t, MarkdownViewSpec{}, i18n.English, markdownNumbered(50))
	screen := func() string { return strings.Join(markdownScreen(t, v, "noneascii", 60, 9), "\n") }
	first := screen()
	if !strings.HasPrefix(first, "  Bed 0000 holds **roses**.\n\n  Bed 0001") {
		t.Fatalf("first page:\n%s", first)
	}
	v.Update(keyOf("down"))
	if got := screen(); !strings.HasPrefix(got, "\n  Bed 0001") {
		t.Errorf("a row down:\n%s", got)
	}
	v.Update(keyOf("up"))
	v.Update(keyOf("pgdown"))
	if got := screen(); !strings.HasPrefix(got, "\n  Bed 0004") {
		t.Errorf("a page down keeps the last row of the page:\n%s", got)
	}
	v.Update(keyOf("end"))
	last := screen()
	if !strings.HasSuffix(last, "\n  Bed 0049 holds **roses**.") || strings.Count(last, "\n") != 7 {
		t.Errorf("end:\n%s", last)
	}
	v.Update(keyOf("down"))
	v.Wheel(5)
	if got := screen(); got != last {
		t.Errorf("it scrolls past the end:\n%s", got)
	}
	v.Update(keyOf("home"))
	v.Wheel(1)
	if got := screen(); !strings.HasPrefix(got, "\n  Bed 0002") {
		t.Errorf("a notch of the wheel:\n%s", got)
	}
	v.Wheel(-9)
	if got := screen(); got != first {
		t.Errorf("the wheel stops at the top:\n%s", got)
	}
}

// Every row shows once on the way down and once on the way up, also in pieces higher than the view.
func TestMarkdownViewScrollsThroughEveryRow(t *testing.T) {
	v := newMarkdown(t, MarkdownViewSpec{}, i18n.English, markdownSample+"\n\n"+strings.Repeat("many words in one line ", 60))
	all := markdownScreen(t, v, "noneascii", 30, 400)
	for len(all) > 0 && all[len(all)-1] == "" {
		all = all[:len(all)-1]
	}
	page := func() []string { return markdownScreen(t, v, "noneascii", 30, 8) }
	n := len(all) - 7
	for i := range n + 1 {
		if got := page(); !slices.Equal(got, all[i:i+7]) {
			t.Fatalf("row %d down: %q, want %q", i, got, all[i:i+7])
		}
		v.Act("down")
	}
	for i := n; i >= 0; i-- {
		if got := page(); !slices.Equal(got, all[i:i+7]) {
			t.Fatalf("row %d up: %q, want %q", i, got, all[i:i+7])
		}
		v.Act("up")
	}
}

func TestMarkdownViewKeepsTheTopInAnotherWidth(t *testing.T) {
	v := newMarkdown(t, MarkdownViewSpec{}, i18n.English, "# Title\n\n"+markdownWords(400))
	v.View(looks(t)["dark"], 50, 10)
	v.Wheel(12)
	top := markdownScreen(t, v, "dark", 50, 10)[0]
	word := strings.Fields(top)[0]
	for _, w := range []int{90, 21, 50, 8, 120} {
		if got := markdownScreen(t, v, "dark", w, 10); !strings.Contains(strings.ReplaceAll(strings.Join(got[:3], ""), " ", ""), word) {
			t.Errorf("width %d: %q is gone from the top: %q", w, word, got[:3])
		}
	}
}

func markdownWords(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "word%03d ", i)
	}
	return b.String()
}

func TestMarkdownViewShowsTheTextUntilItIsFormatted(t *testing.T) {
	text := markdownNumbered(40)
	v := rawMarkdown(t, MarkdownViewSpec{}, i18n.English, text)
	v.View(looks(t)["noneascii"], 70, 10)
	cmd := v.Parse()
	if cmd == nil || v.Parse() != nil {
		t.Fatal("not exactly one command runs")
	}
	v.Wheel(4)
	screen := markdownScreen(t, v, "noneascii", 70, 10)
	if screen[0] != "  Bed 0006 holds **roses**." {
		t.Fatalf("the text does not stand as it is: %q", screen)
	}
	out, _ := v.View(looks(t)["noneascii"], 70, 10)
	if !strings.Contains(out, "lines 13-21 of 80, formatting") {
		t.Errorf("no word on what runs:\n%s", out)
	}
	msg := cmd()
	if v.formatted {
		t.Fatal("the command changes the view beside the event loop")
	}
	if !v.Handle(msg) || v.Handle(tea.KeyPressMsg{}) {
		t.Error("Handle takes the wrong message")
	}
	if got := markdownScreen(t, v, "dark", 70, 10)[0]; got != "  Bed 0006 holds roses." {
		t.Errorf("the place on top is lost: %q", got)
	}
	if v.Parse() != nil {
		t.Error("a command although nothing is due")
	}
}

// The view draws, scrolls and searches beside each of its commands; the race detector watches.
func TestMarkdownViewWorksBesideItsCommands(t *testing.T) {
	highlight := func(string, string) [][]TextSpan { return [][]TextSpan{{{Start: 0, End: 2, Role: TextRoleKey}}} }
	st := looks(t)["dark"]
	for _, limit := range []int{0, 100} {
		v := rawMarkdown(t, MarkdownViewSpec{MaxBytes: limit, Highlight: highlight}, i18n.English, strings.Repeat(markdownSample+"\n\n", 40))
		for cmd := v.Parse(); cmd != nil; cmd = v.Parse() {
			result := make(chan tea.Msg)
			go func() { result <- cmd() }()
			for done := false; !done; {
				v.View(st, 80, 20)
				v.Wheel(1)
				v.typeQuery("w")
				v.Act("back")
				select {
				case msg := <-result:
					done = v.Handle(msg)
				default:
				}
			}
		}
	}
}

func TestMarkdownViewDropsAStaleResult(t *testing.T) {
	v := rawMarkdown(t, MarkdownViewSpec{}, i18n.English, "# old")
	other := rawMarkdown(t, MarkdownViewSpec{}, i18n.English, "# other")
	old := v.Parse()
	v.SetText("# new")
	if v.Parse() != nil {
		t.Error("a second command starts beside the first")
	}
	msg := old()
	if other.Handle(msg) {
		t.Error("another view takes the message")
	}
	if v.Handle(msg); v.formatted || markdownScreen(t, v, "noneascii", 30, 5)[0] != "  # new" {
		t.Error("the result for the old text shows")
	}
	if settle(v); markdownScreen(t, v, "noneascii", 30, 5)[0] != "  new" {
		t.Error("the new text is not formatted")
	}
}

func TestMarkdownViewAtItsLimit(t *testing.T) {
	text := "# Beds\n\nroses and\nferns\n"
	v := newMarkdown(t, MarkdownViewSpec{MaxBytes: len(text)}, i18n.English, text)
	if got := markdownScreen(t, v, "noneascii", 60, 8); got[0] != "  Beds" {
		t.Errorf("a text at the limit is not formatted: %q", got)
	}
	v = newMarkdown(t, MarkdownViewSpec{MaxBytes: len(text) - 1}, i18n.English, text)
	out, _ := v.View(looks(t)["noneascii"], 90, 8)
	if !strings.Contains(out, "# Beds") || !strings.Contains(out, "roses and ") || !strings.Contains(out, "ferns") ||
		!strings.Contains(out, "too large to format, shown as text") {
		t.Errorf("a text over the limit:\n%s", out)
	}
	if out, _ = v.View(looks(t)["noneascii"], 40, 8); !strings.Contains(out, "as text") {
		t.Errorf("a narrow view hides that the text is not formatted:\n%s", out)
	}
	if v.typeQuery("ferns"); len(v.hits) != 1 {
		t.Errorf("a search over the limit finds %d", len(v.hits))
	}
}

// Before the command of a text too large to read at a key, a search does not claim that nothing matches.
func TestMarkdownViewSearchWaitsForALargeText(t *testing.T) {
	v := rawMarkdown(t, MarkdownViewSpec{}, i18n.English, strings.Repeat("- some moss\n", markdownFindBytes/11))
	v.typeQuery("moss")
	out, _ := v.View(looks(t)["noneascii"], 80, 8)
	if strings.Contains(out, "match") {
		t.Errorf("the search answers without having read the text:\n%s", out)
	}
	if settle(v); len(v.hits) != len(v.lines) {
		t.Errorf("%d matches in %d lines", len(v.hits), len(v.lines))
	}
}

func TestMarkdownViewSearch(t *testing.T) {
	v := newMarkdown(t, MarkdownViewSpec{}, i18n.English,
		"# Rose\n\nA **ro**se here.\n\n"+strings.Repeat("- fern\n", 30)+"\n| a | b |\n|---|---|\n| ro | se |\n| ROSE | x |\n\n```\nmy rose\n```\n[Rosie](http://rose.example)\n")
	v.View(looks(t)["dark"], 60, 8)
	v.typeQuery("rose")
	// The heading, across bold text, the cell, the code and the target of the link, but not across two cells.
	if len(v.hits) != 5 {
		t.Fatalf("hits %v", v.hits)
	}
	v.Update(keyOf("enter"))
	seen := []string{}
	for range 6 {
		screen, _ := v.View(looks(t)["dark"], 60, 8)
		for _, row := range strings.Split(screen, "\n") {
			if strings.HasPrefix(ansi.Strip(row), "▌ ") {
				seen = append(seen, strings.TrimRight(ansi.Strip(row)[len("▌ "):], " ▕▐"))
			}
		}
		v.Update(typed(']'))
	}
	want := []string{"Rose", "A rose here.", "ROSE │ x", "│ my rose", "Rosie (http://rose.example)", "Rose"}
	if !slices.Equal(seen, want) {
		t.Errorf("steps %q, want %q", seen, want)
	}
	v.Update(typed('['))
	v.Update(typed('['))
	if v.cur != v.hits[4] {
		t.Errorf("backwards to %d", v.cur)
	}
	if !v.Update(keyOf("esc")) || v.needle != "" || v.Update(keyOf("esc")) {
		t.Error("back does not clear the search once")
	}
	v.Update(typed('/'))
	if !v.Paste("fe\nrn") || v.Query() != "fe rn" || v.Input() != InputText || !v.Searching() {
		t.Errorf("pasted %q", v.Query())
	}
}

// A long line stands in several pieces, and a match across two of them is found and marked in both.
func TestMarkdownViewSearchAcrossPiecesOfALine(t *testing.T) {
	text := strings.Repeat("x", markdownPieceBytes-3) + "needle" + strings.Repeat("y", 5000)
	v := newMarkdown(t, MarkdownViewSpec{}, i18n.English, "```\n"+text+"\n```\n")
	if len(v.doc.pieces) != 3 {
		t.Fatalf("%d pieces", len(v.doc.pieces))
	}
	v.View(looks(t)["dark"], 60, 12)
	v.typeQuery("NEEDLE")
	if v.Update(keyOf("enter")); len(v.hits) != 1 {
		t.Fatalf("hits %v", v.hits)
	}
	marked := ""
	for i := range 2 {
		for c, on := range v.doc.found.in(i, v.needle, v.rows(i).ends) {
			if on {
				marked += v.doc.fields(i, markdownMarksNone)[0][c].text
			}
		}
	}
	if marked != "needle" {
		t.Errorf("marked %q", marked)
	}
	if s := strings.Join(markdownScreen(t, v, "dark", 60, 12), ""); !strings.Contains(s, "xxxnee") || !strings.Contains(s, "dleyyy") {
		t.Errorf("the match is out of sight: %q", s)
	}
}

const markdownLinks3 = "[one](docs/a.md) and [two](https://example.org/b \"B\")\n\n"

func TestMarkdownViewLinksByKey(t *testing.T) {
	v := newMarkdown(t, MarkdownViewSpec{}, i18n.English, markdownLinks3+strings.Repeat("- fern\n", 40)+"\n![rose](img/rose.png)\n")
	st := looks(t)["dark"]
	v.View(st, 80, 10)
	if v.Update(keyOf("enter")) {
		t.Error("enter without a current link is taken")
	}
	if _, ok := v.TakeLink(); ok {
		t.Error("a link nobody opened")
	}
	open := func() markdown.Link {
		t.Helper()
		if !v.Update(keyOf("enter")) {
			t.Fatal("enter on a link is left to the application")
		}
		l, ok := v.TakeLink()
		if _, again := v.TakeLink(); !ok || again {
			t.Fatal("not exactly one link opened")
		}
		return l
	}
	v.Update(typed('>'))
	if got := open(); got != (markdown.Link{Destination: "docs/a.md"}) {
		t.Errorf("first link %+v", got)
	}
	v.Update(typed('>'))
	if got := open(); got != (markdown.Link{Destination: "https://example.org/b", Title: "B"}) {
		t.Errorf("second link %+v", got)
	}
	out, _ := v.View(st, 80, 10)
	if !strings.Contains(ansi.Strip(out), "Open link 2/3") {
		t.Errorf("no button for the current link:\n%s", ansi.Strip(out))
	}
	v.Update(typed('>'))
	if out, _ = v.View(st, 80, 10); !strings.Contains(ansi.Strip(out), "rose (img/rose.png)") {
		t.Errorf("the next link is out of sight:\n%s", ansi.Strip(out))
	}
	// Out of sight enter brings it back first.
	v.Update(keyOf("home"))
	v.View(st, 80, 10)
	v.Update(keyOf("enter"))
	if _, ok := v.TakeLink(); ok {
		t.Error("enter opens a link out of sight")
	}
	v.View(st, 80, 10)
	if got := open(); got != (markdown.Link{Destination: "img/rose.png", Image: true}) {
		t.Errorf("image %+v", got)
	}
	v.Update(typed('>'))
	if v.link != 0 {
		t.Errorf("no way round: %d", v.link)
	}
	v.Update(typed('<'))
	if v.link != 2 {
		t.Errorf("no way back: %d", v.link)
	}
	v.SetText("no link")
	settle(v)
	if v.Act(ActionMarkdownNextLink); v.link != -1 || v.Update(keyOf("enter")) {
		t.Error("a link of the old text stays")
	}
}

func TestMarkdownViewLinksByMouse(t *testing.T) {
	v := newMarkdown(t, MarkdownViewSpec{}, i18n.English, markdownLinks3+"| a |\n|---|\n| [cell](c) |\n")
	rows, m := framed(t, v.View, "dark", 80, 10)
	click := func(m *MouseMap, sub string) MouseResult {
		t.Helper()
		x, y := at(t, rows, sub)
		return m.Handle(tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseLeft})
	}
	for sub, want := range map[string]string{"one": "docs/a.md", "(docs": "docs/a.md", "two": "https://example.org/b", "cell": "c"} {
		r := click(m, sub)
		if !v.Click(r) {
			t.Errorf("%s: a click on a link does nothing", sub)
		}
		if got, ok := v.TakeLink(); !ok || got.Destination != want {
			t.Errorf("%s: opened %q %v", sub, got.Destination, ok)
		}
		r.Double = true
		if v.Click(r); v.asked != nil {
			t.Errorf("%s: a double click opens twice", sub)
		}
	}
	if v.Click(click(m, "and")) || v.asked != nil {
		t.Error("a click beside a link opens one")
	}
	// A drag that starts on a link selects.
	var s TextSelection
	x, y := at(t, rows, "one")
	if got, _ := drag(&s, m, x, y, x+20, y); got != "one (docs/a.md) and t" {
		t.Errorf("selected %q", got)
	}
	// A click on the frame of a text that is gone opens nothing of the new one.
	r := click(m, "one")
	v.SetText("[evil](http://evil.example)")
	if v.Click(r) || v.asked != nil {
		t.Error("a click of the old screen opens a link of the new text")
	}
}

func TestMarkdownViewSelection(t *testing.T) {
	text := "# Beds\n\nA **bold** word\n\n- one\n- [x] two\n  1. in\n\n| a | b |\n|--|--|\n| c | d |\n\n```\nx\ty\n\n```\n\n---\n\n> end"
	v := newMarkdown(t, MarkdownViewSpec{}, i18n.English, text)
	rows, m := framed(t, v.View, "dark", 50, 30)
	var s TextSelection
	if got, _ := drag(&s, m, 1, 1, 48, 29); got != "Beds\n\nA bold word\n\n• one\n[x] two\n    1. in\n\na\tb\nc\td\n\nx    y\n\n\n\n\nend" {
		t.Errorf("all: %q", got)
	}
	x0, y0 := at(t, rows, "bold")
	x1, y1 := at(t, rows, "wo")
	if got, _ := drag(&s, m, x0, y0, x1, y1); got != "bold w" {
		t.Errorf("part: %q", got)
	}
	if out, _ := v.View(looks(t)["dark"], 48, 28); !strings.Contains(out, looks(t)["dark"].Render(StyleActiveRow, "bold w")[:20]) {
		t.Error("the selection does not show")
	}
	// Up to the blank row above a piece takes nothing of it.
	x1, y1 = at(t, rows, "one")
	if got, _ := drag(&s, m, x0, y0, x1, y1-1); got != "bold word" {
		t.Errorf("to the blank row: %q", got)
	}
	// The line below the heading ends it.
	if got, _ := drag(&s, m, 4, 1, 4, 2); got != "eds" {
		t.Errorf("to the line of the heading: %q", got)
	}
}

func TestMarkdownViewCopiesAWrappedParagraphWithoutBreaks(t *testing.T) {
	text := strings.TrimSpace(markdownWords(60))
	v := newMarkdown(t, MarkdownViewSpec{}, i18n.English, text+"  \nafter")
	_, m := framed(t, v.View, "dark", 30, 40)
	var s TextSelection
	if got, _ := drag(&s, m, 1, 1, 29, 39); got != text+"\nafter" {
		t.Errorf("%q", got)
	}
}

func TestMarkdownViewBarByMouse(t *testing.T) {
	v := newMarkdown(t, MarkdownViewSpec{}, i18n.English, markdownNumbered(300))
	st := looks(t)["dark"]
	var clicks Clicks
	mapOf := func() *MouseMap { _, ts := v.View(st, 60, 21); return NewMouseMap(ts, true, &clicks) }
	m := mapOf()
	m.Handle(tea.MouseClickMsg{X: 59, Y: 0, Button: tea.MouseLeft})
	m = mapOf()
	last := 0
	for y := 1; y < 20; y++ {
		m.Handle(tea.MouseMotionMsg{X: 59, Y: y, Button: tea.MouseLeft})
		m = mapOf()
		if v.top.piece < last {
			t.Errorf("row %d of the bar leads back to %d", y, v.top.piece)
		}
		last = v.top.piece
	}
	if v.shown[len(v.shown)-1] != v.last() {
		t.Errorf("the bottom of the bar is not the end: %v", v.shown[len(v.shown)-1])
	}
	m.Handle(tea.MouseMotionMsg{X: 59, Y: 0, Button: tea.MouseLeft})
	if m = mapOf(); v.top != (markdownPlace{}) {
		t.Errorf("the top of the bar is not the start: %v", v.top)
	}
	v.SetText("short")
	if _, ts := v.View(st, 60, 21); hasBar(ts) {
		t.Error("a bar beside a text that fits")
	}
}

func TestMarkdownViewHintsAndButtons(t *testing.T) {
	v := newMarkdown(t, MarkdownViewSpec{}, i18n.English, markdownLinks3)
	st := looks(t)["noneascii"]
	labels := func() (out []ActionID) {
		for _, h := range v.Hints() {
			out = append(out, h.Action)
		}
		return out
	}
	if got := labels(); slices.Contains(got, "enter") || !slices.Contains(got, ActionMarkdownNextLink) || slices.Contains(got, "back") {
		t.Errorf("hints %v", got)
	}
	if v.Act(ActionMarkdownNextLink); !slices.Contains(labels(), "enter") {
		t.Error("no hint to open the current link")
	}
	if v.typeQuery("one"); !slices.Equal(labels(), []ActionID{"enter", "back"}) {
		t.Errorf("hints while typing %v", labels())
	}
	v.Update(keyOf("enter"))
	for w := 1; w <= 160; w++ {
		out, targets := v.View(st, w, 6)
		for _, row := range strings.Split(out, "\n") {
			if ansi.StringWidth(row) != w {
				t.Fatalf("width %d: row %q", w, row)
			}
		}
		for _, target := range targets {
			if target.Rect.X < 0 || target.Rect.X+target.Rect.Width > w || target.Rect.Y+target.Rect.Height > 6 {
				t.Fatalf("width %d: target %+v", w, target)
			}
		}
	}
	_, targets := v.View(st, 160, 6)
	acts := map[ActionID]bool{}
	for _, target := range targets {
		acts[target.Action] = true
	}
	for _, id := range []ActionID{"search", "enter", ActionLogNextMatch, ActionLogPrevMatch, ActionMarkdownNextLink, ActionMarkdownPrevLink} {
		if !acts[id] {
			t.Errorf("no button for %s", id)
		}
	}
}

func TestMarkdownViewEmptyAndTinyAreas(t *testing.T) {
	st := looks(t)["dark"]
	for _, text := range []string{"", "\n\n", " ", markdownSample} {
		v := newMarkdown(t, MarkdownViewSpec{}, i18n.English, text)
		for _, id := range []ActionID{"down", "up", "pagedown", "pageup", "last", "first", ActionLogNextMatch, ActionMarkdownNextLink, "enter"} {
			v.Act(id)
		}
		v.Wheel(1)
		v.scrollTo(3)
		for w := 0; w < 12; w++ {
			for h := 0; h < 5; h++ {
				v.Act("search")
				v.View(st, w, h)
				v.Act("back")
				out, targets := v.View(st, w, h)
				if h > 0 && len(strings.Split(out, "\n")) != h {
					t.Fatalf("%d by %d: %q", w, h, out)
				}
				v.selectPos(w, h)
				for _, target := range targets {
					if target.selection != nil {
						v.selectionText(textRange{to: textPos{line: 5, cell: 5}, on: true})
					}
				}
			}
		}
	}
	v := newMarkdown(t, MarkdownViewSpec{}, i18n.English, "")
	if got := markdownScreen(t, v, "noneascii", 40, 4); got[0] != "No text." {
		t.Errorf("an empty text shows %q", got)
	}
}

// Nothing of the text reaches the terminal as a control sequence, a target of a link included, and there is no
// hyperlink at all.
func TestMarkdownViewMasksTheText(t *testing.T) {
	hostile := "\x1b[31m \x1b]0;t\x07 \x00 \r x\x7f \u009b31m \u202eabc \xff\xfe \u200e"
	text := "# h " + hostile + "\n\n" + hostile + " **b" + hostile + "** `c" + hostile + "`\n\n- [l" + hostile + "](<http://example.org/&#27;]8;;x&#7;" +
		"> \"t&#x202e;\")\n\n```go " + hostile + "\n" + hostile + "\n```\n\n| " + hostile + " |\n|---|\n| c" + hostile + " |\n\n<b>" + hostile + "\n"
	for _, formatted := range []bool{false, true} {
		v := rawMarkdown(t, MarkdownViewSpec{}, i18n.English, text)
		if formatted {
			settle(v)
		}
		for look, st := range looks(t) {
			for _, w := range []int{1, 7, 30, 120} {
				v.typeQuery("a")
				v.Act("enter")
				v.Act(ActionMarkdownNextLink)
				out, _ := v.View(st, w, 300)
				if strings.Contains(sgrSequence.ReplaceAllString(out, ""), "\x1b") {
					t.Fatalf("%s: a sequence other than a style in %q", look, out)
				}
				for _, r := range ansi.Strip(out) {
					if r != '\n' && Escape(string(r)) != string(r) {
						t.Fatalf("%s: %q reaches the terminal", look, r)
					}
				}
				v.Act("back")
			}
		}
		for _, want := range []string{`\x1b`, `\a`, `\x00`, `\r`, `\x7f`, `\u009b`, `\u202e`, `\xff\xfe`, `\u200e`} {
			if out, _ := v.View(looks(t)["dark"], 200, 100); !strings.Contains(out, want) {
				t.Errorf("formatted %v: no %s", formatted, want)
			}
		}
	}
}

func TestMarkdownViewColoursCode(t *testing.T) {
	var names []string
	highlight := func(name, text string) [][]TextSpan {
		names = append(names, name)
		return [][]TextSpan{{{Start: 0, End: 4, Role: TextRoleKeyword}}, {{Start: 1, End: 99, Role: TextRoleString}}, nil, {{Start: 0, End: 1}}}
	}
	v := rawMarkdown(t, MarkdownViewSpec{Highlight: highlight}, i18n.English,
		"```Python title\nfunc x\n\té́nd\n```\n\n```\nplain\n```\n\n~~~c++\nx\n~~~")
	first := v.Parse()
	v.Handle(first())
	st := looks(t)["dark"]
	plain := markdownScreen(t, v, "dark", 40, 20)
	second := v.Parse()
	if second == nil || len(names) != 0 {
		t.Fatal("the code is not coloured by a command of its own")
	}
	v.Handle(second())
	if !slices.Equal(names, []string{"block.py", "block.cpp"}) || v.Parse() != nil {
		t.Errorf("languages %q", names)
	}
	out, _ := v.View(st, 40, 20)
	if !strings.Contains(out, st.Render(StyleSyntaxKeyword, "func")) || !strings.Contains(out, st.Render(StyleSyntaxString, "é́nd")) {
		t.Errorf("no colours:\n%q", out)
	}
	if got := markdownScreen(t, v, "dark", 40, 20); !slices.Equal(got, plain) {
		t.Errorf("the colours change the text: %q, was %q", got, plain)
	}

	// A command for a text that is gone stops at the next block.
	names = nil
	v.SetText(strings.Repeat("```go\nx\n```\n", 50))
	v.Handle(v.Parse()())
	cmd := v.Parse()
	v.spec.Highlight = nil
	v.SetText("new")
	if v.Handle(cmd()); len(names) != 0 {
		t.Errorf("%d blocks of a text that is gone", len(names))
	}
}

// The levels of headings and what a style says read without colour and attributes.
func TestMarkdownViewReadsWithoutColour(t *testing.T) {
	v := newMarkdown(t, MarkdownViewSpec{}, i18n.English, "# T\n\n## T\n\n### T\n\n#### T\n\n##### T\n\n###### T\n\nT\n\n- T")
	for _, look := range []string{"noneascii", "mono", "plain16"} {
		screen := strings.Join(markdownScreen(t, v, look, 30, 40), "\n")
		blocks := strings.Split(strings.TrimSpace(screen), "\n\n")
		slices.Sort(blocks)
		if len(blocks) != 8 || len(slices.Compact(blocks)) != 8 {
			t.Errorf("%s: two levels look alike: %q", look, blocks)
		}
	}
	v = newMarkdown(t, MarkdownViewSpec{}, i18n.English, "**a *b* ~~c~~** `d` [**e**](f)")
	for look, want := range map[string]string{"noneascii": "**a *b* ~~c~~** `d` **e** (f)", "mono": "a b c `d` e (f)", "plain16": "a b c d e (f)"} {
		if got := markdownScreen(t, v, look, 60, 3)[0]; got != "  "+want {
			t.Errorf("%s: %q, want %q", look, got, want)
		}
	}
}

func TestMarkdownTarget(t *testing.T) {
	for _, tt := range []struct {
		link  markdown.Link
		text  string
		short bool
		want  string
	}{
		{markdown.Link{Destination: "a.md"}, "A", false, " (a.md)"},
		{markdown.Link{Destination: "a.md"}, "a.md", false, ""},
		{markdown.Link{Destination: "mailto:a@example.org"}, "a@example.org", false, ""},
		{markdown.Link{Destination: "http://example.org"}, "example.org", false, " (http://example.org)"},
		{markdown.Link{Destination: "a.md", Title: "T"}, "A", false, ` (a.md "T")`},
		{markdown.Link{Destination: "a.md", Title: "T"}, "a.md", false, ` ("T")`},
		{markdown.Link{}, "A", false, ""},
		{markdown.Link{Destination: "a.md"}, "A", true, " (...)"},
	} {
		if got := markdownTarget(&tt.link, tt.text, tt.short); got != tt.want {
			t.Errorf("%+v behind %q: %q, want %q", tt.link, tt.text, got, tt.want)
		}
	}
}

// Many references to one long definition cannot blow up what is kept and drawn.
func TestMarkdownRepeatedTargetsStayBounded(t *testing.T) {
	target := "http://example.org/" + strings.Repeat("a", 20000)
	text := strings.Repeat("[x] and\n\n", 5000) + "[x]: " + target + "\n"
	v := newMarkdown(t, MarkdownViewSpec{}, i18n.English, text)
	if got := len(v.doc.found.text); got > 4*len(text) {
		t.Errorf("%d bytes drawn from %d", got, len(text))
	}
	if !strings.Contains(v.doc.found.text, "x ("+target+") and") || !strings.Contains(v.doc.found.text, "x (...) and") {
		t.Error("the first link does not show the target, or none stands short")
	}
}

const markdownSample = `# Garden *book*

Some **bold**, *italic*, ~~struck~~ and ` + "`code`" + `, a [guide](docs/guide.md "The guide") and ![a rose](rose.png).
Next line &amp; <b>html</b>.

## Beds

- one
  - two 世界 with wide letters 👩‍🌾 and more of them
    1. three
- [ ] open
- [x] done

> quoted
> > twice
>
> | a | b |
> |:-:|--:|
> | long cell with words | [x](y) |

### Code

` + "```go\nfunc main() {\n\tprintln(\"" + `a rather long line of code that wraps")` + "\n}\n```" + `

---

<div>
raw &amp; text
</div>

[ref]: https://example.org`
