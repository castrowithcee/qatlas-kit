package tui

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
)

const spaceKey = "space"

// ctrlSpaceKey opens the action overview, see ActionActionsCtrlSpace. It is not in reservedKeys, so a table with an
// action of its own on it stays valid, see yieldCtrlSpace.
const ctrlSpaceKey = "ctrl+space"

// copyKey copies what is selected. Without a selection it force quits, but never where text is typed.
const copyKey = "ctrl+c"

// selectAllKey selects all of the text, and in a field it stays a key of the field.
const selectAllKey = "ctrl+a"

// pasteKey asks the application for a text to paste; a field inserts the text copied last itself.
const pasteKey = "ctrl+v"

// cutKey, undoKey and redoKey are the other keys of desktop editing that text fields hold.
const (
	cutKey  = "ctrl+x"
	undoKey = "ctrl+z"
	redoKey = "ctrl+y"
)

// isDesktopKey reports whether name is one of the keys of desktop editing: select all, copy, cut, paste, undo
// and redo.
func isDesktopKey(name string) bool {
	switch name {
	case selectAllKey, copyKey, cutKey, pasteKey, undoKey, redoKey:
		return true
	}
	return false
}

// typingKeys are the keys of desktop editing that an action of the editor holds as its own, although the
// terminal, a multiplexer or ActionForceQuit claim them elsewhere.
var typingKeys = map[string]ActionID{selectAllKey: ActionEditorSelectAll, copyKey: ActionEditorCopy, "ctrl+z": ActionEditorUndo}

// takenKeys are the keys terminals, multiplexers and text lines take for themselves in their default
// setup, with the reason. No action holds one unless it is the second way of another.
var takenKeys = func() map[string]string {
	m := map[string]string{}
	add := func(reason string, keys ...string) {
		for _, k := range keys {
			m[k] = reason
		}
	}
	add("stops or resumes the output of the terminal", "ctrl+q")
	add("suspends the process", "ctrl+z")
	add("is the tmux prefix", "ctrl+b")
	add("is the GNU screen prefix", "ctrl+a")
	add("switches a zellij mode", "ctrl+g", "ctrl+n", "ctrl+o", "ctrl+p", "ctrl+t")
	add("is taken by the VS Code terminal", "ctrl+f", "ctrl+k")
	add("is the same as tab, enter or backspace", "ctrl+i", "ctrl+m", "ctrl+h")
	add("is taken by many terminals", "f5", "f10", "f11", "f12")
	add("is a zellij action", "alt+f", "alt+n", "alt+i", "alt+o", "alt+p", "alt+h", "alt+j", "alt+k", "alt+l",
		"alt+left", "alt+right", "alt+up", "alt+down", "alt+[", "alt+]", "alt+=", "alt+-", "alt++")
	add("is no meta key on macOS and taken by GNOME Terminal",
		"alt+0", "alt+1", "alt+2", "alt+3", "alt+4", "alt+5", "alt+6", "alt+7", "alt+8", "alt+9")
	add("edits text in a text line", "ctrl+e", "ctrl+w", "ctrl+u", "ctrl+d", "alt+b", "alt+d", "ctrl+left",
		"ctrl+right", "backspace", "delete", "alt+backspace", "alt+delete")
	add("sends the text of a text area", textAreaSend)
	return m
}()

// neverKeys are the keys no action may hold, not even as the second way of another and on an overlay level.
// They are not in takenKeys, which allows a second way, and no option lifts them.
var neverKeys = map[string]string{
	"f1": "is reserved by IDEs and terminal applications for their own help, so no action may hold it",
}

// reservedKeys maps each key of a standard action to the ID of that action, its only owner. The map comes
// from StandardActions, so the keys have one source.
var reservedKeys = func() map[string]ActionID {
	m := map[string]ActionID{}
	for _, a := range StandardActions() {
		for _, key := range a.DefaultKeys {
			if key == ctrlSpaceKey {
				continue
			}
			m[key] = a.ID
		}
	}
	return m
}()

// formerSaveKey was the default of ActionSave and is one of ActionRename now. A user may have bound it to save,
// which then keeps it, and rename acts on its other key.
const formerSaveKey = "f2"

// textDeleteKey removes the character behind the cursor where text is typed.
const textDeleteKey = "delete"

