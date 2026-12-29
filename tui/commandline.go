package tui

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Context is the place the command line was opened from, for the availability of a command.
type Context struct {
	Area  AreaID
	Tab   TabID
	Zone  FocusZone
	Focus InputFocus
}

// CommandKind says what running a command does, shown as a fixed prefix before its name. The words are
// keywords, not text: they are never translated, like the prompt.
type CommandKind string

const (
	// CommandKindNone is a command without a kind: no prefix, and it matches the whole typed text.
	CommandKindNone CommandKind = ""
	// CommandGo only opens something: an area, a sub-tab, a view or a form.
	CommandGo CommandKind = "go"
	// CommandDo triggers something or switches it.
	CommandDo CommandKind = "do"
)

// Command is one entry of the command line: a name for an action the application already has, which a key, a
// tab click or a row of its screen triggers. Running it yields the command, and the application does with
// Action, Area and Tab exactly what that trigger does, so a command is never a second way with rules of its
// own. A key is optional; a command without one shows an empty key column and still runs by enter or click.
type Command struct {
	// Name is lower-case words separated by single blanks; Aliases are further such names that match it.
	Name    string
	Aliases []string
	// Kind is the optional prefix of the entry. With one, the names may not begin with the word go or do, and
	// typing that word and a blank before the text limits the line to the commands of that kind. A go and a do
	// command may share a name or alias; one without kind shares its names with no command.
	Kind CommandKind
	// Icon is an optional glyph that passes CheckIcon. It stands before the name in a Unicode terminal, never
	// in its place; once any command has one, every row keeps the column so the names stay aligned.
	Icon string
	// IconName is an icon of Styles.WithIcons, which takes the place of Icon where the styles hold one of that
	// name; empty or unknown shows Icon. It stands in the same column.
	IconName IconName
	// Description says what the command does; it names no key, the key stands beside it. DescriptionArgs are
	// formatted into it; the result is escaped like any text.
	Description     TextID
	DescriptionArgs []any
	Action          ActionID
	// Key is the position, counted from 1, of the one key of Action that does the same, for an action whose
	// keys each do another thing, such as one letter per area; 0 shows all keys of Action.
	Key  int
	Area AreaID
	Tab  TabID
	// Hidden keeps the command out of the list of the empty line; typed text still finds it.
	Hidden bool
	// Available reports whether the command acts in ctx, which is where its key acts, and the reason it does
	// not otherwise, with the next step.
	Available func(ctx Context) (bool, string)
}

// Always is the availability of a command that acts everywhere.
func Always(Context) (bool, string) { return true, "" }

// CommandLineKeys are the actions of the key table that move through the command line: Enter runs the chosen
// command and Back closes the line.
type CommandLineKeys struct {
	Up, Down, Next, Prev, Enter, Back ActionID
}

// CommandLineSpec is what a command line runs and the keys it reads.
type CommandLineSpec struct {
	Commands []Command
	Keys     CommandLineKeys
	// CloseOutside closes the line on a click outside its frame, as Keys.Back does. The default leaves such a
	// click without effect.
	CloseOutside bool
}

// maxCommandRows is the most matches the command line shows at once; the list scrolls with the choice.
const maxCommandRows = 12

// CommandLine finds and runs commands by name. It holds the typed text, the chosen match, the message of a
// refusal and the place it was opened from; it reads keys where text is typed, so a letter is always text.
type CommandLine struct {
	commands []Command
	nav      CommandLineKeys
	outside  bool
	keys     *Keymap
	text     Translator

	line   textLine
	cursor int
	shown  int       // matches with room in the last drawing
	view   wheelView // the matches in sight
	msg    string
	ctx    Context
}

