package main

import (
	"fmt"
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// gardenBlock is the sample list: invented watering jobs that show how the standard and the suggested actions
// feel together. It is a listBlock whose entries are changed by the actions of its own page, all in memory.
type gardenBlock struct {
	*listBlock
	m       *model
	entries []entry
	// sel is the entry the mark follows, whatever happens to the list.
	sel tui.ItemID
	// filter is the state the filter bar shows alone; the zero value shows all.
	filter gstate
	next   int
	// help is the short name of each action, for the buttons of the action bar.
	help map[tui.ActionID]tui.TextID
	// on says that the tick chain of run gen is going; step is its count, for the wait indicator.
	on        bool
	gen, step int
}

func overviewBlocks(m *model) (map[tui.TabID]block, error) {
	blocks, err := iconBlocks(m)
	if err != nil {
		return nil, err
	}
	g, err := newGardenBlock(m)
	if err != nil {
		return nil, err
	}
	blocks["sample"] = g
	if blocks["colors"], err = newColorsBlock(m); err != nil {
		return nil, err
	}
	return blocks, nil
}

func newGardenBlock(m *model) (*gardenBlock, error) {
	keys := tui.ListKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst, Last: actLast,
		Left: actLeft, Right: actRight, Enter: actEnter, Back: actBack, Search: actSearch}
	list, err := tui.NewList(tui.ListSpec{
		Columns: []tui.Column{{Title: textSampleName}, {Title: textSampleBed, Flex: true}, {Title: textGardenState}, {Title: textSampleDate, Dimmed: true}},
		Keys:    keys, Empty: textGardenEmpty, SearchInBar: true, Menu: true}, m.tabKeys("overview", "sample"), m.text)
	if err != nil {
		return nil, err
	}
	g := &gardenBlock{listBlock: &listBlock{list: list, note: textSampleNote, search: true}, m: m, entries: gardenEntries(),
		next: 1, help: map[tui.ActionID]tui.TextID{}}
	for _, a := range m.keys.Actions() {
		g.help[a.ID] = a.Help
	}
	g.narrow = g.narrowBy
	if g.bar, err = g.newBar(m); err != nil {
		return nil, err
	}
	g.sync()
	g.list.Reset()
	g.track()
	return g, nil
}

// newBar is the filter bar above the list, with no state chosen.
func (g *gardenBlock) newBar(m *model) (*tui.FilterBar, error) {
	state := func(id tui.ChoiceID, label tui.TextID) tui.Choice { return tui.Choice{ID: id, Label: label} }
	return tui.NewFilterBar(tui.FilterBarSpec{List: g.list, Keys: tui.FilterBarKeys{Left: actLeft, Right: actRight,
		Next: actZoneNext, Prev: actZonePrev, Up: actUp, Down: actDown, Enter: actEnter, Back: actBack,
		PageUp: actPageUp, PageDown: actPageDown}, Fields: []tui.FilterField{{ID: "state", Label: textGardenState, Options: []tui.Choice{
		state("any", textGardenAny), state("running", textGardenRunning), state("failed", textGardenFailed), state("proposed", textGardenProposed)}}}},
		m.tabKeys("overview", "sample"), m.text)
}

// narrowBy takes the state of the filter bar; the mark stays on its entry where that still shows.
func (g *gardenBlock) narrowBy(changed []tui.FilterField) {
	for _, f := range changed {
		if f.ID == "state" {
			g.filter = map[tui.ChoiceID]gstate{"running": stRunning, "failed": stFailed, "proposed": stProposed}[f.Selected]
		}
	}
	g.sync()
	g.track()
}

func (g *gardenBlock) key(m *model, msg tea.KeyPressMsg) bool {
	defer g.track()
	return g.listBlock.key(m, msg)
}

func (g *gardenBlock) click(m *model, res tui.MouseResult) {
	g.listBlock.click(m, res)
	g.track()
}

