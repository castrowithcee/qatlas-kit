package main

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// The program's own fields among those of package uiprefs.
const (
	fieldUsageAl tui.FieldID = "usage.align"
	fieldSymbols tui.FieldID = "symbols"
	fieldLook    tui.FieldID = "look"
	fieldForm    tui.FieldID = "settings.form"

	// The values of the section that is saved; they are invented and change nothing outside the program.
	fieldJournal   tui.FieldID = "shared.journal"
	fieldKeep      tui.FieldID = "shared.keep"
	fieldReminders tui.FieldID = "shared.reminders"
)

// The sections of the settings beside those of package uiprefs.
const (
	sectionSources tui.SectionID = "demo.sources"
	sectionShared  tui.SectionID = "demo.shared"
)

// settingsArea is the entry of the navigation that opens the settings.
const settingsArea tui.AreaID = "settings"

// goSettings are the direct targets: the action that leads to each section.
var goSettings = []struct {
	action  tui.ActionID
	section tui.SectionID
	command string
	name    tui.TextID
}{
	{actGoLook, uiprefs.SectionLook, "settings appearance", textGoLook},
	{actGoGeneral, uiprefs.SectionGeneral, "settings general", textGoGeneral},
	{actGoKeys, uiprefs.SectionKeys, "settings keys", textGoKeys},
	{actGoSources, sectionSources, "settings sources", textGoSources},
	{actGoShared, sectionShared, "settings shared", textGoShared},
}

const (
	textSectionSources    tui.TextID = "demo.settings.sources"
	textSectionShared     tui.TextID = "demo.settings.shared"
	textSharedLead        tui.TextID = "demo.settings.shared.lead"
	textSharedSaved       tui.TextID = "demo.settings.shared.saved"
	textSharedJournal     tui.TextID = "demo.shared.journal"
	textSharedKeep        tui.TextID = "demo.shared.keep"
	textSharedReminders   tui.TextID = "demo.shared.reminders"
	textKeepMonth         tui.TextID = "demo.shared.keep.month"
	textKeepYear          tui.TextID = "demo.shared.keep.year"
	textSettingForm       tui.TextID = "demo.setting.form"
	textSettingFormHint   tui.TextID = "demo.setting.form.hint"
	textFormWindow        tui.TextID = "demo.form.window"
	textFormPage          tui.TextID = "demo.form.page"
	textGoLook            tui.TextID = "demo.go.look"
	textGoGeneral         tui.TextID = "demo.go.general"
	textGoKeys            tui.TextID = "demo.go.keys"
	textGoSources         tui.TextID = "demo.go.sources"
	textGoShared          tui.TextID = "demo.go.shared"
	textSettingsLeave     tui.TextID = "demo.settings.leave"
	textSettingUsageAlign tui.TextID = "demo.setting.usagealign"
	textSettingLook       tui.TextID = "demo.setting.look"
	textLookFlat          tui.TextID = "demo.look.flat"
	textLookFramed        tui.TextID = "demo.look.framed"

	textSettingUsageAlignHint tui.TextID = "demo.setting.usagealign.hint"
	textSettingSymbolsHint    tui.TextID = "demo.setting.symbols.hint"
	textSettingLookHint       tui.TextID = "demo.setting.look.hint"
)

func settingsCatalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			textSectionSources:    "Snippet sources",
			textSectionShared:     "Shared garden data",
			textSharedLead:        "Invented values of a shared system. They wait for Save.",
			textSharedSaved:       "shared values saved (in this program only)",
			textSharedJournal:     "journal address",
			textSharedKeep:        "keep entries",
			textSharedReminders:   "remind the team",
			textKeepMonth:         "30 days",
			textKeepYear:          "one year",
			textSettingForm:       "settings form",
			textSettingFormHint:   "Settings in a window over the page or as a page of their own.",
			textFormWindow:        "window",
			textFormPage:          "page",
			textGoLook:            "Settings › Appearance",
			textGoGeneral:         "Settings › General",
			textGoKeys:            "Settings › Keys",
			textGoSources:         "Settings › Snippet sources",
			textGoShared:          "Settings › Shared garden data",
			textSettingsLeave:     "Leave without saving?",
			textSettingUsageAlign: "usage side",
			textSettingLook:       "appearance",
			textLookFlat:          "flat",
			textLookFramed:        "framed",

			textSettingUsageAlignHint: "The side of the top line the usage values stand at.",
			textSettingSymbolsHint:    "The drawings the icons come from, where the terminal shows them as pictures or text symbols.",
			textSettingLookHint:       "Flat draws fields, settings and searches without frames. Framed is the look before, to compare.",
		},
		i18n.German: {
			textSectionSources:    "Snippet-Quellen",
			textSectionShared:     "Gemeinsame Gartendaten",
			textSharedLead:        "Erfundene Werte eines gemeinsamen Systems. Sie warten auf Speichern.",
			textSharedSaved:       "gemeinsame Werte gespeichert (nur in diesem Programm)",
			textSharedJournal:     "Adresse des Tagebuchs",
			textSharedKeep:        "Einträge aufbewahren",
			textSharedReminders:   "Team erinnern",
			textKeepMonth:         "30 Tage",
			textKeepYear:          "ein Jahr",
			textSettingForm:       "Form der Einstellungen",
			textSettingFormHint:   "Einstellungen im Fenster über der Seite oder als eigene Seite.",
			textFormWindow:        "Fenster",
			textFormPage:          "Seite",
			textGoLook:            "Einstellungen › Aussehen",
			textGoGeneral:         "Einstellungen › Allgemein",
			textGoKeys:            "Einstellungen › Tasten",
			textGoSources:         "Einstellungen › Snippet-Quellen",
			textGoShared:          "Einstellungen › Gemeinsame Gartendaten",
			textSettingsLeave:     "Ohne Speichern verlassen?",
			textSettingUsageAlign: "Seite der Auslastungszeile",
			textSettingLook:       "Aussehen",
			textLookFlat:          "flach",
			textLookFramed:        "umrahmt",

			textSettingUsageAlignHint: "Die Seite der oberen Zeile, an der die Auslastungswerte stehen.",
			textSettingSymbolsHint:    "Die Zeichnungen der Icons, wo das Terminal sie als Bild oder Schriftzeichen zeigt.",
			textSettingLookHint:       "Flach zeichnet Felder, Einstellungen und Suchen ohne Rahmen. Umrahmt ist das bisherige Aussehen zum Vergleich.",
		},
	}
}

// settings makes the preferences of the program the fields of package uiprefs.
func (m *model) settings() uiprefs.Settings {
	s := uiprefs.Settings{Schema: schema()}
	s.Schema.Themes, s.Schema.Keys = m.themes.Names(), m.keys
	for _, g := range m.groups {
		s.Areas = append(s.Areas, g.area)
		s.Schema.Areas = append(s.Schema.Areas, string(g.area.ID))
	}
	return s
}

// settingSections are the sections of uiprefs with the program's own fields among them: the look and the form of the
// settings behind the theme, the usage side behind the usage line and the symbol set behind the pictures.
func (m *model) settingSections() ([]tui.SettingsSection, error) {
	sections, err := m.settings().Sections(m.prefs, m.applySetting)
	if err != nil {
		return nil, err
	}
	insert := func(after tui.FieldID, add ...tui.FormField) {
		for i := range sections {
			if at := slices.IndexFunc(sections[i].Fields, func(f tui.FormField) bool { return f.ID == after }); at >= 0 {
				sections[i].Fields = slices.Insert(sections[i].Fields, at+1, add...)
			}
		}
	}
	choice := func(id tui.FieldID, label, hint tui.TextID, value tui.ChoiceID, choices ...tui.Choice) tui.FormField {
		return tui.FormField{ID: id, Kind: tui.FieldChoice, Label: label, Hint: hint, Value: tui.FormValue{Choice: value}, Choices: choices}
	}
	side := tui.ChoiceID("right")
	if m.usageAlign == tui.UsageLeft {
		side = "left"
	}
	insert(uiprefs.FieldUsageLine, choice(fieldUsageAl, textSettingUsageAlign, textSettingUsageAlignHint, side,
		tui.Choice{ID: "left", Label: textUsageLeft}, tui.Choice{ID: "right", Label: textUsageRight}))
	var symbols []tui.Choice
	for i, name := range symbolSetNames {
		symbols = append(symbols, tui.Choice{ID: tui.ChoiceID(strconv.Itoa(i)), Label: name})
	}
	insert(uiprefs.FieldPictures, choice(fieldSymbols, textSettingSymbols, textSettingSymbolsHint,
		tui.ChoiceID(strconv.Itoa(int(m.symbols))), symbols...))
	look := tui.ChoiceID("flat")
	if m.keys.Look() == tui.FieldsFramed {
		look = "framed"
	}
	form := tui.ChoiceID("window")
	if m.settingsPage {
		form = "page"
	}
	insert(uiprefs.FieldTheme,
		choice(fieldLook, textSettingLook, textSettingLookHint, look, tui.Choice{ID: "flat", Label: textLookFlat}, tui.Choice{ID: "framed", Label: textLookFramed}),
		choice(fieldForm, textSettingForm, textSettingFormHint, form, tui.Choice{ID: "window", Label: textFormWindow}, tui.Choice{ID: "page", Label: textFormPage}))
	return sections, nil
}

