package codelimits_test

import (
	"errors"
	"io/fs"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/codelimits"
	"github.com/castrowithcee/qatlas-kit/codemetrics"
)

// Without a file exactly the built-in limits apply.
func TestDefaultsApplyWithoutFile(t *testing.T) {
	s := open(t, "")
	r := measure(t, map[string]string{
		"big.go": lines(501), "ok.go": lines(500), "big_test.go": lines(1001), "ok_test.go": lines(1000),
		"big.md": lines(301), "ok.md": lines(300), "long.md": strings.Repeat("x", 20001), "edge.md": strings.Repeat("x", 20000),
		"big.txt": lines(5000), "c.py": "# c\n# c\n# c\nx = 1\n", "wide.go": "package a\n// " + strings.Repeat("y", 90000) + "\n",
		"f.go": goFunc("F", 61, 0), "g.go": goFunc("G", 60, 0), "h.go": goFunc("H", 40, 15), "i.go": goFunc("I", 40, 14),
	})
	want := map[string]codelimits.Excess{
		"big.go lines-code":      {codelimits.LinesCode, 501, 500, codelimits.OriginDefault},
		"big_test.go lines-test": {codelimits.LinesTest, 1001, 1000, codelimits.OriginDefault},
		"big.md lines-markdown":  {codelimits.LinesMarkdown, 301, 300, codelimits.OriginDefault},
		"long.md chars-markdown": {codelimits.CharsMarkdown, 20001, 20000, codelimits.OriginDefault},
		"f.go:F func-lines":      {codelimits.FuncLines, 61, 60, codelimits.OriginDefault},
		"h.go:H func-complexity": {codelimits.FuncComplexity, 16, 15, codelimits.OriginDefault},
	}
	if got := over(t, s, r); !maps.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	l := load(t, s).For(shop)
	if !l.On(codelimits.Display) || l.On(codelimits.NotifyAgents) {
		t.Error("wrong default switches")
	}
	if got := l.Skip(); !reflect.DeepEqual(got, []string{"third_party", "vendor", "node_modules"}) {
		t.Errorf("skip %v", got)
	}
}

// A value for all projects counts in every project that says nothing else.
func TestValueForAllProjects(t *testing.T) {
	s := open(t, "")
	must(t, s.SetLimit(ctx, "", codelimits.LinesCode, 10))
	must(t, s.SetLimit(ctx, "/srv/other", codelimits.LinesCode, 20))
	must(t, s.SetSwitch(ctx, "", codelimits.NotifyAgents, true))
	c := load(t, s)
	for root, want := range map[string]codelimits.Limit{shop: 10, "/srv/new": 10, "/srv/other": 20} {
		if got, _ := c.For(root).Limit(codelimits.LinesCode); got != want {
			t.Errorf("%s: %v, want %v", root, got, want)
		}
		if !c.For(root).On(codelimits.NotifyAgents) {
			t.Errorf("%s: switch", root)
		}
	}
	if _, origin := c.For(shop).Limit(codelimits.LinesCode); origin != codelimits.OriginGlobal {
		t.Errorf("origin %s", origin)
	}
}

