package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/helptopics"
	"github.com/castrowithcee/qatlas-kit/i18n"
)

// The actions of the page behind the windows, which no window may show or run.
const actPage ActionID = "page.water"

// windowActions is the standard table with the actions the windows of the tests read and one of the page.
func windowActions() []Action {
	act := func(id ActionID, level KeyLevel, help TextID, keys ...string) Action {
		return Action{ID: id, Level: level, DefaultKeys: keys, Help: help}
	}
	return append(append(StandardActions(), LogViewActions()...),
		act("up", LevelMove, TextKeyUp, "up"), act("down", LevelMove, TextKeyDown, "down"),
		act("left", LevelMove, TextKeyLeft, "left"), act("right", LevelMove, TextKeyRight, "right"),
		act("pageup", LevelMove, TextKeyPageUp, "pgup"), act("pagedown", LevelMove, TextKeyPageDown, "pgdown"),
		act("first", LevelMove, TextKeyFirst, "home"), act("last", LevelMove, TextKeyLast, "end"),
		act("next", LevelMove, TextKeyNext, "tab"), act("prev", LevelMove, TextKeyPrevious, "shift+tab"),
		act("enter", LevelMove, TextKeyEnter, "enter"), act("toggle", LevelMove, TextKeyToggle, "space"),
		act("yes", LevelConfirm, TextKeyYes, "y"), act("no", LevelConfirm, TextKeyNo, "n"),
		act("keep", LevelConfirm, TextKeyNo, "k"), act("why", LevelConfirm, TextKeyInfo, "?"),
		act("close.tab", LevelCtrl, TextDocTabsClose, "f7"), act("move.left", LevelCtrl, TextDocTabsMoveLeft, "shift+pgup"),
		act("move.right", LevelCtrl, TextDocTabsMoveRight, "shift+pgdown"), act("choose.tab", LevelCtrl, TextDocTabsAll, "f6"),
		act("link", LevelCtrl, TextInfoOpenLink, "f8"),
		act(actPage, LevelLetter, "w.water", "g"))
}

func windowCatalogs() i18n.Catalogs[TextID] {
	return i18n.Catalogs[TextID]{i18n.English: {"w.water": "water", "w.title": "Plant", "w.name": "name", "w.kind": "kind",
		"w.a": "herb", "w.b": "tree", "w.c": "fern", "w.empty": "none"}}
}

// windowApp is an application around a stack: it counts what reaches its page and logs what it is told.
type windowApp struct {
	t       *testing.T
	stack   *WindowStack
	keys    *Keymap
	text    Translator
	frame   *Frame
	spec    FrameSpec
	mouse   *MouseMap
	clicks  *Clicks
	view    string
	log     []string
	screens []string
	behind  int
	quits   int
}

func newWindowApp(t *testing.T, width, height int) *windowApp {
	t.Helper()
	keys, err := NewKeymap(windowActions(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	cat := windowCatalogs()
	for id, text := range frameCatalogs()[i18n.English] {
		cat[i18n.English][id] = text
	}
	a := &windowApp{t: t, keys: keys, text: newTranslator(t, i18n.English, cat, keys)}
	a.frame = NewFrame(keys, a.text)
	a.spec = FrameSpec{Width: width, Height: height, Product: "example", Areas: sampleAreas(), ActiveArea: "settings", ActiveTab: "general",
		Workspace: "page", Footer: []Hint{{Action: actPage, Label: "w.water", Kind: HintAlways}}, Input: InputNavigation}
	a.stack, err = NewWindowStack(a.stackSpec(), keys, a.text)
	if err != nil {
		t.Fatal(err)
	}
	a.draw()
	return a
}

func windowOverviewKeys() ActionOverviewKeys {
	return ActionOverviewKeys{Up: "up", Down: "down", PageUp: "pageup", PageDown: "pagedown", First: "first", Last: "last",
		Enter: "enter", Search: ActionSearch, Back: ActionBack, Overview: ActionActions}
}

func (a *windowApp) stackSpec() WindowStackSpec {
	return WindowStackSpec{ForceQuit: ActionForceQuit, OnForceQuit: func() tea.Cmd { a.quits++; return nil },
		Back: ActionBack, Help: ActionHelp, NewHelp: a.help, Overview: windowOverviewKeys(), OverviewCloseOutside: true}
}

func (a *windowApp) help(screens ...string) *Help {
	a.screens = screens
	h, err := NewHelp(HelpSpec{Topics: []helptopics.Topic{{Name: "start", Text: strings.Repeat("Water in the morning.\n", 60)}},
		CloseOutside: true, Keys: HelpKeys{Left: "left", Right: "right", Up: "up", Down: "down", PageUp: "pageup",
			PageDown: "pagedown", First: "first", Last: "last", Back: ActionBack, Help: ActionHelp}}, a.keys, a.text)
	if err != nil {
		a.t.Fatal(err)
	}
	return h
}

func (a *windowApp) draw() {
	var targets []Target
	a.view, targets = a.stack.Draw(looks(a.t)["noneascii"], a.frame, a.spec)
	a.mouse = NewMouseMap(targets, true, a.clicks)
}

func (a *windowApp) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		if _, ok := a.stack.Update(msg, a.mouse); !ok {
			a.behind++
		}
		a.draw()
	}
}

func (a *windowApp) press(names ...string) {
	for _, n := range names {
		a.send(windowKey(n))
	}
}

func windowKey(name string) tea.KeyPressMsg {
	switch name {
	case "f4":
		return f4Key
	case "f7":
		return tea.KeyPressMsg{Code: tea.KeyF7}
	case "f9":
		return pressF9
	}
	return keyOf(name)
}

// clickOn clicks the target of an action without an item, as the key line and the action bar draw it.
func (a *windowApp) clickOn(id ActionID) {
	a.t.Helper()
	for _, tg := range slices.Backward(a.mouse.targets) {
		if tg.Action == id && (tg.Item == "" || strings.HasPrefix(tg.Item, formButtonRef)) {
			a.send(click(tg.Rect.X, tg.Rect.Y))
			return
		}
	}
	a.t.Fatalf("no target of %q in\n%s", id, ansi.Strip(a.view))
}

func (a *windowApp) part() Modal {
	if w := a.stack.top(); w != nil {
		return w.part
	}
	return nil
}

func (a *windowApp) overview() *ActionOverview {
	a.t.Helper()
	o, ok := a.part().(*overviewWindow)
	if !ok {
		a.t.Fatalf("%T is on top, want the overview", a.part())
	}
	return o.ActionOverview
}

// choose runs the row of id in the open overview with the enter key.
func (a *windowApp) choose(id ActionID) {
	a.t.Helper()
	at := slices.Index(rowActions(a.overview()), id)
	if at < 0 {
		a.t.Fatalf("no row %q in %v", id, rowActions(a.overview()))
	}
	a.press("home")
	for range at {
		a.press("down")
	}
	a.press("enter")
}

func (a *windowApp) answer(name string) func(ActionID) (tea.Cmd, bool) {
	return func(act ActionID) (tea.Cmd, bool) {
		a.log = append(a.log, name+" "+string(act))
		return nil, true
	}
}

