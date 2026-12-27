package snippetpick

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/tui"
)

func mixed() []snippets.Snippet {
	return []snippets.Snippet{
		{Name: "shlist", Command: "ls {}"},
		{Name: "pslist", Command: "Get-Item {} -Name", Shell: snippets.ShellPowerShell},
		{Name: "psecho", Command: `Write-Output {{what}}`, Shell: snippets.ShellPowerShell},
	}
}

// Only the snippets of the shell at the target are listed; without a shell that is sh.
func TestListsOnlyTheShellOfTheTarget(t *testing.T) {
	for shell, want := range map[string][]string{
		"": {"shlist"}, snippets.ShellSh: {"shlist"}, snippets.ShellPowerShell: {"psecho", "pslist"},
	} {
		p := newPicker(t, Spec{List: mine(t, mixed()...), Shell: shell}, i18n.English)
		if got := shown(p); !slices.Equal(got, want) {
			t.Errorf("shell %q lists %q, want %q", shell, got, want)
		}
	}
	keys := keymap(t, tui.CharsetASCII)
	if _, err := New(Spec{List: mine(t), Keys: exampleKeys(), Shell: "fish"}, keys, translator(t, i18n.English, keys)); err == nil {
		t.Error("an unknown shell is accepted")
	}
}

// A PowerShell snippet hands over the call of snippets.PowerShell and a line with quoted values.
func TestPowerShellResultKeepsValuesApart(t *testing.T) {
	p := newPicker(t, Spec{List: mine(t, mixed()...), Shell: snippets.ShellPowerShell}, i18n.English)
	choose(t, p, "psecho")
	typeText(p, "$(Write-Output PWNED); it's")
	if act, _ := p.Update(press("enter")); act != actEnter || !p.Done() {
		t.Fatalf("answer %q, done %v", act, p.Done())
	}
	r, _ := p.Result()
	if r.Script != "" || len(r.Args) == 0 || len(r.Env) != 1 || strings.Contains(strings.Join(r.Args, " "), "PWNED") {
		t.Errorf("script %q args %q env %q", r.Script, r.Args, r.Env)
	}
	if want := `Write-Output '$(Write-Output PWNED); it''s'`; r.Line != want {
		t.Errorf("line %q, want %q", r.Line, want)
	}
}

func TestSaveChoosesTheShell(t *testing.T) {
	file := newFile(t)
	f := newSaveForm(t, SaveSpec{File: file, Command: "Get-Item {}", Shell: snippets.ShellPowerShell}, i18n.English)
	fill(t, f, map[tui.FieldID]tui.FormValue{FieldName: text("ps")})
	if act, _ := f.Update(press("ctrl+s")); act != tui.ActionSave {
		t.Fatalf("answer %q", act)
	}
	if got := loaded(t, file); len(got) != 1 || got[0].Shell != snippets.ShellPowerShell {
		t.Errorf("saved %+v", got)
	}
	// The default writes no key.
	g := newFile(t)
	h := newSaveForm(t, SaveSpec{File: g, Command: "ls"}, i18n.English)
	fill(t, h, map[tui.FieldID]tui.FormValue{FieldName: text("sh")})
	h.Update(press("ctrl+s"))
	if got := loaded(t, g); len(got) != 1 || got[0].Shell != "" {
		t.Errorf("saved %+v", got)
	}
	// Quotes are judged by the chosen shell: a backtick quotes in sh, not in PowerShell.
	k := newSaveForm(t, SaveSpec{File: newFile(t), Command: "echo `{}`", Shell: snippets.ShellPowerShell}, i18n.English)
	fill(t, k, map[tui.FieldID]tui.FormValue{FieldName: text("x")})
	if act, _ := k.Update(press("ctrl+s")); act != tui.ActionSave {
		t.Errorf("PowerShell backtick refused: %q", act)
	}
}
