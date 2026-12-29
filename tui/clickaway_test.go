package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// pressOn hands the form the press of a button on the last target drawn whose item starts with item.
func pressOn(t *testing.T, f *Form, item string) (ActionID, bool) {
	t.Helper()
	_, targets := f.View(looks(t)["dark"], 100, 40)
	m := NewMouseMap(targets, true, nil)
	for _, tg := range slices.Backward(targets) {
		if strings.HasPrefix(tg.Item, item) {
			return f.Click(m.Handle(click(tg.Rect.X, tg.Rect.Y)))
		}
	}
	t.Fatalf("no target %q", item)
	return "", false
}

func TestAClickBesideAnOpenListOfAFormOnlyClosesIt(t *testing.T) {
	build := func() *Form {
		return newSampleForm(t, i18n.English, func(s *FormSpec) {
			s.Buttons = []FormButton{{Action: "save", Label: s.Fields[0].Label}}
		})
	}
	section := build().sections[0].ID
	beside := map[string]MouseResult{
		"no target":     {Missed: true},
		"free area":     {Zone: ZoneForm, Handled: true},
		"its own field": {Zone: ZoneForm, Item: formFieldRef + "kind", Action: "enter", Handled: true},
		"another field": {Zone: ZoneForm, Item: formFieldRef + "name", Handled: true},
		"button":        {Zone: ZoneForm, Item: formButtonRef + "0", Action: "save", Handled: true},
		"section":       {Zone: ZoneForm, Item: formSectionRef + string(section), Handled: true},
		"tab":           {Zone: ZoneTabs, Area: "main", Tab: "one", Handled: true},
		"footer":        {Action: "enter", Handled: true},
		"outside":       {Zone: ZoneOutside, Handled: true},
	}
	for name, r := range beside {
		for _, focused := range []bool{true, false} {
			f := build()
			f.clickFocuses = true
			f.Focus("kind")
			before := f.Values()["kind"]
			f.Act("enter")
			f.Act("down")
			f.SetFocused(focused)
			if !f.Unfolded() {
				t.Fatal("the list did not open")
			}
			if act, handled := f.Click(r); act != "" || !handled || f.Unfolded() || f.Focused() != "kind" || f.onButton() {
				t.Errorf("%s: %q %v, unfolded %v, focus %q", name, act, handled, f.Unfolded(), f.Focused())
			}
			if f.Changed() || !f.Values()["kind"].equal(before) {
				t.Errorf("%s changed the value", name)
			}
		}
	}
	// The second click acts.
	f := build()
	f.Focus("kind")
	f.Act("enter")
	f.Click(beside["button"])
	if act, _ := f.Click(beside["button"]); act != "save" {
		t.Errorf("the second click on the button gave %q", act)
	}
	f.Act("enter")
	f.Click(beside["another field"])
	if f.Click(beside["another field"]); f.Focused() != "name" {
		t.Errorf("the second click on another field left the focus on %q", f.Focused())
	}
	// What asks for no click closes nothing, and the panel of the list is no place beside it.
	f.Focus("kind")
	f.Act("enter")
	if _, handled := f.Click(MouseResult{}); handled || !f.Unfolded() {
		t.Error("a result that is no press closed the list")
	}
	if act, handled := pressOn(t, f, formPanelRef); act != "" || !handled || !f.Unfolded() {
		t.Error("a click on the frame of the list closed it")
	}
	if pressOn(t, f, formOptionRef); f.Unfolded() || !f.Changed() {
		t.Error("a click on a value did not take it")
	}
}

func TestAClickBesideTheCalendarOnlyClosesIt(t *testing.T) {
	for name, r := range map[string]MouseResult{
		"no target":  {Missed: true},
		"free area":  {Zone: ZoneForm, Handled: true},
		"its symbol": {Zone: ZoneForm, Item: formCalendarRef + "when", Action: "enter", Handled: true},
		"button":     {Zone: ZoneForm, Item: formButtonRef + "0", Action: "save", Handled: true},
		"footer":     {Action: "save", Handled: true},
	} {
		f := newCalForm(t, i18n.English, nil)
		openCal(t, f, "when")
		f.Act("down")
		if !f.Unfolded() {
			t.Fatal("the calendar did not open")
		}
		if act, handled := pressOn(t, f, formPanelRef); act != "" || !handled || !f.Unfolded() {
			t.Error("a click on the frame of the calendar closed it")
		}
		if act, handled := f.Click(r); act != "" || !handled || f.Unfolded() || f.Changed() {
			t.Errorf("%s: %q %v, unfolded %v, changed %v", name, act, handled, f.Unfolded(), f.Changed())
		}
	}
}

