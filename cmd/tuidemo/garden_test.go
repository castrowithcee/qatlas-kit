package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// gardenModel opens the sample list in a wide terminal with the focus on its rows, in language.
func gardenModel(t *testing.T, language string) *model {
	t.Helper()
	m := testModel(t, uiprefs.IconsNone)
	m.setLanguage(language)
	m.Update(tea.WindowSizeMsg{Width: 300, Height: 30})
	m.openArea("overview")
	m.tabs["overview"], m.zone = "sample", tui.ZoneRows
	m.refresh()
	return m
}

// markEntry puts the mark on the entry id, in state st where st is not the zero value.
func markEntry(t *testing.T, m *model, id tui.ItemID, st gstate) *entry {
	t.Helper()
	g := m.garden()
	e := g.find(id)
	if e == nil {
		t.Fatalf("no entry %q", id)
	}
	if st != stNone {
		e.state = st
	}
	g.sync()
	if !g.list.Select(id) {
		t.Fatalf("entry %q does not show", id)
	}
	g.track()
	m.refresh()
	return e
}

func names(g *gardenBlock) []string {
	var out []string
	for _, e := range g.entries {
		out = append(out, e.name)
	}
	return out
}

func marked(t *testing.T, m *model) tui.ItemID {
	t.Helper()
	id, ok := m.garden().list.Selected()
	if !ok {
		t.Fatal("no entry is marked")
	}
	return id
}

var gardenLanguages = []string{uiprefs.LanguageEnglish, uiprefs.LanguageGerman}

