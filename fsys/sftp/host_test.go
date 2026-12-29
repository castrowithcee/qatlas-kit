package sftp

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

func open(t testing.TB, o Options) *FS {
	t.Helper()
	f, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

type stream struct {
	io.Reader
	in   io.WriteCloser
	stop func()
}

func (s *stream) Write(p []byte) (int, error) { return s.in.Write(p) }
func (s *stream) Close() error                { s.stop(); return nil }

// script answers every request of this package with what a hostile host could say.
type script struct {
	fsys.Runner
	answer func(kind byte, n int) (byte, []byte)
}

func (s script) Serve(context.Context) (io.ReadWriteCloser, error) {
	in, requests := io.Pipe()
	answers, out := io.Pipe()
	go func() {
		defer out.Close()
		for n := 0; ; n++ {
			head := make([]byte, packetHeader)
			if _, err := io.ReadFull(in, head); err != nil {
				return
			}
			if _, err := io.CopyN(io.Discard, in, int64(binary.BigEndian.Uint32(head))-5); err != nil {
				return
			}
			kind, body := byte(typeVersion), []byte(nil)
			if n > 0 {
				kind, body = s.answer(head[4], n)
				body = append(bytes.Clone(head[5:]), body...)
			} else {
				body = []byte{0, 0, 0, 3}
			}
			packet := binary.BigEndian.AppendUint32(nil, uint32(1+len(body)))
			if _, err := out.Write(append(append(packet, kind), body...)); err != nil {
				return
			}
		}
	}()
	return &stream{Reader: answers, in: requests, stop: func() { _ = out.Close(); _ = in.Close() }}, nil
}

func text(s string) []byte { return append(binary.BigEndian.AppendUint32(nil, uint32(len(s))), s...) }

func TestHostileHost(t *testing.T) {
	entry := func(name string) []byte {
		out := append(binary.BigEndian.AppendUint32(nil, 1), text(name)...)
		return append(append(out, text("")...), 0, 0, 0, 0)
	}
	for what, body := range map[string][]byte{
		"a name with a slash": entry("../../etc/passwd"), "no name": entry(""), "a short answer": {0, 0}, "a count too high": {0xff, 0xff, 0xff, 0xff},
		"a length too high": {0, 0, 0, 1, 0xff, 0xff, 0xff, 0xff},
	} {
		f := open(t, Options{Host: script{answer: func(kind byte, _ int) (byte, []byte) {
			if kind == typeOpendir {
				return typeHandle, text("h")
			}
			return typeName, body
		}}})
		l, err := f.List(t.Context(), "/x")
		if err != nil {
			t.Fatal(err)
		}
		if part, err := l.Next(t.Context()); err == nil || err == io.EOF {
			t.Errorf("%s: %+v, %v", what, part, err)
		}
		f.Close()
	}

	// A list without an end ends.
	many := binary.BigEndian.AppendUint32(nil, 10_000)
	for range 10_000 {
		many = append(append(append(many, text("x")...), text("")...), 0, 0, 0, 0)
	}
	f := open(t, Options{Host: script{answer: func(kind byte, _ int) (byte, []byte) {
		if kind == typeOpendir {
			return typeHandle, text("h")
		}
		return typeName, many
	}}})
	defer f.Close()
	l, err := f.List(t.Context(), "/x")
	for err == nil {
		_, err = l.Next(t.Context())
	}
	if err == io.EOF || !strings.Contains(err.Error(), "too many") {
		t.Errorf("error %v", err)
	}
}

// TestSilentHost gives up calls without an answer, also when the host no longer takes any.
func TestSilentHost(t *testing.T) {
	f := open(t, Options{Host: script{answer: func(byte, int) (byte, []byte) { select {} }}})
	defer f.Close()
	calls := []func(context.Context) error{
		func(ctx context.Context) error { _, err := f.Stat(ctx, "/x"); return err },
		func(ctx context.Context) error { _, err := f.List(ctx, "/x"); return err },
	}
	for i := range 6 {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		if err := calls[i%2](ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("call %d: error %v", i, err)
		}
		cancel()
	}
}
