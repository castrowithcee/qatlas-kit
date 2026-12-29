package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

var hostile = LogLine{Source: "a\x1b[2J", Text: "ERROR \x1b]0;x\x07 gone\rINFO\x00 \u009b31m\nWARN next\n"}

func TestLogWriterEscapesAlways(t *testing.T) {
	for _, color := range []bool{false, true} {
		var out bytes.Buffer
		w := &LogWriter{out: &out, color: color}
		if err := w.Write(hostile); err != nil {
			t.Fatal(err)
		}
		rest := regexp.MustCompile("\x1b\\[[0-9;]*m").ReplaceAllString(out.String(), "")
		if i := strings.IndexFunc(rest, func(r rune) bool { return r != '\n' && (r < ' ' || r >= 0x7f && r < 0xa0) }); i >= 0 {
			t.Errorf("color %v: a control character reaches the output: %q", color, rest)
		}
		if strings.Count(rest, "\n") != 2 {
			t.Errorf("color %v: %q is not two lines", color, rest)
		}
	}
}

func TestLogWriterStaysPlainOffATerminal(t *testing.T) {
	line := LogLine{Time: time.Unix(0, 0), Source: "s", Text: "ERROR a 5s"}
	var buf bytes.Buffer
	file, err := os.Create(filepath.Join(t.TempDir(), "log"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	r, pipe, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	env := []string{"TERM=xterm-256color", "CLICOLOR_FORCE=1", "FORCE_COLOR=1"}
	for _, w := range []*LogWriter{NewLogWriter(&buf, env), NewLogWriter(file, env), NewLogWriter(pipe, env)} {
		if w.color {
			t.Errorf("%T is coloured", w.out)
		}
		if err := w.Write(line); err != nil {
			t.Fatal(err)
		}
	}
	pipe.Close()
	var piped bytes.Buffer
	_, _ = piped.ReadFrom(r)
	saved, _ := os.ReadFile(file.Name())
	for _, got := range []string{buf.String(), string(saved), piped.String()} {
		if !strings.HasSuffix(got, " s ERROR a 5s\n") || strings.ContainsRune(got, '\x1b') {
			t.Errorf("got %q", got)
		}
	}
	for env, want := range map[string]bool{"NO_COLOR=1": false, "NO_COLOR=0": false, "NO_COLOR=": true, "TERM=dumb": false, "TERM=xterm": true} {
		if got := colorAllowed([]string{env}); got != want {
			t.Errorf("%s: colour %v", env, got)
		}
	}
}

// cells writes each visible character with the colour it is drawn in.
func cells(s string) []string {
	var out []string
	sgr := ""
	for len(s) > 0 {
		if rest, ok := strings.CutPrefix(s, "\x1b["); ok {
			code, after, _ := strings.Cut(rest, "m")
			sgr, s = code, after
			if code == "0" {
				sgr = ""
			}
			continue
		}
		r := []rune(s)[0]
		if r != ' ' {
			out = append(out, string(r)+" "+sgr)
		}
		s = s[len(string(r)):]
	}
	return out
}

// The log view under the theme of the terminal's own scheme draws every character in the colour the writer gives it.
func TestLogWriterAndLogViewColorAlike(t *testing.T) {
	set, err := tui.NewThemeSet(nil)
	if err != nil {
		t.Fatal(err)
	}
	styles, _ := set.Resolve(tui.ThemeTerminal, tui.ProfileANSI16, tui.CharsetUnicode, nil)
	actions := tui.LogViewActions()
	for id, key := range map[tui.ActionID]string{"up": "up", "down": "down", "pageup": "pgup", "pagedown": "pgdown", "last": "end"} {
		actions = append(actions, tui.Action{ID: id, Level: tui.LevelMove, DefaultKeys: []string{key}, Help: "h"})
	}
	actions = append(actions, tui.Action{ID: "search", Level: tui.LevelMove, DefaultKeys: []string{"/"}, Help: "h"},
		tui.Action{ID: "enter", Level: tui.LevelMove, DefaultKeys: []string{"enter"}, Help: "h"},
		tui.Action{ID: "back", Level: tui.LevelGlobal, DefaultKeys: []string{"esc"}, Help: "h"})
	keys, err := tui.NewKeymap(actions, tui.CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	text, err := tui.NewTranslator(i18n.English, nil, keys)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		"INFO v1.3.0 found, 12.4 MB at https://example.org/a",
		"OK signature checked", `WARN scale "Linden" silent, try 2 of 3`, "DEBUG write ~/a.zip",
		"ERROR 192.0.2.17:8080 timeout after 5s", "2026-12-29T01:02:03Z [info] up", "web-1 | error: gone",
		`level=warn component=api msg="took 4 ms"`, `{"level":"info","msg":"at /tmp/a","n":3}`,
		"nothing to see here", "INFO\ttab\x1b[31m and é \"x\"",
	} {
		view, err := tui.NewLogView(tui.LogViewSpec{Colors: true, Timestamps: true, Keys: tui.LogViewKeys{Up: "up",
			Down: "down", PageUp: "pageup", PageDown: "pagedown", Last: "last", Search: "search", Enter: "enter",
			Back: "back", Follow: tui.ActionLogFollow, NextMatch: tui.ActionLogNextMatch, PrevMatch: tui.ActionLogPrevMatch,
			Wrap: tui.ActionLogWrap, Timestamps: tui.ActionLogTimestamps}}, keys, text)
		if err != nil {
			t.Fatal(err)
		}
		at := time.Date(2026, 12, 29, 8, 12, 4, 0, time.UTC)
		view.Append(tui.LogLine{Time: at, Source: "scale", Text: line})
		drawn, _ := view.View(styles, 120, 1)
		var out bytes.Buffer
		if err := (&LogWriter{out: &out, color: true}).Write(LogLine{Time: at, Source: "scale", Text: line}); err != nil {
			t.Fatal(err)
		}
		got, want := cells(strings.TrimRight(out.String(), "\n")), cells(strings.TrimRight(drawn, " "))
		if !slices.Equal(got, want) {
			t.Errorf("%q\nwriter %q\nview   %q", line, got, want)
		}
	}
}