func TestAClickBesideTheValuesOfAFilterOnlyClosesThem(t *testing.T) {
	build := func() *FilterBar {
		return sampleBar(t, sampleKeymap(t, CharsetUnicode), i18n.English, nil)
	}
	fields := build().Fields()
	first, second := fields[0].ID, fields[1].ID
	for name, r := range map[string]MouseResult{
		"no target":     {Missed: true},
		"free area":     {Zone: ZoneFilters, Handled: true},
		"its own field": {Zone: ZoneFilters, Item: fieldRef + string(first), Handled: true},
		"another field": {Zone: ZoneFilters, Item: fieldRef + string(second), Handled: true},
		"list row":      {Zone: ZoneRows, Item: "row", Action: "enter", Handled: true},
		"footer":        {Action: "enter", Handled: true},
	} {
		b := build()
		b.Focus(false)
		b.openList(0)
		if changed, handled := b.Click(r); changed != nil || !handled || b.Unfolded() || b.focus != 0 {
			t.Errorf("%s: %v %v, unfolded %v, focus %d", name, changed, handled, b.Unfolded(), b.focus)
		}
	}
	b := build()
	b.Focus(false)
	b.openList(0)
	_, targets := b.ValueList(looks(t)["dark"], 60, 12)
	m := NewMouseMap(targets, true, nil)
	// The search line and the frame belong to the list.
	for _, y := range []int{0, 1, 2, 3} {
		if _, handled := b.Click(m.Handle(click(3, y))); !handled || !b.Unfolded() {
			t.Errorf("a click on row %d of the panel closed it", y)
		}
	}
	if b.Click(m.Handle(click(3, 5))); b.Unfolded() || b.Value(first) == fields[0].Selected {
		t.Error("a click on a value did not take it")
	}
}

func TestAPressWithoutTargetIsMissed(t *testing.T) {
	targets := []Target{{Rect: Rect{Width: 4, Height: 1}, Zone: ZoneRows}}
	on, off := NewMouseMap(targets, true, nil), NewMouseMap(targets, false, nil)
	for _, c := range []struct {
		name string
		m    *MouseMap
		msg  tea.MouseMsg
		want bool
	}{
		{"left beside", on, click(9, 9), true},
		{"left on a target", on, click(0, 0), false},
		{"right", on, tea.MouseClickMsg{Button: tea.MouseRight}, false},
		{"middle", on, tea.MouseClickMsg{Button: tea.MouseMiddle}, false},
		{"release", on, tea.MouseReleaseMsg{X: 9, Y: 9, Button: tea.MouseLeft}, false},
		{"motion", on, tea.MouseMotionMsg{X: 9, Y: 9}, false},
		{"mouse off", off, click(9, 9), false},
	} {
		if r := c.m.Handle(c.msg); r.Missed != c.want || r.Missed && r.Handled {
			t.Errorf("%s: %+v", c.name, r)
		}
	}
}

func TestAClickBesideAnOpenListLeavesItsWindowOpen(t *testing.T) {
	for _, outside := range []bool{true, false} {
		a := newWindowApp(t, 100, 30)
		f := a.newForm(func(s *FormSpec) { s.CloseOutside = outside })
		a.stack.Open(f, a.answer("form"))
		open := func() {
			f.Focus("kind")
			f.Act("enter")
			a.draw()
		}
		open()
		a.send(click(0, 0))
		if f.Unfolded() || !a.stack.Active() {
			t.Fatalf("outside %v: unfolded %v, window open %v", outside, f.Unfolded(), a.stack.Active())
		}
		// The key line belongs to what lies beside the list, the help key included.
		open()
		for _, tg := range a.mouse.targets {
			if tg.Item == "" && tg.Action != "" {
				a.send(click(tg.Rect.X, tg.Rect.Y))
				break
			}
		}
		if f.Unfolded() || f.Changed() || a.part() != any(f) {
			t.Errorf("outside %v: the key line acted: unfolded %v, changed %v", outside, f.Unfolded(), f.Changed())
		}
		a.wantLog(t)
		a.send(click(0, 0))
		if a.stack.Active() == outside {
			t.Errorf("outside %v: after the second click the window is open: %v", outside, a.stack.Active())
		}
	}
}

func TestAClickBesideAnOpenListOfTheLogFilterOnlyClosesIt(t *testing.T) {
	a := newWindowApp(t, 100, 30)
	l := a.newLog()
	l.openFilter()
	form := l.fm.form
	a.stack.OpenLogFilter(l, nil)
	open := func() {
		form.Focus(logFieldKind)
		form.Act("enter")
		a.draw()
	}
	for _, at := range [][2]int{{0, 0}, {50, 29}} {
		if open(); !form.Unfolded() {
			t.Fatal("the list did not open")
		}
		if a.send(click(at[0], at[1])); form.Unfolded() || !l.FilterOpen() || form.Changed() {
			t.Errorf("a click at %v: unfolded %v, filter open %v", at, form.Unfolded(), l.FilterOpen())
		}
	}
}