func TestSetDisableAndReset(t *testing.T) {
	s := open(t, "")
	r := measure(t, map[string]string{"a.go": lines(20), "b.txt": lines(20), "c.py": "# a\n# b\n# c\nx = 1\n"})
	for rule, file := range map[codelimits.Rule]string{
		codelimits.LinesCode: "a.go", codelimits.LinesOther: "b.txt", codelimits.CharsOther: "b.txt",
	} {
		must(t, s.SetLimit(ctx, shop, rule, 10))
		if got := over(t, s, r)[file+" "+string(rule)]; got.Origin != codelimits.OriginProject || got.Limit != 10 {
			t.Fatalf("%s: %+v", rule, got)
		}
	}
	must(t, s.SetLimit(ctx, shop, codelimits.CommentRatio, 50))
	must(t, s.SetLimit(ctx, shop, codelimits.CommentBlock, 2))
	if got := over(t, s, r); got["c.py comment-ratio"].Value != 75 || got["c.py comment-block"].Value != 3 {
		t.Fatalf("comments %v", got)
	}

	must(t, s.SetLimit(ctx, "", codelimits.LinesCode, 5))
	must(t, s.Disable(ctx, shop, codelimits.LinesCode))
	if l, origin := load(t, s).For(shop).Limit(codelimits.LinesCode); l != codelimits.Off || origin != codelimits.OriginProject {
		t.Fatalf("off: %v %s", l, origin)
	}
	if _, ok := over(t, s, r)["a.go lines-code"]; ok {
		t.Error("a rule that is off still checks")
	}
	must(t, s.ResetLimit(ctx, shop, codelimits.LinesCode))
	if l, origin := load(t, s).For(shop).Limit(codelimits.LinesCode); l != 5 || origin != codelimits.OriginGlobal {
		t.Fatalf("reset to all: %v %s", l, origin)
	}
	must(t, s.ResetLimit(ctx, "", codelimits.LinesCode))
	if l, origin := load(t, s).For(shop).Limit(codelimits.LinesCode); l != 500 || origin != codelimits.OriginDefault {
		t.Fatalf("reset to default: %v %s", l, origin)
	}
	if _, ok := load(t, s).Limits[codelimits.LinesCode]; ok {
		t.Error("a reset limit is still set")
	}

	before := text(t, s)
	for _, err := range []error{
		s.SetLimit(ctx, shop, codelimits.LinesCode, -3), s.SetLimit(ctx, shop, codelimits.CommentRatio, 101),
		s.SetLimit(ctx, shop, "nope", 1), s.SetLimit(ctx, "relative", codelimits.LinesCode, 1),
		s.SetSwitch(ctx, shop, "nope", true), s.SetSkip(ctx, shop, []string{"../x"}),
	} {
		if err == nil {
			t.Error("bad input accepted")
		}
	}
	if text(t, s) != before {
		t.Error("refused input changed the file")
	}
}

func TestSwitchesAndSkipFolders(t *testing.T) {
	s := open(t, "")
	must(t, s.SetSwitch(ctx, "", codelimits.Display, false))
	must(t, s.SetSwitch(ctx, shop, codelimits.Display, true))
	must(t, s.SetSkip(ctx, shop, []string{"gen/", "web//out/"}))
	l := load(t, s).For(shop)
	if !l.On(codelimits.Display) || load(t, s).For("/x").On(codelimits.Display) {
		t.Error("switch override")
	}
	if got := l.Skip(); !reflect.DeepEqual(got, []string{"third_party", "vendor", "node_modules", "gen", "web//out"}) {
		t.Errorf("skip %v", got)
	}
	r := measure(t, map[string]string{"a/gen/x.go": lines(900), "web/out/y.go": lines(900), "sub/web/out/z.go": lines(900)})
	if got := over(t, s, r); len(got) != 1 || got["sub/web/out/z.go lines-code"].Value != 900 {
		t.Errorf("skipped folders: %v", got)
	}
	must(t, s.SetSkip(ctx, "", []string{}))
	if got := load(t, s).For("/x").Skip(); len(got) != 0 {
		t.Errorf("empty list: %v", got)
	}
	must(t, s.ResetSkip(ctx, ""))
	must(t, s.ResetSkip(ctx, shop))
	must(t, s.ResetSwitch(ctx, shop, codelimits.Display))
	l = load(t, s).For(shop)
	if l.On(codelimits.Display) || len(l.Skip()) != 3 {
		t.Errorf("after reset: %v", l.Skip())
	}
}

func TestExceptionNeedsReasonAndLiftsOnlyItsFileAndRule(t *testing.T) {
	s := open(t, "")
	r := measure(t, map[string]string{"a.go": lines(700), "b.go": lines(700), "sub/c.go": lines(700)})
	exception := func(path string, limit codelimits.Limit, reason string) error {
		return s.SetException(ctx, shop, codelimits.Exception{Target: codelimits.Target{Path: path}, Rule: codelimits.LinesCode, Limit: limit, Reason: reason})
	}
	if exception("a.go", 800, "  ") == nil {
		t.Fatal("no reason")
	}
	for _, path := range []string{"/abs.go", "../x.go", "a/../b.go", `a\b.go`, "C:/x.go", "./a.go", "", "dir/"} {
		if exception(path, 800, "why") == nil {
			t.Errorf("path %q accepted", path)
		}
	}
	must(t, exception("a.go", 800, "generated tables"))
	must(t, exception("sub/c.go", codelimits.Off, "vendored"))
	if got := over(t, s, r); len(got) != 1 || got["b.go lines-code"].Origin != codelimits.OriginDefault {
		t.Fatalf("over %v", got)
	}
	must(t, exception("b.go", 600, "grown"))
	if got := over(t, s, r)["b.go lines-code"]; got.Origin != codelimits.OriginException || got.Limit != 600 {
		t.Fatalf("exception below value: %+v", got)
	}
	must(t, s.RemoveException(ctx, shop, codelimits.Target{Path: "b.go"}, ""))
	if n := len(load(t, s).Projects[shop].Exceptions); n != 2 {
		t.Fatalf("%d exceptions", n)
	}
	if err := s.RemoveException(ctx, shop, codelimits.Target{Path: "b.go"}, codelimits.LinesCode); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("remove again: %v", err)
	}
}

