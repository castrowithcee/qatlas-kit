package uiprefs

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// The IDs of the fields of Settings. KeyField gives the ID of the field of a key.
const (
	FieldTheme        tui.FieldID = "prefs.theme"
	FieldLanguage     tui.FieldID = "prefs.language"
	FieldStart        tui.FieldID = "prefs.start"
	FieldNavigation   tui.FieldID = "prefs.navigation"
	FieldIcons        tui.FieldID = "prefs.icons"
	FieldPictures     tui.FieldID = "prefs.pictures"
	FieldMouse        tui.FieldID = "prefs.mouse"
	FieldRightClick   tui.FieldID = "prefs.right_click"
	FieldUsageLine    tui.FieldID = "prefs.usage"
	FieldStatusBar    tui.FieldID = "prefs.status_bar"
	FieldFooter       tui.FieldID = "prefs.footer"
	FieldEditor       tui.FieldID = "prefs.editor"
	FieldReleaseCheck tui.FieldID = "prefs.release_check"
)

const keyFieldPrefix = "prefs.keys."

// The choices of the fields that switch a setting on or off.
const (
	ChoiceOn  tui.ChoiceID = "on"
	ChoiceOff tui.ChoiceID = "off"
)

// KeyField is the ID of the field that binds the key of action.
func KeyField(action tui.ActionID) tui.FieldID { return tui.FieldID(keyFieldPrefix + string(action)) }

// KeyAction is the action whose key the field id binds; false for every other field.
func KeyAction(id tui.FieldID) (tui.ActionID, bool) {
	action, ok := strings.CutPrefix(string(id), keyFieldPrefix)
	return tui.ActionID(action), ok
}

// Settings makes the preferences the fields of a tui.Form and takes the values of that form back, one by one or all, for a
// settings page of the application. It reads and writes no file and changes nothing that is in force.
type Settings struct {
	// Schema says which fields there are. It is the one Save gets.
	Schema Schema
	// Areas label the start views: the Title of the area with the ID of a view in Schema.Areas. A view without
	// one shows its ID.
	Areas []tui.Area
	// Editor offers the field of the external editor, for an application that opens one.
	Editor bool
	// Section is the section the fields stand in and KeySection that of the keys; the form declares both. Empty
	// suits a form without sections.
	Section, KeySection tui.SectionID
}

