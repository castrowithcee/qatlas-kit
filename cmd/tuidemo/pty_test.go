package main

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/ptytest"
)

const helperEnv = "TUIDEMO_HELPER"

// TestHelperProcess is the program the terminal tests start; it does nothing in a normal run.
func TestHelperProcess(t *testing.T) {
	if os.Getenv(helperEnv) == "" {
		return
	}
	if err := run(strings.Fields(os.Getenv(helperEnv+"_ARGS")), os.Stdout, os.Environ(), sampleToday); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

const wait = 15 * time.Second

// startDemo runs the program at a pseudo-terminal of 100 by 31 cells and waits for its first screen.
func startDemo(t *testing.T, args string) *ptytest.Terminal {
	t.Helper()
	return startDemoIn(t, args, t.TempDir())
}

// startDemoIn is startDemo with tmp as the temporary directory of the program, so a test sees what it leaves.
func startDemoIn(t *testing.T, args, tmp string) *ptytest.Terminal {
	t.Helper()
	term := startProgram(t, args+" -usage=false", tmp) // the real host's values change every tick, so the screens stay without the line
	expect(t, term, "Terminal building blocks at work")
	return term
}

// startProgram runs the demo with args at a pseudo-terminal of 100 by 31 cells.
func startProgram(t *testing.T, args, tmp string) *ptytest.Terminal {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the pseudo console of Windows renders the screen itself, so its output differs")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	term, err := ptytest.Start(ptytest.Command{Path: self, Args: []string{"-test.run=^TestHelperProcess$"},
		Env:  []string{helperEnv + "=1", helperEnv + "_ARGS=" + args, "TERM=xterm-256color", "TMPDIR=" + tmp, "NO_COLOR=1", "LANG=C.UTF-8"},
		Size: ptytest.Size{Columns: 100, Rows: 31}})
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skipf("no pseudo-terminal: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = term.Close() })
	return term
}

// onScreen reports whether text stands on the screen the output draws.
// A text "focus:label" asks for the field of that label with the focus, see hasFocus.
func onScreen(output, text string) bool {
	lines := screen(output, 100, 31)
	if label, ok := strings.CutPrefix(text, "focus:"); ok {
		return hasFocus(lines, label)
	}
	return strings.Contains(strings.Join(lines, "\n"), text)
}

// hasFocus reports whether the flat field of label has the focus: in a form the heavy line stands below its value,
// in the settings the mark stands behind the label, before the value.
func hasFocus(lines []string, label string) bool {
	for i, line := range lines {
		_, after, ok := strings.Cut(line, label)
		if ok && (strings.Contains(after, "> ") || i+2 < len(lines) && strings.Contains(lines[i+2], "━")) {
			return true
		}
	}
	return false
}

func expect(t *testing.T, term *ptytest.Terminal, text string) {
	t.Helper()
	if err := term.WaitFor(wait, func(out string) bool { return onScreen(out, text) }); err != nil {
		t.Fatalf("waiting for %q: %v\n%s\n%q", text, err, strings.Join(screen(term.Output(), 100, 31), "\n"), term.Output()[max(len(term.Output())-900, 0):])
	}
}

func send(t *testing.T, term *ptytest.Terminal, input string) {
	t.Helper()
	if _, err := term.Write([]byte(input)); err != nil {
		t.Fatal(err)
	}
}

func TestStartShowsFrameAndQuitsCleanly(t *testing.T) {
	term := startDemo(t, "-icons none")
	for _, want := range []string{"Kit workbench", "Overview", "Frame", "Settings", "About", "Sample data", "quit"} {
		expect(t, term, want)
	}
	send(t, term, "q")
	if code, err := term.Wait(wait); err != nil || code != 0 {
		t.Fatalf("the program ended with %d, %v: %q", code, err, term.Output())
	}
}

// act types input and waits until text stands on the screen.
// goArea is the input that opens an area by name through the command line, by f8, which acts in a text field too.
func goArea(area string) string { return "\x1b[19~" + area + "\r" }

func act(t *testing.T, term *ptytest.Terminal, input, text string) {
	t.Helper()
	send(t, term, input)
	expect(t, term, text)
}

// clickOnly clicks the text on the screen, one cell inside it.
func clickOnly(t *testing.T, term *ptytest.Terminal, text string) {
	t.Helper()
	column, row := find(t, term, text)
	send(t, term, click(column+1, row))
}

