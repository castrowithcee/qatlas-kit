package snippets

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// besideValues are commands a value of which stays apart also where a shell takes the comments for words.
var besideValues = []string{
	"printf '%s\\0' {{v}}",
	"printf '%s\\0' {{v}} # 'the' {last} \"word\"",
	"# Lists: a-b, 50% of c/d, e_f=g; h & i | j > k ~ @l * m? #n ^o + p!\nprintf '%s\\0' {{v}}",
	"# Größe ändern! Now.\n# and again\nprintf '%s\\0' {{v}} \\\n  # not here\n",
	"echo 'a # b' \"c # d\" e#f >/dev/null\nprintf '%s\\0' {{v}}",
	"cat <<'EOF' >/dev/null\n# don't\nEOF\nprintf '%s\\0' {{v}}",
	"printf '%s\\0' {{v}}\n# don't\n# $(echo",
	`printf '%s\0' "{{v}}"`,
	`printf '%s\0' '{{v}}' "$HOME" "it's"`,
	"# plain\nx=a\nprintf '%s\\0' \"$x\" \"\\$x\" \"{{v}}\" '$x' \"! \"",
	`x=a; printf '%s\0%s\0' "$x:{{v}}" "$x${x}[0]" | cut -d: -f2-`,
}

func TestCheckTypedAccepts(t *testing.T) {
	for _, command := range append([]string{"", "# don't\nls", "echo # `don't`\nls -l"}, besideValues...) {
		if err := CheckTyped(ShellSh, command); err != nil {
			t.Errorf("%q: %v", command, err)
		}
	}
	// PowerShell reads comments in a typed line.
	if err := CheckTyped(ShellPowerShell, "# don't\nWrite-Output {{v}}"); err != nil {
		t.Error(err)
	}
}

func TestCheckTypedRefuses(t *testing.T) {
	for _, comment := range []string{
		"don't", `say "hi`, `both "quotes"`, "a `tick", `a \`, "a $(b", "costs $5", "f() {", "}", "see [1]", "cat <<EOF", "!!", "hey!you",
	} {
		for _, command := range []string{
			"# " + comment + "\necho {{v}}",
			"ls # " + comment + "\n\nls\necho {}",
			"# fine\n# " + comment + "\n{{script:a.sh}}",
			"ls {{v}} # " + comment + "\necho {{v}}",
			"echo $(ls # " + comment + "\n) {{v}}",
		} {
			// In $( ) some of them are refused for every shell.
			if err := CheckTyped("", command); !errors.Is(err, ErrComment) && !errors.Is(err, ErrPosition) {
				t.Errorf("%q: %v", command, err)
			}
		}
		if err := CheckTyped("", "# "+comment+"\necho {{v}}"); !errors.Is(err, ErrComment) || !strings.Contains(err.Error(), "{{v}}") {
			t.Errorf("%q: %v", comment, err)
		}
	}
	for command, want := range map[string]error{"echo '{}'": ErrQuoted, "# {{v}}": ErrPosition} {
		if err := CheckTyped(ShellSh, command); !errors.Is(err, want) {
			t.Errorf("%q: %v", command, err)
		}
	}
	if err := CheckTyped("fish", "ls"); !errors.Is(err, ErrShell) {
		t.Error(err)
	}
}

// TestTypedLinesKeepValuesApart gives the lines to interactive shells, with comments read as words and as comments.
func TestTypedLinesKeepValuesApart(t *testing.T) {
	found := false
	for _, shell := range [][]string{{"zsh", "-fis"}, {"zsh", "-fis", "-o", "interactivecomments"}} {
		path, err := exec.LookPath(shell[0])
		if err != nil {
			continue
		}
		found = true
		dir := t.TempDir()
		for _, command := range besideValues {
			for _, value := range append(awkward, "'; touch PWNED; '", "\n touch PWNED\n") {
				if err := CheckTyped(ShellSh, command); err != nil {
					t.Fatal(err)
				}
				line, _, err := Line(command, Values{Named: map[string]string{"v": value}})
				if err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command(path, shell[1:]...)
				cmd.Dir, cmd.Env = dir, []string{"HOME=" + dir, "PATH=" + os.Getenv("PATH"), "TERM=dumb"}
				cmd.Stdin = strings.NewReader(line + "\n")
				out, _ := cmd.Output()
				if !strings.Contains(string(out), value+"\x00") {
					t.Errorf("%v %q: got %q, want %q", shell, line, out, value)
				}
				if _, err := os.Stat(filepath.Join(dir, "PWNED")); err == nil {
					t.Fatalf("%v %q: the value was run", shell, line)
				}
			}
		}
	}
	if !found {
		t.Skip("no zsh")
	}
}
