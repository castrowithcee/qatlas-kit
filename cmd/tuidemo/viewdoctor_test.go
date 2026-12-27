package main

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// checkGolden compares the screen m draws, without its escape sequences, with the golden file name.
func checkGolden(t *testing.T, name string, m *model) {
	t.Helper()
	got := ansi.Strip(m.view) + "\n"
	golden := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("the screen differs from %s:\ngot:\n%s\nwant:\n%s", golden, got, want)
	}
}

// drain runs a command and hands the messages it yields to the model, as the runtime does.
func drain(m *model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil:
	case toastTick: // under the fixed clock a toast never ends, and neither would its ticks
	case tea.BatchMsg:
		for _, c := range msg {
			drain(m, c)
		}
	default:
		_, next := m.Update(msg)
		drain(m, next)
	}
}

// keys presses each character of s, or the named key.
func keys(m *model, s ...string) tea.Cmd {
	var cmds []tea.Cmd
	for _, k := range s {
		var msg tea.KeyPressMsg
		switch k {
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		case "home":
			msg = tea.KeyPressMsg{Code: tea.KeyHome}
		default:
			msg = tea.KeyPressMsg{Code: []rune(k)[0], Text: k}
		}
		_, cmd := m.Update(msg)
		cmds = append(cmds, cmd)
	}
	return tea.Batch(cmds...)
}

// clickAction clicks the first cell that carries action and returns the command of the click.
func clickAction(t *testing.T, m *model, action tui.ActionID) tea.Cmd {
	t.Helper()
	forgetClick(m)
	for y := range m.height {
		for x := range m.width {
			if m.mouse.Hit(x, y).Action == action {
				_, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
				return cmd
			}
		}
	}
	t.Fatalf("no target of the action %q on the screen:\n%s", action, ansi.Strip(m.view))
	return nil
}

// openByCommand opens the doctor view by the command line and runs its checks.
func openByCommand(m *model) {
	m.Update(tea.KeyPressMsg{Code: ':', Text: ":"})
	keys(m, "d", "o", "c", "t", "o", "r")
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	drain(m, cmd)
}

// mark moves the mark down to the finding of check.
func mark(t *testing.T, m *model, check string) {
	t.Helper()
	keys(m, "home")
	for range 10 {
		if f, ok := m.doctor().view.Selected(); ok && f.Check == check {
			return
		}
		keys(m, "down")
	}
	t.Fatalf("the finding of %q cannot be marked", check)
}

func TestDoctorOpensByTheCommandLineFromEveryArea(t *testing.T) {
	for _, g := range groups() {
		m := testModel(t, uiprefs.IconsNone)
		m.settingsPage = true
		m.openArea(g.area.ID)
		openByCommand(m)
		if m.area != "views" || m.tab() != "doctor" || m.zone != tui.ZoneRows || topOf(m) == topCommands {
			t.Fatalf("from %s: area %q, tab %q, zone %q, command line open %v", g.area.ID, m.area, m.tab(), m.zone, topOf(m) == topCommands)
		}
		for _, want := range []string{"Garden service", "Free disk space", "Backup target", "Program version", "System clock"} {
			if !strings.Contains(ansi.Strip(m.view), want) {
				t.Errorf("from %s: the view lacks %q:\n%s", g.area.ID, want, ansi.Strip(m.view))
			}
		}
	}
}

func TestDoctorShowsEverySeverityWithTheReasonOfTheUnchecked(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	openByCommand(m)
	plain := ansi.Strip(m.view)
	for _, want := range []string{"error 1", "warning 2", "unchecked 1", "info 1", "ok 1"} {
		if !strings.Contains(plain, want) {
			t.Errorf("the summary lacks %q:\n%s", want, plain)
		}
	}
	mark(t, m, "backup")
	if plain := ansi.Strip(m.view); !strings.Contains(plain, "needs root rights, which the demo does not have") {
		t.Errorf("the unchecked finding names no reason:\n%s", plain)
	}
}

