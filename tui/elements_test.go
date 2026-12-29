package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func shippedSet(t *testing.T) *ThemeSet {
	t.Helper()
	return exampleSet(t, DarkTheme(exampleDark), PastelTheme(examplePastel), LightTheme(exampleLight))
}

// checkElements requires every shade of p to be there and to read where it is drawn.
func checkElements(t *testing.T, name string, p Palette) {
	t.Helper()
	if err := contrastError(p); err != nil {
		t.Errorf("%s: %v", name, err)
	}
	for c := ElementPlain + 1; c < elementCount; c++ {
		e := p.Elements[c]
		for _, shade := range []Color{e.Full, e.Dim, e.Fill} {
			if _, known := rgbOfColor(shade); !known {
				t.Errorf("%s: %s has the shades %+v", name, elementNames[c], e)
			}
		}
		if e.Fill == p.Base || e.Fill == e.Full || e.Dim == e.Full {
			t.Errorf("%s: the shades of %s fall together: %+v on %s", name, elementNames[c], e, p.Base)
		}
	}
}

// In every theme that ships, text and the signal colours read as text on the ground, and an element colour as text
// on the ground, a panel and its fill and as an icon on the selected row.
func TestShippedThemesReadInEveryDepth(t *testing.T) {
	set := shippedSet(t)
	for _, name := range set.Names()[1:] {
		for _, profile := range []ColorProfile{ProfileTrueColor, ProfileANSI256} {
			p := resolve(t, set, name, profile, nil).Palette()
			if p == plainPalette() {
				continue // the terminal defines these colours
			}
			id := fmt.Sprintf("%s, profile %d", name, profile)
			base, _ := rgbOfColor(p.Base)
			for role, c := range map[string]Color{"text": p.Text, "accent": p.Accent, "ok": p.OK, "warn": p.Warn, "fail": p.Fail, "info": p.Info} {
				if v, known := rgbOfColor(c); !known || contrast(v, base) < textContrast {
					t.Errorf("%s: %s %s on the ground %s is %.2f:1", id, role, c, p.Base, contrast(v, base))
				}
			}
			checkElements(t, id, p)
			if profile != ProfileTrueColor {
				continue
			}
			seen := map[Color]ElementColor{}
			for c := ElementTurquoise; c < ElementSecondary; c++ {
				full := p.Elements[c].Full
				if other, twice := seen[full]; twice {
					t.Errorf("%s: %s and %s are both %s", id, elementNames[c], elementNames[other], full)
				}
				seen[full] = c
			}
		}
	}
}

func TestOwnThemesHoldTheirElementColors(t *testing.T) {
	set := shippedSet(t)
	for name, want := range map[string][]Color{
		exampleDark:   {"#25c5dc", "#549fff", "#ab84ff", "#ff74c0", "#ff9548", "#ffc742", "#3fd584", "#ff626d", "#ab84ff"},
		examplePastel: {"#8fd6d9", "#a6c5f4", "#c7b4f2", "#efb8d8", "#f2bf99", "#ecdaa2", "#abdba6", "#f1a5ad", "#c7b4f2"},
	} {
		p := resolve(t, set, name, ProfileTrueColor, nil).Palette()
		for i, c := range want {
			if got := p.Elements[ElementTurquoise+ElementColor(i)].Full; got != c {
				t.Errorf("%s: %s is %s, want %s", name, elementNames[i+1], got, c)
			}
		}
	}
}