// keepsFormerKey reports whether key may be bound to id although it is a standard key of another action.
func keepsFormerKey(id ActionID, key string) bool { return id == ActionSave && key == formerSaveKey }

// textAreaSend sends the text of a multi-line field, where enter adds a line break. Many terminals report it
// as enter, so a field that sends with it always offers a second way.
const textAreaSend = "ctrl+enter"

// sendsText reports whether a key press is the key that sends the text of a multi-line field.
func sendsText(msg tea.KeyPressMsg) bool { return KeyName(msg) == textAreaSend }

// lineEdit is what a key does in a one-line text field.
type lineEdit int

const (
	editLeft lineEdit = iota + 1
	editRight
	editWordLeft
	editWordRight
	editStart
	editEnd
	editDeleteLeft
	editDeleteRight
	editDeleteWordLeft
	editDeleteWordRight
	editDeleteToStart
	editDeleteToEnd
)

// lineEdits is the fixed table of the keys that edit a one-line text field. The keys that move the cursor by
// a character or to an end of the line are also actions of some screens, which are asked first. Every other
// key in it is in takenKeys, so no action can hold it.
var lineEdits = func() map[string]lineEdit {
	m := map[string]lineEdit{}
	add := func(op lineEdit, keys ...string) {
		for _, k := range keys {
			m[k] = op
		}
	}
	add(editLeft, "left", "ctrl+b")
	add(editRight, "right", "ctrl+f")
	add(editWordLeft, "ctrl+left", "alt+left", "alt+b")
	add(editWordRight, "ctrl+right", "alt+right", "alt+f")
	add(editStart, "home")
	add(editEnd, "end", "ctrl+e")
	add(editDeleteLeft, "backspace", "ctrl+h")
	add(editDeleteRight, "delete", "ctrl+d")
	add(editDeleteWordLeft, "ctrl+w", "alt+backspace")
	add(editDeleteWordRight, "alt+d", "alt+delete")
	add(editDeleteToStart, "ctrl+u")
	add(editDeleteToEnd, "ctrl+k")
	return m
}()

// lineSelects are the keys that select from the cursor to where the move leads.
var lineSelects = map[string]lineEdit{
	"shift+left": editLeft, "shift+right": editRight, "shift+home": editStart, "shift+end": editEnd,
	"ctrl+shift+left": editWordLeft, "ctrl+shift+right": editWordRight,
}

// lineEditOf returns the edit a key press makes in a text field, if it is one.
func lineEditOf(msg tea.KeyPressMsg) (lineEdit, bool) {
	op, ok := lineEdits[KeyName(msg)]
	return op, ok
}

// editorMove is where a key takes the cursor of an editor.
type editorMove int

const (
	moveLeft editorMove = iota + 1
	moveRight
	moveWordLeft
	moveWordRight
	moveUp
	moveDown
	movePageUp
	movePageDown
	moveLineStart
	moveLineEnd
	moveTextStart
	moveTextEnd
)

// editorKey is what a fixed key does in an editor: it moves the cursor, and with extend selects on the way,
// deletes up to where the move leads, or breaks the line.
type editorKey struct {
	move                    editorMove
	extend, delete, newLine bool
}

// editorKeys is the fixed table of the keys of an editor: those of a text line and the ones a text of many
// lines adds. The editor reads the actions of its key table first.
var editorKeys = func() map[string]editorKey {
	m := map[string]editorKey{}
	for k, move := range map[string]editorMove{
		"left": moveLeft, "right": moveRight, "ctrl+left": moveWordLeft, "ctrl+right": moveWordRight,
		"up": moveUp, "down": moveDown, "pgup": movePageUp, "pgdown": movePageDown,
		"home": moveLineStart, "end": moveLineEnd, "ctrl+home": moveTextStart, "ctrl+end": moveTextEnd,
	} {
		m[k] = editorKey{move: move}
		shifted := "shift+" + k
		if rest, ok := strings.CutPrefix(k, "ctrl+"); ok {
			shifted = "ctrl+shift+" + rest
		}
		m[shifted] = editorKey{move: move, extend: true}
	}
	for k, op := range lineEdits {
		switch op {
		case editLeft:
			m[k] = editorKey{move: moveLeft}
		case editRight:
			m[k] = editorKey{move: moveRight}
		case editWordLeft:
			m[k] = editorKey{move: moveWordLeft}
		case editWordRight:
			m[k] = editorKey{move: moveWordRight}
		case editStart:
			m[k] = editorKey{move: moveLineStart}
		case editEnd:
			m[k] = editorKey{move: moveLineEnd}
		case editDeleteLeft:
			m[k] = editorKey{move: moveLeft, delete: true}
		case editDeleteRight:
			m[k] = editorKey{move: moveRight, delete: true}
		case editDeleteWordLeft:
			m[k] = editorKey{move: moveWordLeft, delete: true}
		case editDeleteWordRight:
			m[k] = editorKey{move: moveWordRight, delete: true}
		case editDeleteToStart:
			m[k] = editorKey{move: moveLineStart, delete: true}
		case editDeleteToEnd:
			m[k] = editorKey{move: moveLineEnd, delete: true}
		}
	}
	m["shift+backspace"] = editorKey{move: moveLeft, delete: true}
	m["ctrl+backspace"] = editorKey{move: moveWordLeft, delete: true}
	m["ctrl+delete"] = editorKey{move: moveWordRight, delete: true}
	m["enter"] = editorKey{newLine: true}
	m["shift+enter"] = editorKey{newLine: true}
	return m
}()

