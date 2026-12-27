package snippetmanage

import (
	"context"
	"errors"
	"strings"

	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/tui"
)

func (p *Panel) sync(name string) {
	m := p.m
	p.start(name, name, jobSync, func(ctx context.Context) result { return result{err: m.Sync(ctx, name)} })
}

func (p *Panel) switchSource(s snippetsource.Source) {
	m, name, on := p.m, s.Name, !s.Enabled
	p.start(name, name, jobSwitch, func(ctx context.Context) result {
		a, err := m.SetEnabled(ctx, name, on)
		return result{attempt: a, err: err}
	})
}

// impact asks what disconnecting or removing s would do, before the person is asked.
func (p *Panel) impact(s snippetsource.Source, then jobKind) {
	m, name := p.m, s.Name
	j := p.start(name, name, jobImpact, func(ctx context.Context) result {
		i, err := m.Impact(ctx, name)
		return result{impact: i, err: err}
	})
	if j != nil {
		j.then = then
	}
}

// question is the open question and what a yes does.
type question struct {
	dialog *tui.Dialog
	yes    func()
}

// newQuestion is a destructive question whose enter cancels.
func (p *Panel) newQuestion(spec tui.DialogSpec, confirm tui.ActionID, label tui.TextID) (*tui.Dialog, error) {
	k := p.spec.Keys
	spec.Answers = []tui.Answer{{Action: k.Cancel, Label: TextButtonCancel}, {Action: confirm, Label: label}}
	spec.Default, spec.Danger, spec.Irreversible = k.Cancel, confirm, true
	spec.Keys = tui.DialogKeys{Enter: k.Form.Enter, Up: k.Form.Up, Down: k.Form.Down, PageUp: k.Form.PageUp,
		PageDown: k.Form.PageDown, First: k.Form.First, Last: k.Form.Last}
	return tui.NewDialog(spec, p.keys, p.text)
}

func (p *Panel) question(spec tui.DialogSpec, label tui.TextID, yes func()) {
	d, err := p.newQuestion(spec, p.spec.Keys.Confirm, label)
	if err != nil {
		p.report("", err, "")
		return
	}
	p.ask = &question{d, yes}
}

func (p *Panel) answered(answer tui.ActionID) {
	if answer == "" || p.ask == nil {
		return
	}
	q := p.ask
	p.ask = nil
	if answer == p.spec.Keys.Confirm {
		q.yes()
	}
}

func hint(text string) tui.DialogLine { return tui.DialogLine{Text: text, Style: tui.StyleHint} }

// impacted puts the question before disconnecting or removing.
func (p *Panel) impacted(j *job, r result) {
	if r.err != nil {
		p.report(j.key, r.err, "")
		return
	}
	if !p.idle() {
		return
	}
	i, then := r.impact, j.then
	name := p.titleOf(i.Name)
	var lines []tui.DialogLine
	if i.Unsent {
		lines = append(lines, tui.DialogLine{Text: p.text.Lookup(TextImpactUnsent), Style: tui.StyleWarn})
		for _, l := range strings.Split(detail(i.Detail), "\n") {
			lines = append(lines, hint(l))
		}
	}
	m := p.m
	if then == jobDisconnect {
		if i.HasDeployKey {
			lines = append(lines, hint(p.text.Lookup(TextImpactKeyStays)))
		}
		if i.TokenHost != "" {
			lines = append(lines, hint(p.text.Lookup(TextImpactTokenStays, i.TokenHost)))
		}
		p.question(tui.DialogSpec{Title: TextTitle, Question: p.text.Lookup(TextAskDisconnect),
			Consequence: p.text.Lookup(TextDisconnectKeeps, i.Count, i.Folder), Details: lines}, TextButtonDisconnect,
			func() {
				p.start(i.Name, i.Name, jobDisconnect, func(ctx context.Context) result { return result{err: m.Disconnect(ctx, i.Name)} })
			})
		return
	}
	lines = append(lines, hint(p.text.Lookup(TextImpactOwnStay)))
	if i.HasDeployKey {
		lines = append(lines, hint(p.text.Lookup(TextImpactKeyGoes)))
	}
	if i.TokenHost != "" {
		lines = append(lines, hint(p.text.Lookup(TextImpactTokenStays, i.TokenHost)))
	}
	remove := func(discard bool) {
		p.start(i.Name, i.Name, jobRemove, func(ctx context.Context) result { return result{err: m.Remove(ctx, i.Name, discard)} })
	}
	p.question(tui.DialogSpec{Title: TextTitle, Question: p.text.Lookup(TextAskRemove, name),
		Consequence: p.text.Lookup(TextRemoveLoses, i.Folder, i.Count), Details: lines}, TextButtonRemove, func() {
		if !i.Unsent {
			remove(false)
			return
		}
		// Losing what was never sent takes a consent of its own.
		p.question(tui.DialogSpec{Title: TextTitle, Question: p.text.Lookup(TextAskDiscard),
			Consequence: p.text.Lookup(TextDiscardLoses, name)}, TextButtonDiscard, func() { remove(true) })
	})
}

func (p *Panel) askToken(host string) {
	m, key := p.m, "token:"+host
	p.question(tui.DialogSpec{Title: TextTitle, Question: p.text.Lookup(TextAskToken, host),
		Consequence: p.text.Lookup(TextTokenGoes)}, TextButtonRemove, func() {
		p.start(key, host, jobToken, func(ctx context.Context) result { return result{err: m.RemoveToken(ctx, host)} })
	})
}

// titleOf is the name to show of the source name.
func (p *Panel) titleOf(name string) string {
	for _, s := range append([]snippetsource.Source{p.overview.Own}, p.overview.Others...) {
		if strings.EqualFold(s.Name, name) {
			return s.Title
		}
	}
	return name
}

// describe is the text of a failure: why and what to do next.
func (p *Panel) describe(err error) string {
	var problem *snippetsource.Problem
	if !errors.As(err, &problem) {
		return detail(err.Error())
	}
	return p.text.Lookup(kindText(problem.Kind)) + " " + p.text.Lookup(stepText(problem.Step))
}

// The most lines and characters of a Detail on the screen.
const detailLines, detailRunes = 4, 320

// detail is a text of Git, a server or a source without control characters and bounded.
func detail(text string) string {
	rows := strings.Split(strings.TrimSpace(text), "\n")
	cut := len(rows) > detailLines
	rows = rows[:min(len(rows), detailLines)]
	out := []rune(strings.Join(rows, "\n"))
	if len(out) > detailRunes {
		out, cut = out[:detailRunes], true
	}
	rows = strings.Split(string(out), "\n")
	for i, r := range rows {
		rows[i] = tui.Escape(r)
	}
	if cut {
		return strings.Join(rows, "\n") + " …"
	}
	return strings.Join(rows, "\n")
}
