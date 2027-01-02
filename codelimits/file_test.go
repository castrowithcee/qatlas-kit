package codelimits_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/codelimits"
)

const sample = `# shared between devices
version: 1
extra: kept # top
limits:
  # for everyone
  lines-code: 600 # roomy
  future-rule: 3
projects:
  /home/me/shop:
    colour: red
    exceptions:
      - path: a.go # the big one
        rule: lines-code
        limit: 900
        reason: tables
        owner: me
`

func TestChangesKeepEverythingElse(t *testing.T) {
	s := open(t, sample)
	must(t, s.SetLimit(ctx, "", codelimits.LinesCode, 700))
	if got, want := text(t, s), strings.Replace(sample, "600 # roomy", "700 # roomy", 1); got != want {
		t.Fatalf("set:\n%s", got)
	}
	must(t, s.SetException(ctx, shop, codelimits.Exception{Target: codelimits.Target{Path: "a.go"}, Rule: codelimits.LinesCode, Limit: codelimits.Off, Reason: "tables"}))
	want := strings.NewReplacer("600 # roomy", "700 # roomy", "limit: 900", "limit: off").Replace(sample)
	if got := text(t, s); got != want {
		t.Fatalf("exception:\n%s", got)
	}
	must(t, s.SetSwitch(ctx, "/srv/b", codelimits.Display, false))
	must(t, s.ResetSwitch(ctx, "/srv/b", codelimits.Display))
	must(t, s.ResetLimit(ctx, "", codelimits.LinesMarkdown))
	must(t, s.SetLimit(ctx, "", codelimits.LinesCode, 700))
	if got := text(t, s); got != want {
		t.Fatalf("no change left a trace:\n%s", got)
	}
}

func TestNothingToChangeDoesNotWrite(t *testing.T) {
	const odd = "limits: {lines-code:    5}\n"
	s := open(t, odd)
	must(t, s.SetLimit(ctx, "", codelimits.LinesCode, 5))
	must(t, s.ResetSwitch(ctx, shop, codelimits.Display))
	if text(t, s) != odd {
		t.Errorf("rewritten: %q", text(t, s))
	}
}

func TestNewAndCommentOnlyFile(t *testing.T) {
	s, err := codelimits.Open(filepath.Join(t.TempDir(), "new", "limits.yaml"))
	must(t, err)
	if c := load(t, s); len(c.Projects) != 0 || len(c.Limits) != 0 {
		t.Fatalf("missing file: %+v", c)
	}
	must(t, s.SetLimit(ctx, shop, codelimits.LinesCode, 5))
	if got := text(t, s); got != "version: 1\nprojects:\n  /home/me/shop:\n    limits:\n      lines-code: 5\n" {
		t.Fatalf("new: %q", got)
	}
	must(t, s.ResetLimit(ctx, shop, codelimits.LinesCode))
	if got := text(t, s); got != "version: 1\n" {
		t.Fatalf("emptied: %q", got)
	}
	s = open(t, "# mine\n")
	must(t, s.Disable(ctx, "", codelimits.FuncLines))
	if got := text(t, s); !strings.HasPrefix(got, "# mine\n") || !strings.Contains(got, "func-lines: off") {
		t.Fatalf("comment: %q", got)
	}
}

func TestOffAndNotSetDiffer(t *testing.T) {
	s := open(t, "limits: {lines-code: off}\n")
	c := load(t, s)
	if v, ok := c.Limits[codelimits.LinesCode]; !ok || v != codelimits.Off {
		t.Fatalf("off: %v %v", v, ok)
	}
	if _, ok := c.Limits[codelimits.LinesTest]; ok {
		t.Fatal("unset limit is set")
	}
}

func TestOddNamesSurviveAWrite(t *testing.T) {
	s := open(t, "")
	target := codelimits.Target{Path: "a\nb\t\x1b: #.go", Function: "123"}
	must(t, s.SetException(ctx, shop, codelimits.Exception{Target: target, Rule: codelimits.FuncLines, Limit: 9, Reason: "true\nnull"}))
	got := load(t, s).Projects[shop].Exceptions[0]
	if got.Target != target || got.Reason != "true\nnull" {
		t.Fatalf("%+v", got)
	}
	must(t, s.RemoveException(ctx, shop, target, codelimits.FuncLines))
}

func TestAliasesAreWrittenOut(t *testing.T) {
	s := open(t, "limits: &l {lines-code: 5}\nprojects:\n  /a:\n    limits: *l\n")
	must(t, s.SetLimit(ctx, "/a", codelimits.LinesCode, 9))
	c := load(t, s)
	if c.Limits[codelimits.LinesCode] != 5 || c.Projects["/a"].Limits[codelimits.LinesCode] != 9 {
		t.Fatalf("%s", text(t, s))
	}
}

