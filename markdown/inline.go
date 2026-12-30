package markdown

import (
	"bytes"
	"cmp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	gtext "github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

type inlines struct {
	c                    *converter
	spans                []Span
	bold, italic, strike int
	links                []openLink
}

type openLink struct {
	link  *Link
	spans int // number of spans before the link
}

func (in *inlines) add(text string, start, end int, style Style, brk bool) {
	if text == "" {
		return
	}
	if in.bold > 0 {
		style |= Bold
	}
	if in.italic > 0 {
		style |= Italic
	}
	if in.strike > 0 {
		style |= Strike
	}
	s := Span{Text: text, Range: Range{start, end}, Style: style, Break: brk}
	if k := len(in.links); k > 0 {
		s.Link = in.links[k-1].link
	}
	in.spans = append(in.spans, s)
}

// raw adds the source of a segment as it is; a line end inside it is a space.
func (in *inlines) raw(s gtext.Segment, style Style) {
	if s.Padding > 0 {
		in.add(strings.Repeat(" ", s.Padding), s.Start, s.Start, style, false)
	}
	l := in.c.line(s.Start, s.Stop)
	in.add(l.Text, l.Start, l.End, style, false)
	if s.Stop > l.End {
		in.add(" ", s.Stop-1, s.Stop, style, false)
	}
}

// text adds the source [start, end) with its escapes and entities resolved.
func (in *inlines) text(start, end int) {
	src, done := in.c.src, start
	for i := start; i < end; {
		r, n := decode(src[i:end])
		if n == 0 {
			i++
			continue
		}
		in.add(string(src[done:i]), done, i, 0, false)
		in.add(r, i, i+n, 0, false)
		i += n
		done = i
	}
	in.add(string(src[done:end]), done, end, 0, false)
}

// decode returns what the escape or entity at the start of b stands for and its length, or 0 if there is none.
func decode(b []byte) (string, int) {
	switch {
	case len(b) > 1 && b[0] == '\\' && util.IsPunct(b[1]):
		return string(b[1:2]), 2
	case len(b) < 3 || b[0] != '&':
		return "", 0
	}
	end := bytes.IndexByte(b[:min(len(b), 34)], ';') // no entity name is longer
	if end < 2 {
		return "", 0
	}
	name := string(b[1:end])
	if name[0] != '#' {
		if e, ok := util.LookUpHTML5EntityByName(name); ok {
			return string(e.Characters), end + 1
		}
		return "", 0
	}
	digits, base, most := name[1:], 10, 7
	if len(digits) > 0 && (digits[0] == 'x' || digits[0] == 'X') {
		digits, base, most = digits[1:], 16, 6
	}
	v, err := strconv.ParseUint(digits, base, 32)
	if err != nil || len(digits) > most {
		return "", 0
	}
	if v == 0 || !utf8.ValidRune(rune(v)) {
		v = utf8.RuneError
	}
	return string(rune(v)), end + 1
}

func resolve(b []byte) string {
	var out strings.Builder
	for i := 0; i < len(b); {
		if r, n := decode(b[i:]); n > 0 {
			out.WriteString(r)
			i += n
			continue
		}
		out.WriteByte(b[i])
		i++
	}
	return out.String()
}

// inline flattens the inline content of a block. It does not recurse: emphasis can nest without limit.
func (c *converter) inline(root ast.Node) []Span {
	in := &inlines{c: c}
	for n := root.FirstChild(); n != nil; {
		if in.enter(n) && n.FirstChild() != nil {
			n = n.FirstChild()
			continue
		}
		for {
			in.leave(n)
			if next := n.NextSibling(); next != nil {
				n = next
				break
			}
			if n = n.Parent(); n == root {
				return in.spans
			}
		}
	}
	return in.spans
}

// enter handles a node and reports whether its children are still to be visited.
func (in *inlines) enter(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.Text:
		s := n.Segment
		if s.Padding > 0 {
			in.add(strings.Repeat(" ", s.Padding), s.Start, s.Start, 0, false)
		}
		l := in.c.line(s.Start, s.Stop)
		if n.IsRaw() {
			in.add(l.Text, l.Start, l.End, 0, false)
		} else {
			in.text(l.Start, l.End)
		}
		if (n.SoftLineBreak() || n.HardLineBreak()) && n.NextSibling() != nil {
			if i := bytes.IndexByte(in.c.src[l.End:], '\n'); i >= 0 {
				brk, mark := n.HardLineBreak(), " "
				if brk {
					mark = "\n"
				}
				in.add(mark, l.End+i, l.End+i+1, 0, brk)
			}
		}
		return false
	case *ast.CodeSpan:
		for t := n.FirstChild(); t != nil; t = t.NextSibling() {
			if t, ok := t.(*ast.Text); ok {
				in.raw(t.Segment, Code)
			}
		}
		return false
	case *ast.RawHTML:
		for i := range n.Segments.Len() {
			in.raw(n.Segments.At(i), 0)
		}
		return false
	case *ast.AutoLink:
		label := n.Label(in.c.src)
		start := max(n.Pos(), 0)
		if i := bytes.Index(in.c.src[start:], label); i >= 0 {
			start += i
		}
		in.links = append(in.links, openLink{&Link{Destination: string(n.URL(in.c.src))}, len(in.spans)})
		in.add(string(label), start, start+len(label), 0, false)
		in.links = in.links[:len(in.links)-1]
		return false
	case *ast.Emphasis:
		if n.Level > 1 {
			in.bold++
		} else {
			in.italic++
		}
	case *east.Strikethrough:
		in.strike++
	case *ast.Link:
		in.open(&Link{Destination: resolve(n.Destination), Title: resolve(n.Title)})
	case *ast.Image:
		in.open(&Link{Destination: resolve(n.Destination), Title: resolve(n.Title), Image: true})
	}
	return true
}

func (in *inlines) open(l *Link) { in.links = append(in.links, openLink{l, len(in.spans)}) }

func (in *inlines) leave(n ast.Node) {
	switch n := n.(type) {
	case *ast.Emphasis:
		if n.Level > 1 {
			in.bold--
		} else {
			in.italic--
		}
	case *east.Strikethrough:
		in.strike--
	case *ast.Link, *ast.Image:
		// A link without text shows its target.
		if l := in.links[len(in.links)-1]; l.spans == len(in.spans) {
			pos := max(n.Pos(), 0)
			in.add(cmp.Or(l.link.Destination, l.link.Title, "[]()"), pos, pos, 0, false)
		}
		in.links = in.links[:len(in.links)-1]
	}
}
