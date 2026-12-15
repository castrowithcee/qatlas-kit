package tui

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func loadedEditor(t testing.TB, text string) *editorModel {
	t.Helper()
	m, err := newEditorModel(0)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.load(text); err != nil {
		t.Fatal(err)
	}
	return m
}

func typeKeys(t testing.TB, m *editorModel, text string) {
	t.Helper()
	for _, r := range text {
		if err := m.typed(string(r)); err != nil {
			t.Fatal(err)
		}
	}
}

// undoTexts takes every step back and returns the text after each.
func undoTexts(m *editorModel) []string {
	var out []string
	for m.undo() {
		out = append(out, m.text.String())
	}
	return out
}

func TestEditorUndoGroups(t *testing.T) {
	left := func(m *editorModel, n int) {
		for range n {
			m.remove(m.text.prev(m.sel.head))
		}
	}
	right := func(m *editorModel, n int) {
		for range n {
			m.remove(m.text.next(m.sel.head))
		}
	}
	for _, tt := range []struct {
		name, text string
		edit       func(m *editorModel)
		want       []string
	}{
		{"words", "", func(m *editorModel) { typeKeys(t, m, "one two  three") }, []string{"one two  ", "one ", ""}},
		{"line break", "", func(m *editorModel) { typeKeys(t, m, "a\nb") }, []string{"a\n", "a", ""}},
		{"cursor moved", "", func(m *editorModel) { typeKeys(t, m, "ab"); m.move(2, false); typeKeys(t, m, "c") }, []string{"ab", ""}},
		{"paste", "", func(m *editorModel) { typeKeys(t, m, "a"); _ = m.insert("b"); typeKeys(t, m, "c") }, []string{"ab", "a", ""}},
		{"over a selection", "xyz", func(m *editorModel) { m.choose(0, 2); typeKeys(t, m, "ab") }, []string{"xyz"}},
		{"delete left", "one two", func(m *editorModel) { m.move(7, false); left(m, 6) }, []string{"one", "one two"}},
		{"delete right", "one two", func(m *editorModel) { right(m, 6) }, []string{"two", "one two"}},
		{"delete words", "one two", func(m *editorModel) {
			m.move(7, false)
			m.remove(m.text.wordLeft(m.sel.head))
			m.remove(m.text.wordLeft(m.sel.head))
		}, []string{"one ", "one two"}},
		{"typed and deleted", "", func(m *editorModel) { typeKeys(t, m, "ab"); left(m, 1); typeKeys(t, m, "c") }, []string{"a", "ab", ""}},
		{"nothing to delete", "a", func(m *editorModel) { left(m, 2); m.move(1, false); right(m, 2) }, nil},
	} {
		m := loadedEditor(t, tt.text)
		tt.edit(m)
		end := m.text.String()
		if got := undoTexts(m); !slices.Equal(got, tt.want) {
			t.Errorf("%s: undo gives %q, want %q", tt.name, got, tt.want)
		}
		for m.redo() {
		}
		if got := m.text.String(); got != end {
			t.Errorf("%s: redo gives %q, want %q", tt.name, got, end)
		}
	}
	m := loadedEditor(t, "")
	typeKeys(t, m, strings.Repeat("漢", editorGroupBytes))
	if n := len(undoTexts(m)); n != 4 { // 341 characters of 3 bytes a step
		t.Errorf("a word of %d bytes takes %d steps", 3*editorGroupBytes, n)
	}
}

func TestEditorUndoRestoresSelection(t *testing.T) {
	m := loadedEditor(t, "one two three")
	m.choose(7, 4)
	typeKeys(t, m, "2!")
	m.undo()
	if want := (editorSelection{7, 4}); m.sel != want || m.selected() != "two" {
		t.Errorf("undo selects %v, want %v", m.sel, want)
	}
	m.move(0, false)
	m.redo()
	if want := (editorSelection{6, 6}); m.sel != want {
		t.Errorf("redo leaves the cursor at %v, want %v", m.sel, want)
	}
}

func TestEditorCursorOnClusters(t *testing.T) {
	m := loadedEditor(t, "aé\r\n👩‍💻")
	for _, tt := range []struct{ at, want int }{{-5, 0}, {1, 1}, {2, 4}, {5, 6}, {7, 17}, {99, 17}} {
		if m.move(tt.at, false); m.sel.head != tt.want {
			t.Errorf("the cursor for %d is at %d, want %d", tt.at, m.sel.head, tt.want)
		}
	}
	m.remove(m.text.prev(m.sel.head))
	m.remove(m.text.prev(m.sel.head))
	m.remove(m.text.prev(m.sel.head))
	if got := m.text.String(); got != "a" {
		t.Errorf("three characters deleted leave %q", got)
	}
	// The mark joins the character typed before it, and so the cursor does not stand between the two.
	m = loadedEditor(t, "́b")
	typeKeys(t, m, "e")
	if m.sel.head != 3 {
		t.Errorf("the cursor is at %d inside a character", m.sel.head)
	}
}

