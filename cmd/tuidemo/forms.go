package main

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// Field IDs of the forms. A form hands the application stable IDs, never the labels shown.
const (
	fieldName    tui.FieldID = "name"
	fieldNote    tui.FieldID = "note"
	fieldPlace   tui.FieldID = "place"
	fieldExtras  tui.FieldID = "extras"
	fieldCode    tui.FieldID = "code"
	fieldPlanted tui.FieldID = "planted"
	fieldHarvest tui.FieldID = "harvest"
	fieldSoil    tui.FieldID = "soil"
	fieldSteps   tui.FieldID = "steps"
	fieldTags    tui.FieldID = "tags"
)

// The sections of the long form.
const (
	sectionBeds tui.SectionID = "beds"
	sectionSoil tui.SectionID = "soil"
)

// formBlock is a Form with its buttons. The form checks nothing: the workbench validates the values when
// the save key or the save button asks and hands the problems back.
type formBlock struct {
	form  *tui.Form
	build func() (*tui.Form, error) // builds the form again for the reset button
	check func(m *model, v map[tui.FieldID]tui.FormValue) (problems []tui.FormProblem, saved string)
	note  tui.TextID
	// before runs at every drawing, for a form the workbench keeps in step with its own state.
	before func(m *model, b *formBlock)
	// inForce are the values a settings form was last given, see syncSettings.
	inForce map[tui.FieldID]tui.FormValue
	// leave makes esc on changed values ask first, see openLeave.
	leave bool
	// creates says that a save adds an entry, after which the form is empty for the next one.
	creates bool
	// codes is the number of code fields of the codes form.
	codes int
	// window is the form the long page opens in a window; it lives on, so what was saved in it stays.
	window *tui.Form
	// cancel ends the path search the form last started, see takeLoad.
	cancel context.CancelFunc
}

// sampleToday is the invented day of the sample data of the log and the chat.
func sampleToday() time.Time { return time.Date(2031, 5, 6, 12, 0, 0, 0, time.Local) }

func formKeys() tui.FormKeys {
	return tui.FormKeys{Up: actUp, Down: actDown, Next: actZoneNext, Prev: actZonePrev, PageUp: actPageUp, PageDown: actPageDown,
		Left: actLeft, Right: actRight, First: actFirst, Last: actLast, Enter: actEnter, Toggle: actToggle,
		Save: tui.ActionSave, Back: actBack, Info: actInfo}
}

func formButtons() []tui.FormButton {
	return []tui.FormButton{{Action: tui.ActionSave, Label: textFormSave, Primary: true}, {Action: actReset, Label: textFormReset}}
}

