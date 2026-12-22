package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/charmbracelet/x/ansi"
)

func versionSpec(width int, nav NavForm, newer string) FrameSpec {
	spec := sampleSpec(width, 8)
	spec.Product, spec.ProductShort, spec.Nav = "Garden Console", "Garden", nav
	spec.Version = HeaderVersion{Running: "v1.4.0", Newer: newer, Action: ActionUpdate}
	spec.Status = []StatusMark{
		{Kind: StatusOK, Text: "store open", Short: []string{"open"}},
		{Kind: StatusWarn, Text: "store locked", Short: []string{"locked"}, Rank: MarkAlways},
	}
	return spec
}

// The states give way first, then the word "Update"; the name and the version stay as long as they fit.
func TestHeaderVersionGivesWayAfterTheStates(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
	const note, step = "Update v1.4.0 → v1.5.0", "v1.4.0 → v1.5.0"
	for _, c := range []struct {
		width       int
		left, right string
	}{
		{120, "Garden Console  " + note, "● store open  ● store locked"},
		{68, "Garden Console  " + note, "● store open  ● store locked"},
		{67, "Garden Console  " + note, "● open  ● store locked"},
		{61, "Garden Console  " + note, "● store locked"},
		{54, "Garden Console  " + note, "● store locked"},
		{53, "Garden  " + note, "● store locked"},
		{45, "Garden  " + note, "● locked"},
		{40, "Garden  " + note, "● locked"},
		{39, "Garden  " + step, "● locked"},
		{33, "Garden  " + step, "● locked"},
	} {
		row, _ := headerRow(f, versionSpec(c.width, NavTabs, "v1.5.0"))
		want := c.left + strings.Repeat(" ", c.width-ansi.StringWidth(c.left)-ansi.StringWidth(c.right)) + c.right
		if got := ansi.Strip(row); got != want {
			t.Errorf("%d columns:\n got %q\nwant %q", c.width, got, want)
		}
	}
	for width, want := range map[int]string{32: "Garden  " + step + "  ● lock…", 22: "Garden  v1.4.0 → v1.5…"} {
		if got := ansi.Strip(first(headerRow(f, versionSpec(width, NavTabs, "v1.5.0")))); got != want {
			t.Errorf("%d columns: %q, want %q", width, got, want)
		}
	}
}

// In every form of the navigation and every look the version stands directly after the name, the click
// target lies exactly over the note on a newer release, and the header draws no key.
func TestHeaderVersionInEveryFormAndLook(t *testing.T) {
	for look, st := range looks(t) {
		arrow := " → "
		if st.Charset() != CharsetUnicode {
			arrow = " -> "
		}
		for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
			f, _ := sampleFrame(t, st, lang)
			for nav := NavTabs; nav <= NavHeaderChoice; nav++ {
				for _, newer := range []string{"", "v1.5.0"} {
					note, step := "v1.4.0", "v1.4.0"
					if newer != "" {
						step += arrow + newer
						note = "Update " + step
					}
					for width := 120; width >= 1; width-- {
						row, targets := headerRow(f, versionSpec(width, nav, newer))
						plain := ansi.Strip(row)
						if ansi.StringWidth(row) > width || strings.Contains(plain, "[esc]") {
							t.Fatalf("%s %s nav %d %d: %q", look, lang, nav, width, plain)
						}
						if width >= 100 && !strings.HasPrefix(plain, "Garden Console  "+note) {
							t.Errorf("%s %s nav %d %d: no version after the name: %q", look, lang, nav, width, plain)
						}
						// Both fit side by side with the section of a path, so both stay.
						if width >= 40 && !strings.HasPrefix(plain, "Garden  "+step) && !strings.Contains(plain, "Garden  "+note) && !strings.HasPrefix(plain, "Garden Console  "+note) {
							t.Errorf("%s %s nav %d %d: name or version gave way: %q", look, lang, nav, width, plain)
						}
						found, texts := markTargetsOf(row, targets, ActionUpdate)
						drawn := newer != "" && strings.Contains(plain, step)
						if (len(found) == 1) != drawn || len(found) > 1 {
							t.Errorf("%s %s nav %d %d: targets %+v in %q", look, lang, nav, width, found, plain)
						} else if drawn && texts[0] != note && texts[0] != step {
							t.Errorf("%s %s nav %d %d: target on %q in %q", look, lang, nav, width, texts[0], plain)
						}
					}
				}
			}
		}
	}
}

// The zero value shows nothing, a newer release without a running version neither, and without an action the
// note is no click target.
func TestHeaderVersionDefaults(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["mono"], i18n.English)
	spec := versionSpec(120, NavTabs, "v1.5.0")
	spec.Version.Action = ""
	if _, targets := headerRow(f, spec); len(targets) != 0 {
		t.Errorf("targets without an action: %+v", targets)
	}
	for _, v := range []HeaderVersion{{}, {Newer: "v1.5.0", Action: ActionUpdate}} {
		spec.Version = v
		row, targets := headerRow(f, spec)
		if plain := ansi.Strip(row); strings.Contains(plain, "v1.") || len(targets) != 0 {
			t.Errorf("%+v: %q %+v", v, plain, targets)
		}
	}
	spec.Version = HeaderVersion{Running: "v1\x1b[2J", Newer: "v2\r"}
	if row, _ := headerRow(f, spec); strings.Contains(row, "\x1b[2J") || strings.Contains(row, "\r") {
		t.Errorf("a control character passes: %q", row)
	}
}