// clickKey clicks the first cell of text, a key or a button of a hint, and waits for want.
func clickKey(t *testing.T, term *ptytest.Terminal, text, want string) {
	t.Helper()
	column, row := find(t, term, text)
	act(t, term, click(column, row), want)
}

// tap is the press and release of the left mouse button at the 1-based column and row. The clock of the program
// stands still, so two taps on one cell are a double click.
func tap(column, row int) string {
	return fmt.Sprintf("\x1b[<0;%d;%dM\x1b[<0;%d;%dm", column, row, column, row)
}

// click is a single click: the middle button on the logo before it, which does nothing there, parts it from the
// last one.
func click(column, row int) string { return "\x1b[<1;1;1M\x1b[<1;1;1m" + tap(column, row) }

// find waits until text stands on the screen and returns its 1-based column and row.
func find(t *testing.T, term *ptytest.Terminal, text string) (column, row int) {
	t.Helper()
	err := term.WaitFor(wait, func(out string) bool {
		for r, line := range screen(out, 100, 31) {
			if c := strings.Index(line, text); c >= 0 {
				column, row = len([]rune(line[:c]))+1, r+1
				return true
			}
		}
		return false
	})
	if err != nil {
		t.Fatalf("%q is not on the screen: %v\n%s", text, err, strings.Join(screen(term.Output(), 100, 31), "\n"))
	}
	return column, row
}

// clickOn clicks the text on the screen, one cell inside it, and waits for want.
func clickOn(t *testing.T, term *ptytest.Terminal, text, want string) {
	t.Helper()
	column, row := find(t, term, text)
	act(t, term, click(column+1, row), want)
}

// doubleClickOn is clickOn with a double click.
func doubleClickOn(t *testing.T, term *ptytest.Terminal, text, want string) {
	t.Helper()
	column, row := find(t, term, text)
	act(t, term, click(column+1, row)+tap(column+1, row), want)
}

const (
	tabsBody  = "Tabs and sub-tabs"
	probeBody = "Mouse probe"
	lookBody  = "Theme, appearance, icons, pictures, symbol set, navigation, usage line, status and footer, as on"
	pageBody  = "The settings page of the kit"
	aboutBody = "Terminal building blocks at work"
)

func TestTabsSwitchByKey(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("frame"), tabsBody)
	act(t, term, "\t", "(Tabs)") // the focus moves to the sub-tab line
	act(t, term, "\x1b[C", probeBody)
	act(t, term, "\x1b[D", tabsBody)
	act(t, term, "\x1b[Z", ">  Overview") // shift+tab gives the focus back to the tab line
	act(t, term, "\x1b[C", pageBody)
	act(t, term, "\x1b[D", tabsBody)
	act(t, term, goArea("overview"), aboutBody)
}

func TestTabsSwitchByClick(t *testing.T) {
	term := startDemo(t, "-icons none")
	clickOn(t, term, "Frame", tabsBody)
	clickOn(t, term, "Settings", pageBody)
	clickOn(t, term, "Look", lookBody)
	clickOn(t, term, "Input", "Language, mouse and right click, as on")
	clickOn(t, term, "Overview", aboutBody)
	clickOn(t, term, "Sample data", "PLANT    BED")
}

// The title of the card reads "> Count" too, so the focused button is looked for at the start of a line.
// cardCount1 is the 1 in the middle of the card that counts.
const cardCount1 = "    1    "

func TestMouseProbeCountsClicks(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("frame"), tabsBody)
	clickOn(t, term, "Mouse", probeBody)
	clickOn(t, term, "  Count", cardCount1)
	act(t, term, "+", "    2    ")
}

func TestThemeAndLanguageSwitchByCommand(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, ":theme\r", "theme: demo-dark")
	act(t, term, ":theme-back\r", "theme: terminal")
	act(t, term, ":language\r", "Sprache: deutsch")
	expect(t, term, "Übersicht")
	expect(t, term, "Terminal-Bausteine im Betrieb")
	act(t, term, ":language\r", "language: english")
	expect(t, term, "Overview")
}

func TestCtrlCQuitsCleanly(t *testing.T) {
	term := startDemo(t, "")
	send(t, term, "\x03")
	if code, err := term.Wait(wait); err != nil || code != 0 {
		t.Fatalf("the program ended with %d, %v: %q", code, err, term.Output())
	}
	if out := term.Output(); !strings.Contains(out, "\x1b[?1049l") {
		t.Errorf("the alternate screen was not left: %q", out[max(len(out)-200, 0):])
	}
}

