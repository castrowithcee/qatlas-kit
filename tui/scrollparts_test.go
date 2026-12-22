package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/helptopics"
	"github.com/castrowithcee/qatlas-kit/i18n"
)

// scrollingPart is a part with n entries, lines or fields. draw gives its own place or lies over the screen, and acted
// reports whether a click ran, chose or closed something.
type scrollingPart struct {
	name string
	make func(t *testing.T, n int) (draw func(w, h int) (string, []Target), acted func(MouseResult) bool)
	// In w by h cells 30 entries scroll and one does not.
	w, h int
	// leaps is a part whose places stand further apart than the rows of the bar, so the thumb stops beside the pointer.
	leaps bool
}

func partLines(n int) string {
	var out []string
	for i := range n {
		out = append(out, fmt.Sprintf("line %02d of the water log that is rather long", i+1))
	}
	return strings.Join(out, "\n")
}

func fullRoom(w, h int) Rect { return Rect{Width: w, Height: h} }

func scrollingParts(t *testing.T) []scrollingPart {
	st := looks(t)["noneascii"]
	type draw = func(w, h int) (string, []Target)
	type acted = func(MouseResult) bool
	over := func(t *testing.T, overlay func(Styles, string, int, int, Rect) (string, []Target, bool)) draw {
		return func(w, h int) (string, []Target) {
			view, targets, ok := overlay(st, sampleScreen(w, h), w, h, fullRoom(w, h))
			if !ok {
				return "", nil
			}
			return view, targets
		}
	}
	in := func(t *testing.T, view func(Styles, int, int) (string, []Target)) draw {
		return func(w, h int) (string, []Target) { return view(st, w, h) }
	}
	did := func(click func(MouseResult) (ActionID, bool)) acted {
		return func(r MouseResult) bool { act, _ := click(r); return act != "" }
	}
	log := func(wrap bool) func(*testing.T, int) (draw, acted) {
		return func(t *testing.T, n int) (draw, acted) {
			l := newLog(t, LogViewSpec{Wrap: wrap}, i18n.English)
			l.Append(LogLine{Text: partLines(n)})
			l.Update(press("home"))
			return in(t, l.View), func(r MouseResult) bool { return l.Click(r) }
		}
	}
	edit := func(wrap bool) func(*testing.T, int) (draw, acted) {
		return func(t *testing.T, n int) (draw, acted) {
			e := newEditor(t, EditorSpec{Wrap: wrap, Numbers: true}, partLines(n))
			return in(t, e.View), func(r MouseResult) bool { got, _ := e.Click(r); return got != EditorResult{} }
		}
	}
	form := func(t *testing.T, n int) *Form {
		return newSampleForm(t, i18n.English, func(s *FormSpec) {
			field := s.Fields[0]
			s.Sections, s.Fields = s.Sections[:1], nil
			for i := range n {
				field.ID = FieldID(fmt.Sprintf("f%02d", i))
				s.Fields = append(s.Fields, field)
			}
		})
	}
	dialog := func(t *testing.T, n int) *Dialog { return newSampleDialog(t, longDetailsSpec(n), i18n.English) }
	suggest := func(t *testing.T, n int) *Dialog {
		return newSuggestDialog(t, suggestSpec(func(typed string) []Suggestion { return plantSuggest(typed)[:min(n, 12)] }))
	}
	explanation := func(t *testing.T, n int) *Explanation {
		return newSampleExplanation(t, ExplanationItem{Title: "Bed", Body: partLines(n)}, i18n.English)
	}
	help := func(t *testing.T, n int) *Help {
		keys := keysRefKeymap(t)
		h, err := NewHelp(HelpSpec{Topics: []helptopics.Topic{{Name: "start", Text: partLines(n)}}, Keys: sampleHelpKeys()}, keys, newTranslator(t, i18n.English, helpCatalogs(), keys))
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	search := func(t *testing.T, n int) *Help {
		keys := f9Keymap(t)
		spec := searchSpec(i18n.English)
		pages := fstest.MapFS{"beds/index.md": &fstest.MapFile{Data: []byte("---\ntitle: Beds\n---\nAll of them.\n")}}
		for i := range n {
			pages[fmt.Sprintf("beds/bed%02d.md", i)] = &fstest.MapFile{Data: []byte(fmt.Sprintf("---\ntitle: Bed %02d\n---\nWater the bed.\n", i))}
		}
		spec.Pages = pages
		h, err := NewHelp(spec, keys, newTranslator(t, i18n.English, helpCatalogs(), keys))
		if err != nil {
			t.Fatal(err)
		}
		searchFor(t, h, "water")
		return h
	}
	overview := func(t *testing.T, n int) *ActionOverview {
		o := newActionOverview(t, i18n.English, "plants")
		if n == 1 {
			o.query = newTextLine("prune")
		}
		return o
	}
	command := func(t *testing.T, n int) *CommandLine {
		var many []Command
		for i := range n {
			many = append(many, Command{Name: fmt.Sprintf("entry %02d", i), Description: "cmd.help", Area: AreaID(fmt.Sprint("a", i)), Available: Always})
		}
		c, _ := sampleCommandLine(t, i18n.English, many)
		return c
	}
	commandDid := func(c *CommandLine) acted {
		return func(r MouseResult) bool { cmd, done := c.Click(r); return done || cmd.Name != "" }
	}
	menu := func(t *testing.T, n int) *ContextMenu { return sampleMenu(t, 2, 0, min(n, 9)) }
	filter := func(t *testing.T, n int) *FilterBar {
		keys := sampleKeymap(t, CharsetASCII)
		var fields []FilterField
		for i := range n {
			field := sampleFields()[0]
			field.ID = FieldID(fmt.Sprintf("f%02d", i))
			fields = append(fields, field)
		}
		b, err := NewFilterBar(FilterBarSpec{Fields: fields, Keys: sampleFilterKeys}, keys, newTranslator(t, i18n.English, listCatalogs(), keys))
		if err != nil {
			t.Fatal(err)
		}
		b.Focus(false)
		b.openModal()
		return b
	}
	return []scrollingPart{
		{name: "log view", make: log(false), w: 60, h: 14},
		{name: "wrapping log view", make: log(true), w: 30, h: 14},
		{name: "editor", make: edit(false), w: 60, h: 14},
		{name: "wrapping editor", make: edit(true), w: 30, h: 14},
		{name: "chat", make: func(t *testing.T, n int) (draw, acted) {
			c := newChat(t, i18n.English)
			var msgs []ChatMessage
			for i := range n {
				msgs = append(msgs, ChatMessage{ID: ItemID(fmt.Sprintf("m%d", i)), From: "planner", At: chatNow, Text: partLines(1)})
			}
			if err := c.SetMessages(msgs); err != nil {
				t.Fatal(err)
			}
			return in(t, c.View), func(r MouseResult) bool { got, _ := c.Click(r); return got != ChatResult{} }
		}, w: 60, h: 20},
		{name: "form", make: func(t *testing.T, n int) (draw, acted) { f := form(t, n); return in(t, f.View), did(f.Click) }, w: 60, h: 20, leaps: true},
		{name: "form with a list of sections", make: func(t *testing.T, n int) (draw, acted) {
			f := newTallForm(t, fieldLabel)
			return in(t, f.View), did(f.Click)
		}, w: 120, h: 14, leaps: true},
		{name: "form without focus", make: func(t *testing.T, n int) (draw, acted) {
			f := readOnlyForm(t, n, false)
			return in(t, f.View), did(f.Click)
		}, w: 60, h: 20, leaps: true},
		{name: "open list of values", make: func(t *testing.T, n int) (draw, acted) {
			f := longChoiceForm(t, n)
			f.Focus("kind")
			formKeys(f, "enter")
			return in(t, f.View), func(r MouseResult) bool { f.Click(r); return !f.open }
		}, w: 60, h: 20},
		{name: "dialog", make: func(t *testing.T, n int) (draw, acted) {
			d := dialog(t, n)
			return in(t, d.View), did(d.Click)
		}, w: 60, h: 14},
		{name: "dialog over the screen", make: func(t *testing.T, n int) (draw, acted) {
			d := dialog(t, n)
			return over(t, d.Overlay), did(d.Click)
		}, w: 100, h: 24},
		{name: "suggestions", make: func(t *testing.T, n int) (draw, acted) {
			d := suggest(t, n)
			return in(t, d.View), did(d.Click)
		}, w: 60, h: 14},
		{name: "suggestions over the screen", make: func(t *testing.T, n int) (draw, acted) {
			d := suggest(t, n)
			return over(t, d.Overlay), did(d.Click)
		}, w: 100, h: 24},
		{name: "explanation", make: func(t *testing.T, n int) (draw, acted) {
			e := explanation(t, n)
			return in(t, e.View), did(e.Click)
		}, w: 60, h: 14},
		{name: "explanation over the screen", make: func(t *testing.T, n int) (draw, acted) {
			e := explanation(t, n)
			return over(t, e.Overlay), did(e.Click)
		}, w: 100, h: 24},
		{name: "explanation beside a form", make: func(t *testing.T, n int) (draw, acted) {
			e := explanation(t, n)
			return in(t, e.Pane), did(e.Click)
		}, w: 40, h: 14},
		{name: "help", make: func(t *testing.T, n int) (draw, acted) {
			h := help(t, n)
			return in(t, h.View), did(h.Click)
		}, w: 60, h: 14},
		{name: "help over the screen", make: func(t *testing.T, n int) (draw, acted) {
			h := help(t, n)
			return over(t, h.Overlay), did(h.Click)
		}, w: 100, h: 24},
		{name: "hits of the help", make: func(t *testing.T, n int) (draw, acted) {
			h := search(t, n)
			return in(t, h.View), func(r MouseResult) bool { h.Click(r); return h.search == nil }
		}, w: 60, h: 20},
		{name: "hits of the help over the screen", make: func(t *testing.T, n int) (draw, acted) {
			h := search(t, n)
			return over(t, h.Overlay), func(r MouseResult) bool { h.Click(r); return h.search == nil }
		}, w: 100, h: 24},
		{name: "action overview", make: func(t *testing.T, n int) (draw, acted) {
			o := overview(t, n)
			return in(t, o.View), did(o.Click)
		}, w: 60, h: 20},
		{name: "action overview over the screen", make: func(t *testing.T, n int) (draw, acted) {
			o := overview(t, n)
			return over(t, o.Overlay), did(o.Click)
		}, w: 100, h: 24},
		{name: "command line", make: func(t *testing.T, n int) (draw, acted) {
			c := command(t, n)
			return in(t, c.View), commandDid(c)
		}, w: 60, h: 14},
		{name: "command line over the screen", make: func(t *testing.T, n int) (draw, acted) {
			c := command(t, n)
			return over(t, c.Overlay), commandDid(c)
		}, w: 100, h: 24},
		{name: "context menu", make: func(t *testing.T, n int) (draw, acted) {
			c := menu(t, n)
			return in(t, c.View), did(c.Click)
		}, w: 40, h: 6},
		{name: "context menu over the screen", make: func(t *testing.T, n int) (draw, acted) {
			c := menu(t, n)
			return over(t, c.Overlay), did(c.Click)
		}, w: 40, h: 7},
		{name: "sections", make: func(t *testing.T, n int) (draw, acted) {
			s := newSections(t, Section{ID: "a", Title: "Alpha", Lines: strings.Split(partLines(n), "\n")}, Section{ID: "b", Title: "Beta", Lines: []string{"end"}})
			return in(t, s.View), func(MouseResult) bool { return false }
		}, w: 60, h: 14},
		{name: "fields of the filter", make: func(t *testing.T, n int) (draw, acted) {
			b := filter(t, n)
			return in(t, b.ModalView), func(r MouseResult) bool { changed, _ := b.Click(r); return changed != nil || !b.modal }
		}, w: 60, h: 10},
	}
}

func TestEveryScrollingPartShowsTheBarOnlyWhereItDoesNotFit(t *testing.T) {
	for _, p := range scrollingParts(t) {
		t.Run(p.name, func(t *testing.T) {
			for _, n := range []int{1, 30} {
				draw, _ := p.make(t, n)
				view, targets := draw(p.w, p.h)
				if hasBar(targets) != (n > 1) && p.name != "form with a list of sections" {
					t.Errorf("%d entries, bar %v:\n%s", n, hasBar(targets), view)
				}
				for _, w := range []int{1, 2, 3, 8, 21, 60, 100} {
					for _, h := range []int{1, 2, 3, 4, 6, 9, 14, 24} {
						view, targets := draw(w, h)
						if view == "" {
							continue // no room over the screen
						}
						rows := strings.Split(ansi.Strip(view), "\n")
						if len(rows) != h {
							t.Fatalf("%d entries in %dx%d: %d rows", n, w, h, len(rows))
						}
						for _, r := range rows {
							if lipgloss.Width(r) != w {
								t.Fatalf("%d entries in %dx%d: a row of %d cells: %q", n, w, h, lipgloss.Width(r), r)
							}
						}
						if again, _ := draw(w, h); again != view {
							t.Fatalf("%d entries in %dx%d: the second drawing differs:\n%s\n%s", n, w, h, view, again)
						}
						for _, tg := range targets {
							if tg.bar.part == nil {
								continue
							}
							r := tg.Rect
							if w == 1 || tg.bar.last() == 0 || r.Width != 1 || r.Height < 1 || r.X < 1 || r.X >= w || r.Y < 0 || r.Y+r.Height > h {
								t.Fatalf("%d entries in %dx%d: bar %+v at %+v", n, w, h, tg.bar, r)
							}
							for y := r.Y; y < r.Y+r.Height; y++ {
								if c := ansi.Cut(rows[y], r.X, r.X+1); c != "#" && c != "|" {
									t.Fatalf("%d entries in %dx%d: no bar in\n%s", n, w, h, ansi.Strip(view))
								}
							}
						}
					}
				}
			}
		})
	}
}

// A press on the bar jumps and a drag follows the pointer to both ends and beyond them. Nothing else happens: no
// action, no answer, no closing and no selection of text.
func TestEveryScrollingPartFollowsItsBar(t *testing.T) {
	for _, p := range scrollingParts(t) {
		t.Run(p.name, func(t *testing.T) {
			draw, acted := p.make(t, 30)
			s := newBarScreen(t, func() (string, []Target) { return draw(p.w, p.h) })
			b, ok := s.bar()
			if !ok {
				t.Fatalf("no bar in\n%s", strings.Join(s.rows, "\n"))
			}
			x, first, last := b.Rect.X, b.Rect.Y, b.Rect.Y+b.Rect.Height-1
			at := func() int { b, _ := s.bar(); return b.bar.at }
			end := func() int { b, _ := s.bar(); return b.bar.last() }
			var sel TextSelection
			if text, ok := drag(&sel, s.mouse, x, first, 3, last); ok || sel.Holds() {
				t.Errorf("a selection starts on the bar: %q", text)
			}
			s.show()
			for _, y := range []int{last, first, (first + last) / 2} {
				r := s.press(x, y)
				if !r.Handled || r.Action != "" || acted(r) {
					t.Fatalf("a press on row %d of the bar acts: %+v", y-first, r)
				}
				s.show()
				from, to := s.thumb()
				if y == last && at() != end() || y == first && at() != 0 || !p.leaps && (y < from || y > to) {
					t.Errorf("a press on row %d of %d leads to %d of %d, thumb %d-%d:\n%s", y-first, last-first+1, at(), end(), from-first, to-first, strings.Join(s.rows, "\n"))
				}
				s.release(x, y)
			}
			s.press(x, first)
			before := at()
			for y := first; y <= last; y++ {
				s.move(x-1, y)
				from, to := s.thumb()
				if at() < before || !p.leaps && (y < from || y > to) {
					t.Errorf("the pointer on row %d: from %d to %d, thumb %d-%d", y-first, before, at(), from-first, to-first)
				}
				before = at()
			}
			s.move(0, last+99)
			if at() != end() || !strings.HasSuffix(s.column(), "#") {
				t.Errorf("below the bar: %d of %d, bar %q", at(), end(), s.column())
			}
			s.move(x+50, -99)
			if at() != 0 || !strings.HasPrefix(s.column(), "#") {
				t.Errorf("above the bar: %d, bar %q", at(), s.column())
			}
			s.release(x, first)
			s.move(x, last)
			if at() != 0 {
				t.Errorf("after the release: %d", at())
			}
		})
	}
}

// One entry more than the height holds brings the bar, and the text beside it stays where it was.
func TestTheTextOfEveryPartStaysWhereTheBarComes(t *testing.T) {
	for _, p := range scrollingParts(t) {
		if strings.Contains(p.name, "over the screen") {
			continue // the frame gets as high as its text
		}
		t.Run(p.name, func(t *testing.T) {
			draw, _ := p.make(t, 12)
			rowsAt := func(h int) ([]string, []Target) {
				view, targets := draw(p.w, h)
				return strings.Split(ansi.Strip(view), "\n"), targets
			}
			h := 60
			for ; h > 1; h-- {
				if _, targets := rowsAt(h); hasBar(targets) {
					break
				}
			}
			fits, _ := rowsAt(h + 1)
			got, targets := rowsAt(h)
			if !hasBar(targets) {
				t.Fatal("it never scrolls")
			}
			i := slices.IndexFunc(targets, func(tg Target) bool { return tg.bar.part != nil })
			b := targets[i]
			down := 0
			if b.bar.at > 0 {
				down = 1 // it stands at its end
			}
			for y := b.Rect.Y; y < b.Rect.Y+b.Rect.Height-1; y++ {
				if g, w := ansi.Cut(got[y], 0, b.Rect.X), ansi.Cut(fits[y+down], 0, b.Rect.X); g != w && !(p.leaps && strings.Trim(g, " |") == "") {
					t.Fatalf("row %d is %q, was %q\n%s\n%s", y, g, w, strings.Join(fits, "\n"), strings.Join(got, "\n"))
				}
			}
		})
	}
}

// A drag upwards ends the following as the wheel does, and the end resumes it.
func TestLogViewBarPausesAndResumesTheFollowing(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		l := newLog(t, LogViewSpec{Wrap: wrap}, i18n.English)
		l.Append(LogLine{Text: partLines(40)})
		s := newBarScreen(t, func() (string, []Target) { return l.View(looks(t)["noneascii"], 30, 14) })
		b, _ := s.bar()
		if !l.following || b.bar.at != b.bar.last() {
			t.Fatalf("wrap %v: following %v, bar %+v", wrap, l.following, b.bar)
		}
		x, last := b.Rect.X, b.Rect.Y+b.Rect.Height-1
		s.press(x, last)
		if !l.following {
			t.Errorf("wrap %v: a press on the thumb pauses", wrap)
		}
		s.move(x, last-4)
		stood := s.rows[0]
		if l.following {
			t.Errorf("wrap %v: a drag upwards goes on following", wrap)
		}
		l.Append(LogLine{Text: "more\nand more"})
		s.show()
		if s.rows[0] != stood {
			t.Errorf("wrap %v: new lines move the view from %q to %q", wrap, stood, s.rows[0])
		}
		s.move(x, last+9)
		if !l.following || !strings.Contains(s.rows[last], "and more") {
			t.Errorf("wrap %v: at the end following is %v:\n%s", wrap, l.following, strings.Join(s.rows, "\n"))
		}
	}
}

