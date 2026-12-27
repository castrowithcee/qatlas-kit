package snippets

import (
	"bytes"
	"errors"
	"strings"

	"go.yaml.in/yaml/v3"
)

const blockStyles = yaml.LiteralStyle | yaml.FoldedStyle

func walk(n *yaml.Node, visit func(*yaml.Node)) {
	visit(n)
	for _, c := range n.Content {
		walk(c, visit)
	}
}

// encode returns doc as text. A block whose text would not come back the same gets double quotes instead.
func encode(doc *yaml.Node) ([]byte, error) {
	walk(doc, func(n *yaml.Node) {
		if n.Kind == yaml.ScalarNode && n.Style&blockStyles != 0 && !blockFits(n) {
			n.Style = yaml.DoubleQuotedStyle
		}
	})
	return emit(doc)
}

func blockFits(n *yaml.Node) bool {
	block := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: n.Value, Style: n.Style & blockStyles}
	data, err := emit(&yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "text"}, block,
	}})
	var back map[string]string
	return err == nil && yaml.Unmarshal(data, &back) == nil && back["text"] == n.Value
}

// emit writes doc. The library writes a character above U+FFFF as an escape, and a block with a space at the end of a
// line in double quotes on a single line, where nobody can read or compare it. So these characters travel as
// characters of the private use area that doc does not hold, and are put back afterwards.
func emit(doc *yaml.Node) ([]byte, error) {
	used := map[rune]bool{}
	walk(doc, func(n *yaml.Node) {
		for _, r := range n.Value + n.HeadComment + n.LineComment + n.FootComment {
			used[r] = true
		}
	})
	const first, last = '\ue000', '\uf8ff'
	free, standIn, back := first, map[rune]rune{}, []string{}
	replace := func(r rune) rune {
		if standIn[r] == 0 {
			for used[free] {
				free++
			}
			if free > last {
				return r
			}
			standIn[r], back = free, append(back, string(free), string(r))
			free++
		}
		return standIn[r]
	}
	kept := map[*yaml.Node]string{}
	walk(doc, func(n *yaml.Node) {
		if n.Kind != yaml.ScalarNode || strings.HasPrefix(n.Value, "\ufeff") {
			return // after a byte order mark at its start the library escapes a whole text, the stand-ins too
		}
		text := strings.Map(func(r rune) rune {
			if r > '\uffff' {
				return replace(r)
			}
			return r
		}, n.Value)
		if n.Style&blockStyles != 0 {
			lines := strings.Split(text, "\n")
			for i, line := range lines {
				if before, found := strings.CutSuffix(line, " "); found {
					lines[i] = before + string(replace(' '))
				}
			}
			text = strings.Join(lines, "\n")
		}
		if text != n.Value {
			kept[n], n.Value = n.Value, text
		}
	})
	defer func() {
		for n, text := range kept {
			n.Value = text
		}
	}()
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := errors.Join(enc.Encode(doc), enc.Close()); err != nil {
		return nil, err
	}
	return []byte(strings.NewReplacer(back...).Replace(out.String())), nil
}
