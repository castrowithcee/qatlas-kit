package tui

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Section is one part of a page under a title line that folds it. ID is stable and names what the person
// folded. Title and Note are plain text; the Lines are styled lines the application draws, which escape the
// data in them as FrameSpec.Workspace does.
type Section struct {
	ID    string
	Title string
	// Note is a short text behind the title, such as a count; empty is none.
	Note  string
	Lines []string
	// Closed folds the section until the person opens it; the zero value shows it open.
	Closed bool
	// Fixed keeps the section open: no arrow, no click target and untouched by folding all.
	Fixed bool
	// lead stands before the title of a Notice, whose title wraps behind it instead of being shortened.
	lead string
}

// Target items of the section parts; section IDs hold no control character, so they never collide.
const (
	sectionRef         = "\x00s"
	sectionCollapseRef = "\x00s-"
	sectionExpandRef   = "\x00s+"
)

// sectionIndent is the column of the lines below a title, and sectionNarrow the width below which they are
// not indented.
const (
	sectionIndent = 4
	sectionNarrow = 12
)

// sectionFolds is what the person folded, by section ID, true for closed. It is never pruned, so a section
// that comes back keeps what the person chose.
type sectionFolds map[string]bool

func (f sectionFolds) open(s Section) bool {
	if s.Fixed {
		return true
	}
	if closed, ok := f[s.ID]; ok {
		return !closed
	}
	return !s.Closed
}

func checkSectionList(sections []Section) error {
	var errs []error
	seen := map[string]bool{}
	for i, s := range sections {
		switch {
		case s.ID == "":
			errs = append(errs, fmt.Errorf("section %d has no ID", i+1))
		case strings.ContainsFunc(s.ID, unicode.IsControl):
			errs = append(errs, fmt.Errorf("section %q holds a control character in its ID", Escape(s.ID)))
		case seen[s.ID]:
			errs = append(errs, fmt.Errorf("section %q is listed twice", s.ID))
		}
		seen[s.ID] = true
	}
	return errors.Join(errs...)
}

func sectionInner(width int) (indent, inner int) {
	indent = sectionIndent
	if width < sectionNarrow {
		indent = 0
	}
	return indent, max(width-indent, 1)
}

// sectionPara is one line of a section and the pieces it wraps to.
type sectionPara struct {
	line   string
	pieces []string
}

// sectionParas are the lines of s, split at line breaks and wrapped to inner cells.
func sectionParas(s Section, inner int) []sectionPara {
	var out []sectionPara
	for _, line := range s.Lines {
		for _, l := range strings.Split(line, "\n") {
			out = append(out, sectionPara{l, Wrap(l, inner)})
		}
	}
	return out
}

// sectionRows are the title line of s and, where open, its lines, in width cells. Their text joins doc.
func sectionRows(s Section, open bool, width int, styles Styles, focused bool, doc *selDoc) []textRow {
	mark := "  "
	if !s.Fixed {
		g := GlyphCollapsed
		if open {
			g = GlyphExpanded
		}
		mark = styles.Render(StyleActive, styles.Glyph(g)) + " "
	}
	titles := []string{Escape(s.Title)}
	if s.lead != "" {
		titles = Wrap(titles[0], width-4-lipgloss.Width(s.lead))
	}
	var rows []textRow
	for i, t := range titles {
		title := mark + s.lead + styles.Render(StyleTitle, t)
		if i > 0 {
			title = strings.Repeat(" ", 2+lipgloss.Width(s.lead)) + styles.Render(StyleTitle, t)
		}
		if s.Note != "" {
			title += "  " + styles.Render(StyleHint, Escape(s.Note))
		}
		head := textRow{text: styles.Row(title, width, focused && !s.Fixed)}
		if !s.Fixed {
			head.targets = []Target{{Rect: Rect{Width: width, Height: 1}, Zone: ZoneRows, Item: sectionRef + s.ID}}
		}
		rows = append(rows, head)
	}
	if !open {
		return rows
	}
	indent, inner := sectionInner(width)
	pad := strings.Repeat(" ", indent)
	for _, para := range sectionParas(s, inner) {
		pieces := para.pieces
		for j := range pieces {
			pieces[j] = Clip(pieces[j], inner)
		}
		sels := doc.para(ansi.Strip(para.line), pieces, indent, false)
		for j, p := range pieces {
			rows = append(rows, textRow{text: doc.mark(pad+p, sels[j], styles), sel: &sels[j]})
		}
	}
	return rows
}

