package snippetpick

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// world is an own source and two of others: with a script, a text, a command of several lines, a missing script and
// another system.
func world(t *testing.T) (*snippetlist.List, string) {
	t.Helper()
	list, dir := folderOf(t, []snippets.Snippet{
		{Name: "greet", Command: "echo hello {{who}}", Tags: []string{"demo"}},
		{Name: "sweep", Command: "cd /tmp/example\nls\nrm -- {}", Tags: []string{"cleanup", "files"}},
	}, map[string]map[string]string{
		"team": {
			snippets.SourceFile:     "version: 1\nname: Garden team\n",
			"snippets/deploy.yaml":  "name: deploy\ntext: \"{{script:deploy.sh}} {{version}}\"\ntags: [demo]\n",
			"snippets/note.yaml":    "name: handover\nkind: text\ntext: |\n  What is done, {{who}}?\n  What is open?\n",
			"snippets/gone.yaml":    "name: tidy\ntext: \"{{script:no/such.sh}} -a\"\n",
			"snippets/clip.yaml":    "name: clip\ntext: clip.exe\nos: [windows]\n",
			"scripts/deploy.sh":     "#!/bin/sh\necho deploy \"$1\"\n",
			"scripts/water.sh":      "#!/bin/sh\necho water \"$1\"\n",
			"scripts/water.sh.yaml": "name: water the beds\nargs: \"{{bed}} --slow\"\n",
		},
		"web": {"snippets/up.yaml": "name: up\ntext: uptime\n"},
	})
	return list, dir
}

func worldSpec(t *testing.T) Spec {
	t.Helper()
	list, _ := world(t)
	return Spec{List: list, Entries: sampleEntries, System: snippets.OSLinux, Keys: editKeys()}
}

// row is the drawn row that holds text.
func row(t *testing.T, view, text string) string {
	t.Helper()
	for _, l := range strings.Split(view, "\n") {
		if strings.Contains(l, text) {
			return l
		}
	}
	t.Fatalf("no row with %q in\n%s", text, view)
	return ""
}

func keysTo(p *Picker, names ...string) (act tui.ActionID, handled bool) {
	for _, n := range names {
		act, handled = p.Update(press(n))
	}
	return act, handled
}

func TestGoldenSources(t *testing.T) {
	for _, tt := range []struct {
		name, look    string
		lang          i18n.Lang
		width, height int
		do            func(p *Picker)
	}{
		{"sources.golden", "plain", i18n.English, 90, 16, nil},
		{"sources.search.golden", "plain", i18n.English, 90, 20, func(p *Picker) { typeText(p, "e") }},
		{"sources.search.dark.golden", "dark", i18n.English, 90, 20, func(p *Picker) { typeText(p, "e") }},
		{"sources.search.de.golden", "plain", i18n.German, 90, 20, func(p *Picker) { typeText(p, "e") }},
		{"sources.search.narrow.golden", "plain", i18n.English, 34, 18, func(p *Picker) { typeText(p, "e") }},
		{"sources.values.golden", "plain", i18n.English, 90, 16, func(p *Picker) { keysTo(p, "tab", "enter") }},
		{"sources.filter.golden", "plain", i18n.English, 90, 16, func(p *Picker) { keysTo(p, "tab", "right", "right") }},
		{"sources.filter.narrow.golden", "plain", i18n.English, 34, 12, func(p *Picker) {
			p.View(tui.Styles{}, 34, 12)
			keysTo(p, "tab", "enter", "right")
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := newPicker(t, worldSpec(t), tt.lang)
			p.View(looks(t)[tt.look], tt.width, tt.height)
			if tt.do != nil {
				tt.do(p)
			}
			out, _ := p.View(looks(t)[tt.look], tt.width, tt.height)
			checkGolden(t, tt.name, out+"\n")
		})
	}
}

