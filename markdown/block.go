package markdown

// Limits of the split; see the package documentation.
const (
	MaxDepth      = 32
	MaxTableCells = 1 << 18
	// MaxInlineBytes is the largest paragraph, heading or cell whose inline markup is read.
	MaxInlineBytes = 32 << 10
	// MaxDefinitionLines is the longest paragraph read for link reference definitions.
	MaxDefinitionLines = 4096
	// MaxFrontmatterBytes is the largest frontmatter, both of its fences included.
	MaxFrontmatterBytes = 64 << 10
)

// Kind is what a block is.
type Kind uint8

// The kinds of blocks. KindText is source text shown as it is.
const (
	KindText Kind = iota
	KindParagraph
	KindHeading
	KindList
	KindListItem
	KindQuote
	KindCode
	KindRule
	KindTable
	KindFrontmatter
)

// Range is the half-open range of bytes [Start, End) of the text.
type Range struct{ Start, End int }

// Block is one block of a text.
type Block struct {
	Kind Kind
	// Range covers the whole lines of the block, the last line end included.
	Range
	// FirstLine and LastLine count from 0 and are both part of the block.
	FirstLine, LastLine int

	Level    int     // KindHeading: 1 to 6
	Inline   []Span  // KindHeading and KindParagraph
	Children []Block // KindQuote, KindList (the items) and KindListItem

	Ordered bool  // KindList
	Number  int   // KindList: number of the first item of an ordered list
	Tight   bool  // KindList: no blank lines between the items
	Task    *Task // KindListItem: its check box, or nil

	Info     string // KindCode: the text after the opening fence
	Language string // KindCode: the first word of Info
	Lines    []Line // KindCode, KindText and KindFrontmatter (its fences included), without line ends

	// Entries are the names and values of a KindFrontmatter block; nil where its YAML cannot be split by lines.
	Entries []Entry

	Table *Table // KindTable
}

// Task is the check box of a list item. Offset is the byte of its "["; the state is the byte after it.
type Task struct {
	Checked bool
	Offset  int
}

// Line is a line of a code block or a text block.
type Line struct {
	Text string
	Range
	// Pad is the number of leading spaces of Text that stand for part of a tab and are not in the range.
	Pad int
}

// Offset returns the source byte behind byte i of Text.
func (l Line) Offset(i int) int { return l.Start + max(i-l.Pad, 0) }

// Style marks a span; the values combine.
type Style uint8

// The styles of a span.
const (
	Bold Style = 1 << iota
	Italic
	Strike
	Code
)

// Span is a run of inline text of one style.
type Span struct {
	// Text is the source bytes of Range, or what they stand for, such as the character of an entity.
	Text string
	Range
	Style Style
	Link  *Link // the spans of one link share it; nil outside a link
	Break bool  // a hard line break; Text is "\n"
}

// Offset returns the source byte behind byte i of Text. Where Text is not the source itself, that is the start of
// the range.
func (s Span) Offset(i int) int {
	if len(s.Text) == s.End-s.Start {
		return s.Start + i
	}
	return s.Start
}

// Link is the target of a link or an image, with escapes and entities resolved.
type Link struct {
	Destination, Title string
	Image              bool
}

// Align is the alignment of a table column.
type Align uint8

// The alignments of a column.
const (
	AlignNone Align = iota
	AlignLeft
	AlignCenter
	AlignRight
)

// Table holds the rows of a table; the first is the header, and every row has one cell for each column.
type Table struct {
	Align []Align
	Rows  [][]Cell
}

// Cell is a table cell. A cell that the text does not have has an empty range.
type Cell struct {
	Range
	Inline []Span
}
