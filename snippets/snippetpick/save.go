package snippetpick

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// SaveSpec is what the form for a new or a changed entry needs.
type SaveSpec struct {
	// Keys are the keys of the form. Save writes; enter never does.
	Keys tui.FormKeys
	// Confirm and Cancel answer the questions of the form: whether to save what looks like a password, and whether to
	// leave with changes; actions of the level tui.LevelConfirm.
	Confirm, Cancel tui.ActionID
	// List is the list of the sources, which the form loads. Required.
	List *snippetlist.List
	// Entry is the snippet or script to change, as Collection.Entries gives it. Nil makes a new one.
	Entry *snippetlist.Entry
	// Writable says which sources of others take changes, beside the own ones, which always do. Nil means none.
	Writable func(source string) bool
	// Command is the command a new entry starts with, such as the line a person typed. The person may edit it.
	Command string
	// Shell is the shell a new command starts with: snippets.ShellSh (also where empty) or snippets.ShellPowerShell.
	Shell string
	// Tool is the name of the tool the key field is for. Empty leaves the field out.
	Tool string
	// FieldLook draws the fields framed, the zero value, or flat, see tui.FieldLook.
	FieldLook tui.FieldLook
}

// SaveForm is the form that writes a new snippet or script into a source, or changes one. It satisfies tui.Modal, asks
// itself before it leaves with changes, and checks nothing the packages snippets and snippetlist do not.
type SaveForm struct {
	spec SaveSpec
	keys *tui.Keymap
	text tui.Translator
	form *tui.Form
	// dialog is the open question over the form, and yes what its answer Confirm does.
	dialog *tui.Dialog
	yes    func() bool

	all *snippetlist.Collection
	// base is what the form changes, as its source holds it, or what a new entry starts with. from is the source of
	// base, nil for a new entry, and own says that from takes no change, so the form makes an own version instead.
	base entry
	from *snippetlist.Source
	own  bool
	// old names what the form changes in the list, nil for a new entry.
	old *snippetlist.Entry

	// start are the values of base by field, and vals those of the person, also of fields that are not shown now.
	start, vals map[tui.FieldID]tui.FormValue
	// names are the variables the form shows, and missing the scripts the text refers to that are not there.
	names, missing []string
	// drawn tells which fields the form has, and fields are they.
	drawn  string
	fields []tui.FormField

	// agreed is the content a person agreed to save although it looks like it holds a password.
	agreed string
	// partly says that some files of a change are written, and wrote that a source changed at all.
	partly, wrote bool
	saved         *snippetlist.Entry
}

var _ tui.Modal = (*SaveForm)(nil)

// NewSaveForm checks spec, loads the list and returns the form. It rejects a missing key table, translator or list, a
// translator without the texts of Catalog, an unknown shell and what tui.NewForm and tui.NewDialog reject. The error
// is a text for the person where no source takes changes or the entry is gone, damaged or cannot be shown.
func NewSaveForm(spec SaveSpec, keys *tui.Keymap, text tui.Translator) (*SaveForm, error) {
	if keys == nil || text == nil || spec.List == nil {
		return nil, errors.New("the snippet form needs a key table, a translator and the list of the sources")
	}
	for id := range Catalog()[i18n.English] {
		if _, ok := text.Find(id); !ok {
			return nil, fmt.Errorf("the translator lacks the text %q; merge Catalog into the catalog of the application", id)
		}
	}
	if _, _, err := snippets.PlaceholdersFor(spec.Shell, ""); err != nil {
		return nil, err
	}
	f := &SaveForm{spec: spec, keys: keys, text: text, vals: map[tui.FieldID]tui.FormValue{}, old: spec.Entry}
	f.base.Snippet = snippets.Snippet{Command: spec.Command, Shell: spec.Shell}
	now, err := f.load()
	if errors.Is(err, errGone) {
		err = errors.New(text.Lookup(TextGone))
	}
	if err != nil {
		return nil, err
	}
	f.all, f.base, f.from, f.own = now.all, now.base, now.from, now.own
	if len(f.targets()) == 0 {
		return nil, errors.New(text.Lookup(TextNoSource))
	}
	// The question is built when it is asked; building it once here refuses keys it cannot work with.
	if err := f.askLeave(); err != nil {
		return nil, err
	}
	f.dialog = nil
	if err := f.build(); err != nil {
		return nil, err
	}
	return f, nil
}

// Saved is the entry that was written, once the save succeeded. Load the list for one to use.
func (f *SaveForm) Saved() (snippetlist.Entry, bool) {
	if f.saved == nil {
		return snippetlist.Entry{}, false
	}
	return *f.saved, true
}

