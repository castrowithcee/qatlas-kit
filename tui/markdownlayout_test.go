package tui

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/markdown"
)

func markdownDocOf(src string) *markdownDoc { return newMarkdownDoc(src, markdown.Parse([]byte(src))) }

// drawnMarkdown is every row of d in f, blanks at the ends cut.
func drawnMarkdown(d *markdownDoc, f markdownForm) string {
	var b strings.Builder
	for i := range d.pieces {
		for _, r := range d.layout(i, f).rows {
			line := ""
			for _, c := range r.cells {
				line += c.text
			}
			b.WriteString(strings.TrimRight(line, " ") + "\n")
		}
	}
	return b.String()
}

func TestMarkdownLayout(t *testing.T) {
	for _, tt := range []struct {
		name, src string
		width     int
		want      string
	}{
		{"nested lists", "- a\n  - b\n    - c\n      1. d\n         - e\n", 30, "• a\n  ◦ b\n    ▪ c\n      1. d\n         • e\n"},
		{"list in a list at once", "- - a\n", 20, "• ◦ a\n"},
		{"numbers line up", "9. a\n10. b\n    c\n", 20, " 9. a\n10. b c\n"},
		{"loose list", "- a\n\n- b\n\n  c\n", 20, "• a\n\n• b\n\n  c\n"},
		{"empty item", "- a\n-\n- b\n", 20, "• a\n•\n• b\n"},
		{"boxes", "- [ ] a\n- [X] b\n1. [x] c\n", 20, "[ ] a\n[x] b\n\n1. [x] c\n"},
		{"wrapped item", "- one two three\n", 9, "• one two\n  three\n"},
		{"quote", "> a\n>\n> > b\n> > cccccc dddd\n\nd", 16, "▌ a\n▌\n▌ ▌ b cccccc\n▌ ▌ dddd\n\nd\n"},
		{"deep quote with little room", "> > > a b c", 9, "▌ a b c\n"},
		{"open code block", "```\na\n\n  b", 20, "│ a\n│\n│   b\n"},
		{"empty code block", "```\n```", 20, "│\n"},
		{"code of a language", "~~~ go x=\"1\"\na\tb\n~~~", 20, "  go x=\"1\"\n│ a    b\n"},
		{"tab in an indented block", "\ta\n\t  b", 20, "│ a\n│   b\n"},
		{"rule", "a\n\n***\n", 5, "a\n\n─────\n"},
		{"hard break", "a\\\nb  \nc\nd", 20, "a\nb\nc d\n"},
		{"html block", "<div>\n&amp; *a*\n</div>\n", 20, "<div>\n&amp; *a*\n</div>\n"},
		{"html inside", "a <b>b</b> <!-- c -->", 40, "a <b>b</b> <!-- c -->\n"},
		{"image", "![a *b*](c) ![](d)", 40, "a b (c) d\n"},
		{"linked image", "[![a](b)](c)", 40, "a (b)\n"},
		{"unknown", "[^1] $x$ ==y==", 40, "[^1] $x$ ==y==\n"},
		{"empty heading", "#\n", 4, "\n━━━━\n"},
		{"heading over two rows", "### a b c d", 5, "a b c\nd\n─────\n"},
		{"table", "|a|b|c|\n|-|:-:|-:|\n|1|2|3|\n|long|long|long|\n||x|", 40,
			"a    │  b   │    c\n━━━━━┿━━━━━━┿━━━━━\n1    │  2   │    3\nlong │ long │ long\n     │  x   │\n"},
		{"table that wraps", "|a|b|\n|-|-|\n|one two|x|\n|c|four five six|", 16,
			"a       │ b\n━━━━━━━━┿━━━━━━━\none two │ x\n────────┼───────\nc       │ four\n        │ five\n        │ six\n"},
		{"table too narrow for columns", "|a|b|c|\n|-|-|-|\n|one two|x|y|\n|1|2|3|", 13,
			"a\nb\nc\n━━━━━━━━━━━━━\none two\nx\ny\n─────────────\n1\n2\n3\n"},
		{"wide letters", "世界世界世", 4, "世界\n世界\n世\n"},
		{"wide letters in one cell", "世a", 1, "?\na\n"},
		{"word wider than the row", "abcdef gh", 4, "abcd\nef\ngh\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := drawnMarkdown(markdownDocOf(tt.src), markdownForm{width: tt.width}); got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

// The drawing of a single block, as an editor asks for it, maps every cell to the source.
func TestMarkdownBlockKnowsItsSource(t *testing.T) {
	src := "x\n\n- [x] **bold** [Link](to) &amp; `c`\n  1. Two\n\n| a | b |\n|---|---|\n| c **d** | e |\n\n\tcode\n"
	at := func(sub string) int { return strings.Index(src, sub) }
	blocks := markdown.Parse([]byte(src))
	want := map[string]int{"[": at("[x]"), "b": at("bold"), "L": at("Link"), "&": at("&amp;"), "c": at("c`"), "T": at("Two")}
	d := newMarkdownDoc(src, blocks[1:2])
	seen := map[string]int{}
	for i := range d.pieces {
		for _, r := range d.layout(i, markdownForm{width: 60}).rows {
			for _, c := range r.cells {
				if _, ok := seen[c.text]; !ok {
					seen[c.text] = c.src
				}
				if c.src < blocks[1].Start || c.src > blocks[1].End {
					t.Errorf("%q names byte %d outside of the block", c.text, c.src)
				}
			}
		}
	}
	for text, off := range want {
		if seen[text] != off {
			t.Errorf("%q names byte %d, want %d", text, seen[text], off)
		}
	}
	for _, r := range newMarkdownDoc(src, blocks[2:3]).layout(1, markdownForm{width: 40}).rows {
		for _, c := range r.cells {
			if c.at >= 0 && src[c.src:c.src+1] != c.text {
				t.Errorf("cell %q names %q", c.text, src[c.src:c.src+1])
			}
		}
	}
	code := newMarkdownDoc(src, blocks[3:]).layout(0, markdownForm{width: 40}).rows[0]
	if c := code.cells[len(code.cells)-1]; c.text != "e" || c.src != len(src)-2 {
		t.Errorf("last cell of the code %+v", c)
	}
}

// A long line, a long plain paragraph and a long table row are drawn in pieces of bounded size, and nothing is lost.
func TestMarkdownLongTextStaysInBoundedPieces(t *testing.T) {
	for name, src := range map[string]string{
		"line of code":   "```\n" + strings.Repeat("abc ", 50000) + "\n```",
		"without blanks": "```\n" + strings.Repeat("a", 100000) + "\n```",
		"wide letters":   "<b>" + strings.Repeat("世", 50000),
		"accents":        "<div>" + strings.Repeat("e\u0301", 50000),
		"marks":          "<div>e" + strings.Repeat("\u0301", 50000),
		"paragraph":      strings.Repeat("word\n", 20000),
		"table row":      "|a|\n|-|\n|" + strings.Repeat("cell ", 20000) + "|",
	} {
		d := markdownDocOf(src)
		var all strings.Builder
		for i, p := range d.pieces {
			if p.n > 2*markdownPieceBytes {
				t.Errorf("%s: a piece of %d bytes", name, p.n)
			}
			if p.cont != (i > 0 && d.pieces[i-1].block == p.block && d.pieces[i-1].idx+boolInt(p.kind == markdownProse)*len(p.block.Inline) >= p.idx) {
				t.Errorf("%s: piece %d goes on: %v", name, i, p.cont)
			}
			for _, cells := range d.fields(i, markdownMarksNone) {
				for _, c := range cells {
					all.WriteString(c.text)
				}
			}
		}
		if name == "marks" {
			continue // drawn as escapes past the first ones
		}
		src = strings.NewReplacer("```\n", "", "\n```", "", "|a|\n|-|\n|", "a", "|", "", "\n", " ").Replace(src)
		if got, want := strings.TrimSpace(all.String()), strings.TrimSpace(src); got != want {
			t.Errorf("%s: %d bytes drawn of %d", name, len(got), len(want))
		}
	}
}

var (
	markdownWord   = regexp.MustCompile(`[A-Za-z]+`)
	markdownEntity = regexp.MustCompile(`&#?[A-Za-z0-9]+;`)
)

// checkMarkdown draws src in every kind of form and checks that no row is too wide, that every character of the text
// stands in a row and has a place in the source, and that no word of the source is gone.
func checkMarkdown(t *testing.T, src string, st map[string]Styles) {
	t.Helper()
	d := markdownDocOf(src)
	d.found = d.buildFind()
	drawn := d.found.text
	for i := range d.pieces {
		drawn += strings.ToLower(d.markerOf(i, markdownForm{})) + "\n"
	}
	for _, word := range markdownWord.FindAllString(markdownEntity.ReplaceAllString(src, "."), -1) {
		if !strings.Contains(drawn, strings.ToLower(word)) {
			t.Fatalf("%q of %q is not drawn: %q", word, src, drawn)
		}
	}
	for _, r := range src {
		if r > unicode.MaxASCII && unicode.IsLetter(r) && !strings.ContainsRune(drawn, unicode.ToLower(r)) {
			t.Fatalf("%q of %q is not drawn: %q", r, src, drawn)
		}
	}
	for look, s := range st {
		for _, w := range []int{1, 2, 3, 5, 9, 16, 33, 80} {
			f := markdownFormOf(s, w)
			p := newMarkdownPainter(s)
			for i := range d.pieces {
				rows := d.layout(i, f)
				in := make([]int, rows.count)
				for _, r := range rows.rows {
					if n := markdownWidth(r.cells); n > w {
						t.Fatalf("%s: a row of %d cells in %d: %q", look, n, w, src)
					}
					if out := p.row(r.cells, func(*markdownCell) TextStyle { return StyleText }); ansi.StringWidth(out) != markdownWidth(r.cells) {
						t.Fatalf("%s: %q takes %d cells, not %d, in %q", look, out, ansi.StringWidth(out), markdownWidth(r.cells), src)
					}
					for _, c := range r.cells {
						if c.at >= 0 {
							in[c.at]++
						}
						if c.src < 0 || c.src > len(src) {
							t.Fatalf("%s: byte %d of %q", look, c.src, src)
						}
					}
				}
				at := 0
				for _, cells := range d.fields(i, f.marks) {
					for _, c := range cells {
						if c.at < 0 {
							continue
						}
						if blank := c.text == "\n" || wrapClassOf(c.text) == wrapBlank; in[at] != 1 && (!blank || in[at] != 0) {
							t.Fatalf("%s: %q stands %d times in %d cells: %q", look, c.text, in[at], w, src)
						}
						at++
					}
				}
			}
		}
	}
}

func markdownLooks(t testing.TB) map[string]Styles {
	set, err := NewThemeSet([]Theme{DarkTheme("example dark")})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]Styles{}
	for name, p := range map[string]ColorProfile{"none": ProfileNone, "mono": ProfileMono, "colour": ProfileTrueColor} {
		charset := CharsetUnicode
		if p == ProfileNone {
			charset = CharsetASCII
		}
		out[name], _ = set.Resolve("example dark", p, charset, nil)
	}
	return out
}

func FuzzMarkdownLayout(f *testing.F) {
	for _, s := range []string{markdownSample, "", "\n", "a\x00b\xffc\u202ed", "# a\n\n> - 1. [x](y)\n", "| a | b |\n|--|--|\n| ~~c~~ |",
		"👩‍🌾🇩🇪e\u0301\u0301 \u0301x", "```\n\t\u0301x", strings.Repeat("> ", 20) + "deep", strings.Repeat("- ", 20) + "deep",
		"[a][B]\n\n[b]: c 'd'", "<!-- a", "&lt;&#0;&copy;", "```a&#10;b\nc",
		"100000. a\n1. b", "**a*b**c*d", "a\r\nb\rc", "\u200d\u200da", "[a](<b\u202ec> \"&#10;\")", "![](a 'b')", "```A"} {
		f.Add(s)
	}
	st := markdownLooks(f)
	f.Fuzz(func(t *testing.T, src string) { checkMarkdown(t, src, st) })
}

// Goldens fix the look of every element byte for byte. Run with -update to rewrite them.
func TestGoldenMarkdownView(t *testing.T) {
	variants := []struct {
		name, look string
		w          int
	}{
		{"narrow", "noneascii", 32}, {"wide", "noneascii", 100}, {"narrow.dark", "dark", 32}, {"wide.dark", "dark", 100},
		{"narrow.light", "light256", 32}, {"wide.light", "light256", 100}, {"narrow.16", "plain16", 32}, {"wide.16", "plain16", 100},
	}
	highlight := func(_, text string) [][]TextSpan {
		out := make([][]TextSpan, strings.Count(text, "\n")+1)
		for i, line := range strings.Split(text, "\n") {
			if at := strings.Index(line, "func"); at >= 0 {
				out[i] = append(out[i], TextSpan{Start: at, End: at + 4, Role: TextRoleKeyword})
			}
			if from, to := strings.IndexByte(line, '"'), strings.LastIndexByte(line, '"'); from < to {
				out[i] = append(out[i], TextSpan{Start: from, End: to + 1, Role: TextRoleString})
			}
		}
		return out
	}
	for _, c := range []struct {
		name, src string
		h         int
		act       func(*MarkdownView)
	}{
		{"headings", "# The garden *book* of a very long name\n\nText.\n\n## Beds\n\n### Roses\n\n#### Old roses\n\n##### Red\n\n###### Pale `x`\n", 24, nil},
		{"styles", "Some **bold**, *italic*, ***both***, ~~struck~~ and `code` in one paragraph.\\\nA [guide](docs/guide.md \"The guide\"), <https://example.org/a> and ![a rose](img/rose.png).\n", 12, nil},
		{"lists", "- roses need sun and a lot of water\n  - red\n    - dark red\n- ferns\n\n8. dig\n9. plant\n10. water\n\n* [ ] weed\n* [x] cut the hedge before the birds come\n", 20, nil},
		{"quote", "> Plant in autumn, when the soil is still warm.\n>\n> > And water well.\n>\n> - twice\n", 12, nil},
		{"code", "```go title=\"beds.go\"\nfunc main() {\n\tprintln(\"roses and ferns and moss\")\n}\n```\n\n    plain code\n", 14, nil},
		{"table", "| Plant | Height | Note |\n|:--|--:|:-:|\n| **Rose** | 120 cm | likes sun and [water](docs/water.md) |\n| Fern | 40 cm | shade |\n", 20, nil},
		{"text", "Before\n\n---\n\n<div class=\"bed\">\nroses &amp; ferns\n</div>\n\nA <kbd>key</kbd>.\n\n[ref]: https://example.org/ref\n", 14, nil},
		{"search", "# Rose\n\nA rose and a [rosebush](docs/rose.md).\n\n- rose\n", 10, func(v *MarkdownView) {
			v.typeQuery("rose")
			v.Update(keyOf("enter"))
			v.Act(ActionLogNextMatch)
		}},
		{"link", "A [rose](a.md) and a [fern](b.md).\n", 6, func(v *MarkdownView) {
			v.Act(ActionMarkdownNextLink)
			v.Act(ActionMarkdownNextLink)
		}},
	} {
		for _, vr := range variants {
			name := "markdownview." + c.name + "." + vr.name + ".golden"
			t.Run(name, func(t *testing.T) {
				v := newMarkdown(t, MarkdownViewSpec{Highlight: highlight}, i18n.English, c.src)
				v.View(looks(t)[vr.look], vr.w, c.h)
				if c.act != nil {
					c.act(v)
				}
				out, _ := v.View(looks(t)[vr.look], vr.w, c.h)
				checkGolden(t, name, out+"\n")
			})
		}
	}
	for name, spec := range map[string]MarkdownViewSpec{"unformatted": {}, "large": {MaxBytes: 5}} {
		for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
			file := fmt.Sprintf("markdownview.%s.%s.golden", name, lang)
			t.Run(file, func(t *testing.T) {
				out, _ := rawMarkdown(t, spec, lang, "# Rose\n\nA **rose**.\n").View(looks(t)["dark"], 90, 6)
				checkGolden(t, file, out+"\n")
			})
		}
	}
}

// What a drawing and a step cost depends on the rows in sight, not on the size of the text, also where the text is one
// long line, list or table.
func TestMarkdownViewCostsTheSameInALargeText(t *testing.T) {
	st := markdownLooks(t)["colour"]
	for name, text := range markdownBenchTexts {
		cost := func(size int) (step, draw float64) {
			v := newMarkdown(t, MarkdownViewSpec{MaxBytes: MarkdownMaxBytes}, i18n.English, text(size))
			v.typeQuery("moss")
			v.View(st, 80, 30)
			v.scrollTo(len(v.src) / 2)
			v.View(st, 80, 30)
			step = testing.AllocsPerRun(50, func() { v.Act("pagedown"); v.View(st, 80, 30) })
			return step, testing.AllocsPerRun(20, func() { v.View(st, 80, 30) })
		}
		smallStep, smallDraw := cost(50_000)
		largeStep, largeDraw := cost(500_000)
		if largeStep > 1.3*smallStep+50 || largeDraw > 1.3*smallDraw+50 {
			t.Errorf("%s: a page takes %.0f allocations and a drawing %.0f, in a tenth of the text %.0f and %.0f",
				name, largeStep, largeDraw, smallStep, smallDraw)
		}
	}
}

// markdownBenchTexts are texts of about n bytes.
var markdownBenchTexts = map[string]func(n int) string{
	"mixed": func(n int) string { return strings.Repeat(markdownSample+"\n\n", n/len(markdownSample)+1) },
	"list":  func(n int) string { return strings.Repeat("- a fern and some moss beside it\n", n/33) },
	"table": func(n int) string {
		return "| a | b |\n|---|---|\n" + strings.Repeat("| a fern and some moss | **water** |\n", n/36)
	},
	"code": func(n int) string { return "```\n" + strings.Repeat("fern := moss + 1\n", n/17) + "```\n" },
	"line": func(n int) string { return "<div>" + strings.Repeat("a fern and some moss ", n/21) },
}

func BenchmarkMarkdownView(b *testing.B) {
	st := markdownLooks(b)["colour"]
	for _, name := range slices.Sorted(maps.Keys(markdownBenchTexts)) {
		for _, size := range []int{100_000, 1_000_000, 8_000_000} {
			v := newMarkdown(b, MarkdownViewSpec{MaxBytes: MarkdownMaxBytes}, i18n.English, markdownBenchTexts[name](size))
			v.typeQuery("moss")
			v.View(st, 120, 40)
			b.Run(fmt.Sprintf("%s/%d", name, size), func(b *testing.B) {
				b.ReportAllocs()
				for i := range b.N {
					if v.Wheel(1); i%1000 == 0 {
						v.scrollTo(len(v.src) / 2)
					}
					v.View(st, 120, 40)
				}
			})
		}
	}
}
