package uiprefs

import (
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

func TestStatusBarRoundTripAndDefaultTop(t *testing.T) {
	s := statusSchema(t)
	if Default(s).StatusBar {
		t.Fatal("the bar is on by default")
	}
	path := Path(t.TempDir())
	for _, bottom := range []bool{true, false} {
		want := Default(s)
		want.StatusBar = bottom
		if err := Save(path, want, s); err != nil {
			t.Fatal(err)
		}
		if got := read(t, path); !strings.Contains(got, "status_bar: ") {
			t.Fatalf("file = %q", got)
		}
		if got, warnings := Load(path, s); !reflect.DeepEqual(got, want) || len(warnings) != 0 {
			t.Fatalf("Load() = %+v, %v; want %+v", got, warnings, want)
		}
	}
	write(t, path, "theme: sample dark\n")
	if got, warnings := Load(path, s); got.StatusBar || len(warnings) != 0 {
		t.Fatalf("Load() without the key = %+v, %v", got, warnings)
	}
	write(t, path, "status_bar: left\n")
	if got, warnings := Load(path, s); got.StatusBar || len(warnings) != 1 || !strings.Contains(warnings[0], "status_bar") {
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
	prefs.StatusBar = true
	if err := Validate(prefs, s); err == nil || !strings.Contains(err.Error(), "status_bar") {
		t.Fatalf("Validate() = %v", err)
	}
	write(t, path, "status_bar: true\n")
	if got, warnings := Load(path, s); got.StatusBar || len(warnings) != 1 {
		t.Fatalf("Load() = %+v, %v", got, warnings)
	}
}

// The field stands only where the schema offers it, and only then the hints name no place under the header.
func TestStatusBarField(t *testing.T) {
	for _, offered := range []bool{false, true} {
		s := testSchema(t)
		s.UsageLine, s.StatusBar = true, offered
		fields, err := Settings{Schema: s}.Fields(Default(s))
		if err != nil {
			t.Fatal(err)
		}
		hints := map[tui.FieldID]tui.TextID{}
		for _, f := range fields {
			hints[f.ID] = f.Hint
		}
		usage, footer := tui.TextSettingUsageHint, tui.TextSettingFooterHint
		if offered {
			usage, footer = tui.TextSettingUsageBarHint, tui.TextSettingFooterBarHint
		}
		if _, ok := hints[FieldStatusBar]; ok != offered || hints[FieldUsageLine] != usage || hints[FieldFooter] != footer {
			t.Errorf("offered %v: hints %v", offered, hints)
		}
		got, problems := Settings{Schema: s}.Take(Default(s), map[tui.FieldID]tui.FormValue{FieldStatusBar: {Choice: ChoiceOn}}, translator(t, i18n.English, nil))
		if got.StatusBar != offered || (len(problems) == 0) != offered {
			t.Errorf("offered %v: Take() = %v, %v", offered, got.StatusBar, problems)
		}
	}
}
