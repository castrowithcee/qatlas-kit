package snippetmanage

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The fields of the form for a token.
const (
	FieldToken tui.FieldID = "token"
	FieldUser  tui.FieldID = "user"
)

// tokenForm is the open form for a token. What is typed lives in the form alone and is wiped with it.
type tokenForm struct {
	form            *tui.Form
	key, name, host string
}

func (p *Panel) newTokenForm(host string) (*tui.Form, error) {
	k := p.spec.Keys.Form
	keys := k
	keys.Info = ""
	return tui.NewForm(tui.FormSpec{Title: TextFormToken, Lead: TextTokenNote, Keys: keys, Creates: true,
		ButtonsBelow: true, Scrolls: true,
		Fields: []tui.FormField{
			{ID: FieldToken, Kind: tui.FieldMasked, LabelText: p.text.Lookup(TextTokenTitle, host)},
			{ID: FieldUser, Kind: tui.FieldText, Label: TextFieldUser, Hint: TextFieldUserHint},
		},
		Buttons: []tui.FormButton{{Action: k.Back, Label: TextButtonCancel}, {Action: k.Save, Label: TextButtonDoConnect, Primary: true}},
	}, p.keys, p.text)
}

// openToken puts the form for a token over the flow.
func (p *Panel) openToken() {
	f := p.flow
	form, err := p.newTokenForm(f.problem.Host)
	if err != nil {
		p.report("", err, "")
		return
	}
	p.token = &tokenForm{form: form, key: f.key, name: f.name, host: f.problem.Host}
}

// dropToken closes the form for a token and overwrites what was typed.
func (p *Panel) dropToken() {
	if p.token != nil {
		p.token.form.WipeSecrets()
		p.token = nil
	}
}

// onToken takes the action of the form and reports whether it was one of its buttons.
func (p *Panel) onToken(act tui.ActionID) bool {
	switch act {
	case p.spec.Keys.Form.Back:
		p.dropToken()
	case p.spec.Keys.Form.Save:
		p.sendToken()
	default:
		return false
	}
	return true
}

func (p *Panel) sendToken() {
	t := p.token
	typed := t.form.SecretBytes(FieldToken)
	token := bytes.Clone(bytes.TrimSpace(typed))
	clear(typed)
	t.form.WipeSecrets() // before Values, which would copy it into a string
	if len(token) == 0 {
		t.form.SetProblems([]tui.FormProblem{{Field: FieldToken, Cause: p.text.Lookup(TextTokenEmpty), NextStep: p.text.Lookup(TextTokenEnter)}})
		return
	}
	user := strings.TrimSpace(t.form.Values()[FieldUser].Text)
	m, host := p.m, t.host
	p.dropToken()
	if p.start(t.key, t.name, jobSetToken, func(ctx context.Context) result {
		defer clear(token)
		return result{err: m.SetToken(ctx, host, user, token)}
	}) == nil {
		clear(token)
	}
}

// openAccess shows why the source failed with the ways to go on, which ends in a transfer.
func (p *Panel) openAccess(s snippetsource.Source) {
	p.block(&job{key: strings.ToLower(s.Name), name: s.Name, kind: jobSync}, s.Problem, nil)
}

// openKey shows the deploy key of a source that has no problem.
func (p *Panel) openKey(s snippetsource.Source) {
	p.flow = &flow{title: TextTitle, key: strings.ToLower(s.Name), name: s.Name, keyOnly: true}
	p.focus, p.at, p.follow = "", 0, true
	p.area.SetOffset(0)
	p.deployKey()
}

func (p *Panel) deployKey() {
	m, f := p.m, p.flow
	p.start(f.key, f.name, jobDeployKey, func(ctx context.Context) result {
		public, err := m.DeployKey(ctx, f.name)
		return result{public: public, err: err}
	})
}

func (p *Panel) acceptHostKey() {
	m, f := p.m, p.flow
	name, key := f.name, *f.problem.HostKey
	p.start(f.key, name, jobAccept, func(ctx context.Context) result { return result{err: m.AcceptHostKey(ctx, name, key)} })
}

func (p *Panel) copyKey() {
	public := p.flow.public
	p.keys.KeepCopy(public)
	p.pending = append(p.pending, tea.SetClipboard(public))
	p.flow.info = p.text.Lookup(tui.TextCopyHandedOver)
}

