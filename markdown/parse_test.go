package markdown

import (
	"reflect"
	"strings"
	"testing"
)

// check verifies what Parse promises about every result.
func check(t *testing.T, src string, blocks []Block) {
	t.Helper()
	line := func(pos int) int { return strings.Count(src[:pos], "\n") }
	blank := func(s string) bool { return strings.Trim(s, " \t\r\n") == "" }
	var walk func(blocks []Block, outer Range, depth int)
	spans := func(spans []Span, outer Range) {
		t.Helper()
		at := outer.Start
		for _, s := range spans {
			if s.Start < at || s.End < s.Start || s.End > outer.End || s.Text == "" {
				t.Fatalf("span %+v after %d in %v of %q", s, at, outer, src)
			}
			at = s.End
		}
	}
	walk = func(blocks []Block, outer Range, depth int) {
		t.Helper()
		if depth > 2*MaxDepth+1 {
			t.Fatalf("depth %d", depth)
		}
		at := outer.Start
		for _, b := range blocks {
			if b.Start < at || b.End <= b.Start || b.End > outer.End {
				t.Fatalf("block %d %v after %d in %v of %q", b.Kind, b.Range, at, outer, src)
			}
			if b.Start > 0 && src[b.Start-1] != '\n' || b.End < len(src) && src[b.End-1] != '\n' {
				t.Fatalf("block %v is not whole lines of %q", b.Range, src)
			}
			if b.FirstLine != line(b.Start) || b.LastLine != line(b.End-1) {
				t.Fatalf("block %v lines %d-%d of %q", b.Range, b.FirstLine, b.LastLine, src)
			}
			if depth == 0 && !blank(src[at:b.Start]) {
				t.Fatalf("left out %q of %q", src[at:b.Start], src)
			}
			at = b.End
			spans(b.Inline, b.Range)
			for _, l := range b.Lines {
				if l.Start < b.Start || l.End > b.End || l.Text != strings.Repeat(" ", l.Pad)+src[l.Start:l.End] {
					t.Fatalf("line %+v in %v of %q", l, b.Range, src)
				}
			}
			if b.Table != nil {
				for _, row := range b.Table.Rows {
					if len(row) != len(b.Table.Align) {
						t.Fatalf("row of %d cells for %d columns in %q", len(row), len(b.Table.Align), src)
					}
					for _, c := range row {
						spans(c.Inline, c.Range)
					}
				}
			}
			if b.Task != nil && src[b.Task.Offset] != '[' {
				t.Fatalf("task at %d of %q", b.Task.Offset, src)
			}
			walk(b.Children, b.Range, depth+1)
		}
		if depth == 0 && !blank(src[at:]) {
			t.Fatalf("left out %q of %q", src[at:], src)
		}
	}
	walk(blocks, Range{0, len(src)}, 0)
}

// visible collects everything a user interface could show.
func visible(blocks []Block) string {
	var out strings.Builder
	spans := func(spans []Span) {
		for _, s := range spans {
			out.WriteString(s.Text)
			if s.Link != nil {
				out.WriteString(" " + s.Link.Destination + " " + s.Link.Title + " ")
			}
		}
		out.WriteByte('\n')
	}
	for _, b := range blocks {
		out.WriteString(b.Info + "\n")
		spans(b.Inline)
		for _, l := range b.Lines {
			out.WriteString(l.Text + "\n")
		}
		if b.Table != nil {
			for _, row := range b.Table.Rows {
				for _, c := range row {
					spans(c.Inline)
				}
			}
		}
		out.WriteString(visible(b.Children))
	}
	return out.String()
}

func split(t *testing.T, src string) []Block {
	t.Helper()
	blocks := parse([]byte(src))
	check(t, src, blocks)
	return blocks
}

func kinds(blocks []Block) []Kind {
	var k []Kind
	for _, b := range blocks {
		k = append(k, b.Kind)
	}
	return k
}