func (g *gardenBlock) wheel(res tui.MouseResult) {
	g.listBlock.wheel(res)
	g.track()
}

func (g *gardenBlock) act(m *model, action tui.ActionID) bool {
	defer g.track()
	return g.listBlock.act(m, action)
}

func (g *gardenBlock) draw(m *model, room tui.Rect) ([]string, []tui.Target) {
	head := m.styles.Render(tui.StyleTitle, tui.Escape(m.journalName()))
	lines, targets := g.listBlock.draw(m, tui.Rect{Width: room.Width, Height: room.Height - 1})
	return append([]string{head}, lines...), tui.OffsetTargets(targets, 0, 1)
}

// hints are the actions that act on the marked entry now, behind those of the list.
func (g *gardenBlock) hints(zone tui.FocusZone) []tui.Hint {
	if zone != tui.ZoneRows {
		return g.listBlock.hints(zone)
	}
	// Enter opens nothing here, so the action bar does not offer it.
	rest := slices.DeleteFunc(g.listBlock.hints(zone), func(h tui.Hint) bool { return h.Action == actEnter })
	return append(g.own(gardenActions), rest...)
}

// menu marks the entry res names and returns what the context menu offers on it, nothing where it no longer shows.
func (g *gardenBlock) menu(m *model, res tui.MouseResult) []tui.Hint {
	if _, ok := g.list.MenuEntry(res); !ok {
		return nil
	}
	m.zone = tui.ZoneRows
	g.track()
	hints := g.own(slices.DeleteFunc(slices.Clone(gardenActions), func(id tui.ActionID) bool { return gardenCan(id, stNone, true) }))
	for i := range hints {
		switch hints[i].Action {
		case tui.ActionLogs, tui.ActionDelete, tui.ActionCopy:
			hints[i].GroupStart = true
		}
	}
	return hints
}

// own are the hints of those of ids that act now.
func (g *gardenBlock) own(ids []tui.ActionID) []tui.Hint {
	st, open := g.state(), g.count(stProposed) > 0
	var hints []tui.Hint
	for _, id := range ids {
		if gardenCan(id, st, open) {
			// What belongs to the state of the entry stays longer than what every entry has.
			hints = append(hints, tui.Hint{Action: id, Label: g.help[id], Priority: 1 + min(slices.Index(gardenCommon, id)+1, 1)})
		}
	}
	return hints
}

