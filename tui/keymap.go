package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// KeyLevel is the set of actions that can be pressed in the same place.
type KeyLevel string

// The levels of a key table. The main levels share one key space: a key means one thing everywhere, except
// that an action tied to pages (Action.Pages) may share it with an action of another page. LevelConfirm
// and LevelHelp are overlays whose keys may repeat a key of the main levels, because a question or the help
// overlay shows what they mean.
const (
	LevelGlobal  KeyLevel = "global"
	LevelLetter  KeyLevel = "letter"
	LevelCtrl    KeyLevel = "ctrl"
	LevelMove    KeyLevel = "move"
	LevelVim     KeyLevel = "vim"
	LevelConfirm KeyLevel = "confirm"
	LevelHelp    KeyLevel = "help"
)

func (l KeyLevel) known() bool {
	switch l {
	case LevelGlobal, LevelLetter, LevelCtrl, LevelMove, LevelVim, LevelConfirm, LevelHelp:
		return true
	}
	return false
}

func (l KeyLevel) overlay() bool { return l == LevelConfirm || l == LevelHelp }

// Rebinding says how a user may change the keys of an action. The zero value keeps them fixed.
type Rebinding uint8

const (
	// RebindNone keeps the default keys.
	RebindNone Rebinding = iota
	// RebindReplace lets one key take the place of the single default key.
	RebindReplace
	// RebindExtra keeps the default keys and lets one more key join them, a key that also works where
	// text is typed.
	RebindExtra
)

// InputFocus says what the screen does with a key press right now. The zero value is InputText, where
// every key that types text is text, so a screen that forgets to say otherwise loses no typed character.
type InputFocus uint8

const (
	// InputText reads typed text: a key that types a character never triggers an action.
	InputText InputFocus = iota
	// InputNavigation reads no text: every key of the table acts.
	InputNavigation
	// InputKeyCapture takes the next key as a new binding: only ctrl+c and esc keep their action.
	InputKeyCapture
	// InputNativeTerminal passes every key on to an embedded terminal: no key acts.
	InputNativeTerminal
)

// Action is one entry of a key table. Keys are named as KeyName names a key press: "f2", "ctrl+l", "?",
// "space", "shift+tab".
type Action struct {
	// ID is stable and untranslated. Texts name its keys by the placeholder "{ID}".
	ID          ActionID
	Level       KeyLevel
	DefaultKeys []string
	// Help is the short name of the action, a catalog text of a word or two such as "save" or "lock or
	// unlock". It is not the sentence that explains the action, see Explain.
	Help TextID
	// Explain is the optional catalog text of one sentence that says what the action does. Empty means the
	// action overview shows the short name only. It must differ from Help and Group.
	Explain TextID
	// Group is the optional catalog text that names the group of the action in the action overview. Empty means
	// the group by page: TextHelpKeysScreen for an action with Pages, TextHelpKeysAll for one without. It
	// must differ from Help and Explain.
	Group TextID
	// IconName is an icon of Styles.WithIcons drawn before the name of the action in
	// the action bar and in a context menu; empty or unknown shows none. A second way without one takes that of its
	// first.
	IconName IconName
	Rebind   Rebinding
	// SecondWayOf names the action that does the same with keys no terminal or multiplexer takes. Only
	// such a second way may hold a key that terminals, multiplexers or text lines take for themselves.
	SecondWayOf ActionID
	// Pages ties the action to the pages of the application it acts on, names the application chooses; none
	// means every page. A name is not empty and is listed once. Two actions may share a key if both have
	// pages and no page is in both lists.
	Pages []string
}

// Keymap is the key table of one TUI: every action with its level, keys and help, and the keys bound
// now. Screens ask for an action, never for a key name. Bind changes the keys in force; it must not run
// concurrently with another method of the same Keymap. A Keymap from NewKeymap sees only the actions
// without a page; Page returns the view of one page.
type Keymap struct {
	*keyState
	page string
}

// keyState is the state a Keymap and its page views share.
type keyState struct {
	copied string // see KeepCopy
	// fieldCopy is what a text field copied and the application has not taken yet, see TakeCopy.
	fieldCopy   string
	fieldCopied bool
	actions     []Action
	index       map[ActionID]int
	bound       [][]string
	charset     CharsetMode
}

// Page returns a view of the same table for page: Match, Is, Hints and every component that takes a *Keymap
// let the keys of the actions without a page and those of page act, and no others. Label, KeyLabel, Labels
// and the parts that only name an action (the placeholders of texts and help pages, the actions of commands
// and of the lists of the action overview) cover the whole table. The view
// shares the table and the bound keys, so a Bind through either shows in both. Keys, Actions, Bind,
// Resolve and CheckBinding work on the whole table in every view. Page always starts from the whole table,
// not from the page of k.
func (k *Keymap) Page(page string) *Keymap { return &Keymap{k.keyState, page} }

