package filesearch

import (
	"cmp"
	"context"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"
)

// Hit is an entry that matches.
type Hit struct {
	// Path is relative to the root of the search.
	Path  string
	Dir   bool
	score int
}

// Hits are the best matches for a query, the best first, and how many there are in all.
type Hits struct {
	Best  []Hit
	Total int
}

// Finder matches an Index against queries. It remembers the last one, so that only what is new needs a look while the
// tree is still read. It is for one goroutine at a time.
type Finder struct {
	index *Index
	limit int

	query   search
	version int
	// seen is how many entries of the index, gone ones included, went into hits.
	seen int
	hits Hits
}

// NewFinder returns a Finder that keeps the best limit matches; without a positive limit it only counts them.
func NewFinder(x *Index, limit int) *Finder { return &Finder{index: x, limit: limit} }

// search tells one query of a Finder from another.
type search struct {
	text             string
	name, expression bool
}

// matcher says which entries a query matches.
type matcher struct {
	// mask holds the characters a path must have, see maskOf.
	mask uint64
	// score says how well the entry matches, 0 for not at all.
	score func(path, folded string) int
}

// Find returns the matches for query, whose words must all be in the path in any order, each with its characters in
// their order. Without a word everything matches. It returns false when ctx ends first.
func (f *Finder) Find(ctx context.Context, query string) (Hits, bool) {
	words := splitQuery(query)
	m := matcher{score: func(_, folded string) int {
		score := 0
		for _, w := range words {
			s := w.score(folded)
			if s == 0 {
				return 0
			}
			score += s
		}
		// Without a word everything matches.
		return max(score, 1)
	}}
	for _, w := range words {
		m.mask |= w.mask
	}
	return f.find(ctx, search{text: query}, m)
}

func (f *Finder) find(ctx context.Context, query search, m matcher) (Hits, bool) {
	x := f.index
	// An entry that goes while this runs gives a newer version, which the next call sees.
	x.mu.RLock()
	blocks, version := slices.Clone(x.blocks), x.version
	total := 0
	if n := len(blocks); n > 0 {
		total = (n-1)*blockSize + len(blocks[n-1].paths)
	}
	x.mu.RUnlock()
	if query != f.query || version != f.version {
		f.query, f.version, f.seen, f.hits = query, version, 0, Hits{}
	}
	if f.seen == total {
		return f.hits, true
	}
	found, ok := f.scan(ctx, m, blocks, total)
	if !ok {
		f.seen, f.hits = 0, Hits{}
		return Hits{}, false
	}
	best := top{limit: f.limit}
	for _, h := range f.hits.Best {
		best.add(h)
	}
	count := f.hits.Total
	for _, one := range found {
		count += one.total
		for _, h := range one.hits {
			best.add(h)
		}
	}
	f.seen, f.hits = total, Hits{Best: best.sorted(), Total: count}
	return f.hits, true
}

// scan looks at the entries from f.seen to total, several blocks at once.
func (f *Finder) scan(ctx context.Context, m matcher, blocks []*block, total int) ([]top, bool) {
	first := f.seen / blockSize
	found := make([]top, min(runtime.GOMAXPROCS(0), len(blocks)-first))
	var next atomic.Int64
	next.Store(int64(first))
	var workers sync.WaitGroup
	for w := range found {
		found[w].limit = f.limit
		workers.Go(func() {
			for ctx.Err() == nil {
				i := int(next.Add(1)) - 1
				if i >= len(blocks) {
					return
				}
				from, to := max(f.seen-i*blockSize, 0), min(total-i*blockSize, blockSize)
				f.block(blocks[i], m, from, to, &found[w])
			}
		})
	}
	workers.Wait()
	return found, ctx.Err() == nil
}

func (f *Finder) block(b *block, m matcher, from, to int, into *top) {
	mask := uint64(1)<<63 | m.mask
	f.index.mu.RLock()
	defer f.index.mu.RUnlock()
	paths, folded, masks := b.paths[:to], b.folded[:to], b.masks[:to]
	for i := from; i < to; i++ {
		if masks[i]&mask != mask {
			continue
		}
		score := m.score(paths[i], folded[i])
		if score == 0 {
			continue
		}
		into.total++
		into.add(Hit{Path: paths[i], Dir: b.dirs[i], score: score})
	}
}

// word is one part of a query in small letters.
type word struct {
	text string
	// runes are its characters, each as it stands in a path.
	runes []string
	mask  uint64
	// path says that it names folders as well.
	path bool
}

