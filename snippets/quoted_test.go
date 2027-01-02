package snippets

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// TestQuotesGiveTheSameValue fixes the line for a placeholder without quotes, in either kind and with text around it.
func TestQuotesGiveTheSameValue(t *testing.T) {
	v := Values{Named: map[string]string{"v": "it's $5", "w": `"`, "e": ""}, Scripts: map[string]string{"it's.sh": "/a b.sh"}}
	for _, tc := range []struct{ shell, command, want string }{
		{ShellSh, `echo {{v}}`, `echo 'it'\''s $5'`},
		{ShellSh, `echo '{{v}}'`, `echo 'it'\''s $5'`},
		{ShellSh, `echo "{{v}}"`, `echo 'it'\''s $5'`},
		{ShellSh, `echo 'a {{v}} b'`, `echo 'a it'\''s $5 b'`},
		{ShellSh, `echo "$x {{v}} b"`, `echo "$x "'it'\''s $5'" b"`},
		{ShellSh, `echo "{{w}}{{w}} {{e}}"`, `echo '"''"'" "''`},
		{ShellSh, `echo "" "\"{{w}}" ""`, `echo "" "\""'"' ""`},
		{ShellSh, `echo "\{{v}}" '\{{w}}'`, `echo "\{{v}}" '\"'`},
		{ShellSh, `sh "{{script:it's.sh}}" '{{script:it's.sh}} x'`, `sh '/a b.sh' '/a b.sh x'`},
		{ShellPowerShell, `echo {{v}}`, `echo 'it''s $5'`},
		{ShellPowerShell, `echo '{{v}}'`, `echo 'it''s $5'`},
		{ShellPowerShell, `echo "{{v}}"`, "echo \"it's `$5\""},
		{ShellPowerShell, `echo 'it''s {{v}}{{w}}'''`, `echo 'it''s it''s $5"'''`},
		{ShellPowerShell, `echo "$x {{w}}""C:\{{v}}"`, "echo \"$x `\"\"\"C:\\it's `$5\""},
		{ShellPowerShell, "echo \u2018{{v}}\u2019 \u201e{{w}}\u201d", "echo \u2018it''s $5\u2019 \u201e`\"\u201d"},
		{ShellPowerShell, "echo \"`{{v}} ${x}{{e}}\" '`{{w}}'", "echo \"`{{v}} ${x}\" '`\"'"},
		{ShellPowerShell, `& '{{script:it's.sh}}' "{{script:it's.sh}} x"`, `& '/a b.sh' "/a b.sh x"`},
	} {
		if got, _, err := LineFor(tc.shell, tc.command, v); err != nil || got != tc.want {
			t.Errorf("%s %s:\ngot  %s %v\nwant %s", tc.shell, tc.command, got, err, tc.want)
		}
	}
	script, _, err := Script(`echo {{v}} '{{v}}' "a {{v}} b" 'a {{v}}'`, v)
	if want := `snippet_v0=${1}; shift 1; echo "$snippet_v0" ''"$snippet_v0"'' "a ""$snippet_v0"" b" 'a '"$snippet_v0"''`; err != nil || script != want {
		t.Errorf("got  %s %v\nwant %s", script, err, want)
	}
	args, _, err := PowerShell("echo {{v}} \"a {{v}}\" 'it''s \u201c$x`\" {{v}}' 'as it''s'", v)
	if err != nil {
		t.Fatal(err)
	}
	if want := "echo ${snippet_v0} \"a ${snippet_v0}\" \"it's `\u201c`$x```\" ${snippet_v0}\" 'as it''s'"; !strings.HasSuffix(decodeScript(t, args), want) {
		t.Errorf("got  %s\nwant %s", decodeScript(t, args), want)
	}
}

