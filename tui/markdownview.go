package tui

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/markdown"
)

// The largest text a MarkdownView formats, in bytes. The application chooses it in MarkdownViewSpec; the zero value
// takes the default and anything above the maximum is refused. A larger text is shown as it is.
const (
	MarkdownDefaultBytes = 1 << 20
	MarkdownMaxBytes     = 8 << 20
)

// markdownFindBytes is the largest text a search reads at the first key; for a larger one the command of Parse does.
const markdownFindBytes = 64 << 10

// markdownKeptCells is how many characters of laid out pieces are kept beside those on screen.
const markdownKeptCells = 1 << 17

// markdownLinkRef leads the Item of a link on screen.
const markdownLinkRef = "\x00link"

// The IDs of the actions MarkdownViewActions defines.
const (
	ActionMarkdownNextLink ActionID = "markdown.nextlink"
	ActionMarkdownPrevLink ActionID = "markdown.prevlink"
)

// MarkdownViewActions are the actions only a Markdown view needs, with their default keys, for an application to add
// to its table; MarkdownViewKeys then names them.
func MarkdownViewActions() []Action {
	return []Action{
		{ID: ActionMarkdownNextLink, Level: LevelLetter, DefaultKeys: []string{">"}, Help: TextMarkdownNextLink, IconName: "link"},
		{ID: ActionMarkdownPrevLink, Level: LevelLetter, DefaultKeys: []string{"<"}, Help: TextMarkdownPrevLink, IconName: "link"},
	}
}

// MarkdownViewKeys are the actions of the key table a Markdown view reads. MarkdownViewActions defines the two for
// links; the others are those of a TextView or the application's own.
type MarkdownViewKeys struct {
	// Up and Down scroll by a row, PageUp and PageDown by a page; First and Last, where given, jump to the
	// first and last page.
	Up, Down, PageUp, PageDown, First, Last ActionID
	// Search starts typing a search, Enter keeps it and Back cancels or clears it; without either, Back is left
	// to the application. Without a search Enter opens the link NextLink or PrevLink went to.
	Search, Enter, Back ActionID
	// NextMatch and PrevMatch jump to the next and previous paragraph, line of code or table row with a match, NextLink
	// and PrevLink to the next and previous link, with wrap-around.
	NextMatch, PrevMatch, NextLink, PrevLink ActionID
}

// MarkdownViewSpec is what a Markdown view formats and the keys it reads.
type MarkdownViewSpec struct {
	Keys MarkdownViewKeys
	// MaxBytes is the largest text that is formatted. Zero takes MarkdownDefaultBytes; MarkdownMaxBytes is the most. A
	// larger text is shown whole, but as it is, and the status row says so.
	MaxBytes int
	// Highlight returns the sections of the text of a code block as TextView.SetText takes them, such as
	// highlight.Highlight. name is a file name made of the language of the block, such as "block.go". Parse runs it
	// outside of the view. Nil leaves code plain. TextSpan.Masked has no effect: the view shows its whole text.
	Highlight func(name, text string) [][]TextSpan
}

// MarkdownView shows a Markdown text formatted and read-only: headings, lists, tables, quotes and code, with scrolling,
// search and a status row as a TextView has them. The application owns where the text comes from and what a link does.
//
// The text is foreign content: control characters, direction marks and invalid UTF-8 are drawn as visible escapes, and
// the view cannot be told otherwise. It opens no link, loads nothing and sends the terminal no hyperlink.
type MarkdownView struct {
	spec MarkdownViewSpec
	keys *Keymap
	text Translator
	viewSearch

	src   string
	lines []markdown.Line // of the text as it is
	doc   *markdownDoc

	formatted, colored bool
	running            bool
	revision           atomic.Uint64 // of the text; a command reads it to stop early

	top    markdownPlace
	form   markdownForm
	body   int
	gutter int
	kept   map[int]*markdownRows
	size   int // characters in kept

	link  int // the current link, -1 for none
	asked *markdown.Link

	// What the last drawing showed.
	shown      []markdownPlace
	shownLinks []int

	sel textRange
}

// markdownPlace is a row of a piece.
type markdownPlace struct{ piece, row int }

