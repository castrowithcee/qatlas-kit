package snippetpick

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The goldens fix the look of the list, of the values, of the question, of the empty and the broken collection and of the form
// byte for byte, in English and German, wide and narrow, with and without colour. Run with -update to rewrite them.
func TestGoldenPicker(t *testing.T) {
	broken := &snippets.FormatError{Path: "snippets.yaml", Line: 4, Reason: "name must not be empty"}
	newer := &snippets.NewerError{Path: "snippets.yaml", Found: 2, Known: 1}
	bare := func() Spec { return Spec{} }
	for _, tt := range []struct {
		name, look    string
		lang          i18n.Lang
		width, height int
		spec          func() Spec
		do            func(p *Picker)
	}{
		{"list.wide.golden", "plain", i18n.English, 80, 10, func() Spec { return sampleSpec(t) }, nil},
		{"list.wide.de.golden", "plain", i18n.German, 80, 10, func() Spec { return sampleSpec(t) }, nil},
		{"list.wide.dark.golden", "dark", i18n.English, 80, 10, func() Spec { return sampleSpec(t) }, nil},
		{"list.narrow.golden", "plain", i18n.English, 28, 8, func() Spec { return sampleSpec(t) }, nil},
		{"list.low.golden", "plain", i18n.English, 60, 3, func() Spec { return sampleSpec(t) }, nil},
		{"list.filtered.golden", "plain", i18n.English, 60, 8, func() Spec { return sampleSpec(t) }, func(p *Picker) { typeText(p, "files") }},
		{"list.nomatch.golden", "plain", i18n.English, 60, 8, func() Spec { return sampleSpec(t) }, func(p *Picker) { typeText(p, "zzz") }},
		{"list.nomatch.de.golden", "plain", i18n.German, 60, 8, func() Spec { return sampleSpec(t) }, func(p *Picker) { typeText(p, "zzz") }},
		{"list.notoffered.golden", "plain", i18n.English, 70, 10, func() Spec {
			return Spec{List: mine(t, append(sample(), snippets.Snippet{Name: "bad", Command: "ls {}", Files: "[a"})...), Entries: sampleEntries}
		}, nil},
		{"list.failed.golden", "plain", i18n.English, 70, 10, func() Spec {
			return Spec{List: mine(t, snippets.Snippet{Name: "nul", Command: "echo {{x}}"})}
		}, func(p *Picker) {
			choose(t, p, "")
			p.fail(errors.New("value contains a NUL byte"))
		}},
		{"empty.golden", "plain", i18n.English, 70, 6, func() Spec { return Spec{Keys: editKeys()} }, nil},
		{"empty.de.golden", "plain", i18n.German, 70, 6, func() Spec { return Spec{Keys: editKeys()} }, nil},
		{"empty.narrow.golden", "plain", i18n.English, 30, 6, func() Spec { return Spec{Keys: editKeys()} }, nil},
		{"empty.dark.golden", "dark", i18n.English, 70, 6, func() Spec { return Spec{} }, nil},
		{"nofit.golden", "plain", i18n.English, 70, 6, func() Spec {
			return Spec{List: mine(t, sample()[0]), Entries: []string{"b.txt"}}
		}, nil},
		{"broken.golden", "plain", i18n.English, 70, 6, bare, func(p *Picker) { breakWith(p, broken) }},
		{"broken.de.golden", "plain", i18n.German, 70, 6, bare, func(p *Picker) { breakWith(p, broken) }},
		{"newer.golden", "plain", i18n.English, 70, 6, bare, func(p *Picker) { breakWith(p, newer) }},
		{"newer.narrow.golden", "plain", i18n.English, 32, 8, bare, func(p *Picker) { breakWith(p, newer) }},
		{"values.golden", "plain", i18n.English, 60, 14, func() Spec { return sampleSpec(t) }, func(p *Picker) { choose(t, p, "greet") }},
		{"values.de.golden", "plain", i18n.German, 60, 14, func() Spec { return sampleSpec(t) }, func(p *Picker) { choose(t, p, "greet") }},
		{"values.narrow.golden", "plain", i18n.English, 30, 12, func() Spec { return sampleSpec(t) }, func(p *Picker) { choose(t, p, "greet") }},
		{"confirm.golden", "plain", i18n.English, 60, 14, func() Spec { return sampleSpec(t) }, func(p *Picker) { choose(t, p, "remove") }},
		{"confirm.de.golden", "plain", i18n.German, 60, 14, func() Spec { return sampleSpec(t) }, func(p *Picker) { choose(t, p, "remove") }},
		{"confirm.dark.golden", "dark", i18n.English, 60, 14, func() Spec { return sampleSpec(t) }, func(p *Picker) { choose(t, p, "remove") }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := newPicker(t, tt.spec(), tt.lang)
			if tt.do != nil {
				tt.do(p)
			}
			out, _ := p.View(looks(t)[tt.look], tt.width, tt.height)
			checkGolden(t, tt.name, out+"\n")
		})
	}
}

