package tui

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// rowFrom is a drawn row from the cell x on.
func rowFrom(row string, x int) string { return ansi.Cut(row, x, max(ansi.StringWidth(row), x)) }

// sidebarAreas are areas without pages, with pages, and with a page that has sections.
func sidebarAreas(icons bool) []Area {
	a := append(sampleAreas(), Area{ID: "tools", Title: "ex.tools", Tabs: []Tab{{ID: "one", Title: "ex.new"}, {ID: "two", Title: "ex.setup"}}})
	a[2].Tabs[1].Sections = []NavSection{{ID: "x", Title: "ex.info"}, {ID: "y", Title: "ex.type"}}
	if icons {
		for i, icon := range []string{"◆", "▦", iconHome, "■"} {
			a[i].Icon = icon
		}
	}
	return a
}

func sidebarKeys() SidebarKeys {
	return SidebarKeys{Up: "up", Down: "down", PageUp: "pageup", PageDown: "pagedown", First: "first", Last: "last",
		Left: "left", Right: "right", Enter: "enter", Back: ActionBack, Toggle: ActionSidebar}
}

// sidebarScreen is a screen with a sidebar, driven as an application does.
type sidebarScreen struct {
	t       *testing.T
	f       styledFrame
	spec    FrameSpec
	b       *Sidebar
	clicks  *Clicks
	view    string
	targets []Target
	// behind are the targets the application adds for its workspace.
	behind []Target
}

func newSidebarScreen(t *testing.T, look string, width, height int) *sidebarScreen {
	t.Helper()
	return sidebarScreenIn(t, looks(t)[look], width, height)
}

func sidebarScreenIn(t *testing.T, st Styles, width, height int) *sidebarScreen {
	t.Helper()
	keys, err := NewKeymap(append(sampleActions(), SuggestedActions(map[ActionID][]string{ActionSidebar: nil})...), st.Charset())
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewSidebar(SidebarSpec{Keys: sidebarKeys()}, keys)
	if err != nil {
		t.Fatal(err)
	}
	s := &sidebarScreen{t: t, f: styledFrame{NewFrame(keys, newTranslator(t, i18n.English, frameCatalogs(), keys)), st}, b: b, clicks: &Clicks{}}
	s.spec = sampleSpec(width, height)
	s.spec.Areas, s.spec.ActiveTab, s.spec.ActiveSection = sidebarAreas(true), "advanced", "x"
	s.spec.Nav, s.spec.Sidebar, s.spec.Focus = NavSidebar, b, ZoneSidebar
	s.spec.Version = HeaderVersion{Running: "v1.4.0"}
	s.draw()
	return s
}

func (s *sidebarScreen) draw() { s.view, s.targets = s.f.Render(s.spec) }

func (s *sidebarScreen) rows() []string { return plainRows(s.view) }

func (s *sidebarScreen) mouse() *MouseMap {
	return NewMouseMap(append(slices.Clone(s.targets), s.behind...), true, nil)
}

// press sends keys and goes to the place the last one chose.
func (s *sidebarScreen) press(names ...string) (choice PathChoice, handled bool) {
	for _, n := range names {
		choice, handled = s.b.Update(s.f.Frame, s.spec, keyOf(n))
		s.open(choice)
	}
	return choice, handled
}

func (s *sidebarScreen) clickAt(x, y int) (choice PathChoice, handled bool) {
	choice, handled = s.b.Click(s.f.Frame, s.spec, s.mouse().Handle(click(x, y)))
	s.open(choice)
	return choice, handled
}

func (s *sidebarScreen) click(match func(Target) bool) (PathChoice, bool) {
	s.t.Helper()
	r := findTarget(s.t, s.targets, match).Rect
	return s.clickAt(r.X+r.Width-2, r.Y) // a scroll bar takes the last cell
}

func (s *sidebarScreen) open(to PathChoice) {
	if to.Area != "" {
		s.spec.ActiveArea, s.spec.ActiveTab, s.spec.ActiveSection = to.Area, to.Tab, to.Section
	}
	s.draw()
}

func on(place PathChoice) func(Target) bool {
	return func(t Target) bool {
		return t.Item != sidebarFold && PathChoice{t.Area, t.Tab, t.Section} == place
	}
}