// markdownWork is the result of a command of Parse; done takes it over unless the text is another by then.
type markdownWork struct {
	view     *MarkdownView
	revision uint64
	done     func()
}

// NewMarkdownView checks spec and returns an empty Markdown view. It rejects a negative or too large limit, a missing
// key, a key that names no action of keys and one that two entries share.
func NewMarkdownView(spec MarkdownViewSpec, keys *Keymap, text Translator) (*MarkdownView, error) {
	if keys == nil || text == nil {
		return nil, errors.New("the markdown view needs a key table and a translator")
	}
	var errs []error
	if spec.MaxBytes < 0 || spec.MaxBytes > MarkdownMaxBytes {
		errs = append(errs, fmt.Errorf("markdown view: the limit is %d bytes; it must be from 0 to %d", spec.MaxBytes, MarkdownMaxBytes))
	}
	k := spec.Keys
	errs = append(errs, checkKeys("markdown view", keys, []namedKey{
		{"up", k.Up, true}, {"down", k.Down, true}, {"page up", k.PageUp, true}, {"page down", k.PageDown, true},
		{"first", k.First, false}, {"last", k.Last, false}, {"search", k.Search, true}, {"enter", k.Enter, true},
		{"back", k.Back, true}, {"next match", k.NextMatch, true}, {"previous match", k.PrevMatch, true},
		{"next link", k.NextLink, true}, {"previous link", k.PrevLink, true},
	})...)
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	if spec.MaxBytes == 0 {
		spec.MaxBytes = MarkdownDefaultBytes
	}
	v := &MarkdownView{spec: spec, keys: keys, text: text, body: 23, form: markdownForm{width: 77}, gutter: logGutter}
	v.SetText("")
	return v, nil
}

// SetText replaces the text and shows it as it is, from the top, until Parse formatted it. The search text stays.
func (v *MarkdownView) SetText(text string) {
	v.revision.Add(1)
	v.src, v.lines = text, make([]markdown.Line, 0, strings.Count(text, "\n")+1)
	v.formatted, v.colored = false, false
	for at := 0; at < len(text); {
		end, next := len(text), len(text)
		if n := strings.IndexByte(text[at:], '\n'); n >= 0 {
			end, next = at+n, at+n+1
			if end > at && text[end-1] == '\r' {
				end--
			}
		}
		v.lines = append(v.lines, markdown.Line{Text: text[at:end], Range: markdown.Range{Start: at, End: end}})
		at = next
	}
	v.show(newMarkdownDoc(text, []markdown.Block{{Kind: markdown.KindText, Range: markdown.Range{End: len(text)}, Lines: v.lines}}))
	v.top = markdownPlace{}
}

// show makes d the pieces drawn, at the place of the text that was on top.
func (v *MarkdownView) show(d *markdownDoc) {
	off := 0
	if v.doc != nil && len(v.doc.pieces) > 0 && v.top != (markdownPlace{}) {
		off = v.srcOf(v.top)
	}
	v.doc, v.top, v.sel, v.link, v.asked = d, markdownPlace{}, textRange{}, -1, nil
	v.shown, v.shownLinks = nil, nil
	v.forget()
	if off > 0 {
		v.scrollToSrc(off)
	}
	v.queryChanged()
}

func (v *MarkdownView) forget() { v.kept, v.size = map[int]*markdownRows{}, 0 }

func (v *MarkdownView) large() bool { return len(v.src) > v.spec.MaxBytes }