func TestKindsAndLines(t *testing.T) {
	src := "Title\n=====\n\ntext\nmore\n\n- a\n\n> q\n\n```go\nx\n```\n***\n|a|\n|-|\n|1|\n\n<div>\n</div>\n\n[r]: /u\n"
	blocks := split(t, src)
	want := []Kind{KindHeading, KindParagraph, KindList, KindQuote, KindCode, KindRule, KindTable, KindText, KindText}
	if got := kinds(blocks); !reflect.DeepEqual(got, want) {
		t.Fatalf("kinds %v", got)
	}
	var lines [][2]int
	for _, b := range blocks {
		lines = append(lines, [2]int{b.FirstLine, b.LastLine})
	}
	if w := [][2]int{{0, 1}, {3, 4}, {6, 6}, {8, 8}, {10, 12}, {13, 13}, {14, 16}, {18, 19}, {21, 21}}; !reflect.DeepEqual(lines, w) {
		t.Fatalf("lines %v", lines)
	}
}

func TestInline(t *testing.T) {
	src := "a **b *c*** ~~d~~ `e` [f &amp; g](/u\\) \"t\") ![alt](i.png) \\* &#65; <http://x.y> <b>\\\nh\r\ni"
	blocks := split(t, src)
	type part struct {
		text, source string
		style        Style
		target       string
	}
	var got []part
	for _, s := range blocks[0].Inline {
		p := part{s.Text, src[s.Start:s.End], s.Style, ""}
		if s.Link != nil {
			p.target = s.Link.Destination
		}
		got = append(got, p)
	}
	want := []part{
		{"a ", "a ", 0, ""}, {"b ", "b ", Bold, ""}, {"c", "c", Bold | Italic, ""}, {" ", " ", 0, ""},
		{"d", "d", Strike, ""}, {" ", " ", 0, ""}, {"e", "e", Code, ""}, {" ", " ", 0, ""},
		{"f ", "f ", 0, "/u)"}, {"&", "&amp;", 0, "/u)"}, {" g", " g", 0, "/u)"}, {" ", " ", 0, ""},
		{"alt", "alt", 0, "i.png"}, {" ", " ", 0, ""}, {"*", "\\*", 0, ""}, {" ", " ", 0, ""},
		{"A", "&#65;", 0, ""}, {" ", " ", 0, ""}, {"http://x.y", "http://x.y", 0, "http://x.y"},
		{" ", " ", 0, ""}, {"<b>", "<b>", 0, ""}, {"\n", "\n", 0, ""}, {"h", "h", 0, ""},
		{" ", "\n", 0, ""}, {"i", "i", 0, ""},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("spans\n%q\nwant\n%q", got, want)
	}
}

func TestNestedLists(t *testing.T) {
	src := "> 3. [ ] a\n>    - [X] b\n>      - c\n> 4. d\n"
	list := split(t, src)[0].Children[0]
	if !list.Ordered || list.Number != 3 || !list.Tight || len(list.Children) != 2 {
		t.Fatalf("list %+v", list)
	}
	first := list.Children[0]
	if first.Task == nil || first.Task.Checked || first.Task.Offset != strings.Index(src, "[ ]") {
		t.Fatalf("task %+v", first.Task)
	}
	inner := first.Children[1].Children[0]
	if inner.Task == nil || !inner.Task.Checked || inner.Task.Offset != strings.Index(src, "[X]") {
		t.Fatalf("task %+v", inner.Task)
	}
	if got := inner.Children[1].Kind; got != KindList || inner.LastLine != 2 {
		t.Fatalf("inner %+v", inner)
	}
}

func TestTable(t *testing.T) {
	table := split(t, "a|b|c\n:-|:-:|-:\n1|\\||\n")[0].Table
	if table == nil || !reflect.DeepEqual(table.Align, []Align{AlignLeft, AlignCenter, AlignRight}) || len(table.Rows) != 2 {
		t.Fatalf("table %+v", table)
	}
	if got := table.Rows[1][1].Inline; len(got) != 1 || got[0].Text != "|" {
		t.Errorf("cell %+v", got)
	}
	if got := kinds(split(t, "|a|\n|-|\n|1|lost|\n")); !reflect.DeepEqual(got, []Kind{KindText}) {
		t.Errorf("a row with too many cells gives %v", got)
	}
}

func TestInfoAtTheEndOfTheText(t *testing.T) {
	for _, src := range []string{"```c", "- ~~~c", "~~~ c\n"} {
		b := Parse([]byte(src))[0]
		if len(b.Children) > 0 {
			b = b.Children[0].Children[0]
		}
		if b.Kind != KindCode || b.Info != "c" || b.Language != "c" {
			t.Errorf("%q: %+v", src, b)
		}
	}
}

