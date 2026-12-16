package main

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

const (
	textAnimationsBody tui.TextID = "demo.animations.body"
	textAnimationTask  tui.TextID = "demo.animation.task"
	textAnimationWord  tui.TextID = "demo.animation.word"
	textAnimBraille    tui.TextID = "demo.animation.braille"
	textAnimStar       tui.TextID = "demo.animation.star"
	textAnimArc        tui.TextID = "demo.animation.arc"
	textAnimBox        tui.TextID = "demo.animation.box"
	textAnimFill       tui.TextID = "demo.animation.fill"
	textAnimGradient   tui.TextID = "demo.animation.gradient"
)

// animationEvery is the tick of the animations. The kit starts no timer, so the program owns it and runs it
// only while the animations are open.
const animationEvery = 100 * time.Millisecond

// animationWidth is the width of the card of an animation.
const animationWidth = 24

// animations are the wait indicators of the kit to compare; the first is its default.
var animations = []struct {
	name    tui.TextID
	spinner tui.Spinner
}{
	{textAnimBraille, tui.SpinnerBraille}, {textAnimStar, tui.SpinnerStar}, {textAnimArc, tui.SpinnerArc},
	{textAnimBox, tui.SpinnerBox}, {textAnimFill, tui.SpinnerFill},
}

// animationCards are the animations, each with its name above and in front of a sample text, and the word a light
// runs over.
func (m *model) animationCards() [][]string {
	var cards [][]string
	card := func(name tui.TextID, line string) {
		cards = append(cards, []string{m.styles.Render(tui.StyleTitle, m.text.Lookup(name)), line, ""})
	}
	for _, a := range animations {
		st, _ := m.styles.WithSpinner(a.spinner) // the frames are the kit's own
		card(a.name, st.Render(tui.StyleActive, st.Spinner(m.animStep))+" "+m.text.Lookup(textAnimationTask))
	}
	card(textAnimGradient, m.styles.RunningText(m.text.Lookup(textAnimationWord), m.animStep))
	return cards
}

// animationTick is the tick of run gen of the animations.
type animationTick struct{ gen int }

// animationCmd starts or ends the ticks to match what is open, so a key, a click and a command share one path.
// A tick of an earlier run is dropped.
func (m *model) animationCmd() tea.Cmd {
	open := m.area == "overview" && m.tab() == "icons" && m.section() == sectionAnimations
	if open == m.animating {
		return nil
	}
	m.animating = open
	m.animGen++
	if !open {
		return nil
	}
	return m.animationTickCmd()
}

func (m *model) animationTickCmd() tea.Cmd {
	gen := m.animGen
	return tea.Tick(m.every(animationEvery), func(time.Time) tea.Msg { return animationTick{gen} })
}

func (m *model) tickAnimation(t animationTick) tea.Cmd {
	if !m.animating || t.gen != m.animGen {
		return nil
	}
	m.animStep++
	return m.animationTickCmd()
}

func animationsCatalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			textAnimationsBody: "Signs of running work to compare. They move only while this section is open.",
			textAnimationTask:  "Watering bed 3",
			textAnimationWord:  "Watering the beds",
			textAnimBraille:    "Braille",
			textAnimStar:       "Star",
			textAnimArc:        "Arc",
			textAnimBox:        "Box",
			textAnimFill:       "Fill",
			textAnimGradient:   "Gradient",
		},
		i18n.German: {
			textAnimationsBody: "Anzeigen für laufende Vorgänge zum Vergleichen. Sie laufen nur, solange dieser Abschnitt offen ist.",
			textAnimationTask:  "Beet 3 wird gegossen",
			textAnimationWord:  "Beete werden gegossen",
			textAnimBraille:    "Braille",
			textAnimStar:       "Stern",
			textAnimArc:        "Bogen",
			textAnimBox:        "Kasten",
			textAnimFill:       "Füllung",
			textAnimGradient:   "Farbverlauf",
		},
	}
}