func onItem(item string, area AreaID) func(Target) bool {
	return func(t Target) bool { return t.Item == item && t.Area == area }
}

func onToggle(t Target) bool { return t.Action == ActionSidebar }

// sidebarStates bring a new screen into every state the sidebar has.
var sidebarStates = map[string]func(*sidebarScreen){
	"start":   func(*sidebarScreen) {},
	"toggled": func(s *sidebarScreen) { s.press("b") },
	"list": func(s *sidebarScreen) {
		if !s.b.strips(s.spec.Width) {
			s.press("b")
		}
		s.press("right")
	},
	"mode": func(s *sidebarScreen) { s.spec.ModeTab = "ex.setup" },
	"documents": func(s *sidebarScreen) {
		s.spec.DocTabs = newDocTabs(s.t, i18n.English, manyDocs(3), "d1")
	},
}

// In every state, at every size and in every look each row has the width of the screen, the header stands on top, and
// each target of the sidebar lies on the text it opens.
func TestSidebarKeepsTheFrameAndItsTargets(t *testing.T) {
	for look, st := range looks(t) {
		t.Run(look, func(t *testing.T) {
			t.Parallel()
			base := sidebarScreenIn(t, st, 80, 24)
			for state, bring := range sidebarStates {
				for _, icons := range []bool{true, false} {
					for _, width := range []int{1, 25, 26, 45, 80, 99, 100, 160} {
						for _, height := range []int{1, 3, 4, 5, 7, 12, 24} {
							s := *base
							s.t, s.b = t, &Sidebar{spec: base.b.spec, keys: base.b.keys}
							s.spec.Width, s.spec.Height, s.spec.Areas, s.spec.Sidebar = width, height, sidebarAreas(icons), s.b
							bring(&s)
							s.draw()
							checkSidebarScreen(t, fmt.Sprintf("%s icons %v %dx%d", state, icons, width, height), &s)
						}
					}
				}
			}
		})
	}
}

func checkSidebarScreen(t *testing.T, at string, s *sidebarScreen) {
	t.Helper()
	rows, width, height := s.rows(), s.spec.Width, s.spec.Height
	if len(rows) != height {
		t.Fatalf("%s: %d rows", at, len(rows))
	}
	for i, row := range rows {
		if w := ansi.StringWidth(row); w != width {
			t.Fatalf("%s: row %d is %d cells: %q", at, i, w, row)
		}
	}
	if width >= 45 && height >= 4 && !strings.HasPrefix(rows[0], "example  v1.4.0") {
		t.Errorf("%s: header %q", at, rows[0])
	}
	room := s.f.Workspace(s.spec)
	if height >= 12 && !s.b.Open(width) && !strings.HasPrefix(rowFrom(rows[room.Y], room.X), "first line"[:min(room.Width, 10)]) {
		t.Errorf("%s: the workspace starts with %q", at, rowFrom(rows[room.Y], room.X))
	}
	for _, tg := range s.targets {
		checkSidebarTarget(t, at, s, rows, tg)
	}
	if t.Failed() {
		t.Fatalf("%s:\n%s", at, strings.Join(rows, "\n"))
	}
}

func checkSidebarTarget(t *testing.T, at string, s *sidebarScreen, rows []string, tg Target) {
	t.Helper()
	r := tg.Rect
	if r.X < 0 || r.Y < 0 || r.X+r.Width > s.spec.Width || r.Y+r.Height > s.spec.Height {
		t.Errorf("%s: target %+v beside the screen", at, tg)
		return
	}
	if tg.Zone != ZoneSidebar || !tg.element() || tg.Item == panelRef || tg.bar.part != nil || r.Width < 4 && tg.Item != sidebarFold {
		return
	}
	if s.spec.Width < SidebarDefaultWidth {
		return // the names are cut to nothing
	}
	text := ansi.Cut(rows[r.Y+(r.Height-1)/2], r.X, r.X+r.Width)
	var want []string
	glyph := s.f.styles.Glyph
	switch {
	case tg.Action != "":
		want = []string{glyph(GlyphSidebarClose), glyph(GlyphSidebarOpen)}
	case tg.Item == sidebarFold:
		want = []string{glyph(GlyphExpanded), glyph(GlyphCollapsed)}
	default:
		i := slices.IndexFunc(s.spec.Areas, func(a Area) bool { return a.ID == tg.Area })
		a := s.spec.Areas[i]
		title := s.f.text.Lookup(a.Title)
		if j := slices.IndexFunc(a.Tabs, func(p Tab) bool { return p.ID == tg.Tab }); j >= 0 {
			title = s.f.text.Lookup(a.Tabs[j].Title)
			if k := slices.IndexFunc(a.Tabs[j].Sections, func(p NavSection) bool { return p.ID == tg.Section }); k >= 0 {
				title = s.f.text.Lookup(a.Tabs[j].Sections[k].Title)
			}
		}
		want = []string{title[:3]}
		if s.b.strips(s.spec.Width) && !s.b.covers(s.spec.Width) && r.X == 0 {
			want = []string{title[:1]}
			if icon := s.f.styles.iconOr("", a.Icon); icon != "" {
				want = []string{icon}
			}
		}
	}
	if !slices.ContainsFunc(want, func(w string) bool { return strings.Contains(text, w) }) {
		t.Errorf("%s: target %+v lies on %q, want one of %q", at, tg, text, want)
	}
}