// Changed reports whether something would be lost by leaving.
func (f *SaveForm) Changed() bool {
	return slices.ContainsFunc(f.fields, func(field tui.FormField) bool { return f.edited(field.ID) })
}

// held is what the sources hold.
type held struct {
	all  *snippetlist.Collection
	base entry
	from *snippetlist.Source
	own  bool
}

var errGone = errors.New("the entry is gone")

// load reads the sources and the entry the form changes. An errGone comes with the sources.
func (f *SaveForm) load() (now held, err error) {
	if now.all, err = f.spec.List.Load(); err != nil {
		return now, err
	}
	if f.old == nil {
		now.base = f.base
		return now, nil
	}
	i := slices.IndexFunc(now.all.Sources, func(s snippetlist.Source) bool { return s.Name == f.old.Source })
	if i < 0 {
		return now, errGone
	}
	now.from = &now.all.Sources[i]
	if now.from.Err != nil {
		return now, now.from.Err
	}
	now.own = !f.writable(now.from)
	if f.old.Script != nil {
		now.base, err = f.readScript(now.from)
	} else {
		now.base, err = f.readSnippet(now.from.Contents)
	}
	if now.own {
		now.base.Snippet = now.base.In(f.spec.List.Language())
		now.base.Replaces = now.from.Name + "/" + now.base.id
	}
	return now, err
}

func (f *SaveForm) readSnippet(c snippets.Contents) (entry, error) {
	id := f.old.ID
	if i := slices.IndexFunc(c.Snippets, func(s snippets.Stored) bool { return s.ID == id }); i >= 0 {
		return entry{Snippet: c.Snippets[i].Snippet, id: id, rev: c.Snippets[i].Revision}, nil
	}
	if i := slices.IndexFunc(c.Problems, func(p snippets.Problem) bool { return p.ID == id }); i >= 0 {
		return entry{}, c.Problems[i].Err
	}
	return entry{}, errGone
}

func (f *SaveForm) readScript(from *snippetlist.Source) (entry, error) {
	at := f.old.ID
	if f.base.id != "" {
		at = f.base.id // a rename may be done already
	}
	i := slices.IndexFunc(from.Contents.Scripts, func(s snippets.StoredScript) bool { return s.Path == at })
	if i < 0 {
		return entry{}, errGone
	}
	sc := from.Contents.Scripts[i]
	if sc.Err != nil {
		return entry{}, errors.New(f.text.Lookup(TextEditDamaged, reason(sc.Err)))
	}
	files, err := f.spec.List.Source(from.Name)
	if err != nil {
		return entry{}, err
	}
	content, err := files.ReadScript(sc.Path, sc.Revision)
	if err != nil {
		return entry{}, err
	}
	out := scriptEntry(sc, content)
	if out.hidden && !f.writable(from) {
		// Nobody could see what becomes a script of their own, which runs without a question.
		return entry{}, errors.New(f.text.Lookup(TextEditBinary))
	}
	return out, nil
}

func (f *SaveForm) writable(s *snippetlist.Source) bool {
	return s.Own || f.spec.Writable != nil && f.spec.Writable(s.Name)
}

// targets are the sources the form may write to: that of a changed entry, else the own ones and then the others that
// take changes, and for an own version only the own ones.
func (f *SaveForm) targets() (out []*snippetlist.Source) {
	if f.from != nil && !f.own {
		return []*snippetlist.Source{f.from}
	}
	for _, own := range []bool{true, false} {
		for i := range f.all.Sources {
			if s := &f.all.Sources[i]; s.Err == nil && s.Own == own && f.writable(s) && (own || !f.own) {
				out = append(out, s)
			}
		}
	}
	return out
}

// target is the source the form writes to.
func (f *SaveForm) target() *snippetlist.Source {
	targets := f.targets()
	for _, s := range targets {
		if sourceChoice(s) == f.val(FieldSource).Choice {
			return s
		}
	}
	return targets[0]
}

// ask opens a question over the form. What yes returns says whether the entry is saved, and without yes the answer
// Confirm leaves the form.
func (f *SaveForm) ask(spec tui.DialogSpec, yes func() bool) (err error) {
	k := f.spec.Keys
	spec.Answers = append(spec.Answers, tui.Answer{Action: f.spec.Cancel, Label: TextFormBack})
	spec.Default = f.spec.Cancel
	spec.Keys = tui.DialogKeys{Enter: k.Enter, Up: k.Up, Down: k.Down, PageUp: k.PageUp, PageDown: k.PageDown, First: k.First, Last: k.Last}
	f.dialog, err = tui.NewDialog(spec, f.keys, f.text)
	f.yes = yes
	return err
}