// accessed takes the end of a step to give access: the key to show, or on with the connection.
func (p *Panel) accessed(j *job, r result) {
	f := p.flow
	if f == nil || f.key != j.key {
		p.report(j.key, r.err, "")
		return
	}
	var problem *snippetsource.Problem
	switch {
	case r.err != nil && errors.As(r.err, &problem) && problem.HostKey != nil:
		f.problem = problem // the server showed another key meanwhile
		p.focus = "retry"
	case r.err != nil:
		f.note = p.describe(r.err)
		if j.kind == jobSetToken {
			f.note += " " + p.text.Lookup(TextTokenAgain)
		}
	case j.kind == jobDeployKey:
		f.public = r.public
		p.focus, p.follow = "copy", true
	default:
		f.resume()
	}
}

// accessRunning shows the step that runs with its button to cancel, and reports whether there is one.
func (p *Panel) accessRunning(b *page) bool {
	j := p.jobs[p.flow.key]
	if j == nil || j.cancelled || !j.kind.givesAccess() {
		return false
	}
	b.lines = append(b.lines, line{text: p.text.Lookup(running[j.kind]), spin: true})
	b.gap()
	b.buttons(control{id: "cancel", label: p.text.Lookup(TextButtonCancel), run: func() {
		j.cancelled = true
		j.cancel()
		p.load()
	}})
	return true
}

// accessBlock puts what gives access for the problem of the flow between its reason and its buttons.
func (p *Panel) accessBlock(b *page) {
	f := p.flow
	if k := f.problem.HostKey; k != nil {
		b.gap()
		b.text(tui.StyleText, p.text.Lookup(TextHostKeyHost, k.Host))
		b.text(tui.StyleText, p.text.Lookup(TextHostKeyType, k.Type))
		b.text(tui.StyleText, p.text.Lookup(TextHostKeyPrint, k.Fingerprint))
		if f.problem.Kind == snippetsource.ProblemUnknownHostKey {
			b.buttons(control{id: "trust", label: p.text.Lookup(TextButtonTrust), run: p.acceptHostKey})
		}
	}
	if len(f.problem.Ways) == 0 {
		return
	}
	b.gap()
	if f.public != "" {
		p.keyText(b)
	} else {
		b.text(tui.StyleHint, p.text.Lookup(TextAccessChoose))
		if slices.Contains(p.overview.TokenHosts, f.problem.Host) {
			b.text(tui.StyleHint, p.text.Lookup(TextAccessTokenStored, f.problem.Host))
		}
		if p.source(f.name).HasDeployKey {
			b.text(tui.StyleHint, p.text.Lookup(TextAccessKeyStored))
		}
	}
	var c []control
	for _, way := range f.problem.Ways {
		switch {
		case way == snippetsource.WayToken:
			c = append(c, control{id: "token", label: p.text.Lookup(TextButtonToken), run: p.openToken})
		case way == snippetsource.WayDeployKey && f.public == "":
			c = append(c, control{id: "deploykey", label: p.text.Lookup(TextButtonDeployKey), run: p.deployKey})
		case way == snippetsource.WayDeployKey:
			c = append(c, control{id: "copy", label: p.text.Lookup(TextButtonCopyKey), run: p.copyKey})
		}
	}
	b.buttons(c...)
}

// keyText is the public key with what to do with it.
func (p *Panel) keyText(b *page) {
	f := p.flow
	id := TextKeyAdd
	if strings.EqualFold(f.name, p.overview.Own.Name) || f.problem != nil && f.problem.Kind == snippetsource.ProblemReadOnly {
		id = TextKeyAddWrite
	}
	b.text(tui.StyleHint, p.text.Lookup(id))
	b.text(tui.StyleText, f.public)
	b.text(tui.StyleOK, f.info)
}

func (p *Panel) keyPage(b *page) {
	f := p.flow
	b.text(tui.StyleTitle, p.titleOf(f.name))
	b.text(tui.StyleFail, f.note)
	if p.accessRunning(b) {
		return
	}
	var c []control
	if f.public != "" {
		p.keyText(b)
		c = append(c, control{id: "copy", label: p.text.Lookup(TextButtonCopyKey), run: p.copyKey})
	}
	b.gap()
	b.buttons(append(c, control{id: "later", label: p.text.Lookup(TextButtonBack), run: p.leaveFlow})...)
}

// source is the source name of the overview, or an empty one.
func (p *Panel) source(name string) snippetsource.Source {
	for _, s := range append([]snippetsource.Source{p.overview.Own}, p.overview.Others...) {
		if strings.EqualFold(s.Name, name) {
			return s
		}
	}
	return snippetsource.Source{}
}
