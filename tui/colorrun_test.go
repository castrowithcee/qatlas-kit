package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

var errExample = errors.New("example")

// gated is a HighlightParts that colours the words of a line with every value from next, and ends with the error from
// end. started counts its runs.
type gated struct {
	started int
	next    chan int // how many lines
	end     chan error
	texts   []string
	ended   chan struct{}
}

func newGated() *gated {
	return &gated{next: make(chan int), end: make(chan error), ended: make(chan struct{}, 100)}
}

func (g *gated) parts(ctx context.Context, text string, part func([][]TextSpan)) error {
	g.started++
	g.texts = append(g.texts, text)
	defer func() { g.ended <- struct{}{} }()
	spans := wordSpans(text)
	for {
		select {
		case n := <-g.next:
			part(spans[:n])
			spans = spans[n:]
		case err := <-g.end:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// message runs cmd while the highlighter gets on.
func (g *gated) message(cmd tea.Cmd, lines int) tea.Msg {
	out := make(chan tea.Msg)
	go func() { out <- cmd() }()
	g.next <- lines
	return <-out
}

func (g *gated) finish(cmd tea.Cmd, err error) tea.Msg {
	out := make(chan tea.Msg)
	go func() { out <- cmd() }()
	g.end <- err
	return <-out
}

func TestEditorColorsComeInParts(t *testing.T) {
	g := newGated()
	e := newEditor(t, EditorSpec{HighlightParts: g.parts}, "ka a\r\nkb b\nkc c\n")
	e.Handle(g.message(e.Recolor(), 1))
	if got := e.roleText(); got != "## a\r\nkb b\nkc c\n" {
		t.Errorf("after the first part: %q", got)
	}
	cmd := e.Recolor()
	if cmd == nil || e.Recolor() != nil {
		t.Error("want one command for the next part")
	}
	e.Handle(g.message(cmd, 1))
	// What is there stays where the rest fails, and the text is not coloured again.
	e.Handle(g.finish(e.Recolor(), errExample))
	if got := e.roleText(); got != "## a\r\n## b\nkc c\n" || e.HighlightError() != errExample || e.Recolor() != nil || g.started != 1 {
		t.Errorf("after the end: %q, %v, %d runs", got, e.HighlightError(), g.started)
	}
	// An edit keeps the colours of the lines the next run does not reach.
	e.press(t, "x")
	e.Handle(g.finish(e.Recolor(), nil))
	if got := e.roleText(); got != "xka a\r\nkb b\nkc c\n" || e.HighlightError() != nil {
		t.Errorf("after a run that finds nothing: %q and %v", got, e.HighlightError())
	}
	if err := e.Load("kd"); err != nil {
		t.Fatal(err)
	}
	e.Handle(g.message(e.Recolor(), 1))
	e.Handle(g.finish(e.Recolor(), nil))
	if e.roleText() != "##" || e.Recolor() != nil {
		t.Errorf("a loaded text: %q", e.roleText())
	}
}

// Nothing found in a text reaches the text an edit, undo or Load made of it.
func TestEditorColorsOfAnOldTextAreDropped(t *testing.T) {
	for name, change := range map[string]func(e *Editor){
		"edit": func(e *Editor) { e.press(t, "x") },
		"undo": func(e *Editor) { e.press(t, "x ctrl+z") },
		"load": func(e *Editor) {
			if err := e.Load("a a\nb b\nc c\n"); err != nil {
				t.Fatal(err)
			}
		},
	} {
		g := newGated()
		e := newEditor(t, EditorSpec{HighlightParts: g.parts}, "ka a\nkb b\nkc c\n")
		e.Handle(g.message(e.Recolor(), 1))
		late := g.message(e.Recolor(), 1)
		change(e)
		want := e.roleText()
		if !e.Handle(late) || e.roleText() != want {
			t.Errorf("%s: a late part changes the colours to %q", name, e.roleText())
		}
		<-g.ended // nobody asked for more: the edit ended the run
		if e.Handle(e.Recolor()()); e.roleText() != want || g.started != 1 {
			t.Errorf("%s: the end of the run changes the colours to %q", name, e.roleText())
		}
		cmd := e.Recolor()
		if cmd == nil {
			t.Fatalf("%s: no new run", name)
		}
		e.Handle(g.message(cmd, 3))
		e.Handle(g.finish(e.Recolor(), nil))
		if text := e.m.text.String(); g.texts[1] != text || e.Recolor() != nil || e.roleText() != (&Editor{m: e.m, colors: editorColors{lines: lineRuns(text)(wordSpans(text))}}).roleText() {
			t.Errorf("%s: coloured %q", name, e.roleText())
		}
	}
}

// Typing in a large text keeps its colours and starts one run once it pauses.
func TestEditorColorsOfALargeTextWaitForAPause(t *testing.T) {
	g := newGated()
	text := strings.Repeat("ka a\n", editorColorsAtOnce/5+1)
	lines := strings.Count(text, "\n")
	e := newEditor(t, EditorSpec{HighlightParts: g.parts}, text)
	e.Handle(g.message(e.Recolor(), lines))
	e.Handle(g.finish(e.Recolor(), nil))
	for i := range 3 {
		e.press(t, "right right x y")
		start := time.Now() // the pause starts with Recolor, not with its command
		cmd := e.Recolor()
		if cmd == nil || e.Recolor() != nil {
			t.Fatal("want one command, the pause")
		}
		if i < 2 {
			e.press(t, "z")
		}
		if got := e.roleText(); g.started != 1 || !strings.HasSuffix(got, strings.Repeat("## a\n", lines-1)) {
			t.Fatalf("while typing: %d runs, %q", g.started, got[:40])
		}
		if e.Handle(cmd()); time.Since(start) < editorColorPause/2 {
			t.Errorf("the pause took %v", time.Since(start))
		}
	}
	e.Handle(g.message(e.Recolor(), lines))
	if g.started != 2 || g.texts[1] != e.m.text.String() {
		t.Errorf("%d runs after the pause", g.started)
	}
	e.Handle(g.finish(e.Recolor(), nil))
	// Runs that typing ends come less and less often, until one reaches the end.
	for _, want := range []time.Duration{2, 4, 4, 0} {
		e.press(t, "x")
		e.Handle(e.Recolor()())
		e.Handle(g.message(e.Recolor(), 1))
		if want > 0 {
			e.press(t, "x")
			e.Handle(e.Recolor()())
		} else {
			e.Handle(g.finish(e.Recolor(), nil))
		}
		if e.colors.pause != want*editorColorPause {
			t.Errorf("the next pause takes %v, want %v", e.colors.pause, want*editorColorPause)
		}
	}
	g.started = 2
	// A text loaded after an edit does not wait.
	e.press(t, "x")
	if err := e.Load(text); err != nil {
		t.Fatal(err)
	}
	e.Handle(g.message(e.Recolor(), 1))
	if g.started != 3 {
		t.Error("a loaded text waits for a pause")
	}
	e.Handle(g.finish(e.Recolor(), nil))
}

// A run ends although the application asks for nothing more, and a fault in it reaches the command.
func TestEditorColorsRunWithoutTheApplication(t *testing.T) {
	g := newGated()
	e := newEditor(t, EditorSpec{HighlightParts: g.parts}, "ka\nkb\nkc\n")
	g.message(e.Recolor(), 1)
	g.next <- 1
	g.next <- 1
	g.end <- nil
	<-g.ended

	e = newEditor(t, EditorSpec{HighlightParts: func(context.Context, string, func([][]TextSpan)) error { panic("example") }}, "ka")
	defer func() {
		if p := recover(); p != "example" {
			t.Errorf("the command panics with %v", p)
		}
	}()
	e.Recolor()()
}

func TestNewEditorTakesOneHighlighter(t *testing.T) {
	k := newEditor(t, EditorSpec{}, "")
	spec := k.spec
	spec.Highlight, spec.HighlightParts = wordSpans, newGated().parts
	if _, err := NewEditor(spec, k.keys, k.text); err == nil {
		t.Error("an editor with two highlighters")
	}
}

func (v *TextView) roleText() string {
	var out []string
	for _, ln := range v.lines {
		b, at := []byte(ln.text), 0
		for _, r := range ln.runs {
			for ; at < r.end; at++ {
				if r.masked {
					b[at] = '*'
				} else if r.role != TextRolePlain {
					b[at] = '#'
				}
			}
		}
		out = append(out, string(b))
	}
	return strings.Join(out, "\n")
}

func TestTextViewColorsComeInParts(t *testing.T) {
	g := newGated()
	v := newText(t, TextViewSpec{HighlightParts: g.parts, MaxLines: 4, MaxLineRunes: 6}, i18n.English)
	if v.Recolor() != nil {
		t.Error("a command without a text")
	}
	v.SetText("ka a\r\nkb b\nkc kc long\nkd\nke\nkf\n", nil)
	v.View(looks(t)["dark"], 40, 3)
	v.Act("down")
	v.typeQuery("b")
	cmd := v.Recolor()
	if cmd == nil || v.Recolor() != nil {
		t.Fatal("want one command")
	}
	first := g.message(cmd, 1)
	if other := newText(t, TextViewSpec{}, i18n.English); other.Handle(first) || v.Handle(tea.KeyPressMsg{}) {
		t.Error("a message of another part is taken")
	}
	if !v.Handle(first) || v.roleText() != "## a\nkb b\nkc kc \nkd" {
		t.Errorf("after the first part: %q", v.roleText())
	}
	v.Handle(g.message(v.Recolor(), 3))
	v.Handle(g.finish(v.Recolor(), errExample))
	if v.roleText() != "## a\n## b\n## ## \n##" || v.HighlightError() != errExample || v.Recolor() != nil {
		t.Errorf("after the end: %q and %v", v.roleText(), v.HighlightError())
	}
	if g.texts[0] != "ka a\nkb b\nkc kc long\nkd\n" {
		t.Errorf("text %q", g.texts[0])
	}
	if v.top != 1 || v.Query() != "b" || len(v.hits) != 1 {
		t.Errorf("the colours move the view: line %d, search %q", v.top, v.Query())
	}

	v.SetText("ka\nkb\n", nil)
	v.Handle(g.message(v.Recolor(), 1))
	late := g.message(v.Recolor(), 1)
	v.SetText("a\nb\n", nil)
	if <-g.ended; !v.Handle(late) || v.roleText() != "a\nb" || v.HighlightError() != nil {
		t.Errorf("a late part colours another text: %q", v.roleText())
	}
	if v.Handle(v.Recolor()()); v.roleText() != "a\nb" {
		t.Errorf("the end of a stopped run colours another text: %q", v.roleText())
	}
	if v.Handle(g.finish(v.Recolor(), nil)); g.texts[len(g.texts)-1] != "a\nb" || v.Recolor() != nil {
		t.Errorf("text %q", g.texts)
	}
}

// What SetText masks stays masked whatever comes later, and a part may mask more.
func TestTextViewColorsNeverUncover(t *testing.T) {
	parts := func(_ context.Context, text string, part func([][]TextSpan)) error {
		part([][]TextSpan{{{Start: 0, End: 9, Role: TextRoleString}}, {{Start: 0, End: 5, Masked: true}}})
		return nil
	}
	v := newText(t, TextViewSpec{HighlightParts: parts}, i18n.English)
	v.SetText("a: fern01\nmoss2\n", [][]TextSpan{{{Start: 3, End: 9, Role: TextRoleKey, Masked: true}}})
	shown := func() string { return ansi.Strip(strings.Join(textRows(t, v, "dark", 30, 4), "\n")) }
	if got := shown(); strings.Contains(got, "fern") || !strings.Contains(got, "moss2") {
		t.Errorf("before the sections:\n%s", got)
	}
	for cmd := v.Recolor(); cmd != nil; cmd = v.Recolor() {
		v.Handle(cmd())
	}
	if got := shown(); strings.Contains(got, "fern") || strings.Contains(got, "moss") || v.roleText() != "###******\n*****" {
		t.Errorf("with the sections %q:\n%s", v.roleText(), got)
	}
	if v.typeQuery("moss"); len(v.hits) != 0 {
		t.Error("the search finds a masked text")
	}
	if !slices.ContainsFunc(v.lines[0].runs, func(r textRun) bool { return r.role == TextRoleString }) {
		t.Error("no role from the parts")
	}
}
