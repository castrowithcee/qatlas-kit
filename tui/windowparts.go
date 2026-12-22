package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// windowTraits is what a part of this package tells a WindowStack beyond Modal. A type that embeds the part tells
// it too, so it is treated as the part.
type windowTraits struct {
	// part is the open part itself, whatever wraps it.
	part any
	keys *Keymap
	text Translator
	// kind is the help or the overview action where the part is that window, which closes on it.
	kind ActionID
	// more are hints of actions the key line of the part does not name.
	more []Hint
	// left are the actions the part shows and leaves to the application.
	left []ActionID
	// act runs a key of the key line that Click does not read, and first what the key of id does before Click
	// would answer.
	act, first func(id ActionID) (ActionID, bool)
	// typed reports a key the part reads beside the key table.
	typed func(msg tea.KeyPressMsg) bool
	// wheel is the only zone whose notches scroll the part, empty for anywhere.
	wheel FocusZone
}

// selfClosing is a part that opens and closes itself; the stack follows it.
type selfClosing interface {
	windowOpen() bool
	windowClose()
}

func (w *Window) traits() windowTraits {
	if p, ok := w.part.(interface{ windowTraits() windowTraits }); ok {
		return p.windowTraits()
	}
	return windowTraits{keys: w.stack.keys, text: w.stack.text}
}

func (d *Dialog) windowTraits() windowTraits {
	t := windowTraits{part: d, keys: d.keys, text: d.text, wheel: ZoneDetail}
	if d.linkable() {
		t.left = append(t.left, d.spec.Keys.Link)
	}
	for _, h := range d.spec.Extra {
		t.left = append(t.left, h.Action)
	}
	// A click on the enter key is one on the button and takes the typed text; the key takes the marked entry.
	t.first = func(id ActionID) (ActionID, bool) {
		if id != d.spec.Keys.Enter {
			return "", false
		}
		return d.takeMarked()
	}
	return t
}

func (f *Form) windowTraits() windowTraits {
	t := windowTraits{part: f, keys: f.table, text: f.text, act: f.Act}
	if f.open || f.cal || f.capture {
		return t
	}
	for _, b := range f.buttons {
		t.more = append(t.more, Hint{Action: b.Action, Label: b.Label})
	}
	if f.barStands() {
		for _, b := range f.bar {
			t.more = append(t.more, Hint{Action: b.Action, Label: b.Label})
		}
	}
	if f.keys.Info != "" && !f.explained && !f.onButton() && f.focus >= 0 && f.fields[f.focus].More {
		t.more = append(t.more, Hint{Action: f.keys.Info, Label: TextKeyInfo})
		t.left = append(t.left, f.keys.Info)
	}
	return t
}

func (h *Help) windowTraits() windowTraits {
	return windowTraits{part: h, keys: h.keys, text: h.text, kind: h.spec.Keys.Help}
}

func (e *Explanation) windowTraits() windowTraits {
	return windowTraits{part: e, keys: e.keys, text: e.text}
}

func (o *ActionOverview) windowTraits() windowTraits {
	return windowTraits{part: o, keys: o.keys, text: o.text, kind: o.spec.Keys.Overview}
}

func (c *ContextMenu) windowTraits() windowTraits {
	return windowTraits{part: c, keys: c.keys, text: c.text}
}

// overviewWindow tells a chosen row from a key that closes the overview, which may be the same action.
type overviewWindow struct {
	*ActionOverview
	chosen bool
}

func (w *overviewWindow) Update(msg tea.KeyPressMsg) (ActionID, bool) {
	id, _ := w.keys.Match(msg, w.Input())
	run := w.keys.firstWay(id)
	return w.take(run)(w.ActionOverview.Update(msg))
}

func (w *overviewWindow) Click(r MouseResult) (ActionID, bool) {
	run := r.Action
	if strings.HasPrefix(r.Item, keyRowRef) {
		run = w.spec.Keys.Enter
	}
	return w.take(run)(w.ActionOverview.Click(r))
}

// take notes whether the answer to the key or click run is a chosen row.
func (w *overviewWindow) take(run ActionID) func(ActionID, bool) (ActionID, bool) {
	return func(act ActionID, handled bool) (ActionID, bool) {
		w.chosen = act != "" && (run == w.spec.Keys.Enter || act != w.spec.Keys.Back && act != w.spec.Keys.Overview)
		return act, handled
	}
}

// OpenList opens l as a choice. answer gets the marked entry, empty where none is, with the action: the enter key
// for an opened entry, the back key once no filter is left to clear, a button or an extra hint of the list. done
// closes the window.
func (s *WindowStack) OpenList(l *List, answer func(row ItemID, act ActionID) (cmd tea.Cmd, done bool)) *Window {
	return s.Open(listWindow{l}, func(act ActionID) (tea.Cmd, bool) {
		row, _ := l.Selected()
		return answer(row, act)
	})
}

type listWindow struct{ *List }