// Parse returns the command for the work that takes the whole text: it formats it and then colours its code. It is nil
// while that work runs or nothing is due. The application calls it after every message, hands the command to the runtime
// and its message to Handle. Until then the text stands as it is. A text that was replaced meanwhile is waited for, as a
// text can not be left halfway, and its result dropped.
func (v *MarkdownView) Parse() tea.Cmd {
	if v.running || v.src == "" {
		return nil
	}
	src, doc, revision := v.src, v.doc, v.revision.Load()
	var work func() (done func())
	switch {
	case v.large():
		if doc.found.starts != nil {
			return nil
		}
		work = func() func() {
			found := doc.buildFind()
			return func() { doc.found = found; v.queryChanged() }
		}
	case !v.formatted:
		work = func() func() {
			d := newMarkdownDoc(src, markdown.Parse([]byte(src)))
			d.found = d.buildFind()
			return func() { v.formatted = true; v.show(d) }
		}
	case !v.colored && v.spec.Highlight != nil && len(doc.codes) > 0:
		work = func() func() {
			colors := map[*markdown.Block][][]textRun{}
			for _, b := range doc.codes {
				if v.revision.Load() != revision {
					break
				}
				colors[b] = markdownColors(b, v.spec.Highlight)
			}
			return func() { v.colored, doc.colors = true, colors; v.forget() }
		}
	default:
		return nil
	}
	v.running = true
	return func() tea.Msg { return markdownWork{v, revision, work()} }
}

// Handle takes the message of a command of Parse and reports whether msg was one of this view.
func (v *MarkdownView) Handle(msg tea.Msg) bool {
	m, ok := msg.(markdownWork)
	if !ok || m.view != v {
		return false
	}
	v.running = false
	if m.revision == v.revision.Load() {
		m.done()
	}
	return true
}

func markdownColors(b *markdown.Block, highlight func(name, text string) [][]TextSpan) [][]textRun {
	var text strings.Builder
	for i, l := range b.Lines {
		if i > 0 {
			text.WriteByte('\n')
		}
		text.WriteString(l.Text)
	}
	spans := highlight(markdownFileName(b.Language), text.String())
	out := make([][]textRun, min(len(spans), len(b.Lines)))
	for i := range out {
		if len(spans[i]) > 0 {
			out[i] = normalizeSpans(b.Lines[i].Text, spans[i])
		}
	}
	return out
}

// markdownFileName is a file name for the language of a code block. A language is mostly named as its files end.
func markdownFileName(language string) string {
	language = strings.ToLower(language)
	if end, ok := map[string]string{"python": "py", "javascript": "js", "typescript": "ts", "rust": "rs", "ruby": "rb",
		"golang": "go", "shell": "sh", "markdown": "md", "csharp": "cs", "c++": "cpp", "kotlin": "kt", "perl": "pl",
		"powershell": "ps1", "docker": "dockerfile"}[language]; ok {
		language = end
	}
	return "block." + language
}

// Query is the search text.
func (v *MarkdownView) Query() string { return v.query.String() }

// Searching reports whether the search text is being typed.
func (v *MarkdownView) Searching() bool { return v.searching }

// Input is the input focus the view reads keys in: text while a search is typed, navigation otherwise.
func (v *MarkdownView) Input() InputFocus { return v.focus() }

// TakeLink returns the link the user opened, by a click or by Enter on the current one, and true, once. The view opens
// nothing itself. Link is what the text says: its destination may be of any scheme, relative or no address at all, and
// hold control characters. An application checks it before it acts and shows it only through Escape.
func (v *MarkdownView) TakeLink() (markdown.Link, bool) {
	l := v.asked
	v.asked = nil
	if l == nil {
		return markdown.Link{}, false
	}
	return *l, true
}

func (v *MarkdownView) queryChanged() {
	v.reset()
	if v.needle == "" || !v.canFind() {
		return
	}
	v.hits = v.doc.found.matches(v.needle, v.hits)
}

// canFind reads the text for the first search; false where that waits for the command of Parse.
func (v *MarkdownView) canFind() bool {
	if v.doc.found.starts == nil && len(v.src) <= markdownFindBytes {
		v.doc.found = v.doc.buildFind()
	}
	return v.doc.found.starts != nil
}

func (v *MarkdownView) matchInfo() string {
	if v.doc.found.starts == nil {
		return ""
	}
	return v.info(v.text)
}

// rows lays out piece i, or finds it among those of the last drawings.
func (v *MarkdownView) rows(i int) *markdownRows {
	if r, ok := v.kept[i]; ok {
		return r
	}
	r := v.doc.layout(i, v.form)
	v.size += r.count + len(r.rows)
	v.kept[i] = r
	return r
}

