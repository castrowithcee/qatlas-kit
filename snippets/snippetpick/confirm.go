package snippetpick

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// maxReloads is how often one choice loads the list again since its entry changed meanwhile.
const maxReloads = 3

// decide gives the entry with its values, or asks before it does.
func (p *Picker) decide() error {
	e := p.cur.entry
	ask := e.Asks()
	if p.spec.Runs {
		var err error
		if ask, err = p.spec.List.Check(e); errors.Is(err, snippets.ErrChanged) {
			return p.again(err)
		} else if err != nil {
			return err
		}
	}
	if !ask && !p.changed {
		return p.finish()
	}
	line, _, err := p.line(p.values)
	if err != nil {
		return err
	}
	// Check asks beyond what the entry says itself only where nobody agreed to the content yet.
	p.foreign = p.spec.Runs && ask && !e.Own && (e.Unconfirmed || !e.Asks())
	var scripts []snippetlist.ScriptText
	if p.foreign {
		if scripts, err = p.spec.List.Scripts(e); errors.Is(err, snippets.ErrChanged) {
			return p.again(err)
		} else if err != nil {
			return err
		}
	}
	p.dialog, err = p.confirmDialog(p.cur, line, scripts)
	p.stage, p.form = stageConfirm, nil
	return err
}

// agree gives the entry after the answer to its question.
func (p *Picker) agree() error {
	e := p.cur.entry
	if p.foreign {
		// Where this cannot be remembered the entry stays unconfirmed, so the next run asks again.
		_ = p.spec.List.Confirm(e)
	}
	if p.spec.Runs {
		if _, err := p.spec.List.Check(e); errors.Is(err, snippets.ErrChanged) {
			return p.again(err)
		} else if err != nil {
			return err
		}
	}
	return p.finish()
}

// again loads the list anew after the chosen entry changed, and goes on with the entry as it is now, which is shown
// before it is given whoever wrote it. The values of the names it still has stay, and one for a new name is asked for
// on the page.
func (p *Picker) again(cause error) error {
	if p.reloads++; p.reloads > maxReloads {
		return cause
	}
	id := tui.ItemID(p.cur.entry.Key())
	if err := p.load(); err != nil {
		return err
	}
	o, ok := p.offers[id]
	if !ok {
		return errors.New(p.text.Lookup(TextGone))
	}
	if why := p.unusable(o); why != "" {
		return errors.New(why)
	}
	p.cur, p.changed, p.result = o, true, nil
	maps.DeleteFunc(p.values, func(name, _ string) bool { return !slices.Contains(o.names, name) })
	for _, name := range o.names {
		if _, given := p.values[name]; !given {
			return p.openValues(name)
		}
	}
	return p.decide()
}

// unusable says why o gives no call at all, or no line that is safe in the input line of a shell, or nothing.
func (p *Picker) unusable(o offer) string {
	if sn := o.entry.Snippet; p.inShell && sn != nil && sn.KindOf() == snippets.KindCommand {
		if err := snippets.CheckTyped(sn.Shell, sn.Command); err != nil {
			id := TextComment
			if errors.Is(err, snippets.ErrHistory) {
				id = TextHistory
			}
			return p.text.Lookup(id, reason(err))
		}
	}
	switch {
	case len(o.missing) > 0:
		return p.text.Lookup(TextMissing, nameOf(o.from), strings.Join(o.missing, ", "))
	case o.entry.Script != nil && o.entry.Script.Err != nil:
		return p.text.Lookup(TextDamaged, reason(o.entry.Script.Err))
	}
	return ""
}

// recheck looks at the entry right before the finished line leaves the shell. It returns false where the picker has
// something to show first.
func (p *Picker) recheck() bool {
	if !p.spec.Runs {
		return true
	}
	_, err := p.spec.List.Check(p.cur.entry)
	if err == nil {
		return true
	}
	if errors.Is(err, snippets.ErrChanged) {
		err = p.again(err)
	}
	if err != nil {
		p.fail(err)
	}
	return false
}

// confirmDialog is the question before o is given. Where the person sees a content of others for the first time, it
// holds all of it with scripts, and yes counts once every row was on screen.
func (p *Picker) confirmDialog(o offer, line string, scripts []snippetlist.ScriptText) (*tui.Dialog, error) {
	k, consequence := p.spec.Keys, TextConfirmConsequence
	spec := tui.DialogSpec{
		Title: TextConfirmTitle, Question: p.text.Lookup(TextConfirmQuestion, o.entry.Name),
		Details:  lines("$ ", line, p.foreign),
		Answers:  []tui.Answer{{Action: k.Confirm, Label: TextConfirmYes}, {Action: k.Cancel, Label: TextConfirmNo}},
		OpenedBy: p.opener,
		Keys:     tui.DialogKeys{Up: k.List.Up, Down: k.List.Down, PageUp: k.List.PageUp, PageDown: k.List.PageDown, First: k.List.First, Last: k.List.Last},
	}
	if p.foreign {
		consequence = TextConfirmForeign
		spec.Question = p.text.Lookup(TextConfirmFrom, o.entry.Name, nameOf(o.from))
		spec.ReadFirst = k.Confirm
		if sn := o.entry.Snippet; sn != nil && sn.Command != line {
			spec.Details = append(spec.Details, p.content(p.text.Lookup(TextConfirmStored), []byte(sn.Command))...)
		}
		for _, s := range scripts {
			spec.Details = append(spec.Details, p.content(p.text.Lookup(TextConfirmScript, s.Path), s.Content)...)
		}
	}
	spec.Consequence = p.text.Lookup(consequence)
	if p.changed {
		spec.Consequence = p.text.Lookup(TextConfirmChanged)
	}
	return tui.NewDialog(spec, p.keys, p.text)
}

// lines are the rows of a text with prefix before the first one.
func lines(prefix, text string, verbatim bool) []tui.DialogLine {
	var out []tui.DialogLine
	for i, l := range strings.Split(text, "\n") {
		if i > 0 {
			prefix = strings.Repeat(" ", len(prefix))
		}
		out = append(out, tui.DialogLine{Prefix: prefix, Text: l, Style: tui.StyleHint, Verbatim: verbatim})
	}
	return out
}

// content is a text of others under a heading, each line behind its number, so no line of it passes for a heading.
func (p *Picker) content(heading string, text []byte) []tui.DialogLine {
	out := []tui.DialogLine{{}, {Text: heading, Style: tui.StyleHint}}
	rows := strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
	width := len(strconv.Itoa(len(rows)))
	for i, row := range rows {
		out = append(out, tui.DialogLine{Prefix: fmt.Sprintf("%*d  ", width, i+1), Text: tui.EscapeTabs(readable(strings.TrimSuffix(row, "\r"))), Verbatim: true})
	}
	return out
}

// readable writes each byte that is no text as \x and its two digits, where drawing would show the same sign for all.
func readable(row string) string {
	if utf8.ValidString(row) {
		return row
	}
	var b strings.Builder
	for len(row) > 0 {
		r, n := utf8.DecodeRuneInString(row)
		if r == utf8.RuneError && n == 1 {
			fmt.Fprintf(&b, `\x%02x`, row[0])
		} else {
			b.WriteString(row[:n])
		}
		row = row[n:]
	}
	return b.String()
}
