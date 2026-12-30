package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

// AreaID is the stable, untranslated ID of an area of the tab line.
type AreaID string

// TabID is the stable, untranslated ID of a sub-tab of an area.
type TabID string

// NavSectionID is the stable, untranslated ID of a section of a sub-tab, the third level of the navigation.
type NavSectionID string

// Area is one tab of the tab line: a task the person came to do. An area with more than one tab shows
// them as sub-tabs below the tab line; it opens on its first.
type Area struct {
	ID    AreaID
	Title TextID
	// Icon is one glyph that passes CheckIcon and stands before the title on the tab line; empty shows none.
	Icon string
	// IconName is an icon of Styles.WithIcons, which takes the place of Icon where the styles hold one of that
	// name; empty or unknown shows Icon.
	IconName IconName
	// Short is a shorter form of Title for the tab line where it runs short of room; empty gives none, and
	// the title is kept. The active tab always shows Title.
	Short TextID
	// Key is one ASCII letter or digit that chooses the area in the open overview of PathNav as Enter on it
	// does; empty gives none. See CheckAreas and PathNav.CheckAreas for what is refused.
	Key  string
	Tabs []Tab
	// Window says that the entry opens a window, such as WindowStack.OpenSettings, instead of showing a page. It stands
	// at the right end of the tab line and at the bottom of the sidebar, apart from the areas, and has no pages below it.
	// The application opens the window for a click or a choice of it and leaves FrameSpec.ActiveArea as it is.
	// StepArea passes it by. Default: false.
	Window bool
}

// Tab is one sub-tab of an area.
type Tab struct {
	ID    TabID
	Title TextID
	// Short is a shorter form of Title for the sub-tab line where it runs short of room; see Area.Short.
	Short TextID
	// GroupStart sets a group separator before this sub-tab. The separator is no tab and no click target;
	// it has no effect on the first sub-tab and stands where both neighbours are shown.
	GroupStart bool
	// Key is one ASCII letter or digit that chooses the tab in the open overview or tab choice of PathNav as
	// Enter on it does; empty gives none. It follows the rules of Area.Key.
	Key string
	// Sections are the optional third level of the navigation, below the sub-tabs: a section changes the
	// content of the tab. There is no level below them. As soon as one tab of the areas has sections, the
	// section line stands in the frame at every tab, empty where the active tab has none. The tab opens on
	// its first section: a FrameSpec.ActiveSection that is none of its sections counts as the first.
	Sections []NavSection
}

// NavSection is one section of a Tab.
type NavSection struct {
	ID    NavSectionID
	Title TextID
	// Short is a shorter form of Title for the section line where it runs short of room; see Area.Short.
	Short TextID
	// GroupStart sets a group separator before this section; see Tab.GroupStart.
	GroupStart bool
	// Key is one ASCII letter or digit that chooses the section as Enter on it does; empty gives none. It
	// follows the rules of Area.Key and must differ from the other keys of the sections of its tab.
	Key string
}

// Rect is a rectangle of terminal cells, the origin at the top left.
type Rect struct{ X, Y, Width, Height int }

// Target is a part of a drawn screen a click can reach: a key that triggers Action, or a tab that opens
// Area and, on the sub-tab line, Tab and, on the section line, Section. A target with nothing but a zone is the free area of that zone.
type Target struct {
	Rect   Rect
	Zone   FocusZone
	Action ActionID
	Area   AreaID
	Tab    TabID
	// Section is the section a target on the section line opens, with its Area and Tab.
	Section NavSectionID
	// Item names the element a click hit inside a part that draws many, such as a row of a list or a field
	// of a filter bar. It is opaque: the part that drew the target reads it back in its Click.
	Item string
	// Middle is the Item a press of the middle button on the target reports; empty, the default, leaves that
	// button without effect.
	Middle string
	// Menu says that the element has a context menu, which the right button and a click with alt then ask for, see
	// MouseResult.Menu. MenuHold lets a long press do so too, for an element that a click only marks. The default is an
	// element without menu, where the right button does nothing and alt changes nothing.
	Menu, MenuHold bool
	// Tip is the text a Tooltip shows for the target, such as a name the screen cuts short, plain text with one line
	// per paragraph. Empty, and TipKey too, it explains Action where the target is a button.
	Tip string
	// TipKey is the key the tooltip shows after Tip, in the accent colour as it shows the key of a button, such as
	// "ctrl+k d". It is a label and triggers nothing. Without Tip the tooltip shows the key alone, also on a
	// button, such as one whose label says enough.
	TipKey string
	// tipText is a text of the kit in place of the sentence of the action, tipFor the action of a button whose Item
	// tells it apart, and noTip leaves out a target that explains itself.
	tipText TextID
	tipFor  ActionID
	noTip   bool
	// tipName is the name of a target that does not show it in full, such as a button with its icon alone. The tooltip
	// puts it first.
	tipName string
	// card is the card of the usage values the target opens in a Tooltip.
	card *usageCard
	// cover says that the target belongs to what lies over the screen, whose other targets a MouseMap then drops.
	cover bool
	// selection is the part whose text a TextSelection selects under the target.
	selection selectable
	// editor is the editor whose text lies under the target, for its Mouse.
	editor *Editor
	// bar is the scroll bar the target is, with a part where it is one.
	bar scrollbar
	// edge is the sidebar whose width the target drags.
	edge *Sidebar
	// line is the text field whose text the target marks, for the mouse; such a target is hit by no click.
	line *textLine
	// row says that line holds several lines and this target the runes from up to to.
	row      bool
	from, to int
	// owner is the part or window that drew the target, where a click has to tell it from another one.
	owner any
}