// A key and a click on the button of the action bar do the same for every action of the sample list; the questions
// answer yes and no.
func TestSampleActionsRunByKeyAndByClick(t *testing.T) {
	for _, language := range gardenLanguages {
		for _, how := range []string{"key", "click"} {
			for _, c := range []struct {
				name   string
				action tui.ActionID
				key    string
				id     tui.ItemID
				state  gstate
				typed  string // typed into the input that opens
				check  func(t *testing.T, g *gardenBlock)
			}{
				{"new", tui.ActionNew, "n", "basil", stNone, "Zed", func(t *testing.T, g *gardenBlock) {
					if !slices.Contains(names(g), "Zed") {
						t.Errorf("entries %v", names(g))
					}
				}},
				{"edit", tui.ActionEdit, "e", "basil", stNone, "Pot-9", func(t *testing.T, g *gardenBlock) {
					if g.find("basil").bed != "Pot-9" {
						t.Errorf("bed %q", g.find("basil").bed)
					}
				}},
				{"rename", tui.ActionRename, "r", "basil", stNone, "Basil-Two", func(t *testing.T, g *gardenBlock) {
					if g.find("basil").name != "Basil-Two" {
						t.Errorf("name %q", g.find("basil").name)
					}
				}},
				{"clone", tui.ActionClone, "C", "basil", stNone, "", func(t *testing.T, g *gardenBlock) {
					if len(g.entries) != 9 || g.entries[1].state != stIdle || !strings.Contains(g.entries[1].name, "Basil") {
						t.Errorf("entries %v", names(g))
					}
				}},
				{"delete", tui.ActionDelete, "d", "basil", stNone, "yes", func(t *testing.T, g *gardenBlock) {
					if g.find("basil") != nil {
						t.Error("basil is still there")
					}
				}},
				{"approve all", tui.ActionApproveAll, "Y", "basil", stNone, "yes", func(t *testing.T, g *gardenBlock) {
					if g.count(stProposed) != 0 {
						t.Error("proposals are left")
					}
				}},
				{"test", tui.ActionTest, "t", "basil", stNone, "", nil},
				{"start", tui.ActionStart, "s", "basil", stNone, "", func(t *testing.T, g *gardenBlock) {
					if g.find("basil").state != stRunning {
						t.Error("not running")
					}
				}},
				{"stop", tui.ActionStop, "S", "basil", stRunning, "", func(t *testing.T, g *gardenBlock) {
					if g.find("basil").state != stIdle {
						t.Error("not stopped")
					}
				}},
				{"restart", tui.ActionRestart, "ctrl+r", "basil", stRunning, "", func(t *testing.T, g *gardenBlock) {
					if e := g.find("basil"); e.state != stRunning || e.ticks != 0 {
						t.Errorf("state %v, ticks %d", e.state, e.ticks)
					}
				}},
				{"logs", tui.ActionLogs, "l", "basil", stNone, "", nil},
				{"approve", tui.ActionApprove, "y", "sage", stNone, "yes", func(t *testing.T, g *gardenBlock) {
					if g.find("sage").state != stIdle {
						t.Error("not approved")
					}
				}},
				{"reject", tui.ActionReject, "x", "sage", stNone, "", func(t *testing.T, g *gardenBlock) {
					if g.find("sage").state != stRejected {
						t.Error("not rejected")
					}
				}},
				{"cancel", tui.ActionCancel, "x", "basil", stRunning, "", func(t *testing.T, g *gardenBlock) {
					if g.find("basil").state != stIdle {
						t.Error("not cancelled")
					}
				}},
				{"copy", tui.ActionCopy, "c", "basil", stNone, "", nil},
				{"reload", tui.ActionReload, "R", "basil", stNone, "", nil},
			} {
				t.Run(language+"/"+how+"/"+c.name, func(t *testing.T) {
					m := gardenModel(t, language)
					clock := sampleToday()
					m.now = func() time.Time { return clock }
					markEntry(t, m, c.id, c.state)
					m.toasting = true // so the command of the copy is not the tick of its toast
					var cmd tea.Cmd
					if how == "key" {
						_, cmd = m.Update(keyNamed(t, c.key))
					} else {
						var ok bool
						if cmd, ok = clickForCmd(m, c.action); !ok {
							t.Fatalf("no click target runs %s:\n%s", c.action, ansi.Strip(m.view))
						}
					}
					switch c.action {
					case tui.ActionCopy:
						if cmd == nil || m.toast.Text == "" || m.toast.Text != m.text.Lookup(tui.TextCopyHandedOver) {
							t.Errorf("nothing was copied: %v", m.toast)
						}
					case tui.ActionLogs:
						if topOf(m) != string(textGardenLogTitle) {
							t.Errorf("open %q, want the output", topOf(m))
						}
						return
					case tui.ActionNew, tui.ActionEdit, tui.ActionRename:
						if want := map[tui.ActionID]tui.TextID{tui.ActionNew: textGardenNewTitle, tui.ActionEdit: textGardenEditTitle, tui.ActionRename: textGardenRenameTitle}[c.action]; topOf(m) != string(want) {
							t.Fatalf("open %q, want the input %q", topOf(m), want)
						}
						m.Update(keyNamed(t, "ctrl+u")) // empties the field
						for _, r := range c.typed {
							pressKeys(m, r)
						}
						press(m, tea.KeyEnter)
					case tui.ActionDelete, tui.ActionApprove, tui.ActionApproveAll:
						if want := map[tui.ActionID]tui.TextID{tui.ActionDelete: textGardenDeleteTitle, tui.ActionApprove: textGardenApproveTitle, tui.ActionApproveAll: textGardenApproveAllTitle}[c.action]; topOf(m) != string(want) {
							t.Fatalf("open %q, want the question %q", topOf(m), want)
						}
						before := slices.Clone(m.garden().entries)
						m.Update(keyNamed(t, "n"))
						if topOf(m) != "" || !slices.Equal(before, m.garden().entries) {
							t.Fatal("no changed nothing: the question stays or an entry changed")
						}
						m.run(c.action, "")
						if c.action != tui.ActionDelete {
							m.Update(keyNamed(t, "y")) // held or tapped twice: the question stays
							if topOf(m) == "" || !slices.Equal(before, m.garden().entries) {
								t.Fatal("the key that opened the question answered it at once")
							}
							clock = clock.Add(time.Second)
						}
						m.Update(keyNamed(t, "y"))
					}
					if topOf(m) != "" {
						t.Fatalf("a part stays open: open %q", topOf(m))
					}
					if c.check != nil {
						c.check(t, m.garden())
					}
				})
			}
		}
	}
}