// visible reports whether the action at i is one this view sees.
func (k *Keymap) visible(i int) bool {
	p := k.actions[i].Pages
	return len(p) == 0 || slices.Contains(p, k.page)
}

// samePlace reports whether two actions could be pressed in the same place, if they have a key in common:
// a page keeps its keys apart from the other pages, and an action without pages meets every page.
func samePlace(a, b Action) bool {
	return len(a.Pages) == 0 || len(b.Pages) == 0 || slices.ContainsFunc(a.Pages, func(p string) bool { return slices.Contains(b.Pages, p) })
}

// NewKeymap checks the table and binds the default keys. charset selects how Label spells the arrow keys. It
// rejects an action without a valid placeholder ID, level, key or help text, an ID or a key listed twice, a
// key that two actions of the main levels or of one overlay level share unless both have pages and no page
// is in both, a key that terminals, multiplexers or text lines take for themselves unless the action is the second
// way of another, a key of a standard action held by any other action of the main levels, an explanation or
// group that repeats the help text, and a rebindable action whose default key breaks the rules of a binding.
func NewKeymap(actions []Action, charset CharsetMode) (*Keymap, error) {
	if len(actions) == 0 {
		return nil, errors.New("the key table holds no action")
	}
	k := &Keymap{keyState: &keyState{index: map[ActionID]int{}, charset: charset}}
	var errs []error
	for _, a := range yieldCtrlSpace(actions) {
		a.DefaultKeys = slices.Clone(a.DefaultKeys)
		a.Pages = slices.Clone(a.Pages)
		if !isPlaceholderName(string(a.ID)) {
			errs = append(errs, fmt.Errorf("action %q: an ID starts with a-z and holds only a-z, 0-9, '.', '_' and '-'", a.ID))
			continue
		}
		if _, dup := k.index[a.ID]; dup {
			errs = append(errs, fmt.Errorf("action %q is listed twice", a.ID))
			continue
		}
		k.index[a.ID] = len(k.actions)
		k.actions = append(k.actions, a)
	}
	for _, a := range k.actions {
		errs = append(errs, k.actionErrors(a)...)
	}
	errs = append(errs, k.collisionErrors()...)
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	k.bindDefaults()
	return k, nil
}

func (k *Keymap) actionErrors(a Action) []error {
	var errs []error
	fail := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("action %q: "+format, append([]any{a.ID}, args...)...))
	}
	if !a.Level.known() {
		fail("unknown level %q", a.Level)
	}
	if a.Help == "" {
		fail("no help text")
	}
	if a.Explain != "" && a.Explain == a.Help {
		fail("the explanation is the help text; Help is the short name, Explain the sentence")
	}
	if a.Group != "" && (a.Group == a.Help || a.Group == a.Explain) {
		fail("the group is the help or explanation text")
	}
	for i, page := range a.Pages {
		switch {
		case page == "":
			fail("a page name is empty; an action without pages acts on every page")
		case slices.Contains(a.Pages[:i], page):
			fail("page %q is listed twice", page)
		}
	}
	if len(a.DefaultKeys) == 0 {
		fail("no default key")
	}
	for i, key := range a.DefaultKeys {
		switch {
		case key == "" || key != normalizeKey(key) || strings.ContainsAny(key, " \t\r\n"):
			fail("key %q is not a key name; names are lower case except single characters, and a space is \"space\"", key)
		case slices.Contains(a.DefaultKeys[:i], key):
			fail("key %q is listed twice", key)
		case neverKeys[key] != "":
			fail("key %q %s", key, neverKeys[key])
		case reservedKeys[key] != "" && reservedKeys[key] != a.ID && typingKeys[key] != a.ID && reservedKeys[key] != a.SecondWayOf && !a.Level.overlay():
			fail("key %q is reserved for the standard action %q", key, reservedKeys[key])
		case takenKeys[key] != "" && a.SecondWayOf == "" && typingKeys[key] != a.ID && reservedKeys[key] != a.ID:
			fail("key %q %s; only a second way of another action may hold it", key, takenKeys[key])
		}
	}
	if a.SecondWayOf != "" {
		first, ok := k.index[a.SecondWayOf]
		switch {
		case !ok || a.SecondWayOf == a.ID:
			fail("is the second way of %q, which is no other action of the table", a.SecondWayOf)
		case k.actions[first].SecondWayOf != "":
			fail("is the second way of %q, which is a second way itself", a.SecondWayOf)
		}
	}
	switch a.Rebind {
	case RebindNone, RebindExtra:
	case RebindReplace:
		if len(a.DefaultKeys) != 1 {
			fail("a replaceable action has exactly one default key")
		} else if _, err := checkKeyRules(a, a.DefaultKeys[0]); err != nil {
			fail("default %v", err)
		}
	default:
		fail("unknown rebinding %d", a.Rebind)
	}
	return errs
}

