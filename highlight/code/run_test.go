package code

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/castrowithcee/qatlas-kit/highlight"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// page is a part of an invented HTML text with a style sheet and a script.
const page = `<!-- bed -->
<section class="bed" id='fern'>
  <style>.bed { color: #0a0; width: 10px; }</style>
  <p>Fern &amp; moss</p>
  <script>
    function plant(n) { return "fern" + 42; } // note
  </script>
</section>
`

func pages(size int) string { return strings.Repeat(page, size/len(page)) }

// Every line of a large text gets its sections, in parts from the first line on.
func TestLargeHTMLIsColouredWhole(t *testing.T) {
	for _, size := range []int{1 << 20, MaxTextBytes} {
		t.Run(fmt.Sprintf("%dMiB", size>>20), func(t *testing.T) { checkPages(t, pages(size)) })
	}
}

func checkPages(t *testing.T, text string) {
	t.Helper()
	h := patient()
	var out [][]tui.TextSpan
	parts := 0
	if err := h.Parts(context.Background(), "a.html", text, func(s [][]tui.TextSpan) { out = append(out, s...); parts++ }); err != nil {
		t.Fatal(err)
	}
	if parts < 2 {
		t.Errorf("%d parts", parts)
	}
	checkSpans(t, "HTML", text, out)
	want := "C(<!--) C(bed) C(-->)\nW(section) K(class) S(\"bed\") K(id) S('fern')\n" +
		"W(style) T(bed) W(color) N(#0a0) W(width) N(10) T(px) W(style)\nW(p) S(&amp;) W(p)\nW(script)\n" +
		"W(function) W(return) S(\"fern\") N(42) C(// note)\nW(script)\nW(section)"
	first := out[:strings.Count(page, "\n")]
	if got := describe(page, first); got != want {
		t.Errorf("sections:\n%s\nwant:\n%s", got, want)
	}
	for i := range out {
		if !slices.Equal(out[i], first[i%len(first)]) {
			t.Fatalf("line %d has other sections than line %d", i, i%len(first))
		}
	}
}

// The lexer of this package reads what that of chroma reads, and also a script without an end.
func TestHTMLIsThatOfChroma(t *testing.T) {
	h := patient()
	texts := append([]string{page, "<script src=x></script>\n<script>a</ b>'</script>' < / SCRIPT\n><b>", "<STYLE>a{}</style  >\n<b>x</b>"}, hostile...)
	for _, text := range texts {
		want, wantErr := h.spansOf(lexers.HTML, text)
		got, err := h.spansOf(h.html, text)
		if err != wantErr || describe(text, got) != describe(text, want) {
			t.Errorf("%q:\n%s\nwant:\n%s", text, describe(text, got), describe(text, want))
		}
	}
	const open = "<script>\nlet a = 1;\n"
	if got := describe(open, h.Highlight("a.html", open)); got != "W(script)\nW(let) N(1)" {
		t.Errorf("a script without an end: %q", got)
	}
}

// lineLexer gives every line as one keyword, after step was called with its number.
func lineLexer(text string, step func(line int)) fakeLexer {
	line := 0
	return fakeLexer{next: func() chroma.Token {
		if text == "" {
			return chroma.EOF
		}
		n := strings.IndexByte(text, '\n') + 1
		if n == 0 {
			n = len(text)
		}
		t := chroma.Token{Type: chroma.Keyword, Value: text[:n]}
		step(line)
		text = text[n:]
		line++
		return t
	}}
}

func TestLimitOfTheText(t *testing.T) {
	line := strings.Repeat("a", 1023) + "\n"
	text := strings.Repeat(line, MaxTextBytes/len(line))
	got, err := patient().spansOf(lineLexer(text, func(int) {}), text)
	if err != nil || len(got) != MaxTextBytes/len(line) || slices.ContainsFunc(got, func(s []tui.TextSpan) bool { return len(s) != 1 }) {
		t.Errorf("a text of MaxTextBytes: %d lines and %v", len(got), err)
	}
	if got, err := patient().spansOf(lineLexer(text, func(int) {}), text+"a"); got != nil || err != highlight.ErrTooLarge {
		t.Errorf("a longer text: %d lines and %v", len(got), err)
	}
	text = strings.Repeat("\n", tui.TextViewMaxLines) + "a\n"
	if got, err := patient().spansOf(lineLexer(text, func(int) {}), text); len(got) != tui.TextViewMaxLines || err != highlight.ErrTooLarge {
		t.Errorf("more lines than a view holds: %d and %v", len(got), err)
	}
}