// TestLineBreaksInValuesAreEscaped fixes the line for values with a line break, which is none in the line for sh.
func TestLineBreaksInValuesAreEscaped(t *testing.T) {
	v := Values{Named: map[string]string{"v": "a\n1b", "w": "Grüße!\t$x `y` \"z\" 'w' \\\r", "one": "it's\t!", "name": "a-1_b"}, List: []string{"c\nd-e_f", "g h", "\n"}}
	for _, tc := range []struct{ shell, command, want string }{
		{ShellSh, `echo {{v}}`, `echo $'a\0121b'`},
		{ShellSh, `echo "{{v}}"`, `echo $'a\0121b'`},
		{ShellSh, `echo "x {{v}} y"`, `echo "x "$'a\0121b'" y"`},
		{ShellSh, `echo '{{v}}'`, `echo ''$'a\0121b'''`},
		{ShellSh, `echo 'x {{v}} y'`, `echo 'x '$'a\0121b'' y'`},
		{ShellSh, "echo {{w}}\nls", `echo $'Gr\303\274\303\237e\041\011\044x\040\140y\140\040\042z\042\040\047w\047\040\134\015'` + "\nls"},
		{ShellSh, "echo {{one}} '{{one}}' \"{{one}}\" {{name}} '{{name}}' {}\nls", `echo $'it\047s\011\041' ''$'it\047s\011\041''' $'it\047s\011\041' 'a-1_b' 'a-1_b' $'c\012d-e_f' $'g\040h' $'\012'` + "\nls"},
		{ShellSh, `echo {{one}} {} '{{one}}'`, `echo 'it'\''s	!' $'c\012d-e_f' 'g h' $'\012' 'it'\''s	!'`},
		{ShellSh, `echo $#{{v}} $=~"{{v}}" $x{{v}} a={{v}}`, `echo $#''$'a\0121b' $=~''$'a\0121b' $x$'a\0121b' a=$'a\0121b'`},
		{ShellPowerShell, `echo {{v}} "{{v}}" '{{v}}' {}`, "echo 'a\n1b' \"a\n1b\" 'a\n1b' 'c\nd-e_f' 'g h' '\n'"},
	} {
		line, at, err := LineFor(tc.shell, tc.command, v)
		if err != nil || line != tc.want {
			t.Errorf("%s %s:\ngot  %s %v\nwant %s", tc.shell, tc.command, line, err, tc.want)
		}
		if tc.shell == ShellSh && strings.Contains(tc.command, ListMark) && !strings.HasPrefix(line[at:], `$'c`) {
			t.Errorf("%s: list at %d in %s", tc.command, at, line)
		}
	}
	sc := scriptWith("a.sh", "")
	sc.Args = "--x={{v}} {}"
	if line, err := sc.Line(ShellSh, Target{Path: "/a\nb.sh", OS: OSLinux}, v); err != nil || line != `sh $'\057a\012b\056sh' $'--x\075a\0121b' $'c\012d-e_f' 'g h' $'\012'` {
		t.Errorf("got %s %v", line, err)
	}
}

