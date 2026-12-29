package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// shedPart is a part of its own as the management of a list is: it counts up and down, takes text while it edits and
// leaves by back.
type shedPart struct {
	at       int
	typing   bool
	text     string
	focused  bool
	unsaved  bool
	keys     *Keymap
	received []string
}

func (p *shedPart) Update(msg tea.KeyPressMsg) (ActionID, bool) {
	p.received = append(p.received, KeyName(msg))
	switch {
	case p.keys.Is(msg, "enter", p.Input()):
		p.typing = !p.typing
	case p.typing && p.keys.Is(msg, ActionBack, p.Input()):
		p.typing = false
	case p.typing:
		p.text += msg.Text
	default:
		for _, id := range []ActionID{"up", "down", ActionBack} {
			if p.keys.Is(msg, id, p.Input()) {
				return p.act(id)
			}
		}
		return "", false
	}
	return "", true
}

func (p *shedPart) act(id ActionID) (ActionID, bool) {
	switch {
	case id == "up" && p.at == 0:
		return "", false
	case id == "up":
		p.at--
	case id == "down":
		p.at++
	case id == ActionBack:
		return id, true
	}
	return "", true
}

func (p *shedPart) Click(r MouseResult) (ActionID, bool) {
	if r.Item == "tool" {
		p.at = 7
		return "", true
	}
	return p.act(r.Action)
}
func (p *shedPart) Wheel(steps int)     { p.at += steps }
func (p *shedPart) SetFocused(on bool)  { p.focused = on }
func (p *shedPart) Changed() bool       { return p.unsaved }
func (p *shedPart) Paste(t string) bool { p.text += t; return p.typing }
func (p *shedPart) Hints() []Hint       { return []Hint{{Action: "enter", Label: TextKeyEdit}} }
func (p *shedPart) Input() InputFocus {
	if p.typing {
		return InputText
	}
	return InputNavigation
}
func (p *shedPart) View(_ Styles, width, _ int) (string, []Target) {
	return Pad(fmt.Sprintf("Tool shed %d %s", p.at, p.text), width), []Target{{Rect: Rect{Width: 9, Height: 1}, Item: "tool"}}
}

// settingsApp is a windowApp with settings of four sections: two that apply at once, one that is saved and one with a
// part.
type settingsApp struct {
	*windowApp
	settings *Settings
	window   *Window
	applied  *applied
	shed     *shedPart
	style    Styles
}

func settingsSpec(a *applied, shed *shedPart) SettingsSpec {
	theme := FormField{ID: "theme", Kind: FieldChoice, Label: "s.theme", Hint: "s.theme.hint", KeepOpen: true, Value: FormValue{Choice: "moss"}}
	for _, name := range []string{"moss", "slate", "poppy"} {
		theme.Choices = append(theme.Choices, Choice{ID: ChoiceID(name), Text: strings.ToUpper(name[:1]) + name[1:]})
	}
	onOff := []Choice{{ID: "on", Label: TextValueOn}, {ID: "off", Label: TextValueOff}}
	return SettingsSpec{
		Keys: SettingsKeys{Form: windowFormKeys(), Search: ActionSearch, Discard: "yes", Keep: "no"},
		Sections: []SettingsSection{
			{ID: "look", Title: "s.look", Apply: a.apply, Fields: []FormField{theme,
				{ID: "icons", Kind: FieldChoice, Label: "s.icons", Hint: "s.icons.hint", Choices: onOff}}},
			{ID: "care", Title: "s.care", Lead: "s.care.lead", Apply: a.apply, Fields: []FormField{
				{ID: "owner", Kind: FieldText, Label: "s.owner", Hint: "s.owner.hint", Value: FormValue{Text: "ada"}}}},
			{ID: "backup", Title: "s.backup", Fields: []FormField{
				{ID: "folder", Kind: FieldText, Label: "s.folder", Hint: "s.folder.hint", Value: FormValue{Text: "shelf"}},
				{ID: "since", Kind: FieldDate, Label: "s.since"},
				{ID: "daily", Kind: FieldChoice, Label: "s.daily", Hint: "s.daily.hint", Choices: onOff}}},
			{ID: "tools", Title: "s.tools", Lead: "s.tools.lead", Part: shed},
		},
	}
}

func settingsTexts() map[TextID]string {
	return map[TextID]string{"s.look": "Look", "s.care": "Care", "s.backup": "Backup", "s.tools": "Tools",
		"s.theme": "Theme", "s.theme.hint": "Colours of every bed and leaf.", "s.icons": "Icons", "s.icons.hint": "Pictures before the names.",
		"s.owner": "Owner", "s.owner.hint": "Who waters while you are away.", "s.care.lead": "How the plants are kept.",
		"s.folder": "Folder", "s.folder.hint": "Where the copies of the journal go.", "s.since": "Since",
		"s.daily": "Daily", "s.daily.hint": "One copy at the first start of a day.", "s.tools.lead": "What hangs in the shed."}
}

