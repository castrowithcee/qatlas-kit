package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// The sizes of a LogView. The application chooses the buffer in LogViewSpec.Lines; the zero value takes
// LogViewDefaultLines and anything above LogViewMaxLines is refused.
const (
	LogViewDefaultLines = 5000
	LogViewMaxLines     = 100000
	// LogViewMaxLineRunes is the longest line a LogView keeps, counted in characters of the escaped text. A
	// longer line is cut and carries a visible mark.
	LogViewMaxLineRunes = 4096
)

const (
	logMaxSourceRunes = 256
	logMaxSourceCells = 16
	logMinText        = 12
	logStampLayout    = "15:04:05"
	logMinuteLayout   = "15:04"
	logStampCells     = 8
	logGutter         = 2
	logSearchFieldMax = 30
)

// LogLine is one line, or a text of several, to append to a LogView.
type LogLine struct {
	// Text may hold line breaks, which split it into several lines that share Time and Source. On arrival tabs
	// become spaces as EscapeTabs says, and other control characters are escaped.
	Text string
	// Time is the time of the line; the zero Time is none.
	Time time.Time
	// Source names where the line came from, such as a stream or a component; empty is none.
	Source string
}

// LogViewKeys are the actions of the key table a log view reads. LogViewActions defines the six that are
// specific to it; the others are the movement and search actions the table already holds for lists.
type LogViewKeys struct {
	// Up and Down scroll by a line, PageUp and PageDown by a page; First, where the table has it, jumps to the
	// oldest line, and Last to the newest, which resumes following.
	Up, Down, PageUp, PageDown, First, Last ActionID
	// Search starts typing a search, Enter keeps it and Back cancels or clears it; without either, Back is left
	// to the application.
	Search, Enter, Back ActionID
	// Follow switches following the newest line on and off.
	Follow ActionID
	// NextMatch and PrevMatch jump to the next and previous line with a match, with wrap-around.
	NextMatch, PrevMatch ActionID
	// Wrap and Timestamps switch the wrapping of long lines and the time column.
	Wrap, Timestamps ActionID
	// Filter opens the choice of the period; it is optional, and without it the view has no filter button.
	Filter ActionID
	// FilterForm are the form keys the choice of the period reads; the filter action needs all of them.
	FilterForm FormKeys
}

// The IDs of the actions LogViewActions defines.
const (
	ActionLogFollow     ActionID = "log.follow"
	ActionLogNextMatch  ActionID = "log.next"
	ActionLogPrevMatch  ActionID = "log.prev"
	ActionLogWrap       ActionID = "log.wrap"
	ActionLogTimestamps ActionID = "log.time"
	ActionLogFilter     ActionID = "log.filter"
)

// LogViewActions are the actions only a log view needs, with their default keys, for an application to add
// to its table; LogViewKeys then names them. Scrolling, search, enter and back are the application's existing
// actions, so the table keeps one meaning per key.
func LogViewActions() []Action {
	return []Action{
		{ID: ActionLogFollow, Level: LevelLetter, DefaultKeys: []string{"L"}, Help: TextLogFollow},
		{ID: ActionLogNextMatch, Level: LevelLetter, DefaultKeys: []string{"]"}, Help: TextLogNextMatch},
		{ID: ActionLogPrevMatch, Level: LevelLetter, DefaultKeys: []string{"["}, Help: TextLogPrevMatch},
		{ID: ActionLogWrap, Level: LevelLetter, DefaultKeys: []string{"w"}, Help: TextLogWrap},
		{ID: ActionLogTimestamps, Level: LevelLetter, DefaultKeys: []string{"t"}, Help: TextLogTimestamps},
		{ID: ActionLogFilter, Level: LevelLetter, DefaultKeys: []string{"T"}, Help: TextLogFilter},
	}
}

// LogViewSpec is what a log view keeps and the keys it reads.
type LogViewSpec struct {
	// Lines is the size of the ring buffer; when it is full, the oldest lines go. Zero takes
	// LogViewDefaultLines.
	Lines int
	Keys  LogViewKeys
	// Wrap and Timestamps are the start state of the two switches.
	Wrap, Timestamps bool
	// Filter is the period the view starts with; the zero value shows every line. A count in it must use one
	// of Units.
	Filter LogFilter
	// Units are the units the application offers for a count of the last minutes, hours, days or months; none
	// offers all four.
	Units []LogFilterUnit
	// Now is the clock of the view, for a period relative to now and for the end of a range; nil takes time.Now.
	Now func() time.Time
	// FieldLook draws the search line and the fields of the choice of the period framed, the zero value, or flat.
	FieldLook FieldLook
}

type logLine struct {
	text   string // escaped, at most LogViewMaxLineRunes characters
	source string // escaped
	at     time.Time
	cut    bool
}

// LogView shows lines that arrive over time: a ring buffer, following the newest line, scrolling, search
// with highlighted matches, wrapping and a time column. It holds the lines as escaped text; the application
// owns where they come from.
type LogView struct {
	spec LogViewSpec
	keys *Keymap
	text Translator

	buf      []logLine
	start    int
	nextSeq  uint64 // the sequence number the next line gets; the line at index i of the buffer has first()+i
	srcWidth int

	following bool
	top       uint64 // the line of the first shown row while not following
	topSub    int    // the rows of it that stand above the view
	unseen    int    // lines that arrived since following stopped

	query     textLine
	needle    string
	searching bool
	hits      []uint64
	cur       uint64
	hasCur    bool

	wrap, stamps bool

	filter  LogFilter
	units   []LogFilterUnit
	now     func() time.Time
	pending bool            // the filter was changed by the user and the application has not taken it yet
	fm      *logFilterModal // the open choice of the period
	// What the last drawing found, for the keys and the wheel, and for a selection with the mouse. width is that of
	// the text beside the scroll bar.
	width, body int
	counted     logRows
	layout      selLayout

	sel textRange
}

// logRows counts the rows of the wrapped lines once for a width: ends[i] is the row behind line from+i. The rows of
// lines that went stay counted up to base, so a line that comes or goes changes no other entry.
type logRows struct {
	width int // 0 for nothing counted
	from  uint64
	base  int
	ends  []int
}