// The sidebar takes its width from the content from SidebarMinWidth on, the strip its own below, and none on a screen
// too narrow for both.
func TestSidebarTakesItsRoom(t *testing.T) {
	for _, c := range []struct {
		width   int
		toggled bool
		x       int
		bar     int // its rows
	}{{160, false, 27, 1}, {160, true, 6, 1}, {100, false, 27, 1}, {100, true, 6, 1}, {99, false, 6, 1}, {99, true, 6, 1}, {45, false, 6, 1},
		{45, true, 6, 1}, {26, false, 6, 2}, {25, false, 0, 2}} {
		s := newSidebarScreen(t, "mono", c.width, 14)
		if c.toggled {
			s.press("b")
		}
		if got, want := s.f.Workspace(s.spec), (Rect{X: c.x, Y: 2 + c.bar, Width: c.width - c.x, Height: 10 - c.bar}); got != want {
			t.Errorf("%d columns, toggled %v: %+v, want %+v", c.width, c.toggled, got, want)
		}
	}
}

// Where no name of the place stands in the sidebar the header names it, also on a page, and the strip marks its area;
// without colour brackets do.
func TestSidebarShowsTheCurrentPlace(t *testing.T) {
	for _, look := range []string{"noneascii", "mono", "asciidark", "dark"} {
		s := newSidebarScreen(t, look, 160, 14)
		s.spec.Areas = sidebarAreas(false)
		s.draw()
		plain := s.f.styles.Profile().Colorless()
		sep := s.f.styles.Glyph(GlyphPathSeparator)
		if strings.Contains(s.rows()[0], sep) {
			t.Errorf("%s: the header names the place beside the names: %q", look, s.rows()[0])
		}
		if name := "[info]"; plain != strings.Contains(s.rows()[7], name) {
			t.Errorf("%s: the row of the place is %q", look, s.rows()[7])
		}
		s.press("b")
		if want := fmt.Sprintf("v1.4.0   Settings %s Advanced %s info ", sep, sep); !strings.Contains(s.rows()[0], want) {
			t.Errorf("%s: header %q, want %q", look, s.rows()[0], want)
		}
		if row := s.rows()[4]; plain != strings.HasPrefix(row, ">[S]") {
			t.Errorf("%s: strip %q", look, row)
		}
		if !plain {
			fill, line := s.f.activeTab(s.f.styles), strings.Split(s.view, "\n")[4]
			if !strings.Contains(line, fill) {
				t.Errorf("%s: no accent fill in %q", look, line)
			}
		}
	}
	s := newSidebarScreen(t, "noneascii", 160, 14)
	s.press("left", "left", "left") // to the page, to the area, folded
	if row := s.rows()[4]; !strings.HasPrefix(row, ">") || !strings.Contains(row, "[Settings]") {
		t.Errorf("a folded area does not stand for the place in it: %q", row)
	}
}

// activeTab is the icon of the current area as the strip draws it.
func (f styledFrame) activeTab(st Styles) string {
	return (&frameRun{styles: st}).activeTab(false).Render(" S ")
}

