package uiprefs

import (
	"slices"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// The IDs of the sections of Sections.
const (
	SectionLook    tui.SectionID = "prefs.look"
	SectionGeneral tui.SectionID = "prefs.general"
	SectionKeys    tui.SectionID = "prefs.keys"
)

// lookFields are the fields of SectionLook. A field that is neither one of them nor a key stands in SectionGeneral.
var lookFields = []tui.FieldID{FieldTheme, FieldNavigation, FieldIcons, FieldPictures, FieldUsageLine, FieldStatusBar, FieldFooter}

// Sections are the fields of Fields as sections of tui.Settings, whose values all take effect at once through apply:
// what changes the appearance, the rest, and the keys. A section without a field is left out. The slice is the
// caller's, as that of Fields is: it may add its own sections and fields. Section and KeySection are not read.
func (s Settings) Sections(prefs Prefs, apply func(tui.FieldID, tui.FormValue) []tui.FormProblem) ([]tui.SettingsSection, error) {
	fields, err := s.Fields(prefs)
	if err != nil {
		return nil, err
	}
	sections := []tui.SettingsSection{{ID: SectionLook, Title: tui.TextSettingsLook, Apply: apply},
		{ID: SectionGeneral, Title: tui.TextSettingsGeneral, Apply: apply}, {ID: SectionKeys, Title: tui.TextSettingsKeys, Apply: apply}}
	for _, f := range fields {
		at := 1
		if _, key := KeyAction(f.ID); key {
			at = 2
		} else if slices.Contains(lookFields, f.ID) {
			at = 0
		}
		sections[at].Fields = append(sections[at].Fields, f)
	}
	return slices.DeleteFunc(sections, func(sec tui.SettingsSection) bool { return len(sec.Fields) == 0 }), nil
}
