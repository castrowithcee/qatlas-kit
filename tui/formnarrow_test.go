package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// targetsHold reports whether targets hold one with item.
func targetsHold(targets []Target, item string) bool {
	for _, tg := range targets {
		if tg.Item == item {
			return true
		}
	}
	return false
}

// In the compact sample form, whose labels stand beside the values, "general" fits in 17 columns and "care" needs 23, one for the mark of a change and one for the
// scroll bar: below that, only the focused section stands, with its heading.
func TestNarrowFormDrawsOnlyTheFocusedSection(t *testing.T) {
	for width := 17; width <= 22; width++ {
		f := newSampleForm(t, i18n.English, func(s *FormSpec) { s.Compact = true })
		f.SetFocused(true)
		f.Focus("name")
		view, targets := f.View(Styles{}, width, 24)
		if needSize.MatchString(view) {
			t.Fatalf("width %d asks for a larger terminal:\n%s", width, view)
		}
		if !targetsHold(targets, formSectionRef+"general") || !targetsHold(targets, formFieldRef+"kind") {
			t.Errorf("width %d: the focused section or its heading is missing", width)
		}
		if targetsHold(targets, formSectionRef+"care") || targetsHold(targets, formFieldRef+"water") {
			t.Errorf("width %d: another section is drawn", width)
		}
	}
	f := newSampleForm(t, i18n.English, func(s *FormSpec) { s.Compact = true })
	f.SetFocused(true)
	f.Focus("water")
	if w, _, asks := formNeed(f, 18, 24); !asks || w != 23 {
		t.Errorf("a focus in care at width 18 asks for width %d (asks %v), want 23", w, asks)
	}
}

func TestNarrowFormFollowsTheFocusAcrossSections(t *testing.T) {
	f := newSampleForm(t, i18n.English, func(s *FormSpec) { s.Compact = true })
	f.SetFocused(true)
	f.Focus("name")
	section := func() SectionID {
		for i := range f.fields {
			if f.fields[i].ID == f.Focused() {
				return f.fields[i].Section
			}
		}
		return ""
	}
	check := func(step string) {
		t.Helper()
		view, targets := f.View(Styles{}, 18, 24)
		switch section() {
		case "general":
			if needSize.MatchString(view) || !targetsHold(targets, formFieldRef+string(f.Focused())) {
				t.Errorf("after %s the focused field %s is not drawn:\n%s", step, f.Focused(), view)
			}
		case "care":
			if w, _, asks := formNeed(f, 18, 24); !asks || w != 23 {
				t.Errorf("after %s the focus in care asks for width %d (asks %v)", step, w, asks)
			}
		}
	}
	check("start")
	for _, k := range []string{"tab", "down", "down", "up", "up"} {
		f.Update(keyOf(k))
		check(k)
	}
	if section() != "general" {
		t.Fatalf("up did not lead back to general, focus on %s", f.Focused())
	}
	// A click on another field of the drawn section moves the focus there, and the section stays.
	f.Focus("name")
	_, targets := f.View(Styles{}, 18, 24)
	clickTarget(t, f, targets, targetOf(t, targets, formFieldRef+"kind"))
	if f.Focused() != "kind" {
		t.Fatalf("the click focused %s", f.Focused())
	}
	check("click")
	// Wide enough for care, every open section stands again.
	if _, targets := f.View(Styles{}, 23, 40); !targetsHold(targets, formFieldRef+"water") {
		t.Error("at width 23 the care section is missing")
	}
}

func TestGoldenFormNarrowSection(t *testing.T) {
	f := newSampleForm(t, i18n.English, func(s *FormSpec) { s.Compact = true })
	f.SetFocused(true)
	f.Focus("name")
	out, _ := f.View(looks(t)["noneascii"], 18, 14)
	if strings.Contains(out, "Need") {
		t.Fatalf("asks for a larger terminal:\n%s", out)
	}
	checkGolden(t, "formnarrow.golden", out+"\n")
}