// tidy keeps the pieces on screen alone once there are too many.
func (v *MarkdownView) tidy() {
	if v.size <= markdownKeptCells {
		return
	}
	kept := v.kept
	v.forget()
	for _, p := range v.shown {
		if _, ok := v.kept[p.piece]; !ok {
			r := kept[p.piece]
			v.kept[p.piece] = r
			v.size += r.count + len(r.rows)
		}
	}
}

func (v *MarkdownView) row(p markdownPlace) *markdownRow { return &v.rows(p.piece).rows[p.row] }

// setForm lays out anew for another width or look and keeps the character on top.
func (v *MarkdownView) setForm(f markdownForm) {
	if f == v.form {
		return
	}
	at := -1
	if v.top.row > 0 {
		at = v.row(v.top).from
	}
	v.form = f
	v.forget()
	v.top.row = 0
	if at >= 0 {
		v.top.row = v.rowWith(v.top.piece, func(r *markdownRow) bool { return r.from <= at })
	}
}

// rowWith is the last row with characters of piece i that ok accepts, or its first one.
func (v *MarkdownView) rowWith(i int, ok func(*markdownRow) bool) int {
	rows := v.rows(i).rows
	for k := len(rows) - 1; k > 0; k-- {
		if !rows[k].none && ok(&rows[k]) {
			return k
		}
	}
	return 0
}

// srcOf is the first source byte of the row p.
func (v *MarkdownView) srcOf(p markdownPlace) int {
	for _, c := range v.row(p).cells {
		if c.at >= 0 {
			return c.src
		}
	}
	return v.doc.srcOf(p.piece)
}

func (v *MarkdownView) scrollToSrc(off int) {
	if len(v.doc.pieces) == 0 {
		return
	}
	i := v.doc.pieceAt(off)
	v.top = markdownPlace{i, v.rowWith(i, func(r *markdownRow) bool {
		k := slices.IndexFunc(r.cells, func(c markdownCell) bool { return c.at >= 0 })
		return r.cells[k].src <= off
	})}
}

// last is the last row of the text.
func (v *MarkdownView) last() markdownPlace {
	i := len(v.doc.pieces) - 1
	return markdownPlace{i, len(v.rows(i).rows) - 1}
}

// step is the row n rows below p, above it for a negative n, or the last one there is on the way.
func (v *MarkdownView) step(p markdownPlace, n int) markdownPlace {
	for n > 0 {
		if below := len(v.rows(p.piece).rows) - 1 - p.row; n <= below {
			p.row += n
			return p
		} else if p.piece == len(v.doc.pieces)-1 {
			p.row += below
			return p
		} else {
			n -= below + 1
			p = markdownPlace{p.piece + 1, 0}
		}
	}
	for n < 0 {
		if -n <= p.row || p.piece == 0 {
			p.row = max(p.row+n, 0)
			return p
		}
		n += p.row + 1
		p = markdownPlace{p.piece - 1, len(v.rows(p.piece-1).rows) - 1}
	}
	return p
}

func (v *MarkdownView) scroll(n int) {
	if len(v.doc.pieces) > 0 {
		v.top = v.step(v.top, n)
	}
}

// Wheel scrolls by the notches of the wheel, WheelTextLines a notch.
func (v *MarkdownView) Wheel(steps int) { v.scroll(steps * WheelTextLines) }

// page are the rows of the view. Where the text ends above the last row of the view, the view moves up.
func (v *MarkdownView) page() []markdownPlace {
	if len(v.doc.pieces) == 0 || v.body < 1 {
		return nil
	}
	page := make([]markdownPlace, 0, v.body)
	for {
		page = append(page[:0], v.top)
		for len(page) < v.body {
			last := page[len(page)-1]
			next := v.step(last, 1)
			if next == last {
				break
			}
			page = append(page, next)
		}
		if len(page) == v.body || v.top == (markdownPlace{}) {
			return page
		}
		v.top = v.step(page[len(page)-1], 1-v.body)
	}
}

