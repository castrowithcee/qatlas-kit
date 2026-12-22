package main

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// keyNamed is the key press a key table names: "ctrl+r", "f2", "alt+shift+left", "space" or one character.
func keyNamed(t *testing.T, name string) tea.KeyPressMsg {
	t.Helper()
	parts := strings.Split(name, "+")
	if name == "+" {
		parts = []string{"+"}
	}
	var msg tea.KeyPressMsg
	for _, mod := range parts[:len(parts)-1] {
		switch mod {
		case "ctrl":
			msg.Mod |= tea.ModCtrl
		case "alt":
			msg.Mod |= tea.ModAlt
		case "shift":
			msg.Mod |= tea.ModShift
		default:
			t.Fatalf("unknown modifier in key %q", name)
		}
	}
	base := parts[len(parts)-1]
	codes := map[string]rune{"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab, "space": tea.KeySpace, "up": tea.KeyUp,
		"down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight, "home": tea.KeyHome, "end": tea.KeyEnd,
		"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown}
	for i := range 12 {
		codes["f"+string(rune('1'+i))] = tea.KeyF1 + rune(i) // f10 to f12 are not in the table
	}
	switch code, named := codes[base]; {
	case named:
		msg.Code = code
		if base == "space" && msg.Mod == 0 {
			msg.Text = " "
		}
	case len([]rune(base)) == 1:
		msg.Code = []rune(base)[0]
		if msg.Mod&^tea.ModShift == 0 {
			msg.Text = base
		}
	default:
		t.Fatalf("unknown key %q", name)
	}
	return msg
}

// settingsOf is what the keys must never change: the preferences and the values that only the settings hold.
type settingsOf struct {
	prefs   uiprefs.Prefs
	align   tui.UsageAlign
	symbols tui.SymbolSet
}

func (m *model) settingsNow() settingsOf {
	return settingsOf{m.prefs, m.usageAlign, m.symbols}
}

func stripped(m *model) string { return ansi.Strip(m.view) }

// tabModel opens a tab of an area with the focus on its top line, where no field takes text.
func tabModel(t *testing.T, area tui.AreaID, tab tui.TabID) *model {
	t.Helper()
	m := testModel(t, uiprefs.IconsNone)
	m.openArea(area)
	m.tabs[area] = tab
	m.zone = m.top()
	m.refresh()
	return m
}

// allPages lists every tab of every area.
func allPages(m *model) (pages []struct {
	area tui.AreaID
	tab  tui.TabID
}) {
	for _, g := range m.groups {
		for _, tab := range g.area.Tabs {
			pages = append(pages, struct {
				area tui.AreaID
				tab  tui.TabID
			}{g.area.ID, tab.ID})
		}
	}
	return pages
}

// No key of the table changes a setting on any page. The one exception is the key of the symbol set, which
// belongs to the Icons tab alone and is no setting of the program but a variant to compare there.
func TestNoKeyOfTheTableChangesASettingOnAnyPage(t *testing.T) {
	keyed := map[string]bool{}
	for _, a := range keyTable() {
		for _, key := range a.DefaultKeys {
			keyed[key] = true
		}
	}
	for _, p := range allPages(testModel(t, uiprefs.IconsNone)) {
		for key := range keyed {
			if key == "q" || key == "ctrl+c" {
				continue // they end the program, which a test of the model cannot see
			}
			m := tabModel(t, p.area, p.tab)
			before := m.settingsNow()
			m.Update(keyNamed(t, key))
			after := m.settingsNow()
			if key == "Y" && p.area == "overview" && p.tab == "icons" {
				before.symbols = after.symbols
			}
			if !reflect.DeepEqual(before, after) {
				t.Errorf("%s/%s: key %q changed a setting: %+v, was %+v", p.area, p.tab, key, after, before)
			}
		}
	}
}

// The symbol set changes by its key on the Icons tab only.
func TestSymbolSetKeyActsOnTheIconsTabOnly(t *testing.T) {
	for _, p := range allPages(testModel(t, uiprefs.IconsNone)) {
		m := tabModel(t, p.area, p.tab)
		m.Update(keyNamed(t, "Y"))
		if want := p.area == "overview" && p.tab == "icons"; (m.symbols == 1) != want {
			t.Errorf("%s/%s: Y leaves the symbol set at %d", p.area, p.tab, m.symbols)
		}
	}
}

// No key of the table or hint of the screen names a switch, and no digit opens an area.
func TestNoSwitchHasAKeyAndNoDigitOpensAnArea(t *testing.T) {
	switches := []tui.ActionID{actTheme, actThemeBack, actLanguage, actIcons, actPictures, actMouse, actNavigate, actFooter, tui.ActionUsage}
	for _, a := range keyTable() {
		if slices.Contains(switches, a.ID) {
			t.Errorf("the table holds the switch %s", a.ID)
		}
		for _, key := range a.DefaultKeys {
			if len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
				t.Errorf("the digit %s is a key of %s", key, a.ID)
			}
		}
	}
	for _, p := range allPages(testModel(t, uiprefs.IconsNone)) {
		m := tabModel(t, p.area, p.tab)
		for _, h := range m.footerHints() {
			if slices.Contains(switches, h.Action) {
				t.Errorf("%s/%s: the footer hints the switch %s", p.area, p.tab, h.Action)
			}
		}
		m.Update(keyNamed(t, "2"))
		if m.area != p.area {
			t.Errorf("%s/%s: the digit 2 opens %s", p.area, p.tab, m.area)
		}
	}
}

