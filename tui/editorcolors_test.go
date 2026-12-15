package tui

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// wordSpans colours every word that starts with k as a key.
func wordSpans(text string) [][]TextSpan {
	var out [][]TextSpan
	for line := range strings.SplitSeq(text, "\n") {
		var spans []TextSpan
		for i := 0; i < len(line); i++ {
			if line[i] == 'k' && (i == 0 || line[i-1] == ' ') {
				end := i + 1
				for end < len(line) && line[end] != ' ' && line[end] != '\r' {
					end++
				}
				spans = append(spans, TextSpan{Start: i, End: end, Role: TextRoleKey})
			}
		}
		out = append(out, spans)
	}
	return out
}

// roleText is the text with every coloured byte as "#".
func (e *Editor) roleText() string {
	b := []byte(e.m.text.String())
	for line, runs := range e.colors.lines {
		start, end, at := e.m.text.lineStart(line), e.m.text.lineEnd(line), 0
		for _, r := range runs {
			for ; at < r.end && start+at < end; at++ {
				if r.role != TextRolePlain {
					b[start+at] = '#'
				}
			}
		}
	}
	return string(b)
}

func TestEditorRecolorsBesideTyping(t *testing.T) {
	ran := 0
	e := newEditor(t, EditorSpec{Highlight: func(text string) [][]TextSpan { ran++; return wordSpans(text) }}, "a kb c\r\nkd e\r\n")
	cmd := e.Recolor()
	if cmd == nil || e.Recolor() != nil || ran != 0 {
		t.Fatal("want one command, which has not run yet")
	}
	msg := cmd()
	if other := newEditor(t, EditorSpec{}, ""); other.Handle(msg) || other.Recolor() != nil || e.Handle(tea.KeyPressMsg{}) {
		t.Error("a message of another part is taken")
	}
	if !e.Handle(msg) || e.roleText() != "a ## c\r\n## e\r\n" || e.Recolor() != nil {
		t.Errorf("coloured %q", e.roleText())
	}
	// Until the next result the colours stay at their text, and what is typed takes that of the word.
	e.press(t, "right right right right x")
	if got := e.roleText(); got != "a ### c\r\n## e\r\n" {
		t.Errorf("after a character: %q", got)
	}
	e.press(t, "left enter enter")
	if got := e.roleText(); got != "a ##\r\n\r\n# c\r\n## e\r\n" {
		t.Errorf("after two lines: %q", got)
	}
	cmd = e.Recolor()
	late := cmd()
	e.press(t, "k")
	if e.Recolor() != nil {
		t.Error("a second command while one runs")
	}
	was := e.roleText()
	if !e.Handle(late) || e.roleText() != was {
		t.Errorf("a late result changes the colours to %q", e.roleText())
	}
	if cmd = e.Recolor(); cmd == nil || !e.Handle(cmd()) || e.roleText() != "a ##\r\n\r\n## c\r\n## e\r\n" {
		t.Errorf("coloured again %q", e.roleText())
	}
	if err := e.Load("kx"); err != nil || e.roleText() != "kx" {
		t.Errorf("a loaded text has old colours: %q", e.roleText())
	}
}

// What an edit leaves keeps its colour, whatever the edit, and undo and redo likewise.
func TestEditorColorsStayAtTheirText(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 12))
	for range 30 {
		pieces := []string{"k1", "ab", " ", "\n", "\r\n", "kxyz", "\n\n", "漢"}
		random := func(n int) string {
			var b strings.Builder
			for range n {
				b.WriteString(pieces[rng.IntN(len(pieces))])
			}
			return b.String()
		}
		e := newEditor(t, EditorSpec{Highlight: wordSpans}, random(200))
		e.Handle(e.Recolor()())
		// known holds for each byte whether it is coloured, or '?' for what was typed since.
		known := []byte(e.roleText())
		e.m.swapping = func(at int, removed, inserted string) {
			e.swapping(at, removed, inserted)
			known = slices.Replace(known, at, at+len(removed), []byte(strings.Repeat("?", len(inserted)))...)
		}
		for range 60 {
			e.m.choose(rng.IntN(e.m.text.size+1), rng.IntN(e.m.text.size+1))
			if rng.IntN(5) > 0 {
				e.m.move(e.m.sel.head, false)
				e.m.move(min(e.m.sel.head+rng.IntN(20), e.m.text.size), true)
			}
			switch rng.IntN(5) {
			case 0:
				e.Act(ActionEditorUndo)
			case 1:
				e.Act(ActionEditorRedo)
			default:
				e.Paste(random(1 + rng.IntN(4)))
			}
			got := e.roleText()
			for i, want := range known {
				if want != '?' && (want == '#') != (got[i] == '#') {
					t.Fatalf("byte %d is coloured %v, want %v\n%q\n%q", i, got[i] == '#', want == '#', got, known)
				}
			}
		}
	}
}

