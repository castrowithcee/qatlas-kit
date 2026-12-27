package tui

import "strings"

// formShown is the part of a form Settings shows: one section, or the matches of a search under the titles of their
// sections. Every other field is out of reach of the keys and keeps its value and its problems.
type formShown struct {
	section SectionID
	// hits are the matches of the search, nil for none, and then section counts.
	hits map[FieldID]bool
	// noLead leaves the lead of the section out.
	noLead bool
}

// titles reports whether the titles of the sections stand between the fields.
func (s *formShown) titles() bool { return s == nil || s.hits != nil }

// hides reports whether field i is no part of what the form shows.
func (f *Form) hides(i int) bool {
	switch {
	case f.shown == nil:
		return false
	case f.shown.hits != nil:
		return !f.shown.hits[f.fields[i].ID]
	}
	return f.fields[i].Section != f.shown.section
}

// saves reports whether the value of field i waits for a save. Without FormSpec.Apply every one does.
func (f *Form) saves(i int) bool { return f.apply == nil || f.saving[f.fields[i].Section] }

func (f *Form) anySaves() bool { return f.apply == nil || len(f.saving) > 0 }

// shownLead is the lead of the section shown and the sentence that says when its values take effect.
func (f *Form) shownLead() string {
	if f.shown.hits != nil || f.shown.noLead || f.focus < 0 {
		return ""
	}
	text, when := "", TextFormAtOnce
	if s, _ := f.section(f.shown.section); s.Lead != "" {
		text = f.text.Lookup(s.Lead) + " "
	}
	if f.saves(f.focus) {
		when = TextSettingsOnSave
	}
	return text + strings.TrimSpace(f.text.Lookup(when))
}

// show makes shown the part of the form on screen. The focus stays where its field is still shown, else it goes to the
// first field shown that takes input, and to none where there is none.
func (f *Form) show(shown *formShown) {
	f.shown = shown
	f.seen, f.away, f.scroll = formWindow{}, false, 0
	if f.focus >= 0 && f.takes(f.focus) {
		return
	}
	for i := range f.fields {
		if f.takes(i) {
			f.setFocus(i)
			return
		}
	}
	f.commitTags()
	f.open, f.capture, f.cal = false, false, false
	f.focus, f.btn = -1, -1
}

// discard puts the last saved value back into every field that waits for a save.
func (f *Form) discard() {
	for _, i := range f.changes() {
		field := &f.fields[i]
		if field.Kind.secret() {
			field.line.clear()
		} else {
			field.set(field.initial)
		}
		field.pending, field.edited, field.refused = false, false, false
		delete(f.problems, field.ID)
	}
	f.other, f.asked = nil, false
}
