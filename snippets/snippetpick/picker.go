package snippetpick

import (
	"cmp"
	"errors"
	"fmt"
	"path"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// Keys are the actions of the key table the picker reads.
type Keys struct {
	// List are the keys of the list. Every one is required except Search and Toggle: the list filters as
	// typed, so letters go into the filter and none of these keys may be a letter. Enter chooses, Back
	// clears the filter, and without one it cancels. Enter and Back are also the answers of the question for
	// a value.
	List tui.ListKeys
	// Confirm and Cancel answer the question of a snippet that asks before it is used; actions of the level
	// tui.LevelConfirm.
	Confirm, Cancel tui.ActionID
}

// Spec is what the picker shows and the keys it reads.
type Spec struct {
	Keys Keys
	// Snippets and Err are what snippets.File.Load returned. A *snippets.FormatError or *snippets.NewerError
	// as Err is shown as the reason the collection cannot be used; Snippets is then ignored.
	Snippets []snippets.Snippet
	Err      error
	// Entries are what the tool hands over for {}, such as the selected file names.
	Entries []string
	// Filter is the text the filter starts with.
	Filter string
	// Save is the action of the key that saves a command as a snippet; the empty list names it. Optional.
	Save tui.ActionID
	// Shell is the shell that runs at the target: snippets.ShellSh (also where empty) or
	// snippets.ShellPowerShell. Snippets written for another shell are not listed.
	Shell string
	// FieldLook draws the filter and the input of a value framed, the zero value, or flat, see tui.FieldLook.
	FieldLook tui.FieldLook
}

// Result is what the picker hands back: the snippet and its values in both forms of the call.
type Result struct {
	Snippet snippets.Snippet
	Values  snippets.Values
	// Script and Args are snippets.Script of the command: the script for `sh -c script sh args...` and its
	// arguments. For a PowerShell snippet Script is empty, Args and Env are snippets.PowerShell: the arguments of
	// powershell.exe or pwsh and the environment entry to add to its environment.
	Script string
	Args   []string
	Env    []string
	// Line is snippets.Line of the command, to show or edit, and ListAt the byte position of the first {} in
	// it, or -1.
	Line   string
	ListAt int
}

type stage uint8

const (
	stageList stage = iota
	stagePrompt
	stageConfirm
	stageDone
)

// offer is a snippet that applies to the entries, with the names it asks for and the entries {} stands for.
type offer struct {
	snippet snippets.Snippet
	names   []string
	list    []string
}

// Picker lists the snippets, filters them as the person types, asks for the values of the placeholders and,
// where the snippet says so, whether to use it. It satisfies tui.Modal, so it opens on a tui.WindowStack, and
// draws without the alternate screen, so a program may put it under the input line. It never runs a command:
// Result is data for the application.
type Picker struct {
	spec   Spec
	keys   *tui.Keymap
	text   tui.Translator
	list   *tui.List
	offers map[tui.ItemID]offer
	// skipped counts the snippets with an invalid pattern or placeholder, which are not offered.
	skipped int

	stage  stage
	dialog *tui.Dialog
	cur    offer
	step   int
	values map[string]string
	result *Result
	// failure is why the last choice could not be used, shown above the list.
	failure string
}

var _ tui.Modal = (*Picker)(nil)

// applies returns the entries {} stands for and whether the snippet is offered. Files is a file name
// pattern matched against the last element of each entry with path.Match; where it is set, the snippet is
// offered only if an entry matches, and {} stands for the matching ones. An invalid pattern is an error.
func applies(s snippets.Snippet, entries []string) (list []string, ok bool, err error) {
	if s.Files == "" {
		return entries, true, nil
	}
	if _, err := path.Match(s.Files, ""); err != nil {
		return nil, false, err
	}
	for _, e := range entries {
		name := e[strings.LastIndexAny(e, `/\`)+1:]
		if hit, _ := path.Match(s.Files, name); hit {
			list = append(list, e)
		}
	}
	return list, len(list) > 0, nil
}

// New checks spec and returns the picker at its list. It rejects a missing key table or translator, a
// translator without the texts of Catalog, a confirm or cancel key that is no action of the key table or is
// another key of the picker, and what tui.NewList and tui.NewDialog reject.
func New(spec Spec, keys *tui.Keymap, text tui.Translator) (*Picker, error) {
	if keys == nil || text == nil {
		return nil, errors.New("the snippet picker needs a key table and a translator")
	}
	if _, _, err := snippets.PlaceholdersFor(spec.Shell, ""); err != nil {
		return nil, err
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
	}{{"confirm", k.Confirm}, {"cancel", k.Cancel}} {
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
		Columns: []tui.Column{{Title: TextColName}, {Title: TextColCommand, Flex: true}, {Title: TextColTags, Dimmed: true, Optional: true}},
		Keys:    l, Search: tui.SearchAsTyped, Empty: TextEmptyBare, Title: TextTitle, FieldLook: spec.FieldLook,
	}, keys, text)
	if err != nil {
		return nil, err
	}
	p := &Picker{spec: spec, keys: keys, text: text, list: list, offers: map[tui.ItemID]offer{}}
	// The dialogs are built when they are asked for; building them once here refuses keys they cannot work with.
	if _, err := p.promptDialog("example", 0, 1, "example", ""); err != nil {
		return nil, err
	}
	if _, err := p.confirmDialog("example", "example"); err != nil {
		return nil, err
	}
	if err := p.load(); err != nil {
		return nil, err
	}
	list.SetFilter(spec.Filter)
	return p, nil
}

// load sets the entries of the list from the snippets that apply.
func (p *Picker) load() error {
	var items []tui.ListItem
	if p.spec.Err == nil {
		for _, s := range p.spec.Snippets {
			if s.ShellOf() != cmp.Or(p.spec.Shell, snippets.ShellSh) {
				continue
			}
			list, ok, err := applies(s, p.spec.Entries)
			names, _, perr := snippets.PlaceholdersFor(s.Shell, s.Command)
			if err != nil || perr != nil {
				p.skipped++
				continue
			}
			if !ok {
				continue
			}
			id := tui.ItemID(s.Name)
			p.offers[id] = offer{snippet: s, names: names, list: list}
			items = append(items, tui.ListItem{ID: id, Cells: []string{s.Name, s.Command, strings.Join(s.Tags, ", ")}})
		}
	}
	return p.list.SetItems(items)
}

// empty is the sentence of the list without entries: the reason the collection cannot be used, or the next step.
func (p *Picker) empty() string {
	var format *snippets.FormatError
	var newer *snippets.NewerError
	switch {
	case errors.As(p.spec.Err, &format):
		return p.text.Lookup(TextErrFormat, p.spec.Err.Error())
	case errors.As(p.spec.Err, &newer):
		return p.text.Lookup(TextErrNewer, p.spec.Err.Error())
	case p.spec.Err != nil:
		return p.text.Lookup(TextErrRead, p.spec.Err.Error())
	case len(p.spec.Snippets) > p.skipped && len(p.offers) == 0:
		return p.text.Lookup(TextEmptyNoFit)
	case p.spec.Save != "":
		return p.text.Lookup(TextEmptyKey, p.keys.Label(p.spec.Save))
	}
	return p.text.Lookup(TextEmptyBare)
}

func (p *Picker) note() (string, bool) {
	switch {
	case p.failure != "":
		return p.failure, true
	case p.skipped > 0 && p.spec.Err == nil:
		return p.text.Lookup(TextNotOffered, p.skipped), true
	}
	return "", false
}

// Result is the chosen snippet in both forms of the call once the picker is done, else false.
func (p *Picker) Result() (Result, bool) {
	if p.result == nil {
		return Result{}, false
	}
	return *p.result, true
}

// Done reports whether a snippet is chosen and its values are given.
func (p *Picker) Done() bool { return p.stage == stageDone }

func (p *Picker) promptDialog(name string, step, total int, command, value string) (*tui.Dialog, error) {
	k := p.spec.Keys.List
	return tui.NewDialog(tui.DialogSpec{
		Title:    TextPromptTitle,
		Question: p.text.Lookup(TextPromptAsk, name, step+1, total),
		Details:  []tui.DialogLine{{Prefix: "$ ", Text: command, Style: tui.StyleHint}},
		Input:    &tui.DialogInput{Value: value},
		Answers:  []tui.Answer{{Action: k.Enter, Label: TextPromptOK}, {Action: k.Back, Label: TextPromptBack}},
		Default:  k.Enter, Keys: tui.DialogKeys{Enter: k.Enter}, FieldLook: p.spec.FieldLook,
	}, p.keys, p.text)
}

func (p *Picker) confirmDialog(name, line string) (*tui.Dialog, error) {
	k := p.spec.Keys
	return tui.NewDialog(tui.DialogSpec{
		Title:       TextConfirmTitle,
		Question:    p.text.Lookup(TextConfirmQuestion, name),
		Consequence: p.text.Lookup(TextConfirmConsequence),
		Details:     []tui.DialogLine{{Prefix: "$ ", Text: line, Style: tui.StyleHint}},
		Answers:     []tui.Answer{{Action: k.Confirm, Label: TextConfirmYes}, {Action: k.Cancel, Label: TextConfirmNo}},
	}, p.keys, p.text)
}

// fail goes back to the list and says why the snippet cannot be used.
func (p *Picker) fail(err error) {
	p.toList()
	p.failure = p.text.Lookup(TextUnusable, err.Error())
}

// choose starts the questions of the snippet with the given ID.
func (p *Picker) choose(id tui.ItemID) {
	o, ok := p.offers[id]
	if !ok {
		return
	}
	p.failure = ""
	p.cur, p.step, p.values = o, 0, map[string]string{}
	p.next()
}

// next opens the question after the last answer: the next value, the confirmation or the end.
func (p *Picker) next() {
	var err error
	switch {
	case p.step < len(p.cur.names):
		name := p.cur.names[p.step]
		p.dialog, err = p.promptDialog(name, p.step, len(p.cur.names), p.cur.snippet.Command, p.values[name])
		p.stage = stagePrompt
	case p.cur.snippet.Confirm:
		var line string
		if line, _, err = snippets.LineFor(p.cur.snippet.Shell, p.cur.snippet.Command, p.snippetValues()); err == nil {
			p.dialog, err = p.confirmDialog(p.cur.snippet.Name, line)
			p.stage = stageConfirm
		}
	default:
		err = p.finish()
	}
	if err != nil {
		p.fail(err)
	}
}

func (p *Picker) snippetValues() snippets.Values {
	return snippets.Values{List: p.cur.list, Named: p.values}
}

func (p *Picker) finish() error {
	v, sn := p.snippetValues(), p.cur.snippet
	var script string
	var args, env []string
	var err error
	if sn.ShellOf() == snippets.ShellPowerShell {
		args, env, err = snippets.PowerShell(sn.Command, v)
	} else {
		script, args, err = snippets.Script(sn.Command, v)
	}
	if err != nil {
		return err
	}
	line, at, err := snippets.LineFor(sn.Shell, sn.Command, v)
	if err != nil {
		return err
	}
	p.result = &Result{Snippet: sn, Values: v, Script: script, Args: args, Env: env, Line: line, ListAt: at}
	p.stage, p.dialog = stageDone, nil
	return nil
}

// back goes one question back, or to the list from the first.
func (p *Picker) back() {
	switch {
	case p.stage == stageConfirm && len(p.cur.names) > 0:
		p.step = len(p.cur.names) - 1
	case p.stage == stagePrompt && p.step > 0:
		p.step--
	default:
		p.toList()
		return
	}
	p.next()
}

func (p *Picker) toList() { p.stage, p.dialog = stageList, nil }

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
	if p.dialog != nil {
		answer, handled := p.dialog.Update(msg)
		if answer == "" && p.keys.Is(msg, k.List.Back, p.dialog.Input()) {
			answer = k.List.Back
		}
		return p.answer(answer, handled)
	}
	open, handled := p.list.Update(msg)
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
	case p.stage == stagePrompt && id == k.List.Enter:
		p.values[p.cur.names[p.step]] = p.dialog.Value()
		p.step++
		p.next()
	case p.stage == stageConfirm && id == k.Confirm:
		if err := p.finish(); err != nil {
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
	if p.dialog != nil {
		answer, _ := p.dialog.Click(r)
		return p.answer(answer, answer != "")
	}
	open, handled := p.list.Click(r)
	if open != "" {
		p.choose(open)
		return p.settle(true)
	}
	if !handled && r.Item == "" && r.Action == p.spec.Keys.List.Back {
		return p.spec.Keys.List.Back, true
	}
	return "", handled
}

// Wheel scrolls the list or the details of the open question by the notches of the wheel.
func (p *Picker) Wheel(steps int) {
	if p.dialog != nil {
		p.dialog.Wheel(steps)
		return
	}
	p.list.Wheel(steps)
}

// Paste inserts text into the filter or the value being typed.
func (p *Picker) Paste(text string) bool {
	if p.dialog != nil {
		return p.dialog.Paste(text)
	}
	return p.list.Paste(text)
}

// Input is the input focus the picker reads keys in: text while a filter or a value is typed.
func (p *Picker) Input() tui.InputFocus {
	if p.dialog != nil {
		return p.dialog.Input()
	}
	return p.list.Input()
}

// Hints are the keys of the list or of the open question for the footer or the key line.
func (p *Picker) Hints() []tui.Hint {
	if p.dialog != nil {
		return p.dialog.Hints()
	}
	return p.list.Hints()
}

func (p *Picker) prepare() {
	p.list.SetEmpty(p.empty())
	p.list.SetNote(p.note())
}

// View draws the list or the open question as the content of a workspace of width by height cells. It needs no
// alternate screen and no colour: a narrow or low terminal keeps the rows, then drops the column of tags and
// the head of the table.
func (p *Picker) View(styles tui.Styles, width, height int) (string, []tui.Target) {
	if p.dialog != nil {
		return p.dialog.View(styles, width, height)
	}
	p.prepare()
	return p.list.View(styles, width, height)
}

// Overlay draws the list or the open question as a framed window over screen, as tui.List.Overlay and
// tui.Dialog.Overlay do. ok is false where room is too small; the application then draws View.
func (p *Picker) Overlay(styles tui.Styles, screen string, width, height int, room tui.Rect) (string, []tui.Target, bool) {
	if p.dialog != nil {
		return p.dialog.Overlay(styles, screen, width, height, room)
	}
	p.prepare()
	return p.list.Overlay(styles, screen, width, height, room)
}