// Only the current area is unfolded; the arrow and the keys left and right fold any, and a place chosen in an area
// folded by hand unfolds it again.
func TestSidebarFolds(t *testing.T) {
	s := newSidebarScreen(t, "noneascii", 100, 20)
	names := func() string {
		var out []string
		for _, r := range s.f.sidebar(s.spec).main.rows {
			out = append(out, r.name)
		}
		return strings.Join(out, ",")
	}
	const start = "Overview,Items,Settings,General,Advanced,info,type to filter,Tools"
	want := func(what, rows string) {
		t.Helper()
		if got := names(); got != rows {
			t.Errorf("%s: %s, want %s", what, got, rows)
		}
	}
	want("at first", start)
	s.click(onItem(sidebarFold, "tools"))
	want("arrow", start+",New,Guided setup")
	s.press("left")
	want("left", start)
	s.press("right")
	want("right", start+",New,Guided setup")
	if s.press("right"); s.spec.ActiveArea != "settings" {
		t.Error("right opened a page")
	}
	if c, _ := s.press("enter"); c != (PathChoice{Area: "tools", Tab: "one"}) {
		t.Errorf("enter = %+v", c)
	}
	want("another area", "Overview,Items,Settings,Tools,New,Guided setup")
	s.click(onItem(sidebarFold, "tools"))
	want("the current one", "Overview,Items,Settings,Tools")
	s.click(on(PathChoice{Area: "tools"}))
	want("chosen again", "Overview,Items,Settings,Tools,New,Guided setup")
}

// A click on a row does what enter does on it, in the names, over the content, on the strip and in its list.
func TestSidebarClickIsItsKey(t *testing.T) {
	for _, c := range []struct {
		width int
		keys  []string
	}{{100, nil}, {45, []string{"b"}}, {45, nil}, {45, []string{"right"}}, {100, []string{"b"}}} {
		fresh := func() *sidebarScreen {
			s := newSidebarScreen(t, "noneascii", c.width, 24)
			s.press(c.keys...)
			return s
		}
		l := fresh().f.sidebar(fresh().spec)
		p, _ := l.top(&Sidebar{})
		if len(p.rows) < 4 {
			t.Fatalf("%d %v: rows %+v", c.width, c.keys, p.rows)
		}
		for i, r := range p.rows {
			byKey, byClick := fresh(), fresh()
			byKey.press("home")
			byKey.press(slices.Repeat([]string{"down"}, i)...)
			a, _ := byKey.press("enter")
			b, ok := byClick.click(func(tg Target) bool {
				return on(r.place)(tg) && (len(l.list.rows) == 0 || tg.Rect.X > sidebarStripWidth)
			})
			if !ok || a != b || byKey.b.Open(c.width) != byClick.b.Open(c.width) || byKey.b.beside != byClick.b.beside {
				t.Errorf("%d %v: %s: enter %+v (%q), click %+v (%q)", c.width, c.keys, r.name, a, byKey.b.beside, b, byClick.b.beside)
			}
		}
	}
	s := newSidebarScreen(t, "noneascii", 160, 24)
	s.press("b")
	byKey := s.view
	s = newSidebarScreen(t, "noneascii", 160, 24)
	if s.click(onToggle); s.view != byKey {
		t.Errorf("the button draws\n%s\nthe key\n%s", s.view, byKey)
	}
}

// The button on the strip takes a click on every of its rows and gives them up before an area loses its own.
func TestStripButtonHeight(t *testing.T) {
	for _, window := range []bool{false, true} {
		full := 0
		for height := 30; height > 6; height-- {
			s := newSidebarScreen(t, "dark", 160, height)
			s.spec.Areas[3].Window = window
			s.press("b")
			button := findTarget(t, s.targets, onToggle).Rect
			l := s.f.sidebar(s.spec)
			need := len(s.spec.Areas)
			if window {
				need++
			}
			if want := min(max(l.rect.Height-need, 1), 3); button.Height != want || button.Width != sidebarStripWidth || button.Y+button.Height != l.rect.Y+l.rect.Height {
				t.Fatalf("window %v, %d rows: button %+v in %+v, want %d rows at the end", window, height, button, l.rect, want)
			}
			if shown := l.main.page + l.main.foot; button.Height > 1 && shown < len(s.spec.Areas) {
				t.Errorf("window %v, %d rows: %d of the areas in sight below a button of %d rows", window, height, shown, button.Height)
			}
			if window && l.main.foot == 1 {
				if at := findTarget(t, s.targets, func(t Target) bool { return t.Area == s.spec.Areas[3].ID }).Rect; at.Y != button.Y-1 {
					t.Errorf("%d rows: the pinned area at %+v, the button at %+v", height, at, button)
				}
			}
			if button.Height == 3 {
				full++
			}
			strip := s.view
			for y := button.Y; y < button.Y+button.Height; y++ {
				if s.clickAt(button.X+1, y); s.b.strips(160) {
					t.Errorf("%d rows: a click on row %d of %+v does not expand", height, y, button)
				}
				if open := findTarget(t, s.targets, onToggle).Rect; open.Height != 1 {
					t.Errorf("the button of the expanded sidebar is %+v", open)
				}
				if s.press("b"); s.view != strip {
					t.Fatalf("%d rows: collapsed again, the strip differs", height)
				}
			}
		}
		if full == 0 {
			t.Error("the button never has three rows")
		}
	}
}

