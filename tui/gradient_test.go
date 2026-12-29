package tui

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

// gradientStyles are styles over an invented palette whose roles all have known RGB values.
func gradientStyles(profile ColorProfile) Styles {
	return Styles{profile: profile, palette: Palette{
		Panel: "#000000", Accent: "#0000ff", Warn: "#ff0000", Fail: "#ffffff",
		Brand: [8]Color{"#102030"},
	}}
}

func TestGradientHoldsTheColorOutsideItsPoints(t *testing.T) {
	st := gradientStyles(ProfileTrueColor)
	g := NewGradient(GradientStop{0.25, RoleAccent}, GradientStop{0.75, RoleWarn})
	for at, want := range map[float64]Color{-1: "#0000ff", 0: "#0000ff", 0.25: "#0000ff", 0.75: "#ff0000", 1: "#ff0000", 9: "#ff0000", math.NaN(): "#0000ff", math.Inf(1): "#ff0000"} {
		if got := g.Color(st, at); got != want {
			t.Errorf("Color(%v) = %q, want %q", at, got, want)
		}
	}
	mid := hexRGB(t, g.Color(st, 0.5))
	if mid.r < 100 || mid.r > 200 || mid.g != 0 || mid.b < 100 || mid.b > 200 {
		t.Errorf("middle of blue and red = %+v, want a step between them", mid)
	}
}

func TestGradientWithThreePointsAndUnsortedInput(t *testing.T) {
	st := gradientStyles(ProfileTrueColor)
	g := NewGradient(GradientStop{1, RoleFail}, GradientStop{0, RoleAccent}, GradientStop{0.5, RoleWarn},
		GradientStop{0.9, RoleOK}, GradientStop{0.2, nil})
	for at, want := range map[float64]Color{0: "#0000ff", 0.5: "#ff0000", 1: "#ffffff"} {
		if got := g.Color(st, at); got != want {
			t.Errorf("Color(%v) = %q, want %q", at, got, want)
		}
	}
	if a, b := g.Color(st, 0.25), g.Color(st, 0.75); a == b || !a.isHex() || !b.isHex() {
		t.Errorf("steps %q and %q are no two distinct steps", a, b)
	}
}

func TestGradientOfOnePointRunsFromMutedToFull(t *testing.T) {
	st := gradientStyles(ProfileTrueColor)
	st.palette.Accent = "#3070ff"
	g := NewGradient(GradientStop{0.3, RoleAccent})
	if got := g.Color(st, 1); got != "#3070ff" {
		t.Errorf("full end = %q", got)
	}
	lo, hi := hexRGB(t, g.Color(st, 0)), hexRGB(t, g.Color(st, 1))
	if lo.r >= hi.r || lo.g >= hi.g || lo.b >= hi.b || lo.r == 0 {
		t.Errorf("muted end %+v is no dimmer step of %+v", lo, hi)
	}
	if g.Color(st, 0.5) == g.Color(st, 0) || g.Color(st, 0.5) == g.Color(st, 1) {
		t.Error("a single point shows no steps")
	}
}

func TestGradientWithoutPointsOrColorHasNoColor(t *testing.T) {
	for _, p := range []ColorProfile{ProfileNone, ProfileMono} {
		st := gradientStyles(p)
		if got := LoadGradient().Color(st, 0.5); got != "" {
			t.Errorf("profile %d: %q, want no colour", p, got)
		}
		if got := LoadGradient().Style(st, 0.5).Render("x"); got != "x" {
			t.Errorf("profile %d: style renders %q", p, got)
		}
		if st.DimFill() != "" {
			t.Errorf("profile %d: dim fill %q", p, st.DimFill())
		}
	}
	if got := (Gradient{}).Color(gradientStyles(ProfileTrueColor), 0.5); got != "" {
		t.Errorf("zero gradient = %q", got)
	}
	if got := LoadGradient().Style(gradientStyles(ProfileTrueColor), 0).Render("x"); !strings.Contains(got, "38;2;0;0;255") {
		t.Errorf("style = %q, want the foreground of the point", got)
	}
}

