package tui

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// searching is an editor at marked with the search open for text, the focus in its field.
func searching(t testing.TB, marked, text string, options ...ActionID) *Editor {
	t.Helper()
	e := editorAt(t, EditorSpec{}, marked)
	if from, to := e.m.sel.span(); from != to {
		sel := e.m.sel
		e.m.choose(from, from)
		e.press(t, "alt+s")
		e.m.choose(sel.anchor, sel.head)
	} else {
		e.press(t, "alt+s")
	}
	for _, id := range options {
		e.Act(id)
	}
	if text != "" {
		e.Paste(text)
	}
	return e
}

func (e *Editor) replacement(text string) *Editor {
	e.search.replace = newTextLine(text)
	return e
}

// allMatches are the offsets of every match.
func (e *Editor) allMatches() [][2]int {
	var out [][2]int
	if hits := e.matches(); hits != nil {
		for from, to, ok := hits.next(0); ok; from, to, ok = hits.next(from + 1) {
			out = append(out, [2]int{from, to})
		}
	}
	return out
}

// wantMatches are the matches of pattern in the whole text as regexp finds them, line breaks being "\n" for it,
// but for those that split a character.
func wantMatches(text, pattern string) [][2]int {
	var offsets []int // of the text without the "\r" of its line breaks
	var plain strings.Builder
	for i := range len(text) {
		if text[i] == '\r' && i+1 < len(text) && text[i+1] == '\n' {
			continue
		}
		offsets = append(offsets, i)
		plain.WriteByte(text[i])
	}
	offsets = append(offsets, len(text))
	stops := boundaries(text)
	var out [][2]int
	for _, m := range regexp.MustCompile("(?m)"+pattern).FindAllStringIndex(plain.String(), -1) {
		from, to := offsets[m[0]], offsets[m[1]]
		// The end of a line lies before its whole break.
		for _, p := range []*int{&from, &to} {
			if *p > 0 && *p < len(text) && text[*p] == '\n' && text[*p-1] == '\r' {
				*p--
			}
		}
		_, a := slices.BinarySearch(stops, from)
		_, b := slices.BinarySearch(stops, to)
		if a && b {
			out = append(out, [2]int{from, to})
		}
	}
	return out
}

var editorPatterns = []string{"a", "a+", "a*", "^", "$", "^$", `\b`, `\bw\w*`, `\B`, ".", `.*`, `[ \t]*$`, "(word|a)( )?", "é", "漢|字x?", "x*?", `\x00`, "w?o"}

func TestEditorFindsWhatRegexpFinds(t *testing.T) {
	rng := rand.New(rand.NewPCG(21, 22))
	for round := range 400 {
		text, pattern := randomText(rng, rng.IntN(300)), editorPatterns[round%len(editorPatterns)]
		flags := ActionEditorMatchCase
		if rng.IntN(2) == 0 {
			flags = ""
		}
		e := searching(t, "|"+strings.NewReplacer("|", "", "^", "").Replace(text), pattern, ActionEditorRegexp, flags)
		want := wantMatches(e.m.text.String(), map[bool]string{true: "(?i)", false: ""}[flags == ""]+pattern)
		if got := e.allMatches(); !slices.Equal(got, want) {
			t.Fatalf("%s in %q: %v, want %v", pattern, text, got, want)
		}
	}
}

// A line with very many matches is searched in parts, which must not show.
func TestEditorPatternFindsTheSameInParts(t *testing.T) {
	line := strings.Repeat("ab a  aaé漢 ", 2*editorMatchBatch)
	for _, pattern := range append([]string{"aa|a", `\Ba`, `\ba`, `^a|b|\b`, `(a)(b)?`}, editorPatterns...) {
		p, err := newEditorPattern(pattern, true, true)
		if err != nil {
			t.Fatal(err)
		}
		want := p.re.FindAllStringSubmatchIndex(line, -1)
		i := 0
		p.each(line, true, func(m []int) bool {
			if i >= len(want) || !slices.Equal(m, want[i]) {
				t.Fatalf("%s: match %d is %v", pattern, i, m)
			}
			if i%997 == 0 && !slices.Equal(p.groupsAt(line, m[0]), m) {
				t.Fatalf("%s: the groups of match %d alone are %v, want %v", pattern, i, p.groupsAt(line, m[0]), m)
			}
			i++
			return true
		})
		if i != len(want) {
			t.Errorf("%s: %d matches, want %d", pattern, i, len(want))
		}
	}
	p, _ := newEditorPattern("A", false, false)
	n := 0
	p.each(line, false, func([]int) bool { n++; return true })
	if want := strings.Count(line, "a"); n != want {
		t.Errorf("%d matches of a literal text, want %d", n, want)
	}
}