// The sections stand in the order of the list, without a search only with what was used, and the search finds all.
func TestSectionsAndCounts(t *testing.T) {
	list, _ := world(t)
	p := newPicker(t, Spec{List: list, System: snippets.OSLinux}, i18n.English)
	if got := shown(p); !slices.Equal(got, []string{"greet", "sweep"}) {
		t.Fatalf("shown %v", got)
	}
	contains(t, plain(t, p, 100, 20), "Found by search only: 6.", "Hidden by filters: 1.")
	choose(t, p, "uptime")
	if !p.Done() {
		t.Fatal("not done")
	}
	// What was used stands in the list from then on.
	p = newPicker(t, Spec{List: list, System: snippets.OSLinux}, i18n.English)
	if got := shown(p); !slices.Equal(got, []string{"greet", "sweep", "up"}) {
		t.Fatalf("shown %v", got)
	}
	out := plain(t, p, 100, 20)
	contains(t, out, "Found by search only: 5.")
	if strings.Contains(out, "Garden team") {
		t.Errorf("a source without a row has a section:\n%s", out)
	}
	typeText(p, "e")
	out = plain(t, p, 100, 24)
	if a, b, c := strings.Index(out, "mine"), strings.Index(out, "Garden team (team)"), strings.Index(out, "web"); a < 0 || b < a || c < b {
		t.Errorf("sections at %d %d %d:\n%s", a, b, c, out)
	}
	contains(t, out, "cd /tmp/example +2", "What is done, {{who}}? +1", "water.sh {{bed}} --slow")
	if strings.Contains(out, "clip.exe") || strings.Contains(out, "Found by search only") {
		t.Errorf("the system does not filter, or the search leaves a rest:\n%s", out)
	}
	// An unknown system filters nothing and has no filter.
	p = newPicker(t, Spec{List: list}, i18n.English)
	typeText(p, "clip")
	if got := shown(p); !slices.Equal(got, []string{"clip"}) || strings.Contains(plain(t, p, 100, 20), "System:") {
		t.Errorf("shown %v", got)
	}
}

func TestFiltersByKeyboard(t *testing.T) {
	p := newPicker(t, worldSpec(t), i18n.English)
	plain(t, p, 100, 20)
	// The keys of the filters type nothing, and a typed character goes to the search from everywhere.
	keysTo(p, "tab", "right", "right")
	if got := shown(p); !slices.Equal(got, []string{"deploy", "deploy.sh", "handover", "tidy", "water the beds"}) || p.list.Query() != "" {
		t.Fatalf("source: %v, search %q", got, p.list.Query())
	}
	contains(t, plain(t, p, 100, 20), "Source: Garden team (team)")
	typeText(p, "dep")
	if got := shown(p); !slices.Equal(got, []string{"deploy", "deploy.sh"}) || p.list.Query() != "dep" {
		t.Fatalf("source and search: %v, search %q", got, p.list.Query())
	}
	keysTo(p, "esc")
	// A list of values has a search of its own, and enter takes the value and leads back to the rows.
	plain(t, p, 100, 20)
	keysTo(p, "tab", "tab", "enter")
	typeText(p, "dem")
	keysTo(p, "enter")
	if got := shown(p); !slices.Equal(got, []string{"deploy"}) || p.list.Query() != "" || p.Unfolded() {
		t.Fatalf("source and tag: %v, search %q", got, p.list.Query())
	}
	// Each filter goes alone.
	keysTo(p, "tab", "left", "left")
	if got := shown(p); !slices.Equal(got, []string{"greet", "deploy"}) {
		t.Fatalf("tag alone: %v", got)
	}
	keysTo(p, "tab", "left", "left", "tab", "right")
	contains(t, plain(t, p, 100, 20), "System: all", "Found by search only: 7.")
	keysTo(p, "left", "esc")
	contains(t, plain(t, p, 100, 20), "System: Linux", "Found by search only: 6.")
	if act, _ := p.Update(press("esc")); act != tui.ActionBack {
		t.Errorf("back answers %q", act)
	}
}

func TestFiltersByMouse(t *testing.T) {
	p := newPicker(t, worldSpec(t), i18n.English)
	click := func(text string) {
		t.Helper()
		out, targets := p.View(looks(t)["plain"], 100, 20)
		for y, l := range strings.Split(out, "\n") {
			if x := strings.Index(l, text); x >= 0 {
				r := tui.NewMouseMap(targets, true, nil).Handle(clickAt(x+1, y))
				if p.Click(r); !r.Handled {
					t.Fatalf("no target at %q", text)
				}
				return
			}
		}
		t.Fatalf("no %q in\n%s", text, out)
	}
	click("Source: all")
	if !p.Unfolded() {
		t.Fatal("no list of values")
	}
	click("web")
	if got := shown(p); !slices.Equal(got, []string{"up"}) {
		t.Fatalf("shown %v", got)
	}
	click("Source: web")
	click("+ web") // the value in force
	click("Source: web")
	click("  all  ")
	click("System: Linux")
	click("    all")
	contains(t, plain(t, p, 100, 20), "Source: all", "System: all")
	click("sweep")
	if id, _ := p.list.Selected(); id != "mine/snippet/sweep" {
		t.Errorf("marked %q", id)
	}
}

