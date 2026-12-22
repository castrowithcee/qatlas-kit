package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// sectionAreas is sampleAreas with sections on the second tab of the settings area: four of them, the
// third starting a group.
func sectionAreas() []Area {
	return []Area{
		{ID: "overview", Title: "ex.overview"},
		{ID: "items", Title: "ex.items"},
		{ID: "settings", Title: "ex.settings", Tabs: []Tab{
			{ID: "general", Title: "ex.general"},
			{ID: "advanced", Title: "ex.advanced", Sections: []NavSection{
				{ID: "s1", Title: "ex.general"},
				{ID: "s2", Title: "ex.advanced", Short: "ex.advanced.short"},
				{ID: "s3", Title: "ex.tools", GroupStart: true},
				{ID: "s4", Title: "ex.items"},
			}},
		}},
	}
}

func sectionSpec(width int, tab TabID, section NavSectionID, focus FocusZone) FrameSpec {
	return FrameSpec{Width: width, Height: 10, Areas: sectionAreas(), ActiveArea: "settings", ActiveTab: tab,
		ActiveSection: section, Focus: focus, Workspace: "body"}
}

func sectionTargets(targets []Target) []Target {
	var out []Target
	for _, tg := range targets {
		if tg.Zone == ZoneSections {
			out = append(out, tg)
		}
	}
	return out
}

// The section line stands as soon as any tab has sections, empty where the active tab has none, so the
// workspace keeps its place and height; without sections the frame is the one it was.
func TestSectionLineIsFixedWhereAnyTabHasSections(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	with, without := sectionSpec(60, "advanced", "s2", ZoneRows), sectionSpec(60, "general", "", ZoneRows)
	plain := sectionSpec(60, "advanced", "", ZoneRows)
	plain.Areas = sampleAreas()
	if f.Workspace(with) != f.Workspace(without) {
		t.Errorf("workspace moves between tabs: %+v, %+v", f.Workspace(with), f.Workspace(without))
	}
	if got, want := f.Workspace(with).Height, f.Workspace(plain).Height-1; got != want {
		t.Errorf("workspace height %d, want %d", got, want)
	}
	out, targets := f.Render(without)
	rows := plainRows(out)
	if strings.TrimSpace(rows[3]) != "" || rows[4][0] != '-' || len(rows) != 10 {
		t.Errorf("empty section line expected before the rule: %q", rows)
	}
	if len(sectionTargets(targets)) != 0 {
		t.Error("empty section line has targets")
	}
	if rows = plainRows(first(f.Render(plain))); rows[3][0] != '-' {
		t.Errorf("a frame without sections gained a row: %q", rows[3])
	}
	if hasSectionLine(plain) {
		t.Error("section line without sections")
	}
	// The mode tab and the other navigation forms leave the line empty or out.
	mode := with
	mode.ModeTab = "ex.setup"
	if rows = plainRows(first(f.Render(mode))); strings.TrimSpace(rows[3]) != "" {
		t.Errorf("section line under the mode tab: %q", rows[3])
	}
	for _, nav := range []NavForm{NavPathLine, NavPathHeader} {
		spec := with
		spec.Nav = nav
		if hasSectionLine(spec) {
			t.Errorf("form %d draws the section line", nav)
		}
	}
}

// The active section stands behind a mark; without colour the mark and the lack of brackets and parentheses
// tell the line from the tab line and the sub-tab line. An empty or unknown active section is the first.
func TestSectionLineMarksTheActiveSection(t *testing.T) {
	for _, c := range []struct {
		look, active, want string
	}{
		{"noneascii", "s2", "General   >Advanced  |  Tools   Items"},
		{"noneascii", "", ">General   Advanced  |  Tools   Items"},
		{"noneascii", "nosuch", ">General   Advanced  |  Tools   Items"},
		{"mono", "s4", "General   Advanced  |  Tools   ▸Items"},
		{"dark", "s3", "General   Advanced  |  ▸Tools   Items"},
	} {
		f, _ := sampleFrame(t, looks(t)[c.look], i18n.English)
		row := plainRows(first(f.Render(sectionSpec(60, "advanced", NavSectionID(c.active), ZoneRows))))[3]
		if got := strings.TrimSpace(row); got != c.want {
			t.Errorf("%s/%q: %q, want %q", c.look, c.active, got, c.want)
		}
		if strings.ContainsAny(row, "[]()") {
			t.Errorf("%s: brackets on the section line: %q", c.look, row)
		}
	}
}

