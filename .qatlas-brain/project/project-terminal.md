---
description: >
  Rules for applications with a terminal user interface: fixed and suggested keys, the settings page, what action bar,
  action overview, menu, command line and context menu are for, help, header, feedback, calm pages and clear texts,
  the questions to settle before building with their defaults, and what to check before showing it.
type: policy
edit: locked
---

# Terminal interfaces

For every application with a terminal user interface, on top of [PROJECT.md](../PROJECT.md). The examples come from
an invented tool for a beekeeper.

## Fixed in every terminal interface

These points are the same in every application, so that a person who knows one finds their way in the next.

| Key | Action | Meaning |
| --- | --- | --- |
| `?` | help | The help page of the current screen |
| `f9` | help | The same from a text field, a dialog and a form |
| `ctrl+space` | actions | Action overview: a dialog over the screen with what can be done here, and the search over everything |
| `k` | actions | The same, where nothing is typed |
| `f4` | actions | The same from a text field |
| `:` | commands | The same window with the cursor in its search |
| `m` | menu | The same window with the areas and their pages first |
| `esc` | back | One step back, or closes what is open |
| `q` | quit | Quits |
| `ctrl+c` | quit | Copies what is selected; else quits at once, without asking, but never while text is typed |
| `ctrl+l` | lock or unlock | Locks the screen |
| `ctrl+s` | save | Saves the changes |
| `/` | search | Searches the text or list in view |
| `f` | filter | Shows only matching entries |
| `i` | info | Details of the selected item |
| `n` | new | Creates an item |
| `e` | edit | Edits the selected item |
| `f2` | rename | Renames the selected item; `r` does the same |
| `c` | copy | Copies the selected item or its text to the clipboard |
| `C` | clone | Duplicates the selected item |
| `delete` | delete | Deletes the selected item, after asking; `d` does the same |
| `R` | reload | Reads the data again |
| `U` | update | Checks for a new version and installs it |

- A multiplexer may take `ctrl+s` for itself, so saving always stands as a button and in the action overview too.
  In a text field `delete` removes a character and deletes no item.
- A text field holds `ctrl+a`, `ctrl+c`, `ctrl+x`, `ctrl+v`, `ctrl+z` and `ctrl+y` as an editor does. Hand what
  `Keymap.TakeCopy` returns after a key to the clipboard (`tea.SetClipboard`).
- `tui.StandardActions` defines these actions. Their keys are reserved for their meaning. Use those whose action
  your application has and leave out the others, but never put another action on their keys.
- **The settings** are the only place to change theme, language, mouse, right click and icons: they have no key of
  their own and no place in the header. Their form is a window over the current page (`tui.Settings` with
  `WindowStack.OpenSettings`). A page of their own is the choice for very extensive settings, and a tool that changes
  nothing keeps a page. An entry that opens the window sets `Area.Window`: it stands at the end of the tab
  line and at the bottom of the sidebar. Package `uiprefs` brings the fields, texts and sections and keeps the values.
  Offer the setting for the right click, since some terminals take that button themselves.
- **A section applies at once or saves, never both.** Personal settings of the device apply at once. Everything that
  changes a system or shared data applies only once it is saved, in a section of its own of the same settings. Such a
  section shows unsaved changes at the field and in a save bar, and leaving asks first. A form elsewhere follows the same
  rule (`FormSpec.Apply`).

### Acting on a page, moving between pages

| Place | Answers | Holds |
| --- | --- | --- |
| Action bar, below the header | What do I use most here? | Actions of the current page, the most important first, by their label and their icon, and "actions" and "help" at the right end |
| Action overview, `ctrl+space` | What can I do here, and where to? | Without typing, every action of the current page that acts right now, with its key and a sentence, then the few that work everywhere. Typing also finds every area, page and command |

- **One window is the standard** for every tool with commands: hand them over as `ActionOverviewSpec.Commands` and
  open the overview for the actions, `:` and `m`, the last with `Areas`. `tui.CommandLine` and `tui.PathNav` stay
  blocks of their own for a tool that decides against it.
- **"Everywhere" is a short list.** What a person reaches by name is a command and shows only while typing.
- **`k` is no reference of all keys.** Without typing it holds nothing of other pages, not even dimmed. A list over
  all pages grows until nobody can use it.
- **`k` relieves the action bar.** Name the important actions of a page, the most important first, and do not squeeze
  in the rest: what does not fit stands in `k`. A key acts whether or not the bar names it.
- **Every action in the bar is a button** without its key, which `k` shows: a click does what the key does. Name an icon on each action
  (`Action.IconName`), which stands before the label and stays where width runs short, when the button shows it alone
  and the tooltip names it. The name of an action starts with a capital letter. All buttons
  look alike. An action that deletes is marked in the question it asks, not in the bar. Keys that only move or scroll
  are not shown; the help names them.
