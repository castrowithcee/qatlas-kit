package snippets

import (
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func scriptWith(at, text string) StoredScript {
	return StoredScript{Path: at, File: "/s/scripts/" + at, first: firstLine([]byte(text))}
}

func TestInterpreter(t *testing.T) {
	const long = "#!/bin/sh "
	for _, tc := range []struct {
		at, text, system string
		want             []string // nil for none
	}{
		{"a.sh", "echo", OSLinux, []string{"sh"}},
		{"a.SH", "echo", OSWindows, []string{"sh"}},
		{"a.bash", "echo", OSMacOS, []string{"bash"}},
		{"a.ps1", "echo", OSLinux, []string{"pwsh"}},
		{"a.ps1", "echo", OSWindows, []string{"powershell.exe"}},
		{"a", "echo", OSLinux, nil},
		{"a.py", "print()", OSLinux, nil},
		{"a.bat", "echo", OSWindows, nil},
		{"a.sh", "#!/usr/bin/env python3\nprint()", OSLinux, []string{"/usr/bin/env", "python3"}},
		{"a", "\ufeff#! /bin/bash -e\r\necho", OSLinux, []string{"/bin/bash", "-e"}},
		{"a", "#!/bin/bash -e", OSMacOS, []string{"/bin/bash", "-e"}},
		{"a", "#!/bin/bash\t -e -u \n", OSLinux, []string{"/bin/bash", "-e -u"}},
		{"a", "#!/bin/bash\t -e  -u \n", OSMacOS, []string{"/bin/bash", "-e", "-u"}},
		{"a", "#!/usr/bin/env -S python3 -u\n", OSLinux, []string{"/usr/bin/env", "-S python3 -u"}},
		{"a", "#!/bin/$(touch PWNED);x '\"\n", OSLinux, []string{"/bin/$(touch", "PWNED);x '\""}},
		// On Windows the ending counts.
		{"a.ps1", "#!/usr/bin/env pwsh\n", OSWindows, []string{"powershell.exe"}},
		{"a.sh", "#!/usr/bin/env python3\n", OSWindows, []string{"sh"}},
		{"a", "#!/bin/sh\n", OSWindows, nil},
		{"a[1].ps1", "", OSWindows, nil},
		{"a[1].ps1", "", OSLinux, []string{"pwsh"}},
		// PowerShell gets the arguments of the call instead.
		{"a.ps1", "#!/usr/bin/env -S pwsh -NoProfile -File\n", OSLinux, []string{"/usr/bin/env", "pwsh"}},
		{"a.ps1", "#!/opt/pwsh -File\n", OSMacOS, []string{"/opt/pwsh"}},
		{"a", "#!/usr/bin/env pwsh\n", OSLinux, nil},
		// A first line that cannot be used is not passed over for the ending.
		{"a.sh", "#!\necho", OSLinux, nil},
		{"a.sh", "#!bash\n", OSLinux, nil},
		{"a.sh", "#!-x\n", OSLinux, nil},
		{"a.sh", "#!/bin/sh\x1b[2J\n", OSLinux, nil},
		{"a.sh", "#!/bin/sh a\tb\n", OSLinux, nil},
		{"a.sh", "#!/bin/sh \xff\n", OSLinux, nil},
		{"a.sh", "#!/bin/sh\rx\n", OSLinux, nil},
		{"a.sh", long + strings.Repeat("a", maxFirstLine-len(long)), OSLinux, []string{"/bin/sh", strings.Repeat("a", maxFirstLine-len(long))}},
		{"a.sh", long + strings.Repeat("a", maxFirstLine+1-len(long)), OSLinux, nil},
		{"a.sh", " #!/bin/bash\n", OSLinux, []string{"sh"}},
	} {
		sc := scriptWith(tc.at, tc.text)
		got, err := sc.Interpreter(tc.system)
		if !slices.Equal(got, tc.want) || (err == nil) != (tc.want != nil) || err != nil && !errors.Is(err, ErrNoInterpreter) {
			t.Errorf("%s %q on %s: got %q %v, want %q", tc.at, tc.text, tc.system, got, err, tc.want)
		}
		if tc.want == nil {
			target := Target{Path: "/x/" + tc.at, OS: tc.system}
			_, errCall := sc.Call(target, Values{})
			_, errLine := sc.Line(ShellSh, target, Values{})
			if !errors.Is(errCall, ErrNoInterpreter) || !errors.Is(errLine, ErrNoInterpreter) {
				t.Errorf("%s %q: call %v, line %v", tc.at, tc.text, errCall, errLine)
			}
		}
	}
	if _, err := scriptWith("a.sh", "").Interpreter("beos"); err == nil {
		t.Error("unknown system")
	}
}

func TestSplitArgs(t *testing.T) {
	v := Values{Named: map[string]string{"a": "x 'y' \"z", "b": ""}, List: []string{"1 2", "-3"}}
	for args, want := range map[string][]string{
		"":                          nil,
		"  ":                        nil,
		"a  b ":                     {"a", "b"},
		"{{a}} {{b}}":               {v.Named["a"], ""},
		"--name={{a}}{{b}}. {}":     {"--name=" + v.Named["a"] + ".", "1 2", "-3"},
		`'a b' "it's" '' "{{a}} c"`: {"a b", "it's", "", v.Named["a"] + " c"},
		`C:\dir\ $x "{}" \{{b}}`:    {`C:\dir\`, "$x", "{}", `\`},
		`pre'a b'"c d"`:             {"prea bc d"},
		"{{a b}} {{.x}}":            {"{{a", "b}}", "{{.x}}"},
	} {
		sc := scriptWith("a.sh", "")
		sc.Args = args
		c, err := sc.Call(Target{Path: "/x", OS: OSLinux}, v)
		if err != nil || c.Program != "sh" || !slices.Equal(c.Args, append([]string{"/x"}, want...)) {
			t.Errorf("%q: got %q %v, want %q", args, c, err, want)
		}
	}
	for _, args := range []string{"it's", `"a`, "a{}", "{}b", "{}{}", "{{script:x}}", "'{{script:x}}'"} {
		if _, err := splitArgs(args); err == nil {
			t.Errorf("%q: accepted", args)
		}
	}
	sc := scriptWith("a.sh", "")
	sc.Args = "{{a}}"
	for want, v := range map[error]Values{ErrMissing: {}, ErrNUL: {Named: map[string]string{"a": "\x00"}}} {
		if _, err := sc.Call(Target{Path: "/x", OS: OSLinux}, v); !errors.Is(err, want) {
			t.Errorf("got %v, want %v", err, want)
		}
	}
}

func TestCallForAnotherComputer(t *testing.T) {
	sc := scriptWith("a.ps1", "#!/usr/bin/env pwsh\n")
	sc.Args = "-Name {{n}} -x-y"
	v := Values{Named: map[string]string{"n": "it's"}}
	for _, tc := range []struct {
		shell string
		at    Target
		want  string
	}{
		{ShellPowerShell, Target{Path: `C:\a b\x.ps1`, OS: OSWindows}, `& 'C:\a b\x.ps1' -Name 'it''s' '-x-y'`},
		{ShellPowerShell, Target{Path: "-x.ps1", OS: OSLinux}, `& './-x.ps1' -Name 'it''s' '-x-y'`},
		{ShellSh, Target{Path: "/x.ps1", OS: OSLinux}, `/usr/bin/env pwsh -NoLogo -NoProfile -Command '& '\''/x.ps1'\'' -Name '\''it'\'''\''s'\'' '\''-x-y'\'''`},
	} {
		if line, err := sc.Line(tc.shell, tc.at, v); err != nil || line != tc.want {
			t.Errorf("got  %s %v\nwant %s", line, err, tc.want)
		}
	}
	sh := scriptWith("a.sh", "#!/bin/sh -e\n")
	sh.Args = "{{n}} -v"
	for shell, want := range map[string]string{ShellSh: `/bin/sh '-e' './-x' 'it'\''s' '-v'`, ShellPowerShell: "& /bin/sh '-e' './-x' 'it''s' '-v'"} {
		if line, err := sh.Line(shell, Target{Path: "-x", OS: OSLinux}, v); err != nil || line != want {
			t.Errorf("got %s %v", line, err)
		}
	}
	if c, err := sh.Call(Target{Path: "-x", OS: OSLinux}, v); err != nil || !reflect.DeepEqual(c, Call{Program: "/bin/sh", Args: []string{"-e", "./-x", "it's", "-v"}}) {
		t.Errorf("got %q %v", c, err)
	}
	// Only this computer has the file in the source, and the file must be one that PowerShell runs.
	other := OSWindows
	if runtime.GOOS == "windows" {
		other = OSLinux
	}
	for i, at := range []Target{{OS: other}, {OS: "beos", Path: "/x.ps1"}, {OS: OSLinux, Path: "/tmp/x"}, {OS: OSLinux, Path: "/x\x00.ps1"}} {
		if c, err := sc.Call(at, v); err == nil {
			t.Errorf("%d: got %+v", i, c)
		}
	}
	if _, err := sc.Line("fish", Target{}, v); !errors.Is(err, ErrShell) {
		t.Errorf("got %v", err)
	}
}

// showArgs writes each argument in base64, so that no output depends on the encoding of a terminal.
const showArgs = "foreach ($a in $args) { '.' + [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes([string]$a)) }\n"

func shown(t *testing.T, out string) []string {
	t.Helper()
	var got []string
	for _, word := range strings.Fields(out) {
		data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(word, "."))
		if err != nil {
			t.Fatalf("%v in %q", err, out)
		}
		got = append(got, string(data))
	}
	return got
}

// runIn starts program in dir and returns its output.
func runIn(t *testing.T, dir string, env []string, program string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(program, args...)
	cmd.Dir = dir
	// Windows may be set to run no script file at all.
	cmd.Env = append(append(os.Environ(), "PSExecutionPolicyPreference=Bypass"), env...)
	out, err := cmd.CombinedOutput()
	if _, statErr := os.Stat(filepath.Join(dir, "PWNED")); statErr == nil {
		t.Fatalf("a value or a name was run as a command by %s %q", program, args)
	}
	return string(out), err
}

func TestShScriptsRun(t *testing.T) {
	all := shells(t)
	files := map[string]string{}
	for _, at := range awkwardScripts() {
		files["scripts/"+at] = "printf '%s\\0' \"$@\"\n"
		files["scripts/"+at+".yaml"] = "args: \"{{a}} --x={{a}} {}\"\n"
	}
	c, _, problems := load(t, newSource(t, files))
	dir := t.TempDir()
	for i, sc := range c.Scripts {
		if filepath.Ext(sc.Path) != ".sh" {
			continue // named by nothing
		}
		value := awkward[i%len(awkward)]
		v := Values{Named: map[string]string{"a": value}, List: awkward}
		shell := all[i%len(all)]
		want, wantLine := "", ""
		for _, arg := range append([]string{value, "--x=" + value}, awkward...) {
			want += arg + "\x00"
			wantLine += readBy(t, shell, "", arg) + "\x00"
		}
		call, err := sc.Call(Target{}, v)
		if err != nil {
			t.Fatal(err)
		}
		// On Windows an MSYS sh splits the arguments by its own rules.
		if out, err := runIn(t, dir, nil, call.Program, call.Args...); runtime.GOOS != "windows" && (err != nil || out != want) {
			t.Errorf("%s: got %q %v, want %q", sc.Path, out, err, want)
		}
		line, err := sc.Line(ShellSh, Target{}, v)
		if err != nil {
			t.Fatal(err)
		}
		if out, err := runIn(t, dir, nil, shell[0], append(slices.Clone(shell[1:]), "-c", line)...); err != nil || out != wantLine {
			t.Errorf("%v %s: got %q %v, want %q", shell, line, out, err, wantLine)
		}
	}
	if len(c.Scripts) != len(awkwardScripts()) || problems != "" {
		t.Errorf("%d scripts, problems: %s", len(c.Scripts), problems)
	}
}

func TestFirstLineRuns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the ending counts there")
	}
	s := newSource(t, map[string]string{
		"scripts/env": "#!/usr/bin/env sh\nprintf '%s,' ran \"$@\"", "scripts/arg.txt": "#!/bin/sh -u\nprintf '%s,' ran \"$@\"; echo $unset; echo no",
		"scripts/env.yaml": "args: \"{{a}}\"\n",
	})
	v := Values{Named: map[string]string{"a": "a b"}}
	call, err := script(t, s, "env").Call(Target{}, v)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := runIn(t, t.TempDir(), nil, call.Program, call.Args...); err != nil || out != "ran,a b," {
		t.Errorf("got %q %v", out, err)
	}
	if call, err = script(t, s, "arg.txt").Call(Target{}, v); err != nil {
		t.Fatal(err)
	}
	if out, err := runIn(t, t.TempDir(), nil, call.Program, call.Args...); err == nil || !strings.HasPrefix(out, "ran,") || strings.Contains(out, "no\n") {
		t.Errorf("the argument of the first line is lost: got %q %v", out, err)
	}
}

