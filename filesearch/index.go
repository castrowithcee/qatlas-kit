package filesearch

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// The most an index takes unless Tree says otherwise. A tree beyond that is cut off, and the index says so.
const (
	maxEntries = 1_000_000
	maxBytes   = 200 << 20
)

// blockSize is how many entries one worker looks at in a row.
const blockSize = 4096

// Index holds the paths of a tree, also while it is still read. Its methods are safe for concurrent use.
type Index struct {
	mu     sync.RWMutex
	blocks []*block
	count  int
	bytes  int
	// entryLimit and byteLimit are Tree.MaxEntries and Tree.MaxBytes, 0 for the default.
	entryLimit, byteLimit int
	// ignored holds the paths that do not show with all that is below them.
	ignored map[string]bool
	// version changes whenever entries go, which makes earlier matches worthless.
	version int
	// network holds the network drives that are left out.
	network map[string]bool
	status  Status
	// done is closed when the reading ends.
	done chan struct{}
}

// Status says how far the reading of a tree is.
type Status struct {
	// Entries is how many there are, Done that no more come, and Cut that the tree is larger than an index.
	Entries   int
	Done, Cut bool
	// Unreadable is how many folders gave nothing, and Err why the reading ended early.
	Unreadable int
	Err        error
}

// block holds entries. Those once in it never change, except that an ignored one loses its mask.
type block struct {
	paths []string
	// folded are the paths in small letters, and masks the characters they hold, see maskOf.
	folded []string
	masks  []uint64
	dirs   []bool
}

// Status returns how far the reading is.
func (x *Index) Status() Status {
	x.mu.RLock()
	defer x.mu.RUnlock()
	s := x.status
	s.Entries = x.count
	return s
}

// Files returns the paths of everything but folders, in order.
func (x *Index) Files() []string {
	x.mu.RLock()
	defer x.mu.RUnlock()
	var out []string
	for _, b := range x.blocks {
		for i, p := range b.paths {
			if b.masks[i] != 0 && !b.dirs[i] {
				out = append(out, p)
			}
		}
	}
	slices.Sort(out)
	return out
}

// NetworkDrives returns the network drives left out so far, in order: those of Tree.NetworkDrives the reading has come to.
func (x *Index) NetworkDrives() []string {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return slices.Sorted(maps.Keys(x.network))
}

// Wait returns the status once the reading has ended.
func (x *Index) Wait() Status {
	<-x.done
	return x.Status()
}

// add takes the entry at path, relative to the root. It returns false once the index is full.
func (x *Index) add(path string, dir bool) bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.count >= cmp.Or(x.entryLimit, maxEntries) || x.bytes+len(path) > cmp.Or(x.byteLimit, maxBytes) {
		x.status.Cut = true
		return false
	}
	if len(x.ignored) > 0 && x.isIgnored(path) {
		return true
	}
	if len(x.blocks) == 0 || len(x.blocks[len(x.blocks)-1].paths) == blockSize {
		x.blocks = append(x.blocks, &block{paths: make([]string, 0, blockSize), folded: make([]string, 0, blockSize),
			masks: make([]uint64, 0, blockSize), dirs: make([]bool, 0, blockSize)})
	}
	b := x.blocks[len(x.blocks)-1]
	small := fold(path)
	b.paths, b.folded = append(b.paths, path), append(b.folded, small)
	b.masks, b.dirs = append(b.masks, maskOf(small)), append(b.dirs, dir)
	x.count++
	x.bytes += len(path)
	return true
}

// leaveOut notes a network drive.
func (x *Index) leaveOut(path string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.network == nil {
		x.network = map[string]bool{}
	}
	x.network[path] = true
}

// ignore takes paths with everything below them out, also what comes later.
func (x *Index) ignore(paths []string) {
	if len(paths) == 0 {
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.ignored == nil {
		x.ignored = map[string]bool{}
	}
	for _, p := range paths {
		x.ignored[p] = true
	}
	for _, b := range x.blocks {
		for i, p := range b.paths {
			if b.masks[i] != 0 && x.isIgnored(p) {
				b.masks[i] = 0
				x.count--
			}
		}
	}
	x.version++
}

// isIgnored looks for path and every folder above it.
func (x *Index) isIgnored(path string) bool {
	for {
		if x.ignored[path] {
			return true
		}
		cut := strings.LastIndexByte(path, '/')
		if cut < 0 {
			return false
		}
		path = path[:cut]
	}
}

func (x *Index) update(change func(*Status)) {
	x.mu.Lock()
	defer x.mu.Unlock()
	change(&x.status)
}

// fold writes s so that two spellings that differ only in case are the same, rune by rune.
func fold(s string) string {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= utf8.RuneSelf || 'A' <= c && c <= 'Z' {
			return strings.Map(unicode.ToLower, s)
		}
	}
	return s
}

// maskOf has a bit for every letter, digit and group of other characters in s. A path lacks a query whose mask has a
// bit it lacks. It is never 0.
func maskOf(s string) uint64 {
	mask := uint64(1) << 63
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case 'a' <= c && c <= 'z':
			mask |= 1 << (c - 'a')
		case '0' <= c && c <= '9':
			mask |= 1 << (26 + c - '0')
		default:
			mask |= 1 << (36 + c%26)
		}
	}
	return mask
}
