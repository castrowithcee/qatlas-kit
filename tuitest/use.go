package tuitest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// Deviation confirms that an application decided against a standard key. Action is the standard action, such as
// tui.ActionHelp. Key is the key the application uses instead, which then counts as its standard and is checked on
// every screen; empty says that it has no such action. Reason says why.
type Deviation struct {
	Action tui.ActionID
	Key    string
	Reason string
}

// The standard actions RuleStandard asks for, by where they have to act.
var (
	onPages    = []tui.ActionID{tui.ActionHelp, tui.ActionActions, tui.ActionCommand, tui.ActionMenu, tui.ActionQuit}
	everywhere = []tui.ActionID{tui.ActionHelpF9, tui.ActionActionsF4}
	standards  = slices.Concat(onPages, everywhere, []tui.ActionID{tui.ActionBack})
)

// standardKey is the key the kit gives a standard action.
func standardKey(id tui.ActionID) string {
	for _, a := range tui.StandardActions() {
		if a.ID == id {
			return a.DefaultKeys[0]
		}
	}
	return ""
}

func (a App) deviation(id tui.ActionID) (Deviation, bool) {
	for _, d := range a.Deviations {
		if d.Action == id {
			return d, true
		}
	}
	return Deviation{}, false
}

// keyOf is the key that has to act for a standard action: the standard one, the one of a deviation, or none where
// the application has no such action or tableFindings reports its key.
func (a App) keyOf(id tui.ActionID, keys *tui.Keymap) string {
	if d, ok := a.deviation(id); ok {
		return d.Key
	}
	if key := standardKey(id); slices.Contains(keys.Keys(id), key) {
		return key
	}
	return ""
}

// tableFindings are the standard actions that are not on their key and not confirmed as a deviation.
func (a App) tableFindings(keys *tui.Keymap) []finding {
	var out []finding
	for _, id := range standards {
		key := standardKey(id)
		if _, ok := a.deviation(id); ok || slices.Contains(keys.Keys(id), key) {
			continue
		}
		out = append(out, finding{Rule: RuleStandard, Item: string(id), Text: fmt.Sprintf("the standard key %q does not trigger this action; "+
			"a deliberate choice goes into App.Deviations once, with the key used instead and a short reason", key)})
	}
	return out
}

// deviationProblems are the deviations that confirm nothing. keys is nil where no screen ran.
func (a App) deviationProblems(keys *tui.Keymap) []string {
	var out []string
	seen := map[tui.ActionID]bool{}
	for _, d := range a.Deviations {
		name := fmt.Sprintf("rule %s: the deviation for %q", RuleStandard, d.Action)
		key := standardKey(d.Action)
		switch {
		case !slices.Contains(standards, d.Action):
			out = append(out, name+" names no action the rule asks for; remove it")
		case seen[d.Action]:
			out = append(out, name+" is listed twice")
		case strings.TrimSpace(d.Reason) == "":
			out = append(out, name+" has no reason")
		case d.Key == key, keys != nil && slices.Contains(keys.Keys(d.Action), key):
			out = append(out, fmt.Sprintf("%s is none, the action is on its standard key %q; remove it", name, key))
		case d.Key != "":
			if _, err := KeyPress(d.Key); err != nil {
				out = append(out, fmt.Sprintf("%s: %v", name, err))
			}
		}
		seen[d.Action] = true
	}
	return out
}

// actionFindings are the actions of the table without a short name or a sentence in a language.
func (a App) actionFindings(keys *tui.Keymap) []finding {
	kit := tui.ModuleCatalog()
	var out []finding
	for _, action := range keys.Actions() {
		for _, lang := range a.Languages {
			for _, text := range []struct {
				name string
				id   tui.TextID
			}{{"short name (Action.Help)", action.Help}, {"sentence (Action.Explain)", action.Explain}} {
				if strings.TrimSpace(a.Catalogs[lang][text.id]) == "" && strings.TrimSpace(kit[lang][text.id]) == "" {
					out = append(out, finding{Rule: RuleAction, Item: string(action.ID), Env: Env{Language: lang}, Text: "no " + text.name})
				}
			}
		}
	}
	return out
}

// place is one cell of the screen.
type place struct{ x, y int }

// effect is what one input did to a freshly opened screen.
type effect struct {
	state, look string
	quit        bool
	// stays reports that the screen still names the same keys.
	stays bool
	// acted reports that anything happened: another picture, a message the program gave itself, or its end.
	acted bool
	// panicked is the first line of a panic.
	panicked string
}

func (e effect) same(o effect) bool { return e.state == o.state && e.quit == o.quit }

