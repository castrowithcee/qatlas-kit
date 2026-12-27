// Package snippetmanage shows the sources of snippets of package snippetsource and lets a person connect the own
// collection to a repository, add further ones, turn them on and off, transfer, disconnect and remove them. It builds
// on tui.Form, tui.Dialog and tui.ScrollArea and decides nothing itself: what a source allows, what went wrong and
// what helps comes from snippetsource. It lives beside snippets, not in tui, like package snippetpick.
//
// # The panel
//
// New returns a Panel. It is a tui.Modal: Open shows it as a window of a tui.WindowStack, and an application may as
// well draw it with View as a page of its settings, hand it keys and clicks and call Start when it comes into view
// and Close when it goes. The back key on the overview gives Keys.Form.Back, on which the application leaves.
//
// The overview shows the own collection with its number of snippets, folder, repository and how it stands in words,
// and Connect repository, Sync now and Disconnect. Below it every further source stands with name, address, what this
// device may do there, a switch and Remove, followed by Add repository and, for each host with a token on this device,
// a row without its value and with Remove. Up, down, tab and the mouse move over the buttons, enter, the toggle key or
// a click run one.
//
// # Commands
//
// Every call of the manager is a tea.Cmd with a context that the panel cancels. Start and Open return one, the
// application runs TakeCmd after every input and hands every message to Handle. A reply of an action that was
// cancelled, replaced or closed away changes nothing on the screen but reads the state again. A running action shows
// a spinner and Cancel in its place and leaves the other sources free. Spec.Changed runs in Handle after an action
// that may have changed the sources.
//
// # Connecting
//
// The form to connect or add checks the input with snippetsource.Manager.CheckInput. An address that another source
// has is a hint, which sending again passes. The name follows the address until the person changes it. The progress
// shows with Cancel. A connection that stops shows why and what to do, with Try again, Give up, which takes back what
// it left, and Later, which leaves it as the source then shows it. Closing the panel does the same as Later.
//
// # Disconnecting and removing
//
// Both ask first and say what stays and what goes. The answer of the enter key is Cancel. Removing a source with
// changes that were never sent asks a second time.
//
// # Texts
//
// Catalog holds every text in English and German, one for each snippetsource.Kind and snippetsource.Step. Texts of
// sources, servers and Git are drawn without control characters, and a detail is cut after a few lines.
//
// # Always enforced
//
// Nothing is removed or disconnected without a question, and nothing that was never sent without a second one. No key
// that types sends a form. Foreign text never reaches the terminal as control characters. No call of the manager runs
// while drawing or reading input.
//
// # Options
//
//   - Keys: the actions of the key table. Required.
//   - Manager: the sources. Required.
//   - Changed: hears that the sources may have changed. Default: none.
package snippetmanage
