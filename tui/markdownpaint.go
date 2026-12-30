package tui

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/castrowithcee/qatlas-kit/markdown"
)

// markdownPainter draws cells in the styles of a drawing, with the opening sequence of each look made once.
type markdownPainter struct {
	styles Styles
	open   map[markdownLook]string
}

func newMarkdownPainter(styles Styles) *markdownPainter {
	return &markdownPainter{styles, map[markdownLook]string{}}
}

// style is the look of a cell. The levels of headings differ by their lines too, and what a style says without
// attributes stands in the marks of markdownForm.
func (p *markdownPainter) style(l markdownLook) lipgloss.Style {
	s := p.styles
	var st lipgloss.Style
	switch {
	case l.role >= markdownSyntax:
		return s.Style(syntaxStyle(TextRole(l.role - markdownSyntax)))
	case l.role > markdownTitle && l.role <= markdownTitle+6:
		colors := [...]ElementColor{ElementPlain, ElementPlain, ElementTurquoise, ElementViolet, ElementGreen, ElementOrange, ElementPlain}
		st = s.Element(colors[l.role-markdownTitle])
		if l.role == markdownTitle+1 {
			st = s.Style(StyleActive)
		}
		l.style |= markdown.Bold
	default:
		st = s.Style(map[markdownRole]TextStyle{markdownHead: StyleTitle, markdownLink: StyleInfo, markdownDim: StyleHint,
			markdownLine: StyleBorder, markdownQuoteBar: StyleBorderFocus, markdownBullet: StyleActive, markdownTicked: StyleOK}[l.role])
	}
	if !s.hyperlinks() {
		return st
	}
	if l.style&markdown.Code != 0 && l.role != markdownLink {
		st = s.Style(StyleSyntaxString)
	}
	if l.role == markdownLink {
		st = st.Underline(true)
	}
	if l.style&markdown.Bold != 0 {
		st = st.Bold(true)
	}
	if l.style&markdown.Italic != 0 {
		st = st.Italic(true)
	}
	if l.style&markdown.Strike != 0 {
		st = st.Strikethrough(true)
	}
	return st
}

// row draws cells. over names the style laid over a cell, StyleText for none.
func (p *markdownPainter) row(cells []markdownCell, over func(c *markdownCell) TextStyle) string {
	var b, part strings.Builder
	var was markdownLook
	wasOver := StyleText
	flush := func() {
		if part.Len() == 0 {
			return
		}
		open := ""
		if wasOver != StyleText {
			open = openingOf(p.styles.Style(wasOver))
		} else if known, ok := p.open[was]; ok {
			open = known
		} else {
			open = openingOf(p.style(was))
			p.open[was] = open
		}
		b.WriteString(open)
		b.WriteString(part.String())
		if open != "" {
			b.WriteString("\x1b[m")
		}
		part.Reset()
	}
	for i := range cells {
		c := &cells[i]
		if o := over(c); o != wasOver || c.look != was {
			flush()
			was, wasOver = c.look, o
		}
		part.WriteString(c.text)
	}
	flush()
	return b.String()
}
