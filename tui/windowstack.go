package tui

import (
	"errors"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
)

// WindowStackSpec is what a window stack needs from the application: the actions that act over every window
// and what they lead to.
type WindowStackSpec struct {
	// ForceQuit is the action OnForceQuit runs for, ActionForceQuit in the standard table, over every window
	// and also while a key is captured, but never where text is typed or a window has a selection to copy. The
	// stack only reports it: no window closes by it. Both are required.
	ForceQuit   ActionID
	OnForceQuit func() tea.Cmd
	// Back is the action a window answers with where it has no answer of its own for that key, ActionBack in
	// the standard table. Required.
	Back ActionID
	// Help opens the help over a window, ActionHelp in the standard table, as do its second ways. NewHelp
	// builds it: screens are the screen IDs of the open windows (Window.Screen), the uppermost first, which
	// the application puts before those of its page and hands to Help.OpenScreen; nil opens none. Both are set
	// or neither, the default, and then the key does nothing over a window.
	Help    ActionID
	NewHelp func(screens ...string) *Help
	// Overview are the keys of the action overview the stack opens over a window; Overview.Overview and its
	// second ways open it. The default opens none.
	Overview ActionOverviewKeys
	// OverviewCloseOutside is ActionOverviewSpec.CloseOutside of that overview.
	OverviewCloseOutside bool
}

// WindowStack holds the open windows of an application, the last one opened on top. The top one takes every
// key, click, notch of the wheel and paste; the others keep their state and the screen behind takes nothing.
type WindowStack struct {
	spec    WindowStackSpec
	keys    *Keymap
	text    Translator
	windows []*Window
	// drawn is the window the last Draw put on top: the targets on screen are its own and no other's.
	drawn *Window
	// page are the actions the page showed in the last Draw, for the overview of the page.
	page []Hint
}

// opens reports whether id opens the help or the overview over a window.
func (s *WindowStackSpec) opens(id ActionID) bool {
	return id == s.Help || id == s.Overview.Overview
}

// Window is an open window of a stack.
type Window struct {
	stack   *WindowStack
	part    Modal
	answer  func(ActionID) (tea.Cmd, bool)
	screens []string
	keys    *Keymap
	menu    func(MouseResult) tea.Cmd
	// over is the window a help or an overview of the stack speaks of; it goes with that window.
	over *Window
}

