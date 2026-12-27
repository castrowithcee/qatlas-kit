package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// SettingsPart is the content of a section that shows a part of its own in place of values, such as the management of
// a list. Keys.Form.Back as the answer of Update or Click leaves the settings; whatever else the part answers with it
// handles itself. Handled false leaves a key to Settings: up, left and shift+tab lead to the sections, page up and
// page down to another one, and back leaves.
//
// It may also have Input, Paste, Act, Unfolded, SetFocused and Changed as Form has them and Selected as Editor has it.
// Without Input its keys are read under InputNavigation, without Act a click on a key line gives Click the action.
// Changed true makes leaving the settings ask first; the part drops its changes itself once the settings are gone.
type SettingsPart interface {
	Update(msg tea.KeyPressMsg) (ActionID, bool)
	Click(r MouseResult) (ActionID, bool)
	Wheel(steps int)
	View(styles Styles, width, height int) (string, []Target)
	Hints() []Hint
}

// SettingsSection is a section of Settings: either Fields or a Part. With Apply its values take effect at once, as
// FormSpec.Apply says; without it they wait for a save, for what changes a system or shared data. So no section mixes
// the two.
type SettingsSection struct {
	ID SectionID
	// Title is the name of the section, TitleText a finished text of the application in its place, drawn masked.
	Title     TextID
	TitleText string
	// Lead is a sentence above the fields, and for a Part the hint of its row among the matches of a search.
	Lead TextID
	// Fields are the values; FormField.Section is not read.
	Fields []FormField
	Apply  func(field FieldID, value FormValue) []FormProblem
	Part   SettingsPart
}

// SettingsKeys are the actions of the key table Settings reads. Form are those of the fields; its PageUp and PageDown
// change the section, and its Save is needed only where a section waits for a save. Search puts the focus into the
// search. Discard and Keep are the answers of the question about unsaved changes, needed where there can be any.
type SettingsKeys struct {
	Form          FormKeys
	Search        ActionID
	Discard, Keep ActionID
}

// SettingsSpec is the content of Settings.
type SettingsSpec struct {
	// Title stands in the frame of the window; the default is TextSettingsTitle.
	Title    TextID
	Sections []SettingsSection
	Keys     SettingsKeys
}

// settingsZone is where the focus stands.
type settingsZone uint8

const (
	settingsList settingsZone = iota
	settingsSearch
	settingsBody
)

const (
	settingsSectionRef = "\x00Zs"
	settingsCloseRef   = "\x00Zx"
	// settingsBarRef leads the item of a target of the save bar, which stands below a part too.
	settingsBarRef = "\x00Zb"
	// settingsPartField leads the ID of the field that stands for a part among the matches of a search.
	settingsPartField = "section:"
)

// Settings are the settings of an application in sections with one search over all of them, in the flat look. The same
// Settings stand in a window of a WindowStack, see WindowStack.OpenSettings, or as a page through View.
type Settings struct {
	spec SettingsSpec
	keys *Keymap
	text Translator
	// form holds the fields of all sections, and for each part a list field that opens its section.
	form  *Form
	query textLine
	at    int
	zone  settingsZone
	// focused is SetFocused, and window says that the settings stand in a window.
	focused, window bool
	// row says that the last drawing showed the sections in a row above the content.
	row bool
}

