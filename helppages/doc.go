// Package helppages loads Markdown help pages from an fs.FS, checks them and splits their text into blocks
// a user interface can draw. The application supplies the files; the package reads no operating system
// path and draws nothing.
//
// # Page model
//
// Every folder in the root is a topic and its name is the topic ID. A topic holds pages and no folder. The
// file index.md is the page of the topic itself: it carries the title and order of the topic and is
// Topic.Index, not part of Topic.Pages. Every other page is <name>.md in English, which is required, and
// optionally <name>.<lang>.md for another language of package i18n, written as its code such as "de".
//
// A page starts with YAML front matter between two "---" lines. The keys are title (required, one line),
// order (a number), keywords (a list of strings), screens (a list of screen IDs without blank or control
// characters) and link (an https address). The text after the front matter is the body.
//
// Topics sort by the order of their index page and pages by their own order, ascending. Pages without
// order follow those with one. Ties, and pages without order, sort by English title and then by name,
// compared byte by byte.
//
// A language is chosen per file: Page.In returns the content of the translation when it exists and the
// English content otherwise. Only the link falls back to the English one when the translation names none.
// Title, keywords and body of a translation replace the English ones as a whole.
//
// # Markdown subset
//
// Blocks splits a body into headings (#, ## and ###), paragraphs (consecutive lines are joined by one
// space), bullet items ("- ") and numbered items ("1." with any number). An item is indented at level 0
// or, with two to four spaces (a tab counts as four), at level 1. A deeper marker is plain text, and an
// indented line right after an item continues it. Inline, the text knows **bold**, `code` and
// [text](address). Everything else, such as tables, images, quotes, HTML, code fences, further heading
// levels and marks that are not closed, stays plain text. Nothing is dropped. The split adds no control
// characters, but it passes those of the source on: the user interface masks them. The address of a link
// ends at the first closing parenthesis.
//
// # Screen IDs
//
// The application names its screens and says on a page, under screens, which of them the page answers for. Give an
// ID to everything a person can look at when they press the help key: each area, each tab and section below it,
// each state of a page that looks or acts differently, such as a first setup or a running job, each dialog and
// each form. Derive the IDs from the tables the program draws from, such as "hives", "hives/list" and
// "dialog/hive.delete", so that a new screen is in the list without a second step. Hand the help the IDs from the
// most specific to the most general, with tui.Help.OpenScreen: dialog or form, state, section, tab, area. Without
// a page for any of them the help shows its first page, and nobody notices that one is missing.
//
// # Coverage
//
// CheckCoverage closes that gap with one call in a test of the application. It takes the pages, the list of the
// screen IDs and the languages, and reports at once, each with the path or the ID: a screen without a page, a page
// with a screen ID that is not in the list, a missing translation, for which the help would show English, an
// unknown placeholder and a page longer than the limit. A screen that may lack a page stands in Coverage.Missing
// with a reason. An application that does not call it notices no difference.
//
//	err := helppages.CheckCoverage(helppages.Coverage{
//		Pages: pages, Screens: screenIDs(), Languages: []i18n.Lang{i18n.English, i18n.German},
//		Placeholder: knownAction,
//		Missing:     []helppages.MissingPage{{Screen: "hives/export", Reason: "one button, its label says it all"}},
//	})
//	if err != nil {
//		t.Fatal(err)
//	}
//
// # Always enforced
//
// Load reports every breach at once, each with its path. It refuses a file in the root, a folder below a
// topic, a file without the .md suffix, an unknown language suffix or an explicit ".en", a translation
// without its English file, a topic without index.md and an empty page set. It decodes the front matter
// strictly: it must exist, an unknown key is an error, and the title must be present, a single line
// without control characters. Keywords may not be empty or hold control characters. A translation may
// carry only title, keywords and link; order or screens there is an error. A screen ID that two pages
// carry, or one page lists twice, is an error. The link of the front matter and the address of every
// inline link must be an absolute https address of printable ASCII without blanks, with a host and
// without user information, in every language version.
//
// CheckCoverage refuses pages that Load refuses, and then reports only that, since a page that does not load
// covers nothing. An empty list of screens, an unknown language, a missing Coverage.Placeholder and a negative
// limit are errors, so a check that checks nothing does not pass. Coverage.Missing can only shrink: an entry whose
// screen has a page or is not in the list, one listed twice and one without a reason are errors.
//
// # Options
//
// Options.Placeholder: when set, every placeholder {name} in a body that it does not know is an error, in
// every language version. A placeholder name starts with a lower-case letter and continues with lower-case
// letters, digits, ".", "_" or "-". Placeholders are not resolved here. Default: nil, no placeholder is
// checked. Placeholders lists those of a text, so an application can check its pages in its own tests.
//
// Coverage.Languages: the languages besides English that every page must have. Default: none.
//
// Coverage.MaxLines: the text lines a page may have in any language, without front matter and blank lines.
// Default: 0, which takes DefaultMaxLines, 40.
//
// Coverage.Missing: screens that may lack a page, each with a reason. Default: none.
package helppages