// NewWindowStack checks spec and returns an empty stack. keys and text serve the windows that are no parts of
// this package; a part uses its own. It rejects a missing ForceQuit, OnForceQuit or Back, Help without NewHelp
// and the reverse, an action that keys does not hold, a second way as Help or Overview.Overview, and the
// overview keys NewActionOverview rejects.
func NewWindowStack(spec WindowStackSpec, keys *Keymap, text Translator) (*WindowStack, error) {
	if keys == nil || text == nil {
		return nil, errors.New("the window stack needs a key table and a translator")
	}
	errs := checkKeys("window stack", keys, []namedKey{{"force quit", spec.ForceQuit, true}, {"back", spec.Back, true},
		{"help", spec.Help, spec.NewHelp != nil}})
	if spec.OnForceQuit == nil {
		errs = append(errs, errors.New("window stack: OnForceQuit is missing"))
	}
	if spec.Help != "" && spec.NewHelp == nil {
		errs = append(errs, errors.New("window stack: the help key needs NewHelp"))
	}
	if spec.Overview != (ActionOverviewKeys{}) {
		if _, err := NewActionOverview(ActionOverviewSpec{Keys: spec.Overview}, keys, text); err != nil {
			errs = append(errs, fmt.Errorf("window stack: %w", err))
		}
	}
	for _, id := range []ActionID{spec.Help, spec.Overview.Overview} {
		if first := keys.firstWay(id); first != id {
			errs = append(errs, fmt.Errorf("window stack: %q is a second way of %q, name the first", id, first))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return &WindowStack{spec: spec, keys: keys, text: text}, nil
}

// Active reports whether a window is open.
func (s *WindowStack) Active() bool { return s.top() != nil }

// Top is the part the top window shows, as it was opened, such as a *Dialog or a *List, for an application that
// asks what is open; nil for none. The answers and the input still go through the stack.
func (s *WindowStack) Top() any {
	w := s.top()
	if w == nil {
		return nil
	}
	if part := w.traits().part; part != nil {
		return part
	}
	return w.part
}

// top is the window that takes the input, nil for none. A part that closed itself leaves the stack here.
func (s *WindowStack) top() *Window {
	var kept []*Window
	for _, w := range s.windows {
		if own, ok := w.part.(selfClosing); ok && !own.windowOpen() || w.over != nil && !slices.Contains(kept, w.over) {
			continue
		}
		kept = append(kept, w)
	}
	s.windows = kept
	if len(kept) == 0 {
		return nil
	}
	return kept[len(kept)-1]
}

// Open puts part on top. answer gets each action part answers with, such as an answer of a dialog, the save
// key of a form or the back key, and says with done whether the window closes; without done it stays, as for a
// refused save. The action belongs to part even where answer opens further windows, which stay on top. A nil
// answer closes the window on any action. A part that is open already stays as it is, and its window is returned.
//
// A Modal of the application may have Input() InputFocus and Paste(string) bool as Dialog has them. Without the
// first the stack reads its keys under InputNavigation, without the second a paste is dropped. With Selected() bool,
// as Editor has it, the copy key goes to part while it reports true, instead of quitting. One that wraps a
// Form may also have its Unfolded() bool: while it is true, part gets every click, also one beside
// the window, and no key of a key line acts. Without it a click beside the window leaves an open list open.
func (s *WindowStack) Open(part Modal, answer func(act ActionID) (cmd tea.Cmd, done bool)) *Window {
	s.top()
	w := &Window{stack: s, part: part, answer: answer}
	if id := w.traits().part; id != nil {
		for _, other := range s.windows {
			if other.traits().part == id {
				return other
			}
		}
	}
	if form, ok := w.traits().part.(*Form); ok {
		form.window = true // it takes keys before the first drawing
	}
	// An overview of the application over the page, or over a help on its way to it, is that of the page.
	if o, ok := part.(*ActionOverview); ok && o.spec.Hints == nil &&
		!slices.ContainsFunc(s.windows, func(under *Window) bool { return under.traits().kind == "" }) {
		o.spec.Hints = s.page
	}
	s.windows = append(s.windows, w)
	return w
}

// Screen names the screen IDs of the window, the most specific first, which WindowStackSpec.NewHelp gets. It
// returns the window.
func (w *Window) Screen(ids ...string) *Window {
	w.screens = slices.Clone(ids)
	return w
}

// Keys names the view of the key table that part acts in, such as that of a page of its own, for a Modal of the
// application or of another package. Then the overview over the window lists the actions of that page too. Without it such
// a part has the keys of NewWindowStack, and a part of this package always has its own. It returns the window.
func (w *Window) Keys(keys *Keymap) *Window {
	w.keys = keys
	return w
}

// OnMenu names what opens the context menu of an element of the window: open gets each result with MouseResult.Menu,
// marks the element and calls OpenContextMenu, with Act to run the choice. Without it no element of the window has one.
// It returns the window.
func (w *Window) OnMenu(open func(r MouseResult) tea.Cmd) *Window {
	w.menu = open
	return w
}

// Act runs id in the window as its key does, such as a choice of a context menu over it. In a closed window it does
// nothing.
func (w *Window) Act(id ActionID) tea.Cmd {
	if !slices.Contains(w.stack.windows, w) {
		return nil
	}
	return w.take(w.act(id))
}

// Close closes the window wherever it stands in its stack, without an answer, such as a form once the question
// over it was answered or a dialog once its work is done. A closed or nil window stays closed.
func (w *Window) Close() {
	if w == nil {
		return
	}
	i := slices.Index(w.stack.windows, w)
	if i < 0 {
		return
	}
	w.stack.windows = slices.Delete(w.stack.windows, i, i+1)
	if own, ok := w.part.(selfClosing); ok && own.windowOpen() {
		own.windowClose()
	}
}

// Update gives a key, a paste or a mouse event to the top window. mouse is the map of the targets the last Draw
// returned. cmd is what the answer of the application returned. handled is false while no window is open and for
// a message that is no input, which the application then handles; everything else never reaches what lies
// behind the window. The messages of an InputBatch go in one by one.
func (s *WindowStack) Update(msg tea.Msg, mouse *MouseMap) (cmd tea.Cmd, handled bool) {
	w := s.top()
	if w == nil {
		return nil, false
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return s.key(w, msg), true
	case tea.PasteMsg:
		if p, ok := w.part.(interface{ Paste(string) bool }); ok {
			p.Paste(msg.Content)
		}
		return nil, true
	case tea.MouseMsg:
		// Targets drawn for another window would name actions this one never showed.
		if s.drawn != w || w.input() == InputKeyCapture {
			return nil, true
		}
		return s.mouse(w, mouse.Handle(msg)), true
	}
	return nil, false
}

func (s *WindowStack) key(w *Window, msg tea.KeyPressMsg) tea.Cmd {
	focus := w.input()
	if s.keys.Is(msg, s.spec.ForceQuit, focus) && !(KeyName(msg) == copyKey && w.selected()) {
		return s.spec.OnForceQuit()
	}
	if focus != InputKeyCapture {
		for _, id := range []ActionID{s.spec.Help, s.spec.Overview.Overview} {
			if s.triggers(msg, id, focus) && !w.claims(msg) {
				if cmd, ok := s.everywhere(w, id); ok {
					return cmd
				}
			}
		}
	}
	return w.take(w.press(msg))
}

func (s *WindowStack) mouse(w *Window, r MouseResult) tea.Cmd {
	if r.Item != ItemToast && w.unfolded() && r.WheelSteps == 0 && (r.Handled || r.Missed) {
		act, _ := w.part.Click(r)
		return w.take(act)
	}
	switch {
	case r.Item == ItemToast:
		// The toast is the application's to close, see Toast.Click; no window reads a click on it.
		return nil
	case r.Menu && w.menu != nil:
		return w.menu(r)
	case r.Menu:
		act, _ := w.part.Click(r) // a context menu closes by one beside it
		return w.take(act)
	case !r.Handled:
		return nil
	case r.WheelSteps != 0:
		// A dialog also takes a notch over the suggestions of its input, which report ZoneForm.
		if zone := w.traits().wheel; zone == "" || zone == r.Zone || zone == ZoneDetail && r.Zone == ZoneForm {
			w.part.Wheel(r.WheelSteps)
		}
		return nil
	}
	if r.Item == "" && r.Action != "" {
		if cmd, ok := s.everywhere(w, s.keys.firstWay(r.Action)); ok {
			return cmd
		}
	}
	return w.take(w.click(r))
}

// triggers reports whether a key press triggers id or one of its second ways.
func (s *WindowStack) triggers(msg tea.KeyPressMsg, id ActionID, focus InputFocus) bool {
	return id != "" && slices.ContainsFunc(s.keys.ways(id), func(way ActionID) bool { return s.keys.Is(msg, way, focus) })
}

// everywhere runs the help and the overview action over w; ok is false for any other action and for the one w
// closes on itself. Neither stands over the other: the help answers with the overview action, as the line that
// points there does, and the overview with the help action, as the row of it does.
func (s *WindowStack) everywhere(w *Window, id ActionID) (cmd tea.Cmd, ok bool) {
	kind := w.traits().kind
	switch {
	case id == "" || id == kind:
		return nil, false
	case id == s.spec.Help:
		if kind != "" {
			return w.take(id), true
		}
		s.openHelp(w)
		return nil, true
	case id == s.spec.Overview.Overview:
		if kind != "" {
			return w.take(id), true
		}
		s.openOverview(w)
		return nil, true
	}
	return nil, false
}

// OpenContextMenu opens the context menu of spec at the pointer, over the page or the top window; keys is the view of
// the key table the actions act in. It opens nothing where none of the actions has a key that acts now. run gets the
// chosen action, once the menu is closed and ContextMenuSpec.Acts said that it still acts, and runs it as the key of
// it; for a window Window.Act does.
func (s *WindowStack) OpenContextMenu(spec ContextMenuSpec, keys *Keymap, run func(ActionID) tea.Cmd) error {
	if run == nil {
		return errors.New("context menu: run is missing")
	}
	menu, err := NewContextMenu(spec, keys, s.text)
	if err != nil || len(menu.rows) == 0 {
		return err
	}
	under := s.top()
	s.openOnce(menu, func(act ActionID) tea.Cmd {
		if act == spec.Keys.Back || act == s.spec.Back {
			return nil
		}
		return run(act)
	}).over = under
	return nil
}

// openHelp opens the help over w.
func (s *WindowStack) openHelp(w *Window) {
	var screens []string
	for _, under := range slices.Backward(s.windows) {
		screens = append(screens, under.screens...)
	}
	h := s.spec.NewHelp(screens...)
	if h == nil {
		return
	}
	s.Open(h, func(act ActionID) (tea.Cmd, bool) {
		if act == ActionActions || act == s.spec.Overview.Overview {
			s.openOverview(w)
		}
		return nil, true
	}).over = w
}

// openOverview opens the overview of what w can do, and of nothing else. A chosen row acts in w as its key.
func (s *WindowStack) openOverview(w *Window) {
	t := w.traits()
	var rows, moves []ActionOverviewRow
	// The overview names an action by its first way; the window knows it by the one it showed.
	shown := map[ActionID]ActionID{}
	for _, h := range w.actions() {
		id := t.keys.firstWay(h.Action)
		if _, dup := shown[id]; dup {
			continue
		}
		shown[id] = h.Action
		row := ActionOverviewRow{Action: id, Name: h.Label}
		if h.Kind == HintNavigation {
			moves = append(moves, row)
		} else {
			rows = append(rows, row)
		}
	}
	spec := ActionOverviewSpec{Keys: s.spec.Overview, Screen: append(rows, moves...), CloseOutside: s.spec.OverviewCloseOutside}
	if _, ok := t.keys.wayUnder(s.spec.Help, w.input()); ok {
		spec.Everywhere = []ActionID{s.spec.Help}
	}
	if len(spec.Screen)+len(spec.Everywhere) == 0 || s.spec.Overview.Overview == "" {
		return // without lists the overview would show the page behind
	}
	o, err := NewActionOverview(spec, t.keys, t.text)
	if err != nil {
		return // NewWindowStack checked the keys, and every row is an action of the table
	}
	part := &overviewWindow{o}
	s.Open(part, func(act ActionID) (tea.Cmd, bool) {
		if act == s.spec.Help {
			s.openHelp(w)
			return nil, true
		}
		if !o.Chosen() {
			return nil, true
		}
		return w.take(w.act(shown[act])), true
	}).over = w
}

// Draw draws the frame of spec with frame and the open windows over it, each over the dimmed one below, and
// returns the targets of the top window alone. Where the terminal is too small for a window, it stands in the
// workspace with its actions in the action bar, and only these of the frame take a click. While no window is open it is
// Frame.Render. The stack has to draw whenever a window is open, since a click counts only on what it drew.
func (s *WindowStack) Draw(styles Styles, frame *Frame, spec FrameSpec) (view string, targets []Target) {
	s.drawn = s.top()
	s.page = make([]Hint, 0, len(spec.Bar)+len(spec.Footer))
	for _, a := range spec.Bar {
		s.page = append(s.page, Hint{Action: a.Action, Label: a.Label})
	}
	s.page = append(s.page, spec.Footer...)
	// The toast is drawn after every window, over the workspace of the frame that is in view below them.
	page := spec
	page.Toast = Toast{}
	view, targets = frame.Render(styles, page)
	under := page
	for _, w := range s.windows {
		view, targets, under = w.draw(styles, frame, page, under, view)
		ownedBy(targets, w)
	}
	under.Toast = spec.Toast
	return (&frameRun{styles: styles, text: frame.text, keys: frame.keys}).toast(under, view, targets)
}

// draw draws the window over screen, whose frame is under, and returns the frame that is in view afterwards.
func (w *Window) draw(styles Styles, frame *Frame, spec, under FrameSpec, screen string) (string, []Target, FrameSpec) {
	if view, targets, ok := w.part.Overlay(styles, screen, spec.Width, spec.Height, Rect{Width: spec.Width, Height: spec.Height}); ok {
		return view, targets, under
	}
	spec.Footer, spec.Input, spec.Focus = w.part.Hints(), w.input(), ""
	spec.Bar, spec.Position = nil, ""
	run := &frameRun{styles: styles, text: frame.text, keys: frame.keys, over: &w.stack.spec}
	room := run.workspace(spec)
	body, targets := w.part.View(styles, room.Width, room.Height)
	spec.Workspace = body
	view, all := run.render(spec)
	// The bar comes last, so it keeps its clicks where a part draws a target beyond the room.
	targets = OffsetTargets(targets, room.X, room.Y)
	bar, ok := run.barRow(spec)
	for _, t := range all {
		if ok && t.Rect.Y >= bar && t.Rect.Y < bar+run.barHeight(spec) && t.Zone != ZoneSidebar {
			targets = append(targets, t)
		}
	}
	return view, targets, spec
}

// take hands act to the answer of the window, which closes where that says so.
func (w *Window) take(act ActionID) tea.Cmd {
	if act == "" {
		return nil
	}
	var cmd tea.Cmd
	done := true
	if w.answer != nil {
		cmd, done = w.answer(act)
	}
	if done {
		w.Close()
	}
	return cmd
}

// selected reports whether the part has a selection that the copy key takes.
func (w *Window) selected() bool {
	p, ok := w.part.(interface{ Selected() bool })
	return ok && p.Selected()
}

func (w *Window) input() InputFocus {
	if p, ok := w.part.(interface{ Input() InputFocus }); ok {
		return p.Input()
	}
	return InputNavigation
}

// press is what the window answers a key with: the answer of its part, else an action the part leaves to the
// application, else back.
func (w *Window) press(msg tea.KeyPressMsg) ActionID {
	focus, t := w.input(), w.traits()
	act, handled := w.part.Update(msg)
	if act != "" || handled {
		return act
	}
	for _, id := range append(t.left, w.stack.spec.Back) {
		if t.keys.Is(msg, id, focus) {
			return id
		}
	}
	return ""
}

// click is press for a click. A key of the key line or a button of the action bar has an action and no item, and a
// part that does not read such a click itself runs the action.
func (w *Window) click(r MouseResult) ActionID {
	t := w.traits()
	act, handled := w.part.Click(r)
	if act != "" || handled || r.Item != "" || r.Action == "" {
		return act
	}
	if t.act != nil {
		if act, handled = t.act(r.Action); act != "" || handled {
			return act
		}
	}
	if r.Action == w.stack.spec.Back || slices.Contains(t.left, r.Action) {
		return r.Action
	}
	return ""
}

// unfolded reports whether the part shows an open list of values or calendar, which a click beside it closes.
func (w *Window) unfolded() bool {
	p, ok := w.part.(interface{ Unfolded() bool })
	return ok && p.Unfolded()
}

// act is press for the key of id: the click on that key in the key line, or the key itself in an open list of
// values or calendar, which such a click would close.
func (w *Window) act(id ActionID) ActionID {
	t := w.traits()
	if t.first != nil {
		if act, handled := t.first(id); act != "" || handled {
			return act
		}
	}
	if t.act != nil && w.unfolded() {
		act, _ := t.act(id)
		return act
	}
	return w.click(MouseResult{Action: id, Handled: true})
}

// actions are the hints of what the window can do now, each with a key that acts in its input focus: its key
// line, what its part names beyond that, and back where none of them has that key. The help and the overview are
// the stack's and no part of them.
func (w *Window) actions() []Hint {
	t, focus := w.traits(), w.input()
	var out []Hint
	for _, h := range append(append(slices.Clone(w.part.Hints()), t.more...), Hint{Action: w.stack.spec.Back, Label: TextKeyBack}) {
		at := focus
		if h.WhileTyping {
			at = InputNavigation
		}
		first := t.keys.firstWay(h.Action)
		if _, ok := t.keys.wayUnder(first, at); !ok || first == w.stack.spec.Help || first == w.stack.spec.Overview.Overview {
			continue
		}
		if h.Action == w.stack.spec.Back && slices.ContainsFunc(out, func(o Hint) bool { return t.keys.shareKey(o.Action, h.Action) }) {
			continue
		}
		out = append(out, h)
	}
	return out
}

// claims reports whether the key press belongs to the window before the help and the overview: an answer may
// hold a letter of theirs, as the overlay levels of the key table allow, and so may an entry of a PathNav.
func (w *Window) claims(msg tea.KeyPressMsg) bool {
	t, focus := w.traits(), w.input()
	return t.typed != nil && t.typed(msg) ||
		slices.ContainsFunc(w.actions(), func(h Hint) bool { return t.keys.Is(msg, h.Action, focus) })
}

// shareKey reports whether two actions have a key in common.
func (k *Keymap) shareKey(a, b ActionID) bool {
	return slices.ContainsFunc(k.Keys(a), func(key string) bool { return slices.Contains(k.Keys(b), key) })
}
