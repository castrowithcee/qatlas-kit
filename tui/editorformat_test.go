package tui

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/markdown"
)

var formatLook = sync.OnceValue(func() Styles {
	set, err := NewThemeSet([]Theme{DarkTheme("example dark")})
	if err != nil {
		panic(err)
	}
	st, _ := set.Resolve("example dark", ProfileTrueColor, CharsetUnicode, nil)
	return st
})

// split runs the commands of the formatted display until none is due.
func (e *Editor) split() {
	for cmd := e.reformat(); cmd != nil; cmd = e.reformat() {
		e.Handle(cmd())
	}
}

// formattedAt is editorAt with the formatted display, drawn in w by h cells.
func formattedAt(t testing.TB, spec EditorSpec, marked string, w, h int) *Editor {
	t.Helper()
	spec.Formatted = true
	e := editorAt(t, spec, marked)
	e.split()
	e.View(formatLook(), w, h)
	return e
}

func (e *Editor) shows(t testing.TB, w, h int) string {
	t.Helper()
	rows := editorRows(t, e, formatLook(), w, h+1)
	for i := range rows {
		rows[i] = strings.TrimRight(strings.TrimRight(ansi.Strip(rows[i]), "▐│"), " ")
	}
	return strings.TrimRight(strings.Join(rows[:h], "\n"), "\n")
}

var formatFragments = []string{
	"# Title", "## Sub", "Title\n===", "word **bold** text", "a [link](http://x.example) b", "plain words that go on and on", "- item", "  - nested",
	"- [ ] task", "* star", "1. one", "2. two", "> quote", "> - in quote", ">", "```", "```go\nx := 1\n\ny\n```", "~~~", "    indented", "\tcode",
	"| a | b |\n|---|:-:|\n| 1 | **2** |", "| x |", "|---|", "---", "***", "<div>", "</div>", "<!-- a", "-->", "[r]: http://r.example", "[r]", "&amp; `code`",
	"", "", "", " ", "漢字", "x\\", "-", "e\u0301", "tab\there",
}

func randomMarkdown(rng *rand.Rand, n int) string {
	var b strings.Builder
	brk := []string{"\n", "\n", "\n", "\r\n"}[rng.IntN(4)]
	for range n {
		b.WriteString(strings.ReplaceAll(formatFragments[rng.IntN(len(formatFragments))], "\n", brk))
		if rng.IntN(20) > 0 {
			b.WriteString(brk)
		}
	}
	return b.String()
}

// checkBlocks compares the blocks kept through the edits with those of the text split anew.
func (e *Editor) checkBlocks(t testing.TB) {
	t.Helper()
	f, src := &e.format, e.m.text.String()
	if !f.split || f.dirty || f.running {
		t.Fatalf("the text is not split: %v, %v, %v", f.split, f.dirty, f.running)
	}
	blocks := markdown.Parse([]byte(src))
	d := newMarkdownDocTab(src, blocks, e.tab)
	want := formatBlocks(d, blocks, 0)
	list := func(blocks []formatBlock, start func(int) int, end func(int) int) string {
		var b strings.Builder
		for i := range blocks {
			fb := &blocks[i]
			fmt.Fprintf(&b, "%d-%d %v\n", start(i), end(i), fb.apart)
			for k := fb.first; k < fb.first+fb.n; k++ {
				for _, r := range fb.doc.layout(k, markdownForm{width: 30}).rows {
					for _, c := range r.cells {
						fmt.Fprintf(&b, "%s@%d ", c.text, c.src-fb.src+start(i))
					}
					b.WriteByte('\n')
				}
			}
		}
		return b.String()
	}
	got := list(f.blocks, f.start, f.end)
	fresh := list(want, func(i int) int { return want[i].start }, func(i int) int { return want[i].end })
	if got != fresh {
		t.Fatalf("the blocks of %q are\n%s\nwant\n%s", src, got, fresh)
	}
	at := 0
	for i := range f.blocks {
		if f.start(i) < at || f.end(i) <= f.start(i) || strings.Trim(src[at:f.start(i)], " \t\r\n") != "" {
			t.Fatalf("block %d of %q from %d to %d leaves out text", i, src, f.start(i), f.end(i))
		}
		at = f.end(i)
	}
	if strings.Trim(src[at:], " \t\r\n") != "" {
		t.Fatalf("the blocks of %q leave out its end", src)
	}
}

