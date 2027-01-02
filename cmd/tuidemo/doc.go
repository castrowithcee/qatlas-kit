// Command tuidemo shows the terminal building blocks of the kit at work, with invented sample data. It is not a
// template for an application: its layout, areas and contents exist only to compare variants, while its fixed
// keys, header, footer and settings follow AGENTS.md in the root of the module, which to read before
// building on the kit.
//
// The demo has a frame with product name, a sidebar with the areas and their tabs, a header that shows the invented running
// version or the step to a newer release beside the name and at its right what runs or failed, a bar at the top with the buttons of the page, the action
// overview and the help, a key table, mouse support, dialogs and questions, help, explanations, commands, and settings for theme, language,
// icons, pictures, mouse and the form of the navigation, in a window or as a page. It is a workbench to try and compare variants of the blocks, not a program to install; start
// it from a checkout of the module:
//
//	go run ./cmd/tuidemo
//
// Optional flags set the start values of the settings: -theme, -language (english, deutsch or system), -icons
// (unicode, nerdfont or none), -pictures=false, -navigation (sidebar, the default, tabs, pathline, header or choice) and -mouse=false; -tooltip sets how long
// the pointer rests before a tooltip shows, 0 for none. The kit checks the
// values and an invalid one ends the program with an error that names it. The settings keep their values in
// memory only; the program reads and writes no configuration file.
//
// The status bar holds two entries of the program beside the ready ones: at the left the invented watering reminders,
// which a click or the command reminders switches between on and off with another word, icon and colour, and at the
// right before the states the temperature of an invented greenhouse. Both have a shorter form and a tooltip.
//
// A run of the sample list that fails shows a toast and stays in the messages: the header counts them, a click
// on the count or N opens the window, where enter leads to the sample list, d takes the marked message out and D
// all of them.
//
// Operation: m opens the action overview with the areas first in every form of the navigation, and q quits, as ctrl+c does where
// no text is typed or selected. The focus stands on the sidebar, with the other forms on the tab line or the sub-tab line, or on the work area of the open tab: its buttons, the focused one led by ">" without colour, or its live block. Tab and
// shift+tab move it through these in turn; down and up step one line at a time, and enter on a tab line leads
// into the work area. Left and right switch tabs only while the focus stands on a tab line. In a narrow
// terminal both lines shorten alike: Settings, Dialogs and the Sample data tab have a short form that the
// inactive tabs take first, then a window around the open tab stands with counters for the hidden tabs, and a
// click on a counter opens the list of the areas or of the tabs of the open area. On the buttons,
// down and up move between them and enter triggers the focused one as a click would. A live block reads the
// keys first while it has the focus, so a letter typed into its filter runs no action; up from its top leads
// back to the sub-tab line, except in the text, the editors, the Markdown text, the log and the chat of the Views tab, where up
// scrolls, selects or moves the cursor. Esc leads back from the buttons and from every block, once the block has nothing of its own left
// to close. A block or a window whose content does not fit has a scroll bar at its right edge: a click beside its thumb
// jumps there, and the thumb can be dragged. The action bar below the header shows the actions of the focused block, or else enter where it acts, and each
// sub-tab adds those of its own actions only. Each is a button with its label after an icon, the most important one first;
// keys that only move or scroll are not shown. What does not fit leaves the bar, and at its right end the action
// overview and the help always stay. The overview lists the actions of the open tab and those that work
// everywhere, each with its key and sentence. Theme, language, icons, pictures, symbol set, mouse, the form of the navigation, the usage line
// and the footer have no key: they are fields of the settings, and each also runs as a command of the action overview as
// theme (theme-back for a step back), language, icons, pictures, symbols, mouse, right-click, navigation, usage and footer.
//
// The About tab has tiles with icons and numbers in element colours, the Colors tab of the Overview area a table of
// every colour of the theme with what it stands for, the File types tab of the Lists area a file list with icons by
// type and the Import tab the outcome of an invented import in green, yellow and red.
//
// The Snippets tab of the Pickers area opens the picker of package snippets/snippetpick over the screen, with
// invented snippets and scripts of three sources, which the program writes into a temporary folder of its own and
// removes at its end: typing searches, tab leads to the filters, enter takes an entry and asks for its values, and
// the finished line is shown and run by nothing. One entry refers to a script that is gone, one is for other systems,
// and what others wrote is shown in full before a person agrees to it. F6 and F7, or the buttons, open the form for a new
// entry and for the marked one. It writes into the temporary folder: the own source and the one of the team take
// changes, and changing an entry of the third makes an own version. One entry is for bash, so the form warns once
// General (sh) is chosen for it. The other way of the picker runs in a shell:
// tuidemo snippets words, with the words as the start filter, draws the list under the input line without taking the
// screen, lets the chosen line be changed, and prints it once enter is pressed on it a second time; esc ends without
// a line.
//
// The settings are the entry Settings at the right end of the tab line, at the bottom of the sidebar, and, as the key
// s of the overview, in the other forms. It opens them in a window over the page, which esc, the close sign or a click
// beside it leaves as it was. Their field "settings form" turns the window into a page of the area and back, at the same
// section; both show the sections Appearance, General, Keys, Snippet sources and Shared garden data. Appearance, General
// and Keys hold the fields of uiprefs.Settings with the form, the usage side and the symbol set of the
// program: each value takes effect at once, in memory only, and a taken key is refused at its field while the one before
// stays in force. Shared garden data holds invented values of a system: they wait for ctrl+s or the save button, and
// leaving with a change asks first. / searches all sections. The commands settings appearance, settings general,
// settings keys, settings sources and settings shared, and the rows of the same names in the action overview, open the
// settings at that section.
//
// The section Snippet sources shows the sources of the same snippets as package
// snippets/snippetmanage draws them: it connects the own collection, adds, switches, transfers, disconnects and removes sources,
// takes a token or a deploy key and asks about the key of a server. Nothing goes over a network. Repositories in the
// temporary folder stand behind the example addresses the tab shows, one of them offered by the demo as a source that
// is off, and no other address is reached. One address wants a token or a deploy key, one has a server with an unknown
// key, one is slow and can be cancelled and one cannot be reached. The consent to a key stays in memory, and the Git
// the program starts reads nothing of the configuration of the person. Without Git the tab shows the sources, and an
// action says that Git is missing. The tab is read when it comes into view and closed when it goes, which cancels what
// runs. A question of the page shows its buttons in the page, and where it does not fit, its answers stand in the
// action bar.
//
// The Panels tab of the Frame area shows three panels, each with the key that focuses it in its title and a
// colour of its own, in both looks of tui.PanelLook side by side (one above the other in a narrow terminal):
// the quiet frame on the left and the tinted frame on the right. D, E and G, or a click on a panel, move the
// focus in both columns. The quiet frame is the default.
//
// The Metrics tab of the Overview is a tab with sections, the optional third level of the navigation:
// Level bars (b) show a bar with its level in a word for the CPU, the memory, the swap where the host has
// one, each measured file system and each graphics card with its memory, Load trend (t, short form Trend) a
// sparkline of the CPU since the program started, and Cards (c) a card each for the CPU, the memory, the
// fullest file system, every graphics card and the network rate. All show the real values of the last
// measurement of this machine, the same one the usage line takes; a value the platform does not give reads
// "not available". The tab measures while it is open, also with the usage line switched off. Each section is a
// view of its own. On the tab lines and with the choice field a section line stands below the sub-tab line at
// every tab, empty where the tab has no sections, so the work area keeps its height; it is a focus zone after
// the sub-tabs: down leads to it, left and right step the sections with wrap-around, and a click on a
// section opens it. The path forms show the section as the third piece of the path, enter on the tab piece or a
// click on the section piece opens the choice among the sections, and the overview lists each section as
// "Tab > Section" with its key. The tab remembers its section while the program runs.
//
// The icons before the product name, in the tab line, in the action overview and in the Icons tab of the Overview are
// the general set of tui/icons, shown by tui.Icons in the best form the terminal has: as pictures, where the
// pictures setting is automatic and the terminal draws real ones (Kitty, iTerm2 or Sixel), else in the icon set of
// the icons setting, a Nerd Font glyph or a plain symbol. With the icon set none and in an ASCII terminal no icon
// shows. A narrow tab line leaves its icons out first.
//
// The symbols come in the three sets of the kit to compare, outline, boxes and solid; the key Y on the Icons tab, the
// command symbols, the symbol set field of the settings and the button above the list step through them for the
// whole program.
//
// The Icons tab names the form in force, the method of the terminal and the size of a cell. Its section Kit icons (n)
// lists every icon of the set under its topic with its three forms side by side: before its name in the kit the form in
// force, a picture where the terminal draws one, then its symbol in the set in force and its Nerd Font glyph, which only
// a patched font draws. The search (/ or a click on its button in the action bar) finds an icon by name or topic. Logos (g) shows the logos
// of services in the colours of their brand, in the height of a line and as tiles of 8 by 4 cells; Infomaniak has one
// colour only and Make is black or white. Without pictures the name stands alone, with a Nerd Font behind its glyph
// where the font has one. The logos are those of tui/logos. The small ones are shown by tui.Icons like the icons; the
// tiles are the program's own: the text holds a placeholder for each part, and logos.go puts the picture where one is
// left in the finished screen, so nothing that stands over the screen is covered. Animations (y) compares the wait
// indicators of the kit side by side and a light that runs over a word. The program owns their tick of 100 ms, which
// ends when the section is left; an ASCII terminal shows one indicator for all. Up and down scroll the logos and the
// animations where they do not fit. Image (j) shows a picture drawn in code with tui.ImageView in the room below its
// text: whole, centred and in its aspect ratio; it is gone while a window covers a part of its area, and where the
// terminal draws no images the section says so.
//
// The Timeline tab of the Frame area shows invented steps of a process on one time scale in the forms of
// tui.TimelineForm, one above the other: segments in braille (the default), segments in blocks like the level
// bar and full bars with half block ends. The text right of each bar gives the duration, the last step is
// running with its mark and open end, and the program names the instant it runs to itself.
//
// The Folding tab of the Lists area shows invented release notes and packages in tui.Sections: open and
// closed sections, a long one with its count and one that stays open. Up and down move between the title lines
// and scroll, enter or a click on a title line folds, and - and + or the buttons close or open all of them.
//
// The Cards tab of the Lists area shows invented beds as framed cards the program draws itself, each with a button,
// in a tui.ScrollArea. Up and down, the page keys, home, end, the wheel and the scroll bar scroll them, enter or a
// click on a button waters a bed, and j marks the next one and brings it into sight.
//
// The Notices tab of the Lists area shows one tui.Notice of each kind, two short and two long ones. Up and down
// move between the notices that fold, enter or a click on a title line folds, and the wheel scrolls. The button
// of the warning, also t, removes its cause and the notice with it.
//
// The Sample data tab of the Overview is a list of invented watering jobs that shows how a tool feels, with the standard
// keys of the entries (n new, e edit, f2 or r rename, c copy, C duplicate, delete or d delete after asking, / search,
// f filter, R reload) and the suggested keys (t test, s start, S stop, ctrl+r restart, l logs, y approve and
// Y approve all, both after asking, x reject a proposal or cancel a run). The action bar and the action overview name only the actions that
// act on the marked entry in its state, for instance y only on a proposal, and a key of another action does
// nothing. A run ends by itself on a 100 ms tick of the program that runs only while an entry does; the header shows
// what runs and what failed, and a click on its mark leads to the first such entry. The mark stays on its entry
// through every change of the list and moves to the neighbour when it is deleted. Everything lives in memory.
//
// The Frame tab has a mouse probe whose button counts clicks (+), with the count on a card, and a Work tab: s or its button starts pretend
// work, which puts a busy mark with a wait indicator into the header, turning on a 100 ms tick of the program that
// runs only while the work does; a click on the mark, S or the stop button stops it. Both also run from the
// action overview as work and work-stop. The Heatmap tab has a section per layout, weeks as columns (w) and weeks as rows (e), each drawn in both cell forms side by side where the width allows, with invented values. The long form of the Forms area shows a page that is saved: a
// changed field is marked, and while one is, the save bar stands at the foot, and Esc or discard asks before it drops
// changed values. The Dialogs tab opens a question with a destroying answer (a), an input
// (r) and a notice (o), whose last line is an address that u or a click on it reports in a toast
// (the demo opens nothing); the Help tab shows the help (? or F9, the Markdown pages in help/ in the language
// of the language setting, the page of the open tab first), the explanation of the sample data (i) and the action
// overview (:), which finds tabs and sub-tabs (go) and actions such as theme (do) by name as they are typed. Esc closes whatever stands over the screen, and
// nothing behind it takes a key or a click meanwhile. Everything over the screen opens on one tui.WindowStack: F9
// opens the help over any of it, F4 the overview of what can be done there, and closing either leads back with
// everything typed. The workbench turns on the CloseOutside option of the
// kit, so a click beside the input and the notice of the Dialogs tab, the reveal question of the Views tab
// (it answers no), the help, the explanation, the action overview, the list of beds, the sample paths and the
// path overlays closes them as Esc does, without running what stands behind. The question with the
// destroying answer ignores it and stays open.
//
// k opens the action overview wherever nothing is typed, F4 and ctrl+space from anywhere, a text field included,
// where k is text, as does a click on the line to the overview in the help; it stands over the dimmed screen or,
// where it does not fit, in the workspace with its keys in the action bar. It lists every action of the key table
// with its icon, short name, a sentence in English or German and its keys. Typing searches
// at once, the commands among the rest, enter or a click runs a row and Esc, F4 and ctrl+space close it. It names the actions of the open tab, which carry its page, and those
// that act everywhere; over a dialog or another window it names the actions of that window alone.
//
// The Lists tab shows a list with a filter bar, a grouped list that folds and opens an entry at one click (the
// others mark at a click and open at a double click or a click on open in the action bar) and a list with tick boxes. The Forms
// tab shows a form that adds a bed (text, choice, tick boxes and a masked field) and one with date fields and
// their calendar, opened by enter or a click on its symbol. A form marks its changed fields and shows save and
// discard in a bar at its foot while there are any; the one that adds a bed always shows it. ctrl+s or save checks the
// values and reports what is missing; the reset button in the action bar starts the form again. The Long tab holds a form
// larger than the screen with a section that closes once it is empty, and f6 opens a form in a window there.
// The Pickers tab shows a list of beds with their plants and a long sentence as a modal over the screen, as
// wide as its columns need and not wider than the screen (p or its button; typing filters and keeps the
// width, enter or a double click takes a row, esc closes; its key line also offers the help on f9, over
// the list, and the action overview on f8, which closes the list first, by key or click), a file browser over a sample folder
// and an input that offers sample paths while it is typed (s or its button; up and down mark one, tab
// completes it). The sample folder is a temporary directory the program creates at its start and removes when
// it ends, on every way out but a kill; the browser reads and writes nothing outside it.
// The file browser opens an entry at a double click and runs with every option on, each by its key or a click: space or a box selects an entry, v starts
// and ends a range and u clears the selection, which spans folders and is counted under the list; O steps
// the order through name, size, date and type, Z turns it, as a click on a column title does, A switches folders
// first, the dot the hidden entries, and K opens the choice of columns. Rights, owner, group and the signs before the names
// (M changed, A new, ! not writable) are invented. The folder yields exists in memory only: its 50000 entries
// come in parts while the list is already in use, and leaving it stops them. The link latest-bed opens as a
// folder because it stays below the sample folder, which is checked at every request, and the link elsewhere stays closed;
// a system that lets the program create no links goes without both.
// The Views tab shows a read-only text with syntax colours, line numbers, search and a masked secret that the
// workbench uncovers only after a question (V, answered by y or n); an editor of the same configuration with
// undo, selection, copying, search and replace (alt+s) and syntax colours, which ctrl+s saves in the memory of the
// program only and where tab indents, so Esc closes the search and then leads out of it; a Markdown text shown
// formatted with search, coloured code and links (< and >), where enter or a click reports the address of a link and
// opens nothing; an editor of an invented plan in Markdown that shows it formatted, with coloured code, list help
// and check boxes a click ticks, and only the block with the cursor in its source (alt+m switches to the source
// and back); a log of invented lines over time with
// following, search, wrapping, a time column and a period dialog (T) with a calendar for a range; and a chat
// whose field takes several lines (enter breaks the line, tab leads to the send button, where enter sends) and
// whose quick replies answer the selected message; and a Doctor view of the findings of invented checks, built
// by package doctorview over a doctor.Registry (sampledoctor.go): the findings sorted by severity, with one of
// every severity, the details of the marked one, the filter (/), F to repair the marked finding and R to run
// every check again, both also as buttons of the action bar. F asks first, with the plan and whether root is
// needed, and only the repair button or y runs the repair; the harmless one of the cached thumbnails runs at
// once. Repairs run through an invented executor that sets a flag in memory and never touches the host; the
// checks then run again for that finding. The repair of the control
// socket is refused by the executor on purpose, to show a failure. The command doctor of the action overview
// opens the tab from any area and starts the checks; its help page is the one package doctorview brings,
// merged with the pages in help/ (helpfs.go). A switch of the language builds the tab again with its first
// findings. Dragging with the left button held marks characters in the text
// and the log, in the lists and tables, in the values a form shows, in the dialogs, the help and the explanation;
// on release the workbench hands the content alone, without frame, line numbers, column titles, tick boxes, labels
// or hints, and with a masked section or field still masked, to the terminal for the clipboard and says so. In a
// list the cells of a row are separated by a tab and the rows by a line break. A press on selectable text acts only
// at the release: a click without motion marks, opens or answers as before, and a drag marks, opens and answers
// nothing. The next click or any key ends the mark.
//
// The form of the navigation switches at run time: the command navigation and the field in the
// settings step through the tab lines, the path line (one line below the header, "Area ▾ › Tab ▾"), the path
// in the header, the choice field in the header and the sidebar, the start form unless -navigation sets another. On both path forms the
// path takes the place of the tab lines in the focus: left and right move the focus between its area and its tab
// section, enter opens the overview of all areas for the area section and the choice among the tabs of the area
// for the tab section, down and tab lead into the work area and up and esc lead back to the path as to the
// sub-tab line, and m opens the action overview with the areas from anywhere nothing is typed, on the tab lines too. A
// click on a section opens the same, a click on a place of an overlay chooses it as a click on that tab would, a
// click on an area with tabs folds it, and esc closes the overlay. Each area has a letter of its own in the
// overlay (o, f, s, d, h, l, r, p, v), shown at its row, and the tabs of Dialogs have u, i and a: in the open
// overlay the key does what enter does on that row, folding an area and choosing a tab. Nothing behind an
// overlay takes a key or a click. The choice field shows only the current area
// in the header, after the product name, with its icon, and keeps the sub-tab line below the header; it has the
// focus zones of the tab lines: the field, the sub-tab line and the work area. Down and up walk them, left and
// right step the areas on the field and the tabs on the sub-tab line, enter or a click on the field opens a list
// of the areas (each with its letter, chosen at once, as in the overview), and m opens the action overview and esc
// closes either. The sidebar stands at the left in place of the tab lines, with its own focus zone before the work
// area, which tab reaches and esc leads back to: up and down move the mark, left and right fold, enter chooses, the
// wheel scrolls. b, the button at its lower end and the action overview collapse it to a strip and expand it,
// from every zone where no text is typed; in a terminal narrower than 100 columns it then lies over the content,
// which takes no input until a choice, esc, a click beside it or the button closes it. b acts in this form only.
//
// The usage line stands directly under the header and shows the real values of this machine (CPU, RAM, swap,
// disk, GPU and network rate), measured by package hostmetrics and shaped by tui/hostusage. The program owns the
// tick: every two seconds a command measures once, off the screen's thread, and the result starts the next tick;
// the chain ends when the line is off and the Metrics tab is not open. The command usage and the
// usage line field of the settings show or hide it, the field next to it puts the values at the left
// or the right end, and -usage=false starts without it. The pointer on a value shows the card of all values with
// their amounts, and a click opens the Metrics tab, which shows them without a mouse. The choice is
// kept in memory only: the program writes no preferences file, so it is never saved. A platform without a
// measurement source leaves the line empty, and the frame then draws none.
//
// The status field of the settings puts the states, the messages, the usage values and the note on a newer
// release at the bottom or at the top; the bottom is the default and the choice is kept in memory only. At the bottom they
// stand in the status bar of package tui, which takes the place of the footer and holds the position and text too; the
// header then keeps the name, the running version and the current place, the usage line under the header is gone, and the
// fields for the usage side and the footer lines have no effect.
//
// With the status at the top, the footer holds only the position in a list and text without an action, and there is
// none without either. The command footer and the footer field of the settings keep it to one line; the choice is kept in memory
// only.
//
// The version and the releases in the header are invented, and nothing is fetched or installed: U, the command update
// or a click on the note about the newer release makes it the running version, and U again finds the next one.
//
// Every function can be clicked while the mouse is on: tabs, the busy mark and the note on a newer release in the header, the buttons of
// the action bar (help, commands, info, quit and the action overview among them), the fields of the settings, the
// buttons of a dialog and of the tabs, the topics of the help and its line to the action overview, the rows of the action overview,
// and the commands among them and the keys of its key line. The mouse setting is one of them: a click
// on its field switches the mouse off, and only the keyboard (the field of the settings or the command
// mouse) switches it on again, since a switched-off mouse takes no click. One tui.Clicks for the whole program
// tells a double click from two single ones, on the clock the program was started with.
//
// The entries of the sample list and the card of the mouse probe have a context menu: the right button, a click with alt
// or a long press opens it with the actions that act there now, each of which the action overview lists too. The card
// counts (+) and sets its count back after a question (x). The right click setting leaves the right button without effect.
//
// The program uses the public API of the kit packages only, as a tool built on them would. Each tab belongs
// to one group of blocks and is one entry of the list returned by groups, so a further group adds a tab
// without changing the frame; its actions join the key table in keyTable and run in model.run, which keys,
// clicks and commands share. The standard actions come from tui.StandardActions, and an action of a single tab
// carries that page (tui.Action.Pages), so a key means one thing per tab and the components of a tab get the
// key table as that page sees it.
package main
