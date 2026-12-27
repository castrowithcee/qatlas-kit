package tui

import (
	"slices"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// searchSite is one search of the kit: draw shows it in the flat look in a view of width cells with query typed,
// the search focused or not. states are the focus states it can be in.
type searchSite struct {
	draw   func(t *testing.T, st Styles, width int, query string, focused bool) (string, []Target)
	states []bool
}

var (
	bothStates  = []bool{true, false}
	focusedOnly = []bool{true}
)

// searchSites names every search. A new one is added here.
var searchSites = map[string]searchSite{
	"List": {states: bothStates, draw: func(t *testing.T, st Styles, width int, query string, focused bool) (string, []Target) {
		l, _ := newSampleList(t, st, i18n.English, func(s *ListSpec) { s.FieldLook, s.Search = FieldsFlat, SearchAsTyped })
		l.query = newTextLine(query)
		l.SetFocused(focused)
		return l.View(st, width, 12)
	}},
	"FilterBar": {states: bothStates, draw: func(t *testing.T, st Styles, width int, query string, focused bool) (string, []Target) {
		keys := sampleKeymap(t, st.Charset())
		text := newTranslator(t, i18n.English, listCatalogs(), keys)
		l, _ := newSampleList(t, st, i18n.English, func(s *ListSpec) {
			s.FieldLook, s.Search, s.SearchInBar = FieldsFlat, SearchAsTyped, true
		})
		b, err := NewFilterBar(FilterBarSpec{Fields: sampleFields()[:1], Keys: sampleFilterKeys, List: l, FieldLook: FieldsFlat}, keys, text)
		if err != nil {
			t.Fatal(err)
		}
		l.query, l.searching = newTextLine(query), focused
		l.SetFocused(focused)
		return b.View(st, width)
	}},
	"FilterBar values": {states: focusedOnly, draw: func(t *testing.T, st Styles, width int, query string, _ bool) (string, []Target) {
		keys := sampleKeymap(t, st.Charset())
		b, err := NewFilterBar(FilterBarSpec{Fields: sampleFields(), Keys: sampleFilterKeys, FieldLook: FieldsFlat}, keys,
			newTranslator(t, i18n.English, listCatalogs(), keys))
		if err != nil {
			t.Fatal(err)
		}
		b.Focus(false)
		b.View(st, 100)
		b.Update(keyOf("enter"))
		b.query = newTextLine(query)
		return b.ValueList(st, width, 20)
	}},
	"FileBrowser": {states: focusedOnly, draw: func(t *testing.T, st Styles, width int, query string, _ bool) (string, []Target) {
		b := optionLoaded(t, func(s *FileBrowserSpec) { s.FieldLook = FieldsFlat })
		b.list.searching, b.list.query = true, newTextLine(query)
		return b.View(st, width, 14)
	}},
	"DocTabs": {states: focusedOnly, draw: func(t *testing.T, st Styles, width int, query string, _ bool) (string, []Target) {
		d := newDocTabs(t, i18n.English, []DocTab{{ID: "a", Title: "one"}, {ID: "b", Title: "two"}}, "a")
		d.km.look = FieldsFlat
		d.OpenChoice()
		d.list.query = newTextLine(query)
		return d.ChoiceView(st, width, 20)
	}},
	"ActionOverview": {states: bothStates, draw: func(t *testing.T, st Styles, width int, query string, focused bool) (string, []Target) {
		o := newActionOverview(t, i18n.English, "", func(s *ActionOverviewSpec) { s.FieldLook = FieldsFlat })
		o.searching, o.query = focused, newTextLine(query)
		return o.View(st, width, 20)
	}},
	"Help": {states: focusedOnly, draw: func(t *testing.T, st Styles, width int, query string, _ bool) (string, []Target) {
		spec := searchSpec(i18n.English)
		spec.FieldLook = FieldsFlat
		keys := f9Keymap(t)
		h, err := NewHelp(spec, keys, newTranslator(t, i18n.English, helpCatalogs(), keys))
		if err != nil {
			t.Fatal(err)
		}
		searchFor(t, h, query)
		return h.View(st, width, 20)
	}},
	"TextView": {states: focusedOnly, draw: func(t *testing.T, st Styles, width int, query string, _ bool) (string, []Target) {
		v := newText(t, TextViewSpec{FieldLook: FieldsFlat}, i18n.English)
		v.searching, v.query = true, newTextLine(query)
		return v.View(st, width, 8)
	}},
	"LogView": {states: focusedOnly, draw: func(t *testing.T, st Styles, width int, query string, _ bool) (string, []Target) {
		l := newLog(t, LogViewSpec{FieldLook: FieldsFlat}, i18n.English)
		l.searching, l.query = true, newTextLine(query)
		return l.View(st, width, 8)
	}},
	"Editor": {states: bothStates, draw: func(t *testing.T, st Styles, width int, query string, focused bool) (string, []Target) {
		e := newEditor(t, EditorSpec{FieldLook: FieldsFlat}, "one\ntwo")
		e.SetReadOnly(true)
		e.openSearch()
		e.search.find, e.blurred = newTextLine(query), !focused
		return e.View(st, width, 10)
	}},
	"CommandLine": {states: focusedOnly, draw: func(t *testing.T, st Styles, width int, query string, _ bool) (string, []Target) {
		c, keys := sampleCommandLine(t, i18n.English, sampleCommands())
		if err := keys.SetLook(FieldsFlat); err != nil {
			t.Fatal(err)
		}
		c.line = newTextLine(query)
		return c.View(st, width, 14)
	}},
}

// searchStyles are the looks of looks with no icons, the symbols and a Nerd Font.
func searchStyles(t *testing.T) map[string]Styles {
	t.Helper()
	icons := newIcons(t, IconsSpec{Icons: []Icon{{Name: searchIcon, Symbol: "\u2315", NerdFont: "\uf002"}}})
	out := map[string]Styles{}
	for name, st := range looks(t) {
		out[name] = st
		out[name+"+symbol"] = st.WithIcons(icons)
		nerd := st.WithIcons(icons)
		nerd.icons.form = IconNerdFont
		out[name+"+nerd"] = nerd
		none := st.WithIcons(icons)
		none.icons.form = IconNone
		out[name+"+iconnone"] = none
	}
	return out
}

// barIn cuts the search bar out of a view: the row with mark, as wide as the run of line characters below it.
func searchBarIn(t *testing.T, view, mark string) (row, rule string, x, y, width int) {
	t.Helper()
	lines := strings.Split(ansi.Strip(view), "\n")
	for i := 0; i+1 < len(lines); i++ {
		at := strings.Index(lines[i], mark)
		if at < 0 {
			continue
		}
		col := ansi.StringWidth(lines[i][:at])
		under := []rune(lines[i+1])
		isRule := func(r rune) bool { return strings.ContainsRune("─━-=", r) }
		if col >= len(under) || !isRule(under[col]) {
			continue
		}
		from, to := col, col
		for from > 0 && isRule(under[from-1]) {
			from--
		}
		for to < len(under) && isRule(under[to]) {
			to++
		}
		return ansi.Cut(lines[i], from, to), ansi.Cut(lines[i+1], from, to), from, i, to - from
	}
	t.Fatalf("no search bar with %q and a line below\n%s", mark, ansi.Strip(view))
	return "", "", 0, 0, 0
}

// Every search draws the same two rows in the same width and state, and a click on its text sets the cursor there.
func TestEverySearchDrawsTheSameSearchBar(t *testing.T) {
	text := newTranslator(t, i18n.English, nil, sampleKeymap(t, CharsetUnicode))
	for look, st := range searchStyles(t) {
		for name, site := range searchSites {
			for _, width := range []int{45, 80, 100, 200} {
				for _, query := range []string{"", "zqzq"} {
					for _, focused := range site.states {
						mark := "zq"
						if query == "" {
							mark = "Search"
						}
						view, targets := site.draw(t, st, width, query, focused)
						row, rule, x, y, w := searchBarIn(t, view, mark)
						line := newTextLine(query)
						want := st.searchBar(text, &line, w, focused)
						if row != ansi.Strip(want[0]) || rule != ansi.Strip(want[1]) {
							t.Errorf("%s, %s, %d, %q, focused %v:\n%q\n%q\nwant\n%q\n%q", name, look, width, query, focused,
								row, rule, ansi.Strip(want[0]), ansi.Strip(want[1]))
						}
						if heavy := strings.ContainsAny(rule, "━="); heavy != focused {
							t.Errorf("%s, %s: focused %v, line %q", name, look, focused, rule)
						}
						if query == "" {
							continue
						}
						col := x + ansi.StringWidth(row[:strings.Index(row, query)])
						ok := slices.ContainsFunc(targets, func(tg Target) bool {
							return tg.line != nil && tg.Rect.X == col && tg.Rect.Y == y && tg.Rect.Width == x+w-1-col
						})
						if !ok {
							t.Errorf("%s, %s, %d: no target on the text at %d,%d of %d cells: %+v", name, look, width, col, y, w, targets)
						}
					}
				}
			}
		}
	}
}

// The magnifier leads the text where the styles show icons and goes without a gap where they do not; an empty bar
// with the focus shows its cursor, so the focus is there without the line and without colour.
func TestTheSearchBarShowsItsIconAndCursor(t *testing.T) {
	all := searchStyles(t)
	text := newTranslator(t, i18n.English, nil, sampleKeymap(t, CharsetUnicode))
	for look, col := range map[string]int{"dark": 1, "dark+iconnone": 1, "noneascii+symbol": 1, "dark+symbol": 3, "dark+nerd": 3} {
		st := all[look]
		if _, got := st.searchLead(30); got != col {
			t.Errorf("%s: the text starts in column %d, want %d", look, got, col)
		}
		lead, got := st.searchLead(30)
		if (lead == "") != (got == 1) || got != 1+lipgloss.Width(lead) {
			t.Errorf("%s: lead %q, column %d", look, lead, got)
		}
		var line textLine
		idle, focused := st.searchBar(text, &line, 30, false)[0], st.searchBar(text, &line, 30, true)[0]
		if idle == focused {
			t.Errorf("%s: the focus does not show in the row %q", look, idle)
		}
		if ansi.StringWidth(focused) != 30 {
			t.Errorf("%s: %d cells", look, ansi.StringWidth(focused))
		}
	}
}