// What lies over the content closes by a choice, esc, a click beside it, its button and its key, and leaves the choice
// for a wide screen alone.
func TestSidebarOverTheContentCloses(t *testing.T) {
	list := func(s *sidebarScreen) { s.click(onItem(sidebarList, "tools")) }
	over := func(s *sidebarScreen) { s.press("b") }
	for name, c := range map[string]struct {
		open, close func(*sidebarScreen)
		to          AreaID
	}{
		"choice":             {over, func(s *sidebarScreen) { s.click(on(PathChoice{Area: "items"})) }, "items"},
		"enter":              {over, func(s *sidebarScreen) { s.press("home", "enter") }, "overview"},
		"esc":                {over, func(s *sidebarScreen) { s.press("esc") }, "settings"},
		"beside":             {over, func(s *sidebarScreen) { s.clickAt(40, 6) }, "settings"},
		"header":             {over, func(s *sidebarScreen) { s.clickAt(1, 0) }, "settings"},
		"button":             {over, func(s *sidebarScreen) { s.click(onToggle) }, "settings"},
		"key":                {over, func(s *sidebarScreen) { s.press("b") }, "settings"},
		"list, choice":       {list, func(s *sidebarScreen) { s.click(on(PathChoice{Area: "tools", Tab: "two"})) }, "tools"},
		"list, enter":        {list, func(s *sidebarScreen) { s.press("down", "enter") }, "tools"},
		"list, esc":          {list, func(s *sidebarScreen) { s.press("esc") }, "settings"},
		"list, left":         {list, func(s *sidebarScreen) { s.press("left") }, "settings"},
		"list, beside":       {list, func(s *sidebarScreen) { s.clickAt(40, 10) }, "settings"},
		"list, same icon":    {list, func(s *sidebarScreen) { s.click(onItem(sidebarList, "tools")) }, "settings"},
		"list, another area": {list, func(s *sidebarScreen) { s.click(on(PathChoice{Area: "items"})) }, "items"},
	} {
		s := newSidebarScreen(t, "noneascii", 45, 14)
		if c.open(s); !s.b.Open(45) {
			t.Fatalf("%s: nothing opened", name)
		}
		c.close(s)
		if s.b.Open(45) || s.spec.ActiveArea != c.to {
			t.Errorf("%s: open %v at %q, want %q", name, s.b.Open(45), s.spec.ActiveArea, c.to)
		}
		if s.spec.Width = 100; s.b.Open(100) || s.f.Workspace(s.spec).X != 27 {
			t.Errorf("%s: the choice for a wide screen changed", name)
		}
	}
	// The list of one area gives way to that of another at once.
	s := newSidebarScreen(t, "noneascii", 45, 14)
	list(s)
	if s.click(onItem(sidebarList, "settings")); s.b.beside != "settings" {
		t.Errorf("beside the strip stands %q", s.b.beside)
	}
	s.b.Click(s.f.Frame, s.spec, MouseResult{Handled: true, Double: true, Zone: ZoneSidebar, Item: sidebarList, Area: "settings"})
	if s.b.beside != "settings" {
		t.Error("a double click on an icon closes what it opened")
	}
}