// gone waits until text no longer stands on the screen.
func gone(t *testing.T, term *ptytest.Terminal, text string) {
	t.Helper()
	if err := term.WaitFor(wait, func(out string) bool { return !onScreen(out, text) }); err != nil {
		t.Fatalf("%q is still on the screen: %v", text, err)
	}
}

func TestQuestionAnsweredByKeyAndByClick(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("dialogs"), "A question over the screen")
	act(t, term, "a", "Reset the counter?")
	act(t, term, "n", "Cancelled")
	gone(t, term, "Reset the counter?")
	act(t, term, "a", "Reset the counter?")
	act(t, term, "\r", "Cancelled") // enter gives the default, which is no and never the destroying answer
	gone(t, term, "Reset the counter?")
	clickOn(t, term, "  ask question", "Reset the counter?")
	clickOn(t, term, " yes  ", "Counter reset")
	gone(t, term, "Reset the counter?")
}

func TestQuestionBlocksTheBackground(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("dialogs"), "A question over the screen")
	act(t, term, "a", "Reset the counter?")
	send(t, term, "\x1b[C") // a key of the screen behind goes nowhere
	column, row := find(t, term, "Settings")
	send(t, term, click(column+1, row)) // nor does a click on a tab
	act(t, term, "n", "Cancelled")
	gone(t, term, "Reset the counter?")
	expect(t, term, "[Dialogs]")
}

func TestInputDialogKeepsAnEmptyNameAndTakesANewOne(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("dialogs")+"\t\x1b[C", "A short input")
	act(t, term, "r", "Name of the garden journal:")
	act(t, term, "\x15\r", "The name must not be empty.") // ctrl+u empties the field, enter is refused
	act(t, term, "Rose bed\r", "Journal renamed to Rose bed")
	gone(t, term, "Name of the garden journal:")
	act(t, term, goArea("overview"), "[Overview]")
	clickOn(t, term, "Sample data", "Rose bed")
	act(t, term, goArea("dialogs")+"\t\x1b[C", "A short input")
	act(t, term, "r", "Name of the garden journal:")
	act(t, term, "\x1b", "Cancelled")
}

// A click beside a popup closes it as esc does, unless its answer destroys; the screen behind takes none.
func TestClickBesideAPopupClosesItAsEscDoes(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("dialogs")+"\t\x1b[C", "A short input")
	act(t, term, "r", "Name of the garden journal:")
	column, row := find(t, term, "Settings")
	send(t, term, click(column+1, row)) // beside the dialog: back, and the tab behind stays unread
	expect(t, term, "Cancelled")
	gone(t, term, "Name of the garden journal:")
	expect(t, term, "[Dialogs]")

	act(t, term, "\x1b[D", "A question over the screen")
	act(t, term, "a", "Reset the counter?")
	send(t, term, click(column+1, row)) // a destroying question ignores it
	send(t, term, "\x1b[C")             // a key that would reach the screen behind goes nowhere
	expect(t, term, "Reset the counter?")
	act(t, term, "n", "Cancelled")
	gone(t, term, "Reset the counter?")

	act(t, term, "\x1b[C\x1b[C", "A calm message")
	act(t, term, "o", "This is a calm message without a question.")
	send(t, term, click(column+1, row))
	gone(t, term, "This is a calm message")
	expect(t, term, "[Dialogs]")
}

func TestNoticeClosesByKey(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("dialogs")+"\t\x1b[C\x1b[C", "A calm message")
	act(t, term, "o", "This is a calm message without a question.")
	send(t, term, "\r")
	gone(t, term, "This is a calm message")
}

func TestHelpOpensAndClosesByKeyAndByClick(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, "?", "About the workbench")
	act(t, term, "\x1b[C", "An area groups related tabs")
	send(t, term, "\x1b[20~") // f9 closes it as the help key does
	gone(t, term, "An area groups related tabs")
	act(t, term, "\x1b[20~", "About the workbench") // and opens it
}

func TestHelpClosesByClickOnItsKeyLine(t *testing.T) {
	term := startDemo(t, "-icons none")
	clickKey(t, term, "help", "About the workbench")
	clickOnly(t, term, "close")
	gone(t, term, "About the workbench")
}