// scrollbar tells the place in the text by its source, so no row out of sight is counted; the size of the thumb comes
// from an estimate of all rows.
func (v *MarkdownView) scrollbar(page []markdownPlace) scrollbar {
	if len(page) == 0 || page[0] == (markdownPlace{}) && page[len(page)-1] == v.last() {
		return scrollbar{}
	}
	rows := max(len(v.lines)+len(v.src)/v.form.width, v.body+1)
	total := max(len(v.src), 3)
	b := scrollbar{part: v, total: total, shown: min(max(int(float64(total)*float64(v.body)/float64(rows)), 1), total-2)}
	switch {
	case page[0] == markdownPlace{}:
	case page[len(page)-1] == v.last():
		b.at = b.last()
	default:
		b.at = max(min(v.srcOf(page[0]), b.last()-1), 1)
	}
	return b
}

// scrollTo makes the row of source byte at the first one shown and stops at the ends.
func (v *MarkdownView) scrollTo(at int) {
	if len(v.doc.pieces) == 0 {
		return
	}
	if bar := v.scrollbar(v.page()); at >= bar.last() {
		v.top = v.step(v.last(), 1-v.body)
		return
	}
	v.scrollToSrc(max(at, 0))
}

// reveal scrolls p about to the middle of the page.
func (v *MarkdownView) reveal(p markdownPlace) { v.top = v.step(p, -(v.body-1)/2) }

func (v *MarkdownView) stepMatch(forward bool) {
	i, ok := v.next(forward, v.top.piece)
	if !ok {
		return
	}
	v.cur, v.hasCur = i, true
	rows := v.rows(i)
	at := slices.Index(v.doc.found.in(i, v.needle, rows.ends), true)
	v.reveal(markdownPlace{i, max(slices.IndexFunc(rows.rows, func(r markdownRow) bool {
		return slices.ContainsFunc(r.cells, func(c markdownCell) bool { return at >= 0 && c.at == at })
	}), 0)})
}

// sees reports whether the last drawing shows link i.
func (v *MarkdownView) sees(i int) bool { return slices.Contains(v.shownLinks, i) }

func (v *MarkdownView) stepLink(forward bool) {
	n := len(v.doc.links)
	if n == 0 {
		return
	}
	next := v.link + 1
	if v.link < 0 {
		// The first link in sight, or below.
		next = v.firstLink(v.top.piece)
		if len(v.shownLinks) > 0 {
			next = v.shownLinks[0]
		}
	}
	if !forward {
		next = v.link - 1
		if v.link < 0 {
			next = v.firstLink(v.top.piece) - 1
		}
	}
	v.link = (next + n) % n
	if !v.sees(v.link) {
		v.revealLink()
	}
}

// firstLink is the first link in piece i or below.
func (v *MarkdownView) firstLink(i int) int {
	return sort.Search(len(v.doc.links), func(k int) bool { return v.doc.links[k].piece >= i })
}

func (v *MarkdownView) revealLink() {
	l := v.doc.links[v.link]
	v.reveal(markdownPlace{l.piece, max(slices.IndexFunc(v.rows(l.piece).rows, func(r markdownRow) bool {
		return slices.ContainsFunc(r.cells, func(c markdownCell) bool { return c.link == l.link })
	}), 0)})
}

// Update handles a key. handled is false for a key the view leaves to the application, such as back with
// no search to cancel. TakeLink then tells whether the key opened a link.
func (v *MarkdownView) Update(msg tea.KeyPressMsg) (handled bool) {
	k := v.spec.Keys
	return v.update(msg, v.keys, []ActionID{k.Back, k.Enter, k.Search, k.Up, k.Down, k.PageUp, k.PageDown, k.First, k.Last,
		k.NextMatch, k.PrevMatch, k.NextLink, k.PrevLink}, v.Act, v.queryChanged)
}

// Paste puts pasted text into the search text at its cursor, cleaned as a text line cleans it, and reports
// whether the view took it. Nothing is taken unless a search is being typed.
func (v *MarkdownView) Paste(text string) bool { return v.paste(text, v.queryChanged) }