// user presses and clicks on one screen at one size.
type user struct {
	app    App
	t      testing.TB
	screen Screen
	env    Env
	// p is an opened program nothing has happened to, nil where the next input needs a new one.
	p       *Program
	state   string
	look    string
	found   []finding
	keyed   map[string]effect
	clicked map[place]effect
	// page names the actions the key table lets act here, so screens that show one page in other states are known.
	page string
	uses *uses
}

// uses are what the screens of an application proved between them. A key may do nothing in one state of a page, such
// as the one that stops what is not running; it counts as dead only where it acts in no state that Check sees.
type uses struct {
	worked map[string]bool
	doubts []doubt
}

// doubt is a finding that holds unless one of its proofs worked.
type doubt struct {
	finding
	proofs []string
}

// open are the doubts nothing refuted. Where not every screen ran, undecided are the ones another screen of the same
// page could still refute.
func (u *uses) open(all bool) (found, undecided []finding) {
	for _, d := range u.doubts {
		switch {
		case slices.ContainsFunc(d.proofs, func(p string) bool { return u.worked[p] }):
		case all || len(d.proofs) == 1:
			found = append(found, d.finding)
		default:
			undecided = append(undecided, d.finding)
		}
	}
	return found, undecided
}

func (u *uses) merge(o *uses) {
	maps.Copy(u.worked, o.worked)
	u.doubts = append(u.doubts, o.doubts...)
}

// proofs name a rule and an action on this screen and, for a page, on the others that show it.
func (u *user) proofs(rule string, id tui.ActionID) []string {
	out := []string{rule + " " + string(id) + " screen " + u.screen.ID}
	if !u.screen.Window {
		out = append(out, rule+" "+string(id)+" page "+u.page)
	}
	return out
}

func (u *user) worked(rule string, id tui.ActionID) {
	for _, p := range u.proofs(rule, id) {
		u.uses.worked[p] = true
	}
}

// doubt is add for a finding another state of the screen may refute.
func (u *user) doubt(rule string, id tui.ActionID, format string, args ...any) {
	u.add(rule, string(id), format, args...)
	last := len(u.found) - 1
	u.uses.doubts = append(u.uses.doubts, doubt{u.found[last], u.proofs(rule, id)})
	u.found = u.found[:last]
}

// roomy is a size at which the action bar of a page has room for every hint.
var roomy = [2]int{400, 24}

// use presses the keys and clicks the targets of a screen at the smallest and at a roomy size and returns the
// findings, what is still in doubt and the key table.
func (a App) use(t testing.TB, screen Screen) ([]finding, *uses, *tui.Keymap) {
	var found []finding
	all := &uses{worked: map[string]bool{}}
	var keys *tui.Keymap
	for _, size := range [][2]int{{a.Width, a.Height}, roomy} {
		u := &user{app: a, t: t, screen: screen, keyed: map[string]effect{}, clicked: map[place]effect{}, uses: all,
			env: Env{Screen: screen.ID, Language: a.Languages[0], Width: size[0], Height: size[1], Environ: environ(true)}}
		p := u.open()
		keys = p.Keys()
		u.check(p, size == roomy)
		found = append(found, u.found...)
	}
	return found, all, keys
}

func (u *user) add(rule, item, format string, args ...any) {
	u.found = append(u.found, finding{Rule: rule, Item: item, Env: u.env, Text: fmt.Sprintf(format, args...)})
}

// open is a program on the screen that nothing has happened to.
func (u *user) open() *Program {
	u.t.Helper()
	if u.p != nil {
		return u.p
	}
	first := u.state == ""
	u.p = u.screen.Open(u.t, u.env)
	for name, missing := range map[string]bool{"Mouse": u.p.opts.Mouse == nil, "Keys": u.p.opts.Keys == nil, "Hints": u.p.opts.Hints == nil,
		"Input": u.p.opts.Input == nil, "Look": u.p.opts.Look == nil} {
		if missing {
			u.t.Fatalf("%s: Check needs Options.%s", u.env, name)
		}
	}
	state := u.p.state()
	if first {
		u.state, u.look = state, u.p.opts.Look(u.p.model)
	} else if state != u.state {
		u.t.Fatalf("%s: the screen opens differently each time, so a key and a click cannot be compared; invented data has to stay the same, "+
			"or Options.State leaves out what differs: %s", u.env, difference(u.state, state))
	}
	return u.p
}

// state is what a key and a click must leave alike.
func (p *Program) state() string {
	if p.opts.State != nil {
		return p.opts.State(p.model)
	}
	return p.View()
}