// collisionErrors reports every key two actions share where both could be pressed at once.
func (k *Keymap) collisionErrors() []error {
	var errs []error
	// The main levels share one space; each overlay level has its own.
	type space struct {
		level KeyLevel
		key   string
	}
	seen := map[space][]Action{}
	for _, a := range k.actions {
		level := KeyLevel("")
		if a.Level.overlay() {
			level = a.Level
		}
		for _, key := range a.DefaultKeys {
			at := space{level, key}
			clash := slices.IndexFunc(seen[at], func(b Action) bool {
				copies := key == copyKey && (a.ID == ActionEditorCopy && b.ID == ActionForceQuit ||
					a.ID == ActionForceQuit && b.ID == ActionEditorCopy)
				return !copies && b.ID != a.ID && a.SecondWayOf != b.ID && b.SecondWayOf != a.ID && samePlace(a, b)
			})
			if clash >= 0 {
				errs = append(errs, fmt.Errorf("actions %q and %q share the key %q", seen[at][clash].ID, a.ID, key))
				continue
			}
			seen[at] = append(seen[at], a)
		}
	}
	return errs
}

func (k *Keymap) bindDefaults() {
	k.bound = make([][]string, len(k.actions))
	for i, a := range k.actions {
		k.bound[i] = slices.Clone(a.DefaultKeys)
	}
}

// KeepCopy remembers text as the text copied last in the application, which Copied returns to a part that
// asks for a text to paste. An Editor calls it for what it copies and cuts; the application calls it for what
// it copies by other means, such as a TextSelection. Never give it text of a masked field or section. Every
// view of the table shares it.
func (k *Keymap) KeepCopy(text string) { k.copied = text }

// Copied returns the text KeepCopy took last, empty before the first.
func (k *Keymap) Copied() string {
	if k == nil {
		return ""
	}
	return k.copied
}

// TakeCopy returns the text a text field copied or cut since the last call, and true once for it. The
// application calls it after it handed a key to a part and hands the text to the clipboard; without that,
// what a field copies stays within the application. An Editor reports its copies in EditorResult instead, the
// fields of its search included. A masked field copies nothing.
func (k *Keymap) TakeCopy() (string, bool) {
	text, ok := k.fieldCopy, k.fieldCopied
	k.fieldCopy, k.fieldCopied = "", false
	return text, ok
}

// copyField keeps what a text field copied.
func (k *Keymap) copyField(text string) {
	if k != nil {
		k.KeepCopy(text)
		k.fieldCopy, k.fieldCopied = text, true
	}
}

// Actions returns a copy of the table in its order.
func (k *Keymap) Actions() []Action {
	out := slices.Clone(k.actions)
	for i := range out {
		out[i].DefaultKeys = slices.Clone(out[i].DefaultKeys)
		out[i].Pages = slices.Clone(out[i].Pages)
	}
	return out
}

// SecondWays returns the actions whose SecondWayOf is id, in table order; an empty id has none.
func (k *Keymap) SecondWays(id ActionID) []ActionID {
	var ids []ActionID
	for _, a := range k.actions {
		if id != "" && a.SecondWayOf == id {
			ids = append(ids, a.ID)
		}
	}
	return ids
}

// firstWay is the action a second way stands for, else id.
func (k *Keymap) firstWay(id ActionID) ActionID {
	if k == nil {
		return id
	}
	if i, ok := k.index[id]; ok && k.actions[i].SecondWayOf != "" {
		return k.actions[i].SecondWayOf
	}
	return id
}

// iconName is the icon of id, else of the action it is a second way of.
func (k *Keymap) iconName(id ActionID) IconName {
	i, ok := k.index[id]
	if !ok {
		return ""
	}
	if name := k.actions[i].IconName; name != "" || k.actions[i].SecondWayOf == "" {
		return name
	}
	return k.iconName(k.actions[i].SecondWayOf)
}

// actionIcon is the icon drawn before the name of the action id of keys, the one place every part that names an
// action asks; empty where no icon shows.
func (s Styles) actionIcon(keys *Keymap, id ActionID) string {
	return quietIcon(s.Icon(keys.iconName(id)))
}

