package snippetpick

import (
	"slices"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// release is a snippet with comments, defaults and choices, and with more values than a shell has rows for.
func release() snippets.Snippet {
	return snippets.Snippet{Name: "ship", Command: "just ship {{version}} --to {{target}} \\\n  --mode {{mode}} --note {{note}} --by {{who}}\necho {{version}} {{retries}} {{port}} {{until}}",
		Variables: map[string]snippets.Variable{
			"version": {Comment: "without v, such as 0.3.0", Default: "0.3.0", Choices: []string{"0.3.0", "0.2.0"}},
			"target":  {Comment: "where it goes", Choices: []string{"staging", "production", "a place with a longer name", "local"}},
			"mode":    {Choices: []string{"fast", "safe"}, Default: "own"},
			"note":    {Comment: "one sentence for the people who read the log of the garden and want to know why"},
			"port":    {Default: "27000"},
		}}
}

func values(t *testing.T, lang i18n.Lang, sn snippets.Snippet) *Picker {
	t.Helper()
	p := newPicker(t, Spec{List: mine(t, sn)}, lang)
	choose(t, p, "")
	if p.stage != stageValues {
		t.Fatalf("stage %d: %s", p.stage, p.failure)
	}
	return p
}

// fieldRow is the topmost target at the first word of the drawn rows from from on.
func fieldRow(t *testing.T, targets []tui.Target, from int, word, drawn string) tui.Target {
	t.Helper()
	for i, l := range strings.Split(drawn, "\n") {
		if at := strings.Index(l, word); i >= from && at >= 0 {
			x := lipgloss.Width(l[:at])
			for _, tg := range slices.Backward(targets) {
				if tg.Item != "" && i >= tg.Rect.Y && i < tg.Rect.Y+tg.Rect.Height && x >= tg.Rect.X && x < tg.Rect.X+tg.Rect.Width {
					return tg
				}
			}
		}
	}
	t.Fatalf("no target at %q in\n%s", word, drawn)
	return tui.Target{}
}

// The page holds every value in the order of first use with its help, and the finished line follows each input.
func TestValuesStandOnOnePageWithTheFinishedLine(t *testing.T) {
	p := values(t, i18n.English, release())
	out := plain(t, p, 80, 60)
	at := -1
	for _, name := range []string{"version", "target", "mode", "note", "who", "retries", "port", "until"} {
		next := strings.Index(out, "\n"+name+" ")
		if next < at || next < 0 {
			t.Errorf("%s stands at %d after %d:\n%s", name, next, at, out)
		}
		at = next
	}
	contains(t, out, "ship", "without v, such as 0.3.0", "(x) 0.3.0", "( ) 0.2.0", "( ) production", "( ) fast", "own", "27000",
		`$ just ship $'0\0563\0560' --to $'{{target}}' \`, `echo $'0\0563\0560' $'{{retries}}' '27000' $'{{until}}'`)
	keysTo(p, "end")
	typeText(p, "-rc'1")
	contains(t, plain(t, p, 80, 60), `just ship $'0\0563\0560-rc\0471' --to`, `echo $'0\0563\0560-rc\0471' $'{{retries}}'`)
}

// A choice is taken by click and by key, and any other value stays possible.
func TestChoicesByClickAndKeyAndAnotherValue(t *testing.T) {
	p := values(t, i18n.English, release())
	out, targets := p.View(looks(t)["plain"], 80, 60)
	tg := fieldRow(t, targets, 0, "production", out)
	p.Click(tui.NewMouseMap(targets, true, nil).Handle(clickAt(tg.Rect.X, tg.Rect.Y)))
	if p.values["target"] != "production" || p.form.Focused() != "target" {
		t.Fatalf("values %q, focus %q", p.values, p.form.Focused())
	}
	contains(t, plain(t, p, 80, 60), "--to 'production'", "(x) production")
	keysTo(p, "down", "left", "enter")
	if p.values["target"] != "staging" {
		t.Fatalf("by key %q", p.values["target"])
	}
	// A character typed while a choice is marked is not lost.
	keysTo(p, "down")
	typeText(p, "2")
	if p.values["target"] != "staging2" {
		t.Fatalf("typed %q", p.values["target"])
	}
	contains(t, plain(t, p, 80, 60), "--to 'staging2'", "( ) staging")
}

// Enter leads through the fields and takes the entry in the last one; a value without a default may stay empty.
func TestEnterInTheLastFieldTakesTheEntry(t *testing.T) {
	p := values(t, i18n.English, release())
	var act tui.ActionID
	for i := range 8 {
		if p.Done() {
			t.Fatalf("done after %d", i)
		}
		act, _ = p.Update(press("enter"))
	}
	if act != actEnter {
		t.Fatalf("answer %q", act)
	}
	if r, _ := p.Result(); r.Line != "just ship $'0\\0563\\0560' --to '' \\\n  --mode 'own' --note '' --by ''\necho $'0\\0563\\0560' '' '27000' ''" {
		t.Errorf("line %q", r.Line)
	}
}

// A default or a choice of several lines keeps them, and enter still leads on.
func TestValueOfSeveralLines(t *testing.T) {
	p := values(t, i18n.English, snippets.Snippet{Name: "note", Kind: snippets.KindText, Command: "Dear {{who}},\n{{text}}\n",
		Variables: map[string]snippets.Variable{"text": {Default: "one\ntwo", Choices: []string{"a\tb\nc"}}}})
	contains(t, plain(t, p, 60, 24), "  Dear {{who}},", "\n one ", "\n two ")
	typeText(p, "Ada")
	keysTo(p, "enter", "down", "down", "enter")
	if p.values["text"] != "a\tb\nc" {
		t.Fatalf("values %q", p.values)
	}
	if act, _ := p.Update(press("enter")); act != actEnter {
		t.Fatalf("answer %q", act)
	}
	if r, _ := p.Result(); r.Line != "Dear Ada,\na\tb\nc\n" {
		t.Errorf("line %q", r.Line)
	}
	// In the line of a command it takes no line of its own.
	p = values(t, i18n.English, snippets.Snippet{Name: "note", Command: "echo {{text}}\nls", Variables: map[string]snippets.Variable{"text": {Default: "one\ntwo"}}})
	keysTo(p, "enter")
	if r, ok := p.Result(); !ok || r.Line != `echo $'one\012two'`+"\nls" {
		t.Errorf("line %q", r.Line)
	}
}

// screenOf draws p as a window over a blank screen of 80 by height cells.
func screenOf(t *testing.T, p *Picker, look string, height int) (string, []tui.Target) {
	t.Helper()
	screen := strings.TrimSuffix(strings.Repeat(strings.Repeat(" ", 80)+"\n", height), "\n")
	out, targets, ok := p.Overlay(looks(t)[look], screen, 80, height, tui.Rect{Width: 80, Height: height})
	if !ok {
		t.Fatal("the window does not fit")
	}
	return out, targets
}

// The window scrolls with the focus, the wheel scrolls it and leaves the focus, and a click there hits what it shows.
func TestValuesScrollInTheWindow(t *testing.T) {
	p := values(t, i18n.English, release())
	for i := range p.cur.names {
		out, targets := screenOf(t, p, "plain", 24)
		name := p.cur.names[i]
		contains(t, out, "$ just ship", "| "+name+" ", "| =====", "[ Back ]")
		at := slices.IndexFunc(strings.Split(out, "\n"), func(l string) bool { return strings.Contains(l, "| "+name+" ") })
		if tg := fieldRow(t, targets, at, name, out); !strings.Contains(tg.Item, name) {
			t.Errorf("target %q of %s", tg.Item, name)
		}
		keysTo(p, "tab")
	}
	p.form.Focus("version")
	screenOf(t, p, "plain", 24)
	p.Wheel(3)
	if out, _ := screenOf(t, p, "plain", 24); p.form.Focused() != "version" || !strings.Contains(out, "| note ") {
		t.Errorf("focus %q after the wheel", p.form.Focused())
	}
	out, targets := screenOf(t, p, "plain", 24)
	tg := fieldRow(t, targets, 8, "who", out)
	p.Click(tui.NewMouseMap(targets, true, nil).Handle(clickAt(tg.Rect.X, tg.Rect.Y)))
	if p.form.Focused() != "who" {
		t.Errorf("focus %q after a click", p.form.Focused())
	}
}

// In the shell the finished line and the field with the focus stay on screen while the others scroll.
func TestValuesScrollInTheShell(t *testing.T) {
	for _, height := range []int{24, 9, 6} {
		m := newShell(t, Spec{List: mine(t, release())}, i18n.English, 80, height)
		m.keysOf("enter")
		seen := map[string]bool{}
		for i, name := range m.picker.cur.names {
			out := m.content()
			contains(t, out, "> "+name)
			value := m.picker.values[name]
			if value == "" {
				value = pending(name)
			}
			contains(t, out, "'"+strings.ReplaceAll(value, ".", `\056`)+"'")
			for _, n := range m.picker.cur.names {
				seen[n] = seen[n] || strings.Contains(out, "\n  "+n)
			}
			if i < len(m.picker.cur.names)-1 {
				m.keysOf("enter")
			}
		}
		if height == 24 && len(seen) != 8 {
			t.Errorf("seen %v", seen)
		}
		if m.edit != nil {
			t.Fatal("taken before the last enter")
		}
		if m.keysOf("enter"); m.edit == nil {
			t.Fatal("not taken by the last enter")
		}
	}
}

// Nothing of a source of others reaches the terminal as a control character or as another direction of the text.
func TestForeignHelpIsDrawnEscaped(t *testing.T) {
	const bad = "\u202eevil\u200f"
	list, _ := folderOf(t, nil, map[string]map[string]string{"team": {
		snippets.SourceFile: "version: 1\nname: \"Team" + bad + "\"\n",
		"snippets/x.yaml": "name: \"x" + bad + "\"\ntext: \"echo {{v}} {{w}}\"\nvariables:\n  v:\n    comment: \"c" + bad + "\\n\\tlast\"\n    default: \"d" + bad +
			"\"\n    choices: [\"e" + bad + "\", \"f\\n\\tg" + bad + "\"]\n  w:\n    choices: [\"h" + bad + "\"]\n",
		// An escape is no text of a source at all.
		"snippets/y.yaml": "name: y\ntext: echo {{v}}\nvariables:\n  v:\n    comment: \"\\e[2J\"\n",
	}})
	p := newPicker(t, Spec{List: list}, i18n.English)
	contains(t, plain(t, p, 200, 10), "Files left out: 1")
	choose(t, p, "evil")
	if p.stage != stageValues {
		t.Fatalf("stage %d: %q", p.stage, p.failure)
	}
	check := func(out string) {
		t.Helper()
		if strings.ContainsAny(out, "\u202e\u200f\t\x1b") {
			t.Errorf("a control character is drawn: %q", out)
		}
	}
	for range 4 {
		check(plain(t, p, 200, 40))
		out, _ := screenOf(t, p, "plain", 40)
		check(out)
		keysTo(p, "down")
	}
	contains(t, plain(t, p, 200, 40), `c\u202eevil\u200f last`, `d\u202eevil`, `( ) f\n\tg\u202eevil`, `( ) h\u202eevil`, `Team\u202eevil`)
}

// A changed entry keeps the values given, drops those of names that are gone and asks for new ones.
func TestReloadKeepsTheValuesOfTheNamesThatStay(t *testing.T) {
	list, dir := folderOf(t, []snippets.Snippet{{Name: "send", Command: "mail {{to}} {{cc}} {{text}}"}}, nil)
	p := newPicker(t, Spec{List: list, Runs: true}, i18n.English)
	choose(t, p, "send")
	typeText(p, "ada")
	keysTo(p, "tab")
	typeText(p, "bob")
	keysTo(p, "tab")
	typeText(p, "hi")
	put(t, dir+"/mine/snippets/send.yaml", "name: send\ntext: mail {{text}} {{when}} {{to}}\nvariables:\n  when:\n    default: now\n    comment: day\n")
	if keysTo(p, "enter"); p.stage != stageValues || p.form.Focused() != "when" {
		t.Fatalf("stage %d", p.stage)
	}
	out := plain(t, p, 80, 24)
	contains(t, out, "$ mail 'hi' 'now' 'ada'", "day")
	if _, left := p.values["cc"]; left || strings.Contains(out, "bob") {
		t.Errorf("a value of a name that is gone stays: %q", p.values)
	}
	keysTo(p, "enter", "enter")
	contains(t, plain(t, p, 80, 24), "It changed after you chose it.", "$ mail 'hi' 'now' 'ada'")
	if act, _ := p.Update(press("y")); act != actEnter {
		t.Fatalf("answer %q", act)
	}
	if r, _ := p.Result(); len(r.Values.Named) != 3 || r.Line != "mail 'hi' 'now' 'ada'" {
		t.Errorf("result %+v", r)
	}
}

// The key of the button that takes the values answers the question behind it too, so a held key must not answer it.
func TestHeldKeyOfTheButtonDoesNotConfirm(t *testing.T) {
	p := newPicker(t, Spec{List: mine(t, snippets.Snippet{Name: "send", Command: "mail {{to}}", Confirm: true})}, i18n.English)
	choose(t, p, "")
	plain(t, p, 60, 20)
	keysTo(p, "tab", "tab")
	if act, ok := p.form.FocusedButton(); !ok || act != actYes {
		t.Fatalf("focus on %q", act)
	}
	if keysTo(p, "y", "y"); p.stage != stageConfirm {
		t.Fatalf("stage %d", p.stage)
	}
}

// Under the input line of a shell a value after a comment that the shell may read as code is refused with the reason,
// in a window it is not.
func TestShellRefusesACommentThatMovesTheQuotes(t *testing.T) {
	bad := snippets.Snippet{Name: "tidy", Command: "# don't\necho {{x}}"}
	for lang, want := range map[i18n.Lang]string{i18n.English: "Not used: a shell may read a comment", i18n.German: "Nicht verwendet: Eine Shell liest"} {
		m := newShell(t, Spec{List: mine(t, bad)}, lang, 400, 12)
		m.keysOf("enter")
		if m.picker.stage != stageList || m.edit != nil || m.done {
			t.Fatalf("stage %d", m.picker.stage)
		}
		contains(t, m.content(), want, "# don't")
	}
	m := newShell(t, Spec{List: mine(t, snippets.Snippet{Name: "done", Command: `echo "Done!" "{{x}}"`})}, i18n.English, 400, 12)
	m.keysOf("enter")
	contains(t, m.content(), "Not used: a shell may take a ! or ^ for its history", "{{x}}")
	if p := values(t, i18n.English, bad); p.failure != "" {
		t.Error(p.failure)
	}
	for _, sn := range []snippets.Snippet{
		{Name: "after", Command: "echo {{x}} # don't"},
		{Name: "plain", Command: "# print it\necho {{x}}"},
		{Name: "text", Command: "# don't\n{{x}}", Kind: snippets.KindText},
		{Name: "quoted", Command: `echo "{{x}}!"`},
	} {
		m := newShell(t, Spec{List: mine(t, sn)}, i18n.English, 80, 12)
		m.keysOf("enter")
		m.typed("it's")
		if m.keysOf("enter"); m.edit == nil {
			t.Errorf("%s is refused:\n%s", sn.Name, m.content())
		}
	}
	// One that changes to such a comment while it is open is refused too.
	list, dir := folderOf(t, []snippets.Snippet{{Name: "tidy", Command: "echo {{x}}"}}, nil)
	m = newShell(t, Spec{List: list, Runs: true}, i18n.English, 400, 12)
	m.keysOf("enter")
	put(t, dir+"/mine/snippets/tidy.yaml", "name: tidy\ntext: \"# don't\\necho {{x}}\"\n")
	if m.keysOf("enter"); m.edit != nil || m.picker.stage != stageList {
		t.Fatalf("stage %d", m.picker.stage)
	}
	contains(t, m.content(), "# don't")
}

func TestValuesFitEverySize(t *testing.T) {
	for _, look := range []string{"plain", "dark"} {
		for width := 1; width <= 100; width += 9 {
			for height := 1; height <= 40; height += 3 {
				p := values(t, i18n.German, release())
				keysTo(p, "tab", "down")
				out, _ := p.View(looks(t)[look], width, height)
				lines := strings.Split(out, "\n")
				if len(lines) > height {
					t.Errorf("%s %dx%d: %d rows", look, width, height, len(lines))
				}
				for _, l := range lines {
					if w := lipgloss.Width(l); w > width {
						t.Errorf("%s %dx%d: row of %d cells: %q", look, width, height, w, l)
					}
				}
			}
		}
	}
}

func TestGoldenValues(t *testing.T) {
	marked := func(p *Picker) { keysTo(p, "tab", "down", "right") }
	for _, tt := range []struct {
		name, look    string
		lang          i18n.Lang
		width, height int
		do            func(p *Picker)
	}{
		{"values.wide.golden", "plain", i18n.English, 90, 44, nil},
		{"values.marked.golden", "plain", i18n.English, 70, 24, marked},
		{"values.marked.dark.golden", "dark", i18n.English, 70, 24, marked},
		{"values.scrolled.de.golden", "plain", i18n.German, 34, 20, func(p *Picker) { keysTo(p, "tab", "tab", "tab") }},
		{"values.low.golden", "plain", i18n.English, 60, 7, marked},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := values(t, tt.lang, release())
			if tt.do != nil {
				tt.do(p)
			}
			out, _ := p.View(looks(t)[tt.look], tt.width, tt.height)
			checkGolden(t, tt.name, out+"\n")
		})
	}
	t.Run("window", func(t *testing.T) {
		p := values(t, i18n.English, release())
		keysTo(p, "tab", "tab", "tab")
		out, _ := screenOf(t, p, "plain", 22)
		checkGolden(t, "window.values.scrolled.golden", out+"\n")
	})
	for _, tt := range []struct {
		name          string
		lang          i18n.Lang
		width, height int
		keys          string
	}{
		{"shell.values.scrolled.golden", i18n.English, 80, 24, "enter tab tab tab tab"},
		{"shell.values.marked.golden", i18n.English, 80, 24, "enter tab down right"},
		{"shell.values.narrow.de.golden", i18n.German, 32, 12, "enter tab"},
		{"shell.values.low.golden", i18n.English, 60, 5, "enter tab"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newShell(t, Spec{List: mine(t, release())}, tt.lang, tt.width, tt.height)
			m.keysOf(tt.keys)
			checkGolden(t, tt.name, m.content()+"\n")
		})
	}
}