func newSettingsApp(t *testing.T, width, height int, edit func(*SettingsSpec)) *settingsApp {
	t.Helper()
	w := newWindowApp(t, width, height)
	cat := windowCatalogs()
	for _, texts := range []map[TextID]string{frameCatalogs()[i18n.English], settingsTexts()} {
		for id, text := range texts {
			cat[i18n.English][id] = text
		}
	}
	w.text = newTranslator(t, i18n.English, cat, w.keys)
	w.frame = NewFrame(w.keys, w.text)
	w.clicks = &Clicks{}
	a := &settingsApp{windowApp: w, applied: &applied{}, shed: &shedPart{keys: w.keys}, style: looks(t)["noneascii"]}
	spec := settingsSpec(a.applied, a.shed)
	if edit != nil {
		edit(&spec)
	}
	var err error
	if w.stack, err = NewWindowStack(w.stackSpec(), w.keys, w.text); err != nil {
		t.Fatal(err)
	}
	if a.settings, err = NewSettings(spec, w.keys, w.text); err != nil {
		t.Fatal(err)
	}
	return a
}

func (a *settingsApp) open(at SectionID) {
	if at != "" && !a.settings.Show(at) {
		a.t.Fatalf("no section %q", at)
	}
	a.window = a.stack.OpenSettings(a.settings, func(act ActionID) tea.Cmd {
		a.log = append(a.log, string(act))
		return nil
	})
	a.redraw()
}

func (a *settingsApp) redraw() {
	var targets []Target
	a.view, targets = a.stack.Draw(a.style, a.frame, a.spec)
	a.mouse = NewMouseMap(targets, true, a.clicks)
	for i, l := range strings.Split(a.view, "\n") {
		if ansi.StringWidth(l) != a.spec.Width {
			a.t.Fatalf("row %d has %d of %d cells: %q", i, ansi.StringWidth(l), a.spec.Width, ansi.Strip(l))
		}
	}
}

func (a *settingsApp) press(names ...string) {
	for _, n := range names {
		if _, ok := a.stack.Update(windowKey(n), a.mouse); !ok {
			a.behind++
		}
		a.redraw()
	}
}

func (a *settingsApp) typeIn(text string) {
	for _, r := range text {
		a.stack.Update(tea.KeyPressMsg{Code: r, Text: string(r)}, a.mouse)
		a.redraw()
	}
}

func (a *settingsApp) clickAt(x, y int) {
	a.clicks.forget()
	if _, ok := a.stack.Update(click(x, y), a.mouse); !ok {
		a.behind++
	}
	a.redraw()
}

func (a *settingsApp) clickItem(item string) {
	a.t.Helper()
	for _, tg := range slices.Backward(a.mouse.targets) {
		if tg.Item == item {
			a.clickAt(tg.Rect.X, tg.Rect.Y)
			return
		}
	}
	a.t.Fatalf("no target %q in\n%s", item, ansi.Strip(a.view))
}

func (a *settingsApp) screen() string { return ansi.Strip(a.view) }

func (a *settingsApp) wantLog(want ...string) {
	a.t.Helper()
	if !slices.Equal(a.log, want) {
		a.t.Errorf("answers %v, want %v\n%s", a.log, want, a.screen())
	}
	a.log = nil
}

