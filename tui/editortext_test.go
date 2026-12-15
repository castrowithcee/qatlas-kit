package tui

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// editorPieces are what the random texts and edits are made of.
var editorPieces = []string{
	"a", "word", "x_1", " ", "  ", "\t", "\n", "\r\n", "\n\n", "\r", "\x00", "\x1b[31m", "(", ");", "é", "é",
	"漢字", "한국", "กำ", "क्षि", "👩‍💻", "👨‍👩‍👧‍👦", "🇩🇪", "🇫", "👍🏽", "1️⃣", "́", "‍",
	"\xff", "\xe6\xbc", "\xc3", "\xa9", "\xf0\x9f", "؀",
}

func randomText(rng *rand.Rand, pieces int) string {
	var b strings.Builder
	for range pieces {
		b.WriteString(editorPieces[rng.IntN(len(editorPieces))])
	}
	return b.String()
}

// boundaries are all cluster boundaries of s, found from its start.
func boundaries(s string) []int {
	out := []int{0}
	for at := 0; at < len(s); {
		at += clusterLen(s[at:])
		out = append(out, at)
	}
	return out
}

func checkChunks(t *testing.T, text *chunkText, want string) {
	t.Helper()
	if got := text.String(); got != want {
		t.Fatalf("text differs: %d bytes, want %d", len(got), len(want))
	}
	if text.size != len(want) || text.breaks != strings.Count(want, "\n") {
		t.Fatalf("size %d with %d breaks, want %d with %d", text.size, text.breaks, len(want), strings.Count(want, "\n"))
	}
	if got, n := text.runesBefore(text.size), utf8.RuneCountInString(want); got != n {
		t.Fatalf("%d characters, want %d", got, n)
	}
	if most := len(want)/(textChunkBytes/4-utf8.UTFMax) + 1; len(text.chunks) > most {
		t.Fatalf("%d chunks for %d bytes", len(text.chunks), len(want))
	}
	for _, c := range text.chunks {
		if c.s == "" || len(c.s) > textChunkBytes+utf8.UTFMax {
			t.Fatalf("chunk of %d bytes", len(c.s))
		}
	}
}

func TestChunkTextKeepsBytes(t *testing.T) {
	long := strings.Repeat("漢", 3*textChunkBytes)
	for _, s := range []string{
		"", "a", "\n", "\r\n", "\r", "a\nb\r\nc\rd", "no break at the end", "break at the end\n", "\x00\xff\xfe\xc3",
		strings.Repeat("\xa9", 3*textChunkBytes), long, strings.Repeat("\n", 2*textChunkBytes+1),
		strings.Repeat("́", 3*textChunkBytes),
	} {
		checkChunks(t, newChunkText(s), s)
	}
}

func TestChunkTextReplaceMatchesString(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	want := randomText(rng, 12000)
	text := newChunkText(want)
	for step := range 1500 {
		from := rng.IntN(len(want) + 1)
		to := from
		switch rng.IntN(10) {
		case 0:
			to = min(from+rng.IntN(3*textChunkBytes), len(want))
		case 1, 2, 3, 4:
			to = min(from+rng.IntN(10), len(want))
		}
		ins := ""
		switch rng.IntN(10) {
		case 0:
			ins = randomText(rng, rng.IntN(3000))
		case 1, 2, 3, 4, 5:
			ins = randomText(rng, 1)
		}
		text.replace(from, to, ins)
		want = want[:from] + ins + want[to:]
		checkChunks(t, text, want)
		if step%20 != 0 || want == "" {
			continue
		}
		off := rng.IntN(len(want) + 1)
		line := strings.Count(want[:off], "\n")
		start := strings.LastIndexByte(want[:off], '\n') + 1
		end := len(want)
		if i := strings.IndexByte(want[off:], '\n'); i >= 0 {
			end = off + i
			if end > 0 && want[end-1] == '\r' {
				end--
			}
		}
		if text.lineAt(off) != line || text.lineStart(line) != start || text.lineEnd(line) != end {
			t.Fatalf("offset %d: line %d from %d to %d, want %d from %d to %d", off, text.lineAt(off),
				text.lineStart(line), text.lineEnd(line), line, start, end)
		}
		if utf8.RuneStart((want + " ")[off]) && text.column(off) != utf8.RuneCountInString(want[start:off]) {
			t.Fatalf("offset %d: column %d", off, text.column(off))
		}
		b := rng.IntN(len(want) + 1)
		if from, to := min(off, b), max(off, b); text.slice(from, to) != want[from:to] {
			t.Fatalf("slice %d to %d differs", from, to)
		}
	}
	text.replace(0, text.size, "")
	checkChunks(t, text, "")
	if text.lines() != 1 || text.lineStart(0) != 0 || text.lineEnd(0) != 0 || text.next(0) != 0 || text.prev(0) != 0 {
		t.Error("the empty text is not one empty line")
	}
}

