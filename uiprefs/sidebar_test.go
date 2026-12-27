package uiprefs

import (
	"os"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"
)

func sidebarSchema(t *testing.T) Schema {
	t.Helper()
	s := testSchema(t)
	s.Navigations = []string{NavigationTabs, NavigationSidebar}
	s.DefaultNavigation = NavigationTabs
	return s
}

func TestSidebarValuesRoundTripAndDefaults(t *testing.T) {
	s, path := sidebarSchema(t), Path(t.TempDir())
	if err := os.WriteFile(path, []byte("theme: terminal\nmouse: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, warnings := Load(path, s)
	if len(warnings) != 0 || p.SidebarWidth != tui.SidebarDefaultWidth || p.SidebarCollapsed {
		t.Fatalf("a file without the values: %+v, %q", p, warnings)
	}
	if err := Save(path, p, s); err != nil || strings.Contains(read(t, path), "sidebar_") {
		t.Fatalf("the defaults: %v\n%s", err, read(t, path))
	}
	p.SidebarWidth, p.SidebarCollapsed = tui.SidebarWidest, true
	if err := Save(path, p, s); err != nil {
		t.Fatal(err)
	}
	got, warnings := Load(path, s)
	if len(warnings) != 0 || got.SidebarWidth != tui.SidebarWidest || !got.SidebarCollapsed {
		t.Fatalf("after a save: %+v, %q\n%s", got, warnings, read(t, path))
	}
}

func TestSidebarValuesThatAreInvalid(t *testing.T) {
	s, path := sidebarSchema(t), Path(t.TempDir())
	for _, width := range []string{"17", "37", "1000000000000000000000", "-20", "wide"} {
		if err := os.WriteFile(path, []byte("sidebar_width: "+width+"\nsidebar_collapsed: maybe\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		p, warnings := Load(path, s)
		if len(warnings) != 2 || p.SidebarWidth != tui.SidebarDefaultWidth || p.SidebarCollapsed {
			t.Errorf("%s: %+v, %q", width, p, warnings)
		}
	}
	p := Default(s)
	p.SidebarWidth = tui.SidebarNarrowest - 1
	if Validate(p, s) == nil {
		t.Error("a width below the limit is valid")
	}
}

func TestSidebarValuesWithoutASidebar(t *testing.T) {
	s, path := testSchema(t), Path(t.TempDir())
	if err := os.WriteFile(path, []byte("sidebar_width: 30\nsidebar_collapsed: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, warnings := Load(path, s)
	if len(warnings) != 2 || p.SidebarWidth != 0 || p.SidebarCollapsed {
		t.Fatalf("%+v, %q", p, warnings)
	}
	if err := Save(path, p, s); err != nil || strings.Contains(read(t, path), "sidebar_") {
		t.Fatalf("%v\n%s", err, read(t, path))
	}
	p.SidebarCollapsed = true
	if Validate(p, s) == nil {
		t.Error("a sidebar value is valid without a sidebar")
	}
}