func TestExplanationOpensCopiesAndCloses(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, "i", "Raised bed:")
	act(t, term, "c", "Handed to the terminal")
	send(t, term, "i")
	gone(t, term, "Raised bed:")
	clickKey(t, term, "info", "Raised bed:")
	clickOnly(t, term, "invented journal")
	gone(t, term, "Raised bed:")
}

func TestCommandLineRunsByKeyAndByClick(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, ":", "go overview")
	// The line stands over the dimmed screen: the text of the screen shows beside its frame.
	if row := screenRow(term, "Kit workbench"); row == "" {
		t.Error("the command line does not stand over the screen: the header is gone")
	}
	act(t, term, "theme", "Open the tab") // typing filters; the theme command stays
	act(t, term, "\r", "theme: demo-dark")
	gone(t, term, "search or run a command")
	act(t, term, ":", "go overview")
	clickOn(t, term, "go frame", "Tabs and sub-tabs")
	gone(t, term, "search or run a command")
	act(t, term, ":", "go overview")
	act(t, term, "\x1b", "[Frame]")
	gone(t, term, "search or run a command")
	clickKey(t, term, "commands", "go overview")
	clickOnly(t, term, "esc back")
	gone(t, term, "search or run a command")
}

// screenRow returns the line of the screen that holds text.
func screenRow(term *ptytest.Terminal, text string) string {
	for _, line := range screen(term.Output(), 100, 31) {
		if strings.Contains(line, text) {
			return line
		}
	}
	return ""
}

// command runs a command of the command line by its name.
func command(t *testing.T, term *ptytest.Terminal, name, want string) {
	t.Helper()
	act(t, term, ":", "go overview")
	send(t, term, name)
	act(t, term, "\r", want)
	gone(t, term, "search or run a command")
}

func TestSwitchesRunFromTheCommandLine(t *testing.T) {
	term := startDemo(t, "")
	command(t, term, "theme", "theme: demo-dark")
	command(t, term, "icons", "icons: nerdfont")
	command(t, term, "mouse", "mouse: off")
	command(t, term, "mouse", "mouse: on")
	command(t, term, "language", "Sprache: deutsch")
	expect(t, term, "Terminal-Bausteine im Betrieb") // the icons are on, so the tab line has a glyph
}

// hintsOf waits until the action bar of the open tab shows the button want and none of the others. A frame may arrive in parts, so
// the hints of the tab before can stand beside it for a moment.
func hintsOf(t *testing.T, term *ptytest.Terminal, want string, all ...string) {
	t.Helper()
	expect(t, term, want)
	for _, h := range all {
		if h != want {
			gone(t, term, h)
		}
	}
}

func TestActionBarShowsTheActionsOfTheOpenTabOnly(t *testing.T) {
	term := startDemo(t, "-icons none")
	dialogs := []string{"ask question  ", "rename  ", "show notice  ", "count  "}
	act(t, term, goArea("dialogs"), "A question over the screen")
	hintsOf(t, term, "ask question  ", dialogs...)
	act(t, term, "\t", "(Question)")
	act(t, term, "\x1b[C", "A short input")
	hintsOf(t, term, "rename  ", dialogs...)
	act(t, term, "\x1b[C", "A calm message")
	hintsOf(t, term, "show notice  ", dialogs...)
	act(t, term, goArea("frame"), tabsBody)
	hintsOf(t, term, "quit", dialogs...)
	act(t, term, "\x1b[C", probeBody) // the focus stays on the sub-tab line
	hintsOf(t, term, "count  ", dialogs...)
}

func TestWorkAreaButtonByKeyboardOnly(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("frame"), tabsBody)
	act(t, term, "\x1b[B", "(Tabs)")    // down: tab line to sub-tab line
	act(t, term, "\x1b[C", probeBody)   // right: the Mouse sub-tab
	act(t, term, "\x1b[B", "\n> Count") // down: into the work area, the button shows the focus
	act(t, term, "\r", cardCount1)      // enter triggers it like a click
	act(t, term, "\x1b[A", "(Mouse)")   // up: back to the sub-tab line
	act(t, term, "\r", "\n> Count")     // enter: into the work area again
	act(t, term, "\x1b[C", "\n> Count") // right does not leave the work area
	act(t, term, "\x1b[Z", "(Mouse)")   // shift+tab: back to the sub-tab line
}