// An exception for the size of today reports the file again once it grows.
func TestExceptionForTodayReportsGrowth(t *testing.T) {
	s := open(t, "")
	r := measure(t, map[string]string{"a.md": lines(286) + strings.Repeat("y", 38000)})
	f := r.Files[0]
	must(t, s.SetException(ctx, shop, codelimits.Exception{
		Target: codelimits.Target{Path: "a.md"}, Rule: codelimits.CharsMarkdown, Limit: codelimits.Limit(f.Chars), Reason: "as it is"}))
	if got := over(t, s, r); len(got) != 0 {
		t.Fatalf("flagged today: %v", got)
	}
	grown := measure(t, map[string]string{"a.md": lines(286) + strings.Repeat("y", 38001)})
	if got := over(t, s, grown)["a.md chars-markdown"]; got.Origin != codelimits.OriginException || got.Value != f.Chars+1 {
		t.Fatalf("growth: %+v", got)
	}
}

func TestFunctionsShareOneNameAndException(t *testing.T) {
	s := open(t, "")
	source := "package a\n\nfunc init() {\n" + strings.Repeat("\t_ = 1\n", 70) + "}\n\nfunc init() {\n}\n"
	r := measure(t, map[string]string{"a.go": source})
	if got := over(t, s, r); len(got) != 1 || got["a.go:init func-lines"].Value != 72 {
		t.Fatalf("over %v", got)
	}
	must(t, s.SetException(ctx, shop, codelimits.Exception{
		Target: codelimits.Target{Path: "a.go", Function: "init"}, Rule: codelimits.FuncLines, Limit: 72, Reason: "tables"}))
	if got := over(t, s, r); len(got) != 0 {
		t.Fatalf("over %v", got)
	}
	bad := codelimits.Exception{Target: codelimits.Target{Path: "a.go"}, Rule: codelimits.FuncLines, Limit: 72, Reason: "x"}
	if s.SetException(ctx, shop, bad) == nil {
		t.Error("a rule on functions without a function")
	}
}

func TestPrecedence(t *testing.T) {
	s := open(t, "")
	r := measure(t, map[string]string{"a.go": lines(900)})
	check := func(origin codelimits.Origin, limit codelimits.Limit) {
		t.Helper()
		if got := over(t, s, r)["a.go lines-code"]; got.Origin != origin || got.Limit != limit {
			t.Fatalf("got %+v, want %s %d", got, origin, limit)
		}
	}
	check(codelimits.OriginDefault, 500)
	must(t, s.SetLimit(ctx, "", codelimits.LinesCode, 600))
	check(codelimits.OriginGlobal, 600)
	must(t, s.SetLimit(ctx, shop, codelimits.LinesCode, 700))
	check(codelimits.OriginProject, 700)
	if n, err := s.Freeze(ctx, shop, r); err != nil || n != 1 {
		t.Fatalf("freeze %d %v", n, err)
	}
	r = measure(t, map[string]string{"a.go": lines(901)})
	check(codelimits.OriginFrozen, 900)
	must(t, s.SetException(ctx, shop, codelimits.Exception{Target: codelimits.Target{Path: "a.go"}, Rule: codelimits.LinesCode, Limit: 950, Reason: "reviewed"}))
	if got := over(t, s, r); len(got) != 0 {
		t.Fatalf("exception does not beat the frozen entry: %v", got)
	}
}

func TestFreezeFillsOnlyAnEmptyList(t *testing.T) {
	s := open(t, "")
	n, err := s.Freeze(ctx, shop, measure(t, map[string]string{"a.go": lines(900), "b.go": lines(50)}))
	must(t, err)
	want := []codelimits.Frozen{{codelimits.Target{Path: "a.go"}, codelimits.LinesCode, 900}}
	if got := load(t, s).Projects[shop].Frozen; n != 1 || !reflect.DeepEqual(got, want) {
		t.Fatalf("frozen %d %+v", n, got)
	}
	if _, err := s.Freeze(ctx, shop, measure(t, map[string]string{"c.go": lines(700)})); !errors.Is(err, codelimits.ErrNotEmpty) {
		t.Fatalf("second freeze: %v", err)
	}
}

