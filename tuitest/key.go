package tuitest

import (
	"fmt"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
)

var keyCodes = map[string]rune{"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab, "space": tea.KeySpace,
	"backspace": tea.KeyBackspace, "delete": tea.KeyDelete, "insert": tea.KeyInsert, "up": tea.KeyUp, "down": tea.KeyDown,
	"left": tea.KeyLeft, "right": tea.KeyRight, "home": tea.KeyHome, "end": tea.KeyEnd, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown}

// KeyPress is the key press tui.KeyName names name, such as "f2", "ctrl+l", "?", "space" or "shift+tab".
func KeyPress(name string) (tea.KeyPressMsg, error) {
	var msg tea.KeyPressMsg
	base := name
	for _, m := range []struct {
		prefix string
		mod    tea.KeyMod
	}{{"ctrl+", tea.ModCtrl}, {"alt+", tea.ModAlt}, {"shift+", tea.ModShift}} {
		if rest, ok := strings.CutPrefix(base, m.prefix); ok && rest != "" {
			base, msg.Mod = rest, msg.Mod|m.mod
		}
	}
	runes := []rune(base)
	var f int
	switch code, named := keyCodes[base]; {
	case named:
		msg.Code = code
		if code == tea.KeySpace && msg.Mod == 0 {
			msg.Text = " "
		}
	case len(runes) == 1:
		msg.Code = unicode.ToLower(runes[0])
		if msg.Mod == 0 {
			msg.Text = base
			if msg.Code != runes[0] {
				msg.Mod, msg.ShiftedCode = tea.ModShift, runes[0]
			}
		}
	default:
		if _, err := fmt.Sscanf(base, "f%d", &f); err == nil && f >= 1 && f <= 24 {
			msg.Code = tea.KeyF1 + rune(f-1)
		}
	}
	if got := tui.KeyName(msg); got != name {
		return tea.KeyPressMsg{}, fmt.Errorf("%q is no key name; a key table names a key such as \"f2\", \"ctrl+l\", \"?\" or \"shift+tab\"", name)
	}
	return msg, nil
}