// Act runs one of the keys of the view as its key does, for a click or a command that stands for the key.
func (v *MarkdownView) Act(id ActionID) (handled bool) {
	k := v.spec.Keys
	if id == "" {
		return false
	}
	switch id {
	case k.Back:
		return v.drop(v.queryChanged)
	case k.Enter:
		switch {
		case v.searching:
			v.searching = false
			v.stepMatch(true)
		case v.link < 0:
			return false
		case !v.sees(v.link):
			v.revealLink()
		default:
			v.asked = v.doc.links[v.link].link
		}
	case k.Search:
		v.open()
	case k.Up:
		v.scroll(-1)
	case k.Down:
		v.scroll(1)
	case k.PageUp:
		v.scroll(-max(v.body-1, 1))
	case k.PageDown:
		v.scroll(max(v.body-1, 1))
	case k.First:
		v.top = markdownPlace{}
	case k.Last:
		if len(v.doc.pieces) > 0 {
			v.top = v.step(v.last(), 1-v.body)
		}
	case k.NextMatch:
		v.stepMatch(true)
	case k.PrevMatch:
		v.stepMatch(false)
	case k.NextLink:
		v.stepLink(true)
	case k.PrevLink:
		v.stepLink(false)
	default:
		return false
	}
	return true
}

// Click handles a click on a target the view drew, as the MouseMap of its targets reports it: a button of the
// status row does what its key does, and a link is opened, which TakeLink then returns.
func (v *MarkdownView) Click(r MouseResult) (handled bool) {
	if ref, ok := strings.CutPrefix(r.Item, markdownLinkRef); ok && r.Handled {
		i, err := strconv.Atoi(ref)
		if err != nil || !v.sees(i) {
			return false
		}
		// The second click of a double click opens nothing again.
		if v.link = i; !r.Double {
			v.asked = v.doc.links[i].link
		}
		return true
	}
	return r.Handled && v.Act(r.Action)
}

// Hints are the keys of the view for a key line, for the input focus Input names.
func (v *MarkdownView) Hints() []Hint {
	k := v.spec.Keys
	if v.searching {
		return []Hint{{Action: k.Enter, Label: TextKeyEnter}, {Action: k.Back, Label: TextKeyBack, Kind: HintAlways}}
	}
	hints := []Hint{{Action: k.Search, Label: TextKeySearch}}
	if v.needle != "" {
		hints = append(hints, Hint{Action: k.NextMatch, Label: TextLogNextMatch, Priority: 1},
			Hint{Action: k.PrevMatch, Label: TextLogPrevMatch, Priority: 1})
	}
	if v.link >= 0 {
		hints = append(hints, Hint{Action: k.Enter, Label: TextInfoOpenLink, Priority: 1})
	}
	if len(v.doc.links) > 0 {
		hints = append(hints, Hint{Action: k.NextLink, Label: TextMarkdownNextLink, Priority: 2},
			Hint{Action: k.PrevLink, Label: TextMarkdownPrevLink, Priority: 2})
	}
	hints = append(hints, Hint{Action: k.Up, Label: TextHelpScroll, Kind: HintNavigation},
		Hint{Action: k.Down, Label: TextHelpScroll, Kind: HintNavigation})
	if v.needle != "" {
		hints = append(hints, Hint{Action: k.Back, Label: TextKeyBack, Priority: 1})
	}
	return hints
}

