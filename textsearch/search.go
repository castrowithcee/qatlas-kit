package textsearch

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/filesearch"
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/internal/lowpriority"
)

// The limits of a search unless Tree says otherwise.
const (
	maxMatches  = 10_000
	maxLine     = 1 << 20
	maxFileSize = 100 << 20
	// lineCeiling keeps the buffers for a line within what an int holds everywhere.
	lineCeiling = 16 << 20
	// before and around bound what a match keeps of its line: so much before the first hit, and so much in all.
	before, around = 60, 400
)

// Query is what to look for.
type Query struct {
	// Text is a regular expression of Go where Regexp is set, and stands for itself otherwise.
	Text   string
	Regexp bool
	// Case tells large letters from small ones, and Word takes only whole words.
	Case, Word bool
	// Names are patterns separated by spaces or commas, such as "*.go !*_test.go". One with a slash is for the path
	// below the root, any other for the name. With "!" it takes files out.
	Names string
}

// Tree says where to look and how.
type Tree struct {
	Files fsys.FS
	// Root is an absolute folder.
	Root string
	// UseRg and UseGrep let rg or else grep of the host search. Without them, without the program, or where it
	// might find something else, the files are read through Files.
	UseRg, UseGrep bool
	// UseFind, UseGit, Hidden, All, MaxEntries and MaxBytes are as in filesearch.Tree.
	UseFind, UseGit      bool
	Hidden, All          bool
	MaxEntries, MaxBytes int
	// MaxFileSize is the largest file that is searched: 0 means 100 MiB, a negative value no limit.
	MaxFileSize int64
	// MaxMatches and MaxLine bound the matches and the length of a line: 0 or less means 10,000 and 1 MiB.
	MaxMatches, MaxLine int
	// LowPriority and NetworkDrives are as in filesearch.Tree, and Search.NetworkDrives names those left out.
	LowPriority   bool
	NetworkDrives func(ctx context.Context, root string) []string
}

// Match is a line with a hit.
type Match struct {
	// Path is relative to the root.
	Path string
	// Line counts from 1.
	Line int64
	// Start and End are the bytes of the first hit in the file.
	Start, End int64
	// Text is the part of the line around the first hit, and Hits are the bytes of it that match. Skipped says that
	// the line begins earlier.
	Text    string
	Hits    [][2]int
	Skipped bool
}

// Status says how far a search is.
type Status struct {
	// Files is how many are searched, known once Listed is set.
	Files  int
	Listed bool
	Done   bool
	// Tool is the program on the host that searches, empty for the package itself.
	Tool string
	// Full means that the search stopped because of too many matches, and Cut that the tree has too many files.
	Full, Cut bool
	// Unreadable is how many files and folders gave nothing, and LongLines how many lines are too long.
	Unreadable, LongLines int
	// Large is how many files are too large.
	Large int
	// Err says why the search ended early.
	Err error
}

// SyntaxError says that the expression is none of Go. Detail quotes it unmasked.
type SyntaxError struct{ Detail string }

func (e *SyntaxError) Error() string { return "the expression is not valid: " + e.Detail }

// errFull ends a search with enough matches.
var errFull = errors.New("enough matches")

// Search is a running search. Its methods are safe for concurrent use.
type Search struct {
	stop context.CancelFunc
	hits *hits
	// The limits of the Tree with their defaults; a negative maxSize is none.
	maxMatches, maxLine int
	maxSize             int64

	mu      sync.Mutex
	matches []Match
	status  Status
	network []string
}

// Start searches until ctx ends or the search is done.
func Start(ctx context.Context, t Tree, q Query) *Search {
	ctx, stop := context.WithCancel(fsys.OwnRights(ctx))
	s := &Search{stop: stop, hits: newHits(q), maxMatches: maxMatches, maxLine: maxLine, maxSize: cmp.Or(t.MaxFileSize, maxFileSize)}
	if t.MaxMatches > 0 {
		s.maxMatches = t.MaxMatches
	}
	if t.MaxLine > 0 {
		s.maxLine = min(t.MaxLine, lineCeiling)
	}
	go func() {
		if t.LowPriority {
			lowpriority.Thread()
		}
		defer stop()
		err := s.run(ctx, t, q)
		s.update(func(st *Status) {
			if st.Done = true; !st.Full {
				st.Err = err
			}
		})
	}()
	return s
}

// Since returns the matches after the first n. Those of one file follow each other.
func (s *Search) Since(n int) ([]Match, Status) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n = max(0, min(n, len(s.matches)))
	return s.matches[n:len(s.matches):len(s.matches)], s.status
}

// NetworkDrives returns the network drives left out, relative to the root and in order, known once Status.Listed is set.
func (s *Search) NetworkDrives() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.network)
}

func (s *Search) update(change func(*Status)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(&s.status)
}

