package favorites_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/favorites"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func open(t *testing.T, content string, opts favorites.Options) *favorites.List {
	t.Helper()
	path := filepath.Join(t.TempDir(), "favorites.yaml")
	if content != "" {
		must(t, os.WriteFile(path, []byte(content), 0o600))
	}
	l, err := favorites.Open(path, opts)
	must(t, err)
	return l
}

func read(t *testing.T, l *favorites.List) string {
	t.Helper()
	data, err := os.ReadFile(l.Path())
	must(t, err)
	return string(data)
}

const sample = `version: 1
# shared between devices
extra: kept # top
favorites:
  # the logs
  - host: web1
    path: /var/log
    kind: folder
    name: Logs # often
    colour: red
  - path: "~"
    kind: folder
    tags:
      - home
  - host: web2
    path: /etc/hosts
    kind: file
`

func TestChangesKeepEverythingElse(t *testing.T) {
	const (
		logs  = "  # the logs\n  - host: web1\n    path: /var/log\n    kind: folder\n    name: Logs # often\n    colour: red\n"
		home  = "  - path: \"~\"\n    kind: folder\n    tags:\n      - home\n"
		hosts = "  - host: web2\n    path: /etc/hosts\n    kind: file\n"
		head  = "version: 1\n# shared between devices\nextra: kept # top\nfavorites:\n"
	)
	if head+logs+home+hosts != sample {
		t.Fatal("the parts differ from the sample")
	}
	homeAt := favorites.Location{Path: "~"}
	for name, c := range map[string]struct {
		change func(*favorites.List) error
		want   string
	}{
		"nothing": {func(l *favorites.List) error { return l.Remove(favorites.Location{Path: "/none"}) }, sample},
		"add": {func(l *favorites.List) error {
			return l.Set(favorites.Place{Home: "/home/me", Path: "/home/me/www"}, favorites.Folder, "www", []string{"web"})
		}, sample + "  - path: ~/www\n    kind: folder\n    tags:\n      - web\n"},
		"change": {func(l *favorites.List) error {
			return l.Change(favorites.Location{Host: "web1", Path: "/var/log"}, "All logs", nil)
		}, strings.Replace(sample, "name: Logs # often", "name: All logs # often", 1)},
		"remove": {func(l *favorites.List) error { return l.Remove(homeAt) }, head + logs + hosts},
		"move":   {func(l *favorites.List) error { return l.Move(homeAt, -5) }, head + home + logs + hosts},
		"down":   {func(l *favorites.List) error { return l.Move(favorites.Location{Host: "web1", Path: "/var/log"}, 9) }, head + home + hosts + logs},
	} {
		l := open(t, sample, favorites.Options{})
		must(t, c.change(l))
		if got := read(t, l); got != c.want {
			t.Errorf("%s:\n%s", name, got)
		}
	}
}

func TestNewFileAndEmptied(t *testing.T) {
	l := open(t, "", favorites.Options{})
	if all, err := l.Load(); err != nil || all != nil {
		t.Fatalf("got %v, %v", all, err)
	}
	must(t, l.Remove(favorites.Location{Path: "/x"}))
	if _, err := os.Stat(l.Path()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a change of nothing wrote: %v", err)
	}
	must(t, l.Set(favorites.Place{Path: "/x"}, favorites.SingleFile, " ", nil))
	must(t, l.Remove(favorites.Location{Path: "/x"}))
	if got := read(t, l); got != "version: 1\nfavorites: []\n" {
		t.Errorf("got %q", got)
	}
}

