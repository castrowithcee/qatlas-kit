package snippetpick

import (
	"errors"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// openForm opens the form if id is the action for a new entry or for the marked one, and reports whether it is.
func (p *Picker) openForm(id tui.ActionID) bool {
	k := p.spec.Keys
	if id == "" || id != k.New && id != k.Edit {
		return false
	}
	p.failure, p.said = "", ""
	if id == k.New {
		p.write(nil)
		return true
	}
	marked, _ := p.list.Selected()
	if o, ok := p.offers[marked]; ok {
		p.edit(o)
	} else {
		p.failure = p.text.Lookup(TextEditNone)
	}
	return true
}

// changes reports whether the form changes o itself and makes no own version of it.
func (p *Picker) changes(o offer) bool {
	return p.spec.Keys.Edit != "" && (o.from.Own || p.spec.Writable != nil && p.spec.Writable(o.entry.Source))
}

func (p *Picker) edit(o offer) { p.write(&o.entry) }

// form are the keys as the form reads them.
func (k Keys) form() tui.FormKeys {
	l := k.List
	return tui.FormKeys{Up: l.Up, Down: l.Down, Next: k.Next, Prev: k.Prev, PageUp: l.PageUp, PageDown: l.PageDown, Left: l.Left, Right: l.Right,
		First: l.First, Last: l.Last, Enter: l.Enter, Toggle: k.Toggle, Save: k.Save, Back: l.Back}
}

// checkForm returns what keeps the form from working with these keys, or nil also where none of its own is set.
func (k Keys) checkForm(keys *tui.Keymap, text tui.Translator) error {
	own := []tui.ActionID{k.New, k.Edit, k.Save, k.Toggle}
	switch set := slices.DeleteFunc(slices.Clone(own), func(id tui.ActionID) bool { return id == "" }); {
	case len(set) == 0:
		return nil
	case len(set) < len(own):
		return errors.New("the form needs all of the new, edit, save and toggle keys")
	}
	others := []tui.ActionID{k.List.Enter, k.List.Back, k.Next, k.Prev, k.Confirm, k.Cancel, k.Save, k.Toggle}
	for i, id := range own[:2] {
		if slices.Contains(append(others, own[:i]...), id) || len(keys.Hints([]tui.Hint{{Action: id, Label: TextButtonNew}}, tui.InputText, text)) == 0 {
			return fmt.Errorf("the key %q opens the form, so it needs a key of its own that types no character", id)
		}
	}
	_, err := tui.NewForm(tui.FormSpec{Keys: k.form(), Fields: []tui.FormField{{ID: FieldOS, Kind: tui.FieldMultiple, Label: TextFieldOS, Choices: osChoices}}}, keys, text)
	return err
}

// write opens the form for e, or for a new entry. Where there can be none, the reason stands above the list.
func (p *Picker) write(e *snippetlist.Entry) {
	form, err := NewSaveForm(SaveSpec{List: p.spec.List, Entry: e, Writable: p.spec.Writable, Shell: p.spec.Shell, Tool: p.spec.Tool,
		FieldLook: p.spec.FieldLook, Confirm: p.spec.Keys.Confirm, Cancel: p.spec.Keys.Cancel, Keys: p.spec.Keys.form()}, p.keys, p.text)
	if err != nil {
		p.failure = p.text.Lookup(TextEditFailed, err.Error())
		return
	}
	p.save, p.stage = form, stageForm
}

// onForm takes what the form returned for an input.
func (p *Picker) onForm(act tui.ActionID, handled bool) (tui.ActionID, bool) {
	if act != p.spec.Keys.Save && act != p.spec.Keys.List.Back {
		return "", handled
	}
	form := p.save
	p.toList()
	saved, ok := form.Saved()
	if ok && p.spec.Saved != nil {
		p.spec.Saved(saved) // also where the list cannot be read again, as the file is written
	}
	if form.wrote {
		if err := p.load(); err != nil {
			p.fail(err)
			return "", true
		}
	}
	if ok {
		p.reveal(saved)
		if why := form.typed(form.entry()); why != "" {
			p.failure = why
		}
	}
	return "", true
}

// reveal marks the entry that was saved. Where the search or a filter hides it, they go first.
func (p *Picker) reveal(e snippetlist.Entry) {
	id := tui.ItemID(e.Key())
	if _, ok := p.offers[id]; !ok {
		p.said = p.text.Lookup(TextSavedHidden, e.Name)
		return
	}
	p.said = p.text.Lookup(TextSaved, e.Name)
	if p.list.Select(id) || p.searchFor("", id) {
		return
	}
	p.all = true
	err := p.load()
	p.all = false
	if err == nil && !p.list.Select(id) {
		p.searchFor(e.Name, id) // what others share is listed without a search only once it was used
	}
}

// searchFor searches for text and marks the entry id, and reports whether it shows.
func (p *Picker) searchFor(text string, id tui.ItemID) bool {
	p.list.SetFilter(text)
	p.narrow()
	return p.list.Select(id)
}