func windowListKeys() ListKeys {
	return ListKeys{Up: "up", Down: "down", PageUp: "pageup", PageDown: "pagedown", First: "first", Last: "last", Left: "left",
		Right: "right", Enter: "enter", Back: ActionBack}
}

func windowFormKeys() FormKeys {
	return FormKeys{Up: "up", Down: "down", Next: "next", Prev: "prev", PageUp: "pageup", PageDown: "pagedown", Left: "left",
		Right: "right", First: "first", Last: "last", Enter: "enter", Toggle: "toggle", Save: ActionSave, Back: ActionBack, Info: ActionInfo}
}

func (a *windowApp) newDialog(edit func(*DialogSpec)) *Dialog {
	a.t.Helper()
	spec := DialogSpec{Title: "w.title", Question: "Water it?", Consequence: "The pump runs.",
		Answers: []Answer{{Action: "yes", Label: TextKeyYes}, {Action: "no", Label: TextKeyNo}}, Default: "no", CloseOutside: "no",
		Keys: DialogKeys{Enter: "enter", Up: "up", Down: "down"}}
	for i := range 40 {
		spec.Details = append(spec.Details, DialogLine{Text: fmt.Sprintf("bed %d", i)})
	}
	if edit != nil {
		edit(&spec)
	}
	d, err := NewDialog(spec, a.keys, a.text)
	if err != nil {
		a.t.Fatal(err)
	}
	return d
}

func inputDialog(s *DialogSpec) {
	s.Input, s.Details, s.Consequence = &DialogInput{Value: "basil"}, nil, ""
	s.Answers = []Answer{{Action: "enter", Label: TextKeySave}, {Action: ActionBack, Label: TextKeyBack}}
	s.Default, s.CloseOutside = "enter", ActionBack
}

func (a *windowApp) newForm(edit func(*FormSpec)) *Form {
	a.t.Helper()
	spec := FormSpec{Title: "w.title", Keys: windowFormKeys(), CloseOutside: true, Fields: []FormField{
		{ID: "name", Kind: FieldText, Label: "w.name", Value: FormValue{Text: "basil"}},
		{ID: "kind", Kind: FieldChoice, Label: "w.kind", Choices: []Choice{{ID: "a", Label: "w.a"}, {ID: "b", Label: "w.b"}, {ID: "c", Label: "w.c"}}}}}
	if edit != nil {
		edit(&spec)
	}
	f, err := NewForm(spec, a.keys, a.text)
	if err != nil {
		a.t.Fatal(err)
	}
	return f
}

// formState is all a person could lose in a form.
func formState(f *Form) string {
	return fmt.Sprint(f.Values(), f.focus, f.btn, f.open, f.pick, f.fields[0].line.cursor, f.seen.top)
}

// windowKind is one kind of window, what a test does to it and the state it must keep.
type windowKind struct {
	name string
	open func(a *windowApp) (state func() string)
	// key is a key that changes the state or answers want; closer is the action whose key line click closes.
	key, want string
	closer    ActionID
	// typed says that the window takes text, so a paste reaches it.
	typed bool
	// back is the answer to the back key and to a click beside the window, empty where it closes without one.
	back string
}

func windowKinds() []windowKind {
	return []windowKind{
		{name: "question", key: "y", want: "question yes", closer: "no", back: "question back", open: func(a *windowApp) func() string {
			d := a.newDialog(nil)
			a.stack.Open(d, a.answer("question"))
			return func() string { return fmt.Sprint(d.scroll.offset) }
		}},
		{name: "input", key: "x", closer: ActionBack, typed: true, back: "input back", open: func(a *windowApp) func() string {
			d := a.newDialog(inputDialog)
			a.stack.Open(d, a.answer("input"))
			return d.Value
		}},
		{name: "form", key: "x", typed: true, back: "form back", open: func(a *windowApp) func() string {
			f := a.newForm(nil)
			a.stack.Open(f, a.answer("form"))
			return func() string { return formState(f) }
		}},
		{name: "explanation", key: "c", want: "explanation copy", closer: ActionBack, back: "explanation back", open: func(a *windowApp) func() string {
			e, err := NewExplanation(ExplanationSpec{Item: ExplanationItem{Title: "Bed", Body: strings.Repeat("Soil.\n", 60)}, CloseOutside: true,
				Keys: ExplanationKeys{Back: ActionBack, Info: ActionInfo, Copy: ActionCopy, Up: "up", Down: "down"}}, a.keys, a.text)
			if err != nil {
				a.t.Fatal(err)
			}
			a.stack.Open(e, a.answer("explanation"))
			return func() string { return fmt.Sprint(e.scroll.offset) }
		}},
		{name: "path", key: "down", closer: ActionBack, open: func(a *windowApp) func() string {
			k := windowListKeys()
			p, err := NewPathNav(PathNavKeys{Up: k.Up, Down: k.Down, PageUp: k.PageUp, PageDown: k.PageDown, First: k.First, Last: k.Last,
				Left: k.Left, Right: k.Right, Enter: k.Enter, Back: k.Back, CloseOutside: true}, a.keys, a.text)
			if err != nil {
				a.t.Fatal(err)
			}
			p.OpenAreas(a.spec)
			p.Wheel(-5)
			a.stack.OpenPathNav(p, func(c PathChoice) tea.Cmd { a.log = append(a.log, "path "+string(c.Area)); return nil })
			return func() string {
				if !p.Open() {
					return "closed"
				}
				return fmt.Sprint(p.list.cursor)
			}
		}},
		{name: "command", key: "e", closer: ActionBack, typed: true, open: func(a *windowApp) func() string {
			c, err := NewCommandLine(CommandLineSpec{CloseOutside: true, Keys: CommandLineKeys{Up: "up", Down: "down", Next: "next", Prev: "prev",
				Enter: "enter", Back: ActionBack}, Commands: []Command{{Name: "reload", Description: "w.water", Action: ActionReload, Available: Always},
				{Name: "edit", Description: "w.water", Action: ActionEdit, Available: Always}}}, a.keys, a.text)
			if err != nil {
				a.t.Fatal(err)
			}
			a.stack.OpenCommandLine(c, func(c Command) tea.Cmd { a.log = append(a.log, "command "+string(c.Action)); return nil })
			return func() string { return fmt.Sprint(c.Query(), c.cursor) }
		}},
		{name: "list", key: "down", closer: ActionBack, typed: true, back: "list a back", open: func(a *windowApp) func() string {
			l := a.newList()
			a.stack.OpenList(l, func(row ItemID, act ActionID) (tea.Cmd, bool) {
				a.log = append(a.log, "list "+string(row)+" "+string(act))
				return nil, true
			})
			return func() string { return fmt.Sprint(l.Query(), l.cursor) }
		}},
		{name: "documents", key: "down", closer: ActionBack, typed: true, open: func(a *windowApp) func() string {
			d := a.newDocs()
			d.OpenChoice()
			a.stack.OpenDocTabs(d, func(r DocTabRequest) tea.Cmd {
				a.log = append(a.log, fmt.Sprint("documents ", r.Kind, r.ID))
				return nil
			})
			return func() string {
				if !d.ChoiceOpen() {
					return "closed"
				}
				return fmt.Sprint(d.list.Query(), d.list.cursor)
			}
		}},
		{name: "log filter", key: "space", closer: ActionBack, open: func(a *windowApp) func() string {
			l := a.newLog()
			l.Act(ActionLogFilter)
			a.stack.OpenLogFilter(l, func(f LogFilter) tea.Cmd { a.log = append(a.log, fmt.Sprint("log ", f.Kind, f.Count)); return nil })
			return func() string {
				if !l.FilterOpen() {
					return "closed"
				}
				return formState(l.fm.form)
			}
		}},
		{name: "filter bar", key: "right", closer: ActionBack, open: func(a *windowApp) func() string {
			b := a.newFilterBar()
			a.stack.OpenFilterBar(b, func(f []FilterField, pressed ActionID) tea.Cmd {
				a.log = append(a.log, fmt.Sprint("filter ", len(f), pressed))
				return nil
			})
			return func() string {
				if !b.Open() {
					return "closed"
				}
				return fmt.Sprint(b.draft, b.mfocus)
			}
		}},
	}
}