// A damaged, unreadable or newer file is an error, with the line where known, and stays as it is.
func TestRefusedFilesStayUntouched(t *testing.T) {
	const head = "projects:\n  /a:\n    "
	for name, c := range map[string]struct {
		content string
		line    int
	}{
		"broken":        {"limits: [\n", 1},
		"not a mapping": {"- a\n", 1},
		"two documents": {"version: 1\n---\nversion: 1\n", 0},
		"twice":         {"limits:\n  lines-code: 1\n  lines-code: 2\n", 3},
		"merge":         {"a: &a {x: 1}\nlimits:\n  <<: *a\n", 3},
		"self alias":    {"a: &a [*a]\n", 1},
		"bomb":          {"a: &a [x,x,x,x,x,x,x,x,x,x]\nb: &b [*a,*a,*a,*a,*a,*a,*a,*a,*a,*a]\nc: &c [*b,*b,*b,*b,*b,*b,*b,*b,*b,*b]\nd: &d [*c,*c,*c,*c,*c,*c,*c,*c,*c,*c]\ne: &e [*d,*d,*d,*d,*d,*d,*d,*d,*d,*d]\nf: [*e,*e,*e,*e,*e,*e,*e,*e,*e,*e]\n", 0},
		"deep":          {"a: " + strings.Repeat("[", 100000) + "\n", 0},
		"large":         {"#" + strings.Repeat("x", codelimits.MaxFileBytes), 0},
		"negative":      {"limits:\n  lines-code: -1\n", 2},
		"text limit":    {"limits:\n  lines-code: many\n", 2},
		"quoted number": {"limits:\n  lines-code: \"5\"\n", 2},
		"huge":          {"limits:\n  lines-code: 99999999999999999999\n", 2},
		"ratio":         {"limits:\n  comment-ratio: 101\n", 2},
		"null limit":    {"limits:\n  lines-code:\n", 2},
		"switch":        {"display: yes please\n", 1},
		"skip":          {"skip: vendor\n", 1},
		"skip folder":   {"skip: [../x]\n", 1},
		"relative root": {"projects:\n  shop: {}\n", 2},
		"version":       {"version: x\n", 1},
		"no reason":     {head + "exceptions:\n      - {path: a, rule: lines-code, limit: 1}\n", 4},
		"no limit":      {head + "exceptions:\n      - {path: a, rule: lines-code, reason: r}\n", 4},
		"unknown rule":  {head + "exceptions:\n      - {path: a, rule: x, limit: 1, reason: r}\n", 4},
		"absolute path": {head + "frozen:\n      - {path: /a, rule: lines-code, value: 1}\n", 4},
		"no function":   {head + "frozen:\n      - {path: a, rule: func-lines, value: 1}\n", 4},
		"frozen value":  {head + "frozen:\n      - {path: a, rule: lines-code, value: -2}\n", 4},
		"two entries":   {head + "frozen:\n      - {path: a, rule: lines-code, value: 1}\n      - {path: a, rule: lines-code, value: 2}\n", 5},
		"not a list":    {head + "frozen: 5\n", 3},
	} {
		t.Run(name, func(t *testing.T) {
			s := open(t, c.content)
			_, loadErr := s.Load(ctx)
			for _, err := range []error{loadErr, s.SetLimit(ctx, "", codelimits.LinesCode, 3)} {
				var format *codelimits.FormatError
				if !errors.As(err, &format) {
					t.Fatalf("got %v", err)
				}
				if c.line != 0 && format.Line != c.line {
					t.Errorf("line %d, want %d: %v", format.Line, c.line, err)
				}
			}
			if text(t, s) != c.content {
				t.Error("the file changed")
			}
		})
	}
}

func TestNewerFileStaysUntouched(t *testing.T) {
	const newer = "version: 2\nlimits: wholly different\n"
	s := open(t, newer)
	_, loadErr := s.Load(ctx)
	for _, err := range []error{loadErr, s.SetLimit(ctx, "", codelimits.LinesCode, 3)} {
		var e *codelimits.NewerError
		if !errors.As(err, &e) || e.Found != 2 {
			t.Fatalf("got %v", err)
		}
	}
	if text(t, s) != newer {
		t.Error("the file changed")
	}
}

func TestLinksAndFoldersAtThePath(t *testing.T) {
	dir := t.TempDir()
	s, err := codelimits.Open(dir)
	must(t, err)
	var format *codelimits.FormatError
	if _, err := s.Load(ctx); !errors.As(err, &format) {
		t.Fatalf("folder: %v", err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	real, link := filepath.Join(dir, "real.yaml"), filepath.Join(dir, "link.yaml")
	must(t, os.WriteFile(real, []byte("version: 1\n"), 0o600))
	must(t, os.Symlink(real, link))
	s, err = codelimits.Open(link)
	must(t, err)
	must(t, s.SetLimit(ctx, "", codelimits.LinesCode, 3))
	info, err := os.Lstat(link)
	must(t, err)
	data, err := os.ReadFile(real)
	must(t, err)
	if info.Mode()&os.ModeSymlink == 0 || !strings.Contains(string(data), "lines-code: 3") {
		t.Errorf("link replaced: %s", data)
	}
	must(t, os.Remove(real))
	if s.SetLimit(ctx, "", codelimits.LinesCode, 4) == nil {
		t.Error("wrote through a dangling link")
	}
}
