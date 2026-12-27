package tui

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// wrapped are the rows of text as drawn in width cells.
func wrapped(text string, width int) []string {
	runes := []rune(text)
	var out []string
	for _, r := range wrapRanges(runes, width) {
		out = append(out, string(runes[r.from:r.shown]))
	}
	return out
}

func TestRowsBreakBetweenWords(t *testing.T) {
	for _, tt := range []struct {
		name, text string
		width      int
		want       []string
	}{
		{"a sentence", "All fields are flat now.", 23, []string{"All fields are flat ", "now."}},
		{"and narrower", "All fields are flat now.", 10, []string{"All fields", "are flat ", "now."}},
		{"closing marks", `say "yes!" (or no).`, 9, []string{`say `, `"yes!" `, `(or no).`}},
		{"a word as wide as the row", "ab abcdefgh cd", 8, []string{"ab ", "abcdefgh", "cd"}},
		{"a word wider than the row", "ab abcdefghijk cd", 8, []string{"ab ", "abcdefgh", "ijk cd"}},
		{"a path", "go /usr/local/bin-x", 16, []string{"go ", "/usr/local/bin-x"}},
		{"blanks at the end", "abcdefgh    ", 8, []string{"abcdefgh"}},
		{"blanks between", "abcdef     gh", 8, []string{"abcdef  ", "gh"}},
		{"only blanks", strings.Repeat(" ", 30), 8, []string{strings.Repeat(" ", 8)}},
		{"leading blanks", "    abcdef", 8, []string{"    ", "abcdef"}},
		{"no-break space", "ab cd\u00a0ef", 7, []string{"ab ", "cd\u00a0ef"}},
		{"ideographs", "漢字漢字漢字", 5, []string{"漢字", "漢字", "漢字"}},
		{"ideographs and their marks", "漢字漢字。「漢」", 8, []string{"漢字漢", "字。", "「漢」"}},
		{"ideographs and letters", "漢字abc漢字", 6, []string{"漢字", "abc漢", "字"}},
		{"kana", "カタカナー", 8, []string{"カタカ", "ナー"}},
		{"thai", "กขคงจฉ", 4, []string{"กขคง", "จฉ"}},
		{"hangul", "한국어 문장", 8, []string{"한국어 ", "문장"}},
		{"combining marks", strings.Repeat("e\u0301", 5), 2, []string{"e\u0301e\u0301", "e\u0301e\u0301", "e\u0301"}},
		{"characters of several wide ones", "👍🏽👍🏽", 6, []string{"👍🏽", "👍🏽"}},
		{"empty", "", 8, []string{""}},
		{"one cell", "a 漢b", 1, []string{"a", "漢", "b"}},
	} {
		if got := wrapped(tt.text, tt.width); !slices.Equal(got, tt.want) {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

// wrapPieces are drawn by every view as they are.
var wrapPieces = []string{"a", "word", "end.", "(x)", "longerword,", "e\u0301", "漢", "字", "。", "한국", "/", "-", " ", " ", " ", "   "}

func randomWords(rng *rand.Rand, pieces int) string {
	var b strings.Builder
	for range pieces {
		b.WriteString(wrapPieces[rng.IntN(len(wrapPieces))])
	}
	return b.String()
}

// Every view that wraps breaks a line at the same places, keeps every character of it and splits no word that fits
// into a row.
func TestEveryViewWrapsAlike(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 12))
	st := looks(t)["dark"]
	for range 150 {
		text, width := randomWords(rng, 1+rng.IntN(60)), 4+rng.IntN(30)
		runes := []rune(text)
		mayBreak := func(at int) bool {
			before, after := runes[at-1], runes[at]
			ideograph := strings.ContainsRune("漢字。", before) || strings.ContainsRune("漢字", after)
			return after != ' ' && (before == ' ' || ideograph && before != '(' && !strings.ContainsRune("。/-\u0301", after))
		}
		ranges := wrapRanges(runes, width)
		at := 0
		for i, r := range ranges {
			if r.from != at || r.to < r.from || cells(runes[r.from:r.shown]) > width || strings.Trim(string(runes[r.shown:r.to]), " ") != "" {
				t.Fatalf("%q in %d cells: row %d is %+v", text, width, i, r)
			}
			at = r.to
			if i == 0 || mayBreak(r.from) {
				continue
			}
			from, to := r.from, r.from
			for from > 0 && !mayBreak(from) {
				from--
			}
			for to < len(runes) && runes[to] != ' ' && (to == r.from || !mayBreak(to)) {
				to++
			}
			if cells(runes[from:to]) <= width || runes[r.from] == '\u0301' {
				t.Fatalf("%q in %d cells: %q is split at %d", text, width, string(runes[from:to]), r.from)
			}
		}
		if at != len(runes) {
			t.Fatalf("%q in %d cells: the rows end at %d of %d", text, width, at, len(runes))
		}

		e := newEditor(t, EditorSpec{Wrap: true}, text)
		e.room = width + 1
		area := textArea{runes: runes}
		areaRows := area.rows(width + 1)
		log := newLog(t, LogViewSpec{Wrap: true}, i18n.English)
		log.Append(LogLine{Text: text})
		view := newText(t, TextViewSpec{Wrap: true}, i18n.English)
		view.SetText(text, nil)
		logRows := log.rows(log.line(0), 0, logGeometry{text: width}, st)
		viewRows := view.rows(view.lines[0], 0, textGeometry{text: width}, st)
		counted := []int{len(areaRows), len(logRows), len(viewRows), log.rowsOf(log.line(0), width), view.rowsOf(view.lines[0], width, "")}
		if slices.ContainsFunc(counted, func(n int) bool { return n != len(ranges) }) {
			t.Fatalf("%q in %d cells: %d rows, the views have %v", text, width, len(ranges), counted)
		}
		row := e.rowAt(0)
		for i, r := range ranges {
			from, to, shown := len(string(runes[:r.from])), len(string(runes[:r.to])), string(runes[r.from:r.shown])
			if row.start != from || row.end != to || areaRows[i].wrapRange != r ||
				ansi.Strip(logRows[i]) != shown || ansi.Strip(viewRows[i]) != shown {
				t.Fatalf("%q in %d cells: row %d is %q, the editor has %q, the field %+v, the log %q, the text %q",
					text, width, i, shown, text[row.start:row.end], areaRows[i], ansi.Strip(logRows[i]), ansi.Strip(viewRows[i]))
			}
			row = e.step(row, 1)
		}
	}
}

// A line longer than a block of the layout keeps its words whole across the blocks.
func TestEditorKeepsWordsAcrossBlocks(t *testing.T) {
	for _, text := range []string{strings.Repeat("words, ", 4000), strings.Repeat("ab漢字。", 2000), strings.Repeat("w ", 4095) + strings.Repeat(" ", 40) + "end"} {
		e := newEditor(t, EditorSpec{Wrap: true}, text)
		e.room = 32
		for r := e.rowAt(0); !r.last(); r = e.step(r, 1) {
			if before, after := text[:r.end], text[r.end:]; !strings.HasSuffix(before, " ") && !strings.HasPrefix(after, "漢") &&
				!strings.HasPrefix(after, "字") && !strings.HasSuffix(before, "。") || strings.HasPrefix(after, " ") || strings.HasPrefix(after, "。") {
				t.Fatalf("a row ends between %q and %q", before[max(len(before)-9, 0):], after[:min(9, len(after))])
			}
		}
	}
}

// A place inside of a very long word is found without the rest of the line.
func TestEditorLaysOutOneBlockOfALongWord(t *testing.T) {
	text := strings.Repeat("a", 6*editorBlockBytes)
	e := newEditor(t, EditorSpec{Wrap: true}, text)
	e.room = 32
	e.rowAt(len(text) / 2)
	if n := e.block.end - e.block.start; n > editorBlockBytes+editorWordBytes {
		t.Errorf("%d bytes are laid out", n)
	}
}

// The cursor shows on every blank at the end of a row, also on those that hang over it, and a click there keeps to
// the row.
func TestCursorShowsOnEveryBlank(t *testing.T) {
	const text = "abcdefghij     klm\topq            "
	for look, st := range looks(t) {
		for _, width := range []int{8, 11, 14, 17, 24} {
			e := newEditor(t, EditorSpec{Wrap: true}, text)
			area := textArea{runes: cleanText(text), limit: 100}
			for at := range len(text) + 1 {
				e.m.move(at, false)
				e.follow = true
				out, targets := e.View(st, width, 9)
				rows := strings.Split(out, "\n")
				for _, r := range rows {
					if lipgloss.Width(r) != width {
						t.Fatalf("%s, %d cells: row %q", look, width, r)
					}
				}
				area.move(at)
				drawn := strings.Join(area.view(width, 9, st, true, ""), "\n")
				if st.profile == ProfileNone || look == "noneascii" {
					if !strings.Contains(out, "|") {
						t.Fatalf("%s, %d cells: no cursor at %d:\n%s", look, width, at, out)
					}
					continue
				}
				if !strings.Contains(drawn, styledCursor(st)) || lipgloss.Width(drawn) != width {
					t.Fatalf("%s, %d cells: no cursor at %d of the field:\n%s", look, width, at, ansi.Strip(drawn))
				}
				x, y, ok := cursorCell(rows, st)
				if !ok {
					t.Fatalf("%s, %d cells: no cursor at %d:\n%s", look, width, at, ansi.Strip(out))
				}
				e.Mouse(NewMouseMap(targets, true, nil), tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
				if e.m.sel.head != at {
					t.Fatalf("%s, %d cells: a click on the cursor at %d leads to %d", look, width, at, e.m.sel.head)
				}
			}
		}
	}
}

// styledCursor is how a cell in the colours of the cursor of a field starts.
func styledCursor(st Styles) string {
	start, _, _ := strings.Cut(st.Render(StyleActiveRow, "x"), "x")
	return start
}

// Wrapping changes no byte that is copied: over the rows of a line a drag takes the text between its ends.
func TestCopyOverWrappedRows(t *testing.T) {
	const text = "alpha beta,     gamma (delta) 漢字漢字。 epsilon"
	const want = "beta,     gamma (delta) 漢字漢字。 eps"
	log := newLog(t, LogViewSpec{Wrap: true}, i18n.English)
	log.Append(LogLine{Text: text})
	view := newText(t, TextViewSpec{Wrap: true}, i18n.English)
	view.SetText(text, nil)
	e := newEditor(t, EditorSpec{Wrap: true}, text)
	for name, draw := range map[string]func(Styles, int, int) (string, []Target){"log": log.View, "text": view.View, "editor": e.View} {
		for _, width := range []int{14, 20, 60} {
			rows, m := framed(t, draw, "dark", width, 12)
			x0, y0 := at(t, rows, "beta")
			x1, y1 := at(t, rows, "epsilon")
			var got string
			if name == "editor" {
				e.Mouse(m, tea.MouseClickMsg{X: x0, Y: y0, Button: tea.MouseLeft})
				e.Mouse(m, tea.MouseMotionMsg{X: x1 + 3, Y: y1, Button: tea.MouseLeft})
				e.Mouse(m, tea.MouseReleaseMsg{X: x1 + 3, Y: y1, Button: tea.MouseLeft})
				got = e.press(t, "alt+c").Text
			} else {
				var sel TextSelection
				got, _ = drag(&sel, m, x0, y0, x1+2, y1)
			}
			if got != want {
				t.Errorf("%s in %d cells: %q, want %q", name, width, got, want)
			}
		}
	}
}

// A match on a wrapped row is marked where it stands.
func TestMatchesStandOnWrappedRows(t *testing.T) {
	st := looks(t)["dark"]
	hit := st.Render(StyleActiveRow, "needle")
	text := strings.Repeat("some words ", 9) + "and a needle, behind them"
	log := newLog(t, LogViewSpec{Wrap: true}, i18n.English)
	log.Append(LogLine{Text: text})
	log.Update(typed('/'))
	typeText(log, "needle")
	log.Update(keyOf("enter"))
	view := newText(t, TextViewSpec{Wrap: true}, i18n.English)
	view.SetText(text, nil)
	view.Act("search")
	view.Paste("needle")
	view.Act("enter")
	for width := 14; width < 40; width++ {
		for name, draw := range map[string]func(Styles, int, int) (string, []Target){"log": log.View, "text": view.View} {
			draw(st, width, 5)
			log.goTo(log.first())
			view.goTo(0)
			if out, _ := draw(st, width, 5); !strings.Contains(out, hit) {
				t.Errorf("%s in %d cells: no match:\n%s", name, width, ansi.Strip(out))
			}
		}
	}
}
