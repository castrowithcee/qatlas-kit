package tuitest

import (
	"fmt"
	"io"
	"reflect"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

const (
	defaultTimeout = 10 * time.Second
	loadingPoll    = 10 * time.Millisecond
)

// Env is the place a program runs in: its terminal and its language.
type Env struct {
	// Screen names the screen in the message of a failed test.
	Screen   string
	Language i18n.Lang
	// Width and Height are the size of the terminal; zero is 80 by 24.
	Width, Height int
	// Environ is the environment of the program in the form of os.Environ. It holds only what describes the
	// terminal and its colours.
	Environ []string
}

// ColorProfile is the colour profile of a program under Env, as tui.DetectColorProfile gives it at a terminal.
func (e Env) ColorProfile() tui.ColorProfile { return tui.DetectColorProfile(io.Discard, e.Environ) }

func (e Env) String() string {
	s := fmt.Sprintf("%dx%d", e.Width, e.Height)
	if e.Language != "" {
		s += " " + string(e.Language)
	}
	if e.Screen != "" {
		s = e.Screen + " at " + s
	}
	return s
}

// Options connect a Program with the model it runs; see the package documentation for the defaults. Each function
// gets the model as its last Update returned it.
type Options struct {
	Mouse    func(tea.Model) *tui.MouseMap
	Keys     func(tea.Model) *tui.Keymap
	Hints    func(tea.Model) []tui.Hint
	Input    func(tea.Model) tui.InputFocus
	Overview func(tea.Model) *tui.ActionOverview
	Look     func(tea.Model) string
	State    func(tea.Model) string
	Ticks    func(tea.Msg) bool
	Attach   func(send func(tea.Msg))
	Loading  func(tea.Model) bool
	Timeout  time.Duration
}

// Program is a model that runs without a terminal. Its methods belong to the goroutine of the test.
type Program struct {
	t     testing.TB
	model tea.Model
	env   Env
	opts  Options
	quit  bool
	// answers counts the messages the program gave itself, so a key that only hands something over counts too.
	answers int

	mu     sync.Mutex
	posted []tea.Msg
	wake   chan struct{}
}

// Start initializes model, gives it the size of env and returns it once everything is loaded. It fails t where
// that takes longer than Options.Timeout.
func Start(t testing.TB, model tea.Model, env Env, opts Options) *Program {
	t.Helper()
	if model == nil {
		t.Fatalf("%s: there is no model to start", env)
	}
	if env.Width == 0 && env.Height == 0 {
		env.Width, env.Height = 80, 24
	}
	if env.Width <= 0 || env.Height <= 0 {
		t.Fatalf("%s: the terminal has no room", env)
	}
	if opts.Timeout <= 0 {
		opts.Timeout = defaultTimeout
	}
	p := &Program{t: t, model: model, env: env, opts: opts, wake: make(chan struct{}, 1)}
	if opts.Attach != nil {
		opts.Attach(p.post)
	}
	p.settle(model.Init(), tea.WindowSizeMsg{Width: env.Width, Height: env.Height})
	return p
}

// Send gives msgs to the model one after the other, each once everything the one before started is loaded.
func (p *Program) Send(msgs ...tea.Msg) {
	p.t.Helper()
	for _, msg := range msgs {
		p.settle(nil, msg)
	}
}

// Press is Send for keys, each named as a key table names it: "f2", "ctrl+l", "?", "space", "shift+tab".
func (p *Program) Press(keys ...string) {
	p.t.Helper()
	for _, name := range keys {
		msg, err := KeyPress(name)
		if err != nil {
			p.t.Fatalf("%s: %v", p.env, err)
		}
		p.Send(msg)
	}
}

// Click is Send for a press and release of the left button on a cell, counted from zero.
func (p *Program) Click(x, y int) {
	p.t.Helper()
	p.Send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

// Model is the model as its last Update returned it.
func (p *Program) Model() tea.Model { return p.model }

// Env is the place the program was started in.
func (p *Program) Env() Env { return p.env }

// View is the picture, with its escape sequences.
func (p *Program) View() string { return p.model.View().Content }

// Quit reports whether the program asked to quit; from then on it gets no message.
func (p *Program) Quit() bool { return p.quit }

// Mouse are the click targets of the picture, nil without Options.Mouse.
func (p *Program) Mouse() *tui.MouseMap {
	if p.opts.Mouse == nil {
		return nil
	}
	return p.opts.Mouse(p.model)
}

// Keys is the key table as the screen sees it, nil without Options.Keys.
func (p *Program) Keys() *tui.Keymap {
	if p.opts.Keys == nil {
		return nil
	}
	return p.opts.Keys(p.model)
}

// Hints are what the screen says its keys do, none without Options.Hints.
func (p *Program) Hints() []tui.Hint {
	if p.opts.Hints == nil {
		return nil
	}
	return p.opts.Hints(p.model)
}

// post takes a message from any goroutine.
func (p *Program) post(msg tea.Msg) {
	p.mu.Lock()
	p.posted = append(p.posted, msg)
	p.mu.Unlock()
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *Program) takePosted() []tea.Msg {
	p.mu.Lock()
	defer p.mu.Unlock()
	msgs := p.posted
	p.posted = nil
	return msgs
}

// job is a command with the channel its message arrives on, nil until it runs.
type job struct {
	cmd  tea.Cmd
	done chan tea.Msg
}

func (j *job) start() {
	if j.done != nil {
		return
	}
	j.done = make(chan tea.Msg, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				j.done <- crash(fmt.Sprintf("%v\n%s", r, debug.Stack()))
			}
		}()
		j.done <- j.cmd()
	}()
}