// Every page named in the table is a tab of the program, a state of the sample list below its tab, or the
// explanation or the window of the messages, so a key is never tied to a page that is not there.
func TestEveryPageOfTheTableIsATab(t *testing.T) {
	var pages []string
	for _, p := range allPages(testModel(t, uiprefs.IconsNone)) {
		pages = append(pages, pageOf(p.area, p.tab))
	}
	for _, a := range keyTable() {
		for _, page := range a.Pages {
			tab, _, _ := strings.Cut(strings.TrimPrefix(page, pageOf("overview", "sample")+"/"), "/")
			state := page != pageOf("overview", "sample") && strings.HasPrefix(page, pageOf("overview", "sample")+"/") && slices.Contains(slices.Collect(maps.Values(gardenNames)), tab)
			if !slices.Contains(pages, page) && !state && page != pageExplain && page != pageMessages {
				t.Errorf("%s: no tab %q", a.ID, page)
			}
		}
	}
}

// The key of a tab acts on that tab and means nothing on the others.
func TestTheKeysOfATabActOnThatTabOnly(t *testing.T) {
	work := tabModel(t, "frame", "work")
	work.Update(keyNamed(t, "s"))
	if !work.working {
		t.Error("s does not start the work on the Work tab")
	}
	work.Update(keyNamed(t, "S"))
	if work.working {
		t.Error("S does not stop the work on the Work tab")
	}
	for _, p := range allPages(work) {
		if p.area == "frame" && p.tab == "work" {
			continue
		}
		m := tabModel(t, p.area, p.tab)
		m.Update(keyNamed(t, "s"))
		if m.working {
			t.Errorf("%s/%s: s starts the work", p.area, p.tab)
		}
	}
	suggest := tabModel(t, "pickers", "suggest")
	suggest.Update(keyNamed(t, "s"))
	if topOf(suggest) != string(textSuggestTitle) {
		t.Errorf("s on the Suggest tab opens kind %q", topOf(suggest))
	}
	log := tabModel(t, "views", "log")
	log.Update(keyNamed(t, "t"))
	if log.prefs.Theme != tui.ThemeTerminal {
		t.Error("t switched the theme on the Log tab")
	}
}

// The keys every terminal interface shares act on every tab in every form of the navigation.
func TestFixedKeysActInEveryAreaAndEveryFormOfTheNavigation(t *testing.T) {
	for _, form := range schema().Navigations {
		for _, p := range allPages(testModel(t, uiprefs.IconsNone)) {
			name := form + " " + string(p.area) + "/" + string(p.tab)
			fresh := func() *model {
				m := tabModel(t, p.area, p.tab)
				m.setNavigation(form)
				m.zone = m.top()
				m.refresh()
				return m
			}
			for key, kind := range map[string]string{"?": topHelp, "k": topOverview} {
				m := fresh()
				m.Update(keyNamed(t, key))
				if topOf(m) != kind {
					t.Errorf("%s: %s opens kind %q, want %q", name, key, topOf(m), kind)
				}
				m.Update(keyNamed(t, "esc"))
				if topOf(m) != "" {
					t.Errorf("%s: esc leaves kind %q open", name, topOf(m))
				}
			}
			m := fresh()
			m.Update(keyNamed(t, ":"))
			if topOf(m) != topCommands {
				t.Errorf("%s: : opens no command line", name)
			}
			m.Update(keyNamed(t, "esc"))
			if topOf(m) == topCommands {
				t.Errorf("%s: esc leaves the command line open", name)
			}
			m = fresh()
			if !slices.ContainsFunc(m.footerHints(), func(h tui.Hint) bool { return h.Action == actMenu }) {
				t.Errorf("%s: the footer does not hint m", name)
			}
			m.Update(keyNamed(t, "m"))
			if !m.pathnav.Open() {
				t.Errorf("%s: m opens no overview of the areas", name)
			}
			m.Update(keyNamed(t, "esc"))
			if m.pathnav.Open() {
				t.Errorf("%s: esc leaves the overview open", name)
			}
			m = fresh()
			if _, cmd := m.Update(keyNamed(t, "q")); cmd == nil {
				t.Errorf("%s: q does not quit", name)
			}
		}
	}
}