// Every setting is reached by the keys at every size, with and without colour, and every row keeps the width. Where the
// room holds no window the settings fill the workspace.
func TestSettingsReachEverySetting(t *testing.T) {
	for _, look := range []string{"dark", "noneascii"} {
		st := looks(t)[look]
		for _, width := range []int{45, 80, 100, 200} {
			for _, height := range []int{14, 24, 50} {
				a := newSettingsApp(t, width, height, nil)
				a.style = st
				a.open("")
				window := width >= 80 && height >= 24
				outside := slices.ContainsFunc(a.mouse.targets, func(tg Target) bool { return tg.Zone == ZoneOutside })
				if outside != window {
					t.Errorf("%s %dx%d: window %v, want %v\n%s", look, width, height, outside, window, a.screen())
				}
				if window {
					beside := 0
					for _, tg := range a.mouse.targets {
						if tg.Zone == ZoneOutside && tg.Rect.Width < width {
							beside += tg.Rect.Width
						}
					}
					if width-beside != min(100, width-4) {
						t.Errorf("%s %dx%d: the window is %d wide", look, width, height, width-beside)
					}
				}
				seen := map[string]bool{}
				note := func() {
					for _, name := range []string{"Theme ", "Icons ", "Owner ", "Folder ", "Since ", "Daily ", "Tool shed"} {
						seen[name] = seen[name] || strings.Contains(a.screen(), name)
					}
					if strings.Contains(a.screen(), "Resize") {
						t.Errorf("%s %dx%d: no room\n%s", look, width, height, a.screen())
					}
				}
				for range 4 {
					a.press("enter")
					note()
					for range 4 {
						a.press("down")
						note()
					}
					for range 9 {
						if a.settings.zone == settingsBody {
							a.press("up")
						}
					}
					if a.settings.zone != settingsList {
						t.Fatalf("%s %dx%d: up leads to %d", look, width, height, a.settings.zone)
					}
					a.press(map[bool]string{true: "right", false: "down"}[a.settings.row])
				}
				if len(seen) != 7 || slices.Contains([]bool{seen["Theme "], seen["Icons "], seen["Owner "], seen["Folder "], seen["Since "], seen["Daily "], seen["Tool shed"]}, false) {
					t.Errorf("%s %dx%d: seen %v", look, width, height, seen)
				}
				if a.applied.take() != "" || a.settings.Changed() {
					t.Errorf("%s %dx%d: moving changed a value", look, width, height)
				}
			}
		}
	}
}

// The search finds a setting of every section by its name, hint, values and section, under the title of the section, and
// esc clears it before it closes.
func TestSettingsSearchFindsInEverySection(t *testing.T) {
	for _, size := range [][2]int{{45, 30}, {80, 24}, {200, 50}} {
		for _, tt := range []struct {
			query, title string
			hits         []FieldID
		}{
			{"THEME", "Look", []FieldID{"theme"}},
			{"leaf", "Look", []FieldID{"theme"}},
			{"poppy", "Look", []FieldID{"theme"}},
			{"waters away", "Care", []FieldID{"owner"}},
			{"journal", "Backup", []FieldID{"folder"}},
			{" backup ", "Backup", []FieldID{"folder", "since", "daily"}},
			{"tools", "Tools", []FieldID{"section:tools"}},
			{"shed", "Tools", []FieldID{"section:tools"}},
		} {
			a := newSettingsApp(t, size[0], size[1], nil)
			a.open("care")
			a.press("tab", "/") // the text field takes the slash as text, the search does not
			a.settings.Act(ActionSearch)
			a.settings.query.clear()
			a.typeIn(tt.query)
			var hits []FieldID
			for _, f := range a.settings.form.fields {
				if a.settings.form.shown.hits[f.ID] {
					hits = append(hits, f.ID)
				}
			}
			if !slices.Equal(hits, tt.hits) {
				t.Errorf("%v %q finds %v, want %v", size, tt.query, hits, tt.hits)
			}
			var titles []string
			for _, tg := range a.mouse.targets {
				if id, ok := strings.CutPrefix(tg.Item, formSectionRef); ok {
					titles = append(titles, id)
				}
			}
			if len(titles) != 1 || !strings.EqualFold(titles[0], tt.title) {
				t.Errorf("%v %q: titles %v, want %s\n%s", size, tt.query, titles, tt.title, a.screen())
			}
			for _, sec := range a.settings.spec.Sections {
				if a.settings.unmatched(sec.ID) == strings.EqualFold(string(sec.ID), tt.title) {
					t.Errorf("%v %q: section %s is marked wrong", size, tt.query, sec.ID)
				}
			}
			if a.press("esc"); a.settings.query.String() != "" || !a.stack.Active() {
				t.Errorf("%v %q: esc leaves %q, open %v", size, tt.query, a.settings.query.String(), a.stack.Active())
			}
			a.wantLog()
			a.press("esc")
			a.wantLog("back")
			if a.stack.Active() || a.behind > 0 {
				t.Errorf("%v: open after the second esc, %d keys reached the page", size, a.behind)
			}
		}
	}
}