func (a *windowApp) newFilterBar() *FilterBar {
	a.t.Helper()
	b, err := NewFilterBar(FilterBarSpec{Keys: FilterBarKeys{Left: "left", Right: "right", Next: "next", Prev: "prev", Up: "up", Down: "down",
		Enter: "enter", Back: ActionBack}, Fields: []FilterField{
		{ID: "kind", Label: "w.kind", Options: []Choice{{ID: "a", Label: "w.a"}, {ID: "b", Label: "w.b"}}},
		{ID: "name", Label: "w.name", Options: []Choice{{ID: "a", Label: "w.a"}, {ID: "b", Label: "w.b"}}},
		{ID: "plant", Label: "w.title", Action: "choose.tab"}}}, a.keys, a.text)
	if err != nil {
		a.t.Fatal(err)
	}
	b.View(looks(a.t)["noneascii"], 10) // a bar this narrow has the button that opens the modal
	b.Focus(false)
	b.Update(press("enter"))
	if !b.modal {
		a.t.Fatal("the modal is closed")
	}
	return b
}

func (a *windowApp) newList() *List {
	a.t.Helper()
	l, err := NewList(ListSpec{Columns: []Column{{Title: "w.name"}}, Keys: windowListKeys(), Search: SearchAsTyped, Empty: "w.empty", CloseOutside: true,
		Buttons: []FormButton{{Action: "enter", Label: TextKeyChoose}, {Action: ActionSave, Label: TextKeySave}},
		Extra:   []Hint{{Action: ActionHelpF9, Label: TextKeyHelp}, {Action: "link", Label: TextInfoOpenLink}}}, a.keys, a.text)
	if err == nil {
		err = l.SetItems([]ListItem{{ID: "a", Cells: []string{"axe"}}, {ID: "b", Cells: []string{"axle"}}, {ID: "c", Cells: []string{"axon"}}})
	}
	if err != nil {
		a.t.Fatal(err)
	}
	return l
}

func (a *windowApp) newDocs() *DocTabs {
	a.t.Helper()
	d, err := NewDocTabs(DocTabsKeys{Prev: "prev", Next: "next", MoveLeft: "move.left", MoveRight: "move.right", Close: "close.tab", Choose: "choose.tab",
		Choice: windowListKeys(), CloseOutside: true}, a.keys, a.text)
	if err == nil {
		err = d.Set([]DocTab{{ID: "one", Title: "one.txt"}, {ID: "two", Title: "two.txt"}, {ID: "three", Title: "three.txt"}}, "one")
	}
	if err != nil {
		a.t.Fatal(err)
	}
	return d
}

func (a *windowApp) newLog() *LogView {
	a.t.Helper()
	l, err := NewLogView(LogViewSpec{Keys: LogViewKeys{Up: "up", Down: "down", PageUp: "pageup", PageDown: "pagedown", First: "first", Last: "last",
		Search: ActionSearch, Enter: "enter", Back: ActionBack, Follow: ActionLogFollow, NextMatch: ActionLogNextMatch, PrevMatch: ActionLogPrevMatch,
		Wrap: ActionLogWrap, Timestamps: ActionLogTimestamps, Filter: ActionLogFilter, FilterForm: windowFormKeys()}, Now: modalClock().now}, a.keys, a.text)
	if err != nil {
		a.t.Fatal(err)
	}
	return l
}

// windowSizes are a common terminal, where every window stands over the screen, and the smallest the tests
// draw in, where they stand in the workspace.
var windowSizes = map[string][2]int{"wide": {100, 30}, "smallest": {34, 10}}

// eachWindow runs check for every kind in every size on a fresh window.
func eachWindow(t *testing.T, check func(t *testing.T, a *windowApp, k windowKind, state func() string)) {
	for size, wh := range windowSizes {
		for _, k := range windowKinds() {
			t.Run(size+"/"+k.name, func(t *testing.T) {
				a := newWindowApp(t, wh[0], wh[1])
				state := k.open(a)
				a.draw()
				check(t, a, k, state)
				if a.behind != 0 {
					t.Errorf("%d inputs reached the page behind", a.behind)
				}
			})
		}
	}
}

func (a *windowApp) wantLog(t *testing.T, want ...string) {
	t.Helper()
	want = slices.DeleteFunc(want, func(s string) bool { return s == "" })
	if !slices.Equal(a.log, want) {
		t.Errorf("answers %q, want %q", a.log, want)
	}
}

func TestEveryWindowTakesItsKeys(t *testing.T) {
	eachWindow(t, func(t *testing.T, a *windowApp, k windowKind, state func() string) {
		before := state()
		// A key of the page, which no window reads where it takes no text.
		if !k.typed {
			a.press("g")
			if state() != before || !a.stack.Active() {
				t.Error("a key of the page acted on the window")
			}
		}
		a.press(k.key)
		a.wantLog(t, k.want)
		if k.want == "" && state() == before {
			t.Error("the key changed nothing")
		}
	})
}

func TestBackClosesEveryWindowByKeyAndByClick(t *testing.T) {
	eachWindow(t, func(t *testing.T, a *windowApp, k windowKind, _ func() string) {
		a.press("esc")
		a.wantLog(t, k.back)
		if a.stack.Active() {
			t.Fatal("the back key left the window open")
		}
	})
	eachWindow(t, func(t *testing.T, a *windowApp, k windowKind, _ func() string) {
		if k.closer == "" || !slices.ContainsFunc(a.mouse.targets, func(tg Target) bool { return tg.Action == k.closer }) {
			return // a form names no back key, and a short footer leaves out that of a list
		}
		a.clickOn(k.closer)
		if a.stack.Active() {
			t.Errorf("a click on %q left the window open", k.closer)
		}
	})
}

func TestEveryWindowTakesTheWheel(t *testing.T) {
	eachWindow(t, func(t *testing.T, a *windowApp, k windowKind, state func() string) {
		before := state()
		a.send(tea.MouseWheelMsg{X: a.spec.Width / 2, Y: a.spec.Height / 2, Button: tea.MouseWheelDown})
		// Where everything is in sight a notch changes nothing.
		fits := []string{"input", "path", "command", "list", "documents", "log filter", "filter bar"}
		if changed, want := state() != before, !slices.Contains(fits, k.name) && (k.name != "form" || a.spec.Width <= 50); changed != want {
			t.Errorf("a notch changed the window: %v, want %v", changed, want)
		}
		a.wantLog(t)
	})
}