func difference(a, b string) string {
	la, lb := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range min(len(la), len(lb)) {
		if la[i] != lb[i] {
			plain := func(line string) string {
				return ansi.Truncate(strings.Join(strings.Fields(ansi.Strip(line)), " "), 80, "...")
			}
			if plain(la[i]) == plain(lb[i]) {
				return fmt.Sprintf("line %d, %q, looks different", i+1, plain(la[i]))
			}
			return fmt.Sprintf("line %d reads %q and %q", i+1, plain(la[i]), plain(lb[i]))
		}
	}
	if len(la) == len(lb) {
		return "the program ends in one case only"
	}
	return "another number of lines"
}

// do gives msgs to a program on the untouched screen. Only what follows from the message at index from on counts as
// acted.
func (u *user) do(from int, msgs ...tea.Msg) (e effect) {
	u.t.Helper()
	p := u.open()
	before, answers, hints, input := u.state, p.answers, p.Hints(), p.opts.Input(p.model)
	defer func() {
		if r := recover(); r != nil {
			e, u.p = effect{acted: true, panicked: strings.SplitN(fmt.Sprint(r), "\n", 2)[0]}, nil
		}
	}()
	u.p = nil
	opened := answers
	for i, msg := range msgs {
		if i == from && i > 0 {
			before, answers = p.state(), p.answers
		}
		p.Send(msg)
	}
	e = effect{state: p.state(), look: p.opts.Look(p.model), quit: p.quit}
	e.stays = input == p.opts.Input(p.model) && slices.Equal(hints, p.Hints())
	e.acted = e.quit || e.state != before || p.answers != answers
	if !e.quit && e.state == u.state && p.answers == opened {
		u.p = p
	}
	return e
}

func (u *user) press(names ...string) effect {
	u.t.Helper()
	var msgs []tea.Msg
	for _, name := range names {
		msg, err := KeyPress(name)
		if err != nil {
			u.t.Fatalf("%s: %v", u.env, err)
		}
		msgs = append(msgs, msg)
	}
	if len(names) != 1 {
		return u.do(len(msgs)-1, msgs...)
	}
	if _, ok := u.keyed[names[0]]; !ok {
		u.keyed[names[0]] = u.do(0, msgs...)
	}
	return u.keyed[names[0]]
}

// click presses and releases the left button, since a selection of text holds the press back until the release.
func (u *user) click(at place) effect {
	u.t.Helper()
	if _, ok := u.clicked[at]; !ok {
		u.clicked[at] = u.do(0, tea.MouseClickMsg{X: at.x, Y: at.y, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: at.x, Y: at.y, Button: tea.MouseLeft})
	}
	return u.clicked[at]
}

// shown is an action the screen names, with the focus under which its keys have to act.
type shown struct {
	id    tui.ActionID
	input tui.InputFocus
	where string
}

// check applies the rules that use the screen.
func (u *user) check(p *Program, wide bool) {
	u.t.Helper()
	keys, input, hints := p.Keys(), p.opts.Input(p.model), p.Hints()
	if keys == nil {
		u.t.Fatalf("%s: Options.Keys returned no key table", u.env)
	}
	u.page = pageOf(keys)
	targets := u.targets(p)
	acting := func(id tui.ActionID, focus tui.InputFocus) []string {
		return slices.DeleteFunc(keys.Keys(id), func(name string) bool {
			msg, err := KeyPress(name)
			return err != nil || !keys.Is(msg, id, focus)
		})
	}

	var named []shown
	name := func(id tui.ActionID, focus tui.InputFocus, where string) {
		if !slices.ContainsFunc(named, func(s shown) bool { return s.id == id }) {
			named = append(named, shown{id, focus, where})
		}
	}
	for _, h := range hints {
		focus := input
		if h.WhileTyping && input == tui.InputText {
			focus = tui.InputNavigation
		}
		if h.Action == "" || len(acting(h.Action, focus)) == 0 {
			continue
		}
		name(h.Action, focus, "a hint")
		// A move stands in no key line, so the screen need not offer a place for it.
		if h.Kind == tui.HintAlways || wide && !u.screen.Window && h.Kind != tui.HintNavigation {
			// Hints that read the same share a button, which runs the first of them.
			if !slices.ContainsFunc(targets, func(t target) bool {
				return t.hit.Action == h.Action || slices.ContainsFunc(hints, func(o tui.Hint) bool {
					return o.Action == t.hit.Action && o.Label == h.Label && o.Kind == h.Kind && h.Label != ""
				})
			}) {
				u.add(RuleMouse, string(h.Action), "the screen names the key of this action, but no place of it takes a click for it")
			}
		}
	}
	for _, t := range targets {
		if t.hit.Action != "" && len(acting(t.hit.Action, input)) > 0 {
			name(t.hit.Action, input, "a click target")
		}
	}
	for _, id := range u.overview(keys) {
		if len(acting(id, input)) > 0 {
			name(id, input, "the action overview")
		}
	}
	u.keys(keys, named, acting)
	u.clicks(targets, acting, input)
	u.crashes(targets)
	u.standard(keys, input)
	u.looks(keys, targets, !wide)
}