// NewCommandLine checks spec and returns a closed, empty command line. It rejects an empty list, a name or
// alias that is not lower-case words separated by single blanks or that two commands of the same kind share
// (a command without kind shares none with any command), an icon that fails CheckIcon, a command without
// description or availability, one that names neither an action nor an area, a tab without its area, a key
// position outside the keys of a known action, two commands that do the same, a kind other than go and do, a
// name or alias of a command with a kind that begins with the word go or do, and a move key that names no
// action of keys.
func NewCommandLine(spec CommandLineSpec, keys *Keymap, text Translator) (*CommandLine, error) {
	if keys == nil || text == nil {
		return nil, errors.New("the command line needs a key table and a translator")
	}
	commands, nav := spec.Commands, spec.Keys
	var errs []error
	for _, id := range []ActionID{nav.Up, nav.Down, nav.Next, nav.Prev, nav.Enter, nav.Back} {
		if !keys.known(id) {
			errs = append(errs, fmt.Errorf("command line key %q is no action of the key table", id))
		}
	}
	if len(commands) == 0 {
		errs = append(errs, errors.New("the command line holds no command"))
	}
	list, problems := checkCommands(commands, keys)
	errs = append(errs, problems...)
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return &CommandLine{commands: list, nav: nav, outside: spec.CloseOutside, keys: keys, text: text}, nil
}

// checkCommands copies commands and reports what NewCommandLine and NewActionOverview reject about them.
func checkCommands(commands []Command, keys *Keymap) ([]Command, []error) {
	var errs []error
	// A name is taken per kind, because the prefix tells a go and a do command apart; a command without kind has
	// no prefix, so its name clashes with every command.
	type owner struct {
		kind CommandKind
		name string
	}
	names := map[string][]owner{}
	// A click finds its command by what it does, so no two commands may do the same.
	type effect struct {
		action ActionID
		area   AreaID
		tab    TabID
	}
	effects := map[effect]string{}
	list := make([]Command, len(commands))
	for i, c := range commands {
		c.Aliases = append([]string(nil), c.Aliases...)
		c.DescriptionArgs = append([]any(nil), c.DescriptionArgs...)
		list[i] = c
		fail := func(format string, args ...any) {
			errs = append(errs, fmt.Errorf("command %q: "+format, append([]any{c.Name}, args...)...))
		}
		for _, n := range append([]string{c.Name}, c.Aliases...) {
			other, dup := "", false
			for _, o := range names[n] {
				if o.kind == c.Kind || o.kind == CommandKindNone || c.Kind == CommandKindNone {
					other, dup = o.name, true
					break
				}
			}
			switch {
			case !commandName(n):
				fail("%q is not lower-case words separated by single blanks", n)
			case dup:
				fail("%q is also a name of %q", n, other)
			default:
				names[n] = append(names[n], owner{c.Kind, c.Name})
			}
		}
		if c.Kind != CommandKindNone {
			if c.Kind != CommandGo && c.Kind != CommandDo {
				fail("kind %q is neither go nor do", c.Kind)
			}
			for _, n := range append([]string{c.Name}, c.Aliases...) {
				// The filter takes the word off the typed text, so such a name could never match whole.
				if w, _, _ := strings.Cut(n, " "); w == string(CommandGo) || w == string(CommandDo) {
					fail("%q begins with the word %s, which the kinds use as prefix", n, w)
				}
			}
		}
		if c.Description == "" {
			fail("no description")
		}
		if c.Icon != "" {
			if err := CheckIcon(c.Icon); err != nil {
				fail("%v", err)
			}
		}
		if c.Available == nil {
			fail("no availability; use Always for a command that acts everywhere")
		}
		switch {
		case c.Action == "" && c.Area == "":
			fail("names neither an action nor an area")
		case c.Action != "" && !isPlaceholderName(string(c.Action)):
			fail("action %q is no valid action ID", c.Action)
		}
		if c.Tab != "" && c.Area == "" {
			fail("tab %q without its area", c.Tab)
		}
		if c.Key != 0 {
			i, ok := keys.index[c.Action]
			if !ok || c.Key < 0 || c.Key > len(keys.actions[i].DefaultKeys) {
				fail("key %d is no key of action %q", c.Key, c.Action)
			}
		}
		e := effect{c.Action, c.Area, c.Tab}
		if other, dup := effects[e]; dup {
			fail("does the same as %q; make it an alias", other)
		}
		effects[e] = c.Name
	}
	return list, errs
}

