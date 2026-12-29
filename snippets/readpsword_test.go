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
		{"echo 2>&1 a:b{{v}} 2>&1c:b{{v}} a\u00a0b:c{{v}} :a\u00a0{{v}}", "echo 2>&1 a:bS 2>&1c:bS a\u00a0b:cS :a\u00a0S"},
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
		// A redirection and a blank beyond ASCII end a token too.
		`echo 2>&1:a{{v}}`, `echo >&1:a{{v}}`, `echo *>&1:a{{v}}`, `echo 1>&2:a{{v}}`, `echo a 2>&1:a{{v}}`, `2>&1:a{{v}}`, `echo 2>&1:a{}`, `echo 2>&1:a{{script:$x.ps1}}`,
		"echo 2>&1:a`'{{v}}", `echo 2>&1:a'b' {{v}}`, "echo 2>&1:a`' {{v}}",
		"echo a\u00a0:b{{v}}", "echo\u00a0:b{{v}}", "echo a\u00a0:b`'{{v}}", "echo a\u00a0:b'c' {{v}}", "echo a\u00a0:b`' {{v}}",
		"echo a\u0085:b{{v}}", "echo a\u1680:b{{v}}", "echo a\u180e:b{{v}}", "echo a\u2003:b{{v}}", "echo a\u2028:b{{v}}", "echo a\u202f:b{{v}}", "echo a\u205f:b{{v}}", "echo a\u3000:b{{v}}",
		"echo a\u00a0-n::b{{v}}", "echo 2>&1\u00a0:b{{v}}",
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
	for _, command := range []string{`echo 2>&1:a'{{v}}'`, `echo 2>&1:a"{{v}}"`, "echo a\u00a0:b'{{v}}'", "echo a\u00a0:b\"{{v}}\""} {
		if _, _, err := LineFor(ShellPowerShell, command, v); !errors.Is(err, ErrQuoted) {
			t.Errorf("%s: %v", command, err)
		}
	}
}

