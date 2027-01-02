package tui

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

const frontSample = "---\ntitle: Garden\ndescription: >\n  What grows\n  where.\ntags:\n- a\n# note\nempty:\n---\n\n## Beds\n\n---\n"

const frontDrawn = `────────────────────────
title        Garden
description  What grows
             where.
tags         - a
# note
empty
────────────────────────

Beds
────────────────────────

────────────────────────
`

func TestMarkdownFrontLayout(t *testing.T) {
	if got := drawnMarkdown(markdownDocOf(frontSample), markdownForm{width: 24}); got != frontDrawn {
		t.Errorf("got:\n%s", got)
	}
	want := "──────────\ntitle\n  a long\n  value\n──────────\n"
	if got := drawnMarkdown(markdownDocOf("---\ntitle: a long value\n---\n"), markdownForm{width: 10}); got != want {
		t.Errorf("narrow:\n%s", got)
	}
	want = "────────────────────\nkey  aaaa bbbb cccc\n     dddd eeee\n────────────────────\n"
	if got := drawnMarkdown(markdownDocOf("---\nkey: aaaa bbbb cccc dddd eeee\n---\n"), markdownForm{width: 20}); got != want {
		t.Errorf("wrapped:\n%s", got)
	}
	// Every width draws, with each character in the place of its byte.
	for _, src := range []string{frontSample, "---\nbroken: : [\n\t漢字\x1b[31m: x\n---\n", "---\r\n漢字漢字: 漢字 e\u0301\x07\r\n---\r\n",
		"---\nk: " + strings.Repeat("word ", 3000) + "\n---\n"} {
		checkMarkdown(t, src, map[string]Styles{"plain": looks(t)["noneascii"], "dark": looks(t)["dark"]})
	}
}

// Frontmatter that cannot be read stands line by line, and no control character reaches the terminal.
func TestMarkdownViewFrontmatterMasksAndKeepsLines(t *testing.T) {
	v := newMarkdown(t, MarkdownViewSpec{}, i18n.English, "---\na: [\x1b[2J\nb: 2\n---\n")
	rows := markdownScreen(t, v, "noneascii", 30, 8)
	got := strings.Join(rows, "\n")
	if !strings.Contains(got, `a: [\x1b[2J`) || !strings.Contains(got, "b: 2") || strings.Contains(got, "\x1b[2J") {
		t.Errorf("got:\n%q", got)
	}
}

func TestMarkdownViewFrontmatterSelectionAndSearch(t *testing.T) {
	v := newMarkdown(t, MarkdownViewSpec{}, i18n.English, frontSample)
	rows, m := framed(t, v.View, "dark", 40, 30)
	var s TextSelection
	x0, y0 := at(t, rows, "title")
	x1, y1 := at(t, rows, "where.")
	if got, _ := drag(&s, m, x0, y0, x1+5, y1); got != "title\tGarden\ndescription\tWhat grows\nwhere." {
		t.Errorf("copied %q", got)
	}
	d := v.doc
	if hits := d.buildFind().matches("where", nil); len(hits) != 1 || d.src[d.srcOf(hits[0]):][:5] != "where" {
		t.Errorf("search hits %v", hits)
	}
}

func TestEditorFormattedFrontmatter(t *testing.T) {
	e := formatted(t, EditorSpec{}, frontSample+"\nend", 40, 30)
	e.press(t, "ctrl+home")
	if got := e.shows(t, 40, 20); !strings.Contains(got, "description: >") {
		t.Errorf("with the cursor in it:\n%s", got)
	}
	e.press(t, "ctrl+end")
	away := e.shows(t, 40, 20)
	for _, want := range []string{"title        Garden", "description  What grows", "             where."} {
		if !strings.Contains(away, want) {
			t.Errorf("%q is missing in\n%s", want, away)
		}
	}
	// Editing below changes nothing above.
	top, _, _ := strings.Cut(away, "Beds")
	e.press(t, "enter - - - enter x : 1")
	e.split()
	if got := e.shows(t, 40, 30); !strings.HasPrefix(got, top) {
		t.Errorf("after typing below:\n%s", got)
	}
	e.checkBlocks(t)
	// A search finds a value and jumps to it in the source.
	e.press(t, "ctrl+home alt+s w h e r e enter")
	if e.m.selected() != "where" || !strings.Contains(e.shows(t, 40, 30), "description: >") {
		t.Errorf("a jump to %q shows\n%s", e.m.selected(), e.shows(t, 40, 30))
	}
}

