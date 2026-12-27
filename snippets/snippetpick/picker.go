package snippetpick

import (
	"cmp"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// Keys are the actions of the key table the picker reads.
type Keys struct {
	// List are the keys of the list. Every one is required except Search and Toggle: the list filters as
	// typed, so letters go into the filter and none of these keys may be a letter. Enter chooses, Back
	// clears the filter, and without one it cancels. On the page of the values all of them act as in a tui.Form: Enter
	// goes to the next field and in the last one takes the entry, Back leads to the list.
	List tui.ListKeys
	// Next leads from the search to the filters above the rows and from one to the next, Prev back, such as tab and
	// shift+tab, and both between the fields of the values. Neither may be a letter.
	Next, Prev tui.ActionID
	// Confirm and Cancel answer the question of a snippet that asks before it is used; actions of the level
	// tui.LevelConfirm. Confirm is also the button that takes the values.
	Confirm, Cancel tui.ActionID
}

// Spec is what the picker shows and the keys it reads.
type Spec struct {
	Keys Keys
	// List is the list of the sources, which the picker loads. Required.
	List *snippetlist.List
	// Runs says that the application runs the result at once, without a person who sees it in a command line first. The
	// picker then asks snippetlist.List.Check right before it is done, and shows a content of others in full before
	// a person agrees to it.
	Runs bool
	// System is the system of the target, one of the OS values of package snippets. The list leaves out what is for
	// other systems until the person says otherwise. Empty means that it is not known, and nothing is left out.
	System string
	// Target says where the script of a source lies and on which system it runs. Without it a script runs from its file
	// in the source, on this computer. An empty path means that file too, an empty system the one of System.
	Target func(source string, script snippets.StoredScript) snippets.Target
	// Entries are what the tool hands over for {}, such as the selected file names.
	Entries []string
	// Filter is the text the filter starts with.
	Filter string
	// Save is the action of the key that saves a command as a snippet; the empty list names it. Optional.
	Save tui.ActionID
	// Shell is the shell that runs at the target: snippets.ShellSh (also where empty) or
	// snippets.ShellPowerShell. Commands written for another shell are not listed.
	Shell string
	// FieldLook draws the filter and the input of a value framed, the zero value, or flat, see tui.FieldLook.
	FieldLook tui.FieldLook
}

// Result is what the picker hands back: the entry and its values as a call and as a line. The call depends on the
// entry:
//
//   - a command for sh: Script and Args, for `sh -c script sh args...`
//   - a command for PowerShell: Args and Env, for powershell.exe or pwsh
//   - a script: Program, Args and Env, to be started without a shell
//   - a text: none, only Line
type Result struct {
	Entry  snippetlist.Entry
	Values snippets.Values
	// Script and Args are those of snippets.Script. Args and Env are those of snippets.PowerShell, where Env is to be
	// added to the environment. Program, Args and Env are those of snippets.StoredScript.Call.
	Script  string
	Program string
	Args    []string
	Env     []string
	// Line is the command or the call of the script for a terminal, to show or edit, or the finished text. Before it
	// goes to the input line of a shell, snippets.CheckTyped says whether that keeps the values of a command apart.
	// ListAt is the byte position of the first {} of a command in it, or -1.
	Line   string
	ListAt int
}

type stage uint8

const (
	stageList stage = iota
	stageValues
	stageConfirm
	stageDone
)

// Picker lists the snippets and scripts of all sources, narrows them as the person types and filters, takes the values
// of the placeholders on one page and, where the list or the entry says so, whether to use it. It satisfies tui.Modal,
// so it opens on a tui.WindowStack, and draws without the alternate screen, so a program may put it under the input
// line. It never runs a command: Result is data for the application.
type Picker struct {
	spec Spec
	keys *tui.Keymap
	text tui.Translator
	list *tui.List
	bar  *filterBar

	// loaded is what the list of the application gave, or empty with err as the reason, and view what is shown of it.
	loaded *snippetlist.Collection
	err    error
	view   snippetlist.View
	asked  asked
	offers map[tui.ItemID]offer
	// skipped counts the entries with an invalid pattern or placeholder and unfit those whose pattern matches nothing.
	skipped, unfit int

	stage  stage
	dialog *tui.Dialog
	form   *tui.Form
	cur    offer
	// values are what stands in the fields of cur. They stay while the picker is open, so choosing the same entry again
	// shows them.
	values map[string]string
	result *Result
	// opener is the action whose key opened the question, where that key answers it too.
	opener tui.ActionID
	// changed says that the entry changed since it was chosen, reloads how often, and foreign that the open question
	// shows a content of others.
	changed, foreign bool
	reloads          int
	// inShell says that Shell decides when the line leaves and so when the entry counts as used.
	inShell bool
	// failure is why the last choice could not be used, shown above the list.
	failure string
}

var _ tui.Modal = (*Picker)(nil)

// New checks spec, loads the list and returns the picker at it. It rejects a missing list, key table or translator, a
// translator without the texts of Catalog, an unknown shell or system, a confirm, cancel, next or prev key that is no
// action of the key table or is another key of the picker, and what tui.NewList, tui.NewFilterBar, tui.NewForm and
// tui.NewDialog reject.
func New(spec Spec, keys *tui.Keymap, text tui.Translator) (*Picker, error) {
	if keys == nil || text == nil {
		return nil, errors.New("the snippet picker needs a key table and a translator")
	}
	if spec.List == nil {
		return nil, errors.New("the snippet picker needs the list of the sources")
	}
	if _, _, err := snippets.PlaceholdersFor(spec.Shell, ""); err != nil {
		return nil, err
	}
	if _, known := systems[spec.System]; !known && spec.System != "" {
		return nil, fmt.Errorf("unknown system %q", spec.System)
	}
	for id := range Catalog()[i18n.English] {
		if _, ok := text.Find(id); !ok {
			return nil, fmt.Errorf("the translator lacks the text %q; merge Catalog into the catalog of the application", id)
		}
	}
	k, l := spec.Keys, spec.Keys.List
	used := map[tui.ActionID]bool{}
	for _, id := range []tui.ActionID{l.Up, l.Down, l.PageUp, l.PageDown, l.First, l.Last, l.Left, l.Right, l.Enter, l.Back, l.Toggle} {
		used[id] = true
	}
	var errs []error
	for _, o := range []struct {
		name string
		id   tui.ActionID
	}{{"confirm", k.Confirm}, {"cancel", k.Cancel}, {"next", k.Next}, {"prev", k.Prev}} {
		if _, known := keys.KeyLabel(o.id); !known {
			errs = append(errs, fmt.Errorf("the %s key %q is no action of the key table", o.name, o.id))
		} else if used[o.id] {
			errs = append(errs, fmt.Errorf("the %s key %q is another key of the picker", o.name, o.id))
		}
		used[o.id] = true
	}
	if spec.Save != "" {
		if _, known := keys.KeyLabel(spec.Save); !known {
			errs = append(errs, fmt.Errorf("the save key %q is no action of the key table", spec.Save))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	list, err := tui.NewList(tui.ListSpec{
		Columns: []tui.Column{{Title: TextColName}, {Title: TextColKind, Dimmed: true, Optional: true},
			{Title: TextColCommand, Flex: true, Tone: tone}, {Title: TextColTags, Dimmed: true, Optional: true}},
		Keys: l, Search: tui.SearchAsTyped, Outline: true, Empty: TextEmptyBare, Title: TextTitle, FieldLook: spec.FieldLook,
	}, keys, text)
	if err != nil {
		return nil, err
	}
	p := &Picker{spec: spec, keys: keys, text: text, list: list}
	// The page and the question are built when they are asked for; building them once here refuses keys they cannot
	// work with.
	example := offer{entry: snippetlist.Entry{Snippet: &snippets.Stored{}}, names: []string{"example"}}
	if _, err := p.valuesForm(example); err != nil {
		return nil, err
	}
	if _, err := p.confirmDialog(example, "example", nil); err != nil {
		return nil, err
	}
	if err := p.load(); err != nil {
		return nil, err
	}
	list.SetFilter(spec.Filter)
	p.narrow()
	return p, nil
}

// Result is the chosen snippet in both forms of the call once the picker is done, else false.
func (p *Picker) Result() (Result, bool) {
	if p.result == nil {
		return Result{}, false
	}
	return *p.result, true
}

// Done reports whether an entry is chosen and its values are given.
func (p *Picker) Done() bool { return p.stage == stageDone }

// fail goes back to the list and says why the snippet cannot be used.
func (p *Picker) fail(err error) {
	p.toList()
	p.failure = p.text.Lookup(TextUnusable, err.Error())
}

// choose opens the page with the values of the entry with the given ID, or goes on where it needs none.
func (p *Picker) choose(id tui.ItemID) {
	o, ok := p.offers[id]
	if !ok {
		return
	}
	p.failure = p.unusable(o)
	if p.failure != "" {
		return
	}
	if p.cur.entry.Key() != o.entry.Key() {
		p.values = nil
	}
	p.cur, p.changed, p.reloads, p.opener = o, false, 0, ""
	open := p.decide
	if len(o.names) > 0 {
		open = func() error { return p.openValues("") }
	}
	if err := open(); err != nil {
		p.fail(err)
	}
}

func (p *Picker) target(sc snippets.StoredScript) snippets.Target {
	var at snippets.Target
	if p.spec.Target != nil {
		at = p.spec.Target(p.cur.entry.Source, sc)
	}
	at.OS = cmp.Or(at.OS, p.spec.System)
	return at
}

// place is the file of a script where the entry runs, or empty where nobody says it.
func (p *Picker) place(sc snippets.StoredScript) string {
	at := p.target(sc)
	if at.Path == "" && (at.OS == "" || at.OS == snippets.SystemHere()) {
		return sc.File
	}
	return at.Path
}

func (p *Picker) snippetValues(named map[string]string) (v snippets.Values, err error) {
	v = snippets.Values{List: p.cur.list, Named: named}
	if sn := p.cur.entry.Snippet; sn != nil {
		v.Scripts, err = p.cur.from.Contents.ScriptFiles(sn.Snippet, p.place)
	}
	return v, err
}

// line is Result.Line and Result.ListAt with the values named.
func (p *Picker) line(named map[string]string) (line string, at int, err error) {
	v, err := p.snippetValues(named)
	if err != nil {
		return "", -1, err
	}
	e := p.cur.entry
	switch {
	case e.Script != nil:
		line, err = e.Script.Line(p.spec.Shell, p.target(*e.Script), v)
		return line, -1, err
	case e.Snippet.KindOf() == snippets.KindText:
		line, err = snippets.Text(e.Snippet.Command, v)
		return line, -1, err
	}
	return snippets.LineFor(e.Snippet.Shell, e.Snippet.Command, v)
}

func (p *Picker) finish() error {
	v, err := p.snippetValues(p.values)
	if err != nil {
		return err
	}
	e := p.cur.entry
	res := &Result{Entry: e, Values: v}
	switch {
	case e.Script != nil:
		var call snippets.Call
		call, err = e.Script.Call(p.target(*e.Script), v)
		res.Program, res.Args, res.Env = call.Program, call.Args, call.Env
	case e.Snippet.KindOf() == snippets.KindText:
	case e.Snippet.ShellOf() == snippets.ShellPowerShell:
		res.Args, res.Env, err = snippets.PowerShell(e.Snippet.Command, v)
	default:
		res.Script, res.Args, err = snippets.Script(e.Snippet.Command, v)
	}
	if err != nil {
		return err
	}
	if res.Line, res.ListAt, err = p.line(p.values); err != nil {
		return err
	}
	p.result, p.stage, p.dialog, p.form = res, stageDone, nil, nil
	if !p.inShell {
		p.remember()
	}
	return nil
}

// remember counts the entry as used. Where that cannot be written only its place in the list is lost, so the result
// stays.
func (p *Picker) remember() { _ = p.spec.List.Used(p.cur.entry) }

// back leads from the question to the values, or to the list where the entry has none.
func (p *Picker) back() {
	if len(p.cur.names) == 0 {
		p.toList()
	} else if err := p.openValues(p.cur.names[len(p.cur.names)-1]); err != nil {
		p.fail(err)
	}
}

func (p *Picker) toList() { p.stage, p.dialog, p.form, p.result = stageList, nil, nil, nil }

// settle turns the state after an input into what a Modal returns: Enter once the picker is done, else nothing.
func (p *Picker) settle(handled bool) (tui.ActionID, bool) {
	if p.stage == stageDone {
		return p.spec.Keys.List.Enter, true
	}
	return "", handled
}

// Update handles a key. It returns Keys.List.Enter once the picker is done, Keys.List.Back where it is
// cancelled, and handled false for a key the picker leaves to the application.
func (p *Picker) Update(msg tea.KeyPressMsg) (tui.ActionID, bool) {
	k := p.spec.Keys
	if p.form != nil {
		byKey := p.keys.Is(msg, k.Confirm, p.form.Input())
		act, handled := p.form.Update(msg)
		return p.onPage(act, handled, byKey)
	}
	if p.dialog != nil {
		answer, handled := p.dialog.Update(msg)
		if answer == "" && p.keys.Is(msg, k.List.Back, p.dialog.Input()) {
			answer = k.List.Back
		}
		return p.answer(answer, handled)
	}
	open, handled := p.list.Update(msg)
	p.narrow()
	if open != "" {
		p.choose(open)
		return p.settle(true)
	}
	if !handled && p.keys.Is(msg, k.List.Back, p.list.Input()) {
		return k.List.Back, true
	}
	return "", handled
}

// answer handles the answer of the open question.
func (p *Picker) answer(id tui.ActionID, handled bool) (tui.ActionID, bool) {
	k := p.spec.Keys
	switch {
	case id == "":
		return "", handled
	case id == k.Confirm:
		if err := p.agree(); err != nil {
			p.fail(err)
		}
	case id == k.List.Back:
		p.back()
	case id == k.Cancel:
		p.toList()
	}
	return p.settle(true)
}

// Click handles a click on a target the picker drew. A click on a button of the key line acts as its key.
func (p *Picker) Click(r tui.MouseResult) (tui.ActionID, bool) {
	if p.form != nil {
		act, handled := p.form.Click(r)
		return p.onPage(act, handled, false)
	}
	if p.dialog != nil {
		answer, _ := p.dialog.Click(r)
		return p.answer(answer, answer != "")
	}
	open, handled := p.list.Click(r)
	if !handled && r.Item == "" && r.Action != "" {
		open, handled = p.list.Act(r.Action)
	}
	p.narrow()
	if open != "" {
		p.choose(open)
		return p.settle(true)
	}
	if !handled && r.Item == "" && r.Action == p.spec.Keys.List.Back {
		return p.spec.Keys.List.Back, true
	}
	return "", handled
}

// Unfolded reports whether the list of values of a filter is open, which closes at a click beside it; see
// tui.FilterBar.Unfolded.
func (p *Picker) Unfolded() bool { return p.stage == stageList && p.list.Unfolded() }

// Wheel scrolls the list, the values or the details of the open question by the notches of the wheel.
func (p *Picker) Wheel(steps int) {
	if p.form != nil {
		p.form.Wheel(steps)
		return
	}
	if p.dialog != nil {
		p.dialog.Wheel(steps)
		return
	}
	p.list.Wheel(steps)
}

// Paste inserts text into the filter or the value being typed.
func (p *Picker) Paste(text string) bool {
	if p.form != nil {
		taken := p.form.Paste(text)
		p.values = p.typed()
		return taken
	}
	if p.dialog != nil {
		return p.dialog.Paste(text)
	}
	taken := p.list.Paste(text)
	p.narrow()
	return taken
}

// Input is the input focus the picker reads keys in: text while a filter or a value is typed.
func (p *Picker) Input() tui.InputFocus {
	if p.form != nil {
		return p.form.Input()
	}
	if p.dialog != nil {
		return p.dialog.Input()
	}
	return p.list.Input()
}

// Hints are the keys of the list, the values or the open question for the footer or the key line.
func (p *Picker) Hints() []tui.Hint {
	if p.form != nil {
		return p.pageHints()
	}
	if p.dialog != nil {
		return p.dialog.Hints()
	}
	return p.list.Hints()
}

func (p *Picker) prepare() {
	p.list.SetEmpty(p.empty())
	p.list.SetNote(p.note())
}

// View draws the list, the values or the open question as the content of a workspace of width by height cells. It needs
// no alternate screen and no colour: a narrow or low terminal keeps the rows, then drops the column of tags and the
// head of the table.
func (p *Picker) View(styles tui.Styles, width, height int) (string, []tui.Target) {
	if p.form != nil {
		return p.form.View(styles, width, height)
	}
	if p.dialog != nil {
		return p.dialog.View(styles, width, height)
	}
	p.prepare()
	return p.list.View(styles, width, height)
}

// Overlay draws the list, the values or the open question as a framed window over screen, as tui.List.Overlay,
// tui.Form.Overlay and tui.Dialog.Overlay do. ok is false where room is too small; the application then draws View.
func (p *Picker) Overlay(styles tui.Styles, screen string, width, height int, room tui.Rect) (string, []tui.Target, bool) {
	if p.form != nil {
		return p.form.Overlay(styles, screen, width, height, room)
	}
	if p.dialog != nil {
		return p.dialog.Overlay(styles, screen, width, height, room)
	}
	p.prepare()
	return p.list.Overlay(styles, screen, width, height, room)
}
