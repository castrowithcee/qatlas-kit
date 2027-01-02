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
// A large text takes a while, about half a minute for the longest, so a user interface calls Highlight outside its
// event loop. Highlighter.Parts hands the sections over in parts, those of the first lines almost at once, and an editor
// or a text view shows them as they come:
//
//	h := code.New()
//	spec.HighlightParts = func(ctx context.Context, text string, part func([][]tui.TextSpan)) error {
//		return h.Parts(ctx, name, text, part)
//	}
//
// It stops when its context is done. Its error says why a text of a known language, or a part of it, stays plain. The
// first text of a language takes longer than the next, since its lexer is prepared on first use.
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
// lexer returns the text it was given, and from where it fails the text stays plain, with ErrLexer.
//
// A text of a chroma language longer than MaxTextBytes stays plain, with highlight.ErrTooLarge. There is no limit for
// the time of a whole text, but a lexer that gets ahead by less than 16 KiB within MaxTime is given up, with ErrStalled;
// what it found until then stays. The lexers of templates, PHTML, ERB and YAML with Jinja, give nothing before they have
// read the whole text, so MaxTime holds for all of it, and a text over 1 MiB stays plain. A line longer than
// highlight.MaxLineBytes has no sections, but the lexer reads it, so the lines after it are right; highlight.ErrLongLine
// tells of it. Lines past tui.TextViewMaxLines are not listed.
//
// A lexer that was given up cannot always be stopped at once and may go on in the background. Until it has ended, the
// Highlighter starts no further text of a chroma language: it waits up to MaxTime and then leaves the text plain, with
// ErrBusy. So expensive texts given one after another do not pile up; texts given at the same time each run. Any
// other lexer has ended when Parts returns, also where its context was done.
//
// # Options
//
// The package has no options.
package code
