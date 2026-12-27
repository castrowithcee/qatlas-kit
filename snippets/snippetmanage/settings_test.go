package snippetmanage

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The panel is a section of tui.Settings: the search finds it by its name, its form takes text, and back leaves first
// the form, then the settings.
func TestPanelIsASectionOfSettings(t *testing.T) {
	for _, width := range []int{45, 100} {
		p := started(t, &fake{overview: sample()})
		text, err := tui.NewTranslator(i18n.English, Catalog(), p.keys)
		if err != nil {
			t.Fatal(err)
		}
		settings, err := tui.NewSettings(tui.SettingsSpec{Keys: tui.SettingsKeys{Form: keys().Form, Search: tui.ActionSearch},
			Sections: []tui.SettingsSection{
				{ID: "general", TitleText: "General", Apply: func(tui.FieldID, tui.FormValue) []tui.FormProblem { return nil },
					Fields: []tui.FormField{{ID: "name", Kind: tui.FieldText, LabelText: "Name"}}},
				{ID: "sources", Title: TextTitle, Part: p},
			}}, p.keys, text)
		if err != nil {
			t.Fatal(err)
		}
		stack, err := tui.NewWindowStack(tui.WindowStackSpec{ForceQuit: tui.ActionForceQuit, OnForceQuit: func() tea.Cmd { return nil },
			Back: tui.ActionBack}, p.keys, text)
		if err != nil {
			t.Fatal(err)
		}
		closed := 0
		stack.OpenSettings(settings, func(tui.ActionID) tea.Cmd { closed++; return nil })
		frame := tui.NewFrame(p.keys, text)
		var mouse *tui.MouseMap
		draw := func() string {
			view, targets := stack.Draw(styles(t, "plain"), frame, tui.FrameSpec{Width: width, Height: 40, Product: "example", Workspace: "page"})
			mouse = tui.NewMouseMap(targets, true, nil)
			return ansi.Strip(view)
		}
		send := func(names ...string) {
			for _, n := range names {
				stack.Update(press(n), mouse)
				run(p, p.TakeCmd())
				draw()
			}
		}
		draw()
		send(append([]string{"/"}, strings.Split("snippet", "")...)...)
		send("enter", "enter")
		if view := draw(); settings.Section() != "sources" || !strings.Contains(view, "Team") {
			t.Fatalf("%d: the match leads to %s\n%s", width, settings.Section(), view)
		}
		focusOn(t, p, "add")
		send("enter", "/")
		if p.form == nil || settings.Input() != tui.InputText {
			t.Fatalf("%d: enter opens no form\n%s", width, draw())
		}
		send("esc")
		if p.form != nil || !stack.Active() {
			t.Errorf("%d: back left more than the form", width)
		}
		send("esc")
		if stack.Active() || closed != 1 {
			t.Errorf("%d: open %v after back, closed %d times", width, stack.Active(), closed)
		}
	}
}