// The action bar and the action overview name exactly the actions that act on the marked entry, and the key of
// reject and cancel, which is the same, never means both.
func TestSampleFooterAndOverviewFollowTheStateOfTheEntry(t *testing.T) {
	std := []tui.ActionID{tui.ActionNew, tui.ActionFilter, tui.ActionReload}
	entry := []tui.ActionID{tui.ActionCopy, tui.ActionClone, tui.ActionLogs}
	cases := []struct {
		name  string
		id    tui.ItemID
		state gstate
		want  []tui.ActionID
	}{
		{"ready", "basil", stIdle, []tui.ActionID{tui.ActionEdit, tui.ActionRename, tui.ActionDelete, tui.ActionTest, tui.ActionStart}},
		{"running", "basil", stRunning, []tui.ActionID{tui.ActionStop, tui.ActionRestart, tui.ActionCancel}},
		{"failed", "basil", stFailed, []tui.ActionID{tui.ActionEdit, tui.ActionRename, tui.ActionDelete, tui.ActionTest, tui.ActionStart, tui.ActionRestart}},
		{"proposed", "sage", stProposed, []tui.ActionID{tui.ActionEdit, tui.ActionRename, tui.ActionDelete, tui.ActionApprove, tui.ActionReject}},
		{"rejected", "basil", stRejected, []tui.ActionID{tui.ActionEdit, tui.ActionRename, tui.ActionDelete}},
	}
	for _, language := range gardenLanguages {
		for _, c := range cases {
			t.Run(language+"/"+c.name, func(t *testing.T) {
				m := gardenModel(t, language)
				markEntry(t, m, c.id, c.state)
				want := append(append(slices.Clone(std), entry...), c.want...)
				open := m.garden().count(stProposed) > 0
				if open {
					want = append(want, tui.ActionApproveAll)
				}
				var hinted []tui.ActionID
				for _, h := range m.garden().hints(tui.ZoneRows) {
					if slices.Contains(gardenActions, h.Action) {
						hinted = append(hinted, h.Action)
					}
				}
				if !sameSet(hinted, want) {
					t.Errorf("hints %v, want %v", hinted, want)
				}
				// The action bar on screen holds the same actions, each as a click target.
				for _, id := range gardenActions {
					if clickable(m, id) != slices.Contains(want, id) {
						t.Errorf("%s: clickable %v, wanted %v", id, clickable(m, id), slices.Contains(want, id))
					}
				}
				// The key table of the page agrees: a key of an action that does not act is no action here.
				keys := m.pageKeys()
				for _, id := range gardenActions {
					key := m.keys.Keys(id)[0]
					got, ok := keys.Match(keyNamed(t, key), tui.InputNavigation)
					if acts := ok && got == id; acts != slices.Contains(want, id) {
						t.Errorf("%s on %q: acts %v, wanted %v", id, key, acts, slices.Contains(want, id))
					}
				}
				// The action overview lists the same.
				m.Update(kKey)
				if topOf(m) != topOverview {
					t.Fatalf("k opened open %q", topOf(m))
				}
				o := m.windows.Top().(*tui.ActionOverview)
				var listed []tui.ActionID
				for range 80 {
					a, _ := o.Selected()
					if slices.Contains(gardenActions, a) && !slices.Contains(listed, a) {
						listed = append(listed, a)
					}
					m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
				}
				if !sameSet(listed, want) {
					t.Errorf("overview %v, want %v", listed, want)
				}
			})
		}
	}
}

func sameSet(a, b []tui.ActionID) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(slices.Compact(x), y)
}

