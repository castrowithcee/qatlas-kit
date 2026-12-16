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