func formBlocks(m *model) (map[tui.TabID]block, error) {
	// The same form in both looks: framed fields and flat ones.
	bed := func(tab tui.TabID, look tui.FieldLook) func() (*tui.Form, error) {
		return func() (*tui.Form, error) {
			return tui.NewForm(tui.FormSpec{Title: textFormBedTitle, Keys: formKeys(), Buttons: formButtons(), ClickFocuses: true, Creates: true, FieldLook: look, Fields: []tui.FormField{
				{ID: fieldName, Kind: tui.FieldText, Label: textFormName, Hint: textFormNameHint, More: true},
				{ID: fieldNote, Kind: tui.FieldText, Label: textFormNote},
				{ID: fieldPlace, Kind: tui.FieldChoice, Label: textFormPlace, Value: tui.FormValue{Choice: "east"}, Choices: []tui.Choice{
					{ID: "east", Label: textFormPlaceEast}, {ID: "south", Label: textFormPlaceSouth}, {ID: "north", Label: textFormPlaceNorth}}},
				{ID: fieldExtras, Kind: tui.FieldMultiple, Label: textFormExtras, Choices: []tui.Choice{
					{ID: "mulch", Label: textFormExtraMulch}, {ID: "net", Label: textFormExtraNet}, {ID: "frame", Label: textFormExtraFrame}}},
				{ID: fieldCode, Kind: tui.FieldMasked, Label: textFormCode, Hint: textFormCodeHint},
			}}, m.tabKeys("forms", tab), m.text)
		}
	}
	fields := &formBlock{note: textNoteFormFields, leave: true, creates: true, check: checkBed, build: bed("fields", tui.FieldsFramed)}
	flat := &formBlock{note: textNoteFormFlat, leave: true, creates: true, check: checkBed, build: bed("flat", tui.FieldsFlat)}
	dates := &formBlock{note: textNoteFormDates, leave: true, check: checkDates, build: func() (*tui.Form, error) {
		today := m.now()
		min, max := today.AddDate(-1, 0, 0), today.AddDate(1, 0, 0)
		return tui.NewForm(tui.FormSpec{Title: textFormDatesTitle, Keys: formKeys(), Buttons: formButtons(), Fields: []tui.FormField{
			{ID: fieldPlanted, Kind: tui.FieldDate, Label: textFormPlanted, Hint: textFormPlantedHint,
				Date: tui.DateField{Now: m.now}}, // no bounds, so the calendar pages across years
			{ID: fieldHarvest, Kind: tui.FieldDate, Label: textFormHarvest, Hint: textFormHarvestHint,
				Date: tui.DateField{Time: true, Min: min, Max: max, Now: m.now}}, // bounded to a year either side of today
		}}, m.tabKeys("forms", "dates"), m.text)
	}}
	paths := &formBlock{note: textNoteFormPaths, leave: true, check: checkPaths, build: func() (*tui.Form, error) {
		return tui.NewForm(tui.FormSpec{Title: textFormPathsTitle, Keys: formKeys(), Buttons: formButtons(), Fields: []tui.FormField{
			{ID: fieldFolder, Kind: tui.FieldPath, Label: textFormFolder, Hint: textFormFolderHint,
				Path: tui.PathSpec{Kind: tui.PathDirs, Priority: pathPriority()}},
			{ID: fieldFile, Kind: tui.FieldPath, Label: textFormFile, Hint: textFormFileHint, Path: tui.PathSpec{Kind: tui.PathFiles}},
		}}, m.tabKeys("forms", "paths"), m.text)
	}}
	fields.before = func(m *model, b *formBlock) {
		b.warnNote(m)
		syncNoteStatus(m, b)
	}
	// Forms in which no field takes input: with a button, and without one and with more rows than fit.
	static := &formBlock{note: textNoteFormStatic, build: func() (*tui.Form, error) {
		return tui.NewForm(tui.FormSpec{Title: textFormStaticTitle, Keys: formKeys(), Buttons: formButtons()[1:], Fields: []tui.FormField{
			{ID: fieldName, Kind: tui.FieldReadOnly, Label: textFormName, Value: tui.FormValue{Text: "Herb corner"}},
			{ID: fieldPlace, Kind: tui.FieldReadOnly, Label: textFormPlace, Value: tui.FormValue{Text: "East side"}},
		}}, m.tabKeys("forms", "static"), m.text)
	}}
	// The soil section is advanced: emptied, it closes over its own change, which a click on the number opens.
	long := &formBlock{note: textNoteFormLong, leave: true, check: checkLong, build: func() (*tui.Form, error) {
		spec := tui.FormSpec{Title: textFormLongTitle, Keys: formKeys(),
			Buttons:  append(formButtons()[:1:1], tui.FormButton{Action: actInWindow, Label: textFormInWindow}),
			Sections: []tui.FormSection{{ID: sectionBeds, Title: textFormLongTitle}, {ID: sectionSoil, Title: textFormSoil, Advanced: true}}}
		for i := 1; i <= 30; i++ {
			spec.Fields = append(spec.Fields, tui.FormField{ID: tui.FieldID("row" + strconv.Itoa(i)), Section: sectionBeds, Kind: tui.FieldText,
				Label: textFormRow, Value: tui.FormValue{Text: "Bed " + strconv.Itoa(i)}})
		}
		spec.Fields = append(spec.Fields, tui.FormField{ID: fieldSoil, Section: sectionSoil, Kind: tui.FieldText, Label: textFormSoil,
			Value: tui.FormValue{Text: "loam"}})
		return tui.NewForm(spec, m.tabKeys("forms", "long"), m.text)
	}}
	codes := &formBlock{note: textNoteFormCodes, leave: true, check: checkCodes, codes: 2}
	codes.build = func() (*tui.Form, error) {
		return tui.NewForm(codesSpec(codes.codes), m.tabKeys("forms", "codes"), m.text)
	}
	entries := &formBlock{note: textNoteFormEntries, leave: true, check: checkEntries, build: func() (*tui.Form, error) {
		return tui.NewForm(tui.FormSpec{Title: textFormEntriesTitle, Keys: formKeys(), Buttons: formButtons(), Fields: []tui.FormField{
			{ID: fieldSteps, Kind: tui.FieldTextArea, Label: textFormSteps, Value: tui.FormValue{Text: "water the beds\ncheck the net"}},
			{ID: fieldTags, Kind: tui.FieldTags, Label: textFormTags, Hint: textFormTagsHint, Suggest: suggestTags,
				Value: tui.FormValue{Tags: []string{"spring"}}},
		}}, m.tabKeys("forms", "entries"), m.text)
	}}
	for _, b := range []*formBlock{fields, flat, dates, paths, codes, static, long, entries} {
		var err error
		if b.form, err = b.build(); err != nil {
			return nil, err
		}
	}
	return map[tui.TabID]block{"fields": fields, "flat": flat, "dates": dates, "paths": paths, "codes": codes, "static": static, "long": long, "entries": entries}, nil
}