- **One icon per meaning.** Before you name an icon, look up the meaning in `tui.StandardIcons`: places such as files or
  settings, and actions such as refresh or restart. A meaning the table lacks is added to the kit, not chosen in one
  application; only what exists in your application alone gets an icon of its own.
- **The action bar is the one place for the buttons of a page.** It wraps into a further row while the workspace keeps
  its height. Switch tooltips on, so a button that shows its icon alone is still named. The last row holds only state,
  such as the position in a list. An application without `tui.WindowStack` sets `ActionOverviewSpec.Hints` and asks
  `Chosen` on back, see the package documentation of `tui`.
- **Answers stand at the bottom right**, after the content, in dialogs and forms alike: further ones, then cancel, and the
  main one last. They show no key either. The `×` in the head of a window does what `esc` does.
- **A click marks, a double click opens**, wherever another action can act on an element before it is opened, such as a
  row of a list or a table. A single click never opens it, not even when it is marked already. Where nothing but
  opening is possible, such as in a menu, one click is enough. `enter` opens as well, and "Open" always stands in the
  action bar.
- **The wheel scrolls what is in sight** and moves neither the mark nor the focus, and no key acts on an entry out of
  sight. A tool that stands a part in a page that scrolls asks `CanWheel` and scrolls the page at the part's end.
- **What can be clicked shows it under the pointer** (`tui.Hover`): every target that names an element, never the free
  area of a zone or the ground of a window, lighter in a dark theme and darker in a light one. A tool that uses it sets
  its mouse mode and draws again only when another target is reached, so motion costs nothing over a slow connection.
- **A tooltip is an option** (`tui.Tooltip`): where the pointer rests for half a second, a small window beside the target
  gives the sentence and the key of a button, what a sign without a label does, or in full what the screen cut short.
  Use it to show keys, which buttons no longer do. It is never the only place of a text, because it needs a mouse, and
  no place for warnings or long explanations. A tool that offers it lets a person switch it off (`Tooltip.Off`).
  The key stands last, in the accent colour and without brackets. A tool that writes its own sentence gives the key
  apart from it (`Target.TipKey`), so all tooltips look the same. A text the target already shows gives no tooltip.
  Over any usage value it is one card with all of them and their amounts (`UsageValue.Card`), so a tool shows these
  values on a page as well.
- **The context menu is a shortcut** (`ListSpec.Menu`): a right click, a click with `alt` or a long press on an element
  shows the actions that act on it now. Each of them also stands in `k` and asks the same questions as its key, so
  nobody has to find it to find an action. It shows the same icons, the key at the right, and a line
  between the groups the application sets (`Hint.GroupStart`). It does not lead to other pages.
- **Every command has a kind**, a prefix before its name that is not translated. `go` leads to an area or a page, or
  only opens something, such as a view, a log or a form. `do` triggers or switches something: "go harvest" opens the
  area, "do weigh" weighs the selected hive. The kind is `Command.Kind`, never a part of the name.
- **Every area and every page has a `go` command.** An action gets a command where running it by name helps. It runs
  the same action as its key, and where that key does not act the line says why.

## Suggested keys

Common actions sit on the same key in every application. The kit accepts any other key, but the suggestion holds until
the person you build for has decided something else.

`ctrl+space` is the key the kit names for the action overview. Terminals send it as NUL, also called `ctrl+@`, and
tmux and GNU screen pass it on in their default setup. An input method, a desktop system or an editor terminal such as
that of VS Code may take it first, so never offer it as the only way: `k`, `f4` and `:` open the same window. Where a
tool runs inside a program that uses `ctrl+space` itself, holding `ctrl` and pressing space twice opens the window of
the tool, provided that program passes the second press on.

| Key | Action | Meaning |
| --- | --- | --- |
| `t` | test | Tries out a connection, a channel or a setting |
| `s` | start | Starts the selected item |
| `S` | stop | Stops the selected item |
| `ctrl+r` | restart | Stops it and starts it again |
| `l` | logs | Opens the output or log of the selected item |
| `y` | approve | Approves or accepts the selected item |
| `Y` | approve all | Approves everything that is open at once, only after asking |
| `x` | reject | Rejects the selected proposal |
| `x` | cancel | Cancels the running operation |
| `b` | sidebar | Collapses the sidebar to a strip or expands it |

`tui.SuggestedActions` gives the ones you name, with their texts. Reject and cancel share a key, so each belongs to
its own pages.