func TestPowerShellScriptsRun(t *testing.T) {
	exes := powershells(t)
	names := []string{"it's here.ps1", "-File.ps1", "$(New-Item PWNED); x.ps1", "sub & dir/\u2019 a,b.ps1"}
	if runtime.GOOS != "windows" {
		names = append(names, "a[b].ps1", "`x.ps1")
	}
	files := map[string]string{"scripts/ab.ps1": "'wrong'", "scripts/named.ps1": "param($Name, [switch]$Force)\n" + `"$Name,$Force"` + "\nexit 3\n",
		"scripts/named.ps1.yaml": "args: \"-Name {{a}} -Force\"\n"}
	for _, at := range names {
		files["scripts/"+at] = showArgs
		files["scripts/"+at+".yaml"] = "args: \"{{a}} --x={{a}} 'a b' {}\"\n"
	}
	s := newSource(t, files)
	values := append([]string{"-File", "-Command", "$(New-Item PWNED)", "'; New-Item PWNED; '", "\u2019; New-Item PWNED; \u2019"}, psAwkward...)
	v := Values{Named: map[string]string{"a": "-Verbose"}, List: values}
	want := append([]string{"-Verbose", "--x=-Verbose", "a b"}, values...)
	dir := t.TempDir()
	for _, exe := range exes {
		var lines []string
		for _, at := range names {
			sc := script(t, s, at)
			call, err := sc.Call(Target{}, v)
			if err != nil {
				t.Fatal(err)
			}
			if out, err := runIn(t, dir, call.Env, exe, call.Args...); err != nil || !slices.Equal(shown(t, out), want) {
				t.Errorf("%s, %s: got %q %v, want %q", exe, at, out, err, want)
			}
			line, err := sc.Line(ShellPowerShell, Target{}, v)
			if err != nil {
				t.Fatal(err)
			}
			lines = append(lines, line)
		}
		args, env, err := PowerShell("Invoke-Expression {{lines}}", Values{Named: map[string]string{"lines": strings.Join(lines, "\n")}})
		if err != nil {
			t.Fatal(err)
		}
		if out, err := runIn(t, dir, env, exe, args...); err != nil || !slices.Equal(shown(t, out), slices.Repeat(want, len(lines))) {
			t.Errorf("%s: %s\ngot %q %v, want each time %q", exe, lines, out, err, want)
		}
		// A word of args can name a parameter, and the exit code of the script comes through.
		sc := script(t, s, "named.ps1")
		call, err := sc.Call(Target{}, v)
		if err != nil {
			t.Fatal(err)
		}
		out, err := runIn(t, dir, call.Env, exe, call.Args...)
		var exit *exec.ExitError
		if strings.TrimSpace(out) != "-Verbose,True" || !errors.As(err, &exit) || exit.ExitCode() != 3 {
			t.Errorf("%s: got %q %v", exe, out, err)
		}
	}
	// The line for sh starts PowerShell. Its arguments have line breaks, which not every sh reads.
	all := shells(t)
	at := slices.IndexFunc(all, func(shell []string) bool { return readBy(t, shell, "", "\n") == "\n" })
	if at < 0 {
		t.Skip("no shell that knows $' '")
	}
	sc := script(t, s, names[0])
	program, err := sc.Interpreter("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath(program[0]); err != nil {
		t.Skip("no " + program[0])
	}
	if runtime.GOOS == "windows" {
		// The line travels in one argument there, which sh and PowerShell do not split alike.
		v.List = []string{"-File", "it's", "two words", "$(New-Item PWNED)"}
		want = append([]string{"-Verbose", "--x=-Verbose", "a b"}, v.List...)
	}
	line, err := sc.Line(ShellSh, Target{}, v)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := runIn(t, dir, nil, all[at][0], append(slices.Clone(all[at][1:]), "-c", line)...); err != nil || !slices.Equal(shown(t, out), want) {
		t.Errorf("%s\ngot %q %v, want %q", line, out, err, want)
	}
}

// PowerShell can start a script of sh, too.
func TestShScriptRunsFromPowerShell(t *testing.T) {
	exes := powershells(t)
	needSh(t)
	s := newSource(t, map[string]string{"scripts/it is.sh": "printf '%s,' \"$@\"", "scripts/it is.sh.yaml": "args: \"{{a}} {}\"\n"})
	v := Values{Named: map[string]string{"a": "a b"}, List: []string{"$(New-Item PWNED)", "x", "-File", "it's a"}}
	line, err := script(t, s, "it is.sh").Line(ShellPowerShell, Target{}, v)
	if err != nil {
		t.Fatal(err)
	}
	for _, exe := range exes {
		args, env, err := PowerShell("Invoke-Expression {{line}}", Values{Named: map[string]string{"line": line}})
		if err != nil {
			t.Fatal(err)
		}
		if out, err := runIn(t, t.TempDir(), env, exe, args...); err != nil || out != "a b,$(New-Item PWNED),x,-File,it's a," {
			t.Errorf("%s: %s\ngot %q %v", exe, line, out, err)
		}
	}
}