var codeLabels = [...]tui.TextID{textFormCode1, textFormCode2, textFormCode3, textFormCode4}

// codesSpec is the codes form with n masked code fields after the name.
func codesSpec(n int) tui.FormSpec {
	fields := []tui.FormField{{ID: fieldName, Kind: tui.FieldText, Label: textFormName}}
	for i := range n {
		fields = append(fields, tui.FormField{ID: tui.FieldID("code" + string(rune('1'+i))), Kind: tui.FieldMasked, Label: codeLabels[i]})
	}
	buttons := append(formButtons()[:1:1], tui.FormButton{Action: actAddCode, Label: textFormAddCode}, tui.FormButton{Action: actDropCode, Label: textFormDropCode})
	return tui.FormSpec{Title: textFormCodesTitle, Keys: formKeys(), Buttons: buttons, Fields: fields}
}

// suggestTags are the invented tags that start with typed.
func suggestTags(typed string) []string {
	return slices.DeleteFunc([]string{"herbs", "harvest", "spring", "summer", "shade"}, func(tag string) bool {
		return !strings.HasPrefix(tag, typed)
	})
}

func checkEntries(m *model, v map[tui.FieldID]tui.FormValue) ([]tui.FormProblem, string) {
	return nil, m.text.Lookup(textFormEntriesSaved, len(v[fieldTags].Tags))
}

// checkCodes counts the codes typed; it reads no code, only whether one is there.
func checkCodes(m *model, v map[tui.FieldID]tui.FormValue) ([]tui.FormProblem, string) {
	n := 0
	for id, val := range v {
		if id != fieldName && val.Text != "" {
			n++
		}
	}
	return nil, m.text.Lookup(textFormCodesSaved, n)
}

// resize adds or removes the last code field with Rebuild, which keeps the codes typed into the others.
func (b *formBlock) resize(m *model, by int) {
	if n := b.codes + by; n < 1 || n > len(codeLabels) {
		m.say(tui.MessageWarning, m.text.Lookup(textFormCodesLimit))
	} else if err := b.form.Rebuild(codesSpec(n)); err == nil {
		b.codes = n
	}
}

// syncNoteStatus shows beside the note whether it holds a text; it runs at every drawing, so the status follows
// what is typed.
func syncNoteStatus(m *model, b *formBlock) {
	status := tui.FormStatus{Text: m.text.Lookup(textFormNoteMissing), Style: tui.StyleWarn}
	if strings.TrimSpace(b.form.Values()[fieldNote].Text) != "" {
		status = tui.FormStatus{Text: m.text.Lookup(textFormNoteOK), Style: tui.StyleOK}
	}
	_ = b.form.SetStatus(fieldNote, status)
}

func problem(m *model, field tui.FieldID, cause, next tui.TextID) tui.FormProblem {
	return tui.FormProblem{Field: field, Cause: m.text.Lookup(cause), NextStep: m.text.Lookup(next)}
}

// checkBed needs a name; it returns the problems, or the text of the success message.
func checkBed(m *model, v map[tui.FieldID]tui.FormValue) ([]tui.FormProblem, string) {
	name := strings.TrimSpace(v[fieldName].Text)
	if name == "" {
		return []tui.FormProblem{problem(m, fieldName, textFormNeedName, textFormNeedNameNext)}, ""
	}
	return nil, m.text.Lookup(textFormBedSaved, tui.Escape(name), len(v[fieldExtras].Selected))
}

// checkDates needs the planting day, and a harvest, where set, after it.
func checkDates(m *model, v map[tui.FieldID]tui.FormValue) ([]tui.FormProblem, string) {
	planted, harvest := v[fieldPlanted].Time, v[fieldHarvest].Time
	switch {
	case planted.IsZero():
		return []tui.FormProblem{problem(m, fieldPlanted, textFormNeedDay, textFormNeedDayNext)}, ""
	case !harvest.IsZero() && harvest.Before(planted):
		return []tui.FormProblem{problem(m, fieldHarvest, textFormHarvestEarly, textFormHarvestEarlyNext)}, ""
	}
	return nil, m.text.Lookup(textFormDatesSaved, planted.Format("2006-01-02"))
}

func checkLong(m *model, _ map[tui.FieldID]tui.FormValue) ([]tui.FormProblem, string) {
	return nil, m.text.Lookup(textFormLongSaved)
}

