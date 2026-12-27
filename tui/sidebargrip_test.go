package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// gripScreen is a wide sidebar screen that draws a new MouseMap for every event, as an application does.
type gripScreen struct {
	*sidebarScreen
	saved []string
}

func newGripScreen(t *testing.T) *gripScreen {
	t.Helper()
	s := &gripScreen{sidebarScreen: newSidebarScreen(t, "dark", 120, 24)}
	s.b.spec.Remember = func(width int, collapsed bool) { s.saved = append(s.saved, fmt.Sprint(width, collapsed)) }
	return s
}

func (s *gripScreen) send(msg tea.MouseMsg) MouseResult {
	s.draw()
	res := NewMouseMap(s.targets, true, s.clicks).Handle(msg)
	s.draw()
	return res
}

func gripMove(x, y int) tea.MouseMsg { return tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft} }

func gripUp(x, y int) tea.MouseMsg { return tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft} }

func (s *gripScreen) column() int { return s.f.Workspace(s.spec).X - 1 }

func TestSidebarEdgeDrag(t *testing.T) {
	s := newGripScreen(t)
	res := s.send(click(SidebarDefaultWidth, 5))
	if _, handled := s.b.Click(s.f.Frame, s.spec, res); !handled {
		t.Errorf("the press on the line is left to the application: %+v", res)
	}
	for _, to := range []struct{ x, want int }{{30, 30}, {2, SidebarNarrowest}, {110, SidebarWidest}, {22, 22}} {
		s.send(gripMove(to.x, 0))
		if s.column() != to.want {
			t.Errorf("dragged to %d: the line stands at %d, want %d", to.x, s.column(), to.want)
		}
	}
	if len(s.saved) != 0 {
		t.Errorf("saved during the drag: %q", s.saved)
	}
	s.send(gripUp(100, 0))  // beside the sidebar
	s.send(gripMove(20, 5)) // nothing is held any more
	if want := []string{"36 false"}; !slices.Equal(s.saved, want) || s.column() != SidebarWidest {
		t.Errorf("after the release: %q, column %d, want %q", s.saved, s.column(), want)
	}
	s.send(click(SidebarWidest, 5))
	s.send(gripUp(SidebarWidest, 5))
	if len(s.saved) != 1 {
		t.Errorf("a press without a drag saved: %q", s.saved)
	}
}

func TestSidebarEdgeOnANarrowerScreen(t *testing.T) {
	s := newGripScreen(t)
	s.send(click(SidebarDefaultWidth, 5))
	s.send(gripMove(34, 5))
	s.spec.Width = SidebarMinWidth
	s.send(gripMove(35, 5))
	if s.column() != 35 || len(s.saved) != 0 {
		t.Errorf("still wide: column %d, %q", s.column(), s.saved)
	}
	s.spec.Width = 80
	s.send(gripMove(20, 5)) // the line is gone, so the drag ends where it was
	if s.column() != sidebarStripWidth || !slices.Equal(s.saved, []string{"35 false"}) {
		t.Errorf("narrow: column %d, %q", s.column(), s.saved)
	}
	for _, t2 := range s.targets {
		if t2.edge != nil {
			t.Errorf("the strip offers a line to drag: %+v", t2)
		}
	}
	s.press("b") // the names over the content change neither value
	for _, t2 := range s.targets {
		if t2.edge != nil {
			t.Errorf("the names over the content offer a line to drag: %+v", t2)
		}
	}
	s.press("b")
	s.spec.Width = 120
	s.draw()
	if s.column() != 35 || len(s.saved) != 1 {
		t.Errorf("wide again: column %d, %q", s.column(), s.saved)
	}
}

func TestSidebarRemembersTheWideChoice(t *testing.T) {
	s := newGripScreen(t)
	s.press("b")
	s.press("b")
	if want := []string{"26 true", "26 false"}; !slices.Equal(s.saved, want) {
		t.Errorf("saved %q, want %q", s.saved, want)
	}
	keys := s.b.keys
	for _, c := range []struct{ width, want int }{{0, SidebarDefaultWidth}, {5, SidebarNarrowest}, {30, 30}, {99, SidebarWidest}} {
		b, err := NewSidebar(SidebarSpec{Keys: sidebarKeys(), Width: c.width, Collapsed: true}, keys)
		if err != nil {
			t.Fatal(err)
		}
		if b.width() != c.want || !b.collapsed {
			t.Errorf("Width %d: %d, collapsed %v", c.width, b.width(), b.collapsed)
		}
	}
}

func TestSidebarEdgeHighlight(t *testing.T) {
	for _, look := range []string{"dark", "mono", "plain16"} {
		s := newSidebarScreen(t, look, 120, 24)
		hover, m := &Hover{}, s.mouse()
		hover.Move(m, tea.MouseMotionMsg{X: SidebarDefaultWidth, Y: 5})
		drawn := hover.Draw(s.f.styles, s.view, m)
		if drawn == s.view {
			t.Errorf("%s: the line under the pointer looks as before", look)
		}
		if look != "dark" && !strings.Contains(strings.Split(drawn, "\n")[5], "\x1b[7m") {
			t.Errorf("%s: the line is not reversed: %q", look, strings.Split(drawn, "\n")[5])
		}
	}
}
