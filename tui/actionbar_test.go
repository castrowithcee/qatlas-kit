package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func barSpec(width int) FrameSpec {
	spec := sampleSpec(width, 12)
	spec.Bar = []BarAction{
		{Action: "save", Label: "ex.save"},
		{Action: "new", Label: "ex.new"},
		{Action: "remove", Label: "ex.remove"},
	}
	return spec
}

func barRow(f styledFrame, spec FrameSpec) string {
	rows := plainRows(first(f.Render(spec)))
	return rows[f.Workspace(spec).Y-1]
}

// The bar is right-aligned with the first action at the right end. Where the width runs short the last
// actions of the application, at the left, give way; it never wraps.
func TestActionBarCutsFromTheLeft(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	for _, tt := range []struct {
		width int
		want  string
	}{
		{100, "[ F8 Remove ] [ n New ] [ ctrl+s save ]"},
		{39, "[ F8 Remove ] [ n New ] [ ctrl+s save ]"},
		{38, "[ n New ] [ ctrl+s save ]"},
		{25, "[ n New ] [ ctrl+s save ]"},
		{24, "[ ctrl+s save ]"},
		{15, "[ ctrl+s save ]"},
	} {
		if got := barRow(f, barSpec(tt.width)); got != strings.Repeat(" ", tt.width-len(tt.want))+tt.want {
			t.Errorf("width %d: %q, want %q", tt.width, got, tt.want)
		}
	}
	// Where not even the first fits, there is no row.
	spec := barSpec(10)
	if rows := plainRows(first(f.Render(spec))); strings.Contains(strings.Join(rows, "\n"), "ctrl+s save ]") {
		t.Errorf("a button that does not fit stands:\n%s", strings.Join(rows, "\n"))
	}
}

// Primary and danger change the look only, never the place.
func TestActionBarKeepsTheOrderOfTheApplication(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	spec := barSpec(100)
	spec.Bar[0], spec.Bar[2] = spec.Bar[2], spec.Bar[0]
	if got := strings.TrimSpace(barRow(f, spec)); got != "[ ctrl+s save ] [ n New ] [ F8 Remove ]" {
		t.Errorf("got %q", got)
	}
}

// An action in the bar leaves the footer; one the bar cut stays there.
func TestActionBarActionsLeaveTheFooter(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	spec := barSpec(100)
	spec.Footer = append(spec.Footer, Hint{Action: "new", Label: "ex.new", Priority: 5}, Hint{Action: "remove", Label: "ex.remove", Priority: 1})
	if foot := footerOf(f, spec); strings.Contains(foot, "save") || strings.Contains(foot, "New") || strings.Contains(foot, "Remove") {
		t.Errorf("an action of the bar stands in the footer:\n%s", foot)
	}
	spec.Width = 30 // the bar keeps save and new, remove at the left goes to the footer
	foot := footerOf(f, spec)
	if strings.Contains(foot, "save") || strings.Contains(foot, "New") || !strings.Contains(foot, "Remove") {
		t.Errorf("the footer of a cut bar:\n%s", foot)
	}
	spec.Width = 100
	spec.Bar = nil
	if foot := footerOf(f, spec); !strings.Contains(foot, "save") {
		t.Errorf("without a bar the footer keeps save:\n%s", foot)
	}
}

// A rebinding shows its new key in the button.
func TestActionBarShowsTheRebinding(t *testing.T) {
	f, keys := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	if err := keys.Bind(map[ActionID]string{"save": "f3"}); err != nil {
		t.Fatal(err)
	}
	if got := barRow(f, barSpec(100)); !strings.HasSuffix(got, "[ F3 save ]") {
		t.Errorf("got %q", got)
	}
}