// "~" means the home of the host of the entry.
func TestHomesOfTwoHosts(t *testing.T) {
	l := open(t, "", favorites.Options{})
	a, b := favorites.Place{Host: "a", Home: "/home/me", Path: "/home/me/www"}, favorites.Place{Host: "b", Home: "/root", Path: "/root/www"}
	must(t, l.Set(a, favorites.Folder, "www", []string{"web"}))
	must(t, l.Set(b, favorites.Folder, "Root web", nil))
	must(t, l.Set(b, favorites.SingleFile, "Web", nil))
	all, err := l.Load()
	must(t, err)
	want := []favorites.Favorite{{Location: favorites.Location{Host: "a", Path: "~/www"}, Kind: favorites.Folder, Tags: []string{"web"}},
		{Location: favorites.Location{Host: "b", Path: "~/www"}, Kind: favorites.Folder, Name: "Web"}}
	if !reflect.DeepEqual(all, want) {
		t.Fatalf("got %+v", all)
	}
	if f, ok, err := l.At(a); err != nil || !ok || f.Title() != "www" {
		t.Errorf("got %+v, %v, %v", f, ok, err)
	}
	if _, ok, _ := l.At(favorites.Place{Host: "b", Home: "/root", Path: "/home/me/www"}); ok {
		t.Error("the home of another host counts")
	}
}

func TestSameHost(t *testing.T) {
	short := func(host string) string {
		_, h, ok := strings.Cut(host, "@")
		if !ok {
			return host
		}
		return h
	}
	l := open(t, "favorites:\n  - {host: web, path: /x}\n  - {host: me@web, path: /x}\n", favorites.Options{
		SameHost: func(a, b string) bool { return short(a) == short(b) },
	})
	must(t, l.Set(favorites.Place{Host: "other@web", Path: "/x"}, favorites.Folder, "mine", nil))
	all, err := l.Load()
	must(t, err)
	if len(all) != 2 || all[0].Name != "mine" || all[1].Name != "" {
		t.Errorf("got %+v", all)
	}
	literal, err := favorites.Open(l.Path(), favorites.Options{})
	must(t, err)
	if _, ok, _ := literal.At(favorites.Place{Host: "other@web", Path: "/x"}); ok {
		t.Error("nil is not literal")
	}
}

func TestEditsByHand(t *testing.T) {
	for name, c := range map[string]struct {
		text   string
		change func(*favorites.List) error
		want   string
	}{
		"alias": {"favorites:\n  - &a {path: /x}\n  - *a\n", func(l *favorites.List) error {
			return l.Change(favorites.Location{Path: "/x"}, "mine", nil)
		}, "favorites:\n  - {path: /x, name: mine}\n  - {path: /x, name: mine}\n"},
		"double": {"favorites:\n  - path: /x # one\n  - path: /y\n  - path: /x # two\n", func(l *favorites.List) error {
			return l.Remove(favorites.Location{Path: "/y"})
		}, "favorites:\n  - path: /x # one\n  - path: /x # two\n"},
		"comments alone": {"# only a note\n", func(l *favorites.List) error {
			return l.Set(favorites.Place{Path: "/x"}, favorites.Folder, "", nil)
		}, ""},
	} {
		l := open(t, c.text, favorites.Options{})
		must(t, c.change(l))
		got := read(t, l)
		if c.want == "" {
			if !strings.Contains(got, "# only a note") || !strings.Contains(got, "path: /x") {
				t.Errorf("%s:\n%s", name, got)
			}
		} else if got != "version: 1\n"+c.want {
			t.Errorf("%s:\n%s", name, got)
		}
	}
}

