package doctor

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func okCheck(id string, requires ...string) Check {
	return Check{ID: id, Title: "Title " + id, Area: "core", Requires: requires,
		Run: func(context.Context) ([]Finding, error) { return nil, nil }}
}

func must(t *testing.T, r *Registry, c Check) {
	t.Helper()
	if err := r.Register(c); err != nil {
		t.Fatal(err)
	}
}

func ids(r Report) string {
	var s []string
	for _, f := range r.Findings {
		s = append(s, f.ID+":"+string(f.Severity))
	}
	return strings.Join(s, ",")
}

func TestRegisterRefusals(t *testing.T) {
	r := New(Options{})
	must(t, r, okCheck("alpha"))
	for name, c := range map[string]Check{
		"duplicate":   okCheck("alpha"),
		"upper":       okCheck("Alpha"),
		"dot":         okCheck("a.b"),
		"empty":       okCheck(""),
		"digit start": okCheck("1a"),
		"double dash": okCheck("a--b"),
		"unknown req": okCheck("beta", "gamma"),
		"self req":    okCheck("beta", "beta"),
		"no func":     {ID: "beta"},
		"negative":    {ID: "beta", Timeout: -1, Run: okCheck("x").Run},
	} {
		if err := r.Register(c); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	if len(r.checks) != 1 {
		t.Errorf("refused checks were registered: %d", len(r.checks))
	}
}

func TestOrderAndPrerequisites(t *testing.T) {
	r := New(Options{})
	called := map[string]bool{}
	mk := func(id string, sev Severity, req ...string) Check {
		c := okCheck(id, req...)
		c.Run = func(context.Context) ([]Finding, error) {
			called[id] = true
			return []Finding{{Severity: sev, Subject: id}}, nil
		}
		return c
	}
	must(t, r, mk("a", SeverityOK))
	must(t, r, mk("b", SeverityWarning, "a"))
	must(t, r, mk("c", SeverityOK, "b"))
	must(t, r, mk("d", SeverityOK, "c"))
	must(t, r, mk("e", SeverityOK, "a"))
	rep, err := r.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := ids(rep), "a:ok,b:warning,c:unchecked,d:unchecked,e:ok"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	if called["c"] || called["d"] {
		t.Error("check with failed prerequisite was called")
	}
	f, _ := rep.Find("d")
	if !strings.Contains(f.Reason, `"c"`) || f.Subject != "Title d" {
		t.Errorf("finding: %+v", f)
	}
	if rep.HasError() {
		t.Error("unchecked and warning are not errors")
	}
}

func TestFailuresBecomeFindings(t *testing.T) {
	r := New(Options{})
	block := make(chan struct{})
	defer close(block)
	for id, run := range map[string]func(context.Context) ([]Finding, error){
		"boom":     func(context.Context) ([]Finding, error) { panic("kaboom") },
		"fail":     func(context.Context) ([]Finding, error) { return nil, errors.New("disk gone") },
		"stubborn": func(context.Context) ([]Finding, error) { <-block; return nil, nil },
		"polite":   func(ctx context.Context) ([]Finding, error) { <-ctx.Done(); return nil, ctx.Err() },
		"badsev":   func(context.Context) ([]Finding, error) { return []Finding{{Severity: "bad"}}, nil },
		"badid":    func(context.Context) ([]Finding, error) { return []Finding{{ID: "other", Severity: SeverityOK}}, nil },
	} {
		c := okCheck(id)
		c.Run, c.Timeout = run, 50*time.Millisecond
		must(t, r, c)
	}
	rep, err := r.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Findings) != 6 || !rep.HasError() {
		t.Fatalf("report: %+v", rep.Findings)
	}
	for _, f := range rep.Findings {
		if f.Severity != SeverityError || f.Cause == "" || f.NextStep == "" {
			t.Errorf("%s: %+v", f.ID, f)
		}
	}
	for id, want := range map[string]string{"boom": "kaboom", "fail": "disk gone", "stubborn": "timed out", "polite": "timed out"} {
		if f, _ := rep.Find(id); !strings.Contains(f.Cause, want) {
			t.Errorf("%s cause %q", id, f.Cause)
		}
	}
}

