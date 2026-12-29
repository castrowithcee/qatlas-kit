package snippets

import (
	"errors"
	"reflect"
	"slices"
	"testing"
)

func TestReferencesAreNamed(t *testing.T) {
	for _, tc := range []struct {
		sn   Snippet
		want []string
	}{
		{Snippet{Command: "sh {{script:backup/db.sh}} {{a}} {} | sh {{script:it's $(x).sh}} {{script:backup/db.sh}}"}, []string{"backup/db.sh", "it's $(x).sh"}},
		{Snippet{Command: `echo \{{script:a}} {{script:}} {{script}}`}, []string{""}},
		{Snippet{Command: "{{script:a\nb}} {{script:c"}, nil},
		{Snippet{Command: `& {{script:a.ps1}} \{{script:b.ps1}}`, Shell: ShellPowerShell}, []string{"a.ps1"}},
		{Snippet{Command: `See "{{script:a.sh}}", \{{script:b}} and \\{{script:c}}`, Kind: KindText}, []string{"a.sh", "c"}},
	} {
		need, err := tc.sn.Needs()
		if err != nil || !slices.Equal(need.Scripts, tc.want) {
			t.Errorf("%q: got %q %v, want %q", tc.sn.Command, need.Scripts, err, tc.want)
		}
	}
	need, err := Snippet{Command: "sh {{script:a}} {{b}} {} {{a}}"}.Needs()
	if err != nil || !reflect.DeepEqual(need, Needs{Names: []string{"b", "a"}, List: true, Scripts: []string{"a"}}) {
		t.Errorf("got %+v %v", need, err)
	}
	// The same places are refused as for a value.
	for command, want := range map[string]error{
		`sh "$(sh {{script:a}})"`: ErrQuoted, `sh $'{{script:it's}}'`: ErrQuoted, "echo `sh {{script:a}}`": ErrQuoted, "ls # {{script:a}}": ErrPosition,
		"cat <<E\n{{script:a}}\nE\n": ErrPosition, "echo $(( {{script:a}} ))": ErrPosition, "[[ {{script:x]]}} -eq 1 ]]": ErrPosition,
	} {
		if _, err := (Snippet{Command: command}).Needs(); !errors.Is(err, want) {
			t.Errorf("%q: %v", command, err)
		}
		if _, _, err := Line(command, Values{Scripts: map[string]string{"a": "/a", "it's": "/b", "x]]": "/c"}}); !errors.Is(err, want) {
			t.Errorf("%q: line %v", command, err)
		}
	}
	for _, command := range []string{"& @'\n{{script:a}}\n'@", "\"$({{script:a}})\""} {
		if _, err := (Snippet{Command: command, Shell: ShellPowerShell}).Needs(); !errors.Is(err, ErrQuoted) {
			t.Errorf("%q: %v", command, err)
		}
	}
}

// A reference never stays in the command as text.
func TestReferenceWithoutAFileGivesNoCall(t *testing.T) {
	const command = "sh {{script:a.sh}}"
	for _, v := range []Values{{}, {Scripts: map[string]string{"b.sh": "/b"}}, {Scripts: map[string]string{"a.sh": ""}}, {Named: map[string]string{"a.sh": "/a", "script:a.sh": "/a"}}} {
		_, _, errNames := Placeholders(command)
		_, _, errFor := PlaceholdersFor(ShellPowerShell, command)
		_, _, errScript := Script(command, v)
		_, _, errLine := Line(command, v)
		_, _, errLineFor := LineFor(ShellPowerShell, command, v)
		_, _, errPS := PowerShell(command, v)
		_, errText := Text(command, v)
		for i, err := range []error{errNames, errFor, errScript, errLine, errLineFor, errPS, errText} {
			if !errors.Is(err, ErrNoScript) {
				t.Errorf("%d: %v", i, err)
			}
		}
	}
	if _, _, err := Line(command, Values{Scripts: map[string]string{"a.sh": "/a\x00"}}); !errors.Is(err, ErrNUL) {
		t.Errorf("NUL: %v", err)
	}
	// A File holds no scripts, and a snippet in it stays readable.
	f := newFile(t, "snippets:\n  - {name: a, command: \"sh {{script:a.sh}}\"}\n")
	if got, _, err := f.Load(); err != nil || len(got) != 1 || got[0].Command != command {
		t.Errorf("got %+v %v", got, err)
	}
}

func TestReferenceBecomesThePath(t *testing.T) {
	v := Values{Scripts: map[string]string{"a": "-n it's.sh", "b": "/x y/b.sh", "c": `C:\x\c.sh`, "d": "+x"}, Named: map[string]string{"n": "v"}}
	const command = "sh {{script:a}} {{n}} {{script:b}} {{script:c}} {{script:d}}"
	if line, _, err := Line(command, v); err != nil || line != `sh './-n it'\''s.sh' 'v' '/x y/b.sh' 'C:\x\c.sh' './+x'` {
		t.Errorf("got %q %v", line, err)
	}
	if line, _, err := LineFor(ShellPowerShell, "& {{script:a}}", v); err != nil || line != `& './-n it''s.sh'` {
		t.Errorf("got %q %v", line, err)
	}
	if _, args, err := Script(command, v); err != nil || !slices.Equal(args, []string{"./-n it's.sh", "v", "/x y/b.sh", `C:\x\c.sh`, "./+x"}) {
		t.Errorf("got %q %v", args, err)
	}
	if text, err := Text(`Run "{{script:a}}" or \{{script:b}}`, v); err != nil || text != `Run "-n it's.sh" or {{script:b}}` {
		t.Errorf("got %q %v", text, err)
	}
}

