package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// Every state of a button reads apart in every profile, and the forms are equally wide.
func TestButtonStatesReadApartInEveryProfile(t *testing.T) {
	for look, st := range looks(t) {
		normal := st.button(ButtonNormal, "y", "Water", false)
		focus := st.button(ButtonNormal, "y", "Water", true)
		enter := st.button(ButtonPrimary, "y", "Water", false)
		danger := st.button(ButtonDanger, "y", "Water", false)
		if focus == normal || danger == normal || danger == focus || danger == enter {
			t.Errorf("%s: states look alike: %q %q %q %q", look, normal, focus, enter, danger)
		}
		// ProfileNone has no attribute: the default shows by the enter key the dialog names.
		if st.profile != ProfileNone && enter == normal {
			t.Errorf("%s: the answer to enter looks like any other: %q", look, enter)
		}
		for _, b := range []string{focus, enter, danger} {
			if ansi.StringWidth(b) != ansi.StringWidth(normal) {
				t.Errorf("%s: widths differ: %q %q", look, normal, b)
			}
		}
		if st.profile != ProfileNone && strings.ContainsAny(ansi.Strip(normal+focus+enter+danger), "[]<") {
			t.Errorf("%s: a button draws brackets", look)
		}
	}
}

// Text on the accent and the fail fill reads in every theme, with 256 colours and with all of them.
func TestButtonFillsReadInEveryTheme(t *testing.T) {
	set, err := NewThemeSet(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range set.Names() {
		for _, profile := range []ColorProfile{ProfileANSI256, ProfileTrueColor} {
			st, _ := set.Resolve(name, profile, CharsetUnicode, &TerminalColors{Foreground: "#d0d0d0", Background: "#101010"})
			for _, fill := range []Color{st.palette.Accent, st.palette.Fail} {
				f, okF := rgbOfColor(fill)
				on, okOn := rgbOfColor(st.onFill(fill))
				if okF && okOn && contrast(on, f) < textContrast {
					t.Errorf("%s %d: %q on %q does not read", name, profile, st.onFill(fill), fill)
				}
			}
		}
	}
}