// Collapsible is a single Section set into a page of the application, such as a block of notes. It draws its
// rows, takes its clicks and remembers for the life of the instance what the person folded.
type Collapsible struct {
	section Section
	folds   sectionFolds
	doc     selDoc
}

// NewCollapsible checks section and returns it. It rejects a section without ID or with a control character
// in it.
func NewCollapsible(section Section) (*Collapsible, error) {
	c := &Collapsible{folds: sectionFolds{}}
	if err := c.SetSection(section); err != nil {
		return nil, err
	}
	return c, nil
}

// SetSection replaces the section, such as new content; what the person folded stays with its ID. It keeps
// the old one and reports why for a section NewCollapsible would reject.
func (c *Collapsible) SetSection(section Section) error {
	if err := checkSectionList([]Section{section}); err != nil {
		return err
	}
	c.section = section
	return nil
}

// Open reports whether the lines show.
func (c *Collapsible) Open() bool { return c.folds.open(c.section) }

// Toggle folds or unfolds the section, as its key does; a Fixed one stays open.
func (c *Collapsible) Toggle() {
	if !c.section.Fixed {
		c.folds[c.section.ID] = c.Open()
	}
}

// Click toggles for a click on the title line and reports whether the click was one.
func (c *Collapsible) Click(r MouseResult) bool {
	if !r.Handled || c.section.Fixed || r.Item != sectionRef+c.section.ID {
		return false
	}
	c.Toggle()
	return true
}

// Rows draws the section in width cells: the title line and, where open, the lines, with the targets of the
// title and of the text for the selection with the mouse, counted from the first line. focused marks the
// title line as the one the keys act on. The application places them with OffsetTargets.
func (c *Collapsible) Rows(styles Styles, width int, focused bool) (lines []string, targets []Target) {
	width = max(width, 0)
	c.doc.reset("")
	return placeText(nil, nil, sectionRows(c.section, c.Open(), width, styles, focused, &c.doc), &c.doc, width)
}

// SectionsKeys are the actions of the key table a Sections reads.
type SectionsKeys struct {
	// Up and Down move between the title lines and scroll, Enter folds the marked section.
	Up, Down, Enter ActionID
	// PageUp, PageDown, First and Last, where the table has them, scroll a page and jump to the ends.
	PageUp, PageDown, First, Last ActionID
	// CollapseAll and ExpandAll, where the application gives them, fold or unfold every foldable section.
	// The kit reserves no key for them.
	CollapseAll, ExpandAll ActionID
}

// SectionsSpec describes a Sections.
type SectionsSpec struct {
	Keys SectionsKeys
}

// Sections is a page of sections that fold, one below the other, scrolling where they do not fit. It keeps
// what the person folded for the life of the instance.
type Sections struct {
	spec     SectionsSpec
	keys     *Keymap
	text     Translator
	sections []Section
	folds    sectionFolds
	// cursor is the ID of the title line the keys act on.
	cursor  string
	focused bool
	// scroll holds the first shown line; floor lets it stay past the end after folding, so a title line keeps
	// its place. width and height are those of the last drawing.
	scroll        textScroll
	floor         int
	width, height int
	doc           selDoc
}

// NewSections checks spec and returns an empty page. It rejects a missing key of Up, Down or Enter, a key
// that names no action of keys, and a key that two of them share.
func NewSections(spec SectionsSpec, keys *Keymap, text Translator) (*Sections, error) {
	if keys == nil || text == nil {
		return nil, errors.New("the sections need a key table and a translator")
	}
	k := spec.Keys
	if err := errors.Join(checkKeys("sections", keys, []namedKey{
		{"up", k.Up, true}, {"down", k.Down, true}, {"enter", k.Enter, true},
		{"page up", k.PageUp, false}, {"page down", k.PageDown, false}, {"first", k.First, false},
		{"last", k.Last, false}, {"collapse all", k.CollapseAll, false}, {"expand all", k.ExpandAll, false},
	})...); err != nil {
		return nil, err
	}
	return &Sections{spec: spec, keys: keys, text: text, folds: sectionFolds{}}, nil
}