// A section without a match is dimmed in the list and in the row, and a search without any says how to clear it.
func TestSettingsSearchDimsSectionsWithoutMatch(t *testing.T) {
	st := looks(t)["dark"]
	for _, width := range []int{45, 100} {
		a := newSettingsApp(t, width, 30, nil)
		a.style = st
		a.open("")
		a.press("/")
		a.typeIn("theme")
		if a.settings.row != (width == 45) {
			t.Fatalf("%d: row %v", width, a.settings.row)
		}
		dim, hint := openingOf(st.Style(StyleHint)), map[string]bool{}
		for _, l := range strings.Split(a.view, "\n") {
			for _, name := range []string{"Look", "Care", "Backup", "Tools"} {
				if i := strings.Index(l, name); i > 0 && strings.Contains(ansi.Strip(a.view), "theme") {
					before := l[:i]
					if at := strings.LastIndex(before, "\x1b["); at >= 0 && strings.HasPrefix(before[at:], dim) {
						hint[name] = true
					}
				}
			}
		}
		if hint["Look"] || !hint["Care"] || !hint["Backup"] || !hint["Tools"] {
			t.Errorf("%d: dimmed %v", width, hint)
		}
		a.typeIn("xyz")
		if got := inOneLine(strings.Split(a.screen(), "\n")); !strings.Contains(got, "esc clears") {
			t.Errorf("%d: no way out of the empty search\n%s", width, a.screen())
		}
		a.press("down", "enter")
		if a.settings.zone != settingsSearch {
			t.Errorf("%d: the focus left a search without a match", width)
		}
	}
}

// A match takes the keys where it stands, and esc then shows it in its section.
func TestSettingsSearchLeadsToTheMatch(t *testing.T) {
	a := newSettingsApp(t, 100, 30, nil)
	a.open("")
	a.press("/")
	a.typeIn("daily")
	a.press("down", "enter", "down", "enter")
	if v := a.settings.Values()["daily"].Choice; v != "off" || a.settings.Focused() != "daily" {
		t.Fatalf("daily is %q, focus %q\n%s", v, a.settings.Focused(), a.screen())
	}
	a.press("esc")
	if a.settings.Section() != "backup" || a.settings.Focused() != "daily" || !strings.Contains(a.screen(), "Folder") {
		t.Errorf("esc leads to %s, %s\n%s", a.settings.Section(), a.settings.Focused(), a.screen())
	}
	a.press("/")
	a.typeIn("tools")
	a.press("enter", "enter")
	if a.settings.Section() != "tools" || !a.shed.focused || !strings.Contains(a.screen(), "Tool shed 0") {
		t.Errorf("enter on the match of a part leads to %s\n%s", a.settings.Section(), a.screen())
	}
	a.press("/")
	a.typeIn("owner")
	a.clickItem(formSectionRef + "care")
	if a.settings.Section() != "care" || a.settings.searching() {
		t.Errorf("a click on the title of a match leads to %s", a.settings.Section())
	}
}

// The three ways out ask once while a value waits for a save, the page behind stays as it was and hears nothing.
func TestSettingsAskOnEveryWayOut(t *testing.T) {
	ways := map[string]func(a *settingsApp){
		"esc":   func(a *settingsApp) { a.press("esc") },
		"sign":  func(a *settingsApp) { a.clickItem(settingsCloseRef) },
		"under": func(a *settingsApp) { a.clickAt(0, 0) },
		"discard": func(a *settingsApp) {
			a.clickItem(settingsBarRef + formButtonRef + "0")
		},
		"part": func(a *settingsApp) { a.settings.Show("tools"); a.redraw(); a.press("esc") },
	}
	for _, size := range [][2]int{{45, 24}, {100, 30}} {
		for name, leave := range ways {
			if name == "under" && size[0] < 60 {
				continue
			}
			a := newSettingsApp(t, size[0], size[1], nil)
			a.redraw()
			page := a.view
			a.open("backup")
			a.typeIn("x")
			leave(a)
			if _, ok := a.stack.Top().(*Dialog); !ok || !strings.Contains(a.screen(), "Leave without saving?") {
				t.Fatalf("%v %s: no question\n%s", size, name, a.screen())
			}
			a.press("esc")
			if a.stack.Top() != a.settings || a.settings.Values()["folder"].Text != "shelfx" {
				t.Fatalf("%v %s: esc in the question leads to %T with %v", size, name, a.stack.Top(), a.settings.Values()["folder"])
			}
			a.wantLog()
			a.settings.Show("backup")
			a.redraw()
			leave(a)
			a.press("y")
			a.wantLog("back")
			if a.stack.Active() || a.settings.Changed() || a.settings.Values()["folder"].Text != "shelf" {
				t.Errorf("%v %s: discard leaves %v, changed %v", size, name, a.settings.Values()["folder"], a.settings.Changed())
			}
			if a.view != page || a.behind > 0 {
				t.Errorf("%v %s: the page behind changed, %d inputs reached it", size, name, a.behind)
			}
		}
	}
	a := newSettingsApp(t, 100, 30, nil)
	a.shed.unsaved = true
	a.open("")
	a.press("esc")
	if _, ok := a.stack.Top().(*Dialog); !ok {
		t.Error("no question for the unsaved change of a part")
	}
}