// While the sidebar lies over the content, nothing behind it takes a key, a click, the wheel or the highlight; the
// toast, which lies above it, still takes its click.
func TestSidebarOverTheContentSilencesTheScreen(t *testing.T) {
	for name, keys := range map[string][]string{"names": {"b"}, "list": {"right"}} {
		s := newSidebarScreen(t, "noneascii", 45, 14)
		line := &textLine{}
		s.behind = []Target{{Rect: Rect{X: 6, Y: 3, Width: 39, Height: 9}, Zone: ZoneRows, Action: "delete", Item: "row", Middle: "row", Menu: true},
			{Rect: Rect{X: 40, Y: 4, Width: 4, Height: 1}, line: line}}
		if r := s.mouse().Handle(click(41, 10)); r.Item != "row" {
			t.Fatalf("%s: the row takes no click at first: %+v", name, r)
		}
		s.press(keys...)
		for y := range 14 {
			for x := range 45 {
				r := s.mouse().Handle(click(x, y))
				if !r.Handled || r.Zone != ZoneSidebar && r.Item != sidebarOutside {
					t.Fatalf("%s: click at %d,%d = %+v", name, x, y, r)
				}
			}
		}
		m := s.mouse()
		for _, b := range []tea.MouseButton{tea.MouseRight, tea.MouseMiddle} {
			if r := m.Handle(tea.MouseClickMsg{X: 41, Y: 10, Button: b}); r.Handled || r.Menu {
				t.Errorf("%s: button %v = %+v", name, b, r)
			}
		}
		if r := m.Handle(tea.MouseWheelMsg{X: 41, Y: 10, Button: tea.MouseWheelDown}); r.Zone != ZoneOutside {
			t.Errorf("%s: wheel = %+v", name, r)
		}
		if _, ok := m.fieldAt(41, 4); ok {
			t.Errorf("%s: a field behind takes the press", name)
		}
		var hover Hover
		if _, changed := hover.Move(m, tea.MouseMotionMsg{X: 41, Y: 10}); changed {
			t.Errorf("%s: the ground is highlighted", name)
		}
		for _, key := range []string{"n", "d", "tab", "?", "down", "ctrl+s"} {
			if _, handled := s.press(key); !handled || !s.b.Open(45) {
				t.Errorf("%s: %s reaches the screen", name, key)
			}
		}
		if _, handled := s.b.Update(s.f.Frame, s.spec, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}); handled {
			t.Errorf("%s: ctrl+c does not quit", name)
		}
		s.spec.Toast, s.spec.Now = Toast{Text: "Copied", Shown: toastStart}, toastStart
		s.draw()
		at, _ := toastTarget(s.targets)
		if r := s.mouse().Handle(click(at.X+1, at.Y+1)); !s.spec.Toast.Click(r) {
			t.Errorf("%s: click on the toast = %+v", name, r)
		}
	}
}

// Without the focus and with nothing over the content the sidebar takes no key but runs its toggle.
func TestSidebarWithoutTheFocus(t *testing.T) {
	s := newSidebarScreen(t, "noneascii", 100, 14)
	s.spec.Focus = ZoneRows
	for _, key := range []string{"down", "enter", "b", "esc", "n"} {
		if _, handled := s.press(key); handled {
			t.Errorf("%s was taken", key)
		}
	}
	if s.draw(); strings.Contains(strings.Join(s.rows()[2:12], "\n"), ">  ") {
		t.Errorf("a mark without the focus:\n%s", s.view)
	}
	if _, handled := s.b.Act(s.f.Frame, s.spec, ActionSidebar); !handled || s.f.Workspace(s.spec).X != 6 {
		t.Error("the toggle does not act")
	}
	s.spec.Focus = ZoneSidebar
	if _, handled := s.press("esc"); handled {
		t.Error("esc was taken with nothing to close")
	}
	if c, handled := s.b.Click(s.f.Frame, s.spec, MouseResult{Handled: true, Zone: ZoneRows, Item: "row", Area: "items"}); handled {
		t.Errorf("a click of the content = %+v", c)
	}
}

// Drawing at any size changes nothing in the sidebar.
func TestDrawingLeavesTheSidebar(t *testing.T) {
	for state, bring := range sidebarStates {
		s := newSidebarScreen(t, "dark", 45, 9)
		bring(s)
		before := *s.b
		before.open = maps.Clone(s.b.open)
		for _, width := range []int{20, 45, 100, 160} {
			for _, height := range []int{4, 9, 30} {
				s.spec.Width, s.spec.Height = width, height
				s.draw()
			}
		}
		if !reflect.DeepEqual(before, *s.b) {
			t.Errorf("%s: %+v, was %+v", state, *s.b, before)
		}
	}
}

