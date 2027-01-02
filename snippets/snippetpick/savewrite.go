package snippetpick

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"
	"github.com/castrowithcee/qatlas-kit/tui"
)

func (f *SaveForm) problem(field tui.FieldID, cause, next tui.TextID, args ...any) tui.FormProblem {
	return tui.FormProblem{Field: field, Cause: f.text.Lookup(cause, args...), NextStep: f.text.Lookup(next)}
}

// check returns what is wrong with e that a person can fix in the form.
func (f *SaveForm) check(e entry) (out []tui.FormProblem) {
	add := func(field tui.FieldID, cause, next tui.TextID, args ...any) {
		out = append(out, f.problem(field, cause, next, args...))
	}
	if e.Name == "" && !e.script {
		add(FieldName, TextProblemNameEmpty, TextProblemNameNext)
	}
	if e.script {
		if e.path == "" {
			add(FieldPath, TextProblemPathEmpty, TextProblemPathNext)
		} else if err := snippets.CheckScriptPath(e.path); err != nil {
			add(FieldPath, TextProblemPath, TextProblemPathNext, err.Error())
		}
	}
	if strings.TrimSpace(e.Command) == "" && !e.hidden {
		add(FieldText, TextProblemTextEmpty, TextProblemTextNext)
	} else if _, err := e.Needs(); err != nil && !e.script {
		cause, next := TextProblemQuoted, TextProblemQuotedNext
		if errors.Is(err, snippets.ErrPosition) {
			cause, next = TextProblemPosition, TextProblemPositionNext
		}
		add(FieldText, cause, next, err.Error())
	}
	if e.script {
		if _, err := e.info().Needs(); err != nil {
			add(FieldArgs, TextProblemArgs, TextProblemArgsNext, err.Error())
		}
	}
	if _, err := path.Match(e.Files, ""); err != nil {
		add(FieldFiles, TextProblemPattern, TextProblemPatternNext)
	}
	if f.own {
		// The scripts of others would run without the question their source needs, so none comes along unseen.
		for _, at := range f.missing {
			add(missingField(at), TextProblemOwnScript, TextProblemOwnScriptNext, at, nameOf(f.from))
		}
	}
	if len(out) > 0 {
		return out
	}
	// The rules of the format, before the first of several files is written.
	var err error
	if e.script {
		_, err = snippets.EditScriptInfo(nil, func(info *snippets.ScriptInfo) error { *info = e.info(); return nil })
	} else {
		_, err = snippets.EditSnippet([]byte("name: x\ntext: x\n"), func(sn *snippets.Snippet) error { *sn = e.Snippet; return nil })
	}
	if err != nil {
		add("", TextProblemWrite, TextProblemWriteNext, err.Error())
	}
	return out
}

// syntax says where the chosen shell finds a mistake in the command, or which one to choose instead, or nothing.
func (f *SaveForm) syntax(e entry) string {
	var wrong *snippets.SyntaxError
	if e.script || !errors.As(e.CheckSyntax(), &wrong) {
		return ""
	}
	label := func(shell string) string {
		i := slices.IndexFunc(shellChoices, func(c tui.Choice) bool { return c.ID == tui.ChoiceID(shell) })
		return f.text.Lookup(shellChoices[i].Label)
	}
	switch len(wrong.Fits) {
	case 0:
		return f.text.Lookup(TextWarnSyntax, label(cmp.Or(wrong.Dialect, snippets.ShellSh)), wrong.Line, wrong.Column)
	case 1:
		return f.text.Lookup(TextWarnDialect, label(wrong.Fits[0]))
	}
	return f.text.Lookup(TextWarnDialects, label(wrong.Fits[0]), label(wrong.Fits[1]))
}

// typed says why a shell may read a value of e as code where a person has the line in its input line, or nothing.
func (f *SaveForm) typed(e entry) string {
	if e.kind() != snippets.KindCommand {
		return ""
	}
	switch err := snippets.CheckTyped(e.Shell, e.Command); {
	case errors.Is(err, snippets.ErrComment):
		return f.text.Lookup(TextWarnComment)
	case errors.Is(err, snippets.ErrHistory):
		return f.text.Lookup(TextWarnHistory)
	}
	return ""
}

