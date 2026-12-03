package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Without a key and a colour PanelWith draws what Panel draws, byte for byte, in every look.
func TestPanelWithoutKeyAndColorIsPanel(t *testing.T) {
	for name, st := range looks(t) {
		for _, focused := range []bool{false, true} {
			for _, look := range []PanelLook{PanelQuiet, PanelTinted} {
				want := st.Panel("Title", "note", []string{"a", "b"}, 24, 4, focused)
				got := st.PanelWith(PanelSpec{Title: "Title", Note: "note", Lines: []string{"a", "b"}, Width: 24, Height: 4, Focused: focused, Look: look})
				if strings.Join(got, "\n") != strings.Join(want, "\n") {
					t.Errorf("%s focused=%v look=%d differs from Panel", name, focused, look)
				}
			}
		}
	}
}

// Every line is exactly as wide as asked at any size, with hostile text and a key that does not fit.
func TestPanelWithKeepsItsSize(t *testing.T) {
	hostile := "a\x1b[31mred\x07\u202e\nb"
	for name, st := range looks(t) {
		for _, look := range []PanelLook{PanelQuiet, PanelTinted} {
			for _, focused := range []bool{false, true} {
				for width := -1; width < 30; width++ {
					for height := -1; height < 5; height++ {
						out := st.PanelWith(PanelSpec{Title: hostile, Note: hostile, Key: hostile, Color: st.CategoryColor("x"),
							Look: look, Width: width, Height: height, Focused: focused})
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
}

func TestPanelWithKeyMark(t *testing.T) {
	top := func(look, key string, focused bool, look2 PanelLook) string {
		st := looks(t)[look]
		return ansi.Strip(st.PanelWith(PanelSpec{Title: "Disks", Key: key, Color: st.CategoryColor("a"), Look: look2, Width: 20, Height: 2, Focused: focused})[0])
	}
	for _, c := range []struct{ look, key, want string }{
		{"noneascii", "2", "+- [2] Disks ------+"},
		{"asciidark", "2", "+- [2] Disks ------+"},
		{"dark", "2", "╭─ [2] Disks ──────╮"},
		{"dark", "", "╭─ Disks ──────────╮"},
	} {
		if got := top(c.look, c.key, false, PanelQuiet); got != c.want {
			t.Errorf("%s: %q, want %q", c.look, got, c.want)
		}
	}
	if got := top("noneascii", "2", true, PanelTinted); got != "#= [2] Disks ======#" {
		t.Errorf("focus without colour keeps the double frame, no lead: %q", got)
	}
	if got := top("mono", "2", true, PanelTinted); !strings.HasPrefix(got, "╔") {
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

func TestPanelTintedFocus(t *testing.T) {
	for _, look := range []string{"dark", "plain16", "light256"} {
		st := looks(t)[look]
		c := st.CategoryColor("a")
		spec := PanelSpec{Title: "T", Key: "k", Color: c, Look: PanelTinted, Width: 20, Height: 2}
		plain, focus := st.PanelWith(spec)[0], ""
		spec.Focused = true
		focus = st.PanelWith(spec)[0]
		if strings.Contains(ansi.Strip(plain), ">") || !strings.Contains(ansi.Strip(focus), "╭─ > [k] T ") {
			t.Errorf("%s: lead: %q / %q", look, ansi.Strip(plain), ansi.Strip(focus))
		}
		full := openingOf(lipgloss.NewStyle().Foreground(lipgloss.Color(string(c))))
		if !strings.HasPrefix(focus, full+"╭") {
			t.Errorf("%s: the focused frame is not in the full colour: %q", look, focus)
		}
		if strings.HasPrefix(plain, full+"╭") {
			t.Errorf("%s: the unfocused frame is not dampened: %q", look, plain)
		}
	}
	// The quiet look keeps the frame in the border roles, whatever the colour.
	st := looks(t)["dark"]
	q := st.PanelWith(PanelSpec{Title: "T", Color: st.CategoryColor("a"), Width: 20, Height: 2, Focused: true})[0]
	if !strings.HasPrefix(q, openingOf(st.Style(StyleBorderFocus))+"╭") {
		t.Errorf("quiet focus frame: %q", q)
	}
}

// The goldens fix both looks, with and without the focus, under the colour profiles and the character sets.
func TestGoldenPanelWith(t *testing.T) {
	for _, look := range []string{"dark", "plain16", "mono", "noneascii", "asciidark"} {
		t.Run(look, func(t *testing.T) {
			st := looks(t)[look]
			var lines []string
			for _, pl := range []PanelLook{PanelQuiet, PanelTinted} {
				for i, name := range []string{"Disks", "Network", "Jobs"} {
					lines = append(lines, st.PanelWith(PanelSpec{
						Title: name, Note: "note", Key: string(rune('1' + i)), Color: st.Palette().Brand[i*3], Look: pl,
						Lines: []string{"value " + name}, Width: 30, Height: 3, Focused: i == 1,
					})...)
				}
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

// The zero Look is the quiet frame, exactly as PanelQuiet draws it, and the tinted frame differs.
func TestPanelZeroLookIsQuiet(t *testing.T) {
	st := looks(t)["dark"]
	spec := PanelSpec{Title: "Title", Key: "a", Color: st.CategoryColor("x"), Lines: []string{"a"}, Width: 24, Height: 4, Focused: true}
	zero := strings.Join(st.PanelWith(spec), "\n")
	spec.Look = PanelQuiet
	if quiet := strings.Join(st.PanelWith(spec), "\n"); quiet != zero {
		t.Errorf("zero look %q differs from PanelQuiet %q", zero, quiet)
	}
	spec.Look = PanelTinted
	if strings.Join(st.PanelWith(spec), "\n") == zero {
		t.Error("PanelTinted looks like the zero look")
	}
}