// StatusMark is a state in the status bar or the header, or an entry of the application in StatusItem.Mark; the states
// stand in the order of FrameSpec.Status. Kind gives it the status glyph in its colour and leaves the word plain, except
// for StatusBusy, whose glyph and word stand together on the busy fill; without a kind the text stands dimmed or in
// Color, behind the icon where one shows.
type StatusMark struct {
	Kind StatusKind
	Text string
	// Short are the shorter forms of Text for less room, longest first; empty ones are skipped. A mark without Kind
	// that shows an icon and has another rank than MarkAlways takes the icon alone as its last form, and its tooltip
	// then names it with Text.
	Short []string
	// Value is a number or word that changes, such as a count, drawn after every form of Text but the icon alone. Width
	// is the number of cells it always takes, so nothing moves and no row comes or goes when it changes: a shorter one is
	// padded at its left, a longer one cut with the ellipsis. Zero takes the cells of Value.
	Value string
	Width int
	// IconName is an icon of Styles.WithIcons before the text, with a Kind in place of the status glyph and in its colour.
	// Where none shows, as in an ASCII terminal, the glyph or the text alone stands, and with Spin the wait indicator
	// takes its place. Default: empty.
	IconName IconName
	// Color is the element colour of icon and text for a mark without Kind; the colours of the kinds say the same
	// everywhere. Default: ElementPlain, dimmed text.
	Color ElementColor
	// Tip is the text of the tooltip, see Target.Tip. Default: empty, what Action does.
	Tip string
	// Rank says what the mark gives way to; the zero value gives way first.
	Rank MarkRank
	// Glyph takes the place of the status glyph, such as GlyphWarning; the zero value is GlyphStatus.
	Glyph Glyph
	// NoGlyph draws the text in the colour of Kind without the status glyph, for a mark whose words carry its
	// state alone.
	NoGlyph bool
	// Spin puts the wait indicator frame for Step in place of the status glyph, or with SpinnerGradient runs a light
	// over the text alone; see Styles.WithSpinner. The application raises Step
	// on its own tick. It has no effect without a Kind or with NoGlyph.
	Spin bool
	Step int
	// Action is what a click on the drawn mark triggers; the header returns a Target over the mark's cells
	// for it. A mark without one is not a click target.
	Action ActionID
	// spare are the cells a number in the text can still grow by, which the height of the status bar counts.
	spare int
}

// MarkRank is the place of a status mark in the order the header fills its room: the name, the version and
// the marks that always stand, then the marks before the normal ones, and last the normal marks in the room
// left.
type MarkRank uint8

const (
	// MarkNormal takes the room left: the normal marks take their shorter forms together and then go, the
	// last first.
	MarkNormal MarkRank = iota
	// MarkBeforeNormal takes the longest of its forms that fits before the normal marks are placed, and goes
	// only where none fits. The status bar takes a second row before one goes, where the height allows it.
	MarkBeforeNormal
	// MarkAlways stands at every width: where the name, the version and these marks do not fit, they take
	// their shorter forms together, then the note on a newer release loses its word, and then the line is cut
	// at its end with the ellipsis, so none goes unmarked. The status bar takes a second row before that, and such a
	// mark never becomes an icon alone.
	MarkAlways
)

// Message is a message of a part, such as the one inside a Dialog, see Dialog.SetMessage.
type Message struct {
	Kind MessageKind
	Text string
}