// SetSections replaces the sections. What the person folded and the marked title line stay with their IDs,
// the title line in its place on the screen. It keeps the old sections and reports why for a section without
// ID, with a control character in it or an ID listed twice.
func (s *Sections) SetSections(sections []Section) error {
	if err := checkSectionList(sections); err != nil {
		return err
	}
	row, seen := s.row(s.index(s.cursor))
	s.sections = append([]Section(nil), sections...)
	s.floor = 0
	if s.index(s.cursor) < 0 || s.sections[s.index(s.cursor)].Fixed {
		s.cursor = ""
		for _, sec := range s.sections {
			if !sec.Fixed {
				s.cursor = sec.ID
				break
			}
		}
	} else if seen {
		pos, _ := s.layout()
		s.scroll.offset = pos[s.index(s.cursor)] - row
	}
	s.clamp()
	return nil
}

// Focus says whether the page has the focus, so it marks the title line the keys act on.
func (s *Sections) Focus(on bool) { s.focused = on }

// IsOpen reports whether the section id shows its lines.
func (s *Sections) IsOpen(id string) bool {
	i := s.index(id)
	return i >= 0 && s.folds.open(s.sections[i])
}

// Current is the ID of the marked title line, empty where no section folds.
func (s *Sections) Current() string { return s.cursor }

func (s *Sections) index(id string) int {
	for i, sec := range s.sections {
		if sec.ID == id {
			return i
		}
	}
	return -1
}

func (s *Sections) foldable() int {
	n := 0
	for _, sec := range s.sections {
		if !sec.Fixed {
			n++
		}
	}
	return n
}

// layout is the first line of every title and the number of lines in the width of the last drawing.
func (s *Sections) layout() (pos []int, total int) {
	_, inner := sectionInner(s.width)
	for _, sec := range s.sections {
		pos = append(pos, total)
		total++
		if s.folds.open(sec) {
			total += countPieces(sec, inner)
		}
	}
	return pos, total
}

func countPieces(sec Section, inner int) int {
	n := 0
	for _, para := range sectionParas(sec, inner) {
		n += len(para.pieces)
	}
	return n
}

// head is the buttons for all sections as lines of the width, none where fewer than two fold or the room is
// too low, with the click targets.
func (s *Sections) head(styles Styles) (lines []string, targets []Target) {
	if s.foldable() < 2 {
		return nil, nil
	}
	x, line := 0, ""
	for _, b := range []struct {
		ref   string
		label TextID
	}{{sectionCollapseRef, TextSectionsCollapseAll}, {sectionExpandRef, TextSectionsExpandAll}} {
		label := s.text.Lookup(b.label)
		button := styles.Button(ButtonNormal, label, false)
		w := lipgloss.Width(button)
		if line != "" && x+1+w > s.width {
			lines, line, x = append(lines, line), "", 0
		}
		if line != "" {
			line, x = line+" ", x+1
		}
		if r, ok := clipRect(Rect{X: x, Width: w, Height: 1}, s.width); ok {
			r.Y = len(lines)
			targets = append(targets, Target{Rect: r, Zone: ZoneRows, Item: b.ref})
		}
		line, x = line+button, x+w
	}
	lines = append(lines, line)
	if s.height-len(lines) < 2 {
		return nil, nil
	}
	return lines, targets
}

// room is the rows of the scrolled area and whether a line below it gives the position. The line is kept
// where the sections would not fit all open, so folding never moves the area.
func (s *Sections) room() (rows int, position bool) {
	head, _ := s.head(Styles{})
	rows = s.height - len(head)
	_, inner := sectionInner(s.width)
	all := 0
	for _, sec := range s.sections {
		all += 1 + countPieces(sec, inner)
	}
	if all > rows && rows > 1 {
		return rows - 1, true
	}
	return max(rows, 1), false
}

