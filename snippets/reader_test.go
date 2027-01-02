package snippets

import (
	"errors"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// shells are the shells that can be sh on some system, as far as this one has them.
func shells(t *testing.T) [][]string {
	t.Helper()
	out := [][]string{{needSh(t)}}
	for _, args := range [][]string{{"dash"}, {"bash", "--posix"}, {"busybox", "sh"}} {
		if path, err := exec.LookPath(args[0]); err == nil {
			out = append(out, append([]string{path}, args[1:]...))
		}
	}
	return out
}

// readBy returns what command gets for value in a line that shell reads: the value, or the text of its quotes where
// they are $' ' and shell does not know them.
func readBy(t *testing.T, shell []string, command, value string) string {
	t.Helper()
	line := shellOneLine(shellQuote, "", 0, strings.ContainsAny(command, lineBreaks))(value)
	if !strings.HasPrefix(line, "$'") {
		return value
	}
	out, err := exec.Command(shell[0], append(slices.Clone(shell[1:]), "-c", `printf %s $'\101'`)...).Output()
	if err != nil {
		t.Fatal(err)
	}
	if string(out) == "A" {
		return value
	}
	return strings.ReplaceAll(line, "'", "")
}

var hostile = []string{
	"$(touch PWNED)", "`touch PWNED`", "\ntouch PWNED\n", "'\ntouch PWNED\n'", "\"\ntouch PWNED\n\"", "\nEOF\ntouch PWNED\n",
	`\'; touch PWNED; '`, `"; touch PWNED; "`, "a[$(touch PWNED)]", ")\ntouch PWNED\n", "}\ntouch PWNED\n", "\n\"\ntouch PWNED\n#",
}

// place is a command with {{v}} at a place of its own, and what comes before and after the value in its output.
type place struct{ command, before, after string }

var shPlaces = []place{
	{"echo first\nprintf '%s' {{v}}\necho\necho last\n", "first\n", "\nlast\n"},
	{"# don't lose the quote\nprintf '%s' {{v}}", "", ""},
	{"echo a # it's here\nprintf '%s' {{v}} # and \"here\n", "a\n", ""},
	{"echo 'two\nlines # no comment'\nprintf '%s' {{v}}", "two\nlines # no comment\n", ""},
	{"echo a#b's c'\nprintf '%s' {{v}}", "a#bs c\n", ""},
	{"printf '%s' \\\n  {{v}} \\\n  | cat", "", ""},
	{"cat <<EOF\nit's \"$((1 + 2))\" $(echo 'x')\nEOF\nprintf '%s' {{v}}", "it's \"3\" x\n", ""},
	{"cat <<'EOF'\n$(it's `not run\\\nEOF\nprintf '%s' {{v}}", "$(it's `not run\\\n", ""},
	{"cat <<-\\EOF\n\t\"a\n\tEOF\nprintf '%s' {{v}}", "\"a\n", ""},
	{"cat <<A; cat <<\"B\"\n'a\nA\n'b\nB\nprintf '%s' {{v}}", "'a\n'b\n", ""},
	{"printf '%s' {{v}} - <<EOF\nbody\nEOF\n", "", "-"},
	{"cat <<EOF - ; printf '%s' {{v}}\nbody\nEOF\n", "body\n", ""},
	{"echo \"$(echo \"it's $(echo \"a) b\")\")\"\nprintf '%s' {{v}}", "it's a) b\n", ""},
	{"x=$(printf '%s.' {{v}})\nprintf '%s' \"$x\"", "", "."},
	{"echo \"${x:-a}\" ${x:-'b}'} $((2 * (1 + 1))) $# `echo 'c'`\nprintf '%s' {{v}}", "a b} 4 0 c\n", ""},
	{"for f in a b; do\n  case $f in\n    a) echo \"$f\" ;;\n    b) printf '%s' {{v}} ;;\n  esac\ndone\n", "a\n", ""},
	{"show() {\n  printf '%s' \"$1\"\n}\nshow {{v}}", "", ""},
	{"if [ -n x ]; then\n\tv={{v}}\n\tprintf '%s' \"$v\"\nfi", "", ""},
	{"printf '%s' \\${{v}}", "$", ""},
	{`printf '%s' \$\${{v}}$x`, "$$", ""},
	{`x=$$ y="$${{v}}"; printf '%s' "${y#"$x"}"`, "", ""},
	{`printf '%s' $#{{v}}`, "0", ""},
	{`printf '%s' "{{v}}"`, "", ""},
	{`printf '%s' '{{v}}'`, "", ""},
	{`printf '%s' "https://example.com/{{v}}/file"`, "https://example.com/", "/file"},
	{`printf '%s' 'https://example.com/{{v}}/file'`, "https://example.com/", "/file"},
	{"x=a\nprintf '%s' \"$x{{v}}$x\\\"${x}{{v}}\" | cut -c 2- | tail -c 0\nprintf '%s' \"$x'{{v}}'$x\"", "a'", "'a"},
	{"printf '%s' b'a \"$x `'\"\n{{v}}\n\"' $'", "ba \"$x `\n", "\n $"},
	{`x="{{v}}"; printf '%s' "$x"`, "", ""},
	{"x=$(printf '%s.' \"{{v}}\" | cat)\nprintf '%s' \"$x\"", "", "."},
	{"cat <<EOF - \"{{v}}\" 2>/dev/null; printf '%s' \"{{v}}\"\nit's \"\nEOF", "it's \"\n", ""},
	{`case "{{v}}" in '{{v}}') printf '%s' ''"{{v}}"'' ;; esac`, "", ""},
	{`show() { printf '%s' "$1{{v}}"; }; show 'a'`, "a", ""},
}

// TestCommandsOfSeveralLines runs both forms of ordinary commands with each value; the shells take turns.
func TestCommandsOfSeveralLines(t *testing.T) {
	all := shells(t)
	dir := t.TempDir()
	for i, p := range shPlaces {
		for j, value := range append([]string{"it's", `say "hi"`, "$HOME", "a\nb"}, hostile...) {
			if runtime.GOOS == "windows" && (i+j)%4 != 0 {
				continue // starting a shell is slow there
			}
			v := Values{Named: map[string]string{"v": value}}
			line, _, err := Line(p.command, v)
			if err != nil {
				t.Errorf("%q: %v", p.command, err)
				break
			}
			script, args, err := Script(p.command, v)
			if err != nil {
				t.Fatal(err)
			}
			calls := [][]string{{line}, append([]string{script, "sh"}, args...)}
			if runtime.GOOS == "windows" {
				calls = calls[:1] // an MSYS sh splits the arguments by its own rules
			}
			shell := all[(i+j)%len(all)]
			for k, call := range calls {
				got := value
				if k == 0 {
					got = readBy(t, shell, p.command, value)
				}
				cmd := exec.Command(shell[0], append(append(shell[1:len(shell):len(shell)], "-c"), call...)...)
				cmd.Dir = dir
				out, err := cmd.CombinedOutput()
				if want := p.before + got + p.after; err != nil || string(out) != want {
					t.Errorf("%v %q:\ngot  %q %v\nwant %q", shell, call[0], out, err, want)
				}
			}
		}
	}
	if left, _ := os.ReadDir(dir); len(left) > 0 {
		t.Errorf("a value was run as a command: %v", left)
	}
}

func TestUnsafePlacesAreRefused(t *testing.T) {
	for _, tc := range []struct {
		shell, command string
		want           error
	}{
		{ShellSh, "echo a # for {{v}}\n", ErrPosition},
		{ShellSh, "# {}\nls", ErrPosition},
		{ShellSh, "cat <<EOF\n{{v}}\nEOF\n", ErrPosition},
		{ShellSh, "cat <<'EOF'\n{{v}}\nEOF\n", ErrPosition},
		{ShellSh, "cat <<{{v}}\n", ErrPosition},
		{ShellSh, "cat <<EOF\nEO\\\nEOF\necho {{v}}\nEOF\n", ErrPosition},
		{ShellSh, "cat <<EOF\n$(echo\nEOF\n)\necho {{v}}\nEOF\n", ErrPosition},
		{ShellSh, "cat <<\"E$F\"\nx\nE$F\necho {{v}}", ErrPosition},
		{ShellSh, "cat <<EOF $(echo\n{{v}})\nx\nEOF\n", ErrPosition},
		{ShellSh, "echo $(( {{v}} + 1 ))", ErrPosition},
		{ShellSh, "(( {{v}} > 1 ))", ErrPosition},
		{ShellSh, "[[ {{v}} -gt 1 ]]", ErrPosition},
		{ShellSh, "[[ -n \"]]\" && {{v}} -gt 1 ]]", ErrPosition},
		{ShellSh, "a[{{v}}]=1", ErrPosition},
		{ShellSh, "x=({{v}})", ErrPosition},
		{ShellSh, "echo ${x:-{{v}}}", ErrPosition},
		{ShellSh, "echo ${{v}}", ErrPosition},
		{ShellSh, "echo $${{v}}", ErrPosition},
		{ShellSh, "echo a$$$${{v}}b", ErrPosition},
		{ShellSh, "echo $$${{v}}", ErrPosition},
		{ShellSh, "echo $${}", ErrPosition},
		{ShellSh, "echo $$\\\n{{v}}", ErrPosition},
		{ShellSh, "echo $${{script:a}}", ErrPosition},
		{ShellSh, "echo $'a\\\\' {{v}}", ErrPosition},
		{ShellSh, "x=$(case a in a) echo 'b';; esac)\necho {{v}}", ErrPosition},
		{ShellSh, "echo \"$(printf '%s' \"{{v}}\")\"", ErrQuoted},
		{ShellSh, "echo \"$(printf '%s' {{v}})\"", ErrQuoted},
		{ShellSh, "echo \"\n{}\"", ErrQuoted},
		{ShellSh, "echo 'a\"'\"\n'{}\"", ErrQuoted},
		{ShellSh, "echo \"`echo \"`{}\"", ErrQuoted},
		{ShellPowerShell, "echo a # for {{v}}\n", ErrPosition},
		{ShellPowerShell, "<#\n{{v}}\n#>", ErrPosition},
		{ShellPowerShell, "echo --% {{v}}", ErrPosition},
		{ShellPowerShell, "echo --% 'a\necho {{v}}", ErrPosition},
		{ShellPowerShell, "echo b#c\necho {{v}}", ErrPosition},
		{ShellPowerShell, "echo @{{v}}", ErrPosition},
		{ShellPowerShell, "$h = @{}", ErrPosition},
		{ShellPowerShell, "echo ${{v}}", ErrPosition},
		{ShellPowerShell, "echo a$(echo {{v}})", ErrPosition},
		{ShellPowerShell, "echo \"$(echo ')') '\" {{v}}", ErrPosition},
		{ShellPowerShell, "$x = @'\n{{v}}\n'@", ErrQuoted},
		{ShellPowerShell, "$x = @\"\n'@ {{v}}\n\"@", ErrQuoted},
		{ShellPowerShell, "echo \"$(echo \"{{v}}\")\"", ErrQuoted},
		{ShellPowerShell, "echo \"a\"\"{}\"", ErrQuoted},
	} {
		if _, _, err := PlaceholdersFor(tc.shell, tc.command); !errors.Is(err, tc.want) {
			t.Errorf("%s %q: %v, want %v", tc.shell, tc.command, err, tc.want)
		}
		if _, _, err := LineFor(tc.shell, tc.command, Values{Named: map[string]string{"v": ""}}); !errors.Is(err, tc.want) {
			t.Errorf("%s %q: line %v, want %v", tc.shell, tc.command, err, tc.want)
		}
	}
	// Without a placeholder a command stays as it is, whatever it holds.
	const odd = "cat <<\"E$F\" $'\\'' (( `\x01 \"$(case\n"
	if line, _, err := Line(odd, Values{}); err != nil || line != odd {
		t.Errorf("got %q %v", line, err)
	}
}

// TestListWhereArgumentsChange covers what gives "$@" another meaning before {} is reached.
func TestListWhereArgumentsChange(t *testing.T) {
	list := []string{"it's", "$(x)", "c d"}
	for _, command := range []string{
		"show() {\n  printf '%s\\0' {}\n}\nshow", "set -- x y\nprintf '%s\\0' {}", "set -- x y\nshift\nprintf '%s\\0' {}",
	} {
		s, l := both(t, command, Values{List: list})
		if runtime.GOOS == "windows" {
			s = list
		}
		var read []string
		for _, entry := range list {
			read = append(read, readBy(t, []string{needSh(t)}, command, entry))
		}
		if !slices.Equal(s, list) || !slices.Equal(l, read) {
			t.Errorf("%q: script %q line %q", command, s, l)
		}
	}
}

func TestMoreThanNineValues(t *testing.T) {
	v := Values{Named: map[string]string{}, List: []string{"x"}}
	command, want := `printf '%s\0'`, []string{}
	for _, n := range strings.Split("abcdefghijkl", "") {
		v.Named[n] = "value " + n
		command += " {{" + n + "}}"
		want = append(want, "value "+n)
	}
	if s, l := both(t, command+" {}", v); !slices.Equal(s, append(want, "x")) || !slices.Equal(l, append(want, "x")) {
		t.Errorf("script %q line %q", s, l)
	}
}

// TestRandomCommandsKeepValuesApart builds commands from pieces that shells read differently from place to place, and
// runs those the reader takes with values that would leave a file if a shell read them as code.
func TestRandomCommandsKeepValuesApart(t *testing.T) {
	const rounds = 3000
	pieces := []string{
		"echo ", "a", "'", `"`, "`", "#", " #", " ", "\n", `\`, "\\\n", "$", "$(", ")", "(", "${x:-", "}", "{{v}}", " {{v}} ", "{{v}}", "{}", `"{{v}}"`, `'{{v}}'`, `"$x{{v}} a"`,
		"cat <<EOF", "<<'EOF'", "<<-EOF", "EOF", "\nEOF\n", "\nEOF\n", "\t", ";", "case x in x) ", ";; esac", "$((", "))", "1",
		"|cat", ">f", "<", "$'", "x=", "&&", " # don't\n", "it's", "'b c'", `"b $(echo c)"`, "$x", "${x#", "$#", "\n{ ", "\n}\n", "-", "!", "[", "]", "$$", "a[", "]=1", "[[ ", " -eq 1 ]]",
		"{{script:it's}}", " {{script:$(touch PWNED)}} ", "{{script:]]\"`}}", `\{{script:a'}}`,
	}
	if runtime.GOOS == "windows" {
		t.Skip("starting a shell is too slow for this many calls")
	}
	all := shells(t)
	dir := t.TempDir()
	rng := rand.New(rand.NewPCG(1, 2))
	ran := 0
	for range rounds {
		var b strings.Builder
		for range 3 + rng.IntN(9) {
			b.WriteString(pieces[rng.IntN(len(pieces))])
		}
		command := b.String()
		need, err := Snippet{Command: command}.Needs()
		if err != nil || len(need.Names)+len(need.Scripts) == 0 {
			continue
		}
		ran++
		value := hostile[rng.IntN(len(hostile))]
		v := Values{List: []string{value, "x"}, Named: map[string]string{"v": value}, Scripts: map[string]string{}}
		for _, at := range need.Scripts {
			v.Scripts[at] = value
		}
		line, _, err := Line(command, v)
		if err != nil {
			t.Fatal(err)
		}
		script, args, err := Script(command, v)
		if err != nil {
			t.Fatal(err)
		}
		shell := all[rng.IntN(len(all))]
		for _, call := range [][]string{{line}, append([]string{script, "sh"}, args...)} {
			cmd := exec.Command(shell[0], append(append(shell[1:len(shell):len(shell)], "-c"), call...)...)
			cmd.Dir = dir
			_ = cmd.Run()
			if _, err := os.Stat(filepath.Join(dir, "PWNED")); err == nil {
				t.Fatalf("%v ran a value of %q:\n%s", shell, command, call[0])
			}
		}
	}
	t.Logf("%d commands", ran)
}
