package tuitest

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The rules Check applies, as findings and exceptions name them.
const (
	RuleSize   = "size"
	RuleAnswer = "answer"
	RuleColor  = "color"
	// RuleKey, RuleMouse, RuleStandard and RuleLook press and click on a screen, RuleAction reads the key table.
	RuleKey      = "key"
	RuleMouse    = "mouse"
	RuleAction   = "action"
	RuleStandard = "standard"
	RuleLook     = "look"
)

// Screen is one screen of an application: a page, or a dialog or form over it.
type Screen struct {
	// ID names the screen in findings, exceptions and as the subtest, such as "hives/new".
	ID string
	// Open starts the application with invented data under env and leads it to the screen. It runs many times and
	// in parallel with other screens, so each call builds an application of its own and leaves the environment of
	// the process alone.
	Open func(t testing.TB, env Env) *Program
	// Window marks a dialog, a form or another part that stands over a page. The keys that belong to pages, such as
	// the one that quits, need not act there.
	Window bool
	// Settings marks the page where theme and language are changed, which RuleLook leaves out.
	Settings bool
}

// App is an application as Check sees it.
type App struct {
	Screens   []Screen
	Languages []i18n.Lang
	// Width and Height are the smallest size at which the application draws its screens.
	Width, Height int
	// Catalogs are the texts of the application, in which RuleAction looks up those of its actions. The texts of the
	// kit are known.
	Catalogs   i18n.Catalogs[tui.TextID]
	Deviations []Deviation
	Exceptions []Exception
}

// finding is one violation of a rule on a screen. Item says what it is about where a rule can find several things,
// such as an action; Env and Text are only for the reader.
type finding struct {
	Rule string
	Item string
	Env  Env
	Text string
}

// Exception allows every finding of one rule with one item on one screen. Screen is empty for a finding in the key
// table. Reason must say why.
type Exception struct {
	Rule   string
	Screen string
	Item   string
	Reason string
}

// Check opens every screen of app at every size and in every language, presses its keys and clicks on it, and reports
// each violation as an error of t. It presses and clicks whatever the screen offers, also what deletes or sends, so
// nothing real may stand behind the invented data. The screens run as parallel subtests, so the report comes when they are through, after Check returned.
func Check(t *testing.T, app App) {
	t.Helper()
	check(t, app, func(problems []string) {
		for _, problem := range problems {
			t.Error(problem)
		}
	})
}

// check hands the problems to report once all screens ran.
func check(t *testing.T, app App, report func([]string)) {
	t.Helper()
	if err := app.valid(); err != nil {
		t.Fatal(err)
	}
	var (
		mu       sync.Mutex
		ran      = map[string]bool{}
		findings []finding
		colored  bool
		keys     *tui.Keymap
		all      = &uses{worked: map[string]bool{}}
	)
	t.Cleanup(func() {
		whole := len(ran) == len(app.Screens)
		dead, undecided := all.open(whole)
		findings = append(findings, dead...)
		for _, f := range undecided {
			t.Logf("%s: rule %s: %q: %s; run every screen to decide it", f.Env, f.Rule, f.Item, f.Text)
		}
		if keys != nil {
			findings = append(findings, append(app.actionFindings(keys), app.tableFindings(keys)...)...)
			ran[""] = true
		}
		problems := append(app.problems(findings, undecided, ran), app.deviationProblems(keys)...)
		if whole && !colored {
			problems = append(problems, "rule "+RuleColor+": no screen shows a colour without NO_COLOR either; Open has to take the colour profile from Env")
		}
		report(problems)
	})
	for _, screen := range app.Screens {
		t.Run(screen.ID, func(t *testing.T) {
			t.Parallel()
			found, color := app.draw(t, screen)
			used, proved, table := app.use(t, screen)
			found = append(found, used...)
			mu.Lock()
			defer mu.Unlock()
			findings, colored, ran[screen.ID] = append(findings, found...), colored || color, true
			keys = table
			all.merge(proved)
		})
	}
}