// ways are id and its second ways.
func (k *Keymap) ways(id ActionID) []ActionID { return append([]ActionID{id}, k.SecondWays(id)...) }

// namedWays are the ways of id in the order their keys are named: the action overview is named by ctrl+space first.
func (k *Keymap) namedWays(id ActionID) []ActionID {
	ids := k.ways(id)
	if at := slices.Index(ids, ActionActionsCtrlSpace); id == ActionActions && at > 0 {
		ids = slices.Insert(slices.Delete(ids, at, at+1), 0, ActionActionsCtrlSpace)
	}
	return ids
}

// wayUnder is the first of the ways of id with a key that acts under focus, such as f4 for the action overview in a
// text field where k types a character; false where none has one. Only ways this view sees count, because the
// result is shown as a key that acts.
func (k *Keymap) wayUnder(id ActionID, focus InputFocus) (ActionID, bool) {
	if k == nil {
		return "", false
	}
	for _, w := range k.ways(id) {
		if !k.known(w) {
			continue
		}
		if label, ok := k.ownLabel(w, focus); ok && label != "" {
			return w, true
		}
	}
	return "", false
}

// Keys returns a copy of the key names bound to an action now, in binding order. An unknown action has none.
func (k *Keymap) Keys(id ActionID) []string {
	i, ok := k.index[id]
	if !ok {
		return nil
	}
	return slices.Clone(k.bound[i])
}

// Bind makes overrides the keys in force: each entry is the key of a RebindReplace action or the extra
// key of a RebindExtra action, and every action left out keeps its default keys. Bind checks the whole
// set first and changes nothing if one entry breaks a rule or two collide.
func (k *Keymap) Bind(overrides map[ActionID]string) error {
	usable, errs := k.Resolve(overrides)
	if len(errs) > 0 {
		joined := make([]error, len(errs))
		for i, err := range errs {
			joined[i] = err
		}
		return errors.Join(joined...)
	}
	k.bindDefaults()
	for id, key := range usable {
		i := k.index[id]
		k.bound[i] = effectiveKeys(k.actions[i], key, true)
	}
	if i, ok := k.index[ActionRename]; ok && usable[ActionSave] == formerSaveKey {
		k.bound[i] = slices.DeleteFunc(k.bound[i], func(key string) bool { return key == formerSaveKey })
	}
	return nil
}

// KeyName names a key press as a key table names it. The shifted F1 to F8 that xterm-like terminals send
// are F13 to F20, the names a binding stores for them.
func KeyName(msg tea.KeyPressMsg) string {
	// The NUL byte of ctrl+space is also spelled ctrl+@.
	if msg.Code == '@' && msg.Mod == tea.ModCtrl {
		return ctrlSpaceKey
	}
	if msg.Mod&^tea.ModAlt == tea.ModShift && msg.Code >= tea.KeyF1 && msg.Code <= tea.KeyF8 {
		msg.Code += tea.KeyF13 - tea.KeyF1
		msg.Mod &^= tea.ModShift
	}
	return msg.String()
}

// Match returns the action a key press triggers under focus. The overlay levels named in overlays, in
// their order, come before the main levels, so a question's answers and the help overlay's keys win
// there; other levels in overlays are ignored.
func (k *Keymap) Match(msg tea.KeyPressMsg, focus InputFocus, overlays ...KeyLevel) (ActionID, bool) {
	name := KeyName(msg)
	if !k.reachable(msg, name, focus) {
		return "", false
	}
	for _, level := range overlays {
		if !level.overlay() {
			continue
		}
		if id, ok := k.find(name, focus, func(l KeyLevel) bool { return l == level }); ok {
			return id, true
		}
	}
	return k.find(name, focus, func(l KeyLevel) bool { return !l.overlay() })
}

// Is reports whether the key press triggers the action id under focus, whatever its level. An unknown
// action never matches.
func (k *Keymap) Is(msg tea.KeyPressMsg, id ActionID, focus InputFocus) bool {
	i, ok := k.index[id]
	name := KeyName(msg)
	return ok && k.visible(i) && k.reachable(msg, name, focus) && slices.Contains(k.keysUnder(i, focus), name)
}

// reachable reports whether a key press can trigger any action under focus.
func (k *Keymap) reachable(msg tea.KeyPressMsg, name string, focus InputFocus) bool {
	switch focus {
	case InputNavigation:
		return true
	case InputText:
		return msg.Text == "" && !isTextKey(name)
	case InputKeyCapture:
		return captureExits[name]
	}
	return false
}

