package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// pathSectionSpec is the sample spec in a path form on the tab "advanced" of the settings area, which has
// sections, active section "s3" (Tools).
func pathSectionSpec(nav NavForm, width int) FrameSpec {
	spec := sampleSpec(width, 10)
	spec.Areas = sectionAreas()
	spec.Nav, spec.Workspace = nav, "body"
	spec.StatusTop = nav != NavPathLine // the path in the header shares its line with the states
	spec.ActiveArea, spec.ActiveTab, spec.ActiveSection = "settings", "advanced", "s3"
	spec.Focus = ZoneRows
	return spec
}

func keyedSectionAreas() []Area {
	a := sectionAreas()
	a[2].Key = "s"
	a[2].Tabs[0].Key = "g"
	a[2].Tabs[1].Key = "a"
	secs := a[2].Tabs[1].Sections
	secs[0].Key, secs[1].Key, secs[2].Key, secs[3].Key = "1", "2", "3", "4"
	return a
}

// The path names the area, the tab and the section; it takes the rows of every navigation line, the section
// line included, so the workspace is as high as without sections. Each piece is a click target of its level.
func TestPathLineHasThreePieces(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	spec := pathSectionSpec(NavPathLine, 60)
	plain := spec
	plain.Areas = sampleAreas()
	if f.Workspace(spec) != f.Workspace(plain) {
		t.Errorf("the path form changes the workspace: %+v, %+v", f.Workspace(spec), f.Workspace(plain))
	}
	out, targets := f.Render(spec)
	row := plainRows(out)[1]
	for _, w := range []string{"Settings v", "Advanced v", "Tools v"} {
		if !strings.Contains(row, w) {
			t.Errorf("%q misses %q", row, w)
		}
	}
	var got []Target
	for _, tg := range targets {
		if tg.Zone == ZonePath {
			got = append(got, tg)
		}
		if tg.Zone == ZoneSections {
			t.Errorf("section line target %+v", tg)
		}
	}
	want := []Target{{Area: "settings"}, {Area: "settings", Tab: "advanced"}, {Area: "settings", Tab: "advanced", Section: "s3"}}
	if len(got) != 3 {
		t.Fatalf("%d targets", len(got))
	}
	for i, tg := range got {
		if tg.Area != want[i].Area || tg.Tab != want[i].Tab || tg.Section != want[i].Section {
			t.Errorf("target %d: %+v, want %+v", i, tg, want[i])
		}
	}
	// A narrow line keeps the last piece, the current place, and cuts its name last.
	for width, keep := range map[int]string{24: "Tools", 9: "To"} {
		row := plainRows(first(f.Render(pathSectionSpec(NavPathLine, width))))[1]
		if !strings.Contains(row, keep) || strings.Contains(row, "Settings") || strings.Contains(row, "Advanced") {
			t.Errorf("width %d: %q", width, row)
		}
	}
	// A tab without sections ends the path at the tab.
	spec.ActiveTab = "general"
	if row := plainRows(first(f.Render(spec)))[1]; strings.Contains(row, "Tools") || !strings.Contains(row, "General") {
		t.Errorf("tab without sections: %q", row)
	}
}

func TestPathHeaderHasThreePieces(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	spec := pathSectionSpec(NavPathHeader, 100)
	out, targets := f.Render(spec)
	rows := plainRows(out)
	for _, w := range []string{"Settings v", "Advanced v", "Tools v"} {
		if !strings.Contains(rows[0], w) {
			t.Errorf("%q misses %q", rows[0], w)
		}
	}
	if strings.TrimSpace(rows[1]) == "" || rows[1][0] != '-' {
		t.Errorf("a navigation line stands: %q", rows[:2])
	}
	n := 0
	for _, tg := range targets {
		if tg.Zone == ZonePath {
			n++
			if tg.Rect.Y != 0 {
				t.Errorf("target %+v is not in the header", tg)
			}
		}
	}
	if n != 3 {
		t.Errorf("%d path targets", n)
	}
	// The current place stands at every width.
	for _, w := range []int{40, 24, 14} {
		if row := plainRows(first(f.Render(pathSectionSpec(NavPathHeader, w))))[0]; !strings.Contains(row, "T") {
			t.Errorf("width %d: %q", w, row)
		}
	}
}