func commandName(n string) bool {
	if n == "" || normalizeCommand(n) != n {
		return false
	}
	for _, r := range n {
		if !unicode.IsPrint(r) || unicode.IsUpper(r) {
			return false
		}
	}
	return true
}

// normalizeCommand is typed text in the form names take: lower case, words separated by one blank.
func normalizeCommand(text string) string {
	return strings.ToLower(strings.Join(strings.Fields(text), " "))
}

// Reset empties the line, for a command line closed by other means than its keys.
func (c *CommandLine) Reset() {
	c.line.clear()
	c.cursor, c.msg, c.view = 0, "", wheelView{}
}

// SetContext sets the place the command line is opened from, which decides where a command acts. The
// application sets it when it opens the line.
func (c *CommandLine) SetContext(ctx Context) { c.ctx = ctx }

// Query is the typed text.
func (c *CommandLine) Query() string { return c.line.String() }

// Paste puts pasted text into the line at its cursor, cleaned as a text line cleans it, and reports whether
// any of it was taken. The matches follow the text and the choice starts over.
func (c *CommandLine) Paste(text string) bool {
	if !c.line.insert(text) {
		return false
	}
	c.cursor, c.msg, c.view = 0, "", wheelView{}
	return true
}

// Matches are the commands that match the typed text in their order: those whose name or an alias is the text
// first, then those that begin with it, then those with a word that begins with it, then those that hold it
// inside a word; each group keeps the order of the commands. Case does not count. The empty line lists the
// commands that are not hidden. A text that begins with the word go or do and a blank limits the line to the
// commands of that kind, which match the rest of the text alike and list unhidden when it is empty; the
// commands of the other kind drop out, and a command without kind still matches the whole text.
func (c *CommandLine) Matches() []Command {
	var matches []Command
	for _, group := range rankCommands(c.commands, c.line.String()) {
		for _, i := range group {
			matches = append(matches, c.commands[i])
		}
	}
	return matches
}

// rankCommands are the indexes of the commands that match raw, in the four groups and by the rules of
// CommandLine.Matches: exact, begins with, a word begins with, holds inside a word. Empty text puts the unhidden
// commands into the first group.
func rankCommands(commands []Command, raw string) (groups [4][]int) {
	query := normalizeCommand(raw)
	var kind CommandKind
	rest := query
	// normalizeCommand drops a trailing blank, so the word and its blank are read off the raw text.
	if word, tail, ok := strings.Cut(strings.ToLower(strings.TrimLeftFunc(raw, unicode.IsSpace)), " "); ok && (word == string(CommandGo) || word == string(CommandDo)) {
		kind, rest = CommandKind(word), normalizeCommand(tail)
	}
	for i, cmd := range commands {
		if query == "" {
			if !cmd.Hidden {
				groups[0] = append(groups[0], i)
			}
			continue
		}
		q := query
		if cmd.Kind != CommandKindNone && kind != CommandKindNone {
			if cmd.Kind != kind {
				continue
			}
			q = rest
		}
		rank := len(groups)
		if q == "" {
			// "go " alone lists the unhidden commands of the kind.
			if !cmd.Hidden {
				groups[0] = append(groups[0], i)
			}
			continue
		}
		for _, n := range append([]string{cmd.Name}, cmd.Aliases...) {
			switch {
			case n == q:
				rank = min(rank, 0)
			case strings.HasPrefix(n, q):
				rank = min(rank, 1)
			case strings.Contains(n, " "+q):
				rank = min(rank, 2)
			case strings.Contains(n, q):
				rank = min(rank, 3)
			}
		}
		if rank < len(groups) {
			groups[rank] = append(groups[rank], i)
		}
	}
	return groups
}

