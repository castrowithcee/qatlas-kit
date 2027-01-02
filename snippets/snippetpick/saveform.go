package snippetpick

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The IDs of the fields of the form for an entry. Each variable has further ones.
const (
	FieldName    tui.FieldID = "name"
	FieldSource  tui.FieldID = "source"
	FieldKind    tui.FieldID = "kind"
	FieldPath    tui.FieldID = "path"
	FieldText    tui.FieldID = "text"
	FieldArgs    tui.FieldID = "args"
	FieldTags    tui.FieldID = "tags"
	FieldOS      tui.FieldID = "os"
	FieldShell   tui.FieldID = "shell"
	FieldFiles   tui.FieldID = "files"
	FieldConfirm tui.FieldID = "confirm"
	FieldKey     tui.FieldID = "key"

	// fieldInto and fieldHidden show what a person cannot change: the only source, and a script that is no text.
	fieldInto   tui.FieldID = "into"
	fieldHidden tui.FieldID = "hidden"

	sectionEntry tui.SectionID = "entry"
	sectionShow  tui.SectionID = "show"
	sectionMore  tui.SectionID = "more"

	kindScript = "script"
	// keepChoice leaves a reference to a missing script as it is.
	keepChoice tui.ChoiceID = "keep"
)

// The three fields of a variable.
const (
	partComment = "comment"
	partDefault = "default"
	partChoices = "choices"
)

func variableField(name, part string) tui.FieldID { return tui.FieldID("var:" + name + ":" + part) }

// missingField is the field that takes another script for the path at, which may hold any character.
func missingField(at string) tui.FieldID { return tui.FieldID("missing:" + strconv.QuoteToASCII(at)) }

func sourceChoice(s *snippetlist.Source) tui.ChoiceID { return tui.ChoiceID(valueMark + s.Name) }

// entry is a snippet or a script while it is changed. The Command of a script is its content.
type entry struct {
	snippets.Snippet
	script     bool
	path, args string
	// hidden says that the content of the script is no text, so the form neither shows nor changes it.
	hidden bool
	// id and rev are those of the file, empty for a new entry.
	id  string
	rev snippets.Revision
}

func scriptEntry(sc snippets.StoredScript, content []byte) entry {
	return entry{script: true, path: sc.Path, args: sc.Args, id: sc.Path, rev: sc.Revision,
		hidden: !utf8.Valid(content) || slices.Contains(content, 0),
		Snippet: snippets.Snippet{Name: sc.Name, Command: string(content), Tags: sc.Tags, OS: sc.OS, Files: sc.Files, Confirm: sc.Confirm,
			Variables: sc.Variables, Keys: sc.Keys, Replaces: sc.Replaces, Translations: sc.Translations}}
}

// info are the metadata of a script.
func (e entry) info() snippets.ScriptInfo {
	return snippets.ScriptInfo{Name: e.Name, Tags: e.Tags, OS: e.OS, Files: e.Files, Confirm: e.Confirm,
		Variables: e.Variables, Keys: e.Keys, Replaces: e.Replaces, Args: e.args, Translations: e.Translations}
}

func (e entry) kind() string {
	if e.script {
		return kindScript
	}
	return e.KindOf()
}

// asked are the values e asks for, also while it is still typed.
func (e entry) asked() []string {
	if e.script {
		return snippets.ScriptInfo{Args: e.args}.Names()
	}
	return e.Names()
}