// Without a change each way out closes at once, a click on the page behind included.
func TestSettingsCloseWithoutAChange(t *testing.T) {
	for i, leave := range []func(a *settingsApp){
		func(a *settingsApp) { a.press("esc") }, func(a *settingsApp) { a.clickItem(settingsCloseRef) }, func(a *settingsApp) { a.clickAt(2, 29) },
	} {
		a := newSettingsApp(t, 100, 30, nil)
		a.open("")
		if i > 0 {
			a.press("/")
			a.typeIn("theme") // only the key clears the search first
		}
		leave(a)
		a.wantLog("back")
		if a.stack.Active() || a.behind > 0 {
			t.Errorf("way %d: open %v, %d inputs reached the page", i, a.stack.Active(), a.behind)
		}
		a.open("")
		if a.settings.query.String() != "" || a.settings.zone != settingsList {
			t.Errorf("way %d: opened again with %q", i, a.settings.query.String())
		}
	}
}

// The list of the themes stays open while values are tried, each takes effect at once on the page behind, and esc closes
// one thing at a time.
func TestSettingsTryThemesOverThePage(t *testing.T) {
	for _, width := range []int{45, 100} {
		a := newSettingsApp(t, width, 30, nil)
		a.style = looks(t)["dark"]
		a.open("look")
		a.press("enter", "down", "enter")
		if got := a.applied.take(); got != "theme=slate" || !a.settings.Unfolded() {
			t.Fatalf("%d: applied %q, open %v", width, got, a.settings.Unfolded())
		}
		first, _, _ := strings.Cut(a.view, "\n")
		if a.style = looks(t)["terminal"]; width == 100 {
			a.redraw()
			if again, _, _ := strings.Cut(a.view, "\n"); again == first || !strings.Contains(first, "\x1b[2m") || ansi.Strip(again) != ansi.Strip(first) {
				t.Errorf("the theme does not show on the page behind: %q", again)
			}
		}
		a.press("down", "enter")
		if got := a.applied.take(); got != "theme=poppy" || !strings.Contains(a.screen(), "Slate") {
			t.Errorf("%d: applied %q\n%s", width, got, a.screen())
		}
		if a.press("esc"); a.settings.Unfolded() || !a.stack.Active() {
			t.Errorf("%d: esc did not close just the list", width)
		}
		a.press("enter")
		if a.clickAt(0, 0); a.settings.Unfolded() || !a.stack.Active() {
			t.Errorf("%d: a click beside the open list did not close just the list", width)
		}
		a.press("esc")
		a.wantLog("back")
	}
}

// Help and overview stand over the settings and close first.
func TestSettingsStayUnderHelpAndOverview(t *testing.T) {
	a := newSettingsApp(t, 100, 30, nil)
	a.open("")
	a.window.Screen("settings")
	a.press("?")
	if _, ok := a.stack.Top().(*Help); !ok || !slices.Equal(a.screens, []string{"settings"}) {
		t.Fatalf("%T over the settings, help for %v", a.stack.Top(), a.screens)
	}
	a.press("esc", "f4")
	if _, ok := a.stack.Top().(*ActionOverview); !ok {
		t.Fatalf("%T over the settings", a.stack.Top())
	}
	if ids := rowActions(a.overview()); slices.Contains(ids, actPage) || !slices.Contains(ids, ActionSearch) {
		t.Errorf("the overview lists %v", ids)
	}
	a.choose(ActionSearch)
	if a.stack.Top() != a.settings || a.settings.zone != settingsSearch {
		t.Errorf("the row of the search leads to %T, zone %d", a.stack.Top(), a.settings.zone)
	}
	a.press("esc")
	a.wantLog("back")
}

// A part gets the keys and clicks while its section is open, also a letter of the settings while it takes text.
func TestSettingsShowAPart(t *testing.T) {
	a := newSettingsApp(t, 100, 30, nil)
	a.open("tools")
	a.press("down", "down", "enter", "/", "g", "esc")
	if a.shed.at != 2 || a.shed.text != "/g" || a.shed.typing || !a.stack.Active() {
		t.Fatalf("the part holds %+v", a.shed)
	}
	a.press("up", "up", "up")
	if a.settings.zone != settingsList || a.shed.focused {
		t.Errorf("up above the part leads to zone %d", a.settings.zone)
	}
	if a.clickItem("tool"); a.shed.at != 7 || !a.shed.focused {
		t.Errorf("a click leaves the part at %d, focus %v", a.shed.at, a.shed.focused)
	}
	a.press("pgup")
	if a.settings.Section() != "backup" || a.shed.focused {
		t.Errorf("page up leads to %s", a.settings.Section())
	}
	a.press("pgdown", "esc")
	a.wantLog("back")
}