// checkRows steps through all rows down and up again.
func (e *Editor) checkRows(t testing.TB) {
	t.Helper()
	var down, up []editorRow
	for r := e.rowOfLine(0, true); ; {
		down = append(down, r)
		next := e.step(r, 1)
		if next == r {
			break
		}
		r = next
	}
	for r := e.lastRow(); ; {
		up = append(up, r)
		next := e.step(r, -1)
		if next == r {
			break
		}
		r = next
	}
	if slices.Reverse(up); !slices.Equal(down, up) {
		t.Fatalf("%q has %d rows down and %d up", e.m.text.String(), len(down), len(up))
	}
}

// formatRun plays ops on an editor with the formatted display and, but for those that depend on the drawing, on one
// without, and returns both.
func formatRun(t testing.TB, st map[string]Styles, text string, ops []byte, edits bool) (e, plain *Editor) {
	spec := EditorSpec{Wrap: len(ops)%2 == 0, Lists: len(ops)%3 == 0, Numbers: len(ops)%5 == 0, TabWidth: 1 + len(ops)%8}
	e, plain = newEditor(t, spec, text), newEditor(t, spec, text)
	style, w, h := st["colour"], 20+len(ops)%50, 4+len(ops)%9
	var cmd tea.Cmd
	var targets []Target
	draw := func() {
		var out string
		out, targets = e.View(style, w, h)
		for _, row := range strings.Split(out, "\n") {
			if ansi.StringWidth(row) != w {
				t.Fatalf("a row of %d cells, want %d: %q", ansi.StringWidth(row), w, row)
			}
		}
		plain.View(style, w, h)
	}
	moves := []string{"left", "right", "up", "down", "home", "end", "ctrl+left", "ctrl+right", "ctrl+home", "ctrl+end", "shift+left", "shift+right",
		"shift+up", "shift+down", "shift+end", "ctrl+shift+end", "ctrl+a"}
	changes := []string{"a", "-", "`", "#", "|", ">", "[", "]", ":", "enter", "enter", "backspace", "delete", "ctrl+z", "ctrl+z", "ctrl+y", "tab", "shift+tab"}
	draw()
	e.SetFormatted(true)
	// Only a click on a check box changes the text without a key, so runs that only move refuse it.
	e.SetReadOnly(!edits)
	// follow does to plain what a click did to the text of e, which is one byte.
	follow := func(was uint64) bool {
		if e.m.revision() == was {
			return false
		}
		got, want := e.m.text.String(), plain.m.text.String()
		i := 0
		for got[i] == want[i] {
			i++
		}
		_, revision := plain.Snapshot()
		plain.ReplaceRanges(revision, []EditorRange{{i, i + 1, got[i : i+1]}})
		formatTicks++
		return true
	}
	both := func(f func(e *Editor)) { f(e); f(plain) }
	for i := 0; i < len(ops); i++ {
		op := int(ops[i])
		arg := 0
		if i+1 < len(ops) {
			arg = int(ops[i+1])
		}
		same := true
		switch {
		case op < 80:
			both(func(e *Editor) { e.press(t, moves[op%len(moves)]) })
		case op < 140 && edits:
			both(func(e *Editor) { e.press(t, changes[op%len(changes)]) })
		case op < 146 && edits:
			both(func(e *Editor) {
				e.Paste(formatFragments[arg%len(formatFragments)] + "\n\n" + formatFragments[arg/2%len(formatFragments)])
			})
		case op < 149 && edits:
			both(func(e *Editor) {
				e.search = editorSearch{open: true, find: newTextLine("e"), replace: newTextLine([]string{"", "x", "- e"}[arg%3])}
				e.compile()
				e.replaceMatches()
				e.search = editorSearch{}
			})
		case op < 164 && edits:
			if cmd == nil {
				e.split()
			}
			draw()
			if at := strings.Index(e.m.text.String(), []string{"[ ]", "[x]"}[arg%2]); at >= 0 && len(e.boxes()) == 0 {
				e.scrollTo(at)
				draw()
				same = false
			}
			if boxes := e.boxes(); len(boxes) > 0 {
				at, was := boxes[arg%len(boxes)], e.m.revision()
				m := NewMouseMap(targets, true, nil)
				e.Mouse(m, tea.MouseClickMsg{X: at.X, Y: at.Y, Button: tea.MouseLeft})
				e.Mouse(m, tea.MouseReleaseMsg{X: at.X, Y: at.Y, Button: tea.MouseLeft})
				same = !follow(was) && same
			}
		case op < 170:
			draw()
		case op < 190:
			if cmd == nil {
				cmd = e.reformat()
			}
		case op < 210:
			if cmd != nil {
				e.Handle(cmd())
				cmd = nil
			}
		case op < 214:
			e.press(t, []string{"pgdown", "pgup", "shift+pgdown", "shift+pgup"}[op-210])
			same = false
		case op < 218:
			e.Wheel(arg%7 - 3)
			draw()
		case op < 238:
			m, was := NewMouseMap(targets, true, nil), e.m.revision()
			e.Mouse(m, tea.MouseClickMsg{X: arg % w, Y: op % h, Button: tea.MouseLeft})
			if op%3 == 0 {
				e.Mouse(m, tea.MouseMotionMsg{X: arg % 7, Y: arg % 11, Button: tea.MouseLeft})
			}
			e.Mouse(m, tea.MouseReleaseMsg{X: arg % 7, Y: arg % 11, Button: tea.MouseLeft})
			follow(was)
			same = false
		case op < 242:
			e.SetFormatted(!e.Formatted())
		case op < 246:
			style = []Styles{st["colour"], st["none"], st["mono"]}[arg%3]
			w = 8 + arg%60
		default:
			e.scrollTo(arg * 3)
			draw()
		}
		if !same {
			sel := e.m.sel
			both(func(e *Editor) { e.m.choose(sel.anchor, sel.head); e.goal = editorGoal{} })
		}
		if got, want := e.marked(), plain.marked(); got != want {
			t.Fatalf("operation %d of %d leads to\n%q\nwant\n%q", i, op, got, want)
		}
	}
	if cmd != nil {
		e.Handle(cmd())
	}
	e.SetFormatted(true)
	e.split()
	draw()
	return e, plain
}

