package main

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// itemCount is the target of the card of the Mouse tab.
const itemCount = "card.count"

// openContextMenu opens the menu of the element res names: an entry of the sample list or the card of the Mouse tab.
func (m *model) openContextMenu(res tui.MouseResult) {
	// mark marks the element and names what can be done with it now, nothing once it is gone.
	mark := func() []tui.Hint {
		if res.Item == itemCount {
			return m.group().hints["mouse"]
		}
		if g, ok := m.live().(*gardenBlock); ok {
			return g.menu(m, res)
		}
		return nil
	}
	actions := mark() // before the page is asked for, which follows the marked entry
	err := m.windows.OpenContextMenu(tui.ContextMenuSpec{X: res.X, Y: res.Y, Actions: actions,
		Keys: tui.ContextMenuKeys{Up: actUp, Down: actDown, Enter: actEnter, Back: actBack},
		Acts: func(id tui.ActionID) bool {
			return slices.ContainsFunc(mark(), func(h tui.Hint) bool { return h.Action == id })
		},
	}, m.pageKeys(), func(act tui.ActionID) tea.Cmd { return m.run(act, "") })
	if err != nil {
		m.fail(err)
	}
}
