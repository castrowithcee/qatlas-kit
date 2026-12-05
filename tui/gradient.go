package tui

import (
	"cmp"
	"math"
	"slices"
	"strconv"

	"charm.land/lipgloss/v2"
)

// PaletteRole picks one role of a palette. A gradient names its points by role, never by colour value, so it
// follows every theme and profile.
type PaletteRole func(Palette) Color

// RoleAccent, RoleOK, RoleWarn and RoleFail are the roles a gradient is built from.
func RoleAccent(p Palette) Color { return p.Accent }
func RoleOK(p Palette) Color     { return p.OK }
func RoleWarn(p Palette) Color   { return p.Warn }
func RoleFail(p Palette) Color   { return p.Fail }

// RoleBrand is the category colour i of the palette; i wraps around the eight of them.
func RoleBrand(i int) PaletteRole {
	return func(p Palette) Color { return p.Brand[((i%len(p.Brand))+len(p.Brand))%len(p.Brand)] }
}

// GradientStop is one point of a gradient: the role that gives its colour and its position on the whole
// scale, 0 to 1.
type GradientStop struct {
	At   float64
	Role PaletteRole
}

// Gradient is a colour that changes along a scale from 0 to 1, built from one to three points. Before the
// first point and after the last one the colour stays that of the point. A single point is a gradient within
// one hue: from the colour muted towards the ground of the panel at 0 to the full colour at 1, whatever its
// position. The zero value has no colour. Gradient holds no state, so a value is safe to share.
type Gradient struct {
	stops [3]GradientStop
	n     int
}

// NewGradient builds a gradient from stops, sorted by position and held to 0 to 1; a position that is NaN
// counts as 0. Stops beyond the third and stops without a role are left out.
func NewGradient(stops ...GradientStop) Gradient {
	var g Gradient
	for _, s := range stops {
		if s.Role == nil || g.n == len(g.stops) {
			continue
		}
		if math.IsNaN(s.At) {
			s.At = 0
		}
		s.At = min(max(s.At, 0), 1)
		g.stops[g.n] = s
		g.n++
	}
	slices.SortStableFunc(g.stops[:g.n], func(a, b GradientStop) int { return cmp.Compare(a.At, b.At) })
	return g
}

// LevelGradient is the gradient of a bar level: one hue, the colour of OK, a warning or a failure.
func LevelGradient(level BarLevel) Gradient {
	role := PaletteRole(RoleOK)
	switch level {
	case BarWarn:
		role = RoleWarn
	case BarCritical:
		role = RoleFail
	}
	return NewGradient(GradientStop{0, role})
}

// LoadGradient is the gradient of a load from cool to hot: the accent, then the warning colour, then the
// failure colour at the top of the scale.
func LoadGradient() Gradient {
	return NewGradient(GradientStop{0, RoleAccent}, GradientStop{0.6, RoleWarn}, GradientStop{1, RoleFail})
}

// CategoryGradient is the gradient of a category: one hue, the CategoryColor of name.
func CategoryGradient(name string) Gradient {
	return NewGradient(GradientStop{0, RoleBrand(categoryIndex(name))})
}

// The share of the colour in the muted end of a single-point gradient at least; it grows until the end reads
// against the panel as a fill.
const (
	mutedShare   = 0.5
	fillContrast = 3.0 // WCAG 1.4.11, non-text contrast
)

type gradientStop struct {
	at    float64
	color Color
	rgb   rgb
	known bool
}

// resolve gives the points of g in the palette of s. Without RGB steps (16 colours) a single point is
// the colour itself at both ends.
func (g Gradient) resolve(s Styles) []gradientStop {
	p := s.palette
	steps := s.profile == ProfileTrueColor || s.profile == ProfileANSI256
	point := func(at float64, c Color) gradientStop {
		v, ok := rgbOfColor(c)
		return gradientStop{at, c, v, ok}
	}
	if g.n == 1 {
		strong := point(1, g.stops[0].Role(p))
		muted := strong
		muted.at = 0
		if panel, ok := rgbOfColor(p.Panel); ok && strong.known && steps {
			for share := mutedShare; ; share = min(share+0.05, 1) {
				muted.rgb = mix(panel, strong.rgb, share)
				muted.color = muted.rgb.hex()
				if s.profile == ProfileANSI256 {
					i := nearest256(muted.rgb)
					muted.rgb, muted.color = xterm256(i), Color(strconv.Itoa(i))
				}
				if share == 1 || contrast(muted.rgb, panel) >= fillContrast {
					break
				}
			}
		}
		return []gradientStop{muted, strong}
	}
	out := make([]gradientStop, g.n)
	for i, st := range g.stops[:g.n] {
		out[i] = point(st.At, st.Role(p))
	}
	return out
}

// Color is the colour of g at position at, 0 to 1 on the whole scale; NaN counts as 0 and a position
// outside is held to it. True colour interpolates between points with known RGB values, in linear light so
// a step never reads darker than its ends; 256 colours take the nearest index of that colour. 16 colours,
// and points whose RGB value is unknown (an ANSI slot the terminal colours), take the colour of the nearest
// point without steps. Without colour, and for a gradient without points, the result is empty.
func (g Gradient) Color(s Styles, at float64) Color {
	if s.profile.Colorless() || g.n == 0 {
		return ""
	}
	if math.IsNaN(at) {
		at = 0
	}
	at = min(max(at, 0), 1)
	stops := g.resolve(s)
	last := stops[len(stops)-1]
	if at <= stops[0].at {
		return stops[0].color
	}
	if at >= last.at {
		return last.color
	}
	i := 1
	for at > stops[i].at {
		i++
	}
	a, b := stops[i-1], stops[i]
	if s.profile != ProfileANSI16 && a.known && b.known {
		v := mixLinear(a.rgb, b.rgb, (at-a.at)/(b.at-a.at))
		if s.profile == ProfileANSI256 {
			return Color(strconv.Itoa(nearest256(v)))
		}
		return v.hex()
	}
	if at-a.at < b.at-at {
		return a.color
	}
	return b.color
}

// Style is the style of g at position at: the foreground colour of Color, plain where there is none.
func (g Gradient) Style(s Styles, at float64) lipgloss.Style {
	st := lipgloss.NewStyle()
	if c := g.Color(s, at); c != "" {
		st = st.Foreground(lipgloss.Color(string(c)))
	}
	return st
}

// DimFill is the dimmed colour of an unfilled segment: the colour of the quiet frame, which stays apart
// from the ground and from every fill. It is empty without colour; StyleBorder is the style of it.
func (s Styles) DimFill() Color {
	if s.profile.Colorless() {
		return ""
	}
	return s.palette.Border
}

func mixLinear(a, b rgb, share float64) rgb {
	step := func(x, y uint8) uint8 {
		lx, ly := toLinear(x), toLinear(y)
		return fromLinear(lx + (ly-lx)*share)
	}
	return rgb{step(a.r, b.r), step(a.g, b.g), step(a.b, b.b)}
}

func toLinear(v uint8) float64 {
	c := float64(v) / 255
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func fromLinear(l float64) uint8 {
	c := 12.92 * l
	if l > 0.0031308 {
		c = 1.055*math.Pow(l, 1/2.4) - 0.055
	}
	return uint8(math.Round(min(max(c, 0), 1) * 255))
}