// formatTicks counts the boxes formatRun ticked.
var formatTicks int

// boxes are the cells of the check boxes on screen, as of the frame drawn last.
func (e *Editor) boxes() (out []Rect) {
	for y := range e.body {
		r := e.step(e.topRow(), y)
		if !r.drawn || y > 0 && e.step(e.topRow(), y-1) == r {
			continue
		}
		x := e.mark + e.num
		for _, c := range e.pieceRows(e.blockAt(r.lineStart), r.at.piece)[r.at.row].cells {
			if c.box && x < e.mark+e.num+e.room {
				out = append(out, Rect{X: x, Y: y})
			}
			x += c.cells
		}
	}
	return out
}

func checkFormatRun(t testing.TB, st map[string]Styles, text string, ops []byte) {
	if e, _ := formatRun(t, st, text, ops, false); e.m.text.String() != text || e.Modified() {
		t.Fatalf("moving changes %q to %q", text, e.m.text.String())
	}
	e, plain := formatRun(t, st, text, ops, true)
	if got, want := e.marked(), plain.marked(); got != want {
		t.Fatalf("the same keys lead to\n%q\nwant\n%q", got, want)
	}
	e.checkBlocks(t)
	e.checkRows(t)
}

func TestEditorFormattedKeepsTheText(t *testing.T) {
	rng, st := rand.New(rand.NewPCG(4, 55)), markdownLooks(t)
	ticks := formatTicks
	defer func() {
		if formatTicks-ticks < 60 {
			t.Errorf("only %d boxes were ticked", formatTicks-ticks)
		}
	}()
	for range 200 {
		ops := make([]byte, rng.IntN(80))
		for i := range ops {
			ops[i] = byte(rng.IntN(256))
		}
		checkFormatRun(t, st, randomMarkdown(rng, rng.IntN(30))+"\n\n- [ ] weed\n\n> 1. [x] water\n", ops)
	}
}

