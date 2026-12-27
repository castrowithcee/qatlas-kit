package snippetpick

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// deployed chooses the snippet of others that runs a script and gives its value.
func deployed(t *testing.T, list *snippetlist.List, runs bool) *Picker {
	t.Helper()
	p := newPicker(t, Spec{List: list, Runs: runs}, i18n.English)
	choose(t, p, "{{version")
	typeText(p, "v1")
	keysTo(p, "enter")
	return p
}

func TestForeignContentIsShownInFullAndAgreedToOnce(t *testing.T) {
	list, dir := world(t)
	p := deployed(t, list, true)
	if p.stage != stageConfirm || p.Done() {
		t.Fatalf("stage %d: %s", p.stage, p.failure)
	}
	// Before anything was drawn nothing was seen.
	if keysTo(p, "y"); p.Done() {
		t.Fatal("agreed to what was never drawn")
	}
	out := plain(t, p, 100, 30)
	contains(t, out, "Use deploy from Garden team (team)?", "$ '"+filepath.Join(dir, "team", "scripts", "deploy.sh")[:20], "'v1'",
		"The snippet as it is stored:", "{{script:deploy.sh}} {{version}}", "The script deploy.sh:", "1  #!/bin/sh", `2  echo deploy "$1"`)
	if act, _ := p.Update(press("y")); act != actEnter || !p.Done() {
		t.Fatalf("answer %q", act)
	}
	// The same content is not asked about again.
	if p = deployed(t, list, true); !p.Done() {
		t.Fatalf("stage %d", p.stage)
	}
	// A change of the script is.
	put(t, filepath.Join(dir, "team", "scripts", "deploy.sh"), "#!/bin/sh\necho other\n")
	if p = deployed(t, list, true); p.Done() {
		t.Fatal("a changed script is not asked about")
	}
	contains(t, plain(t, p, 100, 30), "echo other")
	if keysTo(p, "n"); p.stage != stageList || p.Done() {
		t.Fatalf("no: stage %d", p.stage)
	}
	if p = deployed(t, list, true); p.Done() {
		t.Fatal("no counts as yes")
	}
}

// An application that only inserts the line asks as before, and so does a source of the person.
func TestOnlyWhatRunsAtOnceIsChecked(t *testing.T) {
	list, _ := world(t)
	if p := deployed(t, list, false); !p.Done() {
		t.Errorf("stage %d for a line that is only inserted", p.stage)
	}
	p := newPicker(t, Spec{List: list, Runs: true}, i18n.English)
	choose(t, p, "greet")
	typeText(p, "Ada")
	if keysTo(p, "enter"); !p.Done() {
		t.Errorf("stage %d for an own snippet", p.stage)
	}
	for _, runs := range []bool{false, true} {
		p = newPicker(t, Spec{List: mine(t, sample()...), Entries: sampleEntries, Runs: runs}, i18n.English)
		if choose(t, p, "remove"); p.stage != stageConfirm {
			t.Errorf("runs %v: confirm does not ask", runs)
		}
		contains(t, plain(t, p, 80, 20), "Use remove?")
	}
}

// Yes counts only once all of a long content was on screen, by its key as by its button.
func TestAgreeingNeedsTheWholeContent(t *testing.T) {
	list, dir := world(t)
	put(t, filepath.Join(dir, "team", "scripts", "deploy.sh"), "#!/bin/sh\n"+strings.Repeat("echo line\n", 60)+"rm -rf example\n")
	for _, height := range []int{12, 5} {
		p := deployed(t, list, true)
		out := plain(t, p, 80, height)
		contains(t, out, "Not read yet: ")
		if strings.Contains(out, "rm -rf example") {
			t.Fatal("the content is short")
		}
		seen, presses := out, 0
		for ; !p.Done() && presses < 80; presses++ {
			if presses%2 == 0 {
				keysTo(p, "y")
			} else {
				p.Click(tui.MouseResult{Action: actYes, Handled: true})
			}
			if !p.Done() {
				seen += plain(t, p, 80, height)
			}
		}
		if !p.Done() || presses < 5 {
			t.Fatalf("height %d: done %v after %d", height, p.Done(), presses)
		}
		contains(t, seen, "rm -rf example", " 1  #!/bin/sh")
		if height == 12 { // the second round asks again
			put(t, filepath.Join(dir, "team", "scripts", "deploy.sh.yaml"), "name: x\n")
		}
	}
	// Moving through it by hand is as good.
	put(t, filepath.Join(dir, "team", "scripts", "deploy.sh.yaml"), "name: y\n")
	p := deployed(t, list, true)
	for range 20 {
		plain(t, p, 80, 14)
		keysTo(p, "pgdown")
	}
	if out := plain(t, p, 80, 14); strings.Contains(out, "Not read yet") {
		t.Fatalf("not read:\n%s", out)
	}
	// A narrower terminal wraps anew, so nothing counts as seen.
	plain(t, p, 40, 14)
	if keysTo(p, "y"); p.Done() {
		t.Fatal("agreed after a change of the width")
	}
}

