package tui

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// PathNavKeys are the actions of the key table the overlays of the path line read. Every key is needed; the
// application usually shares them with its lists. Back closes the overlay without a choice and Enter chooses.
type PathNavKeys struct {
	Up, Down, PageUp, PageDown, First, Last ActionID
	// Left and Right fold and unfold an area of the overview.
	Left, Right ActionID
	Enter, Back ActionID
	// CloseOutside closes an overlay without a choice on a click outside its frame, as Back does. The
	// default leaves such a click to do nothing.
	CloseOutside bool
}

// PathChoice is what a choice in an overlay of the path line names: the area and, where the area has tabs,
// the tab and, where the tab has sections, the section. The application runs it as the click on that tab or
// section. The zero value is no choice.
type PathChoice struct {
	Area    AreaID
	Tab     TabID
	Section NavSectionID
}

// PathNav is the set of overlays the path line opens: the overview of all areas with their tabs and sections
// as a tree, the choice among the tabs of the current area, and the choice among the sections of the current
// tab; OpenAreas adds the flat list of the areas that the choice field of NavHeaderChoice opens. Each is a List in a modal, centred over the screen, with the current place
// marked and no search. It has the shape of Modal, but answers with a PathChoice instead of
// an ActionID. While one is open the application gives it every key and click and the screen behind it takes
// none, as with a Dialog.
type PathNav struct {
	keys PathNavKeys
	km   *Keymap
	text Translator

	list *List
	// places maps the item of a tab to its choice; bare maps the group key of an area without tabs, whose
	// group row is the choice itself.
	places map[ItemID]PathChoice
	bare   map[string]PathChoice
	// keyed maps the typed key of an entry of the open overlay to the entry.
	keyed map[string]entryKey
}

// NewPathNav checks keys against the key table and returns a closed PathNav.
func NewPathNav(keys PathNavKeys, km *Keymap, text Translator) (*PathNav, error) {
	p := &PathNav{keys: keys, km: km, text: text}
	if _, err := p.newList(TextPathNavOverview, false); err != nil {
		return nil, errors.New("path navigation: " + err.Error())
	}
	return p, nil
}

func (p *PathNav) newList(title TextID, keyed bool) (*List, error) {
	k := p.keys
	cols := []Column{{Title: TextPathNavColumn}}
	if keyed {
		cols = append(cols, Column{Title: TextPathNavKey, Dimmed: true, Right: true})
	}
	return NewList(ListSpec{
		Columns: cols,
		Keys: ListKeys{Up: k.Up, Down: k.Down, PageUp: k.PageUp, PageDown: k.PageDown, First: k.First,
			Last: k.Last, Left: k.Left, Right: k.Right, Enter: k.Enter, Back: k.Back},
		Search: SearchNone, Wrap: true, Outline: true, Empty: TextPathNavEmpty, Title: title, CloseOutside: k.CloseOutside,
	}, p.km, p.text)
}

// Open reports whether an overlay is open.
func (p *PathNav) Open() bool { return p.list != nil }

// Close closes the overlay without a choice.
func (p *PathNav) Close() { p.list, p.places, p.bare, p.keyed = nil, nil, nil, nil }