func TestCancelledRunIsError(t *testing.T) {
	r := New(Options{})
	must(t, r, okCheck("a"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rep, _ := r.Run(ctx)
	if !rep.HasError() {
		t.Errorf("cancelled run looks clean: %+v", rep.Findings)
	}
}

func TestRootInjected(t *testing.T) {
	for _, tc := range []struct {
		isRoot func() bool
		want   string
	}{{nil, "unchecked"}, {func() bool { return false }, "unchecked"}, {func() bool { return true }, "ok"}} {
		r := New(Options{IsRoot: tc.isRoot, NoRootReason: "run as the administrator"})
		c := okCheck("a")
		c.NeedsRoot = true
		must(t, r, c)
		rep, _ := r.Run(context.Background())
		if f := rep.Findings[0]; string(f.Severity) != tc.want || (tc.want == "unchecked" && f.Reason != "run as the administrator") {
			t.Errorf("%+v", f)
		}
	}
}

func TestRerunSingleCheck(t *testing.T) {
	r := New(Options{})
	runs := map[string]int{}
	fixed := false
	mk := func(id string, req ...string) Check {
		c := okCheck(id, req...)
		c.Run = func(context.Context) ([]Finding, error) {
			runs[id]++
			if id == "b" && !fixed {
				return []Finding{{Severity: SeverityError, Cause: "broken"}}, nil
			}
			return nil, nil
		}
		return c
	}
	must(t, r, mk("a"))
	must(t, r, mk("b", "a"))
	must(t, r, mk("c"))
	rep, _ := r.Run(context.Background())
	if ids(rep) != "a:ok,b:error,c:ok" {
		t.Fatal(ids(rep))
	}
	fixed = true
	rep, err := r.Run(context.Background(), "b")
	if err != nil || ids(rep) != "b:ok" || runs["a"] != 2 || runs["c"] != 1 {
		t.Errorf("%v %s %v", err, ids(rep), runs)
	}
	if _, err := r.Run(context.Background(), "zzz"); err == nil {
		t.Error("unknown check accepted")
	}
}

func TestRedactionAndControlCharacters(t *testing.T) {
	var red redact.Redactor
	red.Add("s3cr3t-token")
	r := New(Options{Redactor: &red})
	c := okCheck("a")
	c.Run = func(context.Context) ([]Finding, error) {
		return []Finding{{
			Severity: SeverityError, Subject: "uses s3cr3t-token", Cause: "line\x1b[31mred\nnext s3cr3t-token",
			NextStep: "run s3cr3t-token", Repair: &Repair{
				Summary: "fix s3cr3t-token", Display: []string{"cmd --key s3cr3t-token"}, Run: func(context.Context) error { return nil }},
		}}, nil
	}
	must(t, r, c)
	d := okCheck("b")
	d.Run = func(context.Context) ([]Finding, error) { return nil, errors.New("failed with s3cr3t-token\xff") }
	must(t, r, d)
	rep, _ := r.Run(context.Background())
	for _, format := range []output.Format{output.FormatTable, output.FormatCompact, output.FormatJSON} {
		var buf bytes.Buffer
		if err := output.Encode(&buf, format, rep.Result()); err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		out := buf.String()
		if strings.Contains(out, "s3cr3t-token") || strings.ContainsRune(out, 0x1b) {
			t.Errorf("%s leaks: %q", format, out)
		}
		if !strings.Contains(out, redact.Marker) {
			t.Errorf("%s has no marker: %q", format, out)
		}
	}
	if f, _ := rep.Find("a"); strings.Contains(f.Repair.Summary+f.Repair.Display[0], "s3cr3t") {
		t.Errorf("repair leaks: %+v", f.Repair)
	}
}

func TestGoldenJSON(t *testing.T) {
	r := New(Options{})
	must(t, r, okCheck("alpha"))
	c := okCheck("beta", "alpha")
	c.Run = func(context.Context) ([]Finding, error) {
		return []Finding{
			{ID: "beta.one", Severity: SeverityWarning, Subject: "Item \"one\"", Cause: "too old\nsecond line", NextStep: "update it",
				Repair: &Repair{Summary: "Update the item.", Display: []string{"tool update one", "tool restart"}, NeedsRoot: true,
					Run: func(context.Context) error { return nil }}},
			{ID: "beta.two", Severity: SeverityInfo, Subject: "Item two"},
		}, nil
	}
	must(t, r, c)
	gate := okCheck("gamma", "beta")
	gate.NeedsRoot = true
	must(t, r, gate)
	must(t, r, Check{ID: "delta", Title: "Delta", Area: "extra", Run: func(context.Context) ([]Finding, error) {
		return nil, errors.New("boom\x07")
	}})
	rep, _ := r.Run(context.Background())
	for _, format := range []output.Format{output.FormatJSON, output.FormatTable} {
		var got bytes.Buffer
		if err := output.Encode(&got, format, rep.Result()); err != nil {
			t.Fatal(err)
		}
		golden := filepath.Join("testdata", "report."+string(format)+".golden")
		if *update {
			if err := os.WriteFile(golden, got.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Bytes(), want) {
			t.Errorf("differs from %s:\ngot:\n%s\nwant:\n%s", golden, got.String(), want)
		}
	}
}
