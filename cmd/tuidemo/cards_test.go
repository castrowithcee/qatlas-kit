package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tuitest"
)

func TestCardsTabClicksAfterScrolling(t *testing.T) {
	p := startScreen(onTab("lists", "cards", "", "rows"))(t, tuitest.Env{Width: 80, Height: 24, Language: i18n.English,
		Environ: []string{"TERM=xterm-256color", "LANG=en_US.UTF-8"}})
	m := p.Model().(*model)
	block := m.live().(*cardsBlock)
	p.Press("pgdown")
	if block.area.Offset() == 0 || !strings.Contains(m.view, "▐") {
		t.Fatalf("not scrolled, at %d:\n%s", block.area.Offset(), m.view)
	}
	var x, y, bed int
	for row, line := range strings.Split(ansi.Strip(p.View()), "\n") {
		if at := strings.Index(line, "[ Water"); at >= 0 {
			x, y = len([]rune(line[:at]))+2, row
			break
		}
	}
	bed = (block.area.Offset() + 1) / cardsHeight
	p.Send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if !block.watered[bed] {
		t.Errorf("the click at %d,%d did not water bed %d: %v\n%s", x, y, bed+1, block.watered, ansi.Strip(p.View()))
	}
	p.Press("end", "j")
	if block.marked != bed+1 {
		t.Errorf("j marks bed %d", block.marked+1)
	}
	p.Press("enter")
	if !block.watered[block.marked] || !strings.Contains(ansi.Strip(p.View()), "State: watered") {
		t.Errorf("enter did not water the marked bed:\n%s", ansi.Strip(p.View()))
	}
}
