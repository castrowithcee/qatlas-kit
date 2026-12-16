package main

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// The program's own fields among those of package uiprefs.
const (
	fieldUsageAl tui.FieldID = "usage.align"
	fieldImages  tui.FieldID = "images"
	fieldSymbols tui.FieldID = "symbols"
)

// The sections of the settings page.
const (
	sectionGeneral tui.SectionID = "general"
	sectionKeys    tui.SectionID = "keys"
)

const (
	textTabSettings       tui.TextID = "demo.tab.settings"
	textSettingsPageBody  tui.TextID = "demo.settings.page"
	textSettingsTaken     tui.TextID = "demo.settings.taken"
	textSettingsLeave     tui.TextID = "demo.settings.leave"
	textSettingUsageAlign tui.TextID = "demo.setting.usagealign"
)

func settingsCatalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			textTabSettings:       "Kit page",
			textSettingsPageBody:  "The settings page of the kit with three fields of this program: the usage side, the images and the symbol set. F2 or the save button applies the values until the program ends; the start view has no effect here.",
			textSettingsTaken:     "The settings apply until the program ends.",
			textSettingsLeave:     "Leave without saving?",
			textSettingUsageAlign: "usage side",
		},
		i18n.German: {
			textTabSettings:       "Kit-Seite",
			textSettingsPageBody:  "Die Einstellungsseite des Kits mit drei eigenen Feldern dieses Programms: Seite der Auslastungszeile, Bilder und Zeichensatz. F2 oder die Schaltfläche übernimmt die Werte bis zum Programmende; die Startansicht wirkt hier nicht.",
			textSettingsTaken:     "Die Einstellungen gelten bis zum Programmende.",
			textSettingsLeave:     "Ohne Speichern verlassen?",
			textSettingUsageAlign: "Seite der Auslastungszeile",
		},
	}
}

// settings is the settings page of the kit for the schema of the program.
func (m *model) settings() uiprefs.Settings {
	s := uiprefs.Settings{Schema: schema(), Section: sectionGeneral, KeySection: sectionKeys}
	s.Schema.Themes, s.Schema.Keys = m.themes.Names(), m.keys
	for _, g := range m.groups {
		s.Areas = append(s.Areas, g.area)
		s.Schema.Areas = append(s.Schema.Areas, string(g.area.ID))
	}
	return s
}

// settingFields are the fields of the kit with the values in force and the program's own: the usage side behind
// the usage line, the images and the symbol set behind the icons.
func (m *model) settingFields() ([]tui.FormField, error) {
	fields, err := m.settings().Fields(m.prefs)
	if err != nil {
		return nil, err
	}
	side := tui.FormField{ID: fieldUsageAl, Section: sectionGeneral, Kind: tui.FieldChoice, Label: textSettingUsageAlign,
		Value:   tui.FormValue{Choice: "right"},
		Choices: []tui.Choice{{ID: "left", Label: textUsageLeft}, {ID: "right", Label: textUsageRight}}}
	if m.usageAlign == tui.UsageLeft {
		side.Value.Choice = "left"
	}
	at := slices.IndexFunc(fields, func(f tui.FormField) bool { return f.ID == uiprefs.FieldUsageLine })
	fields = slices.Insert(fields, at+1, side)
	images := tui.FormField{ID: fieldImages, Section: sectionGeneral, Kind: tui.FieldChoice, Label: textSettingImages,
		Value:   tui.FormValue{Choice: tui.ChoiceID(onOffID(m.img.on))},
		Choices: []tui.Choice{{ID: "on", Label: tui.TextValueOn}, {ID: "off", Label: tui.TextValueOff}}}
	symbols := tui.FormField{ID: fieldSymbols, Section: sectionGeneral, Kind: tui.FieldChoice, Label: textSettingSymbols,
		Value: tui.FormValue{Choice: tui.ChoiceID(strconv.Itoa(m.symbols))}}
	for i, name := range symbolSetNames {
		symbols.Choices = append(symbols.Choices, tui.Choice{ID: tui.ChoiceID(strconv.Itoa(i)), Label: name})
	}
	at = slices.IndexFunc(fields, func(f tui.FormField) bool { return f.ID == uiprefs.FieldIcons })
	return slices.Insert(fields, at+1, images, symbols), nil
}