// pageOf names the actions that act where nothing is typed.
func pageOf(keys *tui.Keymap) string {
	var ids []string
	for _, a := range keys.Actions() {
		if slices.ContainsFunc(keys.Keys(a.ID), func(name string) bool {
			msg, err := KeyPress(name)
			return err == nil && keys.Is(msg, a.ID, tui.InputNavigation)
		}) {
			ids = append(ids, string(a.ID))
		}
	}
	return strings.Join(ids, " ")
}

// target is one thing a click can hit and the first cell that hits it.
type target struct {
	hit tui.MouseResult
	at  place
}

func (u *user) targets(p *Program) []target {
	var out []target
	seen := map[tui.MouseResult]bool{}
	mouse := p.Mouse()
	for y := range u.env.Height {
		for x := range u.env.Width {
			hit := mouse.Hit(x, y)
			if hit.Handled && !seen[hit] {
				seen[hit] = true
				out = append(out, target{hit, place{x, y}})
			}
		}
	}
	return out
}

// overview are the actions the action overview lists over the screen.
func (u *user) overview(keys *tui.Keymap) []tui.ActionID {
	u.t.Helper()
	for _, id := range []tui.ActionID{tui.ActionActionsF4, tui.ActionActions} {
		key := u.app.keyOf(id, keys)
		if key == "" {
			continue
		}
		p := u.open()
		if p.opts.Overview == nil {
			u.t.Fatalf("%s: Check needs Options.Overview, since the key table has an action overview", u.env)
		}
		msg, err := KeyPress(key)
		if err != nil {
			return nil // deviationProblems reports it
		}
		u.p = nil
		p.Send(msg)
		o := p.opts.Overview(p.model)
		if o == nil {
			continue
		}
		ids := o.Actions()
		// An overview that took the place of the window lists the keys of the page behind.
		if back := u.app.keyOf(tui.ActionBack, keys); u.screen.Window && back != "" && u.press(key, back).state != u.state {
			return nil
		}
		return ids
	}
	return nil
}

// keys checks that every key the screen names acts. A key that does nothing where the screen opens, such as the one
// back to the first entry or the one that stops what is not running, has to act after another key of the screen.
func (u *user) keys(table *tui.Keymap, named []shown, acting func(tui.ActionID, tui.InputFocus) []string) {
	u.t.Helper()
	moves := map[tui.ActionID]bool{}
	for _, a := range table.Actions() {
		moves[a.ID] = a.Level == tui.LevelMove
	}
	var before []string
	for _, s := range named {
		for _, key := range acting(s.id, s.input) {
			if e := u.press(key); e.acted && e.panicked == "" && !e.quit && (moves[s.id] || e.stays) {
				before = append(before, key)
			}
		}
	}
	for _, s := range named {
		for _, key := range acting(s.id, s.input) {
			e := u.press(key)
			switch {
			case e.panicked != "":
				u.add(RuleKey, string(s.id), "the key %q panics: %s", key, e.panicked)
			case u.uses.worked[u.proofs(RuleKey, s.id)[0]]: // at the other size
			case e.acted || slices.ContainsFunc(before, func(first string) bool { return first != key && u.press(first, key).acted }):
				u.worked(RuleKey, s.id)
			default:
				u.doubt(RuleKey, s.id, "the screen names the key %q in %s, but it does nothing", key, s.where)
			}
		}
	}
}