// NewSettings checks spec and returns the settings with the focus on the sections. It rejects what NewForm rejects in
// the fields and keys, settings without a section, a section with both Fields and a Part or neither, a Part with
// Apply, an ID of a field that starts with "section:", and a missing key: Search always, Save, Discard and Keep where a
// change can wait for a save.
func NewSettings(spec SettingsSpec, keys *Keymap, text Translator) (*Settings, error) {
	if keys == nil || text == nil {
		return nil, errors.New("the settings need a key table and a translator")
	}
	if spec.Title == "" {
		spec.Title = TextSettingsTitle
	}
	spec.Sections = slices.Clone(spec.Sections)
	form := FormSpec{Keys: spec.Keys.Form, FieldLook: FieldsFlat}
	saving := map[SectionID]bool{}
	apply := map[FieldID]func(FieldID, FormValue) []FormProblem{}
	asks := false
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf("settings: "+format, args...)) }
	if len(spec.Sections) == 0 {
		fail("no section")
	}
	for _, s := range spec.Sections {
		form.Sections = append(form.Sections, FormSection{ID: s.ID, Title: s.Title, TitleText: s.TitleText, Lead: s.Lead})
		switch {
		case (s.Part == nil) == (len(s.Fields) == 0):
			fail("section %q holds either fields or a part", s.ID)
		case s.Part != nil && s.Apply != nil:
			fail("section %q: a part has no value to apply", s.ID)
		case s.Part != nil:
			form.Fields = append(form.Fields, FormField{ID: settingsPartField + FieldID(s.ID), Section: s.ID, Kind: FieldList,
				Label: s.Title, LabelText: s.TitleText, Hint: s.Lead, Value: FormValue{Text: text.Lookup(TextKeyOpen)}})
			_, changes := s.Part.(interface{ Changed() bool })
			asks = asks || changes
		}
		for _, f := range s.Fields {
			if strings.HasPrefix(string(f.ID), settingsPartField) {
				fail("field %q: %q leads the IDs of the sections", f.ID, settingsPartField)
			}
			f.Section = s.ID
			form.Fields = append(form.Fields, f)
			if s.Apply != nil {
				apply[f.ID] = s.Apply
			} else if f.Kind != FieldReadOnly {
				saving[s.ID] = true
			}
		}
	}
	asks = asks || len(saving) > 0
	form.Apply = func(id FieldID, v FormValue) []FormProblem {
		if f := apply[id]; f != nil {
			return f(id, v)
		}
		return nil
	}
	k := spec.Keys
	errs = append(errs, checkKeys("settings", keys, []namedKey{{"back", k.Form.Back, true}, {"search", k.Search, true},
		{"save", k.Form.Save, len(saving) > 0}, {"discard", k.Discard, asks}, {"keep", k.Keep, asks}})...)
	f, err := NewForm(form, keys, text)
	if err := errors.Join(append(errs, err)...); err != nil {
		return nil, err
	}
	f.saving = saving
	s := &Settings{spec: spec, keys: keys, text: text, form: f, focused: true}
	if asks {
		if _, err := s.question(); err != nil {
			return nil, fmt.Errorf("settings: %w", err)
		}
	}
	s.rest()
	return s, nil
}

// rest puts the focus where the settings open: on the sections, else in the only one.
func (s *Settings) rest() {
	s.query.clear()
	s.zone = settingsList
	if !s.lists() {
		s.zone = settingsBody
	}
	s.refresh()
}

// lists reports whether there are sections to choose from.
func (s *Settings) lists() bool { return len(s.spec.Sections) > 1 }

func (s *Settings) searching() bool { return len(s.needles()) > 0 }

func (s *Settings) needles() []string { return strings.Fields(strings.ToLower(s.query.String())) }

// part is the part on screen, nil while the fields of a section or the matches of a search are.
func (s *Settings) part() SettingsPart {
	if s.searching() {
		return nil
	}
	return s.spec.Sections[s.at].Part
}

// refresh hands the form what it shows and every part and the form whether they have the focus. A text typed into a
// field that lost it is confirmed.
func (s *Settings) refresh() {
	shown := &formShown{section: s.spec.Sections[s.at].ID}
	if words := s.needles(); len(words) > 0 {
		shown.hits = s.matches(words)
	}
	s.form.show(shown)
	in := s.focused && s.zone == settingsBody
	s.form.SetFocused(in && s.part() == nil)
	s.form.report(false)
	for i, sec := range s.spec.Sections {
		if p, ok := sec.Part.(interface{ SetFocused(bool) }); ok {
			p.SetFocused(in && i == s.at && !s.searching())
		}
	}
}

