package snippetmanage

import (
	"context"
	"strings"

	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The fields of the form to connect the own collection and to add a source.
const (
	FieldAddress tui.FieldID = "address"
	FieldName    tui.FieldID = "name"
)

// connectForm is the open form.
type connectForm struct {
	form *tui.Form
	own  bool
	// suggested is the name the panel put into the field, which follows the address while it still stands there.
	suggested string
	// hinted are the values the hint of a double address was given for; sending them again goes on.
	hinted string
}

func (p *Panel) newForm(own bool) (*tui.Form, error) {
	k := p.spec.Keys.Form
	fields := []tui.FormField{{ID: FieldAddress, Kind: tui.FieldText, Label: TextFieldAddress, Hint: TextFieldAddressHint}}
	title, lead, button := TextFormConnect, TextLeadConnect, TextButtonDoConnect
	if !own {
		title, lead, button = TextFormAdd, TextLeadAdd, TextButtonDoAdd
		fields = append(fields, tui.FormField{ID: FieldName, Kind: tui.FieldText, Label: TextFieldName, Hint: TextFieldNameHint})
	}
	keys := k
	keys.Info = ""
	return tui.NewForm(tui.FormSpec{Title: title, Lead: lead, Fields: fields, Keys: keys, Creates: true, ButtonsBelow: true,
		Scrolls: true, Buttons: []tui.FormButton{{Action: k.Back, Label: TextButtonCancel}, {Action: k.Save, Label: button, Primary: true}}},
		p.keys, p.text)
}

func (p *Panel) openForm(own bool) {
	form, err := p.newForm(own)
	if err != nil {
		p.report("", err, "")
		return
	}
	p.form = &connectForm{form: form, own: own}
}

func (f *connectForm) values() (name, address string) {
	v := f.form.Values()
	return strings.TrimSpace(v[FieldName].Text), strings.TrimSpace(v[FieldAddress].Text)
}

// suggest puts the name the address offers into the name field, unless the person changed that.
func (f *connectForm) suggest() {
	if f.own {
		return
	}
	v := f.form.Values()
	if v[FieldName].Text != f.suggested {
		return
	}
	if next := suggestName(v[FieldAddress].Text); next != f.suggested {
		if f.form.SetValue(FieldName, tui.FormValue{Text: next}) == nil {
			f.suggested = next
		}
	}
}

// suggestName is the last part of the address as a name of a source, or empty.
func suggestName(address string) string {
	s := strings.TrimRight(strings.TrimSpace(address), "/")
	s = strings.TrimSuffix(s, ".git")
	if i := strings.LastIndexAny(s, `/\:`); i >= 0 {
		s = s[i+1:]
	}
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_':
			return r
		case r == '.' || r == ' ':
			return '-'
		}
		return -1
	}, s)
	s = strings.TrimLeft(s, "-_")
	s = s[:min(len(s), 64)]
	if snippetsync.CheckName(s) != nil {
		return ""
	}
	return s
}

// onForm takes the action of the form and reports whether it was one of its buttons.
func (p *Panel) onForm(act tui.ActionID) bool {
	switch act {
	case p.spec.Keys.Form.Back:
		p.form = nil
		if j := p.jobs[checkKey]; j != nil {
			j.cancelled = true
			j.cancel()
		}
	case p.spec.Keys.Form.Save:
		name, address := p.form.values()
		if !p.form.own && name == "" { // an empty name would check the address as the one of the own collection
			p.form.form.SetProblems([]tui.FormProblem{{Field: FieldName, Cause: p.text.Lookup(TextKindName), NextStep: p.text.Lookup(TextStepOtherName)}})
			return true
		}
		m := p.m
		if p.start(checkKey, name, jobCheck, func(context.Context) result {
			in, err := m.CheckInput(name, address)
			return result{input: in, err: err}
		}) != nil {
			p.checkedFor = name + "\n" + address
		}
	default:
		return false
	}
	return true
}

// checkKey is the job of the check of a form; it holds a slash, which no name of a source has.
const checkKey = "check/"

// checked takes the check of the input and connects where nothing stops it.
func (p *Panel) checked(r result) {
	if p.form == nil {
		return
	}
	name, address := p.form.values()
	values := name + "\n" + address
	if values != p.checkedFor {
		return // typed on meanwhile
	}
	var problems []tui.FormProblem
	if r.err != nil {
		problems = append(problems, tui.FormProblem{Cause: p.describe(r.err)})
	}
	for _, at := range []struct {
		field   tui.FieldID
		problem *snippetsource.Problem
	}{{FieldAddress, r.input.Address}, {FieldName, r.input.Name}} {
		if x := at.problem; x != nil {
			cause := p.text.Lookup(kindText(x.Kind))
			if x.Detail != "" {
				cause += " " + detail(x.Detail)
			}
			problems = append(problems, tui.FormProblem{Field: at.field, Cause: cause, NextStep: p.text.Lookup(stepText(x.Step))})
		}
	}
	p.form.form.SetWarnings(nil)
	if len(problems) > 0 {
		p.form.form.SetProblems(problems)
		return
	}
	p.form.form.SetProblems(nil)
	if same := r.input.SameAddress; same != "" && p.form.hinted != values {
		p.form.hinted = values
		p.form.form.SetWarnings([]tui.FormWarning{{Field: FieldAddress, Text: p.text.Lookup(TextSameAddress, p.titleOf(same))}})
		return
	}
	p.form = nil
	m := p.m
	var j *job
	if name == "" {
		own := p.overview.Own.Name
		j = p.start(own, own, jobConnect, func(ctx context.Context) result { return result{attempt: m.Connect(ctx, address)} })
	} else {
		j = p.start(name, name, jobAdd, func(ctx context.Context) result { return result{attempt: m.Add(ctx, name, address)} })
	}
	if j != nil {
		p.connecting(j)
	}
}