// Update handles a key of the open command line. done reports that the line closes: with the zero Command for
// the back key, and with the chosen command for the enter key where it is available. An unknown or
// unavailable command keeps the line open with the typed text and says why. Every other key of a text line
// edits the typed text.
func (c *CommandLine) Update(msg tea.KeyPressMsg) (cmd Command, done bool) {
	matches := c.Matches()
	is := func(id ActionID) bool { return c.keys.Is(msg, id, InputText) }
	switch {
	case is(c.nav.Back):
		c.Reset()
		return Command{}, true
	case is(c.nav.Up) || is(c.nav.Prev):
		c.cursor, c.msg = wrap(c.cursor-1, max(len(matches), 1)), ""
		c.view.follow()
		return Command{}, false
	case is(c.nav.Down) || is(c.nav.Next):
		c.cursor, c.msg = wrap(c.cursor+1, max(len(matches), 1)), ""
		c.view.follow()
		return Command{}, false
	case is(c.nav.Enter):
		return c.run(matches)
	}
	if _, changed := c.line.edit(msg, false, c.keys); changed {
		c.cursor, c.msg, c.view = 0, "", wheelView{}
	}
	return Command{}, false
}

// Click is a click on a match or a key of the key line the command line drew, as the MouseMap of its targets
// reports it: a match is chosen and run as the enter key does, the enter key runs the chosen match, and the
// back key closes the line.
func (c *CommandLine) Click(r MouseResult) (cmd Command, done bool) {
	if !r.Handled {
		return Command{}, false
	}
	if r.Zone == ZoneOutside {
		if !c.outside {
			return Command{}, false
		}
		c.Reset()
		return Command{}, true
	}
	matches := c.Matches()
	if r.Zone != ZoneRows {
		switch r.Action {
		case c.nav.Back:
			c.Reset()
			return Command{}, true
		case c.nav.Enter:
			return c.run(matches)
		}
		return Command{}, false
	}
	for i, m := range matches {
		if m.Action == r.Action && m.Area == r.Area && m.Tab == r.Tab {
			c.cursor = i
			return c.run(matches)
		}
	}
	return Command{}, false
}

// Wheel scrolls the matches by the notches of the wheel, WheelTextLines a notch, stops at their ends and leaves
// the choice where it is. A standing message goes.
func (c *CommandLine) Wheel(steps int) {
	c.msg = ""
	c.view.wheel(len(c.Matches()), c.shown, steps)
}

// CanWheel reports whether Wheel(steps) would scroll.
func (c *CommandLine) CanWheel(steps int) bool { return c.view.can(len(c.Matches()), c.shown, steps) }

// scrollTo makes the match at the first one shown, as the wheel does.
func (c *CommandLine) scrollTo(at int) { c.view.to(at, len(c.Matches()), c.shown) }

// Hints are the keys of the open command line for a key line, for the input focus InputText.
func (c *CommandLine) Hints() []Hint {
	return []Hint{
		{Action: c.nav.Enter, Label: TextKeyEnter},
		{Action: c.nav.Back, Label: TextKeyBack, Kind: HintAlways},
	}
}

func (c *CommandLine) run(matches []Command) (Command, bool) {
	if len(matches) == 0 {
		c.msg = c.text.Lookup(TextCommandUnknown, normalizeCommand(c.line.String()))
		return Command{}, false
	}
	if c.view.reveal(min(c.cursor, len(matches)-1), c.shown) {
		return Command{}, false
	}
	cmd := matches[min(c.cursor, len(matches)-1)]
	if ok, reason := cmd.Available(c.ctx); !ok {
		c.msg = cmd.fullName() + ": " + reason
		return Command{}, false
	}
	c.Reset()
	return cmd.clone(), true
}

// View draws the command line with styles as a panel of width by height cells: the input line, the matches
// with name and description at the left and the key in force at the right, where at most twelve show and the
// list scrolls with the choice beside a scroll bar, and the message of a refusal. A command that
// does not act where the line was opened is dimmed. It returns one target per drawn match, counted from the
// top left of the panel.
func (c *CommandLine) View(styles Styles, width, height int) (string, []Target) {
	title := c.text.Lookup(TextCommandTitle)
	if width <= 0 || height <= 0 {
		return strings.Join(styles.Panel(title, "", nil, width, height, true), "\n"), nil
	}
	x0, y0, inner, room := 2, 1, width-3, height-2
	if width < 4 || height < 2 {
		// Without room for a frame the panel draws the lines alone.
		x0, y0, inner, room = 0, 0, width, height
	}
	lines, targets := c.content(styles, inner, room)
	box, closing := styles.windowPanel(PanelSpec{Title: title, Lines: lines, Width: width, Height: height, Focused: true, flush: true}, c.nav.Back)
	if height < 2 {
		closing = nil
	}
	return strings.Join(box, "\n"), append(OffsetTargets(targets, x0, y0), closing...)
}

