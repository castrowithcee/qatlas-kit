package main

import (
	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// doctorBlock is the findings view of package doctorview over a registry of invented checks. The view hands
// back the command of a run or a repair; the block keeps it for the model to take, see model.doctorCmd.
type doctorBlock struct {
	view *doctorview.View
	cmd  tea.Cmd
}

func newDoctorBlock(m *model) (*doctorBlock, error) {
	reg, err := sampleChecks(&sampleHost{fixed: map[string]bool{}}, m.text)
	if err != nil {
		return nil, err
	}
	view, err := doctorview.New(doctorview.Spec{
		Keys: doctorview.Keys{List: tui.ListKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst,
			Last: actLast, Left: actLeft, Right: actRight, Enter: actEnter, Back: actBack, Search: actSearch},
			Recheck: tui.ActionReload, Repair: doctorview.ActionRepair, Confirm: actYes, Cancel: actNo},
		Check: reg.Run, Repair: execute(m.text)}, m.tabKeys("views", "doctor"), m.text)
	if err != nil {
		return nil, err
	}
	return &doctorBlock{view: view}, nil
}

// doctorKey is the place of the block.
var doctorKey = blockKey{"views", "doctor"}

// doctor is the block of the Doctor tab; the tab always has one.
func (m *model) doctor() *doctorBlock {
	b, _ := m.blocks[doctorKey].(*doctorBlock)
	return b
}

// openDoctor opens the tab, puts the focus on the list and starts a run of every check.
func (m *model) openDoctor() tea.Cmd {
	m.openArea(doctorKey.area)
	m.tabs[doctorKey.area] = doctorKey.tab
	m.zone = tui.ZoneRows
	return m.doctor().view.Run()
}

// doctorCmd takes the command the view returned for the last key, click or action.
func (m *model) doctorCmd() tea.Cmd {
	b := m.doctor()
	if b == nil {
		return nil
	}
	cmd := b.cmd
	b.cmd = nil
	return cmd
}

// sync puts the question of a repair over the screen where the view opened it.
func (b *doctorBlock) sync(m *model) {
	b.view.OpenQuestion(m.windows, func() tea.Cmd { m.cancelled(); return nil })
}

func (b *doctorBlock) zones() []tui.FocusZone             { return []tui.FocusZone{tui.ZoneRows} }
func (b *doctorBlock) focus(tui.FocusZone)                {}
func (b *doctorBlock) input(tui.FocusZone) tui.InputFocus { return b.view.Input() }
func (b *doctorBlock) wheel(res tui.MouseResult)          { b.view.Wheel(res.WheelSteps) }
func (b *doctorBlock) paste(text string)                  { b.view.Paste(text) }
func (b *doctorBlock) hints(tui.FocusZone) []tui.Hint     { return b.view.Hints() }
func (b *doctorBlock) bar() []tui.BarAction               { return b.view.BarActions() }

func (b *doctorBlock) key(m *model, msg tea.KeyPressMsg) bool {
	cmd, handled := b.view.Update(msg)
	b.cmd = cmd
	b.sync(m)
	return handled
}

func (b *doctorBlock) click(m *model, res tui.MouseResult) {
	b.cmd, _ = b.view.Click(res)
	b.sync(m)
}

// act runs what a button or a hint names: repair and check again from every zone, the keys of the list from
// the rows.
func (b *doctorBlock) act(m *model, action tui.ActionID) bool {
	switch {
	case action == actSearch:
		m.zone = tui.ZoneRows
	case m.zone != tui.ZoneRows && action != doctorview.ActionRepair && action != tui.ActionReload:
		return false
	}
	cmd, handled := b.view.Act(action)
	b.cmd = cmd
	b.sync(m)
	return handled
}

func (b *doctorBlock) draw(m *model, room tui.Rect) ([]string, []tui.Target) {
	lines := m.note(textNoteViewDoctor, room)
	view, ts := b.view.View(m.styles, room.Width, max(room.Height-len(lines), 0))
	return underNote(lines, view, ts)
}