// With 16 colours the terminal defines the slots. With the usual values of xterm and of a VGA console every element
// colour of the dark themes shows on black, and the selected row swaps the colours instead of putting a fill behind.
func TestDarkThemesReadWith16Colors(t *testing.T) {
	slots := map[string][16]Color{
		"xterm": {"#000000", "#cd0000", "#00cd00", "#cdcd00", "#0000ee", "#cd00cd", "#00cdcd", "#e5e5e5",
			"#7f7f7f", "#ff0000", "#00ff00", "#ffff00", "#5c5cff", "#ff00ff", "#00ffff", "#ffffff"},
		"vga": {"#000000", "#aa0000", "#00aa00", "#aa5500", "#0000aa", "#aa00aa", "#00aaaa", "#aaaaaa",
			"#555555", "#ff5555", "#55ff55", "#ffff55", "#5555ff", "#ff55ff", "#55ffff", "#ffffff"},
	}
	set := shippedSet(t)
	for _, name := range []string{exampleDark, examplePastel} {
		st := resolve(t, set, name, ProfileANSI16, nil)
		p := st.Palette()
		if !st.Style(StyleActiveRow).GetReverse() || !st.Paints() {
			t.Errorf("%s: the selection is not reverse video on a painted ground", name)
		}
		for terminal, values := range slots {
			for c := ElementPlain + 1; c < elementCount; c++ {
				i, ok := p.Elements[c].Full.index()
				if !ok || i > 15 {
					t.Fatalf("%s: %s = %q is no slot", name, elementNames[c], p.Elements[c].Full)
				}
				if got := contrast(hexRGB(t, values[i]), hexRGB(t, values[0])); got < iconContrast {
					t.Errorf("%s in %s: %s is %.2f:1", name, terminal, elementNames[c], got)
				}
			}
		}
	}
}

// A palette written before the element colours existed stays valid and takes them from its own colours by their hue,
// whatever their order; what it lacks is mixed from its neighbours.
func TestThemeWithoutElementColorsDerivesThem(t *testing.T) {
	old := Palette{
		Base: "#0b141d", Surface: "#1a2b3c", Panel: "#14212f", Border: "#2a3d52", BorderFocus: "#3b82f6",
		Text: "#d6e2ee", TextDim: "#7f93a8", Accent: "#4c9aff", OK: "#3fb56b", Fail: "#f0525a", Warn: "#e7b84c",
		Selection: "#14336b",
		Heat:      [5]Color{"#16222d", "#1f5a3a", "#2a8a50", "#35a95a", "#4fd47a"},
		Brand:     [8]Color{"#f08c3a", "#4c9aff", "#e7b84c", "#2fb5a8", "#b57cf5", "#5fd07f", "#e87aae", "#ef5b5b"},
	}
	amber := old
	amber.Accent, amber.OK, amber.Warn, amber.Fail = "#e0a030", "#d8b060", "#f0c050", "#e08040"
	amber.Brand = [8]Color{"#e0a030", "#e0a031", "#e0a032", "#e0a033", "#e0a034", "#e0a035", "#e0a036", "#808080"}
	set := exampleSet(t,
		Theme{Name: "own", Profiles: map[ColorProfile]Palette{ProfileTrueColor: old, ProfileANSI16: darkANSI16()}},
		Theme{Name: "amber", Profiles: map[ColorProfile]Palette{ProfileTrueColor: amber}})
	p := resolve(t, set, "own", ProfileTrueColor, nil).Palette()
	checkElements(t, "own", p)
	for c, want := range map[ElementColor]Color{ElementOrange: "#f08c3a", ElementBlue: "#4c9aff", ElementTurquoise: "#2fb5a8",
		ElementViolet: "#b57cf5", ElementPink: "#e87aae", ElementGreen: "#3fb56b", ElementYellow: "#e7b84c", ElementSecondary: "#b57cf5"} {
		if got := p.Elements[c].Full; got != want {
			t.Errorf("%s is %s, want the %s of the theme", elementNames[c], got, want)
		}
	}
	checkElements(t, "amber", resolve(t, set, "amber", ProfileTrueColor, nil).Palette())
	if e := resolve(t, set, "own", ProfileANSI16, nil).Palette().Elements[ElementBlue]; e != (ElementShades{Full: "12"}) {
		t.Errorf("16 colours: blue is %+v", e)
	}
	// The terminal theme names slots, whatever it knows of the terminal.
	for _, terminal := range []*TerminalColors{nil, {Foreground: "#d0d0d0", Background: "#101010"}} {
		p := resolve(t, set, ThemeTerminal, ProfileTrueColor, terminal).Palette()
		if e := p.Elements[ElementRed]; e != (ElementShades{Full: "1", Fill: p.Surface}) {
			t.Errorf("terminal %v: red is %+v", terminal, e)
		}
	}
}

