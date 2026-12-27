package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// settingsWindow is Settings in a window. Only OpenSettings makes one, so no window closes without the question.
type settingsWindow struct{ *Settings }

// OpenSettings opens v in a window over the page, in the way of WindowStack.Open; where it is open already, that window
// is returned. Settings.Show before it chooses the section it opens at. answer gets Keys.Form.Save, Keys.Form.Enter on
// a list field and Keys.Form.Info as Settings.Update reports them, and Keys.Form.Back once the window is closed. The
// back key, the close sign and a click beside the window close it, and each first asks where v.Changed says so. The
// window is at most 100 columns wide; where the room is too small for it, the settings fill the workspace.
func (s *WindowStack) OpenSettings(v *Settings, answer func(act ActionID) tea.Cmd) *Window {
	if !v.window {
		v.window, v.focused = true, true
		v.refresh()
	}
	back := v.spec.Keys.Form.Back
	var w *Window
	w = s.Open(settingsWindow{v}, func(act ActionID) (tea.Cmd, bool) {
		if act != back {
			return answer(act), false
		}
		return s.LeaveSettings(v, func() tea.Cmd {
			w.Close()
			return answer(back)
		}), false
	})
	return w
}

// LeaveSettings runs leave, after a question where v.Changed says so: Keys.Discard puts the last saved values back and
// goes on, every other answer stays. A page of settings calls it for each way out, such as Keys.Form.Back or a click on
// another area, and never asks beside it.
func (s *WindowStack) LeaveSettings(v *Settings, leave func() tea.Cmd) tea.Cmd {
	if !v.Changed() {
		return leave()
	}
	d, err := v.question()
	if err != nil {
		return nil // NewSettings built the same question
	}
	s.openOnce(d, func(act ActionID) tea.Cmd {
		if act != v.spec.Keys.Discard {
			return nil
		}
		v.form.discard()
		return leave()
	})
	return nil
}

func (s *Settings) question() (*Dialog, error) {
	k := s.spec.Keys
	return NewDialog(DialogSpec{Title: TextLeaveTitle, Question: s.text.Lookup(TextSettingsLeave), Consequence: s.text.Lookup(TextLeaveConsequence),
		Answers: []Answer{{Action: k.Discard, Label: TextKeyDiscard}, {Action: k.Keep, Label: TextKeyNo}},
		Default: k.Keep, Danger: k.Discard, Keys: DialogKeys{Enter: k.Form.Enter}}, s.keys, s.text)
}

func (w settingsWindow) windowOpen() bool { return w.window }

func (w settingsWindow) windowClose() {
	w.window, w.focused = false, false
	w.rest()
}

func (w settingsWindow) windowTraits() windowTraits {
	t := windowTraits{part: w.Settings, keys: w.keys, text: w.text, act: w.Act}
	if w.Settings.part() == nil && w.zone == settingsBody {
		f := w.form.windowTraits()
		t.more, t.left = f.more, f.left
	}
	return t
}

// Overlay draws the settings over screen, which keeps its colours, so a theme tried out shows on it at once.
func (w settingsWindow) Overlay(styles Styles, screen string, width, height int, room Rect) (string, []Target, bool) {
	s := w.Settings
	outer, rows := min(settingsMost, room.Width-4), min(settingsRows, room.Height-2)
	if outer < settingsMinWidth || rows < settingsMinRows {
		return "", nil, false
	}
	inner := outer - 4
	keyLine, keyTargets := styles.keyLines(s.keys.Hints(s.Hints(), s.Input(), s.text), inner, true)
	lines, targets := s.compose(styles, inner+1, rows-2-len(keyLine))
	targets = append(targets, OffsetTargets(keyTargets, 0, len(lines))...)
	lines = append(lines, keyLine...)
	for i, l := range lines {
		lines[i] = Pad(Clip(l, inner+1), inner+1)
	}
	box, closing := styles.windowPanel(PanelSpec{Title: s.text.Lookup(s.spec.Title), Lines: lines, Width: outer, Height: rows, Focused: true, flush: true}, s.spec.Keys.Form.Back)
	for i := range closing {
		closing[i].Action, closing[i].Zone, closing[i].Item = "", ZoneForm, settingsCloseRef
	}
	frame := Rect{X: room.X + (room.Width-outer)/2, Y: room.Y + (room.Height-rows)/2, Width: outer, Height: rows}
	targets = append(targets, OffsetTargets(closing, -2, -1)...)
	targets = withOutside(true, s, OffsetTargets(targets, frame.X+2, frame.Y+1), width, height, frame)
	if styles.profile.Colorless() {
		return overlay(screen, box, width, height, frame.Y, frame.X, styles), targets, true
	}
	keep := func(text string) string { return text }
	return overlayOn(screen, box, width, height, frame.Y, frame.X, keep, dimmed), targets, true
}

// dimmed draws finished text faint in its own colours. Images and icons fade as in every background.
func dimmed(text string) string {
	const faint = "\x1b[2m"
	if strings.TrimSpace(text) == "" {
		return text
	}
	return faint + keepOpen(fadeIcons(text), faint) + "\x1b[m"
}
