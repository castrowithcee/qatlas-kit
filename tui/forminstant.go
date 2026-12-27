package tui

import "slices"

// inForce makes the value of the field the one in force.
func (f *formField) inForce() {
	f.initial = f.value()
	f.pending, f.confirmed = false, false
}

// keepInput takes the input of o, the same field before Rebuild, where it is not in force and f still allows it.
func (f *formField) keepInput(o *formField) {
	f.initial = f.value()
	if !o.unsaved() {
		return
	}
	switch f.Kind {
	case FieldChoice, FieldMultiple:
		v := o.value()
		if len(fieldErrors(f.FormField, v)) > 0 {
			return
		}
		f.set(v)
		f.cursor = min(o.cursor, len(f.Choices)-1)
	default:
		f.tags = slices.Clone(o.tags)
		f.line.reset(o.line.String())
		f.line.move(o.line.cursor)
		if !f.Kind.secret() {
			f.line.undo, o.line.undo = o.line.undo, nil
			f.line.redo, o.line.redo = o.line.redo, nil
		}
		if f.Kind == FieldDate {
			f.recheck()
		}
	}
	f.pending = o.pending
}

// confirm hands the input of the focused field to FormSpec.Apply, also one it refused before, and reports whether
// nothing was refused.
func (f *Form) confirm() bool {
	field := &f.fields[f.focus]
	field.pending, field.confirmed = true, true
	return f.report(false)
}

// report hands every input that is confirmed and not in force to FormSpec.Apply, once, and reports whether nothing was
// refused. A text still typed into the focused field waits unless typed is set.
func (f *Form) report(typed bool) bool {
	if f.apply == nil || f.reporting {
		return true
	}
	f.reporting = true
	defer func() { f.reporting = false }()
	var due []FieldID
	for i := range f.fields {
		field := &f.fields[i]
		typing := f.fieldFocused(i) && (field.Kind.typed() || field.Kind == FieldMaskedBlock)
		if !field.pending || f.saves(i) || typing && !typed && !field.confirmed {
			continue
		}
		field.pending, field.confirmed = false, false
		if field.unsaved() && field.issue == dateOK {
			due = append(due, field.ID)
		}
	}
	ok := true
	for _, id := range due {
		// Apply may change or rebuild the form, so the field is looked up again after each call.
		i := f.index(id)
		if i < 0 {
			continue
		}
		var v FormValue
		if !f.fields[i].Kind.secret() {
			v = f.fields[i].value()
		}
		problems := slices.Clone(f.apply(id, v.clone()))
		if i = f.index(id); i < 0 {
			continue
		}
		if len(problems) > 0 {
			for j := range problems {
				problems[j].Field = id
			}
			f.problems[id], ok = problems, false
			continue
		}
		delete(f.problems, id)
		switch field := &f.fields[i]; {
		case field.Kind.secret():
			field.Stored = true
			field.line.clear()
		case field.value().equal(v): // else Apply set another value
			field.initial = v
		}
	}
	return ok
}
