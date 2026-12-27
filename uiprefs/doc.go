// Package uiprefs loads and saves the device-local preferences of a terminal user interface in tui.yaml in
// the folder the application passes. Preferences apply to one device only, are never exported and need no
// elevated session to change. The application supplies a Schema with the theme names, areas and key table
// it accepts; this package holds no application content and no package state.
//
// The file is a flat YAML mapping. Keys this version does not know, action IDs under keys included, are
// ignored, so a later version can add fields. The keys section holds only the bindings that differ from the
// default. The editor is an optional command line for the exteditor package; a file without it loads as before,
// and a save leaves it out while it is empty. The navigation is the form of tui.NavForm: the tab line, the path
// line, the path in the header, the choice field in the header or the sidebar. A file without the key loads as before, and a
// save leaves the key out while the value is empty. Validate is the check of Save on its own, for preferences
// taken from flags or held only in memory.
//
// Where the schema offers NavigationSidebar, sidebar_width and sidebar_collapsed keep what the user chose for the
// sidebar of tui.NavSidebar: Prefs.SidebarWidth and SidebarCollapsed feed tui.SidebarSpec.Width and Collapsed, and the
// application saves them from tui.SidebarSpec.Remember. A save leaves a key out while its value is the default,
// tui.SidebarDefaultWidth and expanded. A width outside tui.SidebarNarrowest and tui.SidebarWidest or a collapsed value
// that is no boolean yields the default with a warning, and Validate and Save refuse such a width. Without the sidebar
// in the schema both fields stay zero, Validate and Save refuse another value, and Load ignores the keys with a warning.
//
// An application that stored values in an earlier form can set Schema.Rewrite, which changes the keys of the
// file before any value is checked, and Schema.WriteKeys, fixed extra keys such as a format marker that every
// save writes so that an earlier version still reads the file.
//
// Settings makes the same values the fields of a tui.Form, with labels, hints and values in English and German from
// tui.ModuleCatalog, so a settings page needs no texts of its own for them. Place, title and keys of the page are the
// application's, and an application may build its page without it. Each value takes effect at once and is saved at once,
// through tui.FormSpec.Apply, so the page has no save key:
//
//	page := uiprefs.Settings{Schema: schema, Areas: areas, Section: "general", KeySection: "keys"}
//	fields, err := page.Fields(prefs)                  // reorder them, drop some, insert your own
//	form, err := tui.NewForm(tui.FormSpec{Fields: fields, Sections: sections, Keys: keys, Apply: apply}, keymap, text)
//
//	func apply(id tui.FieldID, value tui.FormValue) []tui.FormProblem {
//		next, problems := page.TakeOne(prefs, id, value, text)
//		if len(problems) > 0 {
//			return problems
//		}
//		if err := uiprefs.Save(path, next, schema); err != nil {
//			return []tui.FormProblem{{Cause: text.Lookup(tui.TextSettingsNotSaved), NextStep: text.Lookup(tui.TextSettingsNotSavedNext)}}
//		}
//		prefs = next                                   // and put the value of id in force
//		return nil
//	}
//
// A value that is refused or cannot be written stays in its field with the reason, and the one before it stays in force.
// After a change of the language the application hands the form its new translator with tui.Form.SetTranslator, so
// the focus stays. A page that saves all its values together leaves Apply out and, on the save key, gives the values of
// tui.Form.Values to Take and its problems to tui.Form.SetProblems.
//
// Settings.Sections gives the same fields as sections of tui.Settings, the settings in a window or on a page with a
// search over all of them: appearance, general and keys. The application adds its own sections and fields, and apply is
// the function above:
//
//	sections, err := page.Sections(prefs, apply)
//	settings, err := tui.NewSettings(tui.SettingsSpec{Sections: sections, Keys: settingsKeys}, keymap, text)
//
// The start view holds from the next start, as its hint says. A key
// field shows the key in force, and entering the default key of its action takes the binding back. While one waits
// for a key (tui.Form.Capturing), the application switches the mouse off.
//
// # Always enforced
//
// An invalid Schema is refused by Load, Validate and Save: the themes must include tui.ThemeTerminal, theme and
// area names are not empty or listed twice, DefaultArea is one of the areas, every navigation is one of
// NavigationTabs, NavigationPathLine, NavigationPathHeader, NavigationHeaderChoice and NavigationSidebar, and DefaultNavigation is
// one of the offered navigations and empty where there are none. A name in WriteKeys is not empty and none of
// the keys of this package.
//
// Load never fails. A missing file yields the defaults. An unreadable or malformed file yields the defaults and a
// warning. A value that is not valid yields the default for that part and a warning that names it: a theme or area
// outside the schema, an icons value other than IconsUnicode, IconsNerdFont or IconsNone, a language outside the
// languages the package knows, a mouse, usage, status_bar, release_check, pictures or right_click value that is no
// boolean, a footer value other than 1 or 2 and an editor command line that is not valid UTF-8 or holds a control
// character. The defaults are tui.ThemeTerminal, the default area of the schema, IconsUnicode, LanguageEnglish, the
// mouse enabled, a footer of up to two lines, the status bar off, so the header holds the states, where the schema
// offers the usage line, the line shown and, where it offers the release check, the pictures or the right click,
// those on. A binding in the keys section that breaks a rule of the key table or collides keeps the
// default of its action with a warning, so the loaded keys never collide.
//
// Every warning of Load is a text of tui.ModuleCatalog under the "tui.prefs." IDs, in English and German. Load
// returns its English text; LoadWarnings returns the same warnings as Warning values, each with the text ID and
// the values of its format verbs: the key, the value from the file, the allowed values and the default that
// applies. A warning about a value of the file names the file in Warning.Path, which is not a format value: the
// full text is the path, ": " and the text. A tool shows one in the language of its interface with
// Warning.Format, or with tui.Translator.Lookup(w.ID, w.Args...) and the path prefix it adds itself. The %q
// verbs mask control characters of values from the file.
//
// Save refuses a value that is not valid, with the same checks as Validate, and writes nothing then. It
// writes through the configfile package: atomically under a lock file beside the target, with a backup of
// the replaced bytes, through a symlink to its target and private to the user for a new file. When another
// writer replaced the file meanwhile, Save starts over, at most three attempts in all, so the last writer
// wins. A Prefs value with keys is valid only if the schema has a key table and the key table accepts them.
//
// The status_bar key, "status_bar: true" for the bottom and "status_bar: false" for the top, is the place of the states,
// messages, usage values and the note on a newer release: Prefs.StatusBar feeds tui.FrameSpec.StatusBar. The bar takes
// the place of the footer, so Prefs.FooterRows and tui.FrameSpec.UsageAlign have no effect with it.
//
// The footer key, "footer: 1" or "footer: 2", is the most lines the text of the footer may take. Every application offers it,
// so no schema option turns it off: Prefs.FooterRows feeds tui.FrameSpec.FooterRows, Save writes it for 1 and leaves it
// out for up to two lines, the default, and Validate and Save refuse a value outside 0 to 2.
//
// Settings.Fields gives no field for a setting the schema does not offer and refuses an invalid schema.
// Settings.Take accepts what Save accepts and nothing else: a value outside the schema, an editor command line Save
// refuses or a key that breaks a rule of the key table or collides is a problem at its field, and then every value
// stays as it was. It changes only values that have a field in the form and ignores the fields of the application.
// Settings.TakeOne does the same for a single value.
//
// # Options
//
//   - Schema.Keys: the key table whose rebindable actions the keys section binds. Default: nil, the
//     application has no keys to rebind; Load ignores a keys section with a warning, Validate and Save
//     refuse Prefs.Keys.
//   - Schema.Navigations: the navigation forms the application offers. Default: empty, the setting does not
//     exist: Prefs.Navigation stays empty, Validate and Save refuse a value, and Load ignores a value in the
//     file with a warning.
//   - Schema.DefaultNavigation: the form that holds without a choice, one of Schema.Navigations. Default:
//     empty, which is valid only where no navigation is offered.
//   - Schema.UsageLine: whether the application offers the usage line under the header. Default: false, the
//     setting does not exist: Prefs.UsageLine stays false, Validate and Save refuse true, and Load ignores
//     a "usage" key in the file with a warning. Offered, the default is true and Save writes "usage: true"
//     or "usage: false".
//   - Schema.StatusBar: whether the application offers the choice between the header and the status bar. Default:
//     false, the setting does not exist: Prefs.StatusBar stays false, Validate and Save refuse true, and Load ignores
//     a "status_bar" key in the file with a warning. Offered, the default is false, the top, also for a file without the
//     key, and Save writes "status_bar: true" or "status_bar: false". Settings then words the hints of the usage line
//     and the footer without a place that the bar would make wrong; an application with tui.UsageAction or
//     tui.TextCommandUsage takes tui.TextExplainUsageValues for the sentence of that action and command.
//   - Schema.ReleaseCheck: whether the application offers the setting that turns its check for a newer release
//     on or off, for an application that updates itself. Default: false, the setting does not exist:
//     Prefs.ReleaseCheck stays false, Validate and Save refuse true, and Load ignores a "release_check" key in
//     the file with a warning. Offered, the default is true, also for a file without the key, and Save writes
//     "release_check: true" or "release_check: false".
//   - Schema.Pictures: whether the application offers the setting that leaves the icons of tui.Icons without
//     pictures, for an application that uses them. Default: false, the setting does not exist: Prefs.Pictures stays
//     false, Validate and Save refuse true, and Load ignores a "pictures" key in the file with a warning. Offered,
//     the default is true, also for a file without the key: the icons show as pictures where the terminal draws
//     them. Save writes "pictures: true" or "pictures: false". Prefs.IconChoice hands the setting and the icons
//     value to tui.Icons.Choose.
//   - Schema.RightClick: whether the application offers the setting that lets the right button open the context menu of
//     package tui, for an application that has one. Default: false, the setting does not exist: Prefs.RightClick stays
//     false, Validate and Save refuse true, and Load ignores a "right_click" key in the file with a warning. Offered,
//     the default is true, also for a file without the key, and Save writes "right_click: true" or
//     "right_click: false". The application sets tui.Clicks.NoRightClick to the opposite. A click with alt and a long
//     press open the menu either way.
//   - Schema.Rewrite: a function that gets every key of the file as a map, unknown keys and the keys section
//     included, before any value is checked, and may change it. A value that is still invalid after it keeps
//     the usual warning. Default: nil, the file is read as it is.
//   - Schema.WriteKeys: extra keys with fixed values that Save writes next to the keys of this package. Load
//     ignores them. Default: empty, a save writes only the keys of this package.
//   - Settings.Areas: the areas whose titles label the start views. Default: empty, a start view shows its ID.
//   - Settings.Editor: the field of the external editor. Default: false, no field.
//   - Settings.Section, Settings.KeySection: the sections of the form the common fields and the key fields stand
//     in. Default: empty, for a form without sections. Settings.Sections does not read them.
package uiprefs