// OpenOverview opens the overview of every area of spec with its tabs and marks the current place. It reports
// false, and opens nothing, where spec has no area or shows the mode text, which has no place.
func (p *PathNav) OpenOverview(spec FrameSpec) bool {
	if len(spec.Areas) == 0 || spec.ModeTab != "" {
		return false
	}
	keys := p.entryKeys(spec.Areas)
	l, err := p.newList(TextPathNavOverview, len(keys) > 0)
	if err != nil {
		return false
	}
	places, bare := map[ItemID]PathChoice{}, map[string]PathChoice{}
	keyed := map[string]entryKey{}
	var items []ListItem
	var groups []ListGroup
	var current listMark
	for i, a := range spec.Areas {
		key := string(a.ID)
		if a.Window {
			a.Tabs = nil // the entry is the place itself
		}
		g := ListGroup{Key: key, Title: lookup(p.text, a.Title), Keep: len(a.Tabs) == 0}
		if keys != nil && a.Key != "" {
			g.Cells = []string{"", a.Key}
			keyed[a.Key] = entryKey{group: key}
		}
		groups = append(groups, g)
		if len(a.Tabs) == 0 {
			bare[key] = PathChoice{Area: a.ID}
			if a.ID == spec.ActiveArea {
				current = listMark{group: key, isGroup: true, ok: true}
			}
		}
		for j, t := range a.Tabs {
			id := ItemID("t" + strconv.Itoa(i) + "." + strconv.Itoa(j))
			places[id] = PathChoice{Area: a.ID, Tab: t.ID}
			cells := []string{lookup(p.text, t.Title)}
			if keys != nil {
				cells = append(cells, t.Key)
				if t.Key != "" {
					keyed[t.Key] = entryKey{item: id, group: key}
				}
			}
			items = append(items, ListItem{ID: id, Cells: cells, Group: key})
			if a.ID == spec.ActiveArea && t.ID == spec.ActiveTab && len(t.Sections) == 0 {
				current = listMark{id: id, ok: true}
			}
			// A section is an entry of its own named "Tab > Section"; the entry of the tab opens its first.
			for k, s := range t.Sections {
				sid := ItemID("s" + strconv.Itoa(i) + "." + strconv.Itoa(j) + "." + strconv.Itoa(k))
				places[sid] = PathChoice{Area: a.ID, Tab: t.ID, Section: s.ID}
				cells := []string{lookup(p.text, t.Title) + " > " + lookup(p.text, s.Title)}
				if keys != nil {
					cells = append(cells, s.Key)
					if s.Key != "" {
						keyed[s.Key] = entryKey{item: sid, group: key}
					}
				}
				items = append(items, ListItem{ID: sid, Cells: cells, Group: key})
				if a.ID == spec.ActiveArea && t.ID == spec.ActiveTab && k == sectionIndex(t, spec.ActiveSection) {
					current = listMark{id: sid, ok: true}
				}
			}
		}
	}
	l.SetGrouped(true)
	if l.SetGroups(groups) != nil || l.SetItems(items) != nil {
		return false
	}
	if current.isGroup {
		l.reselect(current)
	} else if current.ok {
		l.Select(current.id)
	}
	p.list, p.places, p.bare, p.keyed = l, places, bare, keyed
	return true
}

// OpenChoice opens the choice among the tabs of the active area and marks the active tab. It reports false
// where the area has fewer than two tabs, which the path line does not offer.
func (p *PathNav) OpenChoice(spec FrameSpec) bool {
	if spec.ModeTab != "" {
		return false
	}
	for _, a := range spec.Areas {
		if a.ID != spec.ActiveArea || len(a.Tabs) < 2 {
			continue
		}
		keys := p.entryKeys(spec.Areas)
		l, err := p.newList(a.Title, len(keys) > 0)
		if err != nil {
			return false
		}
		places := map[ItemID]PathChoice{}
		keyed := map[string]entryKey{}
		var items []ListItem
		var current ItemID
		for j, t := range a.Tabs {
			id := ItemID("t" + strconv.Itoa(j))
			places[id] = PathChoice{Area: a.ID, Tab: t.ID}
			cells := []string{lookup(p.text, t.Title)}
			if keys != nil {
				cells = append(cells, t.Key)
				if t.Key != "" {
					keyed[t.Key] = entryKey{item: id}
				}
			}
			items = append(items, ListItem{ID: id, Cells: cells})
			if t.ID == spec.ActiveTab {
				current = id
			}
		}
		if l.SetItems(items) != nil {
			return false
		}
		l.Select(current)
		p.list, p.places, p.bare, p.keyed = l, places, map[string]PathChoice{}, keyed
		return true
	}
	return false
}

