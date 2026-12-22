package tuitest

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// hive is an invented program. draw gives its picture, update its answer to a message.
type hive struct {
	env    Env
	width  int
	height int
	lines  []string
	draw   func(h *hive) string
	update func(h *hive, msg tea.Msg) tea.Cmd
	init   tea.Cmd
	hints  []tui.Hint
	mouse  *tui.MouseMap
}

func (h *hive) Init() tea.Cmd { return h.init }

func (h *hive) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		h.width, h.height = size.Width, size.Height
	}
	if h.update == nil {
		return h, nil
	}
	return h, h.update(h, msg)
}

func (h *hive) View() tea.View { return tea.NewView(h.draw(h)) }

// fitting is a picture that keeps every rule.
func fitting(h *hive) string {
	first := "\x1b[1mHives\x1b[m"
	if !h.env.ColorProfile().Colorless() {
		first = "\x1b[1;38;2;200;160;20mHives\x1b[m"
	}
	return first + strings.Repeat("\n", h.height-1)
}

// hiveKeys is a key table without any standard action, which app confirms.
func hiveKeys() *tui.Keymap {
	k, err := tui.NewKeymap([]tui.Action{{ID: "up", Level: tui.LevelMove, DefaultKeys: []string{"up"}, Help: tui.TextKeyUp, Explain: tui.TextExplainMenu}}, tui.CharsetUnicode)
	if err != nil {
		panic(err)
	}
	return k
}

func options() Options {
	keys := hiveKeys()
	return Options{
		Keys:  func(tea.Model) *tui.Keymap { return keys },
		Input: func(tea.Model) tui.InputFocus { return tui.InputNavigation },
		Look:  func(tea.Model) string { return "" },
		Mouse: func(m tea.Model) *tui.MouseMap { return m.(*hive).mouse },
		Hints: func(m tea.Model) []tui.Hint { return m.(*hive).hints },
	}
}

// screen is a screen of the program that build changes before it starts.
func screen(id string, build func(h *hive)) Screen {
	return Screen{ID: id, Open: func(t testing.TB, env Env) *Program {
		h := &hive{env: env, draw: fitting}
		if build != nil {
			build(h)
		}
		return Start(t, h, env, options())
	}}
}

func app(screens ...Screen) App {
	a := App{Screens: screens, Languages: []i18n.Lang{i18n.English, i18n.German}, Width: 30, Height: 10}
	for _, id := range standards {
		a.Deviations = append(a.Deviations, Deviation{Action: id, Reason: "the sample reads no keys"})
	}
	return a
}

// problemsOf runs Check on app and returns what it would report.
func problemsOf(t *testing.T, app App) []string {
	t.Helper()
	var got []string
	t.Run("app", func(t *testing.T) { check(t, app, func(problems []string) { got = problems }) })
	return got
}

func wantOnly(t *testing.T, got []string, parts ...string) {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("%d problems, want one with %q:\n%s", len(got), parts, strings.Join(got, "\n"))
	}
	for _, part := range parts {
		if !strings.Contains(got[0], part) {
			t.Errorf("%q lacks %q", got[0], part)
		}
	}
}

func TestAProgramThatKeepsEveryRulePasses(t *testing.T) {
	if got := problemsOf(t, app(screen("hives", nil), screen("hives/new", nil))); len(got) != 0 {
		t.Errorf("problems:\n%s", strings.Join(got, "\n"))
	}
}

func TestALineThatIsTooWideIsReported(t *testing.T) {
	got := problemsOf(t, app(screen("hives", nil), screen("harvest", func(h *hive) {
		h.draw = func(h *hive) string {
			if h.env.Language == i18n.German && h.width == 30 && h.height == 10 {
				return fitting(h) + strings.Repeat("ä", 31)
			}
			return fitting(h)
		}
	})))
	wantOnly(t, got, "harvest at 30x10 de", "rule size", "line 10 (31 cells)")
}

func TestAPictureOfAnotherHeightIsReported(t *testing.T) {
	for _, change := range []string{"\n", ""} {
		got := problemsOf(t, app(screen("harvest", func(h *hive) {
			h.draw = func(h *hive) string {
				if h.env.Language != i18n.English || h.width != 80 {
					return fitting(h)
				}
				if change == "" {
					return strings.TrimSuffix(fitting(h), "\n")
				}
				return fitting(h) + change
			}
		})))
		wantOnly(t, got, "harvest at 80x24 en", "rule size", fmt.Sprintf("has %d lines", 23+2*len(change)))
	}
}

