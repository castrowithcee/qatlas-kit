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
// double click takes it, and the back key clears the filter and, without one, cancels. Spec.Filter
// sets the text the filter starts with.
//
// Spec.Shell names the shell that runs at the target, snippets.ShellSh or snippets.ShellPowerShell. The list
// shows only the snippets written for it, and a snippet of the other shell is neither listed nor counted. Without
// a shell it is sh, so a collection without the key behaves as before.
//
// Where the command has {{name}} placeholders, the picker asks for each name once, in the order of first use,
// and the back key goes one question back. A snippet with Confirm set then shows the finished line and waits for
// an answer; enter answers nothing there. The result is a Result: the snippet, the values, the script and
// arguments of snippets.Script and the line of snippets.Line with the position of the first {}. For a
// PowerShell snippet the Result holds the arguments and the environment entry of snippets.PowerShell instead of
// Script, and the line of snippets.LineFor.
//
// Spec.Entries are the names the application hands over for {}, such as the selected files. A snippet with a
// Files pattern is offered only if an entry matches it, and {} then stands for the matching entries; the pattern
// is matched with path.Match against the part of each entry after its last slash or backslash. Without a
// pattern {} stands for every entry, also for none. A snippet with an invalid pattern or with a placeholder that
// package snippets refuses, in quotes or in another place that would not keep its value apart, is not offered, and
// neither is one that refers to a script, which only a snippets.Source holds. The list counts such snippets above the
// rows.
//
// A missing or empty collection is an empty list that says how the first snippet comes about: with the key of
// Spec.Save where one is set. A collection that cannot be read, or that a newer version wrote, is passed as
// Spec.Err and shown as the reason, in the words of the error with its file and line.
//
// A Picker is a tui.Modal, so it opens on a tui.WindowStack, which answers with Keys.List.Enter once Done and
// Keys.List.Back where it is cancelled. Overlay draws it framed over the screen. View draws it as the content of a
// workspace of any width and height without the alternate screen and without colour: a narrow terminal drops the
// column of tags, a low one the head of the table, and a long command is cut and never the name. The keys of the
// list and of the question are Hints, for a footer, which View does not draw; Shell draws them in one row.
//
// # In the shell
//
// Shell runs the picker as a small program under the input line of a shell, as a tool's snippet command does. It
// does not take the screen: Bubble Tea draws at most ShellSpec.Rows rows below the cursor, fewer in a low
// terminal, and once the program ends they are gone, so what stood above them stays as it was. A narrow terminal
// and one without colour draw the same list as View does, since Shell hands it the width and the height it has.
// Spec.Filter is the start filter, the search words of the call. A single hit is only marked, and enter takes
// it, then the questions of the snippet follow as in a window. The last row holds the keys of Picker.Hints,
// which View leaves to the application, and drops the hints with the highest priority number first where they
// do not fit.
//
// After the choice the finished line stands under a title as text to edit: Result.Line, with the cursor where its
// first {} is, or at its end, and the keys of a text field (left, right, home, end, up and down by row,
// backspace, delete, ctrl+w, ctrl+u, ctrl+k, typing and pasting). Enter hands the line over, the back key
// ends without one, as it does in the list, and so does ctrl+c. The line wraps at the width of the terminal. It
// is handed over only once every row of it was on screen since the text last changed: where enter finds a row
// unseen it scrolls to it and says so, instead of returning, so a line wider than the room is read to its end
// first. Every character is drawn escaped, as in the list, while the line returned is the text as it stands.
//
// Shell returns the line and whether it was chosen. It never runs the line and does not know the name of a
// command that calls it. The rows are drawn to the writer it is given, not to standard output, so a tool whose
// output a shell captures hands it the terminal. The mouse is not read.
//
// # Saving a command
//
// NewSaveForm returns a SaveForm, a tui.Modal that saves a command as a snippet with a name, tags, a file name
// pattern, whether to ask first, the shell (sh or PowerShell, sh by default, saved only for PowerShell) and the
// key that uses it in the tool named by SaveSpec.Tool. Save writes through snippets.File.Apply, or through
// ApplyFrom where SaveSpec.Seen holds the revision a person saw, so a change made meanwhile refuses the save,
// which then reads the revision again and waits for another. Enter never saves. What is wrong shows under its
// field with the next step, and nothing is written.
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
// snippets.Script and snippets.Line do. A placeholder in quotes or in another place that would not keep its value
// apart is never offered or saved. Entries, values and every text of a snippet pass through the escaping of
// tui.List, tui.Dialog and tui.Form before they are drawn, so
// control characters never reach the terminal. A snippet that asks first is given only after an answer to its
// question. Nothing is written without the save key, and a file with a newer format or a defect is never written.
// New and NewSaveForm refuse a missing key table or translator, a translator without the texts of Catalog, a key that
// names no action of the key table or that two keys share, and what tui.NewList, tui.NewDialog and tui.NewForm
// refuse.
//
// # Options
//
//   - ShellSpec.Rows: the most rows the list takes under the input line, its key line included. Default: ShellRows, 12.
//   - ShellSpec.Styles: the look of the rows. Default: the zero Styles, without colour.
//   - Spec.Entries: the entries {} stands for and the patterns are matched against. Default: none.
//   - Spec.Filter: the text the filter starts with. Default: empty.
//   - Spec.Save: the action of the key that saves a command, named in the empty list. Default: none, the list says
//     that a command can be saved without naming a key.
//   - Spec.FieldLook, SaveSpec.FieldLook: draw the inputs flat, a surface with a line below. Default:
//     tui.FieldsFramed.
//   - SaveSpec.Seen: the revision a change is based on. Default: nil, the snippet is added to whatever the file holds.
//   - Spec.Shell: the shell at the target. Default: empty, sh.
//   - SaveSpec.Shell: the shell the form starts with. Default: empty, sh.
//   - SaveSpec.Tool: the tool the key field is for. Default: empty, the form has no key field.
//   - SaveSpec.Command: the command the form starts with. Default: empty.
package snippetpick