// add takes matches and fails once there are enough.
func (s *Search) add(found ...Match) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if room := s.maxMatches - len(s.matches); len(found) > room {
		found, s.status.Full = found[:room], true
	}
	s.matches = append(s.matches, found...)
	if s.status.Full {
		s.stop()
		return errFull
	}
	return nil
}

func (s *Search) run(ctx context.Context, t Tree, q Query) error {
	if err := CheckNames(q.Names); err != nil {
		return err
	}
	way, err := choose(ctx, t, q)
	if err != nil {
		return err
	}
	s.update(func(st *Status) { st.Tool = way.name })
	index := filesearch.Read(ctx, filesearch.Tree{Files: t.Files, Root: t.Root, UseFind: t.UseFind, UseGit: t.UseGit,
		Hidden: t.Hidden, All: t.All, Regular: true, MaxEntries: t.MaxEntries, MaxBytes: t.MaxBytes,
		LowPriority: t.LowPriority, NetworkDrives: t.NetworkDrives})
	read := index.Wait()
	names := choosing(q.Names).filter(index.Files())
	s.update(func(st *Status) {
		s.network = index.NetworkDrives()
		st.Files, st.Listed, st.Cut, st.Unreadable = len(names), true, read.Cut, read.Unreadable
	})
	if read.Err != nil || len(names) == 0 {
		return read.Err
	}
	if way.args == nil {
		return s.readFiles(ctx, t, names)
	}
	return s.runTool(ctx, t, way, names)
}

// hits finds where in a line the query matches.
type hits struct {
	re   *regexp.Regexp
	err  error
	word bool
}

func newHits(q Query) *hits {
	text := q.Text
	if !q.Regexp {
		text = regexp.QuoteMeta(text)
	}
	if !q.Case {
		text = "(?i)" + text
	}
	re, err := regexp.Compile(text)
	return &hits{re, err, q.Word}
}

// first returns the first hit at from or behind it, nil for none.
func (h *hits) first(line []byte, from int) []int {
	for from <= len(line) {
		at := h.re.FindIndex(line[from:])
		if at == nil {
			return nil
		}
		start, end := from+at[0], from+at[1]
		if !h.word || !wordAt(utf8.DecodeLastRune(line[:start])) && !wordAt(utf8.DecodeRune(line[end:])) {
			return []int{start, end}
		}
		_, size := utf8.DecodeRune(line[start:])
		from = start + max(size, 1)
	}
	return nil
}

func wordAt(r rune, size int) bool {
	// As rg counts them.
	return size > 0 && unicode.In(r, unicode.L, unicode.M, unicode.Nd, unicode.Nl, unicode.Pc, unicode.Join_Control, unicode.Other_Alphabetic)
}

// match describes a line with a hit that begins at off in the file.
func (h *hits) match(name string, number, off int64, line []byte) Match {
	first := h.first(line, 0)
	m := Match{Path: name, Line: number, Start: off + int64(first[0]), End: off + int64(first[1])}
	from := first[0] - before
	if from < before {
		from = 0
	}
	for from > 0 && !utf8.RuneStart(line[from]) {
		from++
	}
	m.Skipped = from > 0
	to := min(from+around, len(line))
	for to < len(line) && !utf8.RuneStart(line[to]) {
		to--
	}
	m.Text = string(line[from:to])
	for next := first; next != nil && next[0] < to; next = h.first(line, max(next[1], next[0]+1)) {
		if next[1] > next[0] {
			m.Hits = append(m.Hits, [2]int{next[0] - from, min(next[1], to) - from})
		}
	}
	return m
}

// patterns are those of Query.Names.
type patterns struct{ in, out []string }

func choosing(names string) patterns {
	var p patterns
	for _, one := range strings.FieldsFunc(names, func(r rune) bool { return r == ' ' || r == ',' }) {
		if without, ok := strings.CutPrefix(one, "!"); ok {
			p.out = append(p.out, without)
		} else {
			p.in = append(p.in, one)
		}
	}
	return p
}

// CheckNames says what is wrong with the patterns.
func CheckNames(names string) error {
	p := choosing(names)
	for _, one := range append(p.in, p.out...) {
		if _, err := path.Match(one, ""); err != nil || one == "" {
			return fmt.Errorf("%w: %q", path.ErrBadPattern, one)
		}
	}
	return nil
}

func (p patterns) filter(names []string) []string {
	if len(p.in)+len(p.out) == 0 {
		return names
	}
	fits := func(name string, patterns []string) bool {
		for _, one := range patterns {
			against := path.Base(name)
			if strings.Contains(one, "/") {
				against = name
			}
			if ok, _ := path.Match(strings.TrimPrefix(one, "/"), against); ok {
				return true
			}
		}
		return false
	}
	var out []string
	for _, name := range names {
		if (len(p.in) == 0 || fits(name, p.in)) && !fits(name, p.out) {
			out = append(out, name)
		}
	}
	return out
}
