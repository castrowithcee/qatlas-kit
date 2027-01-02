package snippets

import (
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

var awkward = []string{
	"a b", "it's", `say "hi"`, "x;touch PWNED", "$(touch PWNED)", "`touch PWNED`", "a\nb", "-n", "--help", "-", "",
	"a'; touch PWNED; echo '", `\`, "*", "$HOME",
}

func needSh(t *testing.T) string {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	return sh
}

// both runs a command in each form and returns what printf wrote, split at NUL.
func both(t *testing.T, command string, v Values) (viaScript, viaLine []string) {
	t.Helper()
	sh := needSh(t)
	dir := t.TempDir()
	run := func(args ...string) []string {
		cmd := exec.Command(sh, args...)
		cmd.Dir = dir
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	}
	script, args, err := Script(command, v)
	if err != nil {
		t.Fatal(err)
	}
	line, _, err := Line(command, v)
	if err != nil {
		t.Fatal(err)
	}
	viaScript = run(append([]string{"-c", script, "sh"}, args...)...)
	viaLine = run("-c", line)
	if _, err := os.Stat(filepath.Join(dir, "PWNED")); err == nil {
		t.Fatal("a value was run as a command")
	}
	return
}

func TestValuesStayData(t *testing.T) {
	for _, val := range awkward {
		v := Values{List: []string{val, "x y"}, Named: map[string]string{"a": val}}
		s, l := both(t, `printf '%s\0' {{a}} {} {{a}}`, v)
		want := []string{val, val, "x y", val}
		if runtime.GOOS == "windows" {
			// Windows passes arguments as one command line, which an MSYS sh splits by its own rules.
			s = want
		}
		read := readBy(t, []string{needSh(t)}, "", val)
		if !reflect.DeepEqual(s, want) || !reflect.DeepEqual(l, []string{read, read, "x y", read}) {
			t.Errorf("%q: script %q line %q, want %q", val, s, l, want)
		}
	}
}

func TestEmptyList(t *testing.T) {
	s, l := both(t, `printf '%s\0' start {}`, Values{})
	if !reflect.DeepEqual(s, []string{"start"}) || !reflect.DeepEqual(l, []string{"start"}) {
		t.Errorf("script %q line %q", s, l)
	}
}

func TestNotAPlaceholder(t *testing.T) {
	for _, cmd := range []string{`printf '%s\0' {{.Names}}`, `printf '%s\0' \{}`, `printf '%s\0' {{a b}}`} {
		names, list, err := Placeholders(cmd)
		if err != nil || len(names) > 0 || list {
			t.Errorf("%s: %v %v %v", cmd, names, list, err)
		}
	}
	s, l := both(t, `printf '%s\0' {{.Names}} \{}`, Values{List: []string{"no"}})
	want := []string{"{{.Names}}", "{}"}
	if !reflect.DeepEqual(s, want) || !reflect.DeepEqual(l, want) {
		t.Errorf("script %q line %q", s, l)
	}
}

func TestQuotedRejected(t *testing.T) {
	for _, cmd := range []string{`echo "{}"`, `echo '{}'`, "echo `{}`", "echo `{{a}}`", `echo "x $(echo {})"`} {
		if _, _, err := Placeholders(cmd); !errors.Is(err, ErrQuoted) {
			t.Errorf("%s: %v", cmd, err)
		}
		if _, _, err := Script(cmd, Values{Named: map[string]string{"a": ""}}); !errors.Is(err, ErrQuoted) {
			t.Errorf("%s: script %v", cmd, err)
		}
		if _, _, err := Line(cmd, Values{Named: map[string]string{"a": ""}}); !errors.Is(err, ErrQuoted) {
			t.Errorf("%s: line %v", cmd, err)
		}
	}
	if _, _, err := Placeholders(`echo '' \" {}`); err != nil {
		t.Errorf("quote closed: %v", err)
	}
}

func TestPlaceholders(t *testing.T) {
	names, list, err := Placeholders(`cp {{src}} {{dst-1}} {{src}} {}`)
	if err != nil || !list || !slices.Equal(names, []string{"src", "dst-1"}) {
		t.Errorf("%v %v %v", names, list, err)
	}
}

func TestMissingAndNUL(t *testing.T) {
	if _, _, err := Script(`echo {{a}}`, Values{}); !errors.Is(err, ErrMissing) {
		t.Errorf("%v", err)
	}
	if _, _, err := Line(`echo {}`, Values{List: []string{"a\x00b"}}); !errors.Is(err, ErrNUL) {
		t.Errorf("%v", err)
	}
	if _, _, err := Script(`echo {{a}}`, Values{Named: map[string]string{"a": "\x00"}}); !errors.Is(err, ErrNUL) {
		t.Errorf("%v", err)
	}
}

func TestLinePosition(t *testing.T) {
	line, at, err := Line(`ls -l {{d}} {} | wc`, Values{List: []string{"a b", "c"}, Named: map[string]string{"d": "it's"}})
	want := `ls -l 'it'\''s' 'a b' 'c' | wc`
	if err != nil || line != want || !strings.HasPrefix(line[at:], `'a b'`) {
		t.Errorf("%q %d %v", line, at, err)
	}
	if _, at, _ := Line(`ls`, Values{}); at != -1 {
		t.Errorf("at %d", at)
	}
	if line, at, _ := Line(`ls {}`, Values{}); line != "ls " || at != 3 {
		t.Errorf("%q %d", line, at)
	}
}

func FuzzCommand(f *testing.F) {
	for _, s := range []string{
		"", "ls {}", "cp {{a}} {{b}}", `echo "{}"`, `echo '{{a}}'`, `\{}`, `\\{}`, `{{.Names}}`, "{{", "{{}}", "{{a}", "}}{{a}}",
		"echo `{}`", `x \`, "a\\'{}'", `echo $(ls {})`, "{{a}}{{a}}{}{}", "'", "\"{",
		"cat <<EOF\nEOF\n{{a}}", "'{{a}}' \"x{{b}}{{a}}y\"", "$$'", "$'", "$((", "${", "@'\n'@", "<#", "--%", "#", "\\\n",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, command string) {
		_, _, _ = PlaceholdersFor(ShellPowerShell, command)
		_ = TextPlaceholders(command)
		names, list, err := Placeholders(command)
		const listVal = "L;$(x)'\"`\n-"
		v := Values{Named: map[string]string{}, List: []string{listVal, "-z"}}
		for i, n := range names {
			v.Named[n] = "V" + string(rune('A'+i%26)) + ";$(x)'\"`\n-"
		}
		script, args, serr := Script(command, v)
		line, at, lerr := Line(command, v)
		if (err == nil) != (serr == nil) || (err == nil) != (lerr == nil) {
			t.Fatalf("errors differ: %v %v %v", err, serr, lerr)
		}
		if err != nil {
			return
		}
		var want []string
		for _, n := range names {
			want = append(want, v.Named[n])
		}
		if list {
			want = append(want, v.List...)
		}
		if list != (at >= 0) {
			t.Fatalf("list %v at %d in %q", list, at, line)
		}
		if !slices.Equal(args, want) {
			t.Fatalf("args %q, want %q", args, want)
		}
		for _, val := range args {
			if val != "-z" && strings.Contains(script, val) {
				t.Fatalf("script holds a value: %q", script)
			}
		}
	})
}
