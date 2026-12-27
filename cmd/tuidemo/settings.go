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
	textSettingsLeave     tui.TextID = "demo.settings.leave"
	textSettingUsageAlign tui.TextID = "demo.setting.usagealign"
)

func settingsCatalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			textTabSettings:       "Kit page",
			textSettingsPageBody:  "The settings page of the kit with two fields of this program: the usage side and the symbol set. The program keeps the values only until it ends, so the start view has no effect here.",
			textSettingsLeave:     "Leave without saving?",
			textSettingUsageAlign: "usage side",
		},
		i18n.German: {
			textTabSettings:       "Kit-Seite",
			textSettingsPageBody:  "Die Einstellungsseite des Kits mit zwei eigenen Feldern dieses Programms: Seite der Auslastungszeile und Zeichensatz. Das Programm behält die Werte nur bis zu seinem Ende, deshalb wirkt die Startansicht hier nicht.",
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
// the usage line and the symbol set behind the pictures.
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
	symbols := tui.FormField{ID: fieldSymbols, Section: sectionGeneral, Kind: tui.FieldChoice, Label: textSettingSymbols,
		Value: tui.FormValue{Choice: tui.ChoiceID(strconv.Itoa(int(m.symbols)))}}
	for i, name := range symbolSetNames {
		symbols.Choices = append(symbols.Choices, tui.Choice{ID: tui.ChoiceID(strconv.Itoa(i)), Label: name})
	}
	at = slices.IndexFunc(fields, func(f tui.FormField) bool { return f.ID == uiprefs.FieldPictures })
	return slices.Insert(fields, at+1, symbols), nil
}

// symbolsOf is the symbol set a choice of the field names; an unknown value keeps the set in force.
func (m *model) symbolsOf(v tui.FormValue) tui.SymbolSet {
	if n, err := strconv.Atoi(string(v.Choice)); err == nil && n >= 0 && n < len(symbolSetNames) {
		return tui.SymbolSet(n)
	}
	return m.symbols
}

// settingsBlocks makes the page and the tabs Look and Input, forms of some of the same fields, and the tab Snippets. Every
// value takes effect at once. After a change of the language the forms that stand keep their focus and inputs.
func settingsBlocks(m *model) (map[tui.TabID]block, error) {
	out := map[tui.TabID]block{}
	for _, t := range []struct {
		tab  tui.TabID
		note tui.TextID
		ids  []tui.FieldID // all where empty
	}{
		{"page", textSettingsPageBody, nil},
		{"look", textSettingsLookBody, []tui.FieldID{uiprefs.FieldTheme, uiprefs.FieldIcons, uiprefs.FieldPictures, fieldSymbols, uiprefs.FieldNavigation,
			uiprefs.FieldUsageLine, fieldUsageAl, uiprefs.FieldStatusBar, uiprefs.FieldFooter}},
		{"input", textSettingsInputBody, []tui.FieldID{uiprefs.FieldLanguage, uiprefs.FieldMouse, uiprefs.FieldRightClick}},
	} {
		if b, ok := m.blocks[blockKey{"settings", t.tab}].(*formBlock); ok {
			b.form.SetTranslator(m.text)
			out[t.tab] = b
			continue
		}
		all, err := m.settingFields()
		if err != nil {
			return nil, err
		}
		spec := tui.FormSpec{Keys: formKeys(), Fields: all, Apply: m.applySetting,
			Sections: []tui.FormSection{{ID: sectionGeneral, Title: tui.TextSettingsGeneral}, {ID: sectionKeys, Title: tui.TextSettingsKeys}}}
		spec.Keys.Save = ""
		if len(t.ids) > 0 {
			spec.Fields, spec.Sections = nil, nil
			for _, id := range t.ids {
				at := slices.IndexFunc(all, func(f tui.FormField) bool { return f.ID == id })
				if at < 0 {
					return nil, fmt.Errorf("no settings field %q", id)
				}
				f := all[at]
				f.Section = ""
				spec.Fields = append(spec.Fields, f)
			}
		}
		b := &formBlock{note: t.note, before: syncSettings, inForce: map[tui.FieldID]tui.FormValue{}}
		for _, f := range spec.Fields {
			b.inForce[f.ID] = f.Value
		}
		if b.form, err = tui.NewForm(spec, m.tabKeys("settings", t.tab), m.text); err != nil {
			return nil, err
		}
		out[t.tab] = b
	}
	if old := m.snippetsTab(); old != nil && old.panel != nil {
		old.panel.Close() // it holds the texts of the language before
	}
	out["snippets"] = &snippetsBlock{}
	return out, nil
}

// syncSettings shows the values a key, a command or another tab changed. It runs at every drawing and touches no
// other field, so a refused input stays.
func syncSettings(m *model, b *formBlock) {
	fields, err := m.settingFields()
	if err != nil {
		return
	}
	for _, f := range fields {
		if was, ok := b.inForce[f.ID]; ok && (was.Choice != f.Value.Choice || was.Text != f.Value.Text) {
			b.inForce[f.ID] = f.Value
			_ = b.form.SetValue(f.ID, f.Value)
		}
	}
}

// applySetting puts one value of a settings form in force; the program keeps it in memory only.
func (m *model) applySetting(id tui.FieldID, v tui.FormValue) []tui.FormProblem {
	next, problems := m.settings().TakeOne(m.prefs, id, v, m.text)
	if len(problems) > 0 {
		m.toast = tui.Toast{} // it names an earlier change
		return problems
	}
	switch id {
	case uiprefs.FieldTheme:
		m.setTheme(next.Theme)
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
