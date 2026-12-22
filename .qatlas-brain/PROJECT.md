---
description: >
  What the kit is and is not, why its demo is no template, which keys and places are fixed in every terminal
  interface built on it, how the action overview, the menu and the command line differ, which keys are suggested,
  how its help is built, what an application chooses, how it adapts or replaces a block without a change to the kit,
  what it shapes itself, how its pages stay calm and its texts clear, what to settle before building one, with the
  default that holds without an answer, and what to check before showing it.
type: policy
edit: locked
---

# Building an application on the kit

For everyone who plans or builds an application on this module, alone or with an agent. Read it before the
plan, not only before the code.

## Purpose

The kit is a store of building blocks: an application takes the ones it needs, and a fix in the kit reaches it
with a version upgrade. The kit is not a framework, has no main program to extend and knows no application.
Names, texts, areas, actions, data and all domain logic come from the application.

## The demo is not a template

`cmd/tuidemo` shows blocks and their variants side by side so that people can compare them. Its structure
answers the question "what does the kit offer?", which no user of your application asks. Do not take over its
layout, its areas and its contents, which are named after building blocks.

The fixed keys, the header, the footer and the settings page of the demo follow this file, so that trying it
shows the pattern: its header shows an invented version, a newer release and what runs or failed, and theme,
language, icons, pictures, mouse, right click, form of the navigation, usage line and footer are fields of its settings page,
with commands but no keys.

To learn how a block is used, read its package documentation, not the source of the demo.

## Fixed in every terminal interface

These points are the same in every application with a terminal user interface, so that a person who knows one
finds their way in the next.

| Key | Action | Meaning |
| --- | --- | --- |
| `?` | help | The help page of the current screen |
| `f9` | help | The same from a text field, a dialog and a form |
| `k` | actions | Action overview: a dialog over the screen with the actions possible on the current page and those that work everywhere, never those of other pages |
| `f4` | actions | The same from a text field |
| `:` | commands | Command line: goes to an area or page, or runs an action, by name |
| `m` | menu | Opens the list of all areas and their pages to go to one, in every form of the navigation |
| `esc` | back | One step back, or closes what is open |
| `q` | quit | Quits |
| `ctrl+c` | quit | Quits at once, without asking |
| `ctrl+l` | lock or unlock | Locks the screen |
| `f2` | save | Saves the changes |
| `/` | search | Searches the text or list in view |
| `f` | filter | Shows only matching entries |
| `i` | info | Details of the selected item |
| `n` | new | Creates an item |
| `e` | edit | Edits the selected item |
| `r` | rename | Renames the selected item |
| `c` | copy | Copies the selected item or its text to the clipboard |
| `C` | clone | Duplicates the selected item |
| `d` | delete | Deletes the selected item, after asking |
| `R` | reload | Reads the data again |
| `U` | update | Checks for a new version and installs it |

- `tui.StandardActions` defines these actions. Their keys are reserved for their meaning. Use those whose action
  your application has and leave out the others, but never put another action on their keys.
- Theme, language, mouse, right click and icons are changed on a settings page and nowhere else: no key of their own, no
  place in the header. Where the page lives is your choice, as a main area or as a page beside the settings of
  your domain. Package `uiprefs` loads and saves the values, and its `Settings` gives the form fields of the page
  with their texts.
- Personal settings of the device apply at once, without a save (`FormSpec.Apply`). Everything that changes a system or
  shared data applies only once it is saved. A page never mixes the two.
- The footer shows only actions of the current page and the fixed keys, each as a button.
- A form that is saved shows unsaved changes at the field and in a save bar that stands only while there are any. The
  application calls `Form.MarkSaved` after a successful save.

### Acting on a page, moving between pages

Two questions, two places. "What can I do here?" is answered by the footer and `k`, "How do I get there?" by `m` and
`:`. Keep them apart: the action overview never becomes a way to other pages, and the menu holds no actions.

