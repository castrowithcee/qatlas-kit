package winname

import (
	"strings"
	"testing"
)

func TestProblem(t *testing.T) {
	for _, name := range []string{"a:b", "a/b", `a\b`, "a?", "a\tb", "a\xff", "a.", "a ", "con", "AUX.txt", "nul .c", "COM1", "lpt².x",
		"conin$", strings.Repeat("a", 256)} {
		if Problem(name) == "" {
			t.Errorf("%q is allowed", name)
		}
	}
	for _, name := range []string{"a", ".a", "a.b", "console", "com0", "com10", "größe", strings.Repeat("a", 255)} {
		if why := Problem(name); why != "" {
			t.Errorf("%q: %s", name, why)
		}
	}
}
