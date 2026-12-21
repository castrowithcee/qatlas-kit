// Package snippetpick lets a person choose a stored command from a snippets collection, fills in its
// placeholders and hands the application the finished call. It builds on tui.List, tui.Dialog and tui.Form and
// on package snippets, and it never runs a command: that is the application's part. It lives beside snippets, not
// in tui, since it carries embedded help pages, which no application with a terminal user interface should carry
// unasked.
//
// # The picker
//
// New returns a Picker for the collection snippets.File.Load returned. The list shows each snippet with its
// name, command and tags. Every typed character filters, over name, command and tags alike and whatever the
// case, also where a narrow terminal leaves the tags out. The arrow keys and the mouse mark a row, enter or a
// click on the marked row takes it, and the back key clears the filter and, without one, cancels. Spec.Filter
// sets the text the filter starts with.
//
// Where the command has {{name}} placeholders, the picker asks for each name once, in the order of first use,
// and the back key goes one question back. A snippet with Confirm set then shows the finished line and waits for
// an answer; enter answers nothing there. The result is a Result: the snippet, the values, the script and
// arguments of snippets.Script and the line of snippets.Line with the position of the first {}.
//
// Spec.Entries are the names the application hands over for {}, such as the selected files. A snippet with a
// Files pattern is offered only if an entry matches it, and {} then stands for the matching entries; the pattern
// is matched with path.Match against the part of each entry after its last slash or backslash. Without a
// pattern {} stands for every entry, also for none. A snippet with an invalid pattern or a placeholder in quotes
// is not offered, and the list counts such snippets above the rows.
//
// A missing or empty collection is an empty list that says how the first snippet comes about: with the key of
// Spec.Save where one is set. A collection that cannot be read, or that a newer version wrote, is passed as
// Spec.Err and shown as the reason, in the words of the error with its file and line.
//
// A Picker is a tui.Modal, so it opens on a tui.WindowStack, which answers with Keys.List.Enter once Done and
// Keys.List.Back where it is cancelled. Overlay draws it framed over the screen. View draws it as the content of a
// workspace of any width and height without the alternate screen and without colour: a narrow terminal drops the
// column of tags, a low one the head of the table, and a long command is cut and never the name. The keys of the
// list and of the question are Hints, for a footer.
//
// # Saving a command
//
// NewSaveForm returns a SaveForm, a tui.Modal that saves a command as a snippet with a name, tags, a file name
// pattern, whether to ask first and the key that uses it in the tool named by SaveSpec.Tool. Save writes through
// snippets.File.Apply, or through ApplyFrom where SaveSpec.Seen holds the revision a person saw, so a change made
// meanwhile refuses the save, which then reads the revision again and waits for another. Enter never saves. What
// is wrong shows under its field with the next step, and nothing is written.
//
// # Texts and help
//
// Catalog holds the texts in English and German under the prefix "snippetpick." for the application to merge into
// the catalog it hands tui.NewTranslator. HelpPages are the help of the picker and the form as Markdown pages, the
// topic "snippets" for package helppages, with the screen IDs ScreenID and SaveScreenID. They name the keys of
// tui.ActionBack and tui.ActionSave by placeholder.
//
// # Always enforced
//
// No value ever enters a script or a command: values are arguments, and the line shows each in single quotes, as
// snippets.Script and snippets.Line do. A placeholder in quotes is never offered or saved. Entries, values and
// every text of a snippet pass through the escaping of tui.List, tui.Dialog and tui.Form before they are drawn, so
// control characters never reach the terminal. A snippet that asks first is given only after an answer to its
// question. Nothing is written without the save key, and a file with a newer format or a defect is never written.
// New and NewSaveForm refuse a missing key table or translator, a translator without the texts of Catalog, a key that
// names no action of the key table or that two keys share, and what tui.NewList, tui.NewDialog and tui.NewForm
// refuse.
//
// # Options
//
//   - Spec.Entries: the entries {} stands for and the patterns are matched against. Default: none.
//   - Spec.Filter: the text the filter starts with. Default: empty.
//   - Spec.Save: the action of the key that saves a command, named in the empty list. Default: none, the list says
//     that a command can be saved without naming a key.
//   - SaveSpec.Seen: the revision a change is based on. Default: nil, the snippet is added to whatever the file holds.
//   - SaveSpec.Tool: the tool the key field is for. Default: empty, the form has no key field.
//   - SaveSpec.Command: the command the form starts with. Default: empty.
package snippetpick
