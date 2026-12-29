package tui

import (
	"slices"
	"strings"
)

const (
	// settingsListRoom is the least width in which the sections stand as a list at the left of the content.
	settingsListRoom = 64
	// settingsRows are the most rows of the window, settingsMinRows the fewest, and settingsMinWidth its least width.
	settingsRows     = 32
	settingsMinRows  = 16
	settingsMinWidth = 60
	// settingsRoomy is the height from which the line below the search, the lead and the blank rows stand.
	settingsRoomy = 12
)

// View draws the settings as a page in width by height cells, of which they take at most 100 columns: the search over
// all sections, below it the sections as a list at the left of the content, or in a row above it where the width is
// short or the height does not hold the list, and the save bar while a value waits for a save. A search shows its
// matches in place of the content, under the titles of their sections, and dims the sections without one. In a window
// whose room is too small for its frame, it fills the workspace with a title and the close sign.
func (s *Settings) View(styles Styles, width, height int) (string, []Target) {
	width, height = max(width, 0), max(height, 0)
	if width == 0 || height == 0 {
		return "", nil
	}
	most := settingsMost
	if !s.lists() {
		most = settingsAlone
	}
	inner := min(width, most)
	var lines []string
	var targets []Target
	if s.window && height >= settingsMinRows/2 {
		title := styles.Truncate(Escape(s.text.Lookup(s.spec.Title)), max(inner-closeSignWidth-1, 1))
		lines = []string{Pad(styles.Render(StyleTitle, title), max(inner-closeSignWidth, 0)) + " " + styles.Render(StyleHint, styles.Glyph(GlyphClose))}
		targets = []Target{{Rect: Rect{X: max(inner-closeSignWidth, 0), Width: closeSignWidth, Height: 1}, Zone: ZoneForm, Item: settingsCloseRef, tipText: TextTooltipClose}}
	}
	body, ts := s.compose(styles, inner, height-len(lines))
	targets = append(targets, OffsetTargets(ts, 0, len(lines))...)
	lines = append(lines, body...)
	for i, l := range lines {
		lines[i] = Pad(Clip(l, inner), width)
	}
	return strings.Join(lines, "\n"), ownedBy(targets, s)
}

// compose draws the settings in exactly height lines of at most width cells.
func (s *Settings) compose(styles Styles, width, height int) ([]string, []Target) {
	roomy := height >= settingsRoomy
	focused := s.focused && s.zone == settingsSearch
	// The last column is that of the scroll bar.
	rows := searchHeight(height, roomy)
	lines := styles.searchBar(s.text, &s.query, max(width-1, 1), focused, rows)
	targets := []Target{{Rect: Rect{Width: max(width-1, 1), Height: len(lines)}, Zone: ZoneForm, Action: s.spec.Keys.Search, noTip: true}}
	if t := styles.searchTarget(&s.query, 0, 0, max(width-1, 1), rows); t.Rect.Width > 0 {
		targets = append(targets, t)
	}
	bar, barTargets := s.bar(styles, width)
	if len(bar) > 0 && roomy {
		bar, barTargets = append([]string{""}, bar...), OffsetTargets(barTargets, 0, 1)
	}
	room := height - len(lines) - len(bar)

	current := s.Section()
	if s.searching() {
		current = ""
	}
	inList := s.focused && s.zone == settingsList
	list, listTargets, listWidth := s.form.sectionList(styles, current, inList, s.unmatched)
	for i := range listTargets {
		listTargets[i].Item = settingsSectionRef + strings.TrimPrefix(listTargets[i].Item, formSectionRef)
	}
	s.row = s.lists() && (width < settingsListRoom || width-listWidth-3 < settingsListRoom*2/3 || len(list) > room)
	if s.row {
		row, ts := s.sectionRow(styles, current, inList, width)
		lines, targets = append(lines, row), append(targets, OffsetTargets(ts, 0, len(lines))...)
		if roomy {
			lines = append(lines, "")
		}
	}
	top, x := len(lines), 0
	if s.lists() && !s.row {
		x = listWidth + 3
		targets = append(targets, OffsetTargets(listTargets, 0, top)...)
	}
	room = height - top - len(bar)
	content, ts := s.content(styles, width-x, room)
	targets = append(targets, OffsetTargets(ts, x, top)...)
	_, v, _ := styles.frameChars(false)
	edge := " " + styles.Render(StyleBorder, v) + " "
	for i := range max(room, 0) {
		line := ""
		if i < len(content) {
			line = content[i]
		}
		if x > 0 {
			left := strings.Repeat(" ", listWidth)
			if i < len(list) {
				left = list[i]
			}
			line = left + edge + line
		}
		lines = append(lines, line)
	}
	targets = append(targets, OffsetTargets(barTargets, 0, len(lines))...)
	lines = append(lines, bar...)
	return lines[:max(min(len(lines), height), 0)], slices.DeleteFunc(targets, func(t Target) bool { return t.Rect.Y >= height })
}

