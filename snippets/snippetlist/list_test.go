package snippetlist

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func open(t *testing.T, dir string) *List {
	t.Helper()
	folder, err := snippetsync.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	l, err := New(folder)
	if err != nil {
		t.Fatal(err)
	}
	// A clock that always moves, as the one of some systems is coarse.
	at := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	l.now = func() time.Time { at = at.Add(time.Second); return at }
	return l
}

// three makes an own source and two of others.
func three(t *testing.T) (*List, string) {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "sources.yaml"), "version: 1\nsources:\n  - name: mine\n    own: true\n  - name: team\n  - name: web\n")
	for at, content := range map[string]string{
		"mine/snippets/zeta.yaml":     "name: Zeta\ntext: echo zeta\ntags: [misc]\n",
		"mine/snippets/alpha.yaml":    "name: Alpha\ntext: echo alpha\nos: [windows]\nshell: powershell\n",
		"mine/snippets/deploy.yaml":   "name: My deploy\ntext: echo mine\nreplaces: Team/Deploy\n",
		"team/snippets/deploy.yaml":   "name: Deploy\ntext: echo theirs\n",
		"team/snippets/backup.yaml":   "name: Backup\ntext: \"{{script:db.sh}} {{name}}\"\ntags: [db]\n",
		"team/snippets/note.yaml":     "name: Note\nkind: text\ntext: Hello Needle\nreplaces: web/status\n",
		"team/scripts/db.sh":          "#!/bin/sh\necho one\n",
		"team/scripts/db.sh.yaml":     "args: x\n",
		"web/snippets/status.yaml":    "name: Status\ntext: uptime\nos: [linux]\nreplaces: mine/zeta\n",
		"web/snippets/deploy.yaml":    "name: Web deploy\ntext: echo web\nreplaces: team/backup\n",
		"web/snippets/missing.yaml":   "name: Missing\ntext: \"{{script:no.sh}}\"\n",
		"web/snippets/confirmed.yaml": "name: Sure\ntext: ls\nconfirm: true\n",
	} {
		write(t, filepath.Join(dir, filepath.FromSlash(at)), content)
	}
	return open(t, dir), dir
}

