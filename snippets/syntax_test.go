package snippets

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"mvdan.cc/sh/v3/syntax"
)

// verdict is what CheckSyntax says in short: "ok", the place of a mistake, or the dialects that fit.
func verdict(t *testing.T, s Snippet) string {
	t.Helper()
	err := s.CheckSyntax()
	var wrong *SyntaxError
	switch {
	case err == nil:
		return "ok"
	case !errors.As(err, &wrong) || wrong.Dialect != s.DialectOf():
		t.Fatalf("got %#v", err)
	case len(wrong.Fits) > 0:
		return strings.Join(wrong.Fits, "+")
	}
	return fmt.Sprintf("%d:%d", wrong.Line, wrong.Column)
}

func TestSyntaxOfEachShell(t *testing.T) {
	for _, tc := range []struct{ command, sh, bash, zsh string }{
		{"ls -l | wc -l", "ok", "ok", "ok"},
		{"show ) 'v'", "1:6", "1:6", "1:6"},
		{"echo ä 'x' )", "1:12", "1:12", "1:12"},
		{"echo a\nif true; then\n  echo b\n", "2:1", "2:1", "2:1"},
		{"for i in 1 2; do\n\techo $i\ndone\n\techo )", "4:7", "4:7", "4:7"},
		{"echo 'abc", "1:6", "1:6", "1:6"},
		{"cat <<EOF\nit's ( \nEOF\necho b # don't (", "ok", "ok", "ok"},
		{"[[ -f x ]] && echo y", "bash+zsh", "ok", "ok"},
		{"diff <(ls) <(ls)", "bash+zsh", "ok", "ok"},
		{"echo ${x^^}", "bash", "ok", "1:9"},
		{"echo ${(U)x}", "zsh", "1:6", "ok"},
		{"for f (a b) echo $f", "zsh", "1:1", "ok"},
		// The mistake itself counts, not the first place that only some shells read.
		{"[[ -f x ]] && )", "1:12", "1:12", "1:12"},
		{"echo ${(U)x}\nls )", "2:4", "1:6", "2:4"},
		{"diff <(ls) <(ls); if true; then ls", "1:19", "1:19", "1:19"},
		// No shell reads both.
		{"echo ${x^^} ${(U)x}", "1:9", "1:13", "1:9"},
	} {
		for dialect, want := range map[string]string{"": tc.sh, "fish": tc.sh, DialectBash: tc.bash, DialectZsh: tc.zsh} {
			if got := verdict(t, Snippet{Command: tc.command, Dialect: dialect}); got != want {
				t.Errorf("%q as %q: got %s, want %s", tc.command, dialect, got, want)
			}
		}
	}
	for _, s := range []Snippet{
		{Command: "it's (", Kind: KindText}, {Command: "if ($x) { ls }", Shell: ShellPowerShell}, {Command: "if (", Shell: ShellPowerShell, Dialect: DialectBash},
	} {
		if got := verdict(t, s); got != "ok" {
			t.Errorf("%+v: got %s", s, got)
		}
	}
}

func TestPlaceholdersAreNoMistake(t *testing.T) {
	for _, command := range []string{
		"{{v}}", "{}", "ls {}", "ls {} {{v}}", "echo '{{v}}' \"{{v}}\" 'a {{v}}'", "echo {{v}}{{w}}.txt", "{{v}}=1 ls", "find . -exec ls {} ';'",
		"for i in {}; do\n  echo \"$i\" {{v}}\ndone", "if {{v}}; then {{w}}; fi", "case {{v}} in {{w}}) ls;; esac", "echo \"$(ls {{v}})\" `ls {{v}}`",
		"echo ${x:-{{v}}} $(( {{v}} + 1 ))", "cat <<{{v}}\n{{w}}\n{{v}}", "# {{v}} {} (\nls > {{v}} 2>&1", "ls 2>{{v}} <{{w}}", "{{script:it's (a).sh}} --all '{{script:b.sh}}'",
		"sh -c 'rm -- \"$1\"' sh {{v}}", "awk '{}' {{v}}", "docker ps --format '{{.Names}}' {{v}}", "{ echo {}; }", "echo ${{v}} $${}", "{{v}}() { ls; }",
	} {
		for _, dialect := range []string{"", DialectBash, DialectZsh} {
			if err := (Snippet{Command: command, Dialect: dialect}).CheckSyntax(); err != nil {
				t.Errorf("%q as %q: %v", command, dialect, err)
			}
		}
	}
	// The place counts in the command as it is written, and the error holds nothing of it.
	s := Snippet{Command: "echo {{name}} {} {{script:ä.sh}} )"}
	err := s.CheckSyntax()
	if got := verdict(t, s); got != "1:34" || err.Error() != "line 1, column 34: syntax error for sh" {
		t.Errorf("got %s, %v", got, err)
	}
	if err := (Snippet{Command: "echo ${x^^}"}).CheckSyntax(); err.Error() != "line 1, column 9: only bash can read the command" {
		t.Errorf("got %v", err)
	}
}