// askLeave asks before the changes are dropped.
func (f *SaveForm) askLeave() error {
	return f.ask(tui.DialogSpec{Title: tui.TextLeaveTitle, Question: f.text.Lookup(TextLeaveQuestion), Consequence: f.text.Lookup(tui.TextLeaveConsequence),
		Danger: f.spec.Confirm, Answers: []tui.Answer{{Action: f.spec.Confirm, Label: tui.TextKeyDiscard}}}, nil)
}

// answer handles the answer of the open question. Confirm to the one that leaves is the back key.
func (f *SaveForm) answer(id tui.ActionID, handled bool) (tui.ActionID, bool) {
	switch id {
	case f.spec.Confirm:
		yes := f.yes
		f.dialog = nil
		if yes == nil {
			return f.spec.Keys.Back, true
		}
		if yes() {
			return f.spec.Keys.Save, true
		}
		return "", true
	case f.spec.Cancel:
		f.dialog = nil
		return "", true
	}
	return "", handled
}

// take is what the form returned for an input: only a snippet that was written is an answer, and back only without
// changes.
func (f *SaveForm) take(act tui.ActionID, handled bool) (tui.ActionID, bool) {
	f.sync()
	switch act {
	case f.spec.Keys.Save:
		if !f.save() {
			return "", true
		}
	case f.spec.Keys.Back:
		if f.Changed() && f.askLeave() == nil {
			return "", true
		}
	}
	return act, handled
}

// Update handles a key. It returns Keys.Save once the entry is written, and Keys.Back where the person leaves; a refused
// save returns nothing and keeps every input.
func (f *SaveForm) Update(msg tea.KeyPressMsg) (tui.ActionID, bool) {
	if f.dialog != nil {
		answer, handled := f.dialog.Update(msg)
		if answer == "" && f.keys.Is(msg, f.spec.Keys.Back, f.dialog.Input()) {
			answer = f.spec.Cancel
		}
		return f.answer(answer, handled)
	}
	return f.take(f.form.Update(msg))
}

// Click handles a click on a target the form drew; the save button acts as the save key.
func (f *SaveForm) Click(r tui.MouseResult) (tui.ActionID, bool) {
	if f.dialog != nil {
		answer, handled := f.dialog.Click(r)
		if answer == "" && r.Item == "" && r.Action == f.spec.Keys.Back {
			answer = f.spec.Cancel
		}
		return f.answer(answer, handled)
	}
	act, handled := f.form.Click(r)
	if act == "" && !handled && r.Item == "" && r.Action != "" {
		act, handled = f.form.Act(r.Action) // a key of the key line
	}
	return f.take(act, handled)
}

// Unfolded reports whether a list of values is open, which closes at a click beside it; see tui.Form.Unfolded.
func (f *SaveForm) Unfolded() bool { return f.dialog == nil && f.form.Unfolded() }

// Paste inserts text into the focused field.
func (f *SaveForm) Paste(text string) bool {
	taken := f.part().Paste(text)
	f.sync()
	return taken
}

// part is what is open: the question or the form.
func (f *SaveForm) part() part {
	if f.dialog != nil {
		return f.dialog
	}
	return f.form
}

// Wheel scrolls the form.
func (f *SaveForm) Wheel(steps int) { f.part().Wheel(steps) }

// Input is the input focus the form reads keys in.
func (f *SaveForm) Input() tui.InputFocus { return f.part().Input() }

// Hints are the keys of the form for the footer or the key line.
func (f *SaveForm) Hints() []tui.Hint { return f.part().Hints() }

// View draws the form as the content of a workspace of width by height cells.
func (f *SaveForm) View(styles tui.Styles, width, height int) (string, []tui.Target) {
	return f.part().View(styles, width, height)
}

// Overlay draws the form as a framed window over screen, as tui.Form.Overlay does.
func (f *SaveForm) Overlay(styles tui.Styles, screen string, width, height int, room tui.Rect) (string, []tui.Target, bool) {
	return f.part().Overlay(styles, screen, width, height, room)
}

// part is what the parts of a window of this package have in common.
type part interface {
	Paste(text string) bool
	Wheel(steps int)
	Input() tui.InputFocus
	Hints() []tui.Hint
	View(styles tui.Styles, width, height int) (string, []tui.Target)
	Overlay(styles tui.Styles, screen string, width, height int, room tui.Rect) (string, []tui.Target, bool)
}

// cut is a text of others in a few words.
func cut(text string) string {
	if r := []rune(strings.Join(strings.Fields(text), " ")); len(r) > maxReason {
		return string(r[:maxReason]) + "…"
	}
	return text
}