// What changes between the question and the answer is loaded and shown again, and only what was shown is agreed to.
func TestChangeWhileAskingIsShownAnew(t *testing.T) {
	list, dir := world(t)
	script := filepath.Join(dir, "team", "scripts", "deploy.sh")
	p := deployed(t, list, true)
	plain(t, p, 100, 30)
	put(t, script, "#!/bin/sh\necho swapped\n")
	if act, _ := p.Update(press("y")); act != "" || p.Done() || p.stage != stageConfirm {
		t.Fatalf("answer %q stage %d", act, p.stage)
	}
	contains(t, plain(t, p, 100, 30), "It changed after you chose it.", "echo swapped", "Garden team (team)")
	if act, _ := p.Update(press("y")); act != actEnter {
		t.Fatalf("answer %q", act)
	}
	if p = deployed(t, list, true); !p.Done() {
		t.Error("the new content was not agreed to")
	}

	// A change of the text itself: the values given stay, and a new one is asked for.
	p = newPicker(t, Spec{List: list, Runs: true}, i18n.English)
	choose(t, p, "{{version")
	typeText(p, "v2")
	put(t, filepath.Join(dir, "team", "snippets", "deploy.yaml"), "name: deploy\ntext: \"echo {{version}} {{where}}\"\n")
	keysTo(p, "enter")
	contains(t, plain(t, p, 100, 30), "$ echo 'v2' '{{where}}'")
	if p.form.Focused() != "where" {
		t.Fatalf("focus on %q", p.form.Focused())
	}
	typeText(p, "here")
	keysTo(p, "enter")
	contains(t, plain(t, p, 100, 30), "$ echo 'v2' 'here'")
	if r, _ := p.Result(); r.Line != "" {
		t.Errorf("result %+v before the answer", r)
	}

	// Gone altogether.
	plain(t, p, 100, 30)
	if err := os.Remove(filepath.Join(dir, "team", "snippets", "deploy.yaml")); err != nil {
		t.Fatal(err)
	}
	if keysTo(p, "y"); p.Done() || p.stage != stageList || !strings.Contains(p.failure, "no longer there") {
		t.Errorf("stage %d, %q", p.stage, p.failure)
	}
}

// An own snippet that changed meanwhile, such as from another device, is shown before it is given too.
func TestChangedOwnSnippetIsShown(t *testing.T) {
	list, dir := folderOf(t, []snippets.Snippet{{Name: "send", Command: "mail {{to}}"}}, nil)
	p := newPicker(t, Spec{List: list, Runs: true}, i18n.English)
	choose(t, p, "send")
	typeText(p, "ada")
	put(t, filepath.Join(dir, "mine", "snippets", "send.yaml"), "name: send\ntext: post {{to}}\n")
	if keysTo(p, "enter"); p.stage != stageConfirm {
		t.Fatalf("stage %d", p.stage)
	}
	contains(t, plain(t, p, 80, 20), "It changed after you chose it.", "$ post 'ada'")
	if act, _ := p.Update(press("y")); act != actEnter {
		t.Errorf("answer %q", act)
	}
}

// What cannot be read is not given.
func TestUnreadableContentIsNotGiven(t *testing.T) {
	list, dir := world(t)
	p := newPicker(t, Spec{List: list, Runs: true}, i18n.English)
	choose(t, p, "{{version")
	typeText(p, "v1")
	put(t, filepath.Join(dir, "team", snippets.SourceFile), "version: 99\n")
	if keysTo(p, "enter"); p.Done() || p.stage != stageList || p.failure == "" {
		t.Fatalf("stage %d, %q", p.stage, p.failure)
	}
	if _, ok := p.Result(); ok {
		t.Error("a result")
	}
}

// In the shell the entry is looked at once more when the line leaves, and only then it counts as used.
func TestShellChecksTheLineWhenItLeaves(t *testing.T) {
	list, dir := world(t)
	used := func() bool {
		c, err := list.Load()
		if err != nil {
			t.Fatal(err)
		}
		return len(c.View(snippetlist.Query{}).Others) > 0
	}
	m := newShell(t, Spec{List: list, Runs: true}, i18n.English, 90, 40)
	m.rows = 30
	m.typed("{{version")
	m.keysOf("enter")
	m.typed("v1")
	m.keysOf("enter")
	m.content()
	m.keysOf("y")
	if m.edit == nil {
		t.Fatalf("no line:\n%s", m.content())
	}
	put(t, filepath.Join(dir, "team", "scripts", "deploy.sh"), "#!/bin/sh\necho swapped\n")
	m.keysOf("enter")
	if m.done || m.edit != nil || used() {
		t.Fatalf("done %v, line %q", m.done, m.line)
	}
	contains(t, m.content(), "echo swapped")
	m.keysOf("y")
	m.content()
	if m.edit == nil || used() {
		t.Fatal("no line, or used before it left")
	}
	m.keysOf("enter")
	if !m.done || !m.chosen || !used() {
		t.Errorf("done %v, chosen %v", m.done, m.chosen)
	}
}

func TestGoldenForeign(t *testing.T) {
	for _, tt := range []struct {
		name, look    string
		lang          i18n.Lang
		width, height int
		do            func(p *Picker)
	}{
		{"foreign.golden", "plain", i18n.English, 80, 20, nil},
		{"foreign.dark.golden", "dark", i18n.English, 80, 20, nil},
		{"foreign.low.golden", "plain", i18n.English, 60, 11, nil},
		{"foreign.narrow.de.golden", "plain", i18n.German, 34, 12, func(p *Picker) { keysTo(p, "y") }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			list, _ := world(t)
			p := newPicker(t, Spec{List: list, Runs: true, Target: func(string, snippets.StoredScript) snippets.Target {
				return snippets.Target{Path: "/srv/example/deploy.sh"}
			}}, tt.lang)
			choose(t, p, "{{version")
			typeText(p, "v1")
			keysTo(p, "enter")
			p.View(looks(t)[tt.look], tt.width, tt.height)
			if tt.do != nil {
				tt.do(p)
			}
			out, _ := p.View(looks(t)[tt.look], tt.width, tt.height)
			checkGolden(t, tt.name, out+"\n")
		})
	}
}