func (w listWindow) windowTraits() windowTraits {
	t := windowTraits{part: w.List, keys: w.keys, text: w.text, left: []ActionID{w.spec.Keys.Back},
		act: func(id ActionID) (ActionID, bool) { return w.opened(w.Act(id)) }}
	for _, b := range w.spec.Buttons {
		t.left = append(t.left, b.Action)
	}
	for _, h := range w.spec.Extra {
		t.left = append(t.left, h.Action)
	}
	return t
}

func (w listWindow) opened(open ItemID, handled bool) (ActionID, bool) {
	if open != "" {
		return w.spec.Keys.Enter, true
	}
	return "", handled
}

func (w listWindow) Update(msg tea.KeyPressMsg) (ActionID, bool) { return w.opened(w.List.Update(msg)) }

func (w listWindow) Click(r MouseResult) (ActionID, bool) {
	act, handled := w.opened(w.List.Click(r))
	switch {
	case act != "" || handled:
	case r.Zone == ZoneOutside && w.spec.CloseOutside:
		return w.spec.Keys.Back, true
	case strings.HasPrefix(r.Item, listButtonRef):
		return r.Action, r.Action != ""
	}
	return act, handled
}

// OpenPathNav opens the overlay p has open; without one it does nothing, so it may follow every call that opens
// one. choose gets the chosen place; the window closes with the overlay.
func (s *WindowStack) OpenPathNav(p *PathNav, choose func(PathChoice) tea.Cmd) *Window {
	w := &pathWindow{PathNav: p}
	return s.openOnce(w, func(ActionID) tea.Cmd { return choose(w.choice) })
}

// openOnce opens a part that closes with its answer. The window is gone before answer runs, so answer may open
// the same part again.
func (s *WindowStack) openOnce(part Modal, answer func(ActionID) tea.Cmd) *Window {
	var w *Window
	w = s.Open(part, func(act ActionID) (tea.Cmd, bool) {
		w.Close()
		return answer(act), true
	})
	return w
}

type pathWindow struct {
	*PathNav
	choice PathChoice
}

func (w *pathWindow) windowOpen() bool { return w.PathNav.Open() }
func (w *pathWindow) windowClose()     { w.PathNav.Close() }

func (w *pathWindow) windowTraits() windowTraits {
	return windowTraits{part: w.PathNav, keys: w.km, text: w.text, typed: func(msg tea.KeyPressMsg) bool {
		_, ok := w.keyed[msg.Text]
		return ok && msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0
	}}
}

func (w *pathWindow) Update(msg tea.KeyPressMsg) (ActionID, bool) {
	return w.chosen(w.PathNav.Update(msg))
}

func (w *pathWindow) Click(r MouseResult) (ActionID, bool) { return w.chosen(w.PathNav.Click(r)) }

func (w *pathWindow) chosen(c PathChoice, handled bool) (ActionID, bool) {
	if c == (PathChoice{}) {
		return "", handled
	}
	w.choice = c
	return w.keys.Enter, true
}

// OpenCommandLine opens c, which the application has reset and given its context. run gets the chosen command; the
// window closes with it and with the back key.
func (s *WindowStack) OpenCommandLine(c *CommandLine, run func(Command) tea.Cmd) *Window {
	w := &commandWindow{CommandLine: c}
	return s.openOnce(w, func(act ActionID) tea.Cmd {
		if act != c.nav.Enter {
			return nil
		}
		return run(w.command)
	})
}

type commandWindow struct {
	*CommandLine
	command Command
}

func (w *commandWindow) windowOpen() bool  { return true }
func (w *commandWindow) windowClose()      { w.Reset() }
func (w *commandWindow) Input() InputFocus { return InputText }

func (w *commandWindow) windowTraits() windowTraits {
	return windowTraits{part: w.CommandLine, keys: w.keys, text: w.text}
}

func (w *commandWindow) Update(msg tea.KeyPressMsg) (ActionID, bool) {
	return w.chosen(w.CommandLine.Update(msg))
}

func (w *commandWindow) Click(r MouseResult) (ActionID, bool) {
	return w.chosen(w.CommandLine.Click(r))
}

func (w *commandWindow) chosen(c Command, done bool) (ActionID, bool) {
	switch {
	case !done:
		return "", true
	case c.Action == "" && c.Area == "":
		return w.nav.Back, true
	}
	w.command = c
	return w.nav.Enter, true
}

// OpenDocTabs opens the choice of d while it is open; without one it does nothing, so it may follow every call
// that opens it. request gets what the choice asks for. The choice stays open after a tab was closed or moved, also
// under a question request opens, and the window closes with the choice.
func (s *WindowStack) OpenDocTabs(d *DocTabs, request func(DocTabRequest) tea.Cmd) *Window {
	w := &docWindow{DocTabs: d}
	return s.Open(w, func(ActionID) (tea.Cmd, bool) { return request(w.request), false })
}

type docWindow struct {
	*DocTabs
	request DocTabRequest
}

func (w *docWindow) windowOpen() bool  { return w.ChoiceOpen() }
func (w *docWindow) windowClose()      { w.CloseChoice() }
func (w *docWindow) Input() InputFocus { return w.list.Input() }
func (w *docWindow) Wheel(steps int)   { w.DocTabs.Wheel(steps) }

