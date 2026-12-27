// Package snippetmanage shows the sources of snippets of package snippetsource and lets a person connect the own
// collection to a repository, add further ones, turn them on and off, transfer, disconnect and remove them, and give
// this device access to a repository. It builds on tui.Form, tui.Dialog and tui.ScrollArea and decides nothing
// itself: what a source allows, what went wrong and what helps comes from snippetsource. It lives beside snippets,
// not in tui, like package snippetpick.
//
// # The panel
//
// New returns a Panel. It is a tui.Modal: Open shows it as a window of a tui.WindowStack, and an application may as
// well draw it with View as a page of its settings, hand it keys and clicks and call Start when it comes into view
// and Close when it goes. The back key on the overview gives Keys.Form.Back, on which the application leaves.
//
// The overview shows the own collection with its number of snippets, folder, repository and how it stands in words,
// and Connect repository, Sync now and Disconnect. Below it every further source stands with name, address, what this
// device may do there, a switch and Remove, followed by Add repository and, for each host with a token on this
// device, a row without its value and with Remove. Up, down, tab and the mouse move over the buttons, enter, the
// toggle key or a click run one.
//
// Up at the first control is left to the application, as above the first field of a form.
//
// A question is framed with its buttons, in the window and on a page. Where it does not fit, its answers stand in the
// hints.
//
// HelpPages are the help of the panel as a Markdown page, the topic "sources" for package helppages, with the screen ID
// ScreenID. An application hands them to tui.HelpSpec.Pages beside its own pages.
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
// shows with Cancel. A connection that stops shows why and what to do, with what gives access, Try again, Give up,
// which takes back what it left, and Later, which leaves it as the source then shows it. Closing the panel does the
// same as Later.
//
// # Access and keys of servers
//
// Where a connection lacks access, or may only read, the reason is followed by a choice between a token and a deploy
// key. A token is typed into a masked field with a note that it lies on this device only and counts for every
// repository on that host which it may open; a user name is optional. White space around it is removed and an empty
// one is refused at the field. The field is emptied when the form is sent, left or closed, and when a reply of an
// action that was given up arrives. What was typed is in no state, message or screen of the panel, so a token that
// could not be stored is entered again.
//
// The deploy key is made or read in the background and shown in full, with what to add it as, Copy key, which hands
// it to the clipboard with tea.SetClipboard, and Check again. For an unknown key of a server the host, type and
// fingerprint are shown. Trusting it is a button of its own that no key runs by default, and the connection goes on
// after it. A changed key shows a warning and offers no consent.
//
// A source with such a problem has Give access or Check server key on the overview, also after a restart, and one
// with a deploy key on this device and no problem has Show deploy key. These end in a transfer. A token or key that
// the server did not let in is named beside the choice.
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
