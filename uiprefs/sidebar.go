package uiprefs

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// sidebar reports whether the application offers the sidebar, and with it the values the user chose for it.
func (s Schema) sidebar() bool { return slices.Contains(s.Navigations, NavigationSidebar) }

func loadSidebar(width, collapsed *string, schema Schema, prefs *Prefs, warnings []Warning) []Warning {
	if !schema.sidebar() {
		if width != nil {
			warnings = append(warnings, Warning{ID: tui.TextPrefsSidebarNotOffered, Args: []any{"sidebar_width"}})
		}
		if collapsed != nil {
			warnings = append(warnings, Warning{ID: tui.TextPrefsSidebarNotOffered, Args: []any{"sidebar_collapsed"}})
		}
		return warnings
	}
	if width != nil {
		n, err := strconv.Atoi(*width)
		if err != nil || n < tui.SidebarNarrowest || n > tui.SidebarWidest {
			warnings = append(warnings, Warning{ID: tui.TextPrefsSidebarWidthInvalid,
				Args: []any{*width, tui.SidebarNarrowest, tui.SidebarWidest, prefs.SidebarWidth}})
		} else {
			prefs.SidebarWidth = n
		}
	}
	if collapsed != nil {
		values := []string{"true", "false"}
		if i := slices.Index(values, *collapsed); i >= 0 {
			prefs.SidebarCollapsed = i == 0
		} else {
			warnings = append(warnings, Warning{ID: tui.TextPrefsNotOneOf, Args: []any{"sidebar_collapsed", *collapsed, values, "false"}})
		}
	}
	return warnings
}

func checkSidebar(prefs Prefs, schema Schema) error {
	switch width := prefs.SidebarWidth; {
	case !schema.sidebar() && (width != 0 || prefs.SidebarCollapsed):
		return errors.New("sidebar_width, sidebar_collapsed: this application does not offer the sidebar")
	case width != 0 && (width < tui.SidebarNarrowest || width > tui.SidebarWidest):
		return fmt.Errorf("sidebar_width %d is not from %d to %d", width, tui.SidebarNarrowest, tui.SidebarWidest)
	}
	return nil
}

// encodeSidebar puts the values of a valid p into form; the defaults stay out of the file.
func encodeSidebar(form *fileForm, p Prefs, schema Schema) {
	if !schema.sidebar() {
		return
	}
	if p.SidebarWidth != tui.SidebarDefaultWidth {
		form.SidebarWidth = p.SidebarWidth
	}
	form.SidebarCollapsed = p.SidebarCollapsed
}