A question that `y` or `Y` opens names that action in `tui.DialogSpec.OpenedBy`, because `y` also answers yes:
otherwise a double tap or a held key confirms a question nobody has read.

To try the fixed and the suggested keys together, open the Sample data tab of the demo.

**An action of your own** gets the first free key in this order and keeps it on every page: the standard action that
fits, the suggested key, the first letter of its name in lower case, then in upper case, the first letter of the next
word in lower case, then in upper case, `ctrl` with the first letter, a character that speaks for itself, another
letter of the name. Upper case stands for rare or far-reaching actions. "Weigh" is `w` wherever a hive can be weighed.

## Help

The kit brings the display, the search, the overview and the placeholders for keys. The content is yours.

- The help of the terminal interface describes the terminal interface only, not the commands.
- Every screen has a page: area, sub-tab, a state of its own, dialog and form. Closing it returns without losing any
  input.
- The start page says what the application is for, which areas it has, how to move between them, and names `:`,
  `k` and `?`.
- A page says what one does there and what each answer causes, in at most about 40 lines and in every language of
  the application. Keys appear as placeholders only, and no page lists the keys of all pages.
- Details stay out: the last line of a page points to the topic or man page.
- New screens and dialogs come together with their help. A test of the application checks that with one call of
  `helppages.CheckCoverage`; the package documentation says what gets an ID.

## Logs

A log or the run of an update is coloured, so that time, level and errors show at a glance: `tui.LogViewSpec.Colors` in
the terminal interface and `cli.NewLogWriter` for the lines a command prints. Both colour a line alike and leave its
text as it is. Put the level as a word in capitals, such as `WARN`, at the start of the message, because the colour
never stands alone, and do not add colours to a log line yourself.

## The face of your application

From here on the application chooses. Icons, animations, arrangement and charts of the kit are suggestions, too.

- **Areas** are named after the tasks or things of its users, never after building blocks, and an area without a
  function does not appear: "Hives", "Harvest" and "Treatments", not "Lists" and "Forms".
- **The start page** shows what matters now, and every line leads to its place. "2 hives due for inspection"
  opens the list of these two hives.
- **Colour follows its purpose.** Frames, navigation, buttons and measures in their normal range stay calm, in one
  colour. What tells kinds apart is coloured, such as file icons, tiles, the groups of the action overview and tags
  (`tui.ElementColor`), and so is what needs attention. A plain file list has no column for a state, while the outcome
  of an operation shows every row in green, yellow or red. A signal colour means the same everywhere, and no state is
  told by colour alone. A tool may use colours of its own. The theme of the terminal stays the default; the kit brings a
  vivid and a soft dark theme (`tui.DarkTheme`, `tui.PastelTheme`) and a light one.
- **The header** is one line. At its left always stand logo and name of your own and the running version. The header
  holds no key hints, so the way back stands in the action bar, and paths belong on the overview.
- **The status bar** in the last row is the default place (`tui.FrameSpec`) of the states, the messages and the note on a
  newer release, with the usage values and the position. Only states the user must react to stand there, such as locked,
  running or failed, each with its next step: "Scale offline" appears when the scale stops reporting and goes when it is
  back. The note reads "Update v1.5.0", and a click on it runs `update` (`U`). A state that needs a reaction takes
  `Rank: tui.MarkAlways` and a short form, so it stays in a narrow terminal. A tool can offer the user the top instead
  (`uiprefs.Schema.StatusBar`, `tui.FrameSpec.StatusTop`): then the states stand at the right of the header, and the note
  stands in place of the version, "Update v1.4.0 → v1.5.0".
  A tool adds entries of its own at either side and moves ready ones or leaves them out (`tui.StatusBar`). A bar
  short of width takes shorter forms, down to the icon alone, then drops by rank, and takes a second row only before
  something of a higher rank would go. A changing number goes into `Value` with a `Width`, so it moves nothing, and what
  matters takes a rank above `MarkNormal`. A tool with such entries enables tooltips, because an entry may show only its
  icon.
- **Feedback** on what just happened, such as saved or copied, is a toast (`tui.Toast`) that fades by itself, and a toast is only for that. What the
  person must not miss, such as a warning or an error that belongs to no single page, stands in the messages as well
  (`tui.Inbox`); a success never does. Running work is a status mark in the header.
- **A notice in the content** (`tui.Notice`) stands only where it belongs to that page and is really needed, and
  goes once its cause is fixed. "Scale not calibrated" stands on the page "Harvest" until the scale is calibrated.
- **Input fields** are flat: a surface with a line below, without frames. A search is the one field with a frame with
  rounded corners, so it catches the eye: every search is the same search bar, and only a very low view drops its
  frame. Forms and settings have no boxes, and in the settings the label stands at the left and the value at the right.