func TestAnAnswerOutOfReachIsReported(t *testing.T) {
	const yes, enter, no tui.ActionID = "yes", "enter", "no"
	question := func(noAt int) func(*hive) {
		return func(h *hive) {
			h.update = func(h *hive, msg tea.Msg) tea.Cmd {
				if _, ok := msg.(tea.MouseClickMsg); ok {
					return after(0, "answered")
				}
				return nil
			}
			h.hints = []tui.Hint{{Action: enter, Label: "key.yes", Kind: tui.HintAnswer}, {Action: yes, Label: "key.yes", Kind: tui.HintAnswer},
				{Action: no, Label: "key.no", Kind: tui.HintAnswer}, {Action: "copy", Label: "key.copy"}}
			h.mouse = tui.NewMouseMap([]tui.Target{{Rect: tui.Rect{Width: 4, Height: 1}, Action: yes}, {Rect: tui.Rect{X: noAt, Y: 2, Width: 4, Height: 1}, Action: no}}, true, nil)
		}
	}
	if got := problemsOf(t, app(screen("remove", question(10)))); len(got) != 0 {
		t.Errorf("problems:\n%s", strings.Join(got, "\n"))
	}
	got := problemsOf(t, app(screen("remove", question(100))))
	// 100 cells to the right the answer is off the screen at the widths 30 and 80.
	if len(got) != 6 {
		t.Fatalf("%d problems, want 6:\n%s", len(got), strings.Join(got, "\n"))
	}
	wantOnly(t, got[:1], "remove at 30x10 de", "rule answer", `"no"`)
	accepted := app(screen("remove", question(100)))
	accepted.Exceptions = []Exception{{Rule: RuleAnswer, Screen: "remove", Item: "no", Reason: "the question moves to the right side next"}}
	if got := problemsOf(t, accepted); len(got) != 0 {
		t.Errorf("an exception did not cover its finding:\n%s", strings.Join(got, "\n"))
	}
}

func TestAColorUnderNoColorIsReported(t *testing.T) {
	for _, color := range []string{"\x1b[31m", "\x1b[1;4;94m", "\x1b[48;5;12m", "\x1b[38:2::1:2:3m", "\x1b[4:3;58:5:1m"} {
		got := problemsOf(t, app(screen("harvest", func(h *hive) {
			h.draw = func(h *hive) string {
				if h.env.Language == i18n.English && h.width == 120 {
					return color + fitting(h)
				}
				return fitting(h)
			}
		})))
		wantOnly(t, got, "harvest at 120x36 en", "rule color", "NO_COLOR")
	}
	for _, plain := range []string{"", "\x1b[m", "\x1b[0;1;4;7m", "\x1b[39;49m", "\x1b[4:3m", "\x1b[31C"} {
		if showsColor(tea.NewView(plain + "Hives")) {
			t.Errorf("%q counts as a colour", plain)
		}
	}
}

func TestAProgramThatIgnoresTheColorProfileIsReported(t *testing.T) {
	plain := func(h *hive) { h.draw = func(h *hive) string { return "Hives" + strings.Repeat("\n", h.height-1) } }
	wantOnly(t, problemsOf(t, app(screen("hives", plain), screen("harvest", plain))), "rule color", "Env")
	if got := problemsOf(t, app(screen("hives", plain), screen("harvest", nil))); len(got) != 0 {
		t.Errorf("one screen without a colour is a problem:\n%s", strings.Join(got, "\n"))
	}
}

func TestEveryViolationIsReportedAtOnce(t *testing.T) {
	wide := func(h *hive) {
		h.draw = func(h *hive) string { return strings.Repeat("x", h.width+1) + "\n" + fitting(h) }
	}
	got := problemsOf(t, app(screen("hives", wide), screen("harvest", wide)))
	// Two screens, two languages, six sizes, the width and the height each.
	if len(got) != 48 {
		t.Errorf("%d problems, want 48:\n%s", len(got), strings.Join(got, "\n"))
	}
}

func TestExceptionsCanOnlyShrink(t *testing.T) {
	short := func(h *hive) { h.draw = func(h *hive) string { return fitting(h) + "\n" } }
	with := func(exceptions ...Exception) []string {
		a := app(screen("hives", nil), screen("harvest", short))
		a.Exceptions = exceptions
		return problemsOf(t, a)
	}
	known := Exception{Rule: RuleSize, Screen: "harvest", Reason: "the summary is rebuilt next"}
	if got := with(known); len(got) != 0 {
		t.Errorf("an exception did not cover its findings:\n%s", strings.Join(got, "\n"))
	}
	wantOnly(t, with(known, known), "listed twice")
	wantOnly(t, with(known, Exception{Rule: RuleSize, Screen: "hives", Reason: "none"}), "hives", "stale")
	wantOnly(t, with(known, Exception{Rule: RuleSize, Screen: "wax", Reason: "none"}), "wax", "no screen")
	known.Reason = " "
	if got := with(known); len(got) != 13 || !slices.ContainsFunc(got, func(p string) bool { return strings.Contains(p, "no reason") }) {
		t.Errorf("an exception without a reason: %d problems:\n%s", len(got), strings.Join(got, "\n"))
	}
}