// A dialog scrolls under a notch over it alone, as Dialog.Wheel asks; the others take it anywhere.
func TestADialogTakesTheWheelOnlyOverItself(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	d := a.newDialog(nil)
	a.stack.Open(d, nil)
	a.draw()
	a.send(tea.MouseWheelMsg{X: 0, Y: 0, Button: tea.MouseWheelDown})
	if d.scroll.offset != 0 {
		t.Error("a notch beside the dialog scrolled it")
	}
}

func TestAPasteReachesOnlyTheWindow(t *testing.T) {
	eachWindow(t, func(t *testing.T, a *windowApp, k windowKind, state func() string) {
		before := state()
		a.send(tea.PasteMsg{Content: "ax"})
		if changed := state() != before; changed != k.typed {
			t.Errorf("the paste changed the window: %v, want %v", changed, k.typed)
		}
		a.wantLog(t)
	})
}

func TestAClickBesideEveryWindow(t *testing.T) {
	eachWindow(t, func(t *testing.T, a *windowApp, k windowKind, state func() string) {
		before := state()
		over := slices.ContainsFunc(a.mouse.targets, func(tg Target) bool { return tg.Zone == ZoneOutside })
		if want := a.spec.Width > 50 && k.name != "log filter" && k.name != "filter bar"; want != over && k.name != "explanation" {
			t.Errorf("the screen around it is a target: %v, want %v", over, want)
		}
		// The header and the tabs lie behind the window, in both sizes.
		for x := range a.spec.Width {
			a.send(click(x, 0))
			if !a.stack.Active() {
				break
			}
		}
		if !over {
			a.wantLog(t)
			if state() != before || !a.stack.Active() {
				t.Error("a click on the header acted")
			}
			return
		}
		want := k.back
		if k.name == "question" {
			want = "question no"
		}
		a.wantLog(t, want)
		if a.stack.Active() {
			t.Error("a click beside the window left it open")
		}
	})
}

func TestAClickBesideAWindowWithoutTheOptionDoesNothing(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	a.stack.Open(a.newForm(func(s *FormSpec) { s.CloseOutside = false }), a.answer("form"))
	a.stack.Open(a.newDialog(func(s *DialogSpec) { s.CloseOutside = "" }), a.answer("question"))
	a.draw()
	a.send(click(0, 0), click(50, 29))
	a.wantLog(t)
	if a.behind != 0 || len(a.stack.windows) != 2 {
		t.Errorf("%d reached the page, %d windows are open", a.behind, len(a.stack.windows))
	}
}

func TestForceQuitIsReportedOverEveryWindow(t *testing.T) {
	eachWindow(t, func(t *testing.T, a *windowApp, _ windowKind, state func() string) {
		before := state()
		want := 1
		if a.stack.top().input() == InputText {
			want = 0 // nothing quits where text is typed
		}
		a.press("ctrl+c")
		if a.quits != want {
			t.Fatalf("reported %d times over the window, want %d", a.quits, want)
		}
		a.press("f9", "ctrl+c", "esc", "f4", "ctrl+c", "/", "ctrl+c")
		if a.quits != want+2 {
			t.Errorf("reported %d times, want %d: not while the search is typed", a.quits, want+2)
		}
		a.press("esc", "ctrl+c")
		if a.quits != want+3 {
			t.Errorf("reported %d times, want %d once the search is left", a.quits, want+3)
		}
		a.press("esc")
		a.wantLog(t)
		if state() != before || !a.stack.Active() {
			t.Error("the window is not what it was")
		}
	})
}

func TestHelpAndOverviewStandOverEveryWindow(t *testing.T) {
	for _, open := range []string{"f9", "f4"} {
		for _, shut := range []string{open, "esc", "outside"} {
			t.Run(open+" "+shut, func(t *testing.T) {
				eachWindow(t, func(t *testing.T, a *windowApp, k windowKind, state func() string) {
					if k.want == "" {
						a.press(k.key)
					}
					before, under := state(), a.part()
					a.press(open)
					if _, help := a.part().(*Help); a.part() == under || help != (open == "f9") {
						t.Fatalf("%T is on top", a.part())
					}
					if shut == "outside" {
						if a.spec.Width < 50 {
							return
						}
						a.send(click(0, 0))
					} else {
						a.press(shut)
					}
					if a.part() != under || state() != before {
						t.Errorf("state %q, want %q with %T on top", state(), before, a.part())
					}
					a.wantLog(t)
				})
			})
		}
	}
}

// What the overview over a window shows is what the window can do, and a chosen row does what its key does.
func TestTheOverviewOverAWindowHoldsItsActionsAlone(t *testing.T) {
	want := map[string][]ActionID{
		"question":    {"yes", "no", "enter", ActionBack, "up", "down"},
		"input":       {ActionBack, "enter"},
		"form":        {ActionSave, ActionBack, "next", "prev"},
		"explanation": {ActionCopy, ActionBack, ActionInfo, "up", "down"},
		"path":        {"enter", ActionBack, "up", "down"},
		"command":     {"enter", ActionBack},
		"list":        {"enter", ActionSave, ActionBack, "link", "up", "down"},
		"documents":   {"close.tab", "move.left", "move.right", "enter", ActionBack, "up", "down"},
		"log filter":  {ActionSave, ActionBack, "enter", "toggle", "next", "prev"},
		"filter bar":  {"enter", ActionBack, "up", "down", "left", "right"},
	}
	eachWindow(t, func(t *testing.T, a *windowApp, k windowKind, _ func() string) {
		a.press("f4")
		if got := rowActions(a.overview()); !slices.Equal(got, append(want[k.name], ActionHelp)) {
			t.Errorf("rows %v, want %v and the help", got, want[k.name])
		}
		a.press("g") // the key of the page has no row
		a.overview()
		a.choose(ActionBack)
		a.wantLog(t, k.back)
		if a.stack.Active() {
			t.Errorf("back from the overview left %T open", a.part())
		}
	})
}

// For every kind and every row of its overview, the choice leads to the state and the answer of the key itself.
func TestAChosenRowActsAsItsKey(t *testing.T) {
	names := map[ActionID]string{"yes": "y", "no": "n", "enter": "enter", ActionBack: "esc", "up": "up", "down": "down", ActionSave: "ctrl+s",
		"next": "tab", "prev": "shift+tab", ActionCopy: "c", ActionInfo: "i", "close.tab": "f7", "left": "left", "right": "right"}
	for _, how := range []string{"enter", "click"} {
		for _, k := range windowKinds() {
			probe := newWindowApp(t, 100, 30)
			k.open(probe)
			probe.press("f4")
			for _, id := range rowActions(probe.overview()) {
				name, ok := names[id]
				if !ok {
					continue
				}
				t.Run(how+"/"+k.name+"/"+string(id), func(t *testing.T) {
					byKey, byRow := newWindowApp(t, 100, 30), newWindowApp(t, 100, 30)
					keyState, rowState := k.open(byKey), k.open(byRow)
					byKey.draw()
					byRow.draw()
					byKey.press(name)
					byRow.press("f4")
					if how == "enter" {
						byRow.choose(id)
					} else {
						tg := findTarget(t, byRow.mouse.targets, func(tg Target) bool { return tg.Item == keyRowRef+string(id) })
						byRow.send(click(tg.Rect.X, tg.Rect.Y))
					}
					if keyState() != rowState() || !slices.Equal(byKey.log, byRow.log) || byKey.stack.Active() != byRow.stack.Active() {
						t.Errorf("row: %q %q, key: %q %q", rowState(), byRow.log, keyState(), byKey.log)
					}
				})
			}
		}
	}
}