// A filter that changes nothing is not offered.
func TestOnlyFiltersThatDoSomething(t *testing.T) {
	p := newPicker(t, Spec{List: mine(t, snippets.Snippet{Name: "a", Command: "ls", Tags: []string{"x"}}), System: snippets.OSLinux}, i18n.English)
	out := plain(t, p, 100, 20)
	for _, field := range []string{"Source:", "Tag:", "System:", "filter"} {
		if strings.Contains(out, field) {
			t.Errorf("%q in\n%s", field, out)
		}
	}
	if _, handled := p.Update(press("tab")); handled {
		t.Error("tab leads to no filter")
	}
}

// What the pattern or the shell rules out is not counted.
func TestKeepRulesOutOfTheCounts(t *testing.T) {
	list, _ := folderOf(t, nil, map[string]map[string]string{"web": {
		"snippets/a.yaml": "name: a\ntext: ls {}\nfiles: '*.nope'\n",
		"snippets/b.yaml": "name: b\ntext: Get-Item\nshell: powershell\n",
		"snippets/c.yaml": "name: c\ntext: ls\n",
	}})
	p := newPicker(t, Spec{List: list, Entries: sampleEntries, Keys: editKeys()}, i18n.English)
	contains(t, plain(t, p, 100, 20), "Found by search only: 1.", "Press F6")
}

func TestScriptGivesItsCall(t *testing.T) {
	list, dir := world(t)
	p := newPicker(t, Spec{List: list}, i18n.English)
	choose(t, p, "water")
	screen := plain(t, p, 100, 20)
	contains(t, screen, "water the beds from Garden team (team)")
	contains(t, strings.Join(strings.Fields(screen), ""), "water.sh''{{bed}}''--slow'") // a long path wraps the line
	typeText(p, "a b")
	keysTo(p, "enter")
	r, ok := p.Result()
	if !ok || r.Entry.Name != "water the beds" {
		t.Fatalf("result %+v", r)
	}
	file := filepath.Join(dir, "team", "scripts", "water.sh")
	if !slices.Equal(r.Args[len(r.Args)-3:], []string{file, "a b", "--slow"}) || r.Program == "" || r.Script != "" {
		t.Errorf("program %q args %q", r.Program, r.Args)
	}
	if !strings.HasSuffix(r.Line, " '"+file+"' 'a b' '--slow'") || r.ListAt != -1 {
		t.Errorf("line %q", r.Line)
	}
}

func TestTextGivesOnlyALine(t *testing.T) {
	list, _ := world(t)
	p := newPicker(t, Spec{List: list}, i18n.English)
	choose(t, p, "handover")
	typeText(p, "it's $HOME")
	keysTo(p, "enter")
	if r, _ := p.Result(); r.Line != "What is done, it's $HOME?\nWhat is open?\n" || r.Script+r.Program != "" || r.Args != nil {
		t.Errorf("result %+v", r)
	}
}

// On another computer a script runs from where the application says it lies, and without that not at all.
func TestTargetPlacesScripts(t *testing.T) {
	other := snippets.OSMacOS
	if snippets.SystemHere() == other {
		other = snippets.OSLinux
	}
	list, _ := world(t)
	take := func(spec Spec, name string) *Picker {
		p := newPicker(t, spec, i18n.English)
		choose(t, p, name)
		typeText(p, "v1")
		keysTo(p, "enter")
		return p
	}
	target := func(source string, sc snippets.StoredScript) snippets.Target {
		return snippets.Target{Path: "/srv/" + source + "/" + sc.Path}
	}
	spec := Spec{List: list, System: other, Target: target}
	if r, _ := take(spec, "}} {{version").Result(); r.Line != "'/srv/team/deploy.sh' 'v1'" {
		t.Errorf("line %q", r.Line)
	}
	if r, _ := take(spec, "water").Result(); !strings.Contains(r.Line, "'/srv/team/water.sh' 'v1' '--slow'") {
		t.Errorf("line %q", r.Line)
	}
	spec.Target = nil
	for _, name := range []string{"}} {{version", "water"} {
		if p := take(spec, name); p.Done() || !strings.Contains(p.failure, "cannot be used") {
			t.Errorf("%s: done %v, %q", name, p.Done(), p.failure)
		}
	}
}

