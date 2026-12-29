// Package tuitest checks the screens of a terminal user interface in tests, so a screen that breaks at a small
// size or in a longer language, a dead key or a button that takes no click fails the test run before a person sees
// it. It is meant for tests only. It knows no application and measures the keys of one against its own key table.
//
// Start runs a model without a terminal. It executes the commands the model returns, as the event loop of Bubble
// Tea does, until nothing is left to load, and only then gives the picture, so a test never sees a screen that is
// still loading. Program.Press, Program.Click and Program.Send go on from there, each again up to the settled picture.
// Program.View, Keys, Mouse and Hints give what the screen shows, its key table, its click targets and its hints.
//
//	func start(t testing.TB, env tuitest.Env) *tuitest.Program {
//		m := newModel(inventedData(), env.ColorProfile(), env.Language)
//		return tuitest.Start(t, m, env, tuitest.Options{
//			Mouse:    func(m tea.Model) *tui.MouseMap { return m.(*model).mouse },
//			Keys:     func(m tea.Model) *tui.Keymap { return m.(*model).pageKeys() },
//			Hints:    func(m tea.Model) []tui.Hint { return m.(*model).hints() },
//			Input:    func(m tea.Model) tui.InputFocus { return m.(*model).input() },
//			Overview: func(m tea.Model) *tui.ActionOverview { return m.(*model).overview() },
//			Look:     func(m tea.Model) string { return m.(*model).theme + " " + m.(*model).language },
//		})
//	}
//
// Check takes the screens of the application, each with an ID and a function that opens it with invented data. It
// draws every one at several sizes from the smallest the application supports, in every language, with and without
// colour, and presses its keys and clicks on it at the smallest and at a wide size. A dialog and a form are screens of
// their own. It reports every violation at once, each with its rule, screen, size and language:
//
//	func TestScreens(t *testing.T) {
//		tuitest.Check(t, tuitest.App{
//			Width: 60, Height: 16, Languages: []i18n.Lang{i18n.English, i18n.German}, Catalogs: catalog(),
//			Screens: []tuitest.Screen{
//				{ID: "hives", Open: start},
//				{ID: "hives/new", Window: true, Open: func(t testing.TB, env tuitest.Env) *tuitest.Program {
//					p := start(t, env)
//					p.Press("n")
//					return p
//				}},
//			},
//		})
//	}
//
// The screens run in parallel, each as a subtest named by its ID, so -run selects them:
//
//	go test -run 'TestScreens/hives/new'
//
// Check presses and clicks whatever a screen offers, also what deletes or sends. Only invented data may stand behind
// it, such as a temporary folder and a client that answers by itself.
//
// # Choosing another key than the standard
//
// tui.StandardActions gives every application the same keys for the same actions, and each application may decide
// otherwise. Check reports such a decision until App.Deviations confirms it with the key used instead and a short
// reason; from then on that key is the standard of this application and is checked like any other. The keys of
// tui.SuggestedActions are suggestions only: whatever an application does with them is never reported.
//
// # The icon standard
//
// CheckIcons reads the key table and the places of an application and reports each icon that is not the one of
// tui.StandardIcons for its meaning, until IconApp.Deviations confirms it with the icon used instead and a short reason.
// It draws nothing and needs no screen:
//
//	func TestIcons(t *testing.T) {
//		tuitest.CheckIcons(t, tuitest.IconApp{
//			Actions:  keyTable(),
//			Meanings: map[tui.ActionID]tui.Meaning{"stack.start": tui.MeaningStart},
//			Places:   []tuitest.IconPlace{{Name: "area/files", Meaning: tui.MeaningFiles, Icon: icons.Folder}},
//		})
//	}
//
// # Always enforced
//
// RuleSize: no line is wider than the terminal and the picture has exactly its height. RuleAnswer: every hint of
// Options.Hints that is an answer (tui.HintAnswer) has a click target on the screen; answers with the same label
// count as one. RuleColor: with NO_COLOR set the picture holds no colour, while bold, underline and reverse may
// stay. An application that shows no colour on any screen without NO_COLOR either fails as well, since it does not
// follow Env and the rule would check nothing.
//
// RuleKey: every key a screen names in a hint, on a click target or in its action overview does something there. A key
// acts when the picture changes, the program gives itself a message, such as a copy, or ends. One that does nothing
// where the screen opens may act after another key of the screen or on another screen that shows the same page in
// another state, such as a list with a ticked entry; a key that acts in none of them is dead.
//
// RuleMouse: every hint of a page has a button that takes a click, at a width that leaves none out; in a window that
// holds for the hints that always stay (tui.HintAlways). Hints with the same label count as one, since they share a
// button. A move (tui.HintNavigation) has no button and needs none. A click on the target of an action does what its key
// does. A target with an item, such as a row of a list, belongs to its part and is only clicked. No click and no turn of the wheel on a target
// or on cells all over the screen panics.
//
// RuleAction: every action of the key table has its short name and its sentence in every language.
//
// RuleStandard: the keys for help, action overview, command line, menu and quit act on every page where nothing is
// typed, those for help and action overview that work while typing on every screen, and the key for back leaves a
// window and what the others opened. RuleLook: no key and no click on the first line changes the theme or the language,
// except on the settings page.
//
// Every check works on the settled picture. Where loading does not end in time, the test fails and names the screen
// and the commands still running. The commands of a batch run at once and their messages arrive in the order the
// commands were given, so a picture does not depend on which one was faster. A screen that opens differently each
// time fails, since a key and a click could not be compared.
//
// Exceptions and deviations can only shrink: one without a reason, listed twice, for an unknown screen or action or
// without a violation fails. The deviations of CheckIcons follow the same rule. With -run only the exceptions of the screens that ran are compared, and a key another
// screen could still prove is only logged.
//
// A program that quits gets no further message. Commands that need a terminal, such as running another program or
// reading the clipboard, do nothing.
//
// # Options
//
//   - Screen.Window: the screen is a dialog, a form or another part over a page, where the keys of a page need not act.
//     Default: it is a page.
//   - Screen.Settings: the page where theme and language are changed, which RuleLook leaves out. Default: not set.
//   - IconApp.Actions and IconApp.Places: what CheckIcons compares. Default: nothing.
//   - IconApp.Meanings: the meanings of actions of the application. Default: only IDs tui.MeaningOf knows.
//   - IconApp.Deviations: icons the application decided against, each with a reason. Default: none.
//   - App.Catalogs: the texts of the application for RuleAction. Default: only the texts of the kit are known.
//   - App.Deviations: standard keys the application decided against, each with a reason. Default: none.
//   - App.Exceptions: violations that exist today, each with its reason. Default: none is excused.
//   - Options.Mouse: the click targets of the frame drawn last. Check needs it. Default: none, Program.Mouse is nil.
//   - Options.Keys: the key table as the open screen sees it, see tui.Keymap.Page. Check needs it. Default: none,
//     Program.Keys is nil.
//   - Options.Hints: what the screen says its keys do: the hints of the part on top, else those of FrameSpec.Footer. Check
//     needs it. Default: none, Program.Hints is empty.
//   - Options.Input: the input focus of the screen, or of the part on top. Check needs it. Default: none.
//   - Options.Overview: the open action overview, nil while none is open. Check needs it where the key table has one.
//     Default: none.
//   - Options.Look: the theme and the language in force, in any form that changes with them. Check needs it.
//     Default: none.
//   - Options.State: what a key and a click must leave alike, for a picture that holds something else each time, such
//     as the place of the last click. Default: the picture.
//   - Options.Ticks: the messages of timers that only move the picture, such as the steps of a wait indicator. They
//     are not delivered, which ends their chain; a timer that goes on otherwise counts as loading without end. The
//     picture still waits for the first one, so a short interval in tests saves time. Default: every message is
//     delivered.
//   - Options.Attach: gets the function that stands for Program.Send of Bubble Tea, for an application that loads
//     outside of commands. Default: not called.
//   - Options.Loading: reports that such loading still runs, so the picture waits for it. Default: only commands
//     are awaited.
//   - Options.Timeout: how long one key or message may take until everything is loaded. Default: zero, ten seconds.
package tuitest