// crash is the panic of a command, which settle raises again on the goroutine of the test.
type crash string

// jobs turns commands into jobs; with now they start at once, else each when its turn comes.
func jobs(cmds []tea.Cmd, now bool) []*job {
	var out []*job
	for _, cmd := range cmds {
		if cmd == nil {
			continue
		}
		j := &job{cmd: cmd}
		if now {
			j.start()
		}
		out = append(out, j)
	}
	return out
}

// settle delivers msg, runs cmd and every command that follows and returns once none is left. The first job of
// the queue is the only one awaited, so the messages arrive in the order of the commands.
func (p *Program) settle(cmd tea.Cmd, msg tea.Msg) {
	p.t.Helper()
	if p.quit {
		return
	}
	deadline := time.Now().Add(p.opts.Timeout)
	queue := jobs([]tea.Cmd{cmd}, true)
	deliver := func(msg tea.Msg) {
		switch msg := msg.(type) {
		case nil:
			return
		case tea.QuitMsg, tea.InterruptMsg:
			p.quit = true
			return
		case crash:
			panic(msg)
		}
		if p.quit || p.opts.Ticks != nil && p.opts.Ticks(msg) {
			return
		}
		var next tea.Cmd
		p.model, next = p.model.Update(msg)
		queue = append(queue, jobs([]tea.Cmd{next}, true)...)
	}
	deliver(msg)
	for !p.quit {
		for _, msg := range p.takePosted() {
			p.answers++
			deliver(msg)
		}
		loading := p.opts.Loading != nil && p.opts.Loading(p.model)
		if p.quit || len(queue) == 0 && !loading {
			return
		}
		left := time.Until(deadline)
		if left <= 0 {
			p.t.Fatalf("%s: still loading after %v%s", p.env, p.opts.Timeout, running(queue, loading))
		}
		var head chan tea.Msg
		if len(queue) > 0 {
			queue[0].start()
			head = queue[0].done
		}
		if loading {
			left = min(left, loadingPoll) // loading may end without a message
		}
		timer := time.NewTimer(left)
		select {
		case msg := <-head:
			queue = queue[1:]
			if cmds, ordered, ok := commands(msg); ok {
				queue = append(jobs(cmds, !ordered), queue...)
			} else {
				if msg != nil {
					p.answers++
				}
				deliver(msg)
			}
		case <-p.wake:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// commands are the commands of a batch or a sequence. Bubble Tea keeps the type of a sequence to itself, so it is
// known by its shape.
func commands(msg tea.Msg) (cmds []tea.Cmd, ordered, ok bool) {
	if batch, ok := msg.(tea.BatchMsg); ok {
		return batch, false, true
	}
	v, want := reflect.ValueOf(msg), reflect.TypeFor[[]tea.Cmd]()
	if !v.IsValid() || v.Kind() != reflect.Slice || !v.Type().ConvertibleTo(want) {
		return nil, false, false
	}
	return v.Convert(want).Interface().([]tea.Cmd), true, true
}

// running names what a program that does not settle waits for.
func running(queue []*job, loading bool) string {
	var names []string
	for _, j := range queue {
		names = append(names, runtime.FuncForPC(reflect.ValueOf(j.cmd).Pointer()).Name())
	}
	if loading {
		names = append(names, "Options.Loading")
	}
	if len(names) == 0 {
		return ""
	}
	return ": " + strings.Join(names, ", ")
}
