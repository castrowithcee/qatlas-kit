package tui

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// Spinner is the frames of a wait indicator, one character each in their order; a character listed twice in a row
// stands for two steps. The empty value is SpinnerBraille. An ASCII terminal shows "|/-\" for every one.
// SpinnerGradient is the one value that is no frames.
type Spinner string

const (
	SpinnerBraille Spinner = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"
	SpinnerStar    Spinner = "⋅⋅✢✢✶✶✻✻✺✺✻✻✶✶✢✢"
	SpinnerArc     Spinner = "◜◠◝◞◡◟"
	SpinnerBox     Spinner = "◰◰◳◳◲◲◱◱"
	SpinnerFill    Spinner = "⡀⣀⣄⣤⣦⣶⣷⣿⣷⣶⣦⣤⣄⣀"
)

// SpinnerGradient draws the word of a StatusMark with Spin as RunningText does, without frames and without the fill of
// a busy mark. Without colour and in an ASCII terminal, and wherever Styles.Spinner asks for a frame, it is
// SpinnerBraille.
const SpinnerGradient Spinner = "\x00gradient" // a control character is never a frame

const spinnerASCII Spinner = `|/-\`

// WithSpinner returns the styles with sp as their wait indicator, for Styles.Spinner and every StatusMark with Spin.
// It refuses a frame that fails CheckIcon and frames of different widths.
func (s Styles) WithSpinner(sp Spinner) (Styles, error) {
	if sp == SpinnerGradient {
		s.spinner = sp
		return s, nil
	}
	if !utf8.ValidString(string(sp)) {
		return s, errors.New("spinner: the frames are no UTF-8")
	}
	width := 0
	for _, r := range sp {
		frame := string(r)
		if err := CheckIcon(frame); err != nil {
			return s, fmt.Errorf("spinner: %w", err)
		}
		w := ansi.StringWidth(frame)
		if width != 0 && w != width {
			return s, fmt.Errorf("spinner: frame %q is %d cells wide and the others %d", frame, w, width)
		}
		width = w
	}
	s.spinner = sp
	return s, nil
}

// Spinner is the frame of the wait indicator for step, in the character set of the styles. The application
// counts the steps on its own tick; the kit starts no timer. A step past the last frame starts over, and a
// negative one counts back from the end.
func (s Styles) Spinner(step int) string {
	sp := s.spinner
	switch {
	case s.charset != CharsetUnicode:
		sp = spinnerASCII
	case sp == "" || sp == SpinnerGradient:
		sp = SpinnerBraille
	}
	frames := []rune(sp)
	n := len(frames)
	return string(frames[(step%n+n)%n])
}

// runsWord reports whether a StatusMark with Spin runs over its word instead of showing a frame.
func (s Styles) runsWord() bool {
	return s.spinner == SpinnerGradient && s.charset == CharsetUnicode && !s.profile.Colorless()
}

// RunningText draws text with a light that runs over it for step, in steps of the accent colour or, where the
// terminal has no steps, in the accent colour over dimmed text. Like Spinner it is for work that runs and starts no
// timer. Without colour the text stands still, so other words or a Spinner say that something runs.
func (s Styles) RunningText(text string, step int) string {
	text = Escape(text)
	if s.profile.Colorless() || text == "" {
		return text
	}
	const reach = 4 // cells on each side of the light
	light := NewGradient(GradientStop{Role: RoleAccent})
	steps := light.Color(s, 0) != light.Color(s, 1)
	cycle := ansi.StringWidth(text) + 2*reach
	at := (step%cycle+cycle)%cycle - reach
	var out strings.Builder
	x := 0
	for text != "" {
		cluster, w := ansi.FirstGraphemeCluster(text, ansi.GraphemeWidth)
		share := 1 - float64(max(x-at, at-x))/reach
		style := light.Style(s, share)
		if !steps && share < 0.5 {
			style = s.Style(StyleHint)
		}
		out.WriteString(style.Render(cluster))
		text, x = text[len(cluster):], x+w
	}
	return out.String()
}