// One wrapped line higher than the view scrolls by its rows to its end, by key, wheel and bar.
func TestLogViewScrollsThroughALineHigherThanItself(t *testing.T) {
	l := newLog(t, LogViewSpec{Wrap: true}, i18n.English)
	var words []string
	for i := range 40 {
		words = append(words, fmt.Sprintf("word %02d of the text", i))
	}
	l.Append(LogLine{Text: "before"}, LogLine{Text: strings.Join(words, "")}, LogLine{Text: "after"})
	s := newBarScreen(t, func() (string, []Target) { return l.View(looks(t)["noneascii"], 22, 9) })
	seen := func(move func()) map[string]bool {
		out := map[string]bool{}
		for range 90 {
			for _, r := range s.rows {
				if i := strings.Index(r, "word "); i >= 0 && len(r) >= i+7 {
					out[r[i:i+7]] = true
				}
			}
			move()
			s.show()
		}
		return out
	}
	for name, move := range map[string]struct {
		back string
		step func()
	}{
		"down":  {"home", func() { l.Update(keyOf("down")) }},
		"up":    {"end", func() { l.Update(keyOf("up")) }},
		"wheel": {"home", func() { l.Wheel(1) }},
		"page":  {"home", func() { l.Update(keyOf("pgdown")) }},
	} {
		l.Update(keyOf(move.back))
		s.show()
		if n := len(seen(move.step)); n != 40 {
			t.Errorf("%s shows %d of 40 words", name, n)
		}
	}
	l.Update(keyOf("home"))
	s.show()
	b, _ := s.bar()
	if want := l.rowsAbove(3); b.bar.total != want || want != 42 {
		t.Errorf("the bar counts %d rows of %d", b.bar.total, want)
	}
	// A line that comes or goes keeps the rows in view.
	l.setTop(20)
	s.show()
	row := s.rows[0]
	l.Append(LogLine{Text: strings.Repeat("late ", 20)})
	if s.show(); s.rows[0] != row {
		t.Errorf("a new line moves %q to %q", row, s.rows[0])
	}
}