func TestFreezeTakesAHugeFile(t *testing.T) {
	s := open(t, "")
	r := codemetrics.Result{Files: []codemetrics.FileResult{{File: codemetrics.File{
		Path: "a.md", Language: "markdown", Lines: 1, Chars: 1 << 30}}}}
	if n, err := s.Freeze(ctx, shop, r); err != nil || n != 1 {
		t.Fatalf("freeze %d %v", n, err)
	}
	if got := over(t, s, r); len(got) != 0 {
		t.Fatalf("over %v", got)
	}
}

func TestFunctionWithoutANameIsLeftOut(t *testing.T) {
	s := open(t, "")
	r := measure(t, map[string]string{"a.rb": "def self.\n" + strings.Repeat("  x\n", 100) + "end\n"})
	if n, err := s.Freeze(ctx, shop, r); err != nil || n != 0 {
		t.Fatalf("freeze %d %v", n, err)
	}
}

func TestLowerLowersRemovesAndNeverAdds(t *testing.T) {
	s := open(t, "")
	_, err := s.Freeze(ctx, shop, measure(t, map[string]string{
		"a.go": lines(900), "b.go": lines(800), "c.go": lines(700), "d.go": lines(600), "e.go": lines(650)}))
	must(t, err)
	after := measure(t, map[string]string{"a.go": lines(850), "b.go": lines(400), "c.go": lines(750), "new.go": lines(2000)})
	after.Skipped = []codemetrics.Skipped{{Path: "e.go", Reason: codemetrics.Unreadable}}
	n, err := s.Lower(ctx, shop, after)
	must(t, err)
	var got []string
	for _, f := range load(t, s).Projects[shop].Frozen {
		got = append(got, f.Path+" "+codelimits.Limit(f.Value).String())
	}
	if n != (codelimits.Lowered{Lowered: 1, Removed: 2}) || !reflect.DeepEqual(got, []string{"a.go 850", "c.go 700", "e.go 650"}) {
		t.Fatalf("lower %+v %v", n, got)
	}
}

func TestExceptionForMissingTargetIsStale(t *testing.T) {
	s := open(t, "")
	add := func(path, function string, rule codelimits.Rule) {
		must(t, s.SetException(ctx, shop, codelimits.Exception{Target: codelimits.Target{path, function}, Rule: rule, Limit: codelimits.Off, Reason: "moved"}))
	}
	add("gone.go", "", codelimits.LinesCode)
	add("a.go", "Gone", codelimits.FuncLines)
	add("a.go", "Here", codelimits.FuncLines)
	add("a.go", "", codelimits.CommentBlock)
	add("gen.go", "", codelimits.LinesCode)
	add("broken.go", "Parse", codelimits.FuncLines)
	add("vendor/x.go", "", codelimits.LinesCode)
	r := measure(t, map[string]string{"a.go": goFunc("Here", 3, 0), "broken.go": "package a\nfunc {\n"})
	r.Skipped = []codemetrics.Skipped{{Path: "gen.go", Reason: codemetrics.Generated}}
	var got []string
	for _, e := range load(t, s).For(shop).Check(r).Stale {
		got = append(got, e.Path+":"+e.Function)
	}
	if !reflect.DeepEqual(got, []string{"gone.go:", "a.go:Gone"}) {
		t.Fatalf("stale %v", got)
	}
}

func TestEveryFileFallsUnderOneLinesRule(t *testing.T) {
	s := open(t, "")
	for _, rule := range []codelimits.Rule{codelimits.LinesCode, codelimits.LinesTest, codelimits.LinesMarkdown, codelimits.LinesOther} {
		must(t, s.SetLimit(ctx, "", rule, 0))
	}
	l := load(t, s).For(shop)
	for _, lang := range append(codemetrics.Languages(), codemetrics.Other) {
		for _, test := range []bool{false, true} {
			got := l.Evaluate(codemetrics.File{Path: "f", Language: lang, Test: test, Lines: 1})
			want := codelimits.LinesOther
			switch {
			case test:
				want = codelimits.LinesTest
			case lang == "markdown":
				want = codelimits.LinesMarkdown
			case codemetrics.Programming(lang):
				want = codelimits.LinesCode
			}
			if len(got) != 1 || len(got[0].Over) != 1 || got[0].Over[0].Rule != want {
				t.Errorf("%s test=%v: %+v", lang, test, got)
			}
		}
	}
}