// With nothing marked only the actions that need no entry remain.
func TestSampleWithNoEntryOffersWhatNeedsNone(t *testing.T) {
	m := gardenModel(t, uiprefs.LanguageEnglish)
	g := m.garden()
	g.entries = nil
	g.sync()
	m.refresh()
	var got []tui.ActionID
	for _, h := range g.hints(tui.ZoneRows) {
		if slices.Contains(gardenActions, h.Action) {
			got = append(got, h.Action)
		}
	}
	if want := []tui.ActionID{tui.ActionNew, tui.ActionFilter, tui.ActionReload}; !sameSet(got, want) {
		t.Errorf("hints %v, want %v", got, want)
	}
	m.Update(keyNamed(t, "d"))
	if topOf(m) != "" {
		t.Error("d asks about an entry that is not there")
	}
}

// The mark follows its entry, not its place, through every change of the list.
func TestMarkStaysOnItsEntryAndLandsOnTheNeighbourAfterDelete(t *testing.T) {
	m := gardenModel(t, uiprefs.LanguageEnglish)
	g := m.garden()
	markEntry(t, m, "tomato", stNone)
	for _, step := range []struct {
		name string
		do   func()
	}{
		{"new", func() { m.Update(keyNamed(t, "n")); pressKeys(m, 'Z'); press(m, tea.KeyEnter) }},
		{"clone of another", func() { markEntry(t, m, "mint", stNone); m.Update(keyNamed(t, "C")); markEntry(t, m, "tomato", stNone) }},
		{"reload", func() { m.Update(keyNamed(t, "R")) }},
		{"search", func() { m.Update(keyNamed(t, "/")); pressKeys(m, 't', 'o'); press(m, tea.KeyEnter) }},
		{"clear the search", func() { press(m, tea.KeyEscape) }},
		{"filter", func() {
			g.narrowBy([]tui.FilterField{{ID: "state", Selected: "any"}})
			g.narrowBy([]tui.FilterField{{ID: "state", Selected: "running"}})
			g.narrowBy([]tui.FilterField{{ID: "state", Selected: "any"}})
		}},
		{"rename of another", func() {
			markEntry(t, m, "chive", stNone)
			m.Update(keyNamed(t, "r"))
			pressKeys(m, 'X')
			press(m, tea.KeyEnter)
			markEntry(t, m, "tomato", stNone)
		}},
		{"a run of another that ends", func() {
			markEntry(t, m, "mint", stNone)
			m.Update(keyNamed(t, "s"))
			markEntry(t, m, "tomato", stNone)
			for range gardenTicks {
				m.Update(gardenTick{g.gen})
			}
		}},
	} {
		step.do()
		if got := marked(t, m); got != "tomato" {
			t.Fatalf("after %s the mark is on %q", step.name, got)
		}
	}
	if g.find("mint").state != stIdle {
		t.Fatal("the run of mint did not end by itself")
	}
	// Delete: the mark goes to the next entry, and from the last to the one before.
	next := func() tui.ItemID { s := g.list.Shown(); return s[slices.Index(s, "tomato")+1] }()
	m.Update(keyNamed(t, "d"))
	m.Update(keyNamed(t, "y"))
	if got := marked(t, m); got != next {
		t.Errorf("after the delete the mark is on %q, want %q", got, next)
	}
	shown := g.list.Shown()
	markEntry(t, m, shown[len(shown)-1], stNone)
	m.Update(keyNamed(t, "d"))
	m.Update(keyNamed(t, "y"))
	if got := marked(t, m); got != shown[len(shown)-2] {
		t.Errorf("after the delete of the last the mark is on %q, want %q", got, shown[len(shown)-2])
	}
}