func TestEditorLineBreaks(t *testing.T) {
	for _, tt := range []struct{ text, want string }{
		{"", "\n"}, {"a", "\n"}, {"a\rb\rc", "\n"}, {"a\nb\r\nc", "\n"}, {"a\r\nb\r\nc\nd", "\r\n"}, {"a\r\n", "\r\n"},
	} {
		m := loadedEditor(t, tt.text)
		if err := m.insert("1\r2\n3\r\n4"); err != nil {
			t.Fatal(err)
		}
		typeKeys(t, m, "\n")
		want := strings.ReplaceAll("1\n2\n3\n4\n", "\n", tt.want) + tt.text
		if got := m.text.String(); got != want {
			t.Errorf("%q becomes %q, want %q", tt.text, got, want)
		}
	}
}

func TestEditorReplaceAll(t *testing.T) {
	far := strings.Repeat("-", 3*textChunkBytes)
	before := "ab cab\r\n" + far + "ab\xff"
	m := loadedEditor(t, before)
	m.choose(4, len(before)) // the selection starts inside the second match of "cab"
	end := 8 + len(far)
	all := []editorReplacement{{0, 2, "x"}, {3, 6, "longer\r\n"}, {end, end + 2, ""}}
	if err := m.replaceAll(slices.Values(all)); err != nil {
		t.Fatal(err)
	}
	after := "x longer\r\n\r\n" + far + "\xff"
	if got := m.text.String(); got != after {
		t.Fatalf("replaced to %.40q", got)
	}
	if want := (editorSelection{10, len(after)}); m.sel != want {
		t.Errorf("selection %v, want %v", m.sel, want)
	}
	if n := len(m.steps[0].edits); len(m.steps) != 1 || n != 2 {
		t.Errorf("%d steps, the first with %d edits", len(m.steps), n)
	}
	if got := undoTexts(m); !slices.Equal(got, []string{before}) {
		t.Errorf("undo takes %d steps", len(got))
	}
	if m.redo(); m.text.String() != after {
		t.Error("redo gives another text")
	}
	for _, bad := range [][]editorReplacement{{{3, 5, ""}, {4, 6, ""}}, {{3, 4, ""}, {0, 1, ""}}, {{0, m.text.size + 1, ""}}, {{-1, 0, ""}}, {{2, 1, ""}}} {
		if m.replaceAll(slices.Values(bad)) == nil || m.text.String() != after {
			t.Errorf("%v is taken", bad)
		}
	}
}

func TestEditorModified(t *testing.T) {
	m := loadedEditor(t, "a")
	check := func(when string, want bool) {
		t.Helper()
		if m.modified() != want {
			t.Errorf("%s: modified is %v", when, !want)
		}
	}
	save := func() {
		_, revision := m.snapshot()
		m.markSaved(revision)
	}
	check("loaded", false)
	typeKeys(t, m, "b")
	check("typed", true)
	save()
	check("saved", false)
	typeKeys(t, m, "c")
	check("typed on", true)
	m.undo()
	check("back at the saved text", false)
	m.undo()
	check("before the saved text", true)
	m.redo()
	check("again at the saved text", false)
	m.undo()
	typeKeys(t, m, "b")
	check("the saved text was dropped", true)
	m.undo()
	check("the saved text was dropped, undone", true)

	// A save that ends after more typing marks the text it was given.
	_, revision := m.snapshot()
	typeKeys(t, m, "d")
	m.markSaved(revision)
	check("typed while saving", true)
	m.undo()
	check("back at the text given to save", false)

	m.undoLimit = 10 * editorStepCost
	for range 50 {
		if err := m.insert("x"); err != nil {
			t.Fatal(err)
		}
	}
	for m.undo() {
		check("history cut", true)
	}
	save()
	check("saved at the oldest state", false)
	m.redo()
	check("after the oldest state", true)
	if err := m.load("a"); err != nil || m.modified() {
		t.Errorf("loaded again: %v, modified %v", err, m.modified())
	}
	m.markSaved(revision)
	check("a save of the text before", true)
}

