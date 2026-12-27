package snippetpick

import (
	"cmp"
	"errors"
	"path"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The IDs of the fields of the form that saves a snippet.
const (
	FieldName    tui.FieldID = "name"
	FieldCommand tui.FieldID = "command"
	FieldTags    tui.FieldID = "tags"
	FieldFiles   tui.FieldID = "files"
	FieldConfirm tui.FieldID = "confirm"
	FieldKey     tui.FieldID = "key"
	FieldShell   tui.FieldID = "shell"
)

// SaveSpec is what the form that saves a command as a snippet needs.
type SaveSpec struct {
	// Keys are the keys of the form. Save writes the snippet; enter never does.
	Keys tui.FormKeys
	// File is the collection the snippet is added to. Required.
	File *snippets.File
	// Seen is the revision of the collection a person saw, from snippets.File.Load. With it a change made
	// since then refuses the save, which then loads the revision again and asks to save once more; nil
	// adds to whatever the file holds now.
	Seen *snippets.Revision
	// Command is the command the form starts with, such as the line a person typed. The person may edit it.
	Command string
	// Shell is the shell the form starts with: snippets.ShellSh (also where empty) or snippets.ShellPowerShell.
	Shell string
	// Tool is the name of the tool the key field is for. Empty leaves the field out.
	Tool string
	// FieldLook draws the fields framed, the zero value, or flat, see tui.FieldLook.
	FieldLook tui.FieldLook
}

// SaveForm is the form that saves a command as a snippet with name, tags, pattern, confirmation and key. It
// satisfies tui.Modal and checks nothing the snippets package does not: it only shows what that refuses.
type SaveForm struct {
	spec  SaveSpec
	form  *tui.Form
	text  tui.Translator
	seen  snippets.Revision
	saved *snippets.Snippet
}

var _ tui.Modal = (*SaveForm)(nil)

// NewSaveForm checks spec and returns the form. It rejects a missing key table, translator or file, a
// translator without the texts of Catalog, and what tui.NewForm rejects, such as a command with a control
// character.
func NewSaveForm(spec SaveSpec, keys *tui.Keymap, text tui.Translator) (*SaveForm, error) {
	if keys == nil || text == nil || spec.File == nil {
		return nil, errors.New("the snippet form needs a key table, a translator and a file")
	}
	for id := range Catalog()[i18n.English] {
		if _, ok := text.Find(id); !ok {
			return nil, errors.New("the translator lacks the text " + string(id) + "; merge Catalog into the catalog of the application")
		}
	}
	if _, _, err := snippets.PlaceholdersFor(spec.Shell, ""); err != nil {
		return nil, err
	}
	field := func(id tui.FieldID, label, hint tui.TextID, value string) tui.FormField {
		return tui.FormField{ID: id, Kind: tui.FieldText, Label: label, Hint: hint, Value: tui.FormValue{Text: value}}
	}
	fields := []tui.FormField{
		field(FieldName, TextFieldName, TextHintName, ""),
		field(FieldCommand, TextFieldCommand, TextHintCommand, spec.Command),
		field(FieldTags, TextFieldTags, TextHintTags, ""),
		field(FieldFiles, TextFieldFiles, TextHintFiles, ""),
		{ID: FieldConfirm, Kind: tui.FieldChoice, Label: TextFieldConfirm, Hint: TextHintConfirm,
			Choices: []tui.Choice{{ID: "no", Label: TextChoiceNo}, {ID: "yes", Label: TextChoiceYes}}, Value: tui.FormValue{Choice: "no"}},
		{ID: FieldShell, Kind: tui.FieldChoice, Label: TextFieldShell, Hint: TextHintShell,
			Choices: []tui.Choice{{ID: snippets.ShellSh, Label: TextChoiceSh}, {ID: snippets.ShellPowerShell, Label: TextChoicePowerShell}},
			Value:   tui.FormValue{Choice: tui.ChoiceID(cmp.Or(spec.Shell, snippets.ShellSh))}},
	}
	if spec.Tool != "" {
		fields = append(fields, field(FieldKey, TextFieldKey, TextHintKey, ""))
	}
	form, err := tui.NewForm(tui.FormSpec{
		Title: TextSaveTitle, Lead: TextSaveLead, Fields: fields, Keys: spec.Keys, Creates: true, FieldLook: spec.FieldLook,
		Buttons: []tui.FormButton{{Action: spec.Keys.Save, Label: tui.TextKeySave, Primary: true}},
	}, keys, text)
	if err != nil {
		return nil, err
	}
	f := &SaveForm{spec: spec, form: form, text: text}
	if spec.Seen != nil {
		f.seen = *spec.Seen
	}
	return f, nil
}

// Saved is the snippet that was written, once the save succeeded.
func (f *SaveForm) Saved() (snippets.Snippet, bool) {
	if f.saved == nil {
		return snippets.Snippet{}, false
	}
	return *f.saved, true
}

func (f *SaveForm) problem(field tui.FieldID, cause, next tui.TextID, args ...any) tui.FormProblem {
	return tui.FormProblem{Field: field, Cause: f.text.Lookup(cause, args...), NextStep: f.text.Lookup(next)}
}

// snippet reads the fields into a snippet.
func (f *SaveForm) snippet() snippets.Snippet {
	v := f.form.Values()
	s := snippets.Snippet{
		Name: strings.TrimSpace(v[FieldName].Text), Command: strings.TrimSpace(v[FieldCommand].Text),
		Files: strings.TrimSpace(v[FieldFiles].Text), Confirm: v[FieldConfirm].Choice == "yes",
	}
	if sh := v[FieldShell].Choice; sh != snippets.ShellSh {
		s.Shell = string(sh)
	}
	for _, tag := range strings.Split(v[FieldTags].Text, ",") {
		if tag = strings.TrimSpace(tag); tag != "" {
			s.Tags = append(s.Tags, tag)
		}
	}
	if key := strings.TrimSpace(v[FieldKey].Text); key != "" && f.spec.Tool != "" {
		s.Keys = map[string]string{f.spec.Tool: key}
	}
	return s
}

// check returns what is wrong with s that a person can fix in the form.
func (f *SaveForm) check(s snippets.Snippet) []tui.FormProblem {
	var out []tui.FormProblem
	if s.Name == "" {
		out = append(out, f.problem(FieldName, TextProblemNameEmpty, TextProblemNameNext))
	}
	if s.Command == "" {
		out = append(out, f.problem(FieldCommand, TextProblemCommandEmpty, TextProblemCommandNext))
	} else if _, _, err := snippets.PlaceholdersFor(s.Shell, s.Command); err != nil {
		cause, next := TextProblemQuoted, TextProblemQuotedNext
		if errors.Is(err, snippets.ErrPosition) {
			cause, next = TextProblemPosition, TextProblemPositionNext
		} else if errors.Is(err, snippets.ErrNoScript) {
			cause, next = TextProblemScript, TextProblemScriptNext
		}
		out = append(out, f.problem(FieldCommand, cause, next, err.Error()))
	}
	if _, err := path.Match(s.Files, ""); err != nil {
		out = append(out, f.problem(FieldFiles, TextProblemPattern, TextProblemPatternNext))
	}
	return out
}

// save writes the snippet and reports whether it did; where not, the problems stand in the form.
func (f *SaveForm) save() bool {
	s := f.snippet()
	if problems := f.check(s); len(problems) > 0 {
		f.form.SetProblems(problems)
		return false
	}
	var err error
	if f.spec.Seen != nil {
		err = f.spec.File.ApplyFrom(f.seen, snippets.Add(s))
	} else {
		err = f.spec.File.Apply(snippets.Add(s))
	}
	var problem tui.FormProblem
	switch {
	case err == nil:
		f.form.SetProblems(nil)
		f.saved = &s
		return true
	case errors.Is(err, snippets.ErrExists):
		problem = f.problem(FieldName, TextProblemNameUsed, TextProblemNameNext)
	case errors.Is(err, snippets.ErrChanged):
		// Nothing was written. Take the revision of what is there now, so the next save is based on it.
		if _, rev, lerr := f.spec.File.Load(); lerr == nil {
			f.seen = rev
			problem = f.problem("", TextProblemChanged, TextProblemChangedNext)
			break
		}
		fallthrough
	default:
		problem = f.problem("", TextProblemWrite, TextProblemWriteNext, err.Error())
	}
	f.form.SetProblems([]tui.FormProblem{problem})
	return false
}

// take lets a save the form reports run before it is an answer: only a snippet that was written is one.
func (f *SaveForm) take(act tui.ActionID, handled bool) (tui.ActionID, bool) {
	if act != "" && act == f.spec.Keys.Save && !f.save() {
		return "", true
	}
	return act, handled
}

// Update handles a key. It returns Keys.Save once the snippet is written; a refused save returns nothing and
// keeps every input.
func (f *SaveForm) Update(msg tea.KeyPressMsg) (tui.ActionID, bool) {
	return f.take(f.form.Update(msg))
}

// Click handles a click on a target the form drew; the save button acts as the save key.
func (f *SaveForm) Click(r tui.MouseResult) (tui.ActionID, bool) { return f.take(f.form.Click(r)) }

// Unfolded reports whether a list of values is open, which closes at a click beside it; see tui.Form.Unfolded.
func (f *SaveForm) Unfolded() bool { return f.form.Unfolded() }

// Wheel scrolls the form.
func (f *SaveForm) Wheel(steps int) { f.form.Wheel(steps) }

// Paste inserts text into the focused field.
func (f *SaveForm) Paste(text string) bool { return f.form.Paste(text) }

// Input is the input focus the form reads keys in.
func (f *SaveForm) Input() tui.InputFocus { return f.form.Input() }

// Hints are the keys of the form for the footer or the key line.
func (f *SaveForm) Hints() []tui.Hint { return f.form.Hints() }

// View draws the form as the content of a workspace of width by height cells.
func (f *SaveForm) View(styles tui.Styles, width, height int) (string, []tui.Target) {
	return f.form.View(styles, width, height)
}

// Overlay draws the form as a framed window over screen, as tui.Form.Overlay does.
func (f *SaveForm) Overlay(styles tui.Styles, screen string, width, height int, room tui.Rect) (string, []tui.Target, bool) {
	return f.form.Overlay(styles, screen, width, height, room)
}
