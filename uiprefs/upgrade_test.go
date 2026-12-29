package uiprefs

import (
	"reflect"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// A file as v0.65.0 writes it, with every key off its default, loads without a warning and keeps every value.
func TestFileOfV0650KeepsEveryValue(t *testing.T) {
	s := testSchema(t)
	s.Navigations = []string{NavigationTabs, NavigationSidebar}
	s.DefaultNavigation = NavigationTabs
	s.UsageLine, s.ReleaseCheck, s.Pictures, s.RightClick = true, true, true, true
	path := Path(t.TempDir())
	write(t, path, `theme: sample dark
start: items
icons: nerdfont
language: deutsch
mouse: false
editor: sample-editor --wait
navigation: sidebar
usage: false
release_check: false
pictures: false
right_click: false
footer: 1
keys:
  save: ctrl+x
`)
	want := Default(s)
	want.Theme, want.Start, want.Icons, want.Language = "sample dark", "items", IconsNerdFont, LanguageGerman
	want.MouseEnabled, want.Editor, want.Navigation = false, "sample-editor --wait", NavigationSidebar
	want.UsageLine, want.ReleaseCheck, want.Pictures, want.RightClick = false, false, false, false
	want.FooterRows, want.Keys = 1, map[tui.ActionID]string{"save": "ctrl+x"}
	got, warnings := Load(path, s)
	if len(warnings) != 0 || !reflect.DeepEqual(got, want) {
		t.Fatalf("Load() = %+v, %v; want %+v", got, warnings, want)
	}
}

// v0.66.0 stored the place of the states under status_bar with the top as its default, so both values stay as stored.
func TestFileOfV0660KeepsThePlaceOfTheStates(t *testing.T) {
	s := testSchema(t)
	s.StatusBar = true
	path := Path(t.TempDir())
	for content, top := range map[string]bool{"status_bar: true\n": false, "status_bar: false\n": true} {
		write(t, path, content)
		if got, warnings := Load(path, s); got.StatusTop != top || len(warnings) != 0 {
			t.Errorf("Load(%q) = %v, %v; want %v", content, got.StatusTop, warnings, top)
		}
	}
}
