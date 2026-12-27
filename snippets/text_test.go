package snippets

import (
	"errors"
	"slices"
	"testing"
)

func TestText(t *testing.T) {
	const value = "it's \"5\" $(x) `y` \\ {{a}} {}\n\tend"
	v := Values{Named: map[string]string{"a": "A", "b": value}, List: []string{"no"}}
	for text, want := range map[string]string{
		"Don't change {{b}}":                "Don't change " + value,
		"\"{{b}}\" '{{b}}' `{{b}}`":         "\"" + value + "\" '" + value + "' `" + value + "`",
		"# {{a}}\n<<EOF ${{a}}\n{{a}}{{a}}": "# A\n<<EOF $A\nAA",
		"func f() {} {{.Name}} {{ a }}":     "func f() {} {{.Name}} {{ a }}",
		`\{{a}} C:\{} \\{{a}} \\\{{a}} \n`:  `{{a}} C:\{} \A \{{a}} \n`,
		"":                                  "",
	} {
		if got, err := Text(text, v); err != nil || got != want {
			t.Errorf("%q: got %q %v, want %q", text, got, err, want)
		}
	}
	if got := TextPlaceholders("{{b}} {} '{{a}}' {{b}} \\{{c}}"); !slices.Equal(got, []string{"b", "a"}) {
		t.Errorf("got %q", got)
	}
	if _, err := Text("{{c}}", v); !errors.Is(err, ErrMissing) {
		t.Errorf("missing: %v", err)
	}
	if _, err := Text("{{c}}", Values{Named: map[string]string{"c": "\x00"}}); !errors.Is(err, ErrNUL) {
		t.Errorf("NUL: %v", err)
	}
}