func TestTheHelpOfTheOverviewOpensOverTheWindow(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	f := a.newForm(nil)
	a.stack.Open(f, nil).Screen("plant/edit", "plant")
	a.stack.Open(a.newDialog(nil), nil).Screen("plant/ask")
	a.press("f4")
	a.choose(ActionHelp)
	if _, ok := a.part().(*Help); !ok || !slices.Equal(a.screens, []string{"plant/ask", "plant/edit", "plant"}) {
		t.Fatalf("%T is on top for the screens %q", a.part(), a.screens)
	}
	// The overview key in the help leads where its line to the overview does, and f9 in the overview back.
	a.press("f4")
	a.overview()
	a.press("f9")
	if _, ok := a.part().(*Help); !ok || len(a.stack.windows) != 3 {
		t.Fatalf("%T is on top of %d windows", a.part(), len(a.stack.windows))
	}
	a.press("f9")
	if len(a.stack.windows) != 2 {
		t.Errorf("%d windows are open, want the form and the dialog", len(a.stack.windows))
	}
}

// The overview of the page is the application's own window: it hands over the help action and every row.
func TestTheOverviewAndHelpOfThePage(t *testing.T) {
	for _, size := range windowSizes {
		a := newWindowApp(t, size[0], size[1])
		page := func() {
			o, err := NewActionOverview(ActionOverviewSpec{Keys: windowOverviewKeys()}, a.keys, a.text)
			if err != nil {
				t.Fatal(err)
			}
			a.log = nil
			a.stack.Open(o, a.answer("page"))
			a.draw()
		}
		for key, want := range map[string]string{"f4": "page keys", "k": "page keys", "esc": "page back", "f9": "page help", "g": "page " + string(actPage)} {
			page()
			a.press(key)
			a.wantLog(t, want)
			if a.stack.Active() {
				t.Errorf("%s left the overview open", key)
			}
		}
		page()
		a.press("/", "x")
		a.send(tea.PasteMsg{Content: "water"})
		if o := a.part().(*ActionOverview); o.query.String() != "xwater" {
			t.Errorf("the filter holds %q", o.query.String())
		}
		a.press("f9")
		a.wantLog(t, "page help")
		a.log = nil
		a.stack.Open(a.help(), a.answer("help"))
		a.press("f4")
		a.wantLog(t, "help keys")
		if a.behind != 0 {
			t.Errorf("%d inputs reached the page", a.behind)
		}
	}
}

// The stack gives the overview of the page the actions the page shows, also where the help leads to it, and leaves one
// alone that the application opens over a window or gives hints of its own.
func TestTheOverviewOfThePageHasItsBar(t *testing.T) {
	added := func(a *windowApp, spec ActionOverviewSpec) []ActionID {
		t.Helper()
		spec.Keys = windowOverviewKeys()
		o, err := NewActionOverview(spec, a.keys, a.text)
		if err != nil {
			t.Fatal(err)
		}
		a.stack.Open(o, nil)
		return slices.DeleteFunc(rowActions(o), func(id ActionID) bool { return id != "enter" && id != ActionSearch && id != ActionBack })
	}
	start := func() *windowApp {
		a := newWindowApp(t, 100, 30)
		a.spec.Bar = []BarAction{{Action: ActionSearch, Label: TextKeySearch}}
		a.spec.Footer = append(a.spec.Footer, Hint{Action: "enter", Label: "w.water"})
		a.draw()
		return a
	}
	if got := added(start(), ActionOverviewSpec{}); !slices.Equal(got, []ActionID{ActionSearch, "enter"}) {
		t.Errorf("over the page: %q", got)
	}
	a := start()
	a.stack.Open(a.help(), nil)
	if got := added(a, ActionOverviewSpec{}); !slices.Equal(got, []ActionID{ActionSearch, "enter"}) {
		t.Errorf("over the help: %q", got)
	}
	a = start()
	a.stack.Open(a.newDialog(nil), nil)
	if got := added(a, ActionOverviewSpec{}); len(got) != 0 {
		t.Errorf("over a dialog: %q", got)
	}
	if got := added(start(), ActionOverviewSpec{Hints: []Hint{{Action: ActionBack}}}); !slices.Equal(got, []ActionID{ActionBack}) {
		t.Errorf("own hints: %q", got)
	}
}

// In the workspace a window offers the help and the overview only where the stack opens them.
func TestAWindowInTheWorkspaceOffersWhatTheStackOpens(t *testing.T) {
	for _, own := range []bool{true, false} {
		a := newWindowApp(t, 34, 10)
		if !own {
			var err error
			if a.stack, err = NewWindowStack(WindowStackSpec{ForceQuit: ActionForceQuit, OnForceQuit: func() tea.Cmd { return nil }, Back: ActionBack}, a.keys, a.text); err != nil {
				t.Fatal(err)
			}
		}
		a.stack.Open(a.newDialog(nil), nil)
		a.draw()
		for _, id := range []ActionID{ActionActions, ActionHelp} {
			if got := slices.ContainsFunc(a.mouse.targets, func(tg Target) bool { return tg.Action == id }); got != own {
				t.Errorf("own %v: %q in the bar is %v:\n%s", own, id, got, ansi.Strip(a.view))
			}
		}
	}
}

func TestHelpOverAFormWithAnOpenListKeepsIt(t *testing.T) {
	for _, size := range windowSizes {
		a := newWindowApp(t, size[0], size[1])
		f := a.newForm(nil)
		a.stack.Open(f, a.answer("form"))
		a.press("x", "tab", "enter", "down")
		before := formState(f)
		if !f.Open() {
			t.Fatal("the list of values is closed")
		}
		for _, keys := range [][]string{{"f9", "down", "esc"}, {"?", "?"}, {"f4", "down", "f4"}, {"k", "esc"}} {
			a.press(keys...)
			if formState(f) != before {
				t.Fatalf("%v: %s, want %s", keys, formState(f), before)
			}
		}
		a.press("f4")
		a.choose("down")
		a.press("f4")
		a.choose("enter")
		if f.Open() || f.Values()["kind"].Choice != "c" || f.Values()["name"].Text != "basilx" {
			t.Errorf("after the choice: %s", formState(f))
		}
		a.wantLog(t)
	}
}

// Rows without a key in the key line of the form, and an action the form leaves to the application.
func TestTheOverviewOfAFormHoldsItsButtonsAndInfo(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	f := a.newForm(func(s *FormSpec) {
		s.Fields[0].More = true
		s.Buttons = []FormButton{{Action: ActionSave, Label: TextKeySave}, {Action: "link", Label: TextInfoOpenLink}, {Action: ActionDelete, Label: TextKeyDelete}}
	})
	a.stack.Open(f, func(act ActionID) (tea.Cmd, bool) { a.log = append(a.log, string(act)); return nil, false })
	a.press("f4")
	// In the text field the letters of delete and info type, so neither is on offer there.
	if got := rowActions(a.overview()); !slices.Equal(got, []ActionID{ActionSave, "link", ActionBack, "next", "prev", ActionHelp}) {
		t.Errorf("rows %v", got)
	}
	a.choose("link")
	a.press("i", "ctrl+s")
	a.wantLog(t, "link", "save")
	if f.Values()["name"].Text != "basili" {
		t.Errorf("the field holds %q", f.Values()["name"].Text)
	}
	a.log = nil
	f.Focus("kind")
	a.press("d", "i")
	a.wantLog(t, "delete")
}

