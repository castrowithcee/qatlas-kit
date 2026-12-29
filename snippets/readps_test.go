package snippets

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// powershells are the PowerShells this system has: Windows PowerShell 5.1 and PowerShell 7.
func powershells(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, exe := range []string{"powershell.exe", "pwsh"} {
		if path, err := exec.LookPath(exe); err == nil {
			out = append(out, path)
		}
	}
	if len(out) == 0 {
		t.Skip("no PowerShell on this system")
	}
	return out
}

var psHostile = []string{
	"'; PWNED; '", "\nPWNED\n", "\n'@\nPWNED\n", "\n\"@\nPWNED\n", "\u2019; PWNED; \u2019", "$(PWNED)", "\n#>\nPWNED\n",
	"\"; PWNED; \"", ")\nPWNED\n", "}\nPWNED\n", "'\nPWNED\n'", "a | PWNED",
}

// parsed writes each line whose parsed commands hold PWNED, without running any.
const parsed = `$lines = [IO.File]::ReadAllText($env:SNIPPETS_TEST) | ConvertFrom-Json
foreach ($s in $lines) {
  $t = $null; $e = $null
  $ast = [Management.Automation.Language.Parser]::ParseInput($s, [ref]$t, [ref]$e)
  if ($e.Count -eq 0) {
    'parsed'
    $bad = $ast.FindAll({ param($n) $n -is [Management.Automation.Language.CommandAst] -and
      $n.CommandElements[0].Extent.Text -like 'PWNED*' }, $true)
    if ($bad) { 'ran a value: ' + $s }
  }
}`

// TestRandomPowerShellKeepsValuesApart builds commands from pieces that PowerShell reads differently from place to
// place, and has its parser look for a value that became a command.
func TestRandomPowerShellKeepsValuesApart(t *testing.T) {
	const rounds = 12000
	exes := powershells(t)
	pieces := []string{
		"echo ", "a", "'", `"`, "`", "#", " #", " ", "\n", `\`, "`\n", "$", "$(", ")", "(", "${x", "}", "{", "{{v}}", " {{v}} ", "{{v}}", " {}", `"{{v}}"`, `'{{v}}'`, "\u201c${x}{{v}}`",
		"@'\n", "\n'@", "@\"\n", "\n\"@ ", "@", ";", "|", "<#", "#>", " <# it's #> ", " --% ", " --% a 'b\n", " # don't\n", "it's", "'b c'",
		`"b $(echo c)"`, "$x", "=", ",", "\u2019", "\u201c", "$x = @'\nit's\n'@\n", "[", "]", "-", "1", "&", ".", "$x = ", "@(", "@{", "%", "`{", " :a", ":b", " -n", "-n`'", "-a:",
		"{{script:it's}}", " {{script:$(PWNED)}} ", "{{script:\u2019\"`}}", `\{{script:a'}}`,
	}
	rng := rand.New(rand.NewPCG(1, 2))
	var lines []string
	for range rounds {
		var b strings.Builder
		for range 3 + rng.IntN(9) {
			b.WriteString(pieces[rng.IntN(len(pieces))])
		}
		value := psHostile[rng.IntN(len(psHostile))]
		need, err := Snippet{Command: b.String(), Shell: ShellPowerShell}.Needs()
		if err != nil || len(need.Names)+len(need.Scripts) == 0 {
			continue
		}
		v := Values{List: []string{value, "x"}, Named: map[string]string{"v": value}, Scripts: map[string]string{}}
		for _, at := range need.Scripts {
			v.Scripts[at] = value
		}
		line, _, err := LineFor(ShellPowerShell, b.String(), v)
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, line)
	}
	data, err := json.Marshal(lines)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "lines.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, exe := range exes {
		cmd := exec.Command(exe, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", parsed)
		cmd.Env = append(os.Environ(), "SNIPPETS_TEST="+path)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		if n := strings.Count(string(out), "parsed"); n < len(lines)/20 {
			t.Errorf("only %d of %d commands were parsed: %.500s", n, len(lines), out)
		}
		if _, bad, found := strings.Cut(string(out), "ran a value: "); found {
			t.Errorf("%s: a value became a command: %.500s", exe, bad)
		}
		t.Logf("%d of %d commands parsed", strings.Count(string(out), "parsed"), len(lines))
	}
}

// TestPowerShellOfSeveralLines runs both forms of a command that holds what the lines before a value may hold.
func TestPowerShellOfSeveralLines(t *testing.T) {
	exes := powershells(t)
	command := strings.Join([]string{
		"function show { [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes([string]$args[0])) }",
		"# don't lose the quote",
		"$a = 'two\nlines # no comment' # it's a comment",
		"<# it's\n \"a block #> $a = 1",
		"$x = @'\nit's \"\n '@ $(\n'@",
		"$x = @\"\nit's \" $(1 + 1)\n\"@",
		"$x = \"a `\" $(\"b's $(1 + (2))\") \"\"c\"",
		"if ($true) {\n  $x = @\\{} # it's empty\n}",
		"$x = 'it''s', \u2019a\u2018",
		"$x = 1 + `\n  2\n",
	}, "\n")
	v := Values{Named: map[string]string{}}
	var want []string
	for i, value := range append([]string{"it's", `say "hi"`, "a\nb", "-x"}, psHostile...) {
		name := fmt.Sprintf("v%d", i)
		v.Named[name] = value
		command += fmt.Sprintf([]string{"show {{%s}} # don't\n", "1..1 | ForEach-Object {\n  show {{%s}}\n}\n", "show $( {{%s}} )\n"}[i%3], name)
		want = append(want, base64.StdEncoding.EncodeToString([]byte(value)))
	}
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
			if got := strings.Fields(string(out)); err != nil || !slices.Equal(got, want) {
				t.Errorf("%s, %s: got %q %v\nwant %q", exe, form, got, err, want)
			}
		}
	}
}