// View draws the Markdown view with styles in width by height cells: the rows that fit, from the first shown one on,
// with the last column for the scroll bar of a text that does not fit, and in the last row the buttons and the position
// in lines of the text. It returns a target for the whole area and one each for the links in sight, the scroll bar and
// the buttons of the status row, counted from the top left of the view.
func (v *MarkdownView) View(styles Styles, width, height int) (string, []Target) {
	width, height = max(width, 0), max(height, 0)
	if width == 0 || height == 0 {
		return finishPage(nil, nil, width, height)
	}
	var search int
	v.body, search = v.room(height)
	v.gutter = 0
	if width-1 >= 6 {
		v.gutter = logGutter
	}
	v.setForm(markdownFormOf(styles, width-1-v.gutter))
	v.shown, v.shownLinks = v.page(), nil
	targets := []Target{{Rect: Rect{Width: width, Height: height}, Zone: ZoneRows}}
	lines := make([]string, 0, height)
	if v.src == "" {
		lines = append(lines, styles.Render(StyleHint, styles.Truncate(Escape(v.text.Lookup(TextViewEmpty)), width)))
	}
	p := newMarkdownPainter(styles)
	piece, mask := -1, []bool(nil)
	for y, at := range v.shown {
		if at.piece != piece {
			piece = at.piece
			mask = nil
			if v.needle != "" {
				mask = v.doc.found.in(piece, v.needle, v.rows(piece).ends)
			}
		}
		lines = append(lines, v.drawRow(p, at, mask))
		targets = append(targets, v.linkTargets(at, y)...)
	}
	// The text lies on top of the links, so a drag that starts on one selects.
	targets = append(targets, Target{Rect: Rect{Width: width, Height: v.body}, Zone: ZoneRows, selection: v})
	lines, targets = styles.scrollBar(padLines(lines, v.body), targets, v.scrollbar(v.shown), width-1, 0, v.body, ZoneRows)
	v.tidy()
	if height >= 2 {
		status, st := v.status(styles, width, search)
		targets = append(targets, OffsetTargets(st, 0, v.body)...)
		lines = append(lines, status...)
	}
	return finishPage(lines, targets, width, height)
}

// drawRow draws a row; mask says which characters of its piece belong to a match.
func (v *MarkdownView) drawRow(p *markdownPainter, at markdownPlace, mask []bool) string {
	row, rows := v.row(at), v.rows(at.piece)
	var link *markdown.Link
	if v.link >= 0 {
		link = v.doc.links[v.link].link
	}
	from, to := v.sel.cells(uint64(at.piece), rows.count)
	isCur := v.hasCur && at.piece == v.cur
	hit, current := false, false
	text := p.row(row.cells, func(c *markdownCell) TextStyle {
		found := c.at >= 0 && c.at < len(mask) && mask[c.at]
		linked := link != nil && c.link == link
		hit, current = hit || found, current || linked || found && isCur
		switch {
		case c.at >= from && c.at < to, c.at == markdownMarker && from == 0 && to > 0, linked, found && isCur:
			return StyleActiveRow
		case found:
			return StyleActive
		}
		return StyleText
	})
	if v.gutter == 0 {
		return text
	}
	return matchLead(p.styles, current, hit) + text
}

// linkTargets are the targets of the links in the row at, drawn at y.
func (v *MarkdownView) linkTargets(at markdownPlace, y int) []Target {
	var out []Target
	x := v.gutter
	var last *markdown.Link
	k := -1
	for _, c := range v.row(at).cells {
		if c.link != nil {
			if c.link != last {
				if k < 0 {
					k = v.firstLink(at.piece)
				}
				for v.doc.links[k].link != c.link {
					k++
				}
				out = append(out, Target{Rect: Rect{X: x, Y: y, Height: 1}, Zone: ZoneRows, Item: markdownLinkRef + strconv.Itoa(k), owner: v})
				if !v.sees(k) {
					v.shownLinks = append(v.shownLinks, k)
				}
			}
			out[len(out)-1].Rect.Width += c.cells
		}
		last = c.link
		x += c.cells
	}
	return out
}

func (v *MarkdownView) buttons(styles Styles) []logButton {
	k := v.spec.Keys
	btns := []logButton{v.button(k.Search, v.text, v.matchInfo(), styles)}
	if v.link >= 0 {
		btns = append(btns, logButton{action: k.Enter, rank: 1,
			full: fmt.Sprintf("%s %d/%d", v.text.Lookup(TextInfoOpenLink), v.link+1, len(v.doc.links))})
	}
	if v.needle != "" && len(v.hits) > 0 {
		btns = append(btns, logButton{action: k.PrevMatch, rank: 3, full: v.text.Lookup(TextLogPrevMatch)},
			logButton{action: k.NextMatch, rank: 2, full: v.text.Lookup(TextLogNextMatch)})
	}
	if len(v.doc.links) > 0 {
		btns = append(btns, logButton{action: k.PrevLink, rank: 5, full: v.text.Lookup(TextMarkdownPrevLink)},
			logButton{action: k.NextLink, rank: 4, full: v.text.Lookup(TextMarkdownNextLink)})
	}
	return btns
}