// clicks checks that a click on the key or the button of an action does what the key does. A target with an item,
// such as a row of a list, belongs to its part, which may mark the item first.
func (u *user) clicks(targets []target, acting func(tui.ActionID, tui.InputFocus) []string, input tui.InputFocus) {
	u.t.Helper()
	for _, t := range targets {
		if t.hit.Action == "" || t.hit.Item != "" {
			continue
		}
		e := u.click(t.at)
		at := fmt.Sprintf("a click on column %d, line %d", t.at.x+1, t.at.y+1)
		if e.panicked != "" {
			u.add(RuleMouse, string(t.hit.Action), "%s panics: %s", at, e.panicked)
			continue
		}
		keys := acting(t.hit.Action, input)
		switch {
		case len(keys) == 0 && !e.acted:
			u.add(RuleMouse, string(t.hit.Action), "%s does nothing", at)
		case len(keys) == 0:
		case e.same(u.press(keys[0])):
			u.worked(RuleMouse, t.hit.Action)
		case t.hit.Zone != "":
			// The click also moves the focus into its part, so the key has to do the same from there.
			u.doubt(RuleMouse, t.hit.Action, "%s does not do what the key %q does: %s", at, keys[0], difference(u.press(keys[0]).state, e.state))
		default:
			u.add(RuleMouse, string(t.hit.Action), "%s does not do what the key %q does: %s", at, keys[0], difference(u.press(keys[0]).state, e.state))
		}
	}
}

// crashes clicks and turns the wheel on every target and on cells all over the screen, one after the other in the
// same program.
func (u *user) crashes(targets []target) {
	u.t.Helper()
	const across, down = 5, 3
	var at []place
	for j := range down + 1 {
		for i := range across + 1 {
			at = append(at, place{i * (u.env.Width - 1) / across, j * (u.env.Height - 1) / down})
		}
	}
	for _, t := range targets {
		at = append(at, t.at)
	}
	var last place
	defer func() {
		u.p = nil
		if r := recover(); r != nil {
			u.add(RuleMouse, "", "the mouse on column %d, line %d panics: %s", last.x+1, last.y+1, strings.SplitN(fmt.Sprint(r), "\n", 2)[0])
		}
	}()
	for _, last = range at {
		p := u.open()
		p.Send(tea.MouseWheelMsg{X: last.x, Y: last.y, Button: tea.MouseWheelDown})
		p.Click(last.x, last.y)
		if p.quit {
			u.p = nil
		}
	}
}

// standard checks that the standard keys, or the keys chosen instead, act on the screen.
func (u *user) standard(keys *tui.Keymap, input tui.InputFocus) {
	u.t.Helper()
	ids := everywhere
	switch {
	case input == tui.InputKeyCapture || input == tui.InputNativeTerminal:
		ids = nil
	case input == tui.InputNavigation && !u.screen.Window:
		ids = slices.Concat(onPages, everywhere)
	}
	var openers []string
	for _, id := range ids {
		key := u.app.keyOf(id, keys)
		if key == "" {
			continue
		}
		if _, err := KeyPress(key); err != nil {
			continue // deviationProblems reports it
		}
		e := u.press(key)
		switch {
		case e.panicked != "":
			u.add(RuleStandard, string(id), "the key %q panics: %s", key, e.panicked)
		case !e.acted:
			u.add(RuleStandard, string(id), "the key %q does nothing here", key)
		case id != tui.ActionQuit && !e.quit:
			openers = append(openers, key)
		}
	}
	back := u.app.keyOf(tui.ActionBack, keys)
	if _, err := KeyPress(back); back == "" || err != nil {
		return
	}
	if u.screen.Window {
		if e := u.press(back); !e.acted {
			u.add(RuleStandard, string(tui.ActionBack), "the key %q does nothing here", back)
		}
		return
	}
	for _, key := range openers {
		if e := u.press(key, back); e.state != u.state || e.quit {
			u.add(RuleStandard, string(tui.ActionBack), "the key %q does not lead back from what %q opens: %s", back, key, difference(u.state, e.state))
		}
	}
}

// looks checks that no key of the table and no click on the header changes the theme or the language.
func (u *user) looks(keys *tui.Keymap, targets []target, pressKeys bool) {
	u.t.Helper()
	if u.screen.Settings {
		return
	}
	names := map[string]bool{}
	for _, a := range keys.Actions() {
		if !pressKeys {
			break // a key does the same at every size
		}
		for _, key := range a.DefaultKeys {
			names[key] = true
		}
	}
	for _, key := range slices.Sorted(maps.Keys(names)) {
		if _, err := KeyPress(key); err != nil {
			continue
		}
		if e := u.press(key); e.panicked == "" && e.look != u.look {
			u.add(RuleLook, key, "the key %q changes the theme or the language, which belongs on the settings page", key)
		}
	}
	for _, t := range targets {
		if t.at.y != 0 {
			continue
		}
		if e := u.click(t.at); e.panicked == "" && e.look != u.look {
			u.add(RuleLook, string(t.hit.Action), "a click on column %d of the header changes the theme or the language, which belongs on the settings page", t.at.x+1)
		}
	}
}