func (k *Keymap) find(name string, focus InputFocus, level func(KeyLevel) bool) (ActionID, bool) {
	for i, a := range k.actions {
		// The editor asks for its copy key with Is; whoever matches the key alone is asking to quit.
		if name == copyKey && a.ID == ActionEditorCopy {
			continue
		}
		if level(a.Level) && k.visible(i) && slices.Contains(k.keysUnder(i, focus), name) {
			return a.ID, true
		}
	}
	return "", false
}

// keysUnder are the bound keys of the action at i that act under focus.
func (k *Keymap) keysUnder(i int, focus InputFocus) []string {
	switch focus {
	case InputNavigation:
		return k.bound[i]
	case InputText:
		// delete removes a character where text is typed, so it never deletes an item there.
		deletes := k.firstWay(k.actions[i].ID) == ActionDelete
		// Nothing quits where text is typed: this is the one place of that rule.
		quits := k.firstWay(k.actions[i].ID) == ActionForceQuit
		return slices.DeleteFunc(slices.Clone(k.bound[i]), func(key string) bool {
			return isTextKey(key) || deletes && key == textDeleteKey || quits && key == copyKey
		})
	case InputKeyCapture:
		if k.actions[i].Level != LevelGlobal {
			return nil
		}
		return slices.DeleteFunc(slices.Clone(k.bound[i]), func(key string) bool { return !captureExits[key] })
	}
	return nil
}

// Label is how a footer names the keys of an action in force where nothing is typed, joined by "/":
// function keys capitalised, arrows as glyphs (as words in ASCII), a run of three or more digits as a
// range, an extra key last. The action may belong to any page; an unknown action has the empty label.
func (k *Keymap) Label(id ActionID) string {
	label, _ := k.labelUnder(id, InputNavigation)
	return label
}

// KeyLabel is Label for a Translator; it reports false for an unknown action.
func (k *Keymap) KeyLabel(id ActionID) (string, bool) { return k.labelUnder(id, InputNavigation) }

// Labels returns the labels of the keys that act under focus, for a key line of a screen in that focus:
// on a text line an action shows only the keys that work there. The result follows later bindings.
func (k *Keymap) Labels(focus InputFocus) KeyLabels { return focusLabels{k, focus} }

type focusLabels struct {
	k     *Keymap
	focus InputFocus
}

func (f focusLabels) KeyLabel(id ActionID) (string, bool) { return f.k.labelUnder(id, f.focus) }

// labelUnder names the keys of id whatever page the view is on: an action is named by its ID, so a text, a help
// page or a command can show the key of an action another page holds. Keys act per view; naming does not. The action
// overview is named by the key of its way on ctrl+space where that way has one.
func (k *Keymap) labelUnder(id ActionID, focus InputFocus) (string, bool) {
	if id == ActionActions && slices.Contains(k.SecondWays(id), ActionActionsCtrlSpace) && k.known(ActionActionsCtrlSpace) {
		if label, ok := k.ownLabel(ActionActionsCtrlSpace, focus); ok && label != "" {
			return label, true
		}
	}
	return k.ownLabel(id, focus)
}

// ownLabel names the keys bound to id itself.
func (k *Keymap) ownLabel(id ActionID, focus InputFocus) (string, bool) {
	i, ok := k.index[id]
	if !ok {
		return "", false
	}
	keys := k.keysUnder(i, focus)
	if len(keys) > 2 && digitRun(keys) {
		return keys[0] + "-" + keys[len(keys)-1], true
	}
	names := make([]string, len(keys))
	for j, key := range keys {
		names[j] = k.KeyNameLabel(key)
	}
	return strings.Join(names, "/"), true
}

// KeyNameLabel is how a footer spells one key name, by the rules of Label: a function key capitalised, an
// arrow as a glyph (as a word in ASCII), any other name as it is.
func (k *Keymap) KeyNameLabel(key string) string {
	if n, ok := functionKey(key); ok {
		return fmt.Sprintf("F%d", n)
	}
	if glyph, ok := arrowGlyphs[key]; ok && k.charset == CharsetUnicode {
		return glyph
	}
	return key
}

// digitRun reports whether keys are the single digits n, n+1, n+2 and so on.
func digitRun(keys []string) bool {
	for i, key := range keys {
		if len(key) != 1 || key[0] < '0' || key[0] > '9' || key[0] != keys[0][0]+byte(i) {
			return false
		}
	}
	return true
}

// isTextKey reports whether a key name types text where text is read.
func isTextKey(name string) bool { return name == spaceKey || len([]rune(name)) == 1 }