func TestUnsafeQuotesAreRefused(t *testing.T) {
	for _, tc := range []struct {
		shell, command string
		want           error
	}{
		{ShellSh, `echo "{}"`, ErrQuoted},
		{ShellSh, `echo 'a {}'`, ErrQuoted},
		{ShellSh, `echo "{{v}}`, ErrQuoted},
		{ShellSh, `echo 'a {{v}}`, ErrQuoted},
		{ShellSh, `echo "{{v}} ${x:-"a"}"`, ErrQuoted},
		{ShellSh, `echo $'{{v}}'`, ErrQuoted},
		{ShellSh, `echo $"{{v}}"`, ErrQuoted},
		{ShellSh, `echo $$'{{v}}'`, ErrQuoted},
		{ShellSh, `echo $$"{{v}}"`, ErrQuoted},
		{ShellSh, `echo $$'a\'b "{{v}}"'"`, ErrQuoted},
		{ShellSh, `echo $$'a\' "{{v}}"`, ErrQuoted},
		{ShellSh, `echo "${x:-{{v}}}"`, ErrQuoted},
		{ShellSh, `echo "$(( {{v}} ))"`, ErrQuoted},
		{ShellSh, `echo "${{v}}"`, ErrQuoted},
		{ShellSh, "echo \"`echo {{v}}`\"", ErrQuoted},
		{ShellSh, "echo `echo '{{v}}'`", ErrQuoted},
		{ShellSh, `echo ${x:-"{{v}}"}`, ErrPosition},
		{ShellSh, "echo \"$\\\n{{v}}\"", ErrPosition},
		{ShellSh, `echo a # "{{v}}"`, ErrPosition},
		{ShellSh, "cat <<EOF\n\"{{v}}\"\nEOF", ErrPosition},
		{ShellSh, "cat <<\"{{v}}\"\na\n{{v}}\n", ErrPosition},
		{ShellSh, "cat <<\"{{script:a\" b}}\"\na\n", ErrPosition},
		{ShellSh, "cat <<EOF \"\n{{v}}\"\nEOF", ErrQuoted},
		{ShellSh, "cat <<EOF '{{v}}\n'\nEOF", ErrQuoted},
		{ShellSh, `[[ "{{v}}" -gt 1 ]]`, ErrPosition},
		{ShellSh, `x=("{{v}}")`, ErrPosition},
		{ShellSh, `a["{{v}}"]=1`, ErrPosition},
		{ShellSh, `unset "a[{{v}}]"`, ErrPosition},
		{ShellSh, `unset 'a[{{v}}]'`, ErrPosition},
		{ShellSh, `unset a"[{{v}}]"`, ErrPosition},
		{ShellSh, `declare "a[b[1]+{{v}}]=1"`, ErrPosition},
		{ShellSh, `unset "{{w}}[{{v}}]"`, ErrPosition},
		{ShellSh, `echo "is $x[{{v}}]"`, ErrPosition},
		{ShellSh, `echo "$x["'{{v}}'"]"`, ErrPosition},
		{ShellPowerShell, `echo "{}"`, ErrQuoted},
		{ShellPowerShell, `echo "{{v}}`, ErrQuoted},
		{ShellPowerShell, `echo 'a'' {{v}}''`, ErrQuoted},
		{ShellPowerShell, `echo '{{v}}'"a"`, ErrQuoted},
		{ShellPowerShell, `echo :a'{{v}}'`, ErrQuoted},
		{ShellPowerShell, `echo :a"{{v}}"`, ErrQuoted},
		{ShellPowerShell, `echo :a'b c' '{{v}}'`, ErrQuoted},
		{ShellPowerShell, "echo $x::b:a`\" \"{{v}}\"", ErrQuoted},
		{ShellPowerShell, `echo a$x'{{v}}'`, ErrQuoted},
		{ShellPowerShell, `echo $x/'{{v}}'`, ErrQuoted},
		{ShellPowerShell, `echo a"$x b"c'{{v}}'`, ErrQuoted},
		{ShellPowerShell, `echo a'{{v}}'b$x`, ErrQuoted},
		{ShellPowerShell, `echo a'{{v}}'b"c $x"`, ErrQuoted},
		{ShellPowerShell, "echo \"a\u201c'{{v}}'", ErrQuoted},
		{ShellPowerShell, `echo "$({{v}})"`, ErrQuoted},
		{ShellPowerShell, `echo "$('{{v}}')"`, ErrQuoted},
		{ShellPowerShell, `echo "${{v}}"`, ErrQuoted},
		{ShellPowerShell, `echo "{{v}} $(echo ')')"`, ErrQuoted},
		{ShellPowerShell, `echo "$x{{v}}"`, ErrPosition},
		{ShellPowerShell, `echo "$env:{{v}}"`, ErrPosition},
		{ShellPowerShell, `echo "$größe{{v}}"`, ErrPosition},
		{ShellPowerShell, `echo "$${{v}}"`, ErrPosition},
		{ShellPowerShell, "echo \"`u{{v}}\"", ErrPosition},
		{ShellPowerShell, "echo \"`u{{{v}}}\"", ErrPosition},
		{ShellPowerShell, "echo \"`u{12{{v}}}\"", ErrPosition},
		{ShellPowerShell, `echo a$(echo "{{v}}")`, ErrPosition},
		{ShellPowerShell, "echo @'\n'{{v}}'\n'@", ErrQuoted},
	} {
		if _, _, err := PlaceholdersFor(tc.shell, tc.command); !errors.Is(err, tc.want) {
			t.Errorf("%s %q: %v, want %v", tc.shell, tc.command, err, tc.want)
		}
	}
	// What only looks like one of them is accepted.
	for _, tc := range []struct{ shell, command string }{
		{ShellSh, `jq ".items[{{v}}]" '.[{{v}}]'`},
		{ShellSh, `echo "$x[0] {{v}}" x="a[{{v}}]"`},
		{ShellSh, "cat <<EOF >\"{{v}}\"\na\nEOF"},
		{ShellSh, `echo $(cat "{{v}}")`},
		{ShellSh, `echo "$x{{v}}$x" "a$ {{v}}" "$(date) {{v}}"`},
		{ShellPowerShell, `echo "$env:HOME/{{v}}$x" "$x.{{v}}" "$(1){{v}}" "a$ {{v}}"`},
		{ShellPowerShell, "echo \"`u{41}{{v}}\""},
		{ShellPowerShell, `$env:V='{{v}}'; $x.y+='{{v}}'; $h['{{v}}'].a['b']='{{v}}'; f $x,'{{v}}' -Name:'{{v}}' '{{v}}'$x`},
	} {
		if _, _, err := PlaceholdersFor(tc.shell, tc.command); err != nil {
			t.Errorf("%s %q: %v", tc.shell, tc.command, err)
		}
	}
}

