package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const noticeLongText = "The water tank holds forty litres and the beds need more than that until Friday.\nRefill the tank soon."

func newNotice(t *testing.T, spec NoticeSpec) *Notice {
	t.Helper()
	n, err := NewNotice(spec)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func longNotice(t *testing.T) *Notice {
	t.Helper()
	return newNotice(t, NoticeSpec{ID: "tank", Kind: NoticeWarning, Title: "Tank low", Text: noticeLongText, Button: "Fill up"})
}

func noticeClick(n *Notice, targets []Target, x, y int) (button, handled bool) {
	return n.Click(NewMouseMap(targets, true, nil).Handle(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}))
}

// find is the cell of text in the plain lines.
func find(t *testing.T, lines []string, text string) (x, y int) {
	t.Helper()
	for y, l := range lines {
		plain := ansi.Strip(l)
		if i := strings.Index(plain, text); i >= 0 {
			return lipgloss.Width(plain[:i]), y
		}
	}
	t.Fatalf("%q is not on the screen:\n%s", text, ansi.Strip(strings.Join(lines, "\n")))
	return 0, 0
}

func TestNoticeKindsReadInEveryLook(t *testing.T) {
	for name, st := range looks(t) {
		marks := map[string]bool{}
		for kind, glyph := range map[NoticeKind]Glyph{NoticeInfo: GlyphNotice, NoticeSuccess: GlyphOK, NoticeWarning: GlyphWarning, NoticeError: GlyphFail} {
			n := newNotice(t, NoticeSpec{ID: "n", Kind: kind, Title: "Title", Text: "One line."})
			lines, _ := n.Rows(st, 40, false)
			all := ansi.Strip(strings.Join(lines, "\n"))
			if !strings.Contains(all, st.Glyph(glyph)+" Title") || !strings.Contains(all, "One line.") {
				t.Errorf("%s kind %d:\n%s", name, kind, all)
			}
			marks[st.Glyph(glyph)] = true
			for _, l := range lines {
				if w := lipgloss.Width(l); w != 40 {
					t.Errorf("%s kind %d: line of %d cells", name, kind, w)
				}
			}
		}
		if len(marks) != 4 {
			t.Errorf("%s: the kinds share a sign: %v", name, marks)
		}
	}
}

func TestNoticeFrameTakesTheColourOfTheKind(t *testing.T) {
	st := looks(t)["dark"]
	p := st.Palette()
	p.Info = ""
	old := st
	old.palette = p
	for _, c := range []struct {
		styles Styles
		kind   NoticeKind
		color  Color
	}{{st, NoticeInfo, st.Palette().Info}, {st, NoticeSuccess, st.Palette().OK}, {st, NoticeWarning, st.Palette().Warn},
		{st, NoticeError, st.Palette().Fail}, {old, NoticeInfo, p.Accent}} {
		lines, _ := newNotice(t, NoticeSpec{ID: "n", Kind: c.kind, Title: "T"}).Rows(c.styles, 20, false)
		if want := openingOf(lipgloss.NewStyle().Foreground(lipgloss.Color(string(c.color)))); !strings.HasPrefix(lines[0], want) {
			t.Errorf("kind %d: frame %q does not open with %q", c.kind, lines[0], want)
		}
	}
}

// squeeze drops blanks and the sides of a frame.
func squeeze(s string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("│", " ", "|", " ").Replace(s)), "")
}

func TestNoticeWrapsInNarrowWindowsAndLosesNoText(t *testing.T) {
	spec := NoticeSpec{ID: "n", Title: "Valve of the third bed does not answer", Text: noticeLongText}
	for name, st := range looks(t) {
		for _, width := range []int{14, 20, 33, 80} {
			lines, _ := newNotice(t, spec).Rows(st, width, false)
			// A word longer than the room is broken, so the text is compared without blanks and frame.
			var shown strings.Builder
			for _, l := range lines {
				if lipgloss.Width(l) != width {
					t.Errorf("%s at %d: line of %d cells", name, width, lipgloss.Width(l))
				}
				shown.WriteString(squeeze(ansi.Strip(l)))
			}
			for _, want := range []string{spec.Title, spec.Text} {
				if !strings.Contains(shown.String(), squeeze(want)) {
					t.Errorf("%s at %d: %q is cut:\n%s", name, width, want, ansi.Strip(strings.Join(lines, "\n")))
				}
			}
		}
	}
	for width := range 14 {
		lines, _ := newNotice(t, spec).Rows(looks(t)["dark"], width, true)
		for _, l := range lines {
			if lipgloss.Width(l) > width {
				t.Errorf("at %d: line of %d cells", width, lipgloss.Width(l))
			}
		}
	}
}

