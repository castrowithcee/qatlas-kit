// Package doctorview shows the findings of package doctor in a terminal user interface built with package
// tui, and repairs a finding only after a person confirmed its plan, or asked for a harmless repair, through an
// executor the application supplies. It holds the mechanism only: the checks, their texts and the way a repair
// is carried out, such as with sudo, are the application's. It is a package of its own so that neither tui nor
// doctor depends on the other.
//
// An application creates a View with New from a Spec, the key table and a translator. Spec.Check runs the
// checks, as doctor.Registry.Run does: without IDs every check, with IDs only those. Spec.Repair carries out
// the repair of one finding. Keys names the actions of the key table the view reads: the keys of the list,
// Recheck, and, with a repair function, Repair and the answers Confirm and Cancel. Actions gives ActionRepair
// with its default key "F", which is no key of tui.StandardActions; tui.ActionReload suits Recheck. The texts
// live in Catalog under the prefix "doctorview.", in English and German; the application merges them into
// the catalog it hands tui.NewTranslator, and New refuses a translator without them.
//
// The view has the shape of the tui parts that run work: Update reads a key, Act runs an action for a click
// on a button of the action bar or for a command, and Click reads a MouseResult of a target the
// view drew; each returns a tea.Cmd, nil for none, and whether it handled the input. A key or click the view
// does not handle, such as back without a filter, is the application's. Run starts a run of every check, for
// the application to call when it opens the view. The checks and the repair run in the tea.Cmd, never in
// Update; the application hands every message to Handle, which reports whether it was the view's. Each run
// carries a token, so the message of an earlier run or of another view changes nothing. While a run is under
// way the line below the summary says so, and neither another run nor a repair starts.
//
// View draws, in the workspace the application gives it, the summary with the mark, word and count of every
// severity, the line of the run under way or of the last result, the list of findings and, below it, the
// details of the marked finding. The list holds a row per finding, ordered by severity, error, warning,
// unchecked, info and ok, and within one severity in the order of the report; a severity the package does
// not know stands first under its own name. Its columns are the severity as a mark and a word, so it reads
// without colour, the subject, or the ID where a finding has none, the area and, with a repair function,
// whether a repair is available and needs root. The filter of the list, started with Keys.List.Search,
// matches the severity in the language of the view and in English, the subject, the area and the ID, so
// typing an area or a severity filters by it. The details show the ID, the area, the cause, the next step,
// the reason of an unchecked finding and the plan of a repair: its sentence, the exact commands or file
// changes and whether it needs root. An empty list says that no check ran yet or that none reported a
// finding, with the key that runs the checks; a filter without a match names the key that clears it.
//
// BarActions gives repair, where the marked finding has a repair and the view has an executor, and check
// again, both only while no run is under way, for FrameSpec.Bar; Hints gives the same actions and the keys of
// the list for FrameSpec.Footer, and the frame draws each once. A click on such a button reports its action, which the application hands to Act,
// so a click does what the key does. Repair runs a repair marked doctor.Repair.Harmless at once, as Confirm
// does below; for any other it opens a question as a tui.Dialog: the question with the subject,
// the sentence on what follows, with root rights where the repair needs them, and the plan as its details.
// Confirm runs the repair with Spec.Repair in a tea.Cmd and then the check of the finding again with
// Spec.Check and its check ID; its findings replace those of that check in the list, the others keep theirs,
// and the result line says whether the repair ran or failed, with the error, and what the check reports now.
// Check again runs every check. While the question is open, Confirming is true and the view takes the keys,
// clicks and wheel notches of the question; the application draws ModalOverlay over the screen, or ModalView
// in the workspace and Hints in the action bar where that does not fit, and passes the targets of the question
// alone. An application with a tui.WindowStack calls OpenQuestion after every input it gave the view instead: the
// stack draws the question, gives it its input and returns the tea.Cmd of a confirmed repair.
//
// HelpPages are the help of the view as Markdown pages in English and German, the topic "doctor" for package
// helppages: the list, the marks of the severities, the filter, the repair with its question, and the check
// that follows a repair. They name keys by placeholders: the table of the application must hold the actions
// ActionRepair, tui.ActionReload, tui.ActionSearch, tui.ActionBack and tui.ActionCommand, or tui.NewHelp
// refuses the pages. The application hands them to tui.HelpSpec.Pages together with its own pages, for example
// in a file system that lists both trees, and opens them with tui.Help.OpenScreen and ScreenID.
//
// Command gives the entry of a tui.CommandLine that opens the view, the name "doctor" of kind tui.CommandGo for
// ActionOpen, available everywhere; the application adds it to its CommandLineSpec, may change name, kind, action and
// availability, and opens the view when the action comes.
//
// # Always enforced
//
// No repair runs without a person asking for it, and none runs by itself after a check. A repair not marked
// doctor.Repair.Harmless runs only after a confirmation: Spec.Repair is called for it only after the answer
// Confirm to the open question of that finding, by its key, its button or Act while the question is open.
// Cancel, back and every other key close or keep the question and run nothing; enter answers nothing, since the question has no
// default; a click beside the question does nothing, since the confirming answer is the destroying one of
// the dialog and so no click outside its frame answers it. Only the confirming button is drawn in the colour
// of danger. Without Spec.Repair the view has no repair action, column or button. The package never calls
// doctor.Repair.Run; only the application's executor may.
//
// A panic of Spec.Check or Spec.Repair, and an error of either, is shown as the result, never a crash; after a
// failed repair the check runs again anyway. A run or a repair never starts while another is under way.
//
// Every text of a finding, of its repair and of an error passes through tui.Escape, or the escaping of
// tui.List, tui.Dialog and Styles.Panel, before it is drawn, so control characters and escape sequences
// never reach the terminal and a line break in a finding starts no new line. The view shows texts as it
// gets them otherwise: doctor.Registry redacts the texts of a finding, and the executor returns errors
// without secrets.
//
// New refuses a missing key table, translator or check function, a translator without the texts of Catalog,
// a key that names no action of the key table or that two keys of the view share, a repair function without
// the keys Repair, Confirm and Cancel, those keys without a repair function, and what tui.NewList and
// tui.NewDialog refuse.
//
// # Options
//
//   - Spec.Repair: the executor of a repair. Default: nil, the view shows findings and runs checks but offers
//     no repair.
//   - Keys.Repair, Confirm, Cancel: the keys of the repair and its answers, set together with Spec.Repair.
//     Default: empty, no repair.
//   - Spec.FieldLook: draws the search field flat, a surface with a line below. Default: tui.FieldsFramed.
//   - Command: the name, kind, action and availability of the entry of the command line. Default: "doctor",
//     kind tui.CommandGo, ActionOpen without a key, available everywhere.
//   - OpenQuestion: puts the question of a repair on a tui.WindowStack. Default: not called, the application draws
//     the question and gives it its input. Its cancelled function runs when the question closes without a repair;
//     default: nil, nothing runs.
package doctorview