func TestCheckTypedRefusesHistory(t *testing.T) {
	for _, command := range []string{
		`echo "hi!{{v}}"`, `echo "hi!" "{{v}}"`, `echo hey!you '{{v}}'`, "echo !!\necho \"{{v}}\"", `echo "$!" "{{v}}"`, `ls !(a) "{{v}}"`,
		`echo "hi!" {{v}}`, "echo \"hi!\"\necho {{v}}", `echo hey!you {{v}}`, `cd !$:h {{v}}`, `ls [!a]* {{v}}`, `echo hi\\!a {{v}}`, `echo $!; echo {{v}}`,
		`echo "$(awk '!a[$0]++' b)" "{{v}}"`, `echo "$(echo '!a')" {{v}}`, "echo `echo '!a'` {{v}}", "echo a\n^a^b {{v}}", "echo 'a\n'^b {{v}}",
		// The value would stand in the line once more.
		`echo {{v}} !#:1:t`, `echo {{v}}!#`, `echo "{{v}}" "!!"`, "echo {{v}}\necho !$:t", "echo '{{v}}'\n ^a^b", `echo {{v}}^a^b`, `echo {{v}} [!!]`,
	} {
		if err := CheckTyped(ShellSh, command); !errors.Is(err, ErrHistory) || !strings.Contains(err.Error(), "{{v}}") {
			t.Errorf("%q: %v", command, err)
		}
		if _, _, err := Placeholders(command); err != nil {
			t.Errorf("%q: %v", command, err)
		}
	}
	for _, command := range []string{
		`if ! grep "{{v}}" a; then [ "$a" != "{{v}}" ]; fi`, `awk '!seen[$0]++' "{{v}}"`, `echo hi\! "\!{{v}}! a" "! {{v}}"`,
		"!\t\"{{v}}\"", `if ! [ {{v}} != a ]; then echo '!a' '^b'^c {{v}}; fi`, "awk '\n!a[$0]++' {{v}}", `echo hi! hi\! {{v}}`, `echo a^b "^a" {{v}}`,
		"echo \"{{v}}\"\necho \"Done!\" # Done!\n", "ls {{v}}/[!.]* '!!' $!; (echo !) >a!", `git log {{v}} HEAD^`,
	} {
		if err := CheckTyped(ShellSh, command); err != nil {
			t.Errorf("%q: %v", command, err)
		}
	}
	if err := CheckTyped(ShellPowerShell, `echo "hi!{{v}}"`); err != nil {
		t.Error(err)
	}
}