func TestNewThemeSetRejectsBadElementColors(t *testing.T) {
	for _, tc := range []struct {
		name    string
		profile ColorProfile
		change  func(*ElementColors)
		want    string
	}{
		{"plain", ProfileTrueColor, func(e *ElementColors) { e[ElementPlain].Full = "#ffffff" }, "ElementPlain"},
		{"no full", ProfileTrueColor, func(e *ElementColors) { e[ElementBlue].Fill = "#101820" }, "blue has a shade without Full"},
		{"faint", ProfileTrueColor, func(e *ElementColors) { e[ElementBlue].Full = "#334455" }, "blue on base"},
		{"faint on the selection", ProfileTrueColor, func(e *ElementColors) { e[ElementPink].Full = "#e65876" }, "pink on selection"},
		{"faint on its fill", ProfileTrueColor, func(e *ElementColors) { e[ElementRed] = ElementShades{Full: "#ff626d", Fill: "#804040"} }, "red on its fill"},
		{"faint dim", ProfileTrueColor, func(e *ElementColors) { e[ElementRed] = ElementShades{Full: "#ff626d", Dim: "#402020"} }, "redDim on base"},
		{"hex in 256", ProfileANSI256, func(e *ElementColors) { e[ElementBlue].Full = "#549fff" }, "role blue"},
		{"index above 15", ProfileANSI16, func(e *ElementColors) { e[ElementBlue].Full = "75" }, "role blue"},
	} {
		theme := DarkTheme("a")
		p := theme.Profiles[tc.profile]
		tc.change(&p.Elements)
		theme.Profiles[tc.profile] = p
		if _, err := NewThemeSet([]Theme{theme}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
}

// Colour is all that differs between the terminals: the text and its cells stay, and without colour no sequence
// names one. A selected row keeps its fill behind and after an icon and a tag.
func TestElementsDrawTheSameTextInEveryProfile(t *testing.T) {
	set := shippedSet(t)
	for _, name := range set.Names() {
		for profile := ProfileNone; profile <= ProfileTrueColor; profile++ {
			st := resolve(t, set, name, profile, &TerminalColors{Foreground: "#d0d0d0", Background: "#101010"})
			for c := ElementPlain; c <= elementCount; c++ {
				icon, dim, tag := st.Element(c).Render("■"), st.ElementDim(c).Render("■"), st.Tag(c, "draft\x1b[2J")
				if ansi.Strip(icon) != "■" || ansi.Strip(dim) != "■" || !strings.HasPrefix(ansi.Strip(tag), " draft") || strings.Contains(tag, "\x1b[2J") {
					t.Errorf("%s, profile %d, colour %d: %q %q %q", name, profile, c, icon, dim, tag)
				}
				if profile.Colorless() && (icon != "■" || strings.Contains(tag, "\x1b[")) {
					t.Errorf("%s, profile %d, colour %d: %q %q carry a sequence", name, profile, c, icon, tag)
				}
				if c > ElementPlain && c < elementCount && !profile.Colorless() && icon == "■" {
					t.Errorf("%s, profile %d: %s has no colour", name, profile, elementNames[c])
				}
			}
			tag := st.Tag(ElementBlue, "draft")
			row := st.Row(st.Element(ElementRed).Render("■")+" name "+tag+" end", 30, true)
			if ansi.Strip(row) != Pad(st.SelectionMark()+" ■ name  draft  end", 30) {
				t.Errorf("%s, profile %d: row %q", name, profile, ansi.Strip(row))
			}
			if open := openingOf(st.Style(StyleActiveRow)); !profile.Colorless() && (!strings.Contains(row, open+" name ") || !strings.Contains(row, open+" end")) {
				t.Errorf("%s, profile %d: the row loses its fill: %q", name, profile, row)
			}
		}
	}
}

// Preferences hold the name of a theme, so a name that shipped once stays.
func TestStoredThemeNamesStayKnown(t *testing.T) {
	set := shippedSet(t)
	for _, name := range []string{ThemeTerminal, exampleDark, exampleLight, "catppuccin mocha", "catppuccin latte", "nord", "atom one dark",
		"atom one light", "rose pine", "rose pine dawn", "selenized dark", "selenized light", "tomorrow night"} {
		if _, known := set.Resolve(name, ProfileTrueColor, CharsetUnicode, nil); !known {
			t.Errorf("theme %q is gone", name)
		}
	}
}
