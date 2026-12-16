package uiprefs

import (
	"reflect"
	"strings"
	"testing"
)

// The footer setting is offered by every schema: up to two lines by default and kept out of the
// file then, one as "footer: 1", and a value outside 1 and 2 warns and falls back to the default.
func TestFooterRoundTripAndDefaultTwo(t *testing.T) {
	s := testSchema(t)
	if got := Default(s).FooterRows; got != 2 {
		t.Fatalf("default footer = %d", got)
	}
	path := Path(t.TempDir())
	want := Default(s)
	want.FooterRows = 1
	if err := Save(path, want, s); err != nil {
		t.Fatal(err)
	}
	if got := read(t, path); !strings.Contains(got, "footer: 1\n") {
		t.Fatalf("file = %q", got)
	}
	if got, warnings := Load(path, s); !reflect.DeepEqual(got, want) || len(warnings) != 0 {
		t.Fatalf("Load() = %+v, %v; want %+v", got, warnings, want)
	}
	want.FooterRows = 2
	if err := Save(path, want, s); err != nil {
		t.Fatal(err)
	}
	if got := read(t, path); strings.Contains(got, "footer") {
		t.Fatalf("file = %q", got)
	}
	write(t, path, "footer: 2\n")
	if got, warnings := Load(path, s); got.FooterRows != 2 || len(warnings) != 0 {
		t.Fatalf("Load() = %+v, %v", got, warnings)
	}
}

func TestFooterInvalidValueWarnsAndFallsBack(t *testing.T) {
	s := testSchema(t)
	for _, v := range []string{"3", "0", "two", "true"} {
		path := Path(t.TempDir())
		write(t, path, "footer: "+v+"\n")
		got, warnings := Load(path, s)
		if got.FooterRows != 2 || len(warnings) != 1 || !strings.Contains(warnings[0], "footer") {
			t.Errorf("footer %q: Load() = %+v, %v", v, got, warnings)
		}
	}
	bad := Default(s)
	bad.FooterRows = 3
	if err := Validate(bad, s); err == nil {
		t.Error("Validate accepts footer 3")
	}
	if err := Save(Path(t.TempDir()), bad, s); err == nil {
		t.Error("Save accepts footer 3")
	}
}
