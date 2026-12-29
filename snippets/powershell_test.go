package snippets

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

// psAwkward holds what a shell could mistake for code or for a switch.
var psAwkward = []string{
	"two words", `say "hi"`, "it's", "a;b", "$(Write-Output PWNED)", "$env:PATH", "back`tick", "line\nbreak",
	"-Recurse", "--flag", "", "{}", "{{x}}",
}

func decodeScript(t *testing.T, args []string) string {
	t.Helper()
	if len(args) != 5 || args[3] != "-EncodedCommand" {
		t.Fatalf("args = %q", args)
	}
	raw, err := base64.StdEncoding.DecodeString(args[4])
	if err != nil || len(raw)%2 != 0 {
		t.Fatal(err)
	}
	u := make([]uint16, len(raw)/2)
	for i := range u {
		u[i] = uint16(raw[2*i]) | uint16(raw[2*i+1])<<8
	}
	return string(utf16.Decode(u))
}

func TestPowerShellHoldsNoValue(t *testing.T) {
	v := Values{Named: map[string]string{"a": "SECRET-ONE"}, List: []string{"SECRET-TWO", "$(Write-Output PWNED)"}}
	args, env, err := PowerShell("Write-Output {{a}} {}", v)
	if err != nil {
		t.Fatal(err)
	}
	script := decodeScript(t, args)
	if strings.Contains(script+strings.Join(args, " "), "SECRET") || strings.Contains(script, "PWNED") {
		t.Errorf("a value reached the script: %s", script)
	}
	if !strings.HasSuffix(script, "Write-Output ${snippet_v0} @snippet_list") {
		t.Errorf("script = %s", script)
	}
	if len(env) != 1 || !strings.HasPrefix(env[0], PowerShellEnv+"=") || strings.Count(env[0], ",") != 2 {
		t.Errorf("env = %q", env)
	}
}

func TestPowerShellRefusals(t *testing.T) {
	if _, _, err := PowerShell("echo {{a}}", Values{}); !errors.Is(err, ErrMissing) {
		t.Errorf("missing: %v", err)
	}
	if _, _, err := PowerShell("echo {}", Values{List: []string{"a\x00b"}}); !errors.Is(err, ErrNUL) {
		t.Errorf("NUL: %v", err)
	}
	for _, c := range []string{`echo '{}'`, `echo "$(echo {{a}})"`, "echo \u2018{}\u2019", "echo \u201c{}\u201d", "echo \"`\" {}\""} {
		if _, _, err := PowerShell(c, Values{Named: map[string]string{"a": "x"}}); !errors.Is(err, ErrQuoted) {
			t.Errorf("%q: %v", c, err)
		}
	}
	if _, _, err := PlaceholdersFor("fish", "ls"); !errors.Is(err, ErrShell) {
		t.Errorf("shell: %v", err)
	}
}

func TestPowerShellEscapes(t *testing.T) {
	// \{} keeps the empty script block, a backtick keeps the next byte, a backslash elsewhere is a backslash.
	cases := map[string]string{
		`& \{} C:\dir\file`:    "& {} C:\\dir\\file",
		`\{{name}} {{name}}`:   "{{name}} 'v'",
		"echo `{} {}":          "echo `{} ",
		"echo '\\' {}":         "echo '\\' ",
		"echo \"`\"\" '' {}":   "echo \"`\"\" '' ",
		"echo \u2018\u2019 {}": "echo \u2018\u2019 ",
	}
	for command, want := range cases {
		got, _, err := LineFor(ShellPowerShell, command, Values{Named: map[string]string{"name": "v"}})
		if err != nil || got != want {
			t.Errorf("%q: got %q, %v, want %q", command, got, err, want)
		}
	}
}

func TestPowerShellLine(t *testing.T) {
	got, at, err := LineFor(ShellPowerShell, "f {{a}} {}", Values{Named: map[string]string{"a": "it's \u2019"}, List: []string{"x y", "-z"}})
	if want := "f 'it''s \u2019\u2019' 'x y' '-z'"; err != nil || got != want || at != strings.Index(want, "'x y'") {
		t.Errorf("got %q %d %v", got, at, err)
	}
	// sh stays as it was.
	got, _, _ = LineFor("", "f {{a}}", Values{Named: map[string]string{"a": "it's"}})
	if got != `f 'it'\''s'` {
		t.Errorf("sh line = %q", got)
	}
}

func TestShellKey(t *testing.T) {
	f := newFile(t, "version: 1\nsnippets:\n  - name: old\n    command: ls\n  - name: ps\n    command: Get-Date\n    shell: powershell\n")
	got, _, err := f.Load()
	if err != nil || len(got) != 2 || got[0].ShellOf() != ShellSh || got[1].ShellOf() != ShellPowerShell {
		t.Fatalf("got %+v %v", got, err)
	}
	if err := f.Apply(Add(Snippet{Name: "new", Command: "Get-Item {}", Shell: ShellPowerShell})); err != nil {
		t.Fatal(err)
	}
	out := read(t, f)
	if !strings.Contains(out, "shell: powershell") || strings.Count(out, "shell:") != 2 || !strings.HasPrefix(out, "version: 1") {
		t.Errorf("file = %s", out)
	}
	// A collection without the key is written without it, and the version stays.
	g := newFile(t, "version: 1\nsnippets:\n  - name: a\n    command: ls\n")
	if err := g.Apply(Add(Snippet{Name: "b", Command: "ls"})); err != nil || strings.Contains(read(t, g), "shell") {
		t.Errorf("sh wrote a key: %v %s", err, read(t, g))
	}
	bad := newFile(t, "snippets:\n  - name: a\n    command: ls\n    shell: fish\n")
	var fe *FormatError
	if _, _, err := bad.Load(); !errors.As(err, &fe) || fe.Line != 4 {
		t.Errorf("fish: %v", err)
	}
}

// TestPowerShellRuns runs the call in every PowerShell the system has: Windows PowerShell 5.1 and PowerShell 7.
func TestPowerShellRuns(t *testing.T) {
	found := 0
	for _, exe := range []string{"powershell.exe", "pwsh"} {
		path, err := exec.LookPath(exe)
		if err != nil {
			continue
		}
		found++
		t.Run(exe, func(t *testing.T) {
			v := Values{Named: map[string]string{"a": psAwkward[0], "b": psAwkward[2]}, List: psAwkward}
			args, env, err := PowerShell("function f { ConvertTo-Json -Compress -InputObject $args }; f {{a}} {{b}} {}", v)
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(path, args...)
			cmd.Env = append(os.Environ(), env...)
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			var got []string
			if err := json.Unmarshal(out, &got); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			if want := append([]string{psAwkward[0], psAwkward[2]}, psAwkward...); !slices.Equal(got, want) {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
	if found == 0 {
		t.Skip("no PowerShell on this system")
	}
}
