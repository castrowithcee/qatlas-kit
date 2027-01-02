// Package snippetpick lets a person choose a stored command, text or script from the sources of package snippetlist,
// fills in its placeholders and hands the application the finished call. In a form a person also writes new ones and
// changes those there are. It builds on tui.List, tui.Dialog and tui.Form and on the packages snippets and snippetlist,
// and it never runs a command: that is the application's part. It lives beside snippets, not in tui, since it carries
// embedded help pages, which no application with a terminal user interface should carry unasked.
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
// other shell is neither listed nor counted, and one for bash or zsh counts as one for sh. Without a shell it is sh.
// Spec.Entries are the names the application hands over for {}, such as the selected files. An entry with a files
// pattern is offered only if one of them matches it, and {} then stands for the matching ones; the pattern is matched
// with path.Match against the part of each name after its last slash or backslash. Without a pattern {} stands for all
// of them, also for none. An entry with an invalid pattern, or with a placeholder that package snippets refuses, in a
// place that would not keep its value apart, is not offered, and the line above the rows counts it.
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
// as its placeholder there, such as '{{name}}' or $'{{name}}', and is empty in the result.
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
// needs a script is given for another system. An entry whose script the source does not hold has a warning in its row.
// Choosing it opens the form at the choice of another script where the picker may change it, else it explains that
// instead of giving a call. A script with damaged metadata is explained too.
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
// Without an entry of its own the list says how the first one comes about: with the key of Keys.New where one is set. A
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
// it. The page of the values takes one row for each there. Where the rows do not hold all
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
// stand outside of its quotes. A ! or ^ that it takes for its history can do the same. So Shell
// gives no command for sh that snippets.CheckTyped refuses and says why when the entry is chosen. A window gives it:
// an application that puts Result.Line into the input line of a shell calls CheckTyped itself.
//
// Shell returns the line and whether it was chosen. It never runs the line and does not know the name of a
// command that calls it. The rows are drawn to the writer it is given, not to standard output, so a tool whose
// output a shell captures hands it the terminal. The mouse is not read.
//
// # The form
//
// With the four keys Keys.New, Edit, Save and Toggle the picker opens a form itself: New for a new entry and Edit for the
// marked one, by key and as buttons of its window. An application needs nothing else for it. After a save the list shows
// the new content with the entry marked, and takes away the search and the filters only where they hide it. Spec.Saved
// hears of each entry written, such as to record it with snippetsync.Folder.Commit. The shell has no form.
//
// NewSaveForm returns the same form as a tui.Modal of its own, for an application that saves the command a person just
// typed. It answers with the save key once the entry is written and with the back key once the person leaves.
//
// The form has the name, the kind (command, text or script), the text of several lines, the tags with those there are
// as suggestions, the systems, the shell of a command (sh in general, bash, zsh or PowerShell), the pattern, whether to
// ask first, and the key in Spec.Tool. A script has its path below the folder of the scripts and its arguments beside
// its content. A snippet does not become a script afterwards, nor a script a snippet. Each {{name}} in the text, or in
// the arguments of a script, has a comment, a default and choices as soon as it is typed. They go with the name and
// come back with it while the form is open.
//
// A new entry goes to the own source. Where Spec.Writable names further ones, a choice of all of them stands in the
// form, with the first own one chosen. Without Writable only own sources are written. Changing an entry of a source
// that takes no change makes an own version: a new file in an own source with the comments and unknown keys of the
// original and with replaces, so it takes the place of the original, which stays as it is. It begins in the language of
// the list and has no translations. The form says so. An own version that refers to scripts only the other source holds
// is refused until each reference names an own script. They are not copied along, since an own script runs without the
// question that one of others needs. Nor can a script that is no text become an own version, as nobody could see it.
//
// The form shows and changes the original of an entry, whatever the language of the list. A change keeps everything the
// form does not show: translations, comments and unknown keys of the file, replaces, the keys of other tools, and help
// for names the text does not have. A field that cannot show a value as it is, such as a tag that stands there twice,
// changes it only if the person changes that field. Saving without a change writes nothing. The content of a script
// that is no text is not shown and never changes.
//
// If the file changed since the form was opened, nothing is written and all input stays. What the person did not touch
// then shows the new content, and a field both changed says what the other one put there. Only a further save writes.
// If the file is gone, a further save adds the entry anew.
//
// A new script never takes a path in use. A changed path renames the script with every reference to it in its source. A
// change of path, content and metadata of a script takes several files. If one cannot be written, the form says that only
// a part is saved, and a further save goes on from there.
//
// A reference to a script the source does not hold has a warning and a choice of those there are, which changes every
// such reference in the text. A comment that a shell may read as code, or a ! or ^ it may take for its history, has a
// warning too, since a window can still use the command. So has a syntax error that snippets.Snippet.CheckSyntax finds for
// the chosen shell, with its line and character, and a command for sh in general that only bash or zsh reads, with the
// shell to choose. They follow what is typed and chosen, and none keeps the entry from being saved. Where a field
// looks like a password or a token to snippetlist.LooksSecret, saving asks first and names {{token}} as the way to
// have it asked for. The answer counts for exactly this content. Leaving with changes asks once.
//
// # Texts and help
//
// Catalog holds the texts in English and German under the prefix "snippetpick." for the application to merge into
// the catalog it hands tui.NewTranslator. HelpPages are the help of the picker and the form as Markdown pages, the
// topic "snippets" for package helppages, with the screen IDs ScreenID and SaveScreenID. Picker.Screen tells which of
// them is that of what is open. They name the keys of tui.ActionBack and tui.ActionSave by placeholder.
//
// # Always enforced
//
// No value ever enters a script or a command: values are arguments, and the line shows each quoted, as snippets.Script
// and snippets.LineFor do. A placeholder in a place that would not keep its value apart is never offered or saved.
// Entries, values and every text of a snippet pass through the escaping of tui.List, tui.Dialog and tui.Form before
// they are drawn, so control characters never reach the terminal. That holds for the names of sources, IDs, tags,
// comments, defaults, choices and errors too, and a byte that is no text shows as its two digits. A source of others
// stands with the name it has on this device beside the one it gives itself. An entry that asks first is given only
// after an answer to its question, and with Spec.Runs a content of others only after a person had all of exactly
// this content on screen and agreed. In the shell no value stands after a comment that the shell may read as code,
// and none with a ! or ^ that it may take for its history. No value is stored. The form writes nothing without
// the save key and never with enter, never over a change it did not show, and never into a source of others that
// Spec.Writable does not name. A file with a newer format or a defect is never written. New refuses a missing list
// and an unknown system. New and NewSaveForm refuse a missing key table or translator, a translator without the
// texts of Catalog, a key that names no action of the key table or that two keys share, and what tui.NewList,
// tui.NewDialog and tui.NewForm refuse.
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
//   - Keys.New, Edit, Save, Toggle: the keys of the form. Default: none, the picker has no form.
//   - Spec.Writable, SaveSpec.Writable: which sources of others take changes. Default: nil, only own ones do.
//   - Spec.Tool, SaveSpec.Tool: the tool the key field is for. Default: empty, the form has no key field.
//   - Spec.Saved: hears of every entry the form wrote. Default: nil.
//   - SaveSpec.Entry: the entry to change. Default: nil, a new one.
//   - Spec.Shell: the shell at the target. Default: empty, sh.
//   - SaveSpec.Shell: the shell the form starts with. Default: empty, sh.
//   - SaveSpec.Command: the command the form starts with. Default: empty.
package snippetpick
