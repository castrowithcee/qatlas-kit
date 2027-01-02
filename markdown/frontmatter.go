package markdown

import (
	"bytes"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Entry is a name of a frontmatter block with the lines of its value, both as the source has them, without the
// colon, a block scalar indicator and the indent the lines share.
type Entry struct {
	Name  Line   // no text for a comment and for lines that go on behind one
	Value []Line // without line ends; the first may stand behind the name on its line
	// Folds says for each line of Value whether it goes on the text of the line before it, because YAML reads the line
	// break between them as a space; nil where none does.
	Folds []bool
	// Comment says that Value is a comment line of its own.
	Comment bool
}

var (
	frontmatterName      = regexp.MustCompile(`^["']?[\p{L}\p{N}_][^:]*:([ \t]|$)`)
	frontmatterIndicator = regexp.MustCompile(`^[|>][+\-0-9]*$`)
)

func isFence(line []byte) bool { return string(bytes.TrimRight(line, " \t\r\n")) == "---" }

// FrontmatterEnd returns the byte behind the closing line of what may be frontmatter at the start of src: a first
// line "---" and a later one within MaxFrontmatterBytes. It returns 0 without both. It does not read what lies
// between them; Parse decides whether that is frontmatter.
func FrontmatterEnd(src []byte) int {
	for at := 0; at < len(src); {
		end := len(src)
		if n := bytes.IndexByte(src[at:], '\n'); n >= 0 {
			end = at + n + 1
		}
		if end > MaxFrontmatterBytes {
			break
		}
		fence := isFence(src[at:end])
		if at == 0 && !fence {
			break
		}
		if at > 0 && fence {
			return end
		}
		at = end
	}
	return 0
}

// frontmatter is the block at the start of src, if it is frontmatter: fenced, with names and values. YAML that
// cannot be read still counts if its first line that says something looks like a name.
func frontmatter(src []byte) (Block, bool) {
	end := FrontmatterEnd(src)
	if end == 0 {
		return Block{}, false
	}
	c := newConverter(src[:end])
	b := Block{Kind: KindFrontmatter}
	c.place(&b, 0, len(c.starts)-1)
	b.Lines = c.sourceLines(0, len(c.starts))
	inner := b.Lines[1 : len(b.Lines)-1]
	var doc yaml.Node
	if err := yaml.Unmarshal(src[c.starts[1]:c.starts[len(c.starts)-1]], &doc); err != nil {
		for _, l := range inner {
			if t := strings.TrimSpace(l.Text); t != "" && t[0] != '#' {
				return b, frontmatterName.MatchString(t)
			}
		}
		return Block{}, false
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode || len(doc.Content[0].Content) == 0 {
		return Block{}, false
	}
	b.Entries = entries(inner, doc.Content[0])
	return b, true
}

// entries splits the lines by the names of the mapping; nil where its names do not stand on lines of their own.
func entries(lines []Line, m *yaml.Node) []Entry {
	if m.Style&yaml.FlowStyle != 0 {
		return nil
	}
	var names []Line
	var values []*yaml.Node
	var at []int
	for i := 0; i < len(m.Content); i += 2 {
		line, col := m.Content[i].Line-1, m.Content[i].Column-1
		if line < 0 || line >= len(lines) || len(at) > 0 && line <= at[len(at)-1] {
			return nil
		}
		l := lines[line]
		if col < 0 || col >= len(l.Text) || strings.TrimLeft(l.Text[:col], " ") != "" {
			return nil
		}
		n := nameLen(l.Text[col:])
		if n <= 0 {
			return nil
		}
		names = append(names, Line{Text: l.Text[col : col+n], Range: Range{l.Start + col, l.Start + col + n}})
		at = append(at, line)
		values = append(values, m.Content[i+1])
	}
	var out []Entry
	comment := func(l Line) {
		t := strings.TrimLeft(l.Text, " \t")
		if t != "" {
			out = append(out, Entry{Value: []Line{cutLine(l, len(l.Text)-len(t))}, Comment: true})
		}
	}
	for _, l := range lines[:at[0]] {
		comment(l)
	}
	for k, name := range names {
		next := len(lines)
		if k+1 < len(at) {
			next = at[k+1]
		}
		first := lines[at[k]]
		col := name.Start - first.Start
		isComment := func(l Line) bool {
			t := strings.TrimLeft(l.Text, " ")
			return strings.HasPrefix(t, "#") && len(l.Text)-len(t) <= col
		}
		rest := lines[at[k]+1 : next]
		indent := -1
		for _, l := range rest {
			if n := len(l.Text) - len(strings.TrimLeft(l.Text, " ")); n < len(l.Text) && !isComment(l) && (indent < 0 || n < indent) {
				indent = n
			}
		}
		e := Entry{Name: name}
		behind := col + len(name.Text) + 1 // behind the colon
		behind = min(behind+strings.IndexByte(first.Text[behind-1:], ':'), len(first.Text))
		t := strings.TrimLeft(first.Text[behind:], " \t")
		if t != "" && !frontmatterIndicator.MatchString(strings.TrimRight(t, " \t")) {
			e.Value = []Line{cutLine(first, len(first.Text)-len(t))}
		}
		folds := foldedLines(values[k], t, rest, col, indent)
		var blank []Line // kept only where the value goes on
		for i, l := range rest {
			switch {
			case strings.TrimSpace(l.Text) == "":
				blank = append(blank, cutLine(l, len(l.Text)))
			case isComment(l):
				out = append(out, e)
				e, blank = Entry{}, nil
				comment(l)
			default:
				e.Value = append(append(e.Value, blank...), cutLine(l, max(indent, 0)))
				blank = nil
				if folds[i] && len(e.Value) > 1 {
					e.Folds = append(e.Folds, make([]bool, len(e.Value)-len(e.Folds))...)
					e.Folds[len(e.Value)-1] = true
				}
			}
		}
		out = append(out, e)
	}
	// An empty continuation behind a comment says nothing.
	kept := out[:0]
	for _, e := range out {
		if e.Name.Text != "" || len(e.Value) > 0 {
			if e.Folds != nil {
				e.Folds = append(e.Folds, make([]bool, len(e.Value)-len(e.Folds))...)
			}
			kept = append(kept, e)
		}
	}
	return kept
}

// foldedLines says which lines below a name go on the line before them in the value: those of a folded block scalar
// and of a plain one. head is what stands behind the name, col the column of the name and indent what the lines share.
// A line next to a blank one or with more indent than the value keeps its break.
func foldedLines(value *yaml.Node, head string, lines []Line, col, indent int) []bool {
	folds := make([]bool, len(lines))
	const styles = yaml.FoldedStyle | yaml.LiteralStyle | yaml.SingleQuotedStyle | yaml.DoubleQuotedStyle
	style := value.Style & styles
	if value.Kind != yaml.ScalarNode || style != 0 && style != yaml.FoldedStyle {
		return folds
	}
	plain := style == 0
	started := false // the text of a plain value, or the indicator of a folded one, was found
	before := false  // the line before is text that can be gone on
	start := func(t string) {
		switch t = behindProperties(t); {
		case plain:
			started = t != "" && t[0] != '#'
			before = started
		case strings.HasPrefix(t, ">"):
			started, indent = true, -1
			t = strings.TrimLeft(t[1:], "+-")
			if t != "" && t[0] >= '1' && t[0] <= '9' {
				indent = col + int(t[0]-'0')
			}
		}
	}
	start(head)
	for i, l := range lines {
		t := strings.TrimLeft(l.Text, " ")
		if strings.TrimSpace(t) == "" {
			before = false
			continue
		}
		if !started {
			start(strings.TrimLeft(t, "\t"))
			continue
		}
		n := len(l.Text) - len(t)
		if indent < 0 {
			indent = max(n, col+1)
		}
		if plain && t[0] == '#' || !plain && n < indent {
			break // a comment behind the value
		}
		text := n == indent && t[0] != '\t'
		folds[i] = before && text
		before = text
	}
	return folds
}

// behindProperties is s without the anchor and the tag in front of a value.
func behindProperties(s string) string {
	for s != "" && (s[0] == '&' || s[0] == '!') {
		n := strings.IndexAny(s, " \t")
		if n < 0 {
			return ""
		}
		s = strings.TrimLeft(s[n:], " \t")
	}
	return s
}

func cutLine(l Line, n int) Line {
	return Line{Text: l.Text[n:], Range: Range{l.Start + n, l.End}}
}

// nameLen is the length of the name at the start of s, up to its colon, without blanks before that; -1 without one.
func nameLen(s string) int {
	from := 0
	if q := s[0]; q == '"' || q == '\'' {
		for from = 1; from < len(s); from++ {
			if s[from] == '\\' && q == '"' {
				from++
			} else if s[from] == q {
				if q == '\'' && from+1 < len(s) && s[from+1] == q {
					from++
					continue
				}
				from++
				break
			}
		}
	}
	for i := from; i < len(s); i++ {
		if s[i] == ':' && (i+1 == len(s) || s[i+1] == ' ' || s[i+1] == '\t') {
			return len(strings.TrimRight(s[:i], " \t"))
		}
	}
	return -1
}