func TestLongNoticeFoldsByClickAndKeyAndKeepsKindAndTitle(t *testing.T) {
	st := looks(t)["noneascii"]
	n := longNotice(t)
	lines, targets := n.Rows(st, 40, false)
	if !n.Foldable() || !n.Open() {
		t.Fatalf("foldable %v open %v", n.Foldable(), n.Open())
	}
	x, y := find(t, lines, "Tank low")
	if button, handled := noticeClick(n, targets, x, y); button || !handled || n.Open() {
		t.Fatalf("a click on the title: button %v handled %v open %v", button, handled, n.Open())
	}
	lines, _ = n.Rows(st, 40, false)
	all := strings.Join(lines, "\n")
	if !strings.Contains(all, "> ! Tank low") || strings.Contains(all, "litres") || strings.Contains(all, "Fill up") {
		t.Errorf("folded:\n%s", all)
	}
	n.Toggle()
	if !n.Open() {
		t.Error("toggle did not unfold")
	}
	// What the person folded stays through new content.
	n.Toggle()
	if err := n.Set(NoticeSpec{ID: "tank", Title: "Tank", Text: noticeLongText}); err != nil || n.Open() {
		t.Errorf("set: %v, open %v", err, n.Open())
	}
}

func TestShortNoticeDoesNotFold(t *testing.T) {
	n := newNotice(t, NoticeSpec{ID: "n", Title: "Saved", Text: "One short line.", Closed: true, Button: "Show"})
	lines, targets := n.Rows(looks(t)["noneascii"], 40, true)
	all := strings.Join(lines, "\n")
	if n.Foldable() || !n.Open() || strings.Contains(all, "v i") || !strings.Contains(all, "One short line.") {
		t.Errorf("foldable %v open %v:\n%s", n.Foldable(), n.Open(), all)
	}
	x, y := find(t, lines, "Saved")
	if _, handled := noticeClick(n, targets, x, y); handled {
		t.Error("the title of a short notice is a click target")
	}
	n.Toggle()
	if !n.Open() {
		t.Error("toggle folded a short notice")
	}
	// The same text takes two lines in a narrow window and folds there.
	n.Rows(looks(t)["noneascii"], 20, false)
	if !n.Foldable() || n.Open() {
		t.Errorf("narrow: foldable %v open %v", n.Foldable(), n.Open())
	}
}

func TestNoticeButtonIsAClickTarget(t *testing.T) {
	for name, st := range looks(t) {
		for _, width := range []int{14, 40} {
			n := longNotice(t)
			lines, targets := n.Rows(st, width, false)
			x, y := find(t, lines, "Fil")
			if button, handled := noticeClick(n, targets, x, y); !button || !handled || !n.Open() {
				t.Errorf("%s at %d: button %v handled %v", name, width, button, handled)
			}
		}
	}
}

func TestNoticeEscapesAndRejects(t *testing.T) {
	hostile := "a\x1b]0;x\x07b"
	n := newNotice(t, NoticeSpec{ID: "n", Title: hostile, Text: hostile + "\nnext", Button: hostile})
	lines, _ := n.Rows(looks(t)["noneascii"], 40, false)
	if all := strings.Join(lines, "\n"); strings.ContainsAny(all, "\x1b\x07") {
		t.Errorf("control characters reach the screen: %q", all)
	}
	for name, spec := range map[string]NoticeSpec{
		"no ID": {Title: "t"}, "control in ID": {ID: "a\nb", Title: "t"}, "no title": {ID: "n"},
		"unknown kind": {ID: "n", Title: "t", Kind: noticeKinds},
	} {
		if _, err := NewNotice(spec); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if err := n.Set(spec); err == nil {
			t.Errorf("%s: set accepted", name)
		}
	}
}

// Every text of a card, the marked title included, stands in the text colour on the panel or the selection
// fill, and both read in every theme.
func TestNoticeTextKeepsTheContrastInEveryTheme(t *testing.T) {
	set := exampleSet(t)
	term := &TerminalColors{Foreground: "#d0d0d0", Background: "#101010"}
	least, where := 100.0, ""
	for _, name := range set.Names() {
		for _, profile := range []ColorProfile{ProfileTrueColor, ProfileANSI256, ProfileANSI16} {
			p := resolve(t, set, name, profile, term).Palette()
			for _, bg := range []Color{p.Panel, p.Selection} {
				fg, okFg := rgbOfColor(p.Text)
				back, okBg := rgbOfColor(bg)
				if !okFg || !okBg {
					continue
				}
				if got := contrast(fg, back); got < least {
					least, where = got, name+" "+string(bg)
				}
			}
		}
	}
	t.Logf("least contrast %.2f:1 (%s)", least, where)
	if least < textContrast {
		t.Errorf("%.2f:1 at %s", least, where)
	}
}

func TestPaletteWithoutInfoStaysValid(t *testing.T) {
	theme := DarkTheme("own")
	for profile, p := range theme.Profiles {
		p.Info = ""
		theme.Profiles[profile] = p
	}
	if _, err := NewThemeSet([]Theme{theme}); err != nil {
		t.Fatal(err)
	}
}
