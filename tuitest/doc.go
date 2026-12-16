// Package tuitest checks the screens of a terminal user interface in tests, so a screen that breaks at a small
// size or in a longer language fails the test run before a person sees it. It is meant for tests only and knows no
// application and no key: it checks properties that hold whatever keys an application chose.
//
// Start runs a model without a terminal. It executes the commands the model returns, as the event loop of Bubble
// Tea does, until nothing is left to load, and only then gives the picture, so a test never sees a screen that is
// still loading. Program.Press and Program.Send go on from there, each again up to the settled picture.
// Program.View, Keys, Mouse and Hints give what the screen shows, its key table, its click targets and its hints.
//
//	func start(t testing.TB, env tuitest.Env) *tuitest.Program {
//		m := newModel(inventedData(), env.ColorProfile(), env.Language)
//		return tuitest.Start(t, m, env, tuitest.Options{
//			Mouse: func(m tea.Model) *tui.MouseMap { return m.(*model).mouse },
//			Hints: func(m tea.Model) []tui.Hint { return m.(*model).hints() },
//		})
//	}
//
// Check takes the screens of the application, each with an ID and a function that opens it with invented data, and
// draws every one at several sizes from the smallest the application supports, in every language, with and without
// colour. A dialog and a form are screens of their own. It reports every violation at once, each with its rule,
// screen, size and language:
//
//	func TestScreens(t *testing.T) {
//		tuitest.Check(t, tuitest.App{
//			Width: 60, Height: 16, Languages: []i18n.Lang{i18n.English, i18n.German},
//			Screens: []tuitest.Screen{
//				{ID: "hives", Open: start},
//				{ID: "hives/new", Open: func(t testing.TB, env tuitest.Env) *tuitest.Program {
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
// # Always enforced
//
// RuleSize: no line is wider than the terminal and the picture has exactly its height. RuleAnswer: every hint of
// Options.Hints that is an answer (tui.HintAnswer) has a click target on the screen; answers with the same label
// count as one. RuleColor: with NO_COLOR set the picture holds no colour, while bold, underline and reverse may
// stay. An application that shows no colour on any screen without NO_COLOR either fails as well, since it does not
// follow Env and the rule would check nothing.
//
// Every check works on the settled picture. Where loading does not end in time, the test fails and names the screen
// and the commands still running. The commands of a batch run at once and their messages arrive in the order the
// commands were given, so a picture does not depend on which one was faster.
//
// Exceptions can only shrink: one without a reason, listed twice, for an unknown screen or without a violation
// fails. With -run only the exceptions of the screens that ran are compared.
//
// A program that quits gets no further message. Commands that need a terminal, such as running another program or
// reading the clipboard, do nothing.
//
// # Options
//
//   - App.Exceptions: violations that exist today, each with its reason. Default: none is excused.
//   - Options.Mouse: the click targets of the frame drawn last. Default: none, so RuleAnswer fails for every answer.
//   - Options.Keys: the key table as the open screen sees it. Default: none, Program.Keys is nil.
//   - Options.Hints: what the screen says its keys do: the hints of the part on top, else those of the footer.
//     Default: none, so RuleAnswer checks nothing.
//   - Options.Ticks: the messages of timers that only move the picture, such as the steps of a wait indicator. They
//     are not delivered, which ends their chain; a timer that goes on otherwise counts as loading without end.
//     Default: every message is delivered.
//   - Options.Attach: gets the function that stands for Program.Send of Bubble Tea, for an application that loads
//     outside of commands. Default: not called.
//   - Options.Loading: reports that such loading still runs, so the picture waits for it. Default: only commands
//     are awaited.
//   - Options.Timeout: how long one key or message may take until everything is loaded. Default: zero, ten seconds.
package tuitest