// Opening, switching and moving never change a byte, and typing changes the same bytes in both displays.
func FuzzEditorFormatted(f *testing.F) {
	rng, st := rand.New(rand.NewPCG(4, 56)), markdownLooks(f)
	for range 20 {
		ops := make([]byte, 30)
		for i := range ops {
			ops[i] = byte(rng.IntN(256))
		}
		f.Add(randomMarkdown(rng, 12), ops)
	}
	f.Fuzz(func(t *testing.T, text string, ops []byte) {
		if len(text) > 4096 || len(ops) > 200 {
			t.Skip()
		}
		checkFormatRun(t, st, text, ops)
	})
}

// A split of the part around an edit leads to the blocks of the whole text, also where the edit changes what stands far
// behind it.
func TestEditorFormattedSplitsAPart(t *testing.T) {
	rng := rand.New(rand.NewPCG(4, 57))
	parts, wholes := 0, 0
	for range 100 {
		e := formattedAt(t, EditorSpec{MaxFormatBytes: MarkdownMaxBytes}, "|"+strings.ReplaceAll(randomMarkdown(rng, 200), "]:", "]"), 60, 20)
		for range 10 {
			near := rng.IntN(e.m.text.size + 1)
			for range 1 + rng.IntN(3) {
				at := min(near+rng.IntN(100), e.m.text.size)
				e.m.choose(at, min(at+rng.IntN(1+rng.IntN(60)), e.m.text.size))
				text := formatFragments[rng.IntN(len(formatFragments))]
				switch rng.IntN(5) {
				case 0:
					text = "\n" + text + "\n"
				case 1:
					text = "\n"
				case 2:
					text = ""
				case 3:
					e.Act(e.spec.Keys.Undo)
				}
				e.edit(func() error { return e.m.insert(text) })
			}
			for cmd := e.reformat(); cmd != nil; cmd = e.reformat() {
				m := cmd().(editorFormatted)
				e.Handle(m)
				if parts++; m.whole {
					parts--
					wholes++
				}
			}
			e.checkBlocks(t)
		}
	}
	if parts < 300 {
		t.Errorf("only %d parts beside %d whole texts were split", parts, wholes)
	}
}

// Every split makes a document of the whole part it splits, so rows kept of an old one hold all of it in memory.
func TestEditorFormattedDropsTheRowsOfAnOldSplit(t *testing.T) {
	for name, text := range map[string]string{"whole": "- a ^fern\n- moss\n- ivy", "part": strings.Repeat("moss\n\n", 40) + "fern ^\n\n" + strings.Repeat("ivy\n\n", 40)} {
		e := formattedAt(t, EditorSpec{Wrap: true}, text, 30, 10)
		for range 5 {
			e.Update(editKey("x"))
			e.split()
			e.View(formatLook(), 30, 10)
		}
		live := map[*markdownPiece]bool{}
		for _, b := range e.format.blocks {
			if b.doc != nil {
				for k := range b.n {
					live[&b.doc.pieces[b.first+k]] = true
				}
			}
		}
		if len(e.format.kept) == 0 {
			t.Fatalf("%s: no rows are kept", name)
		}
		for p := range e.format.kept {
			if !live[p] {
				t.Fatalf("%s: rows of a split that is gone are kept", name)
			}
		}
	}
}
