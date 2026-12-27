package snippetpick

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets"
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
		{"empty.golden", "plain", i18n.English, 70, 6, func() Spec { return Spec{Save: tui.ActionSave} }, nil},
		{"empty.de.golden", "plain", i18n.German, 70, 6, func() Spec { return Spec{Save: tui.ActionSave} }, nil},
		{"empty.narrow.golden", "plain", i18n.English, 30, 6, func() Spec { return Spec{Save: tui.ActionSave} }, nil},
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

func TestGoldenSaveForm(t *testing.T) {
	for _, tt := range []struct {
		name, look    string
		lang          i18n.Lang
		width, height int
		do            func(t *testing.T, f *SaveForm)
	}{
		{"save.wide.golden", "plain", i18n.English, 80, 30, nil},
		{"save.wide.de.golden", "plain", i18n.German, 80, 30, nil},
		{"save.dark.golden", "dark", i18n.English, 80, 30, nil},
		{"save.narrow.golden", "plain", i18n.English, 34, 24, nil},
		{"save.problem.golden", "plain", i18n.English, 80, 34, func(t *testing.T, f *SaveForm) { f.Update(press("ctrl+s")) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newSaveForm(t, SaveSpec{File: newFile(t), Command: "tail -n 50 {}", Tool: "viewer"}, tt.lang)
			if tt.do != nil {
				tt.do(t, f)
			}
			out, _ := f.View(looks(t)[tt.look], tt.width, tt.height)
			checkGolden(t, tt.name, out+"\n")
		})
	}
}