// The choice field keeps the sub-tab line and the section line below the header; the path of the header is
// the area alone.
func TestHeaderChoiceKeepsTheSectionLine(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	spec := pathSectionSpec(NavHeaderChoice, 80)
	plain := spec
	plain.Areas = sampleAreas()
	if got, want := f.Workspace(spec).Height, f.Workspace(plain).Height-1; got != want {
		t.Errorf("workspace height %d, want %d", got, want)
	}
	out, targets := f.Render(spec)
	rows := plainRows(out)
	if !strings.Contains(rows[1], "General") || !strings.Contains(rows[2], ">Tools") || rows[3][0] != '-' {
		t.Errorf("sub-tab line and section line expected:\n%s", strings.Join(rows[:4], "\n"))
	}
	if strings.Contains(rows[0], "Tools") {
		t.Errorf("the header holds the section: %q", rows[0])
	}
	if got := len(sectionTargets(targets)); got != 4 {
		t.Errorf("%d section targets", got)
	}
	// Without sections on the tab the row stays, empty.
	spec.ActiveTab = "general"
	rows = plainRows(first(f.Render(spec)))
	if strings.TrimSpace(rows[2]) != "" || rows[3][0] != '-' {
		t.Errorf("empty section line expected: %q", rows[:4])
	}
}

// A click on each piece of the path opens the choice of its level; enter on the focused last piece opens that
// of the sections.
func TestPathNavOpensSections(t *testing.T) {
	spec := pathSectionSpec(NavPathLine, 80)
	p := samplePathNav(t, i18n.English)
	for _, tt := range []struct {
		r    MouseResult
		want string
	}{
		{MouseResult{Handled: true, Zone: ZonePath, Area: "settings"}, "overview"},
		{MouseResult{Handled: true, Zone: ZonePath, Area: "settings", Tab: "advanced"}, "tabs"},
		{MouseResult{Handled: true, Zone: ZonePath, Area: "settings", Tab: "advanced", Section: "s3"}, "sections"},
		{MouseResult{Handled: true, Zone: ZoneSections, Item: ItemTabsMore}, "sections"},
	} {
		if !p.OpenClick(spec, tt.r) {
			t.Fatalf("%+v opens nothing", tt.r)
		}
		v, _ := p.View(looks(t)["noneascii"], 60, 14)
		switch tt.want {
		case "overview":
			if !strings.Contains(v, "Advanced > Tools") {
				t.Errorf("the overview lacks the sections:\n%s", v)
			}
		case "tabs":
			if strings.Contains(v, " > ") || !strings.Contains(v, "General") {
				t.Errorf("the tab choice:\n%s", v)
			}
		case "sections":
			if strings.Contains(v, "General") && strings.Contains(v, "Tabs") || !strings.Contains(v, "Items") || strings.Contains(v, " > ") {
				t.Errorf("the section choice:\n%s", v)
			}
		}
		p.Close()
	}
	if !p.OpenFocused(spec) {
		t.Fatal("enter opens nothing")
	}
	if c, _ := p.Update(press("enter")); c != (PathChoice{Area: "settings", Tab: "advanced", Section: "s3"}) {
		t.Errorf("enter on the marked section chose %+v", c)
	}
	// No sections on the tab: no section choice.
	spec.ActiveTab = "general"
	if p.OpenSections(spec) || p.OpenClick(spec, MouseResult{Handled: true, Zone: ZoneSections, Item: ItemTabsMore}) {
		t.Error("the section choice opened on a tab without sections")
	}
	spec.ModeTab = "ex.setup"
	if p.OpenSections(spec) {
		t.Error("the section choice opened with a mode tab")
	}
}