// Fields are the common fields with the values of prefs: theme, language, start view, navigation, icons, pictures,
// mouse, right click, usage line, status bar, footer, editor and release check, then one key per rebindable action in the order of the key
// table. The list of the theme stays open while values are tried, see tui.FormField.KeepOpen. A setting Schema does
// not offer has no field. A value of prefs that is not valid shows as its default. The
// slice is the caller's: it may reorder or drop fields and put its own between them. An invalid schema is an error.
func (s Settings) Fields(prefs Prefs) ([]tui.FormField, error) {
	if err := s.Schema.check(); err != nil {
		return nil, err
	}
	def := Default(s.Schema)
	var fields []tui.FormField
	pick := func(id tui.FieldID, label, hint tui.TextID, choices []tui.Choice, value, fallback string) {
		if !slices.ContainsFunc(choices, func(c tui.Choice) bool { return string(c.ID) == value }) {
			value = fallback
		}
		fields = append(fields, tui.FormField{ID: id, Section: s.Section, Kind: tui.FieldChoice, Label: label, Hint: hint,
			Choices: choices, Value: tui.FormValue{Choice: tui.ChoiceID(value)}})
	}
	onOff := func(id tui.FieldID, label, hint tui.TextID, on bool) {
		value := ChoiceOff
		if on {
			value = ChoiceOn
		}
		pick(id, label, hint, []tui.Choice{{ID: ChoiceOn, Label: tui.TextValueOn}, {ID: ChoiceOff, Label: tui.TextValueOff}}, string(value), "")
	}

	var themes, starts, navigations []tui.Choice
	for _, name := range s.Schema.Themes {
		themes = append(themes, tui.Choice{ID: tui.ChoiceID(name), Text: name})
	}
	for _, id := range s.Schema.Areas {
		c := tui.Choice{ID: tui.ChoiceID(id), Text: id}
		for _, a := range s.Areas {
			if string(a.ID) == id && a.Title != "" {
				c = tui.Choice{ID: c.ID, Label: a.Title}
			}
		}
		starts = append(starts, c)
	}
	for _, n := range s.Schema.Navigations {
		navigations = append(navigations, tui.Choice{ID: tui.ChoiceID(n), Label: navigationTexts[n]})
	}

	pick(FieldTheme, tui.TextSettingTheme, tui.TextSettingThemeHint, themes, prefs.Theme, def.Theme)
	fields[len(fields)-1].KeepOpen = true
	pick(FieldLanguage, tui.TextSettingLanguage, tui.TextSettingLanguageHint, []tui.Choice{
		{ID: LanguageEnglish, Label: tui.TextSettingLanguageEnglish}, {ID: LanguageGerman, Label: tui.TextSettingLanguageGerman},
		{ID: LanguageSystem, Label: tui.TextSettingLanguageSystem}}, prefs.Language, def.Language)
	pick(FieldStart, tui.TextSettingStart, tui.TextSettingStartHint, starts, prefs.Start, def.Start)
	if len(navigations) > 0 {
		pick(FieldNavigation, tui.TextSettingNavigation, tui.TextSettingNavigationHint, navigations, prefs.Navigation, def.Navigation)
	}
	pick(FieldIcons, tui.TextSettingIcons, tui.TextSettingIconsHint, []tui.Choice{
		{ID: IconsUnicode, Label: tui.TextSettingIconsUnicode}, {ID: IconsNerdFont, Label: tui.TextSettingIconsNerdFont},
		{ID: IconsNone, Label: tui.TextValueNone}}, prefs.Icons, def.Icons)
	if s.Schema.Pictures {
		value := ChoiceOff
		if prefs.Pictures {
			value = ChoiceOn
		}
		pick(FieldPictures, tui.TextSettingPictures, tui.TextSettingPicturesHint, []tui.Choice{
			{ID: ChoiceOn, Label: tui.TextSettingPicturesAuto}, {ID: ChoiceOff, Label: tui.TextValueOff}}, string(value), "")
	}
	onOff(FieldMouse, tui.TextSettingMouse, tui.TextSettingMouseHint, prefs.MouseEnabled)
	if s.Schema.RightClick {
		onOff(FieldRightClick, tui.TextSettingRightClick, tui.TextSettingRightClickHint, prefs.RightClick)
	}
	// With the status bar on offer, the hints name no place that the bar would make wrong.
	usageHint, footerHint := tui.TextSettingUsageHint, tui.TextSettingFooterHint
	if s.Schema.StatusBar {
		usageHint, footerHint = tui.TextSettingUsageBarHint, tui.TextSettingFooterBarHint
	}
	if s.Schema.UsageLine {
		onOff(FieldUsageLine, tui.TextKeyUsage, usageHint, prefs.UsageLine)
	}
	if s.Schema.StatusBar {
		value := ChoiceOff
		if prefs.StatusBar {
			value = ChoiceOn
		}
		pick(FieldStatusBar, tui.TextSettingStatus, tui.TextSettingStatusHint, []tui.Choice{
			{ID: ChoiceOff, Label: tui.TextSettingStatusTop}, {ID: ChoiceOn, Label: tui.TextSettingStatusBottom}}, string(value), "")
	}
	pick(FieldFooter, tui.TextSettingFooter, footerHint, []tui.Choice{
		{ID: "1", Label: tui.TextSettingFooterOne}, {ID: "2", Label: tui.TextSettingFooterTwo}}, strconv.Itoa(prefs.FooterRows), "2")
	if s.Editor {
		editor := prefs.Editor
		if checkEditor(editor) != nil {
			editor = ""
		}
		fields = append(fields, tui.FormField{ID: FieldEditor, Section: s.Section, Kind: tui.FieldText, Label: tui.TextSettingEditor,
			Hint: tui.TextSettingEditorHint, Value: tui.FormValue{Text: editor}})
	}
	if s.Schema.ReleaseCheck {
		onOff(FieldReleaseCheck, tui.TextSettingRelease, tui.TextSettingReleaseHint, prefs.ReleaseCheck)
	}
	return append(fields, s.keyFields(prefs)...), nil
}

var navigationTexts = map[string]tui.TextID{
	NavigationTabs:         tui.TextSettingNavigationTabs,
	NavigationPathLine:     tui.TextSettingNavigationPathLine,
	NavigationPathHeader:   tui.TextSettingNavigationPathHeader,
	NavigationHeaderChoice: tui.TextSettingNavigationChoice,
	NavigationSidebar:      tui.TextSettingNavigationSidebar,
}

// keyFields show the key a binding changes: the one bound, else the default key.
func (s Settings) keyFields(prefs Prefs) []tui.FormField {
	if s.Schema.Keys == nil {
		return nil
	}
	bound, _ := s.Schema.Keys.Resolve(prefs.Keys)
	var fields []tui.FormField
	for _, a := range s.Schema.Keys.Actions() {
		hint := tui.TextSettingKeyHint
		switch {
		case a.Rebind == tui.RebindNone:
			continue
		case a.Rebind == tui.RebindExtra:
			hint = tui.TextSettingKeyExtraHint
		case a.SecondWayOf != "":
			hint = tui.TextSettingKeySecondHint
		}
		key := bound[a.ID]
		if key == "" {
			key = a.DefaultKeys[0]
		}
		fields = append(fields, tui.FormField{ID: KeyField(a.ID), Section: s.KeySection, Kind: tui.FieldKey, Label: a.Help,
			Hint: hint, Value: tui.FormValue{Text: key}})
	}
	return fields
}