// status is the last row: buttons from the left, and at the right the position with a note while the text stands as it
// is. rows is the height of the search field, as searchHeight tells it.
func (v *MarkdownView) status(styles Styles, width, rows int) ([]string, []Target) {
	var long, short string
	if n := len(v.shown); n > 0 {
		from, to := v.lineAt(v.srcOf(v.shown[0])), v.lineAt(v.srcTo(v.shown[n-1]))
		long = v.text.Lookup(TextScrollPosition, from, max(from, to), len(v.lines))
		short = v.text.Lookup(TextLogPositionShort, from, max(from, to), len(v.lines))
	}
	switch {
	case v.large():
		long += ", " + v.text.Lookup(TextMarkdownLarge)
		short += " " + v.text.Lookup(TextMarkdownLargeShort)
	case !v.formatted && v.src != "":
		long += ", " + v.text.Lookup(TextMarkdownBusy)
		short += " " + v.text.Lookup(TextMarkdownBusy)
	}
	if v.searching {
		return searchStatus(styles, width, v.text, v.spec.Keys.Search, &v.query, v.matchInfo(), long, short, rows)
	}
	items, pos := fitButtons(styles, width, v.buttons(styles), long, short)
	line, targets := statusLine(styles, width, items, pos)
	return []string{line}, targets
}

// srcTo is the last source byte of the row p.
func (v *MarkdownView) srcTo(p markdownPlace) int {
	at := v.srcOf(p)
	for _, c := range v.row(p).cells {
		at = max(at, c.src)
	}
	return at
}

// lineAt is the line of source byte off, from 1.
func (v *MarkdownView) lineAt(off int) int {
	return max(sort.Search(len(v.lines), func(i int) bool { return v.lines[i].Start > off }), 1)
}

func (v *MarkdownView) selectPos(x, y int) (textPos, bool) {
	if len(v.shown) == 0 {
		return textPos{}, false
	}
	if y >= len(v.shown) {
		y, x = len(v.shown)-1, math.MaxInt
	}
	at := v.shown[max(y, 0)]
	row, rows := v.row(at), v.rows(at.piece)
	pos := textPos{line: uint64(at.piece), cell: row.from}
	if row.none {
		switch {
		case row.end:
			pos.cell = rows.count
		case row.from == 0 && at.piece > 0:
			// The blank row above a piece ends the one before.
			pos = textPos{line: uint64(at.piece - 1), cell: v.rows(at.piece - 1).count}
		}
		return pos, true
	}
	col, end := v.gutter, 0
	for _, c := range row.cells {
		if c.at >= 0 {
			if x >= col {
				pos.cell = c.at
			}
			end = col + c.cells
		}
		col += c.cells
	}
	if x >= end && row.end {
		pos.cell = rows.count
	}
	return pos, true
}

func (v *MarkdownView) setSelection(sel textRange) { v.sel = sel }

// selectionText is the selected text as it is drawn: a control character as its escape, the marker of a list item
// selected from its start, a tab between the cells of a table and a blank line between paragraphs. What the drawing adds,
// such as lines and bars, never comes with it.
func (v *MarkdownView) selectionText(sel textRange) string {
	var b strings.Builder
	for i := sel.from.line; i <= sel.to.line && i < uint64(len(v.doc.pieces)); i++ {
		p := &v.doc.pieces[i]
		if i > sel.from.line && !p.cont {
			b.WriteByte('\n')
			if p.gap {
				b.WriteByte('\n')
			}
		}
		fields := v.doc.fields(int(i), markdownMarksNone)
		n := 0
		for _, cells := range fields {
			n += len(cells)
		}
		from, to := sel.cells(i, n)
		if from == 0 && (to > 0 || n == 0) {
			b.WriteString(v.doc.markerOf(int(i), v.form))
		}
		at := 0
		for f, cells := range fields {
			if f > 0 && at > from && at < to {
				b.WriteByte('\t')
			}
			for _, c := range cells {
				if at >= from && at < to {
					b.WriteString(c.text)
				}
				at++
			}
		}
	}
	return b.String()
}
