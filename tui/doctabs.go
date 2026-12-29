package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// DocTabID is the stable ID of one open document, such as its full address. It is never drawn.
type DocTabID string

// DocTab is one open document of a DocTabs. Its texts are data the application does not have to trust: they
// are escaped and shortened when drawn.
type DocTab struct {
	ID DocTabID
	// Title names the document, such as the file name.
	Title string
	// Path holds the names of the folders above the document from the root on. It is drawn only as far as it
	// tells tabs of the same title apart.
	Path []string
	// Origin is a short name of where the document comes from, such as a host; empty for none.
	Origin string
	// Icon is one glyph for the kind of the document that passes CheckIcon; empty or not passing draws none.
	Icon string
	// Changed marks a document with changes that are not saved.
	Changed bool
}

// DocTabsKeys are the actions of the key table a DocTabs reads.
type DocTabsKeys struct {
	// Prev and Next open the neighbour of the active tab and wrap round at the ends.
	Prev, Next ActionID
	// MoveLeft and MoveRight move a tab by one place and stop at the ends; Close asks to close it. On the line
	// they act on the active tab, in the choice on the marked one, where they also stand as buttons.
	MoveLeft, MoveRight, Close ActionID
	// Choose opens the choice of all tabs.
	Choose ActionID
	// Choice are the keys of the list in the choice; it filters as typed, so Search and Toggle are not read.
	Choice ListKeys
	// CloseOutside closes the choice on a click outside its frame. The default leaves such a click to do
	// nothing.
	CloseOutside bool
	// FieldLook draws the search field of the choice framed, the zero value, or flat, with a line below it.
	FieldLook FieldLook
}

// DocTabRequestKind says what a DocTabRequest asks for.
type DocTabRequestKind uint8

const (
	// DocTabNone asks for nothing.
	DocTabNone DocTabRequestKind = iota
	// DocTabOpen asks to make the tab the active one.
	DocTabOpen
	// DocTabClose asks to close the tab.
	DocTabClose
	// DocTabMove asks to take the tab out and put it back at index To.
	DocTabMove
)

// DocTabRequest is what a key or the mouse asks for. A DocTabs changes no tab by itself: the application
// decides, for example after a question about unsaved changes, and hands the result to Set.
type DocTabRequest struct {
	Kind DocTabRequestKind
	ID   DocTabID
	To   int
}

// The items of the targets of a tab, its close sign and the parts that open the choice.
const (
	docTabRef    = "\x00d"
	docCloseRef  = "\x00x"
	docChoiceRef = "\x00c"
)

// docTabCaps are the widths title and origin are cut to, in the order the line tries them, before it hides tabs.
var docTabCaps = []int{24, 16}

// docChoiceName is the widest name in the choice; the filter reads the whole one.
const docChoiceName = 48

// DocTabs is the line of the open documents of an application, with tabs that come, change, move and go,
// and the choice of all of them. The application draws the line through FrameSpec.DocTabs or with View where
// it likes.
type DocTabs struct {
	keys DocTabsKeys
	km   *Keymap
	text Translator

	tabs   []DocTab
	labels []docLabel
	active int // index into tabs, -1 for none
	// first is the first tab of the window the line shows while it hides tabs, kept between drawings so that
	// tabs do not move under the pointer.
	first int
	// held is the tab a drag holds.
	held   DocTabID
	isHeld bool
	list   *List
	ids    map[ItemID]DocTabID
}

// docLabel is the escaped text of a tab: hint tells it from tabs of the same title, and needOrigin says that
// only the origin does.
type docLabel struct {
	title, hint, origin string
	needOrigin          bool
}

