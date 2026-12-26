package tui

// windowPanel is PanelWith for the frame of a window: its head ends in the close sign, whose target, counted from the
// top left of the frame, gives back, the action that closes the window. An empty back draws no sign.
func (s Styles) windowPanel(p PanelSpec, back ActionID) ([]string, []Target) {
	if back == "" || p.Width < closeSignWidth+5 {
		return s.PanelWith(p), nil
	}
	p.closeSign = true
	return s.PanelWith(p), []Target{{Rect: Rect{X: p.Width - closeSignWidth - 2, Width: closeSignWidth, Height: 1}, Action: back, tipText: TextTooltipClose}}
}

// closeSignWidth is the cells of the close sign with the blank on each side.
const closeSignWidth = 3