// settingFields are the fields of settingSections.
func (m *model) settingFields() ([]tui.FormField, error) {
	sections, err := m.settingSections()
	var fields []tui.FormField
	for _, s := range sections {
		fields = append(fields, s.Fields...)
	}
	return fields, err
}

// sharedSection is the section that is saved: values that a real program would write to a system.
func sharedSection() tui.SettingsSection {
	return tui.SettingsSection{ID: sectionShared, Title: textSectionShared, Lead: textSharedLead, Fields: []tui.FormField{
		{ID: fieldJournal, Kind: tui.FieldText, Label: textSharedJournal, Value: tui.FormValue{Text: "journal.example.invalid"}},
		{ID: fieldKeep, Kind: tui.FieldChoice, Label: textSharedKeep, Value: tui.FormValue{Choice: "month"},
			Choices: []tui.Choice{{ID: "month", Label: textKeepMonth}, {ID: "year", Label: textKeepYear}}},
		{ID: fieldReminders, Kind: tui.FieldChoice, Label: textSharedReminders, Value: tui.FormValue{Choice: "on"},
			Choices: []tui.Choice{{ID: "on", Label: tui.TextValueOn}, {ID: "off", Label: tui.TextValueOff}}},
	}}
}

// settingsBlocks makes the settings once, with the page of them as the block of the area. Every value outside the
// shared section takes effect at once. After a change of the language the settings keep their focus and inputs.
func settingsBlocks(m *model) (map[tui.TabID]block, error) {
	if m.settingsView != nil {
		m.settingsView.SetTranslator(m.text)
		m.sourcesPart.reset() // the panel holds the texts of the language before
	} else {
		sections, err := m.settingSections()
		if err != nil {
			return nil, err
		}
		m.settingsInForce = map[tui.FieldID]tui.FormValue{}
		for _, s := range sections {
			for _, f := range s.Fields {
				m.settingsInForce[f.ID] = f.Value
			}
		}
		m.sourcesPart = &snippetsPart{m: m}
		sections = append(sections, tui.SettingsSection{ID: sectionSources, Title: textSectionSources, Part: m.sourcesPart},
			sharedSection())
		if m.settingsView, err = tui.NewSettings(tui.SettingsSpec{Sections: sections,
			Keys: tui.SettingsKeys{Form: formKeys(), Search: actSearch, Discard: actYes, Keep: actNo}},
			m.tabKeys(settingsArea, "page"), m.text); err != nil {
			return nil, err
		}
	}
	return map[tui.TabID]block{"page": &settingsBlock{m}}, nil
}

// syncSettings shows the values a key or a command changed. It runs at every drawing and touches no other field, so
// a refused input stays.
func (m *model) syncSettings() {
	fields, err := m.settingFields()
	if err != nil {
		return
	}
	for _, f := range fields {
		if was, ok := m.settingsInForce[f.ID]; ok && (was.Choice != f.Value.Choice || was.Text != f.Value.Text) {
			m.settingsInForce[f.ID] = f.Value
			_ = m.settingsView.SetValue(f.ID, f.Value)
		}
	}
}

// windowEntry reports whether the area id is the entry that opens the settings in a window.
func (m *model) windowEntry(id tui.AreaID) bool { return id == settingsArea && !m.settingsPage }

// openSettings opens the settings in their window; an open one stays.
func (m *model) openSettings() {
	m.settingsWindow = m.windows.OpenSettings(m.settingsView, func(act tui.ActionID) tea.Cmd {
		switch act {
		case actBack:
			m.settingsOpen = false
		case tui.ActionSave:
			m.saveShared()
		case actInfo:
			m.openExplanation()
		}
		return nil
	})
	m.settingsOpen = true
}

// goSettings shows the section, in the window or on the page.
func (m *model) goSettings(section tui.SectionID) {
	m.settingsView.Show(section)
	if !m.settingsPage {
		m.openSettings()
		return
	}
	m.openArea(settingsArea)
	if m.area == settingsArea {
		m.settingsView.SetFocused(true)
		m.zone = tui.ZoneForm
	}
}

