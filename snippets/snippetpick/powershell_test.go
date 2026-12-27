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