// FrameSpec is everything one frame draws. Texts are plain and escaped by the frame, except Workspace,
// which holds styled lines whose data the application escapes.
type FrameSpec struct {
	Width, Height int
	Product       string
	// ProductShort replaces Product where the full name, the version and the marks that always stand do not
	// fit side by side; empty keeps Product.
	ProductShort string
	// Icon is the logo before the product name: one glyph that passes CheckIcon; empty shows none. The frame
	// draws no glyph that fails CheckIcon, and CheckFrame reports one.
	Icon string
	// IconName is an icon of Styles.WithIcons in place of Icon; see Area.IconName.
	IconName IconName
	// Version stands right after the product name, before a path or choice field of the navigation.
	Version HeaderVersion
	Status  []StatusMark
	// StatusBar are the entries of the status bar where the application has some of its own or moves or leaves out ready
	// ones. In the header, with StatusTop or where the bar gives way, its own entries stand among the states. Default:
	// the zero value, DefaultStatusBar.
	StatusBar StatusBar
	// Usage is the usage line: values such as CPU and memory load in one fixed row directly below the header,
	// in every form of the navigation, so the name never moves when the line comes or goes. Each value has a
	// fixed width. Where the line is too narrow, every value takes its short label, then the values go by
	// Rank, the lowest first; where the workspace would keep fewer than UsageMinWorkspace rows, the whole
	// line goes. The line is never wrapped and draws no colour but that of UsageWarn and UsageFail. Without
	// values there is no row. Default: empty.
	Usage []UsageValue
	// UsageAlign puts the usage line at the right (default) or left end of its row.
	UsageAlign UsageAlign
	// UsageAction is what a click on a drawn usage value triggers; the target carries the value's ID as
	// Item. Empty makes the line no click target.
	UsageAction ActionID
	Areas       []Area
	// Nav is the form of the navigation; the zero value is the tab line. With NavPathLine the path line
	// replaces the tab line and the sub-tab line, and ModeTab stands in it as its only section. With
	// NavPathHeader the path stands in the header and no line is left for the navigation. With NavHeaderChoice
	// the current area stands there as a choice field and only the sub-tab line and the section line are left.
	// With NavSidebar the areas and their pages stand at the left of the action bar and the workspace.
	Nav NavForm
	// Sidebar is the state of the sidebar of NavSidebar, which needs it; the other forms ignore it. Default: nil.
	Sidebar    *Sidebar
	ActiveArea AreaID
	ActiveTab  TabID
	// ActiveSection is the active section of ActiveTab; empty or unknown counts as the first section.
	ActiveSection NavSectionID
	// ModeTab, when set, shows the application working outside every area, such as a guided setup: no area
	// is active, and the text stands after the areas as the active tab, whole at every
	// level of the tab line. It is no click target. The sub-tab line of ActiveArea stays, empty and without
	// targets, so the workspace keeps its height.
	ModeTab TextID
	Focus   FocusZone
	// DocTabs is a line of open documents that takes the place of the tab line of NavTabs and of the path line
	// of NavPathLine, so the application offers another way to its areas. With NavPathHeader and
	// NavHeaderChoice, or without areas, it adds a line. The sub-tab line and the section line of the navigation
	// form stay above it, so the documents stand directly over the rule. With NavSidebar it adds a line beside the
	// sidebar, over the action bar. It has the focus mark while Focus is ZoneDocTabs. Default: nil, no such line.
	DocTabs *DocTabs
	// PathFocusArea puts the focus of ZonePath on the area section of the path line instead of the last one,
	// the section of the current place.
	PathFocusArea bool
	// Input is the input focus of the screen; hints show only the keys that act in it.
	Input     InputFocus
	Workspace string
	// Toast is drawn over the lower right of the workspace, never over the header or the footer and without
	// moving the content; in a window stack it stands over the windows too. Default: zero, none.
	Toast Toast
	// Now is the time the frame is drawn at, which Toast is measured against. With a zero Now no toast with a
	// Shown of its own stands.
	Now time.Time
	// ToastClearance keeps that many rows at the bottom of the workspace free below the toast, for what the
	// application draws there. Default: 0.
	ToastClearance int
	// Footer are the hints of the page. Each with an action is a button of the action bar, the rows directly below the
	// rule. The bar holds the actions of Bar, then these by their priority, and at its right end the action overview and
	// the help, which the frame adds from the key table. A button shows its label alone. What does not fit leaves the
	// bar and stands in the action overview, see ActionOverviewSpec.Hints. A hint without an action is dimmed text at
	// the left of the footer. Default: none.
	Footer []Hint
	// Bar are the most important actions of the page in the order of their weight, which stand first in the action bar.
	// An action that stands here and in Footer is drawn once. Default: empty, the hints of Footer alone.
	Bar []BarAction
	// Position is the position in a list, such as "3/12", dimmed at the right end of the footer. Without it and without
	// a hint of text alone there is no footer.
	Position string
	// FooterRows is the most lines the footer may take: 1, or 2 for every other value. With 2 the footer
	// takes a second line only where the text at the left does not fit one; for the position alone it opens none,
	// it gives way. No hint is split between the lines, and only where two lines do not suffice
	// other hints give way. The workspace gives up the second line only while
	// it is used and while it keeps FooterMinWorkspace rows. Default: up to two lines.
	FooterRows int
	// StatusTop keeps the states and the note on a newer release in the header, Usage in the line below it, and the footer
	// in the last row. Default: false, a status bar in the last row in place of the footer: at the left Usage, always with
	// the short labels, Position and the hints of text alone, at the right end Status and the note. The header keeps the
	// name, the running version and the current place where Nav puts it there, and UsageAlign and FooterRows have no
	// effect. With nothing to show there is no bar and no row for it. Where the workspace would keep fewer than
	// UsageMinWorkspace rows there is no bar either, and Status and the note stand in the header. StatusBar arranges the
	// bar. It takes a second row where marks that must not leave do not fit one and the workspace keeps FooterMinWorkspace
	// rows.
	StatusTop bool
}

// Frame draws the frame every screen of one TUI stands in: header, tab line, sub-tabs, rule, action bar, workspace
// and footer. It holds no state of its own; every Render draws from its FrameSpec alone.
type Frame struct {
	text Translator
	keys *Keymap
}

// NewFrame returns a frame that takes its key labels from keys and its texts from text.
func NewFrame(keys *Keymap, text Translator) *Frame {
	return &Frame{text: text, keys: keys}
}

