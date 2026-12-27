package snippetpick

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// newShell is the model of the shell program on a terminal of width by height cells.
func newShell(t *testing.T, spec Spec, lang i18n.Lang, width, height int) *shellModel {
	t.Helper()
	keys := keymap(t, tui.CharsetASCII)
	text := translator(t, lang, keys)
	if spec.List == nil {
		spec.List = mine(t)
	}
	if spec.Keys == (Keys{}) {
		spec.Keys = exampleKeys()
	}
	p, err := New(spec, keys, text)
	if err != nil {
		t.Fatal(err)
	}
	p.inShell = true
	m := &shellModel{picker: p, keys: keys, text: text, styles: looks(t)["plain"], rows: ShellRows}
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return m
}

// keysOf presses every key of the space separated names; a single character is typed.
func (m *shellModel) keysOf(names string) {
	for _, n := range strings.Fields(names) {
		m.Update(press(n))
	}
}

func (m *shellModel) typed(s string) {
	for _, r := range s {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func (m *shellModel) content() string { return ansi.Strip(m.View().Content) }

func TestShellStartFilterNarrowsAndOneHitDoesNotContinue(t *testing.T) {
	spec := sampleSpec(t)
	spec.Filter = "greet"
	m := newShell(t, spec, i18n.English, 70, 12)
	if got := shown(m.picker); len(got) != 1 || got[0] != "greet" {
		t.Fatalf("shown %v", got)
	}
	if m.edit != nil || m.done || m.picker.stage != stageList {
		t.Fatal("a single hit went on by itself")
	}
	contains(t, m.content(), "greet")
	if strings.Contains(m.content(), "copy") {
		t.Error("the filter does not hold")
	}
}

func TestShellChoosesAsksAndHandsOverTheEditedLine(t *testing.T) {
	m := newShell(t, sampleSpec(t), i18n.English, 70, 12)
	m.typed("copy")
	m.keysOf("enter")
	contains(t, m.content(), "Value for target")
	m.typed("dest")
	m.keysOf("enter")
	if m.edit == nil || m.done {
		t.Fatal("the line is not up to edit")
	}
	res, _ := m.picker.Result()
	if got := m.edit.String(); got != res.Line {
		t.Fatalf("line %q, want %q", got, res.Line)
	}
	contains(t, m.content(), "$ cp ", "use line", "cancel")
	// {} at the cursor: the cursor stands where the first {} is.
	cur := m.View().Cursor
	if cur == nil || cur.X != len(linePrefix)+len([]rune(res.Line[:res.ListAt])) || cur.Y != 1 {
		t.Fatalf("cursor %+v, ListAt %d of %q", cur, res.ListAt, res.Line)
	}
	m.typed("-v ")
	m.keysOf("enter")
	if !m.done || !m.chosen || !strings.HasPrefix(m.line, "cp ") || !strings.Contains(m.line, "-v ") {
		t.Fatalf("result %q %v", m.line, m.chosen)
	}
	if m.content() != "" {
		t.Error("the rows stay after the end")
	}
	if strings.Contains(m.line, "-v") && res.Line == m.line {
		t.Error("the edit is lost")
	}
}

func TestShellWithoutPlaceholderOffersTheLineAtItsEnd(t *testing.T) {
	spec := Spec{List: mine(t, snippets.Snippet{Name: "list", Command: "ls -l"})}
	m := newShell(t, spec, i18n.English, 60, 10)
	m.keysOf("enter")
	if m.edit == nil {
		t.Fatal("no line")
	}
	if cur := m.View().Cursor; cur.X != len(linePrefix)+len("ls -l") {
		t.Fatalf("cursor %+v", cur)
	}
	m.keysOf("enter")
	if m.line != "ls -l" || !m.chosen {
		t.Fatalf("%q %v", m.line, m.chosen)
	}
}

func TestShellCancelReturnsNothingAtEveryStage(t *testing.T) {
	for name, do := range map[string]func(m *shellModel){
		"list":  func(m *shellModel) { m.keysOf("esc") },
		"ctrlc": func(m *shellModel) { m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}) },
		"line":  func(m *shellModel) { m.typed("tail"); m.keysOf("enter esc") },
		"typed": func(m *shellModel) { m.typed("tail"); m.keysOf("enter"); m.typed("zz"); m.keysOf("esc") },
	} {
		t.Run(name, func(t *testing.T) {
			m := newShell(t, sampleSpec(t), i18n.English, 70, 12)
			do(m)
			if !m.done || m.chosen || m.line != "" || m.content() != "" {
				t.Fatalf("done %v chosen %v line %q", m.done, m.chosen, m.line)
			}
		})
	}
}