// switchSettings turns the window into the page or back, at the same section. Values that wait for a save stay.
func (m *model) switchSettings(page bool) {
	if page == m.settingsPage {
		return
	}
	section := m.settingsView.Section()
	m.settingsPage = page
	if page {
		if m.settingsOpen {
			m.settingsWindow.Close()
			m.settingsOpen = false
		}
		m.behind = m.area
		m.area = settingsArea
		m.settingsView.SetFocused(true)
		m.settingsView.Show(section)
		m.zone = tui.ZoneForm
	} else {
		m.area = m.behind
		if m.area == "" || m.area == settingsArea {
			m.area = m.groups[0].area.ID
		}
		m.zone = m.top()
		m.settingsView.Show(section)
		m.openSettings()
	}
}

// saveShared stands for writing the values to a system; the program keeps them in memory only.
func (m *model) saveShared() {
	m.settingsView.MarkSaved()
	m.say(tui.MessageStatus, m.text.Lookup(textSharedSaved))
}

// settingsBlock is the settings as the page of their area.
type settingsBlock struct{ m *model }

func (b *settingsBlock) zones() []tui.FocusZone { return []tui.FocusZone{tui.ZoneForm} }
func (b *settingsBlock) unfolded() bool         { return b.m.settingsView.Unfolded() }

func (b *settingsBlock) focus(zone tui.FocusZone) { b.m.settingsView.SetFocused(zone == tui.ZoneForm) }

func (b *settingsBlock) input(tui.FocusZone) tui.InputFocus { return b.m.settingsView.Input() }

func (b *settingsBlock) draw(m *model, room tui.Rect) ([]string, []tui.Target) {
	view, targets := m.settingsView.View(m.styles, room.Width, room.Height)
	for i := range targets {
		targets[i].Zone = tui.ZoneForm
	}
	return strings.Split(view, "\n"), targets
}

// took goes on after the settings answered a key or a click, and reports whether it is used up.
func (b *settingsBlock) took(act tui.ActionID, handled bool) bool {
	m := b.m
	switch {
	case act == tui.ActionSave:
		m.saveShared()
	case act == actInfo:
		m.openExplanation()
	case act == actBack && !handled:
		m.windows.LeaveSettings(m.settingsView, func() tea.Cmd {
			m.zone = tui.StepZoneLevel(m.zones(), m.zone, -1)
			return nil
		})
	default:
		return handled || act != ""
	}
	return true
}

func (b *settingsBlock) key(m *model, msg tea.KeyPressMsg) bool {
	return b.took(m.settingsView.Update(msg))
}

func (b *settingsBlock) click(m *model, res tui.MouseResult) { b.took(m.settingsView.Click(res)) }

func (b *settingsBlock) act(m *model, action tui.ActionID) bool {
	return m.zone == tui.ZoneForm && b.took(m.settingsView.Act(action))
}

func (b *settingsBlock) wheel(res tui.MouseResult) { b.m.settingsView.Wheel(res.WheelSteps) }
func (b *settingsBlock) paste(text string)         { b.m.settingsView.Paste(text) }
func (b *settingsBlock) hints(tui.FocusZone) []tui.Hint {
	return b.m.settingsView.Hints()
}

// symbolsOf is the symbol set a choice of the field names; an unknown value keeps the set in force.
func (m *model) symbolsOf(v tui.FormValue) tui.SymbolSet {
	if n, err := strconv.Atoi(string(v.Choice)); err == nil && n >= 0 && n < len(symbolSetNames) {
		return tui.SymbolSet(n)
	}
	return m.symbols
}