// The sections are dimmed, the active one is not, and it is neither bold nor underlined like the active
// sub-tab; the sub-tab line keeps its accent text.
func TestSectionLineIsDimmedAndWeakerThanTheSubTabLine(t *testing.T) {
	for _, look := range []string{"dark", "mono"} {
		f, _ := sampleFrame(t, looks(t)[look], i18n.English)
		lines := strings.Split(first(f.Render(sectionSpec(60, "advanced", "s2", ZoneRows))), "\n")
		sgr := func(line, word string) string {
			i := strings.Index(line, word)
			if i < 0 {
				t.Fatalf("%s: %q not in %q", look, word, line)
			}
			j := strings.LastIndex(line[:i], "\x1b[")
			if j < 0 {
				return ""
			}
			return line[j:i]
		}
		active, dim := sgr(lines[3], "▸Advanced"), sgr(lines[3], "General")
		if active == dim || dim == "" {
			t.Errorf("%s: active %q, dimmed %q", look, active, dim)
		}
		if strings.Contains(active, "[1") || strings.Contains(active, ";1m") || strings.Contains(active, "4m") {
			t.Errorf("%s: the active section is bold or underlined: %q", look, active)
		}
		if look == "mono" && dim != "\x1b[2m " {
			t.Errorf("mono sections are not faint: %q", dim)
		}
		if sub := sgr(lines[2], "A"); sub == active {
			t.Errorf("%s: sub-tab line and section line draw the active one alike: %q", look, sub)
		}
	}
}

// The targets lie on the text of the sections and carry the section with its tab and area; a separator is
// none.
func TestSectionTargetsCoverTheirText(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	out, targets := f.Render(sectionSpec(60, "advanced", "s2", ZoneSections))
	row := []rune(plainRows(out)[3])
	want := map[NavSectionID]string{"s1": "General", "s2": "Advanced", "s3": "Tools", "s4": "Items"}
	ts := sectionTargets(targets)
	if len(ts) != 4 {
		t.Fatalf("%d targets", len(ts))
	}
	for _, tg := range ts {
		got := strings.TrimSpace(string(row[tg.Rect.X : tg.Rect.X+tg.Rect.Width]))
		if tg.Rect.Y != 3 || tg.Area != "settings" || tg.Tab != "advanced" || !strings.Contains(got, want[tg.Section]) {
			t.Errorf("target %+v covers %q", tg, got)
		}
	}
	m := NewMouseMap(targets, true, nil)
	if r := clickAt(m, ts[2].Rect.X+1, 3); r.Section != "s3" || r.Tab != "advanced" || r.Zone != ZoneSections || !r.Handled {
		t.Errorf("click: %+v", r)
	}
}

// The line shortens like the sub-tab line: short forms, then a window around the active section with
// counters whose targets name the zone, the area and the tab, and never a wrap.
func TestSectionLineShortensWithCounters(t *testing.T) {
	f, _ := sampleFrame(t, looks(t)["noneascii"], i18n.English)
	for _, c := range []struct {
		width  int
		active NavSectionID
		want   string
	}{
		{44, "s2", "General   >Advanced  |  Tools   Items"},
		{30, "s2", "General >Advanced +2>"},
		{22, "s2", "<+1 >Advanced +2>"},
		{14, "s4", "<+3 >Items"},
	} {
		out, targets := f.Render(sectionSpec(c.width, "advanced", c.active, ZoneRows))
		row := plainRows(out)[3]
		if got := strings.TrimSpace(row); got != c.want {
			t.Errorf("%d columns: %q, want %q", c.width, got, c.want)
		}
		for _, tg := range sectionTargets(targets) {
			if tg.Rect.X+tg.Rect.Width > c.width {
				t.Errorf("%d columns: target %+v leaves the line", c.width, tg)
			}
			if tg.Item == ItemTabsMore {
				if tg.Area != "settings" || tg.Tab != "advanced" || tg.Section != "" {
					t.Errorf("counter target %+v", tg)
				}
				got := strings.TrimSpace(string([]rune(row)[tg.Rect.X : tg.Rect.X+tg.Rect.Width]))
				if !strings.Contains(got, "+") {
					t.Errorf("counter target covers %q", got)
				}
			}
		}
	}
}