// Save reaches the application from every place, a refused one shows its problem, and a saved value waits no longer.
func TestSettingsSave(t *testing.T) {
	a := newSettingsApp(t, 100, 30, nil)
	a.open("backup")
	a.typeIn("x")
	a.press("tab")
	a.typeIn("2026-13-40")
	a.settings.Show("tools")
	a.press("ctrl+s")
	a.wantLog() // the date is none
	if a.settings.Focused() != "since" || !strings.Contains(a.screen(), problemMark) {
		t.Fatalf("a date that is none leads to %q\n%s", a.settings.Focused(), a.screen())
	}
	for range 10 {
		a.press("backspace")
	}
	a.settings.Show("look")
	a.press("ctrl+s")
	a.wantLog("save")
	a.settings.SetProblems([]FormProblem{{Field: "folder", Cause: "The shelf is full."}})
	a.redraw()
	if a.settings.Section() != "backup" || a.settings.Focused() != "folder" || !strings.Contains(a.screen(), "The shelf is full.") {
		t.Fatalf("a refused save leads to %s\n%s", a.settings.Section(), a.screen())
	}
	a.clickItem(settingsBarRef + formButtonRef + "1")
	a.wantLog("save")
	a.settings.MarkSaved()
	a.redraw()
	if a.settings.Changed() || strings.Contains(a.screen(), "unsaved") {
		t.Errorf("still changed after the save\n%s", a.screen())
	}
	if got := a.applied.take(); got != "" {
		t.Errorf("a section that is saved applied %q", got)
	}
}

// Only the section with Apply takes effect at once, and a text refused as the person leaves is seen first.
func TestSettingsApplyAtOnceBesideASave(t *testing.T) {
	a := newSettingsApp(t, 100, 30, nil)
	a.open("care")
	a.typeIn("x")
	a.press("up")
	if got := a.applied.take(); got != "owner=adax" || a.settings.Changed() {
		t.Errorf("applied %q, changed %v", got, a.settings.Changed())
	}
	if strings.Contains(a.screen(), "was:") || strings.Contains(strings.ToLower(a.screen()), "discard") {
		t.Errorf("a value in force waits for a save\n%s", a.screen())
	}
	a.settings.Show("care")
	a.typeIn("y")
	a.applied.refuse = true
	a.press("esc")
	if !a.stack.Active() || !strings.Contains(a.screen(), "The bed is taken.") {
		t.Errorf("closed over a refused text\n%s", a.screen())
	}
	a.press("esc")
	a.wantLog("back")
}

// A section that only tells something scrolls, and a save still finds the change in another one.
func TestSettingsWithASectionToRead(t *testing.T) {
	a := newSettingsApp(t, 100, 24, func(s *SettingsSpec) {
		facts := SettingsSection{ID: "facts", TitleText: "Facts"}
		for i := range 20 {
			facts.Fields = append(facts.Fields, FormField{ID: FieldID(fmt.Sprintf("fact%d", i)), Kind: FieldReadOnly, LabelText: fmt.Sprintf("Fact %d.", i), Value: FormValue{Text: "true"}})
		}
		s.Sections = append(s.Sections, facts)
	})
	a.open("backup")
	a.typeIn("x")
	a.settings.Show("facts")
	a.redraw()
	for range 20 {
		a.press("down")
	}
	if !strings.Contains(a.screen(), "Fact 19.") || a.settings.Focused() != "" || !strings.Contains(a.screen(), "1 unsaved change") {
		t.Errorf("down does not scroll to the end\n%s", a.screen())
	}
	a.press("ctrl+s")
	a.wantLog("save")
	a.settings.Show("facts")
	a.press("up")
	if a.settings.zone != settingsList {
		t.Errorf("up at the top leads to %d", a.settings.zone)
	}
	a.press("/")
	a.typeIn("fact 7.")
	a.press("enter", "esc")
	if a.settings.Section() != "facts" || a.settings.searching() || !a.stack.Active() {
		t.Errorf("a match to read leads to %s\n%s", a.settings.Section(), a.screen())
	}
}

func TestSettingsShowOpensAtASection(t *testing.T) {
	a := newSettingsApp(t, 100, 30, nil)
	a.open("backup")
	if a.settings.Section() != "backup" || a.settings.Focused() != "folder" {
		t.Errorf("opened at %s, %q", a.settings.Section(), a.settings.Focused())
	}
	first := a.window
	a.press("/")
	a.typeIn("theme")
	a.open("care")
	if a.window != first || a.settings.searching() || a.settings.Focused() != "owner" {
		t.Errorf("shown again at %s, %q", a.settings.Section(), a.settings.Focused())
	}
	if a.settings.Show("nowhere") || a.settings.Section() != "care" {
		t.Error("an unknown section is shown")
	}
}