func TestAnExceptionOfAScreenThatDidNotRunIsNotStale(t *testing.T) {
	a := app(screen("hives", nil), screen("harvest", nil))
	a.Exceptions = []Exception{{Rule: RuleSize, Screen: "harvest", Reason: "the summary is rebuilt next"}}
	if got := a.problems(nil, nil, map[string]bool{"hives": true}); len(got) != 0 {
		t.Errorf("problems %q", got)
	}
	wantOnly(t, a.problems(nil, nil, map[string]bool{"harvest": true}), "stale")
}

func TestAnAppWithoutItsPartsIsRefused(t *testing.T) {
	for name, change := range map[string]func(*App){
		"no screen":    func(a *App) { a.Screens = nil },
		"no ID":        func(a *App) { a.Screens[0].ID = " " },
		"listed twice": func(a *App) { a.Screens = append(a.Screens, a.Screens[0]) },
		"no Open":      func(a *App) { a.Screens[0].Open = nil },
		"no language":  func(a *App) { a.Languages = nil },
		"no smallest":  func(a *App) { a.Height = 0 },
	} {
		a := app(screen("hives", nil))
		change(&a)
		if err := a.valid(); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// loaded is the answer of an invented load.
type loaded string

func after(d time.Duration, text string) tea.Cmd {
	return func() tea.Msg { time.Sleep(d); return loaded(text) }
}

// collect notes each loaded line and starts what follows it.
func collect(next map[loaded]tea.Cmd) func(h *hive, msg tea.Msg) tea.Cmd {
	return func(h *hive, msg tea.Msg) tea.Cmd {
		if line, ok := msg.(loaded); ok {
			h.lines = append(h.lines, string(line))
			return next[line]
		}
		return nil
	}
}

func startHive(t testing.TB, h *hive, opts Options) *Program {
	h.draw = func(h *hive) string { return strings.Join(h.lines, " ") }
	return Start(t, h, Env{Screen: "hives"}, opts)
}

func TestThePictureIsDrawnAfterEveryLoadThatFollowsAnother(t *testing.T) {
	h := &hive{init: after(5*time.Millisecond, "hives"), update: collect(map[loaded]tea.Cmd{
		"hives": after(5*time.Millisecond, "frames"), "frames": after(5*time.Millisecond, "brood")})}
	if got := startHive(t, h, Options{}).View(); got != "hives frames brood" {
		t.Errorf("picture %q", got)
	}
}

func TestMessagesArriveInTheOrderOfTheCommands(t *testing.T) {
	h := &hive{update: collect(map[loaded]tea.Cmd{"b": after(0, "last")}),
		init: tea.Batch(after(30*time.Millisecond, "a"), tea.Sequence(after(10*time.Millisecond, "b"), tea.Batch(after(10*time.Millisecond, "c"), after(0, "d")), after(0, "e")), after(0, "f"))}
	if got := startHive(t, h, Options{}).View(); got != "a b c d e f last" {
		t.Errorf("picture %q", got)
	}
}

func TestLoadingOutsideOfCommandsIsAwaited(t *testing.T) {
	var send func(tea.Msg)
	h := &hive{}
	h.update = func(h *hive, msg tea.Msg) tea.Cmd {
		if _, ok := msg.(tea.WindowSizeMsg); ok {
			go func() {
				for _, line := range []string{"hives", "frames"} {
					time.Sleep(5 * time.Millisecond)
					send(loaded(line))
				}
			}()
		}
		return collect(nil)(h, msg)
	}
	p := startHive(t, h, Options{Attach: func(s func(tea.Msg)) { send = s }, Loading: func(m tea.Model) bool { return len(m.(*hive).lines) < 2 }})
	if got := p.View(); got != "hives frames" {
		t.Errorf("picture %q", got)
	}
}

func TestLoadingMayEndWithoutAMessage(t *testing.T) {
	end := time.Now().Add(30 * time.Millisecond)
	startHive(t, &hive{}, Options{Timeout: 5 * time.Second, Loading: func(tea.Model) bool { return time.Now().Before(end) }})
	if late := time.Since(end); late < 0 || late > 4*time.Second {
		t.Errorf("settled %v after the end of loading", late)
	}
}

// failing is a test that notes its failure instead of failing.
type failing struct {
	testing.TB
	message string
}

func (f *failing) Helper() {}
func (f *failing) Fatalf(format string, args ...any) {
	f.message = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

func failureOf(run func(t testing.TB)) string {
	f, done := &failing{}, make(chan struct{})
	go func() { defer close(done); run(f) }()
	<-done
	return f.message
}

func forever() tea.Msg { select {} }

func TestLoadingWithoutEndFailsWithTheScreen(t *testing.T) {
	tick := func(h *hive, msg tea.Msg) tea.Cmd { return after(time.Millisecond, "tick") }
	for name, h := range map[string]*hive{
		"a command that never ends": {init: forever},
		"a timer that goes on":      {update: tick},
	} {
		got := failureOf(func(t testing.TB) { startHive(t, h, Options{Timeout: 50 * time.Millisecond}) })
		if !strings.Contains(got, "hives at 80x24: still loading after 50ms: ") || !strings.Contains(got, "tuitest.") {
			t.Errorf("%s: %q", name, got)
		}
	}
	got := failureOf(func(t testing.TB) {
		startHive(t, &hive{}, Options{Timeout: 50 * time.Millisecond, Loading: func(tea.Model) bool { return true }})
	})
	if !strings.Contains(got, "Options.Loading") {
		t.Errorf("loading without end: %q", got)
	}
}

func TestTicksEndWithTheirFirstMessage(t *testing.T) {
	h := &hive{update: func(h *hive, msg tea.Msg) tea.Cmd { return after(0, "tick") }}
	p := startHive(t, h, Options{Timeout: 5 * time.Second, Ticks: func(msg tea.Msg) bool { return msg == loaded("tick") }})
	if len(h.lines) != 0 || p.Quit() {
		t.Errorf("the tick arrived: %q", h.lines)
	}
}

func TestAProgramThatQuitsGetsNothingMore(t *testing.T) {
	h := &hive{}
	h.update = func(h *hive, msg tea.Msg) tea.Cmd {
		key, ok := msg.(tea.KeyPressMsg)
		if !ok {
			return nil
		}
		h.lines = append(h.lines, tui.KeyName(key))
		if key.Text == "q" {
			return tea.Quit
		}
		return nil
	}
	p := startHive(t, h, Options{})
	p.Press("a", "q", "b")
	if got := p.View(); !p.Quit() || got != "a q" {
		t.Errorf("quit %v, picture %q", p.Quit(), got)
	}
}

func TestClickReachesTheCell(t *testing.T) {
	h := &hive{update: func(h *hive, msg tea.Msg) tea.Cmd {
		if m, ok := msg.(tea.MouseMsg); ok {
			h.lines = append(h.lines, fmt.Sprintf("%T:%d,%d", m, m.Mouse().X, m.Mouse().Y))
		}
		return nil
	}}
	p := startHive(t, h, Options{})
	p.Click(3, 4)
	if got := p.View(); got != "tea.MouseClickMsg:3,4 tea.MouseReleaseMsg:3,4" {
		t.Errorf("picture %q", got)
	}
}

func TestWithoutOptionsAProgramHasNoTables(t *testing.T) {
	p := startHive(t, &hive{}, Options{})
	if p.Keys() != nil || p.Mouse() != nil || p.Hints() != nil {
		t.Error("a program without options names keys, targets or hints")
	}
}

func TestEveryStandardKeyCanBePressed(t *testing.T) {
	names := []string{"space", "shift+tab", "alt+shift+left", "ctrl++", "+", "ctrl+alt+x", "f13", "Ä", "ä", "ctrl+pgup", "backspace"}
	for _, a := range tui.StandardActions() {
		names = append(names, a.DefaultKeys...)
	}
	for _, name := range names {
		msg, err := KeyPress(name)
		if err != nil || tui.KeyName(msg) != name {
			t.Errorf("%q: %v, pressed as %q", name, err, tui.KeyName(msg))
		}
		if types := len([]rune(name)) == 1 || name == "space"; types != (msg.Text != "") {
			t.Errorf("%q types %q", name, msg.Text)
		}
	}
	for _, name := range []string{"", "F2", "shift+f1", "f0", "f2x", "escape", "ctrl+C", "shift+ctrl+x"} {
		if msg, err := KeyPress(name); err == nil {
			t.Errorf("%q is pressed as %q", name, tui.KeyName(msg))
		}
	}
	if got := failureOf(func(t testing.TB) { startHive(t, &hive{}, Options{}).Press("escape") }); !strings.Contains(got, `"escape" is no key name`) {
		t.Errorf("pressing an unknown key: %q", got)
	}
}

func TestEnvNamesItsColorProfile(t *testing.T) {
	if p := (Env{Environ: environ(true)}).ColorProfile(); p != tui.ProfileTrueColor {
		t.Errorf("with colour: %v", p)
	}
	if p := (Env{Environ: environ(false)}).ColorProfile(); p != tui.ProfileMono {
		t.Errorf("with NO_COLOR: %v", p)
	}
	if w := ansi.StringWidth(fitting(&hive{env: Env{Environ: environ(true)}, height: 1})); w != 5 {
		t.Errorf("the sample picture is %d cells wide", w)
	}
}
