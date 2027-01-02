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

// typedShell is an interactive shell at a pseudo-terminal.
type typedShell struct {
	name, dir string
	term      *ptytest.Terminal
}

// typedShells starts the shells of this system that read $' '.
func typedShells(t *testing.T) (out []typedShell) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("no terminal for a Unix shell")
	}
	for _, shell := range [][]string{{"bash", "--noprofile", "--norc", "-i"}, {"zsh", "-f", "-i"}} {
		path, err := exec.LookPath(shell[0])
		if err != nil {
			continue
		}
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
		out = append(out, typedShell{shell[0], dir, term})
	}
	if len(out) == 0 {
		t.Skip("no bash and no zsh")
	}
	return out
}

// enter types text, which makes the shell write DONE at its end, and fails if a value left its file.
func (s typedShell) enter(t *testing.T, text string) {
	t.Helper()
	seen := strings.Count(s.term.Output(), "DONE")
	if _, err := s.term.Write([]byte(strings.ReplaceAll(text, "\n", "\r") + "\r")); err != nil {
		t.Fatal(err)
	}
	if err := s.term.WaitFor(15*time.Second, func(out string) bool { return strings.Count(out, "DONE") > seen }); err != nil {
		t.Fatalf("%s %q: %v\n%.2000s", s.name, text, err, s.term.Output())
	}
	if _, err := os.Stat(filepath.Join(s.dir, "PWNED")); err == nil {
		t.Fatalf("%s %q: the value was run", s.name, text)
	}
}

// severalLines are values with line breaks and what a shell or its line editor could take for more than text.
var severalLines = []string{
	"x\ntouch PWNED\n", "x\rtouch PWNED\r", "Grüße, 1\n2\t3\t!! !x ^a^b\\\n$HOME ${x} `y` \"z\" 'w' # ~ * \n", "'\n\"\n`\n", "\n; touch PWNED; \n", "\\\n",
}

// TestLinesWithHistorySignsKeepValuesApart types lines with a ! or ^ that CheckTyped accepts into shells that look for
// their history.
func TestLinesWithHistorySignsKeepValuesApart(t *testing.T) {
	commands := []string{
		`echo '!x' \!y a! != a^b; printf '%s' {{v}} >out; echo D''ONE`,
		`awk '!a[$0]++' /dev/null; printf '%s' "{{v}}" >out; [ a != b ] && echo D''ONE`,
		"echo 'a\n^b'\nprintf '%s' '{{v}}' >out\necho D''ONE",
		`printf '%s' {} >out; echo D''ONE`,
		`x=a$#{{v}}"{{v}}"' {{v}} '; x=${x#a0}; y={{v}}; x=${x#"$y"}; printf '%s' "${x% "$y" }" >out; echo D''ONE`,
		"printf '%s' \\\n  {} >out\necho D''ONE",
		"x='a\n{{v}}'; printf '%s' \"${x#??}\" >out\necho D''ONE",
		"x=\"a\n{{v}}\"\nprintf '%s' \"${x#??}\" >out\necho D''ONE",
	}
	values := slices.Concat(awkward, hostile, severalLines, []string{`\'; touch PWNED; '`, `"; touch PWNED; '`})
	for _, shell := range typedShells(t) {
		for _, command := range commands {
			if err := CheckTyped(ShellSh, command); err != nil {
				t.Fatal(err)
			}
			for _, value := range values {
				line, _, err := Line(command, Values{Named: map[string]string{"v": value}, List: []string{value}})
				if err != nil {
					t.Fatal(err)
				}
				shell.enter(t, line)
				if out, err := os.ReadFile(filepath.Join(shell.dir, "out")); err != nil || string(out) != value {
					t.Errorf("%s %q: got %q %v, want %q", shell.name, line, out, err, value)
				}
			}
		}
	}
}

// endQuotes ends single and double quotes that a shell may still be in, and leaves it outside quotes if it is in none.
const endQuotes = `: \''"\'`

// TestLinesWithSyntaxErrorsKeepValuesApart types commands the shell does not accept, with a value in every kind of
// quotes.
func TestLinesWithSyntaxErrorsKeepValuesApart(t *testing.T) {
	ends := []string{"; touch PWNED; #", "'; touch PWNED; #", `"; touch PWNED; #`, "& touch PWNED &", "| touch PWNED"}
	for _, shell := range typedShells(t) {
		for _, command := range []string{
			`show ) {{v}}`,
			`show ) '{{v}}'`,
			`show ) 'a {{v}} b'`,
			`show ) "{{v}}"`,
			`show ) "a {{v}} b"`,
			`show ) {}`,
			"show ) 'a\nb' {{v}}",
			"show ) \"a\nb\" {{v}}",
			"show ) 'a\nb' '{{v}}'",
			"show ) \"a\nb\" '{{v}}'",
			"show ) 'a\nb' \"{{v}}\"",
			"show ) \"a\nb\" \"{{v}}\"",
			"show ) 'a\nb {{v}} c'",
			"show ) \"a\nb {{v}} c\"",
			"show ) 'a {{v}}\nb {{v}}'",
			"show ) 'a\nb' {}",
			"show ) \"a\nb\" {}",
			"show ) 'a\nb' {{script:a.sh}}",
		} {
			if err := CheckTyped(ShellSh, command); err != nil {
				t.Fatal(err)
			}
			for _, value := range slices.Concat(hostile, severalLines, ends) {
				if !strings.ContainsAny(command+value, lineBreaks) {
					continue
				}
				line, _, err := Line(command, Values{Named: map[string]string{"v": value}, List: []string{value, value}, Scripts: map[string]string{"a.sh": value}})
				if err != nil {
					t.Fatal(err)
				}
				shell.enter(t, line+"\n"+endQuotes+"\necho D''ONE")
			}
		}
	}
}