// Every section is reached by arrow keys, key and click, in the overview and in the choice.
func TestPathNavReachesEverySection(t *testing.T) {
	spec := pathSectionSpec(NavPathLine, 80)
	spec.Areas = keyedSectionAreas()
	p := samplePathNav(t, i18n.English)
	if err := p.CheckAreas(spec.Areas); err != nil {
		t.Fatal(err)
	}
	ids := []NavSectionID{"s1", "s2", "s3", "s4"}
	for i, id := range ids {
		key := string(rune('1' + i))
		want := PathChoice{Area: "settings", Tab: "advanced", Section: id}
		p.OpenOverview(spec)
		if c, _ := p.Update(press(key)); c != want {
			t.Errorf("overview key %s chose %+v", key, c)
		}
		p.OpenSections(spec)
		if c, _ := p.Update(press(key)); c != want {
			t.Errorf("choice key %s chose %+v", key, c)
		}
	}
	// A key of a folded area does nothing; the tab keeps its own key.
	p.OpenOverview(spec)
	p.Update(press("s"))
	if c, _ := p.Update(press("3")); c != (PathChoice{}) || !p.Open() {
		t.Errorf("folded: %+v", c)
	}
	p.Close()
	p.OpenOverview(spec)
	if c, _ := p.Update(press("a")); c != (PathChoice{Area: "settings", Tab: "advanced"}) {
		t.Errorf("tab key chose %+v", c)
	}
	// Clicks, in both.
	for _, open := range []func(FrameSpec) bool{p.OpenOverview, p.OpenSections} {
		open(spec)
		view, targets, ok := p.Overlay(looks(t)["noneascii"], sampleScreen(80, 20), 80, 20, pathNavRoom(80, 20))
		if !ok {
			t.Fatal("no overlay")
		}
		m := NewMouseMap(targets, true, nil)
		for y, r := range plainRows(view) {
			if x := strings.Index(r, "Tools"); x >= 0 {
				if c, h := p.Click(clickAt(m, x, y)); c != (PathChoice{Area: "settings", Tab: "advanced", Section: "s3"}) || !h || p.Open() {
					t.Errorf("click chose %+v", c)
				}
			}
		}
		if p.Open() {
			t.Error("no click happened")
			p.Close()
		}
	}
}

// In the overview, which lists areas, tabs and sections, no key works twice; the choices are subsets.
func TestPathNavCheckAreasSectionKeys(t *testing.T) {
	p := samplePathNav(t, i18n.English)
	for name, mod := range map[string]func(a []Area){
		"section as area":  func(a []Area) { a[2].Tabs[1].Sections[0].Key = "s" },
		"section as tab":   func(a []Area) { a[2].Tabs[1].Sections[0].Key = "g" },
		"section in tab":   func(a []Area) { a[2].Tabs[1].Sections[0].Key = "2" },
		"other tab's twin": func(a []Area) { a[2].Tabs[0].Sections = []NavSection{{ID: "x", Title: "ex.items", Key: "4"}} },
	} {
		a := keyedSectionAreas()
		mod(a)
		if p.CheckAreas(a) == nil {
			t.Errorf("%s: accepted", name)
		}
		// An invalid set gives no entry keys.
		if k := p.entryKeys(a); k != nil {
			t.Errorf("%s: keys %v", name, k)
		}
	}
	// The package-level check stays per tab.
	a := keyedSectionAreas()
	a[2].Tabs[0].Sections = []NavSection{{ID: "x", Title: "ex.items", Key: "4"}}
	if err := CheckAreas(a); err != nil {
		t.Errorf("CheckAreas: %v", err)
	}
}

func TestGoldenSectionPaths(t *testing.T) {
	for _, tt := range []struct {
		name, look string
		nav        NavForm
		width      int
	}{
		{"frame.pathline.sections.golden", "mono", NavPathLine, 80},
		{"frame.pathline.sections.narrow.golden", "mono", NavPathLine, 26},
		{"frame.pathline.sections.dark.golden", "dark", NavPathLine, 80},
		{"frame.pathheader.sections.golden", "mono", NavPathHeader, 100},
		{"frame.pathheader.sections.narrow.golden", "mono", NavPathHeader, 32},
		{"frame.headerchoice.sections.golden", "mono", NavHeaderChoice, 80},
		{"frame.headerchoice.sections.noneascii.golden", "noneascii", NavHeaderChoice, 80},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f, _ := sampleFrame(t, looks(t)[tt.look], i18n.English)
			spec := pathSectionSpec(tt.nav, tt.width)
			spec.Height = 7
			if tt.nav != NavHeaderChoice {
				spec.Focus = ZonePath
			}
			checkGolden(t, tt.name, first(f.Render(spec))+"\n")
		})
	}
	for _, tt := range []struct {
		name     string
		overview bool
	}{{"pathnav.sections.overview.golden", true}, {"pathnav.sections.choice.golden", false}} {
		t.Run(tt.name, func(t *testing.T) {
			p := samplePathNav(t, i18n.English)
			spec := pathSectionSpec(NavPathLine, 80)
			spec.Areas = keyedSectionAreas()
			if tt.overview && !p.OpenOverview(spec) || !tt.overview && !p.OpenSections(spec) {
				t.Fatal("the overlay did not open")
			}
			view, _, ok := p.Overlay(looks(t)["noneascii"], sampleScreen(80, 20), 80, 20, pathNavRoom(80, 20))
			if !ok {
				t.Fatal("the overlay does not fit")
			}
			checkGolden(t, tt.name, view+"\n")
		})
	}
}