// With a filter typed, back clears it first; only without one it cancels.
func TestShellBackClearsTheFilterBeforeItCancels(t *testing.T) {
	spec := sampleSpec(t)
	spec.Filter = "tail"
	m := newShell(t, spec, i18n.English, 70, 12)
	m.keysOf("esc")
	if m.done || len(shown(m.picker)) != 4 {
		t.Fatalf("done %v shown %v", m.done, shown(m.picker))
	}
	m.keysOf("esc")
	if !m.done {
		t.Fatal("no cancel")
	}
}

// A line wider than the room is wrapped, and enter hands it over only once every row was on screen.
func TestShellLongLineIsSeenWholeBeforeItIsHandedOver(t *testing.T) {
	long := "echo " + strings.Repeat("0123456789 ", 12) // 126 cells
	spec := Spec{List: mine(t, snippets.Snippet{Name: "long", Command: long})}
	m := newShell(t, spec, i18n.English, 30, 5) // 3 rows in total below the title: room of 1
	m.keysOf("enter")
	if m.edit == nil {
		t.Fatal("no line")
	}
	first := m.content()
	for _, l := range strings.Split(m.View().Content, "\n") {
		if ansi.StringWidth(l) > 30 {
			t.Fatalf("row too wide: %q", l)
		}
	}
	m.keysOf("enter")
	if m.done || !m.unread {
		t.Fatal("handed over a line that was not seen")
	}
	contains(t, m.content(), "showing more")
	seen := first + m.content()
	for i := 0; i < 20 && !m.done; i++ {
		m.keysOf("enter")
		seen += m.content()
	}
	if !m.done || !m.chosen || m.line != long {
		t.Fatalf("done %v line %q", m.done, m.line)
	}
	contains(t, seen, "$ echo")
}

// A change of the text makes every row unseen again.
func TestShellEditOfALongLineAsksForAnotherLook(t *testing.T) {
	long := "echo " + strings.Repeat("abcdefghi ", 12)
	spec := Spec{List: mine(t, snippets.Snippet{Name: "long", Command: long})}
	m := newShell(t, spec, i18n.English, 30, 5)
	m.keysOf("enter")
	for i := 0; i < 20; i++ {
		m.keysOf("up")
	}
	if !m.edit.complete() {
		t.Fatal("not all seen after the scroll")
	}
	m.typed("x")
	if m.edit.complete() {
		t.Fatal("the edit left the rows seen")
	}
	m.keysOf("enter")
	if m.done {
		t.Fatal("handed over")
	}
}

func TestShellResizeKeepsWhatWasNotSeenUnseen(t *testing.T) {
	long := "echo " + strings.Repeat("abcdefghi ", 12)
	spec := Spec{List: mine(t, snippets.Snippet{Name: "long", Command: long})}
	m := newShell(t, spec, i18n.English, 100, 12)
	m.keysOf("enter")
	if !m.edit.complete() {
		t.Fatal("a line that fits is not complete")
	}
	m.Update(tea.WindowSizeMsg{Width: 20, Height: 4})
	if m.edit.complete() {
		t.Fatal("a narrow terminal shows the old rows as seen")
	}
}

// What a snippet or an entry holds never reaches the terminal as a control character.
func TestShellDrawsHostileTextEscaped(t *testing.T) {
	spec := Spec{List: mine(t, snippets.Snippet{Name: "show", Command: "cat {}"}), Entries: []string{"a\x1b[2Jb\u202e.txt"}}
	m := newShell(t, spec, i18n.English, 70, 10)
	m.keysOf("enter")
	out := m.View().Content
	for _, bad := range []string{"\x1b[2J", "\u202e"} {
		if strings.Contains(out, bad) {
			t.Errorf("%q reaches the terminal in %q", bad, out)
		}
	}
	contains(t, ansi.Strip(out), `\x1b`)
	m.keysOf("enter")
	if !strings.Contains(m.line, "\x1b[2J") {
		t.Errorf("the value is not handed over as it is: %q", m.line)
	}
}