func splitQuery(query string) []word {
	var out []word
	for _, text := range strings.Fields(fold(query)) {
		w := word{text: text, mask: maskOf(text), path: strings.Contains(text, "/")}
		for _, r := range text {
			w.runes = append(w.runes, string(r))
		}
		out = append(out, w)
	}
	return out
}

// The classes of a match, the better the higher. Within a class the tighter match counts more.
const (
	class     = 1 << 10
	scattered = iota * class
	scatteredInName
	inPath
	inName
	startsPart
	startsName
	isName
)

// score says how well path matches, 0 for not at all.
func (w word) score(path string) int {
	base := strings.LastIndexByte(path, '/') + 1
	name := path[base:]
	if !w.path {
		if at := strings.Index(name, w.text); at >= 0 {
			switch {
			case len(name) == len(w.text):
				return isName
			case at == 0:
				return startsName
			case startsAt(name, at):
				return startsPart
			}
			return inName
		}
		if from, to := w.within(name); to > 0 {
			return scatteredInName + tight(to-from)
		}
	}
	if at := strings.Index(path, w.text); at >= 0 {
		if at == 0 || path[at-1] == '/' {
			return inPath + 1
		}
		return inPath
	}
	if from, to := w.within(path); to > 0 {
		return scattered + tight(to-from)
	}
	return 0
}

// tight is larger the closer the characters stand together.
func tight(width int) int { return max(class/2-width, 1) }

func startsAt(name string, at int) bool {
	before := rune(name[at-1])
	return before < utf8.RuneSelf && !unicode.IsLetter(before) && !unicode.IsDigit(before)
}

// within finds the characters of w in s in their order and returns where they begin and end, the beginning as late as
// it can be for that end. Without a match to is 0.
func (w word) within(s string) (from, to int) {
	at := 0
	for _, r := range w.runes {
		var i int
		if len(r) == 1 {
			i = strings.IndexByte(s[at:], r[0])
		} else {
			i = strings.Index(s[at:], r)
		}
		if i < 0 {
			return 0, 0
		}
		at += i + len(r)
	}
	from = at
	for _, r := range slices.Backward(w.runes) {
		from = strings.LastIndex(s[:from], r)
	}
	return from, at
}

// Marks returns which bytes of path the query matches, as pairs of beginning and end in their order.
func Marks(path, query string) [][2]int {
	small := fold(path)
	if len(small) != len(path) {
		return nil // some letter has another length in the other case, so the places differ
	}
	hit := make([]bool, len(path))
	base := strings.LastIndexByte(small, '/') + 1
	for _, w := range splitQuery(query) {
		w.mark(small, base, hit)
	}
	var out [][2]int
	for i, on := range hit {
		switch {
		case !on:
		case i > 0 && hit[i-1]:
			out[len(out)-1][1] = i + 1
		default:
			out = append(out, [2]int{i, i + 1})
		}
	}
	return out
}

func (w word) mark(path string, base int, hit []bool) {
	places := []int{base, 0}
	if w.path {
		places = []int{0}
	}
	for _, from := range places {
		if at := strings.Index(path[from:], w.text); at >= 0 {
			for i := range len(w.text) {
				hit[from+at+i] = true
			}
			return
		}
		if _, to := w.within(path[from:]); to > 0 {
			at := from + to
			for _, r := range slices.Backward(w.runes) {
				at = from + strings.LastIndex(path[from:at], r)
				for i := range len(r) {
					hit[at+i] = true
				}
			}
			return
		}
	}
}

// top keeps the best hits in a heap whose root is the worst of them.
type top struct {
	limit int
	hits  []Hit
	total int
}

// order sorts the better hit first: by score, then the shorter path, then by name.
func order(a, b Hit) int {
	return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(len(a.Path), len(b.Path)), strings.Compare(a.Path, b.Path))
}

func (t *top) add(h Hit) {
	if t.limit <= 0 {
		return
	}
	if len(t.hits) < t.limit {
		t.hits = append(t.hits, h)
		if len(t.hits) == t.limit {
			slices.SortFunc(t.hits, func(a, b Hit) int { return order(b, a) })
		}
		return
	}
	if order(h, t.hits[0]) >= 0 {
		return
	}
	// The new one sinks until everything below it is better.
	i := 0
	for {
		child := 2*i + 1
		if child >= len(t.hits) {
			break
		}
		if child+1 < len(t.hits) && order(t.hits[child+1], t.hits[child]) > 0 {
			child++
		}
		if order(t.hits[child], h) <= 0 {
			break
		}
		t.hits[i] = t.hits[child]
		i = child
	}
	t.hits[i] = h
}

func (t *top) sorted() []Hit {
	slices.SortFunc(t.hits, order)
	return t.hits
}