func TestMatchSet(t *testing.T) {
	rng := rand.New(rand.NewPCG(23, 24))
	for range 300 {
		size := rng.IntN(400)
		s := newMatchSet(size)
		var want [][2]int
		for at := rng.IntN(5); at <= size; {
			to := min(at+rng.IntN(90)*rng.IntN(2), size)
			if n := len(want); to == at && n > 0 && want[n-1][1] == at {
				break // no match is empty right behind another
			}
			s.add(at, to)
			want = append(want, [2]int{at, to})
			at = max(to, at+1) + rng.IntN(60)*rng.IntN(2)
		}
		// A replacement between the matches moves the later ones.
		at := rng.IntN(size + 1)
		removed, inserted := rng.IntN(min(size-at, 130)+1), rng.IntN(130)
		// An editor clears whole lines, so never a part of a match.
		if slices.ContainsFunc(want, func(m [2]int) bool {
			return m[0] < at-100 && m[1] >= at-100 || m[0] <= at+removed+100 && m[1] > at+removed+100
		}) {
			continue
		}
		s.clear(max(at-100, 0), min(at+removed+100, size))
		s.swap(at, removed, inserted, size+inserted-removed)
		size += inserted - removed
		kept := want[:0]
		for _, m := range want {
			switch {
			case m[1] < at-100:
				kept = append(kept, m)
			case m[0] > at+removed+100:
				kept = append(kept, [2]int{m[0] + inserted - removed, m[1] + inserted - removed})
			}
		}
		for off := 0; off <= size+1; off++ {
			i := slices.IndexFunc(kept, func(m [2]int) bool { return m[0] >= off })
			if i < 0 {
				i = len(kept)
			}
			from, to, ok := s.next(off)
			if ok != (i < len(kept)) || ok && [2]int{from, to} != kept[i] {
				t.Fatalf("after %d: %d to %d %v, want %v", off, from, to, ok, kept)
			}
			from, to, ok = s.prev(off)
			if ok != (i > 0) || ok && [2]int{from, to} != kept[i-1] {
				t.Fatalf("before %d: %d to %d %v, want %v", off, from, to, ok, kept)
			}
			if n := s.before(off); n != i {
				t.Fatalf("%d before %d, want %d", n, off, i)
			}
		}
		if s.count() != len(kept) {
			t.Fatalf("%d matches, want %d", s.count(), len(kept))
		}
	}
}

// After every edit, undo and redo the matches are those of a new search, and the scope stays at its text.
func TestEditorMatchesFollowEdits(t *testing.T) {
	rng := rand.New(rand.NewPCG(25, 26))
	for round := range 60 {
		pattern := editorPatterns[rng.IntN(len(editorPatterns))]
		e := searching(t, "|"+strings.NewReplacer("|", "", "^", "").Replace(randomText(rng, 400)), pattern, ActionEditorRegexp)
		if round%2 == 0 {
			e.m.choose(e.m.text.size/4, e.m.text.size/2)
			e.Act(ActionEditorInSelection)
		}
		for range 60 {
			e.matches()
			for range rng.IntN(3) {
				e.m.choose(rng.IntN(e.m.text.size+1), rng.IntN(e.m.text.size+1))
				if rng.IntN(4) > 0 {
					e.m.move(e.m.sel.head, false)
				}
				switch rng.IntN(6) {
				case 0:
					e.Act(ActionEditorUndo)
				case 1:
					e.Act(ActionEditorRedo)
				case 2:
					e.search.field = editorInText
					e.Update(editKey("backspace"))
				case 3:
					e.Act(ActionEditorReplace)
				default:
					e.search.field = editorInText
					e.Paste(randomText(rng, 1+rng.IntN(5)))
				}
			}
			s := &e.search
			if s.inSelection && (s.scopeFrom < 0 || s.scopeFrom > s.scopeTo || s.scopeTo > e.m.text.size) {
				t.Fatalf("the scope is %d to %d of %d", s.scopeFrom, s.scopeTo, e.m.text.size)
			}
			got := e.allMatches()
			want := slices.DeleteFunc(wantMatches(e.m.text.String(), "(?i)"+pattern), func(m [2]int) bool { return !s.in(m[0], m[1]) })
			if !slices.Equal(got, want) {
				t.Fatalf("%s: %v, want %v in %q", pattern, got, want, e.m.text)
			}
		}
	}
}

