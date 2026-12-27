package snippetmanage

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// ScreenID is the screen ID of the help for the panel.
const ScreenID = "snippetmanage"

// Keys are the actions of the key table the panel reads.
type Keys struct {
	// Form are the keys of the forms. The page uses Up, Down, Next, Prev, PageUp, PageDown, Enter, Toggle and Back
	// of them too. Save sends a form. All are required but Info, which is not used.
	Form tui.FormKeys
	// Confirm and Cancel answer the questions before disconnecting and removing, actions of the level
	// tui.LevelConfirm.
	Confirm, Cancel tui.ActionID
}

// Spec is what the panel shows and the keys it reads.
type Spec struct {
	Keys Keys
	// Manager holds the sources. Required.
	Manager *snippetsource.Manager
	// Changed is called in Handle after an action that may have changed the sources, so that the application reads
	// its list again. Optional.
	Changed func()
}

// manager is what a panel needs of a *snippetsource.Manager. Tests put failures in its place.
type manager interface {
	Overview(context.Context) (snippetsource.Overview, error)
	CheckInput(name, address string) (snippetsource.Input, error)
	Connect(ctx context.Context, address string) *snippetsource.Attempt
	Add(ctx context.Context, name, address string) *snippetsource.Attempt
	Resume(context.Context, *snippetsource.Attempt) *snippetsource.Attempt
	Abandon(context.Context, *snippetsource.Attempt) error
	Sync(ctx context.Context, name string) error
	Disconnect(ctx context.Context, name string) error
	Remove(ctx context.Context, name string, discard bool) error
	RemoveToken(ctx context.Context, host string) error
	SetEnabled(ctx context.Context, name string, enabled bool) (*snippetsource.Attempt, error)
	Impact(ctx context.Context, name string) (snippetsource.Impact, error)
	SetToken(ctx context.Context, host, user string, token []byte) error
	DeployKey(ctx context.Context, name string) (string, error)
	AcceptHostKey(ctx context.Context, name string, key snippetsync.HostKey) error
}

// jobKind is what a running action does, which names it on the screen.
type jobKind int

const (
	jobSync jobKind = iota
	jobConnect
	jobAdd
	jobSwitch
	jobDisconnect
	jobRemove
	jobToken
	jobImpact
	jobAbandon
	jobCheck
	jobSetToken
	jobDeployKey
	jobAccept
)

// givesAccess says that the job is part of giving access and belongs to the open flow.
func (k jobKind) givesAccess() bool { return k == jobSetToken || k == jobDeployKey || k == jobAccept }

// job is one running call of the manager. A reply counts only while its job is the one of its key.
type job struct {
	key, name string
	kind      jobKind
	then      jobKind // what the question after a jobImpact is about
	cancel    context.CancelFunc
	cancelled bool
}

// result is what a call of the manager returns.
type result struct {
	attempt *snippetsource.Attempt
	err     error
	impact  snippetsource.Impact
	input   snippetsource.Input
	public  string // of a deploy key
}

type doneMsg struct {
	panel *Panel
	job   *job
	res   result
}

type loadedMsg struct {
	panel    *Panel
	seq      int
	overview snippetsource.Overview
	err      error
}

type tickMsg struct{ panel *Panel }

const tickStep = 120 * time.Millisecond

// notice is the message about the last action, shown in the block of key, or at the top.
type notice struct {
	key string
	msg tui.Message
}

// Panel is the management of the sources of snippets: the overview, the forms to connect and add, the questions before
// disconnecting and removing, and the progress of a connection. It is a tui.Modal and also a part of a page of the
// application. See the package comment.
type Panel struct {
	spec Spec
	m    manager
	keys *tui.Keymap
	text tui.Translator

	overview snippetsource.Overview
	loaded   bool
	loadErr  error
	loadSeq  int
	stopLoad context.CancelFunc

	jobs     map[string]*job
	pending  []tea.Cmd
	ticking  bool
	spin     int
	closed   bool
	focused  bool
	notice   *notice
	focus    string // ID of the control with the focus
	at       int    // where it stood, for when that control goes away
	controls []control
	area     *tui.ScrollArea
	follow   bool // bring the focused control into view at the next drawing

	form *connectForm
	// token is the open form for a token, over the flow.
	token *tokenForm
	// checkedFor are the values of the form the running check is about.
	checkedFor string
	flow       *flow
	ask        *question
	window     *tui.Window
}