- **Text of several lines** such as a command takes `tui.FieldTextArea`, **a list of short entries** such as tags
  takes `tui.FieldTags` with the entries the application suggests (`FormField.Suggest`). A secret of several lines
  stays `tui.FieldMaskedBlock`.
- **The sidebar** is the standard for the navigation: it stands at the left below the header with the areas and their
  pages and collapses to a strip of icons. Common terminals are short of height, not of width, and many areas fit below
  each other better than into one line. The tabs at the top are a choice in the settings
  (`uiprefs.Schema.Navigations`): in a program with a sidebar of its own, such as an editor, two of them would stand
  side by side. A tool with two or three areas without pages may start with tabs (`uiprefs.Schema.DefaultNavigation`).
  On the strip an icon stands without its name, which stays reachable through the current place in the header, the
  expanded sidebar and the menu `m`.
- **Possibilities, not duties:** themes of your own, further forms of the navigation, a usage line, a status bar, a
  third level of the navigation. The beekeeper's tool has three areas and needs none of them.

## Calm pages and clear texts

Recommendations for what a page shows and how it says it. No check of the kit asks for them. The rule for punctuation
is in [PROJECT.md](../PROJECT.md), "Texts and help on commands".

- **Calm before complete.** A page shows only what has to be read, otherwise nobody sees what matters. What only serves
  to operate it steps back.
- **One caption per card.** A second one stands only where it says something new. A card titled "Scale" needs no line
  "Scale status" inside.
- **Key figures are tiles** (`Styles.Card`), and labels and values stand in one column each. The eye finds a figure by
  its place, not by reading a sentence.
- **Lists instead of runs of commas.** Several entries stand one below the other or as a group with their number: "9
  hives" says more than nine names in a row, and "daily" more than seven weekdays.
- **Empty states and errors** say in one sentence what is missing or went wrong, and name the next step in the
  interface: "No hives yet. Press n to add the first one." instead of "No data". They name no shell commands and do
  not replace the help.
- **Fold in moderation** (`Sections`, `Collapsible`). Only single longer parts that are not always needed fold, such as
  the harvest notes of earlier years, not every small part and not half the page. What is short or important stays
  visible. Most parts start open, only those rarely needed start closed.
- **Wide tables** show few columns in the list and all values in the opened view of the entry, instead of cutting them.
- **Text can be selected** and copied with the mouse (`TextSelection`), because an error or a serial number is often
  needed somewhere else.

## Settle before building

The questions for a terminal interface. How they are settled, and that a missing answer makes the default mandatory, is
in [PROJECT.md](../PROJECT.md), "Settle with the person you build for".

1. Which areas are there, in which order? What is the start page? Is there an overview, and what does it show?
   *Default:* the overview first, as the start page, showing what matters now; then one area per task or thing;
   settings last.
2. Which pages lie below the areas? Which form does the navigation have? Do digit keys open the areas? Better not:
   the digits shift with every new area.
   *Default:* the sidebar with tabs as a choice in the settings, no digit keys.
3. What does the header show?
   *Default:* the header and status bar described above, with the note on a newer release where the application updates
   itself.
4. Which actions does each page have, and on which keys? Which of them stand in the action bar, and which one is the most
   important? Which commands does the overview find?
   *Default:* the fixed keys, then the suggested keys, then the order for an action of your own. A `go` command for
   every area and page, a `do` command for the actions that help by name.
5. Which settings belong to the device, to the application and to a single object, and where does each live? Do they
   open in a window or as a page?
   *Default:* one window with the sections of `uiprefs.Settings`, a page where the tool changes nothing. Settings that
   change a system or shared data stand in sections of their own that are saved.
6. What does the help cover?
   *Default:* the structure under "Help".

Before the first code, the project records the keys as one table per page.

## Before you show it

- No area, switch or key of the demo is left.
- Every fixed key works, and all keys are as recorded.
- A test of the application runs `tuitest.Check` over all its screens. It finds a key that does nothing, a button that
  takes no click, an action without its texts and a screen that does not fit. Every project may deviate from the fixed
  keys: the check reports a deviation until the project confirms it with a short reason. It never mentions the suggested
  keys.
- A test calls `tuitest.CheckIcons` with the key table and the areas. An icon other than that of the table is reported
  until the project confirms it with a short reason.
- Theme, language, mouse, right click and icons change in the settings only.
- `k` names only actions of the current page and those that work everywhere, and every command is a `go` or a `do`.
- Every screen has its help page.
- Pages and texts follow "Calm pages and clear texts", or you know why they do not.