// OpenSections opens the choice among the sections of the active tab and marks the active section. It
// reports false where the tab has no sections, which the path line does not offer.
func (p *PathNav) OpenSections(spec FrameSpec) bool {
	if spec.ModeTab != "" {
		return false
	}
	_, t, ok := activeSectionTab(spec)
	if !ok || len(t.Sections) == 0 {
		return false
	}
	area := spec.ActiveArea
	keyed := p.entryKeys(spec.Areas) != nil && slices.ContainsFunc(t.Sections, func(s NavSection) bool { return s.Key != "" })
	l, err := p.newList(t.Title, keyed)
	if err != nil {
		return false
	}
	places, keys := map[ItemID]PathChoice{}, map[string]entryKey{}
	var items []ListItem
	var current ItemID
	for k, s := range t.Sections {
		id := ItemID("k" + strconv.Itoa(k))
		places[id] = PathChoice{Area: area, Tab: t.ID, Section: s.ID}
		cells := []string{lookup(p.text, s.Title)}
		if keyed {
			cells = append(cells, s.Key)
			if s.Key != "" {
				keys[s.Key] = entryKey{item: id}
			}
		}
		items = append(items, ListItem{ID: id, Cells: cells})
		if k == sectionIndex(t, spec.ActiveSection) {
			current = id
		}
	}
	if l.SetItems(items) != nil {
		return false
	}
	l.Select(current)
	p.list, p.places, p.bare, p.keyed = l, places, map[string]PathChoice{}, keys
	return true
}

// OpenAreas opens the choice among the areas of spec, a flat list without their tabs with the active area
// marked, which the choice field of NavHeaderChoice opens. A choice is the area alone, which the application
// runs as the click on its tab. It reports false where spec has no area or shows the mode text.
func (p *PathNav) OpenAreas(spec FrameSpec) bool {
	if len(spec.Areas) == 0 || spec.ModeTab != "" {
		return false
	}
	keyed := p.entryKeys(spec.Areas) != nil && slices.ContainsFunc(spec.Areas, func(a Area) bool { return a.Key != "" })
	l, err := p.newList(TextPathNavOverview, keyed)
	if err != nil {
		return false
	}
	places, keys := map[ItemID]PathChoice{}, map[string]entryKey{}
	var items []ListItem
	var current ItemID
	for i, a := range spec.Areas {
		id := ItemID("a" + strconv.Itoa(i))
		places[id] = PathChoice{Area: a.ID}
		cells := []string{lookup(p.text, a.Title)}
		if keyed {
			cells = append(cells, a.Key)
			if a.Key != "" {
				keys[a.Key] = entryKey{item: id}
			}
		}
		items = append(items, ListItem{ID: id, Cells: cells})
		if a.ID == spec.ActiveArea {
			current = id
		}
	}
	if l.SetItems(items) != nil {
		return false
	}
	l.Select(current)
	p.list, p.places, p.bare, p.keyed = l, places, map[string]PathChoice{}, keys
	return true
}

// OpenClick opens the overlay for a click on a section of the path line, as the MouseResult of its target
// reports it: the overview for the area section, the choice of the tabs for a tab section, the choice of the
// sections for a section. A click on a counter of hidden tabs (Item ItemTabsMore) opens the choice of the
// areas for the tab line, the choice of the tabs for the sub-tab line and the choice of the sections for the
// section line. It reports false for any other click.
func (p *PathNav) OpenClick(spec FrameSpec, r MouseResult) bool {
	if r.Handled && r.Item == ItemTabsMore {
		switch r.Zone {
		case ZoneTabs:
			return p.OpenAreas(spec)
		case ZoneSubtabs:
			return p.OpenChoice(spec)
		case ZoneSections:
			return p.OpenSections(spec)
		}
		return false
	}
	if !r.Handled || r.Zone != ZonePath || r.Area == "" {
		return false
	}
	if r.Section != "" {
		return p.OpenSections(spec)
	}
	if r.Tab != "" {
		return p.OpenChoice(spec)
	}
	return p.OpenOverview(spec)
}