func TestCode(t *testing.T) {
	b := split(t, "```go title\r\na\r\n\r\n")[0]
	if b.Language != "go" || b.Info != "go title" || len(b.Lines) != 2 || b.Lines[0].Text != "a" || b.LastLine != 2 {
		t.Errorf("unclosed fence %+v", b)
	}
	b = split(t, "- ```\n\ta\n")[0].Children[0].Children[0]
	if len(b.Lines) != 1 || b.Lines[0].Text != "  a" || b.Lines[0].Pad != 2 {
		t.Errorf("tab in a list %+v", b.Lines)
	}
}

func TestForeignText(t *testing.T) {
	src := "a\x00b\x1b[31m\u202e\xff\r\n\r\n# c\r\n"
	got := visible(split(t, src))
	for _, want := range []string{"a\x00b\x1b[31m\u202e\xff", "c"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is not in %q", want, got)
		}
	}
}

func TestEmpty(t *testing.T) {
	for _, src := range []string{"", "\n", " \t\r\n\n"} {
		if got := split(t, src); len(got) != 0 {
			t.Errorf("%q gives %+v", src, got)
		}
	}
}

// Every word of the text is visible somewhere.
func TestNothingIsLost(t *testing.T) {
	src := `# head #

para one<br>two
[ref][label] [short] <!-- inline --> ![](img) [](url "title") []()

[label]: http://label.example "Name"
[short]: http://short.example

> [deep]: http://deep.example
> <!-- comment -->
> quoted

- item
- [x] done

  [inside]: http://inside.example

<pre>

raw </pre> tail

| head | other |
|------|-------|
| cell |

| h |
|---|
| kept | extra |

~~~ info words
code
~~~
[^note]: footnote
`
	got := visible(split(t, src))
	for _, word := range strings.FieldsFunc(src, func(r rune) bool { return r < 'a' || r > 'z' }) {
		// "label" of a reference and "x" of a check box are syntax; both are checked elsewhere.
		if word != "x" && !strings.Contains(got, word) {
			t.Errorf("%q is missing in\n%s", word, got)
		}
	}
}

func TestLimits(t *testing.T) {
	deep := strings.Repeat(">", 100000) + " x\n" + strings.Repeat("- ", 100000) + "y\n"
	if got := visible(split(t, deep)); !strings.Contains(got, "x") || !strings.Contains(got, "y") {
		t.Error("deep nesting loses text")
	}
	huge := strings.Repeat("|", 2000) + "\n" + strings.Repeat("|-", 2000) + "\n" + strings.Repeat("a\n", 2000)
	for _, b := range split(t, huge) {
		if b.Kind == KindTable {
			t.Error("a table beyond MaxTableCells")
		}
	}
	big := "*a* " + strings.Repeat("[", MaxInlineBytes)
	if got := visible(split(t, big)); !strings.HasPrefix(strings.TrimSpace(got), "*a* [[") {
		t.Errorf("inline markup beyond MaxInlineBytes: %.20q", got)
	}
	long := strings.Repeat("word ", 1<<18)
	if got := split(t, long); len(got) != 1 || got[0].LastLine != 0 {
		t.Errorf("long line gives %d blocks", len(got))
	}
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{
		"", "# a\n\nb *c* **d**\n", "- [ ] a\n  - b\n\n1. c\n", "> > q\n> ```\n> x\n", "```\nopen", "a\n===\n",
		"|a|b|\n|-|-|\n|`\\||\n|1|2|3|\n", "[r]: /u 't'\n[r] ![i][r]\n", "<div>\nx\n</div>\n\n<!--\n",
		"a\r\nb  \r\nc\\\r\n", "\x00\xff\x1b\u202e", "- ```\n\ta\n", "[a]: b\n===\n", "[]() <a@b.c> &nbsp; &#0;\n",
		"* ```\n\n", "0\n\f", "λ <!-- λ -->\n[λ]: λ\n", strings.Repeat(">", 100) + strings.Repeat("[", 100), "-\n\n  a\n", "a\n|-\n-\n",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, src string) {
		blocks := parse([]byte(src)) // without the recovery, so that a panic shows
		check(t, src, blocks)
		if strings.Contains(src, "λ") && !strings.Contains(visible(blocks), "λ") {
			t.Errorf("content lost of %q", src)
		}
	})
}
