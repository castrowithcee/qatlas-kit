package textsearch

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"path"
	"sync"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/internal/lowpriority"
)

const (
	// readers is how many files are read at once.
	readers = 8
	// blockSize is how much is read in one go.
	blockSize = 64 << 10
)

// readFiles searches the files here.
func (s *Search) readFiles(ctx context.Context, t Tree, names []string) error {
	var all sync.WaitGroup
	next := make(chan string)
	for range readers {
		all.Go(func() {
			if t.LowPriority {
				lowpriority.Thread()
			}
			for name := range next {
				found, long, large, err := s.readFile(ctx, t, name)
				if s.add(found...) != nil || ctx.Err() != nil {
					continue
				}
				s.update(func(st *Status) {
					st.LongLines += long
					if large {
						st.Large++
					}
					if err != nil {
						st.Unreadable++
					}
				})
			}
		})
	}
	for _, name := range names {
		select {
		case next <- name:
		case <-ctx.Done():
		}
	}
	close(next)
	all.Wait()
	return context.Cause(ctx)
}

// readFile returns the matches of one file, how many lines are too long and whether the file is too large.
func (s *Search) readFile(ctx context.Context, t Tree, name string) (found []Match, long int, large bool, err error) {
	f, err := t.Files.Open(ctx, path.Join(t.Root, name))
	if err != nil {
		return nil, 0, false, err
	}
	defer func() { _ = f.Close() }()
	if s.maxSize >= 0 {
		if info, err := f.Stat(ctx); err != nil || info.Size > s.maxSize {
			return nil, 0, err == nil, err
		}
	}
	in := bufio.NewReaderSize(io.NewSectionReader(fsys.ReaderAt(ctx, f), 0, math.MaxInt64), blockSize)
	// One byte more, for the carriage return that take does not get.
	l := splitter{longest: s.maxLine + 1, take: func(number, off int64, line []byte) error {
		if len(line) > s.maxLine {
			long++
		} else if len(found) <= s.maxMatches && s.hits.first(line, 0) != nil {
			// The rest is still read, as a zero byte may follow.
			found = append(found, s.hits.match(name, number, off, line))
		}
		return nil
	}}
	_, err = in.WriteTo(textOnly{&l})
	if err == nil {
		err = l.end()
	}
	if errors.Is(err, errBinary) {
		return nil, 0, false, nil
	}
	return found, long + l.long, false, err
}

var errBinary = errors.New("not text")

// textOnly fails on a zero byte.
type textOnly struct{ to io.Writer }

func (t textOnly) Write(p []byte) (int, error) {
	if bytes.IndexByte(p, 0) >= 0 {
		return 0, errBinary
	}
	return t.to.Write(p)
}

// splitter hands over what is written to it line by line, without the line break. A line longer than longest is only
// counted.
type splitter struct {
	take    func(number, off int64, line []byte) error
	longest int
	long    int
	// dropping, if set, runs for each line that is only counted.
	dropping func()

	rest []byte
	// number and off are those of the line that rest begins, and dropped what its beginning without rest takes.
	number, off, dropped int64
}

func (l *splitter) Write(p []byte) (int, error) {
	n := len(p)
	for {
		cut := bytes.IndexByte(p, '\n')
		if cut < 0 {
			l.keep(p)
			return n, nil
		}
		line := p[:cut]
		if len(l.rest) > 0 || l.dropped > 0 {
			l.keep(line)
			line = l.rest
		}
		if err := l.give(line, 1); err != nil {
			return 0, err
		}
		p = p[cut+1:]
	}
}

func (l *splitter) keep(p []byte) {
	if l.dropped == 0 && len(l.rest)+len(p) <= l.longest {
		l.rest = append(l.rest, p...)
		return
	}
	l.dropped += int64(len(l.rest) + len(p))
	l.rest = l.rest[:0]
}

// give hands over a line that ends with end more bytes.
func (l *splitter) give(line []byte, end int64) error {
	number, off := l.number+1, l.off
	l.number, l.off = number, off+int64(len(line))+l.dropped+end
	whole := l.dropped == 0 && len(line) <= l.longest
	l.rest, l.dropped = l.rest[:0], 0
	if !whole {
		l.long++
		if l.dropping != nil {
			l.dropping()
		}
		return nil
	}
	return l.take(number, off, bytes.TrimSuffix(line, []byte{'\r'}))
}

// end hands over a last line without a line break.
func (l *splitter) end() error {
	if len(l.rest) == 0 && l.dropped == 0 {
		return nil
	}
	return l.give(l.rest, 0)
}
