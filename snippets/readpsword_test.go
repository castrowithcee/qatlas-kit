package snippets

import (
	"errors"
	"strings"
	"testing"
)

// TestPowerShellWordsWithValue fixes the quotes a value gets in a word: S stands for the value in single quotes, D for
// the one in double quotes.
func TestPowerShellWordsWithValue(t *testing.T) {
	v := Values{Named: map[string]string{"v": "it's {0} $5", "w": "W"}, List: []string{`a"`, "b"}, Scripts: map[string]string{"$x.ps1": "/s.ps1"}}
	for _, tc := range []struct{ command, want string }{
		{`echo a{{v}}`, `echo aS`},
		{`echo a:b{{v}} C:{{v}} http://h/a:b{{v}} r/{{w}}:b{{v}}`, `echo a:bS C:S http://h/a:bS r/'W':bS`},
		{`echo -Name:{{v}} -Name:a{{v}} a,b:c{{v}} :1{{v}} ./:a{{v}}`, `echo -Name:S -Name:aS a,b:cS :1S ./:aS`},
		{`echo a"b"{{v}} "$x"{{v}} {{v}}$x $x,{{v}} a'$x'b{{v}}`, `echo a"b"S "$x"S S$x $x,S a'$x'bS`},
		{"echo a`$x{{v}} a$-{{v}} :a {{v}}; $x", "echo a`$xS a$-S :a S; $x"},
		{`$x.y={{v}}; $h[{{v}}]={{v}}; f({{v}}+$x)`, `$x.y=S; $h[S]=S; f(S+$x)`},
		{`echo $(echo {{v}}){{v}} {{script:$x.ps1}}`, `echo $(echo S)S '/s.ps1'`},
		{`echo $x{{v}} ${x}/{{v}} a{{v}}b$x a{{v}}$(1)`, `echo $xD ${x}/D aDb$x aD$(1)`},
		{`echo $env:a{{v}} $x/b:c{{v}} a"b $x"c{{v}}`, `echo $env:aD $x/b:cD a"b $x"cD`},
		{`echo a{{v}}c"b $x" -Name:$x/{{v}} a$${{v}}`, `echo aDc"b $x" -Name:$x/D a$$D`},
		{`echo $x/{} {{w}}`, "echo $x/\"a`\"\" \"b\" 'W'"},
	} {
		want := strings.NewReplacer("S", `'it''s {0} $5'`, "D", "\"it's {0} `$5\"").Replace(tc.want)
		if got, _, err := LineFor(ShellPowerShell, tc.command, v); err != nil || got != want {
			t.Errorf("%s:\ngot  %s %v\nwant %s", tc.command, got, err, want)
		}
	}
	for _, command := range []string{
		`echo :a{{v}}`, `:a{{v}}`, `echo a,:a{{v}}`, `echo :größe_1{}`, `echo $x.b:a{{v}}`, `echo $x::b:a{{v}}`, `echo $x[0]:a{{v}}`,
		`echo "a":a{{v}}`, `echo 'a'.b:a{{v}}`, `echo (1):a{{v}}`, `echo $(1):a{{v}}`, `echo {{w}}:a{{v}}`, `echo ]:a{{v}}`, `echo .{{w}}:a{{v}}`, `echo -Name::a{{v}}`, `echo -a:-b::a{{v}}`,
		`$h=@\{a=:a{{v}}}`, `echo :a{{script:$x.ps1}}`, `echo -Name:$x.b:a{{v}}`, `echo a 2>:a{{v}}`,
		// The quotes or the backtick after :a are text, so that the next ones begin and end elsewhere.
		`echo :a'b c' {{v}}`, `echo :a"b"{{v}}`, "echo :a`' {{v}}",
		// Two quotes side by side are one in the text.
		`echo {{w}}{{v}}`, `echo a{{v}}{}`, `echo $x{{w}}{{v}}`, `echo 'a'{{v}}`, `echo a'{{w}}'{{v}}`, `echo {{v}}'a'`,
		"echo {{v}}\u2018a\u2019", `echo a"$x"{{v}}`, `echo $x{{v}}"a"`,
	} {
		if _, _, err := LineFor(ShellPowerShell, command, v); !errors.Is(err, ErrPosition) {
			t.Errorf("%s: %v", command, err)
		}
	}
}