// matches are the fields that hold every word in their name, hint, values to choose from or the title of their section.
func (s *Settings) matches(words []string) map[FieldID]bool {
	hits := map[FieldID]bool{}
	for i := range s.form.fields {
		f := &s.form.fields[i]
		section, _ := s.form.section(f.Section)
		texts := []string{section.name(s.text), f.LabelText}
		for _, id := range []TextID{f.Label, f.Hint} {
			if id != "" {
				texts = append(texts, s.text.Lookup(id))
			}
		}
		for _, c := range f.Choices {
			texts = append(texts, c.shown(s.text))
		}
		all := strings.ToLower(strings.Join(texts, "\n"))
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(all, w) }) {
			hits[f.ID] = true
		}
	}
	return hits
}

// unmatched reports whether a search finds nothing in the section id.
func (s *Settings) unmatched(id SectionID) bool {
	return s.searching() && !slices.ContainsFunc(s.form.fields, func(f formField) bool { return f.Section == id && s.form.shown.hits[f.ID] })
}

// open shows section i without a search and gives the focus to zone.
func (s *Settings) open(i int, zone settingsZone) {
	s.query.clear()
	s.form.open, s.form.cal, s.form.capture = false, false, false
	s.at, s.zone = i, zone
	s.refresh()
}

func (s *Settings) sectionAt(id SectionID) int {
	return slices.IndexFunc(s.spec.Sections, func(sec SettingsSection) bool { return sec.ID == id })
}

// Show goes to the section id and gives it the focus, for an action or a command that leads there; false for an unknown
// one. The application calls it before WindowStack.OpenSettings or while the settings are open.
func (s *Settings) Show(id SectionID) bool {
	i := s.sectionAt(id)
	if i < 0 {
		return false
	}
	s.open(i, settingsBody)
	return true
}

// Section is the section chosen last. A search leaves it as it is.
func (s *Settings) Section() SectionID { return s.spec.Sections[s.at].ID }

// Focused is the ID of the field with the focus, empty where none has it.
func (s *Settings) Focused() FieldID {
	if s.zone != settingsBody || s.part() != nil || s.form.onButton() {
		return ""
	}
	return s.form.Focused()
}

// SetFocused says whether a page has the focus, as Form.SetFocused does. The default is true. A window takes the focus
// and leaves the settings without it when it closes, so a page of the same Settings sets it again.
func (s *Settings) SetFocused(on bool) {
	if s.focused != on {
		s.focused = on
		s.refresh()
	}
}

// SetTranslator replaces the translator, for a change of the language while the settings are open. Focus, search and
// inputs stay. A Part gets its language from the application.
func (s *Settings) SetTranslator(text Translator) {
	s.text = text
	s.form.SetTranslator(text)
	for i := range s.form.fields {
		if f := &s.form.fields[i]; strings.HasPrefix(string(f.ID), settingsPartField) {
			f.set(FormValue{Text: text.Lookup(TextKeyOpen)})
			f.inForce()
		}
	}
	if s.searching() {
		s.refresh()
	}
}

// Values are the values of every field, as Form.Values gives them. Those of a section with Apply are the ones shown,
// also one Apply refused.
func (s *Settings) Values() map[FieldID]FormValue {
	out := s.form.Values()
	for id := range out {
		if strings.HasPrefix(string(id), settingsPartField) {
			delete(out, id)
		}
	}
	return out
}

// SetValue gives a field a new value as Form.SetValue does: in a section with Apply it is the one in force, in another
// a change until MarkSaved.
func (s *Settings) SetValue(id FieldID, v FormValue) error { return s.form.SetValue(id, v) }

// SetStatus and SetWarnings are those of Form.
func (s *Settings) SetStatus(id FieldID, status FormStatus) error {
	return s.form.SetStatus(id, status)
}

// SetWarnings replaces all warnings, see Form.SetWarnings.
func (s *Settings) SetWarnings(warnings []FormWarning) { s.form.SetWarnings(warnings) }

// TakePathLoad and SetPath serve the path fields as those of Form do.
func (s *Settings) TakePathLoad() (PathLoad, bool) { return s.form.TakePathLoad() }

// SetPath answers a PathLoad, see Form.SetPath.
func (s *Settings) SetPath(r PathResult) bool { return s.form.SetPath(r) }

// SecretBytes and WipeSecrets are those of Form.
func (s *Settings) SecretBytes(id FieldID) []byte { return s.form.SecretBytes(id) }