// Tab walks through search, sections, fields and save bar and back again.
func TestSettingsTabOrder(t *testing.T) {
	a := newSettingsApp(t, 100, 30, nil)
	a.open("backup")
	a.typeIn("x")
	var walk []string
	for _, key := range []string{"tab", "shift+tab"} {
		a.settings.Act(ActionSearch)
		for range 8 {
			a.press(key)
			at := string(a.settings.Focused())
			switch b, ok := a.settings.form.FocusedButton(); {
			case a.settings.zone == settingsList:
				at = "list"
			case a.settings.zone == settingsSearch:
				at = "search"
			case ok:
				at = string(b)
			}
			walk = append(walk, at)
		}
	}
	want := []string{"list", "folder", "since", "daily", "back", "save", "search", "list",
		"save", "back", "daily", "since", "folder", "list", "search", "save"}
	if !slices.Equal(walk, want) {
		t.Errorf("tab leads through\n%v, want\n%v", walk, want)
	}
}

// Every click target acts as what it shows: the search, a section, a field.
func TestSettingsClicks(t *testing.T) {
	for _, width := range []int{45, 100} {
		a := newSettingsApp(t, width, 30, nil)
		a.open("")
		a.clickItem(settingsSectionRef + "backup")
		if a.settings.Section() != "backup" || a.settings.zone != settingsList {
			t.Errorf("%d: a click on the section leads to %s", width, a.settings.Section())
		}
		a.clickItem(formFieldRef + "since")
		if a.settings.Focused() != "since" {
			t.Errorf("%d: a click on the field leads to %q", width, a.settings.Focused())
		}
		a.clickOn(ActionSearch)
		if a.settings.zone != settingsSearch {
			t.Errorf("%d: a click on the search leads to %d", width, a.settings.zone)
		}
		a.stack.Update(tea.PasteMsg{Content: "folder"}, a.mouse)
		a.redraw()
		a.clickItem(formFieldRef + "folder")
		if a.settings.Focused() != "folder" || !a.settings.searching() {
			t.Errorf("%d: a click on a match leads to %q", width, a.settings.Focused())
		}
	}
}

// Many sections stand in a row with counters, which lead on.
func TestSettingsWithManySections(t *testing.T) {
	for _, size := range [][2]int{{45, 24}, {100, 24}} {
		a := newSettingsApp(t, size[0], size[1], func(s *SettingsSpec) {
			for i := range 20 {
				s.Sections = append(s.Sections, SettingsSection{ID: SectionID(fmt.Sprintf("bed%d", i)), TitleText: fmt.Sprintf("Raised bed %d", i),
					Fields: []FormField{{ID: FieldID(fmt.Sprintf("soil%d", i)), Kind: FieldReadOnly, LabelText: fmt.Sprintf("Soil %d", i), Value: FormValue{Text: "loam"}}}})
			}
		})
		a.open("")
		for i := range 23 {
			a.press("right")
			if !strings.Contains(a.screen(), a.settings.form.sections[i+1].name(a.text)) {
				t.Fatalf("%v: section %d is out of sight\n%s", size, i+1, a.screen())
			}
		}
		if a.settings.Section() != "bed19" || !strings.Contains(a.screen(), "loam") {
			t.Errorf("%v: right leads to %s\n%s", size, a.settings.Section(), a.screen())
		}
		first := a.mouse.targets[slices.IndexFunc(a.mouse.targets, func(tg Target) bool { return strings.HasPrefix(tg.Item, settingsSectionRef) })]
		before := a.settings.at
		a.clickAt(first.Rect.X, first.Rect.Y)
		if a.settings.at >= before {
			t.Errorf("%v: the counter leads from %d to %d", size, before, a.settings.at)
		}
	}
}