// Rows that do not fit scroll: the marked one stays in sight, the wheel and the bar move the rows alone, and a place
// chosen by a click leaves them where they are.
func TestSidebarScrolls(t *testing.T) {
	for name, width := range map[string]int{"names": 100, "strip": 45} {
		s := newSidebarScreen(t, "noneascii", width, 10)
		s.spec.Areas = nil
		for i := range 30 {
			s.spec.Areas = append(s.spec.Areas, Area{ID: AreaID(fmt.Sprintf("a%02d", i)), Title: "ex.items"})
		}
		s.spec.ActiveArea, s.spec.ActiveTab = "a00", ""
		s.draw()
		shown := func() (out []AreaID) {
			for _, tg := range s.targets {
				if tg.Area != "" {
					out = append(out, tg.Area)
				}
			}
			return out
		}
		bar := func() Target { return findTarget(t, s.targets, func(tg Target) bool { return tg.bar.part != nil }) }
		if got := shown(); len(got) != 6 || got[0] != "a00" || bar().Rect.Height != 6 {
			t.Fatalf("%s: shown %v, bar %+v", name, got, bar().Rect)
		}
		s.press(slices.Repeat([]string{"down"}, 10)...)
		if got := shown(); got[5] != "a10" {
			t.Errorf("%s: down shows %v", name, got)
		}
		s.press("up")
		if got := shown(); got[5] != "a10" {
			t.Errorf("%s: up scrolls to %v though the mark is in sight", name, got)
		}
		s.b.Wheel(s.f.Frame, s.spec, 1)
		s.draw()
		if got := shown(); got[0] != "a08" {
			t.Errorf("%s: the wheel shows %v", name, got)
		}
		m := NewMouseMap(s.targets, true, s.clicks)
		m.Handle(click(bar().Rect.X, bar().Rect.Y+5))
		s.draw()
		if got := shown(); got[5] != "a29" {
			t.Errorf("%s: a press at the end of the track shows %v", name, got)
		}
		NewMouseMap(s.targets, true, s.clicks).Handle(tea.MouseMotionMsg{X: 60, Y: 0, Button: tea.MouseLeft})
		s.draw()
		if got := shown(); got[0] != "a00" {
			t.Errorf("%s: dragging to the top shows %v", name, got)
		}
		s.b.Wheel(s.f.Frame, s.spec, 3)
		s.draw()
		s.click(on(PathChoice{Area: "a12"}))
		if got := shown(); got[0] != "a09" || s.spec.ActiveArea != "a12" {
			t.Errorf("%s: a click on a12 shows %v at %q", name, got, s.spec.ActiveArea)
		}
		s.press("end")
		if got := shown(); got[5] != "a29" {
			t.Errorf("%s: end shows %v", name, got)
		}
		s.press("pgup", "pgup", "home")
		s.open(PathChoice{Area: "a20"}) // as the menu does
		if got := shown(); !slices.Contains(got, "a20") {
			t.Errorf("%s: the place is out of sight: %v", name, got)
		}
	}
}

// The strip has a tooltip with the name of each area, the arrow and the button with what they do, and a name cut short
// shows in full.
func TestSidebarTooltips(t *testing.T) {
	s := newSidebarScreen(t, "dark", 45, 14)
	s.press("b")
	tip := func(match func(Target) bool) string {
		return strings.Join(findTarget(t, s.targets, match).tipLines(s.f.styles, TooltipSpec{Keys: s.f.keys, Input: InputNavigation, Text: s.f.text}, 60, ""), " ")
	}
	if got := tip(onItem(sidebarFold, "tools")); got != "Shows or hides the pages of this area." {
		t.Errorf("arrow: %q", got)
	}
	if got := ansi.Strip(tip(onToggle)); !strings.HasSuffix(got, "or expands it.  b") {
		t.Errorf("button: %q", got)
	}
	if got := tip(on(PathChoice{Area: "tools"})); got != "" {
		t.Errorf("a name in full: %q", got)
	}
	s.spec.Areas[1].Title = "tui.explain.sidebar"
	s.draw()
	if got := tip(on(PathChoice{Area: "items"})); !strings.HasSuffix(got, "or expands it.") {
		t.Errorf("a name cut short: %q", got)
	}
	s.press("esc")
	if got := tip(on(PathChoice{Area: "tools"})); got != "Tools" {
		t.Errorf("strip: %q", got)
	}
}

