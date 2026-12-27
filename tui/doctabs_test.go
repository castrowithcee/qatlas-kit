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

func sampleDocTabsKeys() DocTabsKeys {
	return DocTabsKeys{Prev: "doc.prev", Next: "doc.next", MoveLeft: "doc.left", MoveRight: "doc.right", Close: "doc.close",
		Choose: "doc.choose", Choice: ListKeys{Up: "up", Down: "down", PageUp: "pageup", PageDown: "pagedown", First: "first",
			Last: "last", Left: "left", Right: "right", Enter: "enter", Back: "back"}, CloseOutside: true}
}

var (
	docPrevKey  = tea.KeyPressMsg{Code: tea.KeyPgUp, Mod: tea.ModCtrl}
	docNextKey  = tea.KeyPressMsg{Code: tea.KeyPgDown, Mod: tea.ModCtrl}
	docLeftKey  = tea.KeyPressMsg{Code: tea.KeyPgUp, Mod: tea.ModShift}
	docRightKey = tea.KeyPressMsg{Code: tea.KeyPgDown, Mod: tea.ModShift}
	docCloseKey = tea.KeyPressMsg{Code: tea.KeyF7}
	docAllKey   = tea.KeyPressMsg{Code: tea.KeyF6}
)

func docKeymap(t *testing.T) *Keymap {
	t.Helper()
	actions := sampleActions()
	for id, key := range map[ActionID]string{"doc.prev": "ctrl+pgup", "doc.next": "ctrl+pgdown", "doc.left": "shift+pgup",
		"doc.right": "shift+pgdown", "doc.close": "f7", "doc.choose": "f6"} {
		actions = append(actions, Action{ID: id, Level: LevelGlobal, DefaultKeys: []string{key}, Help: TextID("sample." + id)})
	}
	keys, err := NewKeymap(actions, CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func newDocTabs(t *testing.T, lang i18n.Lang, tabs []DocTab, active DocTabID) *DocTabs {
	t.Helper()
	keys := docKeymap(t)
	d, err := NewDocTabs(sampleDocTabsKeys(), keys, newTranslator(t, lang, frameCatalogs(), keys))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Set(tabs, active); err != nil {
		t.Fatal(err)
	}
	return d
}

// manyDocs are n invented documents; every fourth one shares its title with others and every third one is changed.
func manyDocs(n int) []DocTab {
	out := make([]DocTab, n)
	for i := range out {
		title := fmt.Sprintf("bed-%02d-plan.txt", i+1)
		if i%4 == 1 {
			title = "notes.txt"
		}
		out[i] = DocTab{ID: DocTabID(fmt.Sprintf("d%d", i+1)), Title: title, Path: []string{"garden", fmt.Sprintf("bed%d", i+1), "log"},
			Origin: "shed", Icon: "■", Changed: i%3 == 0}
	}
	return out
}

func docIDs(tabs []DocTab) string {
	var out []string
	for _, t := range tabs {
		out = append(out, string(t.ID))
	}
	return strings.Join(out, " ")
}

// apply does what an application does with a request.
func apply(t *testing.T, d *DocTabs, req DocTabRequest) {
	t.Helper()
	tabs, active := slices.Clone(d.tabs), d.Active()
	i := slices.IndexFunc(tabs, func(x DocTab) bool { return x.ID == req.ID })
	switch req.Kind {
	case DocTabOpen:
		active = req.ID
	case DocTabClose:
		active = d.After(req.ID)
		tabs = slices.Delete(tabs, i, i+1)
	case DocTabMove:
		one := tabs[i]
		tabs = slices.Insert(slices.Delete(tabs, i, i+1), req.To, one)
	}
	if err := d.Set(tabs, active); err != nil {
		t.Fatal(err)
	}
}

func TestGoldenDocTabs(t *testing.T) {
	for _, look := range []string{"noneascii", "dark"} {
		var b strings.Builder
		for _, n := range []int{1, 5, 40} {
			for _, w := range []int{60, 80, 160} {
				d := newDocTabs(t, i18n.English, manyDocs(n), DocTabID(fmt.Sprintf("d%d", (n+1)/2)))
				line, _ := d.View(looks(t)[look], w, n == 5)
				fmt.Fprintf(&b, "%d tabs, %d columns\n%s\n", n, w, line)
			}
		}
		checkGolden(t, "doctabs."+look+".golden", b.String())
	}
}

func TestGoldenDocTabsChoice(t *testing.T) {
	for _, tt := range []struct {
		name, look string
		lang       i18n.Lang
		w          int
	}{
		{"doctabs.choice.wide.golden", "noneascii", i18n.English, 100},
		{"doctabs.choice.narrow.golden", "noneascii", i18n.English, 60},
		{"doctabs.choice.wide.de.golden", "noneascii", i18n.German, 100},
		{"doctabs.choice.wide.dark.golden", "dark", i18n.English, 100},
	} {
		d := newDocTabs(t, tt.lang, manyDocs(40), "d20")
		d.OpenChoice()
		view, _, ok := d.Overlay(looks(t)[tt.look], sampleScreen(tt.w, 24), tt.w, 24, pathNavRoom(tt.w, 24))
		if !ok {
			t.Fatalf("%s: the choice does not fit", tt.name)
		}
		checkGolden(t, tt.name, view+"\n")
	}
}

// At every width and for every active tab the line is exactly as wide as asked, the active tab is drawn, and every
// target lies on what it stands for.
func TestDocTabsKeepTheActiveTabAtEveryWidth(t *testing.T) {
	for _, look := range []string{"noneascii", "dark", "mono"} {
		st := looks(t)[look]
		for _, n := range []int{1, 2, 5, 40} {
			tabs := manyDocs(n)
			d := newDocTabs(t, i18n.English, tabs, "")
			for width := 0; width <= 170; width++ {
				for a := 0; a < n; a += 3 {
					id := tabs[a].ID
					if err := d.Set(tabs, id); err != nil {
						t.Fatal(err)
					}
					line, targets := d.View(st, width, false)
					if got := ansi.StringWidth(line); got != width {
						t.Fatalf("%s: %d tabs: %d cells for width %d", look, n, got, width)
					}
					tab, closer, choice := false, false, false
					for _, tg := range targets {
						if tg.Rect.X < 0 || tg.Rect.X+tg.Rect.Width > width || tg.Zone != ZoneDocTabs {
							t.Fatalf("%s: target %+v at width %d", look, tg, width)
						}
						text := ansi.Strip(ansi.Cut(line, tg.Rect.X, tg.Rect.X+tg.Rect.Width))
						if strings.HasPrefix(tg.Item, docCloseRef) && !strings.ContainsAny(text, "x×") {
							t.Fatalf("%s: close target on %q", look, text)
						}
						tab = tab || tg.Item == docTabRef+string(id)
						closer = closer || tg.Item == docCloseRef+string(id)
						choice = choice || tg.Item == docChoiceRef
					}
					if width >= 8 && !tab || width >= 20 && (!closer || !choice) {
						t.Fatalf("%s: %d tabs, width %d, active %d: tab %v, close %v, choice %v in %q", look, n, width, a, tab, closer, choice, ansi.Strip(line))
					}
				}
			}
		}
	}
}

// With 40 tabs on 80 columns the keys walk through all of them with the active one in view, and the window
// stays where it is while the active tab is inside it.
func TestDocTabsWindowStaysStill(t *testing.T) {
	d := newDocTabs(t, i18n.English, manyDocs(40), "d1")
	st := looks(t)["noneascii"]
	for i := range 40 {
		_, targets := d.View(st, 80, false)
		m := NewMouseMap(targets, true, nil)
		j := slices.IndexFunc(targets, func(tg Target) bool { return tg.Item == docTabRef+string(d.Active()) })
		if j < 0 {
			t.Fatalf("tab %d is not in view", i+1)
		}
		if i == 1 {
			// A click on the first tab of the window leaves every tab in place.
			before := targets
			req, _ := d.Click(m.Handle(click(3, 0)))
			apply(t, d, req)
			if _, after := d.View(st, 80, false); !slices.Equal(before, after) {
				t.Errorf("the window moved on a click inside it")
			}
			apply(t, d, DocTabRequest{Kind: DocTabOpen, ID: "d2"})
		}
		req, handled := d.Update(docNextKey, InputText)
		if !handled {
			t.Fatal("the key is not handled while text is typed")
		}
		apply(t, d, req)
	}
	if d.Active() != "d1" {
		t.Errorf("after the last tab comes %q", d.Active())
	}
}

func TestDocTabsKeys(t *testing.T) {
	tabs := manyDocs(3)
	d := newDocTabs(t, i18n.English, tabs, "d1")
	for _, tt := range []struct {
		name string
		key  tea.KeyPressMsg
		want DocTabRequest
	}{
		{"prev wraps", docPrevKey, DocTabRequest{Kind: DocTabOpen, ID: "d3"}},
		{"next", docNextKey, DocTabRequest{Kind: DocTabOpen, ID: "d2"}},
		{"left stops", docLeftKey, DocTabRequest{}},
		{"right", docRightKey, DocTabRequest{Kind: DocTabMove, ID: "d1", To: 1}},
		{"close", docCloseKey, DocTabRequest{Kind: DocTabClose, ID: "d1"}},
	} {
		if got, ok := d.Update(tt.key, InputText); got != tt.want || !ok {
			t.Errorf("%s: %+v, %v", tt.name, got, ok)
		}
	}
	if _, ok := d.Update(typed('a'), InputText); ok {
		t.Error("typed text was taken")
	}
	if docIDs(d.tabs) != "d1 d2 d3" || d.Active() != "d1" {
		t.Errorf("a request changed the tabs: %s, %s", docIDs(d.tabs), d.Active())
	}
	if got := d.Wheel(-1); got != (DocTabRequest{}) {
		t.Errorf("the wheel wraps: %+v", got)
	}
	if got := d.Wheel(2); got != (DocTabRequest{Kind: DocTabOpen, ID: "d3"}) {
		t.Errorf("wheel: %+v", got)
	}
}

func TestDocTabsClicks(t *testing.T) {
	d := newDocTabs(t, i18n.English, manyDocs(3), "d1")
	line, targets := d.View(looks(t)["noneascii"], 160, false)
	m := NewMouseMap(OffsetTargets(targets, 4, 2), true, nil)
	x := strings.Index(line, "bed-03") + 4
	end := x + strings.Index(line[x-4:], " x ") + 1
	middle := func(x int) tea.MouseMsg { return tea.MouseClickMsg{X: x, Y: 2, Button: tea.MouseMiddle} }
	for _, tt := range []struct {
		name string
		msg  tea.MouseMsg
		want DocTabRequest
	}{
		{"title", click(x, 2), DocTabRequest{Kind: DocTabOpen, ID: "d3"}},
		{"close sign", click(end, 2), DocTabRequest{Kind: DocTabClose, ID: "d3"}},
		{"middle button", middle(x), DocTabRequest{Kind: DocTabClose, ID: "d3"}},
		{"middle button on the close sign", middle(end), DocTabRequest{Kind: DocTabClose, ID: "d3"}},
		{"active tab", click(8, 2), DocTabRequest{}},
	} {
		got, ok := d.Click(m.Handle(tt.msg))
		if got != tt.want || !ok {
			t.Errorf("%s: %+v, %v", tt.name, got, ok)
		}
	}
	// A target of a tab that is gone does nothing.
	res := m.Handle(click(end, 2))
	if err := d.Set(manyDocs(2), "d1"); err != nil {
		t.Fatal(err)
	}
	if got, ok := d.Click(res); got != (DocTabRequest{}) || !ok {
		t.Errorf("a late click: %+v, %v", got, ok)
	}
	// The sign at the end opens the choice while no tab is hidden.
	if _, ok := d.Click(MouseResult{Handled: true, Zone: ZoneDocTabs, Item: docChoiceRef}); !ok || !d.ChoiceOpen() {
		t.Error("the choice did not open")
	}
}

// The middle button stays without effect on every target that does not ask for it.
func TestMiddleButtonNeedsATarget(t *testing.T) {
	m := NewMouseMap([]Target{{Rect: Rect{Width: 5, Height: 1}, Action: "delete", Item: "x"}}, true, nil)
	if got := m.Handle(tea.MouseClickMsg{Button: tea.MouseMiddle}); got.Handled {
		t.Errorf("handled: %+v", got)
	}
}

func TestDocTabsDrag(t *testing.T) {
	tabs := []DocTab{{ID: "a", Title: "a"}, {ID: "b", Title: "a-much-longer-name"}, {ID: "c", Title: "c"}}
	d := newDocTabs(t, i18n.English, tabs, "a")
	st := looks(t)["noneascii"]
	find := func(id string) (*MouseMap, Rect) {
		_, targets := d.View(st, 100, false)
		for _, tg := range targets {
			if tg.Item == docTabRef+id {
				return NewMouseMap(targets, true, nil), tg.Rect
			}
		}
		t.Fatalf("no tab %s", id)
		return nil, Rect{}
	}
	m, a := find("a")
	_, b := find("b")
	d.Drag(m, tea.MouseClickMsg{X: a.X + 1, Button: tea.MouseLeft})
	move := func(x int) {
		t.Helper()
		m, _ := find("a")
		if req := d.Drag(m, tea.MouseMotionMsg{X: x, Button: tea.MouseLeft}); req.Kind != DocTabNone {
			apply(t, d, req)
		}
	}
	// Over the near half of the longer tab nothing moves, at its far end the tabs change once and stay.
	move(b.X + 1)
	if got := docIDs(d.tabs); got != "a b c" {
		t.Fatalf("moved early: %s", got)
	}
	for range 3 {
		move(b.X + b.Width - 1)
		if got := docIDs(d.tabs); got != "b a c" {
			t.Fatalf("after the drag: %s", got)
		}
	}
	move(a.X)
	if got := docIDs(d.tabs); got != "a b c" {
		t.Fatalf("after the way back: %s", got)
	}
	m, _ = find("a")
	d.Drag(m, tea.MouseReleaseMsg{})
	move(b.X + b.Width - 1)
	if got := docIDs(d.tabs); got != "a b c" {
		t.Errorf("moved after the release: %s", got)
	}
	// The close sign holds no tab.
	m, a = find("a")
	d.Drag(m, tea.MouseClickMsg{X: a.X + a.Width - 1, Button: tea.MouseLeft})
	move(b.X + b.Width - 1)
	if got := docIDs(d.tabs); got != "a b c" {
		t.Errorf("moved by the close sign: %s", got)
	}
}

func TestDocTabsChoice(t *testing.T) {
	d := newDocTabs(t, i18n.English, manyDocs(40), "d20")
	if _, ok := d.Update(docAllKey, InputText); !ok || !d.ChoiceOpen() {
		t.Fatal("the key did not open the choice")
	}
	for _, r := range "bed-07" {
		d.Update(typed(r), InputText)
	}
	// The buttons and their keys act on the marked tab and leave the choice open with its filter.
	if got, _ := d.Update(docCloseKey, InputText); got != (DocTabRequest{Kind: DocTabClose, ID: "d7"}) {
		t.Errorf("close: %+v", got)
	}
	_, targets, _ := d.Overlay(looks(t)["noneascii"], sampleScreen(100, 24), 100, 24, pathNavRoom(100, 24))
	i := slices.IndexFunc(targets, func(tg Target) bool { return tg.Action == "doc.left" })
	if i < 0 {
		t.Fatal("no button moves the tab")
	}
	if got, ok := d.Click(clickOn(t, targets, targets[i].Rect.X, targets[i].Rect.Y)); !ok || got != (DocTabRequest{Kind: DocTabMove, ID: "d7", To: 5}) {
		t.Errorf("button: %+v, %v", got, ok)
	}
	if got, _ := d.Update(press("enter"), InputText); got != (DocTabRequest{Kind: DocTabOpen, ID: "d7"}) || d.ChoiceOpen() {
		t.Errorf("enter: %+v, open %v", got, d.ChoiceOpen())
	}

	d.OpenChoice()
	d.Update(typed('x'), InputText)
	if d.Update(press("esc"), InputText); !d.ChoiceOpen() {
		t.Error("back with a filter closed the choice")
	}
	if d.Update(press("esc"), InputText); d.ChoiceOpen() {
		t.Error("back did not close the choice")
	}
	d.OpenChoice()
	if _, ok := d.Click(MouseResult{Handled: true, Zone: ZoneOutside}); !ok || d.ChoiceOpen() {
		t.Error("a click outside did not close the choice")
	}

	// The mark stays in place when its tab is closed, so several can be closed in a row.
	d.OpenChoice()
	for _, want := range []DocTabID{"d20", "d21", "d22"} {
		got, _ := d.Update(docCloseKey, InputText)
		if got.ID != want || got.Kind != DocTabClose {
			t.Fatalf("close %+v, want %s", got, want)
		}
		apply(t, d, got)
	}
}

// In the choice a click marks, so a button can act on the tab, and a double click opens.
func TestDocTabsChoiceClicks(t *testing.T) {
	d := newDocTabs(t, i18n.English, manyDocs(5), "d1")
	d.OpenChoice()
	row := MouseResult{Handled: true, Zone: ZoneRows, Action: "enter", Item: string(docItem("d4"))}
	for range 2 {
		if got, ok := d.Click(row); got != (DocTabRequest{}) || !ok || !d.ChoiceOpen() {
			t.Errorf("single click: %+v, %v", got, ok)
		}
	}
	row.Double = true
	if got, _ := d.Click(row); got != (DocTabRequest{Kind: DocTabOpen, ID: "d4"}) || d.ChoiceOpen() {
		t.Errorf("double click: %+v", got)
	}
}

func TestDocTabsTellEqualTitlesApart(t *testing.T) {
	tab := func(id, origin string, path ...string) DocTab {
		return DocTab{ID: DocTabID(id), Title: "conf", Path: path, Origin: origin}
	}
	for _, tt := range []struct {
		name string
		tabs []DocTab
		want []string // hint, and the origin behind "@" where only it tells the tabs apart
	}{
		{"one", []DocTab{tab("1", "shed", "etc")}, []string{""}},
		{"last folder", []DocTab{tab("1", "", "etc", "a"), tab("2", "", "etc", "b")}, []string{"a", "b"}},
		{"upper folder", []DocTab{tab("1", "", "a", "etc"), tab("2", "", "b", "etc"), tab("3", "", "b", "srv")}, []string{"a/…", "b/…", "srv"}},
		{"root", []DocTab{tab("1", ""), tab("2", "", "etc")}, []string{"/", "etc"}},
		{"one path ends the other", []DocTab{tab("1", "", "etc"), tab("2", "", "old", "etc")}, []string{"etc", "old/…"}},
		{"origin", []DocTab{tab("1", "shed", "etc"), tab("2", "barn", "etc")}, []string{"@shed", "@barn"}},
		{"origin and path", []DocTab{tab("1", "shed", "etc"), tab("2", "barn", "etc"), tab("3", "barn", "srv")}, []string{"etc@shed", "etc@barn", "srv"}},
		{"the first folder is not enough", []DocTab{tab("1", "", "x", "z"), tab("2", "", "y", "z"), tab("3", "", "x", "w", "z"), tab("4", "", "y", "w", "z")},
			[]string{"x/z", "y/z", "x/w/z", "y/w/z"}},
	} {
		for i, l := range docLabels(tt.tabs) {
			got := l.hint
			if l.needOrigin {
				got += "@" + l.origin
			}
			if got != tt.want[i] {
				t.Errorf("%s: tab %d: %q, want %q", tt.name, i+1, got, tt.want[i])
			}
		}
	}
	// What tells the tabs apart stays in the narrowest step.
	d := newDocTabs(t, i18n.English, []DocTab{tab("1", "shed", "etc"), tab("2", "barn", "etc")}, "1")
	if line, _ := d.View(looks(t)["noneascii"], 44, false); !strings.Contains(line, "shed") || !strings.Contains(line, "barn") {
		t.Errorf("line %q", line)
	}
}

// No text of a tab reaches the terminal unescaped, on the line or in the choice.
func TestDocTabsEscapeTheirTexts(t *testing.T) {
	evil := "a\x1b]0;x\x07\n‮b"
	tabs := []DocTab{{ID: DocTabID(evil), Title: evil, Path: []string{evil, "x"}, Origin: evil, Icon: evil}, {ID: "2", Title: evil, Path: []string{"y"}}}
	d := newDocTabs(t, i18n.English, tabs, DocTabID(evil))
	line, _ := d.View(looks(t)["noneascii"], 200, false)
	d.OpenChoice()
	view, _ := d.ChoiceView(looks(t)["noneascii"], 200, 10)
	for _, out := range []string{line, strings.ReplaceAll(view, "\n", "")} {
		if strings.ContainsAny(out, "\x1b\x07\n‮") {
			t.Errorf("unescaped: %q", out)
		}
	}
	if got, _ := d.Act("doc.close"); got.ID != DocTabID(evil) {
		t.Errorf("the choice lost the ID: %+v", got)
	}
}

func TestDocTabsSetRejects(t *testing.T) {
	d := newDocTabs(t, i18n.English, manyDocs(2), "d2")
	for name, tabs := range map[string][]DocTab{"no ID": {{Title: "a"}}, "twice": {{ID: "a"}, {ID: "a"}}} {
		if err := d.Set(tabs, "a"); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if d.Active() != "d2" || len(d.tabs) != 2 {
		t.Error("a refused Set changed the tabs")
	}
	if err := d.Set(nil, ""); err != nil {
		t.Fatal(err)
	}
	line, _ := d.View(looks(t)["noneascii"], 30, false)
	if strings.TrimSpace(line) != "No tab is open." {
		t.Errorf("empty line %q", line)
	}
	if got, ok := d.Act("doc.close"); got != (DocTabRequest{}) || !ok {
		t.Errorf("close without tabs: %+v", got)
	}
}

func TestNewDocTabsRejects(t *testing.T) {
	keys := docKeymap(t)
	text := newTranslator(t, i18n.English, frameCatalogs(), keys)
	for name, change := range map[string]func(*DocTabsKeys){
		"unknown key":     func(k *DocTabsKeys) { k.Close = "nonesuch" },
		"missing key":     func(k *DocTabsKeys) { k.Choose = "" },
		"same key twice":  func(k *DocTabsKeys) { k.Next = k.Prev },
		"key of the list": func(k *DocTabsKeys) { k.MoveLeft = "left" },
		"unknown choice":  func(k *DocTabsKeys) { k.Choice.Enter = "nonesuch" },
	} {
		k := sampleDocTabsKeys()
		change(&k)
		if _, err := NewDocTabs(k, keys, text); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// In the frame the line takes the place of the tab line, and stands directly over the rule in the other forms
// but the sidebar, where it stands beside it, over the action bar.
func TestDocTabsInTheFrame(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	for _, tt := range []struct {
		nav  NavForm
		more int // rows more than without the documents
		row  int
	}{{NavTabs, 0, 2}, {NavPathLine, 0, 1}, {NavPathHeader, 1, 1}, {NavHeaderChoice, 1, 2}, {NavSidebar, 1, 2}} {
		spec := sampleSpec(100, 14)
		spec.Nav = tt.nav
		before := f.Workspace(spec)
		spec.DocTabs, spec.Focus = newDocTabs(t, i18n.English, manyDocs(3), "d1"), ZoneDocTabs
		out, targets := f.Render(spec)
		rows := plainRows(out)
		room := f.Workspace(spec)
		if room.Y != before.Y+tt.more || !strings.HasPrefix(rowFrom(rows[room.Y], room.X), "first line") {
			t.Errorf("form %d: workspace at %d: %q", tt.nav, room.Y, rows)
		}
		rule := tt.row + 1
		if tt.nav == NavSidebar {
			rule = tt.row - 1
		}
		if !strings.HasPrefix(rowFrom(rows[tt.row], room.X), "> [bed-01") || !strings.HasPrefix(rows[rule], "---") {
			t.Errorf("form %d: row %d is %q", tt.nav, tt.row, rows[tt.row])
		}
		if !slices.ContainsFunc(targets, func(tg Target) bool { return tg.Item == docTabRef+"d1" && tg.Rect.Y == tt.row && tg.Rect.X >= room.X }) {
			t.Errorf("form %d: no target in row %d", tt.nav, tt.row)
		}
	}
	zones := []FocusZone{ZoneRows, ZoneDocTabs, ZoneTabs}
	if got := CycleZone(zones, ZoneTabs, 1); got != ZoneDocTabs {
		t.Errorf("after the areas: %s", got)
	}
	if got := StepZoneLevel(zones, ZoneDocTabs, 1); got != ZoneRows {
		t.Errorf("below the documents: %s", got)
	}
}
