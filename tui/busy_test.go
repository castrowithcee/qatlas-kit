package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func TestSpinnerFramesWrapInBothCharsets(t *testing.T) {
	uni, ascii := looks(t)["dark"], looks(t)["noneascii"]
	for step, want := range []string{"|", "/", "-", "\\", "|", "/"} {
		if got := ascii.Spinner(step); got != want {
			t.Errorf("ASCII step %d = %q, want %q", step, got, want)
		}
	}
	if got := ascii.Spinner(-1); got != "\\" {
		t.Errorf("ASCII step -1 = %q", got)
	}
	braille := []rune(SpinnerBraille)
	n := len(braille)
	for step := range 2 * n {
		got := uni.Spinner(step)
		if got != string(braille[step%n]) || ansi.StringWidth(got) != 1 {
			t.Errorf("Unicode step %d = %q", step, got)
		}
	}
	if uni.Spinner(0) == uni.Spinner(1) || uni.Spinner(n) != uni.Spinner(0) || uni.Spinner(-1) != uni.Spinner(n-1) {
		t.Error("the Unicode frames do not differ or do not wrap")
	}
	if got := (Styles{}).Spinner(1); got != "/" {
		t.Errorf("zero Styles step 1 = %q, want ASCII", got)
	}
}

// Busy stands out through its own style; the marks of the other kinds keep their look byte for byte.
func TestBusyStatusStandsOutAndOthersStay(t *testing.T) {
	for look, st := range looks(t) {
		busy := st.Status(StatusBusy, "working")
		if st.Profile() != ProfileNone && busy == st.Render(StyleHint, st.Glyph(GlyphStatus))+" working" {
			t.Errorf("%s: busy looks like a hint", look)
		}
		for kind, style := range map[StatusKind]TextStyle{StatusOK: StyleOK, StatusWarn: StyleWarn, StatusFail: StyleFail, "other": StyleHint} {
			if got, want := st.Status(kind, "w"), st.Render(style, st.Glyph(GlyphStatus))+" w"; got != want {
				t.Errorf("%s %s: %q, want %q", look, kind, got, want)
			}
		}
		if got := st.Message(MessageBusy, "working", 20); st.Profile() != ProfileNone && got == st.Render(StyleHint, "working") {
			t.Errorf("%s: a busy message looks like a hint", look)
		}
	}
	if got := looks(t)["noneascii"].Status(StatusBusy, "working"); got != "* working" {
		t.Errorf("without colour: %q", got)
	}
}

func TestGoldenBusyMark(t *testing.T) {
	for _, look := range []string{"dark", "plain16", "mono", "noneascii", "asciidark"} {
		st := looks(t)[look]
		var b strings.Builder
		for _, kind := range []StatusKind{StatusOK, StatusWarn, StatusFail, StatusBusy} {
			b.WriteString(st.Status(kind, "word") + "\n")
		}
		b.WriteString(st.statusGlyph(StatusBusy, st.Spinner(1), "word") + "\n")
		b.WriteString(st.Message(MessageBusy, "working", 20) + "\n")
		checkGolden(t, "busymark."+look+".golden", b.String())
	}
}

func TestStatusMarkSpinReplacesTheGlyph(t *testing.T) {
	for look, st := range looks(t) {
		f, _ := sampleFrame(t, st, i18n.English)
		spec := sampleSpec(80, 8)
		for step := range 5 {
			spec.Status = []StatusMark{{Kind: StatusBusy, Text: "updating", Spin: true, Step: step}}
			row, _ := headerRow(f, spec)
			want := st.Spinner(step) + " updating"
			if !strings.Contains(ansi.Strip(row), want) {
				t.Errorf("%s step %d: %q lacks %q", look, step, ansi.Strip(row), want)
			}
		}
		spec.Status = []StatusMark{{Kind: StatusBusy, Text: "updating", Spin: true, NoGlyph: true}, {Text: "plain", Spin: true}}
		row, _ := headerRow(f, spec)
		if strip := ansi.Strip(row); !strings.Contains(strip, "updating") || strings.Contains(strip, st.Spinner(0)+" ") {
			t.Errorf("%s: Spin without a glyph still draws it: %q", look, strip)
		}
	}
}