// OpenFocused opens the overlay for the enter key on the focused section of the path line: the overview for
// the area section, the choice for the tab section, the choice of the sections for the section.
func (p *PathNav) OpenFocused(spec FrameSpec) bool {
	if spec.PathFocusArea {
		return p.OpenOverview(spec)
	}
	if p.OpenSections(spec) || p.OpenChoice(spec) {
		return true
	}
	return p.OpenOverview(spec)
}

// Update handles a key while an overlay is open. choice is set where the key chose a place, which closes the
// overlay; a key for back closes it with no choice. handled is false for a key the overlay leaves to the
// application.
func (p *PathNav) Update(msg tea.KeyPressMsg) (choice PathChoice, handled bool) {
	if p.list == nil {
		return PathChoice{}, false
	}
	for _, id := range []ActionID{p.keys.Back, p.keys.Enter} {
		if p.km.Is(msg, id, InputNavigation) {
			return p.act(id)
		}
	}
	if k, ok := p.keyed[msg.Text]; ok && msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
		return p.byKey(k)
	}
	open, handled := p.list.Update(msg)
	if open != "" {
		return p.pick(open)
	}
	return PathChoice{}, handled
}

// Click handles a click on a target the overlay drew. A click on a place chooses it at once and one on an
// area with tabs folds it; a click on a key of the key line acts as the key does.
func (p *PathNav) Click(r MouseResult) (choice PathChoice, handled bool) {
	if p.list == nil || !r.Handled {
		return PathChoice{}, false
	}
	if r.Zone == ZoneOutside {
		if !p.keys.CloseOutside {
			return PathChoice{}, false
		}
		return p.act(p.keys.Back)
	}
	if r.Item == "" && r.Action != "" {
		return p.act(r.Action)
	}
	if c, ok := p.places[ItemID(r.Item)]; ok {
		p.Close()
		return c, true
	}
	if g, ok := strings.CutPrefix(r.Item, groupRef); ok {
		if c, ok := p.bare[g]; ok {
			p.Close()
			return c, true
		}
	}
	_, handled = p.list.Click(r)
	return PathChoice{}, handled
}

// act runs one key of the overlay.
func (p *PathNav) act(id ActionID) (PathChoice, bool) {
	switch {
	case id == "":
		return PathChoice{}, false
	case id == p.keys.Back:
		p.Close()
		return PathChoice{}, true
	case id == p.keys.Enter:
		if p.list.revealMark() {
			return PathChoice{}, true
		}
		// The group row of an area without tabs is the place itself.
		if g, ok := p.list.SelectedGroup(); ok {
			if c, ok := p.bare[g]; ok {
				p.Close()
				return c, true
			}
		}
	}
	open, handled := p.list.Act(id)
	if open != "" {
		return p.pick(open)
	}
	return PathChoice{}, handled
}

func (p *PathNav) pick(id ItemID) (PathChoice, bool) {
	c, ok := p.places[id]
	if ok {
		p.Close()
	}
	return c, ok
}

// Wheel scrolls the rows by the notches of the wheel as List.Wheel does.
func (p *PathNav) Wheel(steps int) {
	if p.list != nil {
		p.list.Wheel(steps)
	}
}

// CanWheel reports whether Wheel(steps) would scroll, as List.CanWheel does.
func (p *PathNav) CanWheel(steps int) bool { return p.list != nil && p.list.CanWheel(steps) }

// Overlay draws the open overlay over screen as List.Overlay does; ok is false where none is open or the room
// is too small, and the application then draws View in the workspace and Hints in the action bar.
func (p *PathNav) Overlay(styles Styles, screen string, width, height int, room Rect) (view string, targets []Target, ok bool) {
	if p.list == nil {
		return "", nil, false
	}
	return p.list.Overlay(styles, screen, width, height, room)
}

// View draws the open overlay as a list in width by height cells.
func (p *PathNav) View(styles Styles, width, height int) (string, []Target) {
	if p.list == nil {
		return "", nil
	}
	return p.list.View(styles, width, height)
}

// Hints are the keys of the open overlay for FrameSpec.Footer.
func (p *PathNav) Hints() []Hint {
	if p.list == nil {
		return nil
	}
	return p.list.Hints()
}
