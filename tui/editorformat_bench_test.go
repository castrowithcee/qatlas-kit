package tui

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// formatBenchTexts are the texts of markdownBenchTexts and one of short paragraphs alone.
func formatBenchTexts() map[string]func(n int) string {
	texts := maps.Clone(markdownBenchTexts)
	texts["short"] = func(n int) string { return strings.Repeat("moss\n\n", n/6) }
	return texts
}

// BenchmarkEditorFormatted is a key press in a formatted text with everything an application does after it but the
// commands: the edit, what the next command splits and the drawing of a large screen. "split" is the command after a key
// press, with the time its result takes the editor.
func BenchmarkEditorFormatted(b *testing.B) {
	st := markdownLooks(b)["colour"]
	texts := formatBenchTexts()
	for _, name := range slices.Sorted(maps.Keys(texts)) {
		for _, size := range []int{MarkdownDefaultBytes, MarkdownMaxBytes} {
			text := texts[name](size - 200)
			e := newEditor(b, EditorSpec{Wrap: true, Numbers: true, Lists: true, Formatted: true, MaxFormatBytes: MarkdownMaxBytes}, text[:min(len(text), size-200)])
			e.split()
			for _, keys := range []struct{ name, keys string }{
				{"type", "w i n t e r"}, {"enter", "enter x ctrl+z ctrl+z"}, {"move", "down down up left pgdown pgup"}, {"ends", "ctrl+end ctrl+home"},
			} {
				var msgs []tea.KeyPressMsg
				for _, name := range strings.Fields(keys.keys) {
					msgs = append(msgs, editKey(name))
				}
				b.Run(fmt.Sprintf("%s/%dMiB/%s", name, size>>20, keys.name), func(b *testing.B) {
					e.m.move(size/2, false)
					e.follow = true
					e.View(st, 200, 60)
					for i := 0; b.Loop(); i++ {
						e.Update(msgs[i%len(msgs)])
						e.format.window(e.m.text)
						e.View(st, 200, 60)
					}
				})
			}
			b.Run(fmt.Sprintf("%s/%dMiB/split", name, size>>20), func(b *testing.B) {
				var most, sum time.Duration
				for i := 0; b.Loop(); i++ {
					e.Update(editKey([]string{"w", "enter"}[i%2]))
					for cmd := e.reformat(); cmd != nil; cmd = e.reformat() {
						msg := cmd()
						start := time.Now()
						e.Handle(msg)
						took := time.Since(start)
						most, sum = max(most, took), sum+took
					}
				}
				b.ReportMetric(float64(sum.Nanoseconds())/float64(b.N), "ns-handle/op")
				b.ReportMetric(float64(most.Nanoseconds()), "ns-handle-most")
			})
		}
	}
}