func load(t *testing.T, l *List) *Collection {
	t.Helper()
	c, err := l.Load()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func names(entries []Entry) string {
	var out []string
	for _, e := range entries {
		out = append(out, e.Source+"/"+e.ID)
	}
	return strings.Join(out, " ")
}

func find(t *testing.T, c *Collection, key string) Entry {
	t.Helper()
	for _, e := range c.entries {
		if e.Source+"/"+e.ID == key {
			return e
		}
	}
	t.Fatalf("no entry %s", key)
	return Entry{}
}

func TestViewOrderSearchAndFilters(t *testing.T) {
	l, _ := three(t)
	c := load(t, l)
	v := c.View(Query{})
	if names(v.Own) != "mine/alpha mine/deploy mine/zeta" || len(v.Others) != 0 || v.Rest != 7 || v.Hidden != 0 {
		t.Fatalf("%s | %s | %d %d", names(v.Own), names(v.Others), v.Rest, v.Hidden)
	}
	for _, key := range []string{"web/status", "mine/zeta", "team/backup"} {
		if err := l.Used(find(t, c, key)); err != nil {
			t.Fatal(err)
		}
	}
	c = load(t, l)
	v = c.View(Query{})
	if names(v.Own) != "mine/zeta mine/alpha mine/deploy" || names(v.Others) != "team/backup web/status" || v.Rest != 5 {
		t.Fatalf("%s | %s | %d", names(v.Own), names(v.Others), v.Rest)
	}
	for search, want := range map[string]string{"needle": "team/note", "DB": "team/backup team/db.sh", "theirs": ""} {
		if got := c.View(Query{Search: search}); names(got.Others) != want || got.Rest != 0 {
			t.Errorf("%q: %s", search, names(got.Others))
		}
	}
	// An unknown system filters nothing, a known one hides what does not list it.
	v = c.View(Query{System: snippets.OSLinux})
	if names(v.Own) != "mine/zeta mine/deploy" || v.Hidden != 1 {
		t.Errorf("system: %s %d", names(v.Own), v.Hidden)
	}
	v = c.View(Query{Shell: snippets.ShellPowerShell})
	if names(v.Own) != "mine/alpha" || v.Hidden+v.Rest+len(v.Own)+len(v.Others) != 10 || v.Rest != 2 {
		t.Errorf("shell: %s %+v", names(v.Own), v)
	}
	v = c.View(Query{Source: "team", Tag: "db"})
	if names(v.Others) != "team/backup" || v.Hidden != 9 {
		t.Errorf("source: %s %d", names(v.Others), v.Hidden)
	}
	// A filter for a source or a tag shows what was never used too, the one for the system does not.
	v = c.View(Query{Source: "team"})
	if names(v.Others) != "team/backup team/db.sh team/note" || v.Rest != 0 {
		t.Errorf("source alone: %s %d", names(v.Others), v.Rest)
	}
	if names(c.View(Query{Search: "e"}).Others) != "team/backup web/status team/note web/confirmed web/deploy" {
		t.Errorf("order: %s", names(c.View(Query{Search: "e"}).Others))
	}
	if all := c.Entries(); len(all) != 10 || all[0].Key() != "mine/snippet/zeta" || all[3].Key() != "team/snippet/backup" {
		t.Errorf("entries: %s", names(all))
	}
	v = c.View(Query{Keep: func(e Entry) bool { return e.Own }})
	if v.Rest != 0 || v.Hidden != 0 {
		t.Errorf("keep: %+v", v)
	}
	if got := c.Tags(); !slices.Equal(got, []string{"db", "misc"}) {
		t.Errorf("tags: %v", got)
	}
	if got := c.Systems(); !slices.Equal(got, []string{"linux", "windows"}) {
		t.Errorf("systems: %v", got)
	}
	if got := c.Shells(); !slices.Equal(got, []string{"powershell", "sh"}) {
		t.Errorf("shells: %v", got)
	}
}

func TestConfirmationEndsWithEveryChange(t *testing.T) {
	l, dir := three(t)
	for _, key := range []string{"team/backup", "team/db.sh", "web/status"} {
		e := find(t, load(t, l), key)
		if ask, err := l.Check(e); !e.Unconfirmed || !ask || err != nil {
			t.Fatalf("%s: %v %v %v", key, e.Unconfirmed, ask, err)
		}
		if err := l.Confirm(e); err != nil {
			t.Fatal(err)
		}
		e = find(t, load(t, l), key)
		if ask, err := l.Check(e); e.Unconfirmed || ask || err != nil {
			t.Fatalf("%s confirmed: %v %v %v", key, e.Unconfirmed, ask, err)
		}
	}
	for at, content := range map[string]string{
		"team/scripts/db.sh":         "#!/bin/sh\necho two\n",
		"team/scripts/db.sh.yaml":    "args: y\n",
		"team/snippets/backup.yaml":  "name: Backup\ntext: \"{{script:db.sh}} {{name}} --force\"\n",
		"web/snippets/status.yaml":   "name: Status\ntext: uptime # new\n",
		"team/scripts/db.sh.yaml#rm": "",
	} {
		key := "team/backup"
		if strings.HasPrefix(at, "web/") {
			key = "web/status"
		}
		e := find(t, load(t, l), key)
		if err := l.Confirm(e); err != nil {
			t.Fatal(err)
		}
		if gone, ok := strings.CutSuffix(at, "#rm"); ok {
			if err := os.Remove(filepath.Join(dir, filepath.FromSlash(gone))); err != nil {
				t.Fatal(err)
			}
		} else {
			write(t, filepath.Join(dir, filepath.FromSlash(at)), content)
		}
		if ask, err := l.Check(e); !ask || !errors.Is(err, snippets.ErrChanged) {
			t.Errorf("%s: %v %v", at, ask, err)
		}
		// Confirming what was seen does not confirm what lies there now.
		if err := l.Confirm(e); err != nil {
			t.Fatal(err)
		}
		if !find(t, load(t, l), key).Unconfirmed {
			t.Errorf("%s: still confirmed", at)
		}
	}
	c := load(t, l)
	missing := find(t, c, "web/missing")
	if err := l.Confirm(missing); !errors.Is(err, ErrUnconfirmable) || !missing.Unconfirmed {
		t.Error("a missing script is confirmable")
	}
	if own := find(t, c, "mine/zeta"); own.Unconfirmed {
		t.Error("own is unconfirmed")
	}
	sure := find(t, c, "web/confirmed")
	if err := l.Confirm(sure); err != nil {
		t.Fatal(err)
	}
	if ask, err := l.Check(sure); !ask || err != nil {
		t.Error("confirm: true does not ask", err)
	}
}

func TestDamagedAndNewerFile(t *testing.T) {
	l, dir := three(t)
	at := filepath.Join(dir, "local", stateFile)
	e := find(t, load(t, l), "web/status")
	for _, broken := range []string{"{", "{}", `{"version":1,"entries":7}`} {
		write(t, at, broken)
		c := load(t, l)
		if c.Err == nil || !find(t, c, "web/status").Unconfirmed || len(c.View(Query{}).Own) != 3 {
			t.Fatalf("%q: %v", broken, c.Err)
		}
		if err := l.Confirm(e); err != nil {
			t.Fatal(err)
		}
		if c = load(t, l); c.Err != nil || find(t, c, "web/status").Unconfirmed {
			t.Fatalf("%q was not replaced: %v", broken, c.Err)
		}
	}
	if kept, err := os.ReadDir(filepath.Join(dir, "local", "backups")); err != nil || len(kept) == 0 {
		t.Error("the damaged file is gone", err)
	}
	newer := `{"version":2,"entries":{}}`
	write(t, at, newer)
	var tooNew *snippets.NewerError
	if err := l.Used(e); !errors.As(err, &tooNew) {
		t.Fatal(err)
	}
	c := load(t, l)
	if data, err := os.ReadFile(at); err != nil || string(data) != newer || !find(t, c, "web/status").Unconfirmed || c.Err == nil {
		t.Error("newer file", err)
	}
}

func TestFileIsPrivateAndBounded(t *testing.T) {
	l, dir := three(t)
	for i := range 3 {
		if err := l.change("x/snippet/"+strconv.Itoa(i), func(r *record, now time.Time) { r.Used = now }); err != nil {
			t.Fatal(err)
		}
	}
	at := filepath.Join(dir, "local", stateFile)
	if info, err := os.Stat(at); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Error(info, err)
	}
	full := `{"version":1,"entries":{`
	for i := range maxRecords {
		full += `"old/` + strconv.Itoa(i) + `":{"touched":"2001-01-01T00:00:00Z"},`
	}
	write(t, at, full+`"older":{}}}`)
	if err := l.Used(Entry{Source: "new", ID: "a", Snippet: &snippets.Stored{}}); err != nil {
		t.Fatal(err)
	}
	state, err := l.read()
	if _, older := state.Entries["older"]; err != nil || older || len(state.Entries) != maxRecords {
		t.Error(older, len(state.Entries), err)
	}
}

