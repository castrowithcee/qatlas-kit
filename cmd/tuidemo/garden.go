package main

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// gstate is the state of an entry of the sample list; the zero value stands for no entry at all.
type gstate uint8

const (
	stNone gstate = iota
	stIdle
	stRunning
	stFailed
	stProposed
	stRejected
)

var gstates = []gstate{stNone, stIdle, stRunning, stFailed, stProposed, stRejected}

// gardenNames name the states in the pages of the key table.
var gardenNames = map[gstate]string{stNone: "none", stIdle: "idle", stRunning: "running", stFailed: "failed", stProposed: "proposed", stRejected: "rejected"}

// gardenTicks is the number of ticks a run takes before it ends by itself.
const gardenTicks = 8

// entry is one invented watering job of the sample list.
type entry struct {
	id      tui.ItemID
	name    string
	bed     string
	watered string
	state   gstate
	ticks   int
	// blocked makes a run end in failure, as an invented valve that sticks.
	blocked bool
}

func gardenEntries() []entry {
	var out []entry
	for _, r := range sampleRows() {
		out = append(out, entry{id: tui.ItemID(strings.ToLower(r.Name)), name: r.Name, bed: r.Bed, watered: r.Watered, state: stIdle, blocked: r.Name == "Fennel"})
	}
	for i := range out {
		if out[i].name == "Sage" || out[i].name == "Thyme" {
			out[i].state = stProposed
		}
	}
	return out
}

// gardenActions are the actions the sample list offers, each with the states of the marked entry in which it
// acts; open says that some proposal is waiting. The key table, the action bar and the action overview all read it.
var gardenActions = []tui.ActionID{tui.ActionApprove, tui.ActionReject, tui.ActionStart, tui.ActionStop,
	tui.ActionRestart, tui.ActionCancel, tui.ActionTest, tui.ActionApproveAll, tui.ActionLogs, tui.ActionNew, tui.ActionEdit, tui.ActionRename,
	tui.ActionDelete, tui.ActionCopy, tui.ActionClone, tui.ActionFilter, tui.ActionReload}

// gardenCommon are the actions that most entries have, which give way first in a short action bar.
var gardenCommon = []tui.ActionID{tui.ActionLogs, tui.ActionNew, tui.ActionEdit, tui.ActionRename, tui.ActionDelete, tui.ActionCopy, tui.ActionClone, tui.ActionFilter, tui.ActionReload}

func gardenCan(id tui.ActionID, st gstate, open bool) bool {
	has := st != stNone
	switch id {
	case tui.ActionNew, tui.ActionFilter, tui.ActionReload:
		return true
	case tui.ActionApproveAll:
		return open
	case tui.ActionCopy, tui.ActionClone, tui.ActionLogs:
		return has
	case tui.ActionEdit, tui.ActionRename, tui.ActionDelete:
		return has && st != stRunning
	case tui.ActionTest, tui.ActionStart:
		return st == stIdle || st == stFailed
	case tui.ActionStop, tui.ActionCancel:
		return st == stRunning
	case tui.ActionRestart:
		return st == stRunning || st == stFailed
	case tui.ActionApprove, tui.ActionReject:
		return st == stProposed
	}
	return false
}

// gardenPage names the page of the sample list for the state of the marked entry: the key table binds every
// action to the pages where it acts, so keys, action bar and action overview agree without a second list.
func gardenPage(st gstate, open bool) string {
	p := pageOf("overview", "sample") + "/" + gardenNames[st]
	if open {
		p += "/open"
	}
	return p
}

// gardenPages are the pages of the sample list where action id acts.
func gardenPages(id tui.ActionID) []string {
	var pages []string
	for _, st := range gstates {
		for _, open := range []bool{false, true} {
			if gardenCan(id, st, open) {
				pages = append(pages, gardenPage(st, open))
			}
		}
	}
	return pages
}

// gardenKeys are the actions of the sample list for the key table: the standard ones that suit it and the
// suggested ones, each tied to the pages where it acts.
func gardenKeys() (standard map[tui.ActionID][]string, suggested []tui.Action) {
	standard = map[tui.ActionID][]string{}
	pages := map[tui.ActionID][]string{}
	for _, id := range gardenActions {
		standard[id] = gardenPages(id)
		switch id {
		case tui.ActionTest, tui.ActionStart, tui.ActionStop, tui.ActionRestart, tui.ActionLogs,
			tui.ActionApprove, tui.ActionApproveAll, tui.ActionReject, tui.ActionCancel:
			pages[id] = standard[id]
		}
	}
	return standard, tui.SuggestedActions(pages)
}

// The clicks on the marks of the header lead to the entries that run or failed.
const (
	actGardenRunning tui.ActionID = "garden.running"
	actGardenFailed  tui.ActionID = "garden.failed"
)

type gardenTick struct{ gen int }

