package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func spinners() map[string]Spinner {
	return map[string]Spinner{"braille": SpinnerBraille, "star": SpinnerStar, "arc": SpinnerArc, "box": SpinnerBox, "fill": SpinnerFill,
		"own": "◊❖"}
}

func withSpinner(t *testing.T, st Styles, sp Spinner) Styles {
	t.Helper()
	st, err := st.WithSpinner(sp)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// The chosen frames show wherever the kit draws its wait indicator, the busy mark of the header included, and braille
// without a choice.
func TestApplicationChoosesEverySpinner(t *testing.T) {
	header := func(st Styles, step int) string {
		f, _ := sampleFrame(t, st, i18n.English)
		spec := sampleSpec(100, 12)
		spec.Status = []StatusMark{{Kind: StatusBusy, Text: "works", Spin: true, Step: step}}
		out, _ := f.Render(spec)
		return plainRows(out)[0]
	}
	for look, st := range looks(t) {
		for name, sp := range spinners() {
			chosen := withSpinner(t, st, sp)
			frames := []rune(sp)
			if st.Charset() != CharsetUnicode {
				frames = []rune(`|/-\`)
			}
			for step := -len(frames); step < 2*len(frames); step++ {
				want := string(frames[(step+len(frames))%len(frames)])
				if got := chosen.Spinner(step); got != want {
					t.Errorf("%s %s step %d: %q, want %q", look, name, step, got, want)
				}
				if got := header(chosen, step); !strings.Contains(got, want+" works") {
					t.Errorf("%s %s step %d: header %q", look, name, step, got)
				}
			}
		}
		if st.Spinner(3) != withSpinner(t, st, SpinnerBraille).Spinner(3) || st.Spinner(3) != withSpinner(t, st, "").Spinner(3) {
			t.Errorf("%s: without a choice the frames are not braille", look)
		}
	}
}

// The gradient runs over the word of a busy mark in place of a glyph, at every step with the same cells and click
// target; where no light can run, and wherever a frame is asked for, braille and ASCII frames show.
func TestGradientRunsOverTheWordOfABusyMark(t *testing.T) {
	mark := StatusMark{Kind: StatusBusy, Text: "pump works", Short: []string{"works"}, Spin: true, Action: "info"}
	for look, st := range looks(t) {
		chosen := withSpinner(t, st, SpinnerGradient)
		if got := chosen.Spinner(2); got != st.Spinner(2) {
			t.Errorf("%s: Spinner gives %q, want %q", look, got, st.Spinner(2))
		}
		draw := func(st Styles, width, step int) (string, Target) {
			f, _ := sampleFrame(t, st, i18n.English)
			spec := sampleSpec(width, 12)
			mark.Step = step
			spec.Back, spec.Status = nil, []StatusMark{mark}
			out, targets := f.Render(spec)
			for _, tg := range targets {
				if tg.Action == "info" && tg.Rect.Y == 0 {
					return strings.Split(out, "\n")[0], tg
				}
			}
			t.Fatalf("%s: the mark is no click target", look)
			return "", Target{}
		}
		if st.Charset() != CharsetUnicode || st.Profile().Colorless() {
			for step := range 4 {
				got, at := draw(chosen, 60, step)
				want, wantAt := draw(st, 60, step)
				if got != want || at != wantAt || !strings.Contains(ansi.Strip(got), st.Spinner(step)+" pump works") {
					t.Errorf("%s step %d: %q, want the frames", look, step, got)
				}
			}
			continue
		}
		for width, word := range map[int]string{60: "pump works", 16: "works"} {
			seen := map[string]bool{}
			for step := range 18 {
				line, at := draw(chosen, width, step)
				plain := ansi.Strip(line)
				if ansi.StringWidth(line) != width || strings.TrimSpace(strings.TrimPrefix(plain, "example")) != word {
					t.Errorf("%s at %d, step %d: header %q", look, width, step, plain)
				}
				if ansi.Cut(plain, at.Rect.X, at.Rect.X+at.Rect.Width) != word {
					t.Errorf("%s at %d, step %d: the target %+v misses the word", look, width, step, at.Rect)
				}
				if !strings.Contains(line, chosen.RunningText(word, step)) {
					t.Errorf("%s at %d, step %d: the word is not the running text", look, width, step)
				}
				seen[line] = true
			}
			if len(seen) < 5 {
				t.Errorf("%s at %d: only %d drawings", look, width, len(seen))
			}
		}
		// The other ways to draw a mark keep their look.
		f, _ := sampleFrame(t, st, i18n.English)
		g, _ := sampleFrame(t, chosen, i18n.English)
		spec := sampleSpec(60, 12)
		spec.Status = []StatusMark{{Kind: StatusBusy, Text: "a"}, {Kind: StatusOK, Text: "b", Spin: true, NoGlyph: true}, {Text: "c", Spin: true}}
		plain, _ := f.Render(spec)
		if got, _ := g.Render(spec); got != plain {
			t.Errorf("%s: a mark without a running glyph changes", look)
		}
	}
}

func TestWithSpinnerRefusesFramesThatMove(t *testing.T) {
	st := withSpinner(t, looks(t)["dark"], SpinnerStar)
	for sp, want := range map[Spinner]string{
		"◊🏠": "cells wide", "a\x1b": "control", "a\xff": "UTF-8", "a\u0301": "cells", "a\ufe0f": "variation",
		"a" + Spinner(rune(iconNarrow)): "placeholder",
	} {
		got, err := st.WithSpinner(sp)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", sp, err, want)
		}
		if got != st {
			t.Errorf("%q: the refused frames change the styles", sp)
		}
	}
}

// The light moves over the text without moving a cell, starts over, and stands still without colour.
func TestRunningTextMovesOnlyItsColour(t *testing.T) {
	const text = "Beete gießen é 🏠\x1b[31m"
	for look, st := range looks(t) {
		seen := map[string]bool{}
		for step := -5; step < 60; step++ {
			out := st.RunningText(text, step)
			if got := ansi.Strip(out); got != Escape(text) {
				t.Fatalf("%s step %d: %q", look, step, got)
			}
			seen[out] = true
		}
		if still := len(seen) == 1; still != st.Profile().Colorless() {
			t.Errorf("%s: %d drawings", look, len(seen))
		}
		cycle := ansi.StringWidth(Escape(text)) + 8
		if st.RunningText(text, 3) != st.RunningText(text, 3+cycle) || st.RunningText(text, -1) != st.RunningText(text, cycle-1) {
			t.Errorf("%s: the light does not start over", look)
		}
		if st.RunningText("", 3) != "" {
			t.Errorf("%s: an empty text draws something", look)
		}
	}
}