// A toast stays in the room of the content, and so does a window too large for the screen; then only the window and
// the action bar take a click.
func TestSidebarLeavesToastAndWindowsTheContent(t *testing.T) {
	for _, width := range []int{45, 160} {
		s := newSidebarScreen(t, "mono", width, 14)
		s.spec.Toast, s.spec.Now = Toast{Text: "Copied", Shown: toastStart}, toastStart
		s.draw()
		room := s.f.Workspace(s.spec)
		if at, ok := toastTarget(s.targets); !ok || at.X < room.X || at.X+at.Width != width-1 {
			t.Errorf("%d columns: toast at %+v in %+v", width, at, room)
		}
	}
	a := newWindowApp(t, 40, 10)
	b := &Sidebar{spec: SidebarSpec{Keys: SidebarKeys{Toggle: "x"}}, over: true}
	a.spec.Nav, a.spec.Sidebar = NavSidebar, b
	a.stack.Open(a.newForm(nil), a.answer("form"))
	a.draw()
	room := a.frame.Workspace(looks(a.t)["noneascii"], a.spec)
	for i, row := range plainRows(a.view)[room.Y-1 : room.Y+room.Height] {
		if ansi.StringWidth(row) != 40 || !strings.HasPrefix(rowFrom(row, sidebarStripWidth), "|") {
			t.Errorf("row %d has no strip: %q", i, row)
		}
	}
	for _, tg := range a.mouse.targets {
		if tg.Zone == ZoneSidebar || tg.Item == sidebarOutside || tg.Rect.X < room.X {
			t.Errorf("the target %+v of the page takes a click", tg)
		}
	}
}

func TestSidebarHasItsZone(t *testing.T) {
	zones := []FocusZone{ZoneRows, ZoneDocTabs, ZoneSidebar}
	if got := CycleZone(zones, ZoneSidebar, 1); got != ZoneDocTabs {
		t.Errorf("after the sidebar: %s", got)
	}
	if got := StepZoneLevel(zones, ZoneRows, -2); got != ZoneSidebar {
		t.Errorf("above the documents: %s", got)
	}
}

func TestNewSidebarRejectsKeys(t *testing.T) {
	keys := newSidebarScreen(t, "mono", 80, 10).f.keys
	for name, change := range map[string]func(*SidebarKeys){
		"unknown key":    func(k *SidebarKeys) { k.Left = "nonesuch" },
		"missing key":    func(k *SidebarKeys) { k.Toggle = "" },
		"same key twice": func(k *SidebarKeys) { k.PageUp = k.Up },
	} {
		k := sidebarKeys()
		change(&k)
		if _, err := NewSidebar(SidebarSpec{Keys: k}, keys); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := NewSidebar(SidebarSpec{Keys: sidebarKeys()}, nil); err == nil {
		t.Error("no key table: accepted")
	}
	spec := sampleSpec(80, 10)
	spec.Nav = NavSidebar
	if err := CheckFrame(spec); err == nil || !strings.Contains(err.Error(), "FrameSpec.Sidebar") {
		t.Errorf("CheckFrame without a sidebar: %v", err)
	}
}

func TestGoldenSidebar(t *testing.T) {
	for _, tt := range []struct {
		name, look, state string
		width             int
	}{
		{"frame.sidebar.golden", "mono", "start", 100},
		{"frame.sidebar.dark.golden", "dark", "start", 100},
		{"frame.sidebar.noneascii.golden", "noneascii", "start", 100},
		{"frame.sidebar.strip.golden", "dark", "toggled", 100},
		{"frame.sidebar.strip.noneascii.golden", "noneascii", "start", 45},
		{"frame.sidebar.list.golden", "mono", "list", 80},
		{"frame.sidebar.over.golden", "dark", "toggled", 45},
		{"frame.sidebar.documents.golden", "mono", "documents", 100},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSidebarScreen(t, tt.look, tt.width, 14)
			sidebarStates[tt.state](s)
			s.draw()
			checkGolden(t, tt.name, s.view+"\n")
		})
	}
}