// The page draws the same sections and search, without a sign of focus while it has none, and asks through the stack.
func TestSettingsAsAPage(t *testing.T) {
	for _, width := range []int{45, 80, 100, 200} {
		a := newSettingsApp(t, width, 30, nil)
		a.settings.SetFocused(false)
		for _, st := range looks(t) {
			view, targets := a.settings.View(st, width, 20)
			for _, l := range strings.Split(ansi.Strip(view), "\n") {
				if ansi.StringWidth(l) != width || strings.TrimSpace(ansi.Cut(l, 100, width)) != "" {
					t.Errorf("%d: row %q", width, l)
				}
			}
			if strings.Contains(ansi.Strip(view), "━") || strings.Contains(ansi.Strip(view), "×") {
				t.Errorf("%d: a page without focus shows one or a close sign\n%s", width, ansi.Strip(view))
			}
			for _, tg := range targets {
				if tg.Rect.X+tg.Rect.Width > min(width, 100) || tg.Zone == ZoneOutside {
					t.Errorf("%d: target %+v", width, tg.Rect)
				}
			}
		}
		a.settings.SetFocused(true)
		a.settings.Show("backup")
		a.settings.Update(keyOf("x"))
		act, handled := a.settings.Update(keyOf("esc"))
		if act != ActionBack || handled {
			t.Fatalf("%d: esc gives %q, %v", width, act, handled)
		}
		left := 0
		leave := func() tea.Cmd { left++; return nil }
		a.stack.LeaveSettings(a.settings, leave)
		if a.redraw(); left != 0 || !a.stack.Active() {
			t.Fatalf("%d: left without a question", width)
		}
		a.press("n")
		a.stack.LeaveSettings(a.settings, leave)
		a.redraw()
		a.press("y")
		if left != 1 || a.settings.Changed() || a.stack.Active() {
			t.Errorf("%d: left %d times, changed %v", width, left, a.settings.Changed())
		}
	}
}

func TestSettingsChangeTheLanguage(t *testing.T) {
	a := newSettingsApp(t, 100, 30, nil)
	a.open("backup")
	a.typeIn("x")
	cat := i18n.Catalogs[TextID]{i18n.English: settingsTexts(), i18n.German: settingsTexts()}
	a.settings.SetTranslator(newTranslator(t, i18n.German, cat, a.keys))
	a.redraw()
	if !strings.Contains(a.screen(), "ungespeicherte") || a.settings.Focused() != "folder" || a.settings.Values()["folder"].Text != "shelfx" {
		t.Errorf("the language changed more than the texts\n%s", a.screen())
	}
	if _, ok := a.settings.Values()["section:tools"]; ok {
		t.Error("the row of a part counts as a value")
	}
}

func TestNewSettingsRejects(t *testing.T) {
	for name, edit := range map[string]func(*SettingsSpec){
		"no section":            func(s *SettingsSpec) { s.Sections = nil },
		"an empty section":      func(s *SettingsSpec) { s.Sections[0].Fields = nil },
		"fields beside a part":  func(s *SettingsSpec) { s.Sections[0].Part = s.Sections[3].Part },
		"a part with Apply":     func(s *SettingsSpec) { s.Sections[3].Apply = s.Sections[0].Apply },
		"a section twice":       func(s *SettingsSpec) { s.Sections[1].ID = "look" },
		"a field twice":         func(s *SettingsSpec) { s.Sections[1].Fields[0].ID = "theme" },
		"the field of a part":   func(s *SettingsSpec) { s.Sections[1].Fields[0].ID = "section:tools" },
		"no search":             func(s *SettingsSpec) { s.Keys.Search = "" },
		"no save":               func(s *SettingsSpec) { s.Keys.Form.Save = "" },
		"no discard":            func(s *SettingsSpec) { s.Keys.Discard = "" },
		"no keep":               func(s *SettingsSpec) { s.Keys.Keep = "" },
		"an unknown search key": func(s *SettingsSpec) { s.Keys.Search = "nothing" },
	} {
		w := newWindowApp(t, 80, 24)
		spec := settingsSpec(&applied{}, &shedPart{keys: w.keys})
		edit(&spec)
		if _, err := NewSettings(spec, w.keys, w.text); err == nil {
			t.Errorf("NewSettings takes %s", name)
		}
	}
	w := newWindowApp(t, 80, 24)
	spec := settingsSpec(&applied{}, nil)
	spec.Sections = spec.Sections[:2]
	spec.Keys.Form.Save, spec.Keys.Discard, spec.Keys.Keep = "", "", ""
	if _, err := NewSettings(spec, w.keys, w.text); err != nil {
		t.Errorf("settings that apply at once need a key for a save: %v", err)
	}
}

func TestGoldenSettings(t *testing.T) {
	for _, tt := range []struct {
		name, look, query string
		w, h              int
	}{
		{"settings.window.golden", "noneascii", "", 80, 24},
		{"settings.window.dark.golden", "dark", "", 100, 24},
		{"settings.window.search.golden", "noneascii", "day", 100, 24},
		{"settings.narrow.golden", "noneascii", "", 45, 24},
		{"settings.narrow.search.golden", "noneascii", "day", 45, 24},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := newSettingsApp(t, tt.w, tt.h, nil)
			a.style = looks(t)[tt.look]
			a.open("backup")
			a.typeIn("x")
			if tt.query != "" {
				a.settings.Act(ActionSearch)
				a.typeIn(tt.query)
			}
			checkGolden(t, tt.name, a.view+"\n")
		})
	}
}