| Place | Answers | Holds |
| --- | --- | --- |
| Footer | What do I use most here? | The most important actions of the current page, as key and short name |
| Action overview, `k` | What can I do here? | Every action of the current page that acts right now, with its key and a sentence, then the keys that work everywhere |
| Menu, `m` | Where can I go? | All areas and their pages, no actions |
| Command line, `:` | Where to, or what to do, by name? | Areas and pages as `go`, actions as `do` |

- **`k` is no reference of all keys.** It lists the current page and what works everywhere, and nothing of other
  pages, not even dimmed. A list over all pages grows with every page until nobody can use it.
- **`k` relieves the footer.** A page may have many actions, and a narrow window has no room for them. Do not squeeze
  them into the footer: name the important ones there. The hint of `k` always stays, and the rest stands behind it. A
  key acts on its page whether or not the footer names it.
- **Every action in the footer is a button** and looks like one: a click on it does what its key does. All look
  alike, one quiet fill with the key in the accent colour, so put the most important action of the page first. An
  action that deletes is marked in the question it asks, not in the footer. Keys that only move or scroll
  (`HintNavigation`) are not shown; the help names them.
- **A click marks, a double click opens.** This holds wherever another action can act on an element before it is
  opened, such as a row of a list or a table: a single click never opens it, not even when it is marked already. Where
  nothing but opening is possible, such as in a menu, one click is enough (`ListSpec.ClickOpens`). "Open" always stands
  in the footer as well, and `enter` does the same. Keep one `tui.Clicks` for the screen and give it to every
  `tui.NewMouseMap`: without it no double click is recognized.
- **The context menu is a shortcut.** A right click, a click with `alt` or a long press on an element opens a small
  window at the pointer with the actions that act on this element now (`ListSpec.Menu`, `Target.Menu`,
  `WindowStack.OpenContextMenu`). Every action in it also stands in `k`, so nobody has to find the menu to find an
  action, and it asks the same questions as its key. It has nothing to do with the menu `m`, which leads to other
  pages. Offer the setting for the right click (`uiprefs.Schema.RightClick`), since some terminals take that button.
- **The footer is the one place for the buttons of a page.** It takes a second line where they do not fit one. An
  action bar above the content (`FrameSpec.Bar`) is an option, not the pattern: it costs a line on every page and
  splits the actions between two places.
- **Every command has a kind**, shown as a prefix before its name. `go` leads to an area or a page, or only opens
  something, such as a view, a log or a form. `do` triggers or switches something. "go harvest" opens the area, "do
  weigh" weighs the selected hive. The kind is `Command.Kind` (`tui.CommandGo`, `tui.CommandDo`), never a part of the
  name, and it is not translated. Typing `go` or `do` and a blank shows only the commands of that kind.
- **Every area and every page has a `go` command.** An action gets a command where running it by name helps. The
  command runs the same action as its key, and where that key does not act the line says why.

## Suggested keys

Common actions sit on the same key in every application as long as nobody decides otherwise. Every application may
deviate, and the kit accepts any other key, but the suggestion holds until the person you build for has decided
something else.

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

`tui.SuggestedActions` gives the ones you name, with their texts. Reject and cancel share a key, so each belongs to
its own pages.

A question that `y` or `Y` opens names that action in `tui.DialogSpec.OpenedBy`, because `y` also answers yes:
otherwise a double tap or a held key confirms a question nobody has read.

To try the fixed and the suggested keys together, open the Sample data tab of the demo: a list of invented entries whose
footer and action overview name only the actions that act on the marked entry in its state.

## Help

The kit brings the display, the search, the overview and the placeholders for keys. The content and its coverage
are yours.

- The help of the terminal interface describes the terminal interface only. Help on commands lives in
  `help <topic>` and the man page: short for people in the first, complete for agents and reference in the second.