func TestChunkTextClusters(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	for range 20 {
		s := randomText(rng, 5000)
		text, want := newChunkText(s), boundaries(s)
		for i, off := range want {
			if i > 0 && text.prev(off) != want[i-1] {
				t.Fatalf("before %d is %d, want %d", off, text.prev(off), want[i-1])
			}
			if i < len(want)-1 {
				if text.next(off) != want[i+1] {
					t.Fatalf("after %d is %d, want %d", off, text.next(off), want[i+1])
				}
				if from, to := text.cluster(want[i+1] - 1); want[i+1]-off > 1 && (from != off || to != want[i+1]) {
					t.Fatalf("cluster of %d is %d to %d, want %d to %d", want[i+1]-1, from, to, off, want[i+1])
				}
			}
		}
	}
	for _, c := range []string{"é", "漢", "👩‍💻", "👨‍👩‍👧‍👦", "🇩🇪", "👍🏽", "\r\n", "\xff", "\x1b", "\x00"} {
		text := newChunkText(strings.Repeat(c, 3))
		if got := []int{text.next(0), text.prev(text.size)}; !slices.Equal(got, []int{len(c), 2 * len(c)}) {
			t.Errorf("%q: the first ends at %d and the last starts at %d", c, got[0], got[1])
		}
	}
}

// A cluster without end and a line without any ASCII still let the cursor move on, on whole characters.
func TestChunkTextClustersBounded(t *testing.T) {
	for _, s := range []string{strings.Repeat("́", 10000), strings.Repeat("🇩🇪", 5000), strings.Repeat("\xa9", 20000), strings.Repeat("漢", 9000)} {
		text := newChunkText(s)
		for at := 0; at < len(s); {
			next := text.next(at)
			if next <= at || next < len(s) && s[at] != '\xa9' && !utf8.RuneStart(s[next]) {
				t.Fatalf("after %d comes %d", at, next)
			}
			at = next
		}
		for at := len(s); at > 0; {
			prev := text.prev(at)
			if prev >= at || s[0] != '\xa9' && !utf8.RuneStart(s[prev]) {
				t.Fatalf("before %d comes %d", at, prev)
			}
			at = prev
		}
	}
}

func TestChunkTextWords(t *testing.T) {
	// "|" marks every stop of a walk over the words.
	for _, tt := range []struct{ name, right, left string }{
		{"words", "|one| two_2|  three| |", "|one |two_2  |three |"},
		{"code", "|\tif| x|.|foo|()| {|", "|\t|if |x|.|foo|() |{|"},
		{"lines", "|a|\r\n|  b|\n|\n|c|", "|a|\r\n|  |b|\n|\n|c|"},
		{"characters", "|éa| 漢字| 👩‍💻👍🏽| 🇩🇪|x|", "|éa |漢字 |👩‍💻👍🏽 |🇩🇪|x|"},
		{"long", "|" + strings.Repeat("ab", 5000) + "|" + strings.Repeat(" ", 9000) + "é|", "|" + strings.Repeat("ab", 5000) + strings.Repeat(" ", 9000) + "|é|"},
	} {
		walk := func(marked string, right bool) {
			s := strings.ReplaceAll(marked, "|", "")
			text := newChunkText(s)
			var want, got []int
			for at, rest := 0, marked[1:]; ; {
				want = append(want, at)
				part, after, ok := strings.Cut(rest, "|")
				if !ok {
					break
				}
				at, rest = at+len(part), after
			}
			if right {
				for at := 0; ; at = text.wordRight(at) {
					if got = append(got, at); at == len(s) {
						break
					}
				}
			} else {
				for at := len(s); ; at = text.wordLeft(at) {
					if got = append(got, at); at == 0 {
						break
					}
				}
				slices.Reverse(got)
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s, right %v: stops %v, want %v", tt.name, right, got, want)
			}
		}
		walk(tt.right, true)
		walk(tt.left, false)
	}
}
