package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

var timelineT0 = time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)

func tlAt(minutes float64) time.Time {
	return timelineT0.Add(time.Duration(minutes * float64(time.Minute)))
}

func tlPlain(lines []string) []string {
	return strings.Split(ansi.Strip(strings.Join(lines, "\n")), "\n")
}

// Start and end of each entry sit on the shared scale: here 10 minutes over 20 cells, two cells a minute.
func TestTimelineMapsStartAndEndOntoOneScale(t *testing.T) {
	entries := []TimelineEntry{
		{Label: "a", Start: tlAt(0), End: tlAt(10)},
		{Label: "b", Start: tlAt(2), End: tlAt(4)},   // overlaps a
		{Label: "c", Start: tlAt(5), End: tlAt(5.2)}, // very short
		{Label: "d", Start: tlAt(10), End: tlAt(10)}, // an instant at the end
	}
	for _, tt := range []struct {
		look string
		spec TimelineSpec
		want []string
	}{
		{"noneascii", TimelineSpec{Form: TimelineFull}, []string{
			"  a ====================",
			"  b ----====------------",
			"  c ----------=---------",
			"  d -------------------=",
		}},
		{"noneascii", TimelineSpec{}, []string{
			"  a ####################",
			"  b ----####------------",
			"  c ----------#---------",
			"  d -------------------#",
		}},
	} {
		st := looks(t)[tt.look]
		got := tlPlain(st.Timeline(entries, 2+2+20, 10, tt.spec))
		for i, line := range tt.want {
			if got[i] != line {
				t.Errorf("%s %v row %d = %q, want %q", tt.look, tt.spec.Form, i, got[i], line)
			}
		}
	}
}