func TestEditorSearchKeys(t *testing.T) {
	re := ActionEditorRegexp
	for _, tt := range []struct {
		name, text, query, replacement string
		options                        []ActionID
		keys, want, info               string
	}{
		{"next", "|one two one", "one", "", nil, "enter", "^one| two one", "match 1/2"},
		{"next again", "|one two one", "one", "", nil, "enter enter", "one two ^one|", "match 2/2"},
		{"next past the end", "|one two one", "one", "", nil, "enter alt+g alt+g", "^one| two one", "match 1/2"},
		{"previous past the start", "|one two one", "one", "", nil, "alt+u", "one two ^one|", "match 2/2"},
		{"previous", "one two one|", "one", "", nil, "alt+u shift+enter", "^one| two one", "match 1/2"},
		{"next from the cursor", "o|ne two one", "one", "", nil, "enter", "one two ^one|", "match 2/2"},
		{"no match", "o|ne", "x", "", nil, "enter alt+u", "o|ne", "no matches"},
		{"one match", "o|ne", "n", "", nil, "", "o|ne", "1 match"},
		{"umlauts", "|Ärger ärger", "ärger", "", nil, "enter", "^Ärger| ärger", "match 1/2"},
		{"umlauts with case", "|Ärger ärger", "ärger", "", []ActionID{ActionEditorMatchCase}, "enter", "Ärger ^ärger|", "match 1/1"},
		{"a literal dot", "|a.b axb", "a.b", "", nil, "enter enter", "^a.b| axb", "match 1/1"},
		{"line starts", "a|b\r\ncd\r\n", "^", "", []ActionID{re}, "enter", "ab\r\n|cd\r\n", "match 2/3"},
		{"line ends", "|ab\r\ncd", "b$", "", []ActionID{re}, "enter", "a^b|\r\ncd", "match 1/1"},
		{"empty matches end", "|ab", "x*", "", []ActionID{re}, "enter enter enter enter", "a|b", "match 2/3"},
		{"half a character", "|e\u0301 e", "e", "", nil, "enter", "e\u0301 ^e|", "match 1/1"},

		{"replace", "|one two one", "one", "1", nil, "alt+x alt+x", "1 two ^one|", "match 1/1"},
		{"replace by enter", "|one two one", "one", "1", nil, "down enter enter enter", "1 two 1|", "no matches"},
		{"replaced text is not found", "|a b a", "a", "aa", nil, "alt+x alt+x alt+x", "^a|a b aa", "match 1/4"},
		{"the only one is not found again", "|xax", "a", "aa", nil, "alt+x alt+x", "xaa|x", "2 matches"},
		{"replace nothing", "|abc", "x*", "-", []ActionID{re}, "alt+x alt+x alt+x", "-a-b-c|", "match 7/7"},
		{"literal dollar", "|a", "a", "$0$$", nil, "alt+y", "|$0$$", "1 replaced"},
		{"groups", "|key = value\nk=v", `(\w+)\s*=\s*(?P<v>\w+)`, "${v}: $1x$$", []ActionID{re}, "alt+y", "|value: keyx$\nv: kx$", "2 replaced"},
		{"groups one by one", "|key = value\nk=v", `(\w+)\s*=\s*(?P<v>\w+)`, "$v $1", []ActionID{re}, "alt+x alt+x", "value key\n^k=v|", "match 1/1"},
		{"a group that took no part", "|ab a", "a(b)?", "<$1>", []ActionID{re}, "alt+y", "|<b> <>", "2 replaced"},
		{"context of a replacement", "|one oneone", `\bone`, "1", []ActionID{re}, "alt+x alt+x alt+x", "1 1|one", "no matches"},
		{"an unknown group", "|a", "a", "$2", []ActionID{re}, "alt+x alt+x", "^a|", "no group 2"},
		{"an unknown name", "|a", "a", "${x}", []ActionID{re}, "alt+y", "|a", "no group x"},
		{"lines", "|a\r\nb\n\nc", "^", "# ", []ActionID{re}, "alt+y", "# |a\r\n# b\n# \n# c", "4 replaced"},
		{"line ends with CRLF", "|a \r\nb\t\r\n", `[ \t]+$`, "", []ActionID{re}, "alt+y", "|a\r\nb\r\n", "2 replaced"},
		{"a lone CR stays", "|xa\ry\r\n", `(a\ry)`, "[$1]", []ActionID{re}, "alt+y", "|x[a\ry]\r\n", "1 replaced"},

		{"in the selection", "a ^a a| a", "a", "bb", []ActionID{ActionEditorInSelection}, "alt+y", "a ^bb bb| a", "2 replaced"},
		{"in the selection one by one", "a ^a a| a", "a", "bb", []ActionID{ActionEditorInSelection}, "enter alt+x alt+x alt+x", "a bb bb| a", "no matches"},
		{"the selection shrinks and grows", "a ^aa a| a", "a", "", []ActionID{ActionEditorInSelection}, "alt+y alt+z alt+y", "a ^ | a", "3 replaced"},
		{"the text around the selection", "a^b b| b", `\bb`, "x", []ActionID{re, ActionEditorInSelection}, "alt+y", "a^b x| b", "1 replaced"},
		{"lines in the selection", "a^b\ncd\ne|f", "^|$", "-", []ActionID{re, ActionEditorInSelection}, "alt+y", "a^b-\n-cd-\n-e|f", "4 replaced"},
		{"the whole text again", "a ^a| a", "a", "", []ActionID{ActionEditorInSelection, ActionEditorInSelection}, "", "a ^a| a", "match 2/3"},
		{"no selection", "a |a", "a", "", []ActionID{ActionEditorInSelection}, "alt+v", "a |a", "nothing is selected"},
	} {
		e := searching(t, strings.ReplaceAll(tt.text, "^$", ""), tt.query, tt.options...).replacement(tt.replacement)
		start := e.m.text.String()
		e.press(t, tt.keys)
		if got := e.marked(); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
		if info, _ := e.searchInfo(Styles{}); info != tt.info {
			t.Errorf("%s: %q, want %q", tt.name, info, tt.info)
		}
		for e.m.undo() {
		}
		if got := e.m.text.String(); got != start {
			t.Errorf("%s: undo leads to %q", tt.name, got)
		}
	}
}