// secrets are the labels of the fields that seem to hold a password or a token.
func (f *SaveForm) secrets() (labels []string) {
	for _, field := range f.fields {
		v := f.val(field.ID)
		texts := append([]string{v.Text}, v.Tags...)
		label := field.LabelText
		if field.Label != "" {
			label = f.text.Lookup(field.Label)
		}
		if name, ok := variableOf(field.ID); ok {
			label = name + ", " + label
			if !strings.HasSuffix(string(field.ID), ":"+partComment) {
				for i, text := range texts {
					texts[i] = name + "=" + text // the name says what the value is
				}
			}
		}
		if slices.ContainsFunc(texts, snippetlist.LooksSecret) {
			labels = append(labels, label)
		}
	}
	return labels
}

// variableOf is the name of the variable a field belongs to.
func variableOf(id tui.FieldID) (string, bool) {
	rest, ok := strings.CutPrefix(string(id), "var:")
	name, _, _ := strings.Cut(rest, ":")
	return name, ok
}

// save writes the entry and reports whether it is written whole; where not, the reasons stand in the form, or a
// question is open.
func (f *SaveForm) save() bool {
	e := f.entry()
	if f.from != nil && !f.own && !f.partly && !f.Changed() {
		f.done(e, e.id, e.rev)
		return true
	}
	if problems := f.check(e); len(problems) > 0 {
		f.form.SetProblems(problems)
		return false
	}
	if labels := f.secrets(); len(labels) > 0 {
		if now := fmt.Sprintf("%#v", []any{e.Snippet, e.path, e.args, f.target().Name}); f.agreed != now {
			// The question is anew for every other content, so nothing is saved that nobody was asked about.
			_ = f.ask(tui.DialogSpec{Title: TextSecretTitle, Question: f.text.Lookup(TextSecretQuestion),
				Consequence: f.text.Lookup(TextSecretConsequence, strings.Join(labels, "; "), "{{token}}"),
				Answers:     []tui.Answer{{Action: f.spec.Confirm, Label: TextSecretYes}}},
				func() bool { f.agreed = now; return f.save() })
			return false
		}
	}
	err := f.write(e)
	if err == nil {
		f.form.SetProblems(nil)
		f.partly = false
		return true
	}
	f.partly = f.partly || errors.Is(err, snippets.ErrUnfinished)
	f.wrote = f.wrote || f.partly
	var problems []tui.FormProblem
	if f.partly {
		problems = append(problems, f.problem("", TextProblemPartly, TextProblemPartlyNext, err.Error()))
	}
	switch {
	case errors.Is(err, snippets.ErrScriptExists):
		problems = append(problems, f.problem(FieldPath, TextProblemPathUsed, TextProblemPathNext))
	case errors.Is(err, snippets.ErrChanged):
		renewed := f.renew()
		if f.partly {
			renewed = renewed[1:] // it says that nothing was written
		}
		problems = append(problems, renewed...)
	case !f.partly:
		problems = append(problems, f.problem("", TextProblemWrite, TextProblemWriteNext, err.Error()))
	}
	if err := f.build(); err != nil {
		problems = append(problems, f.problem("", TextProblemWrite, TextProblemWriteNext, err.Error()))
	}
	f.form.SetProblems(problems)
	return false
}

// write writes e into its source. A script that changes may take several files. What is written of it becomes base, so
// the next call goes on from there.
func (f *SaveForm) write(e entry) error {
	to, err := f.spec.List.Source(f.target().Name)
	if err != nil {
		return err
	}
	var of *snippets.Source
	if f.own {
		if of, err = f.spec.List.Source(f.from.Name); err != nil {
			return err
		}
	}
	if !e.script {
		var out snippets.Stored
		switch {
		case f.own:
			out, err = to.AddVersion(of, e.id, e.rev, e.Snippet)
		case f.from == nil:
			out, err = to.Add(e.Snippet)
		default:
			out, err = to.Change(e.id, e.rev, e.Snippet)
		}
		if err == nil {
			f.done(entry{Snippet: out.Snippet}, out.ID, out.Revision)
		}
		return err
	}
	var out snippets.StoredScript
	switch {
	case f.own:
		out, err = to.AddScriptVersion(of, e.id, e.rev, e.path, []byte(e.Command), e.info())
	case f.from == nil:
		out, err = to.AddScript(e.path, []byte(e.Command), e.info())
	default:
		out, err = f.changeScript(to, e)
	}
	if err == nil {
		f.done(scriptEntry(out, nil), out.Path, out.Revision)
	}
	return err
}