func TestDoctorGoldenScreens(t *testing.T) {
	for _, tt := range []struct{ name, language string }{{"en", uiprefs.LanguageEnglish}, {"de", uiprefs.LanguageGerman}} {
		t.Run(tt.name, func(t *testing.T) {
			m := testModel(t, uiprefs.IconsNone)
			_ = m.keys.SetLook(tui.FieldsFramed) // the goldens keep the framed look
			m.setLanguage(tt.language)
			openByCommand(m)
			checkGolden(t, "doctor.list."+tt.name+".golden", m)
			mark(t, m, "service")
			keys(m, "F")
			if !m.doctor().view.Confirming() || topOf(m) != string(doctorview.TextRepairTitle) {
				t.Fatalf("F opened no question: confirming %v, kind %q", m.doctor().view.Confirming(), topOf(m))
			}
			checkGolden(t, "doctor.confirm."+tt.name+".golden", m)
			drain(m, keys(m, "y"))
			checkGolden(t, "doctor.repaired."+tt.name+".golden", m)
			mark(t, m, "socket")
			keys(m, "F")
			drain(m, keys(m, "y"))
			checkGolden(t, "doctor.failed."+tt.name+".golden", m)
		})
	}
}

func TestDoctorRepairsOnlyAfterTheConfirmationAndChecksAgain(t *testing.T) {
	for _, answer := range []string{"n", "esc", "enter", "x"} {
		m := testModel(t, uiprefs.IconsNone)
		openByCommand(m)
		mark(t, m, "service")
		keys(m, "F")
		drain(m, keys(m, answer))
		wantOpen := answer == "enter" || answer == "x" // those answer nothing
		if (topOf(m) != "") != wantOpen || m.doctor().view.Confirming() != wantOpen {
			t.Fatalf("answer %q: open %q, confirming %v, want open %v", answer, topOf(m), m.doctor().view.Confirming(), wantOpen)
		}
		if f, _ := m.doctor().view.Selected(); f.Severity != doctor.SeverityError {
			t.Fatalf("answer %q changed the finding: %v", answer, f.Severity)
		}
	}
	m := testModel(t, uiprefs.IconsNone)
	openByCommand(m)
	mark(t, m, "service")
	keys(m, "F")
	cmd := keys(m, "y")
	if topOf(m) != "" {
		t.Error("the question stays open after the answer")
	}
	if !m.doctor().view.Busy() {
		t.Error("the repair did not start")
	}
	drain(m, cmd)
	plain := ansi.Strip(m.view)
	if m.doctor().view.Busy() || !strings.Contains(plain, "The repair of Garden service ran. The check now reports ok.") {
		t.Fatalf("no result after the repair:\n%s", plain)
	}
	if !strings.Contains(plain, "error 0") || !strings.Contains(plain, "ok 2") {
		t.Errorf("the list does not show the new state:\n%s", plain)
	}
}

func TestDoctorFailingExecutorIsShownAndTheCheckRunsAgain(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	openByCommand(m)
	mark(t, m, "socket")
	keys(m, "F")
	drain(m, keys(m, "y"))
	plain := ansi.Strip(m.view)
	if !strings.Contains(plain, "the demo executor refuses this repair (invented)") || !strings.Contains(plain, "warning 2") {
		t.Errorf("the failure is not shown, or the finding changed:\n%s", plain)
	}
}

