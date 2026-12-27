package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func readSpec(n int) DialogSpec {
	spec := confirmSpec()
	spec.Default, spec.ReadFirst, spec.Details = "", "yes", nil
	for i := range n {
		spec.Details = append(spec.Details, DialogLine{Text: fmt.Sprintf("detail %d", i+1)})
	}
	return spec
}

func TestReadFirstHoldsTheAnswerUntilAllRowsWereSeen(t *testing.T) {
	st := looks(t)["noneascii"]
	d := newSampleDialog(t, readSpec(30), i18n.English)
	if answer, handled := pressKeys(d, "y"); answer != "" || !handled {
		t.Fatal("answered before the first drawing")
	}
	seen, presses := "", 0
	for ; presses < 40; presses++ {
		out, _, ok := d.Overlay(st, "", 80, 16, Rect{Width: 80, Height: 16})
		if !ok {
			t.Fatal("no room")
		}
		seen += ansi.Strip(out)
		if answer, _ := pressKeys(d, "y"); answer == "yes" {
			break
		}
		if answer, _ := d.Click(MouseResult{Action: "yes", Handled: true}); answer != "" {
			t.Fatal("the button is stronger than the key")
		}
	}
	for i := range 30 {
		if !strings.Contains(seen, fmt.Sprintf("detail %d", i+1)) {
			t.Errorf("answered without detail %d", i+1)
		}
	}
	if presses == 0 || presses == 40 || !strings.Contains(seen, "Not read yet: ") {
		t.Errorf("%d presses", presses)
	}
	// The other answers never wait.
	d = newSampleDialog(t, readSpec(30), i18n.English)
	if answer, _ := pressKeys(d, "n"); answer != "no" {
		t.Error("no waits")
	}
	// What fits at once is read, a change of the width forgets it.
	d = newSampleDialog(t, readSpec(3), i18n.English)
	d.View(st, 60, 20)
	if answer, _ := pressKeys(d, "y"); answer != "yes" {
		t.Error("a short text is not read")
	}
	d.View(st, 40, 5)
	if answer, _ := pressKeys(d, "y"); answer != "" {
		t.Error("another width counts as read")
	}
}

// In a small terminal the question scrolls with the details, so every row can still be read.
func TestReadFirstReachesEveryRowInASmallView(t *testing.T) {
	st := looks(t)["noneascii"]
	for height := 2; height < 9; height++ {
		d := newSampleDialog(t, readSpec(12), i18n.English)
		seen, done := "", false
		for i := 0; i < 60 && !done; i++ {
			out, _ := d.View(st, 30, height)
			seen += ansi.Strip(out)
			answer, _ := pressKeys(d, "y")
			done = answer == "yes"
		}
		if !done || !strings.Contains(seen, "detail 1 ") || !strings.Contains(seen, "detail 12") || !strings.Contains(seen, "Water every") {
			t.Errorf("height %d: done %v", height, done)
		}
	}
	d := newSampleDialog(t, readSpec(12), i18n.English)
	d.View(st, 30, 1)
	if answer, _ := pressKeys(d, "y"); answer != "" {
		t.Error("answered without a row on screen")
	}
}

func TestVerbatimKeepsEverySpace(t *testing.T) {
	spec := confirmSpec()
	text := "    if a  &&   b; then echo '" + strings.Repeat("x  ", 30) + "'"
	spec.Details = []DialogLine{{Prefix: "1  ", Text: text, Verbatim: true}}
	d := newSampleDialog(t, spec, i18n.English)
	got := ""
	for _, line := range d.parts(40, looks(t)["noneascii"]).details {
		got += ansi.Strip(line)[3:]
	}
	if got != text {
		t.Errorf("got  %q\nwant %q", got, text)
	}
}

func TestReadFirstRejects(t *testing.T) {
	keys := sampleKeymap(t, CharsetUnicode)
	text := newTranslator(t, i18n.English, dialogCatalogs(), keys)
	for name, edit := range map[string]func(*DialogSpec){
		"no answer": func(s *DialogSpec) { s.ReadFirst = "enter" },
		"an input": func(s *DialogSpec) {
			s.Input, s.ReadFirst = &DialogInput{}, "enter"
			s.Answers = []Answer{{Action: "enter", Label: "a.yes"}}
		},
	} {
		spec := readSpec(1)
		edit(&spec)
		if _, err := NewDialog(spec, keys, text); err == nil {
			t.Errorf("%s is taken", name)
		}
	}
}