// openWindow shows a form in a window: its buttons stand in the window and a changed field carries the mark.
func (b *formBlock) openWindow(m *model) {
	if b.window == nil {
		form, err := tui.NewForm(tui.FormSpec{Title: textFormWindowTitle, Keys: formKeys(),
			Buttons: []tui.FormButton{{Action: tui.ActionSave, Label: textFormSave, Primary: true}, {Action: actBack, Label: tui.TextKeyDiscard}},
			Fields: []tui.FormField{
				{ID: fieldName, Kind: tui.FieldText, Label: textFormName, Value: tui.FormValue{Text: "Herb corner"}},
				{ID: fieldNote, Kind: tui.FieldText, Label: textFormNote},
			}}, m.tabKeys("forms", "long"), m.text)
		if err != nil {
			m.fail(err)
			return
		}
		b.window = form
	}
	form := b.window
	var w *tui.Window
	w = m.windows.Open(form, func(act tui.ActionID) (tea.Cmd, bool) {
		switch {
		case act == tui.ActionSave:
			form.MarkSaved()
			m.say(tui.MessageResult, m.text.Lookup(textFormWindowSaved))
		case act != actBack:
			return nil, false
		case form.Changed():
			m.askLeave(func() {
				b.window = nil
				w.Close()
			})
			return nil, false
		}
		return nil, true
	})
}

// warnNote warns that a bed without a note is easy to confuse; unlike a problem it neither blocks the save nor
// moves the focus, and it stays until a note is typed.
func (b *formBlock) warnNote(m *model) {
	var warnings []tui.FormWarning
	if b.form.Values()[fieldNote].Text == "" {
		warnings = []tui.FormWarning{{Field: fieldNote, Text: m.text.Lookup(textFormNoNote)}}
	}
	b.form.SetWarnings(warnings)
}

// done runs what the form reported: the check on the save action, a fresh form on reset.
func (b *formBlock) done(m *model, act tui.ActionID) {
	if b.check == nil && act != actReset {
		return
	}
	switch act {
	case actInWindow:
		b.openWindow(m)
	case actAddCode:
		b.resize(m, 1)
	case actDropCode:
		b.resize(m, -1)
	case tui.ActionSave:
		problems, saved := b.check(m, b.form.Values())
		b.form.SetProblems(problems)
		if len(problems) == 0 {
			b.form.MarkSaved()
			if form, err := b.build(); b.creates && err == nil {
				b.form = form
			}
			m.say(tui.MessageResult, saved)
		} else {
			m.say(tui.MessageWarning, m.text.Lookup(textFormRefused))
		}
	case actReset:
		if form, err := b.build(); err == nil {
			b.form = form
			m.say(tui.MessageStatus, m.text.Lookup(textFormCleared))
		}
	}
}

func (b *formBlock) zones() []tui.FocusZone             { return []tui.FocusZone{tui.ZoneForm} }
func (b *formBlock) focus(tui.FocusZone)                {}
func (b *formBlock) input(tui.FocusZone) tui.InputFocus { return b.form.Input() }
func (b *formBlock) wheel(res tui.MouseResult)          { b.form.Wheel(res.WheelSteps) }
func (b *formBlock) unfolded() bool                     { return b.form.Unfolded() }
func (b *formBlock) paste(text string)                  { b.form.Paste(text) }
func (b *formBlock) hints(tui.FocusZone) []tui.Hint     { return b.form.Hints() }

func (b *formBlock) key(m *model, msg tea.KeyPressMsg) bool {
	act, handled := b.form.Update(msg)
	if b.asksLeave(m, act) {
		return true
	}
	b.done(m, act)
	return handled
}

// asksLeave opens the question where esc would leave changed values, and reports whether it did.
func (b *formBlock) asksLeave(m *model, act tui.ActionID) bool {
	if !b.leave || act != actBack || !b.form.Changed() {
		return false
	}
	b.openLeave(m)
	return true
}

func (b *formBlock) click(m *model, res tui.MouseResult) {
	act, _ := b.form.Click(res)
	if act == actInfo {
		m.openExplanation() // the form only reports the action, as for the key
		return
	}
	if b.asksLeave(m, act) {
		return
	}
	if act == actBack {
		m.run(actBack, "click") // the discard button with nothing to discard leads up, as its key does
		return
	}
	b.done(m, act)
}

// act takes the save and reset keys from anywhere, as a button of the action bar or a key left over names them, and the
// moves only while the focus lies in the form.
func (b *formBlock) act(m *model, action tui.ActionID) bool {
	if action != tui.ActionSave && action != actReset && action != actInWindow && m.zone != tui.ZoneForm {
		return false
	}
	act, handled := b.form.Act(action)
	if b.asksLeave(m, act) {
		return true
	}
	b.done(m, act)
	return handled
}

func (b *formBlock) draw(m *model, room tui.Rect) ([]string, []tui.Target) {
	if b.before != nil {
		b.before(m, b)
	}
	var lines []string
	if room.Height >= 16 {
		lines = append(m.paragraph(b.note, room.Width), "")
	}
	view, ts := b.form.View(m.styles, room.Width, max(room.Height-len(lines), 0))
	return append(lines, strings.Split(view, "\n")...), tui.OffsetTargets(ts, 0, len(lines))
}