func (a App) valid() error {
	var errs []error
	if len(a.Screens) == 0 {
		errs = append(errs, errors.New("the application names no screen"))
	}
	seen := map[string]bool{}
	for i, s := range a.Screens {
		switch {
		case strings.TrimSpace(s.ID) == "":
			errs = append(errs, fmt.Errorf("screen %d has no ID", i))
		case seen[s.ID]:
			errs = append(errs, fmt.Errorf("screen %q is listed twice", s.ID))
		case s.Open == nil:
			errs = append(errs, fmt.Errorf("screen %q has no Open", s.ID))
		}
		seen[s.ID] = true
	}
	if len(a.Languages) == 0 {
		errs = append(errs, errors.New("the application names no language"))
	}
	if a.Width <= 0 || a.Height <= 0 {
		errs = append(errs, errors.New("the application names no smallest size"))
	}
	return errors.Join(errs...)
}

// sizes are the smallest size, that size with one side roomy, and common terminals that are no smaller.
func (a App) sizes() [][2]int {
	out := [][2]int{{a.Width, a.Height}}
	for _, s := range [][2]int{{a.Width, 60}, {200, a.Height}, {80, 24}, {120, 36}, {200, 60}} {
		if s[0] >= a.Width && s[1] >= a.Height && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// CLICOLOR_FORCE stands for the terminal a test does not have. NO_COLOR counts with any value, so it holds one that
// is no boolean.
func environ(color bool) []string {
	env := []string{"TERM=xterm-256color", "COLORTERM=truecolor", "CLICOLOR_FORCE=1", "LANG=C.UTF-8"}
	if !color {
		env = append(env, "NO_COLOR=yes")
	}
	return env
}

// draw draws one screen everywhere. colored reports whether it shows a colour where it may.
func (a App) draw(t *testing.T, screen Screen) (findings []finding, colored bool) {
	for _, size := range a.sizes() {
		for _, lang := range a.Languages {
			for _, color := range []bool{true, false} {
				env := Env{Screen: screen.ID, Language: lang, Width: size[0], Height: size[1], Environ: environ(color)}
				p := screen.Open(t, env)
				switch {
				case p == nil:
					t.Fatalf("%s: Open returned no program", env)
				case p.quit:
					t.Fatalf("%s: the program quit while it was opened", env)
				case p.env.Width != env.Width || p.env.Height != env.Height:
					t.Fatalf("%s: Open started the program at %dx%d", env, p.env.Width, p.env.Height)
				}
				view := p.model.View()
				has := showsColor(view)
				if color {
					colored = colored || has
				} else if has {
					findings = append(findings, finding{Rule: RuleColor, Env: env, Text: "the picture holds a colour although NO_COLOR is set"})
					continue
				}
				found := append(sizeFindings(view.Content, env), answerFindings(p, env)...)
				for _, f := range found {
					// The same screen without colour repeats what it already shows with it.
					if !slices.ContainsFunc(findings, func(g finding) bool {
						return g.Rule == f.Rule && g.Item == f.Item && g.Text == f.Text && g.Env.String() == f.Env.String()
					}) {
						findings = append(findings, f)
					}
				}
			}
		}
	}
	return findings, colored
}

func sizeFindings(view string, env Env) []finding {
	var out []finding
	lines := strings.Split(view, "\n")
	if len(lines) != env.Height {
		out = append(out, finding{Rule: RuleSize, Env: env, Text: fmt.Sprintf("the picture has %d lines", len(lines))})
	}
	var wide []string
	first := ""
	for i, line := range lines {
		if w := ansi.StringWidth(line); w > env.Width {
			if len(wide) == 0 {
				first = ansi.Strip(line)
			}
			wide = append(wide, fmt.Sprintf("%d (%d cells)", i+1, w))
		}
	}
	if len(wide) > 0 {
		out = append(out, finding{Rule: RuleSize, Env: env, Text: fmt.Sprintf("too wide: line %s; the first is %q", strings.Join(wide, ", "), first)})
	}
	return out
}

func answerFindings(p *Program, env Env) []finding {
	// A label stands once for all its actions, such as the key of an answer and enter for the default.
	var labels []tui.TextID
	actions := map[tui.TextID][]tui.ActionID{}
	for _, h := range p.Hints() {
		if h.Kind != tui.HintAnswer || h.Action == "" {
			continue
		}
		if actions[h.Label] == nil {
			labels = append(labels, h.Label)
		}
		actions[h.Label] = append(actions[h.Label], h.Action)
	}
	if len(labels) == 0 {
		return nil
	}
	hit := map[tui.ActionID]bool{}
	mouse := p.Mouse()
	for y := range env.Height {
		for x := range env.Width {
			hit[mouse.Handle(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}).Action] = true
		}
	}
	var out []finding
	for _, label := range labels {
		if !slices.ContainsFunc(actions[label], func(id tui.ActionID) bool { return hit[id] }) {
			out = append(out, finding{Rule: RuleAnswer, Item: string(actions[label][0]), Env: env, Text: "no place on the screen takes a click for this answer"})
		}
	}
	return out
}

// showsColor reports whether a view sets a colour. Attributes such as bold, and the way back to the default colour,
// are none.
func showsColor(v tea.View) bool {
	if v.ForegroundColor != nil || v.BackgroundColor != nil || v.Cursor != nil && v.Cursor.Color != nil {
		return true
	}
	for rest := v.Content; ; {
		_, after, ok := strings.Cut(rest, "\x1b[")
		if !ok {
			return false
		}
		end := strings.IndexFunc(after, func(r rune) bool { return r >= 0x40 && r <= 0x7e })
		if end < 0 {
			return false
		}
		if after[end] == 'm' {
			for _, param := range strings.Split(after[:end], ";") {
				param, _, _ = strings.Cut(param, ":") // the parts behind a colon belong to the code before it
				n, err := strconv.Atoi(param)
				if err == nil && (n >= 30 && n <= 38 || n >= 40 && n <= 48 || n == 58 || n >= 90 && n <= 107) {
					return true
				}
			}
		}
		rest = after[end:]
	}
}

// problems are the messages for findings without an exception and for exceptions that do not hold. An exception is
// stale only where its screen ran and nothing about it is undecided.
func (a App) problems(findings, undecided []finding, ran map[string]bool) []string {
	type key struct{ rule, screen, item string }
	found := map[key]bool{}
	for _, f := range slices.Concat(findings, undecided) {
		found[key{f.Rule, f.Env.Screen, f.Item}] = true
	}
	excepted := map[key]bool{}
	var out []string
	for _, e := range a.Exceptions {
		k := key{e.Rule, e.Screen, e.Item}
		name := fmt.Sprintf("rule %s: the exception", e.Rule)
		if e.Screen != "" {
			name = e.Screen + ": " + name
		}
		if e.Item != "" {
			name += fmt.Sprintf(" for %q", e.Item)
		}
		switch {
		case strings.TrimSpace(e.Reason) == "":
			out = append(out, name+" has no reason")
			continue
		case excepted[k]:
			out = append(out, name+" is listed twice")
		case e.Screen != "" && !slices.ContainsFunc(a.Screens, func(s Screen) bool { return s.ID == e.Screen }):
			out = append(out, name+" names no screen of the application")
		case !found[k] && ran[e.Screen]:
			out = append(out, name+" is stale; remove it")
		}
		excepted[k] = true
	}
	for _, f := range findings {
		if excepted[key{f.Rule, f.Env.Screen, f.Item}] {
			continue
		}
		text := fmt.Sprintf("rule %s: ", f.Rule)
		switch {
		case f.Env.Screen != "":
			text = f.Env.String() + ": " + text
		case f.Env.Language != "":
			text = "key table in " + string(f.Env.Language) + ": " + text
		default:
			text = "key table: " + text
		}
		if f.Item != "" {
			text += fmt.Sprintf("%q: ", f.Item)
		}
		out = append(out, text+f.Text)
	}
	slices.Sort(out)
	return out
}