func TestBlocksAndOpenersByKeyboardOnly(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("lists"), "types a filter")
	send(t, term, "\x1b[B")           // down: tab line to sub-tab line
	act(t, term, "\x1b[B", "> Basil") // down: into the list, its first row
	send(t, term, "\x1b[A")           // up from the first row: back to the sub-tab line
	gone(t, term, "> Basil")
	act(t, term, "\x1b[C", "Groups") // right on the sub-tab line steps the sub-tab
	act(t, term, "\x1b[D", "types a filter")
	act(t, term, "\r", "> Basil") // enter: into the list again
	send(t, term, "\x1b")         // esc: back to the sub-tab line
	gone(t, term, "> Basil")
	send(t, term, "\x1b[A")                // up: the tab line
	act(t, term, "\x1b[C", "A bed to add") // right on the tab line opens the next tab, the Forms
	act(t, term, "\x1b[C", pickBody)
	act(t, term, "\x1b[B\x1b[B", "> choose bed") // the opener of the tab shows the focus
	act(t, term, "\r", "Choose a bed")           // enter opens it as a click would
}

// pathForms are the navigation forms that name the place as a path.
var pathForms = []string{"pathline", "header"}

func TestNavigationSwitchesByCommand(t *testing.T) {
	term := startDemo(t, "-icons none")
	command(t, term, "navigation", "navigation: pathline")
	expect(t, term, "Overview ▾")
	gone(t, term, "[Overview]")
	command(t, term, "navigation", "navigation: header")
	command(t, term, "navigation", "navigation: choice")
	expect(t, term, "Overview ▾")
	command(t, term, "navigation", "navigation: sidebar")
	expect(t, term, "« Collapse")
	gone(t, term, "Overview ▾")
	command(t, term, "navigation", "navigation: tabs")
	expect(t, term, "[Overview]")
}

// The choice field names the area in the header and opens the list of the areas by enter and by click; a choice
// in it opens that area, and the sub-tab line stays below the header.
func TestChoiceFieldOpensTheListOfAreas(t *testing.T) {
	term := startDemo(t, "-icons none -navigation choice")
	expect(t, term, "Overview ▾")
	expect(t, term, "About")
	gone(t, term, "[Overview]")
	hintsOf(t, term, "menu  ")
	act(t, term, "\r", "All areas") // enter on the field
	act(t, term, "s", pageBody)     // the key of an area chooses it at once
	gone(t, term, "All areas")
	expect(t, term, "Settings ▾")
	expect(t, term, "Look")
	clickOn(t, term, "Settings ▾", "All areas") // a click on the field
	clickOn(t, term, "Frame", tabsBody)
	gone(t, term, "All areas")
	act(t, term, "\x1b[B\x1b[C", probeBody) // down to the sub-tab line, right steps the tab
	act(t, term, "\x1b[A\x1b[C", pageBody)  // up to the field, right opens the next area
	act(t, term, "m", "All areas")
	act(t, term, "\x1b", pageBody)
	gone(t, term, "All areas")
}

func TestNavigationSwitchesInTheSettingsForm(t *testing.T) {
	term := startDemo(t, "-icons none")
	act(t, term, goArea("settings"), pageBody)
	act(t, term, "\x1b[B\x1b[C", lookBody) // down to the sub-tab line, right to the Look tab
	act(t, term, "\x1b[B", "focus:theme")  // into the form
	act(t, term, "\x1b[B\x1b[B\x1b[B\x1b[B\x1b[B", "focus:navigation")
	act(t, term, "\r\x1b[B\r", "navigation: pathline")
	expect(t, term, "Settings ▾")
	expect(t, term, "> path line") // the form keeps the focus and shows the value
	act(t, term, "\r\x1b[B\r", "> path in the header")
	act(t, term, "\r\x1b[A\r", "navigation: pathline")
	act(t, term, "\r\x1b[A\r", "navigation: tabs")
	expect(t, term, "[Settings]")
}

func TestMenuKeyOpensTheAreasOnTheTabForm(t *testing.T) {
	term := startDemo(t, "-icons none")
	hintsOf(t, term, "menu  ")
	act(t, term, "m", "All areas")
	act(t, term, "\x1b[B\r", "PLANT    BED")
	gone(t, term, "All areas")
}

