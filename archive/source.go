package archive

import (
	"context"
	"errors"
	"fmt"
	"io"
)

const (
	// A source reads more at once the longer it goes on in one direction, as a jump often wants only a few bytes.
	minChunk = 32 << 10
	maxChunk = 1 << 20
)

// source reads the packed file. It is not safe for concurrent use. ctx is that of the call in progress.
type source struct {
	ctx       context.Context
	file      File
	size, pos int64
	// buf holds what starts at at.
	buf   []byte
	at    int64
	chunk int
	// report, where not nil, takes how far reading is.
	report func(done, total int64)
	// err is the first failure that is not the fault of the archive.
	err error
}

func newSource(ctx context.Context, file File, size int64) *source {
	return &source{ctx: ctx, file: file, size: size, chunk: minChunk}
}

func (s *source) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if err := s.check(); err != nil {
		return 0, err
	}
	if s.pos >= s.size {
		return 0, io.EOF
	}
	if s.pos < s.at || s.pos >= s.at+int64(len(s.buf)) {
		if err := s.fill(); err != nil {
			return 0, err
		}
	}
	n := copy(p, s.buf[s.pos-s.at:])
	s.pos += int64(n)
	return n, nil
}

// check ends work that goes on without reading, such as unpacking long runs of one byte.
func (s *source) check() error {
	if err := s.ctx.Err(); err != nil && s.err == nil {
		s.err = err
	}
	return s.err
}

func (s *source) fill() error {
	if len(s.buf) > 0 && s.pos == s.at+int64(len(s.buf)) {
		s.chunk = min(2*s.chunk, maxChunk)
	} else {
		s.chunk = minChunk
	}
	want := int(min(int64(s.chunk), s.size-s.pos))
	if cap(s.buf) < want {
		s.buf = make([]byte, want)
	}
	n, err := s.file.ReadAt(s.ctx, s.buf[:want], s.pos)
	s.buf, s.at = s.buf[:n], s.pos
	if n == 0 {
		if err == nil || errors.Is(err, io.EOF) {
			return io.ErrUnexpectedEOF
		}
		s.err = err
		return err
	}
	if s.report != nil {
		s.report(s.pos+int64(n), s.size)
	}
	return nil
}

// Seek lets the reader of a tar archive jump over the content of files.
func (s *source) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		offset += s.pos
	case io.SeekEnd:
		offset += s.size
	}
	if offset < 0 {
		return 0, errors.New("negative position")
	}
	s.pos = offset
	return offset, nil
}

func (s *source) ReadAt(p []byte, off int64) (int, error) {
	if _, err := s.Seek(off, io.SeekStart); err != nil {
		return 0, err
	}
	n, err := io.ReadFull(s, p)
	if errors.Is(err, io.ErrUnexpectedEOF) && s.pos >= s.size {
		err = io.EOF
	}
	return n, err
}

// fail returns err, which came up while reading the packed file, as the error of a call about the entry name, or about
// the archive where that is "".
func (s *source) fail(name string, err error) error {
	switch {
	case s.err != nil:
		err = s.err
	case errors.Is(err, ErrTooLarge), errors.Is(err, ErrEncrypted), errors.Is(err, errors.ErrUnsupported), errors.Is(err, ErrDamaged):
	default:
		err = damage{err}
	}
	if name == "" {
		return err
	}
	return named(name, err)
}

// named quotes name, which can hold anything.
func named(name string, err error) error { return fmt.Errorf("%q: %w", name, err) }

// damage is ErrDamaged with what the reader of the format found.
type damage struct{ cause error }

func (d damage) Error() string        { return ErrDamaged.Error() + ": " + d.cause.Error() }
func (d damage) Is(target error) bool { return target == ErrDamaged }