func (g *gardenBlock) tickCmd() tea.Cmd {
	gen := g.gen
	return tea.Tick(g.m.every(workTickEvery), func(time.Time) tea.Msg { return gardenTick{gen} })
}

// count is the number of entries in state st.
func (g *gardenBlock) count(st gstate) int {
	n := 0
	for _, e := range g.entries {
		if e.state == st {
			n++
		}
	}
	return n
}

// cmd starts the tick while an entry runs and ends it after the last one; one chain runs at a time.
func (g *gardenBlock) cmd() tea.Cmd {
	switch running := g.count(stRunning) > 0; {
	case running && !g.on:
		g.on = true
		g.gen++
		return g.tickCmd()
	case !running && g.on:
		g.on = false
		g.gen++
	}
	return nil
}

// tick steps the wait indicator and every run; a run that reaches its end ends by itself, in success or failure.
func (g *gardenBlock) tick(m *model, t gardenTick) tea.Cmd {
	if !g.on || t.gen != g.gen {
		return nil
	}
	g.step++
	for i := range g.entries {
		e := &g.entries[i]
		if e.state != stRunning {
			continue
		}
		if e.ticks++; e.ticks < gardenTicks {
			continue
		}
		e.state, e.watered = stIdle, m.now().Format(time.DateOnly)
		kind, text := tui.MessageResult, textGardenFinished
		if e.blocked {
			e.state, kind, text = stFailed, tui.MessageError, textGardenBroke
		}
		m.say(kind, m.text.Lookup(text, e.name))
		if e.state == stFailed {
			m.report(tui.InboxEntry{ID: runID(e.id), Kind: kind, Title: m.text.Lookup(text, e.name),
				Details: m.text.Lookup(textGardenBrokeDetail, e.bed), Action: actShowSample})
		} else {
			m.inbox.Remove(runID(e.id)) // the cause is gone
		}
	}
	g.sync()
	if g.count(stRunning) == 0 {
		g.on = false
		g.gen++
		return nil
	}
	return g.tickCmd()
}

// find returns the entry with id.
func (g *gardenBlock) find(id tui.ItemID) *entry {
	if i := slices.IndexFunc(g.entries, func(e entry) bool { return e.id == id }); i >= 0 {
		return &g.entries[i]
	}
	return nil
}

// current is the marked entry, nil where the list shows none.
func (g *gardenBlock) current() *entry {
	if id, ok := g.list.Selected(); ok {
		return g.find(id)
	}
	return nil
}

func (g *gardenBlock) state() gstate {
	if e := g.current(); e != nil {
		return e.state
	}
	return stNone
}

// page is the page of the keys now in force: the state of the marked entry while the rows have the focus.
func (g *gardenBlock) page(m *model) string {
	if m.zone != tui.ZoneRows {
		return pageOf("overview", "sample")
	}
	return gardenPage(g.state(), g.count(stProposed) > 0)
}

// shown are the entries the filter lets through, as list entries.
func (g *gardenBlock) shown(m *model) []tui.ListItem {
	var items []tui.ListItem
	for _, e := range g.entries {
		if g.filter != stNone && g.filter != e.state {
			continue
		}
		items = append(items, tui.ListItem{ID: e.id, Cells: []string{e.name, e.bed, m.text.Lookup(gardenStateText[e.state]), e.watered}})
	}
	return items
}

// sync gives the list the entries as they are now. The mark stays on the entry it follows; where that is gone
// the caller has set the neighbour.
func (g *gardenBlock) sync() {
	_ = g.list.SetItems(g.shown(g.m)) // the cells are built here, so no ID repeats and none is empty
	g.list.Select(g.sel)
}

// track remembers the marked entry, so a later change of the list can put the mark back on it.
func (g *gardenBlock) track() {
	if id, ok := g.list.Selected(); ok {
		g.sel = id
	}
}

// neighbour is the entry the mark moves to when the marked one leaves: the next shown, else the previous.
func (g *gardenBlock) neighbour(id tui.ItemID) tui.ItemID {
	shown := g.list.Shown()
	i := slices.Index(shown, id)
	switch {
	case i < 0:
		return g.sel
	case i+1 < len(shown):
		return shown[i+1]
	case i > 0:
		return shown[i-1]
	}
	return ""
}

// open leads to the first entry in state st, as a click on the mark of the header does.
func (g *gardenBlock) open(m *model, st gstate) {
	m.openArea("overview")
	m.tabs["overview"], m.zone = "sample", tui.ZoneRows
	if i := slices.IndexFunc(g.entries, func(e entry) bool { return e.state == st }); i >= 0 {
		g.list.SetFilter("")
		g.filter = 0
		g.bar, _ = g.newBar(m) // the same bar as at the start, so it cannot fail here
		g.sel = g.entries[i].id
		g.sync()
	}
}