// frameRun is one drawing of a frame with the styles of that drawing. It serves one FrameSpec, of which only Workspace
// and Toast may change between two calls, since it keeps what it has counted.
type frameRun struct {
	styles Styles
	text   Translator
	keys   *Keymap
	// over is the stack of the window the frame is drawn for, nil for the page.
	over *WindowStackSpec

	counted *frameHeights
	foot    *int
	status  *statusCells // set with foot where the status bar stands
	bar     *barRows
}

// frameHeights is what rows returns.
type frameHeights struct{ top, workspace, footer int }

// Workspace is the room the content of spec has when it is drawn with styles: the full width between the rule below the
// header and the footer, less the sidebar of NavSidebar at the left. The action bar takes a row below the upper rule,
// and a further one for buttons that do not fit while the workspace keeps FooterMinWorkspace rows. A footer takes one
// row, or two where its text does not fit one and FooterRows does not keep it to one, a status bar one row or two as
// FrameSpec.StatusTop says, and the rule above it one more while the workspace keeps FooterMinWorkspace rows; without
// anything to show it takes none.
func (f *Frame) Workspace(styles Styles, spec FrameSpec) Rect {
	return (&frameRun{styles: styles, text: f.text, keys: f.keys}).workspace(spec)
}

// Render draws spec with styles as exactly Height lines of exactly Width cells and returns the targets of the
// drawn note on a newer release, marks, tabs, buttons of the action bar and usage values. A footer is always the last line or the
// last two, below a rule where there is room for one; the workspace is cut or padded to its rows, and a terminal lower
// than the frame loses the rows between the header and the action bar from the bottom up. FrameSpec.Toast is drawn last, its target with it.
func (f *Frame) Render(styles Styles, spec FrameSpec) (string, []Target) {
	run := &frameRun{styles: styles, text: f.text, keys: f.keys}
	view, targets := run.render(spec)
	return run.toast(spec, view, targets)
}

func (f *frameRun) workspace(spec FrameSpec) Rect {
	top, rows, _ := f.rows(spec)
	more := f.barHeight(spec) - 1
	if more > 0 {
		top, rows = top+more, rows-more
	}
	column := f.sidebarColumn(spec)
	return Rect{X: column, Y: top, Width: max(spec.Width, 0) - column, Height: rows}
}

// rows are the number of rows above the workspace, the rows of the workspace and the rows of the footer with
// the rule above it, all with a bar of one row; barHeight tells how many it takes.
func (f *frameRun) rows(spec FrameSpec) (top, workspace, footer int) {
	if c := f.counted; c != nil {
		return c.top, c.workspace, c.footer
	}
	top = f.baseRows(spec)
	if _, _, ok := f.usage(spec, max(spec.Width, 0)); ok {
		top++ // the usage line stands below the header
	}
	footer = f.footerRows(spec)
	if f.footerRule(spec, footer) {
		footer++
	}
	f.counted = &frameHeights{top, max(spec.Height-top-footer, 0), footer}
	return top, f.counted.workspace, footer
}

// footerItems are the hints of spec that are text alone, and the position.
func (f *frameRun) footerItems(spec FrameSpec) []footerItem {
	hints := spec.StatusBar.holds(StatusPartHints)
	text := slices.DeleteFunc(slices.Clone(spec.Footer), func(h Hint) bool { return h.Action != "" || !hints })
	if !spec.StatusBar.holds(StatusPartPosition) {
		spec.Position = ""
	}
	return footerItems(f.keys.Hints(text, spec.Input, f.text), spec.Position)
}

// footerRows are the rows of the footer or status bar of spec, none where it has nothing to show.
func (f *frameRun) footerRows(spec FrameSpec) int {
	if f.foot == nil {
		rows := f.countFooterRows(spec)
		f.foot = &rows
	}
	return *f.foot
}

func (f *frameRun) countFooterRows(spec FrameSpec) int {
	width, most := max(spec.Width, 0), 2
	if spec.StatusTop {
		most = spec.FooterRows
	}
	if spec.Height-f.baseRows(spec)-2 < FooterMinWorkspace {
		most = 1
	}
	if !spec.StatusTop {
		if spec.Height-f.baseRows(spec)-1 < UsageMinWorkspace {
			return 0
		}
		f.status = f.statusCells(spec)
		if len(f.status.cells) == 0 {
			return 0
		}
		return f.statusRows(f.status.cells, width, most)
	}
	return footerRows(f.footerItems(spec), width, most)
}

// footerRule reports whether the rule stands above a footer of rows lines. It gives way before the second
// line of the footer does; like that line it does not count the usage line.
func (f *frameRun) footerRule(spec FrameSpec, rows int) bool {
	return rows > 0 && spec.Height-f.baseRows(spec)-rows-1 >= FooterMinWorkspace
}

// baseRows are the rows above the workspace without the usage line.
func (f *frameRun) baseRows(spec FrameSpec) (top int) {
	top = 2 // header and rule
	if spec.DocTabs != nil || len(spec.Areas) > 0 && spec.Nav != NavPathHeader && spec.Nav != NavHeaderChoice && spec.Nav != NavSidebar {
		top++
	}
	if _, ok := subTabs(spec); ok && spec.Nav != NavPathLine && spec.Nav != NavPathHeader && spec.Nav != NavSidebar {
		top++
	}
	if hasSectionLine(spec) {
		top++
	}
	if f.barStands(spec) {
		top++ // the bar stands below the rule
	}
	return top
}