// NewLogView checks spec and returns an empty log view that follows. It rejects a negative or too large
// buffer, a missing key (First is optional), a key that names no action of keys and one that two entries share.
func NewLogView(spec LogViewSpec, keys *Keymap, text Translator) (*LogView, error) {
	if keys == nil || text == nil {
		return nil, errors.New("the log view needs a key table and a translator")
	}
	var errs []error
	switch {
	case spec.Lines < 0:
		errs = append(errs, fmt.Errorf("log view: the buffer holds %d lines; it cannot be negative", spec.Lines))
	case spec.Lines > LogViewMaxLines:
		errs = append(errs, fmt.Errorf("log view: the buffer holds %d lines; the most is %d", spec.Lines, LogViewMaxLines))
	}
	k := spec.Keys
	errs = append(errs, checkKeys("log view", keys, []namedKey{
		{"up", k.Up, true}, {"down", k.Down, true}, {"page up", k.PageUp, true}, {"page down", k.PageDown, true},
		{"first", k.First, false}, {"last", k.Last, true}, {"search", k.Search, true}, {"enter", k.Enter, true},
		{"back", k.Back, true}, {"follow", k.Follow, true}, {"next match", k.NextMatch, true},
		{"previous match", k.PrevMatch, true}, {"wrap", k.Wrap, true}, {"timestamps", k.Timestamps, true},
		{"filter", k.Filter, false},
	})...)
	if err := spec.FieldLook.check(); err != nil {
		errs = append(errs, fmt.Errorf("log view: %w", err))
	}
	units := slices.Clone(spec.Units)
	if len(units) == 0 {
		units = allLogUnits()
	}
	for i, u := range units {
		switch {
		case !u.valid():
			errs = append(errs, fmt.Errorf("log view: filter unit %d is unknown", u))
		case slices.Contains(units[:i], u):
			errs = append(errs, fmt.Errorf("log view: filter unit %d is listed twice", u))
		}
	}
	l := &LogView{spec: spec, keys: keys, text: text, following: true, wrap: spec.Wrap, stamps: spec.Timestamps,
		units: units, now: spec.Now, width: 80, body: 23}
	if l.now == nil {
		l.now = time.Now
	}
	if err := spec.Filter.Validate(); err != nil {
		errs = append(errs, fmt.Errorf("log view: the start filter: %w", err))
	} else if spec.Filter.Kind == LogFilterLast && !slices.Contains(units, spec.Filter.Unit) {
		errs = append(errs, fmt.Errorf("log view: the start filter: %w", ErrLogFilterUnit))
	}
	if k.Filter != "" {
		for _, kind := range []ChoiceID{logKindAll, logKindLast, logKindRange} {
			if _, err := l.filterForm(&logFilterModal{kind: kind, count: "1", unit: firstUnit(units[0])}); err != nil {
				errs = append(errs, fmt.Errorf("log view: the filter form: %w", err))
				break
			}
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	if spec.Lines == 0 {
		l.spec.Lines = LogViewDefaultLines
	}
	l.filter = spec.Filter.normalized()
	l.syncFollow()
	return l, nil
}

// Len is the number of lines held.
func (l *LogView) Len() int { return len(l.buf) }

// Following reports whether the view shows the newest line as lines arrive. It does not while the filter is a
// range that has ended.
func (l *LogView) Following() bool { return l.following && l.canFollow() }

// Filter is the period the view shows.
func (l *LogView) Filter() LogFilter { return l.filter }

// FilterUnits are the units the view offers for a count, in the order of the spec.
func (l *LogView) FilterUnits() []LogFilterUnit { return slices.Clone(l.units) }

// SetFilter makes f the period; following resumes unless the period is a range that has ended. It refuses a filter that is invalid or counts in a unit the view does not
// offer, and then changes nothing. The lines already held that lie outside the new period go; lines for the
// new period are the application's to supply again with Append. A change the application makes itself is not
// reported by TakeFilterChange.
func (l *LogView) SetFilter(f LogFilter) error {
	if err := l.checkFilter(f); err != nil {
		return err
	}
	l.applyFilter(f)
	return nil
}

// TakeFilterChange returns the period the user chose and true once after each change the view made on its
// own, and then false until the next; the application reloads the lines for it, with Bounds for the time of
// the reload. The view loads nothing itself.
func (l *LogView) TakeFilterChange() (LogFilter, bool) {
	if !l.pending {
		return LogFilter{}, false
	}
	l.pending = false
	return l.filter, true
}

// canFollow reports whether following makes sense: not once the end of the period has passed.
func (l *LogView) canFollow() bool { return !l.filter.closed(l.now()) }

// syncFollow stops following when the period has ended.
func (l *LogView) syncFollow() {
	if l.following && !l.canFollow() {
		l.pause()
	}
}

// applyFilter sets the period and drops the held lines outside it, at the time of the clock now. The lines
// that remain keep their order but not their numbers, so the position starts at the oldest line and the
// current match goes; the search is made again over what remains.
func (l *LogView) applyFilter(f LogFilter) {
	f = f.normalized()
	if f.same(l.filter) {
		return
	}
	l.filter = f
	begin, end := f.Bounds(l.now())
	kept := make([]logLine, 0, len(l.buf))
	for i := range l.buf {
		if ln := l.line(i); inPeriod(ln.at, begin, end) {
			kept = append(kept, ln)
		}
	}
	l.buf, l.start, l.counted = kept, 0, logRows{}
	l.hasCur, l.unseen, l.sel = false, 0, textRange{}
	l.top, l.topSub = l.first(), 0
	l.queryChanged()
	if l.canFollow() {
		l.resume()
	} else {
		l.syncFollow()
	}
}

// Clear drops every line held, the matches and the count of new lines and puts the position at the start. The
// period, the search text, the wrap and time switches stay, and following resumes where the period allows it.
// The application calls it before it supplies the lines of a new period.
func (l *LogView) Clear() {
	l.buf, l.start, l.srcWidth, l.counted = nil, 0, 0, logRows{}
	l.hits, l.hasCur, l.unseen, l.sel = l.hits[:0], false, 0, textRange{}
	l.top, l.topSub = l.first(), 0
	l.following = false
	l.resume()
	l.syncFollow()
}

// Query is the search text.
func (l *LogView) Query() string { return l.query.String() }

// Searching reports whether the search text is being typed.
func (l *LogView) Searching() bool { return l.searching }

// Input is the input focus the view reads keys in: text while a search is typed, navigation otherwise.
func (l *LogView) Input() InputFocus {
	if l.fm != nil {
		return l.fm.form.Input()
	}
	if l.searching {
		return InputText
	}
	return InputNavigation
}

func (l *LogView) first() uint64 { return l.nextSeq - uint64(len(l.buf)) }

func (l *LogView) line(i int) logLine { return l.buf[(l.start+i)%len(l.buf)] }

// Append adds lines at the end. A text with line breaks becomes several lines; a line break is "\n" or
// "\r\n", and one at the very end of a text ends its last line instead of adding an empty one. Every line is
// escaped before it is stored and cut to LogViewMaxLineRunes characters with a visible mark. When the buffer
// is full, the oldest lines go; the position, the matches and the current match follow what remains. A line
// whose time lies outside the period of the filter, at the time of the call, is not kept; a line without time
// is.
func (l *LogView) Append(lines ...LogLine) {
	begin, end := l.filter.Bounds(l.now())
	for _, in := range lines {
		if !inPeriod(in.Time, begin, end) {
			continue
		}
		text := strings.ReplaceAll(in.Text, "\r\n", "\n")
		text = strings.TrimSuffix(text, "\n")
		source := Escape(truncateRunes(in.Source, logMaxSourceRunes))
		if w := lipgloss.Width(source); w > l.srcWidth {
			l.srcWidth = min(w, logMaxSourceCells)
		}
		for _, part := range strings.Split(text, "\n") {
			l.push(logLine{text: part, source: source, at: in.Time})
		}
	}
	first := l.first()
	if i := sortSearch(l.hits, first); i > 0 {
		l.hits = append(l.hits[:0], l.hits[i:]...)
	}
	if l.hasCur && l.cur < first {
		l.hasCur = false
	}
	if l.top < first {
		l.top, l.topSub = first, 0
	}
	l.syncFollow()
}

func (l *LogView) push(ln logLine) {
	raw, cut := cutRunes(ln.text, LogViewMaxLineRunes)
	esc := EscapeTabs(raw)
	if e, c := cutRunes(esc, LogViewMaxLineRunes); c {
		esc, cut = e, true
	}
	ln.text, ln.cut = esc, cut
	if len(l.buf) < l.spec.Lines {
		l.buf = append(l.buf, ln)
	} else {
		l.buf[l.start] = ln
		l.start = (l.start + 1) % len(l.buf)
	}
	if l.matches(ln) {
		l.hits = append(l.hits, l.nextSeq)
	}
	l.nextSeq++
	if !l.following {
		l.unseen++
	}
}

func truncateRunes(s string, n int) string {
	s, _ = cutRunes(s, n)
	return s
}

// cutRunes keeps the first n characters of s and reports whether it dropped any.
func cutRunes(s string, n int) (string, bool) {
	if len(s) <= n {
		return s, false
	}
	count := 0
	for i := range s {
		if count == n {
			return s[:i], true
		}
		count++
	}
	return s, false
}

func sortSearch(seqs []uint64, v uint64) int {
	i, _ := slices.BinarySearch(seqs, v)
	return i
}

func foldRunes(s string) []rune {
	r := []rune(s)
	for i := range r {
		r[i] = unicode.ToLower(r[i])
	}
	return r
}

func (l *LogView) matches(ln logLine) bool {
	return l.needle != "" && strings.Contains(string(foldRunes(ln.text)), l.needle)
}

// setQuery makes the typed text the search and finds its matches again.
func (l *LogView) queryChanged() {
	l.needle = string(foldRunes(Escape(l.query.String())))
	l.hits, l.hasCur = l.hits[:0], false
	if l.needle == "" {
		return
	}
	for i := range l.buf {
		if l.matches(l.line(i)) {
			l.hits = append(l.hits, l.first()+uint64(i))
		}
	}
}

// geometry is how a line is laid out in a width.
type logGeometry struct {
	gutter, stamp, source, text int
}

func (l *LogView) geometry(width int) logGeometry {
	g := logGeometry{}
	if width >= 6 {
		g.gutter = logGutter
	}
	if l.stamps {
		g.stamp = logStampCells + 1
	}
	if l.srcWidth > 0 {
		g.source = l.srcWidth + 1
	}
	g.text = width - g.gutter - g.stamp - g.source
	if g.text < logMinText {
		g.source = 0
		g.text = width - g.gutter - g.stamp
	}
	if g.text < logMinText {
		g.stamp = 0
		g.text = width - g.gutter
	}
	g.text = max(g.text, 1)
	return g
}

func (l *LogView) mark() string { return " " + Escape(l.text.Lookup(TextLogCut)) }

func runeCells(r rune) int {
	if r < 0x7f {
		return 1
	}
	return ansi.StringWidth(string(r))
}

func cells(runes []rune) int {
	w := 0
	for _, r := range runes {
		w += runeCells(r)
	}
	return w
}

// wrapRanges breaks runes into rows of at most width cells; there is always at least one row.
func wrapRanges(runes []rune, width int) [][2]int {
	var out [][2]int
	from, used := 0, 0
	for i, r := range runes {
		w := runeCells(r)
		if used+w > width && i > from {
			out = append(out, [2]int{from, i})
			from, used = i, 0
		}
		used += w
	}
	return append(out, [2]int{from, len(runes)})
}

// rowsOf is the number of rows of a wrapped line in width cells, as wrapRanges breaks it, without its cost.
func (l *LogView) rowsOf(ln logLine, width int) int {
	mark := ""
	if ln.cut {
		mark = l.mark()
	}
	n, used, empty := 1, 0, true
	for _, part := range []string{ln.text, mark} {
		for _, r := range part {
			w := runeCells(r)
			if used+w > width && !empty {
				n, used = n+1, 0
			}
			used, empty = used+w, false
		}
	}
	return n
}

// countRows counts the lines that came since the last count, all of them for another width.
func (l *LogView) countRows() {
	c, first, width := &l.counted, l.first(), l.geometry(l.width).text
	if gone := first - c.from; c.width != width || gone > uint64(len(c.ends)) {
		*c = logRows{width: width, from: first}
	} else if gone > 0 {
		c.from, c.base, c.ends = first, c.ends[gone-1], c.ends[gone:]
	}
	end := c.base
	if n := len(c.ends); n > 0 {
		end = c.ends[n-1]
	}
	for i := len(c.ends); i < len(l.buf); i++ {
		end += l.rowsOf(l.line(i), width)
		c.ends = append(c.ends, end)
	}
}

// rowsAbove is the number of rows drawn above the line at index i, and for the number of lines that of all rows.
func (l *LogView) rowsAbove(i int) int {
	if !l.wrap || i == 0 {
		return i
	}
	l.countRows()
	return l.counted.ends[i-1] - l.counted.base
}

// lineOf is the index of the line that holds a row of all, and the rows of it above that one.
func (l *LogView) lineOf(row int) (i, sub int) {
	if !l.wrap || len(l.buf) == 0 {
		return row, 0
	}
	l.countRows()
	i, _ = slices.BinarySearch(l.counted.ends, l.counted.base+row+1)
	return i, row - l.rowsAbove(i)
}

// lastTop is the first row of the page that ends with the newest line.
func (l *LogView) lastTop() int { return max(l.rowsAbove(len(l.buf))-l.body, 0) }

// topRow is the first shown row of all, as View draws it.
func (l *LogView) topRow() int {
	last := l.lastTop()
	if l.following || last == 0 {
		return last
	}
	i := int(l.top - l.first())
	from := l.rowsAbove(i)
	return min(from+min(l.topSub, l.rowsAbove(i+1)-from-1), last)
}

// setTop makes row the first shown one and stops at the ends.
func (l *LogView) setTop(row int) {
	i, sub := l.lineOf(max(min(row, l.lastTop()), 0))
	l.top, l.topSub = l.first()+uint64(i), sub
}

// pause stops following where the view stands.
func (l *LogView) pause() {
	if l.following {
		l.setTop(l.topRow())
		l.following, l.unseen = false, 0
	}
}

func (l *LogView) resume() {
	if l.canFollow() {
		l.following, l.unseen = true, 0
	}
}

// scroll moves the first shown row by n and stops at both ends. Up stops following; reaching the end
// resumes it only where resume says so.
func (l *LogView) scroll(n int, resume bool) {
	if n < 0 {
		l.pause()
	}
	if l.following || n == 0 {
		return
	}
	at := l.topRow() + n
	l.setTop(at)
	if resume && n > 0 && at >= l.lastTop() {
		l.resume()
	}
}

// scrollTo is Wheel for the scroll bar: it makes row at the first shown one.
func (l *LogView) scrollTo(at int) { l.scroll(at-l.topRow(), true) }

// Wheel scrolls by the notches of the wheel, WheelTextLines a notch. Up stops following, and the end of
// the lines resumes it.
func (l *LogView) Wheel(steps int) {
	if l.fm != nil {
		l.fm.form.Wheel(steps)
		return
	}
	l.scroll(steps*WheelTextLines, true)
}

// goTo shows the line seq, about in the middle of the page, and of a line higher than the page its first match. It
// stops following.
func (l *LogView) goTo(seq uint64) {
	l.pause()
	l.cur, l.hasCur = seq, true
	idx := int(seq - l.first())
	from := l.rowsAbove(idx)
	rows := l.rowsAbove(idx+1) - from
	if rows > l.body {
		text := l.line(idx).text
		l.setTop(from + matchTop([]rune(text), foldRunes(text), []rune(l.needle), l.geometry(l.width).text, l.body))
		return
	}
	above := (l.body - rows) / 2
	t := idx
	for t > 0 && from-l.rowsAbove(t-1) <= above {
		t--
	}
	l.top, l.topSub = l.first()+uint64(t), 0
}

// stepMatch jumps to the next or previous line with a match, with wrap-around; from no current match it
// starts at the first shown line.
func (l *LogView) stepMatch(forward bool) {
	if len(l.hits) == 0 {
		return
	}
	at, _ := l.lineOf(l.topRow())
	from := l.first() + uint64(at)
	var i int
	switch {
	case l.hasCur && forward:
		i, _ = slices.BinarySearch(l.hits, l.cur+1)
	case l.hasCur:
		i, _ = slices.BinarySearch(l.hits, l.cur)
		i--
	case forward:
		i, _ = slices.BinarySearch(l.hits, from)
	default:
		i, _ = slices.BinarySearch(l.hits, from)
		i--
	}
	l.goTo(l.hits[(i%len(l.hits)+len(l.hits))%len(l.hits)])
}

// Update handles a key. handled is false for a key the view leaves to the application, such as back with
// no search to cancel.
func (l *LogView) Update(msg tea.KeyPressMsg) (handled bool) {
	if l.fm != nil {
		return l.updateFilter(msg)
	}
	focus := l.Input()
	k := l.spec.Keys
	if focus == InputText && l.query.takesEnd(msg) {
		l.query.edit(msg, false, l.keys)
		return true
	}
	for _, id := range []ActionID{k.Back, k.Enter, k.Search, k.Up, k.Down, k.PageUp, k.PageDown, k.First, k.Last,
		k.Follow, k.NextMatch, k.PrevMatch, k.Wrap, k.Timestamps, k.Filter} {
		if id != "" && l.keys.Is(msg, id, focus) {
			return l.Act(id)
		}
	}
	if focus == InputText {
		handled, changed := l.query.edit(msg, false, l.keys)
		if changed {
			l.queryChanged()
		}
		return handled
	}
	return false
}

// Paste puts pasted text into the search text at its cursor, cleaned as a text line cleans it, and reports
// whether the view took it. Nothing is taken unless a search is being typed.
func (l *LogView) Paste(text string) bool {
	if l.fm != nil || !l.searching || !l.query.insert(text) {
		return false
	}
	l.queryChanged()
	return true
}

// Act runs one of the log view keys as its key does, for a click or a command that stands for the key.
func (l *LogView) Act(id ActionID) (handled bool) {
	k := l.spec.Keys
	if id == "" {
		return false
	}
	if l.fm != nil {
		return l.filterAct(id)
	}
	switch id {
	case k.Back:
		if !l.searching && l.needle == "" {
			return false
		}
		l.searching = false
		l.query.clear()
		l.queryChanged()
	case k.Enter:
		if !l.searching {
			return false
		}
		l.searching = false
		l.stepMatch(true)
	case k.Search:
		if !l.searching {
			l.query.move(len(l.query.runes))
		}
		l.searching = true
	case k.Up:
		l.scroll(-1, false)
	case k.Down:
		l.scroll(1, false)
	case k.PageUp:
		l.scroll(-max(l.body-1, 1), false)
	case k.PageDown:
		l.scroll(max(l.body-1, 1), false)
	case k.First:
		l.pause()
		l.setTop(0)
	case k.Last:
		l.resume()
	case k.Follow:
		if l.following {
			l.pause()
		} else {
			l.resume()
		}
	case k.NextMatch:
		l.stepMatch(true)
	case k.PrevMatch:
		l.stepMatch(false)
	case k.Wrap:
		l.wrap = !l.wrap
	case k.Timestamps:
		l.stamps = !l.stamps
	case k.Filter:
		l.openFilter()
	default:
		return false
	}
	return true
}

// Click handles a click on a target the view drew, as the MouseMap of its targets reports it: a button of the
// status line does what its key does.
func (l *LogView) Click(r MouseResult) (handled bool) {
	if l.fm != nil {
		return l.clickFilter(r)
	}
	return r.Handled && l.Act(r.Action)
}

// Hints are the keys of the view for a key line, for the input focus Input names.
func (l *LogView) Hints() []Hint {
	if l.fm != nil {
		return l.filterHints()
	}
	k := l.spec.Keys
	if l.searching {
		return []Hint{{Action: k.Enter, Label: TextKeyEnter}, {Action: k.Back, Label: TextKeyBack, Kind: HintAlways}}
	}
	hints := []Hint{{Action: k.Search, Label: TextKeySearch}, {Action: k.Follow, Label: TextLogFollow, Priority: 1}}
	if l.needle != "" {
		hints = append(hints, Hint{Action: k.NextMatch, Label: TextLogNextMatch, Priority: 1},
			Hint{Action: k.PrevMatch, Label: TextLogPrevMatch, Priority: 1})
	}
	if k.Filter != "" {
		hints = append(hints, Hint{Action: k.Filter, Label: TextLogFilter, Priority: 2})
	}
	hints = append(hints, Hint{Action: k.Wrap, Label: TextLogWrap, Priority: 2},
		Hint{Action: k.Timestamps, Label: TextLogTimestamps, Priority: 2},
		Hint{Action: k.Up, Label: TextHelpScroll, Kind: HintNavigation},
		Hint{Action: k.Down, Label: TextHelpScroll, Kind: HintNavigation})
	if l.needle != "" {
		hints = append(hints, Hint{Action: k.Back, Label: TextKeyBack, Priority: 1})
	}
	return hints
}

// View draws the log view with styles in width by height cells: the lines that fit, from the first shown
// row on, with the last column for the scroll bar of lines that do not fit, and in the last row the buttons and the
// position. It returns a target for the whole area and one each for the scroll bar and the buttons in the status
// line, counted from the top left of the view.
func (l *LogView) View(styles Styles, width, height int) (string, []Target) {
	width, height = max(width, 0), max(height, 0)
	if width == 0 || height == 0 {
		return finishPage(nil, nil, width, height)
	}
	l.width, l.body = max(width-1, 1), height
	l.syncFollow()
	if height >= 2 {
		l.body = height - 1
	}
	// The line below a flat search field takes a row of the text, while one is left beside it.
	under := l.searching && l.spec.FieldLook == FieldsFlat && height >= 3
	if under {
		l.body--
	}
	l.layout = l.layout[:0]
	g := l.geometry(l.width)
	var lines []string
	first, row := l.first(), l.topRow()
	at, sub := l.lineOf(row)
	if len(l.buf) == 0 {
		lines = append(lines, styles.Render(StyleHint, styles.Truncate(Escape(l.text.Lookup(TextLogEmpty)), width)))
	}
	shown := 0
	for i := at; i < len(l.buf) && len(lines) < l.body; i++ {
		lines = append(lines, l.rows(l.line(i), first+uint64(i), g, styles)...)
		if i == at {
			lines, l.layout = lines[sub:], l.layout[sub:]
		}
		shown++
	}
	if len(lines) > l.body {
		lines = lines[:l.body]
		l.layout = l.layout[:l.body]
	}
	targets := []Target{{Rect: Rect{Width: width, Height: height}, Zone: ZoneRows},
		{Rect: Rect{Width: width, Height: l.body}, Zone: ZoneRows, selection: l}}
	bar := scrollbar{part: l, at: row, shown: l.body, total: l.rowsAbove(len(l.buf))}
	lines, targets = styles.scrollBar(lines, targets, bar, width-1, 0, l.body, ZoneRows)
	if height >= 2 {
		for len(lines) < l.body {
			lines = append(lines, "")
		}
		status, st := l.status(styles, width, at, shown, under)
		targets = append(targets, OffsetTargets(st, 0, l.body)...)
		lines = append(lines, status...)
	}
	return finishPage(lines, targets, width, height)
}

// rows draws one line in the rows it needs.
func (l *LogView) rows(ln logLine, seq uint64, g logGeometry, styles Styles) []string {
	runes := []rune(ln.text)
	var mask []bool
	if l.needle != "" {
		mask = hitMask(foldRunes(ln.text), []rune(l.needle))
	}
	isCur := l.hasCur && seq == l.cur
	lead := strings.Repeat(" ", g.gutter)
	switch {
	case g.gutter == 0:
		lead = ""
	case isCur:
		lead = styles.Render(StyleSelectionMark, styles.SelectionMark()) + " "
	case slices.Contains(mask, true):
		lead = styles.Render(StyleActive, styles.Glyph(GlyphMask)) + " "
	}
	if g.stamp > 0 {
		stamp := strings.Repeat(" ", logStampCells)
		if !ln.at.IsZero() {
			stamp = ln.at.Format(logStampLayout)
		}
		lead += styles.Render(StyleHint, stamp) + " "
	}
	if g.source > 0 {
		src := Pad(styles.Truncate(ln.source, g.source-1), g.source-1)
		lead += styles.Render(StyleHint, src) + " "
	}
	indent := strings.Repeat(" ", g.gutter+g.stamp+g.source)
	mark := []rune(nil)
	if ln.cut {
		mark = []rune(l.mark())
	}
	sa, sb := l.sel.cells(seq, len(runes))
	widths := func(from, to int) []int {
		w := make([]int, 0, to-from)
		for _, r := range runes[from:to] {
			w = append(w, runeCells(r))
		}
		return w
	}
	x := g.gutter + g.stamp + g.source
	if !l.wrap {
		row, end := l.clipped(runes, mark, mask, isCur, sa, sb, g.text, styles)
		l.layout = append(l.layout, selRow{line: seq, x: x, widths: widths(0, end), end: true, lineLen: len(runes)})
		return []string{lead + row}
	}
	all := append(slices.Clone(runes), mark...)
	var out []string
	ranges := wrapRanges(all, g.text)
	for i, rg := range ranges {
		prefix := indent
		if i == 0 {
			prefix = lead
		}
		out = append(out, prefix+segments(all, rg[0], rg[1], len(runes), mask, isCur, sa, sb, styles))
		from, to := min(rg[0], len(runes)), min(rg[1], len(runes))
		l.layout = append(l.layout, selRow{line: seq, x: x, from: from, widths: widths(from, to),
			end: i == len(ranges)-1 || rg[1] >= len(runes), lineLen: len(runes)})
	}
	return out
}

// clipped is the text of a line that does not wrap, cut to room cells with the ellipsis glyph, and how many
// characters of it stand; the mark of a cut line stays at the end.
func (l *LogView) clipped(runes, mark []rune, mask []bool, isCur bool, sa, sb, room int, styles Styles) (string, int) {
	room -= cells(mark)
	tail := segments(mark, 0, len(mark), 0, nil, false, 0, 0, styles)
	if cells(runes) <= room {
		return segments(runes, 0, len(runes), len(runes), mask, isCur, sa, sb, styles) + tail, len(runes)
	}
	ellipsis := styles.Glyph(GlyphEllipsis)
	room = max(room-lipgloss.Width(ellipsis), 0)
	end, used := 0, 0
	for end < len(runes) && used+runeCells(runes[end]) <= room {
		used += runeCells(runes[end])
		end++
	}
	return segments(runes, 0, end, len(runes), mask, isCur, sa, sb, styles) + styles.Render(StyleHint, ellipsis) + tail, end
}

// segments draws runes[from:to]: text, matches, the selection [sa, sb) and, from bodyLen on, the mark of a cut
// line.
func segments(runes []rune, from, to, bodyLen int, mask []bool, isCur bool, sa, sb int, styles Styles) string {
	kind := func(i int) int {
		switch {
		case i >= bodyLen:
			return 2
		case i >= sa && i < sb:
			return 3
		case i < len(mask) && mask[i]:
			return 1
		}
		return 0
	}
	var b strings.Builder
	for i := from; i < to; {
		j := i
		for j < to && kind(j) == kind(i) {
			j++
		}
		style := StyleText
		switch kind(i) {
		case 1:
			style = StyleActive
			if isCur {
				style = StyleActiveRow
			}
		case 2:
			style = StyleWarn
		case 3:
			style = StyleActiveRow
		}
		b.WriteString(styles.Render(style, string(runes[i:j])))
		i = j
	}
	return b.String()
}

// hitMask marks the characters of hay, folded, that belong to an occurrence of needle.
func hitMask(hay, needle []rune) []bool {
	mask := make([]bool, len(hay))
	for i := 0; i+len(needle) <= len(hay) && len(needle) > 0; i++ {
		if slices.Equal(hay[i:i+len(needle)], needle) {
			for j := i; j < i+len(needle); j++ {
				mask[j] = true
			}
			i += len(needle) - 1
		}
	}
	return mask
}

// matchTop is the row of a line, wrapped to width cells, a page of body rows starts at to show the first match about
// in its middle. hay is runes folded.
func matchTop(runes, hay, needle []rune, width, body int) int {
	at := slices.Index(hitMask(hay, needle), true)
	first, last := 0, 0
	for i, rg := range wrapRanges(runes, width) {
		if rg[0] <= at {
			first = i
		}
		if rg[0] < at+len(needle) {
			last = i
		}
	}
	return max(first-max(body-(last-first+1), 0)/2, 0)
}

// logButton is one button of the status line. rank orders what goes first when the width runs short: the
// highest rank goes first. A room for a further button is a further entry of logButtons.
type logButton struct {
	action ActionID
	rank   int
	// key stands before the text, which is full with its label and short without it; both name the state of
	// a switch in words.
	key, full, short string
}

// logButtons are the buttons the view offers now, in the order they stand. A switch shows its state as
// the word on or off.
func (l *LogView) logButtons(styles Styles) []logButton {
	k := l.spec.Keys
	key := func(a ActionID) string { return l.keys.Label(a) }
	join := func(parts ...string) string {
		var out []string
		for _, p := range parts {
			if p != "" {
				out = append(out, p)
			}
		}
		return strings.Join(out, " ")
	}
	state := func(on bool) string {
		if on {
			return l.text.Lookup(TextLogOn)
		}
		return l.text.Lookup(TextLogOff)
	}
	word := l.text.Lookup(TextLogFollowing)
	if !l.following {
		word = l.text.Lookup(TextLogPaused)
		if l.unseen > 0 {
			word = l.text.Lookup(TextLogPausedNew, l.unseen)
		}
	}
	followShort := state(l.following)
	if !l.canFollow() {
		word = l.text.Lookup(TextLogRangeEnded)
	} else if !l.following && l.unseen > 0 {
		followShort += ", " + l.text.Lookup(TextLogNew, l.unseen)
	}
	btns := []logButton{{action: k.Follow, rank: 0, key: key(k.Follow), full: word, short: followShort}}
	search := logButton{action: k.Search, rank: 1, key: key(k.Search), full: l.text.Lookup(TextKeySearch)}
	if l.needle != "" {
		info := l.matchInfo()
		q := logQueryTail(l.query.String(), styles.Glyph(GlyphEllipsis))
		search.full = join(q, info)
		search.short = search.full
	}
	btns = append(btns, search)
	if k.Filter != "" {
		sum := l.filterSummary()
		btns = append(btns, logButton{action: k.Filter, rank: 2, key: key(k.Filter),
			full: join(l.text.Lookup(TextLogFilter)+":", sum), short: sum})
	}
	if l.needle != "" && len(l.hits) > 0 {
		btns = append(btns,
			logButton{action: k.PrevMatch, rank: 4, key: key(k.PrevMatch), full: l.text.Lookup(TextLogPrevMatch)},
			logButton{action: k.NextMatch, rank: 3, key: key(k.NextMatch), full: l.text.Lookup(TextLogNextMatch)})
	}
	return append(btns,
		logButton{action: k.Wrap, rank: 5, key: key(k.Wrap), full: join(l.text.Lookup(TextLogWrap), state(l.wrap)), short: state(l.wrap)},
		logButton{action: k.Timestamps, rank: 6, key: key(k.Timestamps), full: join(l.text.Lookup(TextLogTimestamps), state(l.stamps)), short: state(l.stamps)})
}

// filterSummary names the period in few words: all, the last count and unit, or the range with the dates in
// the layout of the language; the year is named only where it is not the year of the clock.
func (l *LogView) filterSummary() string {
	f := l.filter
	switch f.Kind {
	case LogFilterLast:
		unit := map[LogFilterUnit]TextID{LogUnitMinutes: TextLogUnitMinutes, LogUnitHours: TextLogUnitHours,
			LogUnitDays: TextLogUnitDays, LogUnitMonths: TextLogUnitMonths}[f.Unit]
		return l.text.Lookup(TextLogFilterLast, f.Count, l.text.Lookup(unit))
	case LogFilterRange:
		layout := TextLogDateTime
		if y := l.now().Year(); f.From.Year() != y || f.Until.Year() != y {
			layout = TextLogDateTimeYear
		}
		until := f.Until.Format(logMinuteLayout)
		if fy, fm, fd := f.From.Date(); !sameDay(f.Until, fy, fm, fd) {
			until = f.Until.Format(l.text.Lookup(layout))
		}
		return l.text.Lookup(TextLogFilterRange, f.From.Format(l.text.Lookup(layout)), until)
	}
	return l.text.Lookup(TextLogFilterAll)
}

func sameDay(t time.Time, y int, m time.Month, d int) bool {
	ty, tm, td := t.Date()
	return ty == y && tm == m && td == d
}

// matchInfo says how many matches the search has, or which one is current.
func (l *LogView) matchInfo() string {
	switch n := len(l.hits); {
	case n > 0 && l.hasCur:
		i, _ := slices.BinarySearch(l.hits, l.cur)
		return l.text.Lookup(TextLogMatch, i+1, n)
	case n == 1:
		return l.text.Lookup(TextLogOneMatch)
	case n > 0:
		return l.text.Lookup(TextLogMatches, n)
	}
	return l.text.Lookup(TextLogNoMatches)
}

// logQueryTail is the search text of a button: the end of it when it is long.
func logQueryTail(q, mark string) string {
	r := []rune(q)
	if len(r) > logSearchFieldMax {
		return mark + string(r[len(r)-logSearchFieldMax+1:])
	}
	return q
}

// status is the last row: buttons from the left and the position at the right. Where the width runs short,
// first the labels go and the keys stay, then buttons go by rank, the period button before the follow and search buttons, and the
// position gives way last: to a shorter form, and only below that is it cut. While the search text is typed
// the row holds that field and the position. Flat, under adds the line below the field as a second row.
func (l *LogView) status(styles Styles, width, at, shown int, under bool) ([]string, []Target) {
	var long, short string
	if n := len(l.buf); n > 0 && shown > 0 {
		long = l.text.Lookup(TextScrollPosition, at+1, at+shown, n)
		short = l.text.Lookup(TextLogPositionShort, at+1, at+shown, n)
	}
	var items []statusItem
	var pos string
	fieldW := 0
	if l.searching {
		items, pos, fieldW = searchStatus(styles, width, l.keys.Label(l.spec.Keys.Search), l.spec.Keys.Search, &l.query, l.matchInfo(), long, short, l.spec.FieldLook)
	} else {
		items, pos = fitButtons(styles, width, l.logButtons(styles), long, short)
	}
	line, targets := statusLine(styles, width, items, pos)
	if !under {
		return []string{line}, targets
	}
	return searchRule(styles, width, line, targets, l.keys.Label(l.spec.Keys.Search), fieldW)
}

// searchRule adds the line below the flat field of searchStatus, fieldW cells wide behind the key, as a second row.
func searchRule(styles Styles, width int, line string, targets []Target, keyLabel string, fieldW int) ([]string, []Target) {
	at := lipgloss.Width(Escape(keyLabel)) + 1
	for i := range targets {
		targets[i].Rect.Height = 2
	}
	return []string{line, strings.Repeat(" ", at) + styles.fieldRule(min(fieldW, max(width-at, 0)), true)}, targets
}

// statusItem is one drawn piece of a status row and the action a click on it runs.
type statusItem struct {
	text   string
	action ActionID
	// line is the text field the piece draws from column lineX on in lineWidth cells.
	line             *textLine
	lineX, lineWidth int
}

// statusFits reports whether the items and the position fit one row of width cells.
func statusFits(items []statusItem, pos string, width int) bool {
	const gap = len(buttonGap)
	w := 0
	for i, it := range items {
		w += lipgloss.Width(it.text)
		if i > 0 {
			w += gap
		}
	}
	if pos != "" {
		w += lipgloss.Width(pos)
		if len(items) > 0 {
			w += gap
		}
	}
	return w <= width
}

// searchStatus is the row while a search text is typed: the field with the match info where it fits, and
// the position in its longest form that fits. fieldW is the width of a flat field, which stands behind the key.
func searchStatus(styles Styles, width int, keyLabel string, action ActionID, query *textLine, info, long, short string, look FieldLook) (items []statusItem, pos string, fieldW int) {
	const gap = len(buttonGap)
	keyText := Escape(keyLabel) + " "
	pad := 2 * look.pad()
	for _, p := range []string{long, short, ""} {
		room := width - lipgloss.Width(keyText) - 1 - pad
		if p != "" {
			room -= lipgloss.Width(p) + gap
		}
		if room < 3 && p != "" {
			continue
		}
		if room-lipgloss.Width(info)-1 >= 3 {
			room -= lipgloss.Width(info) + 1
		} else {
			info = ""
		}
		qw := min(max(lipgloss.Width(Escape(query.String()))+1, 8), logSearchFieldMax, max(room, 1))
		field := keyText + strings.TrimRight(query.view(qw, styles, true, ""), " ")
		switch {
		case look == FieldsFlat:
			field = keyText + styles.flatInput(query.view(qw, styles, true, ""), qw+pad, true, false)[0]
		case styles.profile.Colorless() && styles.profile != ProfileMono && room > qw:
			field += " "
		}
		if info != "" {
			field += " " + styles.Render(StyleHint, Escape(info))
		}
		return []statusItem{{text: field, action: action, line: query, lineX: lipgloss.Width(keyText) + look.pad(), lineWidth: qw}}, p, qw + pad
	}
	return nil, "", 0
}

// fitButtons draws btns and the position in the least reduced form that fits width: first the labels go one
// by one, the highest rank first; then, with every label gone, the buttons go by rank. The button of rank 0
// and the one of the next lower rank outlast the long position, which takes its short form first.
func fitButtons(styles Styles, width int, btns []logButton, long, short string) ([]statusItem, string) {
	// A button draws without its label when its rank is shortFrom or higher.
	draw := func(b logButton, shortFrom int) statusItem {
		text := b.full
		if b.rank >= shortFrom {
			text = b.short
		}
		return statusItem{text: styles.button(ButtonNormal, b.key, text, false), action: b.action}
	}
	keep := func(cut int) []logButton {
		var out []logButton
		for _, b := range btns {
			if b.rank < cut {
				out = append(out, b)
			}
		}
		return out
	}
	type step struct {
		cut, shortFrom int
		pos            string
	}
	var ranks []int
	for _, b := range btns {
		ranks = append(ranks, b.rank)
	}
	slices.SortFunc(ranks, func(a, b int) int { return b - a })
	steps := []step{{ranks[0] + 1, ranks[0] + 1, long}}
	for _, r := range ranks {
		steps = append(steps, step{ranks[0] + 1, r, long})
	}
	for i, r := range ranks {
		steps = append(steps, step{r + 1, 0, long})
		if i >= len(ranks)-2 {
			steps = append(steps, step{r + 1, 0, short})
		}
	}
	steps = append(steps, step{0, 0, short}, step{0, 0, ""})
	for _, st := range steps {
		var cand []statusItem
		for _, b := range keep(st.cut) {
			cand = append(cand, draw(b, st.shortFrom))
		}
		if statusFits(cand, st.pos, width) {
			if cand == nil && st.pos == "" {
				break
			}
			return cand, st.pos
		}
	}
	// Not even the first button fits: its key and state, cut to the width.
	f := btns[0]
	both := strings.TrimSpace(f.key + " " + f.short)
	text := styles.Truncate(Escape(both), width)
	if width >= 5 {
		key, label := "", styles.Truncate(both, width-4)
		if rest, ok := strings.CutPrefix(label, f.key); ok && f.key != "" {
			key, label = f.key, strings.TrimPrefix(rest, " ")
		}
		text = styles.button(ButtonNormal, key, label, false)
	}
	return []statusItem{{text: text, action: f.action}}, ""
}

// statusLine joins the items with the button gap and puts the position at the right edge. It returns a
// click target per item.
func statusLine(styles Styles, width int, items []statusItem, pos string) (string, []Target) {
	const gap = len(buttonGap)
	var line strings.Builder
	var targets []Target
	x := 0
	for i, it := range items {
		if i > 0 {
			line.WriteString(buttonGap)
			x += gap
		}
		w := lipgloss.Width(it.text)
		if x < width {
			targets = append(targets, Target{Rect: Rect{X: x, Width: min(w, width-x), Height: 1}, Zone: ZoneRows, Action: it.action})
		}
		if at := x + it.lineX; it.line != nil && at < width {
			targets = append(targets, lineTarget(it.line, at, 0, min(it.lineWidth, width-at)))
		}
		line.WriteString(it.text)
		x += w
	}
	if pos != "" {
		pos = styles.Truncate(Escape(pos), width)
		w := lipgloss.Width(pos)
		line.WriteString(strings.Repeat(" ", max(width-x-w, 0)))
		line.WriteString(styles.Render(StyleHint, pos))
	}
	return line.String(), targets
}

func (l *LogView) selectPos(x, y int) (textPos, bool) { return l.layout.pos(x, y) }
func (l *LogView) setSelection(sel textRange)         { l.sel = sel }

// selectionText is the selected text of the lines still held, as escaped and drawn, a line break at the end of
// each line; the time, source and mark of a cut line are not text of the line.
func (l *LogView) selectionText(sel textRange) string {
	var b strings.Builder
	first := l.first()
	start := max(sel.from.line, first)
	for seq := start; seq <= sel.to.line && seq < l.nextSeq; seq++ {
		if seq > start {
			b.WriteByte('\n')
		}
		runes := []rune(l.line(int(seq - first)).text)
		from, to := sel.cells(seq, len(runes))
		b.WriteString(string(runes[from:to]))
	}
	return b.String()
}
