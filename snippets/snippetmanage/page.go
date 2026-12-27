package snippetmanage

import (
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// controlRef starts the target item of a control; it starts with a control character, which no source name holds.
const controlRef = "\x00M"

// control is a button or switch of a page.
type control struct {
	id, label string
	// on is the state of a switch, nil for a button.
	on  *bool
	run func()
}

// line is a text of a page, or a row of controls.
type line struct {
	text     string
	style    tui.TextStyle
	controls []control
	spin     bool
}

type page struct{ lines []line }

func (b *page) text(style tui.TextStyle, text string) {
	if text != "" {
		b.lines = append(b.lines, line{text: text, style: style})
	}
}

func (b *page) gap() {
	if len(b.lines) > 0 {
		b.lines = append(b.lines, line{})
	}
}

func (b *page) buttons(c ...control) {
	if len(c) > 0 {
		b.lines = append(b.lines, line{controls: c})
	}
}

// build makes the page that shows and lists its controls, without the styles.
func (p *Panel) build() *page {
	b := &page{}
	if p.flow != nil {
		p.flowPage(b)
	} else {
		p.overviewPage(b)
	}
	p.controls = p.controls[:0]
	for _, l := range b.lines {
		p.controls = append(p.controls, l.controls...)
	}
	if n := len(p.controls); n > 0 {
		// A control that went away leaves the focus at its place.
		i := slices.IndexFunc(p.controls, func(c control) bool { return c.id == p.focus })
		if i < 0 {
			i = min(p.at, n-1)
		}
		p.at, p.focus = i, p.controls[i].id
	}
	return b
}

// render wraps the page at width and returns its lines and click targets.
func (p *Panel) render(styles tui.Styles, width int) ([]string, []tui.Target) {
	b := p.build()
	var out []string
	var targets []tui.Target
	at := -1
	for _, l := range b.lines {
		switch {
		case l.controls != nil:
			row, used := "", 0
			for _, c := range l.controls {
				button := styles.Button(tui.ButtonNormal, glyph(styles, c.on)+c.label, p.focused && c.id == p.focus)
				w := ansi.StringWidth(button)
				if used > 0 && used+1+w > width {
					out = append(out, row)
					row, used = "", 0
				}
				if used > 0 {
					row, used = row+" ", used+1
				}
				if c.id == p.focus {
					at = len(out)
				}
				targets = append(targets, tui.Target{Rect: tui.Rect{X: used, Y: len(out), Width: min(w, width), Height: 1}, Item: controlRef + c.id})
				row, used = row+button, used+w
			}
			out = append(out, row)
		case l.spin:
			out = append(out, styles.Render(tui.StyleActive, styles.Spinner(p.spin)+" "+tui.Escape(l.text)))
		default:
			for _, part := range strings.Split(l.text, "\n") {
				for _, w := range tui.Wrap(tui.Escape(part), max(width, 1)) {
					out = append(out, styles.Render(l.style, w))
				}
			}
		}
	}
	if p.follow && at >= 0 {
		switch p.index() {
		case 0:
			p.area.SetOffset(0)
		case len(p.controls) - 1:
			p.area.SetOffset(len(out))
		}
		p.area.Show(at)
		p.follow = false
	}
	return out, targets
}

// glyph leads the label of a switch, which says its state in words too.
func glyph(styles tui.Styles, on *bool) string {
	switch {
	case on == nil:
		return ""
	case styles.Charset() != tui.CharsetUnicode && *on:
		return "* "
	case styles.Charset() != tui.CharsetUnicode:
		return "- "
	case *on:
		return "● "
	}
	return "○ "
}

// switchLabel is the label of the switch of a source.
func (p *Panel) switchLabel(on bool) string {
	if on {
		return p.text.Lookup(TextSwitchOn)
	}
	return p.text.Lookup(TextSwitchOff)
}

// running puts the line of a running action of key with its button to cancel into b, and reports whether there is one.
func (p *Panel) running(b *page, key string) bool {
	j := p.jobs[strings.ToLower(key)]
	if j == nil || j.cancelled {
		return false
	}
	b.lines = append(b.lines, line{text: p.text.Lookup(running[j.kind]), spin: true})
	if j.kind != jobImpact {
		b.buttons(control{id: "cancel:" + j.key, label: p.text.Lookup(TextButtonCancel), run: func() {
			j.cancelled = true
			j.cancel()
			p.notice = &notice{j.key, tui.Message{Kind: tui.MessageStatus, Text: p.text.Lookup(TextCancelled)}}
		}})
	}
	return true
}

// noticeAt puts the message about the last action of key into b.
func (p *Panel) noticeAt(b *page, key string) {
	if n := p.notice; n != nil && n.key == strings.ToLower(key) {
		style := tui.StyleOK
		switch n.msg.Kind {
		case tui.MessageError:
			style = tui.StyleFail
		case tui.MessageStatus:
			style = tui.StyleHint
		}
		b.text(style, n.msg.Text)
	}
}

func (p *Panel) overviewPage(b *page) {
	switch {
	case p.loadErr != nil:
		b.text(tui.StyleFail, p.describe(p.loadErr))
		b.buttons(control{id: "reload", label: p.text.Lookup(TextButtonRetry), run: p.load})
		return
	case !p.loaded:
		b.text(tui.StyleHint, p.text.Lookup(TextReading))
		return
	}
	o := p.overview
	if p.notice != nil && !p.hasBlock(p.notice.key) {
		p.noticeAt(b, p.notice.key)
		b.gap()
	}
	own := o.Own
	b.text(tui.StyleTitle, p.text.Lookup(TextOwnTitle))
	b.text(tui.StyleHint, p.count(own))
	switch {
	case own.Address == "" && own.Problem == nil:
		b.text(tui.StyleHint, p.text.Lookup(TextOwnLocal))
	default:
		b.text(tui.StyleText, own.Address)
		p.state(b, own)
	}
	p.noticeAt(b, own.Name)
	if !p.running(b, own.Name) {
		p.busy(b, own)
		var c []control
		if allows(own, snippetsource.ActionConnect) {
			c = append(c, control{id: "connect", label: p.text.Lookup(TextButtonConnect), run: func() { p.openForm(true) }})
		}
		c = append(c, p.common(own)...)
		b.buttons(c...)
	}

	b.gap()
	b.text(tui.StyleTitle, p.text.Lookup(TextOthersTitle))
	b.text(tui.StyleHint, p.text.Lookup(TextOthersLead))
	for _, s := range o.Others {
		b.gap()
		b.text(tui.StyleTitle, s.Title)
		rights := s.Address
		switch s.Access {
		case "read":
			rights += ", " + p.text.Lookup(TextAccessRead)
		case "write":
			rights += ", " + p.text.Lookup(TextAccessWrite)
		}
		b.text(tui.StyleHint, rights)
		p.state(b, s)
		p.noticeAt(b, s.Name)
		if p.running(b, s.Name) {
			continue
		}
		p.busy(b, s)
		var c []control
		if allows(s, snippetsource.ActionEnable) || allows(s, snippetsource.ActionDisable) {
			c = append(c, control{id: "switch:" + s.Name, label: p.switchLabel(s.Enabled), on: &s.Enabled, run: func() { p.switchSource(s) }})
		}
		b.buttons(append(c, p.common(s)...)...)
	}
	b.gap()
	b.buttons(control{id: "add", label: p.text.Lookup(TextButtonAdd), run: func() { p.openForm(false) }})

	if o.TokenProblem != nil {
		b.gap()
		b.text(tui.StyleFail, p.describe(o.TokenProblem))
	}
	for _, host := range o.TokenHosts {
		b.gap()
		b.text(tui.StyleTitle, p.text.Lookup(TextTokenTitle, host))
		b.text(tui.StyleHint, p.text.Lookup(TextTokenNote))
		key := "token:" + host
		p.noticeAt(b, key)
		if !p.running(b, key) {
			b.buttons(control{id: key, label: p.text.Lookup(TextButtonRemove), run: func() { p.askToken(host) }})
		}
	}
}

// hasBlock says that the page has a block for key, where its notice stands.
func (p *Panel) hasBlock(key string) bool {
	if strings.EqualFold(p.overview.Own.Name, key) {
		return true
	}
	for _, s := range p.overview.Others {
		if strings.EqualFold(s.Name, key) {
			return true
		}
	}
	for _, h := range p.overview.TokenHosts {
		if "token:"+h == key {
			return true
		}
	}
	return false
}

// busy says that another action runs for s, which this panel did not start or gave up.
func (p *Panel) busy(b *page, s snippetsource.Source) {
	if s.Busy {
		b.text(tui.StyleHint, p.text.Lookup(TextBusy))
	}
}

// common are the buttons every source may have.
func (p *Panel) common(s snippetsource.Source) []control {
	var c []control
	// A token and a deploy key are two ways to the same access, so one button leads to both.
	switch {
	case allows(s, snippetsource.ActionSetToken):
		c = append(c, control{id: "access:" + s.Name, label: p.text.Lookup(TextButtonAccess), run: func() { p.openAccess(s) }})
	case allows(s, snippetsource.ActionDeployKey):
		c = append(c, control{id: "key:" + s.Name, label: p.text.Lookup(TextButtonShowKey), run: func() { p.openKey(s) }})
	}
	if allows(s, snippetsource.ActionAcceptHostKey) {
		c = append(c, control{id: "hostkey:" + s.Name, label: p.text.Lookup(TextButtonHostKey), run: func() { p.openAccess(s) }})
	}
	if allows(s, snippetsource.ActionSync) {
		c = append(c, control{id: "sync:" + s.Name, label: p.text.Lookup(TextButtonSync), run: func() { p.sync(s.Name) }})
	}
	if allows(s, snippetsource.ActionDisconnect) {
		c = append(c, control{id: "disconnect:" + s.Name, label: p.text.Lookup(TextButtonDisconnect), run: func() { p.impact(s, jobDisconnect) }})
	}
	if allows(s, snippetsource.ActionRemove) {
		c = append(c, control{id: "remove:" + s.Name, label: p.text.Lookup(TextButtonRemove), run: func() { p.impact(s, jobRemove) }})
	}
	return c
}

func allows(s snippetsource.Source, a snippetsource.Action) bool {
	return slices.Contains(s.Actions, a)
}

func (p *Panel) count(s snippetsource.Source) string {
	id := TextCountMany
	if s.Count == 1 {
		id = TextCountOne
	}
	return p.text.Lookup(id, strconv.Itoa(s.Count), s.Folder)
}

// state says in words how s stands, with its problem.
func (p *Panel) state(b *page, s snippetsource.Source) {
	if s.Problem != nil {
		b.text(tui.StyleFail, p.describe(s.Problem))
		b.text(tui.StyleHint, detail(s.Problem.Detail))
		return
	}
	id := TextStateLocal
	switch {
	case !s.Own && !s.Enabled:
		id = TextStateOff
	case s.State == snippetsource.StateNew:
		id = TextStateNew
	case s.State == snippetsource.StateUpToDate:
		id = TextStateUpToDate
	case s.State == snippetsource.StatePending:
		id = TextStatePending
	}
	b.text(tui.StyleText, p.text.Lookup(id))
}