// Take returns prefs with the values of the form, as tui.Form.Values gives them. It changes only what has a
// field in values and skips the fields of the application. A default key entered in the field of its action
// takes the binding back. Where a value is not valid, it returns prefs as they were and the problems for
// tui.Form.SetProblems, each at its field and with its cause in the language of text; the application then
// saves nothing. A valid result passes Save.
func (s Settings) Take(prefs Prefs, values map[tui.FieldID]tui.FormValue, text tui.Translator) (Prefs, []tui.FormProblem) {
	if err := s.Schema.check(); err != nil {
		return prefs, []tui.FormProblem{{Cause: err.Error()}}
	}
	next := prefs
	var problems []tui.FormProblem
	refuse := func(id tui.FieldID, nextStep tui.TextID, cause tui.TextID, args ...any) {
		problems = append(problems, tui.FormProblem{Field: id, Cause: text.Lookup(cause, args...), NextStep: text.Lookup(nextStep)})
	}
	choice := func(id tui.FieldID, valid []string, take func(string)) {
		v, ok := values[id]
		switch {
		case !ok:
		case !slices.Contains(valid, string(v.Choice)):
			refuse(id, tui.TextSettingChooseNext, tui.TextSettingValueInvalid, string(v.Choice))
		default:
			take(string(v.Choice))
		}
	}
	into := func(target *string) func(string) { return func(v string) { *target = v } }
	onOff := func(target *bool) func(string) { return func(v string) { *target = v == string(ChoiceOn) } }
	// A switch the schema does not offer has no valid value.
	offered := func(offer bool) []string {
		if !offer {
			return nil
		}
		return []string{string(ChoiceOn), string(ChoiceOff)}
	}

	choice(FieldTheme, s.Schema.Themes, into(&next.Theme))
	choice(FieldLanguage, []string{LanguageEnglish, LanguageGerman, LanguageSystem}, into(&next.Language))
	choice(FieldStart, s.Schema.Areas, into(&next.Start))
	choice(FieldNavigation, s.Schema.Navigations, into(&next.Navigation))
	choice(FieldIcons, []string{IconsUnicode, IconsNerdFont, IconsNone}, into(&next.Icons))
	choice(FieldPictures, offered(s.Schema.Pictures), onOff(&next.Pictures))
	choice(FieldMouse, offered(true), onOff(&next.MouseEnabled))
	choice(FieldRightClick, offered(s.Schema.RightClick), onOff(&next.RightClick))
	choice(FieldUsageLine, offered(s.Schema.UsageLine), onOff(&next.UsageLine))
	choice(FieldStatusBar, offered(s.Schema.StatusBar), onOff(&next.StatusBar))
	choice(FieldFooter, []string{"1", "2"}, func(v string) { next.FooterRows, _ = strconv.Atoi(v) })
	if v, ok := values[FieldEditor]; ok {
		next.Editor = strings.TrimSpace(v.Text)
		if checkEditor(next.Editor) != nil {
			refuse(FieldEditor, tui.TextSettingEditorNext, tui.TextSettingEditorInvalid)
		}
	}
	choice(FieldReleaseCheck, offered(s.Schema.ReleaseCheck), onOff(&next.ReleaseCheck))

	keys, errs := s.takeKeys(prefs, values)
	next.Keys = keys
	for _, err := range errs {
		field := KeyField(err.Action)
		if _, ok := values[field]; !ok {
			field = "" // the key has no field, so the problem stands above the form
		}
		problems = append(problems, s.keyProblem(field, err, text))
	}
	if len(problems) == 0 {
		// What is left concerns a value without a field.
		if err := validate(next, s.Schema); err != nil {
			problems = append(problems, tui.FormProblem{Cause: err.Error()})
		}
	}
	if len(problems) > 0 {
		return prefs, problems
	}
	return next, nil
}

// takeKeys are the bindings of prefs with those of the key fields in values.
func (s Settings) takeKeys(prefs Prefs, values map[tui.FieldID]tui.FormValue) (map[tui.ActionID]string, []*tui.BindingError) {
	keys := maps.Clone(prefs.Keys)
	changed := false
	for id, v := range values {
		action, ok := KeyAction(id)
		if !ok {
			continue
		}
		if keys == nil {
			keys = map[tui.ActionID]string{}
		}
		changed = true
		if a, ok := s.action(action); ok && (v.Text == "" || slices.Contains(a.DefaultKeys, v.Text)) {
			delete(keys, action)
		} else {
			keys[action] = v.Text
		}
	}
	if !changed {
		return prefs.Keys, nil
	}
	if s.Schema.Keys == nil {
		return keys, nil // validate refuses them
	}
	return s.Schema.Keys.Resolve(keys)
}

func (s Settings) action(id tui.ActionID) (tui.Action, bool) {
	if s.Schema.Keys != nil && id != "" {
		for _, a := range s.Schema.Keys.Actions() {
			if a.ID == id {
				return a, true
			}
		}
	}
	return tui.Action{}, false
}