func (f *frameRun) render(spec FrameSpec) (string, []Target) {
	if spec.Height <= 0 {
		return "", nil
	}
	width := max(spec.Width, 0)
	var lines []string
	var targets []Target
	add := func(line string, ts []Target) {
		y := len(lines)
		for _, t := range ts {
			t.Rect.Y = y
			targets = append(targets, t)
		}
		lines = append(lines, Pad(Clip(line, width), width))
	}
	// beside adds a line at the right of the sidebar, where there is one.
	column := f.sidebarColumn(spec)
	beside := func(line string, ts []Target) {
		if column > 0 {
			line, ts = strings.Repeat(" ", column)+line, OffsetTargets(ts, column, 0)
		}
		add(line, ts)
	}
	add(f.header(spec, width))
	if line, ts, ok := f.usage(spec, width); ok {
		add(line, ts)
	}
	docs := spec.DocTabs != nil
	switch {
	case spec.Nav == NavPathHeader, spec.Nav == NavSidebar:
		// The path stands in the header or the areas in the sidebar; no row is left for a navigation line.
	case len(spec.Areas) > 0 && spec.Nav == NavHeaderChoice:
		if area, ok := subTabs(spec); ok {
			add(f.subTabLine(spec, area, width))
		}
		if hasSectionLine(spec) {
			add(f.sectionLine(spec, width))
		}
	case len(spec.Areas) > 0 && spec.Nav == NavPathLine:
		if !docs {
			add(f.pathLine(spec, width))
		}
	case len(spec.Areas) > 0:
		if !docs {
			add(f.tabLine(spec, width))
		}
		if area, ok := subTabs(spec); ok {
			add(f.subTabLine(spec, area, width))
		}
		if hasSectionLine(spec) {
			add(f.sectionLine(spec, width))
		}
	}
	if docs && !hasSidebar(spec) {
		add(spec.DocTabs.View(f.styles, width, spec.Focus == ZoneDocTabs))
	}
	add(f.sidebarRule(spec, width, "┬"), nil)
	if docs && hasSidebar(spec) {
		beside(spec.DocTabs.View(f.styles, width-column, spec.Focus == ZoneDocTabs))
	}
	barRow, bar := f.barRow(spec)
	if bar {
		lines, ts := f.barLines(spec, width-column)
		for i := range lines {
			beside(lines[i], ts[i])
		}
	}
	top, rows, footerRows := f.rows(spec)
	if bar {
		rows -= f.barHeight(spec) - 1
	}
	body := strings.Split(spec.Workspace, "\n")
	for i := range rows {
		line := ""
		if i < len(body) {
			line = body[i]
		}
		beside(line, nil)
	}
	var foot []string
	var footTargets []Target
	if footLines := f.footerRows(spec); footLines > 0 {
		if !spec.StatusTop {
			foot, footTargets = f.statusBar(spec, f.status, width, footLines)
			footTargets = OffsetTargets(footTargets, 0, spec.Height-footLines)
		} else {
			foot, _ = f.styles.footerLines(f.footerItems(spec), width, footLines) // text takes no click
		}
		if footerRows > footLines {
			foot = append([]string{f.sidebarRule(spec, width, "┴")}, foot...)
		}
	}
	// A terminal lower than the frame loses the rows above the bar first, then the footer.
	if bar && barRow < top-1 {
		lines[barRow] = lines[top-1]
		targets = slices.DeleteFunc(targets, func(t Target) bool { return t.Rect.Y >= barRow && t.Rect.Y != top-1 })
		for i := range targets {
			targets[i].Rect.Y = min(targets[i].Rect.Y, barRow)
		}
	}
	foot = foot[:min(len(foot), spec.Height)]
	if bar {
		foot = foot[:min(len(foot), spec.Height-barRow-1)]
	}
	if keep := spec.Height - len(foot); len(lines) > keep {
		lines = lines[:keep]
		targets = slices.DeleteFunc(targets, func(t Target) bool { return t.Rect.Y >= keep })
	}
	lines = append(lines, foot...)
	targets = append(targets, footTargets...)
	if hasSidebar(spec) {
		lines, targets = f.drawSidebar(spec, lines, targets)
	}
	return strings.Join(lines, "\n"), targets
}

// rule is the thin line below the header and above the footer.
func (f *frameRun) rule(width int) string {
	return f.styles.Render(StyleBorder, strings.Repeat(f.ruleChar(), width))
}

func (f *frameRun) ruleChar() string {
	if f.styles.charset == CharsetUnicode {
		return "─"
	}
	return "-"
}

// headerGap stands between two parts of the header.
const headerGap = "  "

// noCut is the room of a path that no width cuts.
const noCut = 1 << 30

// pathFloor is the room, padding included, of the path where the product name gives way: a few letters of
// the section and its mark.
const pathFloor = 6