// Full bars end on half cells: a start in the second half of a cell draws its right half, an end in the
// first half draws its left half.
func TestTimelineFullBarsHaveHalfCellEnds(t *testing.T) {
	st := looks(t)["mono"]
	// 8 cells, 16 half cells over 16 minutes: a minute is a half cell
	got := tlPlain(st.Timeline([]TimelineEntry{
		{Label: "x", Start: tlAt(1), End: tlAt(5)},  // starts on the right half of cell 0, ends on the left half of cell 2
		{Label: "y", Start: tlAt(0), End: tlAt(16)}, // the whole scale
		{Label: "z", Start: tlAt(7), End: tlAt(8)},  // the left... right half of cell 3
	}, 12, 5, TimelineSpec{Form: TimelineFull}))
	want := []string{"  x ▐█▌─────", "  y ████████", "  z ───▐────"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestTimelineShortEntryShowsOneCellAtEveryPosition(t *testing.T) {
	for _, form := range []TimelineForm{TimelineFull, TimelineSegmented} {
		for _, look := range []string{"mono", "noneascii"} {
			st := looks(t)[look]
			for minute := 0.0; minute <= 100; minute += 3.7 {
				lines := st.Timeline([]TimelineEntry{
					{Label: "w", Start: tlAt(0), End: tlAt(100)},
					{Label: "s", Start: tlAt(minute), End: tlAt(minute)},
				}, 40, 4, TimelineSpec{Form: form})
				short := ansi.Strip(lines[1])
				track := ansi.Strip(st.Glyph(GlyphRule))
				if form == TimelineSegmented {
					track = map[bool]string{true: "⣀", false: "-"}[look == "mono"]
				}
				if cells := strings.Count(short[4:], "") - 1 - strings.Count(short[4:], track); cells < 1 {
					t.Errorf("%s form %d at %v: no cell drawn in %q", look, form, minute, short)
				}
			}
		}
	}
}

// A running entry reads from its mark and its open end without colour, and a finished one has neither.
func TestTimelineRunningEntryIsMarkedWithoutColour(t *testing.T) {
	entries := []TimelineEntry{
		{Label: "done", Start: tlAt(0), End: tlAt(5)},
		{Label: "live", Start: tlAt(3)},
	}
	for _, tt := range []struct {
		look string
		form TimelineForm
		want []string
	}{
		{"mono", TimelineFull, []string{"  done █████████▌─────────", "● live ─────▐████████████▸"}},
		{"noneascii", TimelineFull, []string{"  done ==========---------", "* live -----=============>"}},
		{"noneascii", TimelineSegmented, []string{"  done ##########---------", "* live -----#############>"}},
	} {
		st := looks(t)[tt.look]
		lines := st.Timeline(entries, 26, 5, TimelineSpec{Form: tt.form, Now: tlAt(10)})
		noColorSequence(t, tt.look, strings.Join(lines, ""))
		for i, got := range tlPlain(lines) {
			if got != tt.want[i] {
				t.Errorf("%s form %d row %d = %q, want %q", tt.look, tt.form, i, got, tt.want[i])
			}
		}
	}
	st := looks(t)["noneascii"]
	// a running entry ends where Now says, and the open end stays in a wider window
	early := tlPlain(st.Timeline(entries, 26, 5, TimelineSpec{Now: tlAt(10), To: tlAt(20)}))
	if strings.HasSuffix(early[1], ">") || !strings.Contains(early[1], ">") {
		t.Errorf("running entry in a wider window: %q", early[1])
	}
}

func TestTimelineShowsTheLastEntriesWhenThereAreMoreThanRows(t *testing.T) {
	var entries []TimelineEntry
	for i, name := range []string{"one", "two", "three", "four"} {
		entries = append(entries, TimelineEntry{Label: name, Start: tlAt(float64(i)), End: tlAt(float64(i) + 1)})
	}
	got := tlPlain(looks(t)["noneascii"].Timeline(entries, 30, 2, TimelineSpec{}))
	if len(got) != 2 || !strings.Contains(got[0], "three") || !strings.Contains(got[1], "four") {
		t.Errorf("rows: %q", got)
	}
}

func TestTimelineShortensLabelEscapesAndAlignsText(t *testing.T) {
	st := looks(t)["dark"]
	entries := []TimelineEntry{
		{Label: "a very long label of a step", Start: tlAt(0), End: tlAt(5), Text: "5 min"},
		{Label: "b", Start: tlAt(1), End: tlAt(2), Text: "10 min"},
		{Label: "c\x1b[2J", Start: tlAt(1), End: tlAt(2), Text: "t\a"},
	}
	got := tlPlain(st.Timeline(entries, 60, 5, TimelineSpec{}))
	if !strings.Contains(got[0], "a very long label…") && !strings.Contains(got[0], "…") {
		t.Errorf("label not shortened with the ellipsis: %q", got[0])
	}
	for i, l := range got {
		if strings.ContainsAny(l, "\x1b\a") {
			t.Errorf("row %d passes a control character: %q", i, l)
		}
		if i < 2 && !strings.HasSuffix(l, "min") {
			t.Errorf("row %d: text is not flush right: %q", i, l)
		}
	}
	if !strings.Contains(got[2], `\x1b[2J`) || !strings.HasSuffix(got[2], `t\a`) {
		t.Errorf("control characters are not masked: %q", got[2])
	}
	if i, j := ansi.StringWidth(got[0][:strings.Index(got[0], "5 min")]), ansi.StringWidth(got[1][:strings.Index(got[1], "10 min")]); i != j+1 {
		t.Errorf("texts are not flush right in one column: %d and %d", i, j)
	}
	ascii := ansi.Strip(looks(t)["noneascii"].Timeline(entries[:1], 30, 1, TimelineSpec{})[0])
	if !strings.Contains(ascii, "~") {
		t.Errorf("ASCII label is not shortened: %q", ascii)
	}
}

func TestTimelineKeepsItsWidthAtEverySize(t *testing.T) {
	entries := []TimelineEntry{
		{Label: "wide label ✓ 🏠", Start: tlAt(0), End: tlAt(5), Text: "wide text 🏠", Category: "x"},
		{Label: "running", Start: tlAt(2), Level: BarCritical},
		{Label: "no start", End: tlAt(3)},
		{Label: "backwards", Start: tlAt(4), End: tlAt(1), Text: "é"},
		{Label: "outside", Start: tlAt(50), End: tlAt(60)},
		{Label: ""},
	}
	specs := []TimelineSpec{
		{}, {Form: TimelineSegmented}, {Form: TimelineSegmented, Segments: SegmentsBlock, Now: tlAt(9)},
		{From: tlAt(1), To: tlAt(3)}, {From: tlAt(3), To: tlAt(1)}, {From: tlAt(2), To: tlAt(2)}, {To: tlAt(0)},
	}
	for look, st := range looks(t) {
		for width := -1; width <= 40; width++ {
			for height := -1; height <= 7; height++ {
				for _, spec := range specs {
					lines := st.Timeline(entries, width, height, spec)
					if want := min(max(height, 0), len(entries)); width <= 0 && len(lines) != 0 || width > 0 && len(lines) != want {
						t.Fatalf("%s %dx%d: %d rows", look, width, height, len(lines))
					}
					for _, l := range lines {
						if got := ansi.StringWidth(l); got != width {
							t.Errorf("%s %dx%d %+v: %d cells in %q", look, width, height, spec, got, ansi.Strip(l))
						}
					}
				}
			}
		}
	}
	if (Styles{}).Timeline(nil, 20, 3, TimelineSpec{}) != nil {
		t.Error("an empty list draws rows")
	}
	if got := (Styles{}).Timeline(entries, 20, 2, TimelineSpec{}); len(got) != 2 {
		t.Errorf("zero Styles: %q", got)
	}
}

// The bar has the colour of its state or its category, and none without colour.
func TestTimelineColoursByStateOrCategory(t *testing.T) {
	st := looks(t)["dark"]
	tlOne := func(e TimelineEntry) string {
		e.Start, e.End = tlAt(0), tlAt(5)
		return st.Timeline([]TimelineEntry{e}, 30, 1, TimelineSpec{})[0]
	}
	normal, warn := tlOne(TimelineEntry{}), tlOne(TimelineEntry{Level: BarWarn})
	cat, other := tlOne(TimelineEntry{Category: "example"}), tlOne(TimelineEntry{Category: "another"})
	if normal == warn || normal == cat || cat == other {
		t.Error("state and category colours are not told apart")
	}
	if cat != tlOne(TimelineEntry{Category: "example", Level: BarCritical}) {
		t.Error("the category does not take precedence over the level")
	}
	for _, look := range []string{"mono", "noneascii"} {
		l := looks(t)[look].Timeline([]TimelineEntry{{Label: "x", Start: tlAt(0), End: tlAt(5), Category: "c", Text: "t"}, {Label: "y", Start: tlAt(1)}}, 30, 2, TimelineSpec{})
		noColorSequence(t, look, strings.Join(l, "\n"))
	}
}

// The characters are one cell wide in every terminal, checked as the icons are.
func TestTimelineGlyphsAreOneCellWide(t *testing.T) {
	var all []string
	for form := 0; form < 2; form++ {
		all = append(all, timelineRunning[form], timelineOpen[form])
	}
	all = append(all, timelineFine[:]...)
	all = append(all, timelineBarASCII)
	seen := map[string]bool{}
	for _, g := range all {
		if err := CheckIcon(g); err != nil {
			t.Error(err)
		} else if ansi.StringWidth(g) != 1 {
			t.Errorf("%q is not one cell", g)
		}
		seen[g] = true
	}
	// bar, track, mark and open end differ by character in each character set
	for _, look := range []string{"mono", "noneascii"} {
		st := looks(t)[look]
		for _, form := range []TimelineForm{TimelineFull, TimelineSegmented} {
			row := ansi.Strip(st.Timeline([]TimelineEntry{{Label: "r", Start: tlAt(4)}, {Label: "w", Start: tlAt(0), End: tlAt(10)}}, 24, 2, TimelineSpec{Form: form})[0])
			runes := map[rune]bool{}
			for _, r := range row[strings.Index(row, "r")+2:] {
				runes[r] = true
			}
			if len(runes) < 3 {
				t.Errorf("%s form %d: bar, track and open end are not three characters: %q", look, form, row)
			}
		}
	}
}

func TestGoldenTimeline(t *testing.T) {
	entries := []TimelineEntry{
		{Label: "prepare", Start: tlAt(0), End: tlAt(12), Category: "example", Text: "12 min"},
		{Label: "download packages", Start: tlAt(4), End: tlAt(31), Level: BarWarn, Text: "27 min"},
		{Label: "verify", Start: tlAt(30), End: tlAt(30.4), Text: "24 s"},
		{Label: "install a very long named step", Start: tlAt(33), End: tlAt(52), Level: BarCritical, Text: "19 min failed"},
		{Label: "report", Start: tlAt(48), Category: "another", Text: "running"},
	}
	for _, tt := range []struct{ name, look string }{
		{"timeline.noneascii.golden", "noneascii"},
		{"timeline.asciidark.golden", "asciidark"},
		{"timeline.mono.golden", "mono"},
		{"timeline.dark.golden", "dark"},
		{"timeline.plain16.golden", "plain16"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			st := looks(t)[tt.look]
			var lines []string
			for _, spec := range []TimelineSpec{
				{Now: tlAt(60)},
				{Now: tlAt(60), Segments: SegmentsBlock},
				{Now: tlAt(60), Form: TimelineFull},
				{Now: tlAt(60), From: tlAt(20), To: tlAt(70)},
			} {
				lines = append(lines, st.Timeline(entries, 64, 10, spec)...)
				lines = append(lines, "")
			}
			lines = append(lines, st.Timeline(entries, 30, 3, TimelineSpec{Now: tlAt(60)})...)
			checkGolden(t, tt.name, strings.Join(lines, "\n")+"\n")
		})
	}
}

// The zero value of the spec draws segments in braille, and a bar draws them in blocks: SegmentsDefault is
// resolved by the display.
func TestTimelineZeroValueDrawsBrailleSegments(t *testing.T) {
	st := looks(t)["mono"]
	entries := []TimelineEntry{{Label: "x", Start: tlAt(0), End: tlAt(8)}, {Label: "w", Start: tlAt(0), End: tlAt(16)}}
	got := tlPlain(st.Timeline(entries, 12, 5, TimelineSpec{}))
	if want := "  x ⣿⣿⣿⣿⣀⣀⣀⣀"; got[0] != want {
		t.Errorf("zero spec row = %q, want %q", got[0], want)
	}
	block := tlPlain(st.Timeline(entries, 12, 5, TimelineSpec{Segments: SegmentsBlock}))
	if want := "  x ▊▊▊▊▖▖▖▖"; block[0] != want {
		t.Errorf("SegmentsBlock row = %q, want %q", block[0], want)
	}
	if bar := ansi.Strip(st.BarWith(0.5, 8, BarSpec{})); bar != "▊▊▊▊▖▖▖▖" {
		t.Errorf("zero bar = %q, want block segments", bar)
	}
}