func TestEditorReplaceAllIsOneStep(t *testing.T) {
	rng := rand.New(rand.NewPCG(27, 28))
	for round := range 60 {
		pattern := editorPatterns[round%len(editorPatterns)]
		text := strings.NewReplacer("|", "", "^", "").Replace(randomText(rng, 3000))
		e := searching(t, "|"+text, pattern, ActionEditorRegexp, ActionEditorMatchCase).replacement("<$0>")
		var want strings.Builder
		end := 0
		for _, m := range wantMatches(text, pattern) {
			want.WriteString(text[end:m[0]] + "<" + text[m[0]:m[1]] + ">")
			end = m[1]
		}
		want.WriteString(text[end:])
		res := e.press(t, "alt+y")
		if got := e.m.text.String(); got != want.String() || res.Err != nil || res.Changed != (got != text) {
			t.Fatalf("%s: %+v gives %q, want %q", pattern, res, got, want.String())
		}
		if e.press(t, "alt+z"); e.m.text.String() != text || e.m.applied != 0 {
			t.Fatalf("%s: one undo does not lead back", pattern)
		}
	}
}

func TestEditorReplaceOverTheLimit(t *testing.T) {
	e := searching(t, "|aaaa", "a")
	e.m.limit = 7
	e.replacement("bb")
	for _, key := range []string{"alt+y", "alt+x alt+x alt+x alt+x alt+x"} {
		res := e.press(t, key)
		if !errors.Is(res.Err, ErrEditorTooLarge) || res.Changed {
			t.Errorf("%s: %+v", key, res)
		}
		if key == "alt+y" && (e.m.text.String() != "aaaa" || e.Modified()) {
			t.Errorf("a refused replacement leaves %q", e.m.text)
		}
	}
	// A replacement that would not fit into memory ends early.
	e = searching(t, "|"+strings.Repeat("a", 5<<20), "a")
	e.replacement(strings.Repeat("b", 1<<20))
	if res := e.press(t, "alt+y"); !errors.Is(res.Err, ErrEditorTooLarge) || e.m.text.size != 5<<20 {
		t.Errorf("%v", res.Err)
	}
}