func TestARowKeepsAMarkedSuggestionAndTheExtrasOfADialog(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	d := a.newDialog(func(s *DialogSpec) {
		inputDialog(s)
		s.Input = &DialogInput{Suggest: gardenSuggest}
		s.Keys.Complete = "next"
		s.Details = []DialogLine{{Text: "beds", URL: "https://garden.example/beds"}}
		s.Keys.Link = "link"
		s.Extra = []Hint{{Action: ActionHelp, Label: TextKeyHelp}, {Action: ActionReload, Label: TextKeyReload}, {Action: "choose.tab", Label: TextDocTabsAll}}
	})
	a.stack.Open(d, func(act ActionID) (tea.Cmd, bool) { a.log = append(a.log, string(act)); return nil, act == "enter" })
	a.press("down", "f4")
	a.choose("enter")
	if d.Value() != "beds/" || len(a.log) != 0 {
		t.Fatalf("enter on a marked folder gives %q and %q", d.Value(), a.log)
	}
	a.press("f4")
	a.choose("link")
	a.press("f4")
	if got := rowActions(a.overview()); slices.Contains(got, ActionReload) {
		t.Errorf("%v holds an action whose key types", got)
	}
	a.choose("choose.tab")
	a.press("f8")
	a.clickOn("link")
	a.wantLog(t, "link", "choose.tab", "link", "link")
}

// A key moved to another one acts there and no more on the old, in the window as over it.
func TestRebindingsActInTheStack(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	if err := a.keys.Bind(map[ActionID]string{ActionActionsF4: "ctrl+x", ActionHelp: "ctrl+]", ActionSave: "f3"}); err != nil {
		t.Fatal(err)
	}
	f := a.newForm(nil)
	a.stack.Open(f, a.answer("form"))
	a.press("f4", "ctrl+s", "?")
	if a.part() != Modal(f) || f.Values()["name"].Text != "basil?" {
		t.Fatalf("%T is on top, the field holds %q", a.part(), f.Values()["name"].Text)
	}
	a.press("ctrl+]")
	if _, ok := a.part().(*Help); !ok {
		t.Fatalf("%T is on top, want the help", a.part())
	}
	a.press("ctrl+]", "ctrl+x")
	a.choose(ActionSave)
	a.wantLog(t, "form save")
	a.stack.Open(a.newForm(nil), a.answer("form"))
	a.press("f3")
	a.wantLog(t, "form save", "form save")
}

// The overlay levels of a table may repeat a letter of the help or the overview: it stays the answer it names.
func TestAnAnswerKeepsTheLetterOfTheHelp(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	a.stack.Open(a.newDialog(func(s *DialogSpec) {
		s.Answers = []Answer{{Action: "keep", Label: TextKeyNo}, {Action: "why", Label: TextKeyInfo}}
		s.Default, s.CloseOutside = "", ""
	}), func(act ActionID) (tea.Cmd, bool) { a.log = append(a.log, string(act)); return nil, act == "keep" })
	a.press("?", "k")
	a.wantLog(t, "why", "keep")

	p, err := NewPathNav(PathNavKeys{Up: "up", Down: "down", PageUp: "pageup", PageDown: "pagedown", First: "first", Last: "last",
		Left: "left", Right: "right", Enter: "enter", Back: ActionBack}, a.keys, a.text)
	if err != nil {
		t.Fatal(err)
	}
	a.spec.Areas[1].Key = "k"
	p.OpenAreas(a.spec)
	a.stack.OpenPathNav(p, func(c PathChoice) tea.Cmd { a.log = append(a.log, string(c.Area)); return nil })
	a.press("k")
	a.wantLog(t, "why", "keep", "items")
}

func TestAKeyBeingCapturedBelongsToTheForm(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	f := a.newForm(func(s *FormSpec) { s.Fields = append(s.Fields, FormField{ID: "key", Kind: FieldKey, Label: "w.name"}) })
	a.stack.Open(f, a.answer("form"))
	f.Focus("key")
	a.press("enter", "ctrl+c")
	if a.quits != 1 || !f.Capturing() {
		t.Fatalf("ctrl+c: reported %d times, capturing %v", a.quits, f.Capturing())
	}
	a.send(click(0, 0))
	a.wantLog(t)
	a.press("f9")
	if got := f.Values()["key"].Text; got != "f9" || a.part() != Modal(f) {
		t.Errorf("the field took %q with %T on top", got, a.part())
	}
}

// An answer belongs to its window, whatever it opens, and a window in the middle closes alone.
func TestAnswersStayWithTheirWindow(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	f := a.newForm(nil)
	var form *Window
	form = a.stack.Open(f, func(act ActionID) (tea.Cmd, bool) {
		a.log = append(a.log, "form "+string(act))
		if act == ActionBack && f.Changed() {
			a.stack.Open(a.newDialog(nil), func(act ActionID) (tea.Cmd, bool) {
				a.log = append(a.log, "leave "+string(act))
				if act == "yes" {
					form.Close()
				}
				return nil, true
			})
			return nil, false
		}
		return nil, act != ActionSave
	})
	a.press("x", "ctrl+s", "esc", "n")
	if a.part() != Modal(f) || f.Values()["name"].Text != "basilx" {
		t.Fatalf("after no %T is on top", a.part())
	}
	a.press("esc", "y")
	a.wantLog(t, "form save", "form back", "leave no", "form back", "leave yes")
	if a.stack.Active() {
		t.Error("a window is left")
	}
	form.Close()
	(*Window)(nil).Close()

	// done closes the window that answered, not the one its answer opened; the commands come through.
	next := a.newForm(nil)
	a.stack.Open(a.newDialog(nil), func(ActionID) (tea.Cmd, bool) {
		a.stack.Open(next, nil)
		return func() tea.Msg { return "ran" }, true
	})
	cmd, _ := a.stack.Update(press("y"), nil)
	if cmd == nil || cmd() != "ran" || a.part() != Modal(next) || len(a.stack.windows) != 1 {
		t.Errorf("%T is on top of %d windows", a.part(), len(a.stack.windows))
	}
}

