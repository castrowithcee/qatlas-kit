package tui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

var italic = regexp.MustCompile(`\x1b\[(?:[0-9;]*;)?3(?:;|m)`)

// The empty search fields of the list, the help and the filter bar share one placeholder look: not the hint
// role, and an attribute typed text does not carry; without colour and attributes it is plain text.
func TestSearchPlaceholderLook(t *testing.T) {
	list := filledList(t, func(s *ListSpec) { s.Search, s.Keys.Search = SearchAsTyped, "" })
	help := newSearchHelp(t, i18n.English)
	help.openSearch()
	bar, _ := longBar(t, i18n.English, pagedKeys())
	keysTo2(bar, "enter")
	for name, st := range looks(t) {
		want := st.placeholder("Type to search")
		helpView, _ := help.View(st, 60, 14)
		barView, _ := bar.ValueList(st, 60, 24)
		fields := map[string]string{"list": list.searchField(40, FieldsFramed, st, false)[0], "help": helpView, "bar": barView}
		if strings.Contains(want, "\x1b[") {
			if strings.Contains(want, st.Render(StyleHint, "Type to search")) || !italic.MatchString(want) {
				t.Errorf("%s: placeholder %q is dimmed or not italic", name, want)
			}
			if typed := st.Render(StyleText, "Type to search"); italic.MatchString(typed) {
				t.Errorf("%s: typed text is italic", name)
			}
		} else if want != "Type to search" {
			t.Errorf("%s: plain placeholder %q", name, want)
		}
		for field, out := range fields {
			if !strings.Contains(out, want) {
				t.Errorf("%s/%s: %q lacks the placeholder %q", name, field, out, want)
			}
		}
	}
}

const raw = "Type\x1b[2J to\x07 search"

// rawPlaceholders answers the two search placeholder texts with raw: the module texts cannot be replaced by a
// catalog.
type rawPlaceholders struct {
	Translator
	text string
}

func (r rawPlaceholders) Lookup(id TextID, args ...any) string {
	if id == TextSearchPrompt || id == TextSearchKey {
		return r.text
	}
	return r.Translator.Lookup(id, args...)
}

// A control character in a placeholder text is shown escaped and never reaches the screen.
func TestSearchPlaceholderEscapesControlCharacters(t *testing.T) {
	const want = `Type\x1b[2J to\a search`
	for look, st := range looks(t) {
		keys := sampleKeymap(t, st.Charset())
		tr := func(cat i18n.Catalogs[TextID]) Translator {
			return rawPlaceholders{newTranslator(t, i18n.English, cat, keys), raw}
		}
		views := map[string]string{}
		for name, mode := range map[string]ListSearch{"list typed": SearchAsTyped, "list by key": SearchByKey} {
			spec := ListSpec{Columns: sampleColumns(), Keys: sampleListKeys(), Empty: "list.empty", NoGroup: "list.nogroup", Search: mode}
			l, err := NewList(spec, keys, tr(listCatalogs()))
			if err != nil {
				t.Fatal(err)
			}
			views[name] = l.searchField(60, FieldsFramed, st, false)[0]
		}
		hkeys := f9Keymap(t)
		h, err := NewHelp(searchSpec(i18n.English), hkeys, rawPlaceholders{newTranslator(t, i18n.English, helpCatalogs(), hkeys), raw})
		if err != nil {
			t.Fatal(err)
		}
		h.openSearch()
		views["help"], _ = h.View(st, 60, 14)
		bar, err := NewFilterBar(FilterBarSpec{Fields: longBarFields(), Keys: pagedKeys()}, keys, tr(listCatalogs()))
		if err != nil {
			t.Fatal(err)
		}
		bar.Focus(false)
		keysTo2(bar, "enter")
		views["bar"], _ = bar.ValueList(st, 60, 24)
		for name, view := range views {
			plain := ansi.Strip(view)
			if strings.ContainsAny(plain, "\x1b\x07") || !strings.Contains(plain, want) {
				t.Errorf("%s/%s: placeholder is not shown escaped:\n%q", look, name, plain)
			}
		}
	}
}

func longBarFields() []FilterField {
	var options []Choice
	for _, id := range []ChoiceID{"a", "b", "c"} {
		options = append(options, Choice{ID: id, Label: "bar.state.all"})
	}
	return []FilterField{{ID: "city", Label: "bar.state", Selected: "a", Options: options}}
}