func TestEditorPatternProblems(t *testing.T) {
	for _, tt := range []struct{ pattern, en, de string }{
		{"(a", "a ( is not closed", "eine ( ist nicht geschlossen"}, {"a)", "a ) closes nothing", "eine ) schließt nichts"},
		{"[a", "a [ is not closed", "eine [ ist nicht geschlossen"}, {"*a", "* repeats nothing", "* wiederholt nichts"},
		{"a**", "** repeats nothing", "** wiederholt nichts"}, {`\y`, `unknown escape \y`, `unbekannte Escape-Folge \y`},
		{`a\`, `a \ at the end escapes nothing`, `ein \ am Ende steht vor nichts`}, {"[z-a]", "invalid range z-a", "ungültiger Bereich z-a"},
		{"(?P<a", "invalid group (?P<a", "ungültige Gruppe (?P<a"}, {"a{2000}", "the expression is too large", "der Ausdruck ist zu groß"},
		{`a\nb`, "a match lies within one line", "ein Treffer liegt in einer Zeile"}, {"(?<!a)b", "invalid group (?<", "ungültige Gruppe (?<"},
	} {
		for lang, want := range map[i18n.Lang]string{i18n.English: tt.en, i18n.German: tt.de} {
			e := newEditorIn(t, lang, EditorSpec{}, "a aa")
			e.press(t, "alt+s a")
			e.press(t, "ctrl+u")
			e.Act(ActionEditorRegexp)
			e.Paste(tt.pattern)
			info, bad := e.searchInfo(Styles{})
			if !bad || !strings.HasPrefix(info, want) {
				t.Errorf("%s: %q, want %q", tt.pattern, info, want)
			}
			if e.allMatches() != nil {
				t.Errorf("%s: matches are left", tt.pattern)
			}
			e.press(t, "enter alt+u alt+x alt+y")
			out, _ := e.View(looks(t)["noneascii"], 70, 8)
			if !strings.Contains(out, "! "+want) || strings.HasPrefix(out, "* ") || e.Modified() {
				t.Errorf("%s: drawn\n%s", tt.pattern, out)
			}
		}
	}
}

func TestEditorSearchOpensAndCloses(t *testing.T) {
	e := editorAt(t, EditorSpec{}, "a ^b.c| d\nb.c")
	if _, handled := e.Update(editKey("esc")); handled {
		t.Error("esc does not lead out of the editor")
	}
	for _, name := range []string{"alt+t", "alt+e", "alt+v", "alt+x", "alt+y"} {
		if _, handled := e.Update(editKey(name)); handled {
			t.Errorf("%s acts without a search", name)
		}
	}
	e.press(t, "ctrl+f")
	if info, _ := e.searchInfo(Styles{}); e.search.find.String() != "b.c" || info != "match 1/2" || e.Input() != InputText {
		t.Errorf("a selection gives the search text %q, %s", e.search.find.String(), info)
	}
	// A letter goes into the field, the cursor keys of a line move in it, and the text stays.
	e.press(t, "x left backspace")
	if e.search.find.String() != "b.x" || e.m.text.String() != "a b.c d\nb.c" {
		t.Errorf("typed %q", e.search.find.String())
	}
	e.press(t, "tab r tab")
	e.press(t, "home shift+tab ! up . down ?")
	if e.search.find.String() != "b.x." && e.search.find.String() != ".b.x" || e.search.replace.String() != "r!?" {
		t.Errorf("fields %q and %q", e.search.find.String(), e.search.replace.String())
	}
	if e.press(t, "esc"); e.search.open || e.m.selected() != "b.c" {
		t.Error("esc does not close the search")
	}
	if _, handled := e.Update(editKey("esc")); handled {
		t.Error("the second esc does not lead out")
	}
	// In regular expressions the selection is quoted; more than a line or a tab is no search text.
	e.press(t, "alt+s alt+e esc alt+s")
	if got := e.search.find.String(); got != `b\.c` {
		t.Errorf("a selection gives the expression %q", got)
	}
	for _, marked := range []string{"^a\nb|", "^\ta|", "^" + strings.Repeat("a", editorQueryBytes+1) + "|"} {
		e := editorAt(t, EditorSpec{}, marked)
		if e.press(t, "alt+s"); e.search.find.String() != "" {
			t.Errorf("%.10q becomes a search text", marked)
		}
	}
	// The next match opens the last search again and leaves the focus in the text.
	e = searching(t, "|a b a", "a")
	e.press(t, "esc alt+g")
	if e.marked() != "^a| b a" || e.Input() != InputText || e.field() != editorInText {
		t.Errorf("next without a search: %q", e.marked())
	}
	// Typing in the text beside an open search counts again.
	e.press(t, "end a")
	if info, _ := e.searchInfo(Styles{}); info != "3 matches" {
		t.Errorf("after typing %s", info)
	}
	if err := e.Load("a"); err != nil || len(e.allMatches()) != 1 {
		t.Errorf("a loaded text has the matches %v", e.allMatches())
	}
}

func TestEditorSearchReadOnly(t *testing.T) {
	e := searching(t, "|a b a", "a").replacement("x")
	e.press(t, "down")
	e.SetReadOnly(true)
	if e.Input() != InputText || e.field() != editorInFind {
		t.Error("no search field in a read-only editor")
	}
	if e.press(t, "enter alt+g"); e.marked() != "a b ^a|" {
		t.Errorf("jumped to %q", e.marked())
	}
	for _, name := range []string{"alt+x", "alt+y"} {
		if _, handled := e.Update(editKey(name)); handled || e.Modified() {
			t.Errorf("%s replaces", name)
		}
	}
	if e.press(t, "tab c"); e.search.replace.String() != "x" {
		t.Error("the hidden field takes text")
	}
	for _, b := range e.buttons() {
		if b.action == ActionEditorReplace || b.action == ActionEditorReplaceAll {
			t.Errorf("a button for %s", b.action)
		}
	}
	if e.press(t, "esc"); e.Input() != InputNavigation {
		t.Error("the text of a read-only editor reads text")
	}
}

// Every function of the search is reached by a click at every width, and the hints name them.
func TestEditorSearchByClick(t *testing.T) {
	for _, look := range []string{"dark", "noneascii"} {
		for _, width := range []int{32, 40, 60, 80, 120, 240} {
			e := searching(t, "|one two one", "one").replacement("1")
			seen := map[ActionID]bool{}
			for range 40 {
				_, targets := e.View(looks(t)[look], width, 8)
				next := Target{}
				for _, tg := range targets {
					if tg.Action != "" {
						seen[tg.Action] = true
					}
					if tg.Item == editorMoreButtons {
						next = tg
					}
				}
				if next.Item == "" {
					break
				}
				e.Click(clickOn(t, targets, next.Rect.X, next.Rect.Y))
			}
			for _, b := range e.buttons() {
				if !seen[b.action] {
					t.Errorf("%s, %d columns: no click reaches %s", look, width, b.action)
				}
			}
			for _, item := range []string{editorReplaceItem, editorFindItem} {
				_, targets := e.View(looks(t)[look], width, 8)
				i := slices.IndexFunc(targets, func(tg Target) bool { return tg.Item == item })
				if i < 0 {
					t.Fatalf("%d columns: no field %q", width, item)
				}
				e.Click(clickOn(t, targets, targets[i].Rect.X+2, targets[i].Rect.Y))
				if (item == editorFindItem) != (e.field() == editorInFind) {
					t.Errorf("%d columns: a click on a field leads to %d", width, e.field())
				}
			}
		}
	}
	e := searching(t, "|one two one", "one").replacement("1")
	for _, h := range e.Hints() {
		if h.Action == "back" {
			continue
		}
		if _, handled := e.Act(h.Action); !handled {
			t.Errorf("the hint of %s does nothing", h.Action)
		}
	}
	m := NewMouseMap(func() []Target { _, targets := e.View(looks(t)["dark"], 80, 8); return targets }(), true, nil)
	if !e.Mouse(m, tea.MouseClickMsg{X: 5, Y: 0, Button: tea.MouseLeft}) || e.field() != editorInText || !e.search.open {
		t.Error("a click on the text does not give it the focus")
	}
	if line, column := e.Position(); line != 1 || column != 4 {
		t.Errorf("the click leads to %d:%d, the marks take two cells", line, column)
	}
}

func TestEditorSearchFitsEverySize(t *testing.T) {
	for look, st := range looks(t) {
		for _, pattern := range []string{"o", "(o"} {
			e := searching(t, "|one two\none", pattern, ActionEditorRegexp)
			for w := 1; w <= 130; w++ {
				for _, h := range []int{1, 2, 3, 4, 7} {
					out, targets := e.View(st, w, h)
					rows := strings.Split(out, "\n")
					if len(rows) != h {
						t.Fatalf("%s, %d by %d: %d rows", look, w, h, len(rows))
					}
					for _, r := range rows {
						if ansi.StringWidth(r) != w {
							t.Fatalf("%s, %d by %d: a row of %d cells: %q", look, w, h, ansi.StringWidth(r), r)
						}
					}
					if h >= 2 && !slices.ContainsFunc(targets, func(tg Target) bool { return tg.Item == editorFindItem }) {
						t.Fatalf("%s, %d by %d: the field with the focus does not show", look, w, h)
					}
				}
			}
		}
	}
}

func TestEditorShowsMatches(t *testing.T) {
	text := "|none\none two one\ntwo\n"
	for _, look := range []string{"dark", "mono", "plain16"} {
		st := looks(t)[look]
		e := searching(t, text, "one", ActionEditorMatchCase)
		e.press(t, "enter enter")
		p := newEditorPainter(st)
		rows := editorRows(t, e, st, 60, 8)
		match, current := p.open[editorMatch], p.open[StyleActiveRow]
		if match == "" || match == current || strings.Count(rows[0], match+"one") != 1 || strings.Count(rows[1], match+"one") != 1 ||
			strings.Count(rows[1], current+"one") != 1 || strings.Contains(rows[2], match) {
			t.Errorf("%s:\n%q", look, rows[:3])
		}
	}
	e := searching(t, text, "one", ActionEditorMatchCase)
	e.press(t, "enter enter")
	rows := editorRows(t, e, looks(t)["noneascii"], 60, 8)
	if !strings.HasPrefix(rows[0], "* none") || !strings.HasPrefix(rows[1], "> [one] two one") || !strings.HasPrefix(rows[2], "  two") {
		t.Errorf("without colour:\n%s", strings.Join(rows, "\n"))
	}
}

// In a large text a command finds the matches; what is shown has its matches at once.
func TestEditorSearchesALargeTextBesideTyping(t *testing.T) {
	long := strings.Repeat("filler text\n", editorSearchBytes/10)
	e := searching(t, "|one\n"+long+"one\n", "")
	if e.Recolor() != nil {
		t.Error("a command without a search text")
	}
	e.press(t, "o n")
	late := e.Recolor()
	if late == nil || e.Recolor() != nil {
		t.Fatal("want one command")
	}
	msg := late()
	e.press(t, "e enter")
	rows := editorRows(t, e, looks(t)["noneascii"], 60, 8)
	if !strings.HasPrefix(rows[0], "* ") || !strings.HasPrefix(rows[1], "  ") || !strings.Contains(rows[5], " ~") {
		t.Errorf("before the result:\n%s", strings.Join(rows, "\n"))
	}
	if !e.Handle(msg) || e.matches() != nil {
		t.Error("the matches of another search text are taken")
	}
	cmd := e.Recolor()
	if cmd == nil || !e.Handle(cmd()) || e.m.selected() != "one" || e.m.sel.head != 3 {
		t.Errorf("the jump did not wait for the matches: %v", e.m.sel)
	}
	// From now on an edit keeps them, without another command.
	e.replacement("onex").press(t, "alt+x")
	if info, _ := e.searchInfo(Styles{}); info != "match 2/2" || e.Recolor() != nil {
		t.Errorf("after a replacement %s", info)
	}
	e.press(t, "alt+z")
	if info, _ := e.searchInfo(Styles{}); info != "match 1/2" || e.Recolor() != nil {
		t.Errorf("after undo %s", info)
	}
	// A change of much text needs one again, and a late result of the old text is dropped.
	e.press(t, "alt+a")
	e.search.field = editorInText
	e.press(t, "ctrl+x")
	if len(e.allMatches()) != 0 {
		t.Error("an empty text has matches")
	}
	e.press(t, "alt+z")
	cmd = e.Recolor()
	e.search.field = editorInText
	e.press(t, "ctrl+home x")
	if !e.Handle(cmd()) || e.matches() != nil {
		t.Error("the matches of an old text are taken")
	}
	cmd = e.Recolor()
	e.press(t, "esc")
	if !e.Handle(cmd()) || e.Recolor() != nil {
		t.Error("a closed search goes on")
	}
}

func TestGoldenEditorSearch(t *testing.T) {
	const config = "# service settings\nname: demo\nport: 8080\nbackup port: 8081\nnotes: \"a rather long note about the port that does not fit into a narrow view\"\n"
	for _, c := range []struct {
		name  string
		build func(*Editor)
	}{
		{"open", func(e *Editor) { e.press(t, "alt+s p o r t enter enter") }},
		{"replaced", func(e *Editor) {
			e.press(t, "alt+s alt+e")
			e.Paste(`(port): (\d+)`)
			e.press(t, "tab")
			e.Paste("$1: 1$2")
			e.press(t, "alt+y")
		}},
		{"problem", func(e *Editor) { e.press(t, "alt+s alt+e ( p o r t") }},
		{"readonly", func(e *Editor) { e.SetReadOnly(true); e.press(t, "alt+s p o r t") }},
	} {
		for _, vr := range []struct {
			name, look string
			lang       i18n.Lang
			w, h       int
		}{
			{"narrow", "noneascii", i18n.English, 40, 10},
			{"wide", "noneascii", i18n.English, 120, 10},
			{"wide.dark", "dark", i18n.English, 120, 10},
			{"wide.de", "noneascii", i18n.German, 120, 10},
		} {
			name := fmt.Sprintf("editorsearch.%s.%s.golden", c.name, vr.name)
			t.Run(name, func(t *testing.T) {
				e := newEditorIn(t, vr.lang, EditorSpec{Numbers: true}, config)
				c.build(e)
				out, _ := e.View(looks(t)[vr.look], vr.w, vr.h)
				checkGolden(t, name, out+"\n")
			})
		}
	}
}

// BenchmarkEditorSearch is the search in 5 MiB: all of it, as the command of Recolor and a replacement of every
// match do, and a key press with the search open, the drawing included.
func BenchmarkEditorSearch(b *testing.B) {
	const size = 5 << 20
	set, err := NewThemeSet([]Theme{DarkTheme("bench")})
	if err != nil {
		b.Fatal(err)
	}
	st, _ := set.Resolve("bench", ProfileTrueColor, CharsetUnicode, nil)
	line := "func plant(bed int) string { return wintergreen }\r\n"
	for _, text := range []struct{ name, text string }{
		{"lines", strings.Repeat(line, size/len(line))},
		{"oneline", strings.Repeat("func wintergreen 漢字 ", size/24)},
		{"matches", strings.Repeat("e", size)},
	} {
		for _, q := range []struct {
			name, text string
			options    []ActionID
		}{
			{"literal", "e", []ActionID{ActionEditorMatchCase}},
			{"anycase", "e", nil},
			{"rare", "nothing here", nil},
			{"regexp", `(\w)e+\b|^f`, []ActionID{ActionEditorRegexp}},
		} {
			start := func(b *testing.B) *Editor {
				e := newEditor(b, EditorSpec{}, text.text)
				e.press(b, "alt+s")
				for _, id := range q.options {
					e.Act(id)
				}
				e.Paste(q.text)
				return e
			}
			b.Run(text.name+"/"+q.name+"/all", func(b *testing.B) {
				e := start(b)
				for b.Loop() {
					e.search.running = false
					e.searchAll()()
				}
			})
			b.Run(text.name+"/"+q.name+"/key", func(b *testing.B) {
				e := start(b)
				e.Handle(e.searchAll()())
				e.press(b, "enter")
				e.search.field = editorInText
				e.m.move(size/2, false)
				for b.Loop() {
					e.Update(editKey("e"))
					e.Recolor()
					e.View(st, 200, 60)
				}
			})
			b.Run(text.name+"/"+q.name+"/replace", func(b *testing.B) {
				e := start(b)
				for b.Loop() {
					if res, _ := e.Act(ActionEditorReplaceAll); res.Err != nil {
						b.Fatal(res.Err)
					}
					e.m.undo()
				}
			})
		}
	}
}

func TestDesktopKeysActInTheFieldOfTheSearch(t *testing.T) {
	e := searching(t, "|one two", "one two")
	e.press(t, "ctrl+w")
	if e.press(t, "ctrl+z"); e.search.find.String() != "one two" {
		t.Errorf("the search field holds %q", e.search.find.String())
	}
	res := e.press(t, "ctrl+a ctrl+c")
	if !res.Copy || res.Text != "one two" || e.keys.Copied() != "one two" {
		t.Errorf("ctrl+c in the search field: %+v", res)
	}
	if res = e.press(t, "ctrl+x"); !res.Copy || res.Changed || e.search.find.String() != "" || e.m.text.String() != "one two" {
		t.Errorf("ctrl+x in the search field: %+v, field %q", res, e.search.find.String())
	}
	if _, ok := e.keys.TakeCopy(); ok {
		t.Error("a copy of the search field is reported twice")
	}
	// Nothing to do in the field, and still not the text's.
	e.press(t, "ctrl+x ctrl+a ctrl+z ctrl+y ctrl+y ctrl+y")
	if e.m.text.String() != "one two" {
		t.Errorf("the text is %q", e.m.text.String())
	}

	e = newEditor(t, EditorSpec{}, "")
	e.press(t, "a ctrl+z alt+s")
	e.Update(editKey("ctrl+y"))
	if e.m.text.String() != "" {
		t.Errorf("an empty search field lets the key change the text to %q", e.m.text.String())
	}
	e.press(t, "esc ctrl+y")
	if e.m.text.String() != "a" {
		t.Errorf("in the text the key gives %q", e.m.text.String())
	}
}