// A run ends by itself in success or failure; the header shows what runs and what failed, and a click on the
// mark leads to the entry.
func TestHeaderShowsRunningAndFailedAndAClickLeadsThere(t *testing.T) {
	for _, language := range gardenLanguages {
		t.Run(language, func(t *testing.T) {
			m := gardenModel(t, language)
			g := m.garden()
			m.toasting = true // so every command here is one of the garden
			if strings.Contains(ansi.Strip(m.view), m.text.Lookup(textGardenMarkRunning)+"  1") || len(m.gardenMarks()) != 0 {
				t.Fatal("the header shows a mark at the start")
			}
			markEntry(t, m, "fennel", stNone)
			if _, cmd := m.Update(keyNamed(t, "s")); cmd == nil {
				t.Fatal("a start asks for no tick")
			}
			markEntry(t, m, "mint", stNone)
			m.Update(keyNamed(t, "s"))
			m.refresh()
			if !strings.Contains(ansi.Strip(m.view), m.text.Lookup(textGardenMarkRunning)+"  2") {
				t.Fatalf("no mark of the two runs:\n%s", ansi.Strip(m.view))
			}
			for range gardenTicks {
				if _, cmd := m.Update(gardenTick{g.gen}); cmd == nil && g.count(stRunning) > 0 {
					t.Fatal("the tick stops while an entry runs")
				}
			}
			if g.find("fennel").state != stFailed || g.find("mint").state != stIdle || g.on {
				t.Fatalf("fennel %v, mint %v, tick on %v", g.find("fennel").state, g.find("mint").state, g.on)
			}
			if _, cmd := m.Update(gardenTick{g.gen}); cmd != nil {
				t.Error("a late tick goes on")
			}
			failed := m.text.Lookup(textGardenMarkFailed) + "  1"
			if !strings.Contains(ansi.Strip(m.view), failed) || strings.Contains(ansi.Strip(m.view), m.text.Lookup(textGardenMarkRunning)+"  1") {
				t.Fatalf("the header does not show the failure alone:\n%s", ansi.Strip(m.view))
			}
			// Away from the tab, a click on the mark opens the list on the entry that failed.
			markEntry(t, m, "basil", stNone)
			m.openArea("frame")
			m.refresh()
			if _, ok := clickForCmd(m, actGardenFailed); !ok {
				t.Fatal("the failed mark is no click target")
			}
			if m.area != "overview" || m.tab() != "sample" || marked(t, m) != "fennel" || m.zone != tui.ZoneRows {
				t.Errorf("the click led to %s/%s, mark %q", m.area, m.tab(), marked(t, m))
			}
			// The same for a run.
			m.Update(keyNamed(t, "ctrl+r"))
			markEntry(t, m, "basil", stNone)
			m.openArea("frame")
			m.refresh()
			if _, ok := clickForCmd(m, actGardenRunning); !ok || marked(t, m) != "fennel" {
				t.Errorf("the running mark leads to %q", marked(t, m))
			}
		})
	}
}

// A filter that hides the entry of a mark does not stop the click on the header from showing it.
func TestHeaderClickClearsAFilterThatHidesTheEntry(t *testing.T) {
	m := gardenModel(t, uiprefs.LanguageEnglish)
	g := m.garden()
	markEntry(t, m, "fennel", stFailed)
	g.narrowBy([]tui.FilterField{{ID: "state", Selected: "proposed"}})
	m.refresh()
	if slices.Contains(g.list.Shown(), "fennel") {
		t.Fatal("the filter does not hide the entry")
	}
	if _, ok := clickForCmd(m, actGardenFailed); !ok || marked(t, m) != "fennel" {
		t.Errorf("the click did not show the entry, mark on %q", marked(t, m))
	}
}

// Keys act on the sample list only while its rows have the focus.
func TestSampleKeysActOnlyWithTheFocusOnTheRows(t *testing.T) {
	m := gardenModel(t, uiprefs.LanguageEnglish)
	markEntry(t, m, "basil", stNone)
	m.zone = tui.ZoneTabs
	m.refresh()
	m.Update(keyNamed(t, "d"))
	m.Update(keyNamed(t, "s"))
	if topOf(m) != "" || m.garden().find("basil").state != stIdle {
		t.Error("a key acted with the focus on the tab line")
	}
}