// New returns a Panel. Start loads it.
func New(spec Spec, keys *tui.Keymap, text tui.Translator) (*Panel, error) {
	if spec.Manager == nil {
		return nil, errors.New("snippet management: the manager is required")
	}
	return newPanel(spec, spec.Manager, keys, text)
}

func newPanel(spec Spec, m manager, keys *tui.Keymap, text tui.Translator) (*Panel, error) {
	if keys == nil || text == nil {
		return nil, errors.New("snippet management needs a key table and a translator")
	}
	k := spec.Keys
	var errs []error
	for name, id := range map[string]tui.ActionID{
		"up": k.Form.Up, "down": k.Form.Down, "next": k.Form.Next, "previous": k.Form.Prev,
		"page up": k.Form.PageUp, "page down": k.Form.PageDown, "left": k.Form.Left, "right": k.Form.Right,
		"first": k.Form.First, "last": k.Form.Last, "enter": k.Form.Enter, "toggle": k.Form.Toggle,
		"save": k.Form.Save, "back": k.Form.Back, "confirm": k.Confirm, "cancel": k.Cancel,
	} {
		if id == "" || len(keys.Keys(id)) == 0 {
			errs = append(errs, fmt.Errorf("snippet management: the %s key %q is no action with a key", name, id))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	area, err := tui.NewScrollArea(tui.ScrollAreaSpec{Keys: tui.ScrollAreaKeys{Up: k.Form.Up, Down: k.Form.Down,
		PageUp: k.Form.PageUp, PageDown: k.Form.PageDown}}, keys)
	if err != nil {
		return nil, err
	}
	p := &Panel{spec: spec, m: m, keys: keys, text: text, jobs: map[string]*job{}, focused: true, area: area}
	// The form and the dialog check their keys themselves; an invalid table fails here and not at the first use.
	if _, err := p.newForm(false); err != nil {
		return nil, err
	}
	if _, err := p.newQuestion(tui.DialogSpec{Title: TextTitle, Question: "?", Consequence: "."}, k.Confirm, TextButtonRemove); err != nil {
		return nil, err
	}
	return p, nil
}

// SetFocused says whether the page of the application gives the panel the keys, so that it draws its focus. The
// default is true.
func (p *Panel) SetFocused(on bool) { p.focused = on }

// Open shows the panel as a window of s and returns the command that loads it. Back closes it.
func (p *Panel) Open(s *tui.WindowStack) tea.Cmd {
	p.window = s.Open(p, func(act tui.ActionID) (tea.Cmd, bool) {
		if act != p.spec.Keys.Form.Back {
			return p.TakeCmd(), false
		}
		p.Close()
		return nil, true
	}).Screen(ScreenID)
	return p.Start()
}

// Start shows the overview and returns the command that reads it. The application calls it when the panel comes into
// view and hands every message to Handle.
func (p *Panel) Start() tea.Cmd {
	p.closed = false
	p.dropToken()
	p.form, p.flow, p.ask, p.notice = nil, nil, nil, nil
	p.focus, p.at, p.follow = "", 0, false
	p.area.SetOffset(0)
	p.load()
	return p.TakeCmd()
}

// Close cancels every running action without waiting for it, and drops what was typed. Messages of those actions
// that Handle gets later change nothing but the list of the application.
func (p *Panel) Close() {
	p.closed = true
	for _, j := range p.jobs {
		j.cancelled = true
		j.cancel()
	}
	if p.stopLoad != nil {
		p.stopLoad()
	}
	p.loadSeq++
	p.dropToken()
	p.form, p.flow, p.ask, p.notice = nil, nil, nil, nil
	p.pending = nil
	p.window.Close()
}

// TakeCmd returns the commands of the calls the last input started, or nil. The application runs it after every
// input it gave the panel, also after those of a tui.WindowStack.
func (p *Panel) TakeCmd() tea.Cmd {
	if len(p.pending) == 0 {
		return nil
	}
	cmds := p.pending
	p.pending = nil
	if len(cmds) == 1 {
		return cmds[0]
	}
	return tea.Batch(cmds...)
}

// Handle takes the message of a command of the panel and returns the next one. handled is false for any other
// message. The application hands it every message, also after Close.
func (p *Panel) Handle(msg tea.Msg) (cmd tea.Cmd, handled bool) {
	switch m := msg.(type) {
	case loadedMsg:
		if m.panel != p {
			return nil, false
		}
		if m.seq == p.loadSeq && !p.closed {
			p.loaded, p.loadErr, p.overview = true, m.err, m.overview
		}
	case doneMsg:
		if m.panel != p {
			return nil, false
		}
		p.done(m)
	case tickMsg:
		if m.panel != p {
			return nil, false
		}
		p.ticking = false
		p.spin++
		p.tick()
	default:
		return nil, false
	}
	return p.TakeCmd(), true
}

// load reads the overview again. Only the reply of the last read counts.
func (p *Panel) load() {
	if p.stopLoad != nil {
		p.stopLoad()
	}
	p.loadSeq++
	ctx, cancel := context.WithCancel(context.Background())
	p.stopLoad = cancel
	seq, m := p.loadSeq, p.m
	p.pending = append(p.pending, func() tea.Msg {
		o, err := m.Overview(ctx)
		return loadedMsg{p, seq, o, err}
	})
}

// start runs a call for key, unless one runs for it already.
func (p *Panel) start(key, name string, kind jobKind, run func(context.Context) result) *job {
	key = strings.ToLower(key)
	if old := p.jobs[key]; old != nil && !old.cancelled {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	j := &job{key: key, name: name, kind: kind, cancel: cancel}
	p.jobs[key] = j
	p.pending = append(p.pending, func() tea.Msg { return doneMsg{p, j, run(ctx)} })
	p.tick()
	return j
}

func (p *Panel) tick() {
	if p.ticking || p.closed || len(p.jobs) == 0 {
		return
	}
	p.ticking = true
	p.pending = append(p.pending, tea.Tick(tickStep, func(time.Time) tea.Msg { return tickMsg{p} }))
}

// done takes the reply of a job. A reply of a cancelled or replaced one only reads the state again.
func (p *Panel) done(m doneMsg) {
	j := m.job
	current := p.jobs[j.key] == j
	if current {
		delete(p.jobs, j.key)
	}
	j.cancel()
	switch j.kind {
	case jobImpact, jobCheck, jobToken, jobSetToken:
	default:
		if p.spec.Changed != nil {
			p.spec.Changed()
		}
	}
	if p.closed {
		return
	}
	if !current || j.cancelled {
		if p.token != nil && p.token.key == j.key {
			p.token.form.WipeSecrets() // nothing typed outlives an overtaken reply
		}
		if j.kind != jobImpact && j.kind != jobCheck {
			p.load()
		}
		return
	}
	switch j.kind {
	case jobImpact:
		p.impacted(j, m.res)
	case jobCheck:
		p.checked(m.res)
	case jobConnect, jobAdd:
		p.connected(j, m.res.attempt)
		p.load()
	case jobSwitch:
		if a := m.res.attempt; a != nil && a.Outcome != snippetsource.Connected && p.idle() {
			p.block(j, a.Problem, a)
		} else {
			p.report(j.key, m.res.err, "")
		}
		p.load()
	case jobSync:
		var problem *snippetsource.Problem
		if errors.As(m.res.err, &problem) && needsPerson(problem) && p.idle() {
			p.block(j, problem, nil)
		} else {
			p.report(j.key, m.res.err, TextSynced)
		}
		p.load()
	case jobSetToken, jobDeployKey, jobAccept:
		p.accessed(j, m.res)
		p.load()
	default:
		p.report(j.key, m.res.err, map[jobKind]tui.TextID{jobDisconnect: TextDisconnected, jobRemove: TextRemoved,
			jobToken: TextTokenRemoved, jobAbandon: TextGivenUp}[j.kind])
		p.load()
	}
}

// needsPerson says that the problem waits for access or for the key of a server.
func needsPerson(p *snippetsource.Problem) bool {
	return len(p.Ways) > 0 || p.Kind == snippetsource.ProblemUnknownHostKey
}

// idle says that the overview shows, so that a reply may put something over it.
func (p *Panel) idle() bool { return p.form == nil && p.token == nil && p.flow == nil && p.ask == nil }

// report sets the notice of an action: what went wrong, or success.
func (p *Panel) report(key string, err error, success tui.TextID) {
	switch {
	case err != nil:
		p.notice = &notice{key, tui.Message{Kind: tui.MessageError, Text: p.describe(err)}}
	case success != "":
		p.notice = &notice{key, tui.Message{Kind: tui.MessageResult, Text: p.text.Lookup(success)}}
	}
}

// Update takes a key press. The action Keys.Form.Back says that the application leaves the panel.
func (p *Panel) Update(msg tea.KeyPressMsg) (tui.ActionID, bool) {
	k := p.spec.Keys.Form
	switch {
	case p.token != nil:
		act, handled := p.token.form.Update(msg)
		return "", p.onToken(act) || handled || act != ""
	case p.form != nil:
		act, handled := p.form.form.Update(msg)
		p.form.suggest()
		return "", p.onForm(act) || handled || act != ""
	case p.ask != nil:
		answer, handled := p.ask.dialog.Update(msg)
		if answer == "" && p.keys.Is(msg, k.Back, p.ask.dialog.Input()) {
			answer, handled = p.spec.Keys.Cancel, true
		}
		p.answered(answer)
		return "", handled
	}
	for _, id := range []tui.ActionID{k.Up, k.Down, k.Next, k.Prev, k.Enter, k.Toggle, k.PageUp, k.PageDown, k.Back} {
		if p.keys.Is(msg, id, tui.InputNavigation) {
			return p.act(id)
		}
	}
	return "", false
}

// act runs one of the actions of a page as its key does.
func (p *Panel) act(id tui.ActionID) (tui.ActionID, bool) {
	k := p.spec.Keys.Form
	switch id {
	case k.Up, k.Prev:
		p.build()
		if id == k.Up && p.at == 0 && p.area.Offset() == 0 {
			return "", false // above the first control the application goes on, as above a form
		}
		p.move(-1)
	case k.Down, k.Next:
		p.move(1)
	case k.Enter, k.Toggle:
		p.press(p.focus)
	case k.PageUp, k.PageDown:
		p.area.Act(id)
	case k.Back:
		if p.flow == nil {
			return id, true
		}
		p.leaveFlow()
	default:
		return "", false
	}
	return "", true
}

// Click takes a click on a target the panel drew.
func (p *Panel) Click(r tui.MouseResult) (tui.ActionID, bool) {
	k := p.spec.Keys
	switch {
	case p.token != nil:
		act, handled := p.token.form.Click(r)
		if act == "" && r.Item == "" && r.Action == k.Form.Back {
			act = r.Action
		}
		return "", p.onToken(act) || handled || act != ""
	case p.form != nil:
		act, handled := p.form.form.Click(r)
		if act == "" && r.Item == "" && r.Action == k.Form.Back {
			act = r.Action
		}
		return "", p.onForm(act) || handled || act != ""
	case p.ask != nil:
		answer, handled := p.ask.dialog.Click(r)
		if !handled && r.Action == k.Form.Back {
			answer, handled = k.Cancel, true
		}
		p.answered(answer)
		return "", handled
	}
	if id, ok := strings.CutPrefix(r.Item, controlRef); ok {
		p.focus = id
		p.press(id)
		return "", true
	}
	if r.Item == "" && r.Action != "" {
		return p.act(r.Action)
	}
	return "", false
}

// move takes the focus to the next or previous control.
func (p *Panel) move(by int) {
	p.build()
	if len(p.controls) == 0 {
		return
	}
	at := p.index()
	p.at = min(max(at+by, 0), len(p.controls)-1)
	p.focus = p.controls[p.at].id
	p.follow = true
}

func (p *Panel) index() int {
	return max(slices.IndexFunc(p.controls, func(c control) bool { return c.id == p.focus }), 0)
}

// press runs the control with id, if it is on the page.
func (p *Panel) press(id string) {
	p.build()
	for _, c := range p.controls {
		if c.id == id {
			p.notice = nil
			if p.flow != nil {
				p.flow.note, p.flow.info = "", ""
			}
			c.run()
			return
		}
	}
}

// Wheel scrolls what is shown.
func (p *Panel) Wheel(steps int) {
	switch {
	case p.token != nil:
		p.token.form.Wheel(steps)
	case p.form != nil:
		p.form.form.Wheel(steps)
	case p.ask != nil:
		p.ask.dialog.Wheel(steps)
	default:
		p.area.Wheel(steps)
	}
}

// Paste inserts text into the field being typed.
func (p *Panel) Paste(text string) bool {
	if p.token != nil {
		return p.token.form.Paste(text)
	}
	if p.form == nil {
		return false
	}
	ok := p.form.form.Paste(text)
	p.form.suggest()
	return ok
}

// Input is the input focus the panel reads keys in.
func (p *Panel) Input() tui.InputFocus {
	switch {
	case p.token != nil:
		return p.token.form.Input()
	case p.form != nil:
		return p.form.form.Input()
	case p.ask != nil:
		return p.ask.dialog.Input()
	}
	return tui.InputNavigation
}

// Hints are the keys of what is shown, for the footer or the key line.
func (p *Panel) Hints() []tui.Hint {
	switch {
	case p.token != nil:
		return p.token.form.Hints()
	case p.form != nil:
		return p.form.form.Hints()
	case p.ask != nil:
		return p.ask.dialog.Hints()
	}
	k := p.spec.Keys.Form
	return []tui.Hint{{Action: k.Enter, Label: tui.TextKeyChoose}, {Action: k.Back, Label: tui.TextKeyBack},
		{Action: k.Up, Label: tui.TextKeyUp, Kind: tui.HintNavigation}, {Action: k.Down, Label: tui.TextKeyDown, Kind: tui.HintNavigation}}
}

// title is the title of what is shown.
func (p *Panel) title() string {
	if p.flow != nil {
		return p.text.Lookup(p.flow.title)
	}
	return p.text.Lookup(TextTitle)
}

// View draws the panel as the content of a workspace of width by height cells.
func (p *Panel) View(styles tui.Styles, width, height int) (string, []tui.Target) {
	switch {
	case p.token != nil:
		return p.token.form.View(styles, width, height)
	case p.form != nil:
		return p.form.form.View(styles, width, height)
	case p.ask != nil:
		// A page shows the question framed with its buttons, as long as it fits.
		if view, targets, ok := p.ask.dialog.Overlay(styles, "", width, height, tui.Rect{Width: width, Height: height}); ok {
			return view, targets
		}
		return p.ask.dialog.View(styles, width, height)
	}
	lines, targets := p.render(styles, p.area.ContentWidth(width))
	return p.area.View(styles, lines, targets, width, height)
}

// Overlay draws the panel as a window over screen.
func (p *Panel) Overlay(styles tui.Styles, screen string, width, height int, room tui.Rect) (string, []tui.Target, bool) {
	switch {
	case p.token != nil:
		return p.token.form.Overlay(styles, screen, width, height, room)
	case p.form != nil:
		return p.form.form.Overlay(styles, screen, width, height, room)
	case p.ask != nil:
		return p.ask.dialog.Overlay(styles, screen, width, height, room)
	}
	return styles.OverlayPage(screen, tui.PageWindow{Title: p.title(), Back: p.spec.Keys.Form.Back,
		Hints: p.keys.Hints(p.Hints(), tui.InputNavigation, p.text),
		Body: func(width, rows int) ([]string, []tui.Target) {
			lines, targets := p.render(styles, p.area.ContentWidth(width))
			view, targets := p.area.View(styles, lines, targets, width, min(max(len(lines), 1), rows))
			return strings.Split(view, "\n"), targets
		}}, width, height, room)
}