// TestPowerShellBacktickInWords fixes where a backtick keeps the next character as it is, and where it is text of a
// parameter, so that no placeholder may follow.
func TestPowerShellBacktickInWords(t *testing.T) {
	v := Values{Named: map[string]string{"v": "it's", "w": "W"}, List: []string{"a"}, Scripts: map[string]string{"s.ps1": "/s.ps1"}}
	for _, command := range []string{
		"echo -n`'{{v}}", "echo -n`' '{{v}}'", "echo -n`\"{{v}}", "echo -n`\" \"{{v}}\"", "echo -n`\u2019{{v}}", "echo -n`\u201c{{v}}",
		"echo \u2013n`'{{v}}", "echo \u2014n`'{{v}}", "echo \u2015n`'{{v}}", "echo -_`'{{v}}", "echo -?`'{{v}}", "echo -größe`'{{v}}", "-n`'{{v}}",
		"echo -n`'\necho {{v}}", "echo -n`' {}", "echo -n`' {{script:s.ps1}}", "echo {{w}} -n`' {{v}}", "echo $(echo -n`') {{v}}", "echo \"$(-n`\")\" {{v}}",
		// Other characters after the backtick, which would end the word.
		"echo -n`a {{v}}", "echo -n`; {{v}}", "echo -n`&{{v}}", "echo -n`|{{v}}", "echo -n`\n {{v}}", "echo -n` {{v}}", "echo -n`${{v}}",
		// Characters in the name.
		"echo -n-m`'{{v}}", "echo -n$x`'{{v}}", "echo -n]`'{{v}}", "echo -n=`'{{v}}", "echo -n/`'{{v}}", "echo -n>`'{{v}}",
		// The places where one begins.
		"echo a,-n`'{{v}}", "echo -a:-n`'{{v}}", "echo -a:-b:-n`'{{v}}", "echo 'a'-n`'{{v}}", "echo a,'b'-n`'{{v}}", "echo 'a'.b-n`'{{v}}",
		"echo {{w}}-n`'{{v}}", "echo (1)-n`'{{v}}", "echo $(1)-n`'{{v}}", "echo $x.a-n`'{{v}}", "echo $item.name-n`'{{v}}", "echo $env:tmp.a-n`'{{v}}", "echo $x[0]-n`'{{v}}", "echo $x::a-n`'{{v}}",
		"echo\u00a0-n`'{{v}}", "echo a\u3000-n`'{{v}}", "echo $x\u2003-n`'{{v}}", "echo 'a'\u0085-n`'{{v}}", "echo a\u180e-n`'{{v}}", "echo >-n`'{{v}}", "echo 2>&1-n`'{{v}}", "$x=-n`'{{v}}", "$x=-a:-n`'{{v}}", "$x=]-n`'{{v}}", "echo -a${x}-n`'{{v}}", "echo -a.'b'-n`'{{v}}", "@\\{a=-n`'{{v}}\n}", "echo @'\na\n'@-n`'{{v}}",
	} {
		if _, _, err := LineFor(ShellPowerShell, command, v); !errors.Is(err, ErrPosition) {
			t.Errorf("%s: %v", command, err)
		}
	}
	for _, tc := range []struct{ command, want string }{
		{"echo -n:`'{{v}} -n:a`'{{v}} -n.a`'{{v}}", "echo -n:`'S -n:a`'S -n.a`'S"},
		{"echo -n `\n  -m {{v}}", "echo -n `\n  -m S"},
		{"echo -n'a'`'{{v}} -n{{w}}`'{{v}}", "echo -n'a'`'S -n'W'`'S"},
		{"echo a-n`'{{v}} /a-n`'{{v}} a.b-n`'{{v}} a'b,c'-n`'{{v}} a`,-n`'{{v}}", "echo a-n`'S /a-n`'S a.b-n`'S a'b,c'-n`'S a`,-n`'S"},
		{"echo --n`'{{v}} --a-n`'{{v}} -1`'{{v}} -1-n`'{{v}} -`'{{v}}", "echo --n`'S --a-n`'S -1`'S -1-n`'S -`'S"},
		{"echo -n {{v}} \"-n`\"\" '-n`' {{v}}", "echo -n S \"-n`\"\" '-n`' S"},
		{"echo $x-n`'{} $item/a-n`'{} ${x}-n`'{} $env:a-n`'{}", "echo $x-n`'\"a\" $item/a-n`'\"a\" ${x}-n`'\"a\" $env:a-n`'\"a\""},
	} {
		want := strings.ReplaceAll(tc.want, "S", "'it''s'")
		if got, _, err := LineFor(ShellPowerShell, tc.command, v); err != nil || got != want {
			t.Errorf("%s:\ngot  %s %v\nwant %s", tc.command, got, err, want)
		}
	}
}

// TestPowerShellCallInParameters fixes the quotes around a variable of a call in a parameter such as -name, which its
// brace would end: V stands for the variable.
func TestPowerShellCallInParameters(t *testing.T) {
	v := Values{Named: map[string]string{"v": "1"}, Scripts: map[string]string{"s.ps1": "/s.ps1"}}
	for command, want := range map[string]string{
		`git log -n{{v}}`:             `git log -n"V"`,
		`x -n/{{v}}b -f{{v}}$x`:       `x -n/"V"b -f"V"$x`,
		"x \u2013n{{v}} \u2014n{{v}}": "x \u2013n\"V\" \u2014n\"V\"",
		`x -f{{script:s.ps1}}`:        `x -f"V"`,
		`x -n{{v}}"b" -n{{v}}c'b'`:    `x -n""V"b" -n"V"c'b'`,
		"x -n{{v}}\u201cb\u201d":      "x -n\"\"V\u201cb\u201d",
		`x -n:{{v}} -n'{{v}}'`:        `x -n:V -n"V"`,
		`x a{{v}} a-n{{v}} --n{{v}}`:  `x aV a-nV --nV`,
		`x {{v}} - {{v}} -1{{v}}`:     `x V - V -1V`,
	} {
		args, _, err := PowerShell(command, v)
		if err != nil {
			t.Errorf("%s: %v", command, err)
			continue
		}
		if script, call := decodeScript(t, args), strings.ReplaceAll(want, "V", "${snippet_v0}"); !strings.HasSuffix(script, "; "+call) {
			t.Errorf("%s:\ngot  %s\nwant %s", command, script, call)
		}
	}
}
