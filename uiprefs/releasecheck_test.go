package uiprefs

import (
	"reflect"
	"strings"
	"testing"
)

func releaseCheckSchema(t *testing.T) Schema {
	s := testSchema(t)
	s.ReleaseCheck = true
	return s
}

func TestReleaseCheckRoundTripAndDefaultOn(t *testing.T) {
	s := releaseCheckSchema(t)
	if !Default(s).ReleaseCheck {
		t.Fatal("the release check is off by default")
	}
	path := Path(t.TempDir())
	// A file without the key keeps the default.
	write(t, path, "theme: sample dark\n")
	if got, warnings := Load(path, s); !got.ReleaseCheck || len(warnings) != 0 {
		t.Fatalf("Load() = %+v, %v", got, warnings)
	}
	for _, on := range []bool{true, false} {
		want := Default(s)
		want.ReleaseCheck = on
		if err := Save(path, want, s); err != nil {
			t.Fatal(err)
		}
		line := "release_check: false\n"
		if on {
			line = "release_check: true\n"
		}
		if got := read(t, path); !strings.Contains(got, line) {
			t.Fatalf("file = %q, want %q", got, line)
		}
		if got, warnings := Load(path, s); !reflect.DeepEqual(got, want) || len(warnings) != 0 {
			t.Fatalf("Load() = %+v, %v; want %+v", got, warnings, want)
		}
	}
}

func TestReleaseCheckInvalidValue(t *testing.T) {
	s := releaseCheckSchema(t)
	path := Path(t.TempDir())
	write(t, path, "release_check: maybe\n")
	got, warnings := LoadWarnings(path, s)
	if !got.ReleaseCheck || len(warnings) != 1 || !strings.Contains(warnings[0].String(), "release_check") ||
		!strings.HasPrefix(string(warnings[0].ID), "tui.prefs.") {
		t.Fatalf("LoadWarnings() = %+v, %v", got, warnings)
	}
}

// Without the offer the setting does not exist: false by default, refused when true, ignored with a warning
// in the file, and never written.
func TestReleaseCheckNotOffered(t *testing.T) {
	s := testSchema(t)
	prefs := Default(s)
	if prefs.ReleaseCheck {
		t.Fatal("the release check is on without an offer")
	}
	path := Path(t.TempDir())
	if err := Save(path, prefs, s); err != nil {
		t.Fatal(err)
	}
	if got := read(t, path); strings.Contains(got, "release_check") {
		t.Fatalf("file = %q", got)
	}
	prefs.ReleaseCheck = true
	if err := Validate(prefs, s); err == nil || !strings.Contains(err.Error(), "release_check") {
		t.Fatalf("Validate() = %v", err)
	}
	if err := Save(path, prefs, s); err == nil || !strings.Contains(err.Error(), "release_check") {
		t.Fatalf("Save() = %v", err)
	}
	write(t, path, "release_check: true\n")
	got, warnings := Load(path, s)
	if got.ReleaseCheck || len(warnings) != 1 {
		t.Fatalf("Load() = %+v, %v", got, warnings)
	}
}

func TestReleaseCheckIsNoWriteKey(t *testing.T) {
	s := testSchema(t)
	s.WriteKeys = map[string]any{"release_check": true}
	if err := Validate(Default(s), s); err == nil || !strings.Contains(err.Error(), "release_check") {
		t.Fatalf("Validate() = %v", err)
	}
}
