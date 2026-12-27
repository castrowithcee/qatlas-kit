// Package snippetpick lets a person choose a stored command, text or script from the sources of package snippetlist,
// fills in its placeholders and hands the application the finished call. It builds on tui.List, tui.Dialog and tui.Form
// and on the packages snippets and snippetlist, and it never runs a command: that is the application's part. It lives
// beside snippets, not in tui, since it carries embedded help pages, which no application with a terminal user
// interface should carry unasked.
//
// # The picker
//
// New returns a Picker for the snippetlist.List in Spec.List, which it loads. What shows and in which order, what a
// search finds and what was used last are the rules of that package. The rows stand in one section for each source, the
// own ones first, with name, kind, content and tags. The content is the first line of a text with the number of further
// ones, such as +2, and the path of a script with its arguments. Every typed character searches, the arrow keys and the
// mouse mark a row, enter or a double click takes it, and the back key clears the search and, without one, cancels.
// Spec.Filter sets the text the search starts with. A line above the rows counts what only the search finds and what
// the filters hide.
//
// Between the search and the rows stand the filters that change something: the source where several have entries, the
// tag where not every entry has the same ones, and the system where an entry is for other systems than Spec.System. That one
// starts with Spec.System, the others with all. A click opens the values of a filter. By key, Keys.Next leads from the
// search to the filters, left and right change a value, enter opens the values, and back returns to the rows. No key
// of the filters types a character, and a character typed there goes to the search.
//
// Spec.Shell names the shell that runs at the target, snippets.ShellSh or snippets.ShellPowerShell. A command for the
// other shell is neither listed nor counted. Without a shell it is sh. Spec.Entries are the names the application hands
// over for {}, such as the selected files. An entry with a files pattern is offered only if one of them matches it, and
// {} then stands for the matching ones; the pattern is matched with path.Match against the part of each name after its
// last slash or backslash. Without a pattern {} stands for all of them, also for none. An entry with an invalid pattern,
// or with a placeholder that package snippets refuses, in quotes or in another place that would not keep its value
// apart, is not offered, and the line above the rows counts it.
//
// The result is a Result: the entry, the values, the call and the line, with the position of the first {} in it.
//
// # The values
//
// Where the entry has {{name}} placeholders, a page holds all of them, each name once in the order of first use: a field
// that begins with the default, the choices of the variable below it and its comment. A click on a choice puts it into
// the field. By key, down leads from the field to its choices, left and right mark one, and enter or Keys.Next takes it.
// Any other text is as good, and a character typed while a choice is marked goes to the field. A value may stay empty.
// A value whose default or choice has several lines keeps them.
//
// Above the fields stands the finished line as the values are now, with a cut to a few rows around the value of the
// focused field. The functions of package snippets that give the result make it too. A value that is still empty shows
// as its placeholder there, such as '{{name}}', and is empty in the result.
//
// Enter goes to the next field, and in the last one, as the button Use from everywhere, it takes the entry. Every value
// can be changed until then. The back key leads to the list, and choosing the same entry again brings the values
// back. From the question that may follow it leads to the values. The fields scroll with the focus, also in the window,
// while the name of the entry, the finished line and the buttons stay. Where the entry changed meanwhile, the values of
// the names it still has stay, those of the others go, and the page opens again at the first new name.
//
// # Scripts
//
// A script gives the call of snippets.StoredScript.Call and the line of StoredScript.Line. {{script:path}} in a snippet
// stands for the file of that script in its source. Both take the file on this computer. For another one Spec.Target
// says where the script lies there, and bringing it there is the application's part. Without Spec.Target nothing that
// needs a script is given for another system. An entry whose script the source does not hold has a warning in its row,
// and choosing it explains that instead of giving a call. The same holds for a script with damaged metadata.
//
// # Asking before it is given
//
// Spec.Runs says that the application runs the result at once. snippetlist.List.Check then decides, right before the
// picker is done, whether to ask. For an entry of others whose content nobody agreed to yet, the question names the
// source and holds the finished line, the text as it is stored and every script it runs, with numbered lines and every
// space kept. The answer that gives the entry counts only once all of that was on screen, and until then shows the next
// part. It is remembered with List.Confirm, so the same content is not asked about again. What changed since it was
// loaded, before or during the question, is loaded and shown anew, also for an own entry. What cannot be read is not
// given. Where the agreement cannot be remembered, the entry is given and the next run asks again.
//
// Without Spec.Runs the application puts the line where a person sees it before it runs, and nothing of others is asked
// about. An entry with confirm set shows its finished line and asks every time, in both cases. Enter answers neither
// question.
//
// The picker remembers with List.Used that an entry was given. Where that cannot be written the result stays.
//
// # What is missing or damaged
//
// Without an entry of its own the list says how the first one comes about: with the key of Spec.Save where one is set. A
// source that cannot be read, a damaged file in one and a damaged file of use take nothing else with them. The line
// above the rows names the first of each kind and counts them. Where the list of the sources itself cannot be read, or
// a newer version wrote it, the reason stands in place of the rows, in the words of the error.
//
// A Picker is a tui.Modal, so it opens on a tui.WindowStack, which answers with Keys.List.Enter once Done and
// Keys.List.Back where it is cancelled. Overlay draws it framed over the screen. View draws it as the content of a
// workspace of any width and height without the alternate screen and without colour: a narrow terminal drops the
// columns of the tags and the kind and puts the filters behind one button, a low one drops the head of the table, the line
// above the rows and then the filters, and a long content is cut and never the name. The keys of the list, of the
// values and of the question are Hints, for a footer, which View does not draw; Shell draws them in one row.
//
// # In the shell
//
// Shell runs the picker as a small program under the input line of a shell, as a tool's snippet command does. It
// does not take the screen: Bubble Tea draws at most ShellSpec.Rows rows below the cursor, fewer in a low
// terminal, and once the program ends they are gone, so what stood above them stays as it was. A narrow terminal
// and one without colour draw the same list as View does, since Shell hands it the width and the height it has.
// Spec.Filter is the start of the search, the words of the call. A single hit is only marked, and enter takes
// it. The page of the values takes one row for each there, whatever Spec.FieldLook says. Where the rows do not hold all
// of them, only the field with the focus shows its choices and its comment and the page scrolls, with the finished line
// and that field in sight as long as both fit. The last row holds the keys of Picker.Hints,
// which View leaves to the application, and drops the hints with the highest priority number first where they
// do not fit.
//
// After the choice the finished line stands under a title as text to edit: Result.Line, with the cursor where its
// first {} is, or at its end, and the keys of a text field (left, right, home, end, up and down by row,
// backspace, delete, ctrl+w, ctrl+u, ctrl+k, typing and pasting). Enter hands the line over, the back key
// ends without one, as it does in the list, and so does ctrl+c. The line wraps at the width of the terminal. It
// is handed over only once every row of it was on screen since the text last changed: where enter finds a row
// unseen it scrolls to it and says so, instead of returning, so a line wider than the room is read to its end
// first. Every character is drawn escaped, as in the list, while the line returned is the text as it stands. With
// Spec.Runs the entry is checked once more when the line leaves, and one that changed is shown and asked about again in
// place of the line. Only a line that leaves counts as a use.
//
// An interactive shell such as zsh may read a comment in the line as code, and with an apostrophe there a value would
// stand outside of its quotes. So Shell gives no command for sh that snippets.CheckTyped refuses and says why when the
// entry is chosen. A window gives it: an application that puts Result.Line into the input line of a shell calls
// CheckTyped itself.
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
// apart is never offered or saved. Entries, values and every text of a snippet pass through the escaping of tui.List,
// tui.Dialog and tui.Form before they are drawn, so control characters never reach the terminal. That holds for the
// names of sources, IDs, tags, comments, defaults, choices and errors too, and a byte that is no text shows as its two
// digits. A source of others
// stands with the name it has on this device beside the one it gives itself. An entry that asks first is given only
// after an answer to its question, and with Spec.Runs a content of others only after a person had all of exactly this
// content on screen and agreed. In the shell no value stands after a comment that the shell may read as code. No value
// is stored. Nothing is written without the save key, and a file with a newer
// format or a defect is never written. New refuses a missing list and an unknown system. New and NewSaveForm refuse a
// missing key table or translator, a translator without the texts of Catalog, a key that names no action of the key
// table or that two keys share, and what tui.NewList, tui.NewDialog and tui.NewForm refuse.
//
// # Options
//
//   - ShellSpec.Rows: the most rows the list takes under the input line, its key line included. Default: ShellRows, 12.
//   - ShellSpec.Styles: the look of the rows. Default: the zero Styles, without colour.
//   - Spec.Entries: the entries {} stands for and the patterns are matched against. Default: none.
//   - Spec.Filter: the text the search starts with. Default: empty.
//   - Spec.Runs: the application runs the result at once, so a content of others is checked and shown first. Default:
//     false, the application lets a person see the line before it runs.
//   - Spec.System: the system of the target. Default: empty, it is not known and nothing is left out for it.
//   - Spec.Target: where a script lies and which system runs it. Default: nil, its file in the source on this computer.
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