// editorKeyOf returns what a key press does in an editor, if it is one of its fixed keys.
func editorKeyOf(msg tea.KeyPressMsg) (editorKey, bool) {
	k, ok := editorKeys[KeyName(msg)]
	return k, ok
}

// fixedKeys keep their meaning on every screen, so no binding may take them.
var fixedKeys = map[string]string{
	"ctrl+c":    "ctrl+c copies and quits",
	"esc":       "esc goes back",
	"tab":       "tab and shift+tab move between fields",
	"shift+tab": "tab and shift+tab move between fields",
	spaceKey:    "space and control characters are no binding",
}

// captureExits are the keys that keep their action while a key is captured as a new binding.
var captureExits = map[string]bool{"ctrl+c": true, "esc": true}

// freeCtrl are the control keys a binding may use. ctrl+s is the key of save: a program with its own screen
// receives it, though a shell stops its output with it and some multiplexers take it. ctrl+] and ctrl+\ are
// the bytes 0x1d and 0x1c, which tmux, GNU screen, zellij and the VS Code terminal pass on in their default
// setup.
var freeCtrl = map[string]bool{"ctrl+l": true, "ctrl+s": true, "ctrl+x": true, "ctrl+]": true, "ctrl+\\": true}

// refusedCtrlPunct are the control keys with a punctuation mark that stay refused, with the reason. Each is
// the same byte as another key, so a terminal cannot tell them apart.
var refusedCtrlPunct = map[string]string{
	"ctrl+[": "ctrl+[ is the same as esc",
	"ctrl+^": "ctrl+^ is the same as ctrl+6, which vim uses",
	"ctrl+_": "ctrl+_ is the same as ctrl+/ and ctrl+7, which readline uses to undo",
	"ctrl+/": "ctrl+/ is the same as ctrl+_, which readline uses to undo",
}

// interceptedF are the function keys terminals and window systems take for themselves.
var interceptedF = map[int]bool{5: true, 10: true, 11: true, 12: true}

var arrowGlyphs = map[string]string{"up": "↑", "down": "↓", "left": "←", "right": "→"}

var (
	functionKeyName = regexp.MustCompile(`^f([0-9]{1,2})$`)
	ctrlLetter      = regexp.MustCompile(`^ctrl\+[a-z]$`)
)

