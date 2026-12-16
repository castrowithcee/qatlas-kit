package uiprefs

import (
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"
)

func picturesSchema(t *testing.T) Schema {
	s := testSchema(t)
	s.Pictures = true
	return s
}

func TestPicturesRoundTripAndDefaultOn(t *testing.T) {
	s := picturesSchema(t)
	if !Default(s).Pictures {
		t.Fatal("the pictures are off by default")
	}
	path := Path(t.TempDir())
	// A file from before the setting keeps the default and warns of nothing.
	write(t, path, "theme: sample dark\nicons: nerdfont\n")
	if got, warnings := Load(path, s); !got.Pictures || len(warnings) != 0 {
		t.Fatalf("Load() = %+v, %v", got, warnings)
	}
	for _, on := range []bool{true, false} {
		want := Default(s)
		want.Pictures = on
		if err := Save(path, want, s); err != nil {
			t.Fatal(err)
		}
		line := "pictures: false\n"
		if on {
			line = "pictures: true\n"
		}
		if got := read(t, path); !strings.Contains(got, line) {
			t.Fatalf("file = %q, want %q", got, line)
		}
		if got, warnings := Load(path, s); !reflect.DeepEqual(got, want) || len(warnings) != 0 {
			t.Fatalf("Load() = %+v, %v; want %+v", got, warnings, want)
		}
	}
	write(t, path, "pictures: maybe\n")
	if got, warnings := Load(path, s); !got.Pictures || len(warnings) != 1 || !strings.Contains(warnings[0], "pictures") {
		t.Fatalf("Load() = %+v, %v", got, warnings)
	}
}

// Without the offer the setting does not exist: false by default, refused when true, ignored with a warning
// in the file, and never written.
func TestPicturesNotOffered(t *testing.T) {
	s := testSchema(t)
	prefs := Default(s)
	if prefs.Pictures {
		t.Fatal("the pictures are on without an offer")
	}
	path := Path(t.TempDir())
	if err := Save(path, prefs, s); err != nil {
		t.Fatal(err)
	}
	if got := read(t, path); strings.Contains(got, "pictures") {
		t.Fatalf("file = %q", got)
	}
	prefs.Pictures = true
	if err := Save(path, prefs, s); err == nil || !strings.Contains(err.Error(), "pictures") {
		t.Fatalf("Save() = %v", err)
	}
	write(t, path, "pictures: true\n")
	if got, warnings := Load(path, s); got.Pictures || len(warnings) != 1 {
		t.Fatalf("Load() = %+v, %v", got, warnings)
	}
	s.WriteKeys = map[string]any{"pictures": true}
	if err := Validate(Default(s), s); err == nil || !strings.Contains(err.Error(), "pictures") {
		t.Fatalf("Validate() = %v", err)
	}
}

func TestIconChoiceFollowsTheSettings(t *testing.T) {
	prefs := Default(picturesSchema(t))
	if got := prefs.IconChoice(); got != (tui.IconChoice{}) {
		t.Errorf("the defaults give %+v", got)
	}
	for icons, form := range map[string]tui.IconForm{IconsUnicode: tui.IconSymbols, IconsNerdFont: tui.IconNerdFont, IconsNone: tui.IconNone} {
		prefs.Icons, prefs.Pictures = icons, false
		if got := prefs.IconChoice(); got != (tui.IconChoice{Form: form, NoPictures: true}) {
			t.Errorf("%s gives %+v", icons, got)
		}
	}
}
