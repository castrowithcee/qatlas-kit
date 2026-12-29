package tuitest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// RuleIcon is the rule of CheckIcons, as its findings name it.
const RuleIcon = "icon"

// IconApp are the icons of an application as CheckIcons sees them.
type IconApp struct {
	// Actions is the key table of the application.
	Actions []tui.Action
	// Meanings says what its own actions mean where the table has that meaning, such as "stack.start" for
	// tui.MeaningStart. An action whose ID tui.MeaningOf knows needs no entry.
	Meanings map[tui.ActionID]tui.Meaning
	// Places are its areas, pages and whatever else shows an icon for a meaning of the table.
	Places     []IconPlace
	Deviations []IconDeviation
}

// IconPlace is a part of an application that shows an icon. Name names it in findings and deviations, such as
// "area/files", and differs from every action ID and every other place.
type IconPlace struct {
	Name    string
	Meaning tui.Meaning
	Icon    tui.IconName
}

// IconDeviation confirms that an application decided against the icon of the table. Name is the action ID or the name
// of the place, Icon the icon used instead and Reason why.
type IconDeviation struct {
	Name   string
	Icon   tui.IconName
	Reason string
}

// CheckIcons reports as an error of t each action and place of app whose icon is not the one tui.StandardIcons has for
// its meaning and that no deviation confirms. Actions without a meaning are the application's own and are not checked.
func CheckIcons(t testing.TB, app IconApp) {
	t.Helper()
	for _, problem := range app.problems() {
		t.Error(problem)
	}
}

func (a IconApp) problems() (out []string) {
	table := tui.StandardIcons()
	add := func(format string, args ...any) {
		out = append(out, fmt.Sprintf("rule "+RuleIcon+": "+format, args...))
	}
	uses := map[string]IconPlace{}
	use := func(p IconPlace) {
		if _, ok := uses[p.Name]; ok {
			add("%q is listed twice", p.Name)
		}
		uses[p.Name] = p
	}
	ids := map[tui.ActionID]bool{}
	for _, action := range a.Actions {
		ids[action.ID] = true
		meaning, ok := a.Meanings[action.ID]
		if !ok {
			meaning, ok = tui.MeaningOf(action.ID)
		}
		// A second way has no button of its own unless it names an icon.
		if ok && (action.SecondWayOf == "" || action.IconName != "") {
			use(IconPlace{Name: string(action.ID), Meaning: meaning, Icon: action.IconName})
		}
	}
	for _, id := range slices.Sorted(maps.Keys(a.Meanings)) {
		if !ids[id] {
			add("the meaning of %q is for no action of the table", id)
		}
	}
	for _, place := range a.Places {
		use(place)
	}
	confirmed := map[string]bool{}
	for _, d := range a.Deviations {
		p, ok := uses[d.Name]
		switch {
		case confirmed[d.Name]:
			add("the deviation for %q is listed twice", d.Name)
		case strings.TrimSpace(d.Reason) == "":
			add("the deviation for %q has no reason", d.Name)
		case !ok:
			add("the deviation for %q is for nothing that is checked", d.Name)
		case p.Icon == table[p.Meaning]:
			add("the deviation for %q is no longer needed, it follows the table", d.Name)
		case p.Icon != d.Icon:
			add("the deviation for %q confirms %q, it shows %q", d.Name, d.Icon, p.Icon)
		}
		confirmed[d.Name] = true
	}
	for _, name := range slices.Sorted(maps.Keys(uses)) {
		p := uses[name]
		want, ok := table[p.Meaning]
		switch {
		case !ok:
			add("%q means %q, which the table lacks; add it to tui.StandardIcons", name, p.Meaning)
		case p.Icon != want && !confirmed[name]:
			add("%q shows %q, the icon for %q is %q", name, p.Icon, p.Meaning, want)
		}
	}
	return out
}
