// Package snippetsource holds what a person can see and do with the sources of snippets in a folder of package
// snippetsync, without any user interface: how the own collection and the other sources stand, which actions each one
// allows, and what went wrong with which next step. A program that draws its own windows uses this package alone.
//
// New takes the folder, a *snippetsync.Folder or a program's own Folder around one. Overview returns everything to
// draw as plain data. The actions are methods of Manager. They may take as long as the network does and end when
// their context is cancelled, so call them, and Overview, outside of the code that draws or reads input.
//
// # Sources
//
// The own collection is the source Options.Own. It is not in the list until it is connected or gets a deploy key. All
// other entries of the list are further sources. The tool may name sources of its own in Options.Provided: they are
// shown, off, also while the list does not have them, come into the list when they are turned on, and cannot be removed.
//
// Source.Name is the name of the folder, which the person enters for a new source and which every action takes.
// Source.Title is the name the source gives itself, or else Name.
//
// # Connecting
//
// Connect gives the own collection a remote, Add puts a further source into the list. Both return an Attempt with
// exactly one Outcome: connected, access missing, unknown key of the server, changed key of the server, or failed. A
// person who adds a token with SetToken, a deploy key with DeployKey, or agrees to a key with AcceptHostKey goes on with
// Resume. Abandon gives it up. An attempt that did not connect leaves no silent rest:
//
//   - The own collection gets the address only once its remote was read. Before that the list is as before. If only
//     writing fails after that, the address stays, so the state shows the failure, until Abandon disconnects it.
//   - A further source is in the list from the start, as a deploy key belongs to a listed source. It shows its failure
//     until Abandon removes it, also after a restart, when Sync goes on. Abandon keeps one that holds snippets.
//   - A call that is cancelled leaves the list as it was before the call: a further source that the call added goes,
//     and an address it gave the own collection is taken away. Snippets that had come to the own collection stay.
//
// A token or deploy key that was made stays on the device. Overview names the hosts with a token and marks the sources
// with a deploy key.
//
// # Failures
//
// Every error of an action is a *Problem with a Kind and a Step, which a program turns into its own texts, and with a
// Detail for the person that has no control characters. A token is in no Problem, Overview or Attempt.
//
// # Several actions at a time
//
// A Manager runs one action for each source at a time and refuses a second one with ProblemBusy. Overview marks such a
// source and offers no action for it. Actions of different sources run side by side. Between programs the locks of
// snippetsync put transfers and changes of the list in order, and a name that another program took meanwhile is a
// ProblemNameTaken.
//
// # Before disconnecting and removing
//
// Impact tells what stays and what would be lost, also changes that the remote did not get yet. Remove refuses those
// with ProblemUnsent unless the person said that they may be lost.
//
// # Always enforced
//
// Provided sources and the own collection are never removed. A new source never takes over a folder that holds
// anything already. Tokens are overwritten after SetToken and never returned. Texts of Git, servers and sources lose
// control characters. The checks of snippetsync for addresses, names, keys of servers and secrets hold.
//
// # Options
//
//   - Own: the name of the folder of the own collection. Required.
//   - Provided: sources the tool offers, each with a name and an address. Default: none.
package snippetsource
