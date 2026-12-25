package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// Every part with a one-line field selects, copies and pastes with the same keys, takes a paste and lets a
// double click select a word.
func TestEveryFieldTakesTheKeysTheMouseAndAPaste(t *testing.T) {
	st := looks(t)["dark"]
	type part struct {
		press func(tea.KeyPressMsg)
		paste func(string)
		draw  func() []Target
		text  func() *textLine
		keys  func() *Keymap
		// click is the part's own Click, where a click on the field needs it.
		click func(MouseResult)
	}
	parts := map[string]func() part{
		"form": func() part {
			f := newSampleForm(t, i18n.English, nil)
			f.fields[f.index("name")].line.reset("")
			f.Focus("name")
			return part{func(m tea.KeyPressMsg) { f.Update(m) }, func(s string) { f.Paste(s) },
				func() []Target { _, ts := f.View(st, 60, 20); return ts },
				func() *textLine { return &f.fields[f.index("name")].line.textLine }, func() *Keymap { return f.table },
				func(r MouseResult) { f.Click(r) }}
		},
		"dialog": func() part {
			spec := plainInputSpec()
			spec.Input.Value = ""
			d := newSampleDialog(t, spec, i18n.English)
			return part{func(m tea.KeyPressMsg) { d.Update(m) }, func(s string) { d.Paste(s) },
				func() []Target {
					_, ts, _ := d.Overlay(st, sampleScreen(90, 30), 90, 30, Rect{Y: 2, Width: 90, Height: 27})
					return ts
				},
				func() *textLine { return &d.input.textLine }, func() *Keymap { return d.keys },
				func(r MouseResult) { d.Click(r) }}
		},
		"filter values": func() part {
			b, _ := longBar(t, i18n.English, pagedKeys())
			keysTo2(b, "enter")
			return part{func(m tea.KeyPressMsg) { b.Update(m) }, func(s string) { b.Paste(s) },
				func() []Target { _, ts := b.ValueList(st, 60, 24); return ts },
				func() *textLine { return &b.query }, func() *Keymap { return b.keys },
				func(r MouseResult) { b.Click(r) }}
		},
		"file browser": func() part {
			b := loaded(t, i18n.English, nil, mixedEntries())
			b.Update(press("/"))
			return part{func(m tea.KeyPressMsg) { b.Update(m) }, func(s string) { b.Paste(s) },
				func() []Target { _, ts := b.View(st, 80, 20); return ts },
				func() *textLine { return &b.list.query }, func() *Keymap { return b.keys },
				func(r MouseResult) { b.Click(r) }}
		},
		"list": func() part {
			l := filledList(t, nil)
			l.Act(l.spec.Keys.Search)
			return part{func(m tea.KeyPressMsg) { l.Update(m) }, func(s string) { l.Paste(s) },
				func() []Target { _, ts := l.View(st, 60, 20); return ts },
				func() *textLine { return &l.query }, func() *Keymap { return l.keys },
				func(r MouseResult) { l.Click(r) }}
		},
		"log": func() part {
			l := newLog(t, LogViewSpec{}, i18n.English)
			l.Update(typed('/'))
			return part{func(m tea.KeyPressMsg) { l.Update(m) }, func(s string) { l.Paste(s) },
				func() []Target { _, ts := l.View(st, 80, 10); return ts },
				func() *textLine { return &l.query }, func() *Keymap { return l.keys },
				func(r MouseResult) { l.Click(r) }}
		},
		"text view": func() part {
			v := newText(t, TextViewSpec{}, i18n.English)
			v.Update(typed('/'))
			return part{func(m tea.KeyPressMsg) { v.Update(m) }, func(s string) { v.Paste(s) },
				func() []Target { _, ts := v.View(st, 80, 10); return ts },
				func() *textLine { return &v.query }, func() *Keymap { return v.keys },
				func(r MouseResult) { v.Click(r) }}
		},
		"help": func() part {
			h := newSearchHelp(t, i18n.English)
			searchFor(t, h, "")
			return part{func(m tea.KeyPressMsg) { h.Update(m) }, func(s string) { h.Paste(s) },
				func() []Target { _, ts := h.View(st, 60, 20); return ts },
				func() *textLine { return &h.search.query }, func() *Keymap { return h.keys },
				func(r MouseResult) { h.Click(r) }}
		},
		"action overview": func() part {
			o := newActionOverview(t, i18n.English, "")
			o.Act(o.spec.Keys.Search)
			return part{func(m tea.KeyPressMsg) { o.Update(m) }, func(s string) { o.Paste(s) },
				func() []Target { _, ts := o.View(st, 80, 30); return ts },
				func() *textLine { return &o.query }, func() *Keymap { return o.keys },
				func(r MouseResult) { o.Click(r) }}
		},
		"command line": func() part {
			c, keys := sampleCommandLine(t, i18n.English, sampleCommands())
			return part{func(m tea.KeyPressMsg) { c.Update(m) }, func(s string) { c.Paste(s) },
				func() []Target { _, ts := c.View(st, 60, 20); return ts },
				func() *textLine { return &c.line }, func() *Keymap { return keys },
				func(r MouseResult) { c.Click(r) }}
		},
		"editor search": func() part {
			e := searching(t, "|text", "")
			// An editor asks its application for the text of ctrl+v.
			return part{func(m tea.KeyPressMsg) {
				if res, _ := e.Update(m); res.Paste {
					e.Paste(res.Text)
				}
			}, func(s string) { e.Paste(s) },
				func() []Target { _, ts := e.View(st, 80, 10); return ts },
				func() *textLine { return &e.search.find }, func() *Keymap { return e.keys },
				func(r MouseResult) { e.Click(r) }}
		},
	}
	for name, build := range parts {
		p := build()
		for _, r := range "one two" {
			p.press(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
		p.press(deskKey("ctrl+a"))
		p.press(deskKey("ctrl+c"))
		if got := p.keys().Copied(); got != "one two" {
			t.Errorf("%s: copied %q", name, got)
		}
		p.press(deskKey("ctrl+x"))
		p.press(deskKey("ctrl+v"))
		p.press(deskKey("ctrl+v"))
		p.press(deskKey("ctrl+z"))
		if got := p.text().String(); got != "one two" {
			t.Errorf("%s: cut, two pastes and undo give %q", name, got)
		}
		p.press(deskKey("ctrl+y"))
		if got := p.text().String(); got != "one twoone two" {
			t.Errorf("%s: redo gives %q", name, got)
		}
		p.press(deskKey("home"))
		p.press(deskKey("shift+end"))
		if got := selectedIn(p.text()); got != "[one twoone two]" {
			t.Errorf("%s: home and shift+end give %q", name, got)
		}
		p.press(deskKey("end"))
		if c := p.text().cursor; c != len(p.text().runes) {
			t.Errorf("%s: end leaves the cursor at %d", name, c)
		}
		p.press(deskKey("ctrl+a"))
		p.paste("red pear")
		if got := p.text().String(); got != "red pear" {
			t.Errorf("%s: a paste over the selection gives %q", name, got)
		}

		var field Rect
		targets := p.draw()
		for _, tg := range targets {
			if tg.line == p.text() {
				field = tg.Rect
			}
		}
		if field.Width == 0 {
			t.Errorf("%s: the field has no target", name)
			continue
		}
		m := NewMouseMap(targets, true, &Clicks{})
		at := tea.Mouse{X: field.X + 5, Y: field.Y, Button: tea.MouseLeft}
		for range 2 {
			p.click(m.Handle(tea.MouseClickMsg(at)))
			m.Handle(tea.MouseReleaseMsg(at))
		}
		if got := selectedIn(p.text()); got != "red [pear]" {
			t.Errorf("%s: a double click gives %q", name, got)
		}
	}
}

// The target of a field lies on the text it draws, on a flat field as on a framed one.
func TestTheTargetOfAFieldLiesOnItsText(t *testing.T) {
	st := looks(t)["dark"]
	for _, look := range []FieldLook{FieldsFramed, FieldsFlat} {
		f := newSampleForm(t, i18n.English, func(s *FormSpec) { s.FieldLook = look })
		f.fields[f.index("name")].line.reset("")
		f.Focus("name")
		f.Paste("red pear")
		spec := plainInputSpec()
		spec.Input.Value, spec.FieldLook = "red pear", look
		d := newSampleDialog(t, spec, i18n.English)
		l := filledList(t, func(s *ListSpec) { s.FieldLook = look })
		l.Act(l.spec.Keys.Search)
		l.Paste("red pear")
		log := newLog(t, LogViewSpec{FieldLook: look}, i18n.English)
		log.Update(typed('/'))
		log.Paste("red pear")
		o := newActionOverview(t, i18n.English, "", func(s *ActionOverviewSpec) { s.FieldLook = look })
		o.Act(o.spec.Keys.Search)
		o.Paste("red pear")
		h := newSearchHelp(t, i18n.English)
		h.spec.FieldLook = look
		searchFor(t, h, "red pear")
		e := searching(t, "|text", "red pear")
		e.spec.FieldLook = look
		for name, draw := range map[string]func() (string, []Target){
			"form":     func() (string, []Target) { return f.View(st, 60, 20) },
			"dialog":   func() (string, []Target) { return d.View(st, 60, 20) },
			"list":     func() (string, []Target) { return l.View(st, 60, 20) },
			"log":      func() (string, []Target) { return log.View(st, 80, 10) },
			"overview": func() (string, []Target) { return o.View(st, 80, 30) },
			"help":     func() (string, []Target) { return h.View(st, 60, 20) },
			"editor":   func() (string, []Target) { return e.View(st, 80, 10) },
		} {
			out, targets := draw()
			rows, found := strings.Split(ansi.Strip(out), "\n"), false
			for _, tg := range targets {
				if tg.line == nil || tg.line.String() != "red pear" {
					continue
				}
				found = true
				if got := []rune(rows[tg.Rect.Y])[tg.Rect.X:]; !strings.HasPrefix(string(got), "red pear") {
					t.Errorf("%s, look %d: the target starts at %q", name, look, string(got))
				}
			}
			if !found {
				t.Errorf("%s, look %d: the field has no target", name, look)
			}
		}
	}
}

// A part takes a paste only while its field takes text, and what it shows follows the pasted text.
func TestAPasteNeedsAFieldThatTakesText(t *testing.T) {
	o := newActionOverview(t, i18n.English, "")
	rows := len(o.shown())
	if o.Paste("quit") || o.query.String() != "" {
		t.Error("the overview took a paste without a filter")
	}
	o.Act(o.spec.Keys.Search)
	o.cursor = 1
	if !o.Paste("quit\n") || o.query.String() != "quit" || o.cursor != 0 || len(o.shown()) >= rows {
		t.Errorf("overview: %q, cursor %d, %d of %d rows", o.query.String(), o.cursor, len(o.shown()), rows)
	}

	b, _ := longBar(t, i18n.English, pagedKeys())
	last := b.fields[b.focus].Options[len(b.fields[b.focus].Options)-2].shown(b.text)
	if b.Paste(last) || b.query.String() != "" {
		t.Error("the bar took a paste without open values")
	}
	keysTo2(b, "enter")
	if !b.Paste(last+"\n") || b.query.String() != last || !slices.Contains(b.matches(), b.choice) {
		t.Errorf("filter values: %q, cursor on %d of %v", b.query.String(), b.choice, b.matches())
	}
	b.openModal()
	if b.Paste("x") {
		t.Error("the filter modal took a paste")
	}

	f := loaded(t, i18n.English, []string{"beds"}, mixedEntries())
	if f.Paste("*n8n") || f.list.Query() != "" {
		t.Error("the browser took a paste without a filter")
	}
}

func TestAPastedSearchOfAFileBrowserIsTakenOnce(t *testing.T) {
	b := loaded(t, i18n.English, []string{"beds"}, mixedEntries())
	b.Update(press("/"))
	if !b.Paste("*n8n\n") || !b.Searching() {
		t.Fatal("the paste starts no search")
	}
	s, ok := b.TakeSearch()
	if !ok || s.Query != "n8n" || !slices.Equal(s.Dir, []string{"beds"}) {
		t.Fatalf("request %+v, %v", s, ok)
	}
	if _, again := b.TakeSearch(); again {
		t.Error("the request is handed out twice")
	}
	if current, _ := b.SetMatches(s, FileFound{Matches: hitPaths()}); !current {
		t.Error("the answer is not taken")
	}

	b.Paste("x")
	if r, _ := b.Update(press("y")); r.Search == nil {
		t.Fatal("typing asks for nothing")
	}
	if s, ok := b.TakeSearch(); ok {
		t.Errorf("a request typing replaced is handed out: %+v", s)
	}
}
