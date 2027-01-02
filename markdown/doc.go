// Package markdown splits a Markdown text into blocks that know where in the text they come from, so that a user
// interface can draw them and map what it drew back to the source. It draws nothing and reads no file.
//
// # Blocks
//
// Parse returns the blocks of the top level in the order of the text. Each names its bytes and its lines, which
// are whole lines of the text. Quotes, lists and list items hold further blocks in Children. Headings,
// paragraphs and table cells hold their inline content as a flat list of spans; code blocks and text blocks hold
// lines. The text is CommonMark with tables, strikethrough and task check boxes.
//
// A first line "---", YAML with names and values and a later line "---" are a block of kind Frontmatter. Its Lines
// are all its source lines; its Entries give each top-level name and the lines of its value as the source writes
// them, never as YAML reads them, with comment lines as entries of their own. Entry.Folds marks the lines that go on the
// one before them as running text: those of a folded block scalar, written with >, and of a plain value without quotes,
// but for a blank line, one with more indent than the value and the line behind either. YAML that cannot be read but looks
// like names, or whose names do not stand on lines of their own, has no Entries. Anything else, such as a fence
// without its second one or around no names, is Markdown. ParsePart splits a part that does not start the text
// and knows no frontmatter; FrontmatterEnd tells how far it could reach.
//
// A span or a line holds the visible text with escapes and entities resolved and the bytes it was made from:
// Span.Offset and Line.Offset name the source byte behind a byte of the visible text. A soft line break is a
// space, a hard one a span with Break set.
//
// Nothing is dropped: what has no block of its own, such as HTML blocks, comments and link reference
// definitions, is a block of kind Text with its source unchanged, and so is a table with a row that has more
// cells than its header. Inline HTML is plain text. An image is a link with Image set.
//
// The text is taken as it is: invalid UTF-8, NUL and other control characters, directional marks included, stay
// in the visible text, and what a link names is not checked. The user interface masks what it draws and decides
// what it does with a link. Lines end at "\n"; a "\r" before it belongs to the line end.
//
// # Always enforced
//
// The blocks of one level are ascending, do not overlap and lie inside the text, and those of the top level
// leave out only blank lines, which hold nothing but spaces, tabs and line ends. Quotes and lists nest at most
// MaxDepth deep; a deeper marker is plain text. A table is only recognized while its columns times its lines
// stay within MaxTableCells; a larger one is plain text. The inline markup of a paragraph, heading or cell
// longer than MaxInlineBytes is plain text, and a paragraph of more than MaxDefinitionLines lines holds no link
// reference definition; both keep a crafted text from taking the parser quadratic time. A failure of the parser
// yields the whole text as one Text block instead of a panic. Frontmatter is only recognized up to
// MaxFrontmatterBytes, and its YAML is read without expanding aliases. There is no package state.
//
// # Options
//
// The package has no options.
package markdown