func TestMissingScriptWarnsAndGivesNoCall(t *testing.T) {
	for _, runs := range []bool{false, true} {
		list, _ := world(t)
		p := newPicker(t, Spec{List: list, Runs: runs}, i18n.English)
		typeText(p, "tidy")
		contains(t, row(t, plain(t, p, 120, 20), "tidy  "), "! script missing: no/such.sh")
		if act, _ := p.Update(press("enter")); act != "" || p.Done() || p.stage != stageList {
			t.Fatalf("answer %q stage %d", act, p.stage)
		}
		contains(t, plain(t, p, 120, 20), "Garden team (team) does not hold the script no/such.sh")
	}
}

// A source that cannot be read, a damaged file and a damaged file of use leave the rest usable and are named.
func TestDamagedPartsHideNothingElse(t *testing.T) {
	list, dir := world(t)
	put(t, filepath.Join(dir, "web", snippets.SourceFile), "version: 99\n")
	put(t, filepath.Join(dir, "team", "snippets", "note.yaml"), "name: [\n")
	put(t, filepath.Join(dir, "local", "usage.json"), "{")
	p := newPicker(t, Spec{List: list}, i18n.English)
	out := strings.Join(strings.Fields(plain(t, p, 400, 20)), " ")
	contains(t, out, "Sources that cannot be read: 1, such as web:", "Files left out: 1, such as Garden team (team), snippets/note.yaml:",
		"not known:", "greet", "Found by search only:")
	choose(t, p, "greet")
	typeText(p, "Ada")
	if act, _ := p.Update(press("enter")); act != actEnter {
		t.Fatalf("answer %q", act)
	}
	// A file of use that cannot be written keeps nothing back either.
	list, dir = world(t)
	put(t, filepath.Join(dir, "local", "usage.json"), `{"version":99}`)
	p = newPicker(t, Spec{List: list}, i18n.English)
	choose(t, p, "uptime")
	if !p.Done() {
		t.Error("no result")
	}
}

// No text of a source reaches the terminal as a control character, wherever it stands.
func TestHostileSourcesAreDrawnEscaped(t *testing.T) {
	bad := "\\x1b[2J\\u202e"
	list, _ := folderOf(t, sample(), map[string]map[string]string{"evil": {
		snippets.SourceFile:  "version: 1\nname: \"My \u202e snippets\"\n",
		"snippets/a.yaml":    "name: \"na\u202eme\"\ntext: \"echo \u202e {{x}} {{script:a.sh}}\\nls\"\ntags: [\"t\u202eag\"]\nos: [linux]\nconfirm: true\n",
		"snippets/bad.yaml":  "name: \"" + bad + "\"\ntext: ls\n",
		"snippets/miss.yaml": "name: miss\ntext: \"{{script:mi\u202ess}}\"\n",
		"scripts/a.sh":       "#!/bin/sh\n\x1b[2J\u202e\techo \xff\n",
	}})
	system := snippets.OSLinux
	p := newPicker(t, Spec{List: list, Runs: true, System: system, Target: func(string, snippets.StoredScript) snippets.Target {
		return snippets.Target{Path: "/srv/a.sh"}
	}}, i18n.English)
	seen := ""
	look := func() {
		out, _ := p.View(looks(t)["dark"], 100, 30)
		seen += out
	}
	typeText(p, "s")
	look()
	keysTo(p, "tab", "enter")
	look()
	keysTo(p, "esc", "esc", "esc")
	choose(t, p, "miss")
	look()
	keysTo(p, "esc")
	choose(t, p, "{{x}} {{script:a")
	look()
	typeText(p, "v")
	keysTo(p, "enter")
	look()
	if p.stage != stageConfirm {
		t.Fatalf("stage %d: %s", p.stage, p.failure)
	}
	for _, c := range []string{"\x1b[2J", "\u202e"} {
		if strings.Contains(seen, c) {
			t.Errorf("%q reaches the terminal", c)
		}
	}
	contains(t, seen, `\xff`, `\x1b[2J`)
}