func TestDoctorButtonsAndQuestionRunByClick(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	openByCommand(m)
	// The harmless repair runs on the click, without a question.
	mark(t, m, "disk")
	m.refresh()
	drain(m, clickAction(t, m, doctorview.ActionRepair))
	if plain := ansi.Strip(m.view); m.doctor().view.Confirming() || !strings.Contains(plain, "warning 1") || !strings.Contains(plain, "ok 2") {
		t.Fatalf("the harmless repair asked or did not run:\n%s", plain)
	}
	mark(t, m, "service")
	m.refresh()
	clickAction(t, m, doctorview.ActionRepair)
	if !m.doctor().view.Confirming() {
		t.Fatalf("a click on repair opened no question:\n%s", ansi.Strip(m.view))
	}
	// Only the question's targets are live, and a click beside it answers nothing.
	if m.mouse.Hit(0, 0).Action != "" {
		t.Error("the screen behind the question has a target")
	}
	m.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft})
	if !m.doctor().view.Confirming() {
		t.Fatal("a click beside the question closed it")
	}
	drain(m, clickAction(t, m, actYes))
	if plain := ansi.Strip(m.view); !strings.Contains(plain, "error 0") || !strings.Contains(plain, "ok 3") {
		t.Errorf("the repair by click did not change the list:\n%s", plain)
	}
	// Check again by its button, and cancel by click.
	drain(m, clickAction(t, m, tui.ActionReload))
	mark(t, m, "socket")
	m.refresh()
	clickAction(t, m, doctorview.ActionRepair)
	clickAction(t, m, actNo)
	if m.doctor().view.Confirming() || topOf(m) != "" {
		t.Error("a click on cancel left the question open")
	}
}

func TestDoctorRowClickMarksAndKeysWorkInEveryNarrowSize(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	m.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight + 8})
	openByCommand(m)
	mark(t, m, "service")
	keys(m, "F")
	if topOf(m) == "" || len(ansi.Strip(m.view)) == 0 {
		t.Fatal("no question in a narrow terminal")
	}
	if !strings.Contains(ansi.Strip(m.view), "Repair") {
		t.Errorf("the question does not name the repair:\n%s", ansi.Strip(m.view))
	}
	keys(m, "n")
	if topOf(m) != "" {
		t.Error("n did not close the question")
	}
}

func TestDoctorRecheckKeyAndFilterTypeLettersNotSwitches(t *testing.T) {
	m := testModel(t, uiprefs.IconsNone)
	openByCommand(m)
	drain(m, keys(m, "R"))
	if m.doctor().view.Busy() || !strings.Contains(ansi.Strip(m.view), "error 1") {
		t.Fatalf("R did not run the checks again:\n%s", ansi.Strip(m.view))
	}
	keys(m, "/")
	if m.input() != tui.InputText {
		t.Fatal("the search key did not start the filter")
	}
	keys(m, "t", "l", "F", "R")
	if m.prefs.Theme != tui.ThemeTerminal || m.prefs.Language != uiprefs.LanguageEnglish || m.doctor().view.Confirming() {
		t.Fatalf("typing into the filter switched something: %+v", m.prefs)
	}
}

func TestDoctorHelpPageOpensForTheTabInBothLanguages(t *testing.T) {
	for language, title := range map[string]string{uiprefs.LanguageEnglish: "Findings of the checks", uiprefs.LanguageGerman: "Befunde der Prüfungen"} {
		m := testModel(t, uiprefs.IconsNone)
		m.setLanguage(language)
		openByCommand(m)
		m.openHelp()
		h, ok := m.windows.Top().(*tui.Help)
		if !ok {
			t.Fatal("no help opened")
		}
		if topic, page := h.Page(); topic != "doctor" || page != "index" {
			t.Errorf("%s: page %s/%s, want doctor/index", language, topic, page)
		}
		view, _ := h.View(m.styles, 100, 30)
		plain := ansi.Strip(view)
		if !strings.Contains(plain, title) {
			t.Errorf("%s: the page lacks %q:\n%s", language, title, plain)
		}
		// The key placeholders are spelt in the binding in force, not as written.
		if strings.Contains(plain, "{") {
			t.Errorf("%s: an unresolved placeholder:\n%s", language, plain)
		}
	}
}

func TestDoctorTerminalOpensRepairsAndChecksAgain(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, ":doctor\r", "Garden service")
	expect(t, term, "error 1")
	act(t, term, "F", "Repair Garden service?")
	act(t, term, "n", "Cancelled")
	act(t, term, "F", "Repair Garden service?")
	act(t, term, "y", "error 0")
	clickOn(t, term, "check again", "ok 2")
}