// Typing in a value shows in the drawing once the cursor left, and leaves every other byte.
func TestEditorFormattedEditsInFrontmatter(t *testing.T) {
	e := formatted(t, EditorSpec{}, frontSample, 40, 30)
	at := strings.Index(frontSample, "Garden") + len("Garden")
	e.m.move(at, false)
	e.press(t, "x")
	e.press(t, "ctrl+end")
	e.split()
	if got := e.shows(t, 40, 30); !strings.Contains(got, "title        Gardenx\n") {
		t.Errorf("after typing:\n%s", got)
	}
	if got := e.m.text.String(); got != frontSample[:at]+"x"+frontSample[at:] {
		t.Errorf("the text is %q", got)
	}
	e.checkBlocks(t)
}

// Edits in and around frontmatter split to the blocks of the whole text.
func TestEditorFormattedSplitsFrontmatterLikeTheWholeText(t *testing.T) {
	rng := rand.New(rand.NewPCG(4, 66))
	fragments := []string{"---", "---", "a: 1", "b: >", "  more", "- x", "# c", "[", "", "", "text", "## h"}
	for range 100 {
		lines := []string{"---"}
		for range 300 {
			lines = append(lines, fragments[rng.IntN(len(fragments))])
		}
		e := formattedAt(t, EditorSpec{MaxFormatBytes: MarkdownMaxBytes}, "|"+strings.Join(lines, "\n"), 60, 20)
		for range 20 {
			// Mostly near the start, where the fences are.
			at := rng.IntN(min(e.m.text.size, 60+rng.IntN(2)*e.m.text.size) + 1)
			e.m.choose(at, min(at+rng.IntN(1+rng.IntN(12)), e.m.text.size))
			text := fragments[rng.IntN(len(fragments))]
			if rng.IntN(2) == 0 {
				text = "\n" + text + "\n"
			}
			e.edit(func() error { return e.m.insert(text) })
			e.split()
			e.checkBlocks(t)
		}
	}
}

// A split of a part knows whether it starts the text, and an edit far from the first line finds the frontmatter it
// makes or ends.
func TestEditorFormattedSplitsFrontmatterAPart(t *testing.T) {
	tail := strings.Repeat("\nword\n", 2000)
	e := formatted(t, EditorSpec{}, "---\n\na: 1\n\nb: 2\n\nmore\n"+tail, 40, 10)
	at := strings.Index(e.m.text.String(), "more")
	kinds := func() (n int) {
		e.split()
		e.checkBlocks(t)
		b := e.format.blocks[0]
		return b.end
	}
	e.m.move(at, false)
	e.press(t, "- - - enter")
	if end := kinds(); end != at+4 {
		t.Errorf("closing the fence: the first block ends at %d, want %d", end, at+4)
	}
	e.press(t, "backspace backspace")
	if end := kinds(); end != 4 {
		t.Errorf("opening it again: the first block ends at %d", end)
	}
	// A "---" further down starts no frontmatter.
	e = formatted(t, EditorSpec{}, "x\n"+tail, 40, 10)
	e.m.move(e.m.text.size, false)
	e.press(t, "enter enter - - - enter k : 1 enter - - -")
	e.split()
	e.checkBlocks(t)
	for _, b := range e.format.blocks {
		if b.doc != nil && b.doc.pieces[b.first].kind == markdownFront {
			t.Errorf("frontmatter at byte %d", b.start)
		}
	}
}