// The header shows the running version and a newer release beside the name at every place, and the running
// work at the right, which a click stops.
func TestHeaderShowsTheVersionAndTheRunningWork(t *testing.T) {
	m := testModel(t, uiprefs.IconsUnicode)
	want := tui.HeaderVersion{Running: "v1.2.0", Newer: "v1.3.0", Action: tui.ActionUpdate}
	if spec := m.frameSpec(); spec.Version != want || len(spec.Status) != 0 {
		t.Fatalf("the header holds %+v and %+v without work, want %+v and no state", spec.Version, spec.Status, want)
	}
	m.startWork()
	marks := m.frameSpec().Status
	if len(marks) != 1 || marks[0].Kind != tui.StatusBusy || marks[0].Action != actWorkStop {
		t.Errorf("the header holds %+v while working", marks)
	}
	m.stopWork()
	if marks := m.frameSpec().Status; len(marks) != 0 {
		t.Errorf("the header has %d marks after the work", len(marks))
	}
}

// The version stands in the header at the smallest and at a wide size, in every form of the navigation. The newer
// release stands in its place as the step to it and takes a click, after which it is the running version; U
// finds the next one.
func TestHeaderVersionAndNewerRelease(t *testing.T) {
	header := func(m *model) string { return strings.Split(stripped(m), "\n")[0] }
	for _, language := range []string{uiprefs.LanguageEnglish, uiprefs.LanguageGerman} {
		for _, navigation := range schema().Navigations {
			for _, width := range []int{minWidth, 80, 160} {
				t.Run(fmt.Sprintf("%s/%s/%d", language, navigation, width), func(t *testing.T) {
					m := testModel(t, uiprefs.IconsUnicode)
					m.setLanguage(language)
					m.setNavigation(navigation)
					m.Update(tea.WindowSizeMsg{Width: width, Height: max(minHeight, width/4)})
					if !strings.Contains(header(m), "1.2.0") {
						t.Fatalf("no running version in %q", header(m))
					}
					if width == minWidth {
						return
					}
					line := header(m)
					if v, n := strings.Index(line, "v1.2.0"), strings.Index(line, "v1.3.0"); v < 0 || n < v {
						t.Fatalf("no newer release beside the version in %q", line)
					}
					if width == 160 && !strings.Contains(line, "Update v1.2.0 → v1.3.0") {
						t.Errorf("no word on the newer release in %q", line)
					}
					if _, ok := clickForCmd(m, tui.ActionUpdate); !ok {
						t.Fatal("the newer release takes no click")
					}
					if line = header(m); !strings.Contains(line, "v1.3.0") || strings.Contains(line, "v1.2.0") || strings.Contains(line, "v1.4.0") {
						t.Errorf("after the click the header is %q", line)
					}
					m.Update(keyNamed(t, "U"))
					if line = header(m); !strings.Contains(line, "v1.3.0") || !strings.Contains(line, "v1.4.0") {
						t.Errorf("after U the header is %q", line)
					}
				})
			}
		}
	}
}

// formerSwitch is a value without a key of its own: where it lives in the settings, its command and how to read it.
type formerSwitch struct {
	name    string
	action  tui.ActionID
	command string
	field   tui.FieldID
	tab     tui.TabID
	// value is a choice of the field that differs from the start; read is the value in force.
	value tui.ChoiceID
	read  func(*model) string
}