// The counted rows are those the view draws, whatever comes, goes and changes the width.
func TestLogViewCountsTheRowsItDraws(t *testing.T) {
	l := newLog(t, LogViewSpec{Wrap: true, Lines: 8}, i18n.English)
	texts := []string{"", "short", strings.Repeat("a long line ", 9), "漢字漢字漢字漢字漢字漢字漢字漢字", "\tx\ty", strings.Repeat("x", 57), "e\u0301e\u0301\x1b[31m"}
	for i := range 60 {
		l.Append(LogLine{Text: texts[i*5%len(texts)]})
		if i%11 == 10 {
			l.Clear()
			l.Append(LogLine{Text: texts[2]})
		}
		w := []int{30, 30, 30, 9, 3}[i%5]
		l.View(plainLog(t), w, 6)
		g, rows := l.geometry(l.width), 0
		for j := range l.buf {
			if l.rowsAbove(j) != rows {
				t.Fatalf("step %d, width %d: %d rows above line %d, drawn %d", i, w, l.rowsAbove(j), j, rows)
			}
			rows += len(l.rows(l.line(j), l.first()+uint64(j), g, plainLog(t)))
		}
		if l.rowsAbove(len(l.buf)) != rows {
			t.Fatalf("step %d, width %d: %d rows, drawn %d", i, w, l.rowsAbove(len(l.buf)), rows)
		}
	}
}