// WipeSecrets overwrites the typed secrets, see Form.WipeSecrets.
func (s *Settings) WipeSecrets() { s.form.WipeSecrets() }

// Changed reports whether a value waits for a save or a Part says so.
func (s *Settings) Changed() bool {
	return s.form.Changed() || slices.ContainsFunc(s.spec.Sections, func(sec SettingsSection) bool {
		p, ok := sec.Part.(interface{ Changed() bool })
		return ok && p.Changed()
	})
}

// MarkSaved says that the save Update or Click reported succeeded, as Form.MarkSaved does.
func (s *Settings) MarkSaved() { s.form.MarkSaved() }

// SetProblems shows the problems of a refused save, as Form.SetProblems does, in the section of the first one. Those of
// a value Apply refused stay.
func (s *Settings) SetProblems(problems []FormProblem) {
	before := s.form.problems
	s.form.SetProblems(problems)
	for id, p := range before {
		if i := s.form.index(id); !s.form.saves(i) && len(s.form.problems[id]) == 0 {
			s.form.problems[id] = p
		}
	}
	if len(s.form.other) > 0 && s.part() != nil {
		s.form.nextChange() // it stands above the fields, so a section with fields has to be on screen
	}
	s.follow()
}

// follow shows the section the form gave the focus to where that is not on screen.
func (s *Settings) follow() {
	f := s.form
	if f.focus < 0 || !f.hides(f.focus) {
		return
	}
	s.query.clear()
	s.at, s.zone = s.sectionAt(f.fields[f.focus].Section), settingsBody
	s.refresh()
}

// Input is the input focus the settings read keys in: text in the search and in a field that is typed into.
func (s *Settings) Input() InputFocus {
	switch {
	case s.zone == settingsSearch:
		return InputText
	case s.zone == settingsList:
		return InputNavigation
	case s.part() == nil:
		return s.form.Input()
	}
	if p, ok := s.part().(interface{ Input() InputFocus }); ok {
		return p.Input()
	}
	return InputNavigation
}

// Unfolded reports whether a list of values or a calendar is open; the application then hands Click every click, as
// Form.Unfolded says.
func (s *Settings) Unfolded() bool {
	if s.part() == nil {
		return s.form.Unfolded()
	}
	p, ok := s.part().(interface{ Unfolded() bool })
	return ok && p.Unfolded()
}

// Selected reports whether the Part on screen has a selection the copy key takes.
func (s *Settings) Selected() bool {
	p, ok := s.part().(interface{ Selected() bool })
	return ok && s.zone == settingsBody && p.Selected()
}

// Paste puts pasted text into the search or the field with the focus.
func (s *Settings) Paste(text string) bool {
	switch {
	case s.zone == settingsSearch:
		if !s.query.insert(text) {
			return false
		}
		s.refresh()
		return true
	case s.zone == settingsList:
		return false
	case s.part() == nil:
		return s.form.Paste(text)
	}
	p, ok := s.part().(interface{ Paste(string) bool })
	return ok && p.Paste(text)
}

// Wheel scrolls the content, whatever has the focus.
func (s *Settings) Wheel(steps int) {
	if p := s.part(); p != nil {
		p.Wheel(steps)
		return
	}
	s.form.Wheel(steps)
}