func (f *SaveForm) changeScript(to *snippets.Source, e entry) (snippets.StoredScript, error) {
	step := func(sc snippets.StoredScript, content string) entry {
		next := scriptEntry(sc, []byte(content))
		next.hidden = f.base.hidden
		f.renewWith(next)
		f.partly, f.wrote = true, true
		return f.entry()
	}
	if e.path != e.id {
		sc, err := to.RenameScript(e.id, e.rev, e.path)
		if err != nil {
			return sc, err
		}
		e = step(sc, f.base.Command)
	}
	if e.Command != f.base.Command {
		sc, err := to.WriteScript(e.id, e.rev, []byte(e.Command))
		if err != nil {
			return sc, err
		}
		e = step(sc, e.Command)
	}
	return to.ChangeScript(e.id, e.rev, e.info())
}

// done keeps what was saved. The entry is not yet as the list gives it.
func (f *SaveForm) done(e entry, id string, rev snippets.Revision) {
	to := f.target()
	out := snippetlist.Entry{Source: to.Name, Own: to.Own, ID: id, Name: e.Name, Tags: e.Tags, OS: e.OS}
	if e.script {
		out.Name = cmp.Or(e.Name, path.Base(id))
		out.Script = &snippets.StoredScript{Path: id, Revision: rev, ScriptInfo: e.info()}
	} else {
		out.Snippet = &snippets.Stored{ID: id, Revision: rev, Snippet: e.Snippet}
		if e.KindOf() == snippets.KindCommand {
			out.Shell = e.ShellOf()
		}
	}
	f.saved, f.wrote = &out, true
}

// renew takes what the source holds now in place of what the form changes, and says what became of it. The input stays.
func (f *SaveForm) renew() []tui.FormProblem {
	now, err := f.load()
	switch {
	case errors.Is(err, errGone):
		was := f.from
		f.all, f.from, f.own, f.old = now.all, nil, false, nil
		if len(f.targets()) == 0 {
			return []tui.FormProblem{f.problem("", TextNoSource, TextProblemWriteNext)}
		}
		if f.base.id, f.base.rev = "", ""; !was.Own {
			f.base.Replaces = ""
		}
		f.vals[FieldSource] = tui.FormValue{Choice: sourceChoice(was)}
		return []tui.FormProblem{{Cause: f.text.Lookup(TextProblemGone, nameOf(f.target()))}}
	case err != nil:
		return []tui.FormProblem{f.problem("", TextProblemWrite, TextProblemWriteNext, err.Error())}
	}
	f.all, f.from, f.own = now.all, now.from, now.own
	out := []tui.FormProblem{f.problem("", TextProblemChanged, TextProblemChangedNext)}
	for _, id := range f.renewWith(now.base) {
		if text, shown := f.shows(id, f.start[id]); shown {
			out = append(out, f.problem(id, TextProblemBoth, TextProblemBothNext, cut(text)))
		}
	}
	return out
}

// renewWith makes next what the form changes. A field the person did not change shows what next says, the others keep
// their input. It returns those of them that next changes too, to something else.
func (f *SaveForm) renewWith(next entry) (both []tui.FieldID) {
	now := f.valuesOf(next)
	ids := maps.Clone(now)
	maps.Copy(ids, f.start)
	maps.Copy(ids, f.vals)
	delete(ids, FieldSource)
	for _, id := range slices.Sorted(maps.Keys(ids)) {
		switch {
		case !f.edited(id):
			f.vals[id] = now[id]
		case !same(now[id], f.start[id]) && !same(now[id], f.val(id)):
			both = append(both, id)
		}
	}
	f.base, f.start = next, now
	return both
}

// shows is the value v of the field id in words, and whether the form has the field.
func (f *SaveForm) shows(id tui.FieldID, v tui.FormValue) (string, bool) {
	i := slices.IndexFunc(f.fields, func(field tui.FormField) bool { return field.ID == id })
	if i < 0 {
		return "", false
	}
	words := append([]string{v.Text}, v.Tags...)
	for _, c := range f.fields[i].Choices {
		if c.ID == v.Choice || slices.Contains(v.Selected, c.ID) {
			words = append(words, f.text.Lookup(c.Label))
		}
	}
	text := strings.Join(slices.DeleteFunc(words, func(w string) bool { return w == "" }), ", ")
	return cmp.Or(text, f.text.Lookup(tui.TextFormEmpty)), true
}