- Every screen has a page: area, sub-tab, a state of its own, dialog and form. `?` opens the page of the current
  screen, `f9` does so from a text field, dialog or form as well. Closing returns without losing any input.
- The start page says what the application is for, which areas it has, how to move between them, and names `:`,
  `k` and `?`.
- A page says what one does there and what each answer causes, in at most about 40 lines and in every language of
  the application. Keys appear as placeholders only. No page lists the keys of all pages; for the current page,
  `k` does.
- Details stay out of the terminal interface: the last line of a page points to the topic or man page.
- New screens and dialogs come together with their help, and a test of the application checks that none lacks it:
  one call of `helppages.CheckCoverage` with the pages, the IDs of all screens and the languages. The package
  documentation says what gets an ID.

## Free to choose

Everything from here on is a choice of the application.

No application needs every block. Pick from the package list in [README.md](../README.md); the options of a
block and their defaults are in its `doc.go`.

**A block that does not fit is adapted in your project, without waiting for the kit.** Set its options, add to it,
wrap it, replace it with one of your own or leave it out. None of this needs a change to the kit first.

- **Suggestions of the kit** in the interface are icons, animations, arrangement, charts and every key that is not
  fixed. A deviation from a suggested key or from a default under "Settle before building" is still confirmed by
  the person you build for.
- **Not part of this choice** are the security checks of every block you use, the security standards a block
  brings, such as the encryption of the vault, and the meaning of the reserved keys.
- **The kit itself changes** only when a block should be able to do something that several applications need. How to
  ask for that is in [CONTRIBUTING.md](../CONTRIBUTING.md), "Requesting an extension".

## The face of your application

What sets your application apart from the demo and from other applications. The examples are invented.

- **Areas** are named after the tasks or things of its users, never after building blocks, and an area without a
  function does not appear. A tool for a beekeeper has "Hives", "Harvest" and "Treatments", not "Lists" and
  "Forms".
- **The start page** shows what matters now, and every line leads to its place. "2 hives due for inspection"
  opens the list of these two hives.
- **The header** always shows the running version at its left, beside the name. When a newer release is out, a note
  on it stands in place of the version, "Update v1.4.0 → v1.5.0", and a click on the note runs `update` (`U`). At the
  right stand only states its user must react to, such as locked, running or failed: "Scale offline" appears when the
  scale stops reporting and goes when it is back. Each state names its next step. The header is one line and holds
  no key hints, so the way back stands in the footer. Paths belong on the overview. Logo and name are your own.
- **An action of your own** gets the first free key in this order and keeps it on every page: the standard action
  that fits, the suggested key, the first letter of its name in lower case, then in upper case, the first letter of
  the next word in lower case, then in upper case, `ctrl` with the first letter, a character that speaks for
  itself, another letter of the name. Upper case stands for rare or far-reaching actions. "Weigh" is `w` wherever a
  hive can be weighed.
- **Possibilities, not duties:** themes of your own, a form of the navigation the user can choose, a usage line,
  a third level of the navigation. The beekeeper's tool has three areas and needs none of them.
- **Feedback** on what just happened, such as saved or copied, is a toast (`tui.Toast`): it fades by itself, takes
  no room from the content and no focus. A toast is only for what just happened. What the person must not miss
  stands in the messages as well: warnings, errors and important information that do not belong to one page
  (`tui.Inbox`). A success such as "Saved" never does. Running work is a status mark in the header, not a toast.
- **A notice in the content** (`tui.Notice`) stands only where it belongs to that page and is really needed, and
  goes once its cause is fixed, so notices keep their weight and leave the content its room. "Scale not calibrated"
  stands on the page "Harvest" until the scale is calibrated.

## Calm pages and clear texts

Recommendations for what a page shows and how it says it. They are no duties and no check of the kit asks for them.

- **Calm before complete.** A page shows only what has to be read, and what only serves to operate it steps back.
  Otherwise nobody sees what matters.
