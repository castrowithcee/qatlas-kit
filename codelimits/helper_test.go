package codelimits_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/codelimits"
	"github.com/castrowithcee/qatlas-kit/codemetrics"
)

const shop = "/home/me/shop"

var ctx = context.Background()

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// lines is a text of n lines.
func lines(n int) string { return strings.Repeat("x\n", n) }

// open is a store on this device with the given content, none for "".
func open(t *testing.T, content string) *codelimits.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "limits.yaml")
	if content != "" {
		must(t, os.WriteFile(path, []byte(content), 0o600))
	}
	s, err := codelimits.Open(path)
	must(t, err)
	return s
}

func text(t *testing.T, s *codelimits.Store) string {
	t.Helper()
	data, err := os.ReadFile(s.Path())
	must(t, err)
	return string(data)
}

func load(t *testing.T, s *codelimits.Store) codelimits.Config {
	t.Helper()
	c, err := s.Load(ctx)
	must(t, err)
	return c
}

// measure is the measurement of a project with the given files.
func measure(t *testing.T, files map[string]string) codemetrics.Result {
	t.Helper()
	var r codemetrics.Result
	var names []string
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		f, err := codemetrics.Measure(name, []byte(files[name]))
		must(t, err)
		r.Files = append(r.Files, codemetrics.FileResult{File: f})
	}
	return r
}

// over is the excesses of the project, by "path rule" or "path:function rule".
func over(t *testing.T, s *codelimits.Store, r codemetrics.Result) map[string]codelimits.Excess {
	t.Helper()
	got := map[string]codelimits.Excess{}
	for _, e := range load(t, s).For(shop).Check(r).Entries {
		for _, o := range e.Over {
			key := e.Path
			if e.Function != "" {
				key += ":" + e.Function
			}
			got[key+" "+string(o.Rule)] = o
		}
	}
	return got
}

// goFunc is a Go file with one function of n lines, with the given number of branches.
func goFunc(name string, n, branches int) string {
	body := strings.Repeat("\tif x {\n\t}\n", branches)
	return "package a\n\nvar x bool\n\nfunc " + name + "() {\n" + body + strings.Repeat("\t_ = x\n", n-2-2*branches) + "}\n"
}
