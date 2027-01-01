package markdown

import (
	"slices"
	"strings"
	"testing"
)

// frontOf writes the entries as name=value lines, "#" before a comment, and checks that each text is in the source
// where its range says.
func frontOf(t *testing.T, src string) (kinds []Kind, entries []string) {
	t.Helper()
	blocks := Parse([]byte(src))
	for _, b := range blocks {
		kinds = append(kinds, b.Kind)
	}
	if len(blocks) == 0 || blocks[0].Kind != KindFrontmatter {
		return kinds, nil
	}
	check := func(l Line) string {
		if src[l.Start:l.End] != l.Text {
			t.Errorf("%q: %q stands as %q in the source", src, l.Text, src[l.Start:l.End])
		}
		return l.Text
	}
	b := blocks[0]
	if b.Entries == nil {
		for _, l := range b.Lines {
			entries = append(entries, check(l))
		}
		return kinds, entries
	}
	for _, e := range b.Entries {
		var values []string
		for _, v := range e.Value {
			values = append(values, check(v))
		}
		name := check(e.Name)
		if e.Comment {
			name = "#"
		}
		entries = append(entries, name+"="+strings.Join(values, "|"))
	}
	return kinds, entries
}

func TestParseFrontmatter(t *testing.T) {
	for _, tt := range []struct {
		name, src string
		want      []string // nil: no frontmatter
	}{
		{"plain values", "---\ntitle: A thing\ndate: 2001-02-03\nflag: yes\nid: 0123\n---\n", []string{"title=A thing", "date=2001-02-03", "flag=yes", "id=0123"}},
		{"folded and literal", "---\na: >\n  one\n  two\nb: |-\n  x\n\n    y\nc: 1\n---\n", []string{"a=one|two", "b=x||  y", "c=1"}},
		{"lists and nested", "---\ntags:\n- a\n- b\nm:\n  k: v\n  l:\n    - 1\n---\n", []string{"tags=- a|- b", "m=k: v|l:|  - 1"}},
		{"empty value", "---\na:\nb: ''\n---\n", []string{"a=", "b=''"}},
		{"comments", "---\n# top\na: 1 # side\n# between\nb:\n  # in\n  - c\n---\n", []string{"#=# top", "a=1 # side", "#=# between", "b=# in|- c"}},
		{"comment inside a list", "---\nb:\n  - c\n# no\n  - d\n---\n", []string{"b=- c", "#=# no", "=- d"}},
		{"CRLF", "---\r\na: 1\r\nb: >\r\n  x\r\n---\r\ntext\r\n", []string{"a=1", "b=x"}},
		{"quoted names", "---\n\"a: b\": 1\n'it''s' : 2\n---\n", []string{`"a: b"=1`, "'it''s'=2"}},
		{"aliases stay", "---\na: &x [1, 1, 1]\nb: &y [*x, *x, *x]\nc: [*y, *y, *y]\n---\n", []string{"a=&x [1, 1, 1]", "b=&y [*x, *x, *x]", "c=[*y, *y, *y]"}},
		{"only frontmatter, no last newline", "---\na: 1\n---", []string{"a=1"}},
		{"broken YAML", "---\ntitle: a: b\n\t: [\n---\n", []string{"---", "title: a: b", "\t: [", "---"}},
		{"flow mapping", "---\n{a: 1, b: 2}\n---\n", []string{"---", "{a: 1, b: 2}", "---"}},
		{"empty", "---\n---\n", nil},
		{"only comments", "---\n# x\n---\n", nil},
		{"a list", "---\n- a\n---\n", nil},
		{"prose", "---\njust words\n---\n", nil},
		{"broken without names", "---\n[ open\n---\n", nil},
		{"no closing line", "---\na: 1\n", nil},
		{"not at the start", "\n---\na: 1\n---\n", nil},
		{"in the middle", "x\n\n---\na: 1\n---\n", nil},
		{"longer fence", "----\na: 1\n----\n", nil},
		{"too large", "---\na: " + strings.Repeat("x", MaxFrontmatterBytes) + "\n---\n", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			kinds, got := frontOf(t, tt.src)
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q (kinds %v)", got, tt.want, kinds)
			}
		})
	}
}

// What is not frontmatter, and a part from the middle of a text, is Markdown as before.
func TestParseFrontmatterLeavesTheRest(t *testing.T) {
	kinds, _ := frontOf(t, "---\na: 1\n---\n# H\n\n---\n\n    code\n")
	if want := []Kind{KindFrontmatter, KindHeading, KindRule, KindCode}; !slices.Equal(kinds, want) {
		t.Errorf("kinds %v, want %v", kinds, want)
	}
	part := ParsePart([]byte("---\na: 1\n---\n"))
	if len(part) != 2 || part[0].Kind != KindRule || part[1].Kind != KindHeading {
		t.Errorf("a part is %+v", part)
	}
	if kinds, _ := frontOf(t, "---\n---\n"); !slices.Equal(kinds, []Kind{KindRule, KindRule}) {
		t.Errorf("empty frontmatter is %v", kinds)
	}
	// Any bytes stay where they are and never crash.
	frontOf(t, "---\na: \x00\x1b[31m\xff\n b\rc: 1\n---\n")
	frontOf(t, "---\na: "+strings.Repeat("[", 60000)+"\n---\n")
}