// applySetting puts one value of a settings form in force; the program keeps it in memory only.
func (m *model) applySetting(id tui.FieldID, v tui.FormValue) []tui.FormProblem {
	if id == fieldForm {
		page := v.Choice == "page"
		// The window must not close while it handles the key that chose this, see model.Update.
		m.switchTo = &page
		m.changed(textSettingForm, m.text.Lookup(settingsFormText(page)))
		return nil
	}
	next, problems := m.settings().TakeOne(m.prefs, id, v, m.text)
	if len(problems) > 0 {
		m.toast = tui.Toast{} // it names an earlier change
		return problems
	}
	switch id {
	case uiprefs.FieldTheme:
		m.setTheme(next.Theme)
	case fieldLook:
		look := tui.FieldsFlat
		if v.Choice == "framed" {
			look = tui.FieldsFramed
		}
		m.setLook(look)
	case uiprefs.FieldLanguage:
		m.setLanguage(next.Language)
	case uiprefs.FieldStart:
		m.prefs.Start = next.Start
		m.changed(tui.TextSettingStart, next.Start)
	case uiprefs.FieldNavigation:
		m.setNavigation(next.Navigation)
	case uiprefs.FieldIcons:
		m.setIcons(next.Icons)
	case uiprefs.FieldPictures:
		m.setPictures(next.Pictures)
	case fieldSymbols:
		m.setSymbols(m.symbolsOf(v))
	case uiprefs.FieldMouse:
		m.setMouse(next.MouseEnabled)
	case uiprefs.FieldRightClick:
		m.setRightClick(next.RightClick)
	case uiprefs.FieldUsageLine:
		m.setUsage(next.UsageLine)
	case fieldUsageAl:
		m.setUsageAlign(usageSide(v))
	case uiprefs.FieldStatusBar:
		m.setStatusBar(next.StatusBar)
	case uiprefs.FieldFooter:
		m.setFooterRows(next.FooterRows)
	default:
		return m.setKey(id, next)
	}
	return nil
}

// setKey binds the key of the field id as next has it.
func (m *model) setKey(id tui.FieldID, next uiprefs.Prefs) []tui.FormProblem {
	if err := m.keys.Bind(next.Keys); err != nil {
		return []tui.FormProblem{{Cause: err.Error()}}
	}
	m.prefs = next
	action, _ := uiprefs.KeyAction(id)
	for _, a := range m.keys.Actions() {
		if a.ID == action {
			m.changed(a.Help, m.keys.Label(action))
		}
	}
	return nil
}

// setLook switches every part of the program between the flat and the framed look.
func (m *model) setLook(look tui.FieldLook) {
	if err := m.keys.SetLook(look); err != nil {
		m.fail(err)
		return
	}
	name := textLookFlat
	if look == tui.FieldsFramed {
		name = textLookFramed
	}
	m.changed(textSettingLook, m.text.Lookup(name))
}

func settingsFormText(page bool) tui.TextID {
	if page {
		return textFormPage
	}
	return textFormWindow
}

func usageSide(v tui.FormValue) tui.UsageAlign {
	if v.Choice == "left" {
		return tui.UsageLeft
	}
	return tui.UsageRight
}

// openLeave asks before esc leaves the page with changed values; yes drops them and leads up, as esc does.
func (b *formBlock) openLeave(m *model) {
	m.askLeave(func() {
		if form, err := b.build(); err == nil {
			b.form = form
		}
		m.zone = tui.StepZoneLevel(m.zones(), m.zone, -1)
	})
}

// askLeave asks whether to discard changed values and runs discard on yes.
func (m *model) askLeave(discard func()) {
	d, err := tui.NewDialog(tui.DialogSpec{
		Title:        tui.TextLeaveTitle,
		Question:     m.text.Lookup(textSettingsLeave),
		Consequence:  m.text.Lookup(tui.TextLeaveConsequence),
		Answers:      []tui.Answer{{Action: actYes, Label: tui.TextKeyDiscard}, {Action: actNo, Label: tui.TextKeyNo}},
		Default:      actNo,
		Danger:       actYes,
		Keys:         dialogKeys(true),
		CloseOutside: actNo,
	}, m.pageKeys(), m.text)
	m.open(d, err, m.confirmed(discard))
}

func (m *model) onOff(on bool) string {
	if on {
		return m.text.Lookup(tui.TextValueOn)
	}
	return m.text.Lookup(tui.TextValueOff)
}

// setStatusBar puts the states, messages, usage values and the note on a release at the bottom or back up.
func (m *model) setStatusBar(bottom bool) {
	m.prefs.StatusBar = bottom
	label := tui.TextSettingStatusTop
	if bottom {
		label = tui.TextSettingStatusBottom
	}
	m.changed(tui.TextSettingStatus, m.text.Lookup(label))
}

// setFooterRows sets the most lines the footer may take, 1 or 2.
func (m *model) setFooterRows(rows int) {
	m.prefs.FooterRows = rows
	label := tui.TextSettingFooterOne
	if rows == 2 {
		label = tui.TextSettingFooterTwo
	}
	m.changed(tui.TextSettingFooter, m.text.Lookup(label))
}
