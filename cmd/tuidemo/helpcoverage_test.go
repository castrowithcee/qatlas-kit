package main

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/helppages"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetmanage"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetpick"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// helpScreens are the IDs openHelp can name, from the table the frame draws from.
func helpScreens() []string {
	ids := []string{pageMessages, doctorview.ScreenID, snippetpick.ScreenID, snippetpick.SaveScreenID, snippetmanage.ScreenID}
	for _, g := range groups() {
		ids = append(ids, string(g.area.ID))
		for _, t := range g.area.Tabs {
			ids = append(ids, string(g.area.ID)+"/"+string(t.ID))
		}
	}
	return ids
}

func TestHelpCoversTheScreens(t *testing.T) {
	m := testModel(t, "unicode")
	err := helppages.CheckCoverage(helppages.Coverage{
		Pages: helpPages(), Screens: helpScreens(), Languages: []i18n.Lang{i18n.English, i18n.German},
		Placeholder: func(name string) bool { _, ok := m.keys.KeyLabel(tui.ActionID(name)); return ok },
		Missing:     helpMissing,
	})
	if err != nil {
		t.Error(err)
	}
}

// Why a screen of the workbench may lack a page.
const (
	areaPage    = "the page of its area opens there and covers it"
	doctorPage  = "the page of the doctor view opens there"
	ownText     = "the screen explains its block in its own text"
	sourcesPage = "the page of the sources of snippets opens there"
)

// helpMissing only shrinks: a new tab needs a page.
var helpMissing = []helppages.MissingPage{
	{Screen: "overview/about", Reason: areaPage},
	{Screen: "overview/metrics", Reason: areaPage},
	{Screen: "frame", Reason: ownText},
	{Screen: "frame/work", Reason: ownText},
	{Screen: "frame/panels", Reason: ownText},
	{Screen: "frame/heat", Reason: ownText},
	{Screen: "frame/timeline", Reason: ownText},
	{Screen: "settings", Reason: ownText},
	{Screen: "settings/look", Reason: ownText},
	{Screen: "settings/input", Reason: ownText},
	{Screen: "settings/page", Reason: ownText},
	{Screen: "settings/snippets", Reason: sourcesPage},
	{Screen: "dialogs", Reason: ownText},
	{Screen: "dialogs/question", Reason: ownText},
	{Screen: "dialogs/input", Reason: ownText},
	{Screen: "dialogs/notice", Reason: ownText},
	{Screen: "help/help", Reason: areaPage},
	{Screen: "help/explain", Reason: areaPage},
	{Screen: "lists", Reason: ownText},
	{Screen: "lists/filter", Reason: ownText},
	{Screen: "lists/groups", Reason: ownText},
	{Screen: "lists/ticks", Reason: ownText},
	{Screen: "forms", Reason: ownText},
	{Screen: "forms/fields", Reason: ownText},
	{Screen: "forms/dates", Reason: ownText},
	{Screen: "forms/paths", Reason: ownText},
	{Screen: "forms/codes", Reason: ownText},
	{Screen: "forms/static", Reason: ownText},
	{Screen: "forms/long", Reason: ownText},
	{Screen: "forms/flat", Reason: ownText},
	{Screen: "pickers", Reason: ownText},
	{Screen: "pickers/choose", Reason: ownText},
	{Screen: "pickers/files", Reason: ownText},
	{Screen: "pickers/tree", Reason: ownText},
	{Screen: "pickers/suggest", Reason: ownText},
	{Screen: "pickers/snippets", Reason: ownText},
	{Screen: "views", Reason: ownText},
	{Screen: "views/text", Reason: ownText},
	{Screen: "views/editor", Reason: ownText},
	{Screen: "views/log", Reason: ownText},
	{Screen: "views/chat", Reason: ownText},
	{Screen: "views/doctor", Reason: doctorPage},
	{Screen: "views/docs", Reason: ownText},
}