func onOffID(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func formerSwitches() []formerSwitch {
	return []formerSwitch{
		{"theme", actTheme, "theme", uiprefs.FieldTheme, "look", "demo-dark", func(m *model) string { return m.prefs.Theme }},
		{"language", actLanguage, "language", uiprefs.FieldLanguage, "input", "deutsch", func(m *model) string { return m.prefs.Language }},
		{"icons", actIcons, "icons", uiprefs.FieldIcons, "look", "nerdfont", func(m *model) string { return m.prefs.Icons }},
		{"pictures", actPictures, "pictures", uiprefs.FieldPictures, "look", "off", func(m *model) string { return onOffID(m.prefs.Pictures) }},
		{"symbol set", actSymbols, "symbols", fieldSymbols, "look", "1", func(m *model) string { return string(rune('0' + int(m.symbols))) }},
		{"mouse", actMouse, "mouse", uiprefs.FieldMouse, "input", "off", func(m *model) string { return onOffID(m.prefs.MouseEnabled) }},
		{"right click", actRightClick, "right-click", uiprefs.FieldRightClick, "input", "off", func(m *model) string { return onOffID(m.prefs.RightClick) }},
		{"navigation", actNavigate, "navigation", uiprefs.FieldNavigation, "look", "pathline", func(m *model) string { return m.prefs.Navigation }},
		{"usage line", tui.ActionUsage, "usage", uiprefs.FieldUsageLine, "look", "off", func(m *model) string { return onOffID(m.prefs.UsageLine) }},
		{"footer", actFooter, "footer", uiprefs.FieldFooter, "look", "1", func(m *model) string { return string(rune('0' + m.prefs.FooterRows)) }},
	}
}

// Every value without a key of its own is a field of the settings, on the tab that applies it at once and on the
// page that saves it, and a command of the command line runs the action it names.
func TestEveryFormerSwitchIsReachableBySettingsAndByCommand(t *testing.T) {
	for _, s := range formerSwitches() {
		start := func() *model {
			m := testModel(t, uiprefs.IconsUnicode)
			m.prefs.Language = uiprefs.LanguageEnglish
			return m
		}
		m := start()
		fields, err := m.settingFields()
		if err != nil || !slices.ContainsFunc(fields, func(f tui.FormField) bool { return f.ID == s.field }) {
			t.Errorf("%s: the settings page has no field %s (%v)", s.name, s.field, err)
		}
		b, ok := m.blocks[blockKey{"settings", s.tab}].(*formBlock)
		if !ok {
			t.Fatalf("%s: no form on the tab %s", s.name, s.tab)
		}
		was := s.read(m)
		if err := b.form.SetValue(s.field, tui.FormValue{Choice: s.value}); err != nil {
			t.Errorf("%s: %v", s.name, err)
			continue
		}
		b.after(m, b)
		if s.read(m) == was {
			t.Errorf("%s: the field %s of the tab %s does not change it", s.name, s.field, s.tab)
		}
		page := start()
		pb := page.blocks[blockKey{"settings", "page"}].(*formBlock)
		if err := pb.form.SetValue(s.field, tui.FormValue{Choice: s.value}); err != nil {
			t.Errorf("%s: %v", s.name, err)
			continue
		}
		if problems, _ := pb.check(page, pb.form.Values()); len(problems) > 0 || s.read(page) == was {
			t.Errorf("%s: the page does not save %s: %v", s.name, s.field, problems)
		}
		cmd := slices.IndexFunc(commands(m.groups, m.text), func(c tui.Command) bool { return c.Name == s.command })
		if cmd < 0 {
			t.Errorf("%s: no command %q", s.name, s.command)
			continue
		}
		c := commands(m.groups, m.text)[cmd]
		if c.Action != s.action {
			t.Errorf("%s: the command runs %s, want %s", s.name, c.Action, s.action)
		}
		by := start()
		before := by.settingsNow()
		by.run(c.Action, "")
		if reflect.DeepEqual(before, by.settingsNow()) {
			t.Errorf("%s: the command %q changes nothing", s.name, s.command)
		}
	}
}

func TestSettingsStartsOnTheKitPage(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	if tabs := m.groups[slices.IndexFunc(m.groups, func(g group) bool { return g.area.ID == "settings" })].area.Tabs; tabs[0].ID != "page" {
		t.Errorf("the first tab of the settings is %s, want the kit page", tabs[0].ID)
	}
	m.openArea("settings")
	if m.tab() != "page" {
		t.Errorf("the settings open on %s", m.tab())
	}
}