// The window over a screen keeps the screen around it.
func TestGoldenPickerWindow(t *testing.T) {
	for _, tt := range []struct {
		name string
		lang i18n.Lang
		do   func(p *Picker)
	}{
		{"window.golden", i18n.English, nil},
		{"window.de.golden", i18n.German, nil},
		{"window.values.golden", i18n.English, func(p *Picker) { choose(t, p, "greet") }},
		{"window.form.golden", i18n.English, func(p *Picker) { p.Update(press("f7")) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := newPicker(t, sampleSpec(t), tt.lang)
			if tt.do != nil {
				tt.do(p)
			}
			const width, height = 80, 20
			rows := make([]string, height)
			for i := range rows {
				rows[i] = tui.Pad("  background", width)
			}
			out, _, ok := p.Overlay(looks(t)["plain"], strings.Join(rows, "\n"), width, height, tui.Rect{Width: width, Height: height})
			if !ok {
				t.Fatal("the window does not fit")
			}
			checkGolden(t, tt.name, out+"\n")
		})
	}
}

// formFor opens the form of a picker on list for the entry with the name, or for a new one.
func formFor(t *testing.T, list *snippetlist.List, name string, lang i18n.Lang) *Picker {
	t.Helper()
	p := newPicker(t, Spec{List: list, Keys: editKeys(), Tool: "viewer", Writable: func(name string) bool { return name == "web" }}, lang)
	key := "f6"
	if name != "" {
		p.list.SetFilter(name)
		p.narrow()
		key = "f7"
	}
	if p.Update(press(key)); p.save == nil {
		t.Fatalf("no form: %s", p.failure)
	}
	return p
}

// The form, new and changed, for a script, for an own version, with what is wrong and with its questions.
func TestGoldenForm(t *testing.T) {
	fresh := func(*testing.T) (*snippetlist.List, string) { return nil, "" }
	typed := func(t *testing.T, p *Picker) {
		write(t, p.save, FieldName, "water")
		write(t, p.save, FieldText, "# don't rush\necho {{bed}} >> notes.txt")
	}
	wrong := func(t *testing.T, p *Picker) {
		write(t, p.save, FieldName, "water")
		write(t, p.save, FieldText, "echo {{bed}}\nshow ) 'v'")
	}
	test := func(t *testing.T, p *Picker) {
		write(t, p.save, FieldName, "water")
		write(t, p.save, FieldText, "[[ -f notes.txt ]] && cat notes.txt")
	}
	for _, tt := range []struct {
		name, look    string
		lang          i18n.Lang
		width, height int
		list          func(t *testing.T) (*snippetlist.List, string)
		entry         string
		do            func(t *testing.T, p *Picker)
	}{
		{"form.new.golden", "plain", i18n.English, 80, 44, world, "", nil},
		{"form.new.de.golden", "plain", i18n.German, 80, 44, world, "", nil},
		{"form.typed.golden", "plain", i18n.English, 80, 52, fresh, "", typed},
		{"form.typed.dark.golden", "dark", i18n.English, 80, 52, fresh, "", typed},
		{"form.typed.narrow.golden", "plain", i18n.English, 36, 40, fresh, "", typed},
		{"form.typed.low.golden", "plain", i18n.English, 60, 11, fresh, "", typed},
		{"form.wide.golden", "plain", i18n.English, 130, 24, fresh, "", typed},
		{"form.syntax.golden", "plain", i18n.English, 80, 44, fresh, "", wrong},
		{"form.syntax.de.golden", "plain", i18n.German, 130, 30, fresh, "", wrong},
		{"form.syntax.narrow.golden", "plain", i18n.English, 36, 30, fresh, "", wrong},
		{"form.syntax.narrow.de.golden", "plain", i18n.German, 36, 30, fresh, "", wrong},
		{"form.dialect.de.golden", "plain", i18n.German, 80, 30, fresh, "", test},
		{"form.own.golden", "plain", i18n.English, 80, 44, world, "tidy", nil},
		{"form.script.golden", "plain", i18n.English, 80, 60, world, "water the beds", nil},
		{"form.shared.de.golden", "plain", i18n.German, 80, 44, world, "uptime", nil},
		{"form.problem.golden", "plain", i18n.English, 80, 44, fresh, "", func(t *testing.T, p *Picker) { p.Update(press("ctrl+s")) }},
		{"form.secret.golden", "plain", i18n.English, 80, 20, fresh, "", func(t *testing.T, p *Picker) {
			write(t, p.save, FieldName, "login")
			write(t, p.save, FieldText, "login --"+secret())
			p.Update(press("ctrl+s"))
		}},
		{"form.leave.de.golden", "plain", i18n.German, 80, 20, fresh, "", func(t *testing.T, p *Picker) {
			write(t, p.save, FieldName, "login")
			p.Update(press("esc"))
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			list, _ := tt.list(t)
			if list == nil {
				list = mine(t)
			}
			p := formFor(t, list, tt.entry, tt.lang)
			if tt.do != nil {
				tt.do(t, p)
			}
			out, _ := p.View(looks(t)[tt.look], tt.width, tt.height)
			checkGolden(t, tt.name, out+"\n")
		})
	}
}