// NewDocTabs checks keys against the key table and returns a line without tabs. Close, MoveLeft and MoveRight
// are buttons of the choice, so none of them may be one of the keys of its list.
func NewDocTabs(keys DocTabsKeys, km *Keymap, text Translator) (*DocTabs, error) {
	if km == nil || text == nil {
		return nil, errors.New("document tabs: need a key table and a translator")
	}
	var errs []error
	used := map[ActionID]string{}
	for _, n := range []struct {
		name string
		id   ActionID
	}{{"previous", keys.Prev}, {"next", keys.Next}, {"move left", keys.MoveLeft}, {"move right", keys.MoveRight},
		{"close", keys.Close}, {"choose", keys.Choose}} {
		if !km.known(n.id) {
			errs = append(errs, fmt.Errorf("document tabs: key %s %q is no action of the key table", n.name, n.id))
		}
		if other, dup := used[n.id]; dup && n.id != "" {
			errs = append(errs, fmt.Errorf("document tabs: keys %s and %s are both %q", other, n.name, n.id))
		}
		used[n.id] = n.name
	}
	if err := keys.FieldLook.check(); err != nil {
		errs = append(errs, fmt.Errorf("document tabs: %w", err))
	}
	c := keys.Choice
	for _, id := range []ActionID{c.Up, c.Down, c.PageUp, c.PageDown, c.First, c.Last, c.Left, c.Right, c.Enter, c.Back} {
		if id != "" && (id == keys.Close || id == keys.MoveLeft || id == keys.MoveRight) {
			errs = append(errs, fmt.Errorf("document tabs: key %s %q is also a key of the choice", used[id], id))
		}
	}
	keys.Choice.Search, keys.Choice.Toggle = "", ""
	d := &DocTabs{keys: keys, km: km, text: text, active: -1}
	if _, err := d.newList(); err != nil {
		errs = append(errs, fmt.Errorf("document tabs: %w", err))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *DocTabs) newList() (*List, error) {
	k := d.keys
	return NewList(ListSpec{
		Columns: []Column{{Title: TextDocTabsName}, {Title: TextDocTabsState, Optional: true}, {Title: TextDocTabsPlace, Flex: true, Dimmed: true}},
		Keys:    k.Choice, Search: SearchAsTyped, Wrap: true, Empty: TextDocTabsEmpty, Title: TextDocTabsTitle,
		Buttons: []FormButton{{Action: k.Close, Label: TextDocTabsClose}, {Action: k.MoveLeft, Label: TextDocTabsMoveLeft},
			{Action: k.MoveRight, Label: TextDocTabsMoveRight}},
		CloseOutside: k.CloseOutside,
		FieldLook:    k.FieldLook,
	}, d.km, d.text)
}

// Set replaces the tabs, in the order of the line, and names the active one; an ID that is none of them, such
// as the empty one, leaves no tab active. An open choice follows and keeps its filter and mark. Set rejects a
// tab without ID and an ID listed twice, and then changes nothing.
func (d *DocTabs) Set(tabs []DocTab, active DocTabID) error {
	seen := make(map[DocTabID]bool, len(tabs))
	for i, t := range tabs {
		switch {
		case t.ID == "":
			return fmt.Errorf("document tabs: tab %d has no ID", i+1)
		case seen[t.ID]:
			return fmt.Errorf("document tabs: tab %q is listed twice", t.ID)
		}
		seen[t.ID] = true
	}
	d.tabs = slices.Clone(tabs)
	for i := range d.tabs {
		d.tabs[i].Path = slices.Clone(d.tabs[i].Path)
	}
	d.active = d.index(active)
	d.labels = docLabels(d.tabs)
	return d.fill()
}

// Active is the active tab, empty for none.
func (d *DocTabs) Active() DocTabID {
	if d.active < 0 {
		return ""
	}
	return d.tabs[d.active].ID
}

// After is the tab to open once id is closed: the active one where id is another, else the right neighbour,
// else the left one, and empty for the last tab.
func (d *DocTabs) After(id DocTabID) DocTabID {
	i := d.index(id)
	switch {
	case i < 0 || i != d.active:
		return d.Active()
	case i+1 < len(d.tabs):
		return d.tabs[i+1].ID
	case i > 0:
		return d.tabs[i-1].ID
	}
	return ""
}

func (d *DocTabs) index(id DocTabID) int {
	return slices.IndexFunc(d.tabs, func(t DocTab) bool { return t.ID == id })
}

// docLabels are the texts of tabs. Among tabs of one title a tab with a different path is told apart by the
// first folder of the shortest end of its path no other has, as "folder/…" where more follow.
func docLabels(tabs []DocTab) []docLabel {
	out := make([]docLabel, len(tabs))
	same := map[string][]int{}
	for i, t := range tabs {
		out[i] = docLabel{title: Escape(t.Title), origin: Escape(t.Origin)}
		same[out[i].title] = append(same[out[i].title], i)
	}
	for _, group := range same {
		if len(group) < 2 {
			continue
		}
		// ends counts the distinct paths per end, joined by a character no name of a path holds.
		ends, paths := map[string]int{}, map[string]string{}
		for _, i := range group {
			p := tabs[i].Path
			whole := strings.Join(p, "\x00")
			if origin, seen := paths[whole]; seen {
				if origin != tabs[i].Origin {
					for _, j := range group {
						if slices.Equal(tabs[j].Path, p) {
							out[j].needOrigin = true
						}
					}
				}
				continue
			}
			paths[whole] = tabs[i].Origin
			for n := range p {
				ends[strings.Join(p[n:], "\x00")]++
			}
		}
		if len(paths) < 2 {
			continue
		}
		tails := map[int][]string{}
		shown := map[string]string{}
		clash := map[string]bool{}
		for _, i := range group {
			p := tabs[i].Path
			tail := p
			for n := len(p) - 1; n >= 0; n-- {
				if ends[strings.Join(p[n:], "\x00")] == 1 {
					tail = p[n:]
					break
				}
			}
			tails[i] = tail
			short, whole := shortTail(tail), strings.Join(p, "\x00")
			if other, ok := shown[short]; ok && other != whole {
				clash[short] = true
			}
			shown[short] = whole
		}
		for _, i := range group {
			hint := shortTail(tails[i])
			if clash[hint] {
				hint = strings.Join(tails[i], "/")
			}
			out[i].hint = Escape(hint)
		}
	}
	return out
}

func shortTail(tail []string) string {
	switch len(tail) {
	case 0:
		return "/"
	case 1:
		return tail[0]
	}
	return tail[0] + "/…"
}

// Update reads a key with the input focus of the screen, so the keys of the line act while a document takes
// text as far as they type none. While the choice is open it takes every key. handled is false for a key the
// line leaves to the application.
func (d *DocTabs) Update(msg tea.KeyPressMsg, input InputFocus) (DocTabRequest, bool) {
	k := d.keys
	if d.list != nil {
		for _, id := range []ActionID{k.Close, k.MoveLeft, k.MoveRight} {
			if d.km.Is(msg, id, InputText) {
				return d.Act(id)
			}
		}
		if d.km.Is(msg, k.Choice.Back, InputText) {
			return d.Act(k.Choice.Back)
		}
		open, _ := d.list.Update(msg)
		return d.pick(open), true
	}
	for _, id := range []ActionID{k.Prev, k.Next, k.MoveLeft, k.MoveRight, k.Close, k.Choose} {
		if d.km.Is(msg, id, input) {
			return d.Act(id)
		}
	}
	return DocTabRequest{}, false
}

// Act runs one of the keys as its press does, for a click or a command that stands for the key.
func (d *DocTabs) Act(id ActionID) (DocTabRequest, bool) {
	k := d.keys
	none := DocTabRequest{}
	if id == "" {
		return none, false
	}
	at := d.active
	if d.list != nil {
		at = -1
		if item, ok := d.list.Selected(); ok {
			at = d.index(d.ids[item])
		}
	}
	if d.list != nil && (id == k.Close || id == k.MoveLeft || id == k.MoveRight) && d.list.revealMark() {
		return none, true
	}
	switch id {
	case k.Close:
		if at >= 0 {
			return DocTabRequest{Kind: DocTabClose, ID: d.tabs[at].ID}, true
		}
		return none, true
	case k.MoveLeft:
		return d.move(at, at-1), true
	case k.MoveRight:
		return d.move(at, at+1), true
	}
	if d.list != nil {
		open, handled := d.list.Act(id)
		if !handled && id == k.Choice.Back {
			d.CloseChoice()
			handled = true
		}
		return d.pick(open), handled
	}
	switch id {
	case k.Prev:
		return d.step(-1), true
	case k.Next:
		return d.step(1), true
	case k.Choose:
		d.OpenChoice()
		return none, true
	}
	return none, false
}

func (d *DocTabs) move(from, to int) DocTabRequest {
	if from < 0 || to < 0 || to >= len(d.tabs) {
		return DocTabRequest{}
	}
	return DocTabRequest{Kind: DocTabMove, ID: d.tabs[from].ID, To: to}
}

func (d *DocTabs) step(by int) DocTabRequest {
	switch {
	case len(d.tabs) == 0:
		return DocTabRequest{}
	case d.active < 0:
		return d.open(0)
	}
	return d.open(wrap(d.active+by, len(d.tabs)))
}

func (d *DocTabs) open(i int) DocTabRequest {
	if i == d.active {
		return DocTabRequest{}
	}
	return DocTabRequest{Kind: DocTabOpen, ID: d.tabs[i].ID}
}

// Click handles a click on a target the line or the choice drew, as the MouseMap of its targets reports it. A
// click on a tab opens it at once, one on its close sign or with the middle button on the tab asks to close
// it, and one on a counter of hidden tabs, or on the sign at the end while none is hidden, opens the choice. In
// the choice a click on a row marks it for the buttons and a double click opens it. A tab that is gone does nothing.
func (d *DocTabs) Click(r MouseResult) (DocTabRequest, bool) {
	if !r.Handled {
		return DocTabRequest{}, false
	}
	if d.list != nil {
		// The buttons and the key line name an action of the choice; a row names its tab.
		if r.Action != "" && (r.Item == "" || strings.HasPrefix(r.Item, listButtonRef)) {
			return d.Act(r.Action)
		}
		open, handled := d.list.Click(r)
		if !handled && r.Zone == ZoneOutside && d.keys.CloseOutside {
			d.CloseChoice()
			handled = true
		}
		return d.pick(open), handled
	}
	if r.Item == docChoiceRef {
		d.OpenChoice()
		return DocTabRequest{}, true
	}
	if id, ok := strings.CutPrefix(r.Item, docCloseRef); ok {
		if d.index(DocTabID(id)) < 0 {
			return DocTabRequest{}, true
		}
		return DocTabRequest{Kind: DocTabClose, ID: DocTabID(id)}, true
	}
	if id, ok := strings.CutPrefix(r.Item, docTabRef); ok {
		if i := d.index(DocTabID(id)); i >= 0 {
			return d.open(i), true
		}
		return DocTabRequest{}, true
	}
	return DocTabRequest{}, false
}

// Wheel opens the tab the notches of the wheel lead to from the active one and stops at the ends; in the open
// choice it moves the mark.
func (d *DocTabs) Wheel(steps int) DocTabRequest {
	switch {
	case d.list != nil:
		d.list.Wheel(steps)
	case len(d.tabs) > 0:
		return d.open(WheelStep(max(d.active, 0), len(d.tabs), steps))
	}
	return DocTabRequest{}
}

// Drag reads every mouse event with the map of the frame on screen, beside Handle and Click: a press of the
// left button on a tab holds it, and motion with the button held over another tab asks to move it there. The
// application hands the moved tabs to Set and draws again before the next event.
func (d *DocTabs) Drag(m *MouseMap, msg tea.MouseMsg) DocTabRequest {
	event := msg.Mouse()
	switch msg.(type) {
	case tea.MouseClickMsg:
		d.isHeld = false
		if !m.presses(event) {
			return DocTabRequest{}
		}
		if t, ok := m.top(event.X, event.Y); ok {
			id, tab := strings.CutPrefix(t.Item, docTabRef)
			d.held, d.isHeld = DocTabID(id), tab
		}
	case tea.MouseReleaseMsg:
		d.isHeld = false
	case tea.MouseMotionMsg:
		from := d.index(d.held)
		if !d.isHeld || from < 0 || m == nil {
			return DocTabRequest{}
		}
		width, over := 0, Target{}
		for _, t := range m.targets {
			id, tab := strings.CutPrefix(t.Item, docTabRef)
			if !tab {
				continue
			}
			if DocTabID(id) == d.held {
				width = t.Rect.Width
			} else if event.X >= t.Rect.X && event.X < t.Rect.X+t.Rect.Width {
				over = t
			}
		}
		if over.Item == "" {
			return DocTabRequest{}
		}
		to := d.index(DocTabID(strings.TrimPrefix(over.Item, docTabRef)))
		// The tab moves only where the pointer stands on it afterwards, so two tabs of different width do not
		// change places back and forth under a still pointer.
		if to > from && event.X >= over.Rect.X+over.Rect.Width-width || to >= 0 && to < from && event.X < over.Rect.X+width {
			return d.move(from, to)
		}
	}
	return DocTabRequest{}
}

// OpenChoice opens the choice of all tabs with the active one marked.
func (d *DocTabs) OpenChoice() {
	l, err := d.newList()
	if err != nil {
		return // NewDocTabs built the same list
	}
	d.list = l
	if d.fill() != nil {
		d.list = nil
		return
	}
	if d.active >= 0 {
		l.Select(docItem(d.tabs[d.active].ID))
	}
}

// ChoiceOpen reports whether the choice is open; the application then gives it every key and click, as with a
// Dialog.
func (d *DocTabs) ChoiceOpen() bool { return d.list != nil }

// CloseChoice closes the choice without opening a tab.
func (d *DocTabs) CloseChoice() { d.list, d.ids = nil, nil }

// Paste puts pasted text into the filter of the open choice.
func (d *DocTabs) Paste(text string) bool { return d.list != nil && d.list.Paste(text) }

// docItem is the list entry of a tab: an ID may hold control characters, an entry not.
func docItem(id DocTabID) ItemID { return ItemID(fmt.Sprintf("%q", string(id))) }

// fill puts the tabs into the open choice.
func (d *DocTabs) fill() error {
	if d.list == nil {
		return nil
	}
	marked, _ := d.list.Selected()
	at := slices.Index(d.list.Shown(), marked)
	items := make([]ListItem, len(d.tabs))
	d.ids = make(map[ItemID]DocTabID, len(d.tabs))
	for i, t := range d.tabs {
		id := docItem(t.ID)
		d.ids[id] = t.ID
		state := ""
		if t.Changed {
			state = d.text.Lookup(TextDocTabsChanged)
		}
		place := strings.Join(t.Path, "/")
		if t.Origin != "" {
			place = strings.TrimSuffix(t.Origin+": "+place, ": ")
		}
		items[i] = ListItem{ID: id, Cells: []string{middleCut(t.Title, docChoiceName, "…"), state, place}, SearchText: t.Title}
	}
	if err := d.list.SetItems(items); err != nil {
		return err
	}
	// The mark stays in place where its tab was closed.
	if _, ok := d.ids[marked]; ok || at < 0 {
		return nil
	}
	if shown := d.list.Shown(); len(shown) > 0 {
		d.list.Select(shown[min(at, len(shown)-1)])
	}
	return nil
}

func (d *DocTabs) pick(item ItemID) DocTabRequest {
	if item == "" {
		return DocTabRequest{}
	}
	i := d.index(d.ids[item])
	d.CloseChoice()
	if i < 0 {
		return DocTabRequest{}
	}
	return d.open(i)
}

// Overlay draws the open choice over screen as List.Overlay does; ok is false where none is open or the room is
// too small, and the application then draws ChoiceView in the workspace.
func (d *DocTabs) Overlay(styles Styles, screen string, width, height int, room Rect) (view string, targets []Target, ok bool) {
	if d.list == nil {
		return "", nil, false
	}
	return d.list.Overlay(styles, screen, width, height, room)
}

// ChoiceView draws the open choice as a list in width by height cells.
func (d *DocTabs) ChoiceView(styles Styles, width, height int) (string, []Target) {
	if d.list == nil {
		return "", nil
	}
	return d.list.View(styles, width, height)
}

// Hints are the keys for FrameSpec.Footer: those of the open choice, else those of the line.
func (d *DocTabs) Hints() []Hint {
	if d.list != nil {
		return d.list.Hints()
	}
	if len(d.tabs) == 0 {
		return nil
	}
	k := d.keys
	return []Hint{{Action: k.Choose, Label: TextDocTabsAll}, {Action: k.Close, Label: TextDocTabsClose},
		{Action: k.Prev, Label: TextDocTabsPrev}, {Action: k.Next, Label: TextDocTabsNext},
		{Action: k.MoveLeft, Label: TextDocTabsMoveLeft}, {Action: k.MoveRight, Label: TextDocTabsMoveRight}}
}

// docStage is one step of the shortening of the line.
type docStage struct {
	origin, icon bool
	cap          int
}

// View draws the line with styles in exactly width cells and returns its click targets; focused puts the focus
// mark before it. Where the tabs do not fit, the origins go unless only they tell tabs apart, then the icons,
// then titles are cut in their middle, and then a window around the active tab stands with a counter for the
// hidden tabs on each side. The active tab is shown at every width.
func (d *DocTabs) View(styles Styles, width int, focused bool) (string, []Target) {
	width = max(width, 0)
	f := &frameRun{styles: styles, text: d.text, keys: d.km}
	area := Target{Rect: Rect{Width: width, Height: 1}, Zone: ZoneDocTabs}
	segs := []rowSeg{{out: f.focusMark(focused), w: 2}}
	plain := func(text string, tgt *Target) rowSeg {
		return rowSeg{out: styles.Render(StyleHint, text), w: lipgloss.Width(text), tgt: tgt}
	}
	finish := func() (string, []Target) {
		line, drawn := joinSegs(segs, width)
		targets := append([]Target{area}, drawn...)
		// The close sign lies on top of its tab; where the line cuts it off there is none.
		for _, t := range drawn {
			if r := t.Rect; t.Middle != "" && r.X+r.Width <= width-1 {
				targets = append(targets, Target{Rect: Rect{X: r.X + r.Width - docCloseCells, Width: docCloseCells, Height: 1},
					Zone: ZoneDocTabs, Item: t.Middle, Middle: t.Middle, tipText: TextTooltipCloseTab})
			}
		}
		return Pad(Clip(line, width), width), targets
	}
	if len(d.tabs) == 0 {
		segs = append(segs, plain(d.text.Lookup(TextDocTabsEmpty), nil))
		return finish()
	}
	choice := &Target{Zone: ZoneDocTabs, Item: docChoiceRef}
	more := plain(" "+styles.Glyph(GlyphExpanded)+" ", choice)
	room := width - 2

	last := docTabCaps[len(docTabCaps)-1]
	stages := []docStage{{true, true, 1 << 20}, {false, true, 1 << 20}, {false, false, 1 << 20}}
	for _, c := range docTabCaps {
		stages = append(stages, docStage{cap: c})
	}
	blank := rowSeg{out: " ", w: 1}
	for _, st := range stages {
		total := more.w
		for i := 0; i < len(d.tabs) && total <= room; i++ {
			total += d.cellWidth(f, i, st) + blank.w
		}
		if total <= room {
			d.first = 0
			for i := range d.tabs {
				segs = append(segs, d.cell(f, i, st), blank)
			}
			segs = append(segs, more)
			return finish()
		}
	}

	st := docStage{cap: last}
	widths := make([]int, len(d.tabs))
	for i := range d.tabs {
		widths[i] = d.cellWidth(f, i, st) + 1
	}
	n := len(d.tabs)
	// used is the room of the tabs lo to hi with their counters, or with the sign of the choice where none stands.
	used := func(lo, hi int) int {
		w := 0
		for _, c := range widths[lo : hi+1] {
			w += c
		}
		if lo > 0 {
			w += lipgloss.Width(f.moreLeft(lo)) + 1
		}
		if hi < n-1 {
			w += lipgloss.Width(f.moreRight(n - 1 - hi))
		}
		if lo == 0 && hi == n-1 {
			w += more.w
		}
		return w
	}
	at := max(d.active, 0)
	lo := min(max(d.first, 0), at)
	for lo < at && used(lo, at) > room {
		lo++
	}
	hi := at
	for hi < n-1 && used(lo, hi+1) <= room {
		hi++
	}
	for lo > 0 && used(lo-1, hi) <= room {
		lo--
	}
	d.first = lo
	// Where not even the active tab fits beside the counters, it is cut further.
	for st.cap > 1 && used(lo, hi) > room {
		st.cap--
		widths[at] = d.cellWidth(f, at, st) + 1
	}
	if lo > 0 {
		segs = append(segs, plain(f.moreLeft(lo), choice), blank)
	}
	for i := lo; i <= hi; i++ {
		segs = append(segs, d.cell(f, i, st), blank)
	}
	switch {
	case hi < n-1:
		segs = append(segs, plain(f.moreRight(n-1-hi), choice))
	case lo == 0:
		segs = append(segs, more)
	}
	return finish()
}

// docCloseCells are the cells at the end of a tab that close it: the sign and the padding after it.
const docCloseCells = 2

// docPart is a piece of the text of a tab.
type docPart struct {
	text  string
	style TextStyle
}

// parts are the pieces of tab i between its padding and its close sign.
func (d *DocTabs) parts(f *frameRun, i int, st docStage) []docPart {
	l, s := d.labels[i], f.styles
	mark := s.Glyph(GlyphEllipsis)
	var out []docPart
	if st.icon {
		if icon := f.icon(d.tabs[i].Icon); icon != "" {
			out = append(out, docPart{icon + " ", StyleHint})
		}
	}
	out = append(out, docPart{middleCut(l.title, st.cap, mark), StyleText})
	if l.hint != "" {
		hint := l.hint
		if s.charset != CharsetUnicode {
			hint = strings.ReplaceAll(hint, "…", mark)
		}
		out = append(out, docPart{" " + middleCut(hint, st.cap, mark), StyleHint})
	}
	if l.origin != "" && (st.origin || l.needOrigin) {
		out = append(out, docPart{s.Glyph(GlyphKeySeparator) + middleCut(l.origin, st.cap, mark), StyleHint})
	}
	if d.tabs[i].Changed {
		out = append(out, docPart{" " + s.Glyph(GlyphStatus), StyleWarn})
	}
	return out
}

// place is where the document of t lies, in full: "origin: a/b/title".
func (t DocTab) place() string {
	at := strings.Join(append(slices.Clone(t.Path), t.Title), "/")
	if t.Origin != "" {
		at = t.Origin + ": " + at
	}
	return at
}

// cellWidth is the width of tab i as cell draws it.
func (d *DocTabs) cellWidth(f *frameRun, i int, st docStage) int {
	w := 2 + docCloseCells // the padding before the text and the blank before the close sign
	for _, p := range d.parts(f, i, st) {
		w += lipgloss.Width(p.text)
	}
	return w
}

// cell draws tab i: the active one on the accent fill, in brackets without colour.
func (d *DocTabs) cell(f *frameRun, i int, st docStage) rowSeg {
	s := f.styles
	style := s.Style
	open, closer := " ", " "
	if i == d.active {
		plain := s.profile.Colorless()
		fill := f.activeTab(plain)
		style = func(t TextStyle) lipgloss.Style {
			return fill.Bold(t == StyleText || plain && s.profile != ProfileNone)
		}
		if s.profile == ProfileNone || s.profile > ProfileTrueColor {
			style = s.Style
		}
		if plain {
			open, closer = "[", "]"
		}
	}
	var b strings.Builder
	b.WriteString(style(StyleHint).Render(open))
	for _, p := range d.parts(f, i, st) {
		b.WriteString(style(p.style).Render(p.text))
	}
	b.WriteString(style(StyleHint).Render(" " + s.Glyph(GlyphClose) + closer))
	id := string(d.tabs[i].ID)
	return rowSeg{out: b.String(), w: d.cellWidth(f, i, st),
		tgt: &Target{Zone: ZoneDocTabs, Item: docTabRef + id, Middle: docCloseRef + id, Tip: d.tabs[i].place()}}
}

// middleCut shortens text to width cells by a cut in its middle, so names that differ only at their end, such as
// numbered files, stay apart.
func middleCut(text string, width int, mark string) string {
	if lipgloss.Width(text) <= width {
		return text
	}
	if width <= 1 {
		return Clip(mark, max(width, 0))
	}
	head := width / 2
	tail := width - 1 - head
	return Clip(text, head) + mark + ansi.TruncateLeft(text, lipgloss.Width(text)-tail, "")
}