// Overlay draws the command line with styles over screen, the drawn screen of width by height cells: the
// screen dimmed and the line in its frame at the top of room, the part of the screen it may cover, centred
// across it, with the content of View and the key line under it. The box is as high as its content and at
// most room is. The targets are the line's alone. ok is false where room is too small for the frame, the
// input line, one match and the key line, or for the message that belongs to them; the
// application then draws View in the workspace and Hints in the action bar.
func (c *CommandLine) Overlay(styles Styles, screen string, width, height int, room Rect) (view string, targets []Target, ok bool) {
	inner := min(dialogMaxInner, room.Width-8)
	// Frame, input line, the blank under it, one match, the blank above the key line and the key line.
	textRoom := room.Height - 2 - 2
	if inner < dialogMinInner || textRoom < 3 {
		return "", nil, false
	}
	lines, ts := c.content(styles, inner+1, textRoom)
	keyLine, kt := styles.keyLines(c.keys.Hints(c.Hints(), InputText, c.text), inner, true)
	ts = append(ts, OffsetTargets(kt, 0, len(lines))...)
	lines = append(lines, keyLine...)
	box, closing := styles.windowPanel(PanelSpec{Title: c.text.Lookup(TextCommandTitle), Lines: lines, Width: inner + 4, Height: len(lines) + 2, Focused: true, flush: true}, c.nav.Back)
	ts = append(ts, OffsetTargets(closing, -2, -1)...)
	if len(box) > room.Height {
		return "", nil, false
	}
	left := room.X + (room.Width-inner-4)/2
	ts = withOutside(c.outside, c, OffsetTargets(ts, left+2, room.Y+1), width, height, Rect{X: left, Y: room.Y, Width: inner + 4, Height: len(box)})
	return overlay(screen, box, width, height, room.Y, left, styles), ts, true
}

// content is the lines inside the frame: the input line, the matches that fit in room lines and the message of a
// refusal, with one target per drawn match, counted from the top left of the lines. The last of the width cells is
// for the scroll bar.
func (c *CommandLine) content(styles Styles, width, room int) ([]string, []Target) {
	inner := max(width-1, 1)
	matches := c.Matches()
	// The frame and the line of the bar are the first to go: the input, the blank and one match stay.
	search := searchHeight(room, room >= 4)
	lines := styles.searchBar(c.text, &c.line, inner, true, search)
	lines = append(lines, "")
	var msg []string
	if c.msg != "" {
		msg = strings.Split(styles.Message(MessageError, c.text.Lookup(TextError, c.msg), inner), "\n")
	}
	var targets []Target
	switch {
	case len(matches) == 0 && c.msg != "":
	case len(matches) == 0:
		lines = append(lines, styles.Render(StyleHint, styles.Truncate(Escape(c.text.Lookup(TextCommandNoMatch)), inner)))
	default:
		avail := max(room-len(lines)-len(msg), 1)
		rows := min(avail, maxCommandRows, len(matches))
		c.shown = rows
		cursor := min(c.cursor, len(matches)-1)
		start := c.view.place(len(matches), rows, cursor-rows/2)
		end := min(start+rows, len(matches))
		keyW, nameW, iconW, kindW := 0, 0, c.iconWidth(styles), c.kindWidth()
		for _, m := range matches[start:end] {
			keyW = max(keyW, lipgloss.Width(c.keyLabel(m)))
			nameW = max(nameW, lipgloss.Width(m.Name))
		}
		for i := start; i < end; i++ {
			targets = append(targets, Target{Rect: Rect{Y: len(lines), Width: inner, Height: 1},
				Zone: ZoneRows, Action: matches[i].Action, Area: matches[i].Area, Tab: matches[i].Tab, noTip: true})
			lines = append(lines, c.row(styles, matches[i], i == cursor, nameW, keyW, iconW, kindW, inner))
		}
		bar := scrollbar{part: c, at: start, shown: rows, total: len(matches)}
		lines, targets = styles.scrollBar(lines, targets, bar, width-1, len(lines)-rows, rows, ZoneRows)
	}
	lines = append(lines, msg...)
	var kept []Target
	if t := styles.searchTarget(&c.line, 0, 0, inner, search); t.Rect.Width > 0 {
		targets = append(targets, t)
	}
	for _, t := range targets {
		if t.Rect.Y < room {
			kept = append(kept, t)
		}
	}
	return lines, kept
}