func TestShellPasteIsCleanedAndTypedTextEdits(t *testing.T) {
	spec := Spec{List: mine(t, snippets.Snippet{Name: "list", Command: "ls"})}
	m := newShell(t, spec, i18n.English, 60, 10)
	m.keysOf("enter")
	m.Update(tea.PasteMsg{Content: " -a\n\x1b[2J -l\r\n"})
	m.keysOf("home right")
	m.typed("S")
	m.keysOf("end ctrl+w")
	m.keysOf("enter")
	if m.line != "lSs -a [2J " {
		t.Fatalf("line %q", m.line)
	}
}

// Every size draws rows that fit, with the keys in the last row, and never panics.
func TestShellFitsEverySize(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		for width := 1; width <= 90; width += 7 {
			for height := 1; height <= 16; height += 3 {
				m := newShell(t, sampleSpec(t), lang, width, height)
				check := func(stage string) {
					lines := strings.Split(m.View().Content, "\n")
					if len(lines) > max(height-1, 2) {
						t.Errorf("%s %dx%d: %d rows", stage, width, height, len(lines))
					}
					for _, l := range lines {
						if w := ansi.StringWidth(l); w > width {
							t.Errorf("%s %dx%d: row of %d cells: %q", stage, width, height, w, l)
						}
					}
				}
				check("list")
				m.typed("greet")
				m.keysOf("enter")
				check("question")
				m.typed("a very long value that does not fit in a narrow terminal")
				m.keysOf("enter")
				m.typed("b")
				m.keysOf("enter")
				check("line")
			}
		}
	}
}

func TestGoldenShell(t *testing.T) {
	long := "echo " + strings.Repeat("0123456789 ", 12)
	for _, tt := range []struct {
		name          string
		lang          i18n.Lang
		width, height int
		spec          func() Spec
		do            func(m *shellModel)
	}{
		{"shell.list.golden", i18n.English, 70, 14, func() Spec { return sampleSpec(t) }, nil},
		{"shell.list.de.golden", i18n.German, 70, 14, func() Spec { return sampleSpec(t) }, nil},
		{"shell.list.filtered.golden", i18n.English, 70, 14, func() Spec { s := sampleSpec(t); s.Filter = "files"; return s }, nil},
		{"shell.list.narrow.golden", i18n.English, 28, 8, func() Spec { return sampleSpec(t) }, nil},
		{"shell.list.low.golden", i18n.English, 60, 4, func() Spec { return sampleSpec(t) }, nil},
		{"shell.empty.golden", i18n.English, 60, 8, func() Spec { return Spec{Save: tui.ActionSave} }, nil},
		{"shell.prompt.golden", i18n.English, 60, 12, func() Spec { return sampleSpec(t) }, func(m *shellModel) { m.typed("greet"); m.keysOf("enter") }},
		{"shell.line.golden", i18n.English, 60, 12, func() Spec { return sampleSpec(t) }, func(m *shellModel) { m.typed("copy"); m.keysOf("enter"); m.typed("dest"); m.keysOf("enter") }},
		{"shell.line.de.golden", i18n.German, 60, 12, func() Spec { return sampleSpec(t) }, func(m *shellModel) { m.typed("copy"); m.keysOf("enter"); m.typed("dest"); m.keysOf("enter") }},
		{"shell.line.long.golden", i18n.English, 30, 7, func() Spec {
			return Spec{List: mine(t, snippets.Snippet{Name: "long", Command: long})}
		}, func(m *shellModel) { m.keysOf("enter") }},
		{"shell.line.unread.golden", i18n.English, 30, 7, func() Spec {
			return Spec{List: mine(t, snippets.Snippet{Name: "long", Command: long})}
		}, func(m *shellModel) { m.keysOf("enter enter") }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newShell(t, tt.spec(), tt.lang, tt.width, tt.height)
			if tt.do != nil {
				tt.do(m)
			}
			checkGolden(t, tt.name, m.content()+"\n")
		})
	}
}
