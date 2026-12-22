package uiprefs

import (
	"errors"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// TakeOne is Take for a single value, as tui.FormSpec.Apply hands it over. A problem always stands at the field id: a
// key another action holds is one problem that names that action, where Take reports both sides.
func (s Settings) TakeOne(prefs Prefs, id tui.FieldID, value tui.FormValue, text tui.Translator) (Prefs, []tui.FormProblem) {
	next, problems := s.Take(prefs, map[tui.FieldID]tui.FormValue{id: value}, text)
	if len(problems) == 0 {
		return next, nil
	}
	if action, ok := KeyAction(id); ok && s.Schema.Keys != nil {
		_, err := s.Schema.Keys.CheckBinding(action, value.Text, prefs.Keys)
		var refused *tui.BindingError
		if errors.As(err, &refused) {
			return prefs, []tui.FormProblem{s.keyProblem(id, refused, text)}
		}
	}
	for i := range problems {
		problems[i].Field = id
	}
	return prefs, problems
}

func (s Settings) keyProblem(field tui.FieldID, err *tui.BindingError, text tui.Translator) tui.FormProblem {
	p := tui.FormProblem{Field: field, NextStep: text.Lookup(tui.TextSettingKeyNext)}
	if owner, ok := s.action(err.Owner); ok {
		p.Cause = text.Lookup(tui.TextSettingKeyTaken, err.Key, text.Lookup(owner.Help))
	} else {
		p.Cause = text.Lookup(tui.TextSettingKeyInvalid, err.Key, err.Reason)
	}
	return p
}