// run does an action of the sample page; done is false for one that is not its own, which the screen runs as
// before. An action that does not act on the marked entry now does nothing.
func (g *gardenBlock) run(m *model, action tui.ActionID) (cmd tea.Cmd, done bool) {
	switch action {
	case actGardenRunning:
		g.open(m, stRunning)
		return nil, true
	case actGardenFailed:
		g.open(m, stFailed)
		return nil, true
	}
	if m.live() != block(g) || m.zone != tui.ZoneRows || action == tui.ActionFilter || !slices.Contains(gardenActions, action) {
		return nil, false
	}
	g.track()
	e := g.current()
	var id tui.ItemID
	if e != nil {
		id = e.id
	}
	if !gardenCan(action, g.state(), g.count(stProposed) > 0) {
		return nil, true
	}
	say := func(id tui.TextID, args ...any) {
		m.say(tui.MessageStatus, m.text.Lookup(id, args...))
	}
	set := func(st gstate, id tui.TextID) {
		e.state, e.ticks = st, 0
		say(id, e.name)
	}
	switch action {
	case tui.ActionNew:
		g.ask(m, textGardenNewTitle, m.text.Lookup(textGardenNewName), "", func(m *model, name string) {
			g.next++
			g.entries = append(g.entries, entry{id: tui.ItemID(fmt.Sprintf("new-%d", g.next)), name: name, bed: "East bed", watered: "-", state: stIdle})
			say(textGardenAdded, name)
		})
		return nil, true
	case tui.ActionEdit:
		g.ask(m, textGardenEditTitle, m.text.Lookup(textGardenEditBed, e.name), e.bed, func(m *model, bed string) {
			if x := g.find(id); x != nil && gardenCan(tui.ActionEdit, x.state, false) {
				x.bed = bed
				say(textGardenEdited, x.name, bed)
			}
		})
		return nil, true
	case tui.ActionRename:
		g.ask(m, textGardenRenameTitle, m.text.Lookup(textGardenRenameName, e.name), e.name, func(m *model, name string) {
			if x := g.find(id); x != nil && gardenCan(tui.ActionRename, x.state, false) {
				x.name = name
				say(textGardenRenamed, name)
			}
		})
		return nil, true
	case tui.ActionDelete:
		g.confirm(m, action, textGardenDeleteTitle, m.text.Lookup(textGardenDeleteQuestion, e.name), m.text.Lookup(textGardenDeleteConsequence), func(m *model) {
			if x := g.find(id); x != nil && gardenCan(tui.ActionDelete, x.state, false) {
				name := x.name
				g.sel = g.neighbour(id)
				g.entries = slices.DeleteFunc(g.entries, func(y entry) bool { return y.id == id })
				m.inbox.Remove(runID(id))
				say(textGardenDeleted, name)
			}
		})
		return nil, true
	case tui.ActionApproveAll:
		g.confirm(m, action, textGardenApproveAllTitle, m.text.Lookup(textGardenApproveAllQuestion, g.count(stProposed)), m.text.Lookup(textGardenApproveAllConsequence), func(m *model) {
			n := 0
			for i := range g.entries {
				if g.entries[i].state == stProposed {
					g.entries[i].state = stIdle
					n++
				}
			}
			say(textGardenApprovedAll, n)
		})
		return nil, true
	case tui.ActionLogs:
		g.notice(m, e)
		return nil, true
	case tui.ActionCopy:
		return m.copySelection(e.name), true
	case tui.ActionClone:
		g.next++
		twin := *e
		twin.id, twin.name, twin.state, twin.ticks = tui.ItemID(fmt.Sprintf("new-%d", g.next)), m.text.Lookup(textGardenCopyOf, e.name), stIdle, 0
		at := slices.IndexFunc(g.entries, func(x entry) bool { return x.id == e.id })
		g.entries = slices.Insert(g.entries, at+1, twin)
		say(textGardenCloned, twin.name)
	case tui.ActionTest:
		if e.state == stFailed {
			m.say(tui.MessageWarning, m.text.Lookup(textGardenTestFails, e.name))
		} else {
			m.say(tui.MessageResult, m.text.Lookup(textGardenTestOK, e.name))
		}
	case tui.ActionStart:
		set(stRunning, textGardenStarted)
	case tui.ActionRestart:
		set(stRunning, textGardenRestarted)
	case tui.ActionStop:
		set(stIdle, textGardenStopped)
	case tui.ActionCancel:
		set(stIdle, textGardenCancelled)
	case tui.ActionApprove:
		g.confirm(m, action, textGardenApproveTitle, m.text.Lookup(textGardenApproveQuestion, e.name), m.text.Lookup(textGardenApproveConsequence), func(m *model) {
			if x := g.find(id); x != nil && gardenCan(tui.ActionApprove, x.state, false) {
				x.state, x.ticks = stIdle, 0
				say(textGardenApproved, x.name)
			}
		})
		return nil, true
	case tui.ActionReject:
		set(stRejected, textGardenRejected)
	case tui.ActionReload:
		say(textGardenReloaded, len(g.entries))
	}
	g.sync()
	return nil, true
}

