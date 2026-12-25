package tui

import (
	"fmt"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// benchEntries are n invented entries in an order no sorting gives, every tenth a folder and every seventh
// with a mark.
func benchEntries(n int) []FileEntry {
	endings := []string{".txt", ".md", ".log", "", ".yml"}
	out := make([]FileEntry, n)
	for i := range out {
		e := FileEntry{Name: fmt.Sprintf("Plant%07d%s", i*7919%n, endings[i%len(endings)]), Size: int64(i * 7919 % 1_000_003),
			Rights: "rw-r--r--", Owner: "gardener", Group: "garden", Modified: fileTime.Add(time.Duration(i*31%n) * time.Minute)}
		if i%10 == 0 {
			e.Kind = FileDir
		}
		if i%7 == 0 {
			e.Mark = FileMark{Sign: "M", Style: StyleWarn}
		}
		out[i] = e
	}
	return out
}

func benchBrowser(b *testing.B, spec FileBrowserSpec) (*FileBrowser, FileLoad) {
	b.Helper()
	keys, err := NewKeymap(optionActions(), CharsetUnicode)
	if err != nil {
		b.Fatal(err)
	}
	text, err := NewTranslator(i18n.English, fileCatalog(), keys)
	if err != nil {
		b.Fatal(err)
	}
	br, err := NewFileBrowser(spec, keys, text)
	if err != nil {
		b.Fatal(err)
	}
	return br, *br.Load([]string{"beds"}).Load
}

// BenchmarkFileBrowserMove moves the mark and draws, as every key press does.
func BenchmarkFileBrowserMove(b *testing.B) {
	for _, c := range []struct {
		name  string
		spec  FileBrowserSpec
		setup func(*FileBrowser)
	}{
		{"plain", fileSpec(), func(*FileBrowser) {}},
		{"options", optionSpec(), func(br *FileBrowser) {
			for i := 0; i < len(br.entries); i += 3 {
				br.selected.set(br.dir, br.entries[i].Name, true)
			}
		}},
		{"range", optionSpec(), func(br *FileBrowser) {
			br.Act("range")
			br.Act("last")
		}},
	} {
		for _, n := range benchSizes {
			b.Run(fmt.Sprintf("%s/n=%d", c.name, n), func(b *testing.B) {
				br, load := benchBrowser(b, c.spec)
				if _, err := br.SetEntries(load, benchEntries(n)); err != nil {
					b.Fatal(err)
				}
				c.setup(br)
				steps := []ActionID{"up", "pageup", "down", "pagedown"}
				i := 0
				for b.Loop() {
					br.Act(steps[i%len(steps)])
					br.View(Styles{}, benchWidth, benchHeight)
					i++
				}
			})
		}
	}
}

// BenchmarkFileBrowserParts loads a folder in parts, drawing after each; the longest part is what a key press
// may have to wait for.
func BenchmarkFileBrowserParts(b *testing.B) {
	const n = 100_000
	entries := benchEntries(n)
	for _, size := range []int{100, 1_000, 10_000} {
		b.Run(fmt.Sprintf("n=%d/part=%d", n, size), func(b *testing.B) {
			var longest time.Duration
			for b.Loop() {
				br, load := benchBrowser(b, optionSpec())
				for from := 0; from < n; from += size {
					start := time.Now()
					if _, err := br.AddEntries(load, entries[from:from+size]); err != nil {
						b.Fatal(err)
					}
					br.View(Styles{}, benchWidth, benchHeight)
					longest = max(longest, time.Since(start))
				}
				br.EndEntries(load)
			}
			b.ReportMetric(float64(longest)/1e6, "ms/longest-part")
		})
	}
}

// BenchmarkFileBrowserSort orders the whole folder anew, as a click on a column title does.
func BenchmarkFileBrowserSort(b *testing.B) {
	br, load := benchBrowser(b, optionSpec())
	if _, err := br.SetEntries(load, benchEntries(100_000)); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		br.Act("sort")
	}
}

// BenchmarkFileTreeParts loads an open folder of a tree in parts, drawing after each.
func BenchmarkFileTreeParts(b *testing.B) {
	const n, size = 50_000, 500
	entries := benchEntries(n)
	spec := optionSpec()
	spec.Tree = &FileTree{}
	var longest time.Duration
	for b.Loop() {
		br, load := benchBrowser(b, spec)
		if _, err := br.SetEntries(load, []FileEntry{{Name: "bed", Kind: FileDir}}); err != nil {
			b.Fatal(err)
		}
		br.Act("down")
		res, _ := br.Act("right")
		for from := 0; from < n; from += size {
			start := time.Now()
			if _, err := br.AddEntries(*res.Load, entries[from:from+size]); err != nil {
				b.Fatal(err)
			}
			br.View(Styles{}, benchWidth, benchHeight)
			longest = max(longest, time.Since(start))
		}
		br.EndEntries(*res.Load)
	}
	b.ReportMetric(float64(longest)/1e6, "ms/longest-part")
}