func TestPathOverlaysOpenChooseAndCloseByKey(t *testing.T) {
	for _, form := range pathForms {
		t.Run(form, func(t *testing.T) {
			term := startDemo(t, "-icons none -navigation "+form)
			hintsOf(t, term, "menu  ")
			act(t, term, "\r", "PLACE") // enter opens the choice among the tabs of the area
			gone(t, term, "All areas")
			act(t, term, "\x1b[B\r", "Garden journal")
			gone(t, term, "PLACE")
			if form == "pathline" {
				// Only the line names both sections; the header keeps the current one at this width.
				act(t, term, "\x1b[D", "[Overview ▾]") // the focus moves to the area section
				act(t, term, "\r", "All areas")
				act(t, term, "\x1b", "Garden journal")
				gone(t, term, "All areas")
			}
			act(t, term, "m", "All areas")                             // m opens the overview from anywhere
			act(t, term, strings.Repeat("\x1b[B", 12)+"\r", probeBody) // the sections of Metrics and Icons are rows too
			gone(t, term, "PLACE")
			act(t, term, "m", "All areas")
			act(t, term, "\x1b", probeBody)
			gone(t, term, "PLACE")
		})
	}
}

func TestOverviewKeysChooseAndFold(t *testing.T) {
	for _, form := range pathForms {
		t.Run(form, func(t *testing.T) {
			term := startDemo(t, "-icons none -navigation "+form)
			act(t, term, "m", "All areas")
			expect(t, term, "Settings") // the key of an area stands at its row
			act(t, term, "i", "Language, mouse and right click, as on")
			gone(t, term, "All areas")
			act(t, term, "m", "All areas")
			act(t, term, "a", lookBody) // a tab key chooses at once
			gone(t, term, "All areas")
			act(t, term, "m", "All areas")
			act(t, term, "s", "All areas") // an area with tabs folds, as enter does
			act(t, term, "i", "All areas") // the key of a tab of a folded area does nothing
			act(t, term, "x", "All areas") // a letter without a key does nothing
			act(t, term, "\x1b", lookBody)
		})
	}
}

func TestPathOverlaysOpenAndChooseByClick(t *testing.T) {
	for _, form := range pathForms {
		t.Run(form, func(t *testing.T) {
			term := startDemo(t, "-icons none -navigation "+form)
			open, section := "Overview ▾", "Settings ▾"
			if form == "header" {
				open, section = "About ▾", "Look ▾"
			}
			clickOn(t, term, open, "PLACE")
			if form == "pathline" {
				clickOn(t, term, "Look", lookBody) // the area section opened the overview
			} else {
				clickOn(t, term, "Sample data", "Garden journal") // the only section opened the choice
				clickOn(t, term, "Sample data ▾", "PLACE")
				clickOn(t, term, "About", aboutBody)
				act(t, term, "m", "All areas")
				clickOn(t, term, "Look", lookBody)
			}
			gone(t, term, "PLACE")
			expect(t, term, section)
			// A click on the overlay's key line closes it, and so does one beside it, without running what stands
			// behind: here the menu button of the action bar.
			act(t, term, "m", "All areas")
			clickOn(t, term, "esc back", lookBody)
			gone(t, term, "PLACE")
			act(t, term, "m", "All areas")
			column, row := find(t, term, "menu  ")
			send(t, term, click(column, row))
			gone(t, term, "PLACE")
			expect(t, term, section)
		})
	}
}

func TestPathLeadsDownIntoTheWorkAreaAndBackByKeyboardOnly(t *testing.T) {
	for _, form := range pathForms {
		t.Run(form, func(t *testing.T) {
			term := startDemo(t, "-icons none -navigation "+form)
			send(t, term, "\x1b[B") // the overview has no work area: down stays on the path
			act(t, term, goArea("frame"), tabsBody)
			act(t, term, "\r", "PLACE")
			act(t, term, "\x1b[B\r", probeBody)
			act(t, term, "\x1b[B", "\n> Count") // down: into the buttons
			act(t, term, "\r", cardCount1)
			send(t, term, "\x1b[A") // up: back on the path
			gone(t, term, "\n> Count")
			act(t, term, "\r", "PLACE") // enter on the path opens the choice again
			act(t, term, "\x1b", probeBody)
			gone(t, term, "PLACE")
			act(t, term, goArea("lists"), "types a filter")
			act(t, term, "\x1b[B", "> Basil") // down: into the list block
			send(t, term, "\x1b[A")           // up from its first row: back on the path
			gone(t, term, "> Basil")
			act(t, term, "\t", "> Basil") // tab leads in as well
			send(t, term, "\x1b")         // esc leads out
			gone(t, term, "> Basil")
			act(t, term, "m", "All areas")
		})
	}
}