// Update handles a key. act is Keys.Form.Save where the values of the sections without Apply are to be saved, which the
// application answers with MarkSaved or SetProblems, Keys.Form.Enter on a list field, whose editor it opens (Focused
// names the field), and Keys.Form.Back where the person leaves: handled is then false, and a page asks with
// WindowStack.LeaveSettings, which a window does itself. Back closes an open list first, then clears the search. Up above
// the search is left to the application.
func (s *Settings) Update(msg tea.KeyPressMsg) (act ActionID, handled bool) {
	focus, k := s.Input(), s.spec.Keys.Form
	if p := s.part(); p != nil && s.zone == settingsBody {
		if s.keys.Is(msg, s.spec.Keys.Search, focus) && !s.Unfolded() {
			return s.Act(s.spec.Keys.Search)
		}
		act, handled := p.Update(msg)
		var id ActionID
		for _, left := range []ActionID{k.Back, k.Up, k.Left, k.Prev, k.PageUp, k.PageDown, k.Save} {
			if id == "" && s.keys.Is(msg, left, focus) {
				id = left
			}
		}
		return s.leftBy(id, act, handled)
	}
	if focus == InputKeyCapture {
		return s.fromForm(s.form.Update(msg))
	}
	// The keys of editing come before the actions that share them, as in every search.
	if s.zone == settingsSearch && (isDesktopKey(KeyName(msg)) || s.query.takesEnd(msg)) {
		if s.edit(msg) {
			return "", true
		}
	}
	for _, id := range []ActionID{k.Back, s.spec.Keys.Search, k.Save, k.PageUp, k.PageDown, k.Next, k.Prev, k.Up, k.Down, k.Left, k.Right,
		k.First, k.Last, k.Enter, k.Toggle} {
		// Left and right move the cursor of the search.
		if s.keys.Is(msg, id, focus) && !(s.zone == settingsSearch && (id == k.Left || id == k.Right || id == k.Toggle)) {
			return s.Act(id)
		}
	}
	if s.zone == settingsSearch {
		return "", s.edit(msg)
	}
	if s.zone == settingsList {
		return "", false
	}
	return s.fromForm(s.form.Update(msg))
}

// edit applies a key to the text of the search.
func (s *Settings) edit(msg tea.KeyPressMsg) bool {
	handled, changed := s.query.edit(msg, false, s.keys)
	if changed {
		s.refresh()
	}
	return handled
}

// Act runs one of the keys as its press does, for a click or a command that stands for it, and reports as Update does.
func (s *Settings) Act(id ActionID) (act ActionID, handled bool) {
	if id == "" {
		return "", false
	}
	k := s.spec.Keys.Form
	if p := s.part(); p != nil && s.zone == settingsBody && id != s.spec.Keys.Search {
		run := func(id ActionID) (ActionID, bool) { return p.Click(MouseResult{Action: id, Handled: true}) }
		if a, ok := p.(interface {
			Act(ActionID) (ActionID, bool)
		}); ok {
			run = a.Act
		}
		act, handled := run(id)
		return s.leftBy(id, act, handled)
	}
	if s.zone == settingsBody && s.form.Unfolded() {
		return s.fromForm(s.form.Act(id))
	}
	switch id {
	case k.Back:
		return s.back()
	case s.spec.Keys.Search:
		s.query.move(len(s.query.runes))
		s.zone = settingsSearch
		s.refresh()
		return "", true
	case k.Save:
		return s.save()
	case k.PageUp, k.PageDown:
		return "", s.stepSection(id == k.PageDown)
	}
	switch s.zone {
	case settingsSearch:
		switch id {
		case k.Down, k.Enter, k.Next:
			s.fromSearch(id == k.Enter)
			return "", true
		case k.Prev:
			s.enterBody(false)
			return "", true
		}
		return "", false
	case settingsList:
		return "", s.actList(id)
	}
	switch id {
	case k.Next, k.Prev:
		if id == k.Prev || !s.form.completes() {
			by := 1
			if id == k.Prev {
				by = -1
			}
			stops, at := s.form.tabStops()
			if to := at + by; to < 0 || to >= len(stops) {
				s.leaveBody(by > 0)
			} else {
				s.form.stopAt(stops[to])
				s.form.report(false)
			}
			return "", true
		}
	case k.Up:
		act, handled := s.fromForm(s.form.Act(id))
		if act == "" && !handled {
			s.leaveBody(false)
		}
		return act, true
	}
	return s.fromForm(s.form.Act(id))
}