func onOffID(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// symbolsOf is the symbol set a choice of the field names; an unknown value keeps the set in force.
func (m *model) symbolsOf(v tui.FormValue) int {
	if n, err := strconv.Atoi(string(v.Choice)); err == nil && n >= 0 && n < symbolSets {
		return n
	}
	return m.symbols
}

// settingsBlocks makes the page, which applies its values on save, and the tabs Look and Input, forms of some
// of the same fields whose choices take effect at once. There the theme field steps back with left and forward
// with right, and the form shows the value a global switch sets at its next drawing.
func settingsBlocks(m *model) (map[tui.TabID]block, error) {
	out := map[tui.TabID]block{}
	for _, t := range []struct {
		tab  tui.TabID
		note tui.TextID
		ids  []tui.FieldID
	}{
		{"look", textSettingsLookBody, []tui.FieldID{uiprefs.FieldTheme, uiprefs.FieldIcons, fieldImages, fieldSymbols, uiprefs.FieldNavigation,
			uiprefs.FieldUsageLine, fieldUsageAl, uiprefs.FieldFooter}},
		{"input", textSettingsInputBody, []tui.FieldID{uiprefs.FieldLanguage, uiprefs.FieldMouse}},
	} {
		all, err := m.settingFields()
		if err != nil {
			return nil, err
		}
		var fields []tui.FormField
		for _, id := range t.ids {
			at := slices.IndexFunc(all, func(f tui.FormField) bool { return f.ID == id })
			if at < 0 {
				return nil, fmt.Errorf("no settings field %q", id)
			}
			f := all[at]
			f.Section = ""
			fields = append(fields, f)
		}
		form, err := tui.NewForm(tui.FormSpec{Keys: formKeys(), Fields: fields}, m.tabKeys("settings", t.tab), m.text)
		if err != nil {
			return nil, err
		}
		out[t.tab] = &formBlock{form: form, note: t.note, before: syncSettings, after: applySettings(t.tab)}
	}
	page := &formBlock{note: textSettingsPageBody, check: saveSettings, before: renewPage, leave: true, build: func() (*tui.Form, error) {
		fields, err := m.settingFields()
		if err != nil {
			return nil, err
		}
		return tui.NewForm(tui.FormSpec{Keys: formKeys(), Buttons: formButtons(), Fields: fields, Sections: []tui.FormSection{
			{ID: sectionGeneral, Title: tui.TextSettingsGeneral}, {ID: sectionKeys, Title: tui.TextSettingsKeys}}}, m.tabKeys("settings", "page"), m.text)
	}}
	var err error
	if page.form, err = page.build(); err != nil {
		return nil, err
	}
	out["page"] = page
	return out, nil
}

// strayed are the fields of form whose value is not the one in force, with the value in force.
func (m *model) strayed(form *tui.Form) []tui.FormField {
	fields, err := m.settingFields()
	if err != nil {
		return nil
	}
	values := form.Values()
	return slices.DeleteFunc(fields, func(f tui.FormField) bool {
		v, ok := values[f.ID]
		return !ok || v.Choice == f.Value.Choice && v.Text == f.Value.Text
	})
}

// syncSettings shows the values the switches hold; it runs at every drawing, so a key, a command or a click
// elsewhere shows in the form.
func syncSettings(m *model, b *formBlock) {
	for _, f := range m.strayed(b.form) {
		_ = b.form.SetValue(f.ID, f.Value)
	}
}

// renewPage builds the page again after a save and after a switch elsewhere, so the form compares with the
// values in force. Values changed and not yet saved stay.
func renewPage(m *model, b *formBlock) {
	if (len(m.strayed(b.form)) == 0) != b.form.Changed() {
		return
	}
	if form, err := b.build(); err == nil {
		form.Focus(b.form.Focused())
		b.form = form
	}
}

// saveSettings puts the values of the page in force; the program keeps them in memory only.
func saveSettings(m *model, v map[tui.FieldID]tui.FormValue) ([]tui.FormProblem, string) {
	next, problems := m.settings().Take(m.prefs, v, m.text)
	if len(problems) > 0 {
		return problems, ""
	}
	if err := m.keys.Bind(next.Keys); err != nil {
		return []tui.FormProblem{{Cause: err.Error()}}, ""
	}
	language := m.prefs.Language
	m.prefs, m.usageAlign = next, usageSide(v[fieldUsageAl])
	m.img.on, m.symbols = v[fieldImages].Choice == "on", m.symbolsOf(v[fieldSymbols])
	m.restyle()
	if next.Language != language {
		focused := m.blocks[blockKey{"settings", "page"}].(*formBlock).form.Focused()
		if err := m.rebuildText(); err != nil {
			return []tui.FormProblem{{Cause: err.Error()}}, ""
		}
		m.blocks[blockKey{"settings", "page"}].(*formBlock).form.Focus(focused)
	}
	return nil, m.text.Lookup(textSettingsTaken)
}

func usageSide(v tui.FormValue) tui.UsageAlign {
	if v.Choice == "left" {
		return tui.UsageLeft
	}
	return tui.UsageRight
}

// openLeave asks before esc leaves the page with changed values.
func (m *model) openLeave() {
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
	if err != nil {
		m.show(nil, err, 0, 0)
		return
	}
	m.dialog = d
	m.show(d, nil, kindLeave, d.Input())
}

// left takes the answer of openLeave: yes drops the changed values and leads up, as esc does.
func (m *model) left(act tui.ActionID) {
	m.closeModal()
	b, ok := m.live().(*formBlock)
	if !ok || act != actYes {
		m.cancelled()
		return
	}
	if form, err := b.build(); err == nil {
		b.form = form
	}
	m.zone = tui.StepZoneLevel(m.zones(), m.zone, -1)
}

// applySettings takes the values the form holds into the switches. A new language builds the blocks again,
// so the form that now stands gets the focus the old one had.
func applySettings(tab tui.TabID) func(m *model, b *formBlock) {
	return func(m *model, b *formBlock) {
		focused := b.form.Focused()
		v := b.form.Values()
		next, problems := m.settings().Take(m.prefs, v, m.text)
		if len(problems) > 0 {
			return
		}
		for _, f := range m.strayed(b.form) {
			switch f.ID {
			case uiprefs.FieldTheme:
				m.setTheme(next.Theme)
			case uiprefs.FieldIcons:
				m.setIcons(next.Icons)
			case uiprefs.FieldNavigation:
				m.setNavigation(next.Navigation)
			case uiprefs.FieldLanguage:
				m.setLanguage(next.Language)
			case uiprefs.FieldMouse:
				m.setMouse(next.MouseEnabled)
			case uiprefs.FieldUsageLine:
				m.setUsage(next.UsageLine)
			case uiprefs.FieldFooter:
				m.setFooterRows(next.FooterRows)
			case fieldUsageAl:
				m.setUsageAlign(usageSide(v[fieldUsageAl]))
			case fieldImages:
				m.setImages(v[fieldImages].Choice == "on")
			case fieldSymbols:
				m.setSymbols(m.symbolsOf(v[fieldSymbols]))
			}
		}
		if nb, ok := m.blocks[blockKey{"settings", tab}].(*formBlock); ok && nb != b {
			nb.form.Focus(focused)
		}
	}
}

func (m *model) onOff(on bool) string {
	if on {
		return m.text.Lookup(tui.TextValueOn)
	}
	return m.text.Lookup(tui.TextValueOff)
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