// TestPowerShellQuotesKeepValuesApart gives each value to a function in every kind of quotes, as a call and as a line.
func TestPowerShellQuotesKeepValuesApart(t *testing.T) {
	exes := powershells(t)
	values := slices.Concat(psAwkward, psHostile, []string{
		"`", "$", "$x", "``$(PWNED)", "{0}", "\u201c; PWNED; \u201d", "\u201e; PWNED", "\u2018; PWNED", "a[0].b:c", "'", `"`, "''", `\`, "!!",
	})
	places := []struct{ word, before, after string }{
		{"%s", "", ""},
		{"'%s'", "", ""},
		{`"%s"`, "", ""},
		{"\u2018%s\u2019", "", ""},
		{"\u201c%s\u201d", "", ""},
		{`"https://example.com/%s/file"`, "https://example.com/", "/file"},
		{`'https://example.com/%s/file'`, "https://example.com/", "/file"},
		{`"$x.%s$x[0]"`, "X.", "X[0]"},
		{`"${x}%s:"`, "X", ":"},
		{`"a""%s"""`, `a"`, `"`},
		{"\"`\"%s`$x\"", `"`, "$x"},
		{"'it''s $x `\" \u201c%s'''", "it's $x `\" \u201c", "'"},
		{`a'%s'b`, "a", "b"},
		{"\"\n%s\n\"", "\n", "\n"},
		{"'\n%s\n'", "\n", "\n"},
		{`$( "%s" )`, "", ""},
		{`a$x"%s"b$x`, "aX", "bX"},
		{`$( $y='%s';$y )`, "", ""},
		{`("$x"+(-join @('%s',$x)))`, "X", "X"},
		{`@{'%s'=1}.Keys[0]`, "", ""},
		{`a$x%s`, "aX", ""},
		{`$x/%s`, "X/", ""},
		{`a%sb$x`, "a", "bX"},
		{`a%sc"b $x"`, "a", "cb X"},
		{`a$(1)/%s/`, "a1/", "/"},
		{`a:b%s`, "a:b", ""},
		{`$x/a:b%s`, "X/a:b", ""},
		{`($x+%s)`, "X", ""},
		{`-n%s`, "-n", ""},
		{`-Name%s`, "-Name", ""},
		{`-n/%s`, "-n/", ""},
		{`-n=%s/b`, "-n=", "/b"},
		{"\u2013n%s", "\u2013n", ""},
		{`-n%s"b"`, "-n", "b"},
		{`-n%sc'b'`, "-n", "cb"},
		{`-n%s$x`, "-n", "X"},
		{`-n$x%s`, "-n$x", ""},
		{`(@('','') -join%s)`, "", ""},
	}
	// A command for Windows has a limited length.
	for some := range slices.Chunk(places, 4) {
		command := "function show { [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes([string]$args[0])) }\n$x = 'X'\n"
		v := Values{Named: map[string]string{}}
		var want []string
		for i, value := range values {
			name := fmt.Sprintf("v%d", i)
			v.Named[name] = value
			for _, p := range some {
				command += "show " + fmt.Sprintf(p.word, "{{"+name+"}}") + "\n"
				want = append(want, "."+base64.StdEncoding.EncodeToString([]byte(p.before+value+p.after)))
			}
		}
		command = strings.Replace(command, "{ [", "{ '.' + [", 1)
		line, _, err := LineFor(ShellPowerShell, command, v)
		if err != nil {
			t.Fatal(err)
		}
		for _, exe := range exes {
			for form, call := range map[string]struct {
				command string
				values  Values
			}{
				"call": {command, v}, "line": {"Invoke-Expression {{line}}", Values{Named: map[string]string{"line": line}}},
			} {
				args, env, err := PowerShell(call.command, call.values)
				if err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command(exe, args...)
				cmd.Env = append(os.Environ(), env...)
				out, err := cmd.CombinedOutput()
				got := strings.Fields(string(out))
				if err != nil || len(got) != len(want) {
					t.Fatalf("%s, %s, %q: %d of %d values, %v: %.1000s", exe, form, some[0].word, len(got), len(want), err, out)
				}
				for i := range want {
					if got[i] != want[i] {
						t.Errorf("%s, %s, %s with %q: got %q", exe, form, some[i%len(some)].word, values[i/len(some)], got[i])
					}
				}
			}
		}
	}
}