// Sections of the application are not trusted: none of them breaks the view or an edit.
func TestEditorTakesAnySpans(t *testing.T) {
	rng := rand.New(rand.NewPCG(13, 14))
	st := looks(t)["dark"]
	for range 200 {
		spans := func(string) [][]TextSpan {
			out := make([][]TextSpan, rng.IntN(60))
			for i := range out {
				for range rng.IntN(4) {
					out[i] = append(out[i], TextSpan{Start: rng.IntN(40) - 10, End: rng.IntN(60) - 10, Role: TextRole(rng.IntN(9)), Masked: rng.IntN(4) == 0})
				}
			}
			return out
		}
		e := newEditor(t, EditorSpec{Highlight: spans, Wrap: rng.IntN(2) == 0}, randomText(rng, 100))
		e.SetFocused(false)
		for range 5 {
			if cmd := e.Recolor(); cmd != nil {
				e.Handle(cmd())
			}
			e.m.choose(rng.IntN(e.m.text.size+1), rng.IntN(e.m.text.size+1))
			e.Paste(randomText(rng, 5))
			out, _ := e.View(st, 50, 12)
			e.colors.lines = nil
			if plain, _ := e.View(st, 50, 12); ansi.Strip(out) != ansi.Strip(plain) {
				t.Fatalf("the colours change the text:\n%s\n%s", ansi.Strip(out), ansi.Strip(plain))
			}
		}
	}
}

// BenchmarkEditorScreen is a key press in 5 MiB with everything an application does after it: the edit, the
// next command of the colours and the drawing of a large screen.
func BenchmarkEditorScreen(b *testing.B) {
	const size = 5 << 20
	short := "func plant(bed int) string {\r\n\treturn \"wintergreen 漢字\" + k1 + k2\r\n}\r\n"
	set, err := NewThemeSet([]Theme{DarkTheme("bench")})
	if err != nil {
		b.Fatal(err)
	}
	st, _ := set.Resolve("bench", ProfileTrueColor, CharsetUnicode, nil)
	for _, text := range []struct{ name, text string }{
		{"lines", strings.Repeat(short, size/len(short))},
		{"oneline", strings.Repeat("wintergreen k1 漢字 ", size/22)},
		{"onewide", strings.Repeat("漢", size/3)},
	} {
		for _, wrap := range []bool{false, true} {
			for _, keys := range []struct{ name, keys string }{
				{"type", "w i n t e r"}, {"enter", "enter x ctrl+z ctrl+z"}, {"move", "down down up left pgdown pgup"}, {"ends", "end home"},
			} {
				b.Run(fmt.Sprintf("%s/wrap=%v/%s", text.name, wrap, keys.name), func(b *testing.B) {
					e := newEditor(b, EditorSpec{Wrap: wrap, Numbers: true, Highlight: wordSpans}, text.text)
					e.Handle(e.Recolor()())
					e.m.move(size/2, false)
					e.follow = true
					e.View(st, 200, 60)
					var msgs []tea.KeyPressMsg
					for _, name := range strings.Fields(keys.keys) {
						msgs = append(msgs, editKey(name))
					}
					for i := 0; b.Loop(); i++ {
						e.Update(msgs[i%len(msgs)])
						e.Recolor()
						e.View(st, 200, 60)
					}
				})
			}
		}
		b.Run(text.name+"/colours", func(b *testing.B) {
			e := newEditor(b, EditorSpec{Highlight: wordSpans}, text.text)
			msg := e.Recolor()()
			for b.Loop() {
				e.Handle(msg)
				e.View(st, 200, 60)
			}
		})
	}
}

// Text that was deleted comes back plain with undo, so the colours are made anew although the text is the one
// they were made from.
func TestEditorRecolorsAfterUndo(t *testing.T) {
	e := newEditor(t, EditorSpec{Highlight: func(text string) [][]TextSpan {
		return [][]TextSpan{{{Start: 0, End: len(text), Role: TextRoleKey}}}
	}}, "abc")
	e.Handle(e.Recolor()())
	want := e.roleText()
	e.Act(e.spec.Keys.SelectAll)
	e.Act(e.spec.Keys.Cut)
	e.Act(e.spec.Keys.Undo)
	cmd := e.Recolor()
	if cmd == nil {
		t.Fatalf("no colours for %q", e.roleText())
	}
	if e.Handle(cmd()); e.roleText() != want || e.Recolor() != nil {
		t.Errorf("after undo %q, want %q", e.roleText(), want)
	}
}
