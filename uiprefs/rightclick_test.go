package uiprefs

import (
	"reflect"
	"strings"
	"testing"
)

func rightClickSchema(t *testing.T) Schema {
	s := testSchema(t)
	s.RightClick = true
	return s
}

func TestRightClickRoundTripAndDefaultOn(t *testing.T) {
	s := rightClickSchema(t)
	if !Default(s).RightClick {
		t.Fatal("the right click is off by default")
	}
	path := Path(t.TempDir())
	// A file from before the setting keeps the default and warns of nothing.
	write(t, path, "theme: sample dark\nicons: nerdfont\n")
	if got, warnings := Load(path, s); !got.RightClick || len(warnings) != 0 {
		t.Fatalf("Load() = %+v, %v", got, warnings)
	}
	for _, on := range []bool{true, false} {
		want := Default(s)
		want.RightClick = on
		if err := Save(path, want, s); err != nil {
			t.Fatal(err)
		}
		line := "right_click: false\n"
		if on {
			line = "right_click: true\n"
		}
		if got := read(t, path); !strings.Contains(got, line) {
			t.Fatalf("file = %q, want %q", got, line)
		}
		if got, warnings := Load(path, s); !reflect.DeepEqual(got, want) || len(warnings) != 0 {
			t.Fatalf("Load() = %+v, %v; want %+v", got, warnings, want)
		}
	}
	write(t, path, "right_click: maybe\n")
	if got, warnings := Load(path, s); !got.RightClick || len(warnings) != 1 || !strings.Contains(warnings[0], "right_click") {
		t.Fatalf("Load() = %+v, %v", got, warnings)
	}
}

// Without the offer the setting does not exist: false by default, refused when true, ignored with a warning
// in the file, and never written.
func TestRightClickNotOffered(t *testing.T) {
	s := testSchema(t)
	prefs := Default(s)
	if prefs.RightClick {
		t.Fatal("the right click is on without an offer")
	}
	path := Path(t.TempDir())
	if err := Save(path, prefs, s); err != nil {
		t.Fatal(err)
	}
	if got := read(t, path); strings.Contains(got, "right_click") {
		t.Fatalf("file = %q", got)
	}
	prefs.RightClick = true
	if err := Save(path, prefs, s); err == nil || !strings.Contains(err.Error(), "right_click") {
		t.Fatalf("Save() = %v", err)
	}
	write(t, path, "right_click: true\n")
	if got, warnings := Load(path, s); got.RightClick || len(warnings) != 1 {
		t.Fatalf("Load() = %+v, %v", got, warnings)
	}
	s.WriteKeys = map[string]any{"right_click": true}
	if err := Validate(Default(s), s); err == nil || !strings.Contains(err.Error(), "right_click") {
		t.Fatalf("Validate() = %v", err)
	}
}