// What the library accepts and refuses is what the shells here do.
func TestSyntaxIsThatOfTheShells(t *testing.T) {
	for dialect, name := range map[string]string{"": "dash", DialectBash: "bash", DialectZsh: "zsh"} {
		shell, err := exec.LookPath(name)
		if err != nil || exec.Command(shell, "-n", "-c", "ls").Run() != nil {
			continue // it is missing, or a stand-in such as the bash of Windows without a system for it
		}
		for _, command := range []string{
			"ls | wc", "show ) 'v'", "if true; then ls", "if true; then ls; fi", "echo 'a", "a && && b", "case x in a) ls;; esac", "done", "echo $(ls", "f() { ls; }", "f() { ls; ",
		} {
			right := exec.Command(shell, "-n", "-c", command).Run() == nil
			if got := verdict(t, Snippet{Command: command, Dialect: dialect}) == "ok"; got != right {
				t.Errorf("%s: %q is right: %v, want %v", name, command, got, right)
			}
		}
	}
}

func TestSyntaxCheckEndsForEveryInput(t *testing.T) {
	start := time.Now()
	for _, unit := range []string{"(", "$(", "${a:-", "$((", "((", "{ ", "if x; then ", "`", "\"$(", "[[ (", "a=(", "a[", "<<E\n", "case a in (a) ", "${(", "'", "echo a\n"} {
		for _, dialect := range []string{"", DialectBash, DialectZsh} {
			_ = (Snippet{Command: strings.Repeat(unit, maxSyntax/len(unit)), Dialect: dialect}).CheckSyntax()
		}
	}
	if took := time.Since(start); took > 30*time.Second {
		t.Errorf("took %v", took)
	}
	long := "ls )" + strings.Repeat(" ", maxSyntax-4)
	if got := verdict(t, Snippet{Command: long}); got != "1:4" {
		t.Errorf("got %s", got)
	}
	// Above the limit, and for bytes that are no text, nothing is said.
	for _, command := range []string{long + " ", "ls ) \xff"} {
		if err := (Snippet{Command: command}).CheckSyntax(); err != nil {
			t.Error(err)
		}
	}
}

// A parser that fails is no mistake of the command, whichever shell it fails for.
func TestSyntaxCheckThatFailsSaysNothing(t *testing.T) {
	parse := parseShell
	defer func() { parseShell = parse }()
	for name, fail := range map[string]func() error{
		"panic": func() error { panic("broken") }, "error": func() error { return errors.New("broken") },
	} {
		for _, at := range []syntax.LangVariant{syntax.LangPOSIX, syntax.LangBash, syntax.LangZsh} {
			parseShell = func(text string, lang syntax.LangVariant) error {
				if lang == at {
					return fail()
				}
				return parse(text, lang)
			}
			if err := (Snippet{Command: "ls )"}).CheckSyntax(); err != nil {
				t.Errorf("%s for %v: %v", name, at, err)
			}
		}
	}
}

func FuzzSyntax(f *testing.F) {
	for _, s := range []string{"ls {}", "ls )", "if x; then", "[[ {{a}} ]]", "echo ${(U)x}", "cat <<E\n{{a}}", "$((", "ä\n\t'", "{{script:a}}"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, command string) {
		for _, dialect := range []string{"", DialectBash, DialectZsh} {
			err := (Snippet{Command: command, Dialect: dialect}).CheckSyntax()
			var wrong *SyntaxError
			if err == nil {
				continue
			}
			if lines := strings.Split(command, "\n"); !errors.As(err, &wrong) || wrong.Line < 1 || wrong.Line > len(lines) ||
				wrong.Column < 1 || wrong.Column > len([]rune(lines[wrong.Line-1]))+1 || slices.Contains(wrong.Fits, dialect) {
				t.Fatalf("%q as %q: %v", command, dialect, err)
			}
		}
	})
}