// fitHeader is the header line: the product name, the version and the path at the left, the status marks at the
// right end. It stays one line and fills its room in the order MarkRank names. whole is false where a mark that always
// stands or the note on a newer release is cut or left out.
func (f *frameRun) fitHeader(spec FrameSpec, width int) (line string, targets []Target, whole bool) {
	note := f.versionNote(spec.Version, true)
	marks := spec.Status
	forms := make([][]string, len(marks))
	var always, beforeNormal, normal []int
	for i, m := range marks {
		forms[i] = f.markForms(m)
		switch m.Rank {
		case MarkAlways:
			always = append(always, i)
		case MarkBeforeNormal:
			beforeNormal = append(beforeNormal, i)
		default:
			normal = append(normal, i)
		}
	}
	// pick holds the form each mark is drawn in; -1 leaves it out.
	pick := make([]int, len(marks))
	for i := range pick {
		pick[i] = -1
	}
	level := func(idx []int, depth int) {
		for _, i := range idx {
			pick[i] = min(depth, len(forms[i])-1)
		}
	}
	// path is the path of NavPathHeader after the name, the area alone for NavHeaderChoice, and for NavSidebar the
	// current place without marks while no name of it stands in the sidebar. It starts as the
	// current section alone, which stands at every width; the room left after the marks widens it.
	var path []pathChip
	var pathSecs []pathSection
	mode := spec.ModeTab != "" || spec.Nav == NavSidebar
	if (spec.Nav == NavPathHeader || spec.Nav == NavHeaderChoice || placeInHeader(spec)) && len(spec.Areas) > 0 {
		if pathSecs = f.pathSections(spec); spec.Nav == NavHeaderChoice && len(pathSecs) > 1 {
			pathSecs = pathSecs[:1]
		}
		if len(pathSecs) > 0 {
			path = f.pathChips(pathSecs, mode, 3, noCut)
		}
	}
	pathText := func() string {
		text, _ := f.drawPathChips(spec, path, 0, width)
		return text
	}
	// left is the line with the marks next to the name: its width is the room the parts need together.
	left := func(product string) string {
		return f.headerLine(f.headerHead(product, note), pathText(), marks, forms, pick)
	}
	// leadTargets are the targets of the note and of the path, those of the note within limit cells.
	leadTargets := func(product string, limit int) []Target {
		_, ts := f.drawPathChips(spec, path, lipgloss.Width(f.headerHead(product, note))+len(headerGap), width)
		return append(noteTargets(product, note, limit), ts...)
	}

	level(always, 0)
	icon := f.styles.iconOr(spec.IconName, spec.Icon)
	product := productName(icon, spec.Product)
	if spec.ProductShort != "" && lipgloss.Width(left(product)) > width {
		product = productName(icon, spec.ProductShort)
	}
	var minPath []pathChip
	if path != nil {
		// Where name, version and section do not fit, the section keeps a few cells of its name and its mark: the
		// word of the note goes, then the name of the product gives way, then the version; where even that is
		// short, the section is cut, never its mark.
		floor := f.pathChipsWidth(f.pathChips(pathSecs, mode, 3, pathFloor))
		short := func() bool { return width-lipgloss.Width(f.headerHead(product, note))-len(headerGap) < floor }
		if short() {
			note = f.versionNote(spec.Version, false)
		}
		if short() {
			if lipgloss.Width(note.styled) > width-len(headerGap)-floor {
				note = versionNote{}
			}
			room := width - len(headerGap) - floor
			if note.styled != "" {
				room -= len(headerGap) + lipgloss.Width(note.styled)
			}
			product = f.styles.Truncate(product, max(room, 0))
		}
		if room := width - lipgloss.Width(f.headerHead(product, note)) - len(headerGap); f.pathChipsWidth(path) > room {
			path = f.pathChips(pathSecs, mode, 3, room)
		}
		minPath = path
	}
	fits := false
	for depth := range max(formDepth(forms, always), 1) {
		level(always, depth)
		if fits = lipgloss.Width(left(product)) <= width; fits {
			break
		}
	}
	if !fits && spec.Version.Newer != "" && note.styled != "" {
		// The word goes only after the marks have taken their shortest forms.
		note = f.versionNote(spec.Version, false)
		fits = lipgloss.Width(left(product)) <= width
	}
	newer := spec.Version.Running != "" && spec.Version.Newer != ""
	whole = (fits || len(always) == 0 && !newer) && (!newer || note.styled != "")
	if !fits && len(always) == 0 && path == nil {
		if note.styled == "" {
			return f.styles.Render(StyleActive, f.styles.Truncate(product, width)), nil, whole
		}
		return f.styles.Truncate(left(product), width), noteTargets(product, note, width-1), whole
	}
	if !fits {
		// The cut ends in the ellipsis, so a mark counts as drawn only where it ends before the last cell.
		start := lipgloss.Width(f.headerLead(f.headerHead(product, note), pathText())) + len(headerGap)
		return f.styles.Truncate(left(product), width), append(leadTargets(product, width-1), f.markTargets(marks, forms, pick, start, width-1)...), whole
	}
	used := lipgloss.Width(left(product))
	for _, i := range beforeNormal {
		for k, form := range forms[i] {
			if w := len(headerGap) + lipgloss.Width(f.markText(marks[i], form)); used+w <= width {
				pick[i], used = k, used+w
				break
			}
		}
	}
	// The path takes the widest form that fits with the normal marks in their shortest form; the marks take
	// the longest forms that fit with that path. Where none fits, the path stays at the section alone.
	lastLevel := 0
	if path != nil {
		lastLevel = 2
	}
	fitted := false
	for lvl := 0; lvl <= lastLevel && !fitted; lvl++ {
		if path != nil {
			path = f.pathChips(pathSecs, mode, lvl, noCut)
		}
		for depth := range max(formDepth(forms, normal), 1) {
			level(normal, depth)
			if fitted = lipgloss.Width(left(product)) <= width; fitted {
				break
			}
		}
	}
	if !fitted {
		path = minPath
	}
	for n := len(normal) - 1; n >= 0 && lipgloss.Width(left(product)) > width; n-- {
		pick[normal[n]] = -1
	}
	lead := f.headerLead(f.headerHead(product, note), pathText())
	marksText := f.headerMarks(marks, forms, pick)
	start := width - lipgloss.Width(marksText)
	line = lead
	if marksText != "" {
		line += strings.Repeat(" ", start-lipgloss.Width(lead)) + marksText
	}
	return line, append(leadTargets(product, width), f.markTargets(marks, forms, pick, start, width)...), whole
}