// A choice that opens the same part again, such as a command that leads back to the command line, finds it open.
func TestAPartOpensAgainFromItsOwnAnswer(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	d := a.newDocs()
	p, err := NewPathNav(PathNavKeys{Up: "up", Down: "down", PageUp: "pageup", PageDown: "pagedown", First: "first", Last: "last",
		Left: "left", Right: "right", Enter: "enter", Back: ActionBack}, a.keys, a.text)
	if err != nil {
		t.Fatal(err)
	}
	var choose func(PathChoice) tea.Cmd
	choose = func(PathChoice) tea.Cmd {
		p.OpenAreas(a.spec)
		a.stack.OpenPathNav(p, choose)
		return nil
	}
	choose(PathChoice{})
	a.press("enter")
	if !p.Open() || len(a.stack.windows) != 1 {
		t.Errorf("open %v, %d windows", p.Open(), len(a.stack.windows))
	}
	// Opening a part that is open, or that has nothing open, adds no window.
	a.stack.OpenPathNav(p, nil)
	a.stack.OpenDocTabs(d, nil)
	a.stack.OpenLogFilter(a.newLog(), nil)
	if a.stack.Active(); len(a.stack.windows) != 1 {
		t.Errorf("%d windows, want 1", len(a.stack.windows))
	}
	p.Close()
	if a.stack.Active() {
		t.Error("the window outlived its overlay")
	}
}

func TestTypedAnswers(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	d := a.newDocs()
	d.OpenChoice()
	win := a.stack.OpenDocTabs(d, func(r DocTabRequest) tea.Cmd {
		a.log = append(a.log, fmt.Sprint(r.Kind, " ", r.ID, " ", r.To))
		if r.Kind == DocTabClose {
			a.stack.Open(a.newDialog(nil), nil)
		}
		return nil
	})
	a.press("down", "f7", "n", "enter")
	a.wantLog(t, "2 two 0", "1 two 0")
	if a.stack.Active() {
		t.Error("the opened tab left the choice open")
	}
	d.OpenChoice()
	win = a.stack.OpenDocTabs(d, nil)
	win.Close()
	if d.ChoiceOpen() {
		t.Error("closing the window left the choice open")
	}

	a.log = nil
	a.stack.OpenList(a.newList(), func(row ItemID, act ActionID) (tea.Cmd, bool) {
		a.log = append(a.log, string(row)+" "+string(act))
		return nil, false
	})
	a.press("a", "x", "o", "enter", "ctrl+s")
	a.press("f8")
	a.clickOn("link")
	button := findTarget(t, a.mouse.targets, func(tg Target) bool { return tg.Action == ActionSave })
	a.send(click(button.Rect.X, button.Rect.Y))
	a.press("esc", "esc")
	a.wantLog(t, "c enter", "c save", "c link", "c link", "c save", "c back")

	l := a.newLog()
	l.Act(ActionLogFilter)
	a.stack.OpenLogFilter(l, func(f LogFilter) tea.Cmd { a.log = []string{fmt.Sprint(f.Kind, f.Count)}; return nil })
	a.press("space", "down", "enter", "tab")
	a.send(tea.PasteMsg{Content: "2"}) // a text field of the choice takes a paste as that of any form
	a.press("enter")
	a.wantLog(t, fmt.Sprint(LogFilterLast, 12))
	if _, again := l.TakeFilterChange(); again || l.FilterOpen() {
		t.Error("the change is reported twice or the choice is open")
	}
	// Enter in the key line is that of the focused button, here discard.
	l.Act(ActionLogFilter)
	a.log = nil
	a.stack.OpenLogFilter(l, func(LogFilter) tea.Cmd { a.log = append(a.log, "changed"); return nil })
	a.press("right", "shift+tab", "f4")
	a.choose("enter")
	a.wantLog(t)
	if l.FilterOpen() {
		t.Error("discard left the choice open")
	}
}

// The changed fields and the pressed action come together, once, and a modal closed without a change answers nothing.
func TestTheFilterBarAnswersWithItsChanges(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	open := func() *FilterBar {
		b := a.newFilterBar()
		a.log = nil
		a.stack.OpenFilterBar(b, func(f []FilterField, pressed ActionID) tea.Cmd {
			for _, f := range f {
				a.log = append(a.log, string(f.ID)+" "+string(f.Selected))
			}
			a.log = append(a.log, "action "+string(pressed))
			return nil
		})
		a.draw()
		return b
	}
	open()
	a.press("right", "enter")
	a.wantLog(t, "kind b", "action ")
	b := open()
	a.press("right", "down", "down", "enter")
	a.wantLog(t, "kind b", "action choose.tab")
	if _, again := b.TakeAction(); again {
		t.Error("the action is reported twice")
	}
	b = open()
	a.press("right", "esc")
	a.wantLog(t)
	if b.Value("kind") != "a" || a.stack.Active() {
		t.Errorf("after discard: value %q, window open %v", b.Value("kind"), a.stack.Active())
	}
	open()
	a.press("enter")
	a.wantLog(t)
	open()
	a.press("right")
	a.clickOn("enter")
	a.wantLog(t, "kind b", "action ")
	win := a.stack.OpenFilterBar(a.newFilterBar(), nil)
	win.Close()
	if a.stack.Active() {
		t.Error("the window is still open")
	}
}

func TestTopNamesThePartThatWasOpened(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	if a.stack.Top() != nil {
		t.Errorf("%T on an empty stack", a.stack.Top())
	}
	d, l, b, p := a.newDialog(nil), a.newList(), a.newFilterBar(), &plainModal{}
	a.stack.Open(d, nil)
	if a.stack.Top() != d {
		t.Errorf("%T, want the dialog", a.stack.Top())
	}
	a.stack.OpenList(l, nil)
	if a.stack.Top() != l {
		t.Errorf("%T, want the list", a.stack.Top())
	}
	a.stack.OpenFilterBar(b, nil)
	if a.stack.Top() != b {
		t.Errorf("%T, want the filter bar", a.stack.Top())
	}
	a.stack.Open(p, nil)
	if a.stack.Top() != p {
		t.Errorf("%T, want the window of the application", a.stack.Top())
	}
	a.press("f4")
	if _, ok := a.stack.Top().(*ActionOverview); !ok {
		t.Errorf("%T, want the overview", a.stack.Top())
	}
}

// Where a window stands in the workspace, the action bar holds its actions and they act on it; the tabs do nothing.
func TestTheActionBarServesAWindowInTheWorkspace(t *testing.T) {
	a := newWindowApp(t, 34, 10)
	f := a.newForm(nil)
	a.stack.Open(f, a.answer("form"))
	a.draw()
	for _, tg := range a.mouse.targets {
		if tg.Area != "" || tg.Tab != "" || tg.Action == actPage {
			t.Errorf("the target %+v of the page takes a click", tg)
		}
	}
	for y := range 3 {
		for x := range a.spec.Width {
			a.send(click(x, y))
		}
	}
	a.wantLog(t)
	// The bar has the overview, which is that of the window.
	a.clickOn(ActionActionsF4)
	if rows := rowActions(a.overview()); slices.Contains(rows, actPage) || !slices.Contains(rows, ActionSave) {
		t.Errorf("rows %v", rows)
	}
	a.press("esc")
	a.clickOn(ActionSave)
	a.wantLog(t, "form save")
}

// A click belongs to the window that was drawn: one that came before the next drawing is dropped.
func TestAClickOnAnOldScreenIsDropped(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	a.stack.Open(a.newDialog(nil), a.answer("first"))
	a.draw()
	tg := findTarget(t, a.mouse.targets, func(tg Target) bool { return tg.Action == "yes" })
	a.stack.Open(a.newDialog(nil), a.answer("second"))
	if _, ok := a.stack.Update(click(tg.Rect.X, tg.Rect.Y), a.mouse); !ok {
		t.Error("the click reached the page")
	}
	a.wantLog(t)
	a.draw()
	a.send(click(tg.Rect.X, tg.Rect.Y))
	a.wantLog(t, "second yes")
}