// actList runs a key while the sections have the focus.
func (s *Settings) actList(id ActionID) bool {
	k := s.spec.Keys.Form
	by := 0
	switch id {
	case k.Up, k.Left:
		if id == k.Up && (s.row || s.at == 0) {
			s.zone = settingsSearch
			s.refresh()
			return true
		}
		if s.row == (id == k.Left) {
			by = -1
		}
	case k.Down, k.Right:
		// The content stands beside the list and below the row.
		if s.row == (id == k.Down) {
			s.enterBody(true)
			return true
		}
		by = 1
	case k.First:
		by = -s.at
	case k.Last:
		by = len(s.spec.Sections) - 1 - s.at
	case k.Enter, k.Toggle, k.Next:
		s.enterBody(true)
		return true
	case k.Prev:
		s.zone = settingsSearch
		s.refresh()
		return true
	default:
		return false
	}
	s.open(max(min(s.at+by, len(s.spec.Sections)-1), 0), settingsList)
	return true
}

// stepSection goes to the next or the previous section and stops at the ends. Matches of a search have no pages.
func (s *Settings) stepSection(down bool) bool {
	if !s.lists() {
		return false
	}
	if s.searching() {
		return true
	}
	to, zone := s.at-1, s.zone
	if down {
		to = s.at + 1
	}
	if zone == settingsSearch {
		zone = settingsList
	}
	if to >= 0 && to < len(s.spec.Sections) {
		s.open(to, zone)
	}
	return true
}

// fromSearch leaves the search downwards: to the matches, else to the sections, or past them for enter.
func (s *Settings) fromSearch(past bool) {
	if s.searching() || past || !s.lists() {
		s.enterBody(true)
		return
	}
	s.zone = settingsList
	s.refresh()
}

// leaveBody gives the focus to what stands before the content, or with next to the search, where tab starts anew.
func (s *Settings) leaveBody(next bool) {
	s.zone = settingsList
	if next || s.searching() || !s.lists() {
		s.zone = settingsSearch
	}
	s.refresh()
}

// enterBody gives the focus to the content, its first stop or its last one. A search without a match has none.
func (s *Settings) enterBody(first bool) {
	if s.searching() && len(s.form.shown.hits) == 0 {
		return
	}
	s.zone = settingsBody
	if stops, _ := s.form.tabStops(); s.part() == nil && len(stops) > 0 {
		at := stops[0]
		if !first {
			at = stops[len(stops)-1]
		}
		s.form.stopAt(at)
	}
	s.refresh()
}

// back clears the search, and without one leaves.
func (s *Settings) back() (ActionID, bool) {
	if len(s.query.runes) == 0 {
		return s.leave()
	}
	s.query.clear()
	if f := s.form; s.zone == settingsBody && f.focus >= 0 {
		s.at = s.sectionAt(f.fields[f.focus].Section)
	}
	s.refresh()
	return "", true
}

// leave asks the application to leave, unless a text typed last was refused only now, so its problem is seen.
func (s *Settings) leave() (ActionID, bool) {
	if !s.form.report(true) {
		return "", true
	}
	return s.spec.Keys.Form.Back, false
}

// leftBy goes on where a part answered a key with act or left the key of id to the settings.
func (s *Settings) leftBy(id, act ActionID, handled bool) (ActionID, bool) {
	k := s.spec.Keys.Form
	switch {
	case act == k.Back:
		return s.leave()
	case handled || act != "":
		return "", true
	}
	switch id {
	case k.Back:
		return s.leave()
	case k.Up, k.Left, k.Prev:
		s.leaveBody(false)
	case k.PageUp, k.PageDown:
		s.stepSection(id == k.PageDown)
	case k.Save:
		return s.save()
	default:
		return "", false
	}
	return "", true
}

// save checks the fields that wait for a save, also those out of sight, and reports the save key.
func (s *Settings) save() (ActionID, bool) {
	if id := s.spec.Keys.Form.Save; id != "" && (s.form.focus >= 0 || s.form.nextChange()) {
		return s.fromForm(s.form.Act(id))
	}
	return "", false
}

// fromForm goes on after the form took a key or a click.
func (s *Settings) fromForm(act ActionID, handled bool) (ActionID, bool) {
	s.follow()
	k := s.spec.Keys.Form
	if act == k.Back && act != "" {
		return s.leave() // the discard button
	}
	if act == k.Enter && act != "" {
		if id, ok := strings.CutPrefix(string(s.form.Focused()), settingsPartField); ok {
			s.open(s.sectionAt(SectionID(id)), settingsBody)
			return "", true
		}
	}
	return act, handled
}