// An action without a key that acts in the input focus, an unknown action and one without a label do not
// appear and take no room.
func TestActionBarLeavesOutAnActionWithoutKey(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	spec := barSpec(100)
	spec.Bar = []BarAction{{Action: "new", Label: "ex.new"}, {Action: "nothing", Label: "ex.open"}, {Action: "save", Label: "ex.save"}}
	if got := strings.TrimSpace(barRow(f, spec)); got != "[ ctrl+s save ] [ n New ]" {
		// in InputNavigation the letter key acts
		t.Errorf("navigation: %q", got)
	}
	spec.Input = InputText // the letter key types text there
	if got := strings.TrimSpace(barRow(f, spec)); got != "[ ctrl+s save ]" {
		t.Errorf("text: %q", got)
	}
	spec.Bar = []BarAction{{Action: "new", Label: "ex.new"}}
	ws := f.Workspace(spec)
	spec.Bar = nil
	if ws != f.Workspace(spec) {
		t.Error("a bar without a button takes a row")
	}
}

// Every button is a click target with its action; a click runs it as its key runs it.
func TestActionBarButtonsAreClickTargets(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	spec := barSpec(100)
	out, targets := f.Render(spec)
	y := f.Workspace(spec).Y - 1
	row := plainRows(out)[y]
	m := NewMouseMap(targets, true, nil)
	for action, label := range map[ActionID]string{"save": "ctrl+s save", "new": "n New", "remove": "F8 Remove"} {
		x := strings.Index(row, label)
		for _, dx := range []int{0, len(label) - 1} {
			res := m.Handle(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + dx, Y: y})
			if !res.Handled || res.Action != action || res.Zone != "" {
				t.Errorf("click on %q at +%d: %+v", label, dx, res)
			}
		}
	}
	if res := m.Handle(tea.MouseClickMsg{Button: tea.MouseLeft, X: 60, Y: y}); res.Action != "" {
		t.Errorf("click beside the buttons: %+v", res)
	}
}

// The bar takes one row from the workspace in every form of the navigation and is the first row below the
// rule.
func TestActionBarTakesOneRowInEveryNavForm(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	for _, nav := range []NavForm{NavTabs, NavPathLine, NavPathHeader, NavHeaderChoice} {
		spec := barSpec(100)
		spec.Nav, spec.Height = nav, 24
		with := f.Workspace(spec)
		bar := spec.Bar
		spec.Bar = nil
		without := f.Workspace(spec)
		if with.Height != without.Height-1 || with.Y != without.Y+1 {
			t.Errorf("nav %d: workspace %+v with the bar, %+v without", nav, with, without)
		}
		spec.Bar = bar
		rows := plainRows(first(f.Render(spec)))
		if len(rows) != spec.Height || !strings.HasSuffix(rows[with.Y-1], "[ ctrl+s save ]") || !strings.HasPrefix(rows[with.Y-2], "---") {
			t.Errorf("nav %d: bar and rule misplaced:\n%s", nav, strings.Join(rows, "\n"))
		}
	}
}

// A text that holds control characters is escaped in the button as in the footer.
func TestActionBarEscapesTheLabel(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	spec := barSpec(100)
	spec.Bar = []BarAction{{Action: "save", Label: "bad\x1b[31mtext"}}
	if out := first(f.Render(spec)); strings.Contains(out, "\x1b[31m") {
		t.Error("an escape sequence of a label reached the screen")
	}
}

func TestGoldenActionBar(t *testing.T) {
	for _, tt := range []struct {
		name, look string
		lang       i18n.Lang
		width      int
	}{
		{"frame.bar.wide.golden", "light256", i18n.English, 100},
		{"frame.bar.wide.dark.golden", "dark", i18n.English, 100},
		{"frame.bar.wide.de.golden", "light256", i18n.German, 100},
		{"frame.bar.wide.de.dark.golden", "dark", i18n.German, 100},
		{"frame.bar.narrow.golden", "light256", i18n.English, 40},
		{"frame.bar.narrow.dark.golden", "dark", i18n.English, 40},
		{"frame.bar.narrow.de.golden", "light256", i18n.German, 40},
		{"frame.bar.narrow.de.dark.golden", "dark", i18n.German, 40},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f, _ := sampleFrame(t, looks(t)[tt.look], tt.lang)
			spec := barSpec(tt.width)
			spec.Height = 9
			checkGolden(t, tt.name, first(f.Render(spec))+"\n")
		})
	}
}