func TestTwoProcesses(t *testing.T) {
	const each = 10
	if dir := os.Getenv("SNIPPETLIST_DIR"); dir != "" {
		l := open(t, dir)
		for i := range each {
			e := Entry{Source: os.Getenv("SNIPPETLIST_SOURCE"), ID: strconv.Itoa(i), Snippet: &snippets.Stored{}}
			if err := l.Used(e); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	dir := t.TempDir()
	var running []*exec.Cmd
	for _, source := range []string{"a", "b"} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestTwoProcesses$")
		cmd.Env = append(os.Environ(), "SNIPPETLIST_DIR="+dir, "SNIPPETLIST_SOURCE="+source)
		cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		running = append(running, cmd)
	}
	for _, cmd := range running {
		if err := cmd.Wait(); err != nil {
			t.Error(err)
		}
	}
	state, err := open(t, dir).read()
	if err != nil || len(state.Entries) != 2*each {
		t.Fatal(len(state.Entries), err)
	}
}

func TestScriptsGivesWhatWasLoaded(t *testing.T) {
	l, dir := three(t)
	c := load(t, l)
	for _, key := range []string{"team/backup", "team/db.sh"} {
		got, err := l.Scripts(find(t, c, key))
		if err != nil || len(got) != 1 || got[0].Path != "db.sh" || string(got[0].Content) != "#!/bin/sh\necho one\n" {
			t.Errorf("%s: %v %v", key, got, err)
		}
	}
	if got, err := l.Scripts(find(t, c, "web/status")); err != nil || len(got) != 0 {
		t.Error(got, err)
	}
	if _, err := l.Scripts(find(t, c, "web/missing")); !errors.Is(err, snippets.ErrNoScript) {
		t.Error("missing", err)
	}
	write(t, filepath.Join(dir, "team", "scripts", "db.sh"), "#!/bin/sh\necho two\n")
	for _, key := range []string{"team/backup", "team/db.sh"} {
		if got, err := l.Scripts(find(t, c, key)); !errors.Is(err, snippets.ErrChanged) || got != nil {
			t.Errorf("%s changed: %v %v", key, got, err)
		}
	}
}

func TestLanguage(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "sources.yaml"), "version: 1\nsources:\n  - name: mine\n    own: true\n  - name: team\n")
	write(t, filepath.Join(dir, "mine/snippets/port.yaml"), "name: Who uses this port\ntext: echo {{port}}\ntranslations:\n  de:\n    name: Belegter Port\n")
	write(t, filepath.Join(dir, "mine/snippets/clean.yaml"), "name: Clean\ntext: echo\n")
	write(t, filepath.Join(dir, "team/scripts/db.sh"), "#!/bin/sh\n")
	write(t, filepath.Join(dir, "team/scripts/db.sh.yaml"), "translations:\n  de:\n    name: Sichern\n")
	l := open(t, dir)
	names := func(q Query) (out []string) {
		v := load(t, l).View(q)
		for _, e := range append(v.Own, v.Others...) {
			out = append(out, e.Name)
		}
		return out
	}
	all := Query{Tag: "", Source: "", Search: "e"}
	if got, want := names(all), []string{"Clean", "Who uses this port"}; !slices.Equal(got, want) {
		t.Errorf("without a language %q", got)
	}
	l.SetLanguage("de-AT")
	if got, want := names(all), []string{"Belegter Port", "Clean", "Sichern"}; !slices.Equal(got, want) {
		t.Errorf("in German %q", got)
	}
	for search, want := range map[string]string{"who uses": "Belegter Port", "belegt": "Belegter Port", "sichern": "Sichern", "db.sh": "Sichern"} {
		if got := names(Query{Search: search}); !slices.Equal(got, []string{want}) {
			t.Errorf("%q finds %q", search, got)
		}
	}

	// A person agrees to a content in every language, and what an application changes is the original.
	c := load(t, l)
	i := slices.IndexFunc(c.Entries(), func(e Entry) bool { return !e.Own })
	if err := l.Confirm(c.Entries()[i]); err != nil {
		t.Fatal(err)
	}
	l.SetLanguage("en")
	if ask, err := l.Check(load(t, l).Entries()[i]); ask || err != nil {
		t.Errorf("asks %v, %v", ask, err)
	}
	if sn := c.Sources[0].Contents.Snippets[1]; sn.Name != "Who uses this port" || len(sn.Translations) != 1 {
		t.Errorf("the contents hold %+v", sn)
	}
}