// Click handles a click on a target the settings drew and reports as Update does. A click on the close sign or beside
// the window leaves, also during a search.
func (s *Settings) Click(r MouseResult) (act ActionID, handled bool) {
	if s.Unfolded() || !r.Handled {
		return s.clickBody(r)
	}
	if r.Zone == ZoneOutside || r.Item == settingsCloseRef {
		return s.leave()
	}
	if id, ok := strings.CutPrefix(r.Item, settingsSectionRef); ok {
		s.open(max(s.sectionAt(SectionID(id)), 0), settingsList)
		return "", true
	}
	if item, ok := strings.CutPrefix(r.Item, settingsBarRef); ok {
		r.Item = item
		return s.fromForm(s.form.Click(r))
	}
	if id, ok := strings.CutPrefix(r.Item, formSectionRef); ok && s.searching() {
		s.open(max(s.sectionAt(SectionID(id)), 0), settingsBody)
		return "", true
	}
	if r.Item == "" && r.Action != "" {
		if act, handled = s.Act(r.Action); act != "" || handled || s.part() == nil {
			return act, handled
		}
	}
	return s.clickBody(r)
}

// clickBody hands a click to the content, which then has the focus where it took it.
func (s *Settings) clickBody(r MouseResult) (act ActionID, handled bool) {
	p := s.part()
	if p == nil {
		act, handled = s.form.Click(r)
	} else {
		act, handled = p.Click(r)
	}
	if (act != "" || handled) && s.zone != settingsBody {
		s.zone = settingsBody
		s.refresh()
	}
	if p != nil {
		return s.leftBy("", act, handled)
	}
	return s.fromForm(act, handled)
}

// Hints are the keys that act now, for FrameSpec.Footer; the window shows them itself.
func (s *Settings) Hints() []Hint {
	k := s.spec.Keys.Form
	up, down := Hint{Action: k.Up, Label: TextKeyUp, Kind: HintNavigation}, Hint{Action: k.Down, Label: TextKeyDown, Kind: HintNavigation}
	var hints []Hint
	switch {
	case s.zone == settingsSearch:
		hints = []Hint{{Action: k.Enter, Label: TextKeyChoose}, down}
	case s.zone == settingsList:
		hints = []Hint{{Action: k.Enter, Label: TextKeyOpen}, up, down}
	case s.part() != nil:
		hints = s.part().Hints()
	default:
		hints = s.form.Hints()
	}
	if s.Input() == InputKeyCapture || s.Unfolded() {
		return hints
	}
	hints = slices.Clone(hints)
	if s.zone != settingsSearch {
		hints = append(hints, Hint{Action: s.spec.Keys.Search, Label: TextKeySearch})
	}
	if s.zone == settingsBody && s.lists() && !s.searching() {
		hints = append(hints, Hint{Action: k.PageUp, Label: TextSettingsSectionBefore, Kind: HintNavigation},
			Hint{Action: k.PageDown, Label: TextSettingsSectionNext, Kind: HintNavigation})
	}
	if !slices.ContainsFunc(hints, func(h Hint) bool { return h.Action == k.Back }) {
		label := TextKeyBack
		switch {
		case len(s.query.runes) > 0:
			label = TextSettingsClear
		case s.window:
			label = TextHelpClose
		}
		hints = append(hints, Hint{Action: k.Back, Label: label, Kind: HintAlways})
	}
	return hints
}

// completes reports whether tab takes a marked entry of the focused field before it goes on.
func (f *Form) completes() bool {
	marked := f.markedOffer()
	return f.canComplete() || marked != nil && !marked.offerHeld()
}

// nothingFound is the text in place of the matches of a search without any.
func (s *Settings) nothingFound(styles Styles, width int) []string {
	text := s.text.Lookup(TextSettingsNoMatch, strings.TrimSpace(s.query.String()), s.keys.Label(s.spec.Keys.Form.Back))
	var lines []string
	for _, l := range wrapWords(Escape(text), max(width-1, 1)) {
		lines = append(lines, styles.Render(StyleHint, l))
	}
	return lines
}