// A lexer that reads the whole text in one step gets no large one.
func TestLexersInOneStep(t *testing.T) {
	found := 0
	for _, l := range lexers.GlobalLexerRegistry.Lexers {
		if fmt.Sprintf("%T", l) != "*chroma.delegatingLexer" {
			continue
		}
		for _, pattern := range l.Config().Filenames {
			name := strings.TrimPrefix(pattern, "*")
			if language := New().Language(name, ""); language != l.Config().Name || language == "Svelte" {
				continue
			}
			found++
			err := New().Parts(context.Background(), name, strings.Repeat("\n", maxStepBytes+1), func([][]tui.TextSpan) { t.Errorf("%s: a part", name) })
			if err != highlight.ErrTooLarge {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
	if found == 0 {
		t.Error("no such lexer is left")
	}
}

// What a lexer gave before it stood still stays, and it keeps further texts from starting until it has ended.
func TestStalledLexer(t *testing.T) {
	release := make(chan struct{})
	text := strings.Repeat("a\n", 10)
	stuck := lineLexer(text, func(line int) {
		if line == 3 {
			<-release
		}
	})
	h := New()
	h.maxTime = 10 * partTime
	got, err := h.spansOf(stuck, text)
	if err != ErrStalled || describe(text, got) != "W(a)\nW(a)\nW(a)" {
		t.Fatalf("sections %v and %v", got, err)
	}
	h.maxTime = time.Millisecond
	running := runtime.NumGoroutine()
	for range 20 {
		if got, err := h.spansOf(lexers.Get("go"), "return"); got != nil || err != ErrBusy {
			t.Fatalf("sections %v and %v while a lexer still runs", got, err)
		}
	}
	if now := runtime.NumGoroutine(); now > running {
		t.Errorf("%d goroutines, before %d", now, running)
	}
	if got := h.Highlight("a.yaml", "a: 1"); got == nil {
		t.Error("a format of highlight is plain while a lexer still runs")
	}
	h.maxTime = time.Minute
	time.AfterFunc(partTime, func() { close(release) })
	if got := describe("return", h.Highlight("a.go", "return")); got != "W(return)" {
		t.Errorf("sections after the lexer ended: %q", got)
	}
	if left := len(h.running()); left != 0 {
		t.Errorf("%d lexers are left", left)
	}
}

// A lexer that gets ahead may take longer than MaxTime.
func TestSlowLexer(t *testing.T) {
	text := strings.Repeat(strings.Repeat("a", minAdvance)+"\n", 15)
	h := New()
	h.maxTime = 20 * partTime
	start := time.Now()
	got, err := h.spansOf(lineLexer(text, func(int) { time.Sleep(2 * partTime) }), text)
	if err != nil || len(got) != 15 || time.Since(start) < h.maxTime {
		t.Errorf("%d lines and %v after %v", len(got), err, time.Since(start))
	}
}

func TestCancel(t *testing.T) {
	text := strings.Repeat("a\n", 1<<20)
	h := patient()
	ctx, cancel := context.WithCancel(context.Background())
	parts := 0
	err := h.parts(ctx, lineLexer(text, func(int) { time.Sleep(time.Millisecond) }), text, func([][]tui.TextSpan) { parts++; cancel() })
	if !errors.Is(err, context.Canceled) || parts != 1 || len(h.running()) != 0 {
		t.Errorf("%v after %d parts, %d lexers run", err, parts, len(h.running()))
	}
	if err := h.parts(ctx, lexers.Get("go"), "return", func([][]tui.TextSpan) { t.Error("a part after the end") }); !errors.Is(err, context.Canceled) {
		t.Errorf("a text after the end: %v", err)
	}
	// One that stands still is given up.
	release := make(chan struct{})
	defer close(release)
	h.maxTime = partTime
	ctx, cancel = context.WithCancel(context.Background())
	cancelled := lineLexer("a", func(int) { cancel(); <-release })
	if err := h.parts(ctx, cancelled, "a", func([][]tui.TextSpan) { t.Error("a part after the end") }); !errors.Is(err, context.Canceled) || len(h.running()) != 1 {
		t.Errorf("%v, %d lexers run", err, len(h.running()))
	}
}

// Expensive for the expressions of the lexer: every opening searches the rest of the text for its end.
func TestExpensiveText(t *testing.T) {
	text := strings.ReplaceAll(strings.Repeat("<!-- *a **b `c [d ", 1<<20/18), "`c [d <!-- ", "`c [d\n<!-- ")
	h := New()
	h.maxTime = 4 * partTime
	got, err := h.spansOf(lexers.Get("markdown"), text)
	if err != ErrStalled {
		t.Fatalf("%d lines with sections and %v", len(got), err)
	}
	h.maxTime = time.Minute
	if err := h.awaitAbandoned(context.Background()); err != nil {
		t.Errorf("the lexer does not end: %v", err)
	}
}

func BenchmarkParts(b *testing.B) {
	for _, size := range []int{1, 5} {
		text := pages(size << 20)
		b.Run(fmt.Sprintf("%dMiB", size), func(b *testing.B) {
			b.SetBytes(int64(len(text)))
			b.ReportAllocs()
			for b.Loop() {
				start, first := time.Now(), time.Duration(0)
				if err := New().Parts(context.Background(), "a.html", text, func([][]tui.TextSpan) {
					if first == 0 {
						first = time.Since(start)
					}
				}); err != nil {
					b.Fatal(err)
				}
				b.ReportMetric(float64(first.Milliseconds()), "ms-to-first")
			}
		})
	}
}