func TestGradientIn256ColorsTakesTheNearestIndex(t *testing.T) {
	st := gradientStyles(ProfileANSI256)
	st.palette = Palette{Panel: "16", Accent: "21", Warn: "196", Fail: "231"}
	g := LoadGradient()
	for _, at := range []float64{0, 0.3, 0.6, 0.8, 1} {
		c := g.Color(st, at)
		if i, ok := c.index(); !ok || i < 16 {
			t.Errorf("Color(%v) = %q, want an index of the cube or ramp", at, c)
		}
	}
	if g.Color(st, 0) != "21" || g.Color(st, 0.6) != "196" || g.Color(st, 1) != "231" {
		t.Errorf("points = %q %q %q", g.Color(st, 0), g.Color(st, 0.6), g.Color(st, 1))
	}
	if g.Color(st, 0.3) == "21" || g.Color(st, 0.3) == "196" {
		t.Errorf("no step between the first two points: %q", g.Color(st, 0.3))
	}
}

// 16 colours and roles that are ANSI slots take the nearest point without a step.
func TestGradientWithoutRGBTakesTheNearestPoint(t *testing.T) {
	g := LoadGradient()
	for _, profile := range []ColorProfile{ProfileANSI16, ProfileTrueColor, ProfileANSI256} {
		st := Styles{profile: profile, palette: Palette{Panel: "#000000", Accent: "4", Warn: "3", Fail: "1"}}
		for at, want := range map[float64]Color{0: "4", 0.29: "4", 0.31: "3", 0.6: "3", 0.79: "3", 0.81: "1", 1: "1"} {
			if got := g.Color(st, at); got != want {
				t.Errorf("profile %d: Color(%v) = %q, want slot %q", profile, at, got, want)
			}
		}
		if got := LevelGradient(BarWarn).Color(st, 0.1); got != "3" {
			t.Errorf("profile %d: single slot point gives %q", profile, got)
		}
	}
	// 16 colours never step, even where the palette holds hex values.
	st := gradientStyles(ProfileANSI16)
	if got := LoadGradient().Color(st, 0.2); got != "#0000ff" {
		t.Errorf("16 colours: %q, want the nearest point", got)
	}
	// One known and one unknown point also take the nearest.
	mixed := Styles{profile: ProfileTrueColor, palette: Palette{Accent: "#0000ff", Warn: "3", Fail: "1"}}
	if got := LoadGradient().Color(mixed, 0.2); got != "#0000ff" {
		t.Errorf("mixed: %q", got)
	}
}

func TestReadyGradientsAreOfTheirRoles(t *testing.T) {
	st := gradientStyles(ProfileTrueColor)
	st.palette.OK, st.palette.Brand[3] = "#00ff00", "#123456"
	if LevelGradient(BarNormal).Color(st, 1) != "#00ff00" || LevelGradient(BarWarn).Color(st, 1) != "#ff0000" ||
		LevelGradient(BarCritical).Color(st, 1) != "#ffffff" {
		t.Error("a level gradient does not end in the colour of its level")
	}
	if got := CategoryGradient("x").Color(st, 1); got != st.CategoryColor("x") && st.CategoryColor("x") != "" {
		t.Errorf("category gradient ends in %q, want %q", got, st.CategoryColor("x"))
	}
	if RoleBrand(-1)(st.palette) != st.palette.Brand[7] || RoleBrand(9)(st.palette) != st.palette.Brand[1] {
		t.Error("RoleBrand does not wrap")
	}
	if got := (Styles{profile: ProfileANSI16, palette: plainPalette()}).DimFill(); got != "8" {
		t.Errorf("dim fill = %q, want slot 8", got)
	}
}

