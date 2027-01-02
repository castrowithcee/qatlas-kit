package markdown

import (
	"bytes"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Parse splits src, a whole text or a part from its first byte on, into its blocks. It does not change src.
func Parse(src []byte) []Block { return parseWith(src, true) }

// ParsePart is Parse for a part that does not start at the first byte of its text: it has no frontmatter.
func ParsePart(src []byte) []Block { return parseWith(src, false) }

func parseWith(src []byte, start bool) (blocks []Block) {
	defer func() {
		if recover() != nil {
			c := newConverter(src)
			blocks = c.gap(0, len(c.starts), nil)
		}
	}()
	if start {
		if front, ok := frontmatter(src); ok {
			// The rest is parsed with the frontmatter blanked out, which keeps every offset and line.
			rest := bytes.Clone(src)
			for i := range rest[:front.End] {
				if rest[i] != '\n' && rest[i] != '\r' {
					rest[i] = ' '
				}
			}
			return append([]Block{front}, parse(rest)...)
		}
	}
	return parse(src)
}

func parse(src []byte) []Block {
	c := newConverter(src)
	doc := newParser().Parse(text.NewReader(src))
	return c.blocks(doc, 0, len(c.starts), true)
}

func newParser() parser.Parser {
	block := parser.DefaultBlockParsers()
	list, quote := parser.NewListParser(), parser.NewBlockquoteParser()
	for i, p := range block {
		if p.Value == list || p.Value == quote {
			block[i].Value = depthLimit{p.Value.(parser.BlockParser)}
		}
	}
	inline := append(parser.DefaultInlineParsers(), util.Prioritized(extension.NewStrikethroughParser(), 500))
	for i, p := range inline {
		limited := sizeLimit{p.Value.(parser.InlineParser)}
		inline[i].Value = limited
		if c, ok := p.Value.(parser.CloseBlocker); ok {
			inline[i].Value = closingSizeLimit{limited, c}
		}
	}
	paragraph := parser.DefaultParagraphTransformers()
	for i, p := range paragraph {
		paragraph[i].Value = definitionLimit{p.Value.(parser.ParagraphTransformer)}
	}
	return parser.NewParser(
		parser.WithBlockParsers(block...),
		parser.WithInlineParsers(append(inline, util.Prioritized(extension.NewTaskCheckBoxParser(), 0))...),
		parser.WithParagraphTransformers(append(paragraph,
			util.Prioritized(tableLimit{extension.NewTableParagraphTransformer()}, 200))...),
		parser.WithASTTransformers(util.Prioritized(extension.NewTableASTTransformer(), 0)),
	)
}

// sizeLimit and definitionLimit cut off input on which the parser takes quadratic time, such as thousands of
// unclosed links in one paragraph.
type sizeLimit struct{ parser.InlineParser }

func (s sizeLimit) Parse(parent ast.Node, r text.Reader, pc parser.Context) ast.Node {
	if l := parent.Lines(); l.Len() > 0 && l.At(l.Len()-1).Stop-l.At(0).Start > MaxInlineBytes {
		return nil
	}
	return s.InlineParser.Parse(parent, r, pc)
}

type closingSizeLimit struct {
	sizeLimit
	parser.CloseBlocker
}

type definitionLimit struct{ parser.ParagraphTransformer }

func (d definitionLimit) Transform(node *ast.Paragraph, r text.Reader, pc parser.Context) {
	if node.Lines().Len() <= MaxDefinitionLines {
		d.ParagraphTransformer.Transform(node, r, pc)
	}
}

// depthLimit keeps quotes and lists from nesting without end: the parser and its consumers recurse over them.
type depthLimit struct{ parser.BlockParser }

func (d depthLimit) Open(parent ast.Node, r text.Reader, pc parser.Context) (ast.Node, parser.State) {
	depth := 0
	for n := parent; n != nil; n = n.Parent() {
		if k := n.Kind(); k == ast.KindList || k == ast.KindBlockquote {
			depth++
		}
	}
	if depth >= MaxDepth {
		return nil, parser.NoChildren
	}
	return d.BlockParser.Open(parent, r, pc)
}

// tableLimit refuses huge tables: every short row is filled up to the columns of the header.
type tableLimit struct{ parser.ParagraphTransformer }

func (t tableLimit) Transform(node *ast.Paragraph, r text.Reader, pc parser.Context) {
	lines, columns := node.Lines(), 0
	for i := 1; i < lines.Len(); i++ {
		s := lines.At(i)
		if v := s.Value(r.Source()); len(bytes.Trim(v, " \t\r\n\v\f|:-")) == 0 {
			columns = max(columns, bytes.Count(v, []byte("|"))+1)
		}
	}
	if columns*lines.Len() <= MaxTableCells {
		t.ParagraphTransformer.Transform(node, r, pc)
	}
}
