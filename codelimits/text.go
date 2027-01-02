package codelimits

import (
	"strconv"
	"strings"
)

// Text lists the entries for copying, one line each, in English. Whatever in a path or function name is not
// printable, such as a line break or an escape code, is written out as Go writes it.
func Text(entries []Entry) string {
	var out strings.Builder
	for _, e := range entries {
		out.WriteString("- " + printable(e.Path) + ": ")
		var facts []string
		if e.Function != "" {
			out.WriteString(printable(e.Function) + ": ")
			facts = []string{count(e.Lines) + " lines", "complexity " + count(e.Complexity)}
		} else {
			facts = []string{count(e.Lines) + " lines", count(e.Chars) + " characters"}
			for _, o := range e.Over {
				switch o.Rule {
				case CommentRatio:
					facts = append(facts, count(o.Value)+"% comment lines")
				case CommentBlock:
					facts = append(facts, "comment block of "+count(o.Value)+" lines")
				}
			}
		}
		out.WriteString(strings.Join(facts, ", ") + " (" + limitText(e.Over) + ")\n")
	}
	return out.String()
}

// limitText names the limits that are passed, with their unit only where there are several.
func limitText(over []Excess) string {
	if len(over) == 1 {
		return "limit " + count(int(over[0].Limit))
	}
	parts := make([]string, len(over))
	for i, o := range over {
		n := count(int(o.Limit))
		switch o.Rule {
		case LinesCode, LinesTest, LinesMarkdown, LinesOther, FuncLines:
			parts[i] = n + " lines"
		case CharsCode, CharsTest, CharsMarkdown, CharsOther:
			parts[i] = n + " characters"
		case CommentRatio:
			parts[i] = n + "% comment lines"
		case CommentBlock:
			parts[i] = "comment block " + n + " lines"
		case FuncComplexity:
			parts[i] = "complexity " + n
		}
	}
	return "limits " + strings.Join(parts, ", ")
}

// count writes n with a comma between the thousands.
func count(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func printable(s string) string {
	var out strings.Builder
	for _, r := range s {
		if strconv.IsPrint(r) {
			out.WriteRune(r)
		} else {
			q := strconv.QuoteRune(r)
			out.WriteString(q[1 : len(q)-1])
		}
	}
	return out.String()
}