// Every place of the bar is the row of the wrapped text it names, and both ways of counting give the ends.
func TestEditorBarNamesItsRows(t *testing.T) {
	st := looks(t)["noneascii"]
	text := "first\r\n\r\n" + strings.Repeat("a line that wraps in here ", 60) + "\n漢字漢字漢字漢字漢字漢字漢字漢字漢字\n" + partLines(9) + "\n"
	for _, wrap := range []bool{false, true} {
		e := newEditor(t, EditorSpec{Wrap: wrap}, text)
		e.View(st, 24, 9)
		n := e.rowOfAll(e.lastRow()) + 1
		r := e.rowOfLine(0, true)
		for i := range n {
			if got := e.rowOfAll(r); got != i {
				t.Fatalf("wrap %v: row %d counts as %d", wrap, i, got)
			}
			if got := e.rowNumber(i); got.start != r.start || got.line != r.line {
				t.Fatalf("wrap %v: row %d is %+v, want %+v", wrap, i, got, r)
			}
			r = e.step(r, 1)
		}
		e.scrollTo(4)
		if e.View(st, 24, 9); e.rowOfAll(e.topRow()) != 4 {
			t.Errorf("wrap %v: scrolled to %d", wrap, e.rowOfAll(e.topRow()))
		}
		// An edit counts anew, and the cursor comes back into view.
		e.m.insert("one\nmore ")
		if e.View(st, 24, 9); wrap && e.above.rows[len(e.above.rows)-1] != n+1 {
			t.Errorf("after an edit %d rows, want %d", e.above.rows[len(e.above.rows)-1], n+1)
		}
	}
	// A text too large to count.
	e := newEditor(t, EditorSpec{Wrap: true}, strings.Repeat("a line that wraps in here ", 40)+"\n"+strings.Repeat(partLines(20)+"\n", 400))
	if e.m.text.size <= editorCountBytes {
		t.Fatal("the text is small enough to count")
	}
	s := newBarScreen(t, func() (string, []Target) { return e.View(st, 24, 12) })
	b, _ := s.bar()
	x, first, last := b.Rect.X, b.Rect.Y, b.Rect.Y+b.Rect.Height-1
	if e.above.rows != nil {
		t.Error("the rows are counted")
	}
	for _, y := range []int{last, first + 5, first + 8, first} {
		s.press(x, y)
		s.release(x, y)
		if from, to := s.thumb(); y < from || y > to {
			t.Errorf("a press on row %d: thumb %d-%d", y-first, from-first, to-first)
		}
	}
	if e.topRow().start != 0 {
		t.Errorf("at the start the text begins at %d", e.topRow().start)
	}
	s.press(x, last)
	if s.release(x, last); !e.lastRow().last() || e.rowOfAll(e.step(e.topRow(), e.body-1)) != e.rowOfAll(e.lastRow()) {
		t.Errorf("at the end:\n%s", strings.Join(s.rows, "\n"))
	}
}

