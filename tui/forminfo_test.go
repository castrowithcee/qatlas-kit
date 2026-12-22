package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// withInfo marks the name and kind fields as explainable and names the info action.
func withInfo(s *FormSpec) {
	s.Keys.Info = "info"
	s.Fields[0].More = true
	s.Fields[1].More = true
}

func infoTarget(targets []Target) (Target, bool) {
	for _, tg := range targets {
		if strings.HasPrefix(tg.Item, formInfoRef) {
			return tg, true
		}
	}
	return Target{}, false
}

func TestFormInfoSignShowsOnlyWhereAsked(t *testing.T) {
	st := looks(t)["noneascii"]
	for _, tt := range []struct {
		name  string
		edit  func(*FormSpec)
		setup func(*Form)
		want  bool
	}{
		{"asked", withInfo, nil, true},
		{"no info key", func(s *FormSpec) { withInfo(s); s.Keys.Info = "" }, nil, false},
		{"no more", func(s *FormSpec) { withInfo(s); s.Fields[0].More = false }, nil, false},
		{"explained", withInfo, func(f *Form) { f.SetExplained(true) }, false},
		{"form without focus", withInfo, func(f *Form) { f.SetFocused(false) }, false},
		{"another field focused", withInfo, func(f *Form) { f.Focus("water") }, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newSampleForm(t, i18n.English, tt.edit)
			if tt.setup != nil {
				tt.setup(f)
			}
			view, targets := f.View(st, 100, 40)
			_, hasTarget := infoTarget(targets)
			if got := strings.Contains(view, "(i)"); got != tt.want || hasTarget != tt.want {
				t.Errorf("sign drawn %v, target %v, want %v\n%s", got, hasTarget, tt.want, view)
			}
		})
	}
}

func TestFormInfoSignEndsTheHintOrStandsAlone(t *testing.T) {
	st := looks(t)["noneascii"]
	f := newSampleForm(t, i18n.English, withInfo)
	view, targets := f.View(st, 100, 40)
	tg, _ := infoTarget(targets)
	lines := strings.Split(view, "\n")
	if got := strings.Trim(lines[tg.Rect.Y], " |"); got != "A short name of the plant. (i)" {
		t.Errorf("the sign must end the hint in ASCII, got %q", got)
	}
	// The target stands on the cells of the sign.
	if got := lines[tg.Rect.Y][tg.Rect.X : tg.Rect.X+tg.Rect.Width]; got != "(i)" {
		t.Errorf("the target covers %q", got)
	}
	if tg.Action != "info" || tg.Zone != ZoneForm {
		t.Errorf("target %+v", tg)
	}

	f.Focus("kind") // no hint
	view, targets = f.View(st, 100, 40)
	tg, ok := infoTarget(targets)
	if !ok || strings.Trim(strings.Split(view, "\n")[tg.Rect.Y], " |") != "(i)" {
		t.Errorf("without a hint the sign stands alone in its line:\n%s", view)
	}
}

func TestFormInfoSignWrapsWithTheHintAndIsNeverCut(t *testing.T) {
	st := looks(t)["noneascii"]
	f := newSampleForm(t, i18n.English, withInfo)
	for w := 30; w <= 60; w++ {
		view, targets := f.View(st, w, 40)
		tg, ok := infoTarget(targets)
		if !ok {
			continue // a size hint instead of the form
		}
		lines := strings.Split(view, "\n")
		if got := lines[tg.Rect.Y][tg.Rect.X : tg.Rect.X+tg.Rect.Width]; got != "(i)" {
			t.Errorf("width %d: the target covers %q", w, got)
		}
	}
}

func TestFormInfoSignGoldenAndSizeHint(t *testing.T) {
	f := newSampleForm(t, i18n.English, withInfo)
	f.Focus("name")
	for _, tt := range []struct {
		name, look string
		w, h       int
	}{
		{"forminfo.narrow.golden", "noneascii", 36, 24},
		{"forminfo.wide.dark.golden", "dark", 100, 20},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, _ := f.View(looks(t)[tt.look], tt.w, tt.h)
			checkGolden(t, tt.name, out+"\n")
		})
	}
}

func TestFormInfoClickReportsTheInfoActionAndChangesNothing(t *testing.T) {
	st := looks(t)["noneascii"]
	f := newSampleForm(t, i18n.English, withInfo)
	f.Focus("kind")
	formKeys(f, "enter") // open list
	f.Focus("name")
	f.Focus("kind")
	_, targets := f.View(st, 100, 40)
	tg, ok := infoTarget(targets)
	if !ok {
		t.Fatal("no info target")
	}
	before := f.Values()
	got := NewMouseMap(targets, true, nil).Handle(click(tg.Rect.X, tg.Rect.Y))
	act, handled := f.Click(got)
	if act != "info" || !handled {
		t.Errorf("click gave %q, %v", act, handled)
	}
	if f.Focused() != "kind" || !valuesEqual(before, f.Values()) {
		t.Error("the click changed the form")
	}
}

func TestFormInfoOpenListStaysOpenOnClick(t *testing.T) {
	st := looks(t)["noneascii"]
	f := newSampleForm(t, i18n.English, withInfo)
	f.Focus("name")
	_, targets := f.View(st, 100, 40)
	tg, _ := infoTarget(targets)
	f.Focus("kind")
	formKeys(f, "enter")
	if !f.Open() {
		t.Fatal("list not open")
	}
	if act, ok := f.Click(MouseResult{Handled: true, Zone: ZoneForm, Item: tg.Item, Action: tg.Action}); act != "info" || !ok || !f.Open() {
		t.Errorf("click gave %q, %v, open %v", act, ok, f.Open())
	}
}

func TestNewFormChecksInfoAndMore(t *testing.T) {
	keys := sampleKeymap(t, CharsetUnicode)
	for _, tt := range []struct {
		name string
		edit func(*FormSpec)
		want string
	}{
		{"more on read-only", func(s *FormSpec) { s.Fields[2].More = true }, "takes no More"},
		{"unknown info", func(s *FormSpec) { s.Keys.Info = "nothing" }, "form key info"},
		{"info as other key", func(s *FormSpec) { s.Keys.Info = "enter" }, "both"},
		{"info as button", func(s *FormSpec) {
			s.Keys.Info = "info"
			s.Buttons = []FormButton{{Action: "info", Label: "b.save"}}
		}, "info key of the form"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			spec := sampleFormSpec()
			tt.edit(&spec)
			_, err := NewForm(spec, keys, newTranslator(t, i18n.English, formCatalogs(), keys))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %v, want %q", err, tt.want)
			}
		})
	}
	if f := newSampleForm(t, i18n.English, nil); f == nil {
		t.Fatal("an empty Info is valid")
	}
}

func TestFormInfoSignGivesWayWithTheHint(t *testing.T) {
	st := looks(t)["noneascii"]
	need := func(edit func(*FormSpec)) string {
		f := newSampleForm(t, i18n.English, edit)
		view, _ := f.View(st, 36, 3)
		return view
	}
	// At 36 cells the sign wraps into a line of its own, which gives way with the hint, so the focused field
	// asks for no row more.
	if plain, marked := need(nil), need(withInfo); plain != marked {
		t.Errorf("the size hint counts the sign line:\n%s\n%s", plain, marked)
	}
}