func TestRefusedFilesStayUntouched(t *testing.T) {
	bomb := "favorites: []\na0: &a0 [x, x, x, x, x, x, x, x, x, x]\n"
	for i := 1; i < 8; i++ {
		bomb += fmt.Sprintf("a%d: &a%d [%s*a%d]\n", i, i, strings.Repeat(fmt.Sprintf("*a%d, ", i-1), 9), i-1)
	}
	for name, text := range map[string]string{
		"syntax":        "favorites: [\n",
		"not a mapping": "- path: /a\n",
		"two documents": "favorites: []\n---\nfavorites: []\n",
		"damaged tail":  "favorites: []\n---\n[\n",
		"key twice":     "favorites: []\nfavorites: []\n",
		"unknown twice": "favorites:\n  - path: /a\n    x: {a: 1, a: 2}\n",
		"merge key":     "base: &b {path: /a}\nfavorites:\n  - {<<: *b}\n",
		"self alias":    "x: &x [*x]\nfavorites: []\n",
		"alias bomb":    bomb,
		"no path":       "favorites:\n  - host: web1\n",
		"empty entry":   "favorites:\n  -\n",
		"empty tag":     "favorites:\n  - {path: /a, tags: [~]}\n",
		"text entry":    "favorites:\n  - /a\n",
		"kind":          "favorites:\n  - {path: /a, kind: socket}\n",
		"many entries":  "favorites:\n" + strings.Repeat("  - path: /a\n", favorites.MaxEntries+1),
		"too large":     "favorites: []\n#" + strings.Repeat("a", favorites.MaxFileBytes) + "\n",
		"version word":  "version: one\n",
		"version zero":  "version: 0\n",
		"newer":         "version: 2\nfavorites: []\n",
	} {
		l := open(t, text, favorites.Options{})
		check := func(err error) {
			t.Helper()
			var broken *favorites.FormatError
			var newer *favorites.NewerError
			if name == "newer" && !errors.As(err, &newer) || name != "newer" && !errors.As(err, &broken) {
				t.Errorf("%s: got %v", name, err)
			}
		}
		all, err := l.Load()
		check(err)
		if all != nil {
			t.Errorf("%s: got entries", name)
		}
		check(l.Set(favorites.Place{Path: "/new"}, favorites.Folder, "", nil))
		check(l.Remove(favorites.Location{Path: "/a"}))
		if read(t, l) != text {
			t.Errorf("%s: the file changed", name)
		}
	}
}

func TestRefusedInput(t *testing.T) {
	l := open(t, sample, favorites.Options{})
	for name, err := range map[string]error{
		"no path": l.Set(favorites.Place{}, favorites.Folder, "", nil),
		"kind":    l.Set(favorites.Place{Path: "/a"}, "socket", "", nil),
	} {
		if err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
	if read(t, l) != sample {
		t.Error("the file changed")
	}
}

// A file system allows names that no person would type, and one of them must not make the whole list unreadable.
func TestOddNames(t *testing.T) {
	l := open(t, sample, favorites.Options{})
	odd := []string{"/a\nb", "/a\x1b[31m", "/\xff\xfe", "/null", "/" + strings.Repeat("a", 5000)}
	for _, path := range odd {
		must(t, l.Set(favorites.Place{Path: path}, favorites.SingleFile, "", nil))
	}
	must(t, l.Change(favorites.Location{Path: "~"}, "home", nil))
	all, err := l.Load()
	must(t, err)
	if len(all) != 3+len(odd) {
		t.Fatalf("got %d favorites", len(all))
	}
	for i, path := range odd {
		if all[3+i].Path != path {
			t.Errorf("got %q, want %q", all[3+i].Path, path)
		}
	}
}

func TestParseTags(t *testing.T) {
	if got := favorites.ParseTags(" web, db  web,,x "); !reflect.DeepEqual(got, []string{"web", "db", "x"}) {
		t.Errorf("got %q", got)
	}
}

const each = 15

func TestTwoProcessesLoseNothing(t *testing.T) {
	l := open(t, sample, favorites.Options{})
	var wg sync.WaitGroup
	for _, name := range []string{"a", "b"} {
		wg.Go(func() {
			cmd := exec.Command(os.Args[0], "-test.run=^TestWorker$")
			cmd.Env = append(os.Environ(), "FAVORITES_TEST_FILE="+l.Path(), "FAVORITES_TEST_NAME="+name)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("worker %s: %v: %s", name, err, out)
			}
		})
	}
	wg.Wait()
	all, err := l.Load()
	must(t, err)
	if len(all) != 3+2*each {
		t.Errorf("got %d favorites", len(all))
	}
	for _, want := range []string{"# the logs", "colour: red", "extra: kept # top"} {
		if !strings.Contains(read(t, l), want) {
			t.Errorf("lost %q", want)
		}
	}
}

func TestWorker(t *testing.T) {
	path := os.Getenv("FAVORITES_TEST_FILE")
	if path == "" {
		return
	}
	l, err := favorites.Open(path, favorites.Options{})
	must(t, err)
	for i := range each {
		p := favorites.Place{Path: fmt.Sprintf("/%s/%d", os.Getenv("FAVORITES_TEST_NAME"), i)}
		must(t, l.Set(p, favorites.Folder, "", nil))
	}
}