func TestEditorLimit(t *testing.T) {
	for _, limit := range []int{-1, EditorMaxBytes + 1} {
		if _, err := newEditorModel(limit); err == nil {
			t.Errorf("limit %d is taken", limit)
		}
	}
	m, err := newEditorModel(0)
	if err != nil || m.limit != EditorDefaultBytes {
		t.Fatalf("default limit %d, %v", m.limit, err)
	}
	if m, err = newEditorModel(5); err != nil {
		t.Fatal(err)
	}
	if err := m.load("12345"); err != nil {
		t.Fatal(err)
	}
	if err := m.load("123456"); !errors.Is(err, ErrEditorTooLarge) || m.text.String() != "12345" {
		t.Errorf("too large a text: %v, the text is %q", err, m.text)
	}
	m.choose(1, 3)
	m.remove(0)
	m.undo()
	was := m.sel
	for name, edit := range map[string]func() error{
		"insert":  func() error { return m.insert("abc") },
		"typed":   func() error { return m.typed("abc") },
		"replace": func() error { return m.replaceAll(slices.Values([]editorReplacement{{0, 1, "ab"}})) },
	} {
		if err := edit(); !errors.Is(err, ErrEditorTooLarge) || m.text.String() != "12345" || m.sel != was || len(m.steps) != 1 || m.modified() {
			t.Errorf("%s over the limit: %v, the text is %q", name, err, m.text)
		}
	}
	if err := m.insert("ab"); err != nil || m.text.String() != "1ab45" {
		t.Errorf("up to the limit: %v, the text is %q", err, m.text)
	}
}

// TestEditorRoundTrip edits at random, with undo and redo between, against a plain string and the text each
// revision had, then goes back to the oldest state and forward to the newest.
func TestEditorRoundTrip(t *testing.T) {
	for _, tt := range []struct {
		name              string
		pieces, undoLimit int
	}{{"whole history", 3000, editorUndoBytes}, {"cut history", 3000, 100_000}, {"from empty", 0, editorUndoBytes}} {
		t.Run(tt.name, func(t *testing.T) {
			rng := rand.New(rand.NewPCG(5, 6))
			original := randomText(rng, tt.pieces)
			m := loadedEditor(t, original)
			m.undoLimit = tt.undoLimit
			text := original
			type state struct {
				text string
				sel  editorSelection
			}
			texts := map[uint64]string{m.revision(): text}
			selections := map[uint64]editorSelection{}
			saved := m.revision()
			check := func() {
				t.Helper()
				checkChunks(t, m.text, text)
				if m.modified() != (m.revision() != saved) {
					t.Fatal("wrong mark of a change")
				}
				cost := 0
				for _, s := range m.steps {
					cost += s.cost()
				}
				if cost != m.undoBytes || cost > m.undoLimit && m.applied > 1 {
					t.Fatalf("history of %d bytes, counted %d", cost, m.undoBytes)
				}
				stops := boundaries(text)
				for _, at := range []int{m.sel.anchor, m.sel.head} {
					if _, ok := slices.BinarySearch(stops, at); !ok {
						t.Fatalf("offset %d lies inside a character", at)
					}
				}
			}
			back := func(step func() bool) bool {
				if !step() {
					return false
				}
				want, ok := texts[m.revision()]
				if !ok {
					t.Fatalf("revision %d was never the text", m.revision())
				}
				text = want
				return true
			}
			for range 2500 {
				from, to := m.sel.span()
				edited := func(ins string, err error) {
					t.Helper()
					if err != nil {
						t.Fatal(err)
					}
					text = text[:from] + ins + text[to:]
					if was, ok := texts[m.revision()]; ok && was != text {
						t.Fatal("a change without a new revision")
					} else if !ok { // an edit that changes nothing is no step
						texts[m.revision()] = text
						selections[m.revision()] = m.sel
					}
				}
				switch rng.IntN(12) {
				case 0:
					m.choose(rng.IntN(len(text)+1), rng.IntN(len(text)+1))
					if a, b := m.sel.span(); b-a > 2000 && rng.IntN(4) > 0 {
						m.move(m.sel.head, false)
					}
				case 1:
					m.move(rng.IntN(len(text)+1), false)
				case 2:
					m.move(m.text.wordRight(m.sel.head), rng.IntN(2) == 0)
				case 3:
					back(m.undo)
				case 4:
					back(m.redo)
				case 5:
					ins := m.breaks(randomText(rng, rng.IntN(60)))
					edited(ins, m.insert(ins))
				case 6, 7:
					ins := m.breaks(randomText(rng, 1))
					edited(ins, m.typed(ins))
				case 8, 9:
					off := m.text.prev(m.sel.head)
					if rng.IntN(2) == 0 {
						off = m.text.wordRight(m.sel.head)
					}
					if from == to {
						from, to = min(off, from), max(off, from)
					}
					m.remove(off)
					edited("", nil)
				case 10:
					var all []editorReplacement
					var want strings.Builder
					end := 0
					for at := strings.Index(text, "a"); at >= 0 && len(all) < 50; {
						ins := m.breaks(randomText(rng, rng.IntN(3)))
						all = append(all, editorReplacement{at, at + 1, ins})
						want.WriteString(text[end:at] + ins)
						end = at + 1
						skip := min(end+rng.IntN(200), len(text))
						i := strings.Index(text[skip:], "a")
						if i < 0 {
							break
						}
						at = skip + i
					}
					want.WriteString(text[end:])
					from, to = 0, len(text)
					edited(want.String(), m.replaceAll(slices.Values(all)))
				case 11:
					_, saved = m.snapshot()
					m.markSaved(saved)
				}
				check()
			}
			for back(m.redo) {
			}
			newest := text
			for back(m.undo) {
				check()
			}
			if tt.undoLimit == editorUndoBytes && text != original {
				t.Error("undo does not end at the loaded text")
			}
			for back(m.redo) {
				check()
				if want, ok := selections[m.revision()]; ok && m.sel != want {
					t.Fatalf("redo selects %v, want %v", m.sel, want)
				}
			}
			if text != newest {
				t.Error("redo does not end at the newest text")
			}
		})
	}
}