// The mark goes with the rows: into the form under the bar, and in a list to the row at its old place.
func TestTheMarkGoesWithTheBar(t *testing.T) {
	st := looks(t)["noneascii"]
	f := newTallForm(t, fieldLabel)
	s := newBarScreen(t, func() (string, []Target) { return f.View(st, 80, 12) })
	b, _ := s.bar()
	x, first, last := b.Rect.X, b.Rect.Y, b.Rect.Y+b.Rect.Height-1
	s.press(x, last)
	if at := f.focus; at < 12 || !slices.Contains(visibleFields(s.rows), 14) {
		t.Errorf("at the end the focus is on %d:\n%s", at, strings.Join(s.rows, "\n"))
	}
	s.release(x, last)
	s.press(x, first)
	s.release(x, first)
	if at := f.focus; at > 2 || !slices.Contains(visibleFields(s.rows), 0) {
		t.Errorf("at the start the focus is on %d", at)
	}
	// Under an open list of values the form stands still.
	at := f.focus
	f.open = true
	if f.scrollTo(20); f.focus != at {
		t.Error("the form scrolls under its open list")
	}

	o := newActionOverview(t, i18n.English, "plants")
	s = newBarScreen(t, func() (string, []Target) { return o.View(st, 80, 12) })
	b, _ = s.bar()
	seen := map[int]bool{}
	for y := b.Rect.Y; y < b.Rect.Y+b.Rect.Height; y++ {
		s.press(b.Rect.X, y)
		s.release(b.Rect.X, y)
		if !slices.ContainsFunc(s.rows, func(r string) bool { return strings.HasPrefix(r, "> ") }) {
			t.Errorf("row %d: no selected row in\n%s", y, strings.Join(s.rows, "\n"))
		}
		seen[o.cursor] = true
	}
	if len(seen) < 4 {
		t.Errorf("the selection stays on %v", seen)
	}
	// The keys go on from there and bring their row into view whole.
	o.Act("down")
	if s.show(); !slices.ContainsFunc(s.rows, func(r string) bool { return strings.HasPrefix(r, "> ") }) {
		t.Errorf("after down:\n%s", strings.Join(s.rows, "\n"))
	}
}