// Fills are not text: every ready gradient reaches 3:1 against the panel (WCAG 1.4.11) in the dark themes at
// every position and profile with colour, and in the terminal theme derived from a dark scheme.
func TestReadyGradientsReachFillContrastInDarkThemes(t *testing.T) {
	gradients := map[string]Gradient{
		"load": LoadGradient(), "ok": LevelGradient(BarNormal), "warn": LevelGradient(BarWarn), "fail": LevelGradient(BarCritical),
	}
	for i := range (Palette{}).Brand {
		gradients["category"+strconv.Itoa(i)] = NewGradient(GradientStop{0, RoleBrand(i)})
	}
	set := exampleSet(t, DarkTheme(exampleDark), PastelTheme(examplePastel))
	check := func(name string, st Styles, slots *TerminalColors) {
		t.Helper()
		panel, ok := rgbOfColor(st.Palette().Panel)
		if !ok {
			t.Fatalf("%s: panel %q has no RGB value", name, st.Palette().Panel)
		}
		for gname, g := range gradients {
			for step := 0; step <= 100; step++ {
				at := float64(step) / 100
				c := g.Color(st, at)
				v, known := rgbOfColor(c)
				if i, isSlot := c.index(); isSlot && i < 16 && slots != nil {
					v, known = hexRGB(t, slots.ANSI[i]), true
				}
				if !known {
					t.Fatalf("%s %s at %v: colour %q cannot be checked", name, gname, at, c)
				}
				if got := contrast(v, panel); got < fillContrast {
					t.Errorf("%s %s at %v: %s is %.2f:1 on the panel, below %.1f:1", name, gname, at, c, got, fillContrast)
				}
			}
		}
	}
	for _, profile := range []ColorProfile{ProfileTrueColor, ProfileANSI256} {
		for _, name := range []string{exampleDark, examplePastel} {
			check(name+" "+strconv.Itoa(int(profile)), resolve(t, set, name, profile, nil), nil)
		}
	}
	// 16 colours: the panel is black and the slots are the terminal's; the dark theme names bright ones.
	dark16 := resolve(t, set, exampleDark, ProfileANSI16, nil)
	if got := dark16.Palette().Panel; got != "0" {
		t.Fatalf("16-colour panel = %q", got)
	}
	scheme := builtinSchemeByName(t, "catppuccin mocha")
	for gname, g := range gradients {
		for step := 0; step <= 100; step++ {
			c := g.Color(dark16, float64(step)/100)
			i, ok := c.index()
			if !ok || i > 15 {
				t.Fatalf("16 colours %s: %q is no slot", gname, c)
			}
			// slots 9 to 14 are the bright colours of a dark scheme
			if i >= 8 && contrast(hexRGB(t, scheme.ANSI[i]), hexRGB(t, scheme.Background)) < fillContrast {
				t.Errorf("16 colours %s: slot %d reads below %.1f:1", gname, i, fillContrast)
			}
		}
	}
	// A scheme theme and the terminal theme come from the same colours. The first has hex roles, the second
	// slot indexes that the terminal's scheme colours. The scheme colours are the terminal's own, so only a
	// scheme whose red and blue read at 3:1 on its ground can meet the bound; a dimmer one (nord) cannot.
	for _, name := range []string{"catppuccin mocha", "atom one dark"} {
		scheme := builtinSchemeByName(t, name)
		for _, profile := range []ColorProfile{ProfileTrueColor, ProfileANSI256} {
			check(name+" scheme", resolve(t, set, name, profile, nil), nil)
			terminal := resolve(t, set, ThemeTerminal, profile, &TerminalColors{Foreground: scheme.Foreground, Background: scheme.Background})
			check(name+" terminal", terminal, scheme)
		}
	}
}

func builtinSchemeByName(t *testing.T, name string) *TerminalColors {
	t.Helper()
	for _, th := range builtinSchemes() {
		if th.Name == name {
			return th.Scheme
		}
	}
	t.Fatalf("no built-in scheme %q", name)
	return nil
}
