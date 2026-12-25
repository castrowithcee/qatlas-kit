package tui

import (
	"bytes"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func zeroed(b []rune) bool {
	for _, r := range b {
		if r != 0 {
			return false
		}
	}
	return true
}

func TestTextLineOverwritesAGrownBufferAndWipes(t *testing.T) {
	var l textLine
	l.insert("first-example-secret")
	first := l.runes[:cap(l.runes)]
	if zeroed(first) {
		t.Fatal("the test did not hold the first buffer")
	}
	l.insert(strings.Repeat("x", 3*minLineCap))
	if &first[0] == &l.runes[0] {
		t.Fatal("the buffer did not grow")
	}
	// A grown buffer is overwritten when it is replaced.
	for _, r := range first {
		if r != 0 {
			t.Fatalf("the replaced buffer keeps %q", r)
		}
	}
	grown := l.runes[:cap(l.runes)]
	l.clear()
	if !zeroed(grown) || len(l.runes) != 0 {
		t.Fatal("clear left text in the buffer")
	}
}

func TestTextLineDeleteLeavesNothingBehind(t *testing.T) {
	l := newTextLine("abcdef-example")
	l.secret = true
	buf := l.runes
	l.apply(editDeleteToStart)
	l.apply(editDeleteToEnd)
	if !zeroed(buf) {
		t.Fatal("deleting left characters in the buffer")
	}
}

func TestTextLineInsertOverwritesItsInput(t *testing.T) {
	add := []rune("pasted-example")
	var l textLine
	l.put(add)
	if !zeroed(add) || l.String() != "pasted-example" {
		t.Fatal("put must overwrite what it took and keep its own copy")
	}
}

func TestDialogValueBytesIsACopyAndWipeOverwrites(t *testing.T) {
	d := newSampleDialog(t, unlockSpec(), i18n.English)
	for _, r := range "example-pass-1" {
		d.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	buf := d.input.runes[:cap(d.input.runes)]
	got := d.ValueBytes()
	if string(got) != d.Value() || string(got) != "example-pass-1" {
		t.Fatalf("ValueBytes = %q", got)
	}
	clear(got)
	if d.Value() != "example-pass-1" {
		t.Fatal("ValueBytes is not independent of the input")
	}
	d.Wipe()
	if !zeroed(buf) || d.Value() != "" {
		t.Fatal("Wipe left the text")
	}
	d.Paste("again-example")
	buf = d.input.runes[:cap(d.input.runes)]
	d.ClearInput()
	if !zeroed(buf) {
		t.Fatal("ClearInput left the text of a masked input")
	}
}

func TestDialogRedactsWithoutAString(t *testing.T) {
	d := newSampleDialog(t, unlockSpec(), i18n.English)
	d.Paste("example-pass-1")
	if got := d.redact("bad example-pass-1 twice example-pass-1"); got != "bad *** twice ***" {
		t.Fatalf("redact = %q", got)
	}
	if got := redactSecret("é-é", []byte("é")); got != "é-é" {
		t.Fatalf("a short secret was replaced: %q", got)
	}
}

func TestFormSecretBytesAndWipeSecrets(t *testing.T) {
	f := openForm(t, rebuildSpec(maskedField("a"), blockField("c")))
	f.Focus("a")
	typeForm(f, "example-token")
	bufA := f.fields[f.index("a")].line.runes[:cap(f.fields[f.index("a")].line.runes)]
	f.Focus("c")
	f.Paste("line one\nline two")
	got := f.SecretBytes("a")
	if string(got) != "example-token" || string(f.SecretBytes("c")) != "line one\nline two" {
		t.Fatalf("SecretBytes = %q", got)
	}
	if f.SecretBytes("name") != nil || f.SecretBytes("nope") != nil {
		t.Fatal("only a masked field gives bytes")
	}
	clear(got)
	if f.Values()["a"].Text != "example-token" {
		t.Fatal("SecretBytes is not independent of the field")
	}
	bufC := f.fields[f.index("c")].line.runes[:cap(f.fields[f.index("c")].line.runes)]
	f.WipeSecrets()
	if !zeroed(bufA) || !zeroed(bufC) {
		t.Fatal("WipeSecrets left text")
	}
	if v := f.Values(); v["a"].Text != "" || v["c"].Text != "" || v["name"].Text != "basil" {
		t.Fatalf("values after wipe: %+v", v)
	}
	if f.Changed() {
		t.Fatal("a wiped form is unchanged again")
	}
}

func TestFormBlockEditsInPlaceAndOverwritesOnReplace(t *testing.T) {
	f := openForm(t, rebuildSpec(blockField("c")))
	f.Focus("c")
	typeBlock(f, "one\ntwo")
	line := &f.fields[f.index("c")].line
	buf := line.runes[:cap(line.runes)]
	f.Paste("replaced")
	if got := f.Values()["c"].Text; got != "replaced" {
		t.Fatalf("value %q", got)
	}
	for i := range buf[len("replaced"):] {
		if buf[len("replaced")+i] != 0 {
			t.Fatal("the replaced block keeps old text behind the new")
		}
	}
	f.Update(keyOf("enter"))
	typeForm(f, "x")
	if got := f.Values()["c"].Text; got != "replaced\nx" {
		t.Fatalf("appended value %q", got)
	}
	// Too long: refused and unchanged.
	if f.addToBlock(strings.Repeat("a", maxBlockBytes), false) || f.Values()["c"].Text != "replaced\nx" {
		t.Fatal("an overlong block must be refused whole")
	}
}

func TestRebuildOverwritesARemovedSecretAndKeepsAKeptOne(t *testing.T) {
	f := openForm(t, rebuildSpec(maskedField("a"), maskedField("b")))
	f.Focus("a")
	typeForm(f, "kept-example")
	f.Focus("b")
	typeForm(f, "gone-example")
	gone := f.fields[f.index("b")].line.runes[:cap(f.fields[f.index("b")].line.runes)]
	if err := f.Rebuild(rebuildSpec(maskedField("a"))); err != nil {
		t.Fatal(err)
	}
	if !zeroed(gone) {
		t.Fatal("a removed secret stays in memory")
	}
	if string(f.SecretBytes("a")) != "kept-example" {
		t.Fatal("a kept secret was lost")
	}
}

func TestFormRedactsWithoutAStringOfTheSecret(t *testing.T) {
	f := openForm(t, rebuildSpec(maskedField("a"), blockField("c")))
	f.Focus("a")
	typeForm(f, "example-token")
	f.Focus("c")
	f.Paste("line one\nline two")
	got := f.redact("bad example-token and line two and ab")
	if bytes.Contains([]byte(got), []byte("example-token")) || strings.Contains(got, "line two") || !strings.Contains(got, "and ab") {
		t.Fatalf("redact = %q", got)
	}
}
