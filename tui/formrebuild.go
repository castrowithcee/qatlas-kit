package tui

import "slices"

// Rebuild replaces the fields, sections, buttons, title, lead, keys, CloseOutside, ClickFocuses, Creates
// and ButtonsBelow, and Apply of the form with spec, which it checks as NewForm does; for an error the form stays as it
// was. The key table and the translator stay those of NewForm. A field is kept when spec has a field with its ID and kind. A kept masked field keeps
// the text typed into it with its cursor, which Rebuild never hands back and never takes from spec; its
// Stored comes from spec. Every other kept field takes the value of spec, and where it holds that value already its
// cursor, selection, undo history and place in the rows stay too. Where spec has Apply the value of spec is the one in
// force, and an input not in force yet stays if the field of spec allows it. Changed still compares with the
// values of the first opening or of the last MarkSaved, new fields with their value in spec. The problems of
// kept fields stay, those of removed ones go. The focus stays on the field with its ID if that takes input, else it goes to the next
// field that takes input from the old place, else to the first; a focused button stays where spec has a
// button with its action. An open list of values, the calendar and the wait for a key end, advanced sections
// the person opened stay open if they remain. A request of a path field not yet taken is dropped, the
// numbering goes on so a late answer to it is stale.
func (f *Form) Rebuild(spec FormSpec) error {
	if err := checkSpec(spec, f.table); err != nil {
		return err
	}
	fresh := newFields(spec)
	kept := map[FieldID]bool{}
	for i := range fresh {
		n := &fresh[i]
		j := f.index(n.ID)
		if j < 0 || f.fields[j].Kind != n.Kind {
			continue
		}
		o := &f.fields[j]
		kept[n.ID] = true
		n.initial, n.refused, n.asked = o.initial, o.refused, o.asked
		n.typed, n.edited = o.typed, o.edited
		if n.Kind.secret() {
			n.line, n.cursor = o.line, o.cursor
			n.pending = o.pending
		} else if spec.Apply != nil {
			n.keepInput(o)
		} else if o.issue == dateOK && n.value().equal(o.value()) {
			n.keepEditing(o)
		}
	}
	oldID, oldAt, oldButton := FieldID(""), max(f.focus, 0), ActionID("")
	if f.focus >= 0 {
		oldID = f.fields[f.focus].ID
	}
	if f.btn >= 0 {
		oldButton = f.button(f.btn).Action
	}

	f.keys, f.sections, f.buttons = spec.Keys, slices.Clone(spec.Sections), orderButtons(spec.Buttons, spec.Keys)
	f.title, f.lead, f.outside, f.clickFocuses = spec.Title, spec.Lead, spec.CloseOutside, spec.ClickFocuses
	f.own, f.compact = spec.FieldLook, spec.Compact
	f.creates, f.buttonsBelow, f.bar = spec.Creates, spec.ButtonsBelow, barButtons(spec)
	f.apply, f.lastEnter, f.above, f.scrolls = spec.Apply, spec.Finish, spec.Above, spec.Scrolls
	for i := range f.fields {
		if f.fields[i].Kind.secret() && !kept[f.fields[i].ID] {
			f.fields[i].line.clear()
		}
	}
	f.fields, f.docs, f.load = fresh, nil, nil
	for id := range f.problems {
		if !kept[id] {
			delete(f.problems, id)
		}
	}
	for id := range f.pinned {
		if _, ok := f.section(id); !ok {
			delete(f.pinned, id)
		}
	}
	f.wirePaths()
	f.wireTags()
	f.focus, f.btn = -1, -1
	f.open, f.capture, f.cal = false, false, false
	f.peek, f.single = "", false
	if at := f.firstTaking(); at < 0 {
		// Nothing takes input any more: the first button has the focus, and the fields scroll from the top.
		f.scroll, f.maxScroll = 0, len(f.fields)
		if len(f.buttons) > 0 {
			f.btn = f.buttonAt(spec.Buttons[0].Action)
		}
	} else if !f.Focus(oldID) {
		for i := oldAt; i < len(f.fields); i++ {
			if f.takes(i) {
				at = i
				break
			}
		}
		f.setFocus(at)
	}
	if oldButton != "" {
		for _, j := range f.shownButtons() {
			if f.button(j).Action == oldButton {
				f.btn, f.load = j, nil
			}
		}
	}
	return nil
}

// keepEditing takes from o, the same field before Rebuild with the same value, how the person was editing it.
func (f *formField) keepEditing(o *formField) {
	f.line.textLine, f.tags = o.line.textLine, o.tags
	f.top, f.areaW = o.top, o.areaW
	f.cursor = min(o.cursor, max(len(f.Choices)-1, 0))
}

// SetTranslator replaces the translator, for a change of the language while the form is open. Focus, values, inputs,
// open sections and an open list of values stay, as do the finished texts of problems, warnings and statuses.
func (f *Form) SetTranslator(text Translator) { f.text = text }