// content draws the part, the fields or the matches in width by height cells.
func (s *Settings) content(styles Styles, width, height int) ([]string, []Target) {
	if height < 1 {
		return nil, nil
	}
	if s.searching() && len(s.form.shown.hits) == 0 {
		return s.nothingFound(styles, width), nil
	}
	s.form.shown.noLead = height < settingsRoomy
	view, targets := "", []Target(nil)
	if p := s.part(); p != nil {
		view, targets = p.View(styles, width, height)
	} else {
		view, targets = s.form.View(styles, width, height)
	}
	return strings.Split(view, "\n"), targets
}

// bar is the save bar with its targets. Its rows stay free while a section that is saved is on screen, so nothing moves
// with the first change.
func (s *Settings) bar(styles Styles, width int) ([]string, []Target) {
	f := s.form
	if !f.barStands() && !slices.ContainsFunc(f.fields, func(field formField) bool {
		i := f.index(field.ID)
		return !f.hides(i) && f.saves(i) && len(f.saving) > 0
	}) {
		return nil, nil
	}
	rows, targets := f.barRows(max(width-1, 1), styles)
	for i := range targets {
		targets[i].Item = settingsBarRef + targets[i].Item
	}
	return rows, ownedBy(targets, f)
}

// sectionRow draws the sections side by side with a counter for those the width does not hold.
func (s *Settings) sectionRow(styles Styles, current SectionID, focused bool, width int) (string, []Target) {
	row := tabRow{active: -1, focused: focused, sub: true, zone: ZoneForm}
	for i, sec := range s.form.sections {
		if sec.ID == current {
			row.active = i
		}
		text, _ := s.form.sectionTitle(sec, styles)
		if s.form.marked(sec.ID) {
			text += " " + styles.Glyph(GlyphStatus)
		}
		row.cells = append(row.cells, tabCell{label: text, sect: NavSectionID(sec.ID), lit: s.searching() && !s.unmatched(sec.ID)})
	}
	line, targets := (&frameRun{styles: styles, text: s.text, keys: s.keys}).drawTabRow(row, width)
	n := len(s.spec.Sections)
	for i := range targets {
		t := &targets[i]
		id := SectionID(t.Section)
		if t.Item == ItemTabsMore {
			// A counter leads to the hidden section next to the ones shown.
			at := (s.at + 1) % n
			if i == 0 && len(targets) > 1 {
				at = (s.sectionAt(SectionID(targets[1].Section)) - 1 + n) % n
			} else if i > 0 {
				at = (s.sectionAt(SectionID(strings.TrimPrefix(targets[i-1].Item, settingsSectionRef))) + 1) % n
			}
			id = s.spec.Sections[at].ID
		}
		t.Item, t.Section = settingsSectionRef+string(id), ""
	}
	return line, targets
}
