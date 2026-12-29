package logline

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// parts writes the sections of a line as "text:role".
func parts(line string) string {
	names := []string{"plain", "dim", "info", "ok", "warn", "fail", "src", "addr", "str", "num"}
	var out []string
	for _, s := range Spans(line) {
		out = append(out, line[s.Start:s.End]+":"+names[s.Role])
	}
	return strings.Join(out, "|")
}

func TestSpans(t *testing.T) {
	for line, want := range map[string]string{
		"08:11:59 INFO update v1.3.0 found, 12.4 MB":                                  "08:11:59:dim|INFO:info|v1.3.0:num|12.4 MB:num",
		"08:12:04 OK signature checked":                                               "08:12:04:dim|OK:ok",
		`WARN scale "Linden" silent, try 2 of 3`:                                      `WARN:warn|"Linden":str|2:num|3:num`,
		"DEBUG write ~/beebook/2026-12-27.zip":                                        "DEBUG write ~/beebook/2026-12-27.zip:dim",
		"08:12:09 ERROR no 192.0.2.17:8080 after 5s":                                  "08:12:09:dim|ERROR no 192.0.2.17:8080 after 5s:fail",
		"INFO fetch https://example.org/a.tar.gz.":                                    "INFO:info|https://example.org/a.tar.gz:addr",
		"INFO peer 192.0.2.17:8080 in /var/lib/x, 3.8s":                               "INFO:info|192.0.2.17:8080:addr|/var/lib/x:addr|3.8s:num",
		"2026-12-29T01:02:03.5Z [warn] low":                                           "2026-12-29T01:02:03.5Z:dim|[warn]:warn",
		"web-1  | 2026-12-29 01:02:03 error: gone":                                    "web-1:src|2026-12-29 01:02:03:dim|error: gone:fail",
		"Dec  9 01:02:03 host done":                                                   "Dec  9 01:02:03:dim",
		`time=2026-12-29T01:02:03Z level=info component=api msg="took 4 ms" code=200`: `2026-12-29T01:02:03Z:dim|info:info|api:src|4:num|200:num`,
		`level=error msg="boom" source=db`:                                            `level=error msg="boom" source=:fail|db:src`,
		`{"ts":"01","level":"warn","msg":"at /tmp/a","n":3}`:                          `"01":dim|"warn":warn|/tmp/a:addr|3:num`,
		`{"level":"debug","msg":"x"}`:                                                 `{"level":"debug","msg":"x"}:dim`,
		// Uncertain lines stay plain.
		"the error handling is fine":       "",
		"Info about the hive":              "",
		"ERRORS were counted":              "",
		"read web-1 and 3rd a1 2026-12-27": "",
		`{"msg":"error"}`:                  "",
		"level=high pressure=rising a b":   "",
		"name=x":                           "",
		"say \"open and on":                "",
		"é5 ключ5":                         "",
		"":                                 "",
		strings.Repeat("9 ", MaxLineBytes): "",
	} {
		if got := parts(line); got != want {
			t.Errorf("%.60q\n got %s\nwant %s", line, got, want)
		}
	}
}

func checkSpans(t *testing.T, line string) {
	t.Helper()
	last := 0
	for _, s := range Spans(line) {
		if s.Start < last || s.End <= s.Start || s.End > len(line) || s.Role == RolePlain || s.Role > RoleNumber {
			t.Fatalf("%q: bad section %+v", line, s)
		}
		if utf8.ValidString(line) && (!utf8.RuneStart(line[s.Start]) || s.End < len(line) && !utf8.RuneStart(line[s.End])) {
			t.Fatalf("%q: section %+v splits a character", line, s)
		}
		last = s.End
	}
}

// A line that is mostly unclosed quotes must not take quadratic time.
func TestSpansLongHostileLine(t *testing.T) {
	start := time.Now()
	for _, unit := range []string{`\"`, `"\`, "/", "1.", "a=", "[", "http://"} {
		checkSpans(t, strings.Repeat(unit, MaxLineBytes/len(unit)))
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("took %v", d)
	}
}

func FuzzSpans(f *testing.F) {
	for _, s := range []string{
		"08:12:09 ERROR no 192.0.2.17:8080 after 5s", `level=info msg="a \" b" x=`, `{"level":"error","time":"","source":""}`,
		`{"level":"info","msg":""}`, "web-1 | [INFO]: ~/x \"y\" 12.4 MB.", "\x80 1 é5 \"é\\", `"`, "v1", "~/", "http://.",
	} {
		f.Add(s)
	}
	f.Fuzz(checkSpans)
}