// The key and the label read on the fill of a button, in every theme the kit ships, light and dark, in true and
// 256 colours, and that fill stands off the ground. The key colour moves towards the text only as far as needed.
func TestKeyButtonContrast(t *testing.T) {
	set := exampleSet(t)
	terms := []*TerminalColors{
		{Foreground: "#d0d0d0", Background: "#101010"},
		{Foreground: "#202020", Background: "#f4f4f4"},
	}
	for _, name := range set.Names() {
		for _, term := range terms {
			for _, profile := range []ColorProfile{ProfileTrueColor, ProfileANSI256} {
				st := resolve(t, set, name, profile, term)
				fill, text, key, ok := st.buttonColors()
				if !ok {
					continue
				}
				if fill == st.Palette().Base {
					t.Errorf("%s on %s: the fill is the ground", name, term.Background)
				}
				for what, c := range map[string]Color{"label": text, "key": key} {
					fg, okFg := rgbOfColor(c)
					bg, okBg := rgbOfColor(fill)
					if !okFg || !okBg {
						continue
					}
					if got := contrast(fg, bg); got < textContrast {
						t.Errorf("%s on %s, profile %d: the %s is %.2f:1", name, term.Background, profile, what, got)
					}
				}
			}
		}
	}
}

// Every button looks alike: one fill, the key bold in the accent colour and the label in the text colour, and no
// cell of its own colour for the key. Without colour or a fill apart from the ground the block is reversed and
// the key bold; without any style the brackets tell. All forms are equally wide.
func TestKeyButtonLooks(t *testing.T) {
	l := looks(t)
	p := l["dark"].Palette()
	rgb := func(c Color) string { v := hexRGB(t, c); return fmt.Sprintf("%d;%d;%d", v.r, v.g, v.b) }
	out := l["dark"].KeyButton("F2", "Save")
	if got := ansi.Strip(out); got != "  F2 Save  " {
		t.Errorf("text %q", got)
	}
	_, _, key, ok := l["dark"].buttonColors()
	if !ok {
		t.Fatal("no fill")
	}
	for _, want := range []string{"48;2;" + rgb(p.Surface), "38;2;" + rgb(key), "38;2;" + rgb(p.Text)} {
		if !strings.Contains(out, want) {
			t.Errorf("button lacks %q: %q", want, out)
		}
	}
	for name, st := range l {
		out := st.KeyButton("F2", "Save")
		if w := ansi.StringWidth(out); w != len("[ F2 Save ]") {
			t.Errorf("%s: %d cells", name, w)
		}
		for _, c := range []Color{st.Palette().Accent, st.Palette().Fail} {
			if v, ok := rgbOfColor(c); ok && c.isHex() && strings.Contains(out, fmt.Sprintf("48;2;%d;%d;%d", v.r, v.g, v.b)) {
				t.Errorf("%s: accent or failure fill in %q", name, out)
			}
		}
	}
	for _, name := range []string{"mono", "plain16"} {
		out := l[name].KeyButton("F2", "Save")
		if i := strings.Index(out, "F2"); i < 0 || !strings.Contains(out[:i], "1;7m") || strings.Count(out, "1;7m") != 1 {
			t.Errorf("%s: only the key is bold in the reversed block: %q", name, out)
		}
	}
	noColorSequence(t, "mono", l["mono"].KeyButton("F2", "Save"))
	if got := l["noneascii"].KeyButton("F2", "Speichern"); got != "[ F2 Speichern ]" {
		t.Errorf("none: %q", got)
	}
}