// clamp keeps the first shown line within the sections.
func (s *Sections) clamp() {
	room, _ := s.room()
	_, total := s.layout()
	s.floor = min(s.floor, max(total-1, 0))
	s.scroll.last = max(total-room, s.floor, 0)
	s.scroll.page = room
	s.scroll.offset = max(min(s.scroll.offset, s.scroll.last), 0)
}

func (s *Sections) scrollBy(n int) {
	s.clamp()
	s.scroll.by(n)
	s.floor = min(s.floor, s.scroll.offset)
}

// row is the screen row of the title line i within the scrolled area, false where it does not show.
func (s *Sections) row(i int) (int, bool) {
	if i < 0 || s.width == 0 {
		return 0, false
	}
	pos, _ := s.layout()
	room, _ := s.room()
	row := pos[i] - s.scroll.offset
	return row, row >= 0 && row < room
}

// fold folds or unfolds the section i and keeps its title line in place; a title line out of view comes to
// the top.
func (s *Sections) fold(i int) {
	if i < 0 || s.sections[i].Fixed {
		return
	}
	_, shown := s.row(i)
	s.cursor = s.sections[i].ID
	s.folds[s.cursor] = s.folds.open(s.sections[i])
	if !shown && s.width > 0 {
		pos, _ := s.layout()
		s.scroll.offset = pos[i]
	}
	// The lines above the title did not change, so the offset keeps it in place, past the end if need be.
	s.floor = s.scroll.offset
	s.clamp()
}

// foldAll folds or unfolds every foldable section and keeps the marked title line in place where it can.
func (s *Sections) foldAll(closed bool) {
	i := s.index(s.cursor)
	row, shown := s.row(i)
	for _, sec := range s.sections {
		if !sec.Fixed {
			s.folds[sec.ID] = closed
		}
	}
	s.floor = 0
	if i >= 0 && shown {
		pos, _ := s.layout()
		s.scroll.offset = pos[i] - row
	}
	s.clamp()
}

// CollapseAll folds every section that is not Fixed.
func (s *Sections) CollapseAll() { s.foldAll(true) }

// ExpandAll unfolds every section.
func (s *Sections) ExpandAll() { s.foldAll(false) }

// move goes to the next title line in direction dir where it is in view, else scrolls one line that way. It
// reports whether anything changed.
func (s *Sections) move(dir int) bool {
	s.clamp()
	next := func() bool {
		pos, _ := s.layout()
		room, _ := s.room()
		from := s.index(s.cursor)
		if from < 0 {
			return false
		}
		for i := from + dir; i >= 0 && i < len(pos); i += dir {
			if s.sections[i].Fixed || dir > 0 && pos[i] < s.scroll.offset || dir < 0 && pos[i] >= s.scroll.offset+room {
				continue
			}
			if pos[i] < s.scroll.offset || pos[i] >= s.scroll.offset+room {
				return false
			}
			s.cursor = s.sections[i].ID
			return true
		}
		return false
	}
	if next() {
		return true
	}
	before := s.scroll.offset
	s.scrollBy(dir)
	return next() || s.scroll.offset != before
}

// jump scrolls to the start or the end and marks the title line nearest to it.
func (s *Sections) jump(last bool) {
	s.floor = 0
	s.clamp()
	s.scroll.offset = 0
	if last {
		s.scroll.offset = s.scroll.last
	}
	for n := range s.sections {
		i := n
		if last {
			i = len(s.sections) - 1 - n
		}
		if !s.sections[i].Fixed {
			s.cursor = s.sections[i].ID
			return
		}
	}
}

// Update handles a key and reports whether it was one of the page. Up at the top and Down at the end are not,
// so the application can move its focus on.
func (s *Sections) Update(msg tea.KeyPressMsg) bool {
	k := s.spec.Keys
	for _, id := range []ActionID{k.Up, k.Down, k.Enter, k.PageUp, k.PageDown, k.First, k.Last, k.CollapseAll, k.ExpandAll} {
		if id != "" && s.keys.Is(msg, id, InputNavigation) {
			return s.Act(id)
		}
	}
	return false
}

