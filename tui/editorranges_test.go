package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/secretfill"
)

func TestReplaceRangesFillsFoundFields(t *testing.T) {
	const text = "# Zürich 🔑\r\nservices:\r\n  db:\r\n    environment:\r\n      DB_PASSWORD:\t\r\n" +
		"      NOTE: \"ünïcode\"\r\n      APP_KEY: 'changeme' # é\r\n    command:\r\n\r\n      - API_TOKEN=\r\nSALT=\t# ü\r\n"
	const want = "# Zürich 🔑\r\nservices:\r\n  db:\r\n    environment:\r\n      DB_PASSWORD: V\r\n" +
		"      NOTE: \"ünïcode\"\r\n      APP_KEY: 'V' # é\r\n    command:\r\n\r\n      - API_TOKEN=V\r\nSALT=V\t# ü\r\n"
	e := newEditor(t, EditorSpec{}, text)
	found, revision := e.Snapshot()
	fields, err := secretfill.Find(found)
	if err != nil {
		t.Fatal(err)
	}
	var ranges []EditorRange
	for _, f := range slices.Backward(fields) {
		ranges = append(ranges, EditorRange{From: f.From, To: f.To, Text: f.Replacement("V")})
	}
	result, handled := e.ReplaceRanges(revision, ranges)
	if got, _ := e.Snapshot(); !handled || result.Err != nil || !result.Changed || got != want {
		t.Fatalf("%v %v %q", handled, result.Err, got)
	}
	e.press(t, "ctrl+z")
	if got, _ := e.Snapshot(); got != text || e.Modified() {
		t.Errorf("after one undo %q", got)
	}
	e.press(t, "ctrl+y")
	if got, _ := e.Snapshot(); got != want {
		t.Errorf("after redo %q", got)
	}
}

func TestReplaceRangesRefuses(t *testing.T) {
	const text = "a=ü\r\nb="
	e := newEditor(t, EditorSpec{MaxBytes: 16}, text)
	_, revision := e.Snapshot()
	good := EditorRange{From: 0, To: 1, Text: "x"}
	for name, test := range map[string]struct {
		revision uint64
		ranges   []EditorRange
		err      error
	}{
		"stale":           {revision + 1, []EditorRange{good}, ErrEditorStale},
		"negative":        {revision, []EditorRange{{From: -1, To: 0}}, ErrEditorRange},
		"reversed":        {revision, []EditorRange{{From: 2, To: 1}}, ErrEditorRange},
		"past the end":    {revision, []EditorRange{good, {From: 8, To: 9}}, ErrEditorRange},
		"overlap":         {revision, []EditorRange{{From: 0, To: 2}, {From: 1, To: 2}}, ErrEditorRange},
		"same start":      {revision, []EditorRange{{Text: "x"}, {Text: "y"}}, ErrEditorRange},
		"inside a rune":   {revision, []EditorRange{good, {From: 3, To: 3}}, ErrEditorRange},
		"inside the CRLF": {revision, []EditorRange{{From: 5, To: 5}}, ErrEditorRange},
		"too large":       {revision, []EditorRange{good, {From: 8, To: 8, Text: strings.Repeat("x", 9)}}, ErrEditorTooLarge},
	} {
		result, handled := e.ReplaceRanges(test.revision, test.ranges)
		if got, now := e.Snapshot(); !handled || !errors.Is(result.Err, test.err) || result.Changed || got != text || now != revision {
			t.Errorf("%s: %v, %q", name, result.Err, got)
		}
	}
	e.SetReadOnly(true)
	if result, handled := e.ReplaceRanges(revision, []EditorRange{good}); handled || result.Changed {
		t.Error("a read-only editor takes ranges")
	}
	e.SetReadOnly(false)
	if result, _ := e.ReplaceRanges(revision, []EditorRange{{From: 8, To: 8, Text: "1\n2"}}); result.Err != nil {
		t.Fatal(result.Err)
	}
	if got, _ := e.Snapshot(); got != text+"1\r\n2" {
		t.Errorf("line breaks: %q", got)
	}
	if result, _ := e.ReplaceRanges(revision, []EditorRange{good}); !errors.Is(result.Err, ErrEditorStale) {
		t.Error("the old revision is still taken")
	}
}