- **One caption per card.** A second one stands only where it says something the card does not show already, because a
  repeated caption is read twice and tells nothing. A card titled "Scale" needs no line "Scale status" inside.
- **Key figures are tiles** (`Styles.Card`) instead of values strung together in a line, and labels and values stand in
  one column each. The eye finds a figure by its place, not by reading a sentence.
- **Lists instead of runs of commas.** Several entries stand one below the other, or as a group with their number,
  because nobody counts or compares names in a line. "9 hives" says more than nine names in a row, and "daily" more
  than seven weekdays.
- **Empty states and errors** say in one sentence what is missing or went wrong, and name the next step in the
  interface: "No hives yet. Press n to add the first one." instead of "No data". They name no shell commands
  and do not replace the help, because whoever stands there wants to go on, not to read.
- **Fold in moderation.** Single longer parts that are not always needed can fold (`Sections`, `Collapsible`), such as
  the harvest notes of earlier years. Folding is there to structure long content. Where every small part folds, people
  search and click instead of reading. Where too much sits in a single part, half the page disappears when it is
  closed, and open it is as long as before. What is short or important always stays visible. Most parts start open,
  and only those rarely needed start closed.
- **Wide tables** show few columns in the list and all values in the opened view of the entry. Values that are cut off
  help nobody.
- **Text can be selected.** People select and copy content with the mouse (`TextSelection`), because an error or a
  serial number is often needed somewhere else.
- **Punctuation:** no semicolons, and no dashes or hyphens in their place. A statement of its own is a sentence of its
  own, because short sentences are understood at the first reading.

## Settle before building

Go through these questions with the person you build for: propose an answer and have it confirmed. Do not answer
them from the demo, and do not fill a gap silently. **Where an answer is missing, the default is mandatory.** Only
the person deviates from a default or a suggested key, never the agent on its own, and the project records the
deviation with its reason.

1. Who is the application for, and what does this person do most often?
   *Default:* derive it from the assignment and mark it as an assumption.
2. Which areas are there, in which order? What is the start page? Is there an overview, and what does it show?
   *Default:* the overview first, as the start page, showing what matters now; then one area per task or thing;
   settings last.
3. Which pages lie below the areas? Which form does the navigation have? Do digit keys open the areas? Better not:
   the digits shift with every new area.
   *Default:* the tab line, no digit keys.
4. What does the header show?
   *Default:* at the left logo and name with the running version beside them, replaced by a note on a newer release
   where the application updates itself; at the right only the states the user must react to; no key hints.
5. Which actions does each page have, and on which keys? Which of them stand in the footer, and which one is the most
   important? Which commands does `:` offer?
   *Default:* the fixed keys, then the suggested keys, then the order for an action of your own. A `go` command for
   every area and page, a `do` command for the actions that help by name.
6. Which settings belong to the device, to the application and to a single object, and where does each live?
   *Default:* one page with the fields of `uiprefs.Settings`, whose changes apply at once. Settings that change a system
   or shared data stand on pages of their own and are saved.
7. What does the help cover?
   *Default:* the structure under "Help".

Before the first code, the answers are in the documentation of the project, each confirmed or marked as an
assumption, with the keys as one table per page.

## Before you show it

- No area, switch or key of the demo is left.
- Theme, language, mouse, right click and icons change on the settings page only.
- Every fixed key works, and all keys are as recorded.
- A test of the application runs `tuitest.Check` over all its screens. It finds a key that does nothing, a button that
  takes no click, an action without its texts and a screen that does not fit. Every project may deviate from the fixed
  keys: the check reports a deviation until the project confirms it with a short reason. It never mentions the suggested
  keys.
- `k` names only actions of the current page and those that work everywhere, and every command is a `go` or a `do`.
- Every screen has its help page.
- Pages and texts follow "Calm pages and clear texts", or you know why they do not.
- What you built without an answer is named to the person as a list of assumptions.