// Act runs one of the actions of the page as its key does, for a click or a command that stands for the key.
func (s *Sections) Act(id ActionID) bool {
	k := s.spec.Keys
	switch {
	case id == "":
		return false
	case id == k.Up:
		return s.move(-1)
	case id == k.Down:
		return s.move(1)
	case id == k.Enter:
		s.fold(s.index(s.cursor))
		return s.index(s.cursor) >= 0
	case id == k.PageUp:
		s.clamp()
		s.scrollBy(-s.scroll.step())
	case id == k.PageDown:
		s.clamp()
		s.scrollBy(s.scroll.step())
	case id == k.First:
		s.jump(false)
	case id == k.Last:
		s.jump(true)
	case id == k.CollapseAll:
		s.CollapseAll()
	case id == k.ExpandAll:
		s.ExpandAll()
	default:
		return false
	}
	return true
}

// Click handles a click on a target the page drew: a title line or one of the buttons for all sections.
func (s *Sections) Click(r MouseResult) bool {
	switch {
	case !r.Handled:
		return false
	case r.Item == sectionCollapseRef:
		s.CollapseAll()
	case r.Item == sectionExpandRef:
		s.ExpandAll()
	case strings.HasPrefix(r.Item, sectionRef):
		i := s.index(strings.TrimPrefix(r.Item, sectionRef))
		if i < 0 {
			return false
		}
		s.fold(i)
	default:
		return false
	}
	return true
}

// Wheel scrolls by the notches of the wheel, WheelTextLines a notch, and keeps the marked title line.
func (s *Sections) Wheel(steps int) { s.scrollBy(steps * WheelTextLines) }

// Hints are the actions of the page as hints of a key line: folding, and folding all from two foldable
// sections on. The moves and scroll keys are not named.
func (s *Sections) Hints() []Hint {
	k := s.spec.Keys
	var hints []Hint
	if s.foldable() > 0 {
		hints = append(hints, Hint{Action: k.Enter, Label: TextSectionsFold, Priority: 1})
	}
	if s.foldable() >= 2 {
		for _, h := range []Hint{{Action: k.CollapseAll, Label: TextSectionsCollapseAll, Priority: 3},
			{Action: k.ExpandAll, Label: TextSectionsExpandAll, Priority: 3}} {
			if h.Action != "" {
				hints = append(hints, h)
			}
		}
	}
	return hints
}

// View draws the page with styles in width by height cells: the buttons for all sections from two foldable
// ones on, the sections from the scroll position, and the position where they do not fit. The targets are
// those of the title lines and buttons, of the text for the selection with the mouse and of the area.
func (s *Sections) View(styles Styles, width, height int) (string, []Target) {
	s.width, s.height = max(width, 0), max(height, 0)
	if s.width == 0 || s.height == 0 {
		return finishPage(nil, nil, s.width, s.height)
	}
	s.clamp()
	lines, targets := s.head(styles)
	targets = append([]Target{{Rect: Rect{Width: s.width, Height: s.height}, Zone: ZoneRows}}, targets...)
	s.doc.reset("")
	var rows []textRow
	for _, sec := range s.sections {
		rows = append(rows, sectionRows(sec, s.folds.open(sec), s.width, styles, s.focused && sec.ID == s.cursor, &s.doc)...)
	}
	room, position := s.room()
	start := min(s.scroll.offset, len(rows))
	end := min(start+room, len(rows))
	lines, targets = placeText(lines, targets, rows[start:end], &s.doc, s.width)
	if position && (len(rows) > room || start > 0) {
		for i := end - start; i < room; i++ {
			lines = append(lines, "")
		}
		lines = append(lines, styles.Render(StyleHint, styles.Truncate(Escape(s.text.Lookup(TextScrollPosition, start+1, end, len(rows))), s.width)))
	}
	return finishPage(lines, targets, s.width, s.height)
}
