package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Without a key and a colour PanelWith draws what Panel draws, byte for byte.
func TestPanelWithoutKeyAndColorIsPanel(t *testing.T) {
	for name, st := range looks(t) {
		for _, focused := range []bool{false, true} {
			want := st.Panel("Title", "note", []string{"a", "b"}, 24, 4, focused)
			got := st.PanelWith(PanelSpec{Title: "Title", Note: "note", Lines: []string{"a", "b"}, Width: 24, Height: 4, Focused: focused})
			if strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Errorf("%s focused=%v differs from Panel", name, focused)
			}
		}
	}
}

// Every line is exactly as wide as asked at any size, with hostile text and a key that does not fit.
func TestPanelWithKeepsItsSize(t *testing.T) {
	hostile := "a\x1b[31mred\x07\u202e\nb"
	for name, st := range looks(t) {
		for _, focused := range []bool{false, true} {
			for width := -1; width < 30; width++ {
				for height := -1; height < 5; height++ {
					out := st.PanelWith(PanelSpec{Title: hostile, Note: hostile, Key: hostile, Color: st.CategoryColor("x"), Width: width, Height: height, Focused: focused})
					if len(out) != max(height, 0) {
						t.Fatalf("%s: %d lines for height %d", name, len(out), height)
					}
					for _, l := range out {
						if w := lipgloss.Width(l); w != max(width, 0) {
							t.Fatalf("%s %dx%d: width %d: %q", name, width, height, w, l)
						}
						if strings.ContainsAny(ansi.Strip(l), "\x1b\x07\u202e") {
							t.Fatalf("%s: unescaped control in %q", name, l)
						}
					}
				}
			}
		}
	}
}

func TestPanelWithKeyMark(t *testing.T) {
	top := func(look, key string, focused bool) string {
		st := looks(t)[look]
		return ansi.Strip(st.PanelWith(PanelSpec{Title: "Disks", Key: key, Color: st.CategoryColor("a"), Width: 20, Height: 2, Focused: focused})[0])
	}
	for _, c := range []struct{ look, key, want string }{
		{"noneascii", "2", "+- [2] Disks ------+"},
		{"asciidark", "2", "+- [2] Disks ------+"},
		{"dark", "2", "╭─ [2] Disks ──────╮"},
		{"dark", "", "╭─ Disks ──────────╮"},
	} {
		if got := top(c.look, c.key, false); got != c.want {
			t.Errorf("%s: %q, want %q", c.look, got, c.want)
		}
	}
	if got := top("noneascii", "2", true); got != "#= [2] Disks ======#" {
		t.Errorf("focus without colour keeps the double frame: %q", got)
	}
	if got := top("mono", "2", true); !strings.HasPrefix(got, "╔") {
		t.Errorf("mono focus: %q", got)
	}
}

func TestPanelWithMarkIsBoldWithoutColor(t *testing.T) {
	st := looks(t)["mono"]
	top := st.PanelWith(PanelSpec{Title: "T", Key: "k", Color: "#ff0000", Width: 20, Height: 2})[0]
	noColorSequence(t, "mono", top)
	if !strings.Contains(top, "\x1b[1m") {
		t.Errorf("the key mark is not bold: %q", top)
	}
}

// With a colour the frame stays in the border roles, with and without the focus; the colour stands on the title.
func TestPanelColorStaysOffTheFrame(t *testing.T) {
	for _, look := range []string{"dark", "plain16", "light256"} {
		st := looks(t)[look]
		c := st.CategoryColor("a")
		for _, focused := range []bool{false, true} {
			role := StyleBorder
			if focused {
				role = StyleBorderFocus
			}
			top := st.PanelWith(PanelSpec{Title: "T", Key: "k", Color: c, Width: 20, Height: 2, Focused: focused})[0]
			if !strings.HasPrefix(top, openingOf(st.Style(role))+"╭") {
				t.Errorf("%s focused=%v: frame not in its border role: %q", look, focused, top)
			}
			if !strings.Contains(top, openingOf(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(string(c))))) {
				t.Errorf("%s focused=%v: the panel colour is missing: %q", look, focused, top)
			}
		}
	}
}

// The goldens fix with and without the focus, under the colour profiles and the character sets.
func TestGoldenPanelWith(t *testing.T) {
	for _, look := range []string{"dark", "plain16", "mono", "noneascii", "asciidark"} {
		t.Run(look, func(t *testing.T) {
			st := looks(t)[look]
			var lines []string
			for i, name := range []string{"Disks", "Network", "Jobs"} {
				lines = append(lines, st.PanelWith(PanelSpec{
					Title: name, Note: "note", Key: string(rune('1' + i)), Color: st.Palette().Brand[i*3],
					Lines: []string{"value " + name}, Width: 30, Height: 3, Focused: i == 1,
				})...)
			}
			got := strings.Join(lines, "\n") + "\n"
			golden := filepath.Join("testdata", "panelwith."+look+".golden")
			if *update {
				if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("differs from %s:\ngot:\n%s\nwant:\n%s", golden, got, want)
			}
		})
	}
}