func TestMissingScripts(t *testing.T) {
	s := newSource(t, map[string]string{"scripts/a.sh": "", "scripts/b/c.sh": "", "scripts/bad.sh": "", "scripts/bad.sh.yaml": "["})
	c, _, _ := load(t, s)
	sn := Snippet{Name: "x", Command: "sh {{script:a.sh}} | sh {{script:A.sh}} | sh {{script:gone.sh}} | sh {{script:gone.sh}}"}
	if got := c.MissingScripts(sn); !slices.Equal(got, []string{"A.sh", "gone.sh"}) {
		t.Errorf("got %q", got)
	}
	for _, place := range []func(StoredScript) string{nil, func(sc StoredScript) string { return "/there/" + sc.Path }} {
		if files, err := c.ScriptFiles(sn, place); !errors.Is(err, ErrNoScript) || files != nil {
			t.Errorf("got %v %v", files, err)
		}
	}
	// Pointed to other scripts it gives a call again.
	fixed, err := sn.WithScript("gone.sh", "b/c.sh")
	if err == nil {
		fixed, err = fixed.WithScript("A.sh", "bad.sh")
	}
	if err != nil || fixed.Command != "sh {{script:a.sh}} | sh {{script:bad.sh}} | sh {{script:b/c.sh}} | sh {{script:b/c.sh}}" || len(c.MissingScripts(fixed)) != 0 {
		t.Fatalf("got %q %v", fixed.Command, err)
	}
	if files, err := c.ScriptFiles(fixed, nil); err != nil || files["b/c.sh"] != s.file("scripts/b/c.sh") || len(files) != 3 {
		t.Errorf("got %q %v", files, err)
	}
	if files, err := c.ScriptFiles(fixed, func(sc StoredScript) string { return "/there/" + sc.Path }); err != nil || files["a.sh"] != "/there/a.sh" {
		t.Errorf("got %q %v", files, err)
	}
	// Also a reference in a place that is refused can be repaired, and an escaped one is text.
	odd := Snippet{Name: "x", Command: "sh '{{script:a.sh}}' # {{script:a.sh}}\necho \\{{script:a.sh}}"}
	if got, err := odd.WithScript("a.sh", "n.sh"); err != nil || got.Command != "sh '{{script:n.sh}}' # {{script:n.sh}}\necho \\{{script:a.sh}}" {
		t.Errorf("got %q %v", got.Command, err)
	}
	if _, err := sn.WithScript("a.sh", "x}}.sh"); err == nil {
		t.Error("a name that no reference can hold")
	}
	quoted := Snippet{Name: "x", Command: "echo `{{script:a.sh}} '\\{{script:b}}'`"}
	if got, err := quoted.WithScript("a.sh", "a`.sh"); err == nil {
		t.Errorf("another reference changed: %q", got.Command)
	}
}

// Files with awkward names are run from a snippet in every shell.
func TestReferencesRun(t *testing.T) {
	files := map[string]string{}
	for _, at := range awkwardScripts() {
		files["scripts/"+at] = "printf '%s' ran"
	}
	s := newSource(t, files)
	c, _, _ := load(t, s)
	dir := t.TempDir()
	all := shells(t)
	for i, at := range awkwardScripts() {
		sn := Snippet{Command: "sh {{script:" + at + "}} {{v}}"}
		scripts, err := c.ScriptFiles(sn, nil)
		if err != nil {
			t.Fatal(err)
		}
		line, _, err := Line(sn.Command, Values{Named: map[string]string{"v": "$(touch PWNED)"}, Scripts: scripts})
		if err != nil {
			t.Fatal(err)
		}
		shell := all[i%len(all)]
		if out, err := runIn(t, dir, nil, shell[0], append(slices.Clone(shell[1:]), "-c", line)...); err != nil || out != "ran" {
			t.Errorf("%v %s: got %q %v", shell, line, out, err)
		}
	}
}

// awkwardScripts are names of scripts that a shell or a program could mistake for something else.
func awkwardScripts() []string {
	return []string{"it's here.sh", "-n.sh", "--help", "+x.sh", "$(touch PWNED).sh", "`touch PWNED`.sh", "a; touch PWNED; .sh", "sub & dir/%PATH% !x!.sh",
		"'; touch PWNED; '.sh", " two  spaces.sh", "\u2019; touch PWNED; \u2019.sh", "{}.sh", "#x.sh", "a[1].sh", "~.sh"}
}