// chips are the values a tag field can show: each once and none empty.
func chips(values []string) (out []string) {
	for _, v := range values {
		if v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

func same(a, b tui.FormValue) bool {
	return a.Text == b.Text && a.Choice == b.Choice && slices.Equal(a.Selected, b.Selected) && slices.Equal(a.Tags, b.Tags)
}

func yesNo(b bool) tui.ChoiceID {
	if b {
		return "yes"
	}
	return "no"
}

// valuesOf are the values of the fields that show e. A field that cannot show a value as it is shows what comes close,
// and entry leaves the value alone while a person does not change the field.
func (f *SaveForm) valuesOf(e entry) map[tui.FieldID]tui.FormValue {
	text := func(s string) tui.FormValue { return tui.FormValue{Text: s} }
	out := map[tui.FieldID]tui.FormValue{
		FieldName: text(e.Name), FieldKind: {Choice: tui.ChoiceID(e.kind())}, FieldPath: text(e.path), FieldArgs: text(e.args),
		FieldTags: {Tags: chips(e.Tags)}, FieldShell: {Choice: tui.ChoiceID(cmp.Or(e.DialectOf(), e.ShellOf()))}, FieldFiles: text(e.Files),
		FieldConfirm: {Choice: yesNo(e.Confirm)}, FieldKey: text(e.Keys[f.spec.Tool]),
	}
	if !e.hidden {
		out[FieldText] = text(e.Command)
	}
	var fits []tui.ChoiceID
	for _, c := range osChoices {
		if slices.Contains(e.OS, string(c.ID)) {
			fits = append(fits, c.ID)
		}
	}
	out[FieldOS] = tui.FormValue{Selected: fits}
	for name, v := range e.Variables {
		out[variableField(name, partComment)] = text(v.Comment)
		out[variableField(name, partDefault)] = text(v.Default)
		out[variableField(name, partChoices)] = tui.FormValue{Tags: chips(v.Choices)}
	}
	return out
}

// val is what stands in the field id, or would where it is not shown.
func (f *SaveForm) val(id tui.FieldID) tui.FormValue {
	if v, ok := f.vals[id]; ok {
		return v
	}
	return f.start[id]
}

// edited reports whether the person changed the field id.
func (f *SaveForm) edited(id tui.FieldID) bool { return !same(f.val(id), f.start[id]) }

// entry is base with every field the person changed, and with nothing else changed.
func (f *SaveForm) entry() entry {
	e := f.base
	take := func(id tui.FieldID, set func(v tui.FormValue)) {
		if f.edited(id) {
			set(f.val(id))
		}
	}
	take(FieldKind, func(v tui.FormValue) {
		e.script, e.Kind = v.Choice == kindScript, ""
		if v.Choice == snippets.KindText {
			e.Kind = snippets.KindText
		}
	})
	take(FieldName, func(v tui.FormValue) { e.Name = strings.TrimSpace(v.Text) })
	take(FieldText, func(v tui.FormValue) { e.Command = v.Text })
	take(FieldTags, func(v tui.FormValue) { e.Tags = v.Tags })
	take(FieldFiles, func(v tui.FormValue) { e.Files = strings.TrimSpace(v.Text) })
	take(FieldConfirm, func(v tui.FormValue) { e.Confirm = v.Choice == "yes" })
	take(FieldOS, func(v tui.FormValue) {
		e.OS = nil
		for _, id := range v.Selected {
			e.OS = append(e.OS, string(id))
		}
	})
	take(FieldShell, func(v tui.FormValue) {
		e.Shell, e.Dialect = "", ""
		switch shell := string(v.Choice); shell {
		case snippets.ShellPowerShell:
			e.Shell = shell
		case snippets.DialectBash, snippets.DialectZsh:
			e.Dialect = shell
		}
	})
	take(FieldKey, func(v tui.FormValue) {
		e.Keys = maps.Clone(e.Keys)
		if key := strings.TrimSpace(v.Text); key == "" {
			delete(e.Keys, f.spec.Tool)
		} else {
			if e.Keys == nil {
				e.Keys = map[string]string{}
			}
			e.Keys[f.spec.Tool] = key
		}
	})
	if e.script {
		take(FieldPath, func(v tui.FormValue) { e.path = strings.TrimSpace(v.Text) })
		take(FieldArgs, func(v tui.FormValue) { e.args = strings.TrimSpace(v.Text) })
	}
	if e.script || e.Kind == snippets.KindText {
		e.Shell, e.Dialect = "", "" // only a command has them
	}
	e.Variables = maps.Clone(e.Variables)
	for _, name := range e.asked() {
		v, was := e.Variables[name], false
		one := func(part string, set func(v tui.FormValue)) {
			take(variableField(name, part), func(v tui.FormValue) { was = true; set(v) })
		}
		one(partComment, func(in tui.FormValue) { v.Comment = strings.TrimSpace(in.Text) })
		one(partDefault, func(in tui.FormValue) { v.Default = in.Text })
		one(partChoices, func(in tui.FormValue) { v.Choices = in.Tags })
		if !was {
			continue
		}
		if e.Variables == nil {
			e.Variables = map[string]snippets.Variable{}
		}
		e.Variables[name] = v
		if v.Comment == "" && v.Default == "" && len(v.Choices) == 0 {
			delete(e.Variables, name)
		}
	}
	return e
}

var osChoices = []tui.Choice{{ID: snippets.OSLinux, Label: TextSystemLinux}, {ID: snippets.OSMacOS, Label: TextSystemMacOS},
	{ID: snippets.OSWindows, Label: TextSystemWindows}}

// shellChoices are the values of Snippet.Shell and, for ShellSh, of Snippet.Dialect.
var shellChoices = []tui.Choice{{ID: snippets.ShellSh, Label: TextChoiceSh}, {ID: snippets.DialectBash, Label: TextChoiceBash},
	{ID: snippets.DialectZsh, Label: TextChoiceZsh}, {ID: snippets.ShellPowerShell, Label: TextChoicePowerShell}}

// sync takes what a person typed and draws the fields that follow from it: a row for each variable, one for each
// missing script, and what belongs to the kind.
func (f *SaveForm) sync() {
	for id, v := range f.form.Values() {
		if id != fieldInto && id != fieldHidden {
			f.vals[id] = v
		}
	}
	for _, at := range f.missing {
		if to, ok := strings.CutPrefix(string(f.vals[missingField(at)].Choice), valueMark); ok {
			f.relink(at, to)
		}
		delete(f.vals, missingField(at))
	}
	f.follow()
	if f.shape() != f.drawn {
		if err := f.form.Rebuild(f.formSpec(f.val)); err != nil {
			f.form.SetProblems([]tui.FormProblem{f.problem("", TextProblemWrite, TextProblemWriteNext, err.Error())})
		}
	}
	f.warn()
}

// relink points the text from the script at to another one.
func (f *SaveForm) relink(at, to string) {
	e := f.entry()
	next, err := e.WithScript(at, to)
	if err != nil {
		f.form.SetProblems([]tui.FormProblem{{Field: FieldText, Cause: err.Error()}})
		return
	}
	f.vals[FieldText] = tui.FormValue{Text: next.Command}
	_ = f.form.SetValue(FieldText, f.vals[FieldText]) // a text area takes every text
	f.form.Focus(FieldText)
}

// follow finds out what the fields depend on.
func (f *SaveForm) follow() {
	e := f.entry()
	f.names, f.missing = e.asked(), nil
	if !e.script {
		f.missing = f.target().Contents.MissingScripts(e.Snippet)
	}
}

// shape changes whenever the form needs other fields.
func (f *SaveForm) shape() string {
	return fmt.Sprintf("%q", []any{f.val(FieldKind).Choice, f.target().Name, f.names, f.missing})
}

// build makes the form anew, so that its marks compare with what the source holds now.
func (f *SaveForm) build() error {
	f.start = f.valuesOf(f.base)
	if f.from == nil || f.own {
		f.start[FieldSource] = tui.FormValue{Choice: sourceChoice(f.targets()[0])}
	}
	f.follow()
	form, err := tui.NewForm(f.formSpec(func(id tui.FieldID) tui.FormValue { return f.start[id] }), f.keys, f.text)
	if err != nil {
		return err
	}
	for _, field := range f.fields {
		if f.edited(field.ID) {
			if err := form.SetValue(field.ID, f.val(field.ID)); err != nil {
				return err
			}
		}
	}
	if f.form != nil {
		form.Focus(f.form.Focused())
	}
	f.form = form
	f.warn()
	return nil
}

// formSpec is the form with the fields that follow from what stands in it, each with the value val gives.
func (f *SaveForm) formSpec(val func(tui.FieldID) tui.FormValue) tui.FormSpec {
	f.drawn, f.fields = f.shape(), nil
	k := f.spec.Keys
	e, creates := f.entry(), f.from == nil || f.own
	add := func(section tui.SectionID, field tui.FormField) *tui.FormField {
		if field.Kind != tui.FieldReadOnly {
			field.Value = val(field.ID)
		}
		field.Section = section
		f.fields = append(f.fields, field)
		return &f.fields[len(f.fields)-1]
	}
	// line takes text of one line, and of several where the file or the person has one there.
	line := func(section tui.SectionID, id tui.FieldID, label, hint tui.TextID) *tui.FormField {
		field := add(section, tui.FormField{ID: id, Kind: tui.FieldText, Label: label, Hint: hint})
		if strings.IndexFunc(f.start[id].Text+f.val(id).Text, unicode.IsControl) >= 0 {
			field.Kind, field.Rows = tui.FieldTextArea, valueRows
		}
		return field
	}
	sections := []tui.FormSection{{ID: sectionEntry, Title: TextSectionEntry}}

	line(sectionEntry, FieldName, TextFieldName, "")
	f.addSource(add)
	kinds := []tui.Choice{{ID: snippets.KindCommand, Label: TextKindCommand}, {ID: snippets.KindText, Label: TextKindText}}
	switch {
	case f.from == nil:
		add(sectionEntry, tui.FormField{ID: FieldKind, Kind: tui.FieldChoice, Label: TextFieldKind,
			Choices: append(kinds, tui.Choice{ID: kindScript, Label: TextKindScript})})
	case !f.base.script:
		add(sectionEntry, tui.FormField{ID: FieldKind, Kind: tui.FieldChoice, Label: TextFieldKind, Choices: kinds})
	}
	label := map[string]tui.TextID{snippets.KindCommand: TextFieldCommand, snippets.KindText: TextFieldText, kindScript: TextFieldScript}[e.kind()]
	if e.script {
		line(sectionEntry, FieldPath, TextFieldPath, TextHintPath)
	}
	if e.hidden {
		add(sectionEntry, tui.FormField{ID: fieldHidden, Kind: tui.FieldReadOnly, Label: label,
			Value: tui.FormValue{Text: f.text.Lookup(TextHiddenScript, len(f.base.Command))}})
	} else {
		add(sectionEntry, tui.FormField{ID: FieldText, Kind: tui.FieldTextArea, Label: label})
	}
	scripts := []tui.Choice{{ID: keepChoice, Label: TextMissingKeep}}
	for _, sc := range f.target().Contents.Scripts {
		scripts = append(scripts, tui.Choice{ID: tui.ChoiceID(valueMark + sc.Path), Text: sc.Path})
	}
	if len(scripts) > 1 {
		for _, at := range f.missing {
			add(sectionEntry, tui.FormField{ID: missingField(at), Kind: tui.FieldChoice, Label: TextFieldScript, Choices: scripts})
		}
	}
	asks := FieldText
	if e.script {
		asks = FieldArgs
		line(sectionEntry, FieldArgs, TextFieldArgs, "")
	}
	if len(f.names) == 0 {
		i := slices.IndexFunc(f.fields, func(field tui.FormField) bool { return field.ID == asks })
		f.fields[i].Note = f.text.Lookup(TextNoteAsks, "{{name}}")
		if e.kind() != snippets.KindText {
			f.fields[i].Note += " " + f.text.Lookup(TextNoteList, snippets.ListMark)
		}
	}
	for _, name := range f.names {
		section := tui.SectionID("var:" + name)
		sections = append(sections, tui.FormSection{ID: section, TitleText: f.text.Lookup(TextSectionVariable, name)})
		line(section, variableField(name, partComment), TextFieldComment, "")
		line(section, variableField(name, partDefault), TextFieldDefault, "")
		add(section, tui.FormField{ID: variableField(name, partChoices), Kind: tui.FieldTags, Label: TextFieldChoices, Hint: TextHintChoices})
	}
	sections = append(sections, tui.FormSection{ID: sectionShow, Title: TextSectionShow},
		tui.FormSection{ID: sectionMore, Title: TextSectionMore, Advanced: true})
	add(sectionShow, tui.FormField{ID: FieldTags, Kind: tui.FieldTags, Label: TextFieldTags, Hint: TextHintTags, Suggest: f.suggest})
	add(sectionShow, tui.FormField{ID: FieldOS, Kind: tui.FieldMultiple, Label: TextFieldOS, Choices: osChoices, Note: f.text.Lookup(TextNoteOS)})
	if e.kind() == snippets.KindCommand {
		add(sectionShow, tui.FormField{ID: FieldShell, Kind: tui.FieldChoice, Label: TextFieldShell, Hint: TextHintShell,
			Choices: shellChoices})
	}
	line(sectionMore, FieldFiles, TextFieldFiles, TextHintFiles)
	add(sectionMore, tui.FormField{ID: FieldConfirm, Kind: tui.FieldChoice, Label: TextFieldConfirm, Hint: TextHintConfirm,
		Choices: []tui.Choice{{ID: yesNo(false), Label: TextChoiceNo}, {ID: yesNo(true), Label: TextChoiceYes}}})
	if f.spec.Tool != "" {
		line(sectionMore, FieldKey, TextFieldKey, TextHintKey)
	}
	title := TextEditTitle
	if f.from == nil {
		title = TextSaveTitle
	}
	return tui.FormSpec{Title: title, Fields: f.fields, Sections: sections, Keys: k, Creates: creates,
		ButtonsBelow: true, Scrolls: true,
		Buttons: []tui.FormButton{{Action: k.Back, Label: TextFormCancel}, {Action: k.Save, Label: TextFormSave, Primary: true}}}
}

// addSource adds where the entry goes, if there is something to choose or to know.
func (f *SaveForm) addSource(add func(tui.SectionID, tui.FormField) *tui.FormField) {
	to, targets, note := f.target(), f.targets(), ""
	switch {
	case f.own:
		note = f.text.Lookup(TextNoteOwn, nameOf(f.from))
	case !to.Own:
		note = f.text.Lookup(TextNoteShared, nameOf(to))
	}
	if len(targets) == 1 {
		if note != "" {
			add(sectionEntry, tui.FormField{ID: fieldInto, Kind: tui.FieldReadOnly, Label: TextFieldSource, Value: tui.FormValue{Text: nameOf(to)}, Note: note})
		}
		return
	}
	var choices []tui.Choice
	for _, s := range targets {
		choices = append(choices, tui.Choice{ID: sourceChoice(s), Text: nameOf(s)})
	}
	add(sectionEntry, tui.FormField{ID: FieldSource, Kind: tui.FieldChoice, Label: TextFieldSource, Choices: choices, Note: note})
}

// suggest are the tags of all entries that begin with what is typed.
func (f *SaveForm) suggest(typed string) (out []string) {
	typed = strings.ToLower(strings.TrimSpace(typed))
	for _, tag := range f.all.Tags() {
		if strings.HasPrefix(strings.ToLower(tag), typed) {
			out = append(out, tag)
		}
	}
	return out
}

// warn says under the text what does not keep it from being saved: a script that is not there, a mistake in the syntax,
// and a comment that a shell may read as code.
func (f *SaveForm) warn() {
	var out []tui.FormWarning
	e := f.entry()
	for _, at := range f.missing {
		field, id := missingField(at), TextWarnMissing
		if len(f.target().Contents.Scripts) == 0 {
			field, id = FieldText, TextWarnMissingAll
		}
		out = append(out, tui.FormWarning{Field: field, Text: f.text.Lookup(id, at, nameOf(f.target()))})
	}
	for _, why := range []string{f.syntax(e), f.typed(e)} {
		if why != "" {
			out = append(out, tui.FormWarning{Field: FieldText, Text: why})
		}
	}
	f.form.SetWarnings(out)
}