// ask opens an input for a name and hands it to then.
func (g *gardenBlock) ask(m *model, title tui.TextID, question, value string, then func(*model, string)) {
	d, err := tui.NewDialog(tui.DialogSpec{
		Title: title, Question: question, Input: &tui.DialogInput{Value: value},
		Answers: []tui.Answer{{Action: actEnter, Label: textOK}, {Action: actBack, Label: tui.TextKeyBack}},
		Default: actEnter, Keys: dialogKeys(false), CloseOutside: actBack,
	}, m.pageKeys(), m.text)
	m.open(d, err, m.entered(d, textRenameEmpty, func(text string) {
		then(m, text)
		g.sync()
	}))
}

// confirm asks a question with a destroying answer and runs then on yes. The key of opener that opened the question
// answers it only after a pause, since approve sits on the key of yes.
func (g *gardenBlock) confirm(m *model, opener tui.ActionID, title tui.TextID, question, consequence string, then func(*model)) {
	d, err := tui.NewDialog(tui.DialogSpec{
		Title: title, Question: question, Consequence: consequence,
		Answers: []tui.Answer{{Action: actYes, Label: tui.TextKeyYes}, {Action: actNo, Label: tui.TextKeyNo}},
		Default: actNo, Danger: actYes, Keys: dialogKeys(true), OpenedBy: opener, Now: m.now,
	}, m.pageKeys(), m.text)
	m.open(d, err, m.confirmed(func() {
		then(m)
		g.sync()
	}))
}

// notice shows the invented output of an entry.
func (g *gardenBlock) notice(m *model, e *entry) {
	lines := []tui.DialogLine{{Text: m.text.Lookup(textGardenLogStart, e.watered, e.bed)}}
	switch e.state {
	case stRunning:
		lines = append(lines, tui.DialogLine{Text: m.text.Lookup(textGardenLogRunning, e.ticks, gardenTicks)})
	case stFailed:
		lines = append(lines, tui.DialogLine{Text: m.text.Lookup(textGardenLogFailed)})
	case stProposed:
		lines = append(lines, tui.DialogLine{Text: m.text.Lookup(textGardenLogProposed)})
	default:
		lines = append(lines, tui.DialogLine{Text: m.text.Lookup(textGardenLogIdle)})
	}
	d, err := tui.NewDialog(tui.DialogSpec{
		Title: textGardenLogTitle, Question: m.text.Lookup(textGardenLogHeading, e.name), Notice: true, Details: lines,
		Answers: []tui.Answer{{Action: actEnter, Label: textOK}}, Default: actEnter, Keys: dialogKeys(true), CloseOutside: actEnter,
	}, m.pageKeys(), m.text)
	m.open(d, err, m.read)
}

// garden is the sample list, nil before the blocks are built.
func (m *model) garden() *gardenBlock {
	g, _ := m.blocks[blockKey{"overview", "sample"}].(*gardenBlock)
	return g
}

// gardenCmd keeps the tick of the running entries going.
func (m *model) gardenCmd() tea.Cmd {
	if g := m.garden(); g != nil {
		return g.cmd()
	}
	return nil
}

// gardenMarks are the marks of the header for entries that run or failed; a click leads to the first of them.
func (m *model) gardenMarks() []tui.StatusMark {
	g := m.garden()
	if g == nil {
		return nil
	}
	var marks []tui.StatusMark
	if n := g.count(stRunning); n > 0 {
		marks = append(marks, tui.StatusMark{Kind: tui.StatusBusy, Text: m.text.Lookup(textGardenMarkRunning), Value: strconv.Itoa(n), Width: 2,
			Short: []string{m.text.Lookup(textGardenMarkRunningShort)}, Spin: true, Step: g.step, Action: actGardenRunning, Rank: tui.MarkAlways})
	}
	if n := g.count(stFailed); n > 0 {
		marks = append(marks, tui.StatusMark{Kind: tui.StatusFail, Text: m.text.Lookup(textGardenMarkFailed), Value: strconv.Itoa(n), Width: 2,
			Short: []string{m.text.Lookup(textGardenMarkFailedShort)}, Action: actGardenFailed, Rank: tui.MarkAlways})
	}
	return marks
}