func TestEditorLongLine(t *testing.T) {
	text := strings.Repeat("\twintergreen 漢字e\u0301👩\u200d💻", 20000) + "\r\nend"
	m := loadedEditor(t, text)
	m.move(len(text)/2, false)
	at := m.sel.head
	typeKeys(t, m, "漢 x")
	if got := m.text.String(); got != text[:at]+"漢 x"+text[at:] || m.text.lineAt(m.sel.head) != 0 {
		t.Error("typing changed more than its place")
	}
	if got := undoTexts(m); len(got) != 2 || got[1] != text {
		t.Errorf("%d steps do not lead back", len(got))
	}
}

// A long history drops its oldest steps and keeps the newest, whatever its size.
func TestEditorHistoryBounded(t *testing.T) {
	m := loadedEditor(t, "")
	m.undoLimit = 1000
	big := strings.Repeat("x", 5000)
	for range 3 {
		if err := m.insert(big); err != nil {
			t.Fatal(err)
		}
	}
	if len(m.steps) != 1 || !m.undo() || m.text.size != 2*len(big) || m.undo() {
		t.Errorf("%d steps left", len(m.steps))
	}
}

// BenchmarkEditorType is one key press in the middle of 5 MiB, with the position a status line shows.
func BenchmarkEditorType(b *testing.B) {
	const size = 5 << 20
	short := "func plant(bed int) string {\r\n\treturn \"wintergreen 漢字\"\r\n}\r\n"
	for _, text := range []struct{ name, text string }{
		{"lines", strings.Repeat(short, size/len(short))},
		{"oneline", strings.Repeat("wintergreen 漢字 ", size/19)},
		{"onewide", strings.Repeat("漢", size/3)},
		{"breaks", strings.Repeat("\n", size)},
	} {
		keys := map[string]func(m *editorModel, i int){
			"type": func(m *editorModel, i int) { _ = m.typed("wintergreen "[i%12 : i%12+1]) },
			"backspace": func(m *editorModel, i int) {
				if m.remove(m.text.prev(m.sel.head)); m.sel.head == 0 {
					_ = m.load(text.text)
					m.move(size/2, false)
				}
			},
			"enter": func(m *editorModel, i int) {
				if _ = m.insert("\n"); i%2 == 1 {
					m.undo()
					m.undo()
				}
			},
			"jump": func(m *editorModel, i int) {
				m.move((i*104729)%m.text.size, false)
				_ = m.typed("x")
			},
		}
		for _, key := range []string{"type", "backspace", "enter", "jump"} {
			b.Run(text.name+"/"+key, func(b *testing.B) {
				m := loadedEditor(b, text.text)
				m.move(size/2, false)
				b.ReportAllocs()
				for i := 0; b.Loop(); i++ {
					keys[key](m, i)
					line := m.text.lineAt(m.sel.head)
					m.text.lineStart(line)
					m.text.lineEnd(line)
					m.text.column(m.sel.head)
				}
			})
		}
	}
}

// BenchmarkEditorWhole is what reads or changes all of 5 MiB: loading, saving, a word without end and a
// replacement of every match.
func BenchmarkEditorWhole(b *testing.B) {
	text := strings.Repeat("winter", 5<<20/6)
	var all []editorReplacement
	for at := 0; at < len(text); at += 6 {
		all = append(all, editorReplacement{at, at + 6, "summer!"})
	}
	b.Run("load", func(b *testing.B) {
		for b.Loop() {
			loadedEditor(b, text)
		}
	})
	b.Run("snapshot", func(b *testing.B) {
		m := loadedEditor(b, text)
		for b.Loop() {
			m.snapshot()
		}
	})
	b.Run("word", func(b *testing.B) {
		m := loadedEditor(b, text)
		for b.Loop() {
			m.text.wordLeft(m.text.wordRight(0))
		}
	})
	b.Run("replace", func(b *testing.B) {
		m := loadedEditor(b, text)
		for b.Loop() {
			if err := m.replaceAll(slices.Values(all)); err != nil {
				b.Fatal(err)
			}
			m.undo()
		}
	})
}
