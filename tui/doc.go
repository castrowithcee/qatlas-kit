// Package tui provides the neutral mechanics of a terminal user interface. Applications supply their own
// areas, actions, data and texts; this package holds no application content and no package state.
//
// The program cmd/tuidemo illustrates the building blocks and is not a template for an application: its fixed
// keys, header, footer and settings page follow the guide, its areas, layout and contents are not to be copied.
// AGENTS.md in the root of the module leads to what is fixed in every application and what each one shapes
// itself.
//
// Every text of a TUI lives in a catalog of stable, untranslated TextID keys per language, built on the
// i18n package. ModuleCatalog holds the general texts of this package under the reserved "tui." prefix;
// an application adds its own catalog under other IDs. NewTranslator merges both for one language. A
// missing translation falls back to English at run time.
//
// A text names the key of an action by the placeholder "{action}". Lookup replaces each
// placeholder with the keys currently bound before it formats the arguments, so a rebinding shows in every
// text at once and an argument that holds braces stays as it is. A text that must show such a brace
// sequence literally passes it as an argument. Find returns the raw text and whether the language or English
// holds it. To change the language, build a new Translator.
//
// Keys come from one key table per TUI. NewKeymap takes the application's actions, each with a level,
// default keys, a help text and whether a user may replace its key or add an extra one. Keymap.Page returns
// the view of one page: Match, Is, Hints and the action bar let the keys of the active page and of the actions
// without a page act; the application decides which page is active. Naming is not acting: Label, KeyLabel, Labels,
// the key placeholders of texts and help pages, the action of a command and the lists of the action overview name
// an action of any page by its ID and show its own keys, even where another page holds the same key for another
// action, so one table for the whole program serves every building block. Screens ask the Keymap for an action, never for a key name; Match lets the overlay
// levels a screen names win over the main levels. The input focus decides what reaches the table. Bind
// applies the user's keys, and CheckBinding and Resolve name the reason of every refusal. A Keymap satisfies
// KeyLabels, so labels and the key placeholders of every text follow a binding at once; Keys and
// KeyNameLabel give a tool the keys in force and their labels.
//
// StandardActions returns the actions every tool shares, each with a level, its default keys, a short name
// (Action.Help) and a sentence (Action.Explain) in the catalog, English and German; an application adds them
// to its table with one append. ActionSave is on ctrl+s, ActionRename on f2 and then r, ActionDelete on delete
// and then d. Where text is typed delete removes a character and never triggers ActionDelete. A user may move the
// save key; one who bound it to f2, its earlier default, keeps it, and ActionRename then acts on r only.
// The overlay levels may repeat their keys. A multiplexer may take ctrl+s for itself, so keep save reachable as
// a button too. ActionHelpF9 is the second way of the help action on f9, which reaches the help from
// a text field where "?" types a character; the Help closes on it as on the help key, and Keymap.SecondWays
// finds such actions. ActionActions opens the action overview with k where nothing is typed; k is reserved for it
// in every tool, as a letter no other binding may take. ActionActionsF4 is its second way on f4, which reaches the
// overview from a text field where k types a character, and ActionActionsCtrlSpace a further one on ctrl+space,
// which some terminals send as ctrl+@ and some systems keep for themselves. A user may move all three to another
// key, unlike f9. NewKeymap drops the way on ctrl+space where the table has no ActionActions or another action
// holds the key. The kit names the keys of ActionActions by that way on ctrl+space, where it has a key, else by the
// key that acts: a tooltip, a key line and a placeholder say ctrl+space, and the lists of all its ways, those of the
// overview and of the help, put it first. A table without the help action leaves out ActionHelpF9, one without ActionActions ActionActionsF4. A Form or
// Dialog does not handle f9, f4 or ctrl+space; a WindowStack opens the help and the overview over them, else the application does. No action may hold f1, as a default key, as a second way or on an overlay level, because IDEs and
// terminal applications reserve it for their own help.
//
// SuggestedActions returns common actions such as test, start, logs and approve on the keys suggested for them, so
// that they sit in the same place in every application; one call names the ones the application has and the pages
// each acts on. The keys are not reserved: the application may move an action or put another one on its key.
// Reject and cancel share x, and test shares t with the time column of LogViewActions; a table that holds both of
// such a pair ties each to its own pages (Action.Pages), or NewKeymap reports the shared key.
//
// A one-line text field, the input of a Dialog, the text, masked, date and path fields of a Form, the search
// of a LogView, a TextView, a MarkdownView, a Help and an ActionOverview, the value search of a FilterBar, the filter of a List and
// a FileBrowser and the input of a CommandLine edit with a fixed set of keys. A screen asks its own actions
// first, so a List keeps left and right while a group is left to fold,
// and a second way of an action wins over an edit; home and end are the field's while it holds text. The Paste of each of these parts and
// a suggestion a Dialog takes insert whole at the cursor, never as keys.
//
// The parts with state share one shape, and Dialog, Help, Explanation, Form and ActionOverview, which answer with an
// ActionID, satisfy the interface Modal. NewX takes an XSpec, which holds the content and, in Keys, the actions of the
// key table the part reads, with the Keymap and the Translator. Update reads a key press and Click the
// MouseResult of a target the part drew; both return what the application runs. View draws with the Styles of
// that drawing in width by height cells and returns the lines and their targets; a part that also stands over
// the screen draws there with Overlay, which reports false where the room is too small. The styles come with
// every drawing, so a change of the theme keeps the state.
//
// A Frame draws the frame every screen stands in from the FrameSpec the application fills for each render: the
// header with the product name and the version at the left and the status marks at the right; the tab line
// with one tab per Area as its title; the sub-tabs of the active area where it has more than one; a rule; the action
// bar with the actions of the page; the workspace, cut or padded to its rows; and, where it has something to show, the
// status bar in the last row or the last two, or with FrameSpec.StatusTop the footer in the last row or the last two that
// FrameSpec.FooterRows allows, either below a second rule like the one under the header. That rule stands only while the
// workspace keeps FooterMinWorkspace rows, so it gives way before the second footer line does. A terminal lower than the
// frame keeps the action bar and the last lines to the last.
// Workspace gives the room the content has when drawn with the styles of Render, less the rows below it and their
// rule, and Render returns the click targets of the drawn buttons and tabs for that frame only. The header stays one
// line within the width and draws no key hint; the way back a level is a Hint in FrameSpec.Footer. FrameSpec.Version
// stands directly after the product
// name, before a path or choice field: the running version dimmed, or with a newer release a highlighted
// "Update v1.4.0 → v1.5.0" ("->" in ASCII) in its place, the whole of it a click target for
// HeaderVersion.Action. Where the line runs short, the status marks give way first in the order of their
// MarkRank, then the word "Update" goes; name and version stay as long as they fit, then the line is cut at
// its end. A mark of
// kind StatusBusy stands bold on the accent fill, glyph and word together, so running work stands out; without
// colour the glyph and the word carry it. A mark with an Action is a click target over exactly the cells it is
// drawn in, returned with the other targets of the header; a mark the header leaves out or cuts gets none. The
// tab line and the sub-tab line never wrap and shorten alike, in this order: the icons go (tab line only), the
// padding goes, inactive tabs take their short form (Area.Short, Tab.Short) where one is set, and then a window
// around the active tab stays: the active tab always whole, its neighbours as far as there is room, taking
// turns left and right. The tabs outside the window are counted, "‹+n" at the left and "+n›" at the right
// ("<+n" and "+n>" in ASCII), and where even the active tab with both counters does not fit they share one at
// the right, and at last none. A tab takes the same cells active or not within one step. Each counter is a
// click target over its cells with Item ItemTabsMore and the zone of its line; PathNav.OpenClick takes the MouseResult as it takes a
// click on the path line and opens the choice of the areas for ZoneTabs and the choice of the tabs of the
// active area for ZoneSubtabs. A Tab with GroupStart has a separator before it on the sub-tab line, which is no
// tab and no target and stands where both neighbours are shown. The two lines differ at a glance: the active
// area is the accent fill, in brackets without colour; the active sub-tab is accent text, underlined and
// without a fill, in parentheses without colour, and bold while the line has the focus, which the focus mark
// shows as before. A Tab may carry Sections, an optional third level for content that changes with the
// section, and there is no level below it. As soon as any tab of the areas has sections, NavTabs draws a
// section line below the sub-tab line at every tab, empty and without targets where the active tab has none
// or ModeTab is set, so the workspace keeps its height; without sections there is no such line and the frame
// is unchanged. The other forms leave the line out. FrameSpec.ActiveSection names the active section of
// ActiveTab; empty or unknown counts as the first section, on which a tab opens. The line shortens like the
// sub-tab line, with Section.Short and counters that carry Item ItemTabsMore, the zone ZoneSections, the area and
// the tab; a Section with GroupStart has a separator before it. It is the weakest of the three lines: all
// sections are dimmed, the active one is drawn in the text colour behind the mark ▸ (">" in ASCII) and has
// no brackets, so the line differs from the other two without colour. Each section is a click target of
// ZoneSections with Section, Tab and Area, and MouseResult carries the same. PathChoice also names a section.
// FrameSpec.ModeTab shows the application outside every area, such as
// a guided setup: no area is active, the text stands after the areas as the active tab, whole at every width
// and no target, and the sub-tab line stays empty so the workspace keeps its height. FrameSpec.Icon stands
// before the product name and Area.Icon before the title of its tab, each as "icon name"; no icon is drawn in an ASCII
// terminal. The application chooses the icon set; the kit knows none. Nerd Font glyphs measure one cell, but a
// font that draws them wider is the application's risk. FrameSpec.Nav chooses the form of the navigation.
// NavSidebar is the standard for an application; without a choice of its own package uiprefs starts with it where
// the application offers it. NavTabs, the zero value, is the tab line with sub-tabs; NavPathLine replaces both by one line that names the
// current place as "Area ▾ › Tab ▾ › Section ▾", the tab only where the area has more than one and the section
// only where the active tab has sections, and gives the freed rows, the section line's included, to the
// workspace. Each piece is a click target of ZonePath that carries the area, the tab piece also the tab and
// the section piece the tab and the section, so the application handles it like a click on that tab or
// section; the focus mark stands at the line and the section named by
// FrameSpec.PathFocusArea, else the last, is drawn as the focused tab. A line that runs short takes the mark
// from all pieces but the last, then keeps the last piece alone, the current place, and cuts its name; ModeTab stands as the
// only section, without mark and target. NavPathHeader draws the same path in the header, after the product
// name and the version, and no navigation line at all: the workspace takes the rows of the tab line, the
// sub-tab line and the path line. Its targets, focus and mode tab are those of the path line, the
// focus drawn as the focused tab without the focus mark. The header fills its room in this order: the name,
// the version and the marks that always stand, the marks before the normal ones, and the normal marks,
// with the path as the current section alone standing at every width. The rest of the room widens the
// path to the widest form of the path line that fits with the normal marks in their shortest forms, and the
// marks take the longest forms that fit beside it. Where the product name, the version and the current section
// do not fit, the word "Update" goes, the product name gives way down to nothing, then the version, and the
// section is cut, keeping its mark. NavHeaderChoice puts only the current area in the header, after the
// version, as a choice field "Icon Area ▾" with the icon of
// the area as on the tab line, and draws no tab line; the sub-tab line of the area and the section line stay below the header as
// with NavTabs, and an area with one tab has no sub-tab line; the path of the header holds the area alone. The field is a click target of ZoneTabs that carries the
// area, it is drawn as the focused tab while ZoneTabs has the focus, it shortens as the section of
// NavPathHeader does, and the mode tab stands in it as text without mark and target. A screen with this form
// reports ZoneTabs for the field, ZoneSubtabs for the sub-tab line and ZoneSections for the section line, so the application runs left and right
// at ZoneTabs as a step through the areas and StepZoneLevel walks field, sub-tab line and work area; it opens
// PathNav.OpenAreas for enter and for a click on the field. A screen with a path form reports ZonePath instead
// of ZoneTabs and ZoneSubtabs. The focus zones have a fixed order that CycleZone walks with wrap-around, as
// StepArea and StepTab do for the tabs, and StepSection for the sections. ZoneSections follows ZoneSubtabs and
// stands before ZonePath, ZoneDocTabs and the work zones. StepZoneLevel steps vertically between the tab line, the sub-tab
// line, the section line or the path line and the work area, skips a missing line and does not wrap.
//
// An Area with Window is no page: it is an entry that opens a window, such as the settings. The tab line draws it at
// its right end, in shorter forms where the line is short, so it stays in reach where tabs are hidden, and the sidebar
// and its strip pin it at the bottom, below a rule. StepArea passes it by, and PathNav lists it without pages. It is
// never the active area: the application opens the window for a click or a choice of it and leaves ActiveArea. Its
// direct targets, such as one section of the settings, are commands of the CommandLine and rows of
// ActionOverviewSpec.Targets, which call Settings.Show before they open the window or the page.
//
// NavSidebar puts the navigation into a sidebar at the left, for a terminal that has width to spare and no height. The
// header keeps the full width. Below it stand the sidebar, down to the status bar or footer, and at its right the line of open
// documents, the action bar and the workspace; there is no tab line, sub-tab line or section line. Frame.Workspace gives
// the room beside it, in which a toast stands and a window too large for the screen. The sidebar shows each area with
// its icon and name, its tabs below it and their sections below these, without the group separators. Only the current
// area is unfolded, the arrow before another one unfolds it. The current place is filled and what it lies in stands in
// the accent colour; without colour brackets mark it.
//
// Collapsed, it is a strip with the icon of each area, or the first letter of its name where it has no icon. This is the
// one place where an icon stands without its name: a click on an area with pages opens them in a list beside the strip
// that has the name of the area as its title, a tooltip gives the name, and the header names the current place behind
// the version, such as "Settings › General". The icon of the current area is filled, also on one of its pages, and
// stands in brackets without colour. The button at the lower end, « or », and the action SidebarKeys.Toggle collapse
// and expand it; ActionSidebar of SuggestedActions has the key b. On the strip the button is three rows high and a click
// target all over; where the height is scarce it shrinks to one row before an area loses its row.
//
// The expanded sidebar is SidebarDefaultWidth cells wide, and the left button drags the line beside it between
// SidebarNarrowest and SidebarWidest. The line is highlighted under the pointer, where no fill shows with its colours
// swapped, and the MouseMap drags it, so the application hands MouseMap.Handle motion and release too. Only a sidebar
// that stands beside the content on a screen of at least SidebarMinWidth has such a line, not the strip and not the
// names over the content. SidebarSpec.Width and Collapsed restore what the user chose, and SidebarSpec.Remember reports
// both after a change: at the end of a drag, also one a narrower screen cuts short, and on collapsing or expanding a
// wide screen. A narrower screen changes neither value.
//
// On a screen narrower than SidebarMinWidth the strip stands first, whatever was chosen for a wide one. Expanding it
// there lays the names over the content, and that choice stays as it is. The names and the list beside the strip close
// by a choice, the back key, a click beside them and their button or icon. While Sidebar.Open reports one of them, a
// MouseMap holds no target behind it, and Sidebar.Update takes every key but that of ActionForceQuit: the application
// gives it the keys first, drops a paste and reports InputNavigation. A screen too narrow for the strip beside a
// workspace of 20 cells has none, and only the names over the content.
//
// The state lives in a Sidebar the application keeps for the screen, not in the frame, and drawing never changes it. A
// screen with this form reports ZoneSidebar as its first zone, in place of those of the navigation lines. There up and
// down move a mark, left and right fold, enter chooses, and the toggle acts everywhere. What does not fit the height
// scrolls. A choice comes back as a PathChoice, which the application runs as a click on that tab:
//
//	spec.Nav, spec.Sidebar = tui.NavSidebar, sidebar
//	...
//	if choice, handled := sidebar.Update(frame, spec, key); handled { // before the keys of the page
//		return m.open(choice) // the zero value opens nothing
//	}
//	if choice, handled := sidebar.Click(frame, spec, result); handled { // before the other targets; Wheel likewise
//		return m.open(choice)
//	}
//	sidebar.Act(frame, spec, tui.ActionSidebar) // where the key table reports the toggle, wherever the focus is
//
// A Toast is a short card about what just happened, such as that something was copied or saved. The application
// sets FrameSpec.Toast with its own clock in Shown and Now; Frame.Render and WindowStack.Draw draw it at the
// lower right of the workspace, over the content and over open windows, never over the header, the status bar or the footer and
// without moving anything. It shows the sentence, a glyph and colour of its kind and a bar that shrinks until
// it expires; where the room is small the bar goes first, then the frame of the card. The kit starts no timer:
// while Toast.Active holds, the application draws again on its own tick, and only then. It takes no focus and no
// key. Its target is ItemToast, which a MouseMap puts above all others: the application hands every click to
// Toast.Click first, which closes the toast, and goes on only where that reports false. A new toast replaces the
// old one. What runs is shown by a StatusMark, not by a toast.
//
// An Inbox holds what the person must not miss: warnings, errors and important information that belong to no
// page. A success never goes there, and no text of a message may hold a secret. Each InboxEntry has a stable ID,
// a kind, a title, optional details, the time the application gives it and optionally an action that leads to
// the cause. Put with the same ID replaces a message, Remove takes it back once its cause is gone, and
// InboxLimit bounds how many are kept, the oldest going first. The inbox lives in memory only. Inbox.Mark is
// the mark of the header, with the number behind the glyph of the most severe kind, and nothing stands there
// without a message. InboxView is the window: open it on a WindowStack, where it lists the newest first with
// every detail in full, marks one message, leads to its cause by Enter or a double click, removes it or all of
// them, and closes by Back. Where a toast reports a failure, the application puts the same failure into the
// inbox. InboxAction has no standard key.
//
// With FrameSpec.StatusTop, FrameSpec.Usage adds a usage line, such as the load of the host: one fixed row directly below the header in
// every form of the navigation, so the name keeps its place when the line comes or goes. Each UsageValue has
// a stable ID, a long and a short label, its text, a fixed Width in cells so nothing moves while numbers change,
// a UsageLevel and a Rank. The label stands dimmed and the value in the text colour; UsageWarn and UsageFail
// draw it in the colours Warn and Fail, and without colour a character after the value carries the level, an
// ASCII one in an ASCII terminal. The row is never wrapped. Where it is too narrow, every value takes its
// short label, then the values go by Rank, the lowest first and, of equal rank, the later one; where no value
// fits there is no row. Where the workspace would keep fewer than UsageMinWorkspace rows with the line, the
// whole line goes before the workspace loses a row; Workspace and Render apply the same rule, so the
// application reads the room from Workspace. FrameSpec.UsageAction makes each drawn value a click target over
// its cells that carries the value's ID in Target.Item. UsageAction defines the action that switches the
// line, without a standard key: the application chooses the key, switches the line and saves the choice. The
// package hostusage builds the values from a hostmetrics.Snapshot. The kit starts no timer for it; the
// application samples on its own tick. The product name stands bold in the accent colour, bold without
// colour.
//
// A Tooltip over any usage value, in the usage line or the status bar, shows the card of all values of
// FrameSpec.Usage, also of those without room there: a line each with the long name and UsageValue.Card, else Text,
// the value under the pointer marked, in the colour of its level and without colour with its mark. The card stands at
// the same place for every value, directly over the first row of the status bar at the end the values stand at, or
// directly under the usage line at the side of UsageAlign. It follows the rules of a tooltip: the same delay, ended
// by a key, a click, the wheel and by leaving the values, and only where the application keeps a Tooltip. It stays
// open from one value to the next, and new numbers move and resize nothing; a longer line widens it. A screen too low
// for all lines shows no card. No value has a tooltip of its own. Since the card needs a mouse, an application shows
// its values on a page as well; a click on a value runs UsageAction, which on a phone is the way there.
//
// The action bar holds the actions of the page as buttons, in a row directly below the rule in every form of the
// navigation. An application names them in FrameSpec.Footer and needs nothing more; FrameSpec.Bar puts the most
// important ones first. At the left stand the actions of Bar in their order, the answers of an open question, the other
// hints by their priority and the ones that always stay; at the right end always stand the action overview and the help.
// The frame adds these two where the key table holds ActionActions and ActionHelp, or a second way of them, with a key
// that acts in the input focus, and the page does not name them itself: a click yields the action of the first such way,
// in a text field ActionActionsF4 and ActionHelpF9. An action of Bar and Footer stands once.
//
// A button shows its label, never its key: the key stands in the action overview beside name and sentence. The icon
// of the action (Action.IconName) stands before the label where Styles.WithIcons shows one. An application names it once on the action, and the context menu draws the same; the actions of the kit, such as
// those of StandardActions, bring icons of the set of tui/icons. All buttons look alike, without a kind: one with consequences asks in a Dialog, which is where warning and danger show.
// The bar is one quiet fill over the whole width, the Surface of the palette, with the labels in the text colour, and
// the blanks around the labels alone part two buttons. Where no fill can be told from the ground, without colour or where the surface is the ground as in 16
// colours, the row is reversed; ProfileNone shows the text alone. A hint without a label takes the name of its action
// (Action.Help), and one of an action the table does not know shows its placeholder. Each button is a click target with
// its action over its whole width and no focus zone.
//
// Where the buttons do not fit one row, the bar wraps between them, never inside a name; the action overview and the
// help stay at the right end of the first row. A further row stands only while the workspace keeps FooterMinWorkspace
// rows, and counts the buttons that act where nothing is typed, so typing does not move the workspace. Where the rows
// do not suffice, buttons show their icon alone from the back, and the tooltip names them: the hints first, the one
// with the highest Priority before the others and of equal ones the later, then the actions of Bar from the last one,
// the hints that always stay, the answers and the two at the right end. An icon never goes to keep a name. Only where
// the icons alone do not fit, or a button has none, do buttons leave: the hints, the actions of Bar, then the hints
// that always stay; answers are shortened instead of leaving, and the help goes last, so the way to the overview stays.
// A tool enables tooltips (Tooltip) for the names to be at hand. What leaves the bar stands in the action overview, see
// ActionOverviewSpec.Hints, and its key acts all the same; a key table without ActionActions has no such place. An action without a key that acts in
// the input focus does not appear, so a click is never stronger than a key, but the row stands wherever the page or the
// table has an action for it, so the workspace does not move while the person types.
//
// Keymap.Hints resolves each hint to the keys of its action that act in the input focus of the screen, so nothing
// names a key that does nothing, and folds hints whose labels read the same into one group; a language with longer words
// folds two hints by giving them the same text, never by an empty one. In the bar such a group is one button, which runs
// the first action; the overview has a row for each. The key line of a window draws the keys, joined by a stroke,
// before the label, and each yields its own action. A hint of kind HintNavigation, a key that only moves or scrolls, is
// no button and appears in no key line; the key acts all the same, and the help names it, as does the overview of a
// window.
//
// By default a status bar stands in the last row over the full width, also below a sidebar. At the left stand the
// values of FrameSpec.Usage, always with their short labels, then the position and the hints without an action; at
// the right end the marks of FrameSpec.Status and, last, the note on a newer release as "Update v1.5.0". The header
// keeps the name, the running version and the current place where the form of the navigation puts it there, and there
// is no usage line. Marks and note take clicks as in the header and a value runs UsageAction. The hints with an
// action are no part of the bar: they stand in the action bar and the action overview. With nothing to show there is
// no bar, and the workspace reaches the last row.
//
// FrameSpec.StatusBar gives the bar entries of the application and decides where the ready ones stand: Left and Right list
// the entries of either side in their order, each a StatusItem with a StatusPart (the usage values, the position, the
// hints, the states, the messages, the note on a newer release) or with a StatusMark of the application. A part without a
// place is left out everywhere, and DefaultStatusBar is the usual bar to add to. An entry of the application has a text,
// which names it, and optionally shorter forms, an icon (IconName), an element colour (Color), an action, a tooltip (Tip)
// and a rank, or a Kind, which makes it a state: an icon then takes the place of the status glyph, in the colour of the
// kind. It is no button and keeps its spelling. A number that changes goes into Value with a Width, the cells it always
// takes. Two neighbouring marks stand two blanks apart, a line parts every other two.
//
//	spec.StatusBar = tui.DefaultStatusBar()
//	spec.StatusBar.Left = append([]tui.StatusItem{{Mark: tui.StatusMark{Text: branch, IconName: "branch", Color: tui.ElementBlue,
//		Action: actBranch}}}, spec.StatusBar.Left...)
//
// Where the width runs short, first the marks take their shorter forms, MarkNormal before MarkBeforeNormal before
// MarkAlways. The last form of an entry with an icon is the icon alone, which its tooltip names; an icon never goes to
// keep a text. A state and an entry of rank MarkAlways keep their word, and so does an entry whose icon does not show.
// Then what matters less leaves: the usage values by Rank, the hints, the position, the marks of rank MarkNormal. In a bar
// without an entry of the application the usage values but the last one leave before the marks take shorter forms, and the
// note keeps the word "Update" until the position is gone.
//
// The bar takes a second row only where the marks of the ranks MarkBeforeNormal and MarkAlways and the note do not fit one
// in their shortest forms, and only while the workspace keeps FooterMinWorkspace rows; a further row of the action bar
// gives way before it. The entries then fill both rows in their order, each side at its end, and what fits returns. There
// is no third row. Without the second row the marks of rank MarkBeforeNormal leave after those of MarkNormal, and those of
// MarkAlways and the note stay; a line too narrow for them is cut at its end. The usage values, the position and a Value
// with a Width never change the height, nor does the number of the messages from Inbox.Mark; a number an application writes
// into Text can. Where the workspace would keep fewer than UsageMinWorkspace rows, there is neither bar nor footer, and
// marks and note stand in the header as with FrameSpec.StatusTop, the entries of the application among them, except that
// the name and then the version and the path leave before one of them would be cut; only a terminal of a single row has the
// action bar in its place.
// An application gives every state that needs a reaction the rank MarkAlways and a short form.
//
// Frame.StatusBar draws the same bar for a screen without a frame, with the same clicks, tooltips and card. The
// application gives the styles, the width in FrameSpec.Width and at most one or two rows, puts the lines at the bottom
// of its screen and moves the targets down with OffsetTargets; the lines start at the left edge and take the whole
// width.
//
//	lines, targets := tui.NewFrame(nil, text).StatusBar(styles, tui.FrameSpec{Width: w, Status: marks}, 2)
//	targets = tui.OffsetTargets(targets, 0, h-len(lines))
//
// FrameSpec.StatusTop keeps the marks and the note in the header and draws a footer instead of the bar. The footer holds
// no button and takes no click. It shows the position in a list, dimmed at the right end, and the hints without an
// action, which are text alone, dimmed at the left. Without either there is no footer, and the workspace reaches the last
// row. It takes a second line only where the text does not fit one, never for the position alone, and only while the
// workspace keeps FooterMinWorkspace rows; FrameSpec.FooterRows 1 keeps it to one. A hint is never split between the
// lines. Where the text does not fit the lines there are, the position goes first, then the normal hints by priority and,
// of equal priority, the later one.
//
// Every button of the kit stands on the same fill, so what has a fill takes a click and plain text does not;
// Styles.Button draws one with its label. The name of an action begins with a capital letter on every button, in the
// context menu and in the action overview, also a name the application gives; a first word that holds a capital
// already, such as "iOS", keeps its spelling, and the command line keeps its names in lower case. Only the focused
// button and the one that answers enter take the accent fill, and only the confirming answer of a destructive question
// the fail fill. Where colour cannot show it, a ">" leads the focused button, and the answer to enter in a dialog or
// form, and a "!" the destroying one; only ProfileNone draws brackets around a button outside the action bar.
//
// The answers of a dialog and the buttons of a form stand bottom right, after the content, in one order:
// further ones, then cancel, and the main one last, also where they wrap; tab and shift+tab reach them in that
// order. Every framed window with a head ends it in a close sign, "×" or "x" without Unicode, a click target that
// does what the back key of the window does: a Dialog gives the answer that cancels, never the destroying one, and
// a Form reports back, so the application asks before it leaves a changed form. A ContextMenu, the list of values of
// a FilterBar or a Form and the calendar have none.
//
// The mouse is a second way to the same actions and never stronger than a key. Render and the other drawing
// parts return the targets they drew; a MouseMap holds the targets of one drawn frame. A click reports the
// action, area, tab or item of the target it hit, which the application runs exactly as it runs the key or the
// tab click, with every question and check of that way; the free area of a zone reports the zone to focus, and an
// element inside a zone wins over it. A wheel notch reports the zone under the pointer, so a side pane scrolls
// without taking the focus. The application disables the map where the mouse is switched off, while a key is
// captured and while the terminal is too small; under a dialog it passes the targets of the dialog alone, so the background takes no
// click, and it passes the targets of the action bar only where that holds the answers of a question. A notch
// over a dialog whose details scroll reports ZoneDetail, which the application hands to Dialog.Wheel; beside
// the dialog it reports no zone, so nothing scrolls. Over the suggestions of an input it reports ZoneForm.
//
// The wheel scrolls what is in sight, WheelTextLines a notch, and stops at the ends; where everything fits it does
// nothing. It moves neither a selection nor the focus, in a List, FileBrowser, PathNav, ActionOverview,
// CommandLine, ContextMenu, filter window, Form, the search of the Help and the lists of suggestions and values. The next
// key that moves the selection brings it back into sight and goes on from there. Enter, and every other key that acts
// on a selection out of sight, only brings it into sight at the first press; that includes the actions of the
// application on the level LevelLetter or LevelCtrl that the part is handed, except ActionNew, ActionReload,
// ActionFilter, ActionSearch, ActionQuit and ActionUpdate. A click hits what is shown. CanWheel reports whether
// Wheel would scroll, so an application may scroll the page around a part that is at its end. WheelStep is for what
// the wheel steps through instead, such as tabs.
//
// A Form scrolls as a page, and its open calendar moves by weeks instead. The next key that moves the focus, tab,
// the arrows and the page keys, brings a focused field out of sight back and goes on from there. Enter, the toggle key,
// backspace, delete and the other keys that change or select in it only bring it into sight, as do the keys of the
// application on the levels named above. Typed and pasted text brings it into sight and lands in it, and the save key
// saves as ever.
//
// A click marks and a double click opens, wherever something else can be done with an element before it is opened,
// such as a row of a List; where nothing else can, one click acts. The first click always acts at once. Clicks, one
// for the screen and handed to every NewMouseMap, remembers it: a second click on the same target, at most half a
// second and one cell away, comes back with MouseResult.Double. The element counts and not its place, so an entry
// that moved between the two clicks still opens and the one that took its place does not. Where the first click
// changed the screen, a second one that quick never hits what came up under the pointer, while two quick clicks
// on one button stay two. Tick boxes, group rows and column titles know no double click.
//
//	m = tui.NewMouseMap(targets, enabled, &clicks) // clicks is a field of the application, a tui.Clicks
//
// A terminal keeps the shape of its pointer, so a Hover highlights what a click would hit: every target that names an
// action, area, tab, section or element, such as a button, a row, a column title, a field, an answer or a scroll bar.
// The free area of a zone, the ground of a panel or window and what is no target never change, and of a row the
// cells of its own targets, such as a tick box, are highlighted on their own. A plain cell takes the selection
// fill, one with that fill a stronger one and one with the accent fill a blend with the text colour. With 16
// colours, without colour and where no fill would differ the cells are underlined, and reversed where they are
// underlined already. ProfileNone has no attributes and shows nothing. Only reports of the pointer with no button
// held tell where it is: the application sets Hover.MouseMode on its view, tea.MouseModeAllMotion, with which the
// terminal sends a report for every cell the pointer crosses, over a remote connection too. To draw no more than
// needed, the application keeps the finished screen, after Styles.Paint and Icons.Place, and highlights that:
//
//	if event, ok := msg.(tea.MouseMsg); ok {
//		if bare, changed := hover.Move(m, event); bare {
//			if changed {
//				view = hover.Draw(styles, screen, m)
//			}
//			return model, nil // nothing else reads this motion
//		}
//	}
//
// After each newly drawn screen it calls Draw with the new map, so no highlight stays where its target is gone.
//
// A Tooltip says what the target under the pointer is, once the pointer rested on it for Tooltip.Delay, half a
// second by default: for a button
// the sentence of its action and the keys that act now, which the button itself does not show, for the close sign and
// the calendar sign what they do, and for a name the screen cuts short the name in full: the values of a List row, a
// field of a FilterBar and a tab in its short form. A tab of DocTabs gives the whole place of its document. A button
// of the action bar that shows its icon alone, or only a part of its name, names it in the first line, and so does an
// entry of the status bar that shows its icon alone. An application gives its own targets a text with Target.Tip and
// their key apart from it with Target.TipKey; one with nothing else shows it and takes no click. The key stands last,
// or alone without a text, bold and in the accent colour, without brackets. A text the target already shows gives no
// tooltip. It is optional: an application that wants tooltips keeps a Tooltip beside its Hover, whose mouse mode it
// needs, and hands it every message first. Nothing may stand in a tooltip alone, since it needs a mouse. What says
// everything already, such as a row in full, a line of the command line or a row of a menu, has none.
//
//	cmd, changed := tooltip.Update(m, msg) // run cmd; where changed is true, draw as below
//	...
//	view = tooltip.Draw(styles, hover.Draw(styles, screen, m), m, tui.TooltipSpec{Keys: keys, Input: input, Text: text, Width: w, Height: h})
//	v.Images = tooltip.Pictures(images) // where the application shows pictures
//
// A part whose content does not fit draws a scroll bar one cell wide at its right edge: a dimmed track, "▕" or "|" in
// an ASCII terminal, and on it the thumb, "▐" or "#", as large as the part in sight is of the whole and at an end of
// the track exactly where the content is at that end. Where everything fits there is none, and outside a frame, whose
// padding holds it, its column stays free, so no text moves when it comes or goes. Every part that scrolls up
// and down has it: a List, with the file browser and the overlays that draw one, a FilterBar with its list of values
// and its fields in the overlay, a TextView, a MarkdownView, a LogView, an Editor, a Chat, a Form with its open list of values, a
// Dialog, the suggestions under an input, an Explanation, the Help, an ActionOverview, a CommandLine, a ContextMenu,
// an InboxView, Sections and a ScrollArea. Only a field of several lines, which scrolls with its cursor alone, has none. A press on the
// track brings the thumb there, and dragging with the left button held keeps the thumb under the pointer, also where
// that leaves the bar, until the release or until a frame shows the bar no more. It leaves the
// selection of a list and the focus of a Form where they are, as the wheel does, and a LogView stops and resumes to
// follow as with the wheel. MouseMap.Handle scrolls the
// part itself: the application hands it every mouse event, motion and release included, or hands them to
// WindowStack.Update, passes Clicks to every NewMouseMap, and draws again after each event. The press reports the zone
// to focus and no action, motion and release report nothing. With the mouse switched off the bar only shows the place.
//
// An element can have a context menu: a small window at the pointer with the key and the name of each action that acts
// on it now. A Target asks for it with Menu, as the entries of a List with ListSpec.Menu, those of a FileBrowser with
// FileBrowserSpec.Menu and any target of the application do, such as a card. The right button and a click with alt, or
// ctrl with Clicks.MenuCtrl, then come back as MouseResult.Menu with the element and the cell of the pointer, and so
// does a long press, held at least HoldTime without leaving its cell, where a click only marks (Target.MenuHold). The
// press itself still acts at once, and Handle needs the motions and the release too. Shift stays with the terminal.
// Clicks.NoRightClick makes the right button do nothing, which uiprefs offers as the "right_click" setting; the other
// two ways stay. The application marks the element first, with MenuEntry of the list or the browser, and opens the
// menu with WindowStack.OpenContextMenu:
//
//	if id, ok := list.MenuEntry(r); ok { // r.Menu is set
//		err := stack.OpenContextMenu(tui.ContextMenuSpec{X: r.X, Y: r.Y, Keys: keys, Actions: actionsOf(id),
//			Acts: func(act tui.ActionID) bool { id, ok := list.MenuEntry(r); return ok && acts(act, id) }}, page, run)
//	}
//
// A row holds the icon of the action and its name at the left and the key dimmed at
// the right. The names stand in one column, also that of an action without an icon; where no row has one to show,
// there is no such column. A Hint with GroupStart sets a line before its row, which takes no click and no mark, counts
// in the height and scrolls with the rows; a group start of an action the menu leaves out passes to the next one.
//
// The menu is a shortcut and no place of its own: every action in it also stands in the action overview of the page,
// and run is the function the key of the action calls, so a question comes as with the key. Acts is asked before that:
// it marks the element again, which another entry may have pushed away meanwhile, and says whether the action still
// acts. Up, down and enter, a click on a row and the key of a listed action choose; the back key and a click beside the
// menu close it and do nothing else. It opens below and right of the pointer, above or left where the screen ends, and
// scrolls where it does not fit. Unlike the other windows it leaves the screen behind it undimmed. An element without an
// action opens none.
//
// With CloseOutside, a click outside the frame of an open modal acts as Esc, the back key of the overlay, does
// (for a dialog the answer Esc gives): the overlay then adds targets of ZoneOutside, which cover the screen
// around the frame and none of the frame itself, to the targets its Overlay returns, and Click reads a
// MouseResult of that zone. A click inside the frame that hits no target never closes, since it lies beside
// those targets. A form reports Keys.Back with handled false, as Esc does, so the application asks before it
// discards a changed form, and an open list of values or calendar closes first. A list acts as Back does
// through Act: it clears a filter and otherwise comes back unhandled, which the application closes the modal on
// as on the key. A click on the action bar or the header behind the modal is outside as well and runs nothing.
// A command line closes as Keys.Back does, an explanation reports Keys.Back, and so does an action overview. An explanation is the one
// exception to the rule on the frame: a click inside its frame beside its keys and address closes it with or
// without the option. The View drawn in a terminal too small for an overlay has no frame and no such targets.
//
// A WindowStack holds the open windows, for an application that does not route input and drawing itself. Open puts
// any Modal on top; OpenList, OpenPathNav, OpenCommandLine, OpenDocTabs, OpenLogFilter and OpenFilterBar do so for the
// parts that answer with a value of their own, and package doctorview opens its question with View.OpenQuestion. Each takes a
// function that gets the answer of that window and no other, even where it opens further windows. For a Modal and a
// List it also says whether the window closes, so a refused save keeps its form; Window.Close closes one from
// elsewhere, such as a form once the question over it is answered. While Active says that a window is open, Update
// takes every key, paste and mouse event with the MouseMap of the last drawing and hands it to the top window: the
// key line and the action bar act as the keys of their actions, the wheel scrolls a Dialog under a notch over its details and
// every other window anywhere, and a window that takes no text drops a paste. A window that closes uncovers the one
// below as it was, and Top names the part on top. A window that does nothing with the back key answers with WindowStackSpec.Back. Draw draws the frame,
// dimmed, and the windows over it; a window without room stands in the workspace with its actions in the action bar,
// which take clicks while header and tabs take none. A TextSelection reads the mouse before Update.
//
// A Modal of another package that draws its own page stands in the same window with Styles.OverlayPage.
//
// Window.Keys names the page of the key table for a Modal that is no part of this package, so that the overview over it
// lists its actions.
//
// Window.OnMenu gives the elements of a window their context menu, whose choice Window.Act runs as the key in that
// window. A right click while a window is open concerns that window alone.
//
// Over a window the help action opens the help that WindowStackSpec.NewHelp builds for the screen IDs
// (Window.Screen) of the open windows, and the overview action the overview of that window: its Hints, the buttons and
// the info key of a Form, back and the help, each where its key acts now, and no action of the page. A chosen row
// closes the overview and acts in the window as its key, also in a text field. Closing either returns to the window
// with everything typed, an open list of values included. Neither stands over the other: the overview key closes
// the help for the overview of what lies below, as the line in the help does, and the help key the overview for the
// help. An application that opens the overview or the help of its page with Open gets these two actions as answers.
// Such an overview, opened over the page or over its help, also lists every action the page shows in its bar, unless
// ActionOverviewSpec.Hints names others.
// The second ways act as the first, so f9 and f4 serve a text field.
//
// A Sections folds long content of a page, such as the release notes of several versions or long lists of
// packages, under title lines. It is a means to read long content and no aim of its own: neither every small
// part nor the whole page is a section. Each Section has a stable ID, a title, an optional note, styled lines
// and a default, open unless Closed. The arrow before the title says open or closed, also without colour, and
// the whole title line is the click target; a Fixed section has no arrow, is no target and stays open. Up and
// down move between the title lines and scroll, enter or a click folds, and from two foldable sections on
// buttons fold all of them or none, which SectionsKeys may also name for keys and commands. What the person
// folded stays with the ID for the life of the instance, also through SetSections, and the title line keeps
// its place on the screen. A single Collapsible sets one section into a page of the application, such as a
// block of notes. The text of the lines can be selected with the mouse, and a click on it folds nothing.
//
// A ScrollArea scrolls a page the application draws itself, such as a detail view of several framed parts with
// buttons of its own. It holds nothing but the position. The application draws its rows in ContentWidth cells,
// which are the same with and without the scroll bar, escapes the data in them as for FrameSpec.Workspace, and
// hands rows and targets, counted from the first row, to View with the size of the area. View returns the rows in
// sight and their targets cut to them, with the scroll bar where they do not fit. Update and Act scroll by the
// actions of ScrollAreaKeys and Wheel by the wheel; Offset reads the position, SetOffset sets it and Show brings
// a row into sight, both from the next View on, which also keeps it within the rows.
//
//	lines, targets := myPage(area.ContentWidth(width))
//	view, targets := area.View(styles, lines, targets, width, height)
//
// A TextSelection selects text with the mouse, one for the screen. The application hands it every mouse event with
// the MouseMap of the frame on screen. On every key it first asks CopyKey, which hands back the text for ctrl+c and
// keeps the selection, and else calls Clear. Dragging with the left button held from the
// text of a part that supports it selects characters of that part, over several lines too, and the part highlights
// them in the selection fill, reverse video without one; a terminal without colour shows no highlight. The release
// returns the text, which the application hands to the clipboard and reports. A press starts a selection only
// where that text is the topmost target, so a button, an overlay or a part drawn later keeps its click; the
// selection stays within the rows shown and does not scroll, and it ends with the next click or other key.
//
// A click and a drag stay apart. A press on selectable text is held back: after Mouse read a click, Holds says so,
// and the application does not hand that press to Handle. At the release without motion, Replay returns the held
// press, and the application handles it as the click it was, so a click acts as before, only at the release; a
// drag never acts as a click and so never marks, opens, folds or presses anything. A press anywhere else, on a
// button, a tick box, a field being typed into or a target without text, is no held press and acts at once. The
// application therefore reads the event with Mouse, returns while Holds is true for a click, replaces the event by
// what Replay returns, and hands the rest to Handle:
//
//	if text, copied := sel.Mouse(m, msg); copied { /* hand text to the clipboard */ }
//	if _, ok := msg.(tea.MouseClickMsg); ok && sel.Holds() { return }
//	if click, ok := sel.Replay(); ok { msg = click }
//
// TextView, MarkdownView, LogView, Sections and Collapsible support the selection, and so do List, with the file browser and
// the path overlays that draw one, the values a Form shows, Dialog, Help and Explanation. The text holds content
// only. In TextView and
// LogView, line numbers, the mark, time and source columns, the mark of a cut line, the ellipsis and the fill
// right of a line never come with it; a line break ends each line of the content, never a row where the view
// wraps, and a drag right of the end of a line or onto its ellipsis takes the line to its end. A List gives the
// cell values as drawn, escaped and cut as shown, with a tab between cells and a line break between rows; the
// header, the rule, tick boxes, fold glyphs, the indent and the counts never come with it, a group row gives
// its title and its cells, and a press on a tick box starts nothing. A Form offers each shown value as a part
// of its own, one field per selection: the text of a one-line field that is not being typed into, the label of a choice,
// a key, a date, the value of a list and of a read-only field; never the label of the field, its marker,
// hint, problems or buttons, and not the choices of a multiple choice. Dialog, Help and Explanation give the
// question, the consequence and the details, the text of the topic, or the text, the term and the address, one
// line break between paragraphs and none where a paragraph wraps; the prompt sign of a detail, the tabs of
// Help, keys, buttons, the position line, the input and the messages never come with it. A MarkdownView gives its text
// without the Markdown marks, the number, bullet or box of a list item with the item, a tab between the cells of a table
// and a blank line where one stands between paragraphs, never a line, a bar or an indent it draws. It is the text as
// drawn: a control character as its escape, a tab of a TextView as its spaces and a wide character whole.
//
// Mouse reports never become text. An InputFilter, installed with tea.WithFilter and attached to the program,
// drops the pieces of a report that a terminal behind SSH or tmux delivered in more than one read, so a text
// or passphrase field never receives them, and merges a wheel notch the terminal reports twice. Characters
// typed by hand, pasted or arriving outside the short window of a report pass unchanged; keys it held back
// arrive later as one InputBatch.
//
// A CommandLine runs commands by name: lower-case words without arguments, with aliases that keep older names
// valid. Typing filters, an exact name first, then names that begin with the text, then a word that does, then
// the text inside a word; the empty line lists the commands that are not hidden. A command names an action the
// application already has, which a key, a tab click or a row of its screen triggers, and where it opens one,
// the area and tab, so Update and Click yield what the dispatcher of the application runs for that trigger:
// the line is a register of existing actions, never a second way to operate, and a key is optional. A command
// may carry a Kind, CommandGo for what only opens an area, sub-tab, view or form and CommandDo for what
// triggers or switches something; the word shows as a fixed prefix in a column between icon and name, in
// every character set, never translated like the prompt. The column shows once any command has a kind and
// stays empty for one without, so the names stay flush. The prefix is optional when typing: the bare name
// matches as above. Text that begins with the word go or do and a blank limits the line to the commands of
// that kind, which match the rest of the text in the same order; "go " alone lists every command of the kind
// that is not hidden, and those of the other kind drop out. A command without kind behaves as before and
// matches the whole text, even one that begins with "go ". A name or alias is unique within its kind, so a go
// and a do command may share one and the bare name matches both in list order; a command without kind shares
// its names with no other command. It acts
// only where Available says its trigger acts, in the Context the application sets when it opens the line;
// anywhere else the line stays open with the typed text and the reason. The line reads keys where text is
// typed, so a letter is always text; it edits its text as a text line does and moves the choice with the
// actions of CommandLineKeys, while the wheel scrolls the matches and leaves the choice. View draws a
// panel with an optional icon before each name, in a Unicode terminal only, and the key in force beside it,
// rows that scroll with the choice and one target per row. Overlay draws it at the top of the room it may
// cover, centred across it, over the dimmed screen, with a key line of its own from Hints whose keys a click
// answers like the keys do; where the room is too small it returns ok false, and the application draws View
// in the workspace and Hints in the action bar.
//
// A List shows the entries an application hands it, each with a stable ItemID, its cells and a group key, as a
// table under bold upper-case column titles with a rule below them, "─" or "-" in an ASCII terminal. The
// selection follows the ID, never the position, when the entries, the filter or the grouping change; it is
// on screen unless the wheel scrolled away from it, and where the height is short the frame of the search, the rule,
// the titles, the note, the line below the search and the search give way in this order; the scroll position stays
// while the selection is on the page. The filter reads the
// cells and the search text of an entry, ignores case, and only decides what shows: it removes nothing and
// keeps the order. A list whose letters are actions starts the filter with its search key; a pure choice list
// filters with every typed character. The filter is a text line: the actions of the list move the rows, and
// left and right its cursor where no group is left to fold. Enter keeps a typed filter, the first back clears
// it, and the next one is left to the application. Groups are presentation only: the entries of a group stand
// four cells in, plain space with no tree characters; they stand in alphabetical order of their shown title
// with the group without key last (an outline keeps the order of SetGroups), left, right and enter fold them, a
// filter opens the groups with hits without changing their fold state. The list draws no position in numbers;
// Position gives one for FrameSpec.Position where an application wants it, counted in entries only, "pos/total" or,
// with a filter, "pos/shown (N total)". SetGroups gives a group, by the key in ListItem.Group,
// a title and cells; the row then shows the fold glyph, the box, the category mark, the title and the count as
// the group head in the first column, and the cells from the second column on by the rules of their column; the
// first cell is not shown. The fold state, the partial selection and the marked row follow the key, so new
// titles or cells lose none of them, and the filter never reads them. A described group with Keep shows also
// without entries, as a row that marks but neither folds nor ticks. SelectedGroup names the marked group row;
// Selected and Current stay empty there. When a row does not fit, the free text column gives way first, then
// the short labels of a column, then the optional columns from the right, and then the widest values, never
// below their title, for group rows as for entries; the first column and the group head are never cut, and the
// widths come from every entry and described group, so they stay while a filter is typed. An empty list shows
// the application's sentence with the next step, which SetEmpty sets for each state, and a filter without match
// names the key that clears it. Shown names the entries the filter lets through in the order they show, also
// those of folded groups. SetNote adds a note that stays above the column titles, under the search line,
// whatever the list shows below: while it scrolls, filters, finds nothing or is empty. The text is finished
// and translated like the empty sentence, wraps to the width with two cells of indent, and has its control
// characters escaped always. With warn it stands in the warning style behind the warning sign, as the
// question of a Dialog does, otherwise dimmed; empty text removes it. Without a note nothing is drawn for it.
// Drawing costs only the visible rows and the groups; SetItems and each change of the filter run once over all
// entries.
//
// Two setters serve an application whose entries take more than one filter text. SetMatch replaces what the typed filter
// finds: the list still takes the text and shows it, and the function says which entries show. The columns, the frame of
// the modal and the order stay, a group none of whose entries shows has no row, and where nothing shows without a typed
// filter the sentence of the empty list stands there. SetBar draws a FilterBar inside of the list, between the search
// line and the note, in View and Overlay, and routes keys, clicks, wheel and paste to it: Next and Prev of the bar lead
// to it, Next, Prev, Back, Up and Down leave it, a character typed on a closed field goes into the filter of a list that
// filters as typed, and a value taken from the open list of values leads back to the rows. The open list of values and
// the filter modal of a narrow bar lie over the rows. After each input the application reads FilterBar.Value and calls
// SetMatch. Unfolded reports the open list of values, for which Click gets every click. A bar without room, which goes
// after the note and before the search line, takes no keys and has no hint.
//
// The search of a List, also the one in a filter bar, is the search bar every search shares, see below at Form. It
// shows its hint while empty, drawn italic and in the accent colour so it stands out from typed text.
//
// A List with Ticks picks any number of entries: a tick box before the first column, "[ ]", "[x]" and for a
// group with some of its entries ticked "[-]", so the three states differ without colour, and Ticked and
// SetTicked read and set the IDs. The toggle key ticks the marked entry; on a group row it steps the group
// through the partial selection it had, all and none and back to the partial selection, or between all and
// none where there was none. A single toggle in the group, SetTicked and SetItems forget the partial
// selection. The row of all, with AllRow, above all groups does the same for every entry. While a filter is
// set, the boxes and the toggle count and act on the entries it shows only. A list that filters as typed
// reads a text key such as space as filter text, so the toggle key does not tick there; TickWhileTyping lets
// every key of Toggle tick before the filter reads it, at the price that it types no character, and Hints
// then names it in the text focus too through Hint.WhileTyping. Current gives the marked entry
// with its cells for a panel beside the list.
//
// SetTickRows adds tick rows, each a ListTickRow, under the row of all and above the groups, flat or grouped,
// in the order it was given and drawn like the row of all: tick box, title in the accent colour and, dimmed,
// the number of entries its Match accepts whatever the filter. A tick row ticks the shown entries that Match
// accepts across all groups, except those Exempt names, and stands only while one shown entry matches. Its box
// is "[ ]" while no target is ticked, "[x]" when some are and every tickable one is, otherwise "[-]". The
// toggle key and a click on the box step it as a group is stepped, partial selection, all tickable, none, but
// none clears every target, exempt ones too, and the partial selection comes back without any exempt entry:
// a tick row ticks an exempt entry by no key, click, Act or restore, only the box of the entry itself does.
// The partial selection of tick rows, groups and the row of all, which overlap, is forgotten when another of
// them is toggled, and by a single toggle of an entry they hold. Match and Exempt run when the entries or the
// rows are set, never while drawing. The row of all and the groups still tick their exempt entries. A tick
// row marks no entry, so Selected, Current and SelectedGroup are empty there, SelectedTickRow names it,
// Position does not count it, and enter, left and right fold nothing.
//
// Overlay draws a list as a modal in the way of Dialog.Overlay: under ListSpec.Title the search line, which a
// list that filters as typed always has, the table, one button per ListSpec.Buttons entry with its
// label alone, and the key line. A note of SetNote stands under the search line, fixed, and the table takes the rest
// of the height. The frame is as wide as the entries need: the mark, the room before the first column, the
// table at its natural width and the group rows, the row of all and the tick rows, at least as wide as a
// dialog and at most the room less its margin, where the columns give way as described above. The frame keeps
// its width and its height while a filter is typed, note included, the list scrolls or a group folds, the
// table scrolls with the marked row in view unless the wheel moved it, and the targets are the modal's alone, over the whole width.
// Where the room is too small for the search line,
// the note, the titles, one row, the buttons and the key line, ok is false; the application then draws View in the
// workspace and Hints in the action bar. Hints lists the buttons first and the list keys after them, no action
// twice. A click on a button acts as its key does through Act: an action that is no list key comes back with
// handled false, and the application runs the action of the MouseResult as it runs the key. What enter and
// back mean, and the state from before the modal opened, are the application's.
//
// ListSpec.Extra adds hints of the application, such as the command line and the help, to the key line and to
// Hints. They stand behind the list's own hints in the order given and give way before them where the line is
// short, by Priority as the other normal hints do, so the line drops the up and down hints first, then the
// extra hints from the last. An extra hint is dropped while its keys would be typed text: in a list that
// filters as typed and while a filter is typed after the search key. Each is a click target in the key line,
// but the list never runs it: Update reports its key and Click its target as handled false, and the
// application runs the action. NewList rejects an extra hint without action or with an unknown or doubled
// one, one that names a list key or a button action, and one that is no HintNormal or sets WhileTyping.
//
// ListSpec.Search can also be SearchNone, a list without filter and without search key, for a short choice
// such as a menu, and ListSpec.Outline draws grouped entries as an outline: the groups stand in the order of
// SetGroups and a group row shows its fold glyph and title only.
//
// DocTabs is the line of the open documents of an application, whose tabs come, change, move and go, unlike the
// fixed areas of the frame. The application hands it the tabs with Set, each with a stable ID, a title, the folders
// above it, a short origin, an icon and whether it has unsaved changes, and draws it through FrameSpec.DocTabs
// in place of the tab line or with View in the workspace. It changes no tab itself: Update, Act, Click, Wheel
// and Drag answer with a DocTabRequest to open, close or move a tab, and the application decides, for example
// after a question about unsaved changes, and calls Set again. After names the tab to open once one is closed.
// A click on a tab opens it, one on its close sign or with the middle button closes it, the wheel steps through
// the tabs, and Drag, which reads every mouse event beside the MouseMap, moves the held tab. Tabs of one title
// show the folder that tells them apart, or their origin where only that differs. Where the line runs short the
// origins go, then the icons, then titles are cut in their middle, and then a window that always holds the active
// tab stands between counters of the hidden ones; the window moves only as far as the active tab needs. A counter,
// or the sign at the end while no tab is hidden, opens the choice of all tabs: a List over the screen that filters
// as typed, where a click marks a tab for the buttons that close and move it and a double click opens it.
// While ChoiceOpen is true the application gives the line every key and click and draws Overlay.
//
// A PathNav holds the overlays the path line opens, each a List in a modal with SearchNone and Outline,
// centred over the screen like any Overlay, the current place marked. The overview lists every
// area of FrameSpec.Areas in order, each with its tabs below it, as a tree: enter or a click on an area with
// tabs folds it, and on an area without tabs chooses it. A tab with sections is followed by one entry per
// section, named "Tab > Section". The choice lists the tabs of the active area; OpenSections lists the sections
// of the active tab. The
// application opens one from the state it already holds: OpenClick for the MouseResult of a ZonePath target
// (the area section opens the overview, a tab section the choice of tabs, a section the choice of sections)
// or of a counter of hidden tabs, OpenFocused for enter while the focus is at ZonePath, which follows FrameSpec.PathFocusArea, and OpenOverview for the standard action ActionMenu,
// which acts only where nothing is typed. While Open is true the application gives PathNav
// every key and click and the screen behind takes none, as under a Dialog, passing only the targets that
// Overlay returns. Up, down, page up and down, first and last move, enter or a click on a tab chooses, back
// closes. Update and Click return a PathChoice, the area, tab and section, which the application runs exactly
// as a click on that tab or section; a PathChoice that is the zero value is no choice. PathNav answers with a PathChoice, so
// it has the shape of Modal without satisfying the interface.
//
// A ActionOverview lists the keys of the active page as a modal that is about keys alone. NewActionOverview takes the
// view Keymap.Page returns for the page in force and lists, where the tool gives no lists, every action of the main levels that view sees,
// those of the page and those without a page, with at least one key in force. A row holds the keys, the short
// name (Action.Help) and the sentence (Action.Explain) of the action, and the keys of its second ways
// (Action.SecondWayOf) stand in the same row; an action without a sentence shows its name only. Left out are the
// actions of other pages, the levels for answers and for the help, the action that opens the overview and the
// actions of ActionOverviewKeys, which act inside it. The rows stand in groups: the group of the page
// (TextHelpKeysScreen) first, the groups the table names with Action.Group in the order of their first action,
// the group without a page (TextHelpKeysAll) last; a group without a row does not show, and inside a group the
// order of the table holds. A tool that knows what acts on each screen gives the lists itself:
// ActionOverviewSpec.Screen and Everywhere. With either of them the overview shows exactly those rows in that
// order and no others but those of Hints, under TextHelpKeysScreen and TextHelpKeysAll, and Action.Group has no effect. A row of
// Screen names an action, optionally a short name and a sentence of its own (ActionOverviewRow.Name and Explain)
// that stand instead of Action.Help and Action.Explain, and optionally a subsection (ActionOverviewRow.Section): the rows without one come first,
// then each subsection under its own heading in the order of its first row. The heading and the sentence are
// catalog texts and go through the translator and Escape. A section without a row does not show, and so does a
// row whose action has no key in force. NewActionOverview rejects an action that is in no page of the table, a second way, whose keys stand
// in the row of its first action, and an action that stands twice in the lists or in both. A list may name an
// action of another page and an action of ActionOverviewKeys, so a tool can explain what enter does on its
// screen and show the keys of the overview under "Everywhere"; such a key still acts inside the overview, and
// the row of it, chosen by enter or a click, hands over its action like any row. ActionOverviewSpec.Hints names what the
// page shows in its action bar: an action of it without a row in the table or the lists, such as enter, search and back,
// gets one at the end of the rows without a subsection under TextHelpKeysScreen, with the label of its hint, so every
// button has its key there and none the bar had no room for is lost. A WindowStack sets them itself for the page it
// drew; an application without one hands over FrameSpec.Footer. ActionOverview.Chosen tells a chosen row of back from
// the back key, which closes with the same action. Up, down, page up and down, first and last move the selection and stop at the
// ends; the wheel scrolls the rows and leaves it. Enter or a click on a row hands over its action, and so does the key of any listed
// action, at once and wherever it acts: Update and Click return the action, which the application runs after it
// has closed the overview, and a second way hands over the action of its row.
//
// The search has the focus from the start and ActionOverview.Input is InputText: every character, also that of
// Keys.Overview, of Keys.Search or of a listed action, is text, and only keys that act in a text field act. Enter
// runs the marked row, and back closes at once, also with text in the search, as do those keys of Keys.Overview and
// its second ways that type no character; the key line names one of them. Typing finds, without regard to case, first the names whose word initials or start match,
// then the other names, then the sentences, then the keys; equal matches keep their order, the groups lose their
// headings and the mark goes to the first match. A row holds the icon, the name, the sentence and, at the right
// end, the keys; where the sentence has too little room it stands under the name. The colour of the icon tells the
// group of a row: turquoise for "This screen", violet for "Everywhere" and blue for any other, unless
// ActionOverviewSpec.GroupColors says otherwise; the heading still names the group.
//
// ActionOverviewSpec.Commands makes the overview the one search of a tool with a command line: it takes the Command
// values of CommandLineSpec. Without typed text none shows; typing finds them by name, alias and description, with
// the same go and do prefixes, an exact name or alias before every action, each with its description and key, and
// their icons in the colour of the group they belong to, TextActionsGo for CommandGo and TextActionsCommands for the
// others. Enter or a click on one returns Keys.Enter, and ActionOverview.Command then gives the command, which the
// application runs as one of the command line; one that does not act in ActionOverviewSpec.Context stays dimmed,
// does not run and names its reason. An application
// that hands its commands over opens this overview for ActionCommand, and for ActionMenu with
// ActionOverviewSpec.Areas, which lists the areas first. Without commands nothing changes, and CommandLine and the
// PathNav stay blocks of their own.
//
// Update and Click return Keys.Back or Keys.Overview for a close. The overview stands over the dimmed
// screen with Overlay, titled TextActionsTitle, in a frame as high as every row needs and
// room allows, with the filter above the rows, a scroll bar beside them where they scroll and its own key line;
// in 80 cells every sentence of the standard actions stands whole, wrapped under the column of sentences, and
// a terminal narrower than that stacks the sentence under the name. Where room is too small Overlay reports
// false, and the application draws View in the workspace and Hints in the action bar. Keys are drawn in the accent
// colour and every text goes through Escape.
//
// Area.Key, Tab.Key and NavSection.Key give an entry of the overview and of the choices a key of its own: one
// ASCII letter or digit, shown dimmed in a column of its own at the entry and chosen at once as enter on the
// entry does, so it folds an area with tabs and chooses a tab, a section or an area without tabs. The key acts
// only while the overview or a choice is open and never on a tab or section of a folded area, whose key is not
// shown. Any letter or digit is
// allowed, also one that is a standard action elsewhere, since no action runs while an overlay is open.
// Applications run PathNav.CheckAreas with CheckAreas, in their tests or at start.
//
// The marked row is drawn as selected only while the rows have the focus, as SetFocused says (a new list has it;
// the modal always draws the mark), so no second mark shows while the focus lies elsewhere. A click on a row
// marks it and a double click opens it, as enter does, also in a list without the focus. A single click on the
// marked row opens nothing. Hints names enter "open" while an entry is marked, so a click on that button opens it
// too. With ListSpec.ClickOpens a click on any entry row opens it at once instead, while the rows have the focus,
// and only marks it while they do not. A click on a group row folds it and never
// changes the ticks, a click on a tick box does what the toggle key does, and one on the search line starts the
// search. Each such target carries the action of its key and an Item the list reads back in Click; a target with
// a zone alone is the free area of the zone. A FilterBar holds choice fields of one value or more: left and
// right change the value, and tab and shift+tab step through the fields and leave the bar at its ends. Enter
// opens the list of values: a search line as its first row filters them by part of their text in any case, up,
// down and the optional page keys move the cursor in a few rows that scroll, enter takes the value under it and
// back closes it without change. The panel shows a check mark at the value in force and, for a search without match,
// the way out; ValueList is given the room it may fill. An
// action field shows a text, set with SetActionText, in the same order; enter, left, right or a click report its
// action once to TakeAction, which the application runs, and it never counts as a changed filter. Its values
// change only what the application hands to the list, never its data. SetOptions replaces a field's values; the
// value, the open list with its search and the modal's draft stay on their IDs, and a call that drops the value
// is rejected unchanged. A click opens a field's values, one on a value takes it and one anywhere else only closes
// them, for which the application hands Click every click while FilterBar.Unfolded is true; the search field of a list may
// stand at its right end. On a narrow terminal the values are cut first; where the fields still do not fit, a
// single button with the number of fields off their first value takes their place, always, with the search field
// beside it as far as there is room. The button is one stop of the focus. Enter or a click
// opens a modal with all fields one under the other: up and down choose a field, left and right change its
// value, enter takes all changes at once and back drops them all, and a click on a key of its key line acts as
// the key; pressing an action field there takes them first, then reports the action. The modal takes every key
// and is drawn over the screen where it fits, else in the workspace with its actions in the action bar. A value
// carries a TextID in Label or a finished text of the application in Text, such as a value from foreign data:
// Text is drawn masked, searched as shown and never looked up or filled with placeholders.
//
// A Form shows the fields an application hands it, each with a stable ID, a kind, a label and a value, and
// knows no schema: the application checks the values when the save key is pressed, from any field, and hands
// the problems back with SetProblems. Enter never saves: it goes to the next field, opens the values of a
// choice, as the toggle key does, starts taking a key, or yields the enter key on a list field, whose editor
// the application opens. A choice holds known values only, a multiple choice ticks them, and the values a form returns are stable IDs.
// A choice changes only by a value taken from its list; left, right and the wheel never change it. Taking a value
// closes the list. With FormField.KeepOpen in a form with FormSpec.Apply it stays open, so values can be tried one after
// the other, until back, a click beside it or on the field, or a value Apply refuses, whose problem it would cover.
// A value of a choice carries a TextID or a finished text of the application, which is drawn masked and never
// looked up.
//
// A changed field carries a mark before its label (GlyphStatus, ASCII "*") and beside its value, or below it where
// the width is short, the dimmed last saved value ("was: basil"), masked and cut with "…". Both go once the old value
// is back. A secret shows the mark alone. A section whose fields are not on screen carries the mark in its title or
// in the list of the sections. The last saved value is the one the form opened with, until the application calls
// Form.MarkSaved after a save that succeeded. A refused save keeps every input and mark. A read-only field never
// counts as changed.
// While a value is unsaved, View shows the save bar in its bottom rows, which never scroll: the number of changes at the
// left, discard and save at the right. The rows stay blank without a change, so nothing moves when the bar comes or
// goes, and SaveBarRows tells how many they are, for what the application draws over the form. A click on the number
// goes to the first changed field, a further one to the next, and opens a closed section. Save gives FormKeys.Save and
// discard FormKeys.Back, as their keys do. The bar keeps its rows before the fields do: where the focused field does
// not fit above it, the form asks for a larger terminal over the bar.
// FormSpec.Buttons are the buttons of the form, each an action of the key table and a label; the button shows no
// key. The one of FormKeys.Back is the cancel, and the Primary one, else the one of FormKeys.Save, is the main one.
// Where no field takes input, the first button of the spec has the focus. On a page the save bar takes the labels of the ones for save and back, and Hints names the others for the
// action bar, where one stands only while its key acts, so a letter gives none while a text is typed. Hints names
// neither save nor discard there, so no page shows them twice, and an application that names back in the bar itself
// leaves it out while Changed. FormSpec.Creates marks a form for a new entry: its bar always stands and says that
// nothing is saved yet, and no field is marked. FormSpec.ButtonsBelow keeps the buttons below the fields of a page in
// place of the bar, as in a window. A form in a window (Overlay or a WindowStack) always has its buttons below the
// fields, and its changed fields carry the mark.
// FormSpec.Apply makes a form whose values take effect at once, such as a page of personal settings, and no page mixes
// both: such a form marks no change, has no save bar, names no save in Hints, needs no FormKeys.Save, and ends its lead
// in the sentence that each change applies at once. It calls Apply once for each confirmed change, with the field and
// its value: a value taken from a list or a calendar, a box ticked, a key taken, and a text (text, masked, date, path)
// at enter, except in a date or a masked block, or once its field is left by a key, a click, an action, Focus
// or SetFocused(false). Back in a list or a calendar, and a value that is in force already, report nothing. The
// application checks, saves and puts the value in force within the call and returns nil. Or it returns problems: they
// stand under the field, whatever field they name, the input stays beside the value still in force, and the focus stays
// as it is, but enter in a text does not go on. The refused input is reported again only where it is changed or
// confirmed anew, so a failed write can be tried again; leaving the field does not. A text that is no date is never
// reported. A masked value comes without its text, which SecretBytes gives, and once accepted it is emptied and stored.
// A list field reports nothing, since its editor belongs to the application, and SetValue gives the value in force. Apply
// may change or Rebuild the form, and SetTranslator changes its language with focus and inputs kept. Before the
// application closes or replaces the form it calls SetFocused(false), so a text still typed is not lost.
// Tab and shift+tab cycle through the fields and then the buttons on screen, from the last button to the
// first field and back; the focused button takes the accent fill, a leading ">" without colour. Enter on a button, its click and
// its key give its action and nothing more, as Update and Click report it; back is reported as the back key
// with handled false, so the application still asks before it leaves a changed form. While a button has the
// focus, typing, paste, left, right, up and down change nothing; a click on a field takes the
// focus. A button with the focus is always in view: the fields get the height that is left, or none, and only
// where not even the buttons fit does the form ask for a larger terminal. With a field focused, a form in a window
// is drawn without the buttons where they do not fit beside it, and Hints names save.
// While the focus of the screen lies elsewhere,
// SetFocused(false) draws the form without any sign of its focus: no heavy line, accent, marker, cursor or hint at
// the focused field, no fill at its section, which keeps its mark, and no focused button, so
// only one focus shows. It only draws: the
// focused field or button, open lists and what is typed stay, and keys, clicks and paste act as before, as the
// application hands them on. A click that Click reports as handled or with an action is the cue for the
// application to give the form the focus, which the form never takes itself. With FormSpec.ClickFocuses a
// click while SetFocused(false) holds only moves the focus to the field, button or section clicked, opens
// nothing, ticks nothing and gives no action, and the application then hands the form the focus. While
// Form.Unfolded says that a list of values or the calendar is open, the application hands Click every click
// first, also one that MouseMap reports only as Missed: a click on none of its targets closes it, takes no
// value and does nothing else, wherever it lies, and the next one acts. Such a click is handled but gives the form
// no focus. A new form has the focus, and Overlay always draws it.
// Overlay draws the form as a modal in the way of Dialog.Overlay, under FormSpec.Title in its frame, with its
// buttons and a key line of the Hints no button shows, and no line where none is left. An open list, the
// calendar and a captured key keep all their hints. Overlay ok is false where room does not hold it, also with a list of values or the calendar open; the
// application then draws View in the workspace and Hints in the action bar. FormSpec.Lead is one or two dimmed
// sentences under the title, wrapped and never cut. It stays in view at every focus, in View as in the modal,
// counts for ok, and SetLead changes it and keeps values, focus and open list.
// FormField.More says that the info action of the application explains the field beyond its hint. With
// FormKeys.Info set, the hint of the focused field then ends in the sign GlyphInfo (" (i)"), alone in the hint
// line where the field has no hint, wrapped with the hint and never cut, drawn like the hint; it stays away
// while the form lacks the focus or Form.SetExplained(true) says an explanation stands beside the form. A
// click on the sign reports FormKeys.Info as the key would and changes nothing in the form. The form never
// reads the info key itself, and NewForm refuses More on a read-only field and an Info that is no action of
// the key table or is another form key or a button action.
// Stored says that a masked field
// has a secret, which an empty field keeps. FieldMaskedBlock is the same for a secret of several lines, such
// as a private key: its value is text with "\n" line breaks and it shows a placeholder with the number of
// lines. Paste replaces the whole value, typed characters are appended, enter adds a line break instead of
// going on, and backspace or delete clears the field; tab, the save key and a click work as in any field. Each
// problem stands under its field until that field changes, a problem without a field above the form, and a
// section with a problem carries a mark and opens. SetWarnings hands a form warnings, each a FormWarning with a
// field and a finished text: a warning stands under its field after hint and problems, at every focus and also
// on a read-only field, led by the warning glyph (ASCII "!") in the warning style, wrapped and never cut, and
// stays until the next SetWarnings, through a change of the field and SetProblems. It moves no focus, does not
// count as a change and does not block the save key. A warning without a known field stands above the form.
// A section with a warning stays open and, where none of its fields has a problem, carries the warning glyph.
// A secret typed into a masked field is left out of every text.
// An advanced section stays closed and dimmed while it holds nothing. On a wide terminal the sections stand as a list beside the fields of the focused one. Where the height is short, the form scrolls with the focus: whole fields stand around it, beside a
// scroll bar. The wheel and the scroll bar move the lines in sight and
// leave the focus. A read-only field takes no focus, so up and down first scroll to those out of sight between the
// focused field and the next one that takes input, or the end of the form, and move the focus only after that. The
// focused field may then be out of view until the focus moves or a key or paste acts on it. Only the wheel, the scroll
// bar or a part taller than the view show a field cut. A longer label
// wraps. In a compact form, where each section has its own column of labels beside the values, only the focused
// section stands, under its heading, where the width does not hold another open one, and another one follows when the
// focus moves there. Where only one section shows, an open section without a field that takes input is shown
// while the focus stays: up and down pass it on the way to the next field that takes input, the
// keys between sections stop at it, and a click on it in the list shows it; the list marks the section shown.
// Input into the focused field or a move of the focus shows the section of that field again. Where all
// sections stand under their headings, the keys between sections and a click scroll to such a section.
// Where the focused field does not fit with its hint, the hint is cut short, its end first, or left out; label,
// value and problems of the field stay. Only where even the focused field does not fit does the form ask for a
// larger terminal. A click on a field focuses it and types nothing; on a choice or list field it is enter, as is a
// double click on a key field; on a tick
// box the toggle key, on a section a jump to its first field. A form in which no field takes input, only
// read-only rows with or without buttons, is accepted too: the focus lies on the first button, or nowhere
// without buttons on screen, so Focused is empty and no field or button is drawn as focused, and Input is
// InputNavigation. Up, down, page up, page down, the wheel and the scroll bar then scroll whole fields, beside a scroll
// bar, and stop at the ends; up at the top is left to the application, as above the first field. It has no save
// bar, Hints name no save key but the buttons that are not on screen, and the form asks for a larger terminal only
// where not even one field fits.
// Each value stands on a faint surface with a line below, without frame, the labels keeping two fields apart. The
// line of the focused field is heavy ("━", in ASCII "=") and in the accent colour, so the focus shows without
// colour, and a line below tells a field from a button. The lines stay at any width and height.
// Each label stands above its field, which takes the width of the form. Hint, problems and warnings stand below.
// Where the sections stand at the left, a vertical line parts them from the fields,
// and the section shown stands behind the selection mark, filled while the form has the focus. The title of the section
// is not repeated above its fields, its Lead is.
// With Apply a form draws settings: the label at the left, the value at the right in one column over all
// sections, and below both the hint over the whole width, wrapped and at every field, also a read-only one and also
// without the focus. A blank row parts two fields. Only the focused value has a line, underlined in its own row, and
// the selection mark before it (▌, without colour or in ASCII ">") shows the focus without colour, so no row moves with
// the focus. A note with the text of the hint stands once. Settings take at most 100 columns with the sections at the
// left and at most 80 without, from the left edge; the rest stays blank and takes no click. Every other part
// draws its inputs the same way. A line takes one row and its click target covers it; where the height is short the
// line goes first, never the input. A search is the one field with a frame, see below. A FilterBar takes two rows
// and three where its search field has its frame, which FilterBar.Height tells.
// Every search is one search bar: that of a List (also in a FilterBar, a FileBrowser and the choice of DocTabs), the
// list of values of a FilterBar, ActionOverview, Help, TextView, MarkdownView, LogView, Editor and CommandLine. It shows the icon
// "search" of the icon set, without a gap where no icon shows, then the text or the hint "Search…", no key, in a
// frame with rounded corners; focused it shows the cursor, and the lines of the frame are heavy ("=" in ASCII).
// Equal width and state draw equal rows. The match count stands beside the text, and the replace field of an Editor
// is drawn like it. The frame stands where the view has at least 10 rows, for an overlay the rows its room leaves,
// and for two fields of an Editor 13. Below that the field has its line below, then none, and a List drops the frame
// before anything else. The bar of a List drops it through FilterBar.Fit, which an application that draws a
// FilterBar itself calls with the height of its view.
// Rebuild changes the fields of an open form with a new FormSpec, checked as NewForm checks it; on an error the
// form stays as it was. A field with the ID and kind it had before is kept: a masked or masked block field
// keeps the text typed into it with its cursor, which Rebuild neither returns nor takes from the spec, and
// Stored comes from the spec; every other kept field takes the value of the spec, and where it holds that value already
// its cursor, selection and undo history stay too, so a form may add fields while a person types. With FormSpec.Apply that is the value in
// force, and an input not in force yet stays where the spec allows it. A field of another kind is
// new and keeps nothing. Changed still compares with the values of the first opening or of MarkSaved. The
// problems of kept fields stay, those of removed ones go. The focus stays on its field, else goes to the next field that takes
// input from the old place, else to the first; a focused button stays if the new spec has a button with its
// action. An open list of values, the calendar and the wait for a key close. A pending request of a path field
// is dropped and an answer to an earlier request stays stale.
//
// Settings are the settings of an application in sections with one search over all of them. The
// application chooses the form: the standard one is a window over the page, which WindowStack.OpenSettings opens; View
// draws the same as a page, for very extensive settings. A section (SettingsSection) holds fields or a
// SettingsPart, a part of its own such as the management of a list. With Apply its values take effect at once as with
// FormSpec.Apply; without it they wait for a save, with the save bar in view whatever section is on screen. So what is
// personal and what changes a system stand in one window and never in one section.
//
//	settings, err := tui.NewSettings(tui.SettingsSpec{Sections: sections, Keys: keys}, keymap, text)
//	settings.Show("look")                          // optional: open at this section
//	windows.OpenSettings(settings, func(act tui.ActionID) tea.Cmd {
//		if act == keys.Form.Save {                  // check and save settings.Values()
//			settings.MarkSaved()                    // or settings.SetProblems(problems)
//		}
//		return nil
//	})
//
// The sections stand as a list at the left of their content, or in a row above it where the width is short or the height
// does not hold the list. The search stands above both, and SettingsKeys.Search puts the focus into it. It finds each
// word in any case in the name, the hint and the values to choose from of a field and in the title of its section, a part
// by its title and Lead, and shows the matches under the titles of their sections, where they are changed as usual.
// Sections without a match are dimmed, and a click on a section or the title of a match shows that section. Tab leads
// through search, sections, fields and save bar; up above the first field and page up and page down lead to the sections.
//
// The window is at most 100 columns wide and keeps its height from section to section; a room too small for it is
// filled by the settings under their title. The screen behind keeps its colours, only fainter, so a theme tried out shows
// there at once. Back closes the uppermost thing first: a list of values, then the search, then the window. The close sign
// and a click beside the window close it also during a search. Where Settings.Changed says that a change waits for a
// save, each of them and the discard button of the save bar ask one question, whose Discard drops the changes and closes;
// a page asks the same with WindowStack.LeaveSettings.
//
// FormField.Status (FormStatus: Text and Style, one of StyleText, StyleHint, StyleOK, StyleWarn, StyleFail) shows
// a short status of the application at the right end of the first line of the value of a text, masked, path or
// read-only field, one cell apart, with or without the focus. Text is finished text, drawn
// escaped, and the empty one draws nothing. The value gets the width that is left and is never cut, and a
// masked field still shows no content. Where less than the narrowest value is left beside the status, it stands
// in a line of its own under the value, right-aligned, and is cut with "…" only where even the column is too
// narrow; the extra line counts for the fit and the size hint. NewForm refuses a status on another kind, with
// another style or with a control character, and SetStatus changes it under the same rules while value, focus,
// problems and an open list stay. A click on the status acts as one on the field.
//
// A short form that is answered and not saved, such as the values of a call, takes four options of FormSpec. Finish is
// the action enter gives in the last field, where its button is drawn as the answer to enter. Above gives rows that
// stand over the fields without scrolling, such as a preview that each drawing makes anew. It gets the most rows it may
// return, half of the height at first and fewer where the focused field does not fit below. Scrolls lets the fields
// scroll in the window of Overlay where the room does not hold them, in place of ok false. Compact draws one row for a
// value beside its label, without line and with the marker ">" before the focused field, for a few rows below an input
// line, and where they do not hold every field, only the focused one keeps its
// note and its offers. FormKeys.Toggle may be empty in a form without a choice.
//
// FormField.LabelText and FormField.Note are finished texts for a field of foreign data, drawn escaped: the label, and a
// dimmed line under the field that stands without the focus too, there with at most two rows. FormField.Offers are
// values under a text field or a text area, each with a tick that says whether it is the one in the field, which takes
// any other text as well. A click takes one. Down leads from the text to the offers, left and right mark one, enter
// takes it and stays in the field, tab takes it where it differs from the text, up leads back and down on to the next
// field. A character typed or pasted there goes to the text. More than three rows of offers scroll. A click, a key and
// undo treat a taken value as one change.
//
// A date field (FieldDate) is typed as YYYY-MM-DD, or as YYYY-MM-DD HH:MM where DateField.Time is set, and
// its value is a time.Time in the local time zone of the process (time.Local), cut to the day or the minute;
// an empty field has the zero time. DateField.Min and Max bound it, both allowed, and a date without time
// compares by its day. A text that is not a value, whether in the wrong format, a day that does not exist or
// outside the bounds, never becomes the value: Values holds the last valid value meanwhile, and a problem
// stands under the field once it is left, or at once where the save key was refused over it; the save key
// stays in the form on that field. DateField.Now is the clock of the field, time.Now where nil, and gives
// the calendar its today.
//
// A text area (FieldTextArea) is text of several lines, such as a command. It is one row high, grows with the text
// up to FormField.Rows rows, 8 by default, and then scrolls with a scroll bar; a height that does not hold the
// rows of the focused one shows fewer. A click places the cursor and a drag selects. Enter adds a line break,
// tab leaves the field, the save key saves, and up and down move between the rows and leave the field at the
// first and the last one; the other keys are those of a text field, with home and end per line. Paste keeps line
// breaks, takes a tab as a space and drops other control characters.
//
// A tag field (FieldTags) is a list of short entries, the value FormValue.Tags, drawn as chips that wrap; a chip
// wider than the line wraps inside. Enter or a comma makes the typed text a chip, a click on the sign of a chip or
// backspace in the empty input removes it, and pasted line breaks and commas separate entries. No entry stands
// twice. While text is typed, the entries FormField.Suggest answers for it stand under the field, without those
// held: up and down mark one, enter, tab or a click takes it. Text still typed is part of the value and becomes a
// chip when the field is left or the form saved. With FormSpec.Apply each chip added or removed applies at once,
// a text area once it is left.
//
// Both take a value of the application with any character, which is drawn with control characters as escapes.
//
// A path field (FieldPath) is a file or folder path typed as text, with the kind PathDirs or PathFiles in
// FormField.Path. While it has the focus, a list of up to five entries stands under it, scrolling with the
// mark. The entries are the application's: it never gets the file system from tui. Every change of the text,
// and the focus entering the field, makes a request (PathLoad: the field, the typed text, whether it holds
// "*", the kind and a token) that the application takes with TakePathLoad after each key, paste, click,
// SetValue and move of focus, answers asynchronously, as the file browser's FileLoad is answered, with
// SetPath (PathResult: the token, the entries and, for a search, why it ended), and may cancel when the next
// request comes. An answer whose token is not the latest is dropped, so typing never waits and a late answer
// never shows. The priority entries of PathSpec stand first, those that start with the typed text, each
// marked; an answered entry equal to one of them is shown once. Up and down mark an entry and stop at the
// ends, up from the first takes the mark away and otherwise move between the fields as in a text field; tab
// takes the marked entry where it differs from the text and otherwise goes to the next field, shift+tab never
// takes; a click on an entry takes it. A folder ends with a separator when taken, so the next level follows at
// once: every entry of PathDirs, and an entry that Continues of PathFiles; the application puts the path
// separator of its system at the end of its entries, otherwise "/" is added. A text with "*" asks for a search
// over several levels: the entries are the matches with their full path, and a search that ended by a limit
// shows a line under them with the reason from the answer and a text of the catalog. Entries and the end line
// are foreign text and are drawn escaped; a taken entry is cleaned as pasted text. The form checks no
// path: whether it exists is the application's check when it saves. The hints name up, down and, with a marked
// entry, tab as the key that takes it. With a projectpath.Suggester an application answers a request without
// Search with its Suggest, and with Search with projectpath.SplitSearch and projectpath.Search, converting
// each entry to a Suggestion and the end of the search to PathEnd.
//
// Enter, or a click on the calendar symbol at the right end of the value, opens a month view below the field,
// above it where it does not fit. Left and right move the day, up and down the week, page up and page down
// the month, first goes to today, enter takes the day and back closes it unchanged; the keys are the form
// keys and no others. The month view has a target per selectable day and one per button for the previous and
// the next month and for today, each drawn without a key and acting as its key; the wheel moves by
// a week. A day outside Min and Max is drawn as dashes, has no target, and no key lands on it. A day taken
// keeps the hour and minute of the field, 00:00 where it is empty, moved into the bounds where the day has no
// such time. The week starts on the day of tui.calendar.weekstart and the names of months and weekdays come
// from the catalog, so a language sets them. While the calendar is open it takes every key, and a click
// beside it only closes it. A click on the row of a date field
// only focuses it.
//
// A Dialog asks a question over the screen: the warning glyph and the question in bold, one sentence on what
// follows, the details and one button per answer, which shows its label alone. Answers whose labels read the same
// share a button. The cancel is the answer esc gives, else the default of a destructive question; the main answer is
// the destroying one, else the one enter gives. A dialog without cancel has no close sign. The keys of the answers
// stand in Hints, so in the action overview over the window and in the action bar. Under the buttons a key line names the other
// Hints, and there is none where nothing is left. A detail is a DialogLine of plain text, optionally behind a prefix such as a prompt sign; the dialog
// wraps it before it styles, and Irreversible draws the sentence on what follows in the warn colour. A detail
// may also carry an address, drawn in full under its text, each wrapped piece linked to the whole address
// where the terminal takes hyperlinks and without any escape sequence where it does not, in the overlay and
// in the fallback alike. With DialogKeys.Link the address is also a click target and the key line shows the
// hint to open it; the key and a click come back to the application not handled, as an extra hint does, and
// the application opens the address, since the dialog opens nothing. A Notice
// is a calm message headed by its Question, without the warning glyph. Enter gives the default, whose button
// takes the accent fill, without colour the ">" of a focused button; a dialog has no focus. The destroying answer takes the fail
// fill. A dialog with an input is a text field, shows what runs and
// the last error inside itself and drops the error when the text changes. Overlay dims the screen behind it
// and returns the targets of the dialog alone; where it does not fit, View fills the workspace and Hints go
// into FrameSpec.Footer, whose buttons in the action bar answer it.
//
// A question whose opening key also answers it, such as y that approves and y for yes, names the opening action in
// DialogSpec.OpenedBy: a double tap or a held key then answers nothing, and the same key answers once it was quiet
// for 0.8 seconds.
//
// A question about a text nobody may skip, such as a script of others, names in DialogSpec.ReadFirst the answer that needs
// it: that one counts once every row of the details was on screen, and before that it shows the next rows. A line below
// the details says how many are left. DialogLine.Verbatim keeps every space of such a text.
//
// Details that do not fit never push out the question: everything else stays, and the details scroll in the
// rest beside a scroll bar; Overlay gives way to View only where not even three detail lines fit.
// Hints names the scroll keys while the details scroll, as moves, so no key line shows them. DialogSpec.Extra adds hints of the application, such as help, behind the answers: click targets that
// give way before the answers and that Update and Click leave to the application.
//
// DialogInput.Suggest hands an input suggestions, such as from a projectpath.Suggester; tui reads no file
// system. One row and one click target stand under the input for each. The complete action
// and up and down mark and take them, a click marks one and a double click takes it, and enter takes the typed
// text unless one was marked; whether a taken
// one keeps the dialog open is Continues, never a path separator. Without suggestions nothing changes.
//
// Help explains in three stages: the one-line hint under the focused field, the explanation of the focused
// element, and the help with its topics. The Help shows the application's helptopics.Topic values, the same
// topics its command line and manpage show, wrapped as the command line wraps them, with a short unindented
// line that ends in a colon as a heading. An optional dimmed Note stands fixed between the tabs and the text
// of every topic where three text rows remain below it, and is otherwise left out whole. The help lists no
// keys: the first topic ends with one line, TextHelpKeysRef followed by the keys of ActionActions and its second
// ways in the binding in force, "ctrl+space/k/F4" in the default table, that points to the action overview, and a click on
// it yields ActionActions. A table without ActionActions, or
// without a key for it, leaves the line out. In place of topics the Help can show the application's Markdown pages from an fs.FS, as package
// helppages loads and splits them, in HelpSpec.Lang and in English where a page has no translation. A page
// shows its title and its text escaped, with every key placeholder spelt in the binding in force when it is
// drawn, the address of a link after its text and linked where the terminal takes escapes, and the link of
// the page under TextHelpMore. Pages have no tabs: the topic keys turn the pages topic by topic, the page of
// each topic first, with wrap-around. OpenScreen shows the page of the first screen ID that a page carries,
// else the first page, and that page instead of the first one ends with that line. Left and right, and
// the topic keys of the help level, change the topic with wrap-around; the scroll keys and the wheel stop at
// the ends. Over pages HelpKeys.Outline opens the overview inside the frame of the help: an outline List
// without filter, a group per topic titled as its index page, under it the index page and the other pages in
// the order of helppages, the page shown marked. Enter or a click on an entry opens that page from its top,
// back closes only the overview, and the help key closes the whole help; over topics the key does nothing and
// no key line names it. The application's table should give the key to an action of LevelHelp, which may
// repeat a letter of the main levels, such as "o". HelpKeys.Search opens a search over all pages inside the
// frame: a line of input that searches as it is typed, case-insensitively, in the title, the keywords and the
// text without marks, with the keys as drawn, of every page in HelpSpec.Lang and in English where a page has
// no translation. The hits come in the rank title, keywords, text, and within a rank in the order of the
// pages, a blank line between two. Each shows a title of its topic, its page and, for a match below a
// heading, that heading, joined by >, in the accent colour on the chosen hit, and under it a line of text cut
// around the first place found, the match marked and control characters masked. Empty input has no hits, and
// no match shows TextHelpSearchNone. Up and down
// choose a hit, enter or a click opens its page and, for a match in the text, scrolls to the first place of
// it; back closes only the search, the help key the whole help. The application's table should give the key
// to ActionSearch. While the input takes text, Help.Input is InputText, so the application reads keys under
// that focus: the help key "?" then types, and its second way, such as f9, still closes. Help.Paste inserts
// into the input. Over topics the key does nothing and no key line names it. Outside the overview and the
// search, back and the help key close the help. A click on the line to the action overview
// yields ActionActions, and the application closes the help and then runs it. An Explanation shows a title, the
// long text, a helptopics.Term and the address of the documentation, which is shown in full and, where the
// terminal takes escapes, also linked; Back and the info key close it, its scroll keys may page and jump to
// the ends, and the copy key hands Text to the application. Both stand over the screen like a dialog, or fill
// the workspace with View where room is too small; an explanation also stands in a Pane beside a form or a
// list. Every topic tab, key, line to the action overview and address is a target that does what its key does, and a
// click anywhere else on an explanation over the screen closes it. Only their own keys act; every other key
// goes back to the application.
//
// A LogView shows lines that arrive over time. The application supplies them with Append, one text or
// several, each with an optional time and source; where they come from, saving them and any structure in them
// stay with the application. The lines live in a ring buffer of LogViewSpec.Lines; when it is full the oldest
// lines go, and the position and the matches follow what remains. A line break in a text starts a new line,
// and a tab reaches to the next of the tab stops, every 8 cells, as in a terminal; EscapeTabs does the same
// for a view of the application. Search, wrapping, shortening and copying work on the text as shown. The view
// follows the newest line until a key or the wheel scrolls up; the follow key and the end key resume, and the
// status line names the state with the number of lines that arrived meanwhile. The search key starts a
// case-insensitive search of the escaped text, enter keeps it and back cancels or clears it; every match is
// highlighted and the lines that hold one carry a mark, so nothing depends on colour, and the next and
// previous match key jump with wrap-around and stop the following. Wrapping and the time column are switches;
// without wrapping a long line is shortened with the ellipsis glyph. LogViewActions gives the actions only
// this part needs; scrolling, search, enter and back are the actions the table already holds. With
// LogViewSpec.Colors the parts of a line that package logline tells apart are drawn in colour: times and debug
// lines dim, the level in the colour of its state, a failed line red to its end, addresses, quoted texts,
// numbers and sources in syntax colours, and the time and source columns likewise. The text stays as it is,
// matches and the selection stand above the colours, and cli.LogWriter colours a printed line the same way.
//
// A LogFilter is the period a LogView shows: all, the last count of minutes, hours, days or months, or a range
// from one minute to another; LogViewSpec.Filter starts it, LogViewSpec.Units limits the units on offer and
// LogViewSpec.Now is the clock. Bounds turns it into a begin and an end for a given now, a zero time being no
// limit, and Validate names what is wrong with one. The view loads nothing: a line outside the period at its
// arrival is not kept, a line without time is, and a change of the period drops the held lines outside it, so
// search, matches and position count only what is shown. The application takes the user's choice with
// TakeFilterChange, calls Clear and supplies the lines of the new period with Append; SetFilter sets a period
// without reporting it. Clear empties the buffer and the matches and keeps the period, the search and the
// switches. Following resumes with a change to all or to a count and ends with a range whose end has passed on
// the clock of the view.
//
// The filter action, by key or by its button, opens a modal over the view, a Form built from
// LogViewKeys.FilterForm: a choice for all, last or range; for last a count from 1 to LogFilterMaxCount and a
// unit choice limited to the units on offer; for a range two dates with the time of day and their calendar.
// Only the fields of the chosen kind stand in it, filled in from the period, and what was typed for another
// kind returns with it. While it is open the view takes every key, click and notch of the wheel, and
// ModalOverlay draws it over the screen, whose targets then take no click; ModalView, with the buttons of the
// form where they fit, and Hints serve a terminal too small for that, as for a Dialog. Back discards; the save
// key and enter apply, enter from every field but a date, where it opens the calendar as in every form. A
// choice opens its list by the toggle key or a click on the field; a list or the calendar takes
// every key, enter chooses, and back closes only that. The apply button takes the accent fill
// while enter applies from a field. The form's buttons discard and apply act as the back and save keys do, enter on
// one of them included. A period that is not valid, no count
// or one below 1, an empty date or an end before the start, stays open with its problem under the field. An
// applied period that differs from the current one is reported once.
//
// The status line holds a button for following, search, the period, wrap and the time column, and for the
// previous and next match while a search has matches, with the position at its right. The period button, which
// LogViewKeys.Filter enables, names the period in short form. Each button shows its label alone, a switch with
// on or off in words; a click does what its key does and no more. Where the width runs short buttons go by
// rank, following and search last and the period before them; the position gives way last, to a shorter form.
// While the search text is typed the row holds that field and the position only.
//
// A TextView shows a text read-only: line numbers, scrolling by the rows drawn, wrapping, search and a status row
// with the position, from the text and optional TextSpan sections the application gives SetText. It is made for foreign
// content, and the status row names a cut. A masked section is uncovered by the application with SetRevealed;
// the reveal key only asks, through TakeRevealRequest. The roles of the sections are neutral and drawn in the
// syntax roles of the Palette, those of a state, TextRoleInfo to TextRoleFail, in its colours of states; a package
// that tells them apart builds the spans, TextView knows no language. For a large text TextViewSpec.HighlightParts finds
// them beside the event loop: the application runs the command of Recolor after every message and gives its message to
// Handle, and the colours show from the start of the text on as they are found. What is masked in SetText stays so; a
// section masked in a part only hides its text once it is there, so a secret belongs into SetText. HighlightError says
// why a text or a part of it stays plain, and SetText ends the run over the text before.
//
// A MarkdownView shows a Markdown text formatted and read-only, with the scrolling, search, mouse and status row of a
// TextView. Every text wraps, in a table within its cells, and a table too narrow for that puts each cell on a row of
// its own. The levels of headings differ by colour and by the line below or before them. Where the terminal has no
// attributes, bold, italic, struck and code text keeps its Markdown marks. Behind the text of a link stand its target
// and title, unless the text is the target; a target many links repeat may stand as "(...)" once it was shown. An image
// is a link with its alternative text, and HTML, link reference definitions and what is no Markdown stand as text.
// Frontmatter, as package markdown knows it, stands between two lines, each name beside its value in two columns, or
// above it where the width is too narrow. A value written with > and a plain one over several lines are running text
// that wraps in its column, with their blank and deeper indented lines on rows of their own; every other value keeps its
// lines. Comments take the whole width, and frontmatter that cannot be split stands line by line. Copying puts a tab
// between name and value.
//
// The application gives the text to SetText, runs the command of Parse after every message and gives its message to
// Handle, as with Editor.Recolor. Until then the text stands as it is, and at most one command runs; a result for a
// text that was replaced meanwhile is dropped. A command first formats the text and reads it for the search, a second
// one colours the code blocks. A text over MaxBytes is never formatted and shown whole as it is, which the status row
// says. A drawing and a step cost the same in a text of any size, since only what is in sight is laid out; so the scroll
// bar tells the place in bytes of the text, and its thumb estimates the rows. The position counts the lines of the text.
//
// A click on a link, or enter on the one that the keys of MarkdownViewActions went to, opens it: TakeLink then returns
// the link once, after Update, Act or Click. The view opens and loads nothing and sends no terminal hyperlink. The
// target is what the text says, of any scheme or none; the application checks it before it acts on it, and escapes it
// where it shows it.
//
// A LogView, a TextView, a MarkdownView, an Editor, a text area and the draft of a Chat wrap alike, and only what is drawn changes,
// never the text. A word moves to the next row whole, with the marks around it; one wider than a row is split between
// characters. Blanks at the end of a row that find no room there are not drawn, and the cursor on one stands in the last
// cell. Text of a script without spaces between words, such as Chinese or Japanese, breaks between its characters, but
// not before a closing or behind an opening mark. A hyphen, a slash or a no-break space is no place to break.
//
// An Editor edits a text of many lines and gives back every byte it did not edit. The application loads the
// text with Load, takes it with Snapshot and says with MarkSaved which revision it saved; the editor reads
// and writes nothing. Update, Act, Click and Paste return an EditorResult: whether the text changed, a text
// for the clipboard, which is the selected bytes and never their drawing, the wish to save, or the error that
// refused a change. EditorActions are its actions. The application gives every mouse event to Editor.Mouse
// with the map of the frame on screen before Handle: a press puts the cursor, shift and a press or dragging
// select, and dragging past an edge scrolls. Every action is also a button of the last row; where not all
// fit, a sign counts the others and shows the next ones. A TextSelection leaves the text of an editor alone,
// so both take the same events. Tab indents, so Back, which the editor takes only to close its search, is the way
// out by key.
//
// ctrl+a selects all, ctrl+c copies, ctrl+x cuts, ctrl+z undoes, ctrl+y redoes and ctrl+v asks for a text to
// paste: EditorResult.Paste is set and Text holds what was copied last in the application (Keymap.Copied), which the
// application hands to Editor.Paste, or another text of its own. What the terminal itself pastes arrives at Paste as
// any pasted text. Copying and cutting keep the text with Keymap.KeepCopy; the application does the same for what it
// copies otherwise. ctrl+c without a selection is left to the application.
//
// A new line takes the line break most lines of the loaded text have and the white space its line starts with;
// pasted text takes that line break too. Undo goes back word by word through what was typed and deleted, and
// Modified is false again where it meets the saved text. The colours come from EditorSpec.Highlight: after every
// message the application runs the command of Recolor, which colours the whole text beside the typing, and gives
// its message to Handle, also without Highlight, for the search and the formatted display. Until then the colours
// stay at their text, at most one command runs, and a result for a text that was edited meanwhile is dropped.
// EditorSpec.HighlightParts finds the colours in parts, for texts that take a while: they show from the start of the
// text on as they are found, an edit or Load ends the run, and where a run fails the lines behind keep what they had,
// and HighlightError says why. In a text of more than 64 KiB a run starts once no key was pressed for 0.3 s, and
// later, up to 1.2 s, where typing ended the runs before. A line of more than 8 KiB wraps anew about every 8 KiB, and
// without wrapping the lines beside that of the cursor move along to the side by at most 1024 cells, so a drawing
// costs the same in a text of one line.
//
// Editor.ReplaceRanges replaces several ranges as one undo step, such as the values an application fills in.
// An EditorRange is in bytes of the text Snapshot returned, so it needs no conversion for line ends, tabs or
// characters of several bytes, and the revision of that Snapshot says which text it means. The new texts are
// foreign content and are taken as by Paste, within the same limit. A stale revision (ErrEditorStale), a range
// that is outside the text, splits a character or meets another one (ErrEditorRange) and a result over the
// limit (ErrEditorTooLarge) change nothing, and a read-only editor takes none.
//
// With EditorSpec.Formatted, or once EditorKeys.Formatted or Editor.SetFormatted switched it on, an Editor shows a
// Markdown text formatted, as a MarkdownView does, but for the block with the cursor, or all blocks a selection
// touches, which show their source. A block is the lowest one of the text, such as the paragraph of a list item, a
// whole table or a whole code block. The display only draws: text, cursor, selection, history and every key are the
// same in both, and the row of the cursor stays on screen where it was. A click into a formatted block puts the
// cursor at that character, and links open nothing. A click on the check box of a list item ticks or unticks it
// without showing the source: it changes the byte between the brackets as one undo step and leaves the cursor, the
// selection and the scrolling. A drag from a box and shift and a click select, and a read-only editor treats a box
// like any text. The command of Recolor also splits the text into blocks; until then, and where the text was edited
// since, it shows its source. A text over EditorSpec.MaxFormatBytes is not formatted, which the status row says.
//
// With EditorSpec.Lists, enter behind the marker of a Markdown list item ("-", "*", "+", "1." or "1)", with or
// without a task box) starts the next item, with the next number and an empty box; on an empty item it leads one
// level out and ends the list on the outermost. Indent and Outdent move an item with its marker, without the items
// below it. The numbers of the changed list then count anew, a new level from 1; a blank line before an item
// numbered 1 separates two lists. Each such change is one undo step. Code blocks are not told apart.
//
// With EditorKeys.Find an Editor searches and replaces in two fields above the last row. Find opens them, with a
// selection within one line as the search text, and returns to them from the text; Indent changes the field, enter
// jumps to the next match or replaces, and Back closes them. Case is ignored, the umlauts included, until
// MatchCase. A match lies within one line and never takes its line break, so "^" and "$" are the ends of a line;
// Regexp takes the syntax of package regexp, and a search text that is none names its fault beside the field. A
// match that would split a character as it is drawn, such as a letter from its combining mark, is none. InSelection
// keeps to the text selected when it was switched on, which grows and shrinks with its edits, while "^", "$" and
// "\b" still see what stands around it. In a regular expression the replacement takes groups as "$1", "${1}",
// "$name" and "${name}" and "$$" for "$"; otherwise it stands for itself. Replace puts it in place of the current
// match and goes on behind it, and ReplaceAll replaces the matches of the text as it was, in one undo step. Edits
// keep the matches up to date. In a text of more than 32 KiB the command of Recolor finds them, and a jump waits
// for it; the rows on screen show theirs at once.
//
// A Chat shows the messages an application hands it, oldest first, each with a stable ID, sender, time, status
// and details, above a field to write the next one. The selection follows the ID, and the newest message while
// it is selected; a status names its state by a glyph and a word. Enter or a double click unfolds the details of
// the selected message, and the quick replies of ChatSpec.Actions stand as buttons under it and answer it by their key or a
// click. In the field every key that types a character is text, enter adds a line break and back leaves it;
// ctrl+enter sends where the terminal tells it from enter. The send button, the stop after the field for the
// next key, sends with enter in every terminal. Update and Click return the sent text or the quick reply;
// delivering, storing and the state of a message stay with the application.
//
// A FileBrowser shows the folders and files below a root from entries the application hands it; it reads no
// file system. A folder is a list of name parts below the root, never a joined string. It asks
// for a folder with a FileLoad and shows only the answer to the last one; actions come back as a FileAction.
// The application still joins the parts below its own root and checks the result, and runs every action. The
// actions of the application stand first in the action bar of the frame: BarActions gives them for FrameSpec.Bar, and a
// click on a button comes back as MouseResult.Action, which the application runs with Act as its key.
// A filter that starts with "*" and goes on is no filter but a search below the shown folder at any depth:
// the browser asks with a FileSearch, which TakeSearch hands out after a Paste, and shows the FileFound it
// gets in place of the entries, as paths below
// the shown folder with a line under the list that names why a search stopped early; the application runs the
// search, stops the one the browser no longer waits for (Searching) and names the limit it hit as values.
// Enter or a double click jumps to the folder of the marked match with the match marked; back leaves the matches, then clears the
// filter, then goes up a folder.
//
// The options of a FileBrowser add what a file manager needs; each has a key and, in the options bar under the list, a
// control to click. OptionsPlace puts the bar above the list instead, or draws none; an application that draws its own
// takes its parts from Options, which holds what the bar would show, and hands a click to ActOption. With Select a box
// stands before every entry: its click or the toggle key selects the entry and never opens it, and the mark stays
// apart from the selection. A click with shift belongs to the terminal, so a range is a mode: the range key or its
// control starts it at the marked entry, and the key again, enter, or a click on a row or its box ends it there; a
// range selected already is unselected, and back drops it. The selection holds paths of name parts and survives a
// change of folder, order, filter and a reload; Selection returns it. It says what the user selected, not what exists:
// an entry a folder read to its end no longer lists leaves it, with everything below that entry, but a folder not
// shown since may have changed, and one that could not be read keeps its entries. The application therefore checks
// every path against its root and for existence before it acts, and names how many entries an action takes, since
// hidden and filtered ones count too.
//
// With Sort the browser orders the entries by name, size, date or type from their values and by name where those
// are equal; a click on the title of a column sorts by it, and again turns the direction. With Columns the
// user switches size, date, rights, owner and group in a list that takes the place of the entries; where the width runs
// short they leave from the group to the size, and the name stays. With Hidden a switch keeps back the hidden
// entries, among the matches of a search too. Matches can be selected like entries, by their own path: a move
// of the mark there ends typing, so the keys of the options act, and the search key takes it up again. They
// carry no size or date, so they keep the order the application gave and offer no sorting. With Marks a
// sign of one cell from the application stands before the name of an entry or a match. MarksRight puts it at the
// end of the name column instead, where a long name is cut and the sign stays. MarkNames draws the name in the
// style of the mark, in the text only and never as a fill, and a mark without a sign colours the name alone.
//
// A large folder can come in parts: AddEntries shows each at once and EndEntries ends the answer, both with the
// FileLoad they answer, so a part for a folder left in the meantime is ignored. Until the end Loading is true and
// the path line counts the entries, so a folder never looks complete before it is. The marked entry stays marked
// and on its line of the screen while others sort in above it.
//
// A folder read again, by the reload key or by Load with the shown folder, keeps its entries, the mark, the scroll
// position, the filter and the selection on screen and in use until the answer is whole, in one piece or in parts;
// then the new entries replace them at once, so the same keys reach the same entries with and without a reload.
// The path line says that the folder loads. The mark stays on the entry the user went to last. Where the answer no
// longer lists it, the mark stands on a neighbour and Vanished names the entry that is gone, until the user moves
// the mark: the application asks it before it acts on the marked entry. An entry on screen may be gone during a
// reload, so the check for existence before an action stays with the application. Another folder empties the list,
// and so does an answer that failed.
//
// With Tree the folders show as a tree below a row ".." of the browser itself: a folder folds open in place by
// a click on its arrow, a double click, enter or right, and left closes it or goes to the folder above. A folder
// is asked for when it first opens, with a FileLoad whose answer belongs to that folder alone; its loading,
// empty or failed state stands in a row below it. The application has three duties. The row ".." reports
// FileResult.Up, also at the root: the application decides what lies above and calls Load, since the browser never
// moves there itself, and the back key is left to it too. A FileResult of a reload names further folders in More,
// which the application answers like Load. An entry may lie in a folder below Dir: an action takes the folder from
// FileAction.Dir, or from SelectedDir, never from Dir. Selection, order, hidden entries, marks and columns act on
// every level. A typed filter searches the entries read so far, those of closed folders too, keeps the folders
// above a match and asks for nothing; a range selects its matches only. The matches of a "*" search are a flat
// list, and a jump to one shows its folder.
//
// Where Styles.WithIcons holds icons of these names, every entry and match shows an icon of its type, in the list and
// in the tree, in the element colour of FileTypeColor: the type is the ending of the name, whatever its case. A name
// never takes that colour. A file whose icon by type does not show takes "file". IconColor changes the colours;
// PlainIcons turns the icons by type off.
//
// FileEntry.OpenLink lets a link open as a folder:
// FileLoad.Dir then holds the name of the link, and joining it to the root no longer says where it leads, so the
// application resolves the link and checks the result against its root for every load on such a path.
//
// Colours come from themes. Screen code names roles, never colour values: a Palette assigns one colour per
// role, Styles build text styles and widgets on it. A ThemeSet holds the terminal theme, the application's own
// themes and the built-in schemes; each theme is data, either hand-picked palettes per colour profile
// (DarkTheme with vivid colours, PastelTheme with soft ones and LightTheme are such palettes under a name the
// application chooses) or a scheme of foreground, background and 16 ANSI colours. The terminal theme is the
// default: it paints no ground, names the ANSI slots
// for its accents and derives its surfaces from the foreground and background the terminal reports, plain
// until it has; AsksTerminalColors says when to ask. Step names the theme a number of places before or after
// another in the order of Names, wrapping at both ends. TerminalColors gives the foreground, background and 16 ANSI
// colours of a theme, for an application that shows the output of other programs, and reports a theme that has none
// of its own, such as the terminal theme. A derived palette that would fall below the contrast
// of a theme falls back to the plain palette, which has no ground and no fills and shows the selection in
// reverse video. The syntax roles of a Palette may stay empty and then take the text colour, and an empty
// Info takes the accent colour. Any other theme
// with a ground colour paints every cell through Paint. An unknown theme name resolves to the terminal theme
// and is reported, so the application can show TextThemeUnknown.
//
// Colour follows its purpose. The accent is focus and selection, Palette.OK, Warn and Fail are results and Info is
// information without need to act, in every theme and part. A scheme colour in one of these roles that does not
// read on the ground moves to black or white until it does. What tells kinds apart, such as the icon of a file type,
// the number in a tile or a tag, takes an ElementColor: turquoise, blue, violet, pink, orange, yellow, green or red, and
// ElementSecondary as the second emphasis beside the accent, violet unless the theme names another. The application
// picks it with ListItem.IconColor, CardLook, Column.Tag or ActionOverviewSpec.GroupColors, and the file browser
// colours its icons by type. An icon in an element colour takes it in every form but a coloured picture. Frames,
// navigation, buttons and values in their normal range stay in one colour. An element colour repeats a word or a
// glyph and never stands for it. Palette.Elements holds each in three strengths. Full, drawn with Styles.Element,
// is for an icon or text on the ground, a panel or the selected row; Dim, with Styles.ElementDim, is quieter and only for
// the ground and a panel; Fill is the weak area behind Full, as Styles.Tag draws it. All of them set colours only, so a
// text takes the same cells in every profile, and a line with them goes into Styles.Row, which keeps its fill behind
// them. A theme that leaves them empty derives them: green, yellow and red from OK, Warn and Fail, every
// other one from the category colour of the closest hue, or mixed from its neighbours. In the terminal theme and
// with 16 colours they are ANSI slots, whose contrast the terminal decides; there ElementDim is faint and a tag stands
// on the neutral surface, or on none. With 256 colours two of them may share an index.
//
// DetectColorProfile and DetectCharsetMode read the terminal once at start. Widgets return lines of exactly the
// requested width; messages are wrapped and never cut, table cells are shortened with the ellipsis glyph, and
// a cut never splits an escape sequence and closes any style it leaves open. Escape is for data an
// application puts into styled content.
//
// Metrics have these displays on Styles, each readable in every colour profile and character set, and the
// zero value draws them in plain ASCII. Bar draws a fraction as a bar of a given width, one segment per cell
// with a visible gap: the filled segments from the left, the unfilled ones in the dimmed segment colour
// (Styles.DimFill, StyleBorder) and in a character of their own, so filled and unfilled differ without
// colour. Each filled segment has the colour of its position on the whole scale, (i+0.5)/n for segment i of
// n, never of the part that is filled: a bar at 40 % of a LoadGradient shows only the colours up to 40 % of
// the scale. In ASCII the segments are whole cells of "#" over "-". Bar(fraction, level, width) draws in the
// gradient of the BarLevel (OK, warning or failure); BarWith takes a BarSpec that picks the colour as the
// gradient of a Level, a Category (CategoryGradient) or an own Gradient, with the precedence Gradient,
// Category, Level, and that draws a Value to the right when it is set. The value is text of the application,
// escaped, in the style of the Level; a BarCritical value leads with GlyphWarning (ASCII "!"), any other
// level with a blank of its width so a column of bars keeps one length. The value is part of the width and
// shortened first, the bar keeping four cells. BarSegments chooses the segment character: SegmentsBlock ("▊"
// over "▖", the default of a bar) or SegmentsBraille ("⣿" over "⣀", the gap is the margin of the dots); its
// zero value SegmentsDefault leaves the choice to the display. Partial (Unicode only) draws the end segment
// half filled ("⡇", "▌") when the fraction ends in its middle, otherwise the fill rounds to whole segments.
// The segment characters are one cell wide, checked as CheckIcon does. The level and the colour only repeat
// what the length and the value say. Sparkline draws a series as one line in braille: a cell holds two values
// side by side and four heights (a series of n values takes n/2 cells, rounded up), between a lowest and a
// highest value. In ASCII a cell holds one value of eight heights ("_.:-=+*#"). A NaN or infinite value is a
// gap, drawn blank; a series longer than the line shows its last values, a shorter one leaves the rest blank;
// values outside the range are held to it; where hi is not above lo every value draws the lowest height.
// Chart draws the same series over several lines: in Unicode braille cells of two values by four dots, so a
// chart of n lines has 4n heights; in ASCII one value per cell with whole cells, "#" for an area and "*" for
// a line. It has no axes or labels, and its lines are exactly as wide and as many as asked, none for a height
// of 0. Card draws a Panel with the title in the top edge, the value highlighted and centred and an optional
// dimmed note below; CardWith adds a CardTrend, a sparkline between the value and the note, and CardAs a CardLook,
// an icon before the value and element colours for both. A selected card
// leads its title with "> ". The displays hold values to their range, never panic on NaN, an empty series or
// a width of zero, and always fill exactly the width they are given. They know no metric, threshold or text:
// the application supplies values, ranges, levels and words, and places the click target of a card.
//
// SparklineWith, Chart and CardTrend take ChartOptions; its zero value is the default and what Sparkline and
// Card use. Gradient is the colour along the height of the whole scale (default LoadGradient). The two choices
// of look are options of the application: Fill is ChartArea (the default, the
// column from the bottom up to the value) or ChartLine (only the value); Color is ChartColorHeight (the default,
// each cell takes the colour at the height of its highest dot, so a column shows every colour up to its value
// like a LED display) or ChartColorValue (the whole column takes the colour of its value, the higher of the two
// values in a cell). Without colour the shape alone carries the value. Braille cells are one cell wide.
//
// A Gradient is a colour along a scale from 0 to 1, built by NewGradient from one to three GradientStops, each
// a position on the whole scale and a PaletteRole (RoleAccent, RoleOK, RoleWarn, RoleFail, RoleBrand) that
// names a colour of the Palette, never a colour value. Gradient.Color and Gradient.Style give a display
// the colour or the foreground style at a position, so a segmented bar, a braille line or a chart asks with
// its Styles and the position of a cell on the whole scale, not on the part that is filled. Before the first
// stop and after the last the colour stays that of the stop. A single stop is a gradient within one hue, from
// the colour mixed towards the ground of the panel at 0 (at least as far as the fill still reads 3:1 on the
// panel) to the full colour at 1. True colour steps between stops in linear light; 256 colours take the
// nearest index of such a step; 16 colours, and stops whose colour the terminal defines (an ANSI slot, as in
// the terminal theme without an answer), take the colour of the nearest stop without steps; without colour
// there is none and Style is plain. LevelGradient is the one-hue gradient of a BarLevel, LoadGradient runs
// from the accent through the warning colour (at 0.6) to the failure colour, and CategoryGradient is the
// one-hue gradient of CategoryColor. Styles.DimFill is the dimmed colour of a segment that is not filled,
// the colour of the quiet frame (StyleBorder is its style). The ready-made gradients reach 3:1 on the panel
// (WCAG 1.4.11, a fill is no text) in the dark themes of this package and in the terminal theme of a dark scheme
// whose own colours read so; a light theme is only resolved without error. Gradients hold no state.
//
// A heatmap shows a value per day on Styles. HeatLevels turns values into the levels 0 to 4: 0 for a value
// that is not above zero, 1 to 4 by the quartile among the values above zero (nearest rank, a value on a
// bound takes the lower level). HeatColumns draws the weeks as columns under seven weekday rows with the date
// of every Monday in the header; HeatRows draws one row per week, led by the date of its Monday, with wide
// days where the width allows and narrow ones otherwise. Both keep the newest weeks that fit (and at most
// HeatSpec.MaxWeeks), leave a day after HeatSpec.Today and a day before the first one empty, return lines of
// exactly the width and return nil below HeatColumnsMinWidth or HeatRowsMinWidth. HeatLegend explains the
// levels from weak to strong. Month and weekday names come from the catalog (the calendar's texts, the month
// cut to three characters), the legend words from TextHeatLess and TextHeatMore. A HeatDay may carry a
// HeatMark, which replaces the level of that day: the tool names glyph, ASCII form and the role that styles
// it, and HeatMark.Check holds the glyph to the rules of CheckIcon at one cell. With 256 or more colours a
// level takes the colour of the palette role Heat[level]; without colour, with 16 colours and in an ASCII
// terminal a glyph carries it instead, "·░▒▓█" in Unicode and ".-=+#" in ASCII, so a level never rests on
// colour alone where that cannot be told. The form of a coloured day is HeatSpec.Cell, an option of the
// application: HeatCellSquare (a square whose colour alone shows the level, the default, also the zero value
// HeatCellDefault) or HeatCellBraille (dots that rise with the level, so form and colour say the same).
//
// PanelWith is Panel with a key mark and a colour of its own. PanelSpec.Key is the short text of the key the
// application binds to focus the panel; it stands as "[key]" before the title, bold in the accent colour,
// or bold without colour, and is escaped like the title. PanelSpec.Color is chosen by the application, a
// category colour or a palette role. Without a Key and a Color PanelWith draws exactly what Panel draws.
// With a Color the Look decides how the colour and the focus show. PanelQuiet keeps the frame in Border and,
// with the focus, BorderFocus, and takes the panel colour for the key mark and the title only. PanelTinted
// draws the frame in the panel colour, dampened without the focus (mixed into the panel fill, or faint where
// the colour is an index or one of the 16 terminal colours) and in full with it, and leads the bold title of
// the focused panel with "> ", so the focus reads from the colour, the title and the lead together. Without
// colour both looks are the same: the focused panel has the double frame, in ASCII "#=|", and the key mark is
// bold; a colour never carries the focus alone. The look is an option of the application: PanelQuiet is
// the default and the zero value, PanelTinted stays selectable. The application sets the click targets of
// its panels, as it does for Panel, and Panel itself and all its callers are unchanged.
//
// A Notice is a card in the content of a page for what belongs to that page: a NoticeKind, a title, a text and
// optionally a button that leads to the solution. It stays until the application removes it; the person cannot
// dismiss it, since its cause still holds. The glyph before the title tells the kind also without colour
// (GlyphNotice, GlyphOK, GlyphWarning, GlyphFail), the frame takes Palette.Info, OK, Warn or Fail, and all text
// stands in the text colour on the panel. Title and text wrap and are never shortened. Where the text takes
// more than one line in the width drawn, the notice folds as a Section does, by a click on its title line or
// by Toggle on a key of the application, and folded it shows the glyph and the title only. Rows gives lines
// and targets the application places like those of a Collapsible, and Click reports a click on the button,
// which the application acts on.
//
// Icons gives an application its icons by name, each in the best form the terminal has: a picture where it draws
// real ones, else the Nerd Font glyph where the user chose that font, else a symbol in a theme colour, and nothing
// for IconNone and in an ASCII terminal. An icon without one of the forms takes the next. The icons are values: package
// tui/icons brings a general set with its pictures, and the application adds its own or replaces one by its name.
//
//	set, err := tui.NewIcons(tui.IconsSpec{Icons: icons.General(), Own: own, Environ: os.Environ()})
//	err = set.Check(icons.Home, "shed")                    // in a test or at start
//	err = set.Choose(prefs.IconChoice())                   // again after the settings changed
//	cmd := set.Update(msg)                                 // every message, next to what the application does with it
//	st := styles.WithIcons(set)                            // for each drawing
//	view, targets := windows.Draw(st, frame, spec)
//	view, v.Images = set.Place(st, view, width, height)    // the last step, after everything drawn over the screen
//
// Action.IconName names the icon of an action, see the action bar and the context menu. IconName of FrameSpec, Area,
// Command and ListItem names an icon before the product name, the title on the tab line
// and in the choice field, the command and the first column; Styles.Icon gives one for text of the application. In
// the drawn text an icon is a placeholder of its width, so it is clipped, shortened and covered like any character,
// and Place puts the glyph or the picture where one is left. The symbol has the colour of Icon.Role, but that of its
// text on a fill and behind a window, in an element colour and before the name of an area or an action in the sidebar,
// on the tab line, in the path line and on a button of the action bar or the context menu, which stay in one colour.
// A picture of one colour takes the colour of its text; a coloured one shows its form for the ground of its cell,
// faded behind a window. Update asks the terminal how it draws pictures when the
// program starts and after each new size, as tmux may have another terminal then. Sixel counts in tmux only where
// tmux names the feature "sixel" for the terminal behind it, because tmux writes a text in place of the picture
// otherwise.
//
// ImageView shows one decoded image, any image.Image, in an area of cells, on the same terminal answer as the icons, so
// the terminal is asked once. Icons.NewImageView makes one for each area; Set gives the image, View(width, height)
// returns the area for the drawn screen, and the screen goes through Icons.Place as before. The image stands in the
// middle of the area, whole, in its aspect ratio and never larger than its natural size, which follows from the cell
// size the terminal reported. View also returns a command that scales a larger image to the area with the standard
// library, off the event loop; the application runs it and passes its message to Icons.Update, and until then the
// area stays blank. The same image in the same area is scaled and sent to the terminal once, and nothing of it stays
// when the area leaves the screen. Like an icon, the area is a placeholder in the drawn text, so a dialog, a menu, the
// command line or any other part drawn over a single cell of it hides the whole image, and the dimmed screen behind
// a dialog shows none. Decoding files stays with the application. Icons.Images and ImageView.Available tell whether
// the terminal draws images: Kitty, iTerm2 and Sixel do, and in tmux Sixel only where tmux names that feature for the
// terminal behind it; the form of the icons does not matter, IconChoice.NoPictures switches the images off too. Where
// they are not drawn the application shows something else. Set tells a new picture by comparing the values, so it takes
// a pointer type such as *image.NRGBA, and the application passes the same one for as long as it is the same picture.
//
// Spinner gives the frame of a wait indicator for a step number: braille dots in Unicode unless WithSpinner chose
// other frames, "|/-\" in ASCII, and the zero value draws ASCII. The application counts the steps on its own tick and
// redraws on it only while the work runs; the kit starts no timer. A StatusMark with Spin shows the frame for its Step
// in place of its glyph. RunningText draws a word with a light that runs over it, on the same steps; without colour it
// stands still. With SpinnerGradient a StatusMark with Spin draws its word that way, without glyph and fill, and where
// the light cannot run it shows the frames.
//
// Timeline draws entries with a start and an end as rows of exactly the width given, at most as many as the
// height, the last ones where there are more. A row has a mark, the label, a bar on a scale shared by the shown
// entries and a text flush right. Label and text stand in columns, the label as wide as the widest one but at
// most a third of the row and the text at most a quarter, so the bar keeps the rest; a label is shortened with
// the ellipsis glyph, and label and text are escaped. The scale runs from the earliest start to the latest end,
// or over a window the application names (TimelineSpec.From and To); a bar is clipped at the window and an
// entry wholly outside it, or without a start, draws no bar. An entry without an End is running: it ends at
// TimelineSpec.Now, the instant the application names, because the kit reads no clock. A running entry has
// the running glyph before its label ("●", ASCII "*") and ends in an open end glyph ("▸", ASCII ">"), so it
// reads without colour. Every bar shows at least one cell, however short the entry. The bar has the colour of
// the Level of its entry or, where it has one, of its Category, at each cell's position on the whole scale as
// a bar does, over a track in the dimmed segment colour that fills the rest of the row; the colour only repeats
// what the text says. Bar, track and glyphs differ by character in every colour profile and in ASCII, and are
// one cell wide as CheckIcon checks. The scale has no axis: the application writes the times itself. The
// character of the bar is an option of the application, TimelineForm chooses it: TimelineSegmented (the
// default and the zero value) draws whole segments of BarSegments as Bar does, in braille unless
// TimelineSpec.Segments says SegmentsBlock ("⣿" over "⣀", "▊" over "▖"; ASCII "#" over "-"), and start and end
// sit on a whole segment; TimelineFull draws full blocks with half blocks at both ends ("█", "▌", "▐"; ASCII
// "=") over a track of the rule glyph, so start and end sit on half a cell and the bar reads as one span.
//
// The built-in schemes come from the iTerm2-Color-Schemes collection at a fixed commit, generated by
// scripts/gen_tui_themes.go; their licences are in themes_builtin_licenses.txt.
//
// # Always enforced
//
// Sections. NewCollapsible, SetSection and SetSections reject a section without ID, with a control character
// in its ID, or an ID listed twice. Titles and notes are escaped; the lines are the application's.
//
// Scroll areas. NewScrollArea rejects a missing key of Up or Down, a key that names no action of the table and a key
// that two of them share. View cuts every row to ContentWidth and every target to the area.
//
// Notices. NewNotice and Set reject a spec without ID or title, with a control character in its ID or with an
// unknown kind. Title, text and button label are escaped.
//
// Catalogs. NewTranslator rejects a catalog that would draw wrong text: an empty ID, an ID under the reserved
// prefix "tui.", a text in a language other than English without an English text, format verbs that differ
// from the English text, and a key placeholder that names no action of the table, of any page. CheckCatalogs is the stricter
// test-time contract that every text exists in English and German, none is empty and the verbs agree. An
// action ID starts with a lowercase ASCII letter followed by lowercase ASCII letters, digits, '.', '_' or '-'.
//
// Key table. NewKeymap rejects an empty table, an action without a valid placeholder ID, level, key or help
// text, an Explain or Group text that repeats the help text, an ID or a key listed twice, and a key that two
// actions of the main levels or of one overlay level share. Within the main levels a key belongs to one action
// everywhere, except that an action tied to pages (Action.Pages) may share it with an action whose pages are all
// others, never with one that has a page in common or none; an empty or repeated page name is rejected. Only the
// overlay levels LevelConfirm and LevelHelp may repeat a key of the main levels. It also rejects a key that terminals, multiplexers or text lines take for
// themselves unless the action is the second way of another (Action.SecondWayOf) or the standard action of that
// key, the key of a standard action held by any other action of the main levels but a second way of it, whether
// or not the standard action is in the table, and a
// rebindable action whose default key breaks the rules of a binding. Bind applies the user's keys as a whole
// or not at all, and CheckBinding and Resolve apply the same rules to a binding, refuse a key that belongs to
// another standard action and name the reason of every refusal. The input focus decides what reaches the
// table: where text is typed, every key that types a character is text, and that is the zero value, InputText;
// while a key is captured as a new binding only ctrl+c and esc act; in an embedded terminal no key does. No
// action of a key table may hold ctrl+enter, which the chat uses to send.
//
// ctrl+c copies what is selected and never quits where text is typed: under InputText the force quit action has no
// ctrl+c, so Match, Is and the key lines leave it out there, and every field is left by esc before ctrl+c quits. A
// program therefore reports InputText only while a field takes text, and lets esc lead out of it. A program whose
// keys never leave InputText cannot quit by ctrl+c.
//
// Text editing. A one-line text field, the input of a Dialog, the text, masked, date and path fields of a
// Form, the value search of a FilterBar, the search of a LogView, a TextView, a MarkdownView, a Help and an ActionOverview, the
// filter of a List and a FileBrowser, the input of a CommandLine and the fields of the search of an Editor,
// edits with fixed keys:
// left, right, ctrl+b and ctrl+f move by a character; ctrl or alt with an arrow, alt+b and alt+f by a word;
// home and ctrl+e or end to the ends. Shift with left, right, home or end selects, and ctrl+shift with left or
// right by words. Typing or pasting replaces the selection, and every deletion key removes it: backspace,
// delete, ctrl+h and ctrl+d, which otherwise delete a character, ctrl+w, alt+d, alt+backspace and alt+delete a
// word, ctrl+u and ctrl+k to the start or end. As in an Editor, ctrl+a selects all, ctrl+c copies, ctrl+x cuts,
// ctrl+v inserts what was copied last in the application (Keymap.Copied), ctrl+z undoes and ctrl+y redoes,
// word by word through what was typed. ctrl+c and ctrl+x without a selection, and ctrl+z and ctrl+y with
// nothing to step to, are left to the application, except in the search of an Editor, where ctrl+x, ctrl+z
// and ctrl+y never act on the text; alt+z does there. Home and end move in the field also where a part
// binds them to its rows, as a List, a LogView, a TextView, a MarkdownView and an ActionOverview do; an empty field leaves them to
// the rows. Emptying a field forgets its history.
//
// The left button places the cursor in a field that shows one, dragging selects and a double click selects a
// word; MouseMap.Handle does that, and a TextSelection leaves a field alone. What a field copies or cuts stays
// within the application unless it takes it to the clipboard: after a key it asks Keymap.TakeCopy. The search
// of an Editor reports its copies in EditorResult as the text does.
//
// A masked field selects and replaces, but copies and cuts nothing and keeps nothing for undo. A word ends at
// white space; in a masked field a word jump goes to an end, a word deletion takes everything on that side and
// a double click selects all, so no boundary shows. The Paste of each of these parts and a suggestion a Dialog
// takes insert whole at the cursor, never as keys: line breaks at the end go, those and tabs inside become one
// space, and other control characters, invalid UTF-8 and direction marks such as U+202E are dropped, in a
// masked field too. Spaces of every kind, such as U+00A0, and the joiners U+200C and U+200D stay, typed or
// pasted. The field of a Chat holds many lines and has only typing, deleting a character and the cursor keys of
// ChatKeys.
//
// An Editor reads the same keys beside the arrows up and down, the page keys and ctrl with home and end; shift
// with a move selects, except for the moves on a letter. Copy, cut, undo, redo and select all are the actions
// of EditorKeys, which it reads before the fixed keys. A word ends where letters, digits and underscores meet
// other characters. Paste changes nothing but the line breaks of a text. While it is read-only the editor takes
// no key, click or paste that changes the text, and its input focus is InputNavigation but for the field of its
// search.
//
// Specs. Every NewX checks its XSpec against the Keymap and the Translator and refuses what cannot work: a
// missing key or one that names no action of the key table, two keys that name one action, a missing text or
// label, and the further rules the doc comment of the constructor lists. Among them a Dialog needs a question,
// answers and, unless it is a Notice, a consequence; a Notice needs a detail line and has no input or danger;
// red detail lines belong to a Notice only; the destroying answer is never the default, so enter never
// destroys; an answer or scroll key of a dialog with an input needs a key that acts while text is typed; a
// masked input starts empty and has no suggestions. A List has a first column that is never free text or
// optional, at most one free text column, a text for its empty state, AllRow only with Ticks and
// TickWhileTyping only with Ticks and SearchAsTyped. A Form refuses an unknown field kind, a missing or
// repeated ID, an ID with a control character, and path settings with an unknown kind or an empty or
// control-character priority entry, or on a field that is no path field. A CommandLine refuses names that are not lower-case words,
// a name or alias that two commands of the same kind share or that a command without kind shares with any
// other, two commands that do the same, an icon that fails CheckIcon, a kind other than go and do, and a name
// or alias of a command with a kind whose first word is go or do. An Explanation and a DialogLine accept only
// an absolute http or https address of printable ASCII without user information, so the address cannot end
// the link sequence. A Dialog draws no link where redacting a masked input would change the address, so no
// secret reaches the target of a link, and refuses a link key that is an answer, the enter key, a scroll,
// suggestion or extra action. CheckAreas holds areas to
// what the tab line can draw, including a short form that repeats its title, and refuses an entry key (Area.Key, Tab.Key) used twice in the overview, which
// lists every area and tab, or one that is no ASCII letter or digit; the key of a section is held against the
// other sections of its tab; PathNav.CheckAreas also refuses a key of
// PathNavKeys and the key of ActionMenu, and a section key that is any other key of the overview, those of
// the sections of other tabs included, and an overlay opened with areas that fail it shows and acts on no
// entry key. CheckFrame refuses an unknown navigation form and an icon that fails CheckIcon, and the frame
// draws no icon that fails it. CheckIcon holds an icon to one code point of a width every terminal agrees on and
// refuses the placeholders of Icons. NewIcons holds every glyph to CheckIcon, every name to lower-case letters, digits
// and hyphens, once per list, and every picture to a square PNG of at most 512 pixels, and refuses more than 2048
// icons. Icons.Choose refuses an unknown form or symbol set, and WithSpinner frames that fail CheckIcon or differ in
// width. Drawing leaves an icon of an unknown name out; Icons.Check reports it.
// Setters such as List.SetItems and FileBrowser.SetEntries refuse data that breaks the contract of the part and
// change nothing then; an entry of a FileBrowser whose name is empty, ".", "..", or holds "/", "\" or NUL
// refuses the whole folder, so no step leaves the root, and so does a name listed twice, also across the parts
// of AddEntries. No link opens as a folder unless the entry says so. NewFileBrowser refuses an option without
// its keys, so no function of it is without one, and a key whose option is off. SetMatches drops a match that is not below the
// searched folder, or has a part that is empty, ".", "..", or holds "/", "\" or NUL, and reports how many.
//
// Escaping and secrets. Control characters and escape sequences never reach the terminal as such: Escape writes
// every control or otherwise unprintable character as its Go escape, the placeholders of Icons among them, so no text
// from outside shows an icon or a picture; EscapeTabs does so for all but tabs, which it writes as spaces, and
// widgets and parts escape every plain text they take, among them cells, group keys and titles of a List, the empty
// sentence, the typed filter, the lines, sources and search text of a LogView, every character of a TextView, a
// MarkdownView and an Editor, every text of a Chat message, a FileBrowser entry, the suggestions and details of a Dialog and the names of
// a PathNav, the texts of a DocTabs. A part that takes
// styled content leaves the escaping of its data to the application. Only an icon that passed CheckIcon appears
// unmasked. The sign of a FileMark is one printable character of one cell that passes CheckIcon; anything else is
// drawn as "?" in the warning style. A masked field or dialog input never shows what is typed, not in its row, a target or a problem,
// and is never handed a stored secret. FieldMaskedBlock shows a placeholder with the number of lines, never the
// content or its length, and refuses whole a paste or key with a character other than line break and tab. A
// masked section of a TextView stays hidden in every drawing and out of every match until the application calls
// SetRevealed, and hiding again needs no permission. A TextSelection takes a masked section, hidden or
// revealed, and a masked field of a Form as the mask of fixed length, so neither its content nor its length
// leaves the view. A Dialog acts only on its answers, the scroll keys and the suggestion keys; every other key
// goes back to the application, so a stray key neither saves nor destroys. The answer of DialogSpec.ReadFirst never comes
// from its key, its button or enter before every row of the details was drawn in the present width.
//
// Reading a secret as bytes. Dialog.Value and Form.Values give text, also for a masked input, and a string
// cannot be overwritten. An application reads a secret with Dialog.ValueBytes or Form.SecretBytes, which give
// UTF-8 in a new slice the caller owns, and overwrites that slice when it is done. Dialog.Wipe and
// Form.WipeSecrets overwrite what the dialog or form holds and empty it, as Dialog.ClearInput does for the
// input; call them once the answer is read. A masked or masked block field is edited in a buffer that is
// overwritten when it is replaced or emptied, and drawing, redacting a text and Changed work on that buffer
// without making a string of the secret. Only what the kit holds itself is overwritten: Bubble Tea hands over
// every key press (KeyPressMsg.Text) and every paste (PasteMsg) as a string, and those copies stay until Go
// collects them, outside the kit. Dialog.Value, Form.Values and FormValue.Text still make a string of a secret,
// so read secrets the other way.
//
// Limits. A FieldMaskedBlock holds at most 64 KiB, counted after line breaks are normalized. The TextView
// keeps at most TextViewMaxLines lines of at most TextViewMaxLineRunes characters, a longer line is cut with
// a visible mark and a negative limit is refused. A MarkdownView formats at most MarkdownMaxBytes and cuts nothing;
// more than 256 bytes of one character, such as a pile of accents, go on as escapes. A LogView buffer holds at most LogViewMaxLines lines, each
// at most LogViewMaxLineRunes characters, and a longer line is cut with a visible mark. A LogFilter count
// goes from 1 to LogFilterMaxCount. An Editor holds at most EditorMaxBytes; a larger text is not loaded and
// an edit past the limit, the replacement of every match too, is refused whole, both with ErrEditorTooLarge,
// and nothing is ever cut. It formats at most MaxFormatBytes, up to MarkdownMaxBytes, and shows a larger text as its
// source. The matches of its search take three bits for each byte of the text, however many there are. Its undo
// history holds at most 32 MiB, or one step where that alone is larger. A Chat draft holds at most
// ChatMaxDraftBytes. A Dialog shows at most five suggestions, a CommandLine at most twelve rows at once.
//
// Drawing. A profile without colour, set by NO_COLOR with any non-empty value or by a missing terminal, wins
// over every theme; ProfileNone also drops bold, faint and reverse. Meaning never depends on colour alone:
// status marks keep their word, the selected row its mark, the answer to enter a ">", the active tab its
// brackets, a button its reversed block or, in ProfileNone, its brackets, in the action bar the blanks around it, a focused field its heavy line, and a focused frame its double line without colour, a
// message status names its state by a glyph and a word, an Editor draws its cursor as "|" and the ends of the
// selection as brackets where there are no attributes and marks every row with a match of its search, and every
// glyph has an ASCII form for a terminal
// without UTF-8. NewThemeSet rejects an invalid or repeated theme name, a theme with both or neither of
// Profiles and Scheme or with both Scheme and Terminal, a colour that is not of its profile's form, a hand-picked
// palette whose text does not reach 4.5:1 on its ground and fills or whose dimmed text does not reach 3:1, and a
// scheme that cannot be
// derived. A filled syntax role of a Palette must read 4.5:1 on the base and the panel, a comment 3:1. A filled
// element colour must read 4.5:1 on the base, the panel and its Fill and 3:1 on the selection, its Dim 3:1 on the
// base and the panel; a derived one does, wherever the values of the colours are known. The
// mouse acts on a press of the left button and on the wheel, beside the dragging of a scroll bar, a TextSelection,
// an Editor and a DocTabs, on the release over the check box of a formatted Editor, and on a press of the middle
// button only where a target names an element for it (Target.Middle), and on the right button, a click with alt and
// a long press only where a target has a context menu (Target.Menu). A ContextMenu runs an action only after
// ContextMenuSpec.Acts said that it still acts on the element. And a MouseMap holds the targets of one drawn frame,
// so a target no longer on screen cannot act, and with Clicks the second click of a quick pair cannot hit what the
// first one brought up; a click is never stronger than the key it stands for. A dialog with a Danger ignores
// CloseOutside and adds no target outside its frame, so a click beside a destructive question never answers it. A
// Hover changes the look of cells and never their text, highlights only what the MouseMap of the frame would hit,
// nothing outside the screen and nothing where that map is disabled.
//
// Windows. Nothing given to a WindowStack while a window is open reaches what lies behind the top one, and its
// targets are the only ones. The force quit action is reported to WindowStackSpec.OnForceQuit over every window,
// also while a key is captured, never where text is typed or where the window reports a selection with Selected,
// and the stack itself never acts on it. A click counts only on the
// window the last Draw put on top. The overview over a window lists and runs nothing but actions of that window and
// the help. NewWindowStack refuses a stack without the force quit action, its function or the back action.
//
// Settings. NewSettings refuses a section that holds neither fields nor a part or both, a part with Apply, and settings
// that can hold an unsaved change without the actions of the save and of the question. A window of settings never closes
// over an unsaved change without that question, except by Window.Close.
//
// Boundary. The package holds neither application content nor package state and reads no file system. It
// protects against foreign text driving the terminal, against secrets showing on screen and against a key
// or click doing more than the action the application named. It does not check the application's data: what
// a name, a value or a path means, whether a revealed secret may be shown and what an action does stay with
// the application.
//
// # Options
//
// Key table:
//
//   - SectionsKeys.PageUp, PageDown, First, Last, CollapseAll, ExpandAll: the keys that scroll a page, jump to
//     the ends and fold or unfold all sections. Default: empty, those moves have no key, and the buttons for all
//     sections still take clicks.
//   - ScrollAreaKeys.PageUp, PageDown, First, Last: the keys that scroll a page and jump to the ends. Default:
//     empty, those moves have no key.
//   - Section.Note, Closed and Fixed: the note behind a title, folded by default and always open. Default: no
//     note, open and foldable.
//   - NoticeSpec.Kind, Text, Button, Closed: the kind of a notice, its explanation, the label of its button and
//     a long notice folded at first. Default: NoticeInfo, no text, no button, open.
//   - Palette.Info: the colour of an information. Default: empty, the accent colour.
//   - Palette.Elements: the element colours, each with Full, Dim and Fill. Default: empty, derived from the other
//     colours of the theme.
//   - Palette.Selection: the fill of the selected row; only with 16 colours it may stay empty. Default: empty, reverse
//     video.
//   - Action.Explain: the catalog text of one sentence that says what the action does; Action.Help stays the
//     short name. Default: empty, the action overview shows the short name only.
//   - Action.Group: the catalog text that names the group of the action in the action overview. Default: empty,
//     the group by page, TextHelpKeysScreen for an action with Pages and TextHelpKeysAll for one without.
//     It has no effect where ActionOverviewSpec.Screen or Everywhere is set.
//   - Action.Rebind: lets a user replace the single default key (RebindReplace) or add one key that also works
//     where text is typed (RebindExtra). Default: RebindNone, the keys stay fixed.
//   - Action.SecondWayOf: names the action this one repeats with keys no terminal takes, which may then hold a
//     key terminals take for themselves. Default: empty, such a key is refused.
//   - Action.IconName: the icon of the action in the action bar and the context menu; a second way
//     without one takes that of its first. Default: empty, the name alone.
//   - Hint.GroupStart: a line before the action in a context menu. Default: false, none.
//   - Action.Pages: ties the action to the pages it acts on, so it may share a key with an action that has
//     pages and no page in common. A page name is not empty and is listed once. Default: none; the action is
//     visible on every page and shares a key with none.
//   - Keymap.Page: the view of one page for the keys that act. Default: the table from NewKeymap sees the
//     actions without a page only. Texts, help pages, commands and overview lists name actions of every page.
//   - NewKeymap charset: how Label spells the arrow keys. Default: the zero value CharsetASCII.
//   - Keymap.Match overlays: the overlay levels LevelConfirm and LevelHelp a screen names so that they win
//     over the main levels. Default: none, only the main levels match.
//   - StandardActions: the actions every tool shares. Default: not in the table until the application
//     appends them.
//   - SuggestedActions: common actions on suggested keys, the application's to change. Default: not in the table
//     until the application appends them.
//   - NewTranslator keys: resolves the key placeholders of the texts. Default: nil, a text with a placeholder
//     is rejected as naming an unknown action.
//
// Frame and hints:
//
//   - FrameSpec.ProductShort, Icon and ModeTab: the short product name, the logo glyph and the text of the mode
//     tab. Default: empty, each is left out.
//   - FrameSpec.Toast and Now: the toast to draw and the time it is measured against. Default: zero, none.
//   - InboxViewSpec.CloseOutside: whether a click beside the window of the messages closes it. Default: false.
//   - InboxKeys.PageUp, PageDown, First and Last: the keys that scroll a page and jump to the ends.
//     Default: none, the wheel and Up and Down reach everything.
//   - InboxEntry.Kind, Details, Time, Action and ActionLabel: the glyph, the lines below the title, the time
//     shown and the way to the cause. Default: an information, none, no time, none, "open".
//   - StatusMark.Glyph: the glyph before the text of a mark. Default: the status glyph.
//   - FrameSpec.ToastClearance: rows at the bottom of the workspace the toast keeps free. Default: 0.
//   - Toast.Kind and Duration: the glyph and colour, and how long the toast stands. Default: an information,
//     ToastDuration.
//   - FrameSpec.Version: the running version beside the product name, a newer release and the action of a
//     click on the note about it. Default: zero, no version; without Newer the version alone; without Action no
//     click target.
//   - FrameSpec.Nav: the form of the navigation, NavTabs, NavPathLine, NavPathHeader, NavHeaderChoice
//     or NavSidebar, the standard for an application. Default: NavTabs, the tab line with sub-tabs, since the
//     sidebar needs FrameSpec.Sidebar.
//   - FrameSpec.Sidebar: the state of the sidebar of NavSidebar, which CheckFrame asks for. Default: nil, no sidebar.
//   - SidebarSpec.Width and Collapsed: the choice to start with. Default: 0 and false, SidebarDefaultWidth and
//     expanded.
//   - SidebarSpec.Remember: the function that hears of a change of width or collapsed state. Default: nil.
//   - SidebarKeys.PageUp, PageDown, First and Last: the keys that move the mark by a page and to the ends.
//     Default: none.
//   - FrameSpec.DocTabs: the line of open documents in place of the tab line, or one line more above the rule in
//     the forms without a tab line, with NavSidebar one above the action bar. Default: nil, no such line.
//   - Target.Middle: the element a press of the middle button on the target names. Default: empty, that button
//     does nothing.
//   - Target.Menu, MenuHold: the element has a context menu, and a long press opens it too. Default: false, the right
//     button does nothing, alt makes no difference and a long press is a click.
//   - FrameSpec.PathFocusArea: puts the focus of ZonePath on the area section. Default: false, the section of
//     the current place.
//   - FrameSpec.Input: the input focus of the screen, which decides what the hints show. Default: InputText.
//   - FrameSpec.Usage, UsageAlign and UsageAction: the usage values, their side of the usage line and
//     the action a click on a value triggers. Default: empty, none; UsageRight; empty, no click target.
//   - FrameSpec.Footer: the hints of the page; one with an action is a button of the action bar, one without is text in
//     the status bar or footer. Default: none, the bar holds the action overview and the help alone.
//   - FrameSpec.Bar: the actions that stand first in the action bar, each with its text. Default: empty, the hints alone.
//   - FrameSpec.Position: the position text of the status bar or footer. Default: empty, none.
//   - FrameSpec.FooterRows: the most lines the footer may take, 1 or 2; any other value counts as 2. uiprefs offers
//     it as the "footer" setting. Default: 0, up to two lines.
//   - FrameSpec.StatusTop: the states and the note on a newer release in the header, the usage line below it and the
//     footer. Default: false, a status bar in the last row that holds them with the position.
//   - FrameSpec.StatusBar: the entries of the status bar from left to right, those of the application (StatusItem.Mark)
//     and the ready ones (StatusItem.Part). Default: zero, DefaultStatusBar.
//   - Area.Icon, Tab.GroupStart: an icon before the tab title and a separator before a sub-tab. Default: none.
//   - FrameSpec.IconName, Area.IconName, Command.IconName and ListItem.IconName: an icon of Styles.WithIcons, in the
//     first three in place of Icon. Default: empty, Icon or none.
//   - Area.Short and Tab.Short: a shorter form of the title that inactive tabs take as room runs out. Default:
//     none, the title.
//   - StatusMark.Short, Rank and NoGlyph: shorter forms of the text, the place in the order the header and the status
//     bar fill their room, and the text without glyph. Default: no shorter form, MarkNormal, with the glyph.
//   - StatusMark.IconName and Color: an icon before the text and, without Kind, its element colour. Default: empty and
//     ElementPlain, no icon and dimmed text.
//   - StatusMark.Value and Width: a changing number behind the text and the cells it always takes. Default: empty and 0,
//     none, and the cells of Value.
//   - StatusMark.Tip: the text of the tooltip. Default: empty, what Action does.
//   - StatusMark.Spin and Step: the Spinner frame for Step in place of the glyph. Default: false, the glyph.
//   - Styles.WithSpinner: the frames of the wait indicator, SpinnerStar, SpinnerArc, SpinnerBox, SpinnerFill or the
//     application's own, or SpinnerGradient for a light over the word of a StatusMark. Default: SpinnerBraille.
//   - StatusMark.Action: the action a click on the drawn mark triggers. Default: none, the mark is no target.
//   - Hint.Priority, Kind and WhileTyping: the order in which a short line drops hints, the kind of the hint
//     and whether it names keys that type a character as well. Default: 0, HintNormal, false.
//
// Icons:
//
//   - Styles.WithIcons: the icons the parts drawn with the styles show by name. Default: none, every screen is as
//     without this option and no IconName shows.
//   - IconsSpec.Own: icons of the application, which take the place of one of IconsSpec.Icons with the same name.
//     Default: none.
//   - Icon.Boxes, Filled, NerdFont, Role and Picture: the symbol in the other two sets, the glyph of a Nerd Font, the
//     theme colour of the glyphs and the picture. Default: Symbol in every set and for a Nerd Font, the colour of the
//     text, no picture.
//   - Picture.Mono, or OnLight and OnDark: a picture in the colour of its text, or one in its own colours with a form
//     for a light and for a dark ground. Default: none.
//   - IconChoice.Form: IconNerdFont or IconNone. Default: IconSymbols.
//   - IconChoice.Symbols: SymbolsBoxes or SymbolsFilled. Default: SymbolsOutline.
//   - IconChoice.NoPictures: leaves the pictures out. Default: false, they show where the terminal draws them. uiprefs
//     offers it as the "pictures" setting. It leaves out the images of ImageView too.
//   - Icons.NewImageView, ImageView.Set and View: an area of cells for an image, the image and the area of the next
//     drawing. Default: none, no image shows. At most 1024 views for each Icons.
//
// Window stack:
//
//   - WindowStack: one place that routes input to the top window and draws it. Default: not used, the application
//     gives each part its input and draws it, and no part behaves differently.
//   - WindowStackSpec.Help and NewHelp: the action that opens the help over a window and the function that builds
//     it. Default: empty and nil, the key does nothing over a window.
//   - WindowStackSpec.Overview and OverviewCloseOutside: the keys of the overview over a window, whose Overview key
//     opens it, and whether a click outside closes it. Default: empty, no overview over a window; false.
//   - Window.OnMenu: opens the context menu of an element of the window. Default: none, no element of a window has one.
//   - Window.Keys: the view of the key table of a Modal of the application or of another package. Default: the key table
//     of NewWindowStack.
//   - WindowStack.OpenContextMenu, ContextMenuSpec: a context menu over the page or the top window. Default: not used,
//     no menu.
//   - Window.Screen: the screen IDs of the window for NewHelp. Default: none, the help gets those of the windows
//     below, if any.
//   - Input and Paste on a Modal of the application: the input focus and the paste of its window. Default: without
//     them InputNavigation, and a paste is dropped.
//
// Settings:
//
//   - Area.Window: the entry opens a window and stands apart from the areas. Default: false, a page.
//   - WindowStack.OpenSettings, Settings.View: the settings as a window or as a page. Default: neither; take the
//     window unless the settings are very extensive.
//   - SettingsSpec.Title: the title of the window. Default: TextSettingsTitle.
//   - SettingsSection.Apply: takes each change of the section at once. Default: nil, its values wait for a save.
//   - SettingsSection.Part: a part of its own in place of fields. Default: nil. Its methods Input, Paste, Act, Unfolded,
//     Selected, SetFocused and Changed are used where it has them.
//   - SettingsSection.TitleText and Lead: a finished title in place of Title and the sentence above the fields. Default:
//     empty.
//   - Settings.Show: the section the settings open at. Default: the one chosen last, at first the first one, with the
//     focus on the sections.
//
// Dialog:
//
//   - DialogSpec.Irreversible, Notice: draws the consequence in the warn colour, makes the dialog a calm
//     message. Default: false, false.
//   - DialogSpec.Default, Danger: the answer enter gives and the answer that destroys. Default: empty, enter
//     answers nothing and no answer is drawn as destroying; Default needs DialogKeys.Enter.
//   - DialogSpec.Input and DialogInput.Masked, Value, Suggest: an input line, whether it is masked, its start
//     value and its suggestions. Default: nil, no input; not masked, empty, no suggestions.
//   - DialogSpec.ReadFirst: an answer that counts only once every row of the details was on screen. Default: empty,
//     every answer counts at once.
//   - DialogLine.Verbatim: breaks a line at the width alone and keeps its spaces. Default: false, between words.
//   - DialogSpec.Extra, DialogLine.Prefix and Style: hints of the application behind the answers, a prefix
//     before a detail and its style. Default: none, none, StyleText.
//   - DialogLine.URL and DialogKeys.Link: an address under the text of a detail, and the action that hands it
//     to the application for opening, as a key and a click target with a hint. Default: none, empty; without
//     the action the address is only text and a terminal hyperlink.
//   - DialogSpec.CloseOutside, and the same option of HelpSpec, FormSpec, ListSpec, CommandLineSpec,
//     ExplanationSpec, ActionOverviewSpec, PathNavKeys and DocTabsKeys: a click outside the frame of the open modal gives the named answer of
//     a dialog, one of its answers, and acts as the back key of the others. Default: empty or false, such a
//     click does nothing.
//   - DialogSpec.OpenedBy, Now: the action that opened the dialog, whose key answers only after a pause, and the
//     clock for it. Default: empty, every answer acts at once; time.Now.
//   - DialogKeys.Up, Down, PageUp, PageDown, First, Last: scroll keys for details that do not fit. Default:
//     empty, only the wheel scrolls.
//   - DialogKeys.Complete, SuggestUp, SuggestDown, Suggestion.Continues: take and move through suggestions,
//     and keep the dialog open when a suggestion is taken. Default: empty, false; an input with suggestions
//     needs Complete, Up and Down.
//
// List, filter bar and path navigation:
//
//   - ListSpec.Search: how the list takes its filter, SearchByKey, SearchAsTyped or SearchNone. Default:
//     SearchByKey, which needs ListKeys.Search.
//   - ListSpec.Wrap, SearchInBar, Outline: wrap at the ends, draw the search field in the FilterBar, draw
//     groups as an outline. Default: false each.
//   - ListSpec.Ticks, AllRow, TickWhileTyping and ListKeys.Toggle: tick boxes, the row of all and ticking in
//     the text focus; Toggle is needed with Ticks. Default: false each, no tick boxes.
//   - List.SetTickRows: tick rows by a trait with exempt entries; needs Ticks. Default: none, no row shows.
//   - ListSpec.Title, NoGroup, Buttons: the title of the modal, the title of the group without key and the
//     buttons of the modal. Default: no title, TextListNoGroup, no buttons.
//   - Column.Optional, Flex, Right, Dimmed, Short, Tone, Tag: leave out the column on a narrow terminal, mark the
//     free text column, align right, dim, shorter labels, style of a cell by value, a tag in an element colour by
//     value. Default: false, false, false, false, nil, nil, nil.
//   - ListItem.IconColor: the element colour of the icon. Default: ElementPlain, none of its own.
//   - List.SetNote: a note above the column titles, fixed, in View and Overlay. Default: no note; a note
//     is dimmed unless warn is set.
//   - ListSpec.ClickOpens: a click on any entry row opens it at once while the rows have the focus. Default:
//     false, a click marks the row and a double click opens it.
//   - ListSpec.Menu: the entries have a context menu, see List.MenuEntry. Default: false, none.
//   - ListSpec.Extra: hints of the application behind the list's own in the key line of the modal, click
//     targets the application runs itself. Default: none.
//   - ListGroup.Keep: shows a described group without entries. Default: false, the row is not drawn.
//   - DocTab.Path, Origin, Icon, Changed: the folders that tell equal titles apart, the short origin, the glyph of
//     the kind and the mark of unsaved changes. Default: empty or false, each is left out.
//   - Area.Key, Tab.Key: a key of its own for an entry of the path overview and the choice. Default: none, no
//     key column shows.
//   - FilterBarKeys.PageUp, PageDown and FilterBarSpec.List: page keys of the value list and the list the bar
//     stands above. Default: empty, nil.
//
// Form, calendar, command line, help:
//
//   - FormSpec.Title, Lead, Sections, Buttons: the title of the modal, the lead sentences, the sections and
//     the buttons of the form. Default: none each; FormButton.Primary and FormSection.Advanced default
//     to false. Primary does not change the look: only the focus and the answer to enter take a fill.
//   - FormSection.TitleText: a finished text as the title of a section. Default: empty, FormSection.Title counts.
//   - FormSpec.Creates, ButtonsBelow: the save bar of a form for a new entry, and the buttons below the fields of a
//     page in place of the bar. Default: false each, the save bar while a value is unsaved.
//   - FormSpec.Apply: takes each confirmed change at once, without a save. Default: nil, the values wait for the save.
//   - FormSpec.Finish, Above, Scrolls, Compact: the action of enter in the last field, rows over the fields, fields that
//     scroll in the window, and one row for each value. Default: empty, nil, false, false: enter ends at the last field,
//     no rows, no window where the room is too small, and each value on a surface with a line below.
//   - FormField.LabelText, Note, Offers: a finished text as the label, a line that always stands under the field, and
//     values it offers. Default: empty, Label counts; none; none.
//   - DateField.Time, Min, Max, Now: adds the time of day, bounds the value and sets the clock. Default:
//     false, no bound, time.Now; FormField.Date applies to a FieldDate only.
//   - FormField.Status: a short text with a style at the right end of the value of a text, masked, path or
//     read-only field, below the value where the width is short. Default: none; Form.SetStatus changes it.
//   - FormField.KeepOpen: the list of a choice field stays open when a value is taken; it acts only with
//     FormSpec.Apply. Default: false, taking a value closes it.
//   - FormField.Rows: the most rows a text area shows before it scrolls. Default: 0, which is 8.
//   - FormField.Suggest: the entries a tag field offers for the typed text. Default: nil, none.
//   - PathSpec.Kind and Priority: whether a path field takes folders only or files too, and the entries it
//     always offers first. Default: PathDirs, none; FormField.Path applies to a FieldPath only.
//   - FormSpec.ClickFocuses: a click on a form without the focus only gives it the focus, where it acts as
//     with the focus otherwise. Default: false.
//   - Form.SetFocused, List.SetFocused, FileBrowser.SetFocused: draw without any sign of focus while the focus
//     lies elsewhere. Default: focused.
//   - FormField.More, FormKeys.Info, Form.SetExplained: draw the info sign at the hint of the focused field
//     and make it a click target for the info action, unless an explanation stands beside the form. Default:
//     false, empty, false: no sign.
//   - Command.Aliases, Icon, DescriptionArgs, Key, Hidden: further names, a glyph, arguments of the
//     description, the position of the one key to show and whether the empty line hides the command. Default:
//     none, none, none, 0 (all keys of the action), false.
//   - Command.Kind: CommandGo or CommandDo, the prefix of the entry, which the typed words go and do filter
//     by. Default: CommandKindNone, no prefix, no filter, and the command matches the whole text.
//   - HelpSpec.Pages, Lang: Markdown pages in place of Topics, exactly one of the two, and the language of
//     the pages. Default: no pages, English.
//   - HelpSpec.Note and HelpKeys.Next, Prev, First, Last: the fixed note and further keys. Default: no note,
//     no further key.
//   - HelpKeys.Outline, Enter: the key of the overview of the pages and the key that opens its entry; with
//     Outline, First and Last are needed too. Default: no key, no overview.
//   - HelpKeys.Search: the key of the search over the pages; with Search, Enter is needed too. Default: no
//     key, no search.
//   - ExplanationItem.Term, URL, LinkText and ExplanationKeys.PageUp, PageDown, First, Last, Link: the term,
//     the documentation address, the text above it and further keys. Default: none, none, TextInfoLink, no
//     key.
//
// Action overview:
//
//   - ActionOverviewKeys.PageUp, PageDown, First, Last: page and jump keys of the rows. Default: empty, only the
//     arrows and the wheel move; Up, Down, Enter, Search, Back and Overview are required.
//   - ActionOverviewSpec.Screen: the rows of "This screen", each an action with an optional short name (Name)
//     and sentence (Explain) of its own and an optional subsection (Section), all catalog texts; an action of another page or an
//     overview key may be listed. Default: empty, the overview lists the actions of the key table by
//     Action.Pages and Action.Group.
//   - ActionOverviewSpec.Everywhere: the actions of "Everywhere". Default: empty, as for Screen. Where either
//     list is set the overview shows only the rows of the lists and those of Hints.
//   - ActionOverviewSpec.Targets: places the overview leads to without a key, behind "Everywhere", each with an
//     action of the application and a name. Default: nil, none.
//   - ActionOverviewSpec.Commands: the entries of the command line, found by typing and returned by
//     ActionOverview.Command. Default: nil, none.
//   - ActionOverviewSpec.Context: the place the overview is opened from, which decides where a command acts.
//     Default: the zero Context.
//   - ActionOverviewSpec.Areas: lists the commands that name an area first, or else the unhidden go commands, as
//     the menu key asks. Default: false.
//   - ActionOverviewSpec.Hints: the actions of the action bar, each with a row where it has none. Default: nil, no
//     further row; a WindowStack fills in those of the page it drew.
//   - ActionOverviewSpec.GroupColors: the element colour of the icons of a group, by its heading. Default: turquoise
//     for "This screen", violet for "Everywhere", blue for any other; ElementPlain adds none.
//
// Log, text and chat views, editor:
//
//   - LogViewSpec.Lines: the size of the ring buffer. Default: LogViewDefaultLines.
//   - LogViewSpec.Wrap, Timestamps: the start state of the two switches. Default: false each.
//   - LogViewSpec.Colors: draws the parts of a line, the time and the source in colour. Default: false.
//   - LogViewSpec.Filter, Units, Now: the start period, the units on offer and the clock. Default: every line,
//     all four units, time.Now.
//   - LogViewKeys.First and Filter: the jump to the oldest line and the choice of the period. Default: empty,
//     no key and no filter button; Filter needs every key of FilterForm.
//   - TextViewSpec.MaxLines, MaxLineRunes: the lines kept and the characters of a line. Default:
//     TextViewDefaultLines and TextViewDefaultLineRunes.
//   - TextViewSpec.Wrap, Numbers: the start state of the two switches. Default: false each.
//   - TextViewSpec.HighlightParts: finds the sections of a text in parts, such as highlight.Parts with a file name.
//     Default: nil, the sections given to SetText.
//   - TextViewKeys.First, Last, Reveal: jump to the ends and ask to uncover masked sections. Default: empty,
//     no key; the application calls SetRevealed.
//   - MarkdownViewSpec.MaxBytes: the largest text that is formatted, up to MarkdownMaxBytes. Default:
//     MarkdownDefaultBytes.
//   - MarkdownViewSpec.Highlight: the sections of a code block, such as highlight.Highlight, called with a file name
//     made of the language of the block; masking has no effect. Default: nil, plain code.
//   - MarkdownViewKeys.First, Last: jump to the ends. Default: empty, no key.
//   - EditorSpec.MaxBytes: the largest text in bytes, up to EditorMaxBytes. Default: EditorDefaultBytes.
//   - EditorSpec.TabWidth, Indent: the cells of a tab, the same wherever it stands, and what the indent key
//     inserts. Default: EditorDefaultTabWidth, one tab.
//   - EditorSpec.Wrap, Numbers: the start state of the two switches. Default: false each.
//   - EditorSpec.Lists: enter continues a Markdown list and indent and outdent move its items and number them
//     anew. Default: false.
//   - EditorSpec.Highlight: the sections of a text, such as highlight.Highlight with a file name; masking has no
//     effect in an editor. Default: nil, plain text.
//   - EditorSpec.HighlightParts: the same in parts, such as highlight.Parts with a file name; not together with
//     Highlight. Default: nil.
//   - EditorSpec.Formatted: the start state of the formatted display. Default: false.
//   - EditorSpec.MaxFormatBytes: the largest text that is formatted, up to MarkdownMaxBytes. Default:
//     MarkdownDefaultBytes.
//   - EditorSpec.HighlightCode: the sections of a formatted code block, as MarkdownViewSpec.Highlight. Default:
//     nil, plain code.
//   - EditorKeys.Formatted: the key and button that switch the formatted display, the action of
//     EditorFormatActions. Default: empty, neither.
//   - EditorKeys.Save: the key and button that ask to save. Default: empty, neither.
//   - EditorKeys.Find, Back, NextMatch, PrevMatch, MatchCase, Regexp, InSelection, Replace, ReplaceAll: the search,
//     all of them with Find. Default: empty, no search.
//   - Editor.SetReadOnly, SetFocused: refuses every change, and whether the cursor is drawn. Default: false, true.
//   - ChatSpec.Actions, Now: quick replies and the clock. Default: none, time.Now.
//   - FileBrowserSpec.Actions, RootLabel, FileBrowserKeys.Reload: the actions on the marked entry, which
//     BarActions gives to the action bar, the label of the root and the reload key. Default: none, TextFileRoot, none.
//   - FileBrowserSpec.Select with FileBrowserKeys.Toggle, Range and Unselect: select any number of entries.
//     Default: false, only the marked entry.
//   - FileBrowserSpec.Sort with FileBrowserKeys.Sort, Reverse and DirsFirst: the order at the start, which the
//     user can change. Default: FileSortNone, the order of the application and no sorting.
//   - FileBrowserSpec.Columns with FileBrowserKeys.Columns and Toggle: the columns at the start, which the user
//     can switch. Default: nil, size, date, rights and owner without a choice.
//   - FileBrowserSpec.Hidden with FileBrowserKeys.Hidden; FileEntry.Hidden, FileMatch.Hidden: the switch for
//     hidden entries and what is hidden beside names that start with ".". Default: FileHiddenAsGiven, every
//     entry shows and there is no switch.
//   - FileBrowserSpec.Marks, FileEntry.Mark, FileMatch.Mark: a sign with a style before the name. Default: false,
//     no sign and no room for one.
//   - FileBrowserSpec.MarksRight: the sign at the end of the name column. It needs Marks. Default: false, before
//     the name.
//   - FileBrowserSpec.MarkNames: the name in the style of its mark. It needs Marks. Default: false, the name in
//     the text style.
//   - FileBrowserSpec.Tree, FileTree.Icon: the folders as a tree below a row ".." and the icon of each entry. The
//     application answers FileResult.Up and More and reads the folder of an entry from FileAction.Dir or
//     FileBrowser.SelectedDir. Default: nil, one folder at a time; a nil Icon takes "folder-open", "folder" and the
//     icon of the type of a file.
//   - FileBrowserSpec.IconColor: the element colour of an icon by entry. Default: nil, FileTypeColor.
//   - FileBrowserSpec.PlainIcons: no icons by type. Default: false; true shows none in the list and the matches and
//     the folder and file icons in no element colour in the tree.
//   - FileBrowserSpec.Menu: the entries of a folder have a context menu, see FileBrowser.MenuEntry. Default: false, none.
//   - FileBrowserSpec.OptionsPlace, FileBrowser.SetOptionsPlace: the options bar below the entries, above them or
//     not drawn, see Options and ActOption. Default: FileOptionsBelow.
//   - FileEntry.OpenLink: enter opens this link as a folder. Default: false, a link is reported like a file.
//   - FileBrowser.AddEntries, EndEntries: hand over a folder in parts. Default: SetEntries, in one piece.
//   - FileFound.End, Limit: why a search stopped and the limit it hit, for the line under the matches. Default:
//     FileSearchComplete, no line; a limit of zero or less shows the text without a number.
//
// Input and colour:
//
//   - HeatSpec.Today, Cell, MaxWeeks: the clock, the day form and the limit of weeks. Default: the latest day of
//     Days, HeatCellDefault (the square), as many weeks as fit.
//   - Styles.Bar level, Styles.Sparkline lo and hi, Styles.Card note and selected: the state that colours the
//     fill, the range the heights refer to, the dimmed line and the selection mark. Default: BarNormal, no
//     range (every value draws the lowest height) when hi is not above lo, no note, not selected.
//   - BarSpec.Level, Category, Gradient, Value: the state, the colour of the fill as a category or an own
//     gradient, and the text drawn to the right. Default: BarNormal, the gradient of the level, no value.
//   - BarSpec.Segments, Partial: the segment character and the half filled end segment. Default:
//     SegmentsBlock (SegmentsDefault), whole segments.
//   - CardLook Icon, IconColor, ValueColor of Styles.CardAs: an icon before the value and element colours. Default:
//     no icon, no colour of its own, the value in the accent.
//   - ChartOptions Fill, Color and Gradient, CardTrend: the look of a sparkline or chart. Default: ChartArea,
//     ChartColorHeight, LoadGradient. CardTrend without values: no trend line.
//   - Styles.Timeline entries, TimelineEntry.Level, Category, Text and End: the rows, the state or category
//     that colours a bar, the text on the right and the end, where the zero time means running. Default: no
//     rows, BarNormal, the gradient of the level, no text, running.
//   - TimelineSpec.Now, From, To: the end of the running entries and the window of the scale. Default: the
//     latest start or end of the entries, and the span of the shown entries.
//   - TimelineSpec.Form, Segments: the bar character and the segment character of TimelineSegmented.
//     Default: TimelineSegmented, SegmentsBraille (SegmentsDefault).
//   - PanelSpec.Look: how a panel with a Color shows its colour and its focus. Default: PanelQuiet, a calm frame;
//     PanelTinted draws the frame in the panel colour.
//   - Clicks.Within, Now: how far apart the two clicks of a double click are at most, and the clock. Default:
//     DoubleClickTime, 500 milliseconds; time.Now. A MouseMap without Clicks knows no double click and no long press
//     and drags no scroll bar. The scroll bar itself has no option.
//   - Clicks.NoRightClick, MenuCtrl: the right button does nothing, and ctrl in place of alt opens the context menu with
//     a click. Default: false, the right button opens the menu of an element that has one; false, alt does.
//   - Hover.Off: no target is highlighted under the pointer and Hover.MouseMode asks for no motion without a button.
//     Default: false, on for an application that uses a Hover.
//   - InputFilter: drops split mouse reports from text input once installed with tea.WithFilter. Default: not
//     installed, the pieces of a report can reach a text field. NewInputFilter takes a clock, nil is the system
//     clock, and SetAfterFunc replaces the timer, both for tests.
//   - NewThemeSet extra: the application's own themes. Default: none, the terminal theme and the built-in
//     schemes.
//   - Theme.Profiles or Scheme: a hand-picked palette per colour profile or a scheme the palette is derived
//     from. Default: the terminal theme, which paints no ground.
//   - Theme.Terminal: the colours ThemeSet.TerminalColors gives for a hand-picked theme. Default: nil, it reports
//     none; DarkTheme, PastelTheme and LightTheme set them.
package tui
