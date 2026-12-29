package uiprefs

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

func statusSchema(t *testing.T) Schema {
	s := testSchema(t)
	s.StatusBar = true
	return s
}

func TestStatusBarRoundTripAndDefaultBottom(t *testing.T) {
	s := statusSchema(t)
	if Default(s).StatusTop {
		t.Fatal("the states stand at the top by default")
	}
	path := Path(t.TempDir())
	for _, top := range []bool{true, false} {
		want := Default(s)
		want.StatusTop = top
		if err := Save(path, want, s); err != nil {
			t.Fatal(err)
		}
		if got := read(t, path); !strings.Contains(got, fmt.Sprintf("status_bar: %t\n", !top)) {
			t.Fatalf("file = %q", got)
		}
		if got, warnings := Load(path, s); !reflect.DeepEqual(got, want) || len(warnings) != 0 {
			t.Fatalf("Load() = %+v, %v; want %+v", got, warnings, want)
		}
	}
	write(t, path, "theme: sample dark\n")
	if got, warnings := Load(path, s); got.StatusTop || len(warnings) != 0 {
		t.Fatalf("Load() without the key = %+v, %v", got, warnings)
	}
	write(t, path, "status_bar: left\n")
	if got, warnings := Load(path, s); got.StatusTop || len(warnings) != 1 || !strings.Contains(warnings[0], "status_bar") {
		t.Fatalf("Load() = %+v, %v", got, warnings)
	}
}

func TestStatusBarNotOffered(t *testing.T) {
	s := testSchema(t)
	path := Path(t.TempDir())
	prefs := Default(s)
	if err := Save(path, prefs, s); err != nil {
		t.Fatal(err)
	}
	if got := read(t, path); strings.Contains(got, "status_bar") {
		t.Fatalf("file = %q", got)
	}
	prefs.StatusTop = true
	if err := Validate(prefs, s); err == nil || !strings.Contains(err.Error(), "status_bar") {
		t.Fatalf("Validate() = %v", err)
	}
	write(t, path, "status_bar: true\n")
	if got, warnings := Load(path, s); got.StatusTop || len(warnings) != 1 {
		t.Fatalf("Load() = %+v, %v", got, warnings)
	}
}

// The field stands only where the schema offers it, with the bottom as its first choice and default.
func TestStatusBarField(t *testing.T) {
	for _, offered := range []bool{false, true} {
		s := testSchema(t)
		s.StatusBar = offered
		fields, err := Settings{Schema: s}.Fields(Default(s))
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, f := range fields {
			if f.ID == FieldStatusBar {
				found = true
				if f.Choices[0].Label != tui.TextSettingStatusBottom || f.Value.Choice != f.Choices[0].ID {
					t.Errorf("field %+v", f)
				}
			}
		}
		if found != offered {
			t.Errorf("offered %v: field %v", offered, found)
		}
		got, problems := Settings{Schema: s}.Take(Default(s), map[tui.FieldID]tui.FormValue{FieldStatusBar: {Choice: ChoiceOn}}, translator(t, i18n.English, nil))
		if got.StatusTop != offered || (len(problems) == 0) != offered {
			t.Errorf("offered %v: Take() = %v, %v", offered, got.StatusTop, problems)
		}
	}
}