// plainModal is a window of the application that satisfies Modal and nothing more.
type plainModal struct{ wheel int }

func (p *plainModal) Update(msg tea.KeyPressMsg) (ActionID, bool) {
	if msg.Text == "x" {
		return actPage, true
	}
	return "", false
}
func (p *plainModal) Click(r MouseResult) (ActionID, bool) { return "", false }
func (p *plainModal) Wheel(steps int)                      { p.wheel += steps }
func (p *plainModal) View(Styles, int, int) (string, []Target) {
	return "plain", nil
}
func (p *plainModal) Overlay(Styles, string, int, int, Rect) (string, []Target, bool) {
	return "", nil, false
}
func (p *plainModal) Hints() []Hint { return []Hint{{Action: ActionEdit, Label: TextKeyEdit}} }

func TestAWindowOfTheApplication(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	p := &plainModal{}
	win := a.stack.Open(p, func(act ActionID) (tea.Cmd, bool) { a.log = append(a.log, string(act)); return nil, act == ActionBack })
	a.send(tea.PasteMsg{Content: "lost"}, tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelDown})
	a.press("x", "?", "esc", "f4")
	if rows := rowActions(a.overview()); !slices.Equal(rows, []ActionID{ActionEdit, ActionBack, ActionHelp}) {
		t.Errorf("rows %v", rows)
	}
	win.Close()
	if a.stack.Active() || p.wheel != 1 || a.behind != 0 {
		t.Errorf("active %v, wheel %d, behind %d", a.stack.Active(), p.wheel, a.behind)
	}
	a.wantLog(t, string(actPage))
}

type pageModal struct{ plainModal }

func (p *pageModal) Hints() []Hint { return []Hint{{Action: "own", Label: "w.water"}} }

// The overview over a window of the application lists what acts on the page Window.Keys names.
func TestAWindowOfTheApplicationWithItsOwnPage(t *testing.T) {
	for _, own := range []bool{false, true} {
		a := newWindowApp(t, 100, 30)
		table := append(windowActions(), Action{ID: "own", Level: LevelLetter, DefaultKeys: []string{"z"}, Help: "w.water", Pages: []string{"plants"}})
		keys, err := NewKeymap(table, CharsetUnicode)
		if err != nil {
			t.Fatal(err)
		}
		a.keys, a.text = keys, newTranslator(t, i18n.English, windowCatalogs(), keys)
		if a.stack, err = NewWindowStack(a.stackSpec(), keys, a.text); err != nil {
			t.Fatal(err)
		}
		win := a.stack.Open(&pageModal{}, func(ActionID) (tea.Cmd, bool) { return nil, false })
		if own {
			win.Keys(keys.Page("plants"))
		}
		a.press("f4")
		if rows := rowActions(a.overview()); slices.Contains(rows, "own") != own {
			t.Errorf("own keys %v: rows %v", own, rows)
		}
	}
}

func TestWithoutAWindowEverythingIsThePages(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	a.press("g", "f9", "f4", "ctrl+c")
	a.send(tea.PasteMsg{}, click(1, 1))
	if a.behind != 6 || a.quits != 0 {
		t.Errorf("%d of 6 inputs reached the page, %d quits", a.behind, a.quits)
	}
	if view, _ := a.frame.Render(looks(t)["noneascii"], a.spec); view != a.view {
		t.Error("an empty stack changes the frame")
	}
	a.stack.Open(a.newDialog(nil), nil)
	if _, ok := a.stack.Update(InputBatch{press("y")}, nil); ok {
		t.Error("the stack swallowed a batch, whose messages the application hands over")
	}
}

func TestTheStackNeedsItsHelpAndOverviewNot(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	spec := a.stackSpec()
	spec.Help, spec.NewHelp, spec.Overview = "", nil, ActionOverviewKeys{}
	s, err := NewWindowStack(spec, a.keys, a.text)
	if err != nil {
		t.Fatal(err)
	}
	a.stack = s
	s.Open(a.newDialog(nil), a.answer("question"))
	a.press("f9", "f4", "?", "k")
	if len(s.windows) != 1 {
		t.Errorf("%d windows", len(s.windows))
	}
	spec = a.stackSpec()
	spec.NewHelp = func(...string) *Help { return nil }
	if s, err = NewWindowStack(spec, a.keys, a.text); err != nil {
		t.Fatal(err)
	}
	a.stack = s
	s.Open(a.newDialog(nil), a.answer("question"))
	a.press("f9")
	a.wantLog(t)
	if len(s.windows) != 1 {
		t.Error("a help that could not be built opened a window")
	}
}

func TestNewWindowStackRejectsWhatCannotWork(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	for _, tt := range []struct {
		name string
		edit func(*WindowStackSpec)
		want string
	}{
		{"no force quit", func(s *WindowStackSpec) { s.ForceQuit = "" }, "force quit key is missing"},
		{"nobody hears force quit", func(s *WindowStackSpec) { s.OnForceQuit = nil }, "OnForceQuit is missing"},
		{"no back", func(s *WindowStackSpec) { s.Back = "" }, "back key is missing"},
		{"unknown help", func(s *WindowStackSpec) { s.Help = "nonesuch" }, "no action of the key table"},
		{"help without builder", func(s *WindowStackSpec) { s.NewHelp = nil }, "needs NewHelp"},
		{"builder without help", func(s *WindowStackSpec) { s.Help = "" }, "help key is missing"},
		{"second way of the help", func(s *WindowStackSpec) { s.Help = ActionHelpF9 }, "second way"},
		{"half an overview", func(s *WindowStackSpec) { s.Overview.Enter = "" }, "enter key is missing"},
		{"second way of the overview", func(s *WindowStackSpec) { s.Overview.Overview = ActionActionsF4 }, "second way"},
	} {
		spec := a.stackSpec()
		tt.edit(&spec)
		if _, err := NewWindowStack(spec, a.keys, a.text); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v, want %q", tt.name, err, tt.want)
		}
	}
	if _, err := NewWindowStack(a.stackSpec(), nil, nil); err == nil {
		t.Error("a stack without a key table was accepted")
	}
}

// However small the terminal is, the drawing keeps its size and the window its keys.
func TestAWindowIsDrawnInEverySize(t *testing.T) {
	for _, wh := range [][2]int{{1, 1}, {8, 3}, {20, 6}, {34, 10}, {60, 14}, {120, 40}} {
		for _, k := range windowKinds() {
			a := newWindowApp(t, wh[0], wh[1])
			k.open(a)
			for _, keys := range [][]string{nil, {"f9"}, {"f4"}, {"esc", "esc"}} {
				a.press(keys...)
				a.draw()
				rows := strings.Split(a.view, "\n")
				if len(rows) != wh[1] || slices.ContainsFunc(rows, func(r string) bool { return ansi.StringWidth(r) != wh[0] }) {
					t.Errorf("%s in %v after %v: %d rows", k.name, wh, keys, len(rows))
				}
			}
			if a.stack.Active() || a.behind != 0 {
				t.Errorf("%s in %v: %T is open, %d reached the page", k.name, wh, a.part(), a.behind)
			}
		}
	}
}