func functionKey(key string) (int, bool) {
	m := functionKeyName.FindStringSubmatch(key)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

// normalizeKey is the spelling a key press has: trimmed, and lower case for names such as F3 or Ctrl+X; a
// single character keeps its case.
func normalizeKey(key string) string {
	key = strings.TrimSpace(key)
	if len([]rune(key)) > 1 {
		key = strings.ToLower(key)
	}
	return key
}

// BindingError says why a key cannot be bound to an action.
type BindingError struct {
	Action ActionID
	// Key is the key as normalised, empty for a missing key.
	Key    string
	Reason string
	// Owner is the action that holds the key or that the key is reserved for, where that is the reason; it
	// need not be in the key table. Empty for every other reason.
	Owner ActionID
}

func (e *BindingError) Error() string {
	if e.Key == "" {
		return fmt.Sprintf("%s: %s", e.Action, e.Reason)
	}
	return fmt.Sprintf("%s: %s", e.Key, e.Reason)
}

// CheckBinding says whether key may be bound to the action id while the other rebindable actions hold
// the keys in others; an action missing from others counts with its default keys. It returns the key as
// normalised, or a *BindingError that names the reason. An empty key means no extra key for a RebindExtra
// action and is refused for a RebindReplace action. A settings screen checks a new key with it against
// the keys its other rows show.
func (k *Keymap) CheckBinding(id ActionID, key string, others map[ActionID]string) (string, error) {
	i, ok := k.index[id]
	if !ok {
		return "", &BindingError{Action: id, Key: normalizeKey(key), Reason: "is no action of the key table"}
	}
	a := k.actions[i]
	key = normalizeKey(key)
	if a.Rebind != RebindNone && key != "" && fixedKeys[key] == "" {
		if owner := k.owner(id, key, others); owner != "" {
			return "", &BindingError{Action: id, Key: key, Reason: fmt.Sprintf("already the key of %s", owner), Owner: owner}
		}
	}
	return k.checkAlone(a, key)
}

// Resolve returns the part of overrides that can be bound and one error for each entry it drops. Every
// entry is first checked on its own; then two entries that end on the same key are both dropped, and so
// on until no key collides, so a swap of two keys stays valid as a whole. The result holds only keys that
// differ from the default and is never in conflict.
func (k *Keymap) Resolve(overrides map[ActionID]string) (map[ActionID]string, []*BindingError) {
	var errs []*BindingError
	var unknown []ActionID
	for id := range overrides {
		if _, ok := k.index[id]; !ok {
			unknown = append(unknown, id)
		}
	}
	slices.Sort(unknown)
	for _, id := range unknown {
		errs = append(errs, &BindingError{Action: id, Key: normalizeKey(overrides[id]), Reason: "is no action of the key table"})
	}
	usable := map[ActionID]string{}
	for _, a := range k.actions {
		v, ok := overrides[a.ID]
		if !ok {
			continue
		}
		key, err := k.checkAlone(a, v)
		if err != nil {
			errs = append(errs, err.(*BindingError))
			continue
		}
		if !isDefault(a, key) {
			usable[a.ID] = key
		}
	}
	for {
		var dropped []*BindingError
		for _, a := range k.actions {
			key, ok := usable[a.ID]
			if !ok {
				continue
			}
			others := maps.Clone(usable)
			delete(others, a.ID)
			if owner := k.owner(a.ID, key, others); owner != "" {
				dropped = append(dropped, &BindingError{Action: a.ID, Key: key, Reason: fmt.Sprintf("already the key of %s", owner), Owner: owner})
			}
		}
		if len(dropped) == 0 {
			break
		}
		for _, d := range dropped {
			delete(usable, d.Action)
		}
		errs = append(errs, dropped...)
	}
	if len(usable) == 0 {
		usable = nil
	}
	return usable, errs
}

// checkAlone refuses the keys of the actions no binding changes, then applies the rules of a binding. A
// key that keeps its meaning everywhere is refused for that reason rather than for its owner.
func (k *Keymap) checkAlone(a Action, key string) (string, error) {
	if a.Rebind == RebindNone {
		return "", &BindingError{Action: a.ID, Key: normalizeKey(key), Reason: "cannot be rebound"}
	}
	key = normalizeKey(key)
	if key != "" && fixedKeys[key] == "" {
		if owner, ok := reservedKeys[key]; ok && owner != a.ID && !keepsFormerKey(a.ID, key) {
			return "", &BindingError{Action: a.ID, Key: key, Reason: fmt.Sprintf("is reserved for the standard action %s", owner), Owner: owner}
		}
		for _, b := range k.actions {
			if keepsFormerKey(a.ID, key) && b.ID == ActionRename {
				continue
			}
			if (b.Rebind == RebindNone || b.ID == a.ID && b.Rebind == RebindExtra) && samePlace(a, b) && slices.Contains(b.DefaultKeys, key) {
				return "", &BindingError{Action: a.ID, Key: key, Reason: fmt.Sprintf("already the key of %s", b.ID), Owner: b.ID}
			}
		}
	}
	return checkKeyRules(a, key)
}

// owner names the action other than id that holds key while the rebindable actions hold others, or "".
// The default keys of a RebindExtra action id count as taken too, since they stay beside the extra key.
func (k *Keymap) owner(id ActionID, key string, others map[ActionID]string) ActionID {
	a := k.actions[k.index[id]]
	for _, b := range k.actions {
		var keys []string
		switch {
		case b.ID != id && !samePlace(a, b), keepsFormerKey(id, key) && b.ID == ActionRename:
			continue
		case b.ID == id && b.Rebind == RebindExtra:
			keys = b.DefaultKeys
		case b.ID == id:
			continue
		case b.Rebind == RebindNone:
			keys = b.DefaultKeys
		default:
			v, has := others[b.ID]
			keys = effectiveKeys(b, normalizeKey(v), has)
		}
		if slices.Contains(keys, key) {
			return b.ID
		}
	}
	return ""
}

func effectiveKeys(a Action, key string, has bool) []string {
	switch {
	case !has || key == "" || a.Rebind == RebindNone:
		return slices.Clone(a.DefaultKeys)
	case a.Rebind == RebindReplace:
		return []string{key}
	}
	return append(slices.Clone(a.DefaultKeys), key)
}

func isDefault(a Action, key string) bool {
	if a.Rebind == RebindExtra {
		return key == ""
	}
	return len(a.DefaultKeys) == 1 && key == a.DefaultKeys[0]
}

// worksWhileTyping reports whether an action acts on text lines: its keys type no text, or it takes an
// extra key, whose purpose is to work there.
func worksWhileTyping(a Action) bool {
	return a.Rebind == RebindExtra || !slices.ContainsFunc(a.DefaultKeys, isTextKey)
}

// checkKeyRules applies the rules a key must meet to carry the action a, without looking at other actions.
func checkKeyRules(a Action, key string) (string, error) {
	key = normalizeKey(key)
	refuse := func(format string, args ...any) (string, error) {
		return "", &BindingError{Action: a.ID, Key: key, Reason: fmt.Sprintf(format, args...)}
	}
	if key == "" {
		if a.Rebind == RebindExtra {
			return "", nil
		}
		return refuse("needs a key")
	}
	if reason, ok := fixedKeys[key]; ok {
		return refuse("%s", reason)
	}
	if runes := []rune(key); len(runes) == 1 {
		r := runes[0]
		switch {
		case r < ' ' || r == 0x7f || unicode.IsSpace(r):
			return refuse("space and control characters are no binding")
		case worksWhileTyping(a):
			return refuse("%s acts on text lines, where a printable key is typed text", a.ID)
		case r == '/':
			return refuse("/ searches")
		case (unicode.IsLetter(r) || r > 0x7f) && reservedKeys[key] != a.ID:
			// The letter of a standard action, such as k of the action overview, is its own in every tool.
			return refuse("letters belong to the screens' own keys")
		}
		return key, nil
	}
	if reason, ok := neverKeys[key]; ok {
		return refuse("%s", reason)
	}
	if n, ok := functionKey(key); ok {
		switch {
		case n < 1 || n > 20:
			return refuse("function keys go from F1 to F20")
		case interceptedF[n]:
			return refuse("terminals take F5, F10, F11 and F12 for themselves")
		}
		return key, nil
	}
	if reason, ok := refusedCtrlPunct[key]; ok {
		return refuse("%s", reason)
	}
	if key == ctrlSpaceKey && a.SecondWayOf == ActionActions {
		return key, nil
	}
	if ctrlLetter.MatchString(key) || freeCtrl[key] {
		if !freeCtrl[key] {
			return refuse("text lines, the terminal, a multiplexer or a screen use it. Free are ctrl+l, ctrl+x, ctrl+] and ctrl+\\")
		}
		return key, nil
	}
	return refuse("not a single key. Use a character, F2 to F20, ctrl+l, ctrl+x, ctrl+] or ctrl+\\")
}

// cancels reports whether a key of id is the one that goes back, and onEnter whether one is the enter key.
func (k *Keymap) cancels(id ActionID) bool { return k.hasKey(id, "esc") }

func (k *Keymap) onEnter(id ActionID) bool { return k.hasKey(id, "enter") }

func (k *Keymap) hasKey(id ActionID, key string) bool {
	return slices.ContainsFunc(k.ways(id), func(way ActionID) bool { return slices.Contains(k.Keys(way), key) })
}
