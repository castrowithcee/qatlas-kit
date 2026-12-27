package snippetmanage

import (
	"context"

	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// flow is a connection under way or one that did not finish: it shows the progress, or why it stopped and how to go
// on. What gives access goes in here, between the reason and the buttons.
type flow struct {
	title tui.TextID
	key   string // of the job
	// attempt is nil while it runs, and for a transfer, which has none.
	attempt *snippetsource.Attempt
	// problem is why it stopped, nil while it runs.
	problem *snippetsource.Problem
	// resume goes on with it, as a new job.
	resume func()
}

// connecting shows the progress of a job that connects.
func (p *Panel) connecting(j *job) {
	title := TextFormConnect
	if j.kind == jobAdd {
		title = TextFormAdd
	}
	p.flow = &flow{title: title, key: j.key}
	p.focus, p.at, p.follow = "", 0, true
	p.area.SetOffset(0)
}

// connected takes the end of a connection: back to the overview, or the reason it stopped.
func (p *Panel) connected(j *job, a *snippetsource.Attempt) {
	p.flow = nil
	if a.Outcome == snippetsource.Connected {
		p.notice = &notice{j.key, tui.Message{Kind: tui.MessageResult, Text: p.text.Lookup(TextConnected)}}
		return
	}
	p.block(j, a.Problem, a)
}

// block shows why the job of j stopped. a is nil for a transfer.
func (p *Panel) block(j *job, problem *snippetsource.Problem, a *snippetsource.Attempt) {
	title := TextFormConnect
	switch j.kind {
	case jobAdd:
		title = TextFormAdd
	case jobSwitch, jobSync:
		title = TextTitle
	}
	m, name, kind := p.m, j.name, j.kind
	f := &flow{title: title, key: j.key, attempt: a, problem: problem}
	f.resume = func() {
		run := func(ctx context.Context) result { return result{err: m.Sync(ctx, name)} }
		if a != nil {
			run = func(ctx context.Context) result { return result{attempt: m.Resume(ctx, a)} }
			if kind == jobSwitch {
				kind = jobAdd
			}
		}
		if next := p.start(name, name, kind, run); next != nil {
			p.flow = nil
			if a != nil {
				p.connecting(next)
			}
		}
	}
	p.flow = f
	p.focus, p.at, p.follow = "", 0, true
	p.area.SetOffset(0)
}

// leaveFlow goes back to the overview. A running connection is cancelled; one that stopped stays as the source shows
// it.
func (p *Panel) leaveFlow() {
	f := p.flow
	p.flow = nil
	p.focus, p.at = "", 0
	if j := p.jobs[f.key]; j != nil && f.problem == nil {
		j.cancelled = true
		j.cancel()
		p.notice = &notice{f.key, tui.Message{Kind: tui.MessageStatus, Text: p.text.Lookup(TextCancelled)}}
	}
	p.load()
}

// giveUp takes back what the attempt left, and goes to the overview.
func (p *Panel) giveUp() {
	f, m := p.flow, p.m
	p.leaveFlow()
	if a := f.attempt; a != nil {
		p.start(a.Name, a.Name, jobAbandon, func(ctx context.Context) result { return result{err: m.Abandon(ctx, a)} })
	}
}

func (p *Panel) flowPage(b *page) {
	f := p.flow
	if f.problem == nil {
		j := p.jobs[f.key]
		kind := jobConnect
		if j != nil {
			kind = j.kind
		}
		b.lines = append(b.lines, line{text: p.text.Lookup(running[kind]), spin: true})
		b.gap()
		b.buttons(control{id: "cancel", label: p.text.Lookup(TextButtonCancel), run: p.leaveFlow})
		return
	}
	b.text(tui.StyleFail, p.describe(f.problem))
	b.text(tui.StyleHint, detail(f.problem.Detail))
	b.gap()
	c := []control{{id: "retry", label: p.text.Lookup(TextButtonRetry), run: f.resume}}
	if f.attempt != nil {
		c = append(c, control{id: "giveup", label: p.text.Lookup(TextButtonGiveUp), run: p.giveUp})
	}
	c = append(c, control{id: "later", label: p.text.Lookup(TextButtonLater), run: p.leaveFlow})
	b.buttons(c...)
}
