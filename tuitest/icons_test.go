package tuitest

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"
)

func TestCheckIcons(t *testing.T) {
	app := func() IconApp {
		return IconApp{
			Actions: append(append(tui.StandardActions(), tui.SuggestedActions(nil)...),
				tui.Action{ID: "stack.start", IconName: "play"}, tui.Action{ID: "own", IconName: "leaf"}),
			Meanings: map[tui.ActionID]tui.Meaning{"stack.start": tui.MeaningStart},
			Places:   []IconPlace{{Name: "area/files", Meaning: tui.MeaningFiles, Icon: "folder"}},
		}
	}
	CheckIcons(t, app())
	wrong := IconPlace{Name: "area/start", Meaning: tui.MeaningOverview, Icon: "home"}
	reason := IconDeviation{Name: "area/start", Icon: "home", Reason: "the start page is no overview"}
	for name, c := range map[string]struct {
		change func(*IconApp)
		want   string
	}{
		"deviates":   {func(a *IconApp) { a.Places = append(a.Places, wrong) }, `"area/start" shows "home"`},
		"confirmed":  {func(a *IconApp) { a.Places, a.Deviations = append(a.Places, wrong), []IconDeviation{reason} }, ""},
		"own action": {func(a *IconApp) { a.Meanings["stack.start"] = tui.MeaningStop }, `"stack.start" shows "play"`},
		"no reason": {func(a *IconApp) {
			a.Places, a.Deviations = append(a.Places, wrong), []IconDeviation{{Name: wrong.Name, Icon: "home"}}
		}, "has no reason"},
		"another icon": {func(a *IconApp) {
			a.Places, a.Deviations = append(a.Places, wrong), []IconDeviation{{wrong.Name, "leaf", "x"}}
		}, `confirms "leaf"`},
		"not needed":     {func(a *IconApp) { a.Deviations = []IconDeviation{{"area/files", "folder", "x"}} }, "no longer needed"},
		"unknown":        {func(a *IconApp) { a.Deviations = []IconDeviation{reason} }, "nothing that is checked"},
		"listed twice":   {func(a *IconApp) { a.Places = append(a.Places, a.Places[0]) }, "listed twice"},
		"no such action": {func(a *IconApp) { a.Meanings["gone"] = tui.MeaningStop }, "no action of the table"},
		"no meaning":     {func(a *IconApp) { a.Places[0].Meaning = "gone" }, "the table lacks"},
	} {
		a := app()
		c.change(&a)
		got := strings.Join(a.problems(), "\n")
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}
