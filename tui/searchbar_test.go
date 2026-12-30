package tui

import (
	"slices"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// searchSite is one search of the kit: draw shows it in a view of width by height cells with query typed,
// the search focused or not. states are the focus states it can be in.
type searchSite struct {
	draw   func(t *testing.T, st Styles, width, height int, query string, focused bool) (string, []Target)
	states []bool
}

var (
	bothStates  = []bool{true, false}
	focusedOnly = []bool{true}
)

// searchSites names every search. A new one is added here.
var searchSites = map[string]searchSite{
	"List": {states: bothStates, draw: func(t *testing.T, st Styles, width, height int, query string, focused bool) (string, []Target) {
		l, _ := newSampleList(t, st, i18n.English, func(s *ListSpec) { s.Search = SearchAsTyped })
		l.query = newTextLine(query)
		l.SetFocused(focused)
		return l.View(st, width, height)
	}},
	"FilterBar": {states: bothStates, draw: func(t *testing.T, st Styles, width, height int, query string, focused bool) (string, []Target) {
		keys := sampleKeymap(t, st.Charset())
		text := newTranslator(t, i18n.English, listCatalogs(), keys)
		l, _ := newSampleList(t, st, i18n.English, func(s *ListSpec) {
			s.Search, s.SearchInBar = SearchAsTyped, true
		})
		b, err := NewFilterBar(FilterBarSpec{Fields: sampleFields()[:1], Keys: sampleFilterKeys, List: l}, keys, text)
		if err != nil {
			t.Fatal(err)
		}
		l.query, l.searching = newTextLine(query), focused
		l.SetFocused(focused)
		b.Fit(height)
		return b.View(st, width)
	}},
	"FilterBar values": {states: focusedOnly, draw: func(t *testing.T, st Styles, width, height int, query string, _ bool) (string, []Target) {
		keys := sampleKeymap(t, st.Charset())
		b, err := NewFilterBar(FilterBarSpec{Fields: sampleFields(), Keys: sampleFilterKeys}, keys,
			newTranslator(t, i18n.English, listCatalogs(), keys))
		if err != nil {
			t.Fatal(err)
		}
		b.Focus(false)
		b.View(st, 100)
		b.Update(keyOf("enter"))
		b.query = newTextLine(query)
		return b.ValueList(st, width, height)
	}},
	"FileBrowser": {states: focusedOnly, draw: func(t *testing.T, st Styles, width, height int, query string, _ bool) (string, []Target) {
		b := optionLoaded(t, nil)
		b.list.searching, b.list.query = true, newTextLine(query)
		return b.View(st, width, height)
	}},
	"DocTabs": {states: focusedOnly, draw: func(t *testing.T, st Styles, width, height int, query string, _ bool) (string, []Target) {
		d := newDocTabs(t, i18n.English, []DocTab{{ID: "a", Title: "one"}, {ID: "b", Title: "two"}}, "a")
		d.OpenChoice()
		d.list.query = newTextLine(query)
		return d.ChoiceView(st, width, height)
	}},
	"ActionOverview": {states: focusedOnly, draw: func(t *testing.T, st Styles, width, height int, query string, _ bool) (string, []Target) {
		o := newActionOverview(t, i18n.English, "")
		o.query = newTextLine(query)
		return o.View(st, width, height)
	}},
	"Help": {states: focusedOnly, draw: func(t *testing.T, st Styles, width, height int, query string, _ bool) (string, []Target) {
		spec := searchSpec(i18n.English)
		keys := f9Keymap(t)
		h, err := NewHelp(spec, keys, newTranslator(t, i18n.English, helpCatalogs(), keys))
		if err != nil {
			t.Fatal(err)
		}
		searchFor(t, h, query)
		return h.View(st, width, height)
	}},
	"TextView": {states: focusedOnly, draw: func(t *testing.T, st Styles, width, height int, query string, _ bool) (string, []Target) {
		v := newText(t, TextViewSpec{}, i18n.English)
		v.searching, v.query = true, newTextLine(query)
		return v.View(st, width, height)
	}},
	"MarkdownView": {states: focusedOnly, draw: func(t *testing.T, st Styles, width, height int, query string, _ bool) (string, []Target) {
		v := newMarkdown(t, MarkdownViewSpec{}, i18n.English, "")
		v.searching, v.query = true, newTextLine(query)
		return v.View(st, width, height)
	}},
	"LogView": {states: focusedOnly, draw: func(t *testing.T, st Styles, width, height int, query string, _ bool) (string, []Target) {
		l := newLog(t, LogViewSpec{}, i18n.English)
		l.searching, l.query = true, newTextLine(query)
		return l.View(st, width, height)
	}},
	"Editor": {states: bothStates, draw: func(t *testing.T, st Styles, width, height int, query string, focused bool) (string, []Target) {
		e := newEditor(t, EditorSpec{}, "one\ntwo")
		e.SetReadOnly(true)
		e.openSearch()
		e.search.find, e.blurred = newTextLine(query), !focused
		return e.View(st, width, height)
	}},
	"Editor replace": {states: focusedOnly, draw: func(t *testing.T, st Styles, width, height int, query string, _ bool) (string, []Target) {
		e := newEditor(t, EditorSpec{}, "one\ntwo")
		e.openSearch()
		e.search.replace, e.search.field = newTextLine(query), editorInReplace
		return e.View(st, width, height+3)
	}},
	"Settings": {states: bothStates, draw: func(t *testing.T, st Styles, width, height int, query string, focused bool) (string, []Target) {
		a := newSettingsApp(t, width, 30, nil)
		a.settings.query, a.settings.focused, a.settings.zone = newTextLine(query), focused, settingsSearch
		return a.settings.View(st, width, height)
	}},
	"CommandLine": {states: focusedOnly, draw: func(t *testing.T, st Styles, width, height int, query string, _ bool) (string, []Target) {
		c, _ := sampleCommandLine(t, i18n.English, sampleCommands())
		c.line = newTextLine(query)
		return c.View(st, width, height)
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

// searchBarIn cuts the search bar out of a view: the rows around the one with mark, as wide as the frame or the
// line below. rows is 3 with a frame, 2 with a line, and 0 where there is neither.
func searchBarIn(view, mark string) (bar []string, x, y, rows int) {
	lines := strings.Split(ansi.Strip(view), "\n")
	isRule := func(r rune) bool { return strings.ContainsRune("─━-=", r) }
	isCorner := func(r rune) bool { return strings.ContainsRune("╭╮╰╯+", r) }
	// run is the line of rule characters over or under column col, with its corners where it has them.
	run := func(line string, col int) (from, to int, corners bool) {
		r := []rune(line)
		if col >= len(r) || !isRule(r[col]) {
			return 0, 0, false
		}
		from, to = col, col
		for from > 0 && isRule(r[from-1]) {
			from--
		}
		for to < len(r) && isRule(r[to]) {
			to++
		}
		if from > 0 && to < len(r) && isCorner(r[from-1]) && isCorner(r[to]) {
			return from - 1, to + 1, true
		}
		return from, to, false
	}
	cut := func(from, to, first, last int) []string {
		var out []string
		for i := first; i <= last; i++ {
			out = append(out, ansi.Cut(lines[i], from, to))
		}
		return out
	}
	for i := 0; i < len(lines); i++ {
		at := strings.Index(lines[i], mark)
		if at < 0 {
			continue
		}
		col := ansi.StringWidth(lines[i][:at])
		if i > 0 && i+1 < len(lines) {
			from, to, top := run(lines[i-1], col)
			if _, _, bottom := run(lines[i+1], col); top && bottom {
				return cut(from, to, i-1, i+1), from, i - 1, 3
			}
		}
		if i+1 < len(lines) {
			if from, to, corners := run(lines[i+1], col); to > from && !corners {
				return cut(from, to, i, i+1), from, i, 2
			}
		}
	}
	return nil, 0, 0, 0
}

// Every search has the same frame in the same width and state, a click on its text sets the cursor there, and in
// a very low view the frame is gone.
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
							if name == "Editor replace" {
								mark = "Replace with"
							}
						}
						low, _ := site.draw(t, st, width, 8, query, focused)
						if _, _, _, rows := searchBarIn(low, mark); rows == 3 {
							t.Errorf("%s, %s, %d: a frame in a low view\n%s", name, look, width, ansi.Strip(low))
						}
						view, targets := site.draw(t, st, width, 24, query, focused)
						bar, x, y, rows := searchBarIn(view, mark)
						if rows != 3 {
							t.Errorf("%s, %s, %d, %q, focused %v: no frame\n%s", name, look, width, query, focused, ansi.Strip(view))
							continue
						}
						w := ansi.StringWidth(bar[0])
						line := newTextLine(query)
						want := st.searchBar(text, &line, w, focused, 3)
						if name == "Editor replace" {
							_, col := st.searchLead(w - 2)
							want = st.searchLine(&line, w, focused, 3, strings.Repeat(" ", col-1), text.Lookup(TextEditorReplaceBar))
						}
						for i := range want {
							if bar[i] != ansi.Strip(want[i]) {
								t.Errorf("%s, %s, %d, %q, focused %v:\n%q\nwant\n%q", name, look, width, query, focused, bar, ansi.Strip(strings.Join(want, "\n")))
								break
							}
						}
						if heavy := strings.ContainsAny(bar[0], "━="); heavy != focused {
							t.Errorf("%s, %s: focused %v, frame %q", name, look, focused, bar[0])
						}
						if query == "" {
							continue
						}
						col := x + ansi.StringWidth(bar[1][:strings.Index(bar[1], query)])
						ok := slices.ContainsFunc(targets, func(tg Target) bool {
							return tg.line != nil && tg.Rect.X == col && tg.Rect.Y == y+1 && tg.Rect.Width == x+w-2-col
						})
						if !ok {
							t.Errorf("%s, %s, %d: no target on the text at %d,%d of %d cells: %+v", name, look, width, col, y+1, w, targets)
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
		idle, focused := st.searchBar(text, &line, 30, false, 1)[0], st.searchBar(text, &line, 30, true, 1)[0]
		if idle == focused {
			t.Errorf("%s: the focus does not show in the row %q", look, idle)
		}
		if ansi.StringWidth(focused) != 30 {
			t.Errorf("%s: %d cells", look, ansi.StringWidth(focused))
		}
	}
}
