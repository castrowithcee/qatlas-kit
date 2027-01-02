package codelimits_test

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/codelimits"
	"github.com/castrowithcee/qatlas-kit/codemetrics"
)

// A Markdown file of 286 lines and 38,910 characters is reported.
func TestLongMarkdownIsReported(t *testing.T) {
	content := strings.Repeat("x\n", 285) + strings.Repeat("y", 38910-2*285)
	f, err := codemetrics.Measure("docs/architecture.md", []byte(content))
	must(t, err)
	if f.Lines != 286 || f.Chars != 38910 {
		t.Fatalf("%d lines, %d characters", f.Lines, f.Chars)
	}
	entries := load(t, open(t, "")).For(shop).Evaluate(f)
	const want = "- docs/architecture.md: 286 lines, 38,910 characters (limit 20,000)\n"
	if got := codelimits.Text(entries); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestTextKeepsOneLinePerEntry(t *testing.T) {
	entries := []codelimits.Entry{
		{Target: codelimits.Target{Path: "a\nb\x1b[31m\u2028\u202e.go"}, Lines: 1200, Chars: 5,
			Over: []codelimits.Excess{{Rule: codelimits.LinesCode, Value: 1200, Limit: 500}, {Rule: codelimits.CommentRatio, Value: 80, Limit: 50}}},
		{Target: codelimits.Target{Path: "c.go", Function: "f\r\n- forged"}, Lines: 75, Complexity: 1234,
			Over: []codelimits.Excess{{Rule: codelimits.FuncComplexity, Value: 1234, Limit: 15}}},
	}
	want := `- a\nb\x1b[31m\u2028\u202e.go: 1,200 lines, 5 characters, 80% comment lines (limits 500 lines, 50% comment lines)` + "\n" +
		`- c.go: f\r\n- forged: 75 lines, complexity 1,234 (limit 15)` + "\n"
	if got := codelimits.Text(entries); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if codelimits.Text(nil) != "" {
		t.Error("text without entries")
	}
}
