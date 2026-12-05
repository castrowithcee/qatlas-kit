package tui

// hasSectionLine reports whether the frame of spec draws a section line: in the tab form and with the choice
// field, as soon as any tab of the areas has sections. The path forms carry the section in the path. The line is fixed, so the workspace keeps its height from tab to tab.
func hasSectionLine(spec FrameSpec) bool {
	if spec.Nav != NavTabs && spec.Nav != NavHeaderChoice || len(spec.Areas) == 0 {
		return false
	}
	for _, a := range spec.Areas {
		for _, t := range a.Tabs {
			if len(t.Sections) > 0 {
				return true
			}
		}
	}
	return false
}

// activeSectionTab is the tab whose sections the section line shows: the active tab of the active area, and
// the only tab of an area that has just one.
func activeSectionTab(spec FrameSpec) (Area, Tab, bool) {
	for _, a := range spec.Areas {
		if a.ID != spec.ActiveArea {
			continue
		}
		for _, t := range a.Tabs {
			if t.ID == spec.ActiveTab || len(a.Tabs) == 1 {
				return a, t, true
			}
		}
	}
	return Area{}, Tab{}, false
}

// sectionLine is the section line: the sections of the active tab, dimmed, the active one in text colour
// behind the mark ▸, shortened like the sub-tab line. It stays empty without targets where the active tab has no
// sections or a mode tab is shown, so the workspace keeps its height.
func (f *frameRun) sectionLine(spec FrameSpec, width int) (string, []Target) {
	area, tab, ok := activeSectionTab(spec)
	if !ok || spec.ModeTab != "" || len(tab.Sections) == 0 {
		return "", nil
	}
	row := tabRow{active: -1, focused: spec.Focus == ZoneSections, section: true, zone: ZoneSections, area: area.ID, tab: tab.ID}
	cur := sectionIndex(tab, spec.ActiveSection)
	for i, s := range tab.Sections {
		if i > 0 && s.GroupStart {
			row.cells = append(row.cells, tabCell{sep: true})
		}
		if i == cur {
			row.active = len(row.cells)
		}
		c := tabCell{label: Escape(lookup(f.text, s.Title)), area: area.ID, tab: tab.ID, sect: s.ID}
		if s.Short != "" {
			c.short = Escape(lookup(f.text, s.Short))
		}
		row.cells = append(row.cells, c)
	}
	return f.drawTabRow(row, width)
}

// sectionIndex is the index of the active section of tab; an empty or unknown ID leads to the first.
func sectionIndex(tab Tab, active NavSectionID) int {
	for i, s := range tab.Sections {
		if s.ID == active {
			return i
		}
	}
	return 0
}