func productName(icon, name string) string {
	name = Escape(name)
	if icon != "" {
		return icon + " " + name
	}
	return name
}

// formDepth is the number of forms of the mark among idx that has the most.
func formDepth(forms [][]string, idx []int) int {
	depth := 0
	for _, i := range idx {
		depth = max(depth, len(forms[i]))
	}
	return depth
}

// headerLead is the head and the path where there is one.
func (f *frameRun) headerLead(head, path string) string {
	if path != "" {
		head += headerGap + path
	}
	return head
}

// headerMarks is every mark pick draws, in the order of the marks.
func (f *frameRun) headerMarks(marks []StatusMark, forms [][]string, pick []int) string {
	var parts []string
	for i, m := range marks {
		if pick[i] >= 0 {
			parts = append(parts, f.markText(m, forms[i][pick[i]]))
		}
	}
	return strings.Join(parts, headerGap)
}

// headerLine is the lead and the marks side by side, two cells apart.
func (f *frameRun) headerLine(head, path string, marks []StatusMark, forms [][]string, pick []int) string {
	line := f.headerLead(head, path)
	if m := f.headerMarks(marks, forms, pick); m != "" {
		line += headerGap + m
	}
	return line
}

// markTargets are the targets of the marks with an action or a tooltip that headerMarks draws entirely within
// limit cells, when its first cell is start.
func (f *frameRun) markTargets(marks []StatusMark, forms [][]string, pick []int, start, limit int) []Target {
	var ts []Target
	x := start
	for i, m := range marks {
		if pick[i] < 0 {
			continue
		}
		w := lipgloss.Width(f.markText(m, forms[i][pick[i]]))
		if t, ok := markTarget(m, forms[i][pick[i]], Rect{X: x, Width: w, Height: 1}); ok && x+w <= limit {
			ts = append(ts, t)
		}
		x += w + len(headerGap)
	}
	return ts
}

// icon is glyph where it may stand: the terminal draws UTF-8 and glyph passes CheckIcon. The check runs again
// here, so text that never went through CheckFrame cannot reach the terminal unescaped.
func (f *frameRun) icon(glyph string) string { return f.styles.iconOr("", glyph) }

// CheckFrame reports why spec cannot be drawn as it is asked: an icon of the frame or of an area that fails
// CheckIcon, a navigation form the frame does not know, NavSidebar without a Sidebar, a usage value without ID, an entry
// of FrameSpec.StatusBar without a text or with an unknown or repeated part, and a mark the bar cannot show. With every
// form but the tab line it also holds the areas to CheckAreas, as the names of the path come from them. Applications run
// it in their tests or at start, with CheckAreas.
func CheckFrame(spec FrameSpec) error {
	errs := append(checkUsage(spec.Usage), checkStatusBar(spec.StatusBar)...)
	for _, m := range spec.Status {
		errs = append(errs, checkMark(m)...)
	}
	switch spec.Nav {
	case NavTabs:
		errs = append(errs, checkAreaIcons(spec.Areas)...)
	case NavPathLine, NavPathHeader, NavHeaderChoice, NavSidebar:
		if spec.Nav == NavSidebar && spec.Sidebar == nil {
			errs = append(errs, errors.New("frame: NavSidebar needs FrameSpec.Sidebar"))
		}
		if err := CheckAreas(spec.Areas); err != nil {
			errs = append(errs, err)
		}
	default:
		errs = append(errs, fmt.Errorf("frame: unknown navigation form %d", spec.Nav))
	}
	if spec.Icon != "" {
		if err := CheckIcon(spec.Icon); err != nil {
			errs = append(errs, fmt.Errorf("frame: %w", err))
		}
	}
	return errors.Join(errs...)
}

// focusMark leads a bar: "> " while it has the focus, blanks otherwise, so nothing moves.
func (f *frameRun) focusMark(focused bool) string {
	if focused {
		return f.styles.Render(StyleActive, "> ")
	}
	return "  "
}

