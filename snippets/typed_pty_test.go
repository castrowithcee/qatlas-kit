package snippets

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/ptytest"
)

// TestLinesWithHistorySignsKeepValuesApart types lines with a ! or ^ that CheckTyped accepts into shells that look for
// their history.
func TestLinesWithHistorySignsKeepValuesApart(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no terminal for a Unix shell")
	}
	commands := []string{
		`echo '!x' \!y a! != a^b; printf '%s' {{v}} >out; echo D''ONE`,
		`awk '!a[$0]++' /dev/null; printf '%s' "{{v}}" >out; [ a != b ] && echo D''ONE`,
		"echo 'a\n^b'\nprintf '%s' '{{v}}' >out\necho D''ONE",
	}
	values := slices.Concat(awkward, hostile, []string{`\'; touch PWNED; '`, `"; touch PWNED; '`, "x\ntouch PWNED\n"})
	found := false
	for _, shell := range [][]string{{"bash", "--noprofile", "--norc", "-i"}, {"zsh", "-f", "-i"}} {
		path, err := exec.LookPath(shell[0])
		if err != nil {
			continue
		}
		found = true
		dir := t.TempDir()
		term, err := ptytest.Start(ptytest.Command{Path: path, Args: shell[1:], Dir: dir, Size: ptytest.Size{Columns: 200, Rows: 50},
			Env: []string{"HOME=" + dir, "PATH=" + os.Getenv("PATH"), "TERM=dumb", "PS1=READY>", "BASH_SILENCE_DEPRECATION_WARNING=1"}})
		if errors.Is(err, errors.ErrUnsupported) {
			t.Skipf("no pseudo-terminal: %v", err)
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = term.Close() })
		if err := term.WaitForText(15*time.Second, "READY>"); err != nil {
			t.Fatal(err)
		}
		for _, command := range commands {
			if err := CheckTyped(ShellSh, command); err != nil {
				t.Fatal(err)
			}
			for _, value := range values {
				line, _, err := Line(command, Values{Named: map[string]string{"v": value}})
				if err != nil {
					t.Fatal(err)
				}
				seen := strings.Count(term.Output(), "DONE")
				if _, err := term.Write([]byte(strings.ReplaceAll(line, "\n", "\r") + "\r")); err != nil {
					t.Fatal(err)
				}
				if err := term.WaitFor(15*time.Second, func(out string) bool { return strings.Count(out, "DONE") > seen }); err != nil {
					t.Fatalf("%s %q: %v\n%.2000s", shell[0], line, err, term.Output())
				}
				if out, err := os.ReadFile(filepath.Join(dir, "out")); err != nil || string(out) != value {
					t.Errorf("%s %q: got %q %v, want %q", shell[0], line, out, err, value)
				}
				if _, err := os.Stat(filepath.Join(dir, "PWNED")); err == nil {
					t.Fatalf("%s %q: the value was run", shell[0], line)
				}
			}
		}
	}
	if !found {
		t.Skip("no bash and no zsh")
	}
}