// keyLabel is the key column of a command: the keys of its action in force, or the one key it names.
func (c *CommandLine) keyLabel(cmd Command) string { return commandKeyLabel(c.keys, cmd) }

func commandKeyLabel(keys *Keymap, cmd Command) string {
	if cmd.Key == 0 {
		return Escape(keys.Label(cmd.Action))
	}
	if !keys.named(cmd.Action) {
		return ""
	}
	// A replaced key takes the place of the single default key, and an extra key goes after the defaults, so
	// the position of a default key holds under every binding.
	return Escape(keys.KeyNameLabel(keys.bound[keys.index[cmd.Action]][cmd.Key-1]))
}

// fullName is the name of cmd with the word of its kind before it.
func (cmd Command) fullName() string {
	if cmd.Kind != CommandKindNone {
		return string(cmd.Kind) + " " + cmd.Name
	}
	return cmd.Name
}

func (cmd Command) clone() Command {
	cmd.Aliases = append([]string(nil), cmd.Aliases...)
	cmd.DescriptionArgs = append([]any(nil), cmd.DescriptionArgs...)
	return cmd
}

// iconWidth is the width of the icon column: the widest icon of any command, so the column does not change
// with the filter, or 0 in an ASCII terminal and where no command has an icon.
func (c *CommandLine) iconWidth(styles Styles) int {
	w := 0
	for _, cmd := range c.commands {
		w = max(w, lipgloss.Width(styles.iconOr(cmd.IconName, cmd.Icon)))
	}
	return w
}

// kindWidth is the width of the kind column, prefix and blank: that of the longest kind word of any command,
// so the column does not change with the filter, or 0 where no command has a kind. Unlike the icon it stays in
// an ASCII terminal, the words are plain letters.
func (c *CommandLine) kindWidth() int {
	for _, cmd := range c.commands {
		if cmd.Kind != CommandKindNone {
			return len(CommandGo) + 1
		}
	}
	return 0
}

func (c *CommandLine) row(styles Styles, cmd Command, chosen bool, nameW, keyW, iconW, kindW, width int) string {
	key := c.keyLabel(cmd)
	key = strings.Repeat(" ", keyW-lipgloss.Width(key)) + key
	avail := max(width-2-keyW-1, 1)
	desc := Escape(c.text.Lookup(cmd.Description, cmd.DescriptionArgs...))
	left := cmd.Name + strings.Repeat(" ", nameW-lipgloss.Width(cmd.Name)) + "  " + desc
	icon := ""
	if iconW > 0 {
		icon = Pad(styles.iconOr(cmd.IconName, cmd.Icon), iconW+1)
	}
	// The prefix stands out like the key column, so it is styled apart from the part that is dimmed or cut.
	kind := ""
	if kindW > 0 {
		kind = styles.Render(StyleHint, Pad(string(cmd.Kind), kindW))
	}
	ok, _ := cmd.Available(c.ctx)
	if kindW == 0 {
		// Without a kind column the row is drawn as one piece, as it always was.
		left = Pad(styles.Truncate(icon+left, avail), avail)
		if !ok {
			left = styles.Render(StyleHint, left)
		}
		return styles.Row(left+" "+styles.Render(StyleHint, key), width, chosen)
	}
	room := max(avail-lipgloss.Width(icon)-kindW, 1)
	left = Pad(styles.Truncate(left, room), room)
	if !ok {
		icon, left = styles.Render(StyleHint, icon), styles.Render(StyleHint, left)
	}
	return styles.Row(icon+kind+left+" "+styles.Render(StyleHint, key), width, chosen)
}