func (w *docWindow) View(styles Styles, width, height int) (string, []Target) {
	return w.ChoiceView(styles, width, height)
}

func (w *docWindow) windowTraits() windowTraits {
	return windowTraits{part: w.DocTabs, keys: w.km, text: w.text}
}

func (w *docWindow) Update(msg tea.KeyPressMsg) (ActionID, bool) {
	return w.asked(w.DocTabs.Update(msg, InputText))
}

func (w *docWindow) Click(r MouseResult) (ActionID, bool) { return w.asked(w.DocTabs.Click(r)) }

func (w *docWindow) asked(req DocTabRequest, handled bool) (ActionID, bool) {
	if req == (DocTabRequest{}) {
		return "", handled
	}
	w.request = req
	return w.keys.Choose, true
}

// OpenLogFilter opens the choice of the period of l while it is open; without one it does nothing, so it may
// follow every key, click or action given to l. changed gets an applied period that differs from the one before,
// as LogView.TakeFilterChange reports it. The window closes with the choice.
func (s *WindowStack) OpenLogFilter(l *LogView, changed func(LogFilter) tea.Cmd) *Window {
	w := &logWindow{LogView: l}
	return s.openOnce(w, func(ActionID) tea.Cmd { return changed(w.period) })
}

type logWindow struct {
	*LogView
	period LogFilter
}

func (w *logWindow) windowOpen() bool { return w.FilterOpen() }
func (w *logWindow) windowClose()     { w.fm = nil }

// Unfolded hands the stack's clicks beside an open list or calendar on to the form.
func (w *logWindow) Unfolded() bool { return w.fm != nil && w.fm.form.Unfolded() }

func (w *logWindow) windowTraits() windowTraits {
	return windowTraits{part: w.LogView, keys: w.keys, text: w.text, act: func(id ActionID) (ActionID, bool) {
		w.filterAct(id)
		return w.applied()
	}}
}

func (w *logWindow) Overlay(styles Styles, screen string, width, height int, room Rect) (string, []Target, bool) {
	return w.ModalOverlay(styles, screen, width, height, room)
}

func (w *logWindow) View(styles Styles, width, height int) (string, []Target) {
	return w.ModalView(styles, width, height)
}

// Paste reaches the field with the focus; the view itself takes a paste only in its search.
func (w *logWindow) Paste(text string) bool { return w.fm.form.Paste(text) }

func (w *logWindow) Update(msg tea.KeyPressMsg) (ActionID, bool) {
	w.LogView.Update(msg)
	return w.applied()
}

func (w *logWindow) Click(r MouseResult) (ActionID, bool) {
	w.LogView.Click(r)
	return w.applied()
}

func (w *logWindow) applied() (ActionID, bool) {
	f, ok := w.TakeFilterChange()
	if !ok {
		return "", true
	}
	w.period = f
	return w.spec.Keys.FilterForm.Save, true
}

// OpenFilterBar opens the filter modal of b while it is open; without one it does nothing, so it may follow every
// key and click given to b. changed gets the fields whose value changed, for the application to apply, and the action of
// an action field pressed in the modal, which FilterBar.TakeAction then no longer reports; one of them is set. The
// window closes with the modal.
func (s *WindowStack) OpenFilterBar(b *FilterBar, changed func(fields []FilterField, pressed ActionID) tea.Cmd) *Window {
	w := &filterWindow{FilterBar: b}
	return s.openOnce(w, func(ActionID) tea.Cmd { return changed(w.changed, w.pressed) })
}

type filterWindow struct {
	*FilterBar
	changed []FilterField
	pressed ActionID
}

func (w *filterWindow) windowOpen() bool { return w.modal }
func (w *filterWindow) windowClose()     { w.modal = false }

func (w *filterWindow) windowTraits() windowTraits {
	return windowTraits{part: w.FilterBar, keys: w.keys, text: w.text}
}

func (w *filterWindow) Overlay(styles Styles, screen string, width, height int, room Rect) (string, []Target, bool) {
	return w.ModalOverlay(styles, screen, width, height, room)
}

func (w *filterWindow) View(styles Styles, width, height int) (string, []Target) {
	return w.ModalView(styles, width, height)
}

// Wheel moves among the fields as up and down do.
func (w *filterWindow) Wheel(steps int) { w.mfocus = WheelStep(w.mfocus, len(w.fields), steps) }

func (w *filterWindow) Update(msg tea.KeyPressMsg) (ActionID, bool) {
	return w.applied(w.FilterBar.Update(msg))
}

func (w *filterWindow) Click(r MouseResult) (ActionID, bool) {
	return w.applied(w.FilterBar.Click(r))
}

func (w *filterWindow) applied(changed []FilterField, handled bool) (ActionID, bool) {
	pressed, _ := w.TakeAction()
	if len(changed) == 0 && pressed == "" {
		return "", handled
	}
	w.changed, w.pressed = changed, pressed
	return w.nav.Enter, true
}
