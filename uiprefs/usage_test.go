package uiprefs

import (
	"reflect"
	"strings"
	"testing"
)

func usageSchema(t *testing.T) Schema {
	s := testSchema(t)
	s.UsageLine = true
	return s
}

func TestUsageRoundTripAndDefaultOn(t *testing.T) {
	s := usageSchema(t)
	if !Default(s).UsageLine {
		t.Fatal("the usage line is off by default")
	}
	path := Path(t.TempDir())
	want := Default(s)
	want.UsageLine = false
	if err := Save(path, want, s); err != nil {
		t.Fatal(err)
	}
	if got := read(t, path); !strings.Contains(got, "usage: false\n") {
		t.Fatalf("file = %q", got)
	}
	if got, warnings := Load(path, s); !reflect.DeepEqual(got, want) || len(warnings) != 0 {
		t.Fatalf("Load() = %+v, %v; want %+v", got, warnings, want)
	}
	// A file without the key keeps the default.
	write(t, path, "theme: sample dark\n")
	if got, warnings := Load(path, s); !got.UsageLine || len(warnings) != 0 {
		t.Fatalf("Load() = %+v, %v", got, warnings)
	}
}

func TestUsageInvalidValue(t *testing.T) {
	s := usageSchema(t)
	path := Path(t.TempDir())
	write(t, path, "usage: maybe\n")
	got, warnings := Load(path, s)
	if !got.UsageLine || len(warnings) != 1 || !strings.Contains(warnings[0], "usage") {
		t.Fatalf("Load() = %+v, %v", got, warnings)
	}
}

// Without the offer the setting does not exist: false by default, refused when true, ignored with a warning
// in the file, and never written.
func TestUsageNotOffered(t *testing.T) {
	s := testSchema(t)
	prefs := Default(s)
	if prefs.UsageLine {
		t.Fatal("the usage line is on without an offer")
	}
	path := Path(t.TempDir())
	if err := Save(path, prefs, s); err != nil {
		t.Fatal(err)
	}
	if got := read(t, path); strings.Contains(got, "usage") {
		t.Fatalf("file = %q", got)
	}
	prefs.UsageLine = true
	if err := Validate(prefs, s); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("Validate() = %v", err)
	}
	write(t, path, "usage: true\n")
	got, warnings := Load(path, s)
	if got.UsageLine || len(warnings) != 1 {
		t.Fatalf("Load() = %+v, %v", got, warnings)
	}
}