// In a dialog whose details scroll the suggestions keep their own bar.
func TestDialogWithTwoBars(t *testing.T) {
	spec := suggestSpec(plantSuggest)
	spec.Details = longDetailsSpec(12).Details
	for _, view := range []bool{false, true} {
		d := newSuggestDialog(t, spec)
		draw := func() []Target {
			if view {
				_, targets := d.View(looks(t)["noneascii"], 60, 14)
				return targets
			}
			_, targets, _ := overlayText(t, d, 24)
			return targets
		}
		clicks := slowClicks()
		var bars []Target
		for _, tg := range draw() {
			if tg.bar.part != nil {
				bars = append(bars, tg)
			}
		}
		if len(bars) != 2 || bars[0].Rect.X != bars[1].Rect.X {
			t.Fatalf("view %v: bars %+v", view, bars)
		}
		for i, b := range bars {
			before := [2]int{d.scroll.offset, d.input.top}
			y := b.Rect.Y + b.Rect.Height - 1
			if act, _ := d.Click(NewMouseMap(draw(), true, clicks).Handle(click(b.Rect.X, y))); act != "" {
				t.Errorf("view %v: the bar answers %q", view, act)
			}
			NewMouseMap(draw(), true, clicks).Handle(tea.MouseReleaseMsg{X: b.Rect.X, Y: y, Button: tea.MouseLeft})
			after := [2]int{d.scroll.offset, d.input.top}
			if after[i] == before[i] || after[1-i] != before[1-i] {
				t.Errorf("view %v, bar %d: from %v to %v", view, i, before, after)
			}
		}
		// Without a mark the first suggestion is still the one completed.
		if d.input.marked || d.input.mark != 0 {
			t.Errorf("the bar marks suggestion %d", d.input.mark)
		}
	}
}

// The help over a form in a window takes the drag. The form stays as it is, and the help stays open.
func TestTheBarOfTheHelpWindow(t *testing.T) {
	a := newWindowApp(t, 100, 24)
	a.clicks = slowClicks()
	f := a.newForm(nil)
	a.stack.Open(f, a.answer("form"))
	a.press("f9")
	h, ok := a.part().(*Help)
	if !ok {
		t.Fatalf("on top stands %T", a.part())
	}
	i := slices.IndexFunc(a.mouse.targets, func(tg Target) bool { return tg.bar.part != nil })
	if i < 0 {
		t.Fatal("the help has no bar")
	}
	x, y, at := a.mouse.targets[i].Rect.X, a.mouse.targets[i].Rect.Y, f.Focused()
	a.send(click(x, y), tea.MouseMotionMsg{X: 0, Y: 23, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: 0, Y: 23, Button: tea.MouseLeft})
	if h.scroll.offset != h.scroll.last || h.scroll.last == 0 || a.part() != Modal(h) || f.Focused() != at || a.behind != 0 {
		t.Errorf("dragged to %d of %d, on top %T, focus %s, %d events behind", h.scroll.offset, h.scroll.last, a.part(), f.Focused(), a.behind)
	}
}