// tabLine is the tab line: every area as its title, the active one as an accent fill, in brackets
// without colour, and the others dimmed; the mode tab follows them as the active one. Where the line does
// not fit, drawTabRow shortens it: the icons go, the padding goes, inactive tabs take their short form, then
// a window around the active tab stands with counters for the hidden ones.
func (f *frameRun) tabLine(spec FrameSpec, width int) (string, []Target) {
	row := tabRow{active: -1, focused: spec.Focus == ZoneTabs, zone: ZoneTabs}
	var windows []Area
	for _, a := range spec.Areas {
		if a.Window {
			windows = append(windows, a)
			continue
		}
		c := tabCell{label: Escape(lookup(f.text, a.Title)), area: a.ID}
		if a.Short != "" {
			c.short = Escape(lookup(f.text, a.Short))
		}
		if icon := quietIcon(f.styles.iconOr(a.IconName, a.Icon)); icon != "" {
			c.icon = icon + " " + Escape(lookup(f.text, a.Title))
		}
		if a.ID == spec.ActiveArea && spec.ModeTab == "" {
			row.active = len(row.cells)
		}
		row.cells = append(row.cells, c)
	}
	if spec.ModeTab != "" {
		row.cells = append(row.cells, tabCell{label: Escape(lookup(f.text, spec.ModeTab)), mode: true})
	}
	if len(windows) == 0 {
		return f.drawTabRow(row, width)
	}
	end, endTargets := f.tabEnd(windows, width)
	room := max(width-lipgloss.Width(end), 0)
	line, targets := "", []Target(nil)
	if len(row.cells) > 0 {
		line, targets = f.drawTabRow(row, room)
	}
	targets = slices.DeleteFunc(targets, func(t Target) bool { return t.Rect.X >= room })
	for i := range targets {
		targets[i].Rect.Width = min(targets[i].Rect.Width, room-targets[i].Rect.X)
	}
	return Pad(Clip(line, room), room) + end, append(targets, OffsetTargets(endTargets, room, 0)...)
}

// tabEnd draws the entries that open a window for the right end of the tab line of width cells. An entry takes its
// title with the icon, else shorter forms, so that it takes a third of the line at most and stays in reach.
func (f *frameRun) tabEnd(areas []Area, width int) (string, []Target) {
	var b strings.Builder
	var targets []Target
	x, room := 0, width/(3*len(areas))
	for _, a := range areas {
		title := Escape(lookup(f.text, a.Title))
		icon := quietIcon(f.styles.iconOr(a.IconName, a.Icon))
		forms := []string{title}
		if icon != "" {
			forms = []string{icon + " " + title, title}
		}
		if a.Short != "" {
			forms = append(forms, Escape(lookup(f.text, a.Short)))
		}
		if icon != "" {
			forms = append(forms, icon)
		}
		label := forms[len(forms)-1]
		for _, form := range forms {
			if lipgloss.Width(form)+2 <= room {
				label = form
				break
			}
		}
		t := Target{Rect: Rect{X: x, Width: lipgloss.Width(label) + 2, Height: 1}, Zone: ZoneTabs, Area: a.ID}
		if !strings.HasSuffix(label, title) {
			t.Tip = title
		}
		targets = append(targets, t)
		b.WriteString(f.styles.Render(StyleHint, " "+label+" "))
		x += t.Rect.Width
	}
	return b.String(), targets
}

// activeTab is the style of the active tab: the accent fill, bold without colour, where the brackets mark it.
func (f *frameRun) activeTab(plain bool) lipgloss.Style {
	p := f.styles.palette
	if plain || p.Accent == "" || f.styles.profile > ProfileTrueColor {
		return f.styles.Style(StyleActiveRow)
	}
	style := lipgloss.NewStyle().Bold(true).Background(lipgloss.Color(string(p.Accent)))
	if p.Base != "" {
		style = style.Foreground(lipgloss.Color(string(p.Base)))
	}
	return style
}

// subTabs is the active area where it shows a sub-tab line.
func subTabs(spec FrameSpec) (Area, bool) {
	for _, a := range spec.Areas {
		if a.ID == spec.ActiveArea {
			return a, len(a.Tabs) > 1
		}
	}
	return Area{}, false
}

// subTabLine is the sub-tab line of area, shortened like the tab line. The active tab is accent text,
// underlined and without a fill, bold while the line has the focus; a separator stands before each tab that
// starts a group where both neighbours are shown. With a mode tab the line stays empty.
func (f *frameRun) subTabLine(spec FrameSpec, area Area, width int) (string, []Target) {
	if spec.ModeTab != "" {
		return "", nil
	}
	row := tabRow{active: -1, focused: spec.Focus == ZoneSubtabs, sub: true, zone: ZoneSubtabs, area: area.ID}
	for i, t := range area.Tabs {
		if i > 0 && t.GroupStart {
			row.cells = append(row.cells, tabCell{sep: true})
		}
		if t.ID == spec.ActiveTab {
			row.active = len(row.cells)
		}
		c := tabCell{label: Escape(lookup(f.text, t.Title)), area: area.ID, tab: t.ID}
		if t.Short != "" {
			c.short = Escape(lookup(f.text, t.Short))
		}
		row.cells = append(row.cells, c)
	}
	return f.drawTabRow(row, width)
}

// clipRect cuts r at the right edge of a line of width cells; false where nothing of it is left.
func clipRect(r Rect, width int) (Rect, bool) {
	if r.X >= width || r.Width <= 0 {
		return Rect{}, false
	}
	r.Width = min(r.Width, width-r.X)
	return r, true
}
