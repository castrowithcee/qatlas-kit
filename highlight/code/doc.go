// Package code highlights programming languages next to the formats of package highlight. It names the language
// from the file name and, failing that, from the interpreter of a shebang line, and returns the sections a
// tui.TextView draws in its syntax roles.
//
// It is a package of its own so that only an application that imports it carries the lexers of
// github.com/alecthomas/chroma, which add about 4 MiB to a program. An application that needs the formats of
// highlight alone imports only that package.
//
// New returns a Highlighter; an application keeps one. Highlighter.Highlight returns the sections of a text to
// pass to tui.TextView.SetText next to the text itself, and Language the name to show for it. The formats of
// highlight come first and are its own: for them the result is that of highlight.Highlight, with the limits
// of that package. Every other file goes to the lexer chroma has for its name, such as Go, Python, PHP,
// JavaScript, TypeScript, Markdown, SQL, HTML and CSS. Svelte files take the lexer of HTML.
//
// A long text can take up to MaxTime, so a user interface calls Highlight outside its event loop. The first
// text of a language takes longer than the next, since its lexer is prepared on first use.
//
// # Roles
//
// Keywords, tags, headings and preprocessor lines are keywords; types, classes, modules and units are types;
// functions, builtins and decorators are functions; attributes, properties and marked variables are keys;
// strings, numbers and comments have their own roles, and named constants count as numbers. Operators,
// punctuation and other names stay plain. How fine the sections are depends on the lexer.
//
// # Always enforced
//
// The sections keep the contract of highlight.Spans: one entry per line, split as the text view splits them;
// ascending, without overlap, inside the line and on UTF-8 character boundaries; never Masked. The result is
// nil, so the text view draws plain text, for an unknown language, an empty text and binary text as
// highlight.Spans defines it. The lexers are not trusted to keep this: sections are taken only as far as the
// lexer returns the text it was given, and a lexer that fails yields plain text.
//
// A text of a chroma language longer than MaxTextBytes stays plain, as does one whose lexing takes longer
// than MaxTime; neither is an error. A line longer than highlight.MaxLineBytes has no sections and counts as
// an empty line for the lines after it. Lines past tui.TextViewMaxLines are not listed.
//
// A lexer that ran out of time cannot always be stopped at once and may go on in the background. Until it has
// ended, the Highlighter leaves every further text of a chroma language plain, so expensive texts given one after
// another do not pile up; texts given at the same time each run.
//
// # Options
//
// The package has no options.
package code