// Tab, shift+tab and the level steps know the zone of the sections, after the sub-tabs and before the path
// line; the work zones do not depend on their place in the order.
func TestSectionZoneJoinsTheOrder(t *testing.T) {
	all := []FocusZone{ZoneRows, ZoneSections, ZoneTabs, ZoneSubtabs}
	for _, c := range []struct {
		current FocusZone
		step    int
		want    FocusZone
	}{
		{ZoneSubtabs, 1, ZoneSections}, {ZoneSections, 1, ZoneRows}, {ZoneRows, 1, ZoneTabs},
		{ZoneSections, -1, ZoneSubtabs}, {ZoneTabs, -1, ZoneRows},
	} {
		if got := CycleZone(all, c.current, c.step); got != c.want {
			t.Errorf("CycleZone(%s, %d) = %s, want %s", c.current, c.step, got, c.want)
		}
	}
	path := []FocusZone{ZonePath, ZoneSections, ZoneRows}
	if got := CycleZone(path, ZoneSections, 1); got != ZonePath {
		t.Errorf("sections then path: %s", got)
	}
	for _, c := range []struct {
		name    string
		zones   []FocusZone
		current FocusZone
		step    int
		want    FocusZone
	}{
		{"down to sections", all, ZoneSubtabs, 1, ZoneSections},
		{"down to rows", all, ZoneSections, 1, ZoneRows},
		{"up to sections", all, ZoneRows, -1, ZoneSections},
		{"up to subtabs", all, ZoneSections, -1, ZoneSubtabs},
		{"two down", all, ZoneTabs, 2, ZoneSections},
		{"skip missing subtabs", []FocusZone{ZoneTabs, ZoneSections, ZoneRows}, ZoneTabs, 1, ZoneSections},
		{"sections without tabs", []FocusZone{ZoneSections, ZoneRows}, ZoneRows, -1, ZoneSections},
		{"before the path", []FocusZone{ZoneSections, ZonePath, ZoneRows}, ZoneSections, 1, ZonePath},
		{"clamp", all, ZoneRows, 1, ZoneRows},
		{"absent sections", []FocusZone{ZoneTabs, ZoneRows}, ZoneSections, 1, ZoneTabs},
		{"detail up", []FocusZone{ZoneSections, ZoneDetail}, ZoneDetail, -1, ZoneSections},
	} {
		if got := StepZoneLevel(c.zones, c.current, c.step); got != c.want {
			t.Errorf("%s: StepZoneLevel(%s, %d) = %s, want %s", c.name, c.current, c.step, got, c.want)
		}
	}
}

func TestStepSectionWraps(t *testing.T) {
	tab := sectionAreas()[2].Tabs[1]
	for _, c := range []struct {
		active NavSectionID
		step   int
		want   NavSectionID
	}{{"s1", -1, "s4"}, {"s4", 1, "s1"}, {"s2", 1, "s3"}, {"", 1, "s1"}, {"nosuch", -1, "s1"}} {
		if got := StepSection(tab, c.active, c.step); got != c.want {
			t.Errorf("StepSection(%q, %d) = %q, want %q", c.active, c.step, got, c.want)
		}
	}
	if got := StepSection(Tab{}, "x", 1); got != "x" {
		t.Errorf("StepSection without sections = %q", got)
	}
}

func TestCheckAreasRejectsBadSections(t *testing.T) {
	if err := CheckAreas(sectionAreas()); err != nil {
		t.Fatalf("section areas: %v", err)
	}
	with := func(secs ...NavSection) []Area {
		return []Area{{ID: "a", Title: "ex.items", Tabs: []Tab{{ID: "t", Title: "ex.general", Sections: secs}}}}
	}
	for name, c := range map[string]struct {
		areas []Area
		want  string
	}{
		"empty ID":     {with(NavSection{Title: "ex.items"}), "section 1 has no ID"},
		"repeated ID":  {with(NavSection{ID: "s", Title: "ex.items"}, NavSection{ID: "s", Title: "ex.tools"}), `section "s" is listed twice`},
		"no title":     {with(NavSection{ID: "s"}), `section "s" has no title`},
		"short":        {with(NavSection{ID: "s", Title: "ex.items", Short: "ex.items"}), "the short form is the title"},
		"bad key":      {with(NavSection{ID: "s", Title: "ex.items", Key: "ab"}), "no ASCII letter or digit"},
		"control key":  {with(NavSection{ID: "s", Title: "ex.items", Key: "\x1b"}), "no ASCII letter or digit"},
		"repeated key": {with(NavSection{ID: "s", Title: "ex.items", Key: "k"}, NavSection{ID: "u", Title: "ex.tools", Key: "k"}), "already the key"},
	} {
		if err := CheckAreas(c.areas); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	// Equal keys on sections of different tabs are no clash of the section line.
	two := []Area{{ID: "a", Title: "ex.items", Tabs: []Tab{
		{ID: "t", Title: "ex.general", Sections: []NavSection{{ID: "s", Title: "ex.items", Key: "k"}}},
		{ID: "u", Title: "ex.tools", Sections: []NavSection{{ID: "s", Title: "ex.items", Key: "k"}}},
	}}}
	if err := CheckAreas(two); err != nil {
		t.Errorf("same section key on two tabs: %v", err)
	}
}

func TestGoldenFrameSections(t *testing.T) {
	for _, tt := range []struct {
		name, look string
		width      int
		tab        TabID
	}{
		{"frame.sections.wide.golden", "mono", 80, "advanced"},
		{"frame.sections.narrow.golden", "mono", 26, "advanced"},
		{"frame.sections.empty.golden", "mono", 80, "general"},
		{"frame.sections.dark.golden", "dark", 80, "advanced"},
		{"frame.sections.noneascii.golden", "noneascii", 80, "advanced"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f, _ := sampleFrame(t, looks(t)[tt.look], i18n.English)
			spec := sectionSpec(tt.width, tt.tab, "s2", ZoneSections)
			checkGolden(t, tt.name, first(f.Render(spec))+"\n")
		})
	}
}
