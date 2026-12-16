package helppages

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// covered is a set of two pages in two languages that covers its screens, with one exception.
func covered() (fstest.MapFS, Coverage) {
	pages := fstest.MapFS{
		"garden/index.md":    page("title: Garden\nscreens: [garden]", "Press {help}."),
		"garden/index.de.md": page("title: Garten", "Drücke {help}."),
		"garden/beds.md":     page("title: Beds\nscreens: [garden/beds, dialog/bed.new]", "Text."),
		"garden/beds.de.md":  page("title: Beete", "Text."),
	}
	return pages, Coverage{
		Pages: pages, Screens: []string{"garden", "garden/beds", "dialog/bed.new", "garden/pots", "garden"},
		Languages:   []i18n.Lang{i18n.English, i18n.German},
		Placeholder: func(name string) bool { return name == "help" },
		Missing:     []MissingPage{{"garden/pots", "one line, it explains itself"}},
	}
}

func TestCheckCoverageReportsEachBreach(t *testing.T) {
	long := strings.Repeat("- line\n\n", DefaultMaxLines)
	for name, tt := range map[string]struct {
		edit func(fstest.MapFS, *Coverage)
		want []string
	}{
		"covered":             {func(fstest.MapFS, *Coverage) {}, nil},
		"as long as allowed":  {func(p fstest.MapFS, _ *Coverage) { p["garden/beds.de.md"] = page("title: Beete", long) }, nil},
		"English alone":       {func(p fstest.MapFS, c *Coverage) { c.Languages = nil; delete(p, "garden/beds.de.md") }, nil},
		"screen without page": {func(_ fstest.MapFS, c *Coverage) { c.Screens = append(c.Screens, "shed", "shed") }, []string{`screen "shed": no page`}},
		"unknown screen": {func(p fstest.MapFS, _ *Coverage) {
			p["garden/pond.md"], p["garden/pond.de.md"] = page("title: Pond\nscreens: [pond]", "Text."), page("title: Teich", "Text.")
		}, []string{`garden/pond.md: unknown screen "pond"`}},
		"missing translation": {func(p fstest.MapFS, _ *Coverage) { delete(p, "garden/beds.de.md") },
			[]string{"garden/beds.de.md: missing, the help shows English instead"}},
		"unknown placeholder": {func(p fstest.MapFS, _ *Coverage) {
			p["garden/beds.md"] = page("title: Beds\nscreens: [garden/beds, dialog/bed.new]", "Press {water}.")
		}, []string{"garden/beds.md: unknown placeholder {water}"}},
		"unknown placeholder in a translation": {func(p fstest.MapFS, _ *Coverage) {
			p["garden/beds.de.md"] = page("title: Beete", "Drücke {water}.")
		}, []string{"garden/beds.de.md: unknown placeholder {water}"}},
		"too long": {func(p fstest.MapFS, _ *Coverage) { p["garden/beds.de.md"] = page("title: Beete", long+"one more") },
			[]string{"garden/beds.de.md: 41 text lines, at most 40 are allowed"}},
		"own limit": {func(p fstest.MapFS, c *Coverage) {
			c.MaxLines = 1
			p["garden/index.md"] = page("title: Garden\nscreens: [garden]", "a\nb")
		}, []string{"garden/index.md: 2 text lines, at most 1 are allowed"}},
		"several at once": {func(p fstest.MapFS, c *Coverage) {
			c.Screens = append(c.Screens, "shed")
			p["garden/beds.md"] = page("title: Beds\nscreens: [garden/beds, dialog/bed.new, pond]", "{water}\n"+long)
			delete(p, "garden/index.de.md")
		}, []string{"garden/index.de.md: missing, the help shows English instead", `garden/beds.md: unknown screen "pond"`,
			"garden/beds.md: unknown placeholder {water}", "garden/beds.md: 41 text lines, at most 40 are allowed",
			`screen "shed": no page`}},
		"pages that do not load": {func(p fstest.MapFS, _ *Coverage) { p["garden/beds.md"] = page("titel: Beds", "Text.") },
			[]string{"garden/beds.md: front matter: yaml: unmarshal errors:", "  line 1: field titel not found in type helppages.frontMatter"}},
	} {
		t.Run(name, func(t *testing.T) {
			pages, c := covered()
			tt.edit(pages, &c)
			wantProblems(t, c, tt.want)
		})
	}
}

// The list of exceptions can only shrink: whatever does not excuse a screen without a page has to go.
func TestCheckCoverageKeepsTheExceptionsShrinking(t *testing.T) {
	const reason = "one line, it explains itself"
	pots := MissingPage{"garden/pots", reason}
	for name, tt := range map[string]struct {
		missing []MissingPage
		want    []string
	}{
		"none":         {nil, []string{`screen "garden/pots": no page`}},
		"got a page":   {[]MissingPage{pots, {"garden/beds", reason}}, []string{`screen "garden/beds": the exception is stale, the screen has a page; remove it`}},
		"no screen":    {[]MissingPage{pots, {"gone", reason}}, []string{`screen "gone": the exception names no screen; remove it`}},
		"listed twice": {[]MissingPage{pots, pots}, []string{`screen "garden/pots": the exception is listed twice`}},
		"no reason": {[]MissingPage{{"garden/pots", " "}}, []string{`screen "garden/pots": the exception has no reason`,
			`screen "garden/pots": no page`}},
	} {
		t.Run(name, func(t *testing.T) {
			_, c := covered()
			c.Missing = tt.missing
			wantProblems(t, c, tt.want)
		})
	}
}

func TestCheckCoverageRefusesToCheckNothing(t *testing.T) {
	wantProblems(t, Coverage{MaxLines: -1, Languages: []i18n.Lang{"xx"}}, []string{"coverage: no pages",
		"coverage: no screens to check", "coverage: Placeholder is missing", "coverage: MaxLines -1 is negative",
		`coverage: unknown language "xx"`})
}

func wantProblems(t *testing.T, c Coverage, want []string) {
	t.Helper()
	var got []string
	if err := CheckCoverage(c); err != nil {
		got = strings.Split(err.Error(), "\n")
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
